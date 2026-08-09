package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
)

type preAuthProjection struct {
	ID                int64
	Lookup            []byte
	SecretHMAC        []byte
	CSRFHMAC          []byte
	IdleExpiresAt     int64
	AbsoluteExpiresAt int64
	LastSeenAt        int64
	RevokedAt         *int64
	GlobalEpoch       int64
	CreatedAt         int64
}

type preAuthAuditState struct {
	ID          int64
	Binding     string
	CreatedAt   int64
	ExpiresAt   int64
	GlobalEpoch int64
	RevokedAt   *int64
}

func (m *Manager) preAuthBinding(projection preAuthProjection) string {
	revoked := []byte(nil)
	if projection.RevokedAt != nil {
		revoked = encodeInt64(*projection.RevokedAt)
	}
	parts := [][]byte{
		encodeInt64(projection.ID), projection.Lookup, projection.SecretHMAC, projection.CSRFHMAC,
		encodeInt64(projection.IdleExpiresAt), encodeInt64(projection.AbsoluteExpiresAt), encodeInt64(projection.LastSeenAt),
		revoked, encodeInt64(projection.GlobalEpoch), encodeInt64(projection.CreatedAt),
	}
	sessionProof := keyedHMAC(m.keys.Sessions, "preauth-projection-v2", parts...)
	tokenProof := keyedHMAC(m.keys.Tokens, "preauth-projection-v2", parts...)
	csrfProof := keyedHMAC(m.keys.CSRF, "preauth-projection-v2", parts...)
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "preauth-projection-v2", sessionProof, tokenProof, csrfProof))
}

func validPreAuthProjection(projection preAuthProjection) bool {
	return projection.ID > 0 && len(projection.Lookup) == lookupLength && len(projection.SecretHMAC) == sha256.Size && len(projection.CSRFHMAC) == sha256.Size &&
		projection.CreatedAt > 0 && projection.LastSeenAt == projection.CreatedAt && projection.IdleExpiresAt == projection.AbsoluteExpiresAt &&
		projection.IdleExpiresAt >= projection.CreatedAt && projection.GlobalEpoch >= 0 && (projection.RevokedAt == nil || *projection.RevokedAt > 0)
}

func readPreAuthProjection(ctx context.Context, query rowQueryer, id int64) (preAuthProjection, error) {
	var projection preAuthProjection
	var revoked sql.NullInt64
	var userID sql.NullInt64
	var authVersion int64
	err := query.QueryRowContext(ctx, `SELECT id, lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at FROM m1_sessions WHERE id = ?`, id).
		Scan(&projection.ID, &projection.Lookup, &projection.SecretHMAC, &projection.CSRFHMAC, &userID, &projection.IdleExpiresAt, &projection.AbsoluteExpiresAt, &projection.LastSeenAt, &revoked, &authVersion, &projection.GlobalEpoch, &projection.CreatedAt)
	if err != nil || userID.Valid || authVersion != 0 {
		return preAuthProjection{}, ErrAuditIntegrity
	}
	if revoked.Valid {
		projection.RevokedAt = &revoked.Int64
	}
	if !validPreAuthProjection(projection) {
		return preAuthProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func (m *Manager) preAuthAuditState(projection preAuthProjection) map[string]interface{} {
	return map[string]interface{}{
		"binding":      m.preAuthBinding(projection),
		"created_at":   projection.CreatedAt,
		"expires_at":   projection.AbsoluteExpiresAt,
		"global_epoch": projection.GlobalEpoch,
		"revoked_at":   nullableInt64(projection.RevokedAt),
	}
}

func readPreAuthAuditState(id int64, value map[string]interface{}) (preAuthAuditState, bool) {
	state := preAuthAuditState{ID: id}
	var bindingOK, createdOK, expiresOK, epochOK, revokedOK bool
	state.Binding, bindingOK = auditStringField(value, "binding")
	state.CreatedAt, createdOK = auditIntegerField(value, "created_at")
	state.ExpiresAt, expiresOK = auditIntegerField(value, "expires_at")
	state.GlobalEpoch, epochOK = auditIntegerField(value, "global_epoch")
	state.RevokedAt, revokedOK = auditNullableIntegerField(value, "revoked_at")
	valid := id > 0 && auditExactFields(value, "binding", "created_at", "expires_at", "global_epoch", "revoked_at") &&
		bindingOK && validLowerHex(state.Binding, sha256.Size*2) && createdOK && state.CreatedAt > 0 && expiresOK && state.ExpiresAt >= state.CreatedAt &&
		epochOK && state.GlobalEpoch >= 0 && revokedOK && (state.RevokedAt == nil || *state.RevokedAt > 0)
	return state, valid
}

func samePreAuthAuditState(left, right preAuthAuditState) bool {
	if left.ID != right.ID || left.CreatedAt != right.CreatedAt || left.ExpiresAt != right.ExpiresAt || left.GlobalEpoch != right.GlobalEpoch ||
		(left.RevokedAt == nil) != (right.RevokedAt == nil) || subtle.ConstantTimeCompare([]byte(left.Binding), []byte(right.Binding)) != 1 {
		return false
	}
	return left.RevokedAt == nil || *left.RevokedAt == *right.RevokedAt
}

func (m *Manager) appendPreAuthTransitionTx(ctx context.Context, tx *sql.Tx, nowMicros int64, id int64, action string, metadata AuditMetadata, before, after preAuthProjection) error {
	reason := "preauth_consumed"
	method := AuthMethodPassword
	if action == "preauth.expire" {
		reason = "preauth_expired"
		method = AuthMethodSystem
	}
	return m.appendAuditTx(ctx, tx, fromMicros(nowMicros), auditRecord{AuthMethod: method, Metadata: metadata, Event: auditEvent{
		TargetType: "preauth", TargetID: decimalID(id), Action: action, Result: "success", Reason: reason,
		Before: m.preAuthAuditState(before), After: m.preAuthAuditState(after),
	}})
}

func (m *Manager) appendPreAuthDeleteTx(ctx context.Context, tx *sql.Tx, nowMicros int64, projection preAuthProjection) error {
	return m.appendAuditTx(ctx, tx, fromMicros(nowMicros), auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "preauth-maintenance", Source: SourceSystem}, Event: auditEvent{
		TargetType: "preauth", TargetID: decimalID(projection.ID), Action: "preauth.delete", Result: "success", Reason: "preauth_deleted",
		Before: m.preAuthAuditState(projection),
	}})
}

func (m *Manager) expirePreAuthTx(ctx context.Context, tx *sql.Tx, nowMicros int64, before preAuthProjection) error {
	return m.retirePreAuthTx(ctx, tx, nowMicros, before, false, AuditMetadata{RequestID: "preauth-maintenance", Source: SourceSystem})
}

func (m *Manager) cleanupPreAuthTx(ctx context.Context, tx *sql.Tx, nowMicros, cutoff int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m1_sessions WHERE user_id IS NULL AND auth_version = 0 AND (revoked_at IS NOT NULL OR idle_expires_at < ? OR absolute_expires_at < ?) ORDER BY id`, cutoff, cutoff)
	if err != nil {
		return ErrInternal
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	for _, id := range ids {
		tracked, err := preAuthAuditTrackedTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if !tracked {
			result, err := tx.ExecContext(ctx, `DELETE FROM m1_sessions WHERE id = ? AND user_id IS NULL AND auth_version = 0`, id)
			if err != nil {
				return ErrInternal
			}
			if changed, err := result.RowsAffected(); err != nil || changed != 1 {
				return ErrAuditIntegrity
			}
			continue
		}
		projection, err := readPreAuthProjection(ctx, tx, id)
		if err != nil {
			return err
		}
		if projection.RevokedAt == nil {
			if err := m.retireTrackedPreAuthTx(ctx, tx, nowMicros, projection, false, AuditMetadata{RequestID: "preauth-maintenance", Source: SourceSystem}); err != nil {
				return err
			}
			projection.RevokedAt = &nowMicros
		}
		if err := m.appendPreAuthDeleteTx(ctx, tx, nowMicros, projection); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM m1_sessions WHERE id = ? AND user_id IS NULL AND auth_version = 0 AND revoked_at = ?`, id, *projection.RevokedAt)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) retirePreAuthTx(ctx context.Context, tx *sql.Tx, nowMicros int64, before preAuthProjection, consumed bool, metadata AuditMetadata) error {
	tracked, err := preAuthAuditTrackedTx(ctx, tx, before.ID)
	if err != nil {
		return err
	}
	if !tracked {
		result, err := tx.ExecContext(ctx, `DELETE FROM m1_sessions WHERE id = ? AND user_id IS NULL AND auth_version = 0 AND revoked_at IS NULL`, before.ID)
		if err != nil {
			return ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		return nil
	}
	return m.retireTrackedPreAuthTx(ctx, tx, nowMicros, before, consumed, metadata)
}

func (m *Manager) retireTrackedPreAuthTx(ctx context.Context, tx *sql.Tx, nowMicros int64, before preAuthProjection, consumed bool, metadata AuditMetadata) error {
	if before.RevokedAt != nil {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND user_id IS NULL AND auth_version = 0 AND revoked_at IS NULL`, nowMicros, before.ID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	after := before
	after.RevokedAt = &nowMicros
	action := "preauth.expire"
	if consumed {
		action = "preauth.consume"
	} else {
		metadata = AuditMetadata{RequestID: "preauth-maintenance", Source: SourceSystem}
	}
	return m.appendPreAuthTransitionTx(ctx, tx, nowMicros, before.ID, action, metadata, before, after)
}

func preAuthAuditTrackedTx(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'preauth' AND target_id = ? AND action = 'preauth.create'`, decimalID(id)).Scan(&count); err != nil {
		return false, ErrInternal
	}
	if count < 0 || count > 1 {
		return false, ErrAuditIntegrity
	}
	return count == 1, nil
}

func (m *Manager) verifyPreAuthProjectionsTx(ctx context.Context, tx *sql.Tx) error {
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, target_type, target_id, action, before_json, after_json FROM m1_audit_events WHERE event_id > ? AND action IN ('preauth.create', 'preauth.consume', 'preauth.expire', 'preauth.delete', 'session.login', 'operator.restore_finalize') ORDER BY event_id`, boundary.eventID)
	if err != nil {
		return ErrAuditIntegrity
	}
	type event struct {
		id       int64
		occurred int64
		target   string
		action   string
		before   map[string]interface{}
		after    map[string]interface{}
	}
	var events []event
	for rows.Next() {
		var item event
		var targetID, beforeJSON, afterJSON string
		if err := rows.Scan(&item.id, &item.occurred, &item.target, &targetID, &item.action, &beforeJSON, &afterJSON); err != nil || item.id <= 0 || item.occurred <= 0 ||
			decodeCanonicalObject(beforeJSON, &item.before) != nil || decodeCanonicalObject(afterJSON, &item.after) != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		item.target = item.target + "\x00" + targetID
		events = append(events, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}

	states := make(map[int64]preAuthAuditState)
	seen := make(map[int64]bool)
	consumed := make(map[int64]int64)
	loggedIn := make(map[int64]bool)
	for _, item := range events {
		separator := 0
		for separator < len(item.target) && item.target[separator] != 0 {
			separator++
		}
		if separator == len(item.target) {
			return ErrAuditIntegrity
		}
		targetType, targetID := item.target[:separator], item.target[separator+1:]
		switch item.action {
		case "preauth.create":
			id, ok := auditPositiveDecimal(targetID)
			next, nextOK := readPreAuthAuditState(id, item.after)
			if !ok || targetType != "preauth" || seen[id] || !auditExactFields(item.before) || !nextOK || next.RevokedAt != nil || next.CreatedAt != item.occurred {
				return ErrAuditIntegrity
			}
			seen[id], states[id] = true, next
		case "preauth.consume", "preauth.expire":
			id, ok := auditPositiveDecimal(targetID)
			current, exists := states[id]
			before, beforeOK := readPreAuthAuditState(id, item.before)
			after, afterOK := readPreAuthAuditState(id, item.after)
			if !ok || targetType != "preauth" || !exists || !beforeOK || !afterOK || current.RevokedAt != nil || !samePreAuthAuditState(current, before) ||
				after.CreatedAt != current.CreatedAt || after.ExpiresAt != current.ExpiresAt || after.GlobalEpoch != current.GlobalEpoch || after.RevokedAt == nil || *after.RevokedAt != item.occurred {
				return ErrAuditIntegrity
			}
			states[id] = after
			if item.action == "preauth.consume" {
				consumed[id] = item.id
			}
		case "preauth.delete":
			id, ok := auditPositiveDecimal(targetID)
			current, exists := states[id]
			before, beforeOK := readPreAuthAuditState(id, item.before)
			if !ok || targetType != "preauth" || !exists || current.RevokedAt == nil || !beforeOK || !samePreAuthAuditState(current, before) || !auditExactFields(item.after) {
				return ErrAuditIntegrity
			}
			delete(states, id)
		case "session.login":
			preAuthID, ok := auditIntegerField(item.after, "preauth_session_id")
			if targetType != "session" {
				return ErrAuditIntegrity
			}
			if ok {
				if preAuthID <= 0 || consumed[preAuthID] == 0 || consumed[preAuthID] >= item.id || loggedIn[preAuthID] {
					return ErrAuditIntegrity
				}
				loggedIn[preAuthID] = true
			} else if _, present := item.after["preauth_session_id"]; present {
				return ErrAuditIntegrity
			}
		case "operator.restore_finalize":
			cutoff, cutoffOK := auditIntegerField(item.after, "anonymous_login_id_cutoff")
			count, countOK := auditIntegerField(item.after, "anonymous_login_rows_deleted")
			if targetType != "install" || targetID != "1" || !cutoffOK || cutoff < 0 || !countOK || count < 0 {
				return ErrAuditIntegrity
			}
			var removed int64
			for id := range states {
				if id <= cutoff {
					delete(states, id)
					removed++
				}
			}
			if removed > count {
				return ErrAuditIntegrity
			}
		default:
			return ErrAuditIntegrity
		}
	}

	rows, err = tx.QueryContext(ctx, `SELECT id FROM m1_sessions WHERE user_id IS NULL ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	matched := 0
	for _, id := range ids {
		if id <= boundary.sessionCutoff {
			return ErrAuditIntegrity
		}
		projection, err := readPreAuthProjection(ctx, tx, id)
		state, exists := states[id]
		if !exists {
			continue
		}
		actual := preAuthAuditState{ID: id, Binding: m.preAuthBinding(projection), CreatedAt: projection.CreatedAt, ExpiresAt: projection.AbsoluteExpiresAt, GlobalEpoch: projection.GlobalEpoch, RevokedAt: projection.RevokedAt}
		if err != nil || !samePreAuthAuditState(state, actual) {
			return ErrAuditIntegrity
		}
		matched++
	}
	if matched != len(states) {
		return ErrAuditIntegrity
	}
	return nil
}

func decimalID(id int64) string {
	if id <= 0 {
		return "0"
	}
	var buffer [20]byte
	index := len(buffer)
	for id > 0 {
		index--
		buffer[index] = byte('0' + id%10)
		id /= 10
	}
	return string(buffer[index:])
}
