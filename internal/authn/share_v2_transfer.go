package authn

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"math"
	"time"
)

const shareV2TransferCommitReadbackTimeout = 5 * time.Second

type shareV2TransferCommitOutcome uint8

const (
	shareV2TransferCommitUnknown shareV2TransferCommitOutcome = iota
	shareV2TransferCommitRolledBack
	shareV2TransferCommitCommitted
)

type shareV2TransferCommitSnapshot struct {
	AttemptPresent            bool
	Attempt                   transferAttemptProjection
	Policy                    shareDownloadPolicyProjection
	Counter                   shareCounterProjection
	EventPresent              bool
	Event                     shareAccessEventProjection
	TrafficActive             bool
	TrafficAttemptPresent     bool
	TrafficAttempt            trafficAttemptProjection
	TrafficReservationPresent bool
	TrafficReservation        trafficReservationProjection
	BucketOwnerUserID         int64
	BucketPeriodStart         int64
	BucketPresent             bool
	Bucket                    transferBucketProjection
}

type trafficAttemptProjection struct {
	ID, ShareTransferAttemptID, SourceType, RuntimeInstanceID, State string
	ResourceID, OwnerUserID, BlobID, RuntimeFencingToken, CreatedAt  int64
	WriteIntentAt, FinalizedAt                                       sql.NullInt64
}

type trafficReservationProjection struct {
	TrafficAttemptID, SettlementState                     string
	PeriodStartUTC, ReservedBytes, ActualBytes, UpdatedAt int64
}

type transferBucketProjection struct {
	OwnerUserID, PeriodStartUTC, PeriodEndUTC, PolicyVersion int64
	LimitBytes, CommittedBytes, ReservedBytes, Version       int64
}

func (m *Manager) ResolveShareV2Download(ctx context.Context, token string, resourceID int64) (ShareV2DownloadDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	root, err := m.resolveShareV2RootTx(ctx, tx, token, false)
	if err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	return m.resolveShareV2DownloadTargetTx(ctx, tx, root, resourceID, false)
}

func (m *Manager) ResolveShareV2Thumbnail(ctx context.Context, token string, resourceID int64) (ShareV2ThumbnailDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	root, err := m.resolveShareV2RootTx(ctx, tx, token, false)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	return m.resolveShareV2ThumbnailTargetTx(ctx, tx, root, resourceID, false)
}

func (m *Manager) AdmitShareV2Thumbnail(ctx context.Context, token string, resourceID int64) (ShareV2ThumbnailDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	lease, ok := m.currentHealthyRuntime()
	if !ok {
		return ShareV2ThumbnailDescriptor{}, ErrServiceUnavailable
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	root, err := m.resolveShareV2RootTx(ctx, tx, token, true)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	descriptor, err := m.resolveShareV2ThumbnailTargetTx(ctx, tx, root, resourceID, true)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	descriptor.Bandwidth, err = m.downloadBandwidthPolicyTx(ctx, tx, descriptor.OwnerUserID)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	attemptID, err := m.admitTrafficDownloadTx(ctx, tx, lease, trafficSourceShareThumb, descriptor.ResourceID, descriptor.OwnerUserID, descriptor.BlobID, descriptor.SizeBytes)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	if err := m.commitTrafficMutation(ctx, tx, lease, attemptID, "admitted", ""); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	descriptor.TrafficAttemptID, descriptor.ShareID = attemptID, root.Share.ID
	return descriptor, nil
}

func (m *Manager) CommitShareV2Thumbnail(ctx context.Context, token string, expected ShareV2ThumbnailDescriptor) (ShareV2ThumbnailDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	if !validOpaqueID(expected.TrafficAttemptID) || expected.ResourceID <= 0 || expected.OwnerUserID <= 0 || expected.BlobID <= 0 || expected.SizeBytes < 0 {
		return ShareV2ThumbnailDescriptor{}, ErrInvalidInput
	}
	lease, ok := m.currentHealthyRuntime()
	if !ok {
		return ShareV2ThumbnailDescriptor{}, ErrServiceUnavailable
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	snapshot, err := m.readTrafficDownloadTx(ctx, tx, expected.TrafficAttemptID)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	if snapshot.attempt.SourceType != trafficSourceShareThumb || snapshot.attempt.ShareTransferAttemptID != "" || snapshot.attempt.State != "admitted" || snapshot.attempt.ResourceID != expected.ResourceID || snapshot.attempt.OwnerUserID != expected.OwnerUserID || snapshot.attempt.BlobID != expected.BlobID || snapshot.reservation.ReservedBytes != expected.SizeBytes {
		return ShareV2ThumbnailDescriptor{}, ErrAuditIntegrity
	}
	root, err := m.resolveShareV2RootTx(ctx, tx, token, true)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	current, err := m.resolveShareV2ThumbnailTargetTx(ctx, tx, root, expected.ResourceID, true)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	if !sameShareV2ThumbnailBlob(expected, current) {
		return ShareV2ThumbnailDescriptor{}, ErrAuditIntegrity
	}
	now := m.now().UnixMicro()
	if snapshot.attempt.RuntimeInstanceID != lease.instanceID || snapshot.attempt.RuntimeFencingToken != lease.fencingToken || !m.runtimeCurrentTx(ctx, tx, lease, now) {
		return ShareV2ThumbnailDescriptor{}, ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'write_intent', write_intent_at = ? WHERE id = ? AND state = 'admitted'`, now, expected.TrafficAttemptID)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ShareV2ThumbnailDescriptor{}, ErrAuditIntegrity
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	if err := m.commitTrafficMutation(ctx, tx, lease, expected.TrafficAttemptID, "write_intent", "admitted"); err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	current.TrafficAttemptID, current.ShareID = expected.TrafficAttemptID, root.Share.ID
	current.Bandwidth = expected.Bandwidth
	return current, nil
}

func (m *Manager) AdmitShareV2Download(ctx context.Context, token string, resourceID int64) (ShareV2DownloadDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	lease, ok := m.currentHealthyRuntime()
	if !ok {
		return ShareV2DownloadDescriptor{}, ErrServiceUnavailable
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	root, err := m.resolveShareV2RootTx(ctx, tx, token, true)
	if err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	descriptor, err := m.resolveShareV2DownloadTargetTx(ctx, tx, root, resourceID, true)
	if err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	descriptor.Bandwidth, err = m.downloadBandwidthPolicyTx(ctx, tx, descriptor.OwnerUserID)
	if err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	now := m.now().UnixMicro()
	var leaseExpires int64
	if err := tx.QueryRowContext(ctx, `SELECT lease_expires_at FROM m6_runtime_instances WHERE instance_id = ? AND fencing_token = ? AND current_marker = 1 AND state = 'active'`, lease.instanceID, lease.fencingToken).Scan(&leaseExpires); err != nil || now <= 0 || leaseExpires <= now {
		return ShareV2DownloadDescriptor{}, ErrServiceUnavailable
	}
	policy := root.Policy
	if policy.Version == math.MaxInt64 || policy.ReservedDownloads == math.MaxInt64 || policy.MaxDownloads.Valid && policy.ReservedDownloads >= policy.MaxDownloads.Int64-policy.ConsumedDownloads {
		return ShareV2DownloadDescriptor{}, ErrNotFound
	}
	attemptID, err := m.unusedTransferAttemptIDTx(ctx, tx)
	if err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	trafficActive, err := trafficSchemaActiveTx(ctx, tx)
	if err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	before := shareV2TransferCommitSnapshot{Policy: policy, Counter: root.Counter, TrafficActive: trafficActive}
	var bucket transferBucketProjection
	if trafficActive {
		periodStart, periodEnd := trafficMonth(time.UnixMicro(now))
		before.BucketOwnerUserID, before.BucketPeriodStart = descriptor.OwnerUserID, periodStart
		var present bool
		bucket, present, err = m.readTransferBucketTx(ctx, tx, descriptor.OwnerUserID, periodStart)
		if err != nil {
			return ShareV2DownloadDescriptor{}, err
		}
		before.BucketPresent, before.Bucket = present, bucket
		if !present {
			effective, err := m.effectivePolicyTx(ctx, tx, descriptor.OwnerUserID)
			if err != nil {
				return ShareV2DownloadDescriptor{}, err
			}
			bucket = transferBucketProjection{
				OwnerUserID: descriptor.OwnerUserID, PeriodStartUTC: periodStart, PeriodEndUTC: periodEnd,
				PolicyVersion: storagePolicyVersion(effective), LimitBytes: effective.NumericLimits.MonthlyEgressBytes, Version: 1,
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO transfer_buckets (owner_user_id, period_start_utc, period_end_utc, policy_version, limit_bytes, committed_bytes, reserved_bytes, version) VALUES (?, ?, ?, ?, ?, 0, 0, 1)`, bucket.OwnerUserID, bucket.PeriodStartUTC, bucket.PeriodEndUTC, bucket.PolicyVersion, bucket.LimitBytes); err != nil {
				return ShareV2DownloadDescriptor{}, ErrInternal
			}
		} else if bucket.PeriodEndUTC != periodEnd {
			return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
		}
		if bucket.Version >= math.MaxInt64-1 || descriptor.SizeBytes > math.MaxInt64-bucket.ReservedBytes {
			return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
		}
		result, err := tx.ExecContext(ctx, `UPDATE transfer_buckets SET reserved_bytes = reserved_bytes + ?, version = version + 1 WHERE owner_user_id = ? AND period_start_utc = ? AND version = ? AND (limit_bytes = 0 OR ? <= limit_bytes - committed_bytes - reserved_bytes)`, descriptor.SizeBytes, descriptor.OwnerUserID, periodStart, bucket.Version, descriptor.SizeBytes)
		if err != nil {
			return ShareV2DownloadDescriptor{}, ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil {
			return ShareV2DownloadDescriptor{}, ErrInternal
		} else if changed != 1 {
			return ShareV2DownloadDescriptor{}, ErrTrafficQuotaExceeded
		}
		bucket.ReservedBytes += descriptor.SizeBytes
		bucket.Version++
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_share_download_policies SET reserved_downloads = reserved_downloads + 1, version = version + 1, updated_at = ? WHERE share_id = ? AND version = ?`, now, root.Share.ID, policy.Version)
	if err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
	}
	checksum, err := hex.DecodeString(descriptor.SHA256)
	if err != nil || len(checksum) != 32 {
		return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m6_transfer_attempts (id, share_id, resource_id, owner_user_id, blob_id, response_size_bytes, blob_sha256, artifact_identity, admitted_share_version, runtime_instance_id, runtime_fencing_token, state, state_version, admission_expires_at, write_intent_at, created_at, finalized_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'admitted', 1, ?, NULL, ?, NULL, ?)`,
		attemptID, root.Share.ID, descriptor.ResourceID, descriptor.OwnerUserID, descriptor.BlobID, descriptor.SizeBytes, checksum, descriptor.ArtifactIdentity, root.Share.Version, lease.instanceID, lease.fencingToken, leaseExpires, now, now); err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	if trafficActive {
		if _, err := tx.ExecContext(ctx, `INSERT INTO traffic_attempts (id, share_transfer_attempt_id, source_type, resource_id, owner_user_id, content_blob_id, runtime_instance_id, runtime_fencing_token, state, created_at, write_intent_at, finalized_at) VALUES (?, ?, 'share_download', ?, ?, ?, ?, ?, 'admitted', ?, NULL, NULL)`, attemptID, attemptID, descriptor.ResourceID, descriptor.OwnerUserID, descriptor.BlobID, lease.instanceID, lease.fencingToken, now); err != nil {
			return ShareV2DownloadDescriptor{}, ErrInternal
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO traffic_attempt_reservations (traffic_attempt_id, period_start_utc, reserved_bytes, actual_bytes, settlement_state, updated_at) VALUES (?, ?, ?, 0, 'active', ?)`, attemptID, before.BucketPeriodStart, descriptor.SizeBytes, now); err != nil {
			return ShareV2DownloadDescriptor{}, ErrInternal
		}
	}
	descriptor.AttemptID, descriptor.ShareID = attemptID, root.Share.ID
	after := before
	after.AttemptPresent = true
	after.Attempt = transferAttemptProjection{
		ID: attemptID, ShareID: root.Share.ID, ResourceID: descriptor.ResourceID, OwnerUserID: descriptor.OwnerUserID,
		BlobID: descriptor.BlobID, ResponseSizeBytes: descriptor.SizeBytes, BlobSHA256: append([]byte(nil), checksum...),
		ArtifactIdentity: descriptor.ArtifactIdentity, AdmittedShareVersion: root.Share.Version,
		RuntimeInstanceID: lease.instanceID, RuntimeFencingToken: lease.fencingToken, State: "admitted", StateVersion: 1,
		AdmissionExpiresAt: leaseExpires, CreatedAt: now, UpdatedAt: now,
	}
	after.Policy.ReservedDownloads++
	after.Policy.Version++
	after.Policy.UpdatedAt = now
	if trafficActive {
		after.TrafficAttemptPresent = true
		after.TrafficAttempt = trafficAttemptProjection{
			ID: attemptID, ShareTransferAttemptID: attemptID, SourceType: "share_download", ResourceID: descriptor.ResourceID,
			OwnerUserID: descriptor.OwnerUserID, BlobID: descriptor.BlobID, RuntimeInstanceID: lease.instanceID,
			RuntimeFencingToken: lease.fencingToken, State: "admitted", CreatedAt: now,
		}
		after.TrafficReservationPresent = true
		after.TrafficReservation = trafficReservationProjection{TrafficAttemptID: attemptID, SettlementState: "active", PeriodStartUTC: before.BucketPeriodStart, ReservedBytes: descriptor.SizeBytes, UpdatedAt: now}
		after.BucketPresent, after.Bucket = true, bucket
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	if err := m.commitShareV2Transfer(ctx, tx, lease, attemptID, root.Share.ID, before, after); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	return descriptor, nil
}

func (m *Manager) ReleaseShareV2Download(ctx context.Context, attemptID string) error {
	_, err := m.mutateAdmittedShareV2Attempt(ctx, attemptID, nil)
	return err
}

func (m *Manager) CommitShareV2Download(ctx context.Context, descriptor ShareV2DownloadDescriptor) (ShareV2DownloadDescriptor, error) {
	return m.mutateAdmittedShareV2Attempt(ctx, descriptor.AttemptID, &descriptor)
}

func (m *Manager) mutateAdmittedShareV2Attempt(ctx context.Context, attemptID string, descriptor *ShareV2DownloadDescriptor) (ShareV2DownloadDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	if !validOpaqueID(attemptID) {
		return ShareV2DownloadDescriptor{}, ErrInvalidInput
	}
	lease, ok := m.currentHealthyRuntime()
	if !ok {
		return ShareV2DownloadDescriptor{}, ErrServiceUnavailable
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	before, err := m.readShareV2TransferCommitSnapshotTx(ctx, tx, attemptID, 0)
	if err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	attempt := before.Attempt
	if before.TrafficActive && (!before.TrafficAttemptPresent || !before.TrafficReservationPresent || !before.BucketPresent) {
		return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
	}
	if attempt.RuntimeInstanceID != lease.instanceID || attempt.RuntimeFencingToken != lease.fencingToken || attempt.State != "admitted" || attempt.StateVersion != 1 {
		return ShareV2DownloadDescriptor{}, ErrConflict
	}
	now := m.now().UnixMicro()
	if !m.runtimeCurrentTx(ctx, tx, lease, now) {
		return ShareV2DownloadDescriptor{}, ErrServiceUnavailable
	}
	if descriptor == nil {
		return ShareV2DownloadDescriptor{}, m.releaseAdmittedAttemptTx(ctx, tx, lease, before, now)
	}
	refreshed, valid, checkErr := m.revalidateShareV2AttemptTx(ctx, tx, attempt, *descriptor, now)
	if checkErr != nil {
		return ShareV2DownloadDescriptor{}, checkErr
	}
	if !valid {
		if err := m.releaseAdmittedAttemptTx(ctx, tx, lease, before, now); err != nil {
			return ShareV2DownloadDescriptor{}, err
		}
		return ShareV2DownloadDescriptor{}, ErrNotFound
	}
	policy := before.Policy
	if policy.ReservedDownloads <= 0 || policy.ConsumedDownloads == math.MaxInt64 || policy.Version == math.MaxInt64 || before.EventPresent {
		return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_share_download_policies SET reserved_downloads = reserved_downloads - 1, consumed_downloads = consumed_downloads + 1, version = version + 1, updated_at = ? WHERE share_id = ? AND version = ? AND reserved_downloads > 0`, now, attempt.ShareID, policy.Version)
	if err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
	}
	result, err = tx.ExecContext(ctx, `UPDATE m6_transfer_attempts SET state = 'write_intent', state_version = 2, write_intent_at = ?, updated_at = ? WHERE id = ? AND state = 'admitted' AND state_version = 1`, now, now, attempt.ID)
	if err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
	}
	if before.TrafficActive {
		result, err = tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'write_intent', write_intent_at = ? WHERE id = ? AND share_transfer_attempt_id = ? AND state = 'admitted'`, now, attempt.ID, attempt.ID)
		if err != nil {
			return ShareV2DownloadDescriptor{}, ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m6_share_access_events (event_id, share_id, transfer_attempt_id, kind, occurred_at) VALUES (?, ?, ?, 'download', ?)`, attempt.ID, attempt.ShareID, attempt.ID, now); err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	result, err = tx.ExecContext(ctx, `UPDATE m6_share_counters SET download_count = download_count + 1, updated_at = ? WHERE share_id = ? AND download_count < ?`, now, attempt.ShareID, int64(math.MaxInt64))
	if err != nil {
		return ShareV2DownloadDescriptor{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
	}
	after := before
	after.Attempt.State = "write_intent"
	after.Attempt.StateVersion = 2
	after.Attempt.WriteIntentAt = sql.NullInt64{Int64: now, Valid: true}
	after.Attempt.UpdatedAt = now
	after.Policy.ReservedDownloads--
	after.Policy.ConsumedDownloads++
	after.Policy.Version++
	after.Policy.UpdatedAt = now
	after.Counter.DownloadCount++
	after.Counter.UpdatedAt = now
	after.EventPresent = true
	after.Event = shareAccessEventProjection{EventID: attempt.ID, ShareID: attempt.ShareID, TransferAttemptID: attempt.ID, Kind: "download", OccurredAt: now}
	if before.TrafficActive {
		after.TrafficAttempt.State = "write_intent"
		after.TrafficAttempt.WriteIntentAt = sql.NullInt64{Int64: now, Valid: true}
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	if err := m.commitShareV2Transfer(ctx, tx, lease, attempt.ID, attempt.ShareID, before, after); err != nil {
		return ShareV2DownloadDescriptor{}, err
	}
	refreshed.AttemptID = attempt.ID
	return refreshed, nil
}

func (m *Manager) SettleShareV2Download(ctx context.Context, attemptID, outcome string, actualBytes ...int64) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if !validOpaqueID(attemptID) || outcome != ShareV2TransferCompleted && outcome != ShareV2TransferInterrupted || len(actualBytes) > 1 {
		return ErrInvalidInput
	}
	lease, ok := m.currentHealthyRuntime()
	if !ok {
		return ErrServiceUnavailable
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
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return err
	}
	before, err := m.readShareV2TransferCommitSnapshotTx(ctx, tx, attemptID, 0)
	if err != nil {
		return err
	}
	attempt := before.Attempt
	if before.TrafficActive && (!before.TrafficAttemptPresent || !before.TrafficReservationPresent || !before.BucketPresent) {
		return ErrAuditIntegrity
	}
	actual := attempt.ResponseSizeBytes
	if len(actualBytes) == 1 {
		actual = actualBytes[0]
	}
	if actual < 0 || actual > attempt.ResponseSizeBytes || before.TrafficActive && actual > before.TrafficReservation.ReservedBytes {
		return ErrInvalidInput
	}
	now := m.now().UnixMicro()
	if attempt.RuntimeInstanceID != lease.instanceID || attempt.RuntimeFencingToken != lease.fencingToken || attempt.State != "write_intent" || attempt.StateVersion != 2 || !m.runtimeCurrentTx(ctx, tx, lease, now) {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_transfer_attempts SET state = ?, state_version = 3, finalized_at = ?, updated_at = ? WHERE id = ? AND state = 'write_intent' AND state_version = 2`, outcome, now, now, attempt.ID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	if before.TrafficActive {
		reservation := before.TrafficReservation
		if actual > math.MaxInt64-before.Bucket.CommittedBytes {
			return ErrAuditIntegrity
		}
		result, err = tx.ExecContext(ctx, `UPDATE transfer_buckets SET committed_bytes = committed_bytes + ?, reserved_bytes = reserved_bytes - ?, version = version + 1 WHERE owner_user_id = ? AND period_start_utc = ? AND version = ? AND reserved_bytes >= ?`, actual, reservation.ReservedBytes, attempt.OwnerUserID, reservation.PeriodStartUTC, before.Bucket.Version, reservation.ReservedBytes)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		result, err = tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = ?, finalized_at = ? WHERE id = ? AND share_transfer_attempt_id = ? AND state = 'write_intent'`, outcome, now, attempt.ID, attempt.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		result, err = tx.ExecContext(ctx, `UPDATE traffic_attempt_reservations SET actual_bytes = ?, settlement_state = 'settled', updated_at = ? WHERE traffic_attempt_id = ? AND settlement_state = 'active' AND actual_bytes = 0`, actual, now, attempt.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	after := before
	after.Attempt.State = outcome
	after.Attempt.StateVersion = 3
	after.Attempt.FinalizedAt = sql.NullInt64{Int64: now, Valid: true}
	after.Attempt.UpdatedAt = now
	if before.TrafficActive {
		after.TrafficAttempt.State = outcome
		after.TrafficAttempt.FinalizedAt = sql.NullInt64{Int64: now, Valid: true}
		after.TrafficReservation.ActualBytes = actual
		after.TrafficReservation.SettlementState = "settled"
		after.TrafficReservation.UpdatedAt = now
		after.Bucket.CommittedBytes += actual
		after.Bucket.ReservedBytes -= before.TrafficReservation.ReservedBytes
		after.Bucket.Version++
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return err
	}
	return m.commitShareV2Transfer(ctx, tx, lease, attempt.ID, attempt.ShareID, before, after)
}

func (m *Manager) resolveShareV2DownloadTargetTx(ctx context.Context, tx *sql.Tx, root shareV2AnonymousRoot, resourceID int64, lock bool) (ShareV2DownloadDescriptor, error) {
	var resource resourceV2Projection
	if root.Resource != nil {
		if resourceID != 0 && resourceID != root.Resource.ID {
			return ShareV2DownloadDescriptor{}, ErrNotFound
		}
		resource = *root.Resource
	} else {
		if root.Folder == nil || resourceID <= 0 {
			return ShareV2DownloadDescriptor{}, ErrNotFound
		}
		var err error
		resource, err = m.readResourceV2ProjectionTx(ctx, tx, resourceID, root.Share.OwnerUserID, lock)
		if err != nil || resource.State != ResourceStatusActive || resource.RecycledAt.Valid {
			return ShareV2DownloadDescriptor{}, ErrNotFound
		}
		inside, err := m.folderDescendsFromTxWithLock(ctx, tx, resource.FolderID, root.Folder.ID, root.Share.OwnerUserID, lock)
		if err != nil {
			return ShareV2DownloadDescriptor{}, err
		}
		if !inside {
			return ShareV2DownloadDescriptor{}, ErrNotFound
		}
	}
	var storageKey, artifactID, identity, state string
	var size, ownerID, sourceID int64
	var checksum []byte
	query := `SELECT owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, state FROM m4_blobs WHERE id = ?`
	if lock && m.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, resource.BlobID).Scan(&ownerID, &sourceID, &storageKey, &artifactID, &identity, &size, &checksum, &state); err != nil || ownerID != resource.OwnerID || sourceID != resource.BlobID || size != resource.SizeBytes || len(checksum) != 32 || subtle.ConstantTimeCompare(checksum, resource.SHA256) != 1 || state != "accounted" || !validArtifactIdentity(identity) {
		return ShareV2DownloadDescriptor{}, ErrAuditIntegrity
	}
	return ShareV2DownloadDescriptor{ShareID: root.Share.ID, ResourceID: resource.ID, OwnerUserID: resource.OwnerID, BlobID: resource.BlobID, Name: resource.Name, StorageKey: storageKey, ArtifactID: artifactID, ArtifactIdentity: identity, SizeBytes: size, SHA256: hex.EncodeToString(checksum)}, nil
}

func (m *Manager) resolveShareV2ThumbnailTargetTx(ctx context.Context, tx *sql.Tx, root shareV2AnonymousRoot, resourceID int64, lock bool) (ShareV2ThumbnailDescriptor, error) {
	original, err := m.resolveShareV2DownloadTargetTx(ctx, tx, root, resourceID, lock)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	active, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return ShareV2ThumbnailDescriptor{}, err
	}
	if !active {
		return ShareV2ThumbnailDescriptor{}, ErrNotFound
	}
	var blobID, ownerID, sourceID, size, width, height int64
	var storageKey, artifactID, identity, declaredMIME, detectedMIME, state string
	var checksum []byte
	query := `SELECT d.blob_id, b.owner_user_id, b.source_intake_id, b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256, b.declared_mime, b.detected_mime, b.state, d.width, d.height FROM resource_derivatives d JOIN m4_blobs b ON b.id = d.blob_id WHERE d.resource_id = ? AND d.kind = 'thumbnail' AND d.generator_version = 1`
	if lock && m.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, original.ResourceID).Scan(&blobID, &ownerID, &sourceID, &storageKey, &artifactID, &identity, &size, &checksum, &declaredMIME, &detectedMIME, &state, &width, &height); err == sql.ErrNoRows {
		return ShareV2ThumbnailDescriptor{}, ErrNotFound
	} else if err != nil {
		return ShareV2ThumbnailDescriptor{}, ErrInternal
	}
	if blobID <= 0 || ownerID != original.OwnerUserID || sourceID != blobID || size < 0 || len(checksum) != 32 || declaredMIME != "image/png" || detectedMIME != "image/png" || state != "accounted" || !validArtifactIdentity(identity) || width < 1 || width > 256 || height < 1 || height > 256 {
		return ShareV2ThumbnailDescriptor{}, ErrAuditIntegrity
	}
	return ShareV2ThumbnailDescriptor{ShareID: root.Share.ID, ResourceID: original.ResourceID, OwnerUserID: ownerID, BlobID: blobID, StorageKey: storageKey, ArtifactID: artifactID, ArtifactIdentity: identity, SizeBytes: size, SHA256: hex.EncodeToString(checksum), Width: width, Height: height}, nil
}

func sameShareV2ThumbnailBlob(left, right ShareV2ThumbnailDescriptor) bool {
	return left.ResourceID == right.ResourceID && left.OwnerUserID == right.OwnerUserID && left.BlobID == right.BlobID && left.StorageKey == right.StorageKey && left.ArtifactID == right.ArtifactID && left.ArtifactIdentity == right.ArtifactIdentity && left.SizeBytes == right.SizeBytes && left.SHA256 == right.SHA256 && left.Width == right.Width && left.Height == right.Height
}

func (m *Manager) revalidateShareV2AttemptTx(ctx context.Context, tx *sql.Tx, attempt transferAttemptProjection, descriptor ShareV2DownloadDescriptor, now int64) (ShareV2DownloadDescriptor, bool, error) {
	if descriptor.AttemptID != attempt.ID || descriptor.ShareID != attempt.ShareID || descriptor.ResourceID != attempt.ResourceID || descriptor.OwnerUserID != attempt.OwnerUserID || descriptor.BlobID != attempt.BlobID || descriptor.SizeBytes != attempt.ResponseSizeBytes || descriptor.ArtifactIdentity != attempt.ArtifactIdentity || descriptor.SHA256 != hex.EncodeToString(attempt.BlobSHA256) {
		return ShareV2DownloadDescriptor{}, false, ErrAuditIntegrity
	}
	share, _, _, err := m.readShareV2StateTx(ctx, tx, attempt.ShareID, true)
	if err != nil {
		return ShareV2DownloadDescriptor{}, false, err
	}
	versionOK := share.Version == attempt.AdmittedShareVersion && !share.RevokedAt.Valid || share.Version == attempt.AdmittedShareVersion+1 && share.RevocationCause.Valid && share.RevocationCause.String == "owner"
	if !versionOK || now >= share.ExpiresAt {
		return ShareV2DownloadDescriptor{}, false, nil
	}
	var ownerStatus string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM m1_users WHERE id = ?`, attempt.OwnerUserID).Scan(&ownerStatus); err != nil || ownerStatus != UserStatusActive {
		return ShareV2DownloadDescriptor{}, false, nil
	}
	root := shareV2AnonymousRoot{Share: share}
	if share.TargetType == ShareV2TargetResource {
		resource, err := m.readResourceV2ProjectionTx(ctx, tx, share.ResourceID.Int64, share.OwnerUserID, true)
		if err != nil || resource.State != ResourceStatusActive || resource.RecycledAt.Valid {
			return ShareV2DownloadDescriptor{}, false, nil
		}
		root.Resource = &resource
	} else {
		folder, err := m.readFolderProjectionTx(ctx, tx, share.FolderID.Int64, share.OwnerUserID, true)
		if err != nil {
			return ShareV2DownloadDescriptor{}, false, nil
		}
		root.Folder = &folder
	}
	current, err := m.resolveShareV2DownloadTargetTx(ctx, tx, root, attempt.ResourceID, true)
	if err == ErrNotFound {
		return ShareV2DownloadDescriptor{}, false, nil
	}
	if err != nil {
		return ShareV2DownloadDescriptor{}, false, err
	}
	if !sameShareV2DownloadBlob(current, descriptor) {
		return ShareV2DownloadDescriptor{}, false, ErrAuditIntegrity
	}
	current.Bandwidth, err = m.downloadBandwidthPolicyTx(ctx, tx, current.OwnerUserID)
	if err != nil {
		return ShareV2DownloadDescriptor{}, false, err
	}
	return current, true, nil
}

func (m *Manager) releaseAdmittedAttemptTx(ctx context.Context, tx *sql.Tx, lease *RuntimeLease, before shareV2TransferCommitSnapshot, now int64) error {
	attempt := before.Attempt
	if err := m.releaseAttemptReservationTx(ctx, tx, attempt.ShareID, time.UnixMicro(now)); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_transfer_attempts SET state = 'released_prewrite', state_version = 2, finalized_at = ?, updated_at = ? WHERE id = ? AND state = 'admitted' AND state_version = 1`, now, now, attempt.ID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	if before.TrafficActive {
		reservation := before.TrafficReservation
		result, err = tx.ExecContext(ctx, `UPDATE transfer_buckets SET reserved_bytes = reserved_bytes - ?, version = version + 1 WHERE owner_user_id = ? AND period_start_utc = ? AND version = ? AND reserved_bytes >= ?`, reservation.ReservedBytes, attempt.OwnerUserID, reservation.PeriodStartUTC, before.Bucket.Version, reservation.ReservedBytes)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		result, err = tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'released_prewrite', finalized_at = ? WHERE id = ? AND share_transfer_attempt_id = ? AND state = 'admitted'`, now, attempt.ID, attempt.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		result, err = tx.ExecContext(ctx, `UPDATE traffic_attempt_reservations SET settlement_state = 'settled', updated_at = ? WHERE traffic_attempt_id = ? AND settlement_state = 'active' AND actual_bytes = 0`, now, attempt.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	after := before
	after.Attempt.State = "released_prewrite"
	after.Attempt.StateVersion = 2
	after.Attempt.FinalizedAt = sql.NullInt64{Int64: now, Valid: true}
	after.Attempt.UpdatedAt = now
	after.Policy.ReservedDownloads--
	after.Policy.Version++
	after.Policy.UpdatedAt = now
	if before.TrafficActive {
		after.TrafficAttempt.State = "released_prewrite"
		after.TrafficAttempt.FinalizedAt = sql.NullInt64{Int64: now, Valid: true}
		after.TrafficReservation.SettlementState = "settled"
		after.TrafficReservation.UpdatedAt = now
		after.Bucket.ReservedBytes -= before.TrafficReservation.ReservedBytes
		after.Bucket.Version++
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return err
	}
	return m.commitShareV2Transfer(ctx, tx, lease, attempt.ID, attempt.ShareID, before, after)
}

func (m *Manager) commitShareV2Transfer(ctx context.Context, tx *sql.Tx, lease *RuntimeLease, attemptID string, shareID int64, before, after shareV2TransferCommitSnapshot) error {
	if err := tx.Commit(); err == nil {
		return nil
	}
	readbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shareV2TransferCommitReadbackTimeout)
	defer cancel()
	switch m.confirmShareV2TransferCommit(readbackCtx, attemptID, shareID, before, after) {
	case shareV2TransferCommitCommitted:
		return nil
	case shareV2TransferCommitRolledBack:
		return ErrInternal
	default:
		lease.loseHealth()
		return ErrServiceUnavailable
	}
}

func (m *Manager) confirmShareV2TransferCommit(ctx context.Context, attemptID string, shareID int64, before, after shareV2TransferCommitSnapshot) shareV2TransferCommitOutcome {
	// Commit has returned the original connection, so this remains safe with a
	// single-connection SQLite pool while the process mutation locks stay held.
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return shareV2TransferCommitUnknown
	}
	defer rollback(tx)
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return shareV2TransferCommitUnknown
	}
	durable, err := m.readShareV2TransferCommitSnapshotTx(ctx, tx, attemptID, shareID)
	if err != nil {
		return shareV2TransferCommitUnknown
	}
	if durable.TrafficActive && !durable.BucketPresent && before.BucketOwnerUserID > 0 && before.BucketPeriodStart > 0 {
		bucket, present, err := m.readTransferBucketTx(ctx, tx, before.BucketOwnerUserID, before.BucketPeriodStart)
		if err != nil {
			return shareV2TransferCommitUnknown
		}
		durable.BucketOwnerUserID, durable.BucketPeriodStart = before.BucketOwnerUserID, before.BucketPeriodStart
		durable.BucketPresent, durable.Bucket = present, bucket
	}
	if sameShareV2TransferCommitSnapshot(durable, after) {
		return shareV2TransferCommitCommitted
	}
	if sameShareV2TransferCommitSnapshot(durable, before) {
		return shareV2TransferCommitRolledBack
	}
	return shareV2TransferCommitUnknown
}

func (m *Manager) readShareV2TransferCommitSnapshotTx(ctx context.Context, tx *sql.Tx, attemptID string, shareID int64) (shareV2TransferCommitSnapshot, error) {
	var snapshot shareV2TransferCommitSnapshot
	var err error
	snapshot.TrafficActive, err = trafficSchemaActiveTx(ctx, tx)
	if err != nil {
		return shareV2TransferCommitSnapshot{}, err
	}
	attempt, err := m.readTransferAttemptTx(ctx, tx, attemptID)
	if err == nil {
		snapshot.AttemptPresent = true
		snapshot.Attempt = attempt
		if shareID == 0 {
			shareID = attempt.ShareID
		} else if shareID != attempt.ShareID {
			return shareV2TransferCommitSnapshot{}, ErrAuditIntegrity
		}
	} else if err != ErrNotFound {
		return shareV2TransferCommitSnapshot{}, err
	} else if shareID == 0 {
		return shareV2TransferCommitSnapshot{}, ErrNotFound
	}
	if shareID <= 0 {
		return shareV2TransferCommitSnapshot{}, ErrAuditIntegrity
	}
	snapshot.Policy, err = scanShareDownloadPolicyProjection(tx.QueryRowContext(ctx, `SELECT share_id, max_downloads, consumed_downloads, reserved_downloads, version, updated_at FROM m6_share_download_policies WHERE share_id = ?`, shareID))
	if err != nil || snapshot.Policy.ShareID != shareID {
		return shareV2TransferCommitSnapshot{}, ErrAuditIntegrity
	}
	snapshot.Counter, err = scanShareCounterProjection(tx.QueryRowContext(ctx, `SELECT share_id, page_view_count, download_count, updated_at FROM m6_share_counters WHERE share_id = ?`, shareID))
	if err != nil || snapshot.Counter.ShareID != shareID {
		return shareV2TransferCommitSnapshot{}, ErrAuditIntegrity
	}
	event, err := scanShareAccessEventProjection(tx.QueryRowContext(ctx, `SELECT event_id, share_id, transfer_attempt_id, kind, occurred_at FROM m6_share_access_events WHERE event_id = ? OR transfer_attempt_id = ?`, attemptID, attemptID))
	if err == nil {
		snapshot.EventPresent = true
		snapshot.Event = event
	} else if err != sql.ErrNoRows {
		return shareV2TransferCommitSnapshot{}, err
	}
	if snapshot.TrafficActive {
		traffic, err := scanTrafficAttemptProjection(tx.QueryRowContext(ctx, `SELECT id, share_transfer_attempt_id, source_type, resource_id, owner_user_id, content_blob_id, runtime_instance_id, runtime_fencing_token, state, created_at, write_intent_at, finalized_at FROM traffic_attempts WHERE id = ?`, attemptID))
		if err == nil {
			snapshot.TrafficAttemptPresent, snapshot.TrafficAttempt = true, traffic
		} else if err != sql.ErrNoRows {
			return shareV2TransferCommitSnapshot{}, ErrInternal
		}
		reservation, err := scanTrafficReservationProjection(tx.QueryRowContext(ctx, `SELECT traffic_attempt_id, period_start_utc, reserved_bytes, actual_bytes, settlement_state, updated_at FROM traffic_attempt_reservations WHERE traffic_attempt_id = ?`, attemptID))
		if err == nil {
			snapshot.TrafficReservationPresent, snapshot.TrafficReservation = true, reservation
			snapshot.BucketOwnerUserID, snapshot.BucketPeriodStart = traffic.OwnerUserID, reservation.PeriodStartUTC
			bucket, present, err := m.readTransferBucketTx(ctx, tx, traffic.OwnerUserID, reservation.PeriodStartUTC)
			if err != nil {
				return shareV2TransferCommitSnapshot{}, err
			}
			snapshot.BucketPresent, snapshot.Bucket = present, bucket
		} else if err != sql.ErrNoRows {
			return shareV2TransferCommitSnapshot{}, ErrInternal
		}
	}
	return snapshot, nil
}

func sameShareV2TransferCommitSnapshot(left, right shareV2TransferCommitSnapshot) bool {
	return left.AttemptPresent == right.AttemptPresent && (!left.AttemptPresent || sameTransferAttemptProjection(left.Attempt, right.Attempt)) &&
		left.Policy == right.Policy && left.Counter == right.Counter && left.EventPresent == right.EventPresent &&
		(!left.EventPresent || left.Event == right.Event) && left.TrafficActive == right.TrafficActive &&
		left.TrafficAttemptPresent == right.TrafficAttemptPresent && (!left.TrafficAttemptPresent || left.TrafficAttempt == right.TrafficAttempt) &&
		left.TrafficReservationPresent == right.TrafficReservationPresent && (!left.TrafficReservationPresent || left.TrafficReservation == right.TrafficReservation) &&
		left.BucketOwnerUserID == right.BucketOwnerUserID && left.BucketPeriodStart == right.BucketPeriodStart &&
		left.BucketPresent == right.BucketPresent && (!left.BucketPresent || left.Bucket == right.Bucket)
}

func sameTransferAttemptProjection(left, right transferAttemptProjection) bool {
	return left.ID == right.ID && left.ShareID == right.ShareID && left.ResourceID == right.ResourceID && left.OwnerUserID == right.OwnerUserID &&
		left.BlobID == right.BlobID && left.ResponseSizeBytes == right.ResponseSizeBytes && bytes.Equal(left.BlobSHA256, right.BlobSHA256) &&
		left.ArtifactIdentity == right.ArtifactIdentity && left.AdmittedShareVersion == right.AdmittedShareVersion &&
		left.RuntimeInstanceID == right.RuntimeInstanceID && left.RuntimeFencingToken == right.RuntimeFencingToken && left.State == right.State &&
		left.StateVersion == right.StateVersion && left.AdmissionExpiresAt == right.AdmissionExpiresAt && left.WriteIntentAt == right.WriteIntentAt &&
		left.CreatedAt == right.CreatedAt && left.FinalizedAt == right.FinalizedAt && left.UpdatedAt == right.UpdatedAt
}

func (m *Manager) readTransferAttemptTx(ctx context.Context, tx *sql.Tx, id string) (transferAttemptProjection, error) {
	value, err := scanTransferAttemptProjection(tx.QueryRowContext(ctx, `SELECT id, share_id, resource_id, owner_user_id, blob_id, response_size_bytes, blob_sha256, artifact_identity, admitted_share_version, runtime_instance_id, runtime_fencing_token, state, state_version, admission_expires_at, write_intent_at, created_at, finalized_at, updated_at FROM m6_transfer_attempts WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return transferAttemptProjection{}, ErrNotFound
	}
	return value, err
}

func (m *Manager) currentHealthyRuntime() (*RuntimeLease, bool) {
	m.runtimeMu.Lock()
	defer m.runtimeMu.Unlock()
	return m.runtime, m.runtime != nil && m.runtime.Healthy()
}

func (m *Manager) runtimeCurrentTx(ctx context.Context, tx *sql.Tx, lease *RuntimeLease, now int64) bool {
	var count int64
	return tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_runtime_instances WHERE instance_id = ? AND fencing_token = ? AND current_marker = 1 AND state = 'active' AND lease_expires_at > ?`, lease.instanceID, lease.fencingToken, now).Scan(&count) == nil && count == 1
}

func (m *Manager) unusedTransferAttemptIDTx(ctx context.Context, tx *sql.Tx) (string, error) {
	trafficActive, err := trafficSchemaActiveTx(ctx, tx)
	if err != nil {
		return "", err
	}
	for attempt := 0; attempt < shareV2TokenAttempts; attempt++ {
		id, err := m.newRuntimeID()
		if err != nil {
			return "", err
		}
		var count int64
		query := `SELECT (SELECT COUNT(*) FROM m6_transfer_attempts WHERE id = ?) + (SELECT COUNT(*) FROM m6_share_access_events WHERE event_id = ? OR transfer_attempt_id = ?)`
		args := []interface{}{id, id, id}
		if trafficActive {
			query += ` + (SELECT COUNT(*) FROM traffic_attempts WHERE id = ? OR share_transfer_attempt_id = ?) + (SELECT COUNT(*) FROM traffic_attempt_reservations WHERE traffic_attempt_id = ?)`
			args = append(args, id, id, id)
		}
		if err := tx.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
			return "", ErrInternal
		}
		if count == 0 {
			return id, nil
		}
	}
	return "", ErrRandom
}

func trafficSchemaActiveTx(ctx context.Context, query rowQueryer) (bool, error) {
	var count, dirty int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(dirty), 0) FROM schema_migrations WHERE version = 12`).Scan(&count, &dirty); err != nil {
		return false, ErrInternal
	}
	if count > 1 || dirty != 0 {
		return false, ErrAuditIntegrity
	}
	return count == 1, nil
}

func trafficMonth(now time.Time) (int64, int64) {
	now = now.UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start.UnixMicro(), start.AddDate(0, 1, 0).UnixMicro()
}

func (m *Manager) readTransferBucketTx(ctx context.Context, tx *sql.Tx, ownerID, periodStart int64) (transferBucketProjection, bool, error) {
	var value transferBucketProjection
	err := tx.QueryRowContext(ctx, `SELECT owner_user_id, period_start_utc, period_end_utc, policy_version, limit_bytes, committed_bytes, reserved_bytes, version FROM transfer_buckets WHERE owner_user_id = ? AND period_start_utc = ?`, ownerID, periodStart).Scan(&value.OwnerUserID, &value.PeriodStartUTC, &value.PeriodEndUTC, &value.PolicyVersion, &value.LimitBytes, &value.CommittedBytes, &value.ReservedBytes, &value.Version)
	if err == sql.ErrNoRows {
		return transferBucketProjection{}, false, nil
	}
	if err != nil {
		return transferBucketProjection{}, false, ErrInternal
	}
	if !validTransferBucket(value) || value.OwnerUserID != ownerID || value.PeriodStartUTC != periodStart {
		return transferBucketProjection{}, false, ErrAuditIntegrity
	}
	return value, true, nil
}

func validTransferBucket(value transferBucketProjection) bool {
	return value.OwnerUserID > 0 && value.PeriodStartUTC > 0 && value.PeriodEndUTC > value.PeriodStartUTC && value.PolicyVersion > 0 &&
		value.LimitBytes >= 0 && value.CommittedBytes >= 0 && value.ReservedBytes >= 0 && value.Version > 0 && value.Version < math.MaxInt64 &&
		(value.LimitBytes == 0 || value.CommittedBytes <= value.LimitBytes && value.ReservedBytes <= value.LimitBytes-value.CommittedBytes)
}

func scanTrafficAttemptProjection(scanner rowScanner) (trafficAttemptProjection, error) {
	var value trafficAttemptProjection
	var shareID sql.NullString
	if err := scanner.Scan(&value.ID, &shareID, &value.SourceType, &value.ResourceID, &value.OwnerUserID, &value.BlobID, &value.RuntimeInstanceID, &value.RuntimeFencingToken, &value.State, &value.CreatedAt, &value.WriteIntentAt, &value.FinalizedAt); err != nil {
		return trafficAttemptProjection{}, err
	}
	value.ShareTransferAttemptID = shareID.String
	return value, nil
}

func scanTrafficReservationProjection(scanner rowScanner) (trafficReservationProjection, error) {
	var value trafficReservationProjection
	err := scanner.Scan(&value.TrafficAttemptID, &value.PeriodStartUTC, &value.ReservedBytes, &value.ActualBytes, &value.SettlementState, &value.UpdatedAt)
	return value, err
}

func sameShareV2DownloadBlob(left, right ShareV2DownloadDescriptor) bool {
	return left.ResourceID == right.ResourceID && left.OwnerUserID == right.OwnerUserID && left.BlobID == right.BlobID && left.StorageKey == right.StorageKey && left.ArtifactID == right.ArtifactID && left.ArtifactIdentity == right.ArtifactIdentity && left.SizeBytes == right.SizeBytes && left.SHA256 == right.SHA256
}
