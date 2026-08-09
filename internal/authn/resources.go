package authn

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"strconv"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

const (
	sharePrefix         = "gfs_v1_"
	shareHMACKeyID      = "share-hmac-v1"
	maxResourcePageSize = 100
)

const resourceColumns = `r.id, r.owner_id, i.original_filename, i.content_type, i.received_size, i.content_sha256, r.status, r.created_at, r.updated_at, r.deleted_at, i.storage_key, i.artifact_id, i.artifact_identity`

// ReconcileResources adopts committed M1 uploads created before the Resource
// schema existed, then verifies the one-to-one committed projection. It is
// idempotent and must complete before the HTTP listener opens.
func (m *Manager) ReconcileResources(ctx context.Context) error {
	return m.reconcileResources(ctx, true)
}

func (m *Manager) reconcileResources(ctx context.Context, authenticateLegacy bool) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	if err := m.lockAuditAppendTx(ctx, tx); err != nil {
		return err
	}
	if err := m.reconcileResourcesTx(ctx, tx, authenticateLegacy); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) reconcileResourcesTx(ctx context.Context, tx *sql.Tx, authenticateLegacy bool) error {
	rows, err := tx.QueryContext(ctx, `SELECT i.id, i.user_id, i.storage_key, i.artifact_id, i.expected_size, i.received_size, i.content_sha256, i.created_at, CASE WHEN i.artifact_expected = '1' THEN 1 ELSE 0 END
FROM m1_upload_intakes i
LEFT JOIN m2_resources r ON r.id = i.id
WHERE i.status = 'staged' AND r.id IS NULL
ORDER BY i.id`)
	if err != nil {
		return ErrInternal
	}
	type adoption struct {
		id, ownerID, expectedSize, receivedSize, created int64
		storageKey, artifactID                           string
		checksum                                         []byte
		artifactExpected                                 int64
	}
	var pending []adoption
	for rows.Next() {
		var item adoption
		if err := rows.Scan(&item.id, &item.ownerID, &item.storageKey, &item.artifactID, &item.expectedSize, &item.receivedSize, &item.checksum, &item.created, &item.artifactExpected); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		_, storageErr := validateStorageKey(item.storageKey)
		_, artifactErr := validateStorageKey(item.artifactID)
		if item.id <= 0 || item.ownerID <= 0 || storageErr != nil || artifactErr != nil || item.storageKey == item.artifactID ||
			item.expectedSize < 0 || item.receivedSize != item.expectedSize || len(item.checksum) != 32 || item.created <= 0 || item.artifactExpected != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		pending = append(pending, item)
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	if len(pending) != 0 {
		if err := m.verifyAuditPresence(ctx, tx); err != nil {
			return err
		}
	}
	for _, item := range pending {
		if err := m.verifyLegacyResourceAdoptionTx(ctx, tx, item.id, item.ownerID, item.storageKey, item.expectedSize, item.checksum); err != nil {
			return ErrAuditIntegrity
		}
		now := m.now()
		if _, err := tx.ExecContext(ctx, `INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, ?, ?)`, item.id, item.ownerID, item.created, now.UnixMicro()); err != nil {
			return ErrInternal
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &item.ownerID, AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "system-resource-reconciler", Source: SourceSystem}, Event: auditEvent{
			TargetType: "resource", TargetID: strconv.FormatInt(item.id, 10), Action: "resource.adopt", Result: "success", Reason: "resource_adopted",
			After: map[string]interface{}{"owner_id": item.ownerID, "size": item.expectedSize, "sha256": hex.EncodeToString(item.checksum)},
		}}); err != nil {
			return err
		}
	}
	var missing, unexplained int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_upload_intakes i LEFT JOIN m2_resources r ON r.id = i.id WHERE i.status = 'staged' AND r.id IS NULL`).Scan(&missing); err != nil {
		return ErrInternal
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m2_resources r LEFT JOIN m1_upload_intakes i ON i.id = r.id WHERE i.id IS NULL OR i.status != 'staged' OR i.user_id IS NULL OR i.user_id != r.owner_id`).Scan(&unexplained); err != nil {
		return ErrInternal
	}
	if missing != 0 || unexplained != 0 {
		return ErrAuditIntegrity
	}
	if err := m.reconcileLegacySharesTx(ctx, tx); err != nil {
		return err
	}
	if authenticateLegacy {
		if err := m.sealLegacyResourceArtifactsTx(ctx, tx); err != nil {
			return err
		}
	}
	if err := m.verifyCommittedResourceProjectionModeTx(ctx, tx, !authenticateLegacy); err != nil {
		return err
	}
	return nil
}

func (m *Manager) sealLegacyResourceArtifactsTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT `+restoreArtifactSelect(m.dialect)+`
		FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id
		WHERE i.status = 'staged' AND i.artifact_expected = '1' ORDER BY i.storage_key`)
	if err != nil {
		return ErrInternal
	}
	records := make([]intake.RestoreArtifactRecord, 0)
	for rows.Next() {
		record, err := scanRestoreArtifact(rows)
		if err != nil {
			_ = rows.Close()
			return err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	for _, record := range records {
		if err := m.verifyResourceAuditRowsTx(ctx, tx, record); err != nil {
			return err
		}
		if err := m.verifyResourceArtifactAuthorityTx(ctx, tx, record, true); err != nil {
			return err
		}
		resourceID := strconv.FormatInt(record.ResourceID, 10)
		if err := m.verifyResourceArtifactAuthorityTx(ctx, tx, record, false); err == nil {
			continue
		}
		if err := m.appendAuditTx(ctx, tx, m.now(), auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "system-resource-sealer", Source: SourceSystem}, Event: auditEvent{
			TargetType: "resource", TargetID: resourceID, Action: "resource.seal", Result: "success", Reason: "resource_projection_authenticated",
			After: map[string]interface{}{"binding": hex.EncodeToString(m.resourceArtifactBinding(record))},
		}}); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) verifyLegacyResourceAdoptionTx(ctx context.Context, tx *sql.Tx, id, ownerID int64, storageKey string, size int64, checksum []byte) error {
	if _, err := validateStorageKey(storageKey); err != nil {
		return ErrAuditIntegrity
	}
	resourceID := strconv.FormatInt(id, 10)
	var lifecycleAudits int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action IN ('resource.create', 'resource.adopt', 'resource.delete')`, resourceID).Scan(&lifecycleAudits); err != nil || lifecycleAudits != 0 {
		return ErrAuditIntegrity
	}
	const predicate = `target_type = 'upload' AND target_id = ? AND action = 'upload.committed' AND result = 'success' AND reason = 'upload_committed'`
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE `+predicate, storageKey).Scan(&count); err != nil || count != 1 {
		return ErrAuditIntegrity
	}
	var actor sql.NullInt64
	var afterJSON sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT actor_user_id, after_json FROM m1_audit_events WHERE `+predicate, storageKey).Scan(&actor, &afterJSON); err != nil || !actor.Valid || actor.Int64 != ownerID || !afterJSON.Valid {
		return ErrAuditIntegrity
	}
	var after map[string]interface{}
	if decodeCanonicalObject(afterJSON.String, &after) != nil || !auditExactFields(after, "durability", "owner_id", "sha256", "size") {
		return ErrAuditIntegrity
	}
	auditOwner, ownerOK := auditIntegerField(after, "owner_id")
	auditSize, sizeOK := auditIntegerField(after, "size")
	auditChecksum, checksumOK := auditStringField(after, "sha256")
	durability, durabilityOK := auditStringField(after, "durability")
	if !ownerOK || auditOwner != ownerID || !sizeOK || auditSize != size || !checksumOK || auditChecksum != hex.EncodeToString(checksum) || !durabilityOK ||
		!auditReasonIn(durability, "file_and_directory_synced", "file_synced_directory_unsupported") {
		return ErrAuditIntegrity
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE `+predicate, storageKey)
	if _, _, _, err := m.verifyAuditEventRow(row); err != nil {
		return ErrAuditIntegrity
	}
	return nil
}

// ListResources returns active resources in descending ID order. beforeID is
// an exclusive cursor; zero starts at the newest resource.
func (m *Manager) ListResources(ctx context.Context, actor Actor, beforeID int64, limit int) (ResourcePage, error) {
	if err := validateContext(ctx); err != nil {
		return ResourcePage{}, err
	}
	if beforeID < 0 || limit < 1 || limit > maxResourcePageSize {
		return ResourcePage{}, fmt.Errorf("%w: invalid resource page", ErrInvalidInput)
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourcePage{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return ResourcePage{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}

	where := `r.status = 'active' AND i.status = 'staged' AND i.user_id = r.owner_id AND i.artifact_expected = '1' AND i.expected_size = i.received_size`
	arguments := make([]interface{}, 0, 3)
	if validated.Role != RoleAdmin {
		where += ` AND r.owner_id = ?`
		arguments = append(arguments, validated.UserID)
	}
	if beforeID > 0 {
		where += ` AND r.id < ?`
		arguments = append(arguments, beforeID)
	}
	arguments = append(arguments, limit+1)
	rows, err := tx.QueryContext(ctx, `SELECT `+resourceColumns+` FROM m2_resources r JOIN m1_upload_intakes i ON i.id = r.id WHERE `+where+` ORDER BY r.id DESC LIMIT ?`, arguments...)
	if err != nil {
		return ResourcePage{}, ErrInternal
	}
	resources := make([]Resource, 0, limit)
	for rows.Next() {
		resource, err := scanResource(rows)
		if err != nil {
			_ = rows.Close()
			return ResourcePage{}, ErrInternal
		}
		resources = append(resources, resource)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ResourcePage{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ResourcePage{}, ErrInternal
	}
	for _, resource := range resources {
		if _, err := m.verifiedResourceRecordTx(ctx, tx, resource.ID); err != nil {
			return ResourcePage{}, err
		}
	}
	page := ResourcePage{Resources: resources}
	if len(resources) > limit {
		page.Resources = resources[:limit]
		page.HasMore = true
		page.NextBeforeID = page.Resources[len(page.Resources)-1].ID
	}
	return page, nil
}

// GetResource returns an active resource to its owner or an administrator.
func (m *Manager) GetResource(ctx context.Context, actor Actor, id int64) (Resource, error) {
	if err := validateContext(ctx); err != nil {
		return Resource{}, err
	}
	if id <= 0 {
		return Resource{}, fmt.Errorf("%w: invalid resource ID", ErrInvalidInput)
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Resource{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return Resource{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	resource, err := m.resourceTx(ctx, tx, id, validated.UserID, validated.Role == RoleAdmin, false)
	if err != nil {
		return Resource{}, err
	}
	return resource, nil
}

// DeleteResource logically deletes a resource and revokes every outstanding
// share in the same audited transaction.
func (m *Manager) DeleteResource(ctx context.Context, actor Actor, id int64, metadata AuditMetadata) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if id <= 0 {
		return fmt.Errorf("%w: invalid resource ID", ErrInvalidInput)
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	_, err = m.resourceTx(ctx, tx, id, validated.UserID, validated.Role == RoleAdmin, true)
	if err != nil {
		return err
	}
	shares, err := m.readShareProjectionsTx(ctx, tx, id, true)
	if err != nil {
		return err
	}
	for _, share := range shares {
		if err := m.verifyShareProjectionRecordTx(ctx, tx, share, ResourceStatusActive); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE m2_resources SET status = 'deleted', deleted_at = ?, updated_at = ? WHERE id = ? AND status = 'active' AND deleted_at IS NULL`, now.UnixMicro(), now.UnixMicro(), id)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrNotFound
	}
	for _, share := range shares {
		if share.RevokedAt.Valid {
			continue
		}
		if now.UnixMicro() < share.CreatedAt {
			return ErrAuditIntegrity
		}
		revoked := share
		revoked.RevokedAt = sql.NullInt64{Int64: now.UnixMicro(), Valid: true}
		revoked.UpdatedAt = now.UnixMicro()
		update, err := tx.ExecContext(ctx, `UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, revoked.RevokedAt.Int64, revoked.UpdatedAt, share.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := update.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		if err := m.appendAuditTx(ctx, tx, now, m.shareRevokeAuditRecord(share, revoked, validated.UserID, validated.Method, metadata)); err != nil {
			return err
		}
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "resource", TargetID: strconv.FormatInt(id, 10), Action: "resource.delete", Result: "success", Reason: "resource_deleted",
		Before: map[string]interface{}{"status": ResourceStatusActive}, After: map[string]interface{}{"status": ResourceStatusDeleted},
	}}); err != nil {
		return err
	}
	return commit(tx)
}

// ListShares returns all current and historical share metadata for an active
// resource to its owner or an administrator.
func (m *Manager) ListShares(ctx context.Context, actor Actor, resourceID int64) ([]Share, error) {
	if err := validateContext(ctx); err != nil {
		return nil, err
	}
	if resourceID <= 0 {
		return nil, fmt.Errorf("%w: invalid resource ID", ErrInvalidInput)
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return nil, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	_, err = m.resourceTx(ctx, tx, resourceID, validated.UserID, validated.Role == RoleAdmin, false)
	if err != nil {
		return nil, err
	}
	projections, err := m.readShareProjectionsTx(ctx, tx, resourceID, false)
	if err != nil {
		return nil, err
	}
	shares := make([]Share, 0, len(projections))
	for _, projection := range projections {
		if err := m.verifyShareProjectionRecordTx(ctx, tx, projection, ResourceStatusActive); err != nil {
			return nil, err
		}
		shares = append(shares, projection.metadata())
	}
	return shares, nil
}

// CreateShare creates a share credential. Only its keyed HMAC is persisted.
func (m *Manager) CreateShare(ctx context.Context, actor Actor, resourceID int64, expiresAt *time.Time, metadata AuditMetadata) (ShareCredentials, error) {
	if err := validateContext(ctx); err != nil {
		return ShareCredentials{}, err
	}
	if resourceID <= 0 {
		return ShareCredentials{}, fmt.Errorf("%w: invalid resource ID", ErrInvalidInput)
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return ShareCredentials{}, err
	}
	var expiry *time.Time
	if expiresAt != nil {
		value := fromMicros(expiresAt.UTC().UnixMicro())
		expiry = &value
	}
	secret, err := m.randomBytes(secretLength)
	if err != nil {
		return ShareCredentials{}, err
	}
	token := sharePrefix + base64.RawURLEncoding.EncodeToString(secret)
	mac := m.shareTokenHMAC(secret)

	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	if expiry != nil && !now.Before(*expiry) {
		return ShareCredentials{}, fmt.Errorf("%w: expiry must be in the future", ErrInvalidInput)
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ShareCredentials{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return ShareCredentials{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	_, err = m.resourceTx(ctx, tx, resourceID, validated.UserID, validated.Role == RoleAdmin, true)
	if err != nil {
		return ShareCredentials{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m2_resource_shares (resource_id, creator_user_id, token_hmac, key_id, expires_at, revoked_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, NULL, ?, ?)`,
		resourceID, validated.UserID, mac, shareHMACKeyID, nullableTimeMicros(expiry), now.UnixMicro(), now.UnixMicro())
	if err != nil {
		return ShareCredentials{}, ErrInternal
	}
	shareID, err := result.LastInsertId()
	if err != nil || shareID <= 0 {
		return ShareCredentials{}, ErrInternal
	}
	auditExpiry := interface{}(nil)
	if expiry != nil {
		auditExpiry = expiry.UnixMicro()
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(shareID, 10), Action: "share.create", Result: "success", Reason: "share_created",
		After: map[string]interface{}{
			"binding":    hex.EncodeToString(m.shareProjectionBinding(shareProjection{ID: shareID, ResourceID: resourceID, CreatorUserID: validated.UserID, TokenHMAC: mac, KeyID: shareHMACKeyID, ExpiresAt: nullableTime(expiry), CreatedAt: now.UnixMicro(), UpdatedAt: now.UnixMicro()})),
			"created_at": now.UnixMicro(), "creator_user_id": validated.UserID, "expires_at": auditExpiry, "resource_id": resourceID,
		},
	}}); err != nil {
		return ShareCredentials{}, err
	}
	if err := commit(tx); err != nil {
		return ShareCredentials{}, err
	}
	return ShareCredentials{Token: token, Metadata: Share{ID: shareID, ResourceID: resourceID, CreatorUserID: validated.UserID, ExpiresAt: expiry, CreatedAt: now, UpdatedAt: now}}, nil
}

// RevokeShare revokes an active share owned by the resource owner or managed
// by an administrator.
func (m *Manager) RevokeShare(ctx context.Context, actor Actor, shareID int64, metadata AuditMetadata) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if shareID <= 0 {
		return fmt.Errorf("%w: invalid share ID", ErrInvalidInput)
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	query := `SELECT s.id, s.resource_id, s.creator_user_id, s.token_hmac, s.key_id, s.expires_at, s.revoked_at, s.created_at, s.updated_at FROM m2_resource_shares s JOIN m2_resources r ON r.id = s.resource_id JOIN m1_upload_intakes i ON i.id = r.id WHERE s.id = ? AND r.status = 'active' AND i.status = 'staged' AND i.user_id = r.owner_id`
	arguments := []interface{}{shareID}
	if validated.Role != RoleAdmin {
		query += ` AND r.owner_id = ?`
		arguments = append(arguments, validated.UserID)
	}
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	share, err := scanShareProjection(tx.QueryRowContext(ctx, query, arguments...))
	if err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil {
		return ErrInternal
	}
	if err := m.verifyShareProjectionRecordTx(ctx, tx, share, ResourceStatusActive); err != nil {
		return err
	}
	if _, err := m.verifiedResourceRecordTx(ctx, tx, share.ResourceID); err != nil {
		return err
	}
	if share.RevokedAt.Valid {
		return ErrNotFound
	}
	if now.UnixMicro() < share.CreatedAt {
		return ErrAuditIntegrity
	}
	revoked := share
	revoked.RevokedAt = sql.NullInt64{Int64: now.UnixMicro(), Valid: true}
	revoked.UpdatedAt = now.UnixMicro()
	result, err := tx.ExecContext(ctx, `UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, revoked.RevokedAt.Int64, revoked.UpdatedAt, shareID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrNotFound
	}
	if err := m.appendAuditTx(ctx, tx, now, m.shareRevokeAuditRecord(share, revoked, validated.UserID, validated.Method, metadata)); err != nil {
		return err
	}
	return commit(tx)
}

// ResolveShare anonymously resolves a canonical, active share credential. Bad
// guesses are deliberately not audited.
func (m *Manager) ResolveShare(ctx context.Context, token string) (Resource, error) {
	if err := validateContext(ctx); err != nil {
		return Resource{}, err
	}
	secret, err := parseShareToken(token)
	if err != nil {
		return Resource{}, ErrNotFound
	}
	mac := m.shareTokenHMAC(secret)
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now().UnixMicro()
	query := `SELECT ` + resourceColumns + `, s.id, s.resource_id, s.creator_user_id, s.token_hmac, s.key_id, s.expires_at, s.revoked_at, s.created_at, s.updated_at FROM m2_resource_shares s JOIN m2_resources r ON r.id = s.resource_id JOIN m1_upload_intakes i ON i.id = r.id WHERE s.token_hmac = ? AND s.key_id = ? AND r.status = 'active' AND i.status = 'staged' AND i.user_id = r.owner_id AND i.artifact_expected = '1' AND i.expected_size = i.received_size`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Resource{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockAuditAppendTx(ctx, tx); err != nil {
		return Resource{}, err
	}
	if err := m.verifyAuditPresence(ctx, tx); err != nil {
		return Resource{}, err
	}
	row := tx.QueryRowContext(ctx, query, mac, shareHMACKeyID)
	resource, share, err := scanResolvedResource(row)
	if err == sql.ErrNoRows {
		return Resource{}, ErrNotFound
	}
	if err != nil {
		return Resource{}, ErrInternal
	}
	if err := m.verifyShareProjectionRecordTx(ctx, tx, share, ResourceStatusActive); err != nil {
		return Resource{}, err
	}
	record, err := m.verifiedResourceRecordTx(ctx, tx, resource.ID)
	if err != nil {
		return Resource{}, err
	}
	if record.ResourceID != resource.ID || record.OwnerID != resource.OwnerID || record.StorageKey != resource.StorageKey || record.ArtifactID != resource.ArtifactID || record.PriorIdentity != resource.ArtifactIdentity || record.Size != resource.Size || record.SHA256 != resource.SHA256 {
		return Resource{}, ErrAuditIntegrity
	}
	if share.KeyID != shareHMACKeyID || len(share.TokenHMAC) != 32 || subtle.ConstantTimeCompare(share.TokenHMAC, mac) != 1 {
		return Resource{}, ErrNotFound
	}
	if now < share.CreatedAt {
		return Resource{}, ErrAuditIntegrity
	}
	if share.RevokedAt.Valid {
		return Resource{}, ErrNotFound
	}
	if share.ExpiresAt.Valid && now >= share.ExpiresAt.Int64 {
		after := share
		after.RevokedAt = sql.NullInt64{Int64: now, Valid: true}
		after.UpdatedAt = now
		result, err := tx.ExecContext(ctx, `UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, now, now, share.ID)
		if err != nil {
			return Resource{}, ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return Resource{}, ErrAuditIntegrity
		}
		if err := m.appendAuditTx(ctx, tx, m.now(), m.shareExpireAuditRecord(share, after)); err != nil {
			return Resource{}, err
		}
		if err := commit(tx); err != nil {
			return Resource{}, err
		}
		return Resource{}, ErrNotFound
	}
	return resource, nil
}

func (m *Manager) resourceTx(ctx context.Context, tx *sql.Tx, id, actorUserID int64, admin, lock bool) (Resource, error) {
	if _, err := m.verifiedResourceRecordTx(ctx, tx, id); err != nil {
		return Resource{}, err
	}
	query := `SELECT ` + resourceColumns + ` FROM m2_resources r JOIN m1_upload_intakes i ON i.id = r.id WHERE r.id = ? AND r.status = 'active' AND i.status = 'staged' AND i.user_id = r.owner_id AND i.artifact_expected = '1' AND i.expected_size = i.received_size`
	arguments := []interface{}{id}
	if !admin {
		query += ` AND r.owner_id = ?`
		arguments = append(arguments, actorUserID)
	}
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	resource, err := scanResource(tx.QueryRowContext(ctx, query, arguments...))
	if err == sql.ErrNoRows {
		return Resource{}, ErrNotFound
	}
	if err != nil {
		return Resource{}, ErrInternal
	}
	return resource, nil
}

type rowScanner interface {
	Scan(...interface{}) error
}

func scanResource(scanner rowScanner) (Resource, error) {
	var resource Resource
	var checksum []byte
	var deleted sql.NullInt64
	var identity sql.NullString
	var created, updated int64
	if err := scanner.Scan(&resource.ID, &resource.OwnerID, &resource.OriginalFilename, &resource.ContentType, &resource.Size, &checksum, &resource.Status, &created, &updated, &deleted, &resource.StorageKey, &resource.ArtifactID, &identity); err != nil {
		return Resource{}, err
	}
	if resource.ID <= 0 || resource.OwnerID <= 0 || resource.OriginalFilename == "" || resource.ContentType == "" || resource.Size < 0 || len(checksum) != 32 || resource.Status != ResourceStatusActive || deleted.Valid ||
		validateStorageDescriptor(resource.StorageKey, resource.ArtifactID, identity) != nil {
		return Resource{}, ErrInternal
	}
	resource.SHA256 = hex.EncodeToString(checksum)
	resource.CreatedAt = fromMicros(created)
	resource.UpdatedAt = fromMicros(updated)
	resource.ArtifactIdentity = identity.String
	return resource, nil
}

func scanResolvedResource(scanner rowScanner) (Resource, shareProjection, error) {
	var resource Resource
	var checksum []byte
	var deleted sql.NullInt64
	var identity sql.NullString
	var created, updated int64
	var share shareProjection
	if err := scanner.Scan(&resource.ID, &resource.OwnerID, &resource.OriginalFilename, &resource.ContentType, &resource.Size, &checksum, &resource.Status, &created, &updated, &deleted, &resource.StorageKey, &resource.ArtifactID, &identity,
		&share.ID, &share.ResourceID, &share.CreatorUserID, &share.TokenHMAC, &share.KeyID, &share.ExpiresAt, &share.RevokedAt, &share.CreatedAt, &share.UpdatedAt); err != nil {
		return Resource{}, shareProjection{}, err
	}
	if resource.ID <= 0 || resource.OwnerID <= 0 || resource.OriginalFilename == "" || resource.ContentType == "" || resource.Size < 0 || len(checksum) != 32 || resource.Status != ResourceStatusActive || deleted.Valid ||
		validateStorageDescriptor(resource.StorageKey, resource.ArtifactID, identity) != nil {
		return Resource{}, shareProjection{}, ErrInternal
	}
	resource.SHA256 = hex.EncodeToString(checksum)
	resource.CreatedAt = fromMicros(created)
	resource.UpdatedAt = fromMicros(updated)
	resource.ArtifactIdentity = identity.String
	return resource, share, nil
}

func validateStorageDescriptor(storageKey, artifactID string, identity sql.NullString) error {
	if _, err := validateStorageKey(storageKey); err != nil {
		return err
	}
	if _, err := validateStorageKey(artifactID); err != nil || artifactID == storageKey || !identity.Valid || !validArtifactIdentity(identity.String) {
		return ErrInvalidInput
	}
	return nil
}

type shareProjection struct {
	ID, ResourceID, CreatorUserID int64
	TokenHMAC                     []byte
	KeyID                         string
	ExpiresAt, RevokedAt          sql.NullInt64
	CreatedAt, UpdatedAt          int64
}

type auditedShareEvent struct {
	eventID int64
	record  auditRecord
}

func scanShareProjection(scanner rowScanner) (shareProjection, error) {
	var share shareProjection
	if err := scanner.Scan(&share.ID, &share.ResourceID, &share.CreatorUserID, &share.TokenHMAC, &share.KeyID, &share.ExpiresAt, &share.RevokedAt, &share.CreatedAt, &share.UpdatedAt); err != nil {
		return shareProjection{}, err
	}
	if !validShareProjection(share) {
		return shareProjection{}, ErrAuditIntegrity
	}
	return share, nil
}

func validShareProjection(share shareProjection) bool {
	if share.ID <= 0 || share.ResourceID <= 0 || share.CreatorUserID <= 0 || len(share.TokenHMAC) != 32 || share.KeyID != shareHMACKeyID ||
		share.CreatedAt <= 0 || share.UpdatedAt < share.CreatedAt || share.ExpiresAt.Valid && share.ExpiresAt.Int64 <= share.CreatedAt {
		return false
	}
	if share.RevokedAt.Valid {
		return share.RevokedAt.Int64 >= share.CreatedAt && share.UpdatedAt == share.RevokedAt.Int64
	}
	return share.UpdatedAt == share.CreatedAt
}

func (share shareProjection) metadata() Share {
	metadata := Share{ID: share.ID, ResourceID: share.ResourceID, CreatorUserID: share.CreatorUserID, CreatedAt: fromMicros(share.CreatedAt), UpdatedAt: fromMicros(share.UpdatedAt)}
	if share.ExpiresAt.Valid {
		value := fromMicros(share.ExpiresAt.Int64)
		metadata.ExpiresAt = &value
	}
	if share.RevokedAt.Valid {
		value := fromMicros(share.RevokedAt.Int64)
		metadata.RevokedAt = &value
	}
	return metadata
}

func nullableTime(value *time.Time) sql.NullInt64 {
	if value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: value.UnixMicro(), Valid: true}
}

func encodeNullableInt64(value sql.NullInt64) []byte {
	if !value.Valid {
		return []byte{0}
	}
	return append([]byte{1}, encodeInt64(value.Int64)...)
}

func (m *Manager) shareProjectionBinding(share shareProjection) []byte {
	return keyedHMAC(m.keys.Audit, "share-projection-v1",
		encodeInt64(share.ID), encodeInt64(share.ResourceID), encodeInt64(share.CreatorUserID), share.TokenHMAC, []byte(share.KeyID),
		encodeNullableInt64(share.ExpiresAt), encodeNullableInt64(share.RevokedAt), encodeInt64(share.CreatedAt), encodeInt64(share.UpdatedAt))
}

func (m *Manager) shareRevokeAuditRecord(before, after shareProjection, actorUserID int64, method AuthMethod, metadata AuditMetadata) auditRecord {
	return auditRecord{ActorUserID: &actorUserID, AuthMethod: method, Metadata: metadata, Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(before.ID, 10), Action: "share.revoke", Result: "success", Reason: "share_revoked",
		Before: map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(before)), "resource_id": before.ResourceID, "revoked_at": nil},
		After:  map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(after)), "resource_id": after.ResourceID, "revoked_at": after.RevokedAt.Int64},
	}}
}

func (m *Manager) legacyShareDisableAuditRecord(beforeRevoked bool, share shareProjection) auditRecord {
	return auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "system-share-reconciler", Source: SourceSystem}, Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(share.ID, 10), Action: "share.legacy_disable", Result: "success", Reason: "legacy_share_disabled",
		Before: map[string]interface{}{"revoked": beforeRevoked},
		After:  map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(share)), "resource_id": share.ResourceID, "revoked_at": share.RevokedAt.Int64},
	}}
}

func (m *Manager) restoreShareRevokeAuditRecord(before, after shareProjection) auditRecord {
	return auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(before.ID, 10), Action: "share.restore_revoke", Result: "success", Reason: "share_revoked",
		Before: map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(before)), "resource_id": before.ResourceID, "revoked_at": nil},
		After:  map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(after)), "resource_id": after.ResourceID, "revoked_at": after.RevokedAt.Int64},
	}}
}

func (m *Manager) shareExpireAuditRecord(before, after shareProjection) auditRecord {
	return auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "system-share-expiry", Source: SourceSystem}, Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(before.ID, 10), Action: "share.expire", Result: "success", Reason: "share_expired",
		Before: map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(before)), "resource_id": before.ResourceID, "revoked_at": nil},
		After:  map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(after)), "resource_id": after.ResourceID, "revoked_at": after.RevokedAt.Int64},
	}}
}

func (m *Manager) readShareProjectionsTx(ctx context.Context, tx *sql.Tx, resourceID int64, lock bool) ([]shareProjection, error) {
	query := `SELECT id, resource_id, creator_user_id, token_hmac, key_id, expires_at, revoked_at, created_at, updated_at FROM m2_resource_shares WHERE resource_id = ? ORDER BY id`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query, resourceID)
	if err != nil {
		return nil, ErrInternal
	}
	defer rows.Close()
	shares := make([]shareProjection, 0)
	for rows.Next() {
		share, err := scanShareProjection(rows)
		if err != nil {
			return nil, err
		}
		shares = append(shares, share)
	}
	if err := rows.Err(); err != nil {
		return nil, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return nil, ErrInternal
	}
	return shares, nil
}

func (m *Manager) readAllShareProjectionsTx(ctx context.Context, tx *sql.Tx, lock bool) ([]shareProjection, map[int64]string, error) {
	query := `SELECT s.id, s.resource_id, s.creator_user_id, s.token_hmac, s.key_id, s.expires_at, s.revoked_at, s.created_at, s.updated_at, r.status FROM m2_resource_shares s JOIN m2_resources r ON r.id = s.resource_id ORDER BY s.id`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, ErrInternal
	}
	defer rows.Close()
	shares := make([]shareProjection, 0)
	statuses := make(map[int64]string)
	for rows.Next() {
		var share shareProjection
		var status string
		if err := rows.Scan(&share.ID, &share.ResourceID, &share.CreatorUserID, &share.TokenHMAC, &share.KeyID, &share.ExpiresAt, &share.RevokedAt, &share.CreatedAt, &share.UpdatedAt, &status); err != nil {
			return nil, nil, ErrInternal
		}
		if !validShareProjection(share) || status != ResourceStatusActive && status != ResourceStatusDeleted {
			return nil, nil, ErrAuditIntegrity
		}
		shares = append(shares, share)
		statuses[share.ID] = status
	}
	if err := rows.Err(); err != nil {
		return nil, nil, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return nil, nil, ErrInternal
	}
	return shares, statuses, nil
}

type shareAuditQueryer interface {
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
}

func (m *Manager) loadShareAuditEvents(ctx context.Context, query shareAuditQueryer, shareID int64) ([]auditedShareEvent, error) {
	rows, err := query.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'share' AND target_id = ? ORDER BY event_id`, strconv.FormatInt(shareID, 10))
	if err != nil {
		return nil, ErrInternal
	}
	defer rows.Close()
	events := make([]auditedShareEvent, 0, 3)
	for rows.Next() {
		eventID, _, _, record, err := m.verifyStoredAuditEventRow(rows)
		if err != nil {
			return nil, ErrAuditIntegrity
		}
		events = append(events, auditedShareEvent{eventID: eventID, record: record})
	}
	if err := rows.Err(); err != nil {
		return nil, ErrInternal
	}
	return events, nil
}

func (m *Manager) verifyShareProjectionRecord(ctx context.Context, share shareProjection, resourceStatus string) error {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	return m.verifyShareProjectionRecordTx(ctx, tx, share, resourceStatus)
}

func (m *Manager) verifyShareProjectionRecordTx(ctx context.Context, tx *sql.Tx, share shareProjection, resourceStatus string) error {
	if !validShareProjection(share) || resourceStatus != ResourceStatusActive && resourceStatus != ResourceStatusDeleted || resourceStatus == ResourceStatusDeleted && !share.RevokedAt.Valid {
		return ErrAuditIntegrity
	}
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return err
	}
	if boundary.eventID != 0 && share.ID <= boundary.shareCutoff {
		if !share.RevokedAt.Valid {
			return ErrAuditIntegrity
		}
		return m.verifyLegacySealProjectionTx(ctx, tx)
	}
	events, err := m.loadShareAuditEvents(ctx, tx, share.ID)
	if err != nil {
		return err
	}
	return m.verifyShareProjectionEvents(share, events)
}

func (m *Manager) verifyShareProjectionEvents(share shareProjection, events []auditedShareEvent) error {
	initial := share
	initial.RevokedAt = sql.NullInt64{}
	initial.UpdatedAt = initial.CreatedAt
	initialBinding := hex.EncodeToString(m.shareProjectionBinding(initial))
	currentBinding := hex.EncodeToString(m.shareProjectionBinding(share))
	var modernCreate, legacyCreate, modernRevoke, legacyRevoke, legacyDisable int
	var createEventID, revokeEventID, disableEventID int64
	for _, event := range events {
		switch event.record.Event.Action {
		case "share.create":
			if _, modern := event.record.Event.After["binding"]; modern {
				modernCreate++
				createEventID = event.eventID
				binding, bindingOK := auditStringField(event.record.Event.After, "binding")
				createdAt, createdOK := auditIntegerField(event.record.Event.After, "created_at")
				creatorID, creatorOK := auditIntegerField(event.record.Event.After, "creator_user_id")
				resourceID, resourceOK := auditIntegerField(event.record.Event.After, "resource_id")
				expiresAt, expiresOK := auditNullableIntegerField(event.record.Event.After, "expires_at")
				if !bindingOK || binding != initialBinding || !createdOK || createdAt != share.CreatedAt || !creatorOK || creatorID != share.CreatorUserID ||
					!resourceOK || resourceID != share.ResourceID || !expiresOK || !sameNullableInt64(expiresAt, share.ExpiresAt) ||
					event.record.ActorUserID == nil || *event.record.ActorUserID != share.CreatorUserID {
					return ErrAuditIntegrity
				}
			} else {
				legacyCreate++
				createEventID = event.eventID
				resourceID, resourceOK := auditIntegerField(event.record.Event.After, "resource_id")
				expiresAt, expiresOK := auditNullableIntegerField(event.record.Event.After, "expires_at")
				if !resourceOK || resourceID != share.ResourceID || !expiresOK || !sameNullableInt64(expiresAt, share.ExpiresAt) {
					return ErrAuditIntegrity
				}
			}
		case "share.revoke", "share.restore_revoke", "share.expire":
			if _, modern := event.record.Event.After["binding"]; modern {
				modernRevoke++
				revokeEventID = event.eventID
				beforeBinding, beforeOK := auditStringField(event.record.Event.Before, "binding")
				afterBinding, afterOK := auditStringField(event.record.Event.After, "binding")
				beforeResourceID, beforeResourceOK := auditIntegerField(event.record.Event.Before, "resource_id")
				afterResourceID, afterResourceOK := auditIntegerField(event.record.Event.After, "resource_id")
				beforeRevoked, beforeRevokedOK := auditNullableIntegerField(event.record.Event.Before, "revoked_at")
				afterRevoked, afterRevokedOK := auditIntegerField(event.record.Event.After, "revoked_at")
				if !beforeOK || beforeBinding != initialBinding || !afterOK || afterBinding != currentBinding ||
					!beforeResourceOK || beforeResourceID != share.ResourceID || !afterResourceOK || afterResourceID != share.ResourceID ||
					!beforeRevokedOK || beforeRevoked != nil || !afterRevokedOK || !share.RevokedAt.Valid || afterRevoked != share.RevokedAt.Int64 {
					return ErrAuditIntegrity
				}
			} else {
				legacyRevoke++
				revokeEventID = event.eventID
				beforeResourceID, beforeOK := auditIntegerField(event.record.Event.Before, "resource_id")
				afterResourceID, afterOK := auditIntegerField(event.record.Event.After, "resource_id")
				if !beforeOK || beforeResourceID != share.ResourceID || !afterOK || afterResourceID != share.ResourceID {
					return ErrAuditIntegrity
				}
			}
		case "share.legacy_disable":
			legacyDisable++
			disableEventID = event.eventID
			binding, bindingOK := auditStringField(event.record.Event.After, "binding")
			resourceID, resourceOK := auditIntegerField(event.record.Event.After, "resource_id")
			revokedAt, revokedOK := auditIntegerField(event.record.Event.After, "revoked_at")
			if !bindingOK || binding != currentBinding || !resourceOK || resourceID != share.ResourceID || !revokedOK || !share.RevokedAt.Valid || revokedAt != share.RevokedAt.Int64 ||
				event.record.ActorUserID != nil || event.record.AuthMethod != AuthMethodSystem || event.record.Metadata.Source != SourceSystem || event.record.Metadata.RequestID != "system-share-reconciler" {
				return ErrAuditIntegrity
			}
		default:
			return ErrAuditIntegrity
		}
	}
	if modernCreate == 1 && legacyCreate == 0 {
		if legacyRevoke != 0 || legacyDisable != 0 || modernRevoke > 1 || modernRevoke == 1 != share.RevokedAt.Valid || modernRevoke == 1 && revokeEventID <= createEventID {
			return ErrAuditIntegrity
		}
		return nil
	}
	if legacyCreate == 1 && modernCreate == 0 {
		if modernRevoke != 0 || legacyRevoke > 1 || legacyDisable != 1 || !share.RevokedAt.Valid || legacyRevoke == 1 && revokeEventID <= createEventID || disableEventID <= createEventID || legacyRevoke == 1 && disableEventID <= revokeEventID {
			return ErrAuditIntegrity
		}
		return nil
	}
	return ErrAuditIntegrity
}

func sameNullableInt64(value *int64, stored sql.NullInt64) bool {
	return value == nil && !stored.Valid || value != nil && stored.Valid && *value == stored.Int64
}

func legacyShareNeedsDisable(events []auditedShareEvent) (bool, error) {
	var modernCreate, legacyCreate, disable int
	for _, event := range events {
		switch event.record.Event.Action {
		case "share.create":
			if _, modern := event.record.Event.After["binding"]; modern {
				modernCreate++
			} else {
				legacyCreate++
			}
		case "share.revoke", "share.restore_revoke", "share.expire":
		case "share.legacy_disable":
			disable++
		default:
			return false, ErrAuditIntegrity
		}
	}
	if modernCreate == 1 && legacyCreate == 0 && disable == 0 {
		return false, nil
	}
	if legacyCreate == 1 && modernCreate == 0 && disable <= 1 {
		return disable == 0, nil
	}
	return false, ErrAuditIntegrity
}

func (m *Manager) reconcileLegacySharesTx(ctx context.Context, tx *sql.Tx) error {
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return err
	}
	if boundary.eventID != 0 {
		if err := m.verifyLegacySealProjectionTx(ctx, tx); err != nil {
			return err
		}
	}
	shares, statuses, err := m.readAllShareProjectionsTx(ctx, tx, true)
	if err != nil {
		return err
	}
	for _, share := range shares {
		if boundary.eventID != 0 && share.ID <= boundary.shareCutoff {
			if !share.RevokedAt.Valid {
				return ErrAuditIntegrity
			}
			continue
		}
		events, err := m.loadShareAuditEvents(ctx, tx, share.ID)
		if err != nil {
			return err
		}
		needsDisable, err := legacyShareNeedsDisable(events)
		if err != nil {
			return err
		}
		if !needsDisable {
			if err := m.verifyShareProjectionEvents(share, events); err != nil {
				return err
			}
			if statuses[share.ID] == ResourceStatusDeleted && !share.RevokedAt.Valid {
				return ErrAuditIntegrity
			}
			continue
		}
		wasRevoked := share.RevokedAt.Valid
		if !wasRevoked {
			now := m.now().UnixMicro()
			if now < share.CreatedAt {
				return ErrAuditIntegrity
			}
			share.RevokedAt = sql.NullInt64{Int64: now, Valid: true}
			share.UpdatedAt = now
			result, err := tx.ExecContext(ctx, `UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, now, now, share.ID)
			if err != nil {
				return ErrInternal
			}
			if changed, err := result.RowsAffected(); err != nil || changed != 1 {
				return ErrAuditIntegrity
			}
		}
		if err := m.appendAuditTx(ctx, tx, m.now(), m.legacyShareDisableAuditRecord(wasRevoked, share)); err != nil {
			return err
		}
		events, err = m.loadShareAuditEvents(ctx, tx, share.ID)
		if err != nil {
			return err
		}
		if err := m.verifyShareProjectionEvents(share, events); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) verifyShareProjectionTx(ctx context.Context, tx *sql.Tx) error {
	shares, statuses, err := m.readAllShareProjectionsTx(ctx, tx, false)
	if err != nil {
		return err
	}
	ids := make(map[int64]struct{}, len(shares))
	for _, share := range shares {
		ids[share.ID] = struct{}{}
		if err := m.verifyShareProjectionRecordTx(ctx, tx, share, statuses[share.ID]); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT target_id FROM m1_audit_events WHERE target_type = 'share'`)
	if err != nil {
		return ErrInternal
	}
	defer rows.Close()
	for rows.Next() {
		var targetID string
		if err := rows.Scan(&targetID); err != nil {
			return ErrInternal
		}
		id, err := strconv.ParseInt(targetID, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != targetID {
			return ErrAuditIntegrity
		}
		if _, exists := ids[id]; !exists {
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	return nil
}

func (m *Manager) beginRestore(ctx context.Context) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	if err := m.lockAuditAppendTx(ctx, tx); err != nil {
		return err
	}
	var begins, finalizes int64
	if err := tx.QueryRowContext(ctx, `SELECT
		SUM(CASE WHEN action = 'operator.restore_begin' THEN 1 ELSE 0 END),
		SUM(CASE WHEN action = 'operator.restore_finalize' THEN 1 ELSE 0 END)
		FROM m1_audit_events`).Scan(&begins, &finalizes); err != nil || begins < finalizes || begins > finalizes+1 {
		return ErrAuditIntegrity
	}
	if begins == finalizes+1 {
		return nil
	}
	if err := m.reconcileResourcesTx(ctx, tx, false); err != nil {
		return err
	}
	now := m.now()
	if now.IsZero() {
		return ErrInvalidInput
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
		TargetType: "install", TargetID: "1", Action: "operator.restore_begin", Result: "success", Reason: "restored_operation_started",
	}}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) finalizeRestore(ctx context.Context) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	if err := m.lockAuditAppendTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyCurrentRestoreArtifactsTx(ctx, tx); err != nil {
		return err
	}
	shares, statuses, err := m.readAllShareProjectionsTx(ctx, tx, true)
	if err != nil {
		return err
	}
	now := m.now()
	if now.IsZero() {
		return ErrInvalidInput
	}
	nowMicros := now.UnixMicro()
	var anonymousSessionsDeleted, sessionsRevoked, tokensRevoked, sharesRevoked int64
	var sessionCutoff, tokenCutoff int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM m1_sessions`).Scan(&sessionCutoff); err != nil || sessionCutoff < 0 {
		return ErrInternal
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM m1_api_tokens`).Scan(&tokenCutoff); err != nil || tokenCutoff < 0 {
		return ErrInternal
	}
	for _, share := range shares {
		if err := m.verifyShareProjectionRecordTx(ctx, tx, share, statuses[share.ID]); err != nil {
			return err
		}
		if share.RevokedAt.Valid {
			continue
		}
		if nowMicros < share.CreatedAt {
			return ErrAuditIntegrity
		}
		after := share
		after.RevokedAt = sql.NullInt64{Int64: nowMicros, Valid: true}
		after.UpdatedAt = nowMicros
		result, err := tx.ExecContext(ctx, `UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, nowMicros, nowMicros, share.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		if err := m.appendAuditTx(ctx, tx, now, m.restoreShareRevokeAuditRecord(share, after)); err != nil {
			return err
		}
		sharesRevoked++
	}
	deleteAnonymous, err := tx.ExecContext(ctx, `DELETE FROM m1_sessions WHERE user_id IS NULL`)
	if err != nil {
		return ErrInternal
	}
	if anonymousSessionsDeleted, err = deleteAnonymous.RowsAffected(); err != nil || anonymousSessionsDeleted < 0 {
		return ErrInternal
	}
	for _, target := range []struct {
		table string
		count *int64
	}{
		{table: "m1_sessions", count: &sessionsRevoked},
		{table: "m1_api_tokens", count: &tokensRevoked},
	} {
		predicate := `revoked_at IS NULL`
		if target.table == "m1_sessions" {
			predicate += ` AND user_id IS NOT NULL`
		}
		result, err := tx.ExecContext(ctx, `UPDATE `+target.table+` SET revoked_at = ? WHERE `+predicate, nowMicros)
		if err != nil {
			return ErrInternal
		}
		changed, err := result.RowsAffected()
		if err != nil || changed < 0 {
			return ErrInternal
		}
		*target.count = changed
	}
	var epoch int64
	if err := tx.QueryRowContext(ctx, `SELECT global_epoch FROM m1_install_state WHERE id = 1`).Scan(&epoch); err != nil || epoch < 0 || epoch == int64(^uint64(0)>>1) {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_install_state SET global_epoch = global_epoch + 1, updated_at = ? WHERE id = 1 AND global_epoch = ?`, nowMicros, epoch)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	sessionProjection, sessionCount, err := m.restoreSessionProjectionTx(ctx, tx, sessionCutoff)
	if err != nil {
		return err
	}
	tokenProjection, tokenCount, err := m.restoreTokenProjectionTx(ctx, tx, tokenCutoff)
	if err != nil {
		return err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
		TargetType: "install", TargetID: "1", Action: "operator.restore_finalize", Result: "success", Reason: "restored_credentials_invalidated",
		Before: map[string]interface{}{"global_epoch": epoch}, After: map[string]interface{}{
			"anonymous_login_id_cutoff": sessionCutoff, "anonymous_login_rows_deleted": anonymousSessionsDeleted,
			"api_id_cutoff": tokenCutoff, "api_projection": tokenProjection, "api_rows_bound": tokenCount, "api_rows_revoked": tokensRevoked,
			"global_epoch": epoch + 1, "login_id_cutoff": sessionCutoff, "login_projection": sessionProjection,
			"login_rows_bound": sessionCount, "login_rows_revoked": sessionsRevoked, "share_rows_revoked": sharesRevoked,
		},
	}}); err != nil {
		return err
	}
	if err := tx.Commit(); err == nil {
		return nil
	}
	_ = tx.Rollback()
	verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := m.verifyAuditChain(verificationCtx, false); err == nil {
		return nil
	}
	return ErrInternal
}

type restoreProjectionQueryer interface {
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
}

func (m *Manager) restoreSessionProjectionTx(ctx context.Context, query restoreProjectionQueryer, cutoff int64) (string, int64, error) {
	rows, err := query.QueryContext(ctx, `SELECT id, lookup_id, secret_hmac, csrf_hmac, user_id, revoked_at, auth_version, global_epoch, created_at FROM m1_sessions WHERE user_id IS NOT NULL AND id <= ? ORDER BY id`, cutoff)
	if err != nil {
		return "", 0, ErrInternal
	}
	defer rows.Close()
	mac := hmac.New(sha256.New, m.keys.Audit.Material)
	writeMACPart(mac, []byte("gfp-authn-v1"))
	writeMACPart(mac, []byte(m.keys.Audit.ID))
	writeMACPart(mac, []byte("restore-session-projection-v1"))
	writeMACPart(mac, encodeInt64(cutoff))
	var count int64
	for rows.Next() {
		var id, userID, authVersion, epoch, created int64
		var lookup, secretMAC, csrfMAC []byte
		var revoked sql.NullInt64
		if err := rows.Scan(&id, &lookup, &secretMAC, &csrfMAC, &userID, &revoked, &authVersion, &epoch, &created); err != nil ||
			id <= 0 || len(lookup) != lookupLength || len(secretMAC) != sha256.Size || len(csrfMAC) != sha256.Size || userID <= 0 ||
			!revoked.Valid || revoked.Int64 <= 0 || authVersion <= 0 || epoch < 0 || created <= 0 {
			return "", 0, ErrAuditIntegrity
		}
		writeMACPart(mac, encodeInt64(id))
		writeMACPart(mac, lookup)
		writeMACPart(mac, secretMAC)
		writeMACPart(mac, csrfMAC)
		writeMACPart(mac, encodeInt64(userID))
		writeMACPart(mac, encodeInt64(revoked.Int64))
		writeMACPart(mac, encodeInt64(authVersion))
		writeMACPart(mac, encodeInt64(epoch))
		writeMACPart(mac, encodeInt64(created))
		count++
	}
	if err := rows.Err(); err != nil {
		return "", 0, ErrInternal
	}
	return hex.EncodeToString(mac.Sum(nil)), count, nil
}

func (m *Manager) restoreTokenProjectionTx(ctx context.Context, query restoreProjectionQueryer, cutoff int64) (string, int64, error) {
	rows, err := query.QueryContext(ctx, `SELECT id, lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, revoked_at, last_used_at, created_at FROM m1_api_tokens WHERE id <= ? ORDER BY id`, cutoff)
	if err != nil {
		return "", 0, ErrInternal
	}
	defer rows.Close()
	mac := hmac.New(sha256.New, m.keys.Audit.Material)
	writeMACPart(mac, []byte("gfp-authn-v1"))
	writeMACPart(mac, []byte(m.keys.Audit.ID))
	writeMACPart(mac, []byte("restore-api-projection-v1"))
	writeMACPart(mac, encodeInt64(cutoff))
	var count int64
	for rows.Next() {
		var id, userID, authVersion, created int64
		var lookup, secretMAC []byte
		var keyID, name, scopes string
		var expires, revoked, lastUsed sql.NullInt64
		if err := rows.Scan(&id, &lookup, &secretMAC, &keyID, &userID, &authVersion, &name, &scopes, &expires, &revoked, &lastUsed, &created); err != nil ||
			id <= 0 || len(lookup) != lookupLength || len(secretMAC) != sha256.Size || !validKeyID(keyID) || userID <= 0 || authVersion <= 0 || name == "" || scopes == "" ||
			!revoked.Valid || revoked.Int64 <= 0 || created <= 0 || lastUsed.Valid && lastUsed.Int64 <= created {
			return "", 0, ErrAuditIntegrity
		}
		writeMACPart(mac, encodeInt64(id))
		writeMACPart(mac, lookup)
		writeMACPart(mac, secretMAC)
		writeMACPart(mac, []byte(keyID))
		writeMACPart(mac, encodeInt64(userID))
		writeMACPart(mac, encodeInt64(authVersion))
		writeMACPart(mac, []byte(name))
		writeMACPart(mac, []byte(scopes))
		writeNullableProjectionInt(mac, expires)
		writeMACPart(mac, encodeInt64(revoked.Int64))
		writeNullableProjectionInt(mac, lastUsed)
		writeMACPart(mac, encodeInt64(created))
		count++
	}
	if err := rows.Err(); err != nil {
		return "", 0, ErrInternal
	}
	return hex.EncodeToString(mac.Sum(nil)), count, nil
}

func writeNullableProjectionInt(mac hash.Hash, value sql.NullInt64) {
	if !value.Valid {
		writeMACPart(mac, nil)
		return
	}
	writeMACPart(mac, encodeInt64(value.Int64))
}

func parseShareToken(token string) ([]byte, error) {
	if len(token) != len(sharePrefix)+43 || token[:len(sharePrefix)] != sharePrefix {
		return nil, ErrInvalidCredentials
	}
	encoded := token[len(sharePrefix):]
	secret, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(secret) != secretLength || base64.RawURLEncoding.EncodeToString(secret) != encoded {
		return nil, ErrInvalidCredentials
	}
	return secret, nil
}

func (m *Manager) shareTokenHMAC(secret []byte) []byte {
	key := HMACKey{ID: shareHMACKeyID, Material: m.shareHMACKey}
	return keyedHMAC(key, "resource-share-token", secret)
}

func nullableTimeMicros(value *time.Time) interface{} {
	if value == nil {
		return nil
	}
	return value.UnixMicro()
}
