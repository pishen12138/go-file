package authn

import (
	"context"
	"database/sql"
	"time"
)

type PublicationStats struct {
	AsOfUTC    time.Time         `json:"as_of_utc"`
	HasHistory bool              `json:"has_history"`
	Daily      []PublicationDay  `json:"daily"`
	Top        []PublicationRank `json:"top"`
}

type PublicationDay struct {
	Date      string `json:"date"`
	Views     int64  `json:"views"`
	Downloads int64  `json:"downloads"`
}

type PublicationRank struct {
	PublicationID int64  `json:"publication_id"`
	Name          string `json:"name"`
	Views         int64  `json:"views"`
	Downloads     int64  `json:"downloads"`
}

// Group once before ranking. Subtract the remainder to avoid rounding the last
// microseconds of a day up to midnight with MySQL decimal division.
const publicationStatsSQL = `WITH buckets AS (
 SELECT occurred_at - (occurred_at % 86400000000) AS day_start, publication_id,
 SUM(CASE WHEN kind = 'view' THEN 1 ELSE 0 END) AS view_total,
 SUM(CASE WHEN kind = 'download' THEN 1 ELSE 0 END) AS download_total
 FROM m5_publication_access_events WHERE occurred_at >= ? AND occurred_at <= ?
 GROUP BY day_start, publication_id
), totals AS (
 SELECT publication_id, SUM(view_total) AS v, SUM(download_total) AS d
 FROM buckets GROUP BY publication_id
), ranked AS (
 SELECT t.*, ROW_NUMBER() OVER (ORDER BY v DESC, t.publication_id) AS vr,
 ROW_NUMBER() OVER (ORDER BY d DESC, t.publication_id) AS dr
 FROM totals t JOIN m5_publication_heads h ON h.publication_id = t.publication_id
 JOIN m5_publications p ON p.id = t.publication_id AND p.state = 'active'
 JOIN m4_resources r ON r.id = h.resource_id AND r.state = 'active'
 WHERE NOT EXISTS (SELECT 1 FROM m5_publication_blocks b WHERE b.resource_id = h.resource_id AND b.cleared_at IS NULL)
)
SELECT day_start, 0, '', SUM(view_total), SUM(download_total) FROM buckets GROUP BY day_start
UNION ALL
SELECT 0, t.publication_id, r.name, t.v, t.d FROM ranked t
JOIN m5_publications p ON p.id = t.publication_id JOIN m4_resources r ON r.id = p.resource_id
WHERE (t.vr <= 10 AND t.v > 0) OR (t.dr <= 10 AND t.d > 0)
ORDER BY 1, 2`

func (m *Manager) GetPublicationStats(ctx context.Context, actor Actor, days int) (PublicationStats, error) {
	if err := validateContext(ctx); err != nil {
		return PublicationStats{}, err
	}
	if days != 7 && days != 30 {
		return PublicationStats{}, ErrInvalidInput
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return PublicationStats{}, ErrServiceUnavailable
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true}); err != nil {
		return PublicationStats{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if active, err := trafficSchemaActiveTx(ctx, tx); err != nil {
		return PublicationStats{}, err
	} else if !active {
		return PublicationStats{}, ErrServiceUnavailable
	}
	return publicationStatsTx(ctx, tx, m.now().Truncate(time.Microsecond), days)
}

func publicationStatsTx(ctx context.Context, tx *sql.Tx, now time.Time, days int) (PublicationStats, error) {
	start := now.Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	out := PublicationStats{AsOfUTC: now, Daily: make([]PublicationDay, days), Top: []PublicationRank{}}
	for i := range out.Daily {
		out.Daily[i].Date = start.AddDate(0, 0, i).Format(time.DateOnly)
	}
	rows, err := tx.QueryContext(ctx, publicationStatsSQL, start.UnixMicro(), now.UnixMicro())
	if err != nil {
		return PublicationStats{}, ErrServiceUnavailable
	}
	defer rows.Close()
	for rows.Next() {
		var day int64
		var item PublicationRank
		if err := rows.Scan(&day, &item.PublicationID, &item.Name, &item.Views, &item.Downloads); err != nil {
			return PublicationStats{}, ErrInternal
		}
		out.HasHistory = true
		if item.PublicationID != 0 {
			out.Top = append(out.Top, item)
			continue
		}
		i := int(time.UnixMicro(day).Sub(start) / (24 * time.Hour))
		if i < 0 || i >= days {
			return PublicationStats{}, ErrAuditIntegrity
		}
		out.Daily[i].Views, out.Daily[i].Downloads = item.Views, item.Downloads
	}
	if rows.Err() != nil {
		return PublicationStats{}, ErrServiceUnavailable
	}
	if !out.HasHistory {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM m5_publication_access_events WHERE occurred_at < ?)`, start.UnixMicro()).Scan(&out.HasHistory); err != nil {
			return PublicationStats{}, ErrServiceUnavailable
		}
	}
	return out, nil
}
