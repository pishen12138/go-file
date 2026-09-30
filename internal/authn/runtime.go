package authn

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"
)

const (
	defaultRuntimeLeaseDuration = 30 * time.Second
	defaultRuntimeHeartbeat     = 10 * time.Second
	runtimeIDAttempts           = 8
)

// RuntimeLease is the durable fence owned by one serving process. A lost
// heartbeat makes the lease unhealthy; callers must then reject new work.
type RuntimeLease struct {
	manager         *Manager
	instanceID      string
	fencingToken    int64
	leaseDuration   time.Duration
	heartbeatPeriod time.Duration
	stop            chan struct{}
	done            chan struct{}
	healthLost      chan struct{}
	healthLostOnce  sync.Once
	healthMu        sync.RWMutex
	healthy         bool
	closeOnce       sync.Once
	closeErr        error
}

// InstanceID returns the opaque durable runtime identity.
func (lease *RuntimeLease) InstanceID() string {
	if lease == nil {
		return ""
	}
	return lease.instanceID
}

// FencingToken returns the monotonically increasing database fence.
func (lease *RuntimeLease) FencingToken() int64 {
	if lease == nil {
		return 0
	}
	return lease.fencingToken
}

// Healthy reports whether this process still owns a live durable fence.
func (lease *RuntimeLease) Healthy() bool {
	if lease == nil {
		return false
	}
	lease.healthMu.RLock()
	defer lease.healthMu.RUnlock()
	return lease.healthy
}

// HealthLost is closed when the durable runtime fence becomes unhealthy.
func (lease *RuntimeLease) HealthLost() <-chan struct{} {
	if lease == nil {
		return nil
	}
	return lease.healthLost
}

func (lease *RuntimeLease) loseHealth() {
	lease.healthMu.Lock()
	lease.healthy = false
	lease.healthMu.Unlock()
	lease.healthLostOnce.Do(func() { close(lease.healthLost) })
}

// Close stops heartbeats and releases this runtime row. It is idempotent.
func (lease *RuntimeLease) Close() error {
	if lease == nil {
		return nil
	}
	lease.closeOnce.Do(func() {
		close(lease.stop)
		<-lease.done
		lease.manager.runtimeMu.Lock()
		defer lease.manager.runtimeMu.Unlock()
		lease.closeErr = lease.manager.releaseRuntime(context.Background(), lease)
		lease.loseHealth()
		if lease.manager.runtime == lease {
			lease.manager.runtime = nil
		}
	})
	return lease.closeErr
}

// RegisterRuntime creates the current runtime fence and reconciles a
// predecessor while the process-level database lease is held by the caller.
func (m *Manager) RegisterRuntime(ctx context.Context) (*RuntimeLease, error) {
	return m.registerRuntime(ctx, "", defaultRuntimeLeaseDuration)
}

func (m *Manager) registerRuntime(ctx context.Context, requestedID string, leaseDuration time.Duration) (*RuntimeLease, error) {
	if m == nil || m.db == nil {
		return nil, ErrInvalidOptions
	}
	if err := validateContext(ctx); err != nil {
		return nil, err
	}
	if leaseDuration <= 0 || leaseDuration > time.Hour {
		return nil, fmt.Errorf("%w: invalid runtime lease duration", ErrInvalidInput)
	}
	m.runtimeMu.Lock()
	defer m.runtimeMu.Unlock()
	if m.runtime != nil {
		return nil, ErrConflict
	}
	if requestedID != "" && !validOpaqueID(requestedID) {
		return nil, fmt.Errorf("%w: invalid runtime instance ID", ErrInvalidInput)
	}

	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()

	now := m.now()
	leaseExpires, ok := addRuntimeDuration(now, leaseDuration)
	if !ok {
		return nil, ErrInvalidInput
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return nil, err
	}
	if err := m.requireRuntimeSchemaTx(ctx, tx); err != nil {
		return nil, err
	}
	predecessor, err := m.runtimePredecessorTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	if predecessor == nil {
		if err := m.ensureNoUnclosedAttemptsTx(ctx, tx); err != nil {
			return nil, err
		}
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return nil, err
	}
	if predecessor != nil {
		if err := m.expireRuntimePredecessorTx(ctx, tx, predecessor, now); err != nil {
			return nil, err
		}
	}
	instanceID, err := m.uniqueRuntimeIDTx(ctx, tx, requestedID)
	if err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m6_runtime_instances
		(instance_id, current_marker, state, started_at, heartbeat_at, lease_expires_at, stopped_at, updated_at)
		VALUES (?, 1, 'active', ?, ?, ?, NULL, ?)`, instanceID, now.UnixMicro(), now.UnixMicro(), leaseExpires.UnixMicro(), now.UnixMicro())
	if err != nil {
		return nil, ErrInternal
	}
	fencingToken, err := result.LastInsertId()
	if err != nil || fencingToken <= 0 || fencingToken == math.MaxInt64 {
		return nil, ErrInternal
	}
	if predecessor != nil {
		if predecessor.FencingToken >= fencingToken {
			return nil, ErrAuditIntegrity
		}
		if err := m.reconcileAttemptsForRuntimeTx(ctx, tx, predecessor, fencingToken, now); err != nil {
			return nil, err
		}
		if err := m.ensureNoUnclosedAttemptsForRuntimeTx(ctx, tx, predecessor, fencingToken); err != nil {
			return nil, err
		}
	} else if err := m.ensureNoUnclosedAttemptsTx(ctx, tx); err != nil {
		return nil, err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, ErrInternal
	}

	lease := &RuntimeLease{
		manager: m, instanceID: instanceID, fencingToken: fencingToken,
		leaseDuration: leaseDuration, heartbeatPeriod: runtimeHeartbeatPeriod(leaseDuration),
		stop: make(chan struct{}), done: make(chan struct{}), healthLost: make(chan struct{}), healthy: true,
	}
	m.runtime = lease
	go lease.heartbeatLoop()
	return lease, nil
}

func (m *Manager) newRuntimeID() (string, error) {
	raw, err := m.randomBytes(shareV2TokenSize)
	if err != nil {
		return "", err
	}
	value := encodeOpaqueID(raw)
	if !validOpaqueID(value) {
		return "", ErrRandom
	}
	return value, nil
}

func (m *Manager) uniqueRuntimeIDTx(ctx context.Context, tx *sql.Tx, requestedID string) (string, error) {
	if requestedID != "" {
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_runtime_instances WHERE instance_id = ?`, requestedID).Scan(&count); err != nil {
			return "", ErrInternal
		}
		if count != 0 {
			return "", ErrConflict
		}
		return requestedID, nil
	}
	for attempt := 0; attempt < runtimeIDAttempts; attempt++ {
		instanceID, err := m.newRuntimeID()
		if err != nil {
			return "", err
		}
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_runtime_instances WHERE instance_id = ?`, instanceID).Scan(&count); err != nil {
			return "", ErrInternal
		}
		if count == 0 {
			return instanceID, nil
		}
	}
	return "", ErrRandom
}

func encodeOpaqueID(raw []byte) string {
	return base64RawURLEncode(raw)
}

func runtimeHeartbeatPeriod(duration time.Duration) time.Duration {
	period := duration / 3
	if period <= 0 {
		return defaultRuntimeHeartbeat
	}
	if period > defaultRuntimeHeartbeat {
		return defaultRuntimeHeartbeat
	}
	return period
}

func addRuntimeDuration(now time.Time, duration time.Duration) (time.Time, bool) {
	if now.IsZero() || duration <= 0 {
		return time.Time{}, false
	}
	deadline := now.Add(duration).UTC()
	return deadline, !deadline.IsZero() && deadline.UnixMicro() > now.UnixMicro()
}

func (lease *RuntimeLease) heartbeatLoop() {
	defer close(lease.done)
	ticker := time.NewTicker(lease.heartbeatPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-lease.stop:
			return
		case <-ticker.C:
			if err := lease.manager.heartbeatRuntime(context.Background(), lease); err != nil {
				lease.loseHealth()
				return
			}
		}
	}
}

func (m *Manager) heartbeatRuntime(ctx context.Context, lease *RuntimeLease) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if lease == nil || lease.manager != m || !lease.Healthy() {
		return ErrServiceUnavailable
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	deadline, ok := addRuntimeDuration(now, lease.leaseDuration)
	if !ok {
		return ErrServiceUnavailable
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return err
	}
	if err := m.requireRuntimeSchemaTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return err
	}
	var heartbeat, leaseExpires int64
	if err := tx.QueryRowContext(ctx, `SELECT heartbeat_at, lease_expires_at FROM m6_runtime_instances WHERE instance_id = ? AND fencing_token = ? AND current_marker = 1 AND state = 'active'`, lease.instanceID, lease.fencingToken).Scan(&heartbeat, &leaseExpires); err != nil {
		return ErrServiceUnavailable
	}
	nowMicros := now.UnixMicro()
	if nowMicros <= 0 || nowMicros < heartbeat || nowMicros >= leaseExpires {
		return ErrServiceUnavailable
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_runtime_instances SET heartbeat_at = ?, lease_expires_at = ?, updated_at = ? WHERE instance_id = ? AND fencing_token = ? AND current_marker = 1 AND state = 'active' AND heartbeat_at = ? AND lease_expires_at = ?`, nowMicros, deadline.UnixMicro(), nowMicros, lease.instanceID, lease.fencingToken, heartbeat, leaseExpires)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrServiceUnavailable
	}
	if err := tx.Commit(); err != nil {
		return ErrServiceUnavailable
	}
	return nil
}

func (m *Manager) releaseRuntime(ctx context.Context, lease *RuntimeLease) error {
	if m == nil || lease == nil || lease.manager != m {
		return ErrInvalidOptions
	}
	if ctx == nil {
		ctx = context.Background()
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
	if err := m.requireShareV2SchemaTx(ctx, tx); err != nil {
		return err
	}
	var heartbeat, leaseExpires int64
	if err := tx.QueryRowContext(ctx, `SELECT heartbeat_at, lease_expires_at FROM m6_runtime_instances WHERE instance_id = ? AND fencing_token = ? AND current_marker = 1 AND state = 'active'`, lease.instanceID, lease.fencingToken).Scan(&heartbeat, &leaseExpires); err == sql.ErrNoRows {
		return ErrServiceUnavailable
	} else if err != nil {
		return ErrInternal
	}
	nowMicros := now.UnixMicro()
	if nowMicros <= 0 || nowMicros < heartbeat || nowMicros >= leaseExpires {
		return ErrServiceUnavailable
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return err
	}
	var activeAttempts int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_transfer_attempts WHERE runtime_instance_id = ? AND runtime_fencing_token = ? AND state IN ('admitted', 'write_intent')`, lease.instanceID, lease.fencingToken).Scan(&activeAttempts); err != nil {
		return ErrInternal
	}
	if activeAttempts != 0 {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_runtime_instances SET current_marker = NULL, state = 'released', stopped_at = ?, updated_at = ? WHERE instance_id = ? AND fencing_token = ? AND current_marker = 1 AND state = 'active' AND heartbeat_at = ? AND lease_expires_at = ? AND lease_expires_at > ?`, nowMicros, nowMicros, lease.instanceID, lease.fencingToken, heartbeat, leaseExpires, nowMicros)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil {
		return ErrInternal
	} else if changed != 1 {
		return ErrServiceUnavailable
	}
	if err := tx.Commit(); err != nil {
		return ErrInternal
	}
	return nil
}

func (m *Manager) runtimePredecessorTx(ctx context.Context, tx *sql.Tx) (*runtimeInstanceProjection, error) {
	rows, err := tx.QueryContext(ctx, `SELECT fencing_token, instance_id, current_marker, state, started_at, heartbeat_at, lease_expires_at, stopped_at, updated_at FROM m6_runtime_instances ORDER BY fencing_token`)
	if err != nil {
		return nil, ErrInternal
	}
	var current *runtimeInstanceProjection
	for rows.Next() {
		value, scanErr := scanRuntimeInstanceProjection(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		if value.CurrentMarker.Valid {
			if current != nil {
				_ = rows.Close()
				return nil, ErrAuditIntegrity
			}
			copyValue := value
			current = &copyValue
		}
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return nil, ErrInternal
	}
	return current, nil
}

func (m *Manager) expireRuntimePredecessorTx(ctx context.Context, tx *sql.Tx, current *runtimeInstanceProjection, now time.Time) error {
	if current == nil || current.State != "active" || now.UnixMicro() < current.HeartbeatAt {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_runtime_instances SET current_marker = NULL, state = 'expired', stopped_at = ?, updated_at = ? WHERE fencing_token = ? AND instance_id = ? AND current_marker = 1 AND state = 'active' AND heartbeat_at = ? AND lease_expires_at = ?`, now.UnixMicro(), now.UnixMicro(), current.FencingToken, current.InstanceID, current.HeartbeatAt, current.LeaseExpiresAt)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) reconcileAttemptsForRuntimeTx(ctx context.Context, tx *sql.Tx, runtime *runtimeInstanceProjection, newFence int64, now time.Time) error {
	if runtime == nil || runtime.FencingToken <= 0 || runtime.FencingToken >= newFence {
		return ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, share_id, resource_id, owner_user_id, blob_id, response_size_bytes, blob_sha256, artifact_identity, admitted_share_version, runtime_instance_id, runtime_fencing_token, state, state_version, admission_expires_at, write_intent_at, created_at, finalized_at, updated_at FROM m6_transfer_attempts WHERE runtime_instance_id = ? AND runtime_fencing_token = ? AND runtime_fencing_token < ? ORDER BY id`, runtime.InstanceID, runtime.FencingToken, newFence)
	if err != nil {
		return ErrInternal
	}
	var attempts []transferAttemptProjection
	for rows.Next() {
		attempt, scanErr := scanTransferAttemptProjection(rows)
		if scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		attempts = append(attempts, attempt)
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return ErrInternal
	}
	trafficActive, err := trafficSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	var trafficCutover int64
	if trafficActive {
		if err := tx.QueryRowContext(ctx, `SELECT applied_at FROM schema_migrations WHERE version = 12 AND dirty = 0`).Scan(&trafficCutover); err != nil || trafficCutover <= 0 {
			return ErrAuditIntegrity
		}
	}
	for _, attempt := range attempts {
		hasTraffic := false
		if trafficActive {
			var count int64
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM traffic_attempts WHERE id = ? AND share_transfer_attempt_id = ?`, attempt.ID, attempt.ID).Scan(&count); err != nil {
				return ErrInternal
			}
			if count > 1 || count == 0 && attempt.CreatedAt >= trafficCutover {
				return ErrAuditIntegrity
			}
			hasTraffic = count == 1
		}
		switch attempt.State {
		case "admitted":
			if err := m.releaseAttemptReservationTx(ctx, tx, attempt.ShareID, now); err != nil {
				return err
			}
			result, err := tx.ExecContext(ctx, `UPDATE m6_transfer_attempts SET state = 'released_prewrite', state_version = 2, finalized_at = ?, updated_at = ? WHERE id = ? AND runtime_instance_id = ? AND runtime_fencing_token = ? AND runtime_fencing_token < ? AND state = 'admitted' AND state_version = 1`, now.UnixMicro(), now.UnixMicro(), attempt.ID, runtime.InstanceID, runtime.FencingToken, newFence)
			if err != nil {
				return ErrInternal
			}
			if changed, err := result.RowsAffected(); err != nil || changed != 1 {
				return ErrAuditIntegrity
			}
			if hasTraffic {
				reservation, err := scanTrafficReservationProjection(tx.QueryRowContext(ctx, `SELECT traffic_attempt_id, period_start_utc, reserved_bytes, actual_bytes, settlement_state, updated_at FROM traffic_attempt_reservations WHERE traffic_attempt_id = ?`, attempt.ID))
				if err != nil || reservation.SettlementState != "active" || reservation.ActualBytes != 0 {
					return ErrAuditIntegrity
				}
				bucket, present, err := m.readTransferBucketTx(ctx, tx, attempt.OwnerUserID, reservation.PeriodStartUTC)
				if err != nil || !present {
					return ErrAuditIntegrity
				}
				result, err = tx.ExecContext(ctx, `UPDATE transfer_buckets SET reserved_bytes = reserved_bytes - ?, version = version + 1 WHERE owner_user_id = ? AND period_start_utc = ? AND version = ? AND reserved_bytes >= ?`, reservation.ReservedBytes, attempt.OwnerUserID, reservation.PeriodStartUTC, bucket.Version, reservation.ReservedBytes)
				if err != nil {
					return ErrInternal
				}
				if changed, err := result.RowsAffected(); err != nil || changed != 1 {
					return ErrAuditIntegrity
				}
				result, err = tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'released_prewrite', finalized_at = ? WHERE id = ? AND share_transfer_attempt_id = ? AND state = 'admitted'`, now.UnixMicro(), attempt.ID, attempt.ID)
				if err != nil {
					return ErrInternal
				}
				if changed, err := result.RowsAffected(); err != nil || changed != 1 {
					return ErrAuditIntegrity
				}
				result, err = tx.ExecContext(ctx, `UPDATE traffic_attempt_reservations SET settlement_state = 'settled', updated_at = ? WHERE traffic_attempt_id = ? AND settlement_state = 'active' AND actual_bytes = 0`, now.UnixMicro(), attempt.ID)
				if err != nil {
					return ErrInternal
				}
				if changed, err := result.RowsAffected(); err != nil || changed != 1 {
					return ErrAuditIntegrity
				}
			}
		case "write_intent":
			result, err := tx.ExecContext(ctx, `UPDATE m6_transfer_attempts SET state = 'unknown', state_version = 3, finalized_at = ?, updated_at = ? WHERE id = ? AND runtime_instance_id = ? AND runtime_fencing_token = ? AND runtime_fencing_token < ? AND state = 'write_intent' AND state_version = 2`, now.UnixMicro(), now.UnixMicro(), attempt.ID, runtime.InstanceID, runtime.FencingToken, newFence)
			if err != nil {
				return ErrInternal
			}
			if changed, err := result.RowsAffected(); err != nil || changed != 1 {
				return ErrAuditIntegrity
			}
			if hasTraffic {
				result, err = tx.ExecContext(ctx, `UPDATE traffic_attempts SET state = 'unknown', finalized_at = ? WHERE id = ? AND share_transfer_attempt_id = ? AND state = 'write_intent'`, now.UnixMicro(), attempt.ID, attempt.ID)
				if err != nil {
					return ErrInternal
				}
				if changed, err := result.RowsAffected(); err != nil || changed != 1 {
					return ErrAuditIntegrity
				}
				result, err = tx.ExecContext(ctx, `UPDATE traffic_attempt_reservations SET settlement_state = 'unknown', updated_at = ? WHERE traffic_attempt_id = ? AND settlement_state = 'active' AND actual_bytes = 0`, now.UnixMicro(), attempt.ID)
				if err != nil {
					return ErrInternal
				}
				if changed, err := result.RowsAffected(); err != nil || changed != 1 {
					return ErrAuditIntegrity
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	return nil
}

func (m *Manager) releaseAttemptReservationTx(ctx context.Context, tx *sql.Tx, shareID int64, now time.Time) error {
	var version, reserved int64
	if err := tx.QueryRowContext(ctx, `SELECT version, reserved_downloads FROM m6_share_download_policies WHERE share_id = ?`, shareID).Scan(&version, &reserved); err != nil {
		return ErrAuditIntegrity
	}
	if version <= 0 || reserved <= 0 || version == math.MaxInt64 {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_share_download_policies SET reserved_downloads = reserved_downloads - 1, version = version + 1, updated_at = ? WHERE share_id = ? AND version = ? AND reserved_downloads > 0`, now.UnixMicro(), shareID, version)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) ensureNoUnclosedAttemptsTx(ctx context.Context, tx *sql.Tx) error {
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_transfer_attempts WHERE state IN ('admitted', 'write_intent')`).Scan(&count); err != nil {
		return ErrInternal
	}
	if count != 0 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) ensureNoUnclosedAttemptsForRuntimeTx(ctx context.Context, tx *sql.Tx, runtime *runtimeInstanceProjection, newFence int64) error {
	if runtime == nil || runtime.FencingToken <= 0 || runtime.FencingToken >= newFence {
		return ErrAuditIntegrity
	}
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_transfer_attempts WHERE runtime_instance_id = ? AND runtime_fencing_token = ? AND runtime_fencing_token < ? AND state IN ('admitted', 'write_intent')`, runtime.InstanceID, runtime.FencingToken, newFence).Scan(&count); err != nil {
		return ErrInternal
	}
	if count != 0 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyShareV2DurableRowsTx(ctx context.Context, tx *sql.Tx) error {
	shares := make(map[int64]shareV2Projection)
	rows, err := tx.QueryContext(ctx, `SELECT id, owner_user_id, creator_user_id, target_type, resource_id, folder_id, token_hmac, key_id, sharer_display_name_snapshot, expires_at, revoked_at, revocation_cause, version, created_at, updated_at FROM m6_shares ORDER BY id`)
	if err != nil {
		return ErrInternal
	}
	for rows.Next() {
		value, scanErr := scanShareV2Projection(rows)
		if scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		if _, exists := shares[value.ID]; exists {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		shares[value.ID] = value
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return ErrInternal
	}

	policies := make(map[int64]shareDownloadPolicyProjection)
	rows, err = tx.QueryContext(ctx, `SELECT share_id, max_downloads, consumed_downloads, reserved_downloads, version, updated_at FROM m6_share_download_policies ORDER BY share_id`)
	if err != nil {
		return ErrInternal
	}
	for rows.Next() {
		value, scanErr := scanShareDownloadPolicyProjection(rows)
		if scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		policies[value.ShareID] = value
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return ErrInternal
	}
	counters := make(map[int64]shareCounterProjection)
	rows, err = tx.QueryContext(ctx, `SELECT share_id, page_view_count, download_count, updated_at FROM m6_share_counters ORDER BY share_id`)
	if err != nil {
		return ErrInternal
	}
	for rows.Next() {
		value, scanErr := scanShareCounterProjection(rows)
		if scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		counters[value.ShareID] = value
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return ErrInternal
	}
	if len(shares) != len(policies) || len(shares) != len(counters) {
		return ErrAuditIntegrity
	}
	for shareID := range shares {
		if _, ok := policies[shareID]; !ok {
			return ErrAuditIntegrity
		}
		if _, ok := counters[shareID]; !ok {
			return ErrAuditIntegrity
		}
	}

	runtimeRows := make(map[string]runtimeInstanceProjection)
	rows, err = tx.QueryContext(ctx, `SELECT fencing_token, instance_id, current_marker, state, started_at, heartbeat_at, lease_expires_at, stopped_at, updated_at FROM m6_runtime_instances ORDER BY fencing_token`)
	if err != nil {
		return ErrInternal
	}
	current := 0
	for rows.Next() {
		value, scanErr := scanRuntimeInstanceProjection(rows)
		if scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		key := value.InstanceID + "\x00" + strconv.FormatInt(value.FencingToken, 10)
		if _, exists := runtimeRows[key]; exists {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		runtimeRows[key] = value
		if value.CurrentMarker.Valid {
			current++
		}
	}
	if err := rows.Close(); err != nil || rows.Err() != nil || current > 1 {
		return ErrAuditIntegrity
	}

	attempts := make(map[string]transferAttemptProjection)
	consumedByShare := make(map[int64]int64)
	reservedByShare := make(map[int64]int64)
	rows, err = tx.QueryContext(ctx, `SELECT id, share_id, resource_id, owner_user_id, blob_id, response_size_bytes, blob_sha256, artifact_identity, admitted_share_version, runtime_instance_id, runtime_fencing_token, state, state_version, admission_expires_at, write_intent_at, created_at, finalized_at, updated_at FROM m6_transfer_attempts ORDER BY id`)
	if err != nil {
		return ErrInternal
	}
	for rows.Next() {
		value, scanErr := scanTransferAttemptProjection(rows)
		if scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		if _, exists := attempts[value.ID]; exists {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		attempts[value.ID] = value
		if _, ok := shares[value.ShareID]; !ok {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		runtimeKey := value.RuntimeInstanceID + "\x00" + strconv.FormatInt(value.RuntimeFencingToken, 10)
		if _, ok := runtimeRows[runtimeKey]; !ok {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if (value.State == "admitted" || value.State == "write_intent") && runtimeRows[runtimeKey].State != "active" {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		switch value.State {
		case "admitted":
			reservedByShare[value.ShareID]++
		case "write_intent", "completed", "interrupted", "unknown":
			consumedByShare[value.ShareID]++
		}
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return ErrInternal
	}

	pageEvents := make(map[int64]int64)
	downloadEvents := make(map[int64]int64)
	eventAttempts := make(map[string]bool)
	rows, err = tx.QueryContext(ctx, `SELECT event_id, share_id, transfer_attempt_id, kind, occurred_at FROM m6_share_access_events ORDER BY event_id`)
	if err != nil {
		return ErrInternal
	}
	for rows.Next() {
		value, scanErr := scanShareAccessEventProjection(rows)
		if scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		if _, ok := shares[value.ShareID]; !ok {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		switch value.Kind {
		case "page_view":
			pageEvents[value.ShareID]++
		case "download":
			attempt, ok := attempts[value.TransferAttemptID]
			if !ok || attempt.ShareID != value.ShareID || !isConsumedAttemptState(attempt.State) || eventAttempts[value.TransferAttemptID] {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			eventAttempts[value.TransferAttemptID] = true
			downloadEvents[value.ShareID]++
		}
	}
	if err := rows.Close(); err != nil || rows.Err() != nil {
		return ErrInternal
	}
	for id, attempt := range attempts {
		if isConsumedAttemptState(attempt.State) != eventAttempts[id] {
			return ErrAuditIntegrity
		}
	}
	for shareID, policy := range policies {
		if policy.ReservedDownloads != reservedByShare[shareID] || policy.ConsumedDownloads != consumedByShare[shareID] || counters[shareID].DownloadCount != downloadEvents[shareID] || counters[shareID].PageViewCount != pageEvents[shareID] {
			return ErrAuditIntegrity
		}
	}
	if err := m.verifyTrafficRowsTx(ctx, tx, attempts); err != nil {
		return err
	}
	return nil
}

func (m *Manager) verifyTrafficRowsTx(ctx context.Context, tx *sql.Tx, shareAttempts map[string]transferAttemptProjection) error {
	active, err := trafficSchemaActiveTx(ctx, tx)
	if err != nil || !active {
		return err
	}
	for _, query := range []string{
		`SELECT 1 FROM traffic_attempts a LEFT JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id WHERE r.traffic_attempt_id IS NULL LIMIT 1`,
		`SELECT 1 FROM traffic_attempt_reservations r JOIN traffic_attempts a ON a.id = r.traffic_attempt_id LEFT JOIN transfer_buckets b ON b.owner_user_id = a.owner_user_id AND b.period_start_utc = r.period_start_utc WHERE b.owner_user_id IS NULL OR a.created_at < b.period_start_utc OR a.created_at >= b.period_end_utc OR r.updated_at < a.created_at LIMIT 1`,
		`SELECT 1 FROM traffic_attempt_reservations r JOIN traffic_attempts a ON a.id = r.traffic_attempt_id WHERE (a.state IN ('admitted', 'write_intent') AND r.settlement_state <> 'active') OR (a.state IN ('released_prewrite', 'completed', 'interrupted') AND r.settlement_state <> 'settled') OR (a.state = 'unknown' AND r.settlement_state <> 'unknown') OR (a.state = 'released_prewrite' AND r.actual_bytes <> 0) LIMIT 1`,
		`SELECT 1 FROM traffic_attempts a JOIN m6_transfer_attempts s ON s.id = a.share_transfer_attempt_id WHERE a.source_type <> 'share_download' OR a.id <> s.id OR a.resource_id <> s.resource_id OR a.owner_user_id <> s.owner_user_id OR a.content_blob_id <> s.blob_id OR a.runtime_instance_id <> s.runtime_instance_id OR a.runtime_fencing_token <> s.runtime_fencing_token OR a.created_at <> s.created_at OR a.state <> s.state OR COALESCE(a.write_intent_at, -1) <> COALESCE(s.write_intent_at, -1) OR COALESCE(a.finalized_at, -1) <> COALESCE(s.finalized_at, -1) LIMIT 1`,
		`SELECT 1 FROM traffic_attempts a JOIN m6_transfer_attempts s ON s.id = a.share_transfer_attempt_id JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id WHERE r.reserved_bytes <> s.response_size_bytes LIMIT 1`,
		`SELECT 1 FROM transfer_buckets b WHERE b.committed_bytes <> (SELECT COALESCE(SUM(r.actual_bytes), 0) FROM traffic_attempt_reservations r JOIN traffic_attempts a ON a.id = r.traffic_attempt_id WHERE a.owner_user_id = b.owner_user_id AND r.period_start_utc = b.period_start_utc AND r.settlement_state = 'settled') OR b.reserved_bytes <> (SELECT COALESCE(SUM(r.reserved_bytes), 0) FROM traffic_attempt_reservations r JOIN traffic_attempts a ON a.id = r.traffic_attempt_id WHERE a.owner_user_id = b.owner_user_id AND r.period_start_utc = b.period_start_utc AND r.settlement_state IN ('active', 'unknown')) LIMIT 1`,
	} {
		var marker int64
		err := tx.QueryRowContext(ctx, query).Scan(&marker)
		if err == nil {
			return ErrAuditIntegrity
		}
		if err != sql.ErrNoRows {
			return ErrInternal
		}
	}
	var cutover int64
	if err := tx.QueryRowContext(ctx, `SELECT applied_at FROM schema_migrations WHERE version = 12 AND dirty = 0`).Scan(&cutover); err != nil || cutover <= 0 {
		return ErrAuditIntegrity
	}
	for id, attempt := range shareAttempts {
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM traffic_attempts WHERE id = ? AND share_transfer_attempt_id = ?`, id, id).Scan(&count); err != nil {
			return ErrInternal
		}
		if count > 1 || attempt.CreatedAt >= cutover && count != 1 || attempt.CreatedAt < cutover && count != 0 {
			return ErrAuditIntegrity
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT owner_user_id, period_start_utc, period_end_utc, policy_version, limit_bytes, committed_bytes, reserved_bytes, version FROM transfer_buckets`)
	if err != nil {
		return ErrInternal
	}
	defer rows.Close()
	for rows.Next() {
		var bucket transferBucketProjection
		if err := rows.Scan(&bucket.OwnerUserID, &bucket.PeriodStartUTC, &bucket.PeriodEndUTC, &bucket.PolicyVersion, &bucket.LimitBytes, &bucket.CommittedBytes, &bucket.ReservedBytes, &bucket.Version); err != nil {
			return ErrInternal
		}
		wantStart, wantEnd := trafficMonth(time.UnixMicro(bucket.PeriodStartUTC))
		if !validTransferBucket(bucket) || bucket.PeriodStartUTC != wantStart || bucket.PeriodEndUTC != wantEnd {
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		return ErrInternal
	}
	return nil
}

func isConsumedAttemptState(state string) bool {
	switch state {
	case "write_intent", "completed", "interrupted", "unknown":
		return true
	default:
		return false
	}
}
