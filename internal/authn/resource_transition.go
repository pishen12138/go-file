package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"strconv"
	"strings"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

const resourceAuthorityRequestID = "operator-resource-authority-transition"

type resourceAuthorityCandidate struct {
	projection resourceProjection
	record     intake.RestoreArtifactRecord
}

type resourceAuthorityInventory struct {
	resources []resourceAuthorityCandidate
	shares    []shareProjection
}

type resourceAuthorityRestore struct {
	eventID             int64
	priorIdentity, next string
}

type resourceAuthorityEvent struct {
	eventID, occurred int64
	record            auditRecord
}

// ResourceAuthorityTransitionOperation returns the narrow callback consumed by
// migrate's lock-owning v4-to-v5 transition. An empty expected digest is
// inspection-only; sealing always requires an exact lowercase digest.
func (maintenance *Maintenance) ResourceAuthorityTransitionOperation(expectedDigest string) (migrate.ResourceAuthorityOperation, error) {
	if maintenance == nil || maintenance.manager == nil {
		return nil, ErrInvalidOptions
	}
	if expectedDigest != "" && !validLowerHex(expectedDigest, sha256.Size*2) {
		return nil, ErrInvalidInput
	}
	return func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		maintenance.mu.Lock()
		defer maintenance.mu.Unlock()
		maintenance.verified = false
		maintenance.restoreStarted = false
		maintenance.generation++
		if seal && expectedDigest == "" {
			return "", ErrInvalidInput
		}
		return maintenance.manager.resourceAuthorityTransitionTx(ctx, tx, expectedDigest, seal)
	}, nil
}

func (m *Manager) resourceAuthorityTransitionTx(ctx context.Context, tx *sql.Tx, expectedDigest string, seal bool) (string, error) {
	if err := validateContext(ctx); err != nil {
		return "", err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	if err := m.lockResourceAuthorityTransitionTx(ctx, tx, seal); err != nil {
		return "", err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return "", err
	}
	var transitionEvents int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'resource.authority_transition'`).Scan(&transitionEvents); err != nil {
		return "", ErrInternal
	}
	if transitionEvents != 0 {
		return "", ErrAuditIntegrity
	}
	candidates, headID, headHash, err := m.resourceAuthorityCandidatesTx(ctx, tx)
	if err != nil {
		return "", err
	}
	shares, statuses, err := m.readAllShareProjectionsTx(ctx, tx, true)
	if err != nil {
		return "", err
	}
	for _, share := range shares {
		if err := m.verifyShareProjectionRecordModeTx(ctx, tx, share, statuses[share.ID], true); err != nil {
			return "", err
		}
	}
	inventory := resourceAuthorityInventory{resources: candidates, shares: shares}
	digest := m.resourceAuthorityInventoryDigest(inventory, headID, headHash)
	if expectedDigest != "" && subtle.ConstantTimeCompare([]byte(digest), []byte(expectedDigest)) != 1 {
		return digest, ErrInvalidInput
	}
	if !seal {
		return digest, nil
	}
	var markers int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m2_resource_projection_versions`).Scan(&markers); err != nil || markers != 0 {
		return "", ErrAuditIntegrity
	}
	now := m.now()
	if now.IsZero() {
		return "", ErrInvalidInput
	}
	nowMicros := now.UnixMicro()
	legacyBoundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return "", err
	}
	for _, share := range shares {
		if legacyBoundary.eventID != 0 && share.ID <= legacyBoundary.shareCutoff {
			continue
		}
		if nowMicros < share.UpdatedAt {
			return "", ErrAuditIntegrity
		}
		events, err := m.loadShareAuditEvents(ctx, tx, share.ID)
		if err != nil {
			return "", err
		}
		legacyDisable, err := legacyShareNeedsDisable(events)
		if err != nil {
			return "", err
		}
		active := !share.RevokedAt.Valid && (!share.ExpiresAt.Valid || share.ExpiresAt.Int64 > nowMicros)
		if active {
			if nowMicros < share.CreatedAt {
				return "", ErrAuditIntegrity
			}
			before := share
			share.RevokedAt = sql.NullInt64{Int64: nowMicros, Valid: true}
			share.UpdatedAt = nowMicros
			result, err := tx.ExecContext(ctx, `UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, nowMicros, nowMicros, share.ID)
			if err != nil {
				return "", ErrInternal
			}
			if changed, err := result.RowsAffected(); err != nil || changed != 1 {
				return "", ErrAuditIntegrity
			}
			if legacyDisable {
				if err := m.appendAuditTx(ctx, tx, now, m.resourceAuthorityShareTransitionAuditRecord(share, "revoked_by_transition")); err != nil {
					return "", err
				}
			} else {
				if err := m.appendAuditTx(ctx, tx, now, m.resourceAuthorityShareRevokeAuditRecord(before, share)); err != nil {
					return "", err
				}
			}
		} else if legacyDisable {
			disposition := "already_revoked"
			if !share.RevokedAt.Valid {
				disposition = "expired"
			}
			if err := m.appendAuditTx(ctx, tx, now, m.resourceAuthorityShareTransitionAuditRecord(share, disposition)); err != nil {
				return "", err
			}
		}
	}
	for _, candidate := range candidates {
		if now.UnixMicro() < candidate.projection.UpdatedAt {
			return "", ErrAuditIntegrity
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO m2_resource_projection_versions (resource_id, binding_version) VALUES (?, ?)`, candidate.projection.ResourceID, resourceBindingVersion)
		if err != nil {
			return "", ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return "", ErrAuditIntegrity
		}
		projection := candidate.projection
		projection.BindingVersion = sql.NullInt64{Int64: resourceBindingVersion, Valid: true}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: resourceAuthorityRequestID, Source: SourceCLI}, Event: auditEvent{
			TargetType: "resource", TargetID: strconv.FormatInt(projection.ResourceID, 10), Action: "resource.authority_transition", Result: "success", Reason: "operator_accepted_legacy_unauthenticated_metadata",
			Before: map[string]interface{}{"binding_version": nil},
			After: map[string]interface{}{
				"binding": hex.EncodeToString(m.resourceProjectionBinding(projection)), "binding_version": int64(resourceBindingVersion),
				"inventory_digest": digest, "metadata_disposition": "original_filename_and_content_type_accepted_by_operator",
				"owner_id": projection.OwnerID, "status": projection.Status,
			},
		}}); err != nil {
			return "", err
		}
	}
	if err := m.verifyCommittedResourceProjectionTx(ctx, tx); err != nil {
		return "", err
	}
	return digest, nil
}

func (m *Manager) lockResourceAuthorityTransitionTx(ctx context.Context, tx *sql.Tx, markerTable bool) error {
	if m.dialect == migrate.SQLite {
		return nil
	}
	queries := []string{
		`SELECT id FROM m1_install_state ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_audit_head ORDER BY id FOR UPDATE`,
		`SELECT event_id FROM m1_audit_events ORDER BY event_id FOR UPDATE`,
		`SELECT id FROM m1_users ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_upload_intakes ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_quota_reservations ORDER BY id FOR UPDATE`,
		`SELECT id FROM m2_resources ORDER BY id FOR UPDATE`,
		`SELECT id FROM m2_resource_shares ORDER BY id FOR UPDATE`,
	}
	if markerTable {
		queries = append(queries, `SELECT resource_id FROM m2_resource_projection_versions ORDER BY resource_id FOR UPDATE`)
	}
	for _, query := range queries {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return ErrInternal
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil || id <= 0 {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		if err := rows.Close(); err != nil {
			return ErrInternal
		}
	}
	return nil
}

func (m *Manager) resourceAuthorityCandidatesTx(ctx context.Context, tx *sql.Tx) ([]resourceAuthorityCandidate, int64, []byte, error) {
	if err := verifyRestoreProjection(ctx, tx); err != nil {
		return nil, 0, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m2_resources ORDER BY id`)
	if err != nil {
		return nil, 0, nil, ErrInternal
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return nil, 0, nil, ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, 0, nil, ErrInternal
	}
	if err := rows.Close(); err != nil || len(ids) == 0 {
		return nil, 0, nil, ErrAuditIntegrity
	}
	candidates := make([]resourceAuthorityCandidate, 0, len(ids))
	for _, id := range ids {
		projection, err := m.readLegacyResourceProjectionTx(ctx, tx, id)
		if err != nil || projection.BindingVersion.Valid || !validResourceProjectionState(projection) {
			return nil, 0, nil, ErrAuditIntegrity
		}
		row := tx.QueryRowContext(ctx, `SELECT `+restoreArtifactSelect(m.dialect)+` FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id WHERE i.id = ?`, id)
		record, err := scanRestoreArtifact(row)
		if err != nil || projection.restoreRecord() != record {
			return nil, 0, nil, ErrAuditIntegrity
		}
		if err := m.verifyLegacyResourceAuthorityTx(ctx, tx, projection, record); err != nil {
			return nil, 0, nil, err
		}
		candidates = append(candidates, resourceAuthorityCandidate{projection: projection, record: record})
	}
	var headID int64
	var headHash []byte
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash); err != nil || headID <= 0 || len(headHash) != sha256.Size {
		return nil, 0, nil, ErrAuditIntegrity
	}
	return candidates, headID, headHash, nil
}

func (m *Manager) resourceAuthorityInventoryDigest(inventory resourceAuthorityInventory, headID int64, headHash []byte) string {
	parts := make([][]byte, 0, 4+len(inventory.resources)*2+len(inventory.shares)*2)
	parts = append(parts, encodeInt64(headID), headHash, encodeInt64(int64(len(inventory.resources))))
	for _, candidate := range inventory.resources {
		projection := candidate.projection
		projection.BindingVersion = sql.NullInt64{Int64: resourceBindingVersion, Valid: true}
		parts = append(parts, encodeInt64(projection.ResourceID), m.resourceProjectionBinding(projection))
	}
	parts = append(parts, encodeInt64(int64(len(inventory.shares))))
	for _, share := range inventory.shares {
		parts = append(parts, encodeInt64(share.ID), m.shareProjectionBinding(share))
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "resource-authority-inventory-v1", parts...))
}

func (m *Manager) verifyLegacyResourceAuthorityTx(ctx context.Context, tx *sql.Tx, projection resourceProjection, record intake.RestoreArtifactRecord) error {
	restores, initialIdentity, err := m.resourceAuthorityRestoresTx(ctx, tx, record)
	if err != nil {
		return err
	}
	commit, err := m.singleResourceAuthorityEventTx(ctx, tx, "upload", record.StorageKey, "'upload.committed'")
	if err != nil || commit.record.Event.Action != "upload.committed" {
		return ErrAuditIntegrity
	}
	resourceID := strconv.FormatInt(record.ResourceID, 10)
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action IN ('resource.create', 'resource.adopt', 'resource.seal', 'resource.authority_transition', 'resource.delete') ORDER BY event_id`, resourceID)
	if err != nil {
		return ErrInternal
	}
	defer rows.Close()
	var lifecycle, seal, deleted, accepted resourceAuthorityEvent
	for rows.Next() {
		eventID, occurred, _, _, event, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil {
			return ErrAuditIntegrity
		}
		item := resourceAuthorityEvent{eventID: eventID, occurred: occurred, record: event}
		switch event.Event.Action {
		case "resource.create", "resource.adopt":
			if lifecycle.eventID != 0 {
				return ErrAuditIntegrity
			}
			lifecycle = item
		case "resource.seal":
			if seal.eventID != 0 {
				return ErrAuditIntegrity
			}
			seal = item
		case "resource.delete":
			if deleted.eventID != 0 {
				return ErrAuditIntegrity
			}
			deleted = item
		case "resource.authority_transition":
			if accepted.eventID != 0 {
				return ErrAuditIntegrity
			}
			accepted = item
		default:
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	if lifecycle.eventID == 0 || accepted.eventID != 0 || lifecycle.record.ActorUserID == nil || commit.record.ActorUserID == nil ||
		*lifecycle.record.ActorUserID != projection.OwnerID || *commit.record.ActorUserID != projection.OwnerID {
		return ErrAuditIntegrity
	}
	if lifecycle.record.Event.Action == "resource.create" {
		if lifecycle.eventID != commit.eventID+1 || lifecycle.occurred != commit.occurred || lifecycle.occurred != projection.CreatedAt ||
			lifecycle.record.AuthMethod != commit.record.AuthMethod || lifecycle.record.Metadata != commit.record.Metadata {
			return ErrAuditIntegrity
		}
	} else if lifecycle.eventID <= commit.eventID || lifecycle.occurred < projection.CreatedAt || lifecycle.record.AuthMethod != AuthMethodSystem ||
		lifecycle.record.Metadata.Source != SourceSystem || lifecycle.record.Metadata.RequestID != "system-resource-reconciler" {
		return ErrAuditIntegrity
	}
	if projection.Status == ResourceStatusActive &&
		(lifecycle.record.Event.Action == "resource.create" && projection.UpdatedAt != projection.CreatedAt || lifecycle.record.Event.Action == "resource.adopt" && projection.UpdatedAt != lifecycle.occurred) {
		return ErrAuditIntegrity
	}
	ownerID, ownerOK := auditIntegerField(lifecycle.record.Event.After, "owner_id")
	size, sizeOK := auditIntegerField(lifecycle.record.Event.After, "size")
	checksum, checksumOK := auditStringField(lifecycle.record.Event.After, "sha256")
	if !ownerOK || ownerID != projection.OwnerID || !sizeOK || size != projection.ExpectedSize || !checksumOK || checksum != hex.EncodeToString(projection.SHA256) {
		return ErrAuditIntegrity
	}
	authenticatedArtifact := false
	if binding, ok := auditStringField(lifecycle.record.Event.After, "binding"); ok {
		atCreate := record
		atCreate.PriorIdentity = resourceIdentityAtEvent(initialIdentity, restores, lifecycle.eventID)
		authenticatedArtifact = binding == hex.EncodeToString(m.resourceArtifactBinding(atCreate))
	}
	if seal.eventID != 0 {
		binding, bindingOK := auditStringField(seal.record.Event.After, "binding")
		atSeal := record
		atSeal.PriorIdentity = resourceIdentityAtEvent(initialIdentity, restores, seal.eventID)
		if seal.eventID <= lifecycle.eventID || !bindingOK || binding != hex.EncodeToString(m.resourceArtifactBinding(atSeal)) {
			return ErrAuditIntegrity
		}
		authenticatedArtifact = true
	}
	if !authenticatedArtifact {
		return ErrAuditIntegrity
	}
	for _, restore := range restores {
		if restore.eventID <= lifecycle.eventID {
			return ErrAuditIntegrity
		}
	}
	if projection.Status == ResourceStatusActive {
		if deleted.eventID != 0 {
			return ErrAuditIntegrity
		}
		return nil
	}
	if deleted.eventID <= lifecycle.eventID || !projection.DeletedAt.Valid || deleted.occurred != projection.DeletedAt.Int64 {
		return ErrAuditIntegrity
	}
	if err := m.verifyResourceDeleteActorAuthorityTx(ctx, tx, deleted.eventID, projection.OwnerID, deleted.record); err != nil {
		return err
	}
	beforeStatus, beforeOK := auditStringField(deleted.record.Event.Before, "status")
	afterStatus, afterOK := auditStringField(deleted.record.Event.After, "status")
	if !beforeOK || beforeStatus != ResourceStatusActive || !afterOK || afterStatus != ResourceStatusDeleted {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) resourceAuthorityRestoresTx(ctx context.Context, tx *sql.Tx, record intake.RestoreArtifactRecord) ([]resourceAuthorityRestore, string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind' ORDER BY event_id`, record.StorageKey)
	if err != nil {
		return nil, "", ErrInternal
	}
	defer rows.Close()
	restores := make([]resourceAuthorityRestore, 0)
	for rows.Next() {
		eventID, _, _, _, event, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil {
			return nil, "", ErrAuditIntegrity
		}
		if event.ActorUserID != nil || event.AuthMethod != AuthMethodSystem || event.Metadata.Source != SourceCLI ||
			event.Metadata.RequestID != "operator-restore-rebind" || event.Event.TargetType != "upload" ||
			event.Event.Result != "success" || event.Event.Reason != "restored_artifact_rebound" ||
			!auditExactFields(event.Event.Before, "artifact_identity", "prepare_event_id") ||
			!auditExactFields(event.Event.After, "artifact_id", "artifact_identity", "marker_restored", "owner_id", "resource_id", "sha256", "size") {
			return nil, "", ErrAuditIntegrity
		}
		prior, priorOK := auditStringField(event.Event.Before, "artifact_identity")
		next, nextOK := auditStringField(event.Event.After, "artifact_identity")
		artifactID, artifactOK := auditStringField(event.Event.After, "artifact_id")
		ownerID, ownerOK := auditIntegerField(event.Event.After, "owner_id")
		resourceID, resourceOK := auditIntegerField(event.Event.After, "resource_id")
		size, sizeOK := auditIntegerField(event.Event.After, "size")
		checksum, checksumOK := auditStringField(event.Event.After, "sha256")
		if !priorOK || !nextOK || !validArtifactIdentity(next) || len(restores) != 0 && prior != restores[len(restores)-1].next ||
			!artifactOK || artifactID != record.ArtifactID || !ownerOK || ownerID != record.OwnerID || !resourceOK || resourceID != record.ResourceID ||
			!sizeOK || size != record.Size || !checksumOK || checksum != record.SHA256 {
			return nil, "", ErrAuditIntegrity
		}
		restores = append(restores, resourceAuthorityRestore{eventID: eventID, priorIdentity: prior, next: next})
	}
	if err := rows.Err(); err != nil {
		return nil, "", ErrInternal
	}
	initial := record.PriorIdentity
	if len(restores) != 0 {
		initial = restores[0].priorIdentity
		if restores[len(restores)-1].next != record.PriorIdentity {
			return nil, "", ErrAuditIntegrity
		}
	}
	if !validArtifactIdentity(initial) {
		return nil, "", ErrAuditIntegrity
	}
	return restores, initial, nil
}

func (m *Manager) singleResourceAuthorityEventTx(ctx context.Context, tx *sql.Tx, targetType, targetID, actions string) (resourceAuthorityEvent, error) {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = ? AND target_id = ? AND action IN (`+actions+`) ORDER BY event_id`, targetType, targetID)
	if err != nil {
		return resourceAuthorityEvent{}, ErrInternal
	}
	defer rows.Close()
	var result resourceAuthorityEvent
	for rows.Next() {
		if result.eventID != 0 {
			return resourceAuthorityEvent{}, ErrAuditIntegrity
		}
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil {
			return resourceAuthorityEvent{}, ErrAuditIntegrity
		}
		result = resourceAuthorityEvent{eventID: eventID, occurred: occurred, record: record}
	}
	if err := rows.Err(); err != nil {
		return resourceAuthorityEvent{}, ErrInternal
	}
	if result.eventID == 0 {
		return resourceAuthorityEvent{}, ErrAuditIntegrity
	}
	return result, nil
}

func resourceIdentityAtEvent(initial string, restores []resourceAuthorityRestore, eventID int64) string {
	identity := initial
	for _, restore := range restores {
		if restore.eventID >= eventID {
			break
		}
		identity = restore.next
	}
	return identity
}

func validResourceAuthorityDigest(value string) bool {
	return len(value) == sha256.Size*2 && strings.ToLower(value) == value && func() bool {
		decoded, err := hex.DecodeString(value)
		return err == nil && len(decoded) == sha256.Size
	}()
}
