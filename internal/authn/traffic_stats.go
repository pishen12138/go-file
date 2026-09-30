package authn

import (
	"context"
	"database/sql"
	"time"
)

type StorageStats struct {
	CommittedBytes int64 `json:"committed_bytes"`
	ReservedBytes  int64 `json:"reserved_bytes"`
	LimitBytes     int64 `json:"limit_bytes"`
	CommittedCount int64 `json:"committed_count"`
	ReservedCount  int64 `json:"reserved_count"`
	LimitCount     int64 `json:"limit_count"`
}

type MonthlyEgressStats struct {
	PeriodStartUTC time.Time `json:"period_start_utc"`
	PeriodEndUTC   time.Time `json:"period_end_utc"`
	CommittedBytes int64     `json:"committed_bytes"`
	ReservedBytes  int64     `json:"reserved_bytes"`
	LimitBytes     int64     `json:"limit_bytes"`
}

type MyStats struct {
	Storage                       StorageStats       `json:"storage"`
	MonthlyEgress                 MonthlyEgressStats `json:"monthly_egress"`
	EffectiveDownloadBandwidthBPS int64              `json:"effective_download_bandwidth_bps"`
}

type AdminStorageStats struct {
	CommittedBytes int64 `json:"committed_bytes"`
	ReservedBytes  int64 `json:"reserved_bytes"`
	CommittedCount int64 `json:"committed_count"`
	ReservedCount  int64 `json:"reserved_count"`
}

type AdminMonthlyEgressStats struct {
	PeriodStartUTC time.Time `json:"period_start_utc"`
	PeriodEndUTC   time.Time `json:"period_end_utc"`
	CommittedBytes int64     `json:"committed_bytes"`
	ReservedBytes  int64     `json:"reserved_bytes"`
}

type AdminStats struct {
	Storage       AdminStorageStats       `json:"storage"`
	MonthlyEgress AdminMonthlyEgressStats `json:"monthly_egress"`
}

func (m *Manager) GetMyStats(ctx context.Context, actor Actor) (MyStats, error) {
	if err := validateContext(ctx); err != nil {
		return MyStats{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return MyStats{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return MyStats{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if active, err := trafficSchemaActiveTx(ctx, tx); err != nil {
		return MyStats{}, err
	} else if !active {
		return MyStats{}, ErrServiceUnavailable
	}
	stats, err := m.myStatsTx(ctx, tx, validated.UserID, m.now())
	if err != nil {
		return MyStats{}, err
	}
	return stats, nil
}

func (m *Manager) GetAdminStats(ctx context.Context, actor Actor) (AdminStats, error) {
	if err := validateContext(ctx); err != nil {
		return AdminStats{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return AdminStats{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true}); err != nil {
		return AdminStats{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if active, err := trafficSchemaActiveTx(ctx, tx); err != nil {
		return AdminStats{}, err
	} else if !active {
		return AdminStats{}, ErrServiceUnavailable
	}
	var stats AdminStats
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(committed_bytes), 0), COALESCE(SUM(reserved_bytes), 0), COALESCE(SUM(committed_count), 0), COALESCE(SUM(reserved_count), 0) FROM storage_quota_accounts`).
		Scan(&stats.Storage.CommittedBytes, &stats.Storage.ReservedBytes, &stats.Storage.CommittedCount, &stats.Storage.ReservedCount); err != nil || !validAdminStorageStats(stats.Storage) {
		return AdminStats{}, ErrInternal
	}
	periodStart, periodEnd := trafficMonth(m.now())
	stats.MonthlyEgress.PeriodStartUTC, stats.MonthlyEgress.PeriodEndUTC = fromMicros(periodStart), fromMicros(periodEnd)
	var wrongPeriods int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(committed_bytes), 0), COALESCE(SUM(reserved_bytes), 0), COALESCE(SUM(CASE WHEN period_end_utc <> ? THEN 1 ELSE 0 END), 0) FROM transfer_buckets WHERE period_start_utc = ?`, periodEnd, periodStart).
		Scan(&stats.MonthlyEgress.CommittedBytes, &stats.MonthlyEgress.ReservedBytes, &wrongPeriods); err != nil {
		return AdminStats{}, ErrInternal
	}
	if wrongPeriods != 0 || stats.MonthlyEgress.CommittedBytes < 0 || stats.MonthlyEgress.ReservedBytes < 0 {
		return AdminStats{}, ErrAuditIntegrity
	}
	return stats, nil
}

func (m *Manager) myStatsTx(ctx context.Context, tx *sql.Tx, userID int64, now time.Time) (MyStats, error) {
	policy, err := m.effectivePolicyTx(ctx, tx, userID)
	if err != nil {
		return MyStats{}, err
	}
	var storage StorageStats
	err = tx.QueryRowContext(ctx, `SELECT committed_bytes, reserved_bytes, committed_count, reserved_count FROM storage_quota_accounts WHERE user_id = ?`, userID).
		Scan(&storage.CommittedBytes, &storage.ReservedBytes, &storage.CommittedCount, &storage.ReservedCount)
	if err == sql.ErrNoRows {
		return MyStats{}, ErrServiceUnavailable
	}
	if err != nil {
		return MyStats{}, ErrInternal
	}
	storage.LimitBytes, storage.LimitCount = policy.NumericLimits.StorageQuotaBytes, policy.NumericLimits.MaxFileCount
	if !validStorageStats(storage) {
		return MyStats{}, ErrAuditIntegrity
	}
	periodStart, periodEnd := trafficMonth(now)
	egress := MonthlyEgressStats{PeriodStartUTC: fromMicros(periodStart), PeriodEndUTC: fromMicros(periodEnd), LimitBytes: policy.NumericLimits.MonthlyEgressBytes}
	bucket, present, err := m.readTransferBucketTx(ctx, tx, userID, periodStart)
	if err != nil {
		return MyStats{}, err
	}
	if present {
		if bucket.PeriodEndUTC != periodEnd {
			return MyStats{}, ErrAuditIntegrity
		}
		egress.CommittedBytes, egress.ReservedBytes = bucket.CommittedBytes, bucket.ReservedBytes
	}
	return MyStats{Storage: storage, MonthlyEgress: egress, EffectiveDownloadBandwidthBPS: policy.NumericLimits.DownloadBandwidthBPS}, nil
}

func validStorageStats(value StorageStats) bool {
	return value.CommittedBytes >= 0 && value.ReservedBytes >= 0 && value.LimitBytes >= 0 && value.CommittedCount >= 0 && value.ReservedCount >= 0 && value.LimitCount >= 0
}

func validAdminStorageStats(value AdminStorageStats) bool {
	return value.CommittedBytes >= 0 && value.ReservedBytes >= 0 && value.CommittedCount >= 0 && value.ReservedCount >= 0
}
