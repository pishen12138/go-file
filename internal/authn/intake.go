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

type restoredResourceIdentity struct {
	eventID       int64
	priorIdentity string
	newIdentity   string
}

type maintenanceIntakeStore struct {
	maintenance *Maintenance
	generation  uint64
	restore     bool
}

func (store *maintenanceIntakeStore) lock() (*intakeStore, error) {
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

func (store *maintenanceIntakeStore) unlock() { store.maintenance.mu.Unlock() }

func (store *maintenanceIntakeStore) Reserve(ctx context.Context, reservation intake.Reservation, event intake.AuditEvent) error {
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

func (store *maintenanceIntakeStore) ExpectArtifact(ctx context.Context, reservation intake.Reservation) error {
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

func (store *maintenanceIntakeStore) BindArtifact(ctx context.Context, binding intake.ArtifactBinding) error {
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

func (store *maintenanceIntakeStore) CommitWithAudit(ctx context.Context, result intake.Result, event intake.AuditEvent) (int64, error) {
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

func (store *maintenanceIntakeStore) Fail(ctx context.Context, failure intake.Failure, event intake.AuditEvent) error {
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

func (store *maintenanceIntakeStore) ListRecovery(ctx context.Context, query intake.RecoveryQuery) ([]intake.RecoveryRecord, error) {
	durable, err := store.lock()
	if err != nil {
		return nil, err
	}
	defer store.unlock()
	return durable.ListRecovery(ctx, query)
}

func (store *maintenanceIntakeStore) LookupRecovery(ctx context.Context, storageKey string) (intake.RecoveryRecord, bool, error) {
	durable, err := store.lock()
	if err != nil {
		return intake.RecoveryRecord{}, false, err
	}
	defer store.unlock()
	return durable.LookupRecovery(ctx, storageKey)
}

func (store *maintenanceIntakeStore) ConfirmCommit(ctx context.Context, result intake.Result) error {
	durable, err := store.lock()
	if err != nil {
		return err
	}
	defer store.unlock()
	return durable.ConfirmCommit(ctx, result)
}

func (store *maintenanceIntakeStore) RollbackRecovery(ctx context.Context, record intake.RecoveryRecord) error {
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

func (store *maintenanceIntakeStore) ListRestoreArtifacts(ctx context.Context, afterStorageKey string) ([]intake.RestoreArtifactRecord, error) {
	durable, err := store.lock()
	if err != nil {
		return nil, err
	}
	defer store.unlock()
	if !store.restore {
		return nil, ErrAuditIntegrity
	}
	return durable.ListRestoreArtifacts(ctx, afterStorageKey)
}

func (store *maintenanceIntakeStore) LookupRestoreArtifact(ctx context.Context, storageKey string) (intake.RestoreArtifactRecord, bool, error) {
	durable, err := store.lock()
	if err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	defer store.unlock()
	if !store.restore {
		return intake.RestoreArtifactRecord{}, false, ErrAuditIntegrity
	}
	return durable.LookupRestoreArtifact(ctx, storageKey)
}

func (store *maintenanceIntakeStore) PrepareRestoreArtifact(ctx context.Context, binding intake.RestoreArtifactBinding) (intake.RestoreArtifactBinding, bool, error) {
	durable, err := store.lock()
	if err != nil {
		return intake.RestoreArtifactBinding{}, false, err
	}
	defer store.unlock()
	if !store.restore {
		return intake.RestoreArtifactBinding{}, false, ErrAuditIntegrity
	}
	return durable.PrepareRestoreArtifact(ctx, binding)
}

func (store *maintenanceIntakeStore) CommitRestoreArtifact(ctx context.Context, binding intake.RestoreArtifactBinding) error {
	durable, err := store.lock()
	if err != nil {
		return err
	}
	defer store.unlock()
	if !store.restore {
		return ErrAuditIntegrity
	}
	return durable.CommitRestoreArtifact(ctx, binding)
}

// IntakeStore returns the SQL metadata and quota store bound to this Manager.
func (m *Manager) IntakeStore() intake.Store { return &intakeStore{manager: m} }

// IntakeAudit returns the rejection audit sink. Reservation, commit, and
// failure events are appended by their owning SQL state transaction.
func (m *Manager) IntakeAudit() intake.Audit { return &intakeAudit{manager: m} }

func (store *intakeStore) Reserve(ctx context.Context, reservation intake.Reservation, event intake.AuditEvent) error {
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
	if err != nil || artifactErr != nil || reservation.ArtifactID == reservation.StorageKey || reservation.ExpectedSize < 0 || reservation.OriginalFilename == "" || reservation.DeclaredMIME == "" {
		return ErrInvalidInput
	}
	now := store.manager.now()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	requirements := actorRequirements{}
	if actor.kind == actorToken {
		requirements.scopes = []Scope{ScopeUpload}
	}
	validated, err := store.manager.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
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
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_quota_reservations (intake_id, user_id, reserved_bytes, expires_at, released_at, created_at) VALUES (?, ?, ?, ?, NULL, ?)`, intakeID, validated.UserID, reservation.ExpectedSize, now.Add(IntakeReservationLifetime).UnixMicro(), now.UnixMicro()); err != nil {
		return ErrInternal
	}
	metadata := AuditMetadata{RequestID: actor.requestID, Source: actor.source}
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "upload", TargetID: reservation.StorageKey, Action: "upload.reserved", Result: "success", Reason: "upload_reservation_created", After: map[string]interface{}{"owner_id": validated.UserID, "storage_key": reservation.StorageKey, "size": reservation.ExpectedSize}}}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var intakeCount, quotaCount, auditCount int64
		intakeErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_upload_intakes WHERE storage_key = ? AND artifact_id = ? AND user_id = ? AND status = 'reserved' AND expected_size = ? AND artifact_expected = '0'`, reservation.StorageKey, reservation.ArtifactID, validated.UserID, reservation.ExpectedSize).Scan(&intakeCount)
		quotaErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_quota_reservations q JOIN m1_upload_intakes i ON i.id = q.intake_id WHERE i.storage_key = ? AND q.user_id = ? AND q.reserved_bytes = ? AND q.released_at IS NULL`, reservation.StorageKey, validated.UserID, reservation.ExpectedSize).Scan(&quotaCount)
		auditErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.reserved' AND result = 'success'`, reservation.StorageKey).Scan(&auditCount)
		if intakeErr == nil && quotaErr == nil && auditErr == nil && intakeCount == 1 && quotaCount == 1 && auditCount == 1 {
			return nil
		}
		return intake.ErrReserveUnknown
	}
	return nil
}

func (store *intakeStore) ExpectArtifact(ctx context.Context, reservation intake.Reservation) error {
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
	if _, err := validateStorageKey(reservation.ArtifactID); err != nil || reservation.ArtifactID == reservation.StorageKey || reservation.ExpectedSize < 0 || reservation.OriginalFilename == "" || reservation.DeclaredMIME == "" {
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
	requirements := actorRequirements{}
	if actor.kind == actorToken {
		requirements.scopes = []Scope{ScopeUpload}
	}
	validated, err := store.manager.validateActorTx(ctx, tx, actor, requirements)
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
	if verificationErr == nil && count == 1 {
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
	(SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'resource' AND a.target_id = CAST(i.id AS CHAR) AND a.action = 'resource.delete' AND a.result = 'success')`

func restoreArtifactSelect(dialect migrate.Dialect) string {
	columns := restoreArtifactColumns
	if dialect == migrate.SQLite {
		columns = strings.ReplaceAll(columns, "CAST(i.id AS CHAR)", "CAST(i.id AS TEXT)")
	}
	return columns
}

func verifyRestoreProjection(ctx context.Context, query rowQueryer) error {
	var missing, unexplained, duplicateIdentities int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_upload_intakes i LEFT JOIN m2_resources r ON r.id = i.id WHERE i.status = 'staged' AND (r.id IS NULL OR i.user_id IS NULL OR i.user_id != r.owner_id)`).Scan(&missing); err != nil {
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
	arguments := make([]interface{}, 0, 2)
	where := `i.status = 'staged' AND i.artifact_expected = '1'`
	if afterStorageKey != "" {
		where += ` AND i.storage_key > ?`
		arguments = append(arguments, afterStorageKey)
	}
	arguments = append(arguments, intake.RecoveryBatchSize)
	rows, err := tx.QueryContext(ctx, `SELECT `+restoreArtifactSelect(store.manager.dialect)+`
		FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id WHERE `+where+` ORDER BY i.storage_key LIMIT ?`, arguments...)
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
		if err := store.manager.verifyResourceAuditRowsTx(ctx, tx, record); err != nil {
			return nil, err
		}
		if err := store.manager.verifyResourceArtifactAuthorityTx(ctx, tx, record); err != nil {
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
	row := tx.QueryRowContext(ctx, `SELECT `+restoreArtifactSelect(store.manager.dialect)+`
		FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id WHERE i.storage_key = ? AND i.status = 'staged' AND i.artifact_expected = '1'`, storageKey)
	record, err := scanRestoreArtifact(row)
	if err == sql.ErrNoRows {
		return intake.RestoreArtifactRecord{}, false, nil
	}
	if err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	if err := store.manager.verifyResourceAuditRowsTx(ctx, tx, record); err != nil {
		return intake.RestoreArtifactRecord{}, false, err
	}
	if err := store.manager.verifyResourceArtifactAuthorityTx(ctx, tx, record); err != nil {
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
	var reserveAudits, commitAudits, failureAudits, recoveryAudits, activeQuotas, releasedQuotas, resourceAudits, deleteAudits int64
	var reserveActor, commitActor, resourceActor sql.NullInt64
	var reserveAfter, commitAfter, resourceAction, resourceAfter sql.NullString
	if err := scanner.Scan(&record.ResourceID, &record.OwnerID, &resourceOwner, &resourceStatus, &record.StorageKey, &record.ArtifactID, &identity, &expectedSize, &receivedSize, &checksum,
		&reserveAudits, &reserveActor, &reserveAfter, &commitAudits, &commitActor, &commitAfter, &failureAudits, &recoveryAudits, &activeQuotas, &releasedQuotas,
		&resourceAudits, &resourceAction, &resourceActor, &resourceAfter, &deleteAudits); err != nil {
		if err == sql.ErrNoRows {
			return intake.RestoreArtifactRecord{}, sql.ErrNoRows
		}
		return intake.RestoreArtifactRecord{}, ErrInternal
	}
	if identity.Valid {
		record.PriorIdentity = identity.String
	}
	record.Size = expectedSize
	record.SHA256 = hex.EncodeToString(checksum)
	reserveJSON, _ := json.Marshal(map[string]interface{}{"owner_id": record.OwnerID, "size": record.Size, "storage_key": record.StorageKey})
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
	reserveValid := reserveAudits == 1 && reserveActor.Valid && reserveActor.Int64 == record.OwnerID && reserveAfter.Valid && reserveAfter.String == string(reserveJSON)
	quotaValid := activeQuotas == 0 && releasedQuotas == 1
	if legacyAdoption {
		reserveValid = reserveAudits == 0 || reserveValid
		quotaValid = activeQuotas == 0 && (releasedQuotas == 0 || releasedQuotas == 1)
	}
	if _, err := validateStorageKey(record.StorageKey); err != nil {
		return intake.RestoreArtifactRecord{}, ErrAuditIntegrity
	}
	_, artifactKeyErr := validateStorageKey(record.ArtifactID)
	if record.ResourceID <= 0 || record.OwnerID <= 0 || resourceOwner != record.OwnerID ||
		(resourceStatus != ResourceStatusActive && resourceStatus != ResourceStatusDeleted) ||
		(resourceStatus == ResourceStatusActive && deleteAudits != 0) || (resourceStatus == ResourceStatusDeleted && deleteAudits != 1) ||
		artifactKeyErr != nil || record.ArtifactID == record.StorageKey ||
		identity.Valid && !validArtifactIdentity(identity.String) || expectedSize < 0 || receivedSize != expectedSize || len(checksum) != 32 ||
		!reserveValid ||
		commitAudits != 1 || !commitActor.Valid || commitActor.Int64 != record.OwnerID || !commitValid || !auditExactFields(commitObject, "durability", "owner_id", "sha256", "size") ||
		!commitOwnerOK || commitOwner != record.OwnerID || !commitSizeOK || commitSize != record.Size || !commitSHAOK || commitSHA != record.SHA256 || !durabilityOK ||
		!auditReasonIn(commitDurability, string(intake.DurabilityFileAndDirectorySynced), string(intake.DurabilityFileSyncedDirectoryUnsupported)) ||
		failureAudits != 0 || recoveryAudits != 0 || !quotaValid ||
		resourceAudits != 1 || !resourceAction.Valid || !auditReasonIn(resourceAction.String, "resource.create", "resource.adopt") ||
		!resourceActor.Valid || resourceActor.Int64 != record.OwnerID || !resourceValid || !resourceFieldsOK || !resourceOwnerOK || resourceOwnerValue != record.OwnerID ||
		!resourceSizeOK || resourceSize != record.Size || !resourceSHAOK || resourceSHA != record.SHA256 {
		return intake.RestoreArtifactRecord{}, ErrAuditIntegrity
	}
	return record, nil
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

func (m *Manager) verifyCommittedResourceProjectionTx(ctx context.Context, tx *sql.Tx) error {
	if err := verifyRestoreProjection(ctx, tx); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m2_resources ORDER BY id`)
	if err != nil {
		return ErrInternal
	}
	resourceIDs := make(map[int64]struct{})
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
	for resourceID := range resourceIDs {
		if _, err := m.verifiedResourceRecordTx(ctx, tx, resourceID); err != nil {
			return err
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT target_id FROM m1_audit_events WHERE target_type = 'resource' AND action IN ('resource.create', 'resource.adopt', 'resource.seal', 'resource.authority_transition', 'resource.delete')`)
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
	if err := m.verifyResourceArtifactAuthorityTx(ctx, tx, record); err != nil {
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
		{targetType: "resource", targetID: strconv.FormatInt(record.ResourceID, 10), actions: "'resource.delete'", minimum: 0, maximum: 1},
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
	projection, err := m.readResourceProjectionTx(ctx, tx, record.ResourceID)
	if err != nil || projection.restoreRecord() != record {
		return ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind' ORDER BY event_id`, record.StorageKey)
	if err != nil {
		return ErrInternal
	}
	restores := make([]restoredResourceIdentity, 0)
	for rows.Next() {
		eventID, _, _, event, err := m.verifyStoredAuditEventRow(rows)
		if err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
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
			return ErrAuditIntegrity
		}
		restores = append(restores, restoredResourceIdentity{eventID: eventID, priorIdentity: priorIdentity, newIdentity: identity})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	if len(restores) != 0 && restores[len(restores)-1].newIdentity != record.PriorIdentity {
		return ErrAuditIntegrity
	}
	initialIdentity := record.PriorIdentity
	if len(restores) != 0 {
		initialIdentity = restores[0].priorIdentity
	}
	if !validArtifactIdentity(initialIdentity) {
		return ErrAuditIntegrity
	}

	resourceID := strconv.FormatInt(record.ResourceID, 10)
	resourceRows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action IN ('resource.create', 'resource.adopt', 'resource.seal', 'resource.authority_transition', 'resource.delete') ORDER BY event_id`, resourceID)
	if err != nil {
		return ErrInternal
	}
	defer resourceRows.Close()
	var lifecycleEventID, lifecycleOccurred, deleteEventID, transitionEventID int64
	var lifecycleEvent, deleteEvent, transitionEvent auditRecord
	for resourceRows.Next() {
		eventID, occurred, _, _, event, err := m.verifyStoredAuditEventRowAt(resourceRows)
		if err != nil {
			return ErrAuditIntegrity
		}
		switch event.Event.Action {
		case "resource.create", "resource.adopt":
			if lifecycleEventID != 0 {
				return ErrAuditIntegrity
			}
			lifecycleEventID, lifecycleOccurred, lifecycleEvent = eventID, occurred, event
		case "resource.delete":
			if deleteEventID != 0 {
				return ErrAuditIntegrity
			}
			deleteEventID, deleteEvent = eventID, event
		case "resource.authority_transition":
			if transitionEventID != 0 {
				return ErrAuditIntegrity
			}
			transitionEventID, transitionEvent = eventID, event
		default:
			if event.Event.Action != "resource.seal" {
				return ErrAuditIntegrity
			}
		}
	}
	if err := resourceRows.Err(); err != nil {
		return ErrInternal
	}
	if err := resourceRows.Close(); err != nil {
		return ErrInternal
	}
	if lifecycleEventID == 0 || lifecycleEvent.ActorUserID == nil || *lifecycleEvent.ActorUserID != projection.OwnerID {
		return ErrAuditIntegrity
	}
	commit, err := m.singleResourceAuthorityEventTx(ctx, tx, "upload", record.StorageKey, "'upload.committed'")
	if err != nil || commit.record.ActorUserID == nil || *commit.record.ActorUserID != projection.OwnerID {
		return ErrAuditIntegrity
	}
	if lifecycleEvent.Event.Action == "resource.create" {
		if lifecycleEventID != commit.eventID+1 || lifecycleOccurred != commit.occurred || lifecycleOccurred != projection.CreatedAt ||
			lifecycleEvent.AuthMethod != commit.record.AuthMethod || lifecycleEvent.Metadata != commit.record.Metadata {
			return ErrAuditIntegrity
		}
	} else if lifecycleEventID <= commit.eventID || lifecycleOccurred < projection.CreatedAt || lifecycleEvent.AuthMethod != AuthMethodSystem ||
		lifecycleEvent.Metadata.Source != SourceSystem || lifecycleEvent.Metadata.RequestID != "system-resource-reconciler" {
		return ErrAuditIntegrity
	}
	if projection.Status == ResourceStatusActive &&
		(lifecycleEvent.Event.Action == "resource.create" && projection.UpdatedAt != projection.CreatedAt || lifecycleEvent.Event.Action == "resource.adopt" && projection.UpdatedAt != lifecycleOccurred) {
		return ErrAuditIntegrity
	}
	for _, restore := range restores {
		if restore.eventID <= lifecycleEventID {
			return ErrAuditIntegrity
		}
	}
	if transitionEventID != 0 {
		return m.verifyTransitionedResourceAuthority(ctx, tx, projection, initialIdentity, restores, lifecycleEventID, lifecycleOccurred, lifecycleEvent, deleteEventID, deleteEvent, transitionEventID, transitionEvent)
	}
	if lifecycleEvent.Event.Action != "resource.create" {
		return ErrAuditIntegrity
	}

	created := projection
	created.ArtifactIdentity = sql.NullString{String: initialIdentity, Valid: true}
	created.Status = ResourceStatusActive
	created.DeletedAt = sql.NullInt64{}
	created.UpdatedAt = created.CreatedAt
	createBinding, bindingOK := auditStringField(lifecycleEvent.Event.After, "binding")
	bindingVersion, versionOK := auditIntegerField(lifecycleEvent.Event.After, "binding_version")
	ownerID, ownerOK := auditIntegerField(lifecycleEvent.Event.After, "owner_id")
	size, sizeOK := auditIntegerField(lifecycleEvent.Event.After, "size")
	checksum, checksumOK := auditStringField(lifecycleEvent.Event.After, "sha256")
	if !auditExactFields(lifecycleEvent.Event.Before) || !auditExactFields(lifecycleEvent.Event.After, "binding", "binding_version", "owner_id", "sha256", "size") ||
		!bindingOK || createBinding != hex.EncodeToString(m.resourceProjectionBinding(created)) || !versionOK || bindingVersion != resourceBindingVersion ||
		!ownerOK || ownerID != projection.OwnerID || !sizeOK || size != projection.ExpectedSize || !checksumOK || checksum != hex.EncodeToString(projection.SHA256) {
		return ErrAuditIntegrity
	}

	if projection.Status == ResourceStatusActive {
		if deleteEventID != 0 {
			return ErrAuditIntegrity
		}
		return nil
	}
	if deleteEventID <= lifecycleEventID {
		return ErrAuditIntegrity
	}
	if err := m.verifyResourceDeleteActorAuthorityTx(ctx, tx, deleteEventID, projection.OwnerID, deleteEvent); err != nil {
		return err
	}
	identityAtDelete := initialIdentity
	for _, restore := range restores {
		if restore.eventID >= deleteEventID {
			break
		}
		identityAtDelete = restore.newIdentity
	}
	beforeDelete := created
	beforeDelete.ArtifactIdentity = sql.NullString{String: identityAtDelete, Valid: true}
	afterDelete := beforeDelete
	afterDelete.Status = ResourceStatusDeleted
	afterDelete.DeletedAt = projection.DeletedAt
	afterDelete.UpdatedAt = projection.DeletedAt.Int64
	beforeBinding, beforeBindingOK := auditStringField(deleteEvent.Event.Before, "binding")
	beforeVersion, beforeVersionOK := auditIntegerField(deleteEvent.Event.Before, "binding_version")
	beforeStatus, beforeStatusOK := auditStringField(deleteEvent.Event.Before, "status")
	afterBinding, afterBindingOK := auditStringField(deleteEvent.Event.After, "binding")
	afterVersion, afterVersionOK := auditIntegerField(deleteEvent.Event.After, "binding_version")
	afterStatus, afterStatusOK := auditStringField(deleteEvent.Event.After, "status")
	if !auditExactFields(deleteEvent.Event.Before, "binding", "binding_version", "status") || !auditExactFields(deleteEvent.Event.After, "binding", "binding_version", "status") ||
		!beforeBindingOK || beforeBinding != hex.EncodeToString(m.resourceProjectionBinding(beforeDelete)) || !afterBindingOK || afterBinding != hex.EncodeToString(m.resourceProjectionBinding(afterDelete)) ||
		!beforeVersionOK || beforeVersion != resourceBindingVersion || !afterVersionOK || afterVersion != resourceBindingVersion ||
		!beforeStatusOK || beforeStatus != ResourceStatusActive || !afterStatusOK || afterStatus != ResourceStatusDeleted {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyTransitionedResourceAuthority(ctx context.Context, tx *sql.Tx, projection resourceProjection, initialIdentity string, restores []restoredResourceIdentity,
	lifecycleEventID, lifecycleOccurred int64, lifecycleEvent auditRecord, deleteEventID int64, deleteEvent auditRecord, transitionEventID int64, transitionEvent auditRecord) error {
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
	if deleteEventID <= lifecycleEventID || !projection.DeletedAt.Valid {
		return ErrAuditIntegrity
	}
	beforeStatus, beforeStatusOK := auditStringField(deleteEvent.Event.Before, "status")
	afterStatus, afterStatusOK := auditStringField(deleteEvent.Event.After, "status")
	if err := m.verifyResourceDeleteActorAuthorityTx(ctx, tx, deleteEventID, projection.OwnerID, deleteEvent); err != nil ||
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
	query := `SELECT ` + restoreArtifactSelect(store.manager.dialect) + ` FROM m1_upload_intakes i JOIN m2_resources r ON r.id = i.id WHERE i.storage_key = ? AND i.status = 'staged' AND i.artifact_expected = '1'`
	if lock && store.manager.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	record, err := scanRestoreArtifact(tx.QueryRowContext(ctx, query, storageKey))
	if err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	if err := store.manager.verifyResourceAuditRowsTx(ctx, tx, record); err != nil {
		return intake.RestoreArtifactRecord{}, err
	}
	if err := store.manager.verifyResourceArtifactAuthorityTx(ctx, tx, record); err != nil {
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
		if err := m.verifyResourceArtifactAuthorityTx(ctx, tx, record); err != nil {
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

func verifyRestoreCommit(ctx context.Context, manager *Manager, query rowQueryer, binding intake.RestoreArtifactBinding, checksum []byte) error {
	var rowCount int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_upload_intakes WHERE id = ? AND user_id = ? AND storage_key = ? AND artifact_id = ? AND status = 'staged' AND artifact_expected = '1' AND expected_size = ? AND received_size = ? AND content_sha256 = ? AND artifact_identity = ?`, binding.ResourceID, binding.OwnerID, binding.StorageKey, binding.ArtifactID, binding.Size, binding.Size, checksum, binding.NewIdentity).Scan(&rowCount); err != nil || rowCount != 1 {
		return ErrAuditIntegrity
	}
	var eventID, count int64
	expectedBefore, _ := json.Marshal(restoreCommitAuditRecord(binding).Event.Before)
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(event_id), 0) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind' AND result = 'success' AND reason = 'restored_artifact_rebound' AND before_json = ?`, binding.StorageKey, string(expectedBefore)).Scan(&count, &eventID); err != nil || count != 1 || eventID != binding.PrepareEventID+1 {
		return ErrAuditIntegrity
	}
	return verifyRestoreAuditEvent(ctx, manager, query, eventID, restoreCommitAuditRecord(binding))
}

func (store *intakeStore) LookupRecovery(ctx context.Context, storageKey string) (intake.RecoveryRecord, bool, error) {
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
	err := store.manager.db.QueryRowContext(ctx, `SELECT storage_key, artifact_id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity, (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.committed' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NOT NULL), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.reserved' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NULL), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.failed' AND a.result = 'failure'), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.recovery_rolled_back' AND a.result = 'success') FROM m1_upload_intakes WHERE storage_key = ? AND (status IN ('reserved', 'staged') OR status = 'failed' AND artifact_expected = '1')`, storageKey).Scan(&record.StorageKey, &record.ArtifactID, &userID, &record.OriginalFilename, &record.DeclaredMIME, &record.ExpectedSize, &record.ReceivedSize, &checksum, &record.Status, &artifactExpected, &identity, &auditCount, &releasedQuotaCount, &reserveAuditCount, &activeQuotaCount, &failureAuditCount, &recoveryAuditCount)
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
	return record, true, nil
}

func (store *intakeStore) ConfirmCommit(ctx context.Context, result intake.Result) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	checksum, err := hex.DecodeString(result.SHA256)
	ownerIDValue, ownerErr := strconv.ParseInt(result.OwnerID, 10, 64)
	_, keyErr := validateStorageKey(result.StorageKey)
	if err != nil || len(checksum) != 32 || strings.ToLower(result.SHA256) != result.SHA256 || ownerErr != nil || ownerIDValue <= 0 || strconv.FormatInt(ownerIDValue, 10) != result.OwnerID || keyErr != nil || result.ResourceID <= 0 || result.OriginalFilename == "" || result.MIME == "" || result.Size < 0 || !validArtifactIdentity(result.ArtifactIdentity) || result.Durability != intake.DurabilityFileAndDirectorySynced && result.Durability != intake.DurabilityFileSyncedDirectoryUnsupported {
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
	if result.ResourceID != intakeID || filename != result.OriginalFilename || mime != result.MIME || expected != result.Size {
		return ErrPermissionDenied
	}
	if ownerID.Valid && ownerID.Int64 != ownerIDValue {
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
	if _, artifactErr := validateStorageKey(artifactID); err != nil || artifactErr != nil || artifactID == result.StorageKey || ownerID <= 0 || intakeID <= 0 || result.ResourceID > 0 && result.ResourceID != intakeID {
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
	if err := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, request_id, source_channel, before_json, after_json, previous_hash FROM m1_audit_events WHERE `+resourcePredicate, resourceID).Scan(&resourceEventID, &resourceOccurredAt, &resourceActor, &resourceMethod, &resourceRequestID, &resourceSource, &resourceBeforeJSON, &resourceAfterJSON, &resourcePreviousHash); err != nil || resourceEventID != uploadEventID+1 || resourceOccurredAt != uploadOccurredAt || !resourceActor.Valid || resourceActor.Int64 != ownerID || resourceMethod != uploadMethod || resourceRequestID != uploadRequestID || resourceSource != uploadSource || !resourceBeforeJSON.Valid || resourceBeforeJSON.String != "{}" || !resourceAfterJSON.Valid || resourceAfterJSON.String != string(resourceAfter) || subtle.ConstantTimeCompare(resourcePreviousHash, uploadHash) != 1 {
		return ErrAuditIntegrity
	}
	resourceRow := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, resourceEventID)
	if _, _, _, err := store.manager.verifyAuditEventRow(resourceRow); err != nil {
		return ErrAuditIntegrity
	}
	return nil
}

func (store *intakeStore) RollbackRecovery(ctx context.Context, record intake.RecoveryRecord) error {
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

func (store *intakeStore) CommitWithAudit(ctx context.Context, result intake.Result, event intake.AuditEvent) (int64, error) {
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
	if err != nil || len(checksum) != 32 || strings.ToLower(result.SHA256) != result.SHA256 || result.Size < 0 || result.MIME == "" || result.OriginalFilename == "" || !validArtifactIdentity(result.ArtifactIdentity) || (result.Durability != intake.DurabilityFileAndDirectorySynced && result.Durability != intake.DurabilityFileSyncedDirectoryUnsupported) {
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
	requirements := actorRequirements{}
	if actor.kind == actorToken {
		requirements.scopes = []Scope{ScopeUpload}
	}
	validated, err := store.manager.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return 0, finishActorValidation(tx, err, intakeAborted(ErrUnauthenticated))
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
	if ownerID != validated.UserID || result.ResourceID > 0 && result.ResourceID != intakeID || filename != result.OriginalFilename || mime != result.MIME || expected != result.Size {
		return 0, intakeAborted(ErrPermissionDenied)
	}
	if status == "staged" {
		var releasedQuotaCount int64
		auditErr := store.confirmCommitAuditTx(ctx, tx, result, intakeID, artifactID)
		quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
		presenceErr := store.manager.verifyAuditPresence(ctx, tx)
		if artifactExpected == 1 && storedIdentity.Valid && storedIdentity.String == result.ArtifactIdentity && received == result.Size && subtle.ConstantTimeCompare(storedChecksum, checksum) == 1 && auditErr == nil && quotaErr == nil && releasedQuotaCount == 1 && presenceErr == nil {
			return intakeID, nil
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
	if _, err := tx.ExecContext(ctx, `INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, ?, ?)`, intakeID, validated.UserID, now.UnixMicro(), now.UnixMicro()); err != nil {
		return 0, intakeAborted(ErrInternal)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m2_resource_projection_versions (resource_id, binding_version) VALUES (?, ?)`, intakeID, resourceBindingVersion); err != nil {
		return 0, intakeAborted(ErrInternal)
	}
	metadata := AuditMetadata{RequestID: actor.requestID, Source: actor.source}
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "upload", TargetID: result.StorageKey, Action: "upload.committed", Result: "success", Reason: "upload_committed", After: map[string]interface{}{"owner_id": validated.UserID, "size": result.Size, "sha256": result.SHA256, "durability": string(result.Durability)}}}); err != nil {
		return 0, intakeAborted(err)
	}
	projection := resourceProjection{ResourceID: intakeID, IntakeOwnerID: validated.UserID, OwnerID: validated.UserID, OriginalFilename: filename, ContentType: mime,
		StorageKey: result.StorageKey, ArtifactID: artifactID, ArtifactIdentity: storedIdentity, ExpectedSize: expected, ReceivedSize: result.Size, SHA256: checksum,
		IntakeStatus: "staged", ArtifactExpected: 1, Status: ResourceStatusActive, CreatedAt: now.UnixMicro(), UpdatedAt: now.UnixMicro(), BindingVersion: sql.NullInt64{Int64: resourceBindingVersion, Valid: true}}
	if !validResourceProjection(projection) {
		return 0, intakeAborted(ErrAuditIntegrity)
	}
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "resource", TargetID: strconv.FormatInt(intakeID, 10), Action: "resource.create", Result: "success", Reason: "resource_created", After: store.manager.resourceCreateAuditState(projection)}}); err != nil {
		return 0, intakeAborted(err)
	}
	if err := tx.Commit(); err != nil {
		return intakeID, ErrInternal
	}
	return intakeID, nil
}

func (store *intakeStore) Fail(ctx context.Context, failure intake.Failure, event intake.AuditEvent) error {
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
	requirements := actorRequirements{}
	if actor.kind == actorToken {
		requirements.scopes = []Scope{ScopeUpload}
	}
	validated, err := store.manager.validateActorTx(ctx, tx, actor, requirements)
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
