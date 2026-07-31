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
	if err != nil || len(checksum) != 32 || strings.ToLower(result.SHA256) != result.SHA256 || ownerErr != nil || ownerIDValue <= 0 || strconv.FormatInt(ownerIDValue, 10) != result.OwnerID || keyErr != nil || result.OriginalFilename == "" || result.MIME == "" || result.Size < 0 || !validArtifactIdentity(result.ArtifactIdentity) || result.Durability != intake.DurabilityFileAndDirectorySynced && result.Durability != intake.DurabilityFileSyncedDirectoryUnsupported {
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
	var artifactExpected int64
	var storedChecksum []byte
	var storedIdentity sql.NullString
	query := `SELECT id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, result.StorageKey).Scan(&intakeID, &ownerID, &filename, &mime, &expected, &received, &storedChecksum, &status, &artifactExpected, &storedIdentity); err != nil {
		return ErrInternal
	}
	if filename != result.OriginalFilename || mime != result.MIME || expected != result.Size {
		return ErrPermissionDenied
	}
	if ownerID.Valid && ownerID.Int64 != ownerIDValue {
		return ErrPermissionDenied
	}
	if status != "staged" || artifactExpected != 1 || !storedIdentity.Valid || storedIdentity.String != result.ArtifactIdentity {
		return ErrNoChange
	}
	var releasedQuotaCount int64
	auditErr := store.confirmCommitAuditTx(ctx, tx, result)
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

func (store *intakeStore) confirmCommitAuditTx(ctx context.Context, tx *sql.Tx, result intake.Result) error {
	ownerID, err := strconv.ParseInt(result.OwnerID, 10, 64)
	if err != nil || ownerID <= 0 {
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
	var actor sql.NullInt64
	var after sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT actor_user_id, after_json FROM m1_audit_events WHERE `+predicate, result.StorageKey).Scan(&actor, &after); err != nil || !actor.Valid || actor.Int64 != ownerID || !after.Valid || after.String != string(expectedAfter) {
		return ErrAuditIntegrity
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE `+predicate, result.StorageKey)
	if _, _, _, err := store.manager.verifyAuditEventRow(row); err != nil {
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
	if err != nil || len(checksum) != 32 || strings.ToLower(result.SHA256) != result.SHA256 || result.Size < 0 || result.MIME == "" || result.OriginalFilename == "" || !validArtifactIdentity(result.ArtifactIdentity) || (result.Durability != intake.DurabilityFileAndDirectorySynced && result.Durability != intake.DurabilityFileSyncedDirectoryUnsupported) {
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
	var artifactExpected int64
	var storedIdentity sql.NullString
	query := `SELECT id, user_id, original_filename, content_type, expected_size, received_size, content_sha256, status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END, artifact_identity FROM m1_upload_intakes WHERE storage_key = ?`
	if store.manager.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, result.StorageKey).Scan(&intakeID, &ownerID, &filename, &mime, &expected, &received, &storedChecksum, &status, &artifactExpected, &storedIdentity); err == sql.ErrNoRows {
		return intakeAborted(ErrNotFound)
	} else if err != nil {
		return intakeAborted(ErrInternal)
	}
	if ownerID != actor.userID || filename != result.OriginalFilename || mime != result.MIME || expected != result.Size {
		return intakeAborted(ErrPermissionDenied)
	}
	if status == "staged" {
		var releasedQuotaCount int64
		auditErr := store.confirmCommitAuditTx(ctx, tx, result)
		quotaErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_quota_reservations WHERE intake_id = ? AND released_at IS NOT NULL`, intakeID).Scan(&releasedQuotaCount)
		presenceErr := store.manager.verifyAuditPresence(ctx, tx)
		if artifactExpected == 1 && storedIdentity.Valid && storedIdentity.String == result.ArtifactIdentity && received == result.Size && subtle.ConstantTimeCompare(storedChecksum, checksum) == 1 && auditErr == nil && quotaErr == nil && releasedQuotaCount == 1 && presenceErr == nil {
			return nil
		}
		if errors.Is(auditErr, ErrAuditIntegrity) || errors.Is(presenceErr, ErrAuditIntegrity) {
			return ErrAuditIntegrity
		}
		return ErrInternal
	}
	if status != "reserved" {
		return intakeAborted(ErrNoChange)
	}
	if artifactExpected != 1 || !storedIdentity.Valid || storedIdentity.String != result.ArtifactIdentity {
		return intakeAborted(ErrNoChange)
	}
	validated, err := store.manager.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return finishActorValidation(tx, err, intakeAborted(ErrUnauthenticated))
	}
	update, err := tx.ExecContext(ctx, `UPDATE m1_upload_intakes SET received_size = ?, content_sha256 = ?, status = 'staged', expires_at = NULL, updated_at = ? WHERE id = ? AND status = 'reserved' AND artifact_expected = '1'`, result.Size, checksum, now.UnixMicro(), intakeID)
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
	if ownerID != actor.userID {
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
var _ intake.Audit = (*intakeAudit)(nil)
