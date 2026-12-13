package authn

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

const IntakeReservationLifetime = 24 * time.Hour

type intakeStore struct{ manager *Manager }
type intakeAudit struct{ manager *Manager }
type ordinaryIntakeStore struct{ durable *intakeStore }

const terminalPurgeRecoveryExclusion = ` AND NOT EXISTS (SELECT 1 FROM m4_blobs b JOIN purge_jobs j ON j.blob_id = b.id JOIN recycle_entries e ON e.resource_id = j.resource_id AND e.owner_user_id = b.owner_user_id AND e.state IN ('purge_pending', 'purged') WHERE m1_upload_intakes.status = 'staged' AND b.id = m1_upload_intakes.id AND b.source_intake_id = m1_upload_intakes.id AND b.owner_user_id = m1_upload_intakes.user_id AND b.state = 'purged' AND j.state = 'purged')`

type restoredResourceIdentity struct {
	eventID       int64
	priorIdentity string
	newIdentity   string
}

type resourceLifecycleAuditEvent struct {
	id, occurred int64
	record       auditRecord
}

type maintenanceStore struct {
	maintenance *Maintenance
	generation  uint64
	restore     bool
}

type maintenanceRestoreStore struct{ *maintenanceStore }

func (store *maintenanceStore) lock() (*intakeStore, error) {
	if store == nil || store.maintenance == nil || store.maintenance.manager == nil {
		return nil, ErrInvalidOptions
	}
	store.maintenance.mu.Lock()
	if !store.maintenance.verified || store.maintenance.restoreStarted != store.restore || store.maintenance.generation != store.generation {
		store.maintenance.mu.Unlock()
		return nil, ErrAuditIntegrity
	}
	return &intakeStore{manager: store.maintenance.manager}, nil
}

func (store *maintenanceStore) unlock() { store.maintenance.mu.Unlock() }

func (store *maintenanceStore) Reserve(ctx context.Context, reservation intake.Reservation, event intake.AuditEvent) error {
	durable, err := store.lock()
	if err != nil {
		return err
	}
	defer store.unlock()
	if store.restore {
		return ErrAuditIntegrity
	}
	return durable.Reserve(ctx, reservation, event)
}

func (store *maintenanceStore) ExpectArtifact(ctx context.Context, reservation intake.Reservation) error {
	durable, err := store.lock()
	if err != nil {
		return err
	}
	defer store.unlock()
	if store.restore {
		return ErrAuditIntegrity
	}
	return durable.ExpectArtifact(ctx, reservation)
}

func (store *maintenanceStore) BindArtifact(ctx context.Context, binding intake.ArtifactBinding) error {
	durable, err := store.lock()
	if err != nil {
		return err
	}
	defer store.unlock()
	if store.restore {
		return ErrAuditIntegrity
	}
	return durable.BindArtifact(ctx, binding)
}

func (store *maintenanceStore) CommitWithAudit(ctx context.Context, result intake.Result, event intake.AuditEvent) (int64, error) {
	durable, err := store.lock()
	if err != nil {
		return 0, err
	}
	defer store.unlock()
	if store.restore {
		return 0, ErrAuditIntegrity
	}
	return durable.CommitWithAudit(ctx, result, event)
}

func (store *maintenanceStore) Fail(ctx context.Context, failure intake.Failure, event intake.AuditEvent) error {
	durable, err := store.lock()
	if err != nil {
		return err
	}
	defer store.unlock()
	if store.restore {
		return ErrAuditIntegrity
	}
	return durable.Fail(ctx, failure, event)
}

func (store *maintenanceStore) ListRecovery(ctx context.Context, query intake.RecoveryQuery) ([]intake.RecoveryRecord, error) {
	durable, err := store.lock()
	if err != nil {
		return nil, err
	}
	defer store.unlock()
	return durable.ListRecovery(ctx, query)
}

func (store *maintenanceStore) LookupRecovery(ctx context.Context, storageKey string) (intake.RecoveryRecord, bool, error) {
	durable, err := store.lock()
	if err != nil {
		return intake.RecoveryRecord{}, false, err
	}
	defer store.unlock()
	return durable.LookupRecovery(ctx, storageKey)
}

func (store *maintenanceStore) ConfirmCommit(ctx context.Context, result intake.Result) error {
	durable, err := store.lock()
	if err != nil {
		return err
	}
	defer store.unlock()
	return durable.ConfirmCommit(ctx, result)
}

func (store *maintenanceStore) RollbackRecovery(ctx context.Context, record intake.RecoveryRecord) error {
	durable, err := store.lock()
	if err != nil {
		return err
	}
	defer store.unlock()
	if store.restore {
		return ErrAuditIntegrity
	}
	return durable.RollbackRecovery(ctx, record)
}

func (store *maintenanceRestoreStore) ListRestoreArtifacts(ctx context.Context, afterStorageKey string) ([]intake.RestoreArtifactRecord, error) {
	durable, err := store.maintenanceStore.lock()
	if err != nil {
		return nil, err
	}
	defer store.maintenanceStore.unlock()
	if !store.restore {
		return nil, ErrAuditIntegrity
	}
	return durable.ListRestoreArtifacts(ctx, afterStorageKey)
}

func (store *maintenanceRestoreStore) LookupRestoreArtifact(ctx context.Context, storageKey string) (intake.RestoreArtifactRecord, bool, error) {
	durable, err := store.maintenanceStore.lock()
	if err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	defer store.maintenanceStore.unlock()
	if !store.restore {
		return intake.RestoreArtifactRecord{}, false, ErrAuditIntegrity
	}
	return durable.LookupRestoreArtifact(ctx, storageKey)
}

func (store *maintenanceRestoreStore) PrepareRestoreArtifact(ctx context.Context, binding intake.RestoreArtifactBinding) (intake.RestoreArtifactBinding, bool, error) {
	durable, err := store.maintenanceStore.lock()
	if err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	defer store.maintenanceStore.unlock()
	if !store.restore {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	return durable.PrepareRestoreArtifact(ctx, binding)
}

func (store *maintenanceRestoreStore) CommitRestoreArtifact(ctx context.Context, binding intake.RestoreArtifactBinding) error {
	durable, err := store.maintenanceStore.lock()
	if err != nil {
		return err
	}
	defer store.maintenanceStore.unlock()
	if !store.restore {
		return ErrAuditIntegrity
	}
	return durable.CommitRestoreArtifact(ctx, binding)
}

func (store *ordinaryIntakeStore) Reserve(ctx context.Context, reservation intake.Reservation, event intake.AuditEvent) error {
	return store.durable.Reserve(ctx, reservation, event)
}

func (store *ordinaryIntakeStore) ExpectArtifact(ctx context.Context, reservation intake.Reservation) error {
	return store.durable.ExpectArtifact(ctx, reservation)
}

func (store *ordinaryIntakeStore) BindArtifact(ctx context.Context, binding intake.ArtifactBinding) error {
	return store.durable.BindArtifact(ctx, binding)
}

func (store *ordinaryIntakeStore) CommitWithAudit(ctx context.Context, result intake.Result, event intake.AuditEvent) (int64, error) {
	return store.durable.CommitWithAudit(ctx, result, event)
}

func (store *ordinaryIntakeStore) Fail(ctx context.Context, failure intake.Failure, event intake.AuditEvent) error {
	return store.durable.Fail(ctx, failure, event)
}

func (store *ordinaryIntakeStore) ListRecovery(ctx context.Context, query intake.RecoveryQuery) ([]intake.RecoveryRecord, error) {
	return store.durable.listRecovery(ctx, query, true)
}

func (store *ordinaryIntakeStore) LookupRecovery(ctx context.Context, storageKey string) (intake.RecoveryRecord, bool, error) {
	return store.durable.lookupRecovery(ctx, storageKey, true)
}

func (store *ordinaryIntakeStore) ConfirmCommit(ctx context.Context, result intake.Result) error {
	return store.durable.ConfirmCommit(ctx, result)
}

func (store *ordinaryIntakeStore) RollbackRecovery(ctx context.Context, record intake.RecoveryRecord) error {
	return store.durable.RollbackRecovery(ctx, record)
}

// IntakeStore returns the SQL metadata and quota store bound to this Manager.
func (m *Manager) IntakeStore() intake.Store {
	return &ordinaryIntakeStore{durable: &intakeStore{manager: m}}
}

// IntakeAudit returns the rejection audit sink. Reservation, commit, and
// failure events are appended by their owning SQL state transaction.
func (m *Manager) IntakeAudit() intake.Audit { return &intakeAudit{manager: m} }

func (store *intakeStore) validateUploadActorTx(ctx context.Context, tx *sql.Tx, actor Actor, expectedSize int64, metadata intake.Metadata) (validatedActor, error) {
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return validatedActor{}, err
	}
	if !p1Active {
		requirements := actorRequirements{}
		if actor.kind == actorToken {
			requirements.scopes = []Scope{ScopeUpload}
		} else if actor.kind != actorSession {
			return validatedActor{}, ErrUnauthenticated
		}
		return store.manager.validateActorTx(ctx, tx, actor, requirements)
	}
	var requirements actorRequirements
	switch actor.kind {
	case actorSession:
		requirements.capability = CapabilityUploadWeb
	case actorTokenV2:
		contentActive, err := contentSchemaCleanTx(ctx, tx)
		if err != nil {
			return validatedActor{}, err
		}
		if !contentActive {
			return validatedActor{}, ErrUnauthenticated
		}
		requirements.capability = CapabilityUploadAPI
		if metadata.Image != nil {
			requirements.v2Scopes = []TokenScope{TokenScopeUploadImage}
			if metadata.Image.Publish {
				requirements.v2Scopes = append(requirements.v2Scopes, TokenScopePublishPublic)
			}
		} else if metadata.Derivative == nil {
			requirements.v2Scopes = []TokenScope{TokenScopeUploadFile}
		} else {
			requiredScope := TokenScopeUploadFile
			var declared string
			var detected sql.NullString
			err := tx.QueryRowContext(ctx, `SELECT b.declared_mime, b.detected_mime FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id AND b.owner_user_id = r.owner_user_id WHERE r.id = ? AND r.owner_user_id = ?`, metadata.Derivative.ResourceID, actor.userID).Scan(&declared, &detected)
			if err != nil && err != sql.ErrNoRows {
				return validatedActor{}, err
			}
			if detected.Valid && detected.String == declared && validDetectedImageMIME(detected.String) {
				requiredScope = TokenScopeUploadImage
			}
			requirements.v2Scopes = []TokenScope{requiredScope}
		}
	default:
		return validatedActor{}, ErrUnauthenticated
	}
	validated, err := store.manager.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return validatedActor{}, err
	}
	if metadata.Image != nil && metadata.Image.Publish {
		if err := requirePublicationSchemaTx(ctx, tx); err != nil {
			return validatedActor{}, err
		}
		if err := store.manager.requirePublicationCapabilityTx(ctx, tx, validated.UserID); err != nil {
			return validatedActor{}, err
		}
	}
	if expectedSize >= 0 {
		policy, err := store.manager.effectivePolicyTx(ctx, tx, validated.UserID)
		if err != nil {
			return validatedActor{}, err
		}
		if policy.NumericLimits.MaxFileSizeBytes != 0 && expectedSize > policy.NumericLimits.MaxFileSizeBytes {
			return validatedActor{}, intake.ErrFileTooLarge
		}
	}
	return validated, nil
}

func (store *intakeStore) Reserve(ctx context.Context, reservation intake.Reservation, event intake.AuditEvent) error {
	reservation.Metadata = cloneIntakeMetadata(reservation.Metadata)
	if err := validateContext(ctx); err != nil {
		return err
	}
	actor, err := store.manager.intakeActor(reservation.Principal, reservation.OwnerID)
	if err != nil {
		return err
	}
	eventActor, err := store.manager.intakeActor(event.Principal, event.OwnerID)
	if err != nil || event.Action != intake.AuditReserved || event.OwnerID != reservation.OwnerID || event.StorageKey != reservation.StorageKey || event.Size != reservation.ExpectedSize || subtle.ConstantTimeCompare(actor.proof, eventActor.proof) != 1 {
		return ErrInvalidInput
	}
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	lookup, err := validateStorageKey(reservation.StorageKey)
	_, artifactErr := validateStorageKey(reservation.ArtifactID)
	if err != nil || artifactErr != nil || reservation.ArtifactID == reservation.StorageKey || reservation.ExpectedSize < 0 || reservation.OriginalFilename == "" || reservation.DeclaredMIME == "" || validateIntakeMetadata(reservation.Metadata) != nil || reservation.Metadata.Text && (reservation.DeclaredMIME != "text/plain" || reservation.ExpectedSize > 1<<20) {
		return ErrInvalidInput
	}
	now := store.manager.now()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := store.validateUploadActorTx(ctx, tx, actor, reservation.ExpectedSize, reservation.Metadata)
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return err
	}
	derivative := reservation.Metadata.Derivative != nil
	if derivative {
		active, err := derivativeSchemaActiveTx(ctx, tx)
		if err != nil {
			return err
		}
		if !contentActive || !active || reservation.DeclaredMIME != "image/png" {
			return ErrInvalidInput
		}
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_resources WHERE id = ? AND owner_user_id = ? AND state = 'active' AND recycled_at IS NULL`, reservation.Metadata.Derivative.ResourceID, validated.UserID).Scan(&count); err != nil || count != 1 {
			return ErrPermissionDenied
		}
	}
	if contentActive {
		if validateResourceName(reservation.OriginalFilename) != nil || validateContentInputText(reservation.DeclaredMIME, 1, 255, false) != nil {
			return ErrInvalidInput
		}
		if !derivative {
			_, _, err = store.resolveIntakeMetadataTx(ctx, tx, validated.UserID, reservation.Metadata)
		}
		if err != nil {
			return err
		}
	} else if !emptyIntakeMetadata(reservation.Metadata) {
		return ErrInvalidInput
	}
	quotaActive, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	var policy EffectivePolicy
	if quotaActive {
		policy, err = store.manager.effectivePolicyTx(ctx, tx, validated.UserID)
		if err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, expires_at, created_at, updated_at, artifact_expected) VALUES (?, ?, ?, ?, ?, ?, ?, 0, NULL, 'reserved', ?, ?, ?, '0')`,
		lookup, validated.UserID, reservation.OriginalFilename, reservation.StorageKey, reservation.ArtifactID, reservation.DeclaredMIME, reservation.ExpectedSize, now.Add(IntakeReservationLifetime).UnixMicro(), now.UnixMicro(), now.UnixMicro())
	if err != nil {
		if mysqlDuplicateKeyError(err, "m1_upload_intakes_lookup_id_uq", "m1_upload_intakes_storage_key_uq", "m1_upload_intakes_artifact_id_uq") || store.manager.dialect != "mysql" && store.manager.intakeIdentityExists(ctx, tx, reservation.StorageKey, reservation.ArtifactID) {
			return intake.ErrKeyConflict
		}
		return ErrInternal
	}
	intakeID, err := result.LastInsertId()
	if err != nil || intakeID <= 0 {
		return ErrInternal
	}
	if quotaActive {
		if err := reserveStorageQuotaTx(ctx, tx, validated.UserID, intakeID, reservation.ExpectedSize, now.Add(IntakeReservationLifetime).UnixMicro(), policy, now.UnixMicro(), derivative); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_quota_reservations (intake_id, user_id, reserved_bytes, expires_at, released_at, created_at) VALUES (?, ?, ?, ?, NULL, ?)`, intakeID, validated.UserID, reservation.ExpectedSize, now.Add(IntakeReservationLifetime).UnixMicro(), now.UnixMicro()); err != nil {
		return ErrInternal
	}
	metadata := AuditMetadata{RequestID: actor.requestID, Source: actor.source}
	reservationAfter := intakeReservationAuditState(validated.UserID, reservation.StorageKey, reservation.ExpectedSize, reservation.Metadata, contentActive)
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "upload", TargetID: reservation.StorageKey, Action: "upload.reserved", Result: "success", Reason: "upload_reservation_created", After: reservationAfter}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var intakeCount, quotaCount, auditCount int64
		intakeErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_upload_intakes WHERE storage_key = ? AND artifact_id = ? AND user_id = ? AND status = 'reserved' AND expected_size = ? AND artifact_expected = '0'`, reservation.StorageKey, reservation.ArtifactID, validated.UserID, reservation.ExpectedSize).Scan(&intakeCount)
		quotaErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_quota_reservations q JOIN m1_upload_intakes i ON i.id = q.intake_id WHERE i.storage_key = ? AND q.user_id = ? AND q.reserved_bytes = ? AND q.released_at IS NULL`, reservation.StorageKey, validated.UserID, reservation.ExpectedSize).Scan(&quotaCount)
		reservationJSON, _ := json.Marshal(reservationAfter)
		auditErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.reserved' AND result = 'success' AND actor_user_id = ? AND after_json = ?`, reservation.StorageKey, validated.UserID, string(reservationJSON)).Scan(&auditCount)
		if intakeErr == nil && quotaErr == nil && auditErr == nil && intakeCount == 1 && quotaCount == 1 && auditCount == 1 {
			return nil
		}
		return intake.ErrReserveUnknown
	}
	return nil
}

func quotaSchemaActiveTx(ctx context.Context, query rowQueryer) (bool, error) {
	var count int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = 11`).Scan(&count); err != nil {
		return false, ErrInternal
	}
	return count == 1, nil
}

func derivativeSchemaActiveTx(ctx context.Context, query rowQueryer) (bool, error) {
	var count, dirty int
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(dirty), 0) FROM schema_migrations WHERE version = 14`).Scan(&count, &dirty); err != nil {
		return false, ErrInternal
	}
	if count < 0 || count > 1 || dirty < 0 || dirty > 1 {
		return false, ErrAuditIntegrity
	}
	return count == 1 && dirty == 0, nil
}

func (m *Manager) ensureStorageQuotaAccountTx(ctx context.Context, tx *sql.Tx, userID, now int64) error {
	active, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil || !active {
		return err
	}
	policy, err := m.effectivePolicyTx(ctx, tx, userID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO storage_quota_accounts (user_id, policy_version, limit_bytes, limit_count, committed_bytes, reserved_bytes, committed_count, reserved_count, version, updated_at) VALUES (?, ?, ?, ?, 0, 0, 0, 0, 1, ?)`, userID, storagePolicyVersion(policy), policy.NumericLimits.StorageQuotaBytes, policy.NumericLimits.MaxFileCount, now)
	if err != nil {
		return ErrInternal
	}
	return nil
}

func storagePolicyVersion(policy EffectivePolicy) int64 {
	if policy.OverridePolicyVersion > policy.Group.PolicyVersion {
		return policy.OverridePolicyVersion
	}
	return policy.Group.PolicyVersion
}

func (m *Manager) refreshStorageQuotaAccountTx(ctx context.Context, tx *sql.Tx, userID, now int64) error {
	active, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil || !active {
		return err
	}
	policy, err := m.effectivePolicyTx(ctx, tx, userID)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE storage_quota_accounts SET policy_version = ?, limit_bytes = ?, limit_count = ?, version = version + 1, updated_at = ? WHERE user_id = ?`, storagePolicyVersion(policy), policy.NumericLimits.StorageQuotaBytes, policy.NumericLimits.MaxFileCount, now, userID)
	if err != nil {
		return ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) refreshStorageQuotaGroupTx(ctx context.Context, tx *sql.Tx, groupID, now int64) error {
	active, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil || !active {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT user_id FROM m3_user_group_memberships WHERE group_id = ? ORDER BY user_id`, groupID)
	if err != nil {
		return ErrInternal
	}
	var userIDs []int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil || userID <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		userIDs = append(userIDs, userID)
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	for _, userID := range userIDs {
		if err := m.refreshStorageQuotaAccountTx(ctx, tx, userID, now); err != nil {
			return err
		}
	}
	return nil
}

func reserveStorageQuotaTx(ctx context.Context, tx *sql.Tx, userID, subjectID, size, expiresAt int64, policy EffectivePolicy, now int64, derivative bool) error {
	if size < 0 || subjectID <= 0 {
		return ErrInvalidInput
	}
	purpose, count := "upload", int64(1)
	if derivative {
		purpose, count = "derivative", 0
	}
	result, err := tx.ExecContext(ctx, `UPDATE storage_quota_accounts SET policy_version = ?, limit_bytes = ?, limit_count = ?, reserved_bytes = reserved_bytes + ?, reserved_count = reserved_count + ?, version = version + 1, updated_at = ? WHERE user_id = ? AND (? = 0 OR committed_bytes + reserved_bytes + ? <= ?) AND (? = 0 OR committed_count + reserved_count + ? <= ?)`, storagePolicyVersion(policy), policy.NumericLimits.StorageQuotaBytes, policy.NumericLimits.MaxFileCount, size, count, now, userID, policy.NumericLimits.StorageQuotaBytes, size, policy.NumericLimits.StorageQuotaBytes, policy.NumericLimits.MaxFileCount, count, policy.NumericLimits.MaxFileCount)
	if err != nil {
		return ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return ErrInternal
	}
	if changed != 1 {
		return intake.ErrQuotaExceeded
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO storage_quota_reservations (user_id, purpose, subject_id, reserved_bytes, reserved_count, state, expires_at) VALUES (?, ?, ?, ?, ?, 'active', ?)`, userID, purpose, subjectID, size, count, expiresAt); err != nil {
		return ErrInternal
	}
	return nil
}

func settleStorageQuotaCommitTx(ctx context.Context, tx *sql.Tx, userID, subjectID, size, targetID, now int64, derivative bool) error {
	purpose, targetType, count := "upload", "resource", int64(1)
	if derivative {
		purpose, targetType, count = "derivative", "derivative", 0
	}
	var reservedBytes, reservedCount int64
	if err := tx.QueryRowContext(ctx, `SELECT reserved_bytes, reserved_count FROM storage_quota_reservations WHERE purpose = ? AND subject_id = ? AND user_id = ? AND state = 'active'`, purpose, subjectID, userID).Scan(&reservedBytes, &reservedCount); err != nil {
		return ErrAuditIntegrity
	}
	if reservedBytes != size || reservedCount != count {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE storage_quota_accounts SET reserved_bytes = reserved_bytes - ?, reserved_count = reserved_count - ?, committed_bytes = committed_bytes + ?, committed_count = committed_count + ?, version = version + 1, updated_at = ? WHERE user_id = ? AND reserved_bytes >= ? AND reserved_count >= ?`, size, count, size, count, now, userID, size, count)
	if err != nil {
		return ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	if _, err := tx.ExecContext(ctx, `UPDATE storage_quota_reservations SET state = 'committed', finalized_at = ? WHERE purpose = ? AND subject_id = ? AND user_id = ? AND state = 'active'`, now, purpose, subjectID, userID); err != nil {
		return ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO storage_quota_objects (user_id, target_type, target_id, charged_bytes, charged_count, state, accounted_at) VALUES (?, ?, ?, ?, ?, 'accounted', ?)`, userID, targetType, targetID, size, count, now); err != nil {
		return ErrInternal
	}
	return nil
}

func releaseStorageQuotaTx(ctx context.Context, tx *sql.Tx, userID, subjectID, now int64, derivative bool) error {
	purpose := "upload"
	if derivative {
		purpose = "derivative"
	}
	var reservedBytes, reservedCount int64
	if err := tx.QueryRowContext(ctx, `SELECT reserved_bytes, reserved_count FROM storage_quota_reservations WHERE purpose = ? AND subject_id = ? AND user_id = ? AND state = 'active'`, purpose, subjectID, userID).Scan(&reservedBytes, &reservedCount); err == sql.ErrNoRows {
		return nil
	} else if err != nil {
		return ErrInternal
	}
	result, err := tx.ExecContext(ctx, `UPDATE storage_quota_accounts SET reserved_bytes = reserved_bytes - ?, reserved_count = reserved_count - ?, version = version + 1, updated_at = ? WHERE user_id = ? AND reserved_bytes >= ? AND reserved_count >= ?`, reservedBytes, reservedCount, now, userID, reservedBytes, reservedCount)
	if err != nil {
		return ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	if _, err := tx.ExecContext(ctx, `UPDATE storage_quota_reservations SET state = 'released', finalized_at = ? WHERE purpose = ? AND subject_id = ? AND user_id = ? AND state = 'active'`, now, purpose, subjectID, userID); err != nil {
		return ErrInternal
	}
	return nil
}

func (store *intakeStore) ExpectArtifact(ctx context.Context, reservation intake.Reservation) error {
	reservation.Metadata = cloneIntakeMetadata(reservation.Metadata)
	if err := validateContext(ctx); err != nil {
		return err
	}
	actor, err := store.manager.intakeActor(reservation.Principal, reservation.OwnerID)
	if err != nil {
		return err
	}
	if _, err := validateStorageKey(reservation.StorageKey); err != nil {
		return ErrInvalidInput
	}
	if _, err := validateStorageKey(reservation.ArtifactID); err != nil || reservation.ArtifactID == reservation.StorageKey || reservation.ExpectedSize < 0 || reservation.OriginalFilename == "" || reservation.DeclaredMIME == "" || validateIntakeMetadata(reservation.Metadata) != nil || reservation.Metadata.Text && (reservation.DeclaredMIME != "text/plain" || reservation.ExpectedSize > 1<<20) {
		return ErrInvalidInput
	}
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	now := store.manager.now()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := store.validateUploadActorTx(ctx, tx, actor, reservation.ExpectedSize, reservation.Metadata)
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	var intakeID, ownerID, expectedSize, artifactExpected int64
	var filename, artifactID, mime, status string
	query := `SELECT id, user_id, original_filename, artifact_id, content_type, expected_size, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, reservation.StorageKey).Scan(&intakeID, &ownerID, &filename, &artifactID, &mime, &expectedSize, &status, &artifactExpected); err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil {
		return ErrInternal
	}
	if ownerID != validated.UserID || reservation.OwnerID != strconv.FormatInt(ownerID, 10) || filename != reservation.OriginalFilename || artifactID != reservation.ArtifactID || mime != reservation.DeclaredMIME || expectedSize != reservation.ExpectedSize {
		return ErrPermissionDenied
	}
	reservedMetadata, _, err := store.manager.readIntakeReservationMetadataAudit(ctx, tx, reservation.StorageKey, ownerID, expectedSize)
	if err != nil {
		return err
	}
	if !sameIntakeMetadata(reservedMetadata, reservation.Metadata) {
		return ErrPermissionDenied
	}
	if status != "reserved" {
		return ErrNoChange
	}
	var quotaCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND user_id = ? AND reserved_bytes = ? AND released_at IS NULL`, intakeID, ownerID, expectedSize).Scan(&quotaCount); err != nil || quotaCount != 1 {
		return ErrInternal
	}
	if artifactExpected == 1 {
		return nil
	}
	update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET artifact_expected = '1', updated_at = ? WHERE id = ? AND status = 'reserved' AND artifact_expected = '0'`, now.UnixMicro(), intakeID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	if err := tx.Commit(); err == nil {
		return nil
	}
	verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int64
	verificationErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ? AND i.artifact_id = ? AND i.user_id = ? AND i.original_filename = ? AND i.content_type = ? AND i.expected_size = ? AND i.status = 'reserved' AND i.artifact_expected = '1' AND q.user_id = ? AND q.reserved_bytes = ? AND q.released_at IS NULL`, reservation.StorageKey, reservation.ArtifactID, ownerID, reservation.OriginalFilename, reservation.DeclaredMIME, reservation.ExpectedSize, ownerID, reservation.ExpectedSize).Scan(&count)
	verifiedMetadata, _, metadataErr := store.manager.readIntakeReservationMetadataAudit(verificationCtx, store.manager.db, reservation.StorageKey, ownerID, reservation.ExpectedSize)
	if verificationErr == nil && count == 1 && metadataErr == nil && sameIntakeMetadata(verifiedMetadata, reservation.Metadata) {
		return nil
	}
	return intake.ErrExpectArtifactUnknown
}

func (store *intakeStore) BindArtifact(ctx context.Context, binding intake.ArtifactBinding) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if _, err := validateStorageKey(binding.StorageKey); err != nil {
		return ErrInvalidInput
	}
	if _, err := validateStorageKey(binding.ArtifactID); err != nil || binding.StorageKey == binding.ArtifactID || !validArtifactIdentity(binding.Identity) {
		return ErrInvalidInput
	}
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	var intakeID, expected, activeQuotaCount, releasedQuotaCount, commitAuditCount, failureAuditCount, recoveryAuditCount int64
	var artifactID, status string
	var identity sql.NullString
	query := `SELECT id, artifact_id, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity, (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NULL), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NOT NULL), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.committed' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.failed' AND a.result = 'failure'), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.recovery_rolled_back' AND a.result = 'success') FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, binding.StorageKey).Scan(&intakeID, &artifactID, &status, &expected, &identity, &activeQuotaCount, &releasedQuotaCount, &commitAuditCount, &failureAuditCount, &recoveryAuditCount); err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil {
		return ErrInternal
	}
	validPhase := status == "reserved" && activeQuotaCount == 1 && releasedQuotaCount == 0 && commitAuditCount == 0 && failureAuditCount == 0 && recoveryAuditCount == 0 ||
		status == "staged" && activeQuotaCount == 0 && releasedQuotaCount == 1 && commitAuditCount == 1 && failureAuditCount == 0 && recoveryAuditCount == 0 ||
		status == "failed" && activeQuotaCount == 0 && releasedQuotaCount == 1 && commitAuditCount == 0 && failureAuditCount+recoveryAuditCount == 1
	if artifactID != binding.ArtifactID || expected != 1 || !validPhase {
		return ErrNoChange
	}
	if identity.Valid {
		if identity.String != binding.Identity {
			return intake.ErrUnsafeStorage
		}
		return nil
	}
	update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET artifact_identity = ?, updated_at = ? WHERE id = ? AND status = ? AND artifact_expected = '1' AND artifact_identity IS NULL`, binding.Identity, store.manager.now().UnixMicro(), intakeID, status)
	if err != nil {
		return ErrInternal
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	if err := tx.Commit(); err == nil {
		return nil
	}
	verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int64
	if err := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_upload_intakes WHERE storage_key = ? AND artifact_id = ? AND status = ? AND artifact_expected = '1' AND artifact_identity = ?`, binding.StorageKey, binding.ArtifactID, status, binding.Identity).Scan(&count); err == nil && count == 1 {
		return nil
	}
	return intake.ErrBindArtifactUnknown
}

func (store *intakeStore) ListRecovery(ctx context.Context, query intake.RecoveryQuery) ([]intake.RecoveryRecord, error) {
	return store.listRecovery(ctx, query, false)
}

func (store *intakeStore) listRecovery(ctx context.Context, query intake.RecoveryQuery, excludePurged bool) ([]intake.RecoveryRecord, error) {
	if err := validateContext(ctx); err != nil {
		return nil, err
	}
	if query.AfterStorageKey != "" {
		if _, err := validateStorageKey(query.AfterStorageKey); err != nil {
			return nil, ErrInvalidInput
		}
	}
	where := "(status = 'reserved' OR status = 'failed' AND artifact_expected = '1')"
	arguments := make([]interface{}, 0, 2)
	if query.IncludeStaged {
		where = "(status IN ('reserved', 'staged') OR status = 'failed' AND artifact_expected = '1')"
	}
	if query.AfterStorageKey != "" {
		where += " AND storage_key > ?"
		arguments = append(arguments, query.AfterStorageKey)
	}
	if excludePurged {
		active, err := recyclePurgeSchemaActiveTx(ctx, store.manager.db)
		if err != nil {
			return nil, err
		}
		if active {
			where += terminalPurgeRecoveryExclusion
		}
	}
	arguments = append(arguments, intake.RecoveryBatchSize)
	rows, err := store.manager.db.QueryContext(ctx, `SELECT storage_key, artifact_id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity, (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.committed' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NOT NULL), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.reserved' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NULL), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.failed' AND a.result = 'failure'), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.recovery_rolled_back' AND a.result = 'success') FROM m1_upload_intakes WHERE `+where+` ORDER BY storage_key LIMIT ?`, arguments...)
	if err != nil {
		return nil, ErrInternal
	}
	defer rows.Close()
	records := make([]intake.RecoveryRecord, 0)
	for rows.Next() {
		var record intake.RecoveryRecord
		var userID sql.NullInt64
		var checksum []byte
		var artifactExpected, auditCount, releasedQuotaCount, reserveAuditCount, activeQuotaCount, failureAuditCount, recoveryAuditCount int64
		var identity sql.NullString
		if err := rows.Scan(&record.StorageKey, &record.ArtifactID, &userID, &record.OriginalFilename, &record.DeclaredMIME, &record.ExpectedSize, &record.ReceivedSize, &checksum, &record.Status, &artifactExpected, &identity, &auditCount, &releasedQuotaCount, &reserveAuditCount, &activeQuotaCount, &failureAuditCount, &recoveryAuditCount); err != nil {
			return nil, ErrInternal
		}
		record.ArtifactExpected = artifactExpected == 1
		record.CleanupPending = record.Status == "failed" && record.ArtifactExpected
		if identity.Valid {
			record.ArtifactIdentity = identity.String
		}
		if identity.Valid && !validArtifactIdentity(identity.String) || reserveAuditCount != 1 ||
			record.Status == "staged" && (!record.ArtifactExpected || auditCount != 1 || failureAuditCount != 0 || recoveryAuditCount != 0 || releasedQuotaCount != 1 || activeQuotaCount != 0) ||
			record.Status == "reserved" && (auditCount != 0 || failureAuditCount != 0 || recoveryAuditCount != 0 || releasedQuotaCount != 0 || activeQuotaCount != 1 || record.ReceivedSize != 0 || checksum != nil || !record.ArtifactExpected && identity.Valid) ||
			record.Status == "failed" && (!record.ArtifactExpected || auditCount != 0 || failureAuditCount+recoveryAuditCount != 1 || releasedQuotaCount != 1 || activeQuotaCount != 0 || record.ReceivedSize != 0 || checksum != nil) {
			return nil, ErrAuditIntegrity
		}
		if userID.Valid {
			record.OwnerID = strconv.FormatInt(userID.Int64, 10)
		}
		if checksum != nil {
			record.SHA256 = hex.EncodeToString(checksum)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return nil, ErrInternal
	}
	for index := range records {
		ownerID, err := strconv.ParseInt(records[index].OwnerID, 10, 64)
		if err != nil || ownerID <= 0 {
			return nil, ErrAuditIntegrity
		}
		metadata, _, err := store.manager.readIntakeReservationMetadataAudit(ctx, store.manager.db, records[index].StorageKey, ownerID, records[index].ExpectedSize)
		if err != nil {
			return nil, err
		}
		records[index].Metadata = metadata
	}
	return records, nil
}

const restoreArtifactColumns = `i.id, i.user_id, r.owner_id, r.status, i.storage_key, i.artifact_id, i.artifact_identity, i.expected_size, i.received_size, i.content_sha256,
	(SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = i.storage_key AND a.action = 'upload.reserved' AND a.result = 'success'),
	(SELECT MIN(a.actor_user_id) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = i.storage_key AND a.action = 'upload.reserved' AND a.result = 'success'),
	(SELECT MIN(a.after_json) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = i.storage_key AND a.action = 'upload.reserved' AND a.result = 'success'),
	(SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = i.storage_key AND a.action = 'upload.committed' AND a.result = 'success'),
	(SELECT MIN(a.actor_user_id) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = i.storage_key AND a.action = 'upload.committed' AND a.result = 'success'),
	(SELECT MIN(a.after_json) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = i.storage_key AND a.action = 'upload.committed' AND a.result = 'success'),
	(SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = i.storage_key AND a.action = 'upload.failed' AND a.result = 'failure'),
	(SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = i.storage_key AND a.action = 'upload.recovery_rolled_back' AND a.result = 'success'),
	(SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = i.id AND q.released_at IS NULL),
	(SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = i.id AND q.released_at IS NOT NULL),
	(SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'resource' AND a.target_id = CAST(i.id AS CHAR) AND a.action IN ('resource.create', 'resource.adopt') AND a.result = 'success'),
	(SELECT MIN(a.action) FROM m1_audit_events a WHERE a.target_type = 'resource' AND a.target_id = CAST(i.id AS CHAR) AND a.action IN ('resource.create', 'resource.adopt') AND a.result = 'success'),
	(SELECT MIN(a.actor_user_id) FROM m1_audit_events a WHERE a.target_type = 'resource' AND a.target_id = CAST(i.id AS CHAR) AND a.action IN ('resource.create', 'resource.adopt') AND a.result = 'success'),
	(SELECT MIN(a.after_json) FROM m1_audit_events a WHERE a.target_type = 'resource' AND a.target_id = CAST(i.id AS CHAR) AND a.action IN ('resource.create', 'resource.adopt') AND a.result = 'success'),
	(SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'resource' AND a.target_id = CAST(i.id AS CHAR) AND a.action = 'resource.delete' AND a.result = 'success'),
	(SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'resource' AND a.target_id = CAST(i.id AS CHAR) AND a.action = 'resource.restore' AND a.result = 'success')`

func restoreArtifactSelect(dialect migrate.Dialect) string {
	columns := restoreArtifactColumns
	if dialect == migrate.SQLite {
		columns = strings.ReplaceAll(columns, "CAST(i.id AS CHAR)", "CAST(i.id AS TEXT)")
	}
	return columns
}

func restoreArtifactSelectAll(dialect migrate.Dialect) string {
	columns := restoreArtifactSelect(dialect)
	columns = strings.Replace(columns, "r.owner_id, r.status", "COALESCE(r.owner_id, parent.owner_user_id), CASE WHEN r.id IS NULL THEN 'derivative' ELSE r.status END", 1)
	return columns
}

const restoreArtifactFromAll = ` FROM m1_upload_intakes i
	LEFT JOIN m2_resources r ON r.id = i.id
	LEFT JOIN m4_blobs b ON b.id = i.id
	LEFT JOIN resource_derivatives d ON d.blob_id = b.id
	LEFT JOIN m4_resources parent ON parent.id = d.resource_id`

const restoreArtifactLive = ` AND (b.id IS NULL OR b.state = 'accounted')`

func verifyRestoreProjection(ctx context.Context, query rowQueryer) error {
	var missing, unexplained, duplicateIdentities int64
	derivativeActive, err := derivativeSchemaActiveTx(ctx, query)
	if err != nil {
		return err
	}
	missingQuery := `SELECT COUNT(*) FROM m1_upload_intakes i LEFT JOIN m2_resources r ON r.id = i.id WHERE i.status = 'staged' AND (r.id IS NULL OR i.user_id IS NULL OR i.user_id != r.owner_id)`
	if derivativeActive {
		missingQuery = `SELECT COUNT(*) FROM m1_upload_intakes i WHERE i.status = 'staged' AND NOT EXISTS (SELECT 1 FROM m2_resources r WHERE r.id = i.id AND i.user_id = r.owner_id) AND NOT EXISTS (SELECT 1 FROM m4_blobs b JOIN resource_derivatives d ON d.blob_id = b.id JOIN m4_resources parent ON parent.id = d.resource_id WHERE b.id = i.id AND i.user_id = parent.owner_user_id AND b.owner_user_id = parent.owner_user_id)`
	}
	if err := query.QueryRowContext(ctx, missingQuery).Scan(&missing); err != nil {
		return ErrInternal
	}
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m2_resources r LEFT JOIN m1_upload_intakes i ON i.id = r.id WHERE i.id IS NULL OR i.status != 'staged' OR i.user_id IS NULL OR i.user_id != r.owner_id OR i.artifact_expected != '1'`).Scan(&unexplained); err != nil {
		return ErrInternal
	}
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT artifact_identity FROM m1_upload_intakes WHERE status = 'staged' AND artifact_expected = '1' AND artifact_identity IS NOT NULL GROUP BY artifact_identity HAVING COUNT(*) > 1) duplicate_identities`).Scan(&duplicateIdentities); err != nil {
		return ErrInternal
	}
	if missing != 0 || unexplained != 0 || duplicateIdentities != 0 {
		return ErrAuditIntegrity
	}
	return nil
}

func (store *intakeStore) ListRestoreArtifacts(ctx context.Context, afterStorageKey string) ([]intake.RestoreArtifactRecord, error) {
	if err := validateContext(ctx); err != nil {
		return nil, err
	}
	if afterStorageKey != "" {
		if _, err := validateStorageKey(afterStorageKey); err != nil {
			return nil, ErrInvalidInput
		}
	}
	tx, err := store.manager.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, ErrInternal
	}
	defer rollback(tx)
	if err := verifyRestoreProjection(ctx, tx); err != nil {
		return nil, err
	}
	if err := store.manager.verifyShareProjectionTx(ctx, tx); err != nil {
		return nil, err
	}
	derivatives, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	columns, from := restoreArtifactSelect(store.manager.dialect), ` FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id`
	if derivatives {
		columns, from = restoreArtifactSelectAll(store.manager.dialect), restoreArtifactFromAll
	}
	arguments := make([]interface{}, 0, 2)
	where := `i.status = 'staged' AND i.artifact_expected = '1'`
	if derivatives {
		where += restoreArtifactLive
	}
	if afterStorageKey != "" {
		where += ` AND i.storage_key > ?`
		arguments = append(arguments, afterStorageKey)
	}
	arguments = append(arguments, intake.RecoveryBatchSize)
	rows, err := tx.QueryContext(ctx, `SELECT `+columns+from+` WHERE `+where+` ORDER BY i.storage_key LIMIT ?`, arguments...)
	if err != nil {
		return nil, ErrInternal
	}
	records := make([]intake.RestoreArtifactRecord, 0)
	for rows.Next() {
		record, err := scanRestoreArtifact(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return nil, ErrInternal
	}
	for _, record := range records {
		if err := store.manager.verifyRestoreArtifactAuthorityTx(ctx, tx, record); err != nil {
			return nil, err
		}
	}
	return records, nil
}

func (store *intakeStore) LookupRestoreArtifact(ctx context.Context, storageKey string) (intake.RestoreArtifactRecord, bool, error) {
	if err := validateContext(ctx); err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	if _, err := validateStorageKey(storageKey); err != nil {
		return intake.RestoreArtifactRecord{}, false, ErrInvalidInput
	}
	tx, err := store.manager.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return intake.RestoreArtifactRecord{}, false, ErrInternal
	}
	defer rollback(tx)
	if err := verifyRestoreProjection(ctx, tx); err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	if err := store.manager.verifyShareProjectionTx(ctx, tx); err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	derivatives, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	columns, from := restoreArtifactSelect(store.manager.dialect), ` FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id`
	if derivatives {
		columns, from = restoreArtifactSelectAll(store.manager.dialect), restoreArtifactFromAll
	}
	where := `i.storage_key = ? AND i.status = 'staged' AND i.artifact_expected = '1'`
	if derivatives {
		where += restoreArtifactLive
	}
	row := tx.QueryRowContext(ctx, `SELECT `+columns+from+` WHERE `+where, storageKey)
	record, err := scanRestoreArtifact(row)
	if err == sql.ErrNoRows {
		return intake.RestoreArtifactRecord{}, false, nil
	}
	if err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	if err := store.manager.verifyRestoreArtifactAuthorityTx(ctx, tx, record); err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	return record, true, nil
}

type restoreArtifactScanner interface{ Scan(...interface{}) error }

func scanRestoreArtifact(scanner restoreArtifactScanner) (intake.RestoreArtifactRecord, error) {
	var record intake.RestoreArtifactRecord
	var identity sql.NullString
	var expectedSize, receivedSize, resourceOwner int64
	var resourceStatus string
	var checksum []byte
	var reserveAudits, commitAudits, failureAudits, recoveryAudits, activeQuotas, releasedQuotas, resourceAudits, deleteAudits, restoreAudits int64
	var reserveActor, commitActor, resourceActor sql.NullInt64
	var reserveAfter, commitAfter, resourceAction, resourceAfter sql.NullString
	if err := scanner.Scan(&record.ResourceID, &record.OwnerID, &resourceOwner, &resourceStatus, &record.StorageKey, &record.ArtifactID, &identity, &expectedSize, &receivedSize, &checksum,
		&reserveAudits, &reserveActor, &reserveAfter, &commitAudits, &commitActor, &commitAfter, &failureAudits, &recoveryAudits, &activeQuotas, &releasedQuotas,
		&resourceAudits, &resourceAction, &resourceActor, &resourceAfter, &deleteAudits, &restoreAudits); err != nil {
		if err == sql.ErrNoRows {
			return intake.RestoreArtifactRecord{}, sql.ErrNoRows
		}
		return intake.RestoreArtifactRecord{}, ErrInternal
	}
	if identity.Valid {
		record.PriorIdentity = identity.String
	}
	record.Derivative = resourceStatus == "derivative"
	record.Size = expectedSize
	record.SHA256 = hex.EncodeToString(checksum)
	var reserveObject map[string]interface{}
	reserveDecoded := reserveAfter.Valid && decodeCanonicalObject(reserveAfter.String, &reserveObject) == nil
	reserveOwner, reserveSize, _, _, reserveFieldsOK := parseIntakeReservationAuditState(reserveObject, record.StorageKey)
	var commitObject map[string]interface{}
	commitValid := commitAfter.Valid && decodeCanonicalObject(commitAfter.String, &commitObject) == nil
	commitOwner, commitOwnerOK := auditIntegerField(commitObject, "owner_id")
	commitSize, commitSizeOK := auditIntegerField(commitObject, "size")
	commitSHA, commitSHAOK := auditStringField(commitObject, "sha256")
	commitDurability, durabilityOK := auditStringField(commitObject, "durability")
	var resourceObject map[string]interface{}
	resourceValid := resourceAfter.Valid && decodeCanonicalObject(resourceAfter.String, &resourceObject) == nil
	resourceOwnerValue, resourceOwnerOK := auditIntegerField(resourceObject, "owner_id")
	resourceSize, resourceSizeOK := auditIntegerField(resourceObject, "size")
	resourceSHA, resourceSHAOK := auditStringField(resourceObject, "sha256")
	_, resourceBindingPresent := resourceObject["binding"]
	auditBindingVersion, resourceVersionOK := auditIntegerField(resourceObject, "binding_version")
	resourceFieldsOK := auditExactFields(resourceObject, "owner_id", "sha256", "size") ||
		resourceBindingPresent && auditExactFields(resourceObject, "binding", "owner_id", "sha256", "size") ||
		resourceBindingPresent && auditExactFields(resourceObject, "binding", "binding_version", "owner_id", "sha256", "size") && resourceVersionOK && auditBindingVersion == resourceBindingVersion
	legacyAdoption := resourceAction.Valid && resourceAction.String == "resource.adopt"
	reserveValid := reserveAudits == 1 && reserveActor.Valid && reserveActor.Int64 == record.OwnerID && reserveDecoded && reserveFieldsOK && reserveOwner == record.OwnerID && reserveSize == record.Size
	quotaValid := activeQuotas == 0 && releasedQuotas == 1
	resourceValidForArtifact := !record.Derivative && resourceOwner == record.OwnerID && (resourceStatus == ResourceStatusActive || resourceStatus == ResourceStatusDeleted) &&
		(resourceStatus == ResourceStatusActive && deleteAudits == restoreAudits || resourceStatus == ResourceStatusDeleted && deleteAudits == restoreAudits+1) &&
		resourceAudits == 1 && resourceAction.Valid && auditReasonIn(resourceAction.String, "resource.create", "resource.adopt") &&
		resourceActor.Valid && resourceActor.Int64 == record.OwnerID && resourceValid && resourceFieldsOK && resourceOwnerOK && resourceOwnerValue == record.OwnerID &&
		resourceSizeOK && resourceSize == record.Size && resourceSHAOK && resourceSHA == record.SHA256
	if record.Derivative {
		resourceValidForArtifact = resourceOwner == record.OwnerID && resourceAudits == 0 && deleteAudits == 0 && restoreAudits == 0
	}
	if legacyAdoption {
		reserveValid = reserveAudits == 0 || reserveValid
		quotaValid = activeQuotas == 0 && (releasedQuotas == 0 || releasedQuotas == 1)
	}
	if _, err := validateStorageKey(record.StorageKey); err != nil {
		return intake.RestoreArtifactRecord{}, ErrAuditIntegrity
	}
	_, artifactKeyErr := validateStorageKey(record.ArtifactID)
	if record.ResourceID <= 0 || record.OwnerID <= 0 || !resourceValidForArtifact ||
		artifactKeyErr != nil || record.ArtifactID == record.StorageKey ||
		identity.Valid && !validArtifactIdentity(identity.String) || expectedSize < 0 || receivedSize != expectedSize || len(checksum) != 32 ||
		!reserveValid ||
		commitAudits != 1 || !commitActor.Valid || commitActor.Int64 != record.OwnerID || !commitValid || !auditExactFields(commitObject, "durability", "owner_id", "sha256", "size") ||
		!commitOwnerOK || commitOwner != record.OwnerID || !commitSizeOK || commitSize != record.Size || !commitSHAOK || commitSHA != record.SHA256 || !durabilityOK ||
		!auditReasonIn(commitDurability, string(intake.DurabilityFileAndDirectorySynced), string(intake.DurabilityFileSyncedDirectoryUnsupported)) ||
		failureAudits != 0 || recoveryAudits != 0 || !quotaValid {
		return intake.RestoreArtifactRecord{}, ErrAuditIntegrity
	}
	return record, nil
}

func (m *Manager) verifyRestoreArtifactAuthorityTx(ctx context.Context, tx *sql.Tx, record intake.RestoreArtifactRecord) error {
	if record.Derivative {
		return m.verifyDerivativeRestoreAuthorityTx(ctx, tx, record)
	}
	if err := m.verifyResourceAuditRowsTx(ctx, tx, record); err != nil {
		return err
	}
	return m.verifyResourceArtifactAuthorityTx(ctx, tx, record)
}

func (m *Manager) verifyDerivativeRestoreAuthorityTx(ctx context.Context, tx *sql.Tx, record intake.RestoreArtifactRecord) error {
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_upload_intakes i
		JOIN m4_blobs b ON b.id = i.id AND b.source_intake_id = i.id
		JOIN resource_derivatives d ON d.blob_id = b.id
		JOIN m4_resources r ON r.id = d.resource_id
		JOIN storage_quota_objects o ON o.target_type = 'derivative' AND o.target_id = d.id
		JOIN storage_quota_reservations q ON q.purpose = 'derivative' AND q.subject_id = i.id
		WHERE i.id = ? AND i.user_id = ? AND i.status = 'staged' AND i.artifact_expected = '1'
		AND b.owner_user_id = i.user_id AND r.owner_user_id = i.user_id AND b.storage_key = i.storage_key
		AND b.artifact_id = i.artifact_id AND b.artifact_identity = i.artifact_identity
		AND b.size_bytes = i.received_size AND b.sha256 = i.content_sha256 AND b.state = 'accounted'
		AND b.declared_mime = 'image/png' AND b.detected_mime = 'image/png'
		AND o.user_id = i.user_id AND o.charged_bytes = i.received_size AND o.charged_count = 0 AND o.state = 'accounted'
		AND q.user_id = i.user_id AND q.reserved_bytes = i.received_size AND q.reserved_count = 0 AND q.state = 'committed'`, record.ResourceID, record.OwnerID).Scan(&count); err != nil || count != 1 {
		return ErrAuditIntegrity
	}
	metadata, _, err := m.readIntakeReservationMetadataAudit(ctx, tx, record.StorageKey, record.OwnerID, record.Size)
	if err != nil || metadata.Derivative == nil {
		return ErrAuditIntegrity
	}
	var resourceID, version, width, height int64
	var kind string
	if err := tx.QueryRowContext(ctx, `SELECT resource_id, kind, generator_version, width, height FROM resource_derivatives WHERE blob_id = ?`, record.ResourceID).Scan(&resourceID, &kind, &version, &width, &height); err != nil ||
		resourceID != metadata.Derivative.ResourceID || kind != metadata.Derivative.Kind || version != metadata.Derivative.GeneratorVersion || width != metadata.Derivative.Width || height != metadata.Derivative.Height {
		return ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action IN ('upload.reserved', 'upload.committed') ORDER BY event_id`, record.StorageKey)
	if err != nil {
		return ErrInternal
	}
	count = 0
	for rows.Next() {
		if _, _, _, err := m.verifyAuditEventRow(rows); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		count++
	}
	if err := rows.Err(); err != nil || rows.Close() != nil || count != 2 {
		return ErrAuditIntegrity
	}
	if _, _, err := m.restoreArtifactHistoryTx(ctx, tx, record); err != nil {
		return err
	}
	return nil
}

// VerifyCommittedResourceProjection authenticates every live Resource/intake
// row against its immutable upload and Resource audit history.
func (m *Manager) VerifyCommittedResourceProjection(ctx context.Context) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	return m.verifyCommittedResourceProjectionTx(ctx, tx)
}

// VerifyStorageQuota verifies the quota aggregates, reservations, and object
// charges against their authoritative rows.
func (m *Manager) VerifyStorageQuota(ctx context.Context) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	active, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if !active {
		return ErrNotFound
	}
	var missingAccounts int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users u LEFT JOIN storage_quota_accounts a ON a.user_id = u.id WHERE a.user_id IS NULL`).Scan(&missingAccounts); err != nil {
		return ErrInternal
	}
	if missingAccounts != 0 {
		return fmt.Errorf("%w: storage quota account inventory", ErrAuditIntegrity)
	}
	rows, err := tx.QueryContext(ctx, `SELECT a.user_id, a.policy_version, a.limit_bytes, a.limit_count, a.committed_bytes, a.reserved_bytes, a.committed_count, a.reserved_count, (SELECT COALESCE(SUM(o.charged_bytes), 0) FROM storage_quota_objects o WHERE o.user_id = a.user_id AND o.state = 'accounted'), (SELECT COALESCE(SUM(r.reserved_bytes), 0) FROM storage_quota_reservations r WHERE r.user_id = a.user_id AND r.state = 'active'), (SELECT COALESCE(SUM(o.charged_count), 0) FROM storage_quota_objects o WHERE o.user_id = a.user_id AND o.state = 'accounted'), (SELECT COALESCE(SUM(r.reserved_count), 0) FROM storage_quota_reservations r WHERE r.user_id = a.user_id AND r.state = 'active') FROM storage_quota_accounts a`)
	if err != nil {
		return ErrInternal
	}
	defer rows.Close()
	type quotaAccountSnapshot struct {
		userID, policyVersion, limitBytes, limitCount, committedBytes, reservedBytes, committedCount, reservedCount int64
		expectedCommittedBytes, expectedReservedBytes, expectedCommittedCount, expectedReservedCount                int64
	}
	var snapshots []quotaAccountSnapshot
	for rows.Next() {
		var snapshot quotaAccountSnapshot
		if err := rows.Scan(&snapshot.userID, &snapshot.policyVersion, &snapshot.limitBytes, &snapshot.limitCount, &snapshot.committedBytes, &snapshot.reservedBytes, &snapshot.committedCount, &snapshot.reservedCount, &snapshot.expectedCommittedBytes, &snapshot.expectedReservedBytes, &snapshot.expectedCommittedCount, &snapshot.expectedReservedCount); err != nil {
			return ErrInternal
		}
		snapshots = append(snapshots, snapshot)
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	for _, snapshot := range snapshots {
		policy, err := m.effectivePolicyTx(ctx, tx, snapshot.userID)
		if err != nil || snapshot.policyVersion != storagePolicyVersion(policy) || snapshot.limitBytes != policy.NumericLimits.StorageQuotaBytes || snapshot.limitCount != policy.NumericLimits.MaxFileCount || snapshot.committedBytes != snapshot.expectedCommittedBytes || snapshot.reservedBytes != snapshot.expectedReservedBytes || snapshot.committedCount != snapshot.expectedCommittedCount || snapshot.reservedCount != snapshot.expectedReservedCount {
			return fmt.Errorf("%w: storage quota account %d aggregate or policy (err=%v snapshot=%d/%d/%d/%d/%d/%d/%d expected=%d/%d/%d/%d policy=%d/%d/%d)", ErrAuditIntegrity, snapshot.userID, err, snapshot.policyVersion, snapshot.limitBytes, snapshot.limitCount, snapshot.committedBytes, snapshot.reservedBytes, snapshot.committedCount, snapshot.reservedCount, snapshot.expectedCommittedBytes, snapshot.expectedReservedBytes, snapshot.expectedCommittedCount, snapshot.expectedReservedCount, storagePolicyVersion(policy), policy.NumericLimits.StorageQuotaBytes, policy.NumericLimits.MaxFileCount)
		}
	}
	var orphan int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_reservations r LEFT JOIN storage_quota_accounts a ON a.user_id = r.user_id WHERE a.user_id IS NULL OR r.state = 'active' AND r.finalized_at IS NOT NULL OR r.state <> 'active' AND r.finalized_at IS NULL`).Scan(&orphan); err != nil {
		return ErrInternal
	}
	if orphan != 0 {
		return fmt.Errorf("%w: storage quota reservation inventory", ErrAuditIntegrity)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects o LEFT JOIN storage_quota_accounts a ON a.user_id = o.user_id WHERE a.user_id IS NULL OR o.state = 'accounted' AND o.released_at IS NOT NULL OR o.state = 'released' AND o.released_at IS NULL`).Scan(&orphan); err != nil {
		return ErrInternal
	}
	if orphan != 0 {
		return fmt.Errorf("%w: storage quota object inventory", ErrAuditIntegrity)
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects o LEFT JOIN m4_resources r ON r.id = o.target_id AND o.target_type = 'resource' LEFT JOIN m4_blobs b ON b.id = r.blob_id WHERE o.target_type = 'resource' AND o.state = 'accounted' AND (r.id IS NULL OR b.id IS NULL OR r.owner_user_id <> o.user_id OR b.owner_user_id <> o.user_id OR b.size_bytes <> o.charged_bytes OR b.state <> 'accounted' OR o.charged_count <> 1)`).Scan(&orphan); err != nil {
		return ErrInternal
	}
	if orphan != 0 {
		return fmt.Errorf("%w: storage quota resource binding", ErrAuditIntegrity)
	}
	derivativeActive, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if derivativeActive {
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects o LEFT JOIN resource_derivatives d ON d.id = o.target_id AND o.target_type = 'derivative' LEFT JOIN m4_resources r ON r.id = d.resource_id LEFT JOIN m4_blobs b ON b.id = d.blob_id WHERE o.target_type = 'derivative' AND o.state = 'accounted' AND (d.id IS NULL OR r.id IS NULL OR b.id IS NULL OR r.owner_user_id <> o.user_id OR b.owner_user_id <> o.user_id OR b.size_bytes <> o.charged_bytes OR b.state <> 'accounted' OR o.charged_count <> 0)`).Scan(&orphan); err != nil {
			return ErrInternal
		}
		if orphan != 0 {
			return fmt.Errorf("%w: storage quota derivative binding", ErrAuditIntegrity)
		}
	}
	return m.verifyReleasedResourceChargesTx(ctx, tx)
}

func (m *Manager) verifyCommittedResourceProjectionTx(ctx context.Context, tx *sql.Tx) error {
	if err := verifyRestoreProjection(ctx, tx); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m2_resources ORDER BY id`)
	if err != nil {
		return ErrInternal
	}
	resourceIDs := make(map[int64]struct{})
	resourceOwners := make(map[int64]int64)
	for rows.Next() {
		var resourceID int64
		if err := rows.Scan(&resourceID); err != nil || resourceID <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		resourceIDs[resourceID] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	ownerRows, err := tx.QueryContext(ctx, `SELECT id, owner_id FROM m2_resources ORDER BY id`)
	if err != nil {
		return ErrInternal
	}
	for ownerRows.Next() {
		var resourceID, ownerID int64
		if err := ownerRows.Scan(&resourceID, &ownerID); err != nil || resourceID <= 0 || ownerID <= 0 {
			_ = ownerRows.Close()
			return ErrAuditIntegrity
		}
		resourceOwners[resourceID] = ownerID
	}
	if err := ownerRows.Err(); err != nil {
		_ = ownerRows.Close()
		return ErrInternal
	}
	if err := ownerRows.Close(); err != nil || len(resourceOwners) != len(resourceIDs) {
		return ErrInternal
	}
	deleteAuthority, err := m.resourceActorAuthoritiesTx(ctx, tx, resourceOwners)
	if err != nil {
		return err
	}
	for resourceID := range resourceIDs {
		if _, err := m.verifiedResourceRecordModeTx(ctx, tx, resourceID, deleteAuthority); err != nil {
			return err
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT target_id FROM m1_audit_events WHERE target_type = 'resource' AND action IN ('resource.create', 'resource.adopt', 'resource.seal', 'resource.authority_transition', 'resource.delete', 'resource.restore')`)
	if err != nil {
		return ErrInternal
	}
	defer rows.Close()
	for rows.Next() {
		var targetID string
		if err := rows.Scan(&targetID); err != nil {
			return ErrInternal
		}
		resourceID, err := strconv.ParseInt(targetID, 10, 64)
		if err != nil || resourceID <= 0 || strconv.FormatInt(resourceID, 10) != targetID {
			return ErrAuditIntegrity
		}
		if _, exists := resourceIDs[resourceID]; !exists {
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	return m.verifyShareProjectionTx(ctx, tx)
}

func (m *Manager) verifiedResourceRecordTx(ctx context.Context, tx *sql.Tx, resourceID int64) (intake.RestoreArtifactRecord, error) {
	return m.verifiedResourceRecordModeTx(ctx, tx, resourceID, nil)
}

func (m *Manager) verifiedResourceRecordModeTx(ctx context.Context, tx *sql.Tx, resourceID int64, deleteAuthority map[int64]bool) (intake.RestoreArtifactRecord, error) {
	if resourceID <= 0 {
		return intake.RestoreArtifactRecord{}, ErrAuditIntegrity
	}
	projection, err := m.readResourceProjectionTx(ctx, tx, resourceID)
	if err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	row := tx.QueryRowContext(ctx, `SELECT `+restoreArtifactSelect(m.dialect)+`
		FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id
		WHERE i.id = ? AND i.status = 'staged' AND i.artifact_expected = '1'`, resourceID)
	record, err := scanRestoreArtifact(row)
	if err == sql.ErrNoRows {
		return intake.RestoreArtifactRecord{}, ErrNotFound
	}
	if err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	if projection.restoreRecord() != record {
		return intake.RestoreArtifactRecord{}, ErrAuditIntegrity
	}
	if err := m.verifyResourceAuditRowsTx(ctx, tx, record); err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	if err := m.verifyResourceArtifactAuthorityModeTx(ctx, tx, record, deleteAuthority); err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	return record, err
}

func (m *Manager) verifyResourceAuditRowsTx(ctx context.Context, tx *sql.Tx, record intake.RestoreArtifactRecord) error {
	targets := []struct {
		targetType string
		targetID   string
		actions    string
		minimum    int
		maximum    int
	}{
		{targetType: "upload", targetID: record.StorageKey, actions: "'upload.reserved'", minimum: 0, maximum: 1},
		{targetType: "upload", targetID: record.StorageKey, actions: "'upload.committed'", minimum: 1, maximum: 1},
		{targetType: "resource", targetID: strconv.FormatInt(record.ResourceID, 10), actions: "'resource.create', 'resource.adopt'", minimum: 1, maximum: 1},
		{targetType: "resource", targetID: strconv.FormatInt(record.ResourceID, 10), actions: "'resource.delete'", minimum: 0, maximum: 1 << 30},
		{targetType: "resource", targetID: strconv.FormatInt(record.ResourceID, 10), actions: "'resource.restore'", minimum: 0, maximum: 1 << 30},
		{targetType: "resource", targetID: strconv.FormatInt(record.ResourceID, 10), actions: "'resource.seal'", minimum: 0, maximum: 1},
		{targetType: "resource", targetID: strconv.FormatInt(record.ResourceID, 10), actions: "'resource.authority_transition'", minimum: 0, maximum: 1},
	}
	for _, target := range targets {
		rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = ? AND target_id = ? AND action IN (`+target.actions+`) ORDER BY event_id`, target.targetType, target.targetID)
		if err != nil {
			return ErrInternal
		}
		count := 0
		for rows.Next() {
			if _, _, _, err := m.verifyAuditEventRow(rows); err != nil {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			count++
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		if err := rows.Close(); err != nil {
			return ErrInternal
		}
		if count < target.minimum || count > target.maximum {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) verifyResourceArtifactAuthorityTx(ctx context.Context, tx *sql.Tx, record intake.RestoreArtifactRecord) error {
	return m.verifyResourceArtifactAuthorityModeTx(ctx, tx, record, nil)
}

func (m *Manager) verifyResourceArtifactAuthorityModeTx(ctx context.Context, tx *sql.Tx, record intake.RestoreArtifactRecord, deleteAuthority map[int64]bool) error {
	projection, err := m.readResourceProjectionTx(ctx, tx, record.ResourceID)
	if err != nil || projection.restoreRecord() != record {
		return ErrAuditIntegrity
	}
	restores, initialIdentity, err := m.restoreArtifactHistoryTx(ctx, tx, record)
	if err != nil {
		return err
	}
	return m.verifyResourceLifecycleReplayTx(ctx, tx, projection, initialIdentity, restores, deleteAuthority)
}

func (m *Manager) restoreArtifactHistoryTx(ctx context.Context, tx *sql.Tx, record intake.RestoreArtifactRecord) ([]restoredResourceIdentity, string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind' ORDER BY event_id`, record.StorageKey)
	if err != nil {
		return nil, "", ErrInternal
	}
	restores := make([]restoredResourceIdentity, 0)
	for rows.Next() {
		eventID, _, _, event, err := m.verifyStoredAuditEventRow(rows)
		if err != nil {
			_ = rows.Close()
			return nil, "", ErrAuditIntegrity
		}
		if event.ActorUserID != nil || event.AuthMethod != AuthMethodSystem || event.Metadata.Source != SourceCLI ||
			event.Metadata.RequestID != "operator-restore-rebind" || event.Event.TargetType != "upload" ||
			event.Event.Result != "success" || event.Event.Reason != "restored_artifact_rebound" ||
			!auditExactFields(event.Event.Before, "artifact_identity", "prepare_event_id") ||
			!auditExactFields(event.Event.After, "artifact_id", "artifact_identity", "marker_restored", "owner_id", "resource_id", "sha256", "size") {
			_ = rows.Close()
			return nil, "", ErrAuditIntegrity
		}
		priorIdentity, priorOK := auditStringField(event.Event.Before, "artifact_identity")
		artifactID, artifactOK := auditStringField(event.Event.After, "artifact_id")
		identity, identityOK := auditStringField(event.Event.After, "artifact_identity")
		ownerID, ownerOK := auditIntegerField(event.Event.After, "owner_id")
		resourceID, resourceOK := auditIntegerField(event.Event.After, "resource_id")
		size, sizeOK := auditIntegerField(event.Event.After, "size")
		sha256, shaOK := auditStringField(event.Event.After, "sha256")
		if !priorOK || !identityOK || !validArtifactIdentity(identity) || len(restores) != 0 && priorIdentity != restores[len(restores)-1].newIdentity ||
			!artifactOK || artifactID != record.ArtifactID || !ownerOK || ownerID != record.OwnerID || !resourceOK || resourceID != record.ResourceID ||
			!sizeOK || size != record.Size || !shaOK || sha256 != record.SHA256 {
			_ = rows.Close()
			return nil, "", ErrAuditIntegrity
		}
		restores = append(restores, restoredResourceIdentity{eventID: eventID, priorIdentity: priorIdentity, newIdentity: identity})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, "", ErrInternal
	}
	if err := rows.Close(); err != nil {
		return nil, "", ErrInternal
	}
	if len(restores) != 0 && restores[len(restores)-1].newIdentity != record.PriorIdentity {
		return nil, "", ErrAuditIntegrity
	}
	initialIdentity := record.PriorIdentity
	if len(restores) != 0 {
		initialIdentity = restores[0].priorIdentity
	}
	if !validArtifactIdentity(initialIdentity) {
		return nil, "", ErrAuditIntegrity
	}
	return restores, initialIdentity, nil
}

// verifyResourceLifecycleReplayTx authenticates the resource state machine at
// every lifecycle event. The final row is not sufficient: a later restore must
// not make an earlier delete appear to have used the current artifact identity.
func (m *Manager) verifyResourceLifecycleReplayTx(ctx context.Context, tx *sql.Tx, projection resourceProjection, initialIdentity string, restores []restoredResourceIdentity, authorized map[int64]bool) error {
	resourceID := strconv.FormatInt(projection.ResourceID, 10)
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action IN ('resource.create', 'resource.adopt', 'resource.seal', 'resource.authority_transition', 'resource.delete', 'resource.restore') ORDER BY event_id`, resourceID)
	if err != nil {
		return ErrInternal
	}
	defer rows.Close()
	events := make([]resourceLifecycleAuditEvent, 0)
	for rows.Next() {
		id, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil || id <= 0 || occurred <= 0 {
			return ErrAuditIntegrity
		}
		events = append(events, resourceLifecycleAuditEvent{id: id, occurred: occurred, record: record})
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	if len(events) == 0 {
		return ErrAuditIntegrity
	}
	if events[0].record.Event.Action != "resource.create" && events[0].record.Event.Action != "resource.adopt" {
		return ErrAuditIntegrity
	}
	lifecycle := events[0]
	if authorized == nil {
		authorized, err = m.lifecycleAuthoritiesTx(ctx, tx, events, projection.OwnerID, 0)
		if err != nil {
			return err
		}
	}
	for _, restore := range restores {
		if restore.eventID <= lifecycle.id {
			return ErrAuditIntegrity
		}
	}
	state := projection
	state.ArtifactIdentity = sql.NullString{String: initialIdentity, Valid: true}
	state.Status = ResourceStatusActive
	state.DeletedAt = sql.NullInt64{}
	state.UpdatedAt = projection.CreatedAt
	if err := m.verifyResourceLifecycleStartTx(ctx, tx, projection, initialIdentity, lifecycle); err != nil {
		return err
	}
	_, lifecycleBindingPresent := lifecycle.record.Event.After["binding"]
	legacyCreate := lifecycle.record.Event.Action == "resource.create" && !lifecycleBindingPresent
	if lifecycle.record.Event.Action == "resource.adopt" {
		state.UpdatedAt = lifecycle.occurred
	}
	sealed, transitioned := false, false
	for _, item := range events[1:] {
		identity := resourceIdentityAtRestoreEvent(initialIdentity, restores, item.id)
		state.ArtifactIdentity = sql.NullString{String: identity, Valid: true}
		switch item.record.Event.Action {
		case "resource.seal":
			if sealed || item.id <= lifecycle.id || item.occurred < state.UpdatedAt || !m.verifyResourceSealEvent(projection, state, item) {
				return ErrAuditIntegrity
			}
			sealed = true
		case "resource.authority_transition":
			if transitioned || item.id <= lifecycle.id || item.occurred < state.UpdatedAt {
				return ErrAuditIntegrity
			}
			if err := m.verifyResourceAuthorityTransitionEvent(state, item.record); err != nil {
				return err
			}
			transitioned = true
		case "resource.delete", "resource.restore":
			if item.occurred < state.UpdatedAt || item.record.Event.Action == "resource.restore" && state.Status != ResourceStatusDeleted || item.record.Event.Action == "resource.delete" && state.Status != ResourceStatusActive {
				return ErrAuditIntegrity
			}
			if err := m.verifyResourceLifecycleEvent(ctx, tx, state, item, authorized); err != nil {
				return err
			}
			if item.record.Event.Action == "resource.delete" {
				state.Status = ResourceStatusDeleted
				state.DeletedAt = sql.NullInt64{Int64: item.occurred, Valid: true}
			} else {
				state.Status = ResourceStatusActive
				state.DeletedAt = sql.NullInt64{}
			}
			state.UpdatedAt = item.occurred
		default:
			return ErrAuditIntegrity
		}
	}
	if legacyCreate && !sealed {
		return ErrAuditIntegrity
	}
	if len(restores) != 0 {
		state.ArtifactIdentity = sql.NullString{String: restores[len(restores)-1].newIdentity, Valid: true}
	}
	if !sameResourceProjection(state, projection) {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyResourceLifecycleStartTx(ctx context.Context, tx *sql.Tx, projection resourceProjection, initialIdentity string, lifecycle resourceLifecycleAuditEvent) error {
	commit, err := m.singleResourceAuthorityEventTx(ctx, tx, "upload", projection.StorageKey, "'upload.committed'")
	if err != nil || commit.record.Event.Action != "upload.committed" || commit.record.ActorUserID == nil ||
		*commit.record.ActorUserID != projection.OwnerID {
		return ErrAuditIntegrity
	}
	ownerID, ownerOK := auditIntegerField(lifecycle.record.Event.After, "owner_id")
	size, sizeOK := auditIntegerField(lifecycle.record.Event.After, "size")
	checksum, checksumOK := auditStringField(lifecycle.record.Event.After, "sha256")
	if !ownerOK || ownerID != projection.OwnerID || !sizeOK || size != projection.ExpectedSize || !checksumOK ||
		checksum != hex.EncodeToString(projection.SHA256) || !auditExactFields(lifecycle.record.Event.Before) {
		return ErrAuditIntegrity
	}
	if lifecycle.record.Event.Action == "resource.create" {
		state := projection
		state.ArtifactIdentity = sql.NullString{String: initialIdentity, Valid: true}
		state.Status = ResourceStatusActive
		state.DeletedAt = sql.NullInt64{}
		state.UpdatedAt = projection.CreatedAt
		binding, bindingOK := auditStringField(lifecycle.record.Event.After, "binding")
		version, versionOK := auditIntegerField(lifecycle.record.Event.After, "binding_version")
		legacyRecord := projection.restoreRecord()
		legacyRecord.PriorIdentity = initialIdentity
		legacyBinding := hex.EncodeToString(m.resourceArtifactBinding(legacyRecord))
		versioned := auditExactFields(lifecycle.record.Event.After, "binding", "binding_version", "owner_id", "sha256", "size") &&
			bindingOK && binding == hex.EncodeToString(m.resourceProjectionBinding(state)) && versionOK && version == resourceBindingVersion
		legacyBound := auditExactFields(lifecycle.record.Event.After, "binding", "owner_id", "sha256", "size") && bindingOK && binding == legacyBinding
		basic := auditExactFields(lifecycle.record.Event.After, "owner_id", "sha256", "size")
		if lifecycle.id != commit.eventID+1 || lifecycle.occurred != commit.occurred || lifecycle.occurred != projection.CreatedAt ||
			lifecycle.record.ActorUserID == nil || *lifecycle.record.ActorUserID != projection.OwnerID ||
			!resourceCreateAuthMethodMatches(lifecycle.record.AuthMethod, commit.record.AuthMethod) || lifecycle.record.Metadata != commit.record.Metadata ||
			!(basic || legacyBound || versioned) {
			return ErrAuditIntegrity
		}
		return nil
	}
	if lifecycle.record.Event.Action != "resource.adopt" || lifecycle.id <= commit.eventID || lifecycle.occurred < projection.CreatedAt ||
		lifecycle.record.ActorUserID == nil || *lifecycle.record.ActorUserID != projection.OwnerID || lifecycle.record.AuthMethod != AuthMethodSystem ||
		lifecycle.record.Metadata.Source != SourceSystem || lifecycle.record.Metadata.RequestID != "system-resource-reconciler" ||
		!auditExactFields(lifecycle.record.Event.After, "owner_id", "sha256", "size") {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyResourceSealEvent(projection resourceProjection, state resourceProjection, item resourceLifecycleAuditEvent) bool {
	if item.record.Event.TargetType != "resource" || item.record.Event.Result != "success" || item.record.Event.Reason != "resource_projection_authenticated" ||
		item.record.ActorUserID != nil || item.record.AuthMethod != AuthMethodSystem || item.record.Metadata.Source != SourceSystem ||
		item.record.Metadata.RequestID != "system-resource-sealer" || !auditExactFields(item.record.Event.Before) || !auditExactFields(item.record.Event.After, "binding") {
		return false
	}
	binding, ok := auditStringField(item.record.Event.After, "binding")
	if !ok || !projection.ArtifactIdentity.Valid || !state.ArtifactIdentity.Valid {
		return false
	}
	record := projection.restoreRecord()
	record.PriorIdentity = state.ArtifactIdentity.String
	return binding == hex.EncodeToString(m.resourceArtifactBinding(record))
}

func (m *Manager) verifyResourceAuthorityTransitionEvent(state resourceProjection, record auditRecord) error {
	binding, bindingOK := auditStringField(record.Event.After, "binding")
	version, versionOK := auditIntegerField(record.Event.After, "binding_version")
	inventoryDigest, digestOK := auditStringField(record.Event.After, "inventory_digest")
	disposition, dispositionOK := auditStringField(record.Event.After, "metadata_disposition")
	ownerID, ownerOK := auditIntegerField(record.Event.After, "owner_id")
	status, statusOK := auditStringField(record.Event.After, "status")
	if record.ActorUserID != nil || record.AuthMethod != AuthMethodSystem || record.Metadata.Source != SourceCLI || record.Metadata.RequestID != resourceAuthorityRequestID ||
		record.Event.TargetType != "resource" || record.Event.Result != "success" || record.Event.Reason != "operator_accepted_legacy_unauthenticated_metadata" ||
		!auditExactFields(record.Event.Before, "binding_version") || record.Event.Before["binding_version"] != nil ||
		!auditExactFields(record.Event.After, "binding", "binding_version", "inventory_digest", "metadata_disposition", "owner_id", "status") ||
		!bindingOK || !versionOK || version != resourceBindingVersion || !digestOK || !validResourceAuthorityDigest(inventoryDigest) ||
		!dispositionOK || disposition != "original_filename_and_content_type_accepted_by_operator" || !ownerOK || ownerID != state.OwnerID ||
		!statusOK || status != state.Status ||
		binding != hex.EncodeToString(m.resourceProjectionBinding(state)) {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyResourceLifecycleEvent(ctx context.Context, tx *sql.Tx, state resourceProjection, item resourceLifecycleAuditEvent, authorized map[int64]bool) error {
	if item.record.Event.TargetType != "resource" || item.record.Event.Result != "success" || item.record.Event.Action != "resource.delete" && item.record.Event.Action != "resource.restore" {
		return ErrAuditIntegrity
	}
	beforeStatus, beforeOK := auditStringField(item.record.Event.Before, "status")
	afterStatus, afterOK := auditStringField(item.record.Event.After, "status")
	if !beforeOK || !afterOK {
		return ErrAuditIntegrity
	}
	if item.record.Event.Action == "resource.delete" {
		if beforeStatus != ResourceStatusActive || afterStatus != ResourceStatusDeleted || item.record.Event.Reason != "resource_deleted" {
			return ErrAuditIntegrity
		}
	} else if beforeStatus != ResourceStatusDeleted || afterStatus != ResourceStatusActive || item.record.Event.Reason != "resource_restored" {
		return ErrAuditIntegrity
	}
	if err := m.verifyResourceLifecycleActorAuthorityTx(ctx, tx, item.id, state.OwnerID, item.record, authorized); err != nil {
		return err
	}
	beforeBinding, beforeBindingOK := auditStringField(item.record.Event.Before, "binding")
	afterBinding, afterBindingOK := auditStringField(item.record.Event.After, "binding")
	if !beforeBindingOK && !afterBindingOK {
		// Status-only deletes are the historical v4/v5 schema. Restore never
		// had that schema and must always carry exact transition bindings.
		if item.record.Event.Action == "resource.delete" && auditExactFields(item.record.Event.Before, "status") && auditExactFields(item.record.Event.After, "status") {
			return nil
		}
		return ErrAuditIntegrity
	}
	if beforeBindingOK || afterBindingOK {
		if !auditExactFields(item.record.Event.Before, "binding", "binding_version", "status") || !auditExactFields(item.record.Event.After, "binding", "binding_version", "status") {
			return ErrAuditIntegrity
		}
		beforeVersion, beforeVersionOK := auditIntegerField(item.record.Event.Before, "binding_version")
		afterVersion, afterVersionOK := auditIntegerField(item.record.Event.After, "binding_version")
		before := state
		before.Status = ResourceStatusActive
		before.DeletedAt = sql.NullInt64{}
		if item.record.Event.Action == "resource.restore" {
			before.Status = ResourceStatusDeleted
			before.DeletedAt = sql.NullInt64{Int64: state.UpdatedAt, Valid: true}
		}
		after := before
		if item.record.Event.Action == "resource.delete" {
			after.Status = ResourceStatusDeleted
			after.DeletedAt = sql.NullInt64{Int64: item.occurred, Valid: true}
		} else {
			after.Status = ResourceStatusActive
			after.DeletedAt = sql.NullInt64{}
		}
		after.UpdatedAt = item.occurred
		if !beforeBindingOK || !afterBindingOK || !beforeVersionOK || beforeVersion != resourceBindingVersion || !afterVersionOK || afterVersion != resourceBindingVersion ||
			beforeBinding != hex.EncodeToString(m.resourceProjectionBinding(before)) || afterBinding != hex.EncodeToString(m.resourceProjectionBinding(after)) {
			return ErrAuditIntegrity
		}
		return nil
	}
	return ErrAuditIntegrity
}

func (m *Manager) verifyTransitionedResourceAuthority(ctx context.Context, tx *sql.Tx, projection resourceProjection, initialIdentity string, restores []restoredResourceIdentity,
	lifecycleEventID, lifecycleOccurred int64, lifecycleEvent auditRecord, deleteEventID, deleteOccurred int64, deleteEvent auditRecord, transitionEventID int64, transitionEvent auditRecord, deleteAuthority map[int64]bool) error {
	if transitionEventID <= lifecycleEventID || transitionEvent.ActorUserID != nil || transitionEvent.AuthMethod != AuthMethodSystem ||
		transitionEvent.Metadata.Source != SourceCLI || transitionEvent.Metadata.RequestID != resourceAuthorityRequestID {
		return ErrAuditIntegrity
	}
	ownerID, ownerOK := auditIntegerField(lifecycleEvent.Event.After, "owner_id")
	size, sizeOK := auditIntegerField(lifecycleEvent.Event.After, "size")
	checksum, checksumOK := auditStringField(lifecycleEvent.Event.After, "sha256")
	fieldsOK := auditExactFields(lifecycleEvent.Event.After, "owner_id", "sha256", "size") ||
		auditExactFields(lifecycleEvent.Event.After, "binding", "owner_id", "sha256", "size") ||
		auditExactFields(lifecycleEvent.Event.After, "binding", "binding_version", "owner_id", "sha256", "size")
	if !auditExactFields(lifecycleEvent.Event.Before) || !fieldsOK || !ownerOK || ownerID != projection.OwnerID || !sizeOK || size != projection.ExpectedSize ||
		!checksumOK || checksum != hex.EncodeToString(projection.SHA256) {
		return ErrAuditIntegrity
	}
	accepted := projection
	accepted.ArtifactIdentity = sql.NullString{String: resourceIdentityAtRestoreEvent(initialIdentity, restores, transitionEventID), Valid: true}
	if deleteEventID == 0 || deleteEventID > transitionEventID {
		accepted.Status = ResourceStatusActive
		accepted.DeletedAt = sql.NullInt64{}
		accepted.UpdatedAt = accepted.CreatedAt
		if lifecycleEvent.Event.Action == "resource.adopt" {
			accepted.UpdatedAt = lifecycleOccurred
		}
	} else {
		accepted.Status = ResourceStatusDeleted
	}
	binding, bindingOK := auditStringField(transitionEvent.Event.After, "binding")
	bindingVersion, versionOK := auditIntegerField(transitionEvent.Event.After, "binding_version")
	inventoryDigest, digestOK := auditStringField(transitionEvent.Event.After, "inventory_digest")
	disposition, dispositionOK := auditStringField(transitionEvent.Event.After, "metadata_disposition")
	transitionOwner, transitionOwnerOK := auditIntegerField(transitionEvent.Event.After, "owner_id")
	status, statusOK := auditStringField(transitionEvent.Event.After, "status")
	if !auditExactFields(transitionEvent.Event.Before, "binding_version") || transitionEvent.Event.Before["binding_version"] != nil ||
		!auditExactFields(transitionEvent.Event.After, "binding", "binding_version", "inventory_digest", "metadata_disposition", "owner_id", "status") ||
		!bindingOK || binding != hex.EncodeToString(m.resourceProjectionBinding(accepted)) || !versionOK || bindingVersion != resourceBindingVersion ||
		!digestOK || !validResourceAuthorityDigest(inventoryDigest) || !dispositionOK || disposition != "original_filename_and_content_type_accepted_by_operator" ||
		!transitionOwnerOK || transitionOwner != projection.OwnerID || !statusOK || status != accepted.Status {
		return ErrAuditIntegrity
	}
	if projection.Status == ResourceStatusActive {
		if deleteEventID != 0 {
			return ErrAuditIntegrity
		}
		return nil
	}
	if deleteEventID <= lifecycleEventID || !projection.DeletedAt.Valid || deleteOccurred != projection.DeletedAt.Int64 {
		return ErrAuditIntegrity
	}
	beforeStatus, beforeStatusOK := auditStringField(deleteEvent.Event.Before, "status")
	afterStatus, afterStatusOK := auditStringField(deleteEvent.Event.After, "status")
	if err := m.verifyResourceDeleteActorAuthorityModeTx(ctx, tx, deleteEventID, projection.OwnerID, deleteEvent, deleteAuthority); err != nil ||
		!beforeStatusOK || beforeStatus != ResourceStatusActive || !afterStatusOK || afterStatus != ResourceStatusDeleted {
		return ErrAuditIntegrity
	}
	if deleteEventID < transitionEventID {
		return nil
	}
	identityAtDelete := resourceIdentityAtRestoreEvent(initialIdentity, restores, deleteEventID)
	beforeDelete := accepted
	beforeDelete.Status = ResourceStatusActive
	beforeDelete.DeletedAt = sql.NullInt64{}
	beforeDelete.UpdatedAt = beforeDelete.CreatedAt
	if lifecycleEvent.Event.Action == "resource.adopt" {
		beforeDelete.UpdatedAt = lifecycleOccurred
	}
	beforeDelete.ArtifactIdentity = sql.NullString{String: identityAtDelete, Valid: true}
	afterDelete := beforeDelete
	afterDelete.Status = ResourceStatusDeleted
	afterDelete.DeletedAt = projection.DeletedAt
	afterDelete.UpdatedAt = projection.DeletedAt.Int64
	beforeBinding, beforeBindingOK := auditStringField(deleteEvent.Event.Before, "binding")
	beforeVersion, beforeVersionOK := auditIntegerField(deleteEvent.Event.Before, "binding_version")
	afterBinding, afterBindingOK := auditStringField(deleteEvent.Event.After, "binding")
	afterVersion, afterVersionOK := auditIntegerField(deleteEvent.Event.After, "binding_version")
	if !auditExactFields(deleteEvent.Event.Before, "binding", "binding_version", "status") || !auditExactFields(deleteEvent.Event.After, "binding", "binding_version", "status") ||
		!beforeBindingOK || beforeBinding != hex.EncodeToString(m.resourceProjectionBinding(beforeDelete)) || !afterBindingOK || afterBinding != hex.EncodeToString(m.resourceProjectionBinding(afterDelete)) ||
		!beforeVersionOK || beforeVersion != resourceBindingVersion || !afterVersionOK || afterVersion != resourceBindingVersion {
		return ErrAuditIntegrity
	}
	return nil
}

func resourceIdentityAtRestoreEvent(initial string, restores []restoredResourceIdentity, eventID int64) string {
	identity := initial
	for _, restore := range restores {
		if restore.eventID >= eventID {
			break
		}
		identity = restore.newIdentity
	}
	return identity
}

func validateRestoreBinding(binding intake.RestoreArtifactBinding, prepared bool) ([]byte, error) {
	checksum, checksumErr := hex.DecodeString(binding.SHA256)
	_, keyErr := validateStorageKey(binding.StorageKey)
	_, artifactErr := validateStorageKey(binding.ArtifactID)
	if binding.ResourceID <= 0 || binding.OwnerID <= 0 || keyErr != nil || artifactErr != nil || binding.StorageKey == binding.ArtifactID ||
		binding.PriorIdentity != "" && !validArtifactIdentity(binding.PriorIdentity) || !validArtifactIdentity(binding.NewIdentity) ||
		binding.Size < 0 || checksumErr != nil || len(checksum) != 32 || strings.ToLower(binding.SHA256) != binding.SHA256 ||
		prepared && binding.PrepareEventID <= 0 || !prepared && binding.PrepareEventID != 0 {
		return nil, ErrInvalidInput
	}
	return checksum, nil
}

func sameRestoreRecord(left, right intake.RestoreArtifactRecord) bool {
	return left == right
}

func (store *intakeStore) restoreRecordTx(ctx context.Context, tx *sql.Tx, storageKey string, lock bool) (intake.RestoreArtifactRecord, error) {
	if err := verifyRestoreProjection(ctx, tx); err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	if err := store.manager.verifyShareProjectionTx(ctx, tx); err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	derivatives, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	columns, from := restoreArtifactSelect(store.manager.dialect), ` FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id`
	if derivatives {
		columns, from = restoreArtifactSelectAll(store.manager.dialect), restoreArtifactFromAll
	}
	query := `SELECT ` + columns + from + ` WHERE i.storage_key = ? AND i.status = 'staged' AND i.artifact_expected = '1'`
	if derivatives {
		query += restoreArtifactLive
	}
	if lock && store.manager.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	record, err := scanRestoreArtifact(tx.QueryRowContext(ctx, query, storageKey))
	if err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	if err := store.manager.verifyRestoreArtifactAuthorityTx(ctx, tx, record); err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	return record, nil
}

func restorePrepareAuditRecord(binding intake.RestoreArtifactBinding) auditRecord {
	return auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
		TargetType: "upload", TargetID: binding.StorageKey, Action: "upload.restore_rebind.prepare", Result: "success", Reason: "restored_artifact_rebind_prepared",
		Before: map[string]interface{}{"artifact_identity": binding.PriorIdentity},
		After: map[string]interface{}{
			"artifact_id": binding.ArtifactID, "artifact_identity": binding.NewIdentity, "marker_restore_required": binding.MarkerRestored,
			"owner_id": binding.OwnerID, "resource_id": binding.ResourceID, "sha256": binding.SHA256, "size": binding.Size,
		},
	}}
}

func restoreCommitAuditRecord(binding intake.RestoreArtifactBinding) auditRecord {
	return auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
		TargetType: "upload", TargetID: binding.StorageKey, Action: "upload.restore_rebind", Result: "success", Reason: "restored_artifact_rebound",
		Before: map[string]interface{}{"artifact_identity": binding.PriorIdentity, "prepare_event_id": binding.PrepareEventID},
		After: map[string]interface{}{
			"artifact_id": binding.ArtifactID, "artifact_identity": binding.NewIdentity, "marker_restored": binding.MarkerRestored,
			"owner_id": binding.OwnerID, "resource_id": binding.ResourceID, "sha256": binding.SHA256, "size": binding.Size,
		},
	}}
}

func verifyRestoreAuditEvent(ctx context.Context, manager *Manager, query rowQueryer, eventID int64, expected auditRecord) error {
	if eventID <= 0 {
		return ErrAuditIntegrity
	}
	row := query.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, eventID)
	verifiedID, _, _, err := manager.verifyAuditEventRow(row)
	if err != nil || verifiedID != eventID {
		return ErrAuditIntegrity
	}
	expectedBefore, err := json.Marshal(expected.Event.Before)
	if err != nil {
		return ErrAuditIntegrity
	}
	expectedAfter, err := json.Marshal(expected.Event.After)
	if err != nil {
		return ErrAuditIntegrity
	}
	var count int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE event_id = ? AND actor_user_id IS NULL AND auth_method = ? AND target_type = ? AND target_id = ? AND action = ? AND result = ? AND reason = ? AND request_id = ? AND source_channel = ? AND before_json = ? AND after_json = ?`,
		eventID, expected.AuthMethod, expected.Event.TargetType, expected.Event.TargetID, expected.Event.Action, expected.Event.Result, expected.Event.Reason,
		expected.Metadata.RequestID, expected.Metadata.Source, string(expectedBefore), string(expectedAfter)).Scan(&count); err != nil || count != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func pendingRestoreBinding(ctx context.Context, manager *Manager, query rowQueryer, proposed intake.RestoreArtifactBinding) (intake.RestoreArtifactBinding, bool, error) {
	if err := manager.verifyAuditPresence(ctx, query); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	var eventID int64
	var targetID, action, beforeJSON, afterJSON string
	if err := query.QueryRowContext(ctx, `SELECT e.event_id, e.target_id, e.action, e.before_json, e.after_json FROM m1_audit_head h JOIN m1_audit_events e ON e.event_id = h.last_event_id WHERE h.id = 1`).Scan(&eventID, &targetID, &action, &beforeJSON, &afterJSON); err != nil {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	if action != "upload.restore_rebind.prepare" {
		return intake.RestoreArtifactBinding{}, false, nil
	}
	var before, after map[string]interface{}
	if decodeCanonicalObject(beforeJSON, &before) != nil || decodeCanonicalObject(afterJSON, &after) != nil {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	if targetID != proposed.StorageKey {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	prior, priorOK := auditStringField(before, "artifact_identity")
	artifactID, artifactOK := auditStringField(after, "artifact_id")
	newIdentity, identityOK := auditStringField(after, "artifact_identity")
	markerRequired, markerOK := auditBoolField(after, "marker_restore_required")
	ownerID, ownerOK := auditIntegerField(after, "owner_id")
	resourceID, resourceOK := auditIntegerField(after, "resource_id")
	size, sizeOK := auditIntegerField(after, "size")
	checksum, checksumOK := auditStringField(after, "sha256")
	pending := intake.RestoreArtifactBinding{RestoreArtifactRecord: intake.RestoreArtifactRecord{
		ResourceID: resourceID, OwnerID: ownerID, StorageKey: targetID, ArtifactID: artifactID, PriorIdentity: prior, Size: size, SHA256: checksum,
	}, NewIdentity: newIdentity, MarkerRestored: markerRequired, PrepareEventID: eventID}
	if !priorOK || !artifactOK || !identityOK || !markerOK || !ownerOK || !resourceOK || !sizeOK || !checksumOK ||
		!sameRestoreRecord(pending.RestoreArtifactRecord, proposed.RestoreArtifactRecord) || pending.NewIdentity != proposed.NewIdentity || !pending.MarkerRestored && proposed.MarkerRestored {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	if err := verifyRestoreAuditEvent(ctx, manager, query, eventID, restorePrepareAuditRecord(pending)); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	return pending, true, nil
}

func currentRestoreBeginID(ctx context.Context, query rowQueryer) (int64, error) {
	var beginID, finalizeID int64
	if err := query.QueryRowContext(ctx, `SELECT
		COALESCE(MAX(CASE WHEN action = 'operator.restore_begin' THEN event_id ELSE 0 END), 0),
		COALESCE(MAX(CASE WHEN action = 'operator.restore_finalize' THEN event_id ELSE 0 END), 0)
		FROM m1_audit_events`).Scan(&beginID, &finalizeID); err != nil {
		return 0, ErrInternal
	}
	if beginID <= finalizeID {
		return 0, ErrAuditIntegrity
	}
	return beginID, nil
}

func currentRestoreCommittedBinding(ctx context.Context, manager *Manager, query rowQueryer, record intake.RestoreArtifactRecord) (intake.RestoreArtifactBinding, bool, error) {
	beginID, err := currentRestoreBeginID(ctx, query)
	if err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	var count, eventID int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(event_id), 0) FROM m1_audit_events WHERE event_id > ? AND target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind'`, beginID, record.StorageKey).Scan(&count, &eventID); err != nil {
		return intake.RestoreArtifactBinding{}, false, ErrInternal
	}
	if count == 0 {
		return intake.RestoreArtifactBinding{}, false, nil
	}
	if count != 1 || eventID <= beginID+1 {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	row := query.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, eventID)
	verifiedID, _, _, committed, err := manager.verifyStoredAuditEventRow(row)
	if err != nil || verifiedID != eventID {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	priorIdentity, priorOK := auditStringField(committed.Event.Before, "artifact_identity")
	prepareEventID, prepareOK := auditIntegerField(committed.Event.Before, "prepare_event_id")
	artifactID, artifactOK := auditStringField(committed.Event.After, "artifact_id")
	newIdentity, identityOK := auditStringField(committed.Event.After, "artifact_identity")
	markerRestored, markerOK := auditBoolField(committed.Event.After, "marker_restored")
	ownerID, ownerOK := auditIntegerField(committed.Event.After, "owner_id")
	resourceID, resourceOK := auditIntegerField(committed.Event.After, "resource_id")
	size, sizeOK := auditIntegerField(committed.Event.After, "size")
	checksum, checksumOK := auditStringField(committed.Event.After, "sha256")
	binding := intake.RestoreArtifactBinding{RestoreArtifactRecord: intake.RestoreArtifactRecord{
		ResourceID: resourceID, OwnerID: ownerID, StorageKey: record.StorageKey, ArtifactID: artifactID, PriorIdentity: priorIdentity, Size: size, SHA256: checksum,
	}, NewIdentity: newIdentity, MarkerRestored: markerRestored, PrepareEventID: prepareEventID}
	if !priorOK || !prepareOK || !artifactOK || !identityOK || !markerOK || !ownerOK || !resourceOK || !sizeOK || !checksumOK ||
		prepareEventID <= beginID || eventID != prepareEventID+1 || newIdentity != record.PriorIdentity ||
		artifactID != record.ArtifactID || ownerID != record.OwnerID || resourceID != record.ResourceID || size != record.Size || checksum != record.SHA256 {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	if _, err := validateRestoreBinding(binding, true); err != nil {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	if err := verifyRestoreAuditEvent(ctx, manager, query, prepareEventID, restorePrepareAuditRecord(binding)); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	if err := verifyRestoreAuditEvent(ctx, manager, query, eventID, restoreCommitAuditRecord(binding)); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	return binding, true, nil
}

func (m *Manager) verifyCurrentRestoreArtifactsTx(ctx context.Context, tx *sql.Tx) error {
	beginID, err := currentRestoreBeginID(ctx, tx)
	if err != nil {
		return err
	}
	if err := verifyRestoreProjection(ctx, tx); err != nil {
		return err
	}
	derivatives, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	columns, from := restoreArtifactSelect(m.dialect), ` FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id`
	if derivatives {
		columns, from = restoreArtifactSelectAll(m.dialect), restoreArtifactFromAll
	}
	where := `i.status = 'staged' AND i.artifact_expected = '1'`
	if derivatives {
		where += restoreArtifactLive
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+columns+from+` WHERE `+where+` ORDER BY i.storage_key`)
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
		if err := m.verifyRestoreArtifactAuthorityTx(ctx, tx, record); err != nil {
			return err
		}
		if _, found, err := currentRestoreCommittedBinding(ctx, m, tx, record); err != nil {
			return err
		} else if !found {
			return ErrAuditIntegrity
		}
	}
	var intervalEvents int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE event_id > ?`, beginID).Scan(&intervalEvents); err != nil {
		return ErrInternal
	}
	if intervalEvents != int64(len(records))*2 {
		return ErrAuditIntegrity
	}
	return nil
}

func (store *intakeStore) PrepareRestoreArtifact(ctx context.Context, binding intake.RestoreArtifactBinding) (intake.RestoreArtifactBinding, bool, error) {
	if err := validateContext(ctx); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	if _, err := validateRestoreBinding(binding, false); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return intake.RestoreArtifactBinding{}, false, ErrInternal
	}
	defer rollback(tx)
	if err := store.manager.lockAuditAppendTx(ctx, tx); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	durable, err := store.restoreRecordTx(ctx, tx, binding.StorageKey, true)
	if err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	if !sameRestoreRecord(durable, binding.RestoreArtifactRecord) {
		return intake.RestoreArtifactBinding{}, false, intake.ErrUnsafeStorage
	}
	if completed, found, err := currentRestoreCommittedBinding(ctx, store.manager, tx, durable); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	} else if found {
		if binding.NewIdentity != completed.NewIdentity || binding.MarkerRestored {
			return intake.RestoreArtifactBinding{}, false, intake.ErrUnsafeStorage
		}
		return binding, false, nil
	}
	if pending, found, err := pendingRestoreBinding(ctx, store.manager, tx, binding); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	} else if found {
		return pending, true, nil
	}
	var duplicateIdentities int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_upload_intakes WHERE storage_key <> ? AND status = 'staged' AND artifact_expected = '1' AND artifact_identity = ?`, binding.StorageKey, binding.NewIdentity).Scan(&duplicateIdentities); err != nil || duplicateIdentities != 0 {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	if err := store.manager.appendAuditTx(ctx, tx, store.manager.now(), restorePrepareAuditRecord(binding)); err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&binding.PrepareEventID); err != nil || binding.PrepareEventID <= 0 {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	if err := tx.Commit(); err == nil {
		return binding, true, nil
	}
	verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	pending, found, verifyErr := pendingRestoreBinding(verificationCtx, store.manager, store.manager.db, binding)
	if verifyErr == nil && found && pending.PrepareEventID == binding.PrepareEventID {
		return pending, true, nil
	}
	return intake.RestoreArtifactBinding{}, false, intake.ErrRestoreRebindUnknown
}

func (store *intakeStore) CommitRestoreArtifact(ctx context.Context, binding intake.RestoreArtifactBinding) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	checksum, err := validateRestoreBinding(binding, true)
	if err != nil {
		return err
	}
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	if err := store.manager.lockAuditAppendTx(ctx, tx); err != nil {
		return err
	}
	durable, err := store.restoreRecordTx(ctx, tx, binding.StorageKey, true)
	if err != nil {
		return err
	}
	if !sameRestoreRecord(durable, binding.RestoreArtifactRecord) {
		if durable.PriorIdentity == binding.NewIdentity {
			return verifyRestoreCommit(ctx, store.manager, tx, binding, checksum)
		}
		return intake.ErrUnsafeStorage
	}
	if err := verifyRestoreAuditEvent(ctx, store.manager, tx, binding.PrepareEventID, restorePrepareAuditRecord(binding)); err != nil {
		return err
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return err
	}
	var contentProjection resourceProjection
	if contentActive {
		if binding.Derivative {
			if err := store.manager.verifyDerivativeRestoreAuthorityTx(ctx, tx, durable); err != nil {
				return err
			}
		} else {
			contentProjection, err = store.manager.readResourceProjectionTx(ctx, tx, binding.ResourceID)
			if err != nil {
				return err
			}
			if contentProjection.OwnerID != binding.OwnerID || contentProjection.ArtifactIdentity.String != binding.PriorIdentity ||
				!contentProjection.ArtifactIdentity.Valid {
				return ErrAuditIntegrity
			}
			if err := verifyContentAuthorityBlobTx(ctx, tx, contentProjection, store.manager); err != nil {
				return err
			}
		}
	}
	var auditHeadID int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&auditHeadID); err != nil || auditHeadID != binding.PrepareEventID {
		return ErrAuditIntegrity
	}
	var update sql.Result
	if binding.PriorIdentity == "" {
		update, err = tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET artifact_identity = ?, updated_at = ? WHERE id = ? AND status = 'staged' AND artifact_expected = '1' AND artifact_identity IS NULL`, binding.NewIdentity, store.manager.now().UnixMicro(), binding.ResourceID)
	} else {
		update, err = tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET artifact_identity = ?, updated_at = ? WHERE id = ? AND status = 'staged' AND artifact_expected = '1' AND artifact_identity = ?`, binding.NewIdentity, store.manager.now().UnixMicro(), binding.ResourceID, binding.PriorIdentity)
	}
	if err != nil {
		return ErrInternal
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 && binding.PriorIdentity != binding.NewIdentity {
		return ErrInternal
	}
	if contentActive {
		if binding.Derivative {
			if err := updateDerivativeRestoreIdentityTx(ctx, tx, binding, checksum); err != nil {
				return err
			}
		} else {
			if err := updateContentAuthorityBlobIdentityTx(ctx, tx, contentProjection, binding.PriorIdentity, binding.NewIdentity); err != nil {
				return err
			}
		}
	}
	if err := store.manager.appendAuditTx(ctx, tx, store.manager.now(), restoreCommitAuditRecord(binding)); err != nil {
		return err
	}
	if err := tx.Commit(); err == nil {
		return nil
	}
	verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if verifyRestoreCommit(verificationCtx, store.manager, store.manager.db, binding, checksum) == nil {
		return nil
	}
	return intake.ErrRestoreRebindUnknown
}

func updateDerivativeRestoreIdentityTx(ctx context.Context, tx *sql.Tx, binding intake.RestoreArtifactBinding, checksum []byte) error {
	if binding.PriorIdentity == binding.NewIdentity {
		return nil
	}
	result, err := tx.ExecContext(ctx, `UPDATE m4_blobs SET artifact_identity = ? WHERE id = ? AND owner_user_id = ? AND source_intake_id = ? AND storage_key = ? AND artifact_id = ? AND artifact_identity = ? AND size_bytes = ? AND sha256 = ? AND state = 'accounted'`,
		binding.NewIdentity, binding.ResourceID, binding.OwnerID, binding.ResourceID, binding.StorageKey, binding.ArtifactID, binding.PriorIdentity, binding.Size, checksum)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	var jobCount, matchingJobs int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN state = 'pending' AND claim_id IS NULL AND claim_expires_at IS NULL AND expected_artifact_identity = ? THEN 1 ELSE 0 END), 0) FROM purge_jobs WHERE blob_id = ?`, binding.PriorIdentity, binding.ResourceID).Scan(&jobCount, &matchingJobs); err != nil || jobCount > 1 || jobCount != matchingJobs {
		return ErrAuditIntegrity
	}
	if jobCount == 1 {
		result, err = tx.ExecContext(ctx, `UPDATE purge_jobs SET expected_artifact_identity = ? WHERE blob_id = ? AND state = 'pending' AND claim_id IS NULL AND claim_expires_at IS NULL AND expected_artifact_identity = ?`, binding.NewIdentity, binding.ResourceID, binding.PriorIdentity)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func verifyRestoreCommit(ctx context.Context, manager *Manager, query rowQueryer, binding intake.RestoreArtifactBinding, checksum []byte) error {
	var rowCount int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_upload_intakes WHERE id = ? AND user_id = ? AND storage_key = ? AND artifact_id = ? AND status = 'staged' AND artifact_expected = '1' AND expected_size = ? AND received_size = ? AND content_sha256 = ? AND artifact_identity = ?`, binding.ResourceID, binding.OwnerID, binding.StorageKey, binding.ArtifactID, binding.Size, binding.Size, checksum, binding.NewIdentity).Scan(&rowCount); err != nil || rowCount != 1 {
		return ErrAuditIntegrity
	}
	contentActive, err := contentSchemaCleanTx(ctx, query)
	if err != nil {
		return err
	}
	if contentActive {
		var declaredMIME string
		if err := query.QueryRowContext(ctx, `SELECT content_type FROM m1_upload_intakes WHERE id = ?`, binding.ResourceID).Scan(&declaredMIME); err != nil {
			return ErrAuditIntegrity
		}
		if binding.Derivative {
			var count int64
			if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_blobs WHERE id = ? AND owner_user_id = ? AND source_intake_id = ? AND storage_key = ? AND artifact_id = ? AND artifact_identity = ? AND size_bytes = ? AND sha256 = ? AND declared_mime = 'image/png' AND detected_mime = 'image/png' AND state = 'accounted'`, binding.ResourceID, binding.OwnerID, binding.ResourceID, binding.StorageKey, binding.ArtifactID, binding.NewIdentity, binding.Size, checksum).Scan(&count); err != nil || count != 1 {
				return ErrAuditIntegrity
			}
		} else if err := verifyContentAuthorityBlobBinding(ctx, query, manager, binding.ResourceID, binding.OwnerID, binding.Size, binding.StorageKey, binding.ArtifactID, binding.NewIdentity, checksum, declaredMIME); err != nil {
			return err
		}
		if binding.Derivative {
			var count int64
			if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_derivatives d JOIN m4_blobs b ON b.id = d.blob_id WHERE b.id = ? AND b.state = 'accounted'`, binding.ResourceID).Scan(&count); err != nil || count != 1 {
				return ErrAuditIntegrity
			}
		} else {
			if err := verifyContentAuthorityResourceBinding(ctx, query, binding.ResourceID); err != nil {
				return err
			}
		}
	}
	var eventID, count int64
	expectedBefore, _ := json.Marshal(restoreCommitAuditRecord(binding).Event.Before)
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(event_id), 0) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind' AND result = 'success' AND reason = 'restored_artifact_rebound' AND before_json = ?`, binding.StorageKey, string(expectedBefore)).Scan(&count, &eventID); err != nil || count != 1 || eventID != binding.PrepareEventID+1 {
		return ErrAuditIntegrity
	}
	return verifyRestoreAuditEvent(ctx, manager, query, eventID, restoreCommitAuditRecord(binding))
}

func (store *intakeStore) LookupRecovery(ctx context.Context, storageKey string) (intake.RecoveryRecord, bool, error) {
	return store.lookupRecovery(ctx, storageKey, false)
}

func (store *intakeStore) lookupRecovery(ctx context.Context, storageKey string, excludePurged bool) (intake.RecoveryRecord, bool, error) {
	if err := validateContext(ctx); err != nil {
		return intake.RecoveryRecord{}, false, err
	}
	if _, err := validateStorageKey(storageKey); err != nil {
		return intake.RecoveryRecord{}, false, ErrInvalidInput
	}
	var record intake.RecoveryRecord
	var userID sql.NullInt64
	var checksum []byte
	var identity sql.NullString
	var artifactExpected, auditCount, releasedQuotaCount, reserveAuditCount, activeQuotaCount, failureAuditCount, recoveryAuditCount int64
	where := `storage_key = ? AND (status IN ('reserved', 'staged') OR status = 'failed' AND artifact_expected = '1')`
	if excludePurged {
		active, err := recyclePurgeSchemaActiveTx(ctx, store.manager.db)
		if err != nil {
			return intake.RecoveryRecord{}, false, err
		}
		if active {
			where += terminalPurgeRecoveryExclusion
		}
	}
	err := store.manager.db.QueryRowContext(ctx, `SELECT storage_key, artifact_id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity, (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.committed' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NOT NULL), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.reserved' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NULL), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.failed' AND a.result = 'failure'), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.recovery_rolled_back' AND a.result = 'success') FROM m1_upload_intakes WHERE `+where, storageKey).Scan(&record.StorageKey, &record.ArtifactID, &userID, &record.OriginalFilename, &record.DeclaredMIME, &record.ExpectedSize, &record.ReceivedSize, &checksum, &record.Status, &artifactExpected, &identity, &auditCount, &releasedQuotaCount, &reserveAuditCount, &activeQuotaCount, &failureAuditCount, &recoveryAuditCount)
	if err == sql.ErrNoRows {
		return intake.RecoveryRecord{}, false, nil
	}
	record.ArtifactExpected = artifactExpected == 1
	record.CleanupPending = record.Status == "failed" && record.ArtifactExpected
	if identity.Valid {
		record.ArtifactIdentity = identity.String
	}
	if err != nil || identity.Valid && !validArtifactIdentity(identity.String) || reserveAuditCount != 1 ||
		record.Status == "staged" && (!record.ArtifactExpected || auditCount != 1 || failureAuditCount != 0 || recoveryAuditCount != 0 || releasedQuotaCount != 1 || activeQuotaCount != 0) ||
		record.Status == "reserved" && (auditCount != 0 || failureAuditCount != 0 || recoveryAuditCount != 0 || releasedQuotaCount != 0 || activeQuotaCount != 1 || record.ReceivedSize != 0 || checksum != nil || !record.ArtifactExpected && identity.Valid) ||
		record.Status == "failed" && (!record.ArtifactExpected || auditCount != 0 || failureAuditCount+recoveryAuditCount != 1 || releasedQuotaCount != 1 || activeQuotaCount != 0 || record.ReceivedSize != 0 || checksum != nil) {
		return intake.RecoveryRecord{}, false, ErrInternal
	}
	if userID.Valid {
		record.OwnerID = strconv.FormatInt(userID.Int64, 10)
	}
	if checksum != nil {
		record.SHA256 = hex.EncodeToString(checksum)
	}
	if !userID.Valid {
		return intake.RecoveryRecord{}, false, ErrAuditIntegrity
	}
	metadata, _, err := store.manager.readIntakeReservationMetadataAudit(ctx, store.manager.db, record.StorageKey, userID.Int64, record.ExpectedSize)
	if err != nil {
		return intake.RecoveryRecord{}, false, err
	}
	record.Metadata = metadata
	return record, true, nil
}

func (store *intakeStore) ConfirmCommit(ctx context.Context, result intake.Result) error {
	result.Metadata = cloneIntakeMetadata(result.Metadata)
	if err := validateContext(ctx); err != nil {
		return err
	}
	checksum, err := hex.DecodeString(result.SHA256)
	ownerIDValue, ownerErr := strconv.ParseInt(result.OwnerID, 10, 64)
	_, keyErr := validateStorageKey(result.StorageKey)
	if err != nil || len(checksum) != 32 || strings.ToLower(result.SHA256) != result.SHA256 || ownerErr != nil || ownerIDValue <= 0 || strconv.FormatInt(ownerIDValue, 10) != result.OwnerID || keyErr != nil || result.ResourceID <= 0 || result.OriginalFilename == "" || result.MIME == "" || result.Size < 0 || validateIntakeMetadata(result.Metadata) != nil || !validArtifactIdentity(result.ArtifactIdentity) || result.Durability != intake.DurabilityFileAndDirectorySynced && result.Durability != intake.DurabilityFileSyncedDirectoryUnsupported {
		return ErrInvalidInput
	}
	actor, err := store.manager.intakeActor(result.Principal, result.OwnerID)
	if err != nil {
		return err
	}
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := store.validateUploadActorTx(ctx, tx, actor, result.Size, result.Metadata)
	if err != nil {
		var terminal *terminalActorError
		if errors.As(err, &terminal) {
			return ErrUnauthenticated
		}
		return err
	}
	if validated.UserID != ownerIDValue {
		return ErrPermissionDenied
	}
	var intakeID, expected, received int64
	var ownerID sql.NullInt64
	var artifactID, filename, mime, status string
	var artifactExpected int64
	var storedChecksum []byte
	var storedIdentity sql.NullString
	query := `SELECT id, user_id, artifact_id, original_filename, content_type, expected_size, received_size, content_sha256, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, result.StorageKey).Scan(&intakeID, &ownerID, &artifactID, &filename, &mime, &expected, &received, &storedChecksum, &status, &artifactExpected, &storedIdentity); err != nil {
		return ErrInternal
	}
	if _, err := validateStorageKey(artifactID); err != nil || artifactID == result.StorageKey {
		return ErrInternal
	}
	wantResourceID := intakeID
	if result.Metadata.Derivative != nil {
		wantResourceID = result.Metadata.Derivative.ResourceID
	}
	if result.ResourceID != wantResourceID || filename != result.OriginalFilename || mime != result.MIME || expected != result.Size {
		return ErrPermissionDenied
	}
	if ownerID.Valid && ownerID.Int64 != ownerIDValue {
		return ErrPermissionDenied
	}
	reservedMetadata, _, err := store.manager.readIntakeReservationMetadataAudit(ctx, tx, result.StorageKey, ownerIDValue, expected)
	if err != nil {
		return err
	}
	if !sameIntakeMetadata(reservedMetadata, result.Metadata) {
		return ErrPermissionDenied
	}
	if status != "staged" || artifactExpected != 1 || !storedIdentity.Valid || storedIdentity.String != result.ArtifactIdentity {
		return ErrNoChange
	}
	var releasedQuotaCount int64
	auditErr := store.confirmCommitAuditTx(ctx, tx, result, intakeID, artifactID)
	quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
	presenceErr := store.manager.verifyAuditPresence(ctx, tx)
	if received == result.Size && subtle.ConstantTimeCompare(storedChecksum, checksum) == 1 && auditErr == nil && quotaErr == nil && releasedQuotaCount == 1 && presenceErr == nil {
		return nil
	}
	if errors.Is(auditErr, ErrAuditIntegrity) || errors.Is(presenceErr, ErrAuditIntegrity) {
		return ErrAuditIntegrity
	}
	return ErrInternal
}

func (store *intakeStore) confirmCommitAuditTx(ctx context.Context, tx *sql.Tx, result intake.Result, intakeID int64, artifactID string) error {
	ownerID, err := strconv.ParseInt(result.OwnerID, 10, 64)
	wantResourceID := intakeID
	if result.Metadata.Derivative != nil {
		wantResourceID = result.Metadata.Derivative.ResourceID
	}
	if _, artifactErr := validateStorageKey(artifactID); err != nil || artifactErr != nil || artifactID == result.StorageKey || ownerID <= 0 || intakeID <= 0 || result.ResourceID > 0 && result.ResourceID != wantResourceID {
		return ErrAuditIntegrity
	}
	expectedAfter, err := json.Marshal(map[string]interface{}{
		"owner_id": ownerID, "size": result.Size, "sha256": result.SHA256, "durability": string(result.Durability),
	})
	if err != nil {
		return ErrAuditIntegrity
	}
	const predicate = `target_type = 'upload' AND target_id = ? AND action = 'upload.committed' AND result = 'success' AND reason = 'upload_committed'`
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE `+predicate, result.StorageKey).Scan(&count); err != nil || count != 1 {
		return ErrAuditIntegrity
	}
	var uploadEventID int64
	var uploadOccurredAt int64
	var actor sql.NullInt64
	var uploadMethod, uploadRequestID, uploadSource string
	var after sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, request_id, source_channel, after_json FROM m1_audit_events WHERE `+predicate, result.StorageKey).Scan(&uploadEventID, &uploadOccurredAt, &actor, &uploadMethod, &uploadRequestID, &uploadSource, &after); err != nil || !actor.Valid || actor.Int64 != ownerID || !after.Valid || after.String != string(expectedAfter) {
		return ErrAuditIntegrity
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE `+predicate, result.StorageKey)
	_, _, uploadHash, err := store.manager.verifyAuditEventRow(row)
	if err != nil {
		return ErrAuditIntegrity
	}
	if result.Metadata.Derivative != nil {
		derivative := result.Metadata.Derivative
		checksum, err := hex.DecodeString(result.SHA256)
		if err != nil || len(checksum) != 32 {
			return ErrAuditIntegrity
		}
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_derivatives d JOIN m4_resources r ON r.id = d.resource_id JOIN m4_blobs b ON b.id = d.blob_id JOIN m1_upload_intakes i ON i.id = b.source_intake_id JOIN storage_quota_objects o ON o.target_type = 'derivative' AND o.target_id = d.id JOIN storage_quota_reservations q ON q.purpose = 'derivative' AND q.subject_id = i.id WHERE d.resource_id = ? AND d.blob_id = ? AND d.kind = ? AND d.generator_version = ? AND d.width = ? AND d.height = ? AND d.created_at = ? AND r.owner_user_id = ? AND r.state = 'active' AND r.recycled_at IS NULL AND b.id = i.id AND b.owner_user_id = ? AND b.storage_key = ? AND b.artifact_id = ? AND b.artifact_identity = ? AND b.size_bytes = ? AND b.sha256 = ? AND b.declared_mime = ? AND b.detected_mime = 'image/png' AND b.state = 'accounted' AND b.created_at = ? AND i.status = 'staged' AND i.artifact_expected = '1' AND o.user_id = ? AND o.charged_bytes = ? AND o.charged_count = 0 AND o.state = 'accounted' AND o.accounted_at = ? AND q.user_id = ? AND q.reserved_bytes = ? AND q.reserved_count = 0 AND q.state = 'committed' AND q.finalized_at = ?`, derivative.ResourceID, intakeID, derivative.Kind, derivative.GeneratorVersion, derivative.Width, derivative.Height, uploadOccurredAt, ownerID, ownerID, result.StorageKey, artifactID, result.ArtifactIdentity, result.Size, checksum, result.MIME, uploadOccurredAt, ownerID, result.Size, uploadOccurredAt, ownerID, result.Size, uploadOccurredAt).Scan(&count); err != nil || count != 1 {
			return ErrAuditIntegrity
		}
		return nil
	}
	var resourceOwner, createdAt, updatedAt int64
	var resourceStatus string
	var deletedAt sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT owner_id, status, deleted_at, created_at, updated_at FROM m2_resources WHERE id = ?`, intakeID).Scan(&resourceOwner, &resourceStatus, &deletedAt, &createdAt, &updatedAt); err != nil || resourceOwner != ownerID || resourceStatus != ResourceStatusActive || deletedAt.Valid || createdAt != uploadOccurredAt || updatedAt != createdAt {
		return ErrAuditIntegrity
	}
	projection, err := store.manager.readResourceProjectionTx(ctx, tx, intakeID)
	if err != nil {
		return ErrAuditIntegrity
	}
	if err := store.manager.verifyContentAuthorityProjectionTx(ctx, tx, projection); err != nil {
		return err
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return err
	}
	if contentActive {
		rootID, err := store.manager.contentAuthorityRootTx(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		content, err := store.manager.readResourceV2ProjectionTx(ctx, tx, intakeID, ownerID, false)
		if err != nil {
			return err
		}
		cutoverID, err := contentAuthorityCutoverEventTx(ctx, tx)
		if err != nil {
			return err
		}
		if err := store.manager.verifyResourceV2AuditReplayTx(ctx, tx, projection, content, rootID, cutoverID); err != nil {
			return err
		}
	}
	resourceAfter, err := json.Marshal(store.manager.resourceCreateAuditState(projection))
	if err != nil {
		return ErrAuditIntegrity
	}
	const resourcePredicate = `target_type = 'resource' AND target_id = ? AND action = 'resource.create' AND result = 'success' AND reason = 'resource_created'`
	resourceID := strconv.FormatInt(intakeID, 10)
	var resourceCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE `+resourcePredicate, resourceID).Scan(&resourceCount); err != nil || resourceCount != 1 {
		return ErrAuditIntegrity
	}
	var resourceEventID, resourceOccurredAt int64
	var resourceActor sql.NullInt64
	var resourceMethod, resourceRequestID, resourceSource string
	var resourceBeforeJSON, resourceAfterJSON sql.NullString
	var resourcePreviousHash []byte
	if err := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, request_id, source_channel, before_json, after_json, previous_hash FROM m1_audit_events WHERE `+resourcePredicate, resourceID).Scan(&resourceEventID, &resourceOccurredAt, &resourceActor, &resourceMethod, &resourceRequestID, &resourceSource, &resourceBeforeJSON, &resourceAfterJSON, &resourcePreviousHash); err != nil || resourceEventID != uploadEventID+1 || resourceOccurredAt != uploadOccurredAt || !resourceActor.Valid || resourceActor.Int64 != ownerID || !resourceCreateAuthMethodMatches(AuthMethod(resourceMethod), AuthMethod(uploadMethod)) || resourceRequestID != uploadRequestID || resourceSource != uploadSource || !resourceBeforeJSON.Valid || resourceBeforeJSON.String != "{}" || !resourceAfterJSON.Valid || resourceAfterJSON.String != string(resourceAfter) || subtle.ConstantTimeCompare(resourcePreviousHash, uploadHash) != 1 {
		return ErrAuditIntegrity
	}
	resourceRow := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, resourceEventID)
	if _, _, _, err := store.manager.verifyAuditEventRow(resourceRow); err != nil {
		return ErrAuditIntegrity
	}
	if result.Metadata.Image != nil && result.Metadata.Image.Publish {
		state, err := store.manager.readResourcePublicationStateTx(ctx, tx, intakeID)
		if err != nil || state.Publication == nil || state.Publication.State != PublicationStateActive || state.ActiveBlock != nil {
			return ErrAuditIntegrity
		}
		if err := store.manager.verifyCurrentPublicationAuditTx(ctx, tx, state.Publication.ID); err != nil {
			return err
		}
	}
	return nil
}

func resourceCreateAuthMethodMatches(resourceMethod, uploadMethod AuthMethod) bool {
	return resourceMethod == uploadMethod || resourceMethod == AuthMethodSession && uploadMethod == AuthMethodAPIToken
}

func (store *intakeStore) RollbackRecovery(ctx context.Context, record intake.RecoveryRecord) error {
	record.Metadata = cloneIntakeMetadata(record.Metadata)
	if err := validateContext(ctx); err != nil {
		return err
	}
	if _, err := validateStorageKey(record.StorageKey); err != nil {
		return ErrInvalidInput
	}
	if record.Status != "reserved" && record.Status != "failed" || record.CleanupPending && !record.ArtifactExpected {
		return ErrInvalidInput
	}
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	now := store.manager.now()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	if err := store.manager.lockAuditAppendTx(ctx, tx); err != nil {
		return err
	}
	var intakeID, expected, artifactExpected int64
	var ownerID sql.NullInt64
	var filename, artifactID, mime, status string
	var storedIdentity sql.NullString
	query := `SELECT id, user_id, original_filename, artifact_id, content_type, expected_size, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, record.StorageKey).Scan(&intakeID, &ownerID, &filename, &artifactID, &mime, &expected, &status, &artifactExpected, &storedIdentity); err == sql.ErrNoRows {
		return ErrNoChange
	} else if err != nil {
		return ErrInternal
	}
	owner := ""
	if ownerID.Valid {
		owner = strconv.FormatInt(ownerID.Int64, 10)
	}
	if record.OwnerID != owner || record.OriginalFilename != filename || record.ArtifactID != artifactID || record.DeclaredMIME != mime || record.ExpectedSize != expected || record.ArtifactIdentity != storedIdentity.String {
		return ErrPermissionDenied
	}
	if ownerID.Valid {
		reservedMetadata, _, err := store.manager.readIntakeReservationMetadataAudit(ctx, tx, record.StorageKey, ownerID.Int64, expected)
		if err != nil {
			return err
		}
		if !sameIntakeMetadata(reservedMetadata, record.Metadata) {
			return ErrPermissionDenied
		}
	}
	if status == "failed" {
		var releasedQuotaCount, failureAuditCount, recoveryAuditCount int64
		quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
		failureAuditErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.failed' AND result = 'failure'`, record.StorageKey).Scan(&failureAuditCount)
		recoveryAuditErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.recovery_rolled_back' AND result = 'success'`, record.StorageKey).Scan(&recoveryAuditCount)
		if quotaErr != nil || failureAuditErr != nil || recoveryAuditErr != nil || releasedQuotaCount != 1 || failureAuditCount+recoveryAuditCount != 1 {
			return ErrInternal
		}
		if artifactExpected == 0 {
			return nil
		}
		if record.Status == "reserved" && record.CleanupPending && record.ArtifactExpected {
			return nil
		}
		if !record.CleanupPending || !record.ArtifactExpected {
			return ErrNoChange
		}
		update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET artifact_expected = '0', updated_at = ? WHERE id = ? AND status = 'failed' AND artifact_expected = '1'`, now.UnixMicro(), intakeID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := update.RowsAffected(); err != nil || changed != 1 {
			return ErrInternal
		}
		return commit(tx)
	}
	if status != "reserved" {
		return ErrNoChange
	}
	if record.ArtifactExpected != (artifactExpected == 1) || record.ArtifactIdentity != storedIdentity.String {
		return ErrNoChange
	}
	expectedValue := "0"
	if record.ArtifactExpected {
		expectedValue = "1"
	}
	resultExpected := "0"
	if record.CleanupPending {
		resultExpected = "1"
	}
	update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET status = 'failed', artifact_expected = ?, expires_at = NULL, updated_at = ? WHERE id = ? AND status = 'reserved' AND artifact_expected = ?`, resultExpected, now.UnixMicro(), intakeID, expectedValue)
	if err != nil {
		return ErrInternal
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	quota, err := tx.ExecContext(ctx, `UPDATE m1_quota_reservations SET released_at = ? WHERE intake_id = ? AND released_at IS NULL`, now.UnixMicro(), intakeID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := quota.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	quotaActive, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if quotaActive {
		if ownerID.Valid {
			if err := releaseStorageQuotaTx(ctx, tx, ownerID.Int64, intakeID, now.UnixMicro(), record.Metadata.Derivative != nil); err != nil {
				return err
			}
		}
	}
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: nullableUserID(ownerID), AuthMethod: AuthMethodSystem, Metadata: recoveryAuditMetadata(), Event: auditEvent{TargetType: "upload", TargetID: record.StorageKey, Action: "upload.recovery_rolled_back", Result: "success", Reason: "interrupted_upload_rolled_back"}}); err != nil {
		return err
	}
	return commit(tx)
}

func nullableUserID(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	return &value.Int64
}

func recoveryAuditMetadata() AuditMetadata {
	return AuditMetadata{RequestID: "system-intake-reconciler", Source: SourceSystem}
}

func validateIntakeMetadata(metadata intake.Metadata) error {
	if metadata.FolderID < 0 || validateContentInputText(metadata.Title, 0, 255, false) != nil || validateContentInputText(metadata.Description, 0, 4096, false) != nil {
		return ErrInvalidInput
	}
	if metadata.Image != nil && (metadata.Derivative != nil || !validDetectedImageMIME(metadata.Image.DetectedMIME)) {
		return ErrInvalidInput
	}
	if metadata.Text && (metadata.Image != nil || metadata.Derivative != nil) {
		return ErrInvalidInput
	}
	if metadata.Derivative != nil && (metadata.Image != nil || metadata.FolderID != 0 || metadata.Title != "" || metadata.Description != "" || len(metadata.TagIDs) != 0 || metadata.Derivative.ResourceID <= 0 || metadata.Derivative.Kind != "thumbnail" || metadata.Derivative.GeneratorVersion <= 0 || metadata.Derivative.Width < 1 || metadata.Derivative.Width > 256 || metadata.Derivative.Height < 1 || metadata.Derivative.Height > 256) {
		return ErrInvalidInput
	}
	if _, err := normalizeTagIDs(metadata.TagIDs); err != nil {
		return err
	}
	return nil
}

func emptyIntakeMetadata(metadata intake.Metadata) bool {
	return metadata.FolderID == 0 && metadata.Title == "" && metadata.Description == "" && len(metadata.TagIDs) == 0 && !metadata.Text && metadata.Image == nil && metadata.Derivative == nil
}

func sameIntakeMetadata(left, right intake.Metadata) bool {
	if left.FolderID != right.FolderID || left.Title != right.Title || left.Description != right.Description || left.Text != right.Text || len(left.TagIDs) != len(right.TagIDs) || (left.Image == nil) != (right.Image == nil) || (left.Derivative == nil) != (right.Derivative == nil) {
		return false
	}
	if left.Image != nil && *left.Image != *right.Image {
		return false
	}
	if left.Derivative != nil && *left.Derivative != *right.Derivative {
		return false
	}
	for index := range left.TagIDs {
		if left.TagIDs[index] != right.TagIDs[index] {
			return false
		}
	}
	return true
}

func cloneIntakeMetadata(metadata intake.Metadata) intake.Metadata {
	metadata.TagIDs = append([]int64(nil), metadata.TagIDs...)
	if metadata.Image != nil {
		image := *metadata.Image
		metadata.Image = &image
	}
	if metadata.Derivative != nil {
		derivative := *metadata.Derivative
		metadata.Derivative = &derivative
	}
	return metadata
}

func intakeReservationAuditState(ownerID int64, storageKey string, size int64, metadata intake.Metadata, extended bool) map[string]interface{} {
	state := map[string]interface{}{"owner_id": ownerID, "size": size, "storage_key": storageKey}
	if metadata.Derivative != nil {
		state["derivative_generator_version"] = metadata.Derivative.GeneratorVersion
		state["derivative_height"] = metadata.Derivative.Height
		state["derivative_kind"] = metadata.Derivative.Kind
		state["derivative_resource_id"] = metadata.Derivative.ResourceID
		state["derivative_width"] = metadata.Derivative.Width
		return state
	}
	if !extended {
		return state
	}
	tagIDs := make([]interface{}, len(metadata.TagIDs))
	for index, id := range metadata.TagIDs {
		tagIDs[index] = id
	}
	state["description"] = metadata.Description
	if metadata.Image != nil {
		state["detected_mime"] = metadata.Image.DetectedMIME
		state["publish"] = metadata.Image.Publish
	}
	state["folder_id"] = metadata.FolderID
	if metadata.Text {
		state["kind"] = "text"
	}
	state["tag_ids"] = tagIDs
	state["title"] = metadata.Title
	return state
}

func parseIntakeReservationAuditState(state map[string]interface{}, storageKey string) (int64, int64, intake.Metadata, bool, bool) {
	ownerID, ownerOK := auditIntegerField(state, "owner_id")
	size, sizeOK := auditIntegerField(state, "size")
	storedKey, keyOK := auditStringField(state, "storage_key")
	if !ownerOK || ownerID <= 0 || !sizeOK || size < 0 || !keyOK || storedKey != storageKey {
		return 0, 0, intake.Metadata{}, false, false
	}
	if auditExactFields(state, "owner_id", "size", "storage_key") {
		return ownerID, size, intake.Metadata{}, false, true
	}
	if auditExactFields(state, "derivative_generator_version", "derivative_height", "derivative_kind", "derivative_resource_id", "derivative_width", "owner_id", "size", "storage_key") {
		resourceID, resourceOK := auditIntegerField(state, "derivative_resource_id")
		kind, kindOK := auditStringField(state, "derivative_kind")
		version, versionOK := auditIntegerField(state, "derivative_generator_version")
		width, widthOK := auditIntegerField(state, "derivative_width")
		height, heightOK := auditIntegerField(state, "derivative_height")
		metadata := intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: resourceID, Kind: kind, GeneratorVersion: version, Width: width, Height: height}}
		if !resourceOK || !kindOK || !versionOK || !widthOK || !heightOK || validateIntakeMetadata(metadata) != nil {
			return 0, 0, intake.Metadata{}, false, false
		}
		return ownerID, size, metadata, true, true
	}
	image, publishField := false, false
	if auditExactFields(state, "description", "detected_mime", "folder_id", "owner_id", "publish", "size", "storage_key", "tag_ids", "title") {
		image, publishField = true, true
	} else if auditExactFields(state, "description", "detected_mime", "folder_id", "owner_id", "size", "storage_key", "tag_ids", "title") {
		image = true
	} else if auditExactFields(state, "description", "folder_id", "kind", "owner_id", "size", "storage_key", "tag_ids", "title") {
		kind, ok := auditStringField(state, "kind")
		if !ok || kind != "text" {
			return 0, 0, intake.Metadata{}, false, false
		}
	} else if !auditExactFields(state, "description", "folder_id", "owner_id", "size", "storage_key", "tag_ids", "title") {
		return 0, 0, intake.Metadata{}, false, false
	}
	folderID, folderOK := auditIntegerField(state, "folder_id")
	title, titleOK := auditStringField(state, "title")
	description, descriptionOK := auditStringField(state, "description")
	tagIDs, tagsOK := auditIntegerSliceField(state, "tag_ids")
	metadata := intake.Metadata{FolderID: folderID, Title: title, Description: description, TagIDs: tagIDs}
	if kind, ok := state["kind"]; ok && kind == "text" {
		metadata.Text = true
	}
	if image {
		detected, ok := auditStringField(state, "detected_mime")
		publish := false
		if publishField {
			var publishOK bool
			publish, publishOK = auditBoolField(state, "publish")
			if !publishOK {
				return 0, 0, intake.Metadata{}, false, false
			}
		}
		if !ok {
			return 0, 0, intake.Metadata{}, false, false
		}
		metadata.Image = &intake.ImageMetadata{DetectedMIME: detected, Publish: publish}
	}
	if !folderOK || !titleOK || !descriptionOK || !tagsOK || validateIntakeMetadata(metadata) != nil {
		return 0, 0, intake.Metadata{}, false, false
	}
	return ownerID, size, metadata, true, true
}

func validDetectedImageMIME(value string) bool {
	switch value {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

func auditIntegerSliceField(value map[string]interface{}, name string) ([]int64, bool) {
	raw, ok := value[name].([]interface{})
	if !ok {
		return nil, false
	}
	result := make([]int64, len(raw))
	for index, item := range raw {
		parsed, ok := auditIntegerField(map[string]interface{}{"value": item}, "value")
		if !ok {
			return nil, false
		}
		result[index] = parsed
	}
	return result, true
}

func (m *Manager) readIntakeReservationMetadataAudit(ctx context.Context, query rowQueryer, storageKey string, ownerID, size int64) (intake.Metadata, bool, error) {
	var count int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.reserved' AND result = 'success'`, storageKey).Scan(&count); err != nil || count != 1 {
		return intake.Metadata{}, false, ErrAuditIntegrity
	}
	row := query.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.reserved' AND result = 'success'`, storageKey)
	_, _, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	if err != nil {
		return intake.Metadata{}, false, ErrAuditIntegrity
	}
	auditOwner, auditSize, metadata, extended, ok := parseIntakeReservationAuditState(record.Event.After, storageKey)
	if !ok || record.ActorUserID == nil || *record.ActorUserID != ownerID || auditOwner != ownerID || auditSize != size {
		return intake.Metadata{}, false, ErrAuditIntegrity
	}
	return cloneIntakeMetadata(metadata), extended, nil
}

func (store *intakeStore) resolveIntakeMetadataTx(ctx context.Context, tx *sql.Tx, ownerID int64, metadata intake.Metadata) (folderProjection, []tagProjection, error) {
	if validateIntakeMetadata(metadata) != nil {
		return folderProjection{}, nil, ErrInvalidInput
	}
	folderID := metadata.FolderID
	if folderID == 0 {
		var err error
		folderID, err = store.manager.contentAuthorityRootTx(ctx, tx, ownerID)
		if err != nil {
			return folderProjection{}, nil, err
		}
	}
	folder, err := store.manager.readFolderProjectionTx(ctx, tx, folderID, ownerID, true)
	if err != nil {
		return folderProjection{}, nil, err
	}
	tags, err := store.manager.readOwnedTagsTx(ctx, tx, metadata.TagIDs, ownerID, true)
	if err != nil {
		return folderProjection{}, nil, err
	}
	return folder, tags, nil
}

func (store *intakeStore) CommitWithAudit(ctx context.Context, result intake.Result, event intake.AuditEvent) (int64, error) {
	result.Metadata = cloneIntakeMetadata(result.Metadata)
	if err := validateContext(ctx); err != nil {
		return 0, intakeAborted(err)
	}
	actor, err := store.manager.intakeActor(result.Principal, result.OwnerID)
	if err != nil {
		return 0, intakeAborted(err)
	}
	if event.Action != intake.AuditCommitted || event.OwnerID != result.OwnerID || event.StorageKey != result.StorageKey || event.Size != result.Size || event.SHA256 != result.SHA256 {
		return 0, intakeAborted(ErrInvalidInput)
	}
	if _, err := store.manager.intakeActor(event.Principal, event.OwnerID); err != nil {
		return 0, intakeAborted(err)
	}
	eventActor, _ := event.Principal.(Actor)
	if subtle.ConstantTimeCompare(actor.proof, eventActor.proof) != 1 {
		return 0, intakeAborted(ErrPermissionDenied)
	}
	if _, err := validateStorageKey(result.StorageKey); err != nil {
		return 0, intakeAborted(err)
	}
	if result.ResourceID < 0 {
		return 0, intakeAborted(ErrInvalidInput)
	}
	checksum, err := hex.DecodeString(result.SHA256)
	if err != nil || len(checksum) != 32 || strings.ToLower(result.SHA256) != result.SHA256 || result.Size < 0 || result.MIME == "" || result.OriginalFilename == "" || validateIntakeMetadata(result.Metadata) != nil || !validArtifactIdentity(result.ArtifactIdentity) || (result.Durability != intake.DurabilityFileAndDirectorySynced && result.Durability != intake.DurabilityFileSyncedDirectoryUnsupported) {
		return 0, intakeAborted(ErrInvalidInput)
	}
	now := store.manager.now()
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, intakeAborted(ErrInternal)
	}
	defer rollback(tx)
	validated, err := store.validateUploadActorTx(ctx, tx, actor, result.Size, result.Metadata)
	if err != nil {
		return 0, intakeAborted(finishActorValidation(tx, err, ErrUnauthenticated))
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return 0, intakeAborted(err)
	}
	var targetFolder folderProjection
	var targetTags []tagProjection
	if contentActive {
		if validateResourceName(result.OriginalFilename) != nil || validateContentInputText(result.MIME, 1, 255, false) != nil {
			return 0, intakeAborted(ErrInvalidInput)
		}
	}
	quotaActive, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil {
		return 0, intakeAborted(err)
	}
	var intakeID, ownerID, expected, received int64
	var artifactID, filename, mime, status string
	var storedChecksum []byte
	var artifactExpected int64
	var storedIdentity sql.NullString
	query := `SELECT id, user_id, artifact_id, original_filename, content_type, expected_size, received_size, content_sha256, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, result.StorageKey).Scan(&intakeID, &ownerID, &artifactID, &filename, &mime, &expected, &received, &storedChecksum, &status, &artifactExpected, &storedIdentity); err == sql.ErrNoRows {
		return 0, intakeAborted(ErrNotFound)
	} else if err != nil {
		return 0, intakeAborted(ErrInternal)
	}
	if _, err := validateStorageKey(artifactID); err != nil || artifactID == result.StorageKey {
		return 0, intakeAborted(ErrInternal)
	}
	resultID := intakeID
	if result.Metadata.Derivative != nil {
		resultID = result.Metadata.Derivative.ResourceID
	}
	if ownerID != validated.UserID || result.ResourceID > 0 && result.ResourceID != resultID || filename != result.OriginalFilename || mime != result.MIME || expected != result.Size {
		return 0, intakeAborted(ErrPermissionDenied)
	}
	reservedMetadata, extendedMetadata, err := store.manager.readIntakeReservationMetadataAudit(ctx, tx, result.StorageKey, ownerID, expected)
	if err != nil {
		return 0, intakeAborted(err)
	}
	if !sameIntakeMetadata(reservedMetadata, result.Metadata) {
		return 0, intakeAborted(ErrPermissionDenied)
	}
	derivative := reservedMetadata.Derivative != nil
	if derivative {
		active, err := derivativeSchemaActiveTx(ctx, tx)
		if err != nil {
			return 0, intakeAborted(err)
		}
		if !contentActive || !active || mime != "image/png" {
			return 0, intakeAborted(ErrAuditIntegrity)
		}
	}
	if status == "staged" {
		var releasedQuotaCount int64
		auditErr := store.confirmCommitAuditTx(ctx, tx, result, intakeID, artifactID)
		quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
		presenceErr := store.manager.verifyAuditPresence(ctx, tx)
		var quotaObjectCount, quotaReservationCount int64
		if quotaActive {
			if derivative {
				_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects o JOIN resource_derivatives d ON d.id = o.target_id WHERE o.user_id = ? AND o.target_type = 'derivative' AND d.blob_id = ? AND o.charged_bytes = ? AND o.charged_count = 0 AND o.state = 'accounted'`, ownerID, intakeID, result.Size).Scan(&quotaObjectCount)
				_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_reservations WHERE user_id = ? AND purpose = 'derivative' AND subject_id = ? AND reserved_bytes = ? AND reserved_count = 0 AND state = 'committed'`, ownerID, intakeID, result.Size).Scan(&quotaReservationCount)
			} else {
				_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects WHERE user_id = ? AND target_type = 'resource' AND target_id = ? AND charged_bytes = ? AND charged_count = 1 AND state = 'accounted'`, ownerID, intakeID, result.Size).Scan(&quotaObjectCount)
				_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_reservations WHERE user_id = ? AND purpose = 'upload' AND subject_id = ? AND reserved_bytes = ? AND reserved_count = 1 AND state = 'committed'`, ownerID, intakeID, result.Size).Scan(&quotaReservationCount)
			}
		}
		if artifactExpected == 1 && storedIdentity.Valid && storedIdentity.String == result.ArtifactIdentity && received == result.Size && subtle.ConstantTimeCompare(storedChecksum, checksum) == 1 && auditErr == nil && quotaErr == nil && releasedQuotaCount == 1 && presenceErr == nil && (!quotaActive || quotaObjectCount == 1 && quotaReservationCount == 1) {
			return resultID, nil
		}
		if errors.Is(auditErr, ErrAuditIntegrity) || errors.Is(presenceErr, ErrAuditIntegrity) {
			return intakeID, ErrAuditIntegrity
		}
		return intakeID, ErrInternal
	}
	if status != "reserved" {
		return 0, intakeAborted(ErrNoChange)
	}
	if artifactExpected != 1 || !storedIdentity.Valid || storedIdentity.String != result.ArtifactIdentity {
		return 0, intakeAborted(ErrNoChange)
	}
	if contentActive && !derivative {
		targetFolder, targetTags, err = store.resolveIntakeMetadataTx(ctx, tx, validated.UserID, result.Metadata)
		if err != nil {
			return 0, intakeAborted(err)
		}
		if now.UnixMicro() < targetFolder.UpdatedAt {
			return 0, intakeAborted(ErrAuditIntegrity)
		}
		for _, tag := range targetTags {
			if now.UnixMicro() < tag.UpdatedAt {
				return 0, intakeAborted(ErrAuditIntegrity)
			}
		}
	}
	update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET received_size = ?, content_sha256 = ?, status = 'staged', expires_at = NULL, updated_at = ? WHERE id = ? AND status = 'reserved' AND artifact_expected = '1'`, result.Size, checksum, now.UnixMicro(), intakeID)
	if err != nil {
		return 0, intakeAborted(ErrInternal)
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return 0, intakeAborted(ErrInternal)
	}
	quota, err := tx.ExecContext(ctx, `UPDATE m1_quota_reservations SET released_at = ? WHERE intake_id = ? AND released_at IS NULL`, now.UnixMicro(), intakeID)
	if err != nil {
		return 0, intakeAborted(ErrInternal)
	}
	if changed, err := quota.RowsAffected(); err != nil || changed != 1 {
		return 0, intakeAborted(ErrInternal)
	}
	projection := resourceProjection{ResourceID: intakeID, IntakeOwnerID: validated.UserID, OwnerID: validated.UserID, OriginalFilename: filename, ContentType: mime,
		StorageKey: result.StorageKey, ArtifactID: artifactID, ArtifactIdentity: storedIdentity, ExpectedSize: expected, ReceivedSize: result.Size, SHA256: checksum,
		IntakeStatus: "staged", ArtifactExpected: 1, Status: ResourceStatusActive, CreatedAt: now.UnixMicro(), UpdatedAt: now.UnixMicro(), BindingVersion: sql.NullInt64{Int64: resourceBindingVersion, Valid: true}}
	var derivativeID int64
	if derivative {
		metadata := result.Metadata.Derivative
		var parentCount int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_resources WHERE id = ? AND owner_user_id = ? AND state = 'active' AND recycled_at IS NULL`, metadata.ResourceID, validated.UserID).Scan(&parentCount); err != nil || parentCount != 1 {
			return 0, intakeAborted(ErrPermissionDenied)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m4_blobs (id, owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, declared_mime, detected_mime, state, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'image/png', 'image/png', 'accounted', ?)`, intakeID, validated.UserID, intakeID, result.StorageKey, artifactID, result.ArtifactIdentity, result.Size, checksum, now.UnixMicro()); err != nil {
			return 0, intakeAborted(ErrInternal)
		}
		insert, err := tx.ExecContext(ctx, `INSERT INTO resource_derivatives (resource_id, blob_id, kind, generator_version, width, height, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, metadata.ResourceID, intakeID, metadata.Kind, metadata.GeneratorVersion, metadata.Width, metadata.Height, now.UnixMicro())
		if err != nil {
			return 0, intakeAborted(ErrInternal)
		}
		derivativeID, err = insert.LastInsertId()
		if err != nil || derivativeID <= 0 {
			return 0, intakeAborted(ErrInternal)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, ?, ?)`, intakeID, validated.UserID, now.UnixMicro(), now.UnixMicro()); err != nil {
			return 0, intakeAborted(ErrInternal)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m2_resource_projection_versions (resource_id, binding_version) VALUES (?, ?)`, intakeID, resourceBindingVersion); err != nil {
			return 0, intakeAborted(ErrInternal)
		}
		if !validResourceProjection(projection) {
			return 0, intakeAborted(ErrAuditIntegrity)
		}
		if contentActive {
			if err := store.manager.insertIntakeContentAuthorityMappingTx(ctx, tx, projection, targetFolder.ID, result.Metadata, targetTags, now.UnixMicro()); err != nil {
				return 0, intakeAborted(err)
			}
			if err := store.manager.verifyContentAuthorityProjectionTx(ctx, tx, projection); err != nil {
				return 0, intakeAborted(err)
			}
		}
	}
	if quotaActive {
		targetID := intakeID
		if derivative {
			targetID = derivativeID
		}
		if err := settleStorageQuotaCommitTx(ctx, tx, validated.UserID, intakeID, result.Size, targetID, now.UnixMicro(), derivative); err != nil {
			return 0, intakeAborted(err)
		}
	}
	metadata := AuditMetadata{RequestID: actor.requestID, Source: actor.source}
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "upload", TargetID: result.StorageKey, Action: "upload.committed", Result: "success", Reason: "upload_committed", After: map[string]interface{}{"owner_id": validated.UserID, "size": result.Size, "sha256": result.SHA256, "durability": string(result.Durability)}}}); err != nil {
		return 0, intakeAborted(err)
	}
	if derivative {
		if err := store.confirmCommitAuditTx(ctx, tx, intake.Result{ResourceID: resultID, StorageKey: result.StorageKey, ArtifactIdentity: result.ArtifactIdentity, OwnerID: result.OwnerID, OriginalFilename: result.OriginalFilename, MIME: result.MIME, Size: result.Size, SHA256: result.SHA256, Durability: result.Durability, Metadata: result.Metadata}, intakeID, artifactID); err != nil {
			return 0, intakeAborted(err)
		}
		if err := tx.Commit(); err != nil {
			return resultID, fmt.Errorf("%w: %v", intake.ErrCommitUnknown, err)
		}
		return resultID, nil
	}
	resourceMethod := validated.Method
	if actor.kind == actorTokenV2 {
		// The immutable resource authority predates Bearer uploads and replays
		// resource.create as session-only. The adjacent P2 initialization event
		// retains the actual API-token method and request provenance.
		resourceMethod = AuthMethodSession
	}
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: resourceMethod, Metadata: metadata, Event: auditEvent{TargetType: "resource", TargetID: strconv.FormatInt(intakeID, 10), Action: "resource.create", Result: "success", Reason: "resource_created", After: store.manager.resourceCreateAuditState(projection)}}); err != nil {
		return 0, intakeAborted(err)
	}
	if contentActive && extendedMetadata {
		content, err := store.manager.readResourceV2ProjectionTx(ctx, tx, intakeID, validated.UserID, false)
		if err != nil {
			return 0, intakeAborted(err)
		}
		if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
			TargetType: "resource_v2", TargetID: strconv.FormatInt(intakeID, 10), Action: "resource_v2.initialize", Result: "success", Reason: "resource_v2_initialized", After: store.manager.resourceV2AuditState(content),
		}}); err != nil {
			return 0, intakeAborted(err)
		}
	}
	if result.Metadata.Image != nil && result.Metadata.Image.Publish {
		if _, err := store.manager.createPublicationTx(ctx, tx, intakeID, validated.UserID, validated, metadata, "owner_publish_capability"); err != nil {
			return 0, intakeAborted(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return resultID, fmt.Errorf("%w: %v", intake.ErrCommitUnknown, err)
	}
	return resultID, nil
}

func (m *Manager) insertIntakeContentAuthorityMappingTx(ctx context.Context, tx *sql.Tx, projection resourceProjection, folderID int64, metadata intake.Metadata, tags []tagProjection, now int64) error {
	if folderID <= 0 || now <= 0 || len(tags) != len(metadata.TagIDs) {
		return ErrAuditIntegrity
	}
	var detectedMIME interface{}
	if metadata.Image != nil {
		detectedMIME = metadata.Image.DetectedMIME
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m4_blobs
		(id, owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, declared_mime, detected_mime, state, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'accounted', ?)`, projection.ResourceID, projection.OwnerID, projection.ResourceID,
		projection.StorageKey, projection.ArtifactID, projection.ArtifactIdentity.String, projection.ExpectedSize, projection.SHA256, projection.ContentType, detectedMIME, projection.CreatedAt); err != nil {
		return ErrInternal
	}
	kind := "file"
	if metadata.Text {
		if projection.ContentType != "text/plain" {
			return ErrAuditIntegrity
		}
		kind = "text"
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m4_resources
		(id, legacy_m2_resource_id, owner_user_id, folder_id, blob_id, name, title, description, kind, state, created_at, updated_at, recycled_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?, ?, NULL)`, projection.ResourceID, projection.ResourceID, projection.OwnerID, folderID,
		projection.ResourceID, projection.OriginalFilename, metadata.Title, metadata.Description, kind, projection.CreatedAt, now); err != nil {
		return ErrInternal
	}
	for index, tag := range tags {
		if tag.ID != metadata.TagIDs[index] || tag.OwnerID != projection.OwnerID {
			return ErrAuditIntegrity
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m4_resource_tags (resource_id, tag_id, owner_user_id, created_at) VALUES (?, ?, ?, ?)`, projection.ResourceID, tag.ID, projection.OwnerID, now); err != nil {
			return ErrInternal
		}
	}
	return nil
}

func (store *intakeStore) Fail(ctx context.Context, failure intake.Failure, event intake.AuditEvent) error {
	failure.Metadata = cloneIntakeMetadata(failure.Metadata)
	if err := validateContext(ctx); err != nil {
		return err
	}
	actor, err := store.manager.intakeActor(failure.Principal, failure.OwnerID)
	if err != nil {
		return err
	}
	if _, err := validateStorageKey(failure.StorageKey); err != nil {
		return ErrInvalidInput
	}
	if failure.CleanupPending && !failure.ArtifactExpected {
		return ErrInvalidInput
	}
	eventActor, err := store.manager.intakeActor(event.Principal, event.OwnerID)
	if err != nil || event.Action != intake.AuditFailed || event.OwnerID != failure.OwnerID || event.StorageKey != failure.StorageKey || event.Reason != failure.Reason || subtle.ConstantTimeCompare(actor.proof, eventActor.proof) != 1 {
		return ErrInvalidInput
	}
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	now := store.manager.now()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	authMetadata := cloneIntakeMetadata(failure.Metadata)
	if authMetadata.Image != nil {
		authMetadata.Image.Publish = false
	}
	validated, err := store.validateUploadActorTx(ctx, tx, actor, -1, authMetadata)
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	var intakeID, ownerID, artifactExpected int64
	var status string
	var storedIdentity sql.NullString
	query := `SELECT id, user_id, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, failure.StorageKey).Scan(&intakeID, &ownerID, &status, &artifactExpected, &storedIdentity); err == sql.ErrNoRows {
		return ErrInternal
	} else if err != nil {
		return ErrInternal
	}
	if ownerID != validated.UserID {
		return ErrPermissionDenied
	}
	var expectedSize int64
	if err := tx.QueryRowContext(ctx, `SELECT expected_size FROM m1_upload_intakes WHERE id = ?`, intakeID).Scan(&expectedSize); err != nil {
		return ErrInternal
	}
	reservedMetadata, _, err := store.manager.readIntakeReservationMetadataAudit(ctx, tx, failure.StorageKey, ownerID, expectedSize)
	if err != nil {
		return err
	}
	if !sameIntakeMetadata(reservedMetadata, failure.Metadata) {
		return ErrPermissionDenied
	}
	if status == "staged" {
		return ErrNoChange
	}
	if status == "failed" {
		var releasedQuotaCount int64
		quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
		auditErr := store.confirmFailureAuditTx(ctx, tx, actor, failure)
		presenceErr := store.manager.verifyAuditPresence(ctx, tx)
		if failure.ArtifactIdentity == storedIdentity.String && (artifactExpected == 1) == failure.CleanupPending && quotaErr == nil && auditErr == nil && presenceErr == nil && releasedQuotaCount == 1 {
			return nil
		}
		if errors.Is(auditErr, ErrAuditIntegrity) || errors.Is(presenceErr, ErrAuditIntegrity) {
			return ErrAuditIntegrity
		}
		return ErrInternal
	}
	if status != "reserved" {
		return ErrNoChange
	}
	if failure.ArtifactExpected != (artifactExpected == 1) || failure.ArtifactIdentity != storedIdentity.String {
		return ErrNoChange
	}
	expectedValue := "0"
	if failure.ArtifactExpected {
		expectedValue = "1"
	}
	resultExpected := "0"
	if failure.CleanupPending {
		resultExpected = "1"
	}
	update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET status = 'failed', artifact_expected = ?, expires_at = NULL, updated_at = ? WHERE id = ? AND status = 'reserved' AND artifact_expected = ?`, resultExpected, now.UnixMicro(), intakeID, expectedValue)
	if err != nil {
		return ErrInternal
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	quota, err := tx.ExecContext(ctx, `UPDATE m1_quota_reservations SET released_at = ? WHERE intake_id = ? AND released_at IS NULL`, now.UnixMicro(), intakeID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := quota.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	quotaActive, err := quotaSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if quotaActive {
		if err := releaseStorageQuotaTx(ctx, tx, ownerID, intakeID, now.UnixMicro(), reservedMetadata.Derivative != nil); err != nil {
			return err
		}
	}
	if err := store.manager.appendAuditTx(ctx, tx, now, failureAuditRecord(actor, failure, event.Reason)); err != nil {
		return err
	}
	return commit(tx)
}

func failureAuditRecord(actor Actor, failure intake.Failure, reason string) auditRecord {
	ownerID, _ := strconv.ParseInt(failure.OwnerID, 10, 64)
	return auditRecord{
		ActorUserID: &ownerID,
		AuthMethod:  AuthMethod(actor.AuthMethod()),
		Metadata:    AuditMetadata{RequestID: actor.requestID, Source: actor.source},
		Event: auditEvent{
			TargetType: "upload", TargetID: failure.StorageKey, Action: "upload.failed", Result: "failure", Reason: reason,
			Before: map[string]interface{}{"artifact_expected": failure.ArtifactExpected, "artifact_identity": failure.ArtifactIdentity},
			After:  map[string]interface{}{"cleanup_pending": failure.CleanupPending, "owner_id": ownerID, "storage_key": failure.StorageKey},
		},
	}
}

func (store *intakeStore) confirmFailureAuditTx(ctx context.Context, tx *sql.Tx, actor Actor, failure intake.Failure) error {
	expected := failureAuditRecord(actor, failure, failure.Reason)
	expectedBefore, err := json.Marshal(expected.Event.Before)
	if err != nil {
		return ErrAuditIntegrity
	}
	expectedAfter, err := json.Marshal(expected.Event.After)
	if err != nil {
		return ErrAuditIntegrity
	}
	const predicate = `target_type = 'upload' AND target_id = ? AND action = 'upload.failed' AND result = 'failure'`
	var eventID, count int64
	var durableActor sql.NullInt64
	var method, reason, requestID, source string
	var before, after sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), MIN(event_id), MIN(actor_user_id), MIN(auth_method), MIN(reason), MIN(request_id), MIN(source_channel), MIN(before_json), MIN(after_json) FROM m1_audit_events WHERE `+predicate, failure.StorageKey).Scan(&count, &eventID, &durableActor, &method, &reason, &requestID, &source, &before, &after); err != nil || count != 1 || !durableActor.Valid || expected.ActorUserID == nil || durableActor.Int64 != *expected.ActorUserID || method != string(expected.AuthMethod) || reason != failure.Reason || requestID != expected.Metadata.RequestID || source != string(expected.Metadata.Source) || !before.Valid || before.String != string(expectedBefore) || !after.Valid || after.String != string(expectedAfter) {
		return ErrInternal
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, eventID)
	if _, _, _, err := store.manager.verifyAuditEventRow(row); err != nil {
		return ErrAuditIntegrity
	}
	return nil
}

func (audit *intakeAudit) Record(ctx context.Context, event intake.AuditEvent) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	actor, err := audit.manager.intakeActor(event.Principal, event.OwnerID)
	if err != nil {
		return err
	}
	if event.Action != intake.AuditRejected || event.StorageKey != "" || event.Size != 0 || event.SHA256 != "" {
		return ErrInvalidInput
	}
	reason := event.Reason
	if reason == "" || len(reason) > 64 {
		return ErrInvalidInput
	}
	return audit.manager.appendActorAudit(ctx, actor, AuditMetadata{RequestID: actor.requestID, Source: actor.source}, auditEvent{TargetType: "upload", TargetID: event.OwnerID, Action: "upload.rejected", Result: "denied", Reason: reason, After: map[string]interface{}{"owner_id": actor.userID}})
}

func (m *Manager) intakeActor(principal intake.Principal, owner string) (Actor, error) {
	actor, ok := principal.(Actor)
	if !ok || !m.actorProofValid(actor) || owner != actor.OwnerID() || principal.AuthMethod() != actor.AuthMethod() || principal.RequestSource() != actor.RequestSource() {
		return Actor{}, ErrUnauthenticated
	}
	return actor, nil
}

func validateStorageKey(value string) ([]byte, error) {
	if len(value) != 64 || strings.ToLower(value) != value {
		return nil, ErrInvalidInput
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return nil, ErrInvalidInput
	}
	return decoded, nil
}

func (m *Manager) intakeIdentityExists(ctx context.Context, tx *sql.Tx, key, artifactID string) bool {
	var marker int
	return tx.QueryRowContext(ctx, `SELECT 1 FROM m1_upload_intakes WHERE storage_key IN (?, ?) OR artifact_id IN (?, ?)`, key, artifactID, key, artifactID).Scan(&marker) == nil
}

func validArtifactIdentity(value string) bool {
	if len(value) != 48 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func intakeAborted(kind error) error {
	return fmt.Errorf("%w: %v", intake.ErrCommitAborted, kind)
}

var _ intake.Store = (*intakeStore)(nil)
var _ intake.RestoreStore = (*intakeStore)(nil)
var _ intake.Audit = (*intakeAudit)(nil)
