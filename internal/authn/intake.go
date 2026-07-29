package authn

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go-file/internal/intake"
)

const IntakeReservationLifetime = 24 * time.Hour

type intakeStore struct{ manager *Manager }
type intakeAudit struct{ manager *Manager }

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
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, expires_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, 0, NULL, 'reserved', ?, ?, ?)`,
		lookup, validated.UserID, reservation.OriginalFilename, reservation.StorageKey, reservation.ArtifactID, reservation.DeclaredMIME, reservation.ExpectedSize, now.Add(IntakeReservationLifetime).UnixMicro(), now.UnixMicro(), now.UnixMicro())
	if err != nil {
		if store.manager.intakeIdentityExists(ctx, tx, reservation.StorageKey, reservation.ArtifactID) {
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
		intakeErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_upload_intakes WHERE storage_key = ? AND artifact_id = ? AND user_id = ? AND status = 'reserved' AND expected_size = ?`, reservation.StorageKey, reservation.ArtifactID, validated.UserID, reservation.ExpectedSize).Scan(&intakeCount)
		quotaErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_quota_reservations q JOIN m1_upload_intakes i ON i.id = q.intake_id WHERE i.storage_key = ? AND q.user_id = ? AND q.reserved_bytes = ? AND q.released_at IS NULL`, reservation.StorageKey, validated.UserID, reservation.ExpectedSize).Scan(&quotaCount)
		auditErr := store.manager.db.QueryRowContext(verificationCtx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.reserved' AND result = 'success'`, reservation.StorageKey).Scan(&auditCount)
		if intakeErr == nil && quotaErr == nil && auditErr == nil && intakeCount == 1 && quotaCount == 1 && auditCount == 1 {
			return nil
		}
		return intake.ErrReserveUnknown
	}
	return nil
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
	where := "status = 'reserved'"
	arguments := make([]interface{}, 0, 2)
	if query.IncludeStaged {
		where = "status IN ('reserved', 'staged')"
	}
	if query.AfterStorageKey != "" {
		where += " AND storage_key > ?"
		arguments = append(arguments, query.AfterStorageKey)
	}
	arguments = append(arguments, intake.RecoveryBatchSize)
	rows, err := store.manager.db.QueryContext(ctx, `SELECT storage_key, artifact_id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status, (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.committed' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NOT NULL) FROM m1_upload_intakes WHERE `+where+` ORDER BY storage_key LIMIT ?`, arguments...)
	if err != nil {
		return nil, ErrInternal
	}
	defer rows.Close()
	records := make([]intake.RecoveryRecord, 0)
	for rows.Next() {
		var record intake.RecoveryRecord
		var userID sql.NullInt64
		var checksum []byte
		var auditCount, releasedQuotaCount int64
		if err := rows.Scan(&record.StorageKey, &record.ArtifactID, &userID, &record.OriginalFilename, &record.DeclaredMIME, &record.ExpectedSize, &record.ReceivedSize, &checksum, &record.Status, &auditCount, &releasedQuotaCount); err != nil {
			return nil, ErrInternal
		}
		if record.Status == "staged" && (auditCount != 1 || releasedQuotaCount != 1) {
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
	var auditCount, releasedQuotaCount int64
	err := store.manager.db.QueryRowContext(ctx, `SELECT storage_key, artifact_id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status, (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'upload' AND a.target_id = m1_upload_intakes.storage_key AND a.action = 'upload.committed' AND a.result = 'success'), (SELECT COUNT(*) FROM m1_quota_reservations q WHERE q.intake_id = m1_upload_intakes.id AND q.released_at IS NOT NULL) FROM m1_upload_intakes WHERE storage_key = ? AND status IN ('reserved', 'staged')`, storageKey).Scan(&record.StorageKey, &record.ArtifactID, &userID, &record.OriginalFilename, &record.DeclaredMIME, &record.ExpectedSize, &record.ReceivedSize, &checksum, &record.Status, &auditCount, &releasedQuotaCount)
	if err == sql.ErrNoRows {
		return intake.RecoveryRecord{}, false, nil
	}
	if err != nil || (record.Status == "staged" && (auditCount != 1 || releasedQuotaCount != 1)) {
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
	if err != nil || len(checksum) != 32 || result.StorageKey == "" || result.OwnerID == "" || result.OriginalFilename == "" || result.MIME == "" || result.Size < 0 {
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
	var filename, mime, status string
	var storedChecksum []byte
	query := `SELECT id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, result.StorageKey).Scan(&intakeID, &ownerID, &filename, &mime, &expected, &received, &storedChecksum, &status); err != nil {
		return ErrInternal
	}
	if filename != result.OriginalFilename || mime != result.MIME || expected != result.Size {
		return ErrPermissionDenied
	}
	owner := ""
	if ownerID.Valid {
		owner = strconv.FormatInt(ownerID.Int64, 10)
	}
	if result.OwnerID != owner {
		return ErrPermissionDenied
	}
	if status != "staged" {
		return ErrNoChange
	}
	var auditCount, releasedQuotaCount int64
	auditErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.committed' AND result = 'success'`, result.StorageKey).Scan(&auditCount)
	quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
	presenceErr := store.manager.verifyAuditPresence(ctx, tx)
	if received == result.Size && subtle.ConstantTimeCompare(storedChecksum, checksum) == 1 && auditErr == nil && auditCount == 1 && quotaErr == nil && releasedQuotaCount == 1 && presenceErr == nil {
		return nil
	}
	return ErrInternal
}

func (store *intakeStore) RollbackRecovery(ctx context.Context, record intake.RecoveryRecord) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if _, err := validateStorageKey(record.StorageKey); err != nil {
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
	var intakeID, expected int64
	var ownerID sql.NullInt64
	var filename, artifactID, mime, status string
	query := `SELECT id, user_id, original_filename, artifact_id, content_type, expected_size, status FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, record.StorageKey).Scan(&intakeID, &ownerID, &filename, &artifactID, &mime, &expected, &status); err == sql.ErrNoRows {
		return ErrNoChange
	} else if err != nil {
		return ErrInternal
	}
	owner := ""
	if ownerID.Valid {
		owner = strconv.FormatInt(ownerID.Int64, 10)
	}
	if record.OwnerID != owner || record.OriginalFilename != filename || record.ArtifactID != artifactID || record.DeclaredMIME != mime || record.ExpectedSize != expected {
		return ErrPermissionDenied
	}
	if status == "failed" {
		var releasedQuotaCount, auditCount int64
		quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
		auditErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.recovery_rolled_back' AND result = 'success'`, record.StorageKey).Scan(&auditCount)
		if quotaErr == nil && auditErr == nil && releasedQuotaCount == 1 && auditCount == 1 {
			return nil
		}
		return ErrInternal
	}
	if status != "reserved" {
		return ErrNoChange
	}
	update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET status = 'failed', expires_at = NULL, updated_at = ? WHERE id = ? AND status = 'reserved'`, now.UnixMicro(), intakeID)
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

func (store *intakeStore) CommitWithAudit(ctx context.Context, result intake.Result, event intake.AuditEvent) error {
	if err := validateContext(ctx); err != nil {
		return intakeAborted(err)
	}
	actor, err := store.manager.intakeActor(result.Principal, result.OwnerID)
	if err != nil {
		return intakeAborted(err)
	}
	if event.Action != intake.AuditCommitted || event.OwnerID != result.OwnerID || event.StorageKey != result.StorageKey || event.Size != result.Size || event.SHA256 != result.SHA256 {
		return intakeAborted(ErrInvalidInput)
	}
	if _, err := store.manager.intakeActor(event.Principal, event.OwnerID); err != nil {
		return intakeAborted(err)
	}
	eventActor, _ := event.Principal.(Actor)
	if subtle.ConstantTimeCompare(actor.proof, eventActor.proof) != 1 {
		return intakeAborted(ErrPermissionDenied)
	}
	if _, err := validateStorageKey(result.StorageKey); err != nil {
		return intakeAborted(err)
	}
	checksum, err := hex.DecodeString(result.SHA256)
	if err != nil || len(checksum) != 32 || strings.ToLower(result.SHA256) != result.SHA256 || result.Size < 0 || result.MIME == "" || result.OriginalFilename == "" || (result.Durability != intake.DurabilityFileAndDirectorySynced && result.Durability != intake.DurabilityFileSyncedDirectoryUnsupported) {
		return intakeAborted(ErrInvalidInput)
	}
	now := store.manager.now()
	store.manager.mutationMu.Lock()
	defer store.manager.mutationMu.Unlock()
	store.manager.usageMu.Lock()
	defer store.manager.usageMu.Unlock()
	tx, err := store.manager.db.BeginTx(ctx, nil)
	if err != nil {
		return intakeAborted(ErrInternal)
	}
	defer rollback(tx)
	requirements := actorRequirements{}
	if actor.kind == actorToken {
		requirements.scopes = []Scope{ScopeUpload}
	}
	var intakeID, ownerID, expected, received int64
	var filename, mime, status string
	var storedChecksum []byte
	query := `SELECT id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, result.StorageKey).Scan(&intakeID, &ownerID, &filename, &mime, &expected, &received, &storedChecksum, &status); err == sql.ErrNoRows {
		return intakeAborted(ErrNotFound)
	} else if err != nil {
		return intakeAborted(ErrInternal)
	}
	if ownerID != actor.userID || filename != result.OriginalFilename || mime != result.MIME || expected != result.Size {
		return intakeAborted(ErrPermissionDenied)
	}
	if status == "staged" {
		var auditCount, releasedQuotaCount int64
		auditErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.committed' AND result = 'success'`, result.StorageKey).Scan(&auditCount)
		quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
		presenceErr := store.manager.verifyAuditPresence(ctx, tx)
		if received == result.Size && subtle.ConstantTimeCompare(storedChecksum, checksum) == 1 && auditErr == nil && auditCount == 1 && quotaErr == nil && releasedQuotaCount == 1 && presenceErr == nil {
			return nil
		}
		return intakeAborted(ErrInternal)
	}
	if status != "reserved" {
		return intakeAborted(ErrNoChange)
	}
	validated, err := store.manager.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return finishActorValidation(tx, err, intakeAborted(ErrUnauthenticated))
	}
	update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET received_size = ?, content_sha256 = ?, status = 'staged', expires_at = NULL, updated_at = ? WHERE id = ? AND status = 'reserved'`, result.Size, checksum, now.UnixMicro(), intakeID)
	if err != nil {
		return intakeAborted(ErrInternal)
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return intakeAborted(ErrInternal)
	}
	quota, err := tx.ExecContext(ctx, `UPDATE m1_quota_reservations SET released_at = ? WHERE intake_id = ? AND released_at IS NULL`, now.UnixMicro(), intakeID)
	if err != nil {
		return intakeAborted(ErrInternal)
	}
	if changed, err := quota.RowsAffected(); err != nil || changed != 1 {
		return intakeAborted(ErrInternal)
	}
	metadata := AuditMetadata{RequestID: actor.requestID, Source: actor.source}
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "upload", TargetID: result.StorageKey, Action: "upload.committed", Result: "success", Reason: "upload_committed", After: map[string]interface{}{"owner_id": validated.UserID, "size": result.Size, "sha256": result.SHA256, "durability": string(result.Durability)}}}); err != nil {
		return intakeAborted(err)
	}
	if err := tx.Commit(); err != nil {
		return ErrInternal
	}
	return nil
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
	var intakeID, ownerID int64
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT id, user_id, status FROM m1_upload_intakes WHERE storage_key = ?`, failure.StorageKey).Scan(&intakeID, &ownerID, &status); err == sql.ErrNoRows {
		return nil
	} else if err != nil {
		return ErrInternal
	}
	if ownerID != actor.userID {
		return ErrPermissionDenied
	}
	if status == "staged" {
		return ErrNoChange
	}
	if status == "failed" {
		var releasedQuotaCount, auditCount int64
		quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
		auditErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.failed' AND result = 'failure'`, failure.StorageKey).Scan(&auditCount)
		if quotaErr == nil && auditErr == nil && releasedQuotaCount == 1 && auditCount == 1 {
			return nil
		}
		return ErrInternal
	}
	if status != "reserved" {
		return ErrNoChange
	}
	if _, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET status = 'failed', expires_at = NULL, updated_at = ? WHERE id = ? AND status = 'reserved'`, now.UnixMicro(), intakeID); err != nil {
		return ErrInternal
	}
	quota, err := tx.ExecContext(ctx, `UPDATE m1_quota_reservations SET released_at = ? WHERE intake_id = ? AND released_at IS NULL`, now.UnixMicro(), intakeID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := quota.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	metadata := AuditMetadata{RequestID: actor.requestID, Source: actor.source}
	if err := store.manager.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &ownerID, AuthMethod: AuthMethod(actor.AuthMethod()), Metadata: metadata, Event: auditEvent{TargetType: "upload", TargetID: failure.StorageKey, Action: "upload.failed", Result: "failure", Reason: event.Reason, After: map[string]interface{}{"owner_id": ownerID, "storage_key": failure.StorageKey}}}); err != nil {
		return err
	}
	return commit(tx)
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
	return tx.QueryRowContext(ctx, `SELECT 1 FROM m1_upload_intakes WHERE storage_key = ? OR artifact_id = ?`, key, artifactID).Scan(&marker) == nil
}

func intakeAborted(kind error) error {
	return fmt.Errorf("%w: %v", intake.ErrCommitAborted, kind)
}

var _ intake.Store = (*intakeStore)(nil)
var _ intake.Audit = (*intakeAudit)(nil)
