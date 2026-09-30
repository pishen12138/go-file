package authn

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"
)

const (
	trafficSourcePublication   = "publication_download"
	trafficSourceAuthenticated = "authenticated_download"
	trafficSourceShareThumb    = "share_thumbnail"
	trafficCommitReadback      = 5 * time.Second
)

type trafficDownloadSnapshot struct {
	attempt     trafficAttemptProjection
	reservation trafficReservationProjection
	bucket      transferBucketProjection
}

// ReconcileTraffic closes non-Share attempts left by an older runtime fence.
// Share attempts remain owned by the existing runtime takeover reconciler.
func (m *Manager) ReconcileTraffic(ctx context.Context) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	active, err := trafficSchemaActiveTx(ctx, m.db)
	if err != nil || !active {
		return err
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
	now := m.now().UnixMicro()
	if !m.runtimeCurrentTx(ctx, tx, lease, now) {
		return ErrServiceUnavailable
	}
	if err := m.reconcileStaleTrafficTx(ctx, tx, lease, now); err != nil {
		return err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		lease.loseHealth()
		return ErrServiceUnavailable
	}
	return nil
}

// AdmitPublicDownload revalidates publication visibility and reserves the
// complete original response. Before v12 it is a read-only compatibility step.
func (m *Manager) AdmitPublicDownload(ctx context.Context, publicID string, expected PublicDownloadDescriptor) (PublicDownloadDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if !validPublicDownloadDescriptor(expected) || expected.PublicID != publicID {
		return PublicDownloadDescriptor{}, ErrInvalidInput
	}
	active, err := trafficSchemaActiveTx(ctx, m.db)
	if err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if !active {
		current, err := m.ResolvePublicDownload(ctx, publicID)
		if err != nil {
			return PublicDownloadDescriptor{}, err
		}
		if !samePublicDownloadIdentity(expected, current) {
			return PublicDownloadDescriptor{}, ErrAuditIntegrity
		}
		return current, nil
	}
	lease, ok := m.currentHealthyRuntime()
	if !ok {
		return PublicDownloadDescriptor{}, ErrServiceUnavailable
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return PublicDownloadDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := requirePublicationSchemaTx(ctx, tx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyAuditPresence(ctx, tx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	row, err := m.readVisiblePublicPublicationTx(ctx, tx, publicID, true)
	if err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyCurrentPublicationAuditTx(ctx, tx, row.publicationID); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyCurrentPublicResourceTx(ctx, tx, row.publicationID); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if !samePublicDownloadIdentity(expected, row.descriptor) {
		return PublicDownloadDescriptor{}, ErrAuditIntegrity
	}
	row.descriptor.Bandwidth, err = m.downloadBandwidthPolicyTx(ctx, tx, row.descriptor.OwnerUserID)
	if err != nil {
		return PublicDownloadDescriptor{}, err
	}
	attemptID, err := m.admitTrafficDownloadTx(ctx, tx, lease, trafficSourcePublication, row.descriptor.ResourceID, row.descriptor.OwnerUserID, row.descriptor.BlobID, row.descriptor.SizeBytes)
	if err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.commitTrafficMutation(ctx, tx, lease, attemptID, "admitted", ""); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	row.descriptor.TrafficAttemptID = attemptID
	return row.descriptor, nil
}

// AdmitResourceDownload authorizes the caller and reserves traffic against the
// Resource owner, including when the caller is an administrator.
func (m *Manager) AdmitResourceDownload(ctx context.Context, actor Actor, resourceID int64) (ResourceDownloadDescriptor, error) {
	return m.admitResourceDownload(ctx, actor, resourceID, false)
}

func (m *Manager) AdmitResourcePreview(ctx context.Context, actor Actor, resourceID int64) (ResourceDownloadDescriptor, error) {
	return m.admitResourceDownload(ctx, actor, resourceID, true)
}

func (m *Manager) admitResourceDownload(ctx context.Context, actor Actor, resourceID int64, preview bool) (ResourceDownloadDescriptor, error) {
	if err := validateContext(ctx); err != nil {
		return ResourceDownloadDescriptor{}, err
	}
	if resourceID <= 0 {
		return ResourceDownloadDescriptor{}, ErrInvalidInput
	}
	active, err := trafficSchemaActiveTx(ctx, m.db)
	if err != nil {
		return ResourceDownloadDescriptor{}, err
	}
	if !active {
		if preview {
			return ResourceDownloadDescriptor{}, ErrNotFound
		}
		resource, err := m.GetResource(ctx, actor, resourceID)
		return ResourceDownloadDescriptor{Resource: resource}, err
	}
	lease, ok := m.currentHealthyRuntime()
	if !ok {
		return ResourceDownloadDescriptor{}, ErrServiceUnavailable
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ResourceDownloadDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return ResourceDownloadDescriptor{}, err
	}
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return ResourceDownloadDescriptor{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	resource, err := m.resourceTx(ctx, tx, resourceID, validated.UserID, validated.Role == RoleAdmin, true)
	if err != nil {
		return ResourceDownloadDescriptor{}, err
	}
	content, err := m.readResourceV2ProjectionTx(ctx, tx, resource.ID, resource.OwnerID, true)
	if err != nil || content.State != ResourceStatusActive || content.RecycledAt.Valid || content.SizeBytes != resource.Size {
		return ResourceDownloadDescriptor{}, ErrAuditIntegrity
	}
	descriptor := ResourceDownloadDescriptor{Resource: resource, BlobID: content.BlobID}
	if preview {
		descriptor.InlineMIME, err = m.resourceInlineMIMETx(ctx, tx, resource.ID, resource.OwnerID)
		if err != nil {
			return ResourceDownloadDescriptor{}, err
		}
		if descriptor.InlineMIME == "" {
			return ResourceDownloadDescriptor{}, ErrNotFound
		}
	}
	descriptor.Bandwidth, err = m.downloadBandwidthPolicyTx(ctx, tx, resource.OwnerID)
	if err != nil {
		return ResourceDownloadDescriptor{}, err
	}
	attemptID, err := m.admitTrafficDownloadTx(ctx, tx, lease, trafficSourceAuthenticated, resource.ID, resource.OwnerID, descriptor.BlobID, resource.Size)
	if err != nil {
		return ResourceDownloadDescriptor{}, err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return ResourceDownloadDescriptor{}, err
	}
	if err := m.commitTrafficMutation(ctx, tx, lease, attemptID, "admitted", ""); err != nil {
		return ResourceDownloadDescriptor{}, err
	}
	descriptor.TrafficAttemptID = attemptID
	return descriptor, nil
}

func (m *Manager) resourceInlineMIMETx(ctx context.Context, tx *sql.Tx, resourceID, ownerID int64) (string, error) {
	projection, err := m.readResourceProjectionTx(ctx, tx, resourceID)
	if err != nil {
		return "", err
	}
	if projection.OwnerID != ownerID {
		return "", ErrAuditIntegrity
	}
	if err := verifyContentAuthorityBlobTx(ctx, tx, projection, m); err != nil {
		return "", err
	}
	var detected sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT detected_mime FROM m4_blobs WHERE id = ? AND owner_user_id = ? AND state = 'accounted'`, resourceID, ownerID).Scan(&detected); err != nil {
		return "", ErrAuditIntegrity
	}
	return m.publicInlineMIMETx(ctx, tx, resourceID, ownerID, detected)
}

func (m *Manager) admitTrafficDownloadTx(ctx context.Context, tx *sql.Tx, lease *RuntimeLease, source string, resourceID, ownerID, blobID, size int64) (string, error) {
	now := m.now().UnixMicro()
	if source != trafficSourcePublication && source != trafficSourceAuthenticated && source != trafficSourceShareThumb || resourceID <= 0 || ownerID <= 0 || blobID <= 0 || size < 0 || now <= 0 || !m.runtimeCurrentTx(ctx, tx, lease, now) {
		return "", ErrServiceUnavailable
	}
	if err := m.reconcileStaleTrafficTx(ctx, tx, lease, now); err != nil {
		return "", err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return "", err
	}
	periodStart, periodEnd := trafficMonth(time.UnixMicro(now))
	bucket, present, err := m.readTransferBucketTx(ctx, tx, ownerID, periodStart)
	if err != nil {
		return "", err
	}
	if !present {
		policy, err := m.effectivePolicyTx(ctx, tx, ownerID)
		if err != nil {
			return "", err
		}
		bucket = transferBucketProjection{OwnerUserID: ownerID, PeriodStartUTC: periodStart, PeriodEndUTC: periodEnd, PolicyVersion: storagePolicyVersion(policy), LimitBytes: policy.NumericLimits.MonthlyEgressBytes, Version: 1}
		if _, err := tx.ExecContext(ctx, `INSERT INTO transfer_buckets (owner_user_id, period_start_utc, period_end_utc, policy_version, limit_bytes, committed_bytes, reserved_bytes, version) VALUES (?, ?, ?, ?, ?, 0, 0, 1)`, ownerID, periodStart, periodEnd, bucket.PolicyVersion, bucket.LimitBytes); err != nil {
			return "", ErrInternal
		}
	} else if bucket.PeriodEndUTC != periodEnd {
		return "", ErrAuditIntegrity
	}
	if bucket.Version >= math.MaxInt64-1 || size > math.MaxInt64-bucket.ReservedBytes {
		return "", ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE transfer_buckets SET reserved_bytes = reserved_bytes + ?, version = version + 1 WHERE owner_user_id = ? AND period_start_utc = ? AND version = ? AND (limit_bytes = 0 OR ? <= limit_bytes - committed_bytes - reserved_bytes)`, size, ownerID, periodStart, bucket.Version, size)
	if err != nil {
		return "", ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil {
		return "", ErrInternal
	} else if changed != 1 {
		return "", ErrTrafficQuotaExceeded
	}
	attemptID, err := m.unusedTrafficAttemptIDTx(ctx, tx)
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO traffic_attempts (id, share_transfer_attempt_id, source_type, resource_id, owner_user_id, content_blob_id, runtime_instance_id, runtime_fencing_token, state, created_at, write_intent_at, finalized_at) VALUES (?, NULL, ?, ?, ?, ?, ?, ?, 'admitted', ?, NULL, NULL)`, attemptID, source, resourceID, ownerID, blobID, lease.instanceID, lease.fencingToken, now); err != nil {
		return "", ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO traffic_attempt_reservations (traffic_attempt_id, period_start_utc, reserved_bytes, actual_bytes, settlement_state, updated_at) VALUES (?, ?, ?, 0, 'active', ?)`, attemptID, periodStart, size, now); err != nil {
		return "", ErrInternal
	}
	return attemptID, nil
}

func (m *Manager) reconcileStaleTrafficTx(ctx context.Context, tx *sql.Tx, lease *RuntimeLease, now int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT a.id, a.share_transfer_attempt_id, a.source_type, a.resource_id, a.owner_user_id, a.content_blob_id, a.runtime_instance_id, a.runtime_fencing_token, a.state, a.created_at, a.write_intent_at, a.finalized_at, r.traffic_attempt_id, r.period_start_utc, r.reserved_bytes, r.actual_bytes, r.settlement_state, r.updated_at FROM traffic_attempts a JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id WHERE a.share_transfer_attempt_id IS NULL AND a.runtime_fencing_token < ? AND a.state IN ('admitted', 'write_intent') ORDER BY a.id`, lease.fencingToken)
	if err != nil {
		return ErrInternal
	}
	var stale []trafficDownloadSnapshot
	for rows.Next() {
		var snapshot trafficDownloadSnapshot
		var shareID sql.NullString
		if err := rows.Scan(&snapshot.attempt.ID, &shareID, &snapshot.attempt.SourceType, &snapshot.attempt.ResourceID, &snapshot.attempt.OwnerUserID, &snapshot.attempt.BlobID, &snapshot.attempt.RuntimeInstanceID, &snapshot.attempt.RuntimeFencingToken, &snapshot.attempt.State, &snapshot.attempt.CreatedAt, &snapshot.attempt.WriteIntentAt, &snapshot.attempt.FinalizedAt, &snapshot.reservation.TrafficAttemptID, &snapshot.reservation.PeriodStartUTC, &snapshot.reservation.ReservedBytes, &snapshot.reservation.ActualBytes, &snapshot.reservation.SettlementState, &snapshot.reservation.UpdatedAt); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		if shareID.Valid || snapshot.attempt.ID != snapshot.reservation.TrafficAttemptID || snapshot.attempt.SourceType != trafficSourcePublication && snapshot.attempt.SourceType != trafficSourceAuthenticated && snapshot.attempt.SourceType != trafficSourceShareThumb || snapshot.reservation.SettlementState != "active" || snapshot.reservation.ActualBytes != 0 || snapshot.attempt.CreatedAt <= 0 || now < snapshot.attempt.CreatedAt {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		stale = append(stale, snapshot)
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return ErrInternal
	}
	for _, snapshot := range stale {
		if snapshot.attempt.State == "admitted" {
			bucket, present, err := m.readTransferBucketTx(ctx, tx, snapshot.attempt.OwnerUserID, snapshot.reservation.PeriodStartUTC)
			if err != nil || !present {
				return ErrAuditIntegrity
			}
			snapshot.bucket = bucket
			if err := releaseTrafficDownloadTx(ctx, tx, snapshot, now); err != nil {
				return err
			}
			continue
		}
		result, err := tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'unknown', finalized_at = ? WHERE id = ? AND state = 'write_intent'`, now, snapshot.attempt.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		result, err = tx.ExecContext(ctx, `UPDATE traffic_attempt_reservations SET settlement_state = 'unknown', updated_at = ? WHERE traffic_attempt_id = ? AND settlement_state = 'active' AND actual_bytes = 0`, now, snapshot.attempt.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) unusedTrafficAttemptIDTx(ctx context.Context, tx *sql.Tx) (string, error) {
	for attempt := 0; attempt < publicationIDAttempts; attempt++ {
		id, err := m.unusedTransferAttemptIDTx(ctx, tx)
		if err != nil {
			return "", err
		}
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publication_access_events WHERE event_id = ?`, id).Scan(&count); err != nil {
			return "", ErrInternal
		}
		if count == 0 {
			return id, nil
		}
	}
	return "", ErrRandom
}

func (m *Manager) CommitResourceDownload(ctx context.Context, actor Actor, expected ResourceDownloadDescriptor) error {
	if expected.TrafficAttemptID == "" {
		return nil
	}
	if err := validateContext(ctx); err != nil {
		return err
	}
	if !validOpaqueID(expected.TrafficAttemptID) || expected.ID <= 0 || expected.OwnerID <= 0 || expected.BlobID <= 0 || expected.Size < 0 {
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
	snapshot, err := m.readTrafficDownloadTx(ctx, tx, expected.TrafficAttemptID)
	if err != nil {
		return err
	}
	if snapshot.attempt.SourceType != trafficSourceAuthenticated || snapshot.attempt.ShareTransferAttemptID != "" || snapshot.attempt.State != "admitted" || snapshot.attempt.ResourceID != expected.ID || snapshot.attempt.OwnerUserID != expected.OwnerID || snapshot.attempt.BlobID != expected.BlobID || snapshot.reservation.ReservedBytes != expected.Size {
		return ErrAuditIntegrity
	}
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	resource, err := m.resourceTx(ctx, tx, expected.ID, validated.UserID, validated.Role == RoleAdmin, true)
	if err != nil {
		return err
	}
	content, err := m.readResourceV2ProjectionTx(ctx, tx, resource.ID, resource.OwnerID, true)
	if err != nil || content.State != ResourceStatusActive || content.RecycledAt.Valid {
		return ErrNotFound
	}
	descriptor := ResourceDownloadDescriptor{Resource: resource, BlobID: content.BlobID}
	if !sameResourceDownloadIdentity(expected, descriptor) {
		return ErrAuditIntegrity
	}
	if expected.InlineMIME != "" {
		currentMIME, err := m.resourceInlineMIMETx(ctx, tx, resource.ID, resource.OwnerID)
		if err != nil {
			return err
		}
		if currentMIME == "" || currentMIME != expected.InlineMIME {
			return ErrAuditIntegrity
		}
	}
	now := m.now().UnixMicro()
	if snapshot.attempt.RuntimeInstanceID != lease.instanceID || snapshot.attempt.RuntimeFencingToken != lease.fencingToken || !m.runtimeCurrentTx(ctx, tx, lease, now) {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'write_intent', write_intent_at = ? WHERE id = ? AND state = 'admitted'`, now, expected.TrafficAttemptID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return err
	}
	return m.commitTrafficMutation(ctx, tx, lease, expected.TrafficAttemptID, "write_intent", "admitted")
}

func (m *Manager) ReleaseTrafficDownload(ctx context.Context, attemptID string) error {
	if attemptID == "" {
		return nil
	}
	return m.mutateTrafficDownload(ctx, attemptID, "released_prewrite", 0)
}

func (m *Manager) SettleTrafficDownload(ctx context.Context, attemptID, outcome string, actualBytes int64) error {
	if attemptID == "" {
		return nil
	}
	if outcome != ShareV2TransferCompleted && outcome != ShareV2TransferInterrupted || actualBytes < 0 {
		return ErrInvalidInput
	}
	return m.mutateTrafficDownload(ctx, attemptID, outcome, actualBytes)
}

func (m *Manager) mutateTrafficDownload(ctx context.Context, attemptID, targetState string, actualBytes int64) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if !validOpaqueID(attemptID) {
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
	snapshot, err := m.readTrafficDownloadTx(ctx, tx, attemptID)
	if err != nil {
		return err
	}
	if snapshot.attempt.ShareTransferAttemptID != "" || snapshot.attempt.SourceType != trafficSourcePublication && snapshot.attempt.SourceType != trafficSourceAuthenticated && snapshot.attempt.SourceType != trafficSourceShareThumb {
		return ErrConflict
	}
	now := m.now().UnixMicro()
	if snapshot.attempt.RuntimeInstanceID != lease.instanceID || snapshot.attempt.RuntimeFencingToken != lease.fencingToken || !m.runtimeCurrentTx(ctx, tx, lease, now) {
		return ErrConflict
	}
	if targetState == "released_prewrite" {
		if snapshot.attempt.State == targetState {
			return nil
		}
		if snapshot.attempt.State != "admitted" {
			return ErrConflict
		}
		if err := releaseTrafficDownloadTx(ctx, tx, snapshot, now); err != nil {
			return err
		}
	} else {
		if snapshot.attempt.State != "write_intent" || actualBytes > snapshot.reservation.ReservedBytes || actualBytes > math.MaxInt64-snapshot.bucket.CommittedBytes {
			return ErrInvalidInput
		}
		result, err := tx.ExecContext(ctx, `UPDATE transfer_buckets SET committed_bytes = committed_bytes + ?, reserved_bytes = reserved_bytes - ?, version = version + 1 WHERE owner_user_id = ? AND period_start_utc = ? AND version = ? AND reserved_bytes >= ?`, actualBytes, snapshot.reservation.ReservedBytes, snapshot.attempt.OwnerUserID, snapshot.reservation.PeriodStartUTC, snapshot.bucket.Version, snapshot.reservation.ReservedBytes)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		result, err = tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = ?, finalized_at = ? WHERE id = ? AND state = 'write_intent'`, targetState, now, attemptID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		result, err = tx.ExecContext(ctx, `UPDATE traffic_attempt_reservations SET actual_bytes = ?, settlement_state = 'settled', updated_at = ? WHERE traffic_attempt_id = ? AND settlement_state = 'active' AND actual_bytes = 0`, actualBytes, now, attemptID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return err
	}
	return m.commitTrafficMutation(ctx, tx, lease, attemptID, targetState, snapshot.attempt.State)
}

func (m *Manager) commitAdmittedPublicDownload(ctx context.Context, publicID string, expected PublicDownloadDescriptor) (PublicDownloadDescriptor, error) {
	lease, ok := m.currentHealthyRuntime()
	if !ok {
		return PublicDownloadDescriptor{}, ErrServiceUnavailable
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return PublicDownloadDescriptor{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	snapshot, err := m.readTrafficDownloadTx(ctx, tx, expected.TrafficAttemptID)
	if err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if snapshot.attempt.SourceType != trafficSourcePublication || snapshot.attempt.State != "admitted" || snapshot.attempt.ResourceID != expected.ResourceID || snapshot.attempt.OwnerUserID != expected.OwnerUserID || snapshot.attempt.BlobID != expected.BlobID || snapshot.reservation.ReservedBytes != expected.SizeBytes {
		return PublicDownloadDescriptor{}, ErrAuditIntegrity
	}
	now := m.now().UnixMicro()
	if snapshot.attempt.RuntimeInstanceID != lease.instanceID || snapshot.attempt.RuntimeFencingToken != lease.fencingToken || !m.runtimeCurrentTx(ctx, tx, lease, now) {
		return PublicDownloadDescriptor{}, ErrConflict
	}
	row, err := m.readVisiblePublicPublicationTx(ctx, tx, publicID, true)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			if releaseErr := releaseTrafficDownloadTx(ctx, tx, snapshot, now); releaseErr != nil {
				return PublicDownloadDescriptor{}, releaseErr
			}
			if verifyErr := m.verifyShareV2DurableRowsTx(ctx, tx); verifyErr != nil {
				return PublicDownloadDescriptor{}, verifyErr
			}
			if commitErr := m.commitTrafficMutation(ctx, tx, lease, expected.TrafficAttemptID, "released_prewrite", "admitted"); commitErr != nil {
				return PublicDownloadDescriptor{}, commitErr
			}
		}
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyCurrentPublicationAuditTx(ctx, tx, row.publicationID); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyCurrentPublicResourceTx(ctx, tx, row.publicationID); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if !samePublicDownloadIdentity(expected, row.descriptor) {
		return PublicDownloadDescriptor{}, ErrAuditIntegrity
	}
	row.descriptor.Bandwidth, err = m.downloadBandwidthPolicyTx(ctx, tx, row.descriptor.OwnerUserID)
	if err != nil {
		return PublicDownloadDescriptor{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'write_intent', write_intent_at = ? WHERE id = ? AND state = 'admitted'`, now, expected.TrafficAttemptID)
	if err != nil {
		return PublicDownloadDescriptor{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return PublicDownloadDescriptor{}, ErrAuditIntegrity
	}
	if err := m.recordPublicationAccessTx(ctx, tx, expected.TrafficAttemptID, row.publicationID, "download"); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	if err := m.commitTrafficMutation(ctx, tx, lease, expected.TrafficAttemptID, "write_intent", "admitted"); err != nil {
		return PublicDownloadDescriptor{}, err
	}
	row.descriptor.TrafficAttemptID = expected.TrafficAttemptID
	return row.descriptor, nil
}

func (m *Manager) readTrafficDownloadTx(ctx context.Context, tx *sql.Tx, attemptID string) (trafficDownloadSnapshot, error) {
	attempt, err := scanTrafficAttemptProjection(tx.QueryRowContext(ctx, `SELECT id, share_transfer_attempt_id, source_type, resource_id, owner_user_id, content_blob_id, runtime_instance_id, runtime_fencing_token, state, created_at, write_intent_at, finalized_at FROM traffic_attempts WHERE id = ?`, attemptID))
	if err == sql.ErrNoRows {
		return trafficDownloadSnapshot{}, ErrNotFound
	}
	if err != nil {
		return trafficDownloadSnapshot{}, ErrInternal
	}
	reservation, err := scanTrafficReservationProjection(tx.QueryRowContext(ctx, `SELECT traffic_attempt_id, period_start_utc, reserved_bytes, actual_bytes, settlement_state, updated_at FROM traffic_attempt_reservations WHERE traffic_attempt_id = ?`, attemptID))
	if err != nil {
		return trafficDownloadSnapshot{}, ErrAuditIntegrity
	}
	bucket, present, err := m.readTransferBucketTx(ctx, tx, attempt.OwnerUserID, reservation.PeriodStartUTC)
	if err != nil || !present {
		return trafficDownloadSnapshot{}, ErrAuditIntegrity
	}
	return trafficDownloadSnapshot{attempt: attempt, reservation: reservation, bucket: bucket}, nil
}

func releaseTrafficDownloadTx(ctx context.Context, tx *sql.Tx, snapshot trafficDownloadSnapshot, now int64) error {
	result, err := tx.ExecContext(ctx, `UPDATE transfer_buckets SET reserved_bytes = reserved_bytes - ?, version = version + 1 WHERE owner_user_id = ? AND period_start_utc = ? AND version = ? AND reserved_bytes >= ?`, snapshot.reservation.ReservedBytes, snapshot.attempt.OwnerUserID, snapshot.reservation.PeriodStartUTC, snapshot.bucket.Version, snapshot.reservation.ReservedBytes)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	result, err = tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'released_prewrite', finalized_at = ? WHERE id = ? AND state = 'admitted'`, now, snapshot.attempt.ID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	result, err = tx.ExecContext(ctx, `UPDATE traffic_attempt_reservations SET settlement_state = 'settled', updated_at = ? WHERE traffic_attempt_id = ? AND settlement_state = 'active' AND actual_bytes = 0`, now, snapshot.attempt.ID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) commitTrafficMutation(ctx context.Context, tx *sql.Tx, lease *RuntimeLease, attemptID, committedState, rolledBackState string) error {
	if err := tx.Commit(); err == nil {
		return nil
	}
	readbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), trafficCommitReadback)
	defer cancel()
	var state string
	err := m.db.QueryRowContext(readbackCtx, `SELECT state FROM traffic_attempts WHERE id = ?`, attemptID).Scan(&state)
	if err == nil && state == committedState {
		return nil
	}
	if state == rolledBackState || rolledBackState == "" && err == sql.ErrNoRows {
		return ErrInternal
	}
	lease.loseHealth()
	return ErrServiceUnavailable
}

func samePublicDownloadIdentity(left, right PublicDownloadDescriptor) bool {
	return left.PublicID == right.PublicID && sameStoredPublicBlob(left, right)
}

func sameResourceDownloadIdentity(left, right ResourceDownloadDescriptor) bool {
	return left.ID == right.ID && left.OwnerID == right.OwnerID && left.BlobID == right.BlobID && left.OriginalFilename == right.OriginalFilename && left.Size == right.Size && left.SHA256 == right.SHA256 && left.StorageKey == right.StorageKey && left.ArtifactID == right.ArtifactID && left.ArtifactIdentity == right.ArtifactIdentity
}
