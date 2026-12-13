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
	sharePrefix                 = "gfs_v1_"
	shareHMACKeyID              = "share-hmac-v1"
	maxResourcePageSize         = 100
	maxCurrentResourceShares    = 32
	maxHistoricalResourceShares = 1000
	resourceBindingVersion      = 1
	recycleRetention            = 30 * 24 * time.Hour
)

const resourceColumns = `r.id, r.owner_id, i.original_filename, i.content_type, i.received_size, i.content_sha256, r.status, r.created_at, r.updated_at, r.deleted_at, i.storage_key, i.artifact_id, i.artifact_identity`

// ReconcileResources verifies the one-to-one committed projection and rejects
// legacy staged metadata that lacks a versioned Resource binding. It is
// idempotent and must complete before the HTTP listener opens.
func (m *Manager) ReconcileResources(ctx context.Context) error {
	return m.reconcileResources(ctx)
}

func (m *Manager) reconcileResources(ctx context.Context) error {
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
	if err := m.reconcileResourcesTx(ctx, tx); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) reconcileResourcesTx(ctx context.Context, tx *sql.Tx) error {
	query := `SELECT i.id, i.user_id, i.storage_key, i.artifact_id, i.expected_size, i.received_size, i.content_sha256, i.created_at, CASE WHEN i.artifact_expected = '1' THEN 1 ELSE 0 END
FROM m1_upload_intakes i
LEFT JOIN m2_resources r ON r.id = i.id
WHERE i.status = 'staged' AND r.id IS NULL
ORDER BY i.id`
	derivativeActive, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if derivativeActive {
		query = `SELECT i.id, i.user_id, i.storage_key, i.artifact_id, i.expected_size, i.received_size, i.content_sha256, i.created_at, CASE WHEN i.artifact_expected = '1' THEN 1 ELSE 0 END
FROM m1_upload_intakes i
LEFT JOIN m2_resources r ON r.id = i.id
LEFT JOIN m4_blobs b ON b.id = i.id
LEFT JOIN resource_derivatives d ON d.blob_id = b.id
WHERE i.status = 'staged' AND r.id IS NULL AND d.id IS NULL
ORDER BY i.id`
	}
	rows, err := tx.QueryContext(ctx, query)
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
		// Filename and MIME were not authenticated by the legacy intake audit.
		// Never turn those database values into trusted Resource metadata online.
		return ErrAuditIntegrity
	}
	var missing, unexplained int64
	missingQuery := `SELECT COUNT(*) FROM m1_upload_intakes i LEFT JOIN m2_resources r ON r.id = i.id WHERE i.status = 'staged' AND r.id IS NULL`
	if derivativeActive {
		missingQuery = `SELECT COUNT(*) FROM m1_upload_intakes i LEFT JOIN m2_resources r ON r.id = i.id LEFT JOIN m4_blobs b ON b.id = i.id LEFT JOIN resource_derivatives d ON d.blob_id = b.id WHERE i.status = 'staged' AND r.id IS NULL AND d.id IS NULL`
	}
	if err := tx.QueryRowContext(ctx, missingQuery).Scan(&missing); err != nil {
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
	if err := m.verifyCommittedResourceProjectionTx(ctx, tx); err != nil {
		return err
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
	if err := m.verifyCommittedResourceProjectionTx(ctx, tx); err != nil {
		return ResourcePage{}, err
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
	legacySharesDisabled, err := m.legacyShareAuthorityDisabledTx(ctx, tx)
	if err != nil {
		return err
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return err
	}
	_, err = m.resourceTx(ctx, tx, id, validated.UserID, validated.Role == RoleAdmin, true)
	if err != nil {
		return err
	}
	before, err := m.readResourceProjectionTx(ctx, tx, id)
	if err != nil {
		return err
	}
	var contentBefore resourceV2Projection
	if contentActive {
		contentBefore, err = m.readResourceV2ProjectionTx(ctx, tx, id, before.OwnerID, true)
		if err != nil {
			return err
		}
		if now.UnixMicro() < contentBefore.UpdatedAt {
			return ErrAuditIntegrity
		}
	}
	if now.UnixMicro() < before.CreatedAt {
		return ErrAuditIntegrity
	}
	var shares []shareProjection
	if !legacySharesDisabled {
		shares, err = m.readShareProjectionsTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		for _, share := range shares {
			if err := m.verifyShareProjectionRecordTx(ctx, tx, share, ResourceStatusActive); err != nil {
				return err
			}
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE m2_resources SET status = 'deleted', deleted_at = ?, updated_at = ? WHERE id = ? AND status = 'active' AND deleted_at IS NULL`, now.UnixMicro(), now.UnixMicro(), id)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrNotFound
	}
	if contentActive {
		result, err := tx.ExecContext(ctx, `UPDATE m4_resources SET state = 'recycled', updated_at = ?, recycled_at = ? WHERE id = ? AND legacy_m2_resource_id = ? AND owner_user_id = ? AND blob_id = ? AND state = 'active' AND recycled_at IS NULL AND created_at = ? AND updated_at = ?`,
			now.UnixMicro(), now.UnixMicro(), id, id, before.OwnerID, id, before.CreatedAt, contentBefore.UpdatedAt)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	if active, err := recyclePurgeSchemaActiveTx(ctx, tx); err != nil {
		return err
	} else if active {
		if err := m.createRecyclePurgeLedgerTx(ctx, tx, id, before.OwnerID, now); err != nil {
			return err
		}
	}
	if err := m.revokeResourcePublicationTx(ctx, tx, now, id, validated, metadata); err != nil {
		return err
	}
	if err := m.revokeResourceSharesV2Tx(ctx, tx, now, id, validated, metadata); err != nil {
		return err
	}
	after := before
	after.Status = ResourceStatusDeleted
	after.DeletedAt = sql.NullInt64{Int64: now.UnixMicro(), Valid: true}
	after.UpdatedAt = now.UnixMicro()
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
		Before: resourceTransitionAuditState(m.resourceProjectionBinding(before), ResourceStatusActive),
		After:  resourceTransitionAuditState(m.resourceProjectionBinding(after), ResourceStatusDeleted),
	}}); err != nil {
		return err
	}
	var deleteEventID int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&deleteEventID); err != nil || deleteEventID <= 0 {
		return ErrAuditIntegrity
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyShareV2AuthorityOptionalTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyCommittedResourceProjectionTx(ctx, tx); err != nil {
		return err
	}
	if contentActive {
		if projection, err := m.readResourceProjectionTx(ctx, tx, id); err != nil {
			return err
		} else if err := m.verifyContentAuthorityProjectionTx(ctx, tx, projection); err != nil {
			return err
		} else if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err == nil {
		return nil
	}
	verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	switch m.confirmDeleteResourceOutcome(verificationCtx, before, after, shares, validated, metadata, contentActive, legacySharesDisabled, deleteEventID) {
	case deleteResourceCommitted:
		return nil
	case deleteResourceRolledBack:
		return ErrInternal
	default:
		return ErrDeleteResourceUnknown
	}
}

// RestoreResource reactivates a logically deleted Resource without reviving
// any previously revoked direct Share or Publication.
func (m *Manager) RestoreResource(ctx context.Context, actor Actor, id int64, metadata AuditMetadata) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if id <= 0 {
		return ErrInvalidInput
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
	if m.dialect == migrate.MySQL {
		var lockedID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM m2_resources WHERE id = ? FOR UPDATE`, id).Scan(&lockedID); err == sql.ErrNoRows {
			return ErrNotFound
		} else if err != nil || lockedID != id {
			return ErrInternal
		}
	}
	if _, err := m.verifiedResourceRecordTx(ctx, tx, id); err != nil {
		return err
	}
	before, err := m.readResourceProjectionTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if before.OwnerID != validated.UserID && validated.Role != RoleAdmin {
		return ErrNotFound
	}
	if before.Status != ResourceStatusDeleted || !before.DeletedAt.Valid {
		return ErrNotFound
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return err
	}
	var contentBefore resourceV2Projection
	if contentActive {
		contentBefore, err = m.readResourceV2ProjectionTx(ctx, tx, id, before.OwnerID, true)
		if err != nil || contentBefore.State != "recycled" || !contentBefore.RecycledAt.Valid || contentBefore.RecycledAt.Int64 != before.DeletedAt.Int64 {
			return ErrAuditIntegrity
		}
	}
	if now.UnixMicro() < before.UpdatedAt || contentActive && now.UnixMicro() < contentBefore.UpdatedAt {
		return ErrAuditIntegrity
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyShareV2AuthorityOptionalTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyShareProjectionTx(ctx, tx); err != nil {
		return err
	}
	if active, err := recyclePurgeSchemaActiveTx(ctx, tx); err != nil {
		return err
	} else if active {
		if err := m.restoreRecycleEntryTx(ctx, tx, id, before.OwnerID); err != nil {
			return err
		}
	}
	after := before
	after.Status, after.DeletedAt, after.UpdatedAt = ResourceStatusActive, sql.NullInt64{}, now.UnixMicro()
	result, err := tx.ExecContext(ctx, `UPDATE m2_resources SET status = 'active', deleted_at = NULL, updated_at = ? WHERE id = ? AND owner_id = ? AND status = 'deleted' AND deleted_at = ? AND updated_at = ?`, after.UpdatedAt, id, before.OwnerID, before.DeletedAt.Int64, before.UpdatedAt)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	if contentActive {
		result, err = tx.ExecContext(ctx, `UPDATE m4_resources SET state = 'active', recycled_at = NULL, updated_at = ? WHERE id = ? AND legacy_m2_resource_id = ? AND owner_user_id = ? AND blob_id = ? AND state = 'recycled' AND recycled_at = ? AND updated_at = ?`, after.UpdatedAt, id, id, before.OwnerID, id, before.DeletedAt.Int64, contentBefore.UpdatedAt)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "resource", TargetID: strconv.FormatInt(id, 10), Action: "resource.restore", Result: "success", Reason: "resource_restored",
		Before: resourceTransitionAuditState(m.resourceProjectionBinding(before), ResourceStatusDeleted),
		After:  resourceTransitionAuditState(m.resourceProjectionBinding(after), ResourceStatusActive),
	}}); err != nil {
		return err
	}
	var eventID int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&eventID); err != nil || eventID <= 0 {
		return ErrAuditIntegrity
	}
	if err := m.verifyCommittedResourceProjectionTx(ctx, tx); err != nil {
		return err
	}
	if contentActive {
		if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err == nil {
		return nil
	}
	verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	check, err := m.db.BeginTx(verificationCtx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ErrRestoreResourceUnknown
	}
	defer rollback(check)
	if _, err := m.verifyAuditChainTx(verificationCtx, check, false); err != nil {
		return ErrRestoreResourceUnknown
	}
	if err := m.verifyCommittedResourceProjectionTx(verificationCtx, check); err != nil {
		return ErrRestoreResourceUnknown
	}
	current, err := m.readResourceProjectionTx(verificationCtx, check, id)
	if err != nil {
		return ErrRestoreResourceUnknown
	}
	var action string
	err = check.QueryRowContext(verificationCtx, `SELECT action FROM m1_audit_events WHERE event_id = ?`, eventID).Scan(&action)
	if err == sql.ErrNoRows && sameResourceProjection(current, before) {
		return ErrInternal
	}
	if err == nil && action == "resource.restore" && sameResourceProjection(current, after) {
		row := check.QueryRowContext(verificationCtx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, eventID)
		_, occurred, _, _, record, verifyErr := m.verifyStoredAuditEventRowAt(row)
		beforeBinding, beforeOK := auditStringField(record.Event.Before, "binding")
		afterBinding, afterOK := auditStringField(record.Event.After, "binding")
		beforeVersion, beforeVersionOK := auditIntegerField(record.Event.Before, "binding_version")
		afterVersion, afterVersionOK := auditIntegerField(record.Event.After, "binding_version")
		beforeStatus, beforeStatusOK := auditStringField(record.Event.Before, "status")
		afterStatus, afterStatusOK := auditStringField(record.Event.After, "status")
		if verifyErr == nil && occurred == now.UnixMicro() && record.ActorUserID != nil && *record.ActorUserID == validated.UserID && record.AuthMethod == validated.Method && record.Metadata == metadata && record.Event.TargetType == "resource" && record.Event.TargetID == strconv.FormatInt(id, 10) && record.Event.Action == "resource.restore" && record.Event.Reason == "resource_restored" &&
			auditExactFields(record.Event.Before, "binding", "binding_version", "status") && auditExactFields(record.Event.After, "binding", "binding_version", "status") &&
			beforeOK && beforeBinding == hex.EncodeToString(m.resourceProjectionBinding(before)) && afterOK && afterBinding == hex.EncodeToString(m.resourceProjectionBinding(after)) &&
			beforeVersionOK && beforeVersion == resourceBindingVersion && afterVersionOK && afterVersion == resourceBindingVersion && beforeStatusOK && beforeStatus == ResourceStatusDeleted && afterStatusOK && afterStatus == ResourceStatusActive {
			return nil
		}
	}
	return ErrRestoreResourceUnknown
}

func recyclePurgeSchemaActiveTx(ctx context.Context, query rowQueryer) (bool, error) {
	var count, dirty int
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(dirty), 0) FROM schema_migrations WHERE version = 13`).Scan(&count, &dirty); err != nil {
		return false, ErrInternal
	}
	if count < 0 || count > 1 || dirty < 0 || dirty > 1 {
		return false, ErrAuditIntegrity
	}
	return count == 1 && dirty == 0, nil
}

func (m *Manager) createRecyclePurgeLedgerTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64, now time.Time) error {
	recycledAt := now.UnixMicro()
	var entryState string
	err := tx.QueryRowContext(ctx, `SELECT state FROM recycle_entries WHERE resource_id = ? AND owner_user_id = ?`, resourceID, ownerID).Scan(&entryState)
	if err == sql.ErrNoRows {
		if _, err := tx.ExecContext(ctx, `INSERT INTO recycle_entries (resource_id, owner_user_id, recycled_at, purge_after, state) VALUES (?, ?, ?, ?, 'recycled')`, resourceID, ownerID, recycledAt, now.Add(recycleRetention).UnixMicro()); err != nil {
			return ErrInternal
		}
	} else if err != nil {
		return ErrInternal
	} else if entryState != "restored" {
		return ErrAuditIntegrity
	} else {
		result, err := tx.ExecContext(ctx, `UPDATE recycle_entries SET recycled_at = ?, purge_after = ?, state = 'recycled' WHERE resource_id = ? AND owner_user_id = ? AND state = 'restored'`, recycledAt, now.Add(recycleRetention).UnixMicro(), resourceID, ownerID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	targets, err := m.expectedPurgeJobTargetsTx(ctx, tx, resourceID, ownerID)
	if err != nil {
		return err
	}
	for _, target := range targets {
		var jobState string
		err = tx.QueryRowContext(ctx, `SELECT state FROM purge_jobs WHERE blob_id = ?`, target.blobID).Scan(&jobState)
		if err == sql.ErrNoRows {
			if _, err := tx.ExecContext(ctx, `INSERT INTO purge_jobs (resource_id, blob_id, state, expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256, updated_at) VALUES (?, ?, 'pending', ?, ?, ?, ?, ?, ?)`, resourceID, target.blobID, target.storageKey, target.artifactID, target.artifactIdentity, target.size, target.sha256, recycledAt); err != nil {
				return ErrInternal
			}
			continue
		}
		if err != nil || jobState != "pending" {
			return ErrAuditIntegrity
		}
		result, err := tx.ExecContext(ctx, `UPDATE purge_jobs SET resource_id = ?, state = 'pending', claim_id = NULL, claim_expires_at = NULL, expected_storage_key = ?, expected_artifact_id = ?, expected_artifact_identity = ?, expected_size = ?, expected_sha256 = ?, updated_at = ? WHERE blob_id = ? AND state = 'pending' AND claim_id IS NULL AND claim_expires_at IS NULL`, resourceID, target.storageKey, target.artifactID, target.artifactIdentity, target.size, target.sha256, recycledAt, target.blobID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	jobs, err := m.recyclePurgeJobsTx(ctx, tx, resourceID)
	if err != nil {
		return err
	}
	return m.verifyPurgeJobInventoryTx(ctx, tx, resourceID, ownerID, jobs)
}

type deleteResourceOutcome uint8

const (
	deleteResourceUnknown deleteResourceOutcome = iota
	deleteResourceRolledBack
	deleteResourceCommitted
)

func (m *Manager) confirmDeleteResourceOutcome(ctx context.Context, before, after resourceProjection, shares []shareProjection, actor validatedActor, metadata AuditMetadata, contentActive, legacySharesDisabled bool, deleteEventID int64) deleteResourceOutcome {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return deleteResourceUnknown
	}
	defer rollback(tx)
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return deleteResourceUnknown
	}
	if err := m.verifyCommittedResourceProjectionTx(ctx, tx); err != nil {
		return deleteResourceUnknown
	}
	if err := m.verifyShareProjectionTx(ctx, tx); err != nil {
		return deleteResourceUnknown
	}
	durableContent, err := contentSchemaCleanTx(ctx, tx)
	if err != nil || durableContent != contentActive {
		return deleteResourceUnknown
	}
	durable, err := m.readResourceProjectionTx(ctx, tx, before.ResourceID)
	if err != nil {
		return deleteResourceUnknown
	}
	if contentActive {
		if err := m.verifyContentAuthorityProjectionTx(ctx, tx, durable); err != nil {
			return deleteResourceUnknown
		}
	}
	var durableShares []shareProjection
	if !legacySharesDisabled {
		durableShares, err = m.readShareProjectionsTx(ctx, tx, before.ResourceID, false)
		if err != nil {
			return deleteResourceUnknown
		}
	}
	var matchingEvent int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE event_id = ?`, deleteEventID).Scan(&matchingEvent); err != nil {
		return deleteResourceUnknown
	}
	if sameResourceProjection(durable, before) && sameShareProjections(durableShares, shares) && matchingEvent == 0 {
		return deleteResourceRolledBack
	}
	expectedShares := deletedShareProjections(shares, after.DeletedAt.Int64)
	if !sameResourceProjection(durable, after) || !sameShareProjections(durableShares, expectedShares) || matchingEvent != 1 {
		return deleteResourceUnknown
	}
	resourceEventID, err := m.verifyDeleteResourceCommitAuditTx(ctx, tx, before, after, actor, metadata, deleteEventID)
	if err != nil {
		return deleteResourceUnknown
	}
	if err := m.verifyDeleteShareCommitAuditsTx(ctx, tx, shares, expectedShares, actor, metadata, after.DeletedAt.Int64, resourceEventID); err != nil {
		return deleteResourceUnknown
	}
	return deleteResourceCommitted
}

func deletedShareProjections(shares []shareProjection, deletedAt int64) []shareProjection {
	deleted := append([]shareProjection(nil), shares...)
	for index := range deleted {
		if deleted[index].RevokedAt.Valid {
			continue
		}
		deleted[index].RevokedAt = sql.NullInt64{Int64: deletedAt, Valid: true}
		deleted[index].UpdatedAt = deletedAt
	}
	return deleted
}

func sameResourceProjection(left, right resourceProjection) bool {
	return left.ResourceID == right.ResourceID && left.IntakeOwnerID == right.IntakeOwnerID && left.OwnerID == right.OwnerID &&
		left.OriginalFilename == right.OriginalFilename && left.ContentType == right.ContentType && left.StorageKey == right.StorageKey &&
		left.ArtifactID == right.ArtifactID && left.ArtifactIdentity == right.ArtifactIdentity && left.ExpectedSize == right.ExpectedSize &&
		left.ReceivedSize == right.ReceivedSize && hmac.Equal(left.SHA256, right.SHA256) && left.IntakeStatus == right.IntakeStatus &&
		left.Status == right.Status && left.ArtifactExpected == right.ArtifactExpected && left.CreatedAt == right.CreatedAt &&
		left.UpdatedAt == right.UpdatedAt && left.DeletedAt == right.DeletedAt && left.BindingVersion == right.BindingVersion
}

func sameShareProjections(left, right []shareProjection) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].ID != right[index].ID || left[index].ResourceID != right[index].ResourceID ||
			left[index].CreatorUserID != right[index].CreatorUserID || !hmac.Equal(left[index].TokenHMAC, right[index].TokenHMAC) ||
			left[index].KeyID != right[index].KeyID || left[index].ExpiresAt != right[index].ExpiresAt ||
			left[index].RevokedAt != right[index].RevokedAt || left[index].CreatedAt != right[index].CreatedAt ||
			left[index].UpdatedAt != right[index].UpdatedAt {
			return false
		}
	}
	return true
}

func (m *Manager) verifyDeleteResourceCommitAuditTx(ctx context.Context, tx *sql.Tx, before, after resourceProjection, actor validatedActor, metadata AuditMetadata, deleteEventID int64) (int64, error) {
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, deleteEventID)
	eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	beforeBinding, beforeBindingOK := auditStringField(record.Event.Before, "binding")
	beforeVersion, beforeVersionOK := auditIntegerField(record.Event.Before, "binding_version")
	beforeStatus, beforeStatusOK := auditStringField(record.Event.Before, "status")
	afterBinding, afterBindingOK := auditStringField(record.Event.After, "binding")
	afterVersion, afterVersionOK := auditIntegerField(record.Event.After, "binding_version")
	afterStatus, afterStatusOK := auditStringField(record.Event.After, "status")
	if err != nil || eventID != deleteEventID || occurred != after.DeletedAt.Int64 || record.ActorUserID == nil || *record.ActorUserID != actor.UserID ||
		record.AuthMethod != actor.Method || record.Metadata != metadata || record.Event.TargetType != "resource" ||
		record.Event.TargetID != strconv.FormatInt(before.ResourceID, 10) || record.Event.Action != "resource.delete" ||
		record.Event.Result != "success" || record.Event.Reason != "resource_deleted" ||
		!auditExactFields(record.Event.Before, "binding", "binding_version", "status") ||
		!auditExactFields(record.Event.After, "binding", "binding_version", "status") ||
		!beforeBindingOK || beforeBinding != hex.EncodeToString(m.resourceProjectionBinding(before)) ||
		!beforeVersionOK || beforeVersion != resourceBindingVersion || !beforeStatusOK || beforeStatus != ResourceStatusActive ||
		!afterBindingOK || afterBinding != hex.EncodeToString(m.resourceProjectionBinding(after)) ||
		!afterVersionOK || afterVersion != resourceBindingVersion || !afterStatusOK || afterStatus != ResourceStatusDeleted {
		return 0, ErrAuditIntegrity
	}
	return eventID, nil
}

func (m *Manager) verifyDeleteShareCommitAuditsTx(ctx context.Context, tx *sql.Tx, before, after []shareProjection, actor validatedActor, metadata AuditMetadata, deletedAt, resourceEventID int64) error {
	lastRevokeEventID := int64(0)
	for index := range before {
		if before[index].RevokedAt.Valid {
			continue
		}
		events, err := m.loadShareAuditEvents(ctx, tx, before[index].ID)
		if err != nil {
			return err
		}
		matches := 0
		for _, event := range events {
			if event.record.Event.Action != "share.revoke" {
				continue
			}
			matches++
			if event.occurred != deletedAt || event.record.ActorUserID == nil || *event.record.ActorUserID != actor.UserID ||
				event.record.AuthMethod != actor.Method || event.record.Metadata != metadata || event.eventID >= resourceEventID {
				return ErrAuditIntegrity
			}
			if event.eventID > lastRevokeEventID {
				lastRevokeEventID = event.eventID
			}
		}
		if matches != 1 || !after[index].RevokedAt.Valid || after[index].RevokedAt.Int64 != deletedAt {
			return ErrAuditIntegrity
		}
	}
	if lastRevokeEventID != 0 && resourceEventID != lastRevokeEventID+1 {
		return ErrAuditIntegrity
	}
	return nil
}

// ListShares returns current and historical share metadata in descending ID
// order. beforeID is an exclusive cursor; zero starts at the newest share.
func (m *Manager) ListShares(ctx context.Context, actor Actor, resourceID, beforeID int64, limit int) (SharePage, error) {
	if err := validateContext(ctx); err != nil {
		return SharePage{}, err
	}
	if resourceID <= 0 || beforeID < 0 || limit < 1 || limit > maxResourcePageSize {
		return SharePage{}, fmt.Errorf("%w: invalid share page", ErrInvalidInput)
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SharePage{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return SharePage{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if disabled, err := m.legacyShareAuthorityDisabledTx(ctx, tx); err != nil {
		return SharePage{}, err
	} else if disabled {
		return SharePage{}, ErrNotFound
	}
	_, err = m.resourceTx(ctx, tx, resourceID, validated.UserID, validated.Role == RoleAdmin, false)
	if err != nil {
		return SharePage{}, err
	}
	query := `SELECT id, resource_id, creator_user_id, token_hmac, key_id, expires_at, revoked_at, created_at, updated_at FROM m2_resource_shares WHERE resource_id = ?`
	arguments := []interface{}{resourceID}
	if beforeID > 0 {
		query += ` AND id < ?`
		arguments = append(arguments, beforeID)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	arguments = append(arguments, limit+1)
	rows, err := tx.QueryContext(ctx, query, arguments...)
	if err != nil {
		return SharePage{}, ErrInternal
	}
	defer rows.Close()
	projections := make([]shareProjection, 0, limit+1)
	for rows.Next() {
		projection, err := scanShareProjection(rows)
		if err != nil {
			return SharePage{}, err
		}
		projections = append(projections, projection)
	}
	if err := rows.Err(); err != nil {
		return SharePage{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return SharePage{}, ErrInternal
	}
	for _, projection := range projections {
		if err := m.verifyShareProjectionRecordTx(ctx, tx, projection, ResourceStatusActive); err != nil {
			return SharePage{}, err
		}
	}
	page := SharePage{Shares: make([]Share, 0, min(len(projections), limit))}
	for _, projection := range projections[:min(len(projections), limit)] {
		page.Shares = append(page.Shares, projection.metadata())
	}
	if len(projections) > limit {
		page.HasMore = true
		page.NextBeforeID = page.Shares[len(page.Shares)-1].ID
	}
	return page, nil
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
	requirements := actorRequirements{sessionOnly: true}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return ShareCredentials{}, err
	}
	if p1Active {
		requirements.capability = CapabilityCreatePrivateShare
	}
	validated, err := m.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return ShareCredentials{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if disabled, err := m.legacyShareAuthorityDisabledTx(ctx, tx); err != nil {
		return ShareCredentials{}, err
	} else if disabled {
		return ShareCredentials{}, ErrNotFound
	}
	if m.dialect == migrate.SQLite {
		// SQLite has no row-level SELECT FOR UPDATE. This no-op write obtains its
		// database writer lock before the Resource lock/check and Share counts.
		if _, err := tx.ExecContext(ctx, `UPDATE m2_resources SET updated_at = updated_at WHERE id = ? AND status = 'active'`, resourceID); err != nil {
			return ShareCredentials{}, ErrInternal
		}
	}
	_, err = m.resourceTx(ctx, tx, resourceID, validated.UserID, validated.Role == RoleAdmin, true)
	if err != nil {
		return ShareCredentials{}, err
	}
	shares, err := m.readShareCapacityProjectionsTx(ctx, tx, resourceID)
	if err != nil {
		return ShareCredentials{}, err
	}
	current := 0
	for _, share := range shares {
		if !share.RevokedAt.Valid && (!share.ExpiresAt.Valid || share.ExpiresAt.Int64 > now.UnixMicro()) {
			current++
		}
	}
	if len(shares) >= maxHistoricalResourceShares || current >= maxCurrentResourceShares {
		return ShareCredentials{}, ErrShareCapacity
	}
	secret, err := m.randomBytes(secretLength)
	if err != nil {
		return ShareCredentials{}, err
	}
	token := sharePrefix + base64.RawURLEncoding.EncodeToString(secret)
	mac := m.shareTokenHMAC(secret)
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
	if disabled, err := m.legacyShareAuthorityDisabledTx(ctx, tx); err != nil {
		return err
	} else if disabled {
		return ErrNotFound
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
// guesses are deliberately not audited. A revocation commit blocks requests
// that begin authorization afterward; callers that already received Resource
// authorization may finish their in-flight download without a cancellation
// lease.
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
	query := `SELECT ` + resourceColumns + `, s.id, s.resource_id, s.creator_user_id, s.token_hmac, s.key_id, s.expires_at, s.revoked_at, s.created_at, s.updated_at FROM m2_resource_shares s JOIN m2_resources r ON r.id = s.resource_id JOIN m1_upload_intakes i ON i.id = r.id WHERE s.token_hmac = ? AND s.key_id = ?`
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
	if disabled, err := m.legacyShareAuthorityDisabledTx(ctx, tx); err != nil {
		return Resource{}, err
	} else if disabled {
		return Resource{}, ErrNotFound
	}
	row := tx.QueryRowContext(ctx, query, mac, shareHMACKeyID)
	resource, share, err := scanResolvedResource(row)
	if err == sql.ErrNoRows {
		return Resource{}, ErrNotFound
	}
	if err != nil {
		return Resource{}, ErrInternal
	}
	if err := m.verifyShareProjectionRecordTx(ctx, tx, share, resource.Status); err != nil {
		return Resource{}, err
	}
	record, err := m.verifiedResourceRecordTx(ctx, tx, resource.ID)
	if err != nil {
		return Resource{}, err
	}
	if record.ResourceID != resource.ID || record.OwnerID != resource.OwnerID || record.StorageKey != resource.StorageKey || record.ArtifactID != resource.ArtifactID || record.PriorIdentity != resource.ArtifactIdentity || record.Size != resource.Size || record.SHA256 != resource.SHA256 {
		return Resource{}, ErrAuditIntegrity
	}
	if resource.Status == ResourceStatusDeleted {
		return Resource{}, ErrNotFound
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
	if resource.ID <= 0 || resource.OwnerID <= 0 || resource.OriginalFilename == "" || resource.ContentType == "" || resource.Size < 0 || len(checksum) != 32 ||
		resource.Status != ResourceStatusActive && resource.Status != ResourceStatusDeleted || resource.Status == ResourceStatusActive && deleted.Valid || resource.Status == ResourceStatusDeleted && !deleted.Valid ||
		validateStorageDescriptor(resource.StorageKey, resource.ArtifactID, identity) != nil {
		return Resource{}, ErrAuditIntegrity
	}
	resource.SHA256 = hex.EncodeToString(checksum)
	resource.CreatedAt = fromMicros(created)
	resource.UpdatedAt = fromMicros(updated)
	resource.ArtifactIdentity = identity.String
	if deleted.Valid {
		value := fromMicros(deleted.Int64)
		resource.DeletedAt = &value
	}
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
	if resource.ID <= 0 || resource.OwnerID <= 0 || resource.OriginalFilename == "" || resource.ContentType == "" || resource.Size < 0 || len(checksum) != 32 ||
		resource.Status != ResourceStatusActive && resource.Status != ResourceStatusDeleted || resource.Status == ResourceStatusActive && deleted.Valid || resource.Status == ResourceStatusDeleted && !deleted.Valid ||
		validateStorageDescriptor(resource.StorageKey, resource.ArtifactID, identity) != nil {
		return Resource{}, shareProjection{}, ErrAuditIntegrity
	}
	resource.SHA256 = hex.EncodeToString(checksum)
	resource.CreatedAt = fromMicros(created)
	resource.UpdatedAt = fromMicros(updated)
	resource.ArtifactIdentity = identity.String
	if deleted.Valid {
		value := fromMicros(deleted.Int64)
		resource.DeletedAt = &value
	}
	return resource, share, nil
}

type resourceProjection struct {
	ResourceID, IntakeOwnerID, OwnerID int64
	OriginalFilename, ContentType      string
	StorageKey, ArtifactID             string
	ArtifactIdentity                   sql.NullString
	ExpectedSize, ReceivedSize         int64
	SHA256                             []byte
	IntakeStatus, Status               string
	ArtifactExpected                   int64
	CreatedAt, UpdatedAt               int64
	DeletedAt                          sql.NullInt64
	BindingVersion                     sql.NullInt64
}

func (m *Manager) readResourceProjectionTx(ctx context.Context, tx *sql.Tx, resourceID int64) (resourceProjection, error) {
	projection, err := m.readRawResourceProjectionTx(ctx, tx, resourceID)
	if err != nil {
		return resourceProjection{}, err
	}
	if !validResourceProjection(projection) {
		return resourceProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func (m *Manager) readRawResourceProjectionTx(ctx context.Context, tx *sql.Tx, resourceID int64) (resourceProjection, error) {
	var projection resourceProjection
	err := tx.QueryRowContext(ctx, `SELECT i.id, i.user_id, r.owner_id, i.original_filename, i.content_type, i.storage_key, i.artifact_id, i.artifact_identity, i.expected_size, i.received_size, i.content_sha256, i.status, CASE WHEN i.artifact_expected = '1' THEN 1 ELSE 0 END, r.status, r.created_at, r.updated_at, r.deleted_at, v.binding_version
		FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id LEFT JOIN m2_resource_projection_versions v ON v.resource_id = r.id WHERE r.id = ?`, resourceID).
		Scan(&projection.ResourceID, &projection.IntakeOwnerID, &projection.OwnerID, &projection.OriginalFilename, &projection.ContentType,
			&projection.StorageKey, &projection.ArtifactID, &projection.ArtifactIdentity, &projection.ExpectedSize, &projection.ReceivedSize,
			&projection.SHA256, &projection.IntakeStatus, &projection.ArtifactExpected, &projection.Status, &projection.CreatedAt,
			&projection.UpdatedAt, &projection.DeletedAt, &projection.BindingVersion)
	if err == sql.ErrNoRows {
		return resourceProjection{}, ErrNotFound
	}
	if err != nil {
		return resourceProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func (m *Manager) readLegacyResourceProjectionTx(ctx context.Context, tx *sql.Tx, resourceID int64) (resourceProjection, error) {
	var projection resourceProjection
	err := tx.QueryRowContext(ctx, `SELECT i.id, i.user_id, r.owner_id, i.original_filename, i.content_type, i.storage_key, i.artifact_id, i.artifact_identity, i.expected_size, i.received_size, i.content_sha256, i.status, CASE WHEN i.artifact_expected = '1' THEN 1 ELSE 0 END, r.status, r.created_at, r.updated_at, r.deleted_at
		FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id WHERE r.id = ?`, resourceID).
		Scan(&projection.ResourceID, &projection.IntakeOwnerID, &projection.OwnerID, &projection.OriginalFilename, &projection.ContentType,
			&projection.StorageKey, &projection.ArtifactID, &projection.ArtifactIdentity, &projection.ExpectedSize, &projection.ReceivedSize,
			&projection.SHA256, &projection.IntakeStatus, &projection.ArtifactExpected, &projection.Status, &projection.CreatedAt,
			&projection.UpdatedAt, &projection.DeletedAt)
	if err == sql.ErrNoRows {
		return resourceProjection{}, ErrNotFound
	}
	if err != nil {
		return resourceProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func validResourceProjection(projection resourceProjection) bool {
	return projection.BindingVersion.Valid && projection.BindingVersion.Int64 == resourceBindingVersion && validResourceProjectionState(projection)
}

func validResourceProjectionState(projection resourceProjection) bool {
	if projection.ResourceID <= 0 || projection.IntakeOwnerID <= 0 || projection.IntakeOwnerID != projection.OwnerID ||
		projection.OriginalFilename == "" || projection.ContentType == "" || projection.ExpectedSize < 0 || projection.ReceivedSize != projection.ExpectedSize ||
		len(projection.SHA256) != sha256.Size || projection.IntakeStatus != "staged" || projection.ArtifactExpected != 1 ||
		!projection.ArtifactIdentity.Valid || validateStorageDescriptor(projection.StorageKey, projection.ArtifactID, projection.ArtifactIdentity) != nil ||
		projection.CreatedAt <= 0 {
		return false
	}
	if projection.Status == ResourceStatusActive {
		return !projection.DeletedAt.Valid && projection.UpdatedAt >= projection.CreatedAt
	}
	return projection.Status == ResourceStatusDeleted && projection.DeletedAt.Valid && projection.DeletedAt.Int64 >= projection.CreatedAt && projection.UpdatedAt == projection.DeletedAt.Int64
}

func (projection resourceProjection) restoreRecord() intake.RestoreArtifactRecord {
	return intake.RestoreArtifactRecord{ResourceID: projection.ResourceID, OwnerID: projection.OwnerID, StorageKey: projection.StorageKey,
		ArtifactID: projection.ArtifactID, PriorIdentity: projection.ArtifactIdentity.String, Size: projection.ExpectedSize, SHA256: hex.EncodeToString(projection.SHA256)}
}

func (m *Manager) resourceProjectionBinding(projection resourceProjection) []byte {
	return keyedHMAC(m.keys.Audit, "resource-projection-v1", encodeInt64(projection.BindingVersion.Int64), encodeInt64(projection.ResourceID),
		encodeInt64(projection.OwnerID), []byte(projection.OriginalFilename), []byte(projection.ContentType), []byte(projection.StorageKey),
		[]byte(projection.ArtifactID), []byte(projection.ArtifactIdentity.String), encodeInt64(projection.ExpectedSize), encodeInt64(projection.ReceivedSize),
		projection.SHA256, []byte(projection.IntakeStatus), encodeInt64(projection.ArtifactExpected), []byte(projection.Status),
		encodeInt64(projection.CreatedAt), encodeInt64(projection.UpdatedAt), encodeNullableInt64(projection.DeletedAt))
}

func (m *Manager) legacyResourceArtifactBinding(record intake.RestoreArtifactRecord) []byte {
	return keyedHMAC(m.keys.Audit, "resource-artifact-v1", encodeInt64(record.ResourceID), encodeInt64(record.OwnerID),
		[]byte(record.StorageKey), []byte(record.ArtifactID), encodeInt64(record.Size), []byte(record.SHA256))
}

func (m *Manager) resourceArtifactBinding(record intake.RestoreArtifactRecord) []byte {
	return keyedHMAC(m.keys.Audit, "resource-artifact-v2", encodeInt64(record.ResourceID), encodeInt64(record.OwnerID),
		[]byte(record.StorageKey), []byte(record.ArtifactID), []byte(record.PriorIdentity), encodeInt64(record.Size), []byte(record.SHA256))
}

func (m *Manager) resourceCreateAuditState(projection resourceProjection) map[string]interface{} {
	return map[string]interface{}{"binding": hex.EncodeToString(m.resourceProjectionBinding(projection)), "binding_version": int64(resourceBindingVersion),
		"owner_id": projection.OwnerID, "size": projection.ExpectedSize, "sha256": hex.EncodeToString(projection.SHA256)}
}

func resourceTransitionAuditState(binding []byte, status string) map[string]interface{} {
	return map[string]interface{}{"binding": hex.EncodeToString(binding), "binding_version": int64(resourceBindingVersion), "status": status}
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
	eventID  int64
	occurred int64
	record   auditRecord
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

func (m *Manager) resourceAuthorityShareRevokeAuditRecord(before, after shareProjection) auditRecord {
	return auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: resourceAuthorityRequestID, Source: SourceCLI}, Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(before.ID, 10), Action: "share.authority_transition_revoke", Result: "success", Reason: "share_revoked",
		Before: map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(before)), "resource_id": before.ResourceID, "revoked_at": nil},
		After:  map[string]interface{}{"binding": hex.EncodeToString(m.shareProjectionBinding(after)), "resource_id": after.ResourceID, "revoked_at": after.RevokedAt.Int64},
	}}
}

func (m *Manager) resourceAuthorityShareTransitionAuditRecord(share shareProjection, disposition string) auditRecord {
	revokedAt := interface{}(nil)
	if share.RevokedAt.Valid {
		revokedAt = share.RevokedAt.Int64
	}
	return auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: resourceAuthorityRequestID, Source: SourceCLI}, Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(share.ID, 10), Action: "share.authority_transition", Result: "success", Reason: "operator_accepted_legacy_unauthenticated_metadata",
		Before: map[string]interface{}{"binding_version": nil},
		After: map[string]interface{}{
			"binding": hex.EncodeToString(m.shareProjectionBinding(share)), "credential_disposition": disposition,
			"resource_id": share.ResourceID, "revoked_at": revokedAt,
		},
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

func (m *Manager) revokeUserSharesTx(ctx context.Context, tx *sql.Tx, now time.Time, userID int64, actor validatedActor, metadata AuditMetadata) error {
	if disabled, err := m.legacyShareAuthorityDisabledTx(ctx, tx); err != nil {
		return err
	} else if disabled {
		return nil
	}
	query := `SELECT s.id, s.resource_id, s.creator_user_id, s.token_hmac, s.key_id, s.expires_at, s.revoked_at, s.created_at, s.updated_at, r.status
FROM m2_resource_shares s
JOIN m2_resources r ON r.id = s.resource_id
WHERE r.owner_id = ? AND s.revoked_at IS NULL AND (s.expires_at IS NULL OR s.expires_at > ?)
ORDER BY s.id`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query, userID, now.UnixMicro())
	if err != nil {
		return ErrInternal
	}
	type ownedShare struct {
		projection shareProjection
		status     string
	}
	shares := make([]ownedShare, 0)
	for rows.Next() {
		var share ownedShare
		if err := rows.Scan(&share.projection.ID, &share.projection.ResourceID, &share.projection.CreatorUserID, &share.projection.TokenHMAC,
			&share.projection.KeyID, &share.projection.ExpiresAt, &share.projection.RevokedAt, &share.projection.CreatedAt,
			&share.projection.UpdatedAt, &share.status); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		if !validShareProjection(share.projection) || share.status != ResourceStatusActive {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		shares = append(shares, share)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	for _, owned := range shares {
		if err := m.verifyShareProjectionRecordTx(ctx, tx, owned.projection, owned.status); err != nil {
			return err
		}
		revoked := owned.projection
		if now.UnixMicro() < revoked.CreatedAt {
			return ErrAuditIntegrity
		}
		revoked.RevokedAt = sql.NullInt64{Int64: now.UnixMicro(), Valid: true}
		revoked.UpdatedAt = now.UnixMicro()
		result, err := tx.ExecContext(ctx, `UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ? AND revoked_at IS NULL`, revoked.RevokedAt.Int64, revoked.UpdatedAt, revoked.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		if err := m.appendAuditTx(ctx, tx, now, m.shareRevokeAuditRecord(owned.projection, revoked, actor.UserID, actor.Method, metadata)); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) readShareCapacityProjectionsTx(ctx context.Context, tx *sql.Tx, resourceID int64) ([]shareProjection, error) {
	query := `SELECT id, resource_id, creator_user_id, token_hmac, key_id, expires_at, revoked_at, created_at, updated_at FROM m2_resource_shares WHERE resource_id = ? ORDER BY id LIMIT ?`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query, resourceID, maxHistoricalResourceShares+1)
	if err != nil {
		return nil, ErrInternal
	}
	defer rows.Close()
	shares := make([]shareProjection, 0, maxHistoricalResourceShares+1)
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
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil {
			return nil, ErrAuditIntegrity
		}
		events = append(events, auditedShareEvent{eventID: eventID, occurred: occurred, record: record})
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
	return m.verifyShareProjectionRecordModeTx(ctx, tx, share, resourceStatus, false)
}

func (m *Manager) verifyShareProjectionRecordModeTx(ctx context.Context, tx *sql.Tx, share shareProjection, resourceStatus string, allowPendingLegacyDisable bool) error {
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
	return m.verifyShareProjectionEventsMode(share, events, allowPendingLegacyDisable)
}

func (m *Manager) verifyShareProjectionEvents(share shareProjection, events []auditedShareEvent) error {
	return m.verifyShareProjectionEventsMode(share, events, false)
}

func (m *Manager) verifyShareProjectionEventsMode(share shareProjection, events []auditedShareEvent, allowPendingLegacyDisable bool) error {
	initial := share
	initial.RevokedAt = sql.NullInt64{}
	initial.UpdatedAt = initial.CreatedAt
	initialBinding := hex.EncodeToString(m.shareProjectionBinding(initial))
	currentBinding := hex.EncodeToString(m.shareProjectionBinding(share))
	var modernCreate, legacyCreate, modernRevoke, legacyRevoke, legacyDisable, authorityTransition int
	var createEventID, revokeEventID, disableEventID, transitionEventID int64
	var transitionDisposition string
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
		case "share.revoke", "share.restore_revoke", "share.authority_transition_revoke", "share.expire":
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
				event.record.ActorUserID != nil || event.record.AuthMethod != AuthMethodSystem ||
				event.record.Metadata.Source != SourceSystem || event.record.Metadata.RequestID != "system-share-reconciler" {
				return ErrAuditIntegrity
			}
		case "share.authority_transition":
			authorityTransition++
			transitionEventID = event.eventID
			binding, bindingOK := auditStringField(event.record.Event.After, "binding")
			disposition, dispositionOK := auditStringField(event.record.Event.After, "credential_disposition")
			transitionDisposition = disposition
			resourceID, resourceOK := auditIntegerField(event.record.Event.After, "resource_id")
			revokedAt, revokedOK := auditNullableIntegerField(event.record.Event.After, "revoked_at")
			expectedBinding := currentBinding
			expectedRevokedAt := share.RevokedAt
			if disposition == "expired" {
				expectedBinding = initialBinding
				expectedRevokedAt = sql.NullInt64{}
			}
			if !auditExactFields(event.record.Event.Before, "binding_version") || event.record.Event.Before["binding_version"] != nil ||
				!auditExactFields(event.record.Event.After, "binding", "credential_disposition", "resource_id", "revoked_at") ||
				!bindingOK || binding != expectedBinding || !resourceOK || resourceID != share.ResourceID || !revokedOK || !sameNullableInt64(revokedAt, expectedRevokedAt) ||
				event.record.ActorUserID != nil || event.record.AuthMethod != AuthMethodSystem || event.record.Metadata.Source != SourceCLI || event.record.Metadata.RequestID != resourceAuthorityRequestID ||
				!dispositionOK || disposition == "revoked_by_transition" && (!share.RevokedAt.Valid || share.RevokedAt.Int64 != event.occurred) ||
				disposition == "already_revoked" && (!share.RevokedAt.Valid || share.RevokedAt.Int64 > event.occurred) || disposition == "expired" && (share.RevokedAt.Valid || !share.ExpiresAt.Valid || share.ExpiresAt.Int64 > event.occurred) ||
				!auditReasonIn(disposition, "already_revoked", "expired", "revoked_by_transition") {
				return ErrAuditIntegrity
			}
		default:
			return ErrAuditIntegrity
		}
	}
	if modernCreate == 1 && legacyCreate == 0 {
		if legacyRevoke != 0 || legacyDisable != 0 || authorityTransition != 0 || modernRevoke > 1 || modernRevoke == 1 != share.RevokedAt.Valid || modernRevoke == 1 && revokeEventID <= createEventID {
			return ErrAuditIntegrity
		}
		return nil
	}
	if legacyCreate == 1 && modernCreate == 0 {
		if allowPendingLegacyDisable && legacyDisable == 0 && authorityTransition == 0 {
			if modernRevoke != 0 || legacyRevoke > 1 || legacyRevoke == 1 != share.RevokedAt.Valid || legacyRevoke == 1 && revokeEventID <= createEventID {
				return ErrAuditIntegrity
			}
			return nil
		}
		modernAfterExpiredTransition := authorityTransition == 1 && transitionDisposition == "expired" && modernRevoke <= 1 && modernRevoke == 1 == share.RevokedAt.Valid &&
			(modernRevoke == 0 || revokeEventID > transitionEventID)
		if modernRevoke != 0 && !modernAfterExpiredTransition || legacyRevoke > 1 || legacyDisable+authorityTransition != 1 || legacyRevoke == 1 && revokeEventID <= createEventID ||
			legacyDisable == 1 && (!share.RevokedAt.Valid || disableEventID <= createEventID || legacyRevoke == 1 && disableEventID <= revokeEventID) ||
			authorityTransition == 1 && (transitionEventID <= createEventID || legacyRevoke == 1 && transitionEventID <= revokeEventID) {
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
	var modernCreate, legacyCreate, disable, authorityTransition int
	for _, event := range events {
		switch event.record.Event.Action {
		case "share.create":
			if _, modern := event.record.Event.After["binding"]; modern {
				modernCreate++
			} else {
				legacyCreate++
			}
		case "share.revoke", "share.restore_revoke", "share.authority_transition_revoke", "share.expire":
		case "share.legacy_disable":
			disable++
		case "share.authority_transition":
			authorityTransition++
		default:
			return false, ErrAuditIntegrity
		}
	}
	if modernCreate == 1 && legacyCreate == 0 && disable == 0 && authorityTransition == 0 {
		return false, nil
	}
	if legacyCreate == 1 && modernCreate == 0 && disable+authorityTransition <= 1 {
		return disable+authorityTransition == 0, nil
	}
	return false, ErrAuditIntegrity
}

func (m *Manager) reconcileLegacySharesTx(ctx context.Context, tx *sql.Tx) error {
	if disabled, err := m.legacyShareAuthorityDisabledTx(ctx, tx); err != nil {
		return err
	} else if disabled {
		return nil
	}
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
	state, err := shareSchemaStateTx(ctx, tx)
	if err != nil {
		return err
	}
	switch state {
	case shareAuthoritySchemaAbsent, shareAuthoritySchemaDirty:
		return m.verifyLegacyShareProjectionInventoryTx(ctx, tx, true)
	case shareAuthoritySchemaClean:
		installed, err := shareAuthorityInstalledTx(ctx, tx)
		if err != nil {
			return err
		}
		if !installed {
			if err := ensureEmptyShareAuthorityTablesTx(ctx, tx); err != nil {
				return err
			}
			return m.verifyLegacyShareProjectionInventoryTx(ctx, tx, true)
		}
		return m.verifyShareAuthorityRowsOnlyTx(ctx, tx)
	default:
		return ErrAuditIntegrity
	}
}

func (m *Manager) verifyLegacyShareProjectionInventoryTx(ctx context.Context, tx *sql.Tx, enforceResourceLifecycle bool) error {
	shares, statuses, err := m.readAllShareProjectionsTx(ctx, tx, false)
	if err != nil {
		return err
	}
	ids := make(map[int64]struct{}, len(shares))
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return err
	}
	legacySealVerified := false
	for _, share := range shares {
		ids[share.ID] = struct{}{}
		if enforceResourceLifecycle {
			if err := m.verifyShareProjectionRecordTx(ctx, tx, share, statuses[share.ID]); err != nil {
				return err
			}
			continue
		}
		if !validShareProjection(share) || statuses[share.ID] != ResourceStatusActive && statuses[share.ID] != ResourceStatusDeleted {
			return ErrAuditIntegrity
		}
		if boundary.eventID != 0 && share.ID <= boundary.shareCutoff {
			if !share.RevokedAt.Valid {
				return ErrAuditIntegrity
			}
			if !legacySealVerified {
				if err := m.verifyLegacySealProjectionTx(ctx, tx); err != nil {
					return err
				}
				legacySealVerified = true
			}
			continue
		}
		events, err := m.loadShareAuditEvents(ctx, tx, share.ID)
		if err != nil {
			return err
		}
		if err := m.verifyShareProjectionEvents(share, events); err != nil {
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
	if err := m.reconcileResourcesTx(ctx, tx); err != nil {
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

func (m *Manager) finalizeRestore(ctx context.Context, username string, passwordValue []byte) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if validateUsername(username) != nil || validatePasswordInput(passwordValue) != nil || m.password == nil || m.random == nil {
		return ErrInvalidInput
	}
	recoveryEncoded, err := m.password.Hash(ctx, passwordValue)
	if err != nil {
		return ErrInvalidInput
	}
	recoveryHash := []byte(recoveryEncoded)
	defer eraseSecret(recoveryHash)
	blockedPassword, err := m.randomBytes(secretLength)
	if err != nil {
		return err
	}
	blockedEncoded, err := m.password.Hash(ctx, blockedPassword)
	eraseSecret(blockedPassword)
	if err != nil {
		return ErrInternal
	}
	blockedHash := []byte(blockedEncoded)
	defer eraseSecret(blockedHash)
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyCurrentRestoreArtifactsTx(ctx, tx); err != nil {
		return err
	}
	legacySharesDisabled, err := m.legacyShareAuthorityDisabledTx(ctx, tx)
	if err != nil {
		return err
	}
	var shares []shareProjection
	statuses := make(map[int64]string)
	if !legacySharesDisabled {
		shares, statuses, err = m.readAllShareProjectionsTx(ctx, tx, true)
		if err != nil {
			return err
		}
	}
	now := m.now()
	if now.IsZero() {
		return ErrInvalidInput
	}
	nowMicros := now.UnixMicro()
	if err := m.restoreDisableHTTPListenerTx(ctx, tx, now); err != nil {
		return err
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	var anonymousSessionsDeleted, sessionsRevoked, tokensRevoked, sharesRevoked int64
	var shareV2Revoked int64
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
	shareV2Revoked, err = m.revokeRestoredSharesV2Tx(ctx, tx, now)
	if err != nil {
		return err
	}
	_, err = m.revokeRestoredPublicationsTx(ctx, tx, now)
	if err != nil {
		return err
	}
	if p1Active {
		v2Rows, err := tx.QueryContext(ctx, `SELECT id FROM m3_api_tokens WHERE revoked_at IS NULL ORDER BY id`)
		if err != nil {
			return ErrInternal
		}
		v2IDs := make([]int64, 0)
		for v2Rows.Next() {
			var id int64
			if err := v2Rows.Scan(&id); err != nil || id <= 0 {
				_ = v2Rows.Close()
				return ErrAuditIntegrity
			}
			v2IDs = append(v2IDs, id)
		}
		if err := v2Rows.Close(); err != nil {
			return ErrInternal
		}
		for _, id := range v2IDs {
			before, err := m.readTokenV2Projection(ctx, tx, id)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE m3_api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, nowMicros, id); err != nil {
				return ErrInternal
			}
			after, err := m.readTokenV2Projection(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
				TargetType: "credential_v2", TargetID: canonicalID(id), Action: "credential_v2.restore_revoke", Result: "success", Reason: "restored_v2_credentials_invalidated",
				Before: m.tokenV2AuditState(before), After: m.tokenV2AuditState(after),
			}}); err != nil {
				return err
			}
		}
	}
	recoveryID, userCount, err := m.rebindRestoredUsersTx(ctx, tx, now, username, passwordValue, recoveryHash, blockedHash)
	if err != nil {
		return err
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
			"login_rows_bound": sessionCount, "login_rows_revoked": sessionsRevoked, "share_rows_revoked": sharesRevoked + shareV2Revoked,
			"recovery_user_id": recoveryID, "user_rows_rebound": userCount,
		},
	}}); err != nil {
		return err
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyShareV2AuthorityOptionalTx(ctx, tx); err != nil {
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
