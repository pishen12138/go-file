package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const purgeWorkerRequestID = "purge-worker"

// PurgeClaim is a fenced, short-lived description of one Blob eligible for
// physical verification. Claiming and beginning a purge do not touch storage.
type PurgeClaim struct {
	JobID            int64
	ResourceID       int64
	BlobID           int64
	ClaimID          string
	ClaimExpiresAt   time.Time
	StorageKey       string
	ArtifactID       string
	ArtifactIdentity string
	Size             int64
	SHA256           []byte
}

type purgeJob struct {
	PurgeClaim
	state          string
	claimExpiresAt sql.NullInt64
}

type purgeEntry struct {
	resourceID, ownerID, recycledAt, purgeAfter int64
	state, m2State, m4State                     string
	deletedAt, m4RecycledAt                     sql.NullInt64
}

type purgeJobTarget struct {
	blobID, sourceID, ownerID, targetID, chargedCount int64
	targetType                                        string
	storageKey, artifactID, artifactIdentity, state   string
	size                                              int64
	sha256                                            []byte
}

func (m *Manager) expectedPurgeJobTargetsTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64) ([]purgeJobTarget, error) {
	var original purgeJobTarget
	original.targetType, original.targetID, original.chargedCount = "resource", resourceID, 1
	if err := tx.QueryRowContext(ctx, `SELECT r.blob_id, b.source_intake_id, b.owner_user_id, b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256, b.state
		FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id WHERE r.id = ? AND r.owner_user_id = ? AND b.owner_user_id = r.owner_user_id`, resourceID, ownerID).
		Scan(&original.blobID, &original.sourceID, &original.ownerID, &original.storageKey, &original.artifactID, &original.artifactIdentity, &original.size, &original.sha256, &original.state); err != nil {
		return nil, ErrAuditIntegrity
	}
	targets := []purgeJobTarget{original}
	active, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	if active {
		rows, err := tx.QueryContext(ctx, `SELECT d.id, d.blob_id, b.source_intake_id, b.owner_user_id, b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256, b.state
			FROM resource_derivatives d JOIN m4_blobs b ON b.id = d.blob_id WHERE d.resource_id = ? AND b.owner_user_id = ? ORDER BY d.id`, resourceID, ownerID)
		if err != nil {
			return nil, ErrInternal
		}
		defer rows.Close()
		for rows.Next() {
			target := purgeJobTarget{targetType: "derivative", chargedCount: 0}
			if err := rows.Scan(&target.targetID, &target.blobID, &target.sourceID, &target.ownerID, &target.storageKey, &target.artifactID, &target.artifactIdentity, &target.size, &target.sha256, &target.state); err != nil {
				return nil, ErrInternal
			}
			targets = append(targets, target)
		}
		if err := rows.Err(); err != nil {
			return nil, ErrInternal
		}
	}
	seen := make(map[int64]struct{}, len(targets))
	for _, target := range targets {
		if target.blobID <= 0 || target.sourceID != target.blobID || target.ownerID != ownerID || target.targetID <= 0 || target.size < 0 || len(target.sha256) != sha256.Size || target.state != "accounted" && target.state != "purged" {
			return nil, ErrAuditIntegrity
		}
		if _, ok := seen[target.blobID]; ok {
			return nil, ErrAuditIntegrity
		}
		seen[target.blobID] = struct{}{}
	}
	return targets, nil
}

func (m *Manager) purgeJobTargetTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID, blobID int64) (purgeJobTarget, error) {
	targets, err := m.expectedPurgeJobTargetsTx(ctx, tx, resourceID, ownerID)
	if err != nil {
		return purgeJobTarget{}, err
	}
	for _, target := range targets {
		if target.blobID == blobID {
			return target, nil
		}
	}
	return purgeJobTarget{}, ErrAuditIntegrity
}

func (m *Manager) verifyPurgeJobInventoryTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64, jobs []purgeJob) error {
	targets, err := m.expectedPurgeJobTargetsTx(ctx, tx, resourceID, ownerID)
	if err != nil || len(targets) != len(jobs) {
		return ErrAuditIntegrity
	}
	byBlob := make(map[int64]purgeJobTarget, len(targets))
	for _, target := range targets {
		byBlob[target.blobID] = target
	}
	for _, job := range jobs {
		target, ok := byBlob[job.BlobID]
		if !ok || job.ResourceID != resourceID || (job.state == "purged") != (target.state == "purged") {
			return ErrAuditIntegrity
		}
		delete(byBlob, job.BlobID)
	}
	if len(byBlob) != 0 {
		return ErrAuditIntegrity
	}
	return nil
}

// RequestPermanentDelete makes an owned recycled Resource immediately eligible
// for the asynchronous purge worker. It never touches storage or releases quota.
func (m *Manager) RequestPermanentDelete(ctx context.Context, actor Actor, resourceID int64, metadata AuditMetadata) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if resourceID <= 0 {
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
	if active, err := recyclePurgeSchemaActiveTx(ctx, tx); err != nil {
		return err
	} else if !active {
		return ErrServiceUnavailable
	}
	if m.dialect == "mysql" {
		var lockedID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM m2_resources WHERE id = ? FOR UPDATE`, resourceID).Scan(&lockedID); err == sql.ErrNoRows {
			return ErrNotFound
		} else if err != nil || lockedID != resourceID {
			return ErrInternal
		}
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return err
	}
	legacy, err := m.readResourceProjectionTx(ctx, tx, resourceID)
	if err != nil {
		return err
	}
	if legacy.OwnerID != validated.UserID {
		return ErrNotFound
	}
	resource, err := m.readResourceV2ProjectionTx(ctx, tx, resourceID, validated.UserID, true)
	if err != nil {
		return err
	}
	if legacy.Status != ResourceStatusDeleted || !legacy.DeletedAt.Valid || resource.State != "recycled" || !resource.RecycledAt.Valid || resource.RecycledAt.Int64 != legacy.DeletedAt.Int64 {
		return ErrConflict
	}
	var entryState string
	var recycledAt, purgeAfter int64
	if err := tx.QueryRowContext(ctx, `SELECT recycled_at, purge_after, state FROM recycle_entries WHERE resource_id = ? AND owner_user_id = ?`, resourceID, validated.UserID).
		Scan(&recycledAt, &purgeAfter, &entryState); err != nil {
		return ErrAuditIntegrity
	}
	if recycledAt != resource.RecycledAt.Int64 || purgeAfter != recycledAt+recycleRetention.Microseconds() || entryState != "recycled" {
		return ErrConflict
	}
	jobs, err := m.recyclePurgeJobsTx(ctx, tx, resourceID)
	if err != nil {
		return err
	}
	if err := m.verifyPurgeJobInventoryTx(ctx, tx, resourceID, validated.UserID, jobs); err != nil {
		return err
	}
	for _, job := range jobs {
		if job.state != "pending" || job.claimExpiresAt.Valid || job.ClaimID != "" {
			return ErrConflict
		}
		if err := m.verifyPurgeJobBlobIdentityTx(ctx, tx, job); err != nil {
			return err
		}
	}
	result, err := tx.ExecContext(ctx, `UPDATE recycle_entries SET state = 'purge_pending' WHERE resource_id = ? AND owner_user_id = ? AND state = 'recycled'`, resourceID, validated.UserID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "resource", TargetID: strconv.FormatInt(resourceID, 10), Action: "resource.purge_request", Result: "success", Reason: "permanent_delete_requested",
		Before: map[string]interface{}{"state": "recycled"}, After: map[string]interface{}{"state": "purge_pending"},
	}}); err != nil {
		return err
	}
	eventID, err := purgeAuditHeadTx(ctx, tx)
	if err != nil {
		return err
	}
	if err := m.verifyRecyclePurgeRowsTx(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err == nil {
		return nil
	}
	verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	switch m.confirmPermanentDeleteRequest(verificationCtx, resourceID, validated.UserID, eventID, metadata) {
	case purgeCommitApplied:
		return nil
	case purgeCommitRolledBack:
		return ErrInternal
	default:
		return ErrPurgeRequestUnknown
	}
}

// NextPurgeReconciliation returns the oldest authenticated purge whose
// physical outcome must be established before ordinary startup recovery.
func (m *Manager) NextPurgeReconciliation(ctx context.Context) (PurgeClaim, error) {
	if err := validateContext(ctx); err != nil {
		return PurgeClaim{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return PurgeClaim{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return PurgeClaim{}, err
	}
	if active, err := recyclePurgeSchemaActiveTx(ctx, tx); err != nil {
		return PurgeClaim{}, err
	} else if !active {
		return PurgeClaim{}, ErrNotFound
	}

	var claim PurgeClaim
	var jobState, entryState, m2State, m4State, blobState string
	var claimID sql.NullString
	var claimExpiry, ownerID, recycledAt, purgeAfter, deletedAt, m4RecycledAt, m4BlobID, blobOwnerID, blobSourceID, blobSize int64
	var blobStorageKey, blobArtifactID, blobArtifactIdentity string
	var blobSHA []byte
	query := `SELECT j.id, j.resource_id, j.blob_id, j.state, j.claim_id, j.claim_expires_at,
		j.expected_storage_key, j.expected_artifact_id, j.expected_artifact_identity, j.expected_size, j.expected_sha256,
		e.owner_user_id, e.recycled_at, e.purge_after, e.state, m2.status, m2.deleted_at, m4.state, m4.recycled_at, m4.blob_id,
		b.owner_user_id, b.source_intake_id, b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256, b.state
		FROM purge_jobs j
		JOIN recycle_entries e ON e.resource_id = j.resource_id
		JOIN m2_resources m2 ON m2.id = j.resource_id AND m2.owner_id = e.owner_user_id
		JOIN m4_resources m4 ON m4.id = j.resource_id AND m4.owner_user_id = e.owner_user_id
		JOIN m4_blobs b ON b.id = j.blob_id
		WHERE (j.state = 'purge_intent' OR j.state = 'reconcile_required' AND EXISTS (
			SELECT 1 FROM m1_audit_events a WHERE a.target_type = 'purge_job' AND a.target_id = CAST(j.id AS CHAR)
			AND a.event_id = (SELECT MAX(latest.event_id) FROM m1_audit_events latest WHERE latest.target_type = 'purge_job' AND latest.target_id = CAST(j.id AS CHAR))
			AND a.action = 'purge_job.reconcile' AND a.reason = 'purge_outcome_unknown'))
		ORDER BY j.id LIMIT 1`
	if m.dialect == "sqlite" {
		query = strings.ReplaceAll(query, "CAST(j.id AS CHAR)", "CAST(j.id AS TEXT)")
	}
	err = tx.QueryRowContext(ctx, query).Scan(
		&claim.JobID, &claim.ResourceID, &claim.BlobID, &jobState, &claimID, &claimExpiry,
		&claim.StorageKey, &claim.ArtifactID, &claim.ArtifactIdentity, &claim.Size, &claim.SHA256,
		&ownerID, &recycledAt, &purgeAfter, &entryState, &m2State, &deletedAt, &m4State, &m4RecycledAt, &m4BlobID,
		&blobOwnerID, &blobSourceID, &blobStorageKey, &blobArtifactID, &blobArtifactIdentity, &blobSize, &blobSHA, &blobState)
	if err == sql.ErrNoRows {
		return PurgeClaim{}, ErrNotFound
	}
	if err != nil {
		return PurgeClaim{}, ErrInternal
	}
	claim.ClaimID = claimID.String
	claim.ClaimExpiresAt = time.UnixMicro(claimExpiry).UTC()
	if !claimID.Valid || !validPurgeClaim(claim) || ownerID <= 0 || entryState != "purge_pending" ||
		m2State != ResourceStatusDeleted || deletedAt != recycledAt || m4State != "recycled" || m4RecycledAt != recycledAt || m4BlobID <= 0 ||
		purgeAfter != recycledAt+recycleRetention.Microseconds() || blobOwnerID != ownerID || blobSourceID != claim.BlobID || blobState != "accounted" ||
		blobStorageKey != claim.StorageKey || blobArtifactID != claim.ArtifactID || blobArtifactIdentity != claim.ArtifactIdentity || blobSize != claim.Size || subtle.ConstantTimeCompare(blobSHA, claim.SHA256) != 1 {
		return PurgeClaim{}, ErrAuditIntegrity
	}
	jobs, err := m.recyclePurgeJobsTx(ctx, tx, claim.ResourceID)
	if err != nil || m.verifyPurgeJobInventoryTx(ctx, tx, claim.ResourceID, ownerID, jobs) != nil {
		return PurgeClaim{}, ErrAuditIntegrity
	}
	claim.SHA256 = append([]byte(nil), claim.SHA256...)
	return claim, nil
}

// ClaimPurgeJob claims the oldest due pending job, or takes over an expired
// claim. ErrNotFound means no job is currently eligible.
func (m *Manager) ClaimPurgeJob(ctx context.Context, leaseDuration time.Duration) (PurgeClaim, error) {
	if err := validateContext(ctx); err != nil {
		return PurgeClaim{}, err
	}
	if leaseDuration <= 0 || leaseDuration > time.Hour {
		return PurgeClaim{}, fmt.Errorf("%w: invalid purge lease duration", ErrInvalidInput)
	}
	raw, err := m.randomBytes(shareV2TokenSize)
	if err != nil {
		return PurgeClaim{}, err
	}
	claimID := encodeOpaqueID(raw)
	if !validOpaqueID(claimID) {
		return PurgeClaim{}, ErrRandom
	}

	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	expiresAt, ok := addRuntimeDuration(now, leaseDuration)
	if !ok {
		return PurgeClaim{}, ErrInvalidInput
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return PurgeClaim{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return PurgeClaim{}, err
	}
	if active, err := recyclePurgeSchemaActiveTx(ctx, tx); err != nil {
		return PurgeClaim{}, err
	} else if !active {
		return PurgeClaim{}, ErrServiceUnavailable
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return PurgeClaim{}, err
	}

	job, err := m.nextPurgeJobTx(ctx, tx, now.UnixMicro())
	if err != nil {
		return PurgeClaim{}, err
	}
	previousBinding := interface{}(nil)
	previousExpiry := interface{}(nil)
	previousClaimID := job.ClaimID
	if job.state == "claimed" {
		previousBinding = m.purgeClaimBinding(job)
		previousExpiry = job.claimExpiresAt.Int64
	}
	job.ClaimID = claimID
	job.ClaimExpiresAt = expiresAt
	job.claimExpiresAt = sql.NullInt64{Int64: expiresAt.UnixMicro(), Valid: true}

	var result sql.Result
	if job.state == "pending" {
		result, err = tx.ExecContext(ctx, `UPDATE purge_jobs SET state = 'claimed', claim_id = ?, claim_expires_at = ?, updated_at = ? WHERE id = ? AND state = 'pending' AND claim_id IS NULL AND claim_expires_at IS NULL`, claimID, expiresAt.UnixMicro(), now.UnixMicro(), job.JobID)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE purge_jobs SET claim_id = ?, claim_expires_at = ?, updated_at = ? WHERE id = ? AND state = 'claimed' AND claim_id = ? AND claim_expires_at = ? AND claim_expires_at <= ?`, claimID, expiresAt.UnixMicro(), now.UnixMicro(), job.JobID, previousClaimID, previousExpiry, now.UnixMicro())
	}
	if err != nil {
		return PurgeClaim{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return PurgeClaim{}, ErrConflict
	}
	if job.state == "pending" {
		result, err = tx.ExecContext(ctx, `UPDATE recycle_entries SET state = 'purge_pending' WHERE resource_id = ? AND state = 'recycled'`, job.ResourceID)
		if err != nil {
			return PurgeClaim{}, ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil {
			return PurgeClaim{}, ErrInternal
		} else if changed == 0 {
			var state string
			if err := tx.QueryRowContext(ctx, `SELECT state FROM recycle_entries WHERE resource_id = ?`, job.ResourceID).Scan(&state); err != nil || state != "purge_pending" {
				return PurgeClaim{}, ErrConflict
			}
		} else if changed != 1 {
			return PurgeClaim{}, ErrAuditIntegrity
		}
	}
	if err := m.appendPurgeAuditTx(ctx, tx, now, job, "purge_job.claim", "purge_job_claimed", "claimed", previousBinding, previousExpiry); err != nil {
		return PurgeClaim{}, err
	}
	eventID, err := purgeAuditHeadTx(ctx, tx)
	if err != nil {
		return PurgeClaim{}, err
	}
	job.state = "claimed"
	if err := tx.Commit(); err != nil {
		verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		switch m.confirmPurgeCommitOutcome(verificationCtx, job, "claimed", "purge_job.claim", eventID) {
		case purgeCommitApplied:
		case purgeCommitRolledBack:
			return PurgeClaim{}, ErrInternal
		default:
			return PurgeClaim{}, ErrPurgeClaimUnknown
		}
	}
	job.SHA256 = append([]byte(nil), job.SHA256...)
	return job.PurgeClaim, nil
}

func (m *Manager) nextPurgeJobTx(ctx context.Context, tx *sql.Tx, now int64) (purgeJob, error) {
	row := tx.QueryRowContext(ctx, `SELECT j.id, j.resource_id, j.blob_id, j.state, j.claim_id, j.claim_expires_at,
		j.expected_storage_key, j.expected_artifact_id, j.expected_artifact_identity, j.expected_size, j.expected_sha256
		FROM purge_jobs j
		JOIN recycle_entries e ON e.resource_id = j.resource_id
		JOIN m2_resources m2 ON m2.id = j.resource_id
		JOIN m4_resources m4 ON m4.id = j.resource_id AND m4.owner_user_id = e.owner_user_id
		WHERE e.purge_after = e.recycled_at + ?
		AND m2.status = 'deleted' AND m2.deleted_at = e.recycled_at
		AND m4.state = 'recycled' AND m4.recycled_at = e.recycled_at
		AND ((j.state = 'pending' AND j.claim_id IS NULL AND j.claim_expires_at IS NULL AND (e.state = 'recycled' AND e.purge_after <= ? OR e.state = 'purge_pending'))
			OR (e.state = 'purge_pending' AND j.state = 'claimed' AND j.claim_id IS NOT NULL AND j.claim_expires_at <= ?))
		ORDER BY j.id LIMIT 1`, recycleRetention.Microseconds(), now, now)
	var job purgeJob
	var claimID sql.NullString
	if err := row.Scan(&job.JobID, &job.ResourceID, &job.BlobID, &job.state, &claimID, &job.claimExpiresAt,
		&job.StorageKey, &job.ArtifactID, &job.ArtifactIdentity, &job.Size, &job.SHA256); err == sql.ErrNoRows {
		return purgeJob{}, ErrNotFound
	} else if err != nil {
		return purgeJob{}, ErrInternal
	}
	job.ClaimID = claimID.String
	if job.JobID <= 0 || job.ResourceID <= 0 || job.BlobID <= 0 || job.Size < 0 || len(job.SHA256) != sha256.Size ||
		(job.state == "pending" && (claimID.Valid || job.claimExpiresAt.Valid)) ||
		(job.state == "claimed" && (!claimID.Valid || !validOpaqueID(claimID.String) || !job.claimExpiresAt.Valid || job.claimExpiresAt.Int64 > now)) {
		return purgeJob{}, ErrAuditIntegrity
	}
	if _, err := validateStorageKey(job.StorageKey); err != nil {
		return purgeJob{}, ErrAuditIntegrity
	}
	if _, err := validateStorageKey(job.ArtifactID); err != nil || job.StorageKey == job.ArtifactID || !validArtifactIdentity(job.ArtifactIdentity) {
		return purgeJob{}, ErrAuditIntegrity
	}
	if err := m.verifyPurgeJobBlobIdentityTx(ctx, tx, job); err != nil {
		return purgeJob{}, err
	}
	var ownerID int64
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id FROM recycle_entries WHERE resource_id = ?`, job.ResourceID).Scan(&ownerID); err != nil {
		return purgeJob{}, ErrAuditIntegrity
	}
	jobs, err := m.recyclePurgeJobsTx(ctx, tx, job.ResourceID)
	if err != nil || m.verifyPurgeJobInventoryTx(ctx, tx, job.ResourceID, ownerID, jobs) != nil {
		return purgeJob{}, ErrAuditIntegrity
	}
	if job.state == "pending" {
		var entryState string
		if err := tx.QueryRowContext(ctx, `SELECT state FROM recycle_entries WHERE resource_id = ?`, job.ResourceID).Scan(&entryState); err != nil {
			return purgeJob{}, ErrInternal
		}
		advanced := false
		for _, sibling := range jobs {
			advanced = advanced || sibling.state != "pending"
		}
		if entryState == "purge_pending" && !advanced {
			if _, _, _, err := m.permanentDeleteRequestAuditTx(ctx, tx, job.ResourceID); err != nil {
				return purgeJob{}, err
			}
		}
	}
	return job, nil
}

func (m *Manager) verifyPurgeJobBlobIdentityTx(ctx context.Context, tx *sql.Tx, job purgeJob) error {
	var ownerID, sourceID, size int64
	var storageKey, artifactID, identity, state string
	var checksum []byte
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, state FROM m4_blobs WHERE id = ?`, job.BlobID).
		Scan(&ownerID, &sourceID, &storageKey, &artifactID, &identity, &size, &checksum, &state); err != nil {
		return ErrAuditIntegrity
	}
	if ownerID <= 0 || sourceID != job.BlobID || storageKey != job.StorageKey || artifactID != job.ArtifactID || identity != job.ArtifactIdentity || size != job.Size || subtle.ConstantTimeCompare(checksum, job.SHA256) != 1 || state != "accounted" && state != "purged" {
		return ErrAuditIntegrity
	}
	return nil
}

// BeginPurge durably records purge_intent after revalidating the current
// fenced claim and exact authoritative Blob identity. Only a nil result allows
// a storage worker to proceed with physical verification and deletion.
func (m *Manager) BeginPurge(ctx context.Context, claim PurgeClaim) error {
	return m.advancePurgeClaim(ctx, claim, false)
}

// MarkPurgeReconcileRequired records an uncertain physical outcome. It never
// releases quota or changes Blob state.
func (m *Manager) MarkPurgeReconcileRequired(ctx context.Context, claim PurgeClaim) error {
	return m.advancePurgeClaim(ctx, claim, true)
}

func (m *Manager) advancePurgeClaim(ctx context.Context, claim PurgeClaim, outcomeUnknown bool) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if !validPurgeClaim(claim) {
		return ErrInvalidInput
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
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return err
	}
	job, entryState, identityOK, err := m.purgeClaimStateTx(ctx, tx, claim)
	if err != nil {
		return err
	}
	if outcomeUnknown {
		if job.state != "purge_intent" || entryState != "purge_pending" || !identityOK {
			return ErrConflict
		}
		return m.commitPurgeTransition(ctx, tx, now, job, "purge_intent", "reconcile_required", "purge_job.reconcile", "purge_outcome_unknown")
	}
	if job.state != "claimed" || entryState != "purge_pending" || !job.claimExpiresAt.Valid || job.claimExpiresAt.Int64 <= now.UnixMicro() {
		return ErrConflict
	}
	if !identityOK {
		if err := m.commitPurgeTransition(ctx, tx, now, job, "claimed", "reconcile_required", "purge_job.reconcile", "purge_identity_mismatch"); err != nil {
			return err
		}
		return ErrAuditIntegrity
	}
	return m.commitPurgeTransition(ctx, tx, now, job, "claimed", "purge_intent", "purge_job.intent", "purge_intent_recorded")
}

// CompletePurge records a worker-confirmed durable physical deletion. It does
// not delete storage; callers must only invoke it after that deletion succeeds.
func (m *Manager) CompletePurge(ctx context.Context, claim PurgeClaim) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if !validPurgeClaim(claim) {
		return ErrInvalidInput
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
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return err
	}
	var currentState string
	if err := tx.QueryRowContext(ctx, `SELECT state FROM purge_jobs WHERE id = ? AND resource_id = ? AND blob_id = ? AND claim_id = ? AND claim_expires_at = ?`, claim.JobID, claim.ResourceID, claim.BlobID, claim.ClaimID, claim.ClaimExpiresAt.UnixMicro()).Scan(&currentState); err == sql.ErrNoRows {
		return ErrConflict
	} else if err != nil {
		return ErrInternal
	}
	if currentState == "purged" {
		if _, err := m.verifyTerminalPurgeTx(ctx, tx, claim, 0); err == nil {
			return nil
		}
		return ErrAuditIntegrity
	}
	job, entryState, identityOK, err := m.purgeClaimStateTx(ctx, tx, claim)
	if err != nil {
		return err
	}
	beforeState := job.state
	eligible := beforeState == "purge_intent"
	if beforeState == "reconcile_required" {
		var action, reason string
		if err := tx.QueryRowContext(ctx, `SELECT action, reason FROM m1_audit_events WHERE target_type = 'purge_job' AND target_id = ? ORDER BY event_id DESC LIMIT 1`, strconv.FormatInt(job.JobID, 10)).Scan(&action, &reason); err != nil {
			return ErrAuditIntegrity
		}
		eligible = action == "purge_job.reconcile" && reason == "purge_outcome_unknown"
	}
	if !eligible || entryState != "purge_pending" {
		return ErrConflict
	}
	if !identityOK {
		return ErrAuditIntegrity
	}
	var ownerID, chargeID, bytes, count, committedBytes, committedCount, accountVersion int64
	var chargeState string
	var released sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id FROM recycle_entries WHERE resource_id = ?`, claim.ResourceID).Scan(&ownerID); err != nil {
		return ErrAuditIntegrity
	}
	target, err := m.purgeJobTargetTx(ctx, tx, claim.ResourceID, ownerID, claim.BlobID)
	if err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `SELECT o.id, o.charged_bytes, o.charged_count, o.state, o.released_at, a.committed_bytes, a.committed_count, a.version
		FROM storage_quota_objects o JOIN storage_quota_accounts a ON a.user_id = o.user_id
		WHERE o.user_id = ? AND o.target_type = ? AND o.target_id = ?`, ownerID, target.targetType, target.targetID).
		Scan(&chargeID, &bytes, &count, &chargeState, &released, &committedBytes, &committedCount, &accountVersion)
	if err != nil {
		return ErrAuditIntegrity
	}
	var charges int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects WHERE target_type = ? AND target_id = ?`, target.targetType, target.targetID).Scan(&charges); err != nil {
		return ErrInternal
	}
	if ownerID <= 0 || charges != 1 || chargeState != "accounted" || released.Valid || bytes != claim.Size || count != target.chargedCount || committedBytes < bytes || committedCount < count || accountVersion <= 0 {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m4_blobs SET state = 'purged' WHERE id = ? AND owner_user_id = ? AND source_intake_id = ? AND state = 'accounted' AND storage_key = ? AND artifact_id = ? AND artifact_identity = ? AND size_bytes = ? AND sha256 = ?`, claim.BlobID, ownerID, claim.BlobID, claim.StorageKey, claim.ArtifactID, claim.ArtifactIdentity, claim.Size, claim.SHA256)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	result, err = tx.ExecContext(ctx, `UPDATE storage_quota_objects SET state = 'released', released_at = ? WHERE id = ? AND user_id = ? AND target_type = ? AND target_id = ? AND charged_bytes = ? AND charged_count = ? AND state = 'accounted' AND released_at IS NULL`, now.UnixMicro(), chargeID, ownerID, target.targetType, target.targetID, bytes, count)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	result, err = tx.ExecContext(ctx, `UPDATE storage_quota_accounts SET committed_bytes = committed_bytes - ?, committed_count = committed_count - ?, version = version + 1, updated_at = ? WHERE user_id = ? AND committed_bytes >= ? AND committed_count >= ?`, bytes, count, now.UnixMicro(), ownerID, bytes, count)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	result, err = tx.ExecContext(ctx, `UPDATE purge_jobs SET state = 'purged', updated_at = ? WHERE id = ? AND resource_id = ? AND blob_id = ? AND state = ? AND claim_id = ? AND claim_expires_at = ?`, now.UnixMicro(), job.JobID, job.ResourceID, job.BlobID, beforeState, job.ClaimID, job.claimExpiresAt.Int64)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	var remaining int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM purge_jobs WHERE resource_id = ? AND state <> 'purged'`, claim.ResourceID).Scan(&remaining); err != nil {
		return ErrInternal
	}
	if remaining == 0 {
		result, err = tx.ExecContext(ctx, `UPDATE recycle_entries SET state = 'purged' WHERE resource_id = ? AND owner_user_id = ? AND state = 'purge_pending'`, claim.ResourceID, ownerID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrConflict
		}
	}
	if err := m.appendPurgeAuditTx(ctx, tx, now, job, "purge_job.complete", "purge_completed", "purged", m.purgeClaimBinding(job), job.claimExpiresAt.Int64); err != nil {
		return err
	}
	eventID, err := purgeAuditHeadTx(ctx, tx)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		switch m.confirmPurgeCompletion(verificationCtx, claim, beforeState, eventID, chargeID, ownerID, committedBytes, committedCount, accountVersion) {
		case purgeCommitApplied:
			return nil
		case purgeCommitRolledBack:
			return ErrInternal
		default:
			return ErrPurgeTransitionUnknown
		}
	}
	return nil
}

// verifyTerminalPurgeTx authenticates one terminal Blob job and its exact
// completion audit, including a still-partial resource purge.
func (m *Manager) verifyTerminalPurgeTx(ctx context.Context, tx *sql.Tx, claim PurgeClaim, eventID int64) (int64, error) {
	var job purgeJob
	var owner, recycledAt, purgeAfter, deletedAt, m4RecycledAt, blobOwner, source, blobSize, chargeOwner, chargeTarget, chargeBytes, chargeCount, releasedAt, chargeCountForTarget, jobUpdated, accountUpdated int64
	var entryState, m2State, m4State, blobState, storage, artifact, identity, chargeType, chargeState string
	var blobSHA []byte
	var claimID sql.NullString
	var chargeExpiry sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id FROM recycle_entries WHERE resource_id = ?`, claim.ResourceID).Scan(&owner); err != nil {
		return 0, ErrAuditIntegrity
	}
	target, err := m.purgeJobTargetTx(ctx, tx, claim.ResourceID, owner, claim.BlobID)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRowContext(ctx, `SELECT j.id, j.resource_id, j.blob_id, j.state, j.claim_id, j.claim_expires_at,
		j.expected_storage_key, j.expected_artifact_id, j.expected_artifact_identity, j.expected_size, j.expected_sha256, j.updated_at,
		e.owner_user_id, e.recycled_at, e.purge_after, e.state, m2.status, m2.deleted_at, m4.state, m4.recycled_at,
		b.owner_user_id, b.source_intake_id, b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256, b.state,
		o.user_id, o.target_type, o.target_id, o.charged_bytes, o.charged_count, o.state, o.released_at
		FROM purge_jobs j JOIN recycle_entries e ON e.resource_id = j.resource_id
		JOIN m2_resources m2 ON m2.id = j.resource_id AND m2.owner_id = e.owner_user_id
		JOIN m4_resources m4 ON m4.id = j.resource_id AND m4.owner_user_id = e.owner_user_id
		JOIN m4_blobs b ON b.id = j.blob_id
		JOIN storage_quota_objects o ON o.target_type = ? AND o.target_id = ?
		WHERE j.id = ? AND j.resource_id = ? AND j.blob_id = ?`, target.targetType, target.targetID, claim.JobID, claim.ResourceID, claim.BlobID).Scan(
		&job.JobID, &job.ResourceID, &job.BlobID, &job.state, &claimID, &job.claimExpiresAt,
		&job.StorageKey, &job.ArtifactID, &job.ArtifactIdentity, &job.Size, &job.SHA256, &jobUpdated,
		&owner, &recycledAt, &purgeAfter, &entryState, &m2State, &deletedAt, &m4State, &m4RecycledAt,
		&blobOwner, &source, &storage, &artifact, &identity, &blobSize, &blobSHA, &blobState,
		&chargeOwner, &chargeType, &chargeTarget, &chargeBytes, &chargeCount, &chargeState, &chargeExpiry)
	if err != nil {
		return 0, ErrAuditIntegrity
	}
	job.ClaimID = claimID.String
	if !chargeExpiry.Valid {
		return 0, ErrAuditIntegrity
	}
	releasedAt = chargeExpiry.Int64
	var remaining int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM purge_jobs WHERE resource_id = ? AND state <> 'purged'`, job.ResourceID).Scan(&remaining); err != nil {
		return 0, ErrAuditIntegrity
	}
	expectedEntryState := "purge_pending"
	if remaining == 0 {
		expectedEntryState = "purged"
	}
	if owner <= 0 || job.state != "purged" || entryState != expectedEntryState ||
		!claimID.Valid || job.ClaimID != claim.ClaimID || !job.claimExpiresAt.Valid || job.claimExpiresAt.Int64 != claim.ClaimExpiresAt.UnixMicro() ||
		job.StorageKey != claim.StorageKey || job.ArtifactID != claim.ArtifactID || job.ArtifactIdentity != claim.ArtifactIdentity || job.Size != claim.Size || subtle.ConstantTimeCompare(job.SHA256, claim.SHA256) != 1 ||
		m2State != ResourceStatusDeleted || deletedAt != recycledAt || m4State != "recycled" || m4RecycledAt != recycledAt || purgeAfter != recycledAt+recycleRetention.Microseconds() ||
		blobOwner != owner || source != job.BlobID || storage != job.StorageKey || artifact != job.ArtifactID || identity != job.ArtifactIdentity || blobSize != job.Size || subtle.ConstantTimeCompare(blobSHA, job.SHA256) != 1 || blobState != "purged" ||
		chargeOwner != owner || chargeType != target.targetType || chargeTarget != target.targetID || chargeBytes != job.Size || chargeCount != target.chargedCount || chargeState != "released" || releasedAt <= 0 {
		return 0, ErrAuditIntegrity
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects WHERE target_type = ? AND target_id = ?`, target.targetType, target.targetID).Scan(&chargeCountForTarget); err != nil || chargeCountForTarget != 1 {
		return 0, ErrAuditIntegrity
	}
	var committedBytes, committedCount, expectedBytes, expectedCount, version int64
	if err := tx.QueryRowContext(ctx, `SELECT a.committed_bytes, a.committed_count, a.version, a.updated_at,
		(SELECT COALESCE(SUM(charged_bytes), 0) FROM storage_quota_objects WHERE user_id = a.user_id AND state = 'accounted'),
		(SELECT COALESCE(SUM(charged_count), 0) FROM storage_quota_objects WHERE user_id = a.user_id AND state = 'accounted')
		FROM storage_quota_accounts a WHERE a.user_id = ?`, owner).Scan(&committedBytes, &committedCount, &version, &accountUpdated, &expectedBytes, &expectedCount); err != nil || version <= 0 || accountUpdated < releasedAt || committedBytes != expectedBytes || committedCount != expectedCount {
		return 0, ErrAuditIntegrity
	}
	entry := purgeEntry{resourceID: job.ResourceID, ownerID: owner, recycledAt: recycledAt, purgeAfter: purgeAfter, state: entryState}
	if err := m.verifyPurgeJobAuditTx(ctx, tx, entry, job); err != nil {
		return 0, err
	}
	var terminalID, occurred int64
	if err := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at FROM m1_audit_events WHERE target_type = 'purge_job' AND target_id = ? AND action = 'purge_job.complete'`, strconv.FormatInt(job.JobID, 10)).Scan(&terminalID, &occurred); err != nil || terminalID <= 0 || eventID != 0 && eventID != terminalID || occurred != releasedAt || jobUpdated != occurred {
		return 0, ErrAuditIntegrity
	}
	return terminalID, nil
}

func (m *Manager) verifyTerminalResourcePurgeTx(ctx context.Context, tx *sql.Tx, resourceID int64) error {
	var ownerID int64
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id FROM recycle_entries WHERE resource_id = ? AND state = 'purged'`, resourceID).Scan(&ownerID); err != nil {
		return ErrAuditIntegrity
	}
	jobs, err := m.recyclePurgeJobsTx(ctx, tx, resourceID)
	if err != nil || m.verifyPurgeJobInventoryTx(ctx, tx, resourceID, ownerID, jobs) != nil {
		return ErrAuditIntegrity
	}
	for _, job := range jobs {
		if job.state != "purged" {
			return ErrAuditIntegrity
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, resource_id, blob_id, claim_id, claim_expires_at, expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256 FROM purge_jobs WHERE resource_id = ? ORDER BY id`, resourceID)
	if err != nil {
		return ErrAuditIntegrity
	}
	claims := make([]PurgeClaim, 0)
	for rows.Next() {
		var claim PurgeClaim
		var expiry int64
		if err := rows.Scan(&claim.JobID, &claim.ResourceID, &claim.BlobID, &claim.ClaimID, &expiry, &claim.StorageKey, &claim.ArtifactID, &claim.ArtifactIdentity, &claim.Size, &claim.SHA256); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		claim.ClaimExpiresAt = time.UnixMicro(expiry).UTC()
		claims = append(claims, claim)
	}
	if err := rows.Err(); err != nil || rows.Close() != nil || len(claims) == 0 {
		return ErrAuditIntegrity
	}
	for _, claim := range claims {
		if !validPurgeClaim(claim) {
			return ErrAuditIntegrity
		}
		if _, err := m.verifyTerminalPurgeTx(ctx, tx, claim, 0); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) confirmPurgeCompletion(ctx context.Context, claim PurgeClaim, beforeState string, eventID, chargeID, ownerID, bytesBefore, countBefore, versionBefore int64) purgeCommitOutcome {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return purgeCommitUnknown
	}
	defer rollback(tx)
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return purgeCommitUnknown
	}
	target, err := m.purgeJobTargetTx(ctx, tx, claim.ResourceID, ownerID, claim.BlobID)
	if err != nil {
		return purgeCommitUnknown
	}
	if _, err := m.verifyTerminalPurgeTx(ctx, tx, claim, eventID); err == nil {
		var applied int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects o JOIN storage_quota_accounts a ON a.user_id = o.user_id
			WHERE o.id = ? AND o.user_id = ? AND o.target_type = ? AND o.target_id = ? AND o.charged_bytes = ? AND o.charged_count = ?
			AND o.state = 'released' AND o.released_at = (SELECT occurred_at FROM m1_audit_events WHERE event_id = ?)
			AND a.committed_bytes = ? AND a.committed_count = ? AND a.version = ? AND a.updated_at = o.released_at`,
			chargeID, ownerID, target.targetType, target.targetID, claim.Size, target.chargedCount, eventID, bytesBefore-claim.Size, countBefore-target.chargedCount, versionBefore+1).Scan(&applied); err == nil && applied == 1 {
			return purgeCommitApplied
		}
	}
	var events int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE event_id = ?`, eventID).Scan(&events); err != nil || events != 0 {
		return purgeCommitUnknown
	}
	job, state, identityOK, err := m.purgeClaimStateTx(ctx, tx, claim)
	if err != nil || job.state != beforeState || state != "purge_pending" || !identityOK {
		return purgeCommitUnknown
	}
	var charges int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects o JOIN storage_quota_accounts a ON a.user_id = o.user_id WHERE o.id = ? AND o.user_id = ? AND o.target_type = ? AND o.target_id = ? AND o.state = 'accounted' AND o.released_at IS NULL AND o.charged_bytes = ? AND o.charged_count = ? AND a.committed_bytes = ? AND a.committed_count = ? AND a.version = ?`, chargeID, ownerID, target.targetType, target.targetID, claim.Size, target.chargedCount, bytesBefore, countBefore, versionBefore).Scan(&charges); err != nil || charges != 1 {
		return purgeCommitUnknown
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects WHERE target_type = ? AND target_id = ?`, target.targetType, target.targetID).Scan(&charges); err != nil || charges != 1 {
		return purgeCommitUnknown
	}
	return purgeCommitRolledBack
}

func (m *Manager) purgeClaimStateTx(ctx context.Context, tx *sql.Tx, claim PurgeClaim) (purgeJob, string, bool, error) {
	var ownerID int64
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id FROM recycle_entries WHERE resource_id = ?`, claim.ResourceID).Scan(&ownerID); err != nil {
		return purgeJob{}, "", false, ErrAuditIntegrity
	}
	if _, err := m.purgeJobTargetTx(ctx, tx, claim.ResourceID, ownerID, claim.BlobID); err != nil {
		return purgeJob{}, "", false, err
	}
	jobs, err := m.recyclePurgeJobsTx(ctx, tx, claim.ResourceID)
	if err != nil || m.verifyPurgeJobInventoryTx(ctx, tx, claim.ResourceID, ownerID, jobs) != nil {
		return purgeJob{}, "", false, ErrAuditIntegrity
	}
	row := tx.QueryRowContext(ctx, `SELECT j.state, j.claim_expires_at, e.state,
		j.expected_storage_key, j.expected_artifact_id, j.expected_artifact_identity, j.expected_size, j.expected_sha256,
		b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256,
		m2.status, m2.deleted_at, m4.state, m4.recycled_at, b.state
		FROM purge_jobs j
		JOIN recycle_entries e ON e.resource_id = j.resource_id
		JOIN m2_resources m2 ON m2.id = j.resource_id AND m2.owner_id = e.owner_user_id
		JOIN m4_resources m4 ON m4.id = j.resource_id AND m4.owner_user_id = e.owner_user_id
		JOIN m4_blobs b ON b.id = j.blob_id AND b.owner_user_id = e.owner_user_id AND b.source_intake_id = j.blob_id
		WHERE j.id = ? AND j.resource_id = ? AND j.blob_id = ? AND j.claim_id = ?
		AND e.purge_after = e.recycled_at + ?`,
		claim.JobID, claim.ResourceID, claim.BlobID, claim.ClaimID, recycleRetention.Microseconds())
	job := purgeJob{PurgeClaim: claim}
	var entryState, expectedStorageKey, expectedArtifactID, expectedArtifactIdentity string
	var blobStorageKey, blobArtifactID, blobArtifactIdentity string
	var m2State, m4State, blobState string
	var expectedSize, blobSize, deletedAt, recycledAt int64
	var expectedSHA, blobSHA []byte
	if err := row.Scan(&job.state, &job.claimExpiresAt, &entryState,
		&expectedStorageKey, &expectedArtifactID, &expectedArtifactIdentity, &expectedSize, &expectedSHA,
		&blobStorageKey, &blobArtifactID, &blobArtifactIdentity, &blobSize, &blobSHA,
		&m2State, &deletedAt, &m4State, &recycledAt, &blobState); err == sql.ErrNoRows {
		return purgeJob{}, "", false, ErrConflict
	} else if err != nil {
		return purgeJob{}, "", false, ErrInternal
	}
	if !job.claimExpiresAt.Valid || job.claimExpiresAt.Int64 != claim.ClaimExpiresAt.UnixMicro() {
		return purgeJob{}, "", false, ErrConflict
	}
	job.StorageKey, job.ArtifactID, job.ArtifactIdentity, job.Size, job.SHA256 = expectedStorageKey, expectedArtifactID, expectedArtifactIdentity, expectedSize, expectedSHA
	claimMatches := claim.StorageKey == expectedStorageKey && claim.ArtifactID == expectedArtifactID && claim.ArtifactIdentity == expectedArtifactIdentity &&
		claim.Size == expectedSize && subtle.ConstantTimeCompare(claim.SHA256, expectedSHA) == 1
	identityOK := claimMatches && m2State == ResourceStatusDeleted && deletedAt == recycledAt && m4State == "recycled" && blobState == "accounted" &&
		expectedStorageKey == blobStorageKey && expectedArtifactID == blobArtifactID && expectedArtifactIdentity == blobArtifactIdentity &&
		expectedSize == blobSize && subtle.ConstantTimeCompare(expectedSHA, blobSHA) == 1
	return job, entryState, identityOK, nil
}

func (m *Manager) commitPurgeTransition(ctx context.Context, tx *sql.Tx, now time.Time, job purgeJob, before, after, action, reason string) error {
	result, err := tx.ExecContext(ctx, `UPDATE purge_jobs SET state = ?, updated_at = ? WHERE id = ? AND resource_id = ? AND blob_id = ? AND state = ? AND claim_id = ? AND claim_expires_at = ?`,
		after, now.UnixMicro(), job.JobID, job.ResourceID, job.BlobID, before, job.ClaimID, job.claimExpiresAt.Int64)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	if err := m.appendPurgeAuditTx(ctx, tx, now, job, action, reason, after, m.purgeClaimBinding(job), job.claimExpiresAt.Int64); err != nil {
		return err
	}
	eventID, err := purgeAuditHeadTx(ctx, tx)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		verificationCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		outcome := m.confirmPurgeCommitOutcome(verificationCtx, job, after, action, eventID)
		switch outcome {
		case purgeCommitRolledBack:
			return ErrInternal
		}
		if after != "purge_intent" && outcome == purgeCommitApplied {
			return nil
		}
		if after == "purge_intent" {
			// Even when the first readback is unavailable, attempt the only safe
			// convergence: a committed intent becomes reconciliation-required;
			// a rolled-back intent remains claimed and cannot authorize deletion.
			_ = m.markPurgeReconcileRequiredLocked(verificationCtx, job.PurgeClaim)
		}
		return ErrPurgeTransitionUnknown
	}
	return nil
}

func (m *Manager) markPurgeReconcileRequiredLocked(ctx context.Context, claim PurgeClaim) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrPurgeTransitionUnknown
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return err
	}
	job, entryState, _, err := m.purgeClaimStateTx(ctx, tx, claim)
	if err != nil || job.state != "purge_intent" || entryState != "purge_pending" {
		return ErrPurgeTransitionUnknown
	}
	return m.commitPurgeTransition(ctx, tx, m.now(), job, "purge_intent", "reconcile_required", "purge_job.reconcile", "purge_outcome_unknown")
}

type purgeCommitOutcome uint8

const (
	purgeCommitUnknown purgeCommitOutcome = iota
	purgeCommitRolledBack
	purgeCommitApplied
)

func purgeAuditHeadTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	var eventID int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&eventID); err != nil || eventID <= 0 {
		return 0, ErrAuditIntegrity
	}
	return eventID, nil
}

func (m *Manager) confirmPurgeCommitOutcome(ctx context.Context, job purgeJob, after, action string, eventID int64) purgeCommitOutcome {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return purgeCommitUnknown
	}
	defer rollback(tx)
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return purgeCommitUnknown
	}
	var state string
	var claimID sql.NullString
	var claimExpires sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT state, claim_id, claim_expires_at FROM purge_jobs WHERE id = ? AND resource_id = ? AND blob_id = ?`, job.JobID, job.ResourceID, job.BlobID).Scan(&state, &claimID, &claimExpires); err != nil {
		return purgeCommitUnknown
	}
	var durableAction string
	eventErr := tx.QueryRowContext(ctx, `SELECT action FROM m1_audit_events WHERE event_id = ?`, eventID).Scan(&durableAction)
	if eventErr == nil && durableAction == action && state == after && claimID.Valid && claimID.String == job.ClaimID && claimExpires.Valid && claimExpires.Int64 == job.claimExpiresAt.Int64 {
		return purgeCommitApplied
	}
	if eventErr == sql.ErrNoRows && !(state == after && claimID.Valid && claimID.String == job.ClaimID && claimExpires.Valid && claimExpires.Int64 == job.claimExpiresAt.Int64) {
		return purgeCommitRolledBack
	}
	return purgeCommitUnknown
}

func (m *Manager) confirmPermanentDeleteRequest(ctx context.Context, resourceID, ownerID, eventID int64, metadata AuditMetadata) purgeCommitOutcome {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return purgeCommitUnknown
	}
	defer rollback(tx)
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return purgeCommitUnknown
	}
	var entryState string
	if err := tx.QueryRowContext(ctx, `SELECT state FROM recycle_entries WHERE resource_id = ? AND owner_user_id = ?`, resourceID, ownerID).Scan(&entryState); err != nil {
		return purgeCommitUnknown
	}
	jobs, err := m.recyclePurgeJobsTx(ctx, tx, resourceID)
	if err != nil || m.verifyPurgeJobInventoryTx(ctx, tx, resourceID, ownerID, jobs) != nil {
		return purgeCommitUnknown
	}
	pending := len(jobs) > 0
	for _, job := range jobs {
		pending = pending && job.state == "pending" && job.ClaimID == "" && !job.claimExpiresAt.Valid
	}
	if entryState == "purge_pending" && pending {
		id, _, record, err := m.permanentDeleteRequestAuditTx(ctx, tx, resourceID)
		if err == nil && id == eventID && record.ActorUserID != nil && *record.ActorUserID == ownerID && record.Metadata == metadata {
			return purgeCommitApplied
		}
	}
	var events int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE event_id = ?`, eventID).Scan(&events); err == nil && events == 0 && entryState == "recycled" && pending {
		return purgeCommitRolledBack
	}
	return purgeCommitUnknown
}

func (m *Manager) permanentDeleteRequestAuditTx(ctx context.Context, tx *sql.Tx, resourceID int64) (int64, int64, auditRecord, error) {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action = 'resource.purge_request' ORDER BY event_id`, strconv.FormatInt(resourceID, 10))
	if err != nil {
		return 0, 0, auditRecord{}, ErrInternal
	}
	defer rows.Close()
	var eventID, occurred int64
	var record auditRecord
	count := 0
	for rows.Next() {
		id, at, _, _, item, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil {
			return 0, 0, auditRecord{}, ErrAuditIntegrity
		}
		count++
		eventID, occurred, record = id, at, item
	}
	if err := rows.Err(); err != nil {
		return 0, 0, auditRecord{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return 0, 0, auditRecord{}, ErrInternal
	}
	if count != 1 || eventID <= 0 || occurred <= 0 || record.ActorUserID == nil {
		return 0, 0, auditRecord{}, ErrAuditIntegrity
	}
	var ownerID, recycledAt int64
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id, recycled_at FROM recycle_entries WHERE resource_id = ?`, resourceID).Scan(&ownerID, &recycledAt); err != nil {
		return 0, 0, auditRecord{}, ErrAuditIntegrity
	}
	if ownerID <= 0 || *record.ActorUserID != ownerID || occurred < recycledAt {
		return 0, 0, auditRecord{}, ErrAuditIntegrity
	}
	return eventID, occurred, record, nil
}

func (m *Manager) appendPurgeAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, job purgeJob, action, reason, afterState string, beforeBinding, beforeExpiry interface{}) error {
	beforeState := job.state
	state := func(value string, binding, expiry interface{}) map[string]interface{} {
		return map[string]interface{}{"resource_id": job.ResourceID, "blob_id": job.BlobID, "state": value, "claim_binding": binding, "claim_expires_at": expiry}
	}
	return m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: purgeWorkerRequestID, Source: SourceSystem}, Event: auditEvent{
		TargetType: "purge_job", TargetID: strconv.FormatInt(job.JobID, 10), Action: action, Result: "success", Reason: reason,
		Before: state(beforeState, beforeBinding, beforeExpiry),
		After:  state(afterState, m.purgeClaimBinding(job), job.claimExpiresAt.Int64),
	}})
}

func (m *Manager) purgeClaimBinding(job purgeJob) string {
	checksum := sha256.Sum256([]byte(job.ClaimID))
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "purge-claim-v1", encodeInt64(job.JobID), encodeInt64(job.ResourceID), encodeInt64(job.BlobID), checksum[:]))
}

func validPurgeClaim(claim PurgeClaim) bool {
	if claim.JobID <= 0 || claim.ResourceID <= 0 || claim.BlobID <= 0 || !validOpaqueID(claim.ClaimID) || claim.ClaimExpiresAt.IsZero() || claim.ClaimExpiresAt.UnixMicro() <= 0 || claim.Size < 0 || len(claim.SHA256) != sha256.Size {
		return false
	}
	if _, err := validateStorageKey(claim.StorageKey); err != nil {
		return false
	}
	if _, err := validateStorageKey(claim.ArtifactID); err != nil {
		return false
	}
	return claim.StorageKey != claim.ArtifactID && validArtifactIdentity(claim.ArtifactIdentity)
}

func (m *Manager) restoreRecycleEntryTx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64) error {
	var state string
	if err := tx.QueryRowContext(ctx, `SELECT state FROM recycle_entries WHERE resource_id = ? AND owner_user_id = ?`, resourceID, ownerID).Scan(&state); err != nil {
		return ErrAuditIntegrity
	}
	if state != "recycled" {
		return ErrConflict
	}
	rows, err := tx.QueryContext(ctx, `SELECT j.blob_id, j.state, j.claim_id, j.claim_expires_at,
		j.expected_storage_key, j.expected_artifact_id, j.expected_artifact_identity, j.expected_size, j.expected_sha256,
		b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256, b.state
		FROM purge_jobs j JOIN m4_blobs b ON b.id = j.blob_id AND b.owner_user_id = ? WHERE j.resource_id = ? ORDER BY j.id`, ownerID, resourceID)
	if err != nil {
		return ErrInternal
	}
	defer rows.Close()
	count, original := 0, false
	for rows.Next() {
		var blobID, expectedSize, blobSize int64
		var jobState, expectedStorage, expectedArtifact, expectedIdentity, blobStorage, blobArtifact, blobIdentity, blobState string
		var claimID sql.NullString
		var claimExpiry sql.NullInt64
		var expectedSHA, blobSHA []byte
		if err := rows.Scan(&blobID, &jobState, &claimID, &claimExpiry, &expectedStorage, &expectedArtifact, &expectedIdentity, &expectedSize, &expectedSHA,
			&blobStorage, &blobArtifact, &blobIdentity, &blobSize, &blobSHA, &blobState); err != nil {
			return ErrInternal
		}
		count++
		original = original || blobID == resourceID
		if jobState != "pending" || claimID.Valid || claimExpiry.Valid {
			return ErrConflict
		}
		if blobState != "accounted" || expectedStorage != blobStorage || expectedArtifact != blobArtifact || expectedIdentity != blobIdentity || expectedSize != blobSize || subtle.ConstantTimeCompare(expectedSHA, blobSHA) != 1 {
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	jobs, err := m.recyclePurgeJobsTx(ctx, tx, resourceID)
	if err != nil {
		return err
	}
	if count == 0 || !original || count != len(jobs) || m.verifyPurgeJobInventoryTx(ctx, tx, resourceID, ownerID, jobs) != nil {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE recycle_entries SET state = 'restored' WHERE resource_id = ? AND owner_user_id = ? AND state = 'recycled'`, resourceID, ownerID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrConflict
	}
	return nil
}

func (m *Manager) verifyRecyclePurgeRowsTx(ctx context.Context, tx *sql.Tx) error {
	active, err := recyclePurgeSchemaActiveTx(ctx, tx)
	if err != nil || !active {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT e.resource_id, e.owner_user_id, e.recycled_at, e.purge_after, e.state,
		m2.status, m2.deleted_at, m4.state, m4.recycled_at
		FROM recycle_entries e
		JOIN m2_resources m2 ON m2.id = e.resource_id AND m2.owner_id = e.owner_user_id
		JOIN m4_resources m4 ON m4.id = e.resource_id AND m4.owner_user_id = e.owner_user_id
		ORDER BY e.resource_id`)
	if err != nil {
		return ErrInternal
	}
	entries := make([]purgeEntry, 0)
	for rows.Next() {
		var item purgeEntry
		if err := rows.Scan(&item.resourceID, &item.ownerID, &item.recycledAt, &item.purgeAfter, &item.state,
			&item.m2State, &item.deletedAt, &item.m4State, &item.m4RecycledAt); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		entries = append(entries, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	var orphanJobs int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM purge_jobs j LEFT JOIN recycle_entries e ON e.resource_id = j.resource_id WHERE e.resource_id IS NULL`).Scan(&orphanJobs); err != nil {
		return ErrInternal
	}
	var missingEntries int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_resources r LEFT JOIN recycle_entries e ON e.resource_id = r.id WHERE r.state = 'recycled' AND e.resource_id IS NULL`).Scan(&missingEntries); err != nil {
		return ErrInternal
	}
	if orphanJobs != 0 || missingEntries != 0 {
		return ErrAuditIntegrity
	}
	for _, item := range entries {
		if item.resourceID <= 0 || item.ownerID <= 0 || item.recycledAt <= 0 || item.purgeAfter != item.recycledAt+recycleRetention.Microseconds() {
			return ErrAuditIntegrity
		}
		deleted := item.m2State == ResourceStatusDeleted && item.deletedAt.Valid && item.deletedAt.Int64 == item.recycledAt &&
			item.m4State == "recycled" && item.m4RecycledAt.Valid && item.m4RecycledAt.Int64 == item.recycledAt
		restored := item.m2State == ResourceStatusActive && !item.deletedAt.Valid && item.m4State == "active" && !item.m4RecycledAt.Valid
		if item.state == "restored" && !restored || item.state != "restored" && !deleted {
			return ErrAuditIntegrity
		}
		jobs, err := m.recyclePurgeJobsTx(ctx, tx, item.resourceID)
		if err != nil {
			return err
		}
		advanced := false
		for _, job := range jobs {
			advanced = advanced || job.state != "pending"
			if err := m.verifyPurgeJobAuditTx(ctx, tx, item, job); err != nil {
				return err
			}
		}
		requested := false
		if item.state == "purge_pending" && !advanced {
			if _, _, _, err := m.permanentDeleteRequestAuditTx(ctx, tx, item.resourceID); err != nil {
				return err
			}
			requested = true
		}
		if len(jobs) == 0 || m.verifyPurgeJobInventoryTx(ctx, tx, item.resourceID, item.ownerID, jobs) != nil || item.state == "recycled" && advanced || item.state == "restored" && advanced || item.state == "purge_pending" && !advanced && !requested {
			return ErrAuditIntegrity
		}
		purged := 0
		for _, job := range jobs {
			if job.state == "purged" {
				purged++
				if _, err := m.verifyTerminalPurgeTx(ctx, tx, job.PurgeClaim, 0); err != nil {
					return err
				}
			}
		}
		if item.state == "purged" && purged != len(jobs) || item.state == "purge_pending" && purged == len(jobs) || item.state == "recycled" && purged != 0 || item.state == "restored" && purged != 0 {
			return ErrAuditIntegrity
		}
		if item.state == "purged" {
			if err := m.verifyTerminalResourcePurgeTx(ctx, tx, item.resourceID); err != nil {
				return err
			}
		}
	}
	return m.verifyReleasedPurgeChargesTx(ctx, tx)
}

func (m *Manager) verifyReleasedResourceChargesTx(ctx context.Context, tx *sql.Tx) error {
	return m.verifyReleasedPurgeChargesTx(ctx, tx)
}

func (m *Manager) verifyReleasedPurgeChargesTx(ctx context.Context, tx *sql.Tx) error {
	type releasedBlob struct{ resourceID, blobID int64 }
	var released []releasedBlob
	var releasedCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects WHERE state = 'released'`).Scan(&releasedCount); err != nil {
		return ErrInternal
	}
	releasedRows, err := tx.QueryContext(ctx, `SELECT o.target_id, r.blob_id FROM storage_quota_objects o JOIN m4_resources r ON r.id = o.target_id WHERE o.state = 'released' AND o.target_type = 'resource' ORDER BY o.id`)
	if err != nil {
		return ErrInternal
	}
	for releasedRows.Next() {
		var item releasedBlob
		if err := releasedRows.Scan(&item.resourceID, &item.blobID); err != nil {
			_ = releasedRows.Close()
			return ErrInternal
		}
		released = append(released, item)
	}
	if err := releasedRows.Err(); err != nil {
		_ = releasedRows.Close()
		return ErrInternal
	}
	if err := releasedRows.Close(); err != nil {
		return ErrInternal
	}
	active, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if active {
		rows, err := tx.QueryContext(ctx, `SELECT d.resource_id, d.blob_id FROM storage_quota_objects o JOIN resource_derivatives d ON d.id = o.target_id WHERE o.state = 'released' AND o.target_type = 'derivative' ORDER BY o.id`)
		if err != nil {
			return ErrInternal
		}
		for rows.Next() {
			var item releasedBlob
			if err := rows.Scan(&item.resourceID, &item.blobID); err != nil {
				_ = rows.Close()
				return ErrInternal
			}
			released = append(released, item)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		if err := rows.Close(); err != nil {
			return ErrInternal
		}
	}
	if int64(len(released)) != releasedCount {
		return ErrAuditIntegrity
	}
	for _, item := range released {
		if err := m.verifyTerminalBlobPurgeTx(ctx, tx, item.resourceID, item.blobID); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) verifyTerminalBlobPurgeTx(ctx context.Context, tx *sql.Tx, resourceID, blobID int64) error {
	var claim PurgeClaim
	var expiry int64
	if err := tx.QueryRowContext(ctx, `SELECT id, resource_id, blob_id, claim_id, claim_expires_at, expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256 FROM purge_jobs WHERE resource_id = ? AND blob_id = ? AND state = 'purged'`, resourceID, blobID).
		Scan(&claim.JobID, &claim.ResourceID, &claim.BlobID, &claim.ClaimID, &expiry, &claim.StorageKey, &claim.ArtifactID, &claim.ArtifactIdentity, &claim.Size, &claim.SHA256); err != nil {
		return ErrAuditIntegrity
	}
	claim.ClaimExpiresAt = time.UnixMicro(expiry).UTC()
	if !validPurgeClaim(claim) {
		return ErrAuditIntegrity
	}
	_, err := m.verifyTerminalPurgeTx(ctx, tx, claim, 0)
	return err
}

func (m *Manager) recyclePurgeJobsTx(ctx context.Context, tx *sql.Tx, resourceID int64) ([]purgeJob, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, resource_id, blob_id, state, claim_id, claim_expires_at,
		expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256, updated_at
		FROM purge_jobs WHERE resource_id = ? ORDER BY id`, resourceID)
	if err != nil {
		return nil, ErrInternal
	}
	jobs := make([]purgeJob, 0)
	for rows.Next() {
		var job purgeJob
		var claimID sql.NullString
		var updatedAt int64
		if err := rows.Scan(&job.JobID, &job.ResourceID, &job.BlobID, &job.state, &claimID, &job.claimExpiresAt,
			&job.StorageKey, &job.ArtifactID, &job.ArtifactIdentity, &job.Size, &job.SHA256, &updatedAt); err != nil {
			_ = rows.Close()
			return nil, ErrInternal
		}
		job.ClaimID = claimID.String
		job.ClaimExpiresAt = time.Time{}
		if job.claimExpiresAt.Valid {
			job.ClaimExpiresAt = time.UnixMicro(job.claimExpiresAt.Int64).UTC()
		}
		if job.JobID <= 0 || job.ResourceID != resourceID || job.BlobID <= 0 || updatedAt <= 0 || job.Size < 0 || len(job.SHA256) != sha256.Size ||
			(job.state == "pending" && (claimID.Valid || job.claimExpiresAt.Valid)) ||
			(job.state != "pending" && (!claimID.Valid || !validOpaqueID(claimID.String) || !job.claimExpiresAt.Valid)) {
			_ = rows.Close()
			return nil, ErrAuditIntegrity
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return nil, ErrInternal
	}
	return jobs, nil
}

func (m *Manager) verifyPurgeJobAuditTx(ctx context.Context, tx *sql.Tx, entry purgeEntry, job purgeJob) error {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash
		FROM m1_audit_events WHERE target_type = 'purge_job' AND target_id = ? ORDER BY event_id`, strconv.FormatInt(job.JobID, 10))
	if err != nil {
		return ErrInternal
	}
	state := "pending"
	completions := 0
	var binding *string
	var expiry *int64
	var previousAction, previousReason string
	for rows.Next() {
		_, _, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		before, beforeOK := readPurgeAuditState(record.Event.Before)
		after, afterOK := readPurgeAuditState(record.Event.After)
		if !beforeOK || !afterOK || before.resourceID != entry.resourceID || before.blobID != job.BlobID ||
			after.resourceID != before.resourceID || after.blobID != before.blobID || before.state != state ||
			!sameNullableAuditString(before.binding, binding) || !sameNullableAuditInt(before.expiry, expiry) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if record.Event.Action == "purge_job.complete" {
			if before.state != "purge_intent" && !(before.state == "reconcile_required" && previousAction == "purge_job.reconcile" && previousReason == "purge_outcome_unknown") {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			completions++
		}
		state, binding, expiry = after.state, after.binding, after.expiry
		previousAction, previousReason = record.Event.Action, record.Event.Reason
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	if state != job.state || (job.state == "purged") != (completions == 1) || completions > 1 {
		return ErrAuditIntegrity
	}
	if job.state == "pending" {
		if binding != nil || expiry != nil {
			return ErrAuditIntegrity
		}
		return nil
	}
	expectedBinding := m.purgeClaimBinding(job)
	if binding == nil || *binding != expectedBinding || expiry == nil || *expiry != job.claimExpiresAt.Int64 {
		return ErrAuditIntegrity
	}
	return nil
}

type purgeAuditState struct {
	resourceID, blobID int64
	state              string
	binding            *string
	expiry             *int64
}

func readPurgeAuditState(value map[string]interface{}) (purgeAuditState, bool) {
	resourceID, resourceOK := auditIntegerField(value, "resource_id")
	blobID, blobOK := auditIntegerField(value, "blob_id")
	state, stateOK := auditStringField(value, "state")
	binding, bindingOK := auditNullableStringField(value, "claim_binding")
	expiry, expiryOK := auditNullableIntegerField(value, "claim_expires_at")
	return purgeAuditState{resourceID: resourceID, blobID: blobID, state: state, binding: binding, expiry: expiry},
		auditExactFields(value, "resource_id", "blob_id", "state", "claim_binding", "claim_expires_at") && resourceOK && blobOK && stateOK && bindingOK && expiryOK
}
