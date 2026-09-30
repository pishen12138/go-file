package authn

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"math"
	"strconv"
)

type legacySealBoundary struct {
	eventID       int64
	sessionCutoff int64
	tokenCutoff   int64
	shareCutoff   int64
	recoveryUser  int64
	userRows      int64
}

// LegacySeal replaces unauthenticated legacy account and bearer projections
// with an explicit offline authority baseline. It is deliberately unavailable
// to an ordinary Manager.
func (maintenance *Maintenance) LegacySeal(ctx context.Context, username string, passwordValue []byte) error {
	if maintenance == nil || maintenance.manager == nil {
		return ErrInvalidOptions
	}
	maintenance.mu.Lock()
	defer maintenance.mu.Unlock()
	maintenance.verified = false
	maintenance.restoreStarted = false
	maintenance.generation++
	return maintenance.manager.legacySeal(ctx, username, passwordValue)
}

func (m *Manager) legacySeal(ctx context.Context, username string, passwordValue []byte) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if validateUsername(username) != nil || validatePasswordInput(passwordValue) != nil {
		return ErrInvalidInput
	}
	if m.random == nil || m.password == nil {
		return ErrInvalidOptions
	}
	recoveryEncoded, err := m.password.Hash(ctx, passwordValue)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrInvalidInput
	}
	recoveryHash := []byte(recoveryEncoded)
	defer eraseSecret(recoveryHash)
	blockedPassword, err := m.randomBytes(secretLength)
	if err != nil {
		return err
	}
	blockedEncoded, err := m.password.Hash(ctx, blockedPassword)
	eraseSecret(blockedPassword)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrInternal
	}
	blockedHash := []byte(blockedEncoded)
	defer eraseSecret(blockedHash)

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
	legacyHeadID, legacyHeadHash, recoveryUserID, err := m.verifyLegacyAuthorityCandidateTx(ctx, tx, username)
	if err != nil {
		return err
	}
	initializeP1, err := m.legacySealNeedsP1InitializationTx(ctx, tx)
	if err != nil {
		return err
	}
	if err := m.reconcileResourcesTx(ctx, tx); err != nil {
		return err
	}
	if initializeP1 {
		digest, err := m.legacyTokenInventoryDigestTx(ctx, tx)
		if err != nil {
			return err
		}
		record := auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: p1AuthorityRequestID, Source: SourceCLI}}
		if err := m.appendDefaultP1AuthorityTx(ctx, tx, m.now(), digest, record); err != nil {
			return err
		}
		if err := m.verifyP1AuthorityRowsTx(ctx, tx); err != nil {
			return err
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash FROM m1_audit_head WHERE id = 1`).Scan(&legacyHeadID, &legacyHeadHash); err != nil || legacyHeadID <= 0 || len(legacyHeadHash) != sha256.Size {
		return ErrAuditIntegrity
	}

	now := m.now()
	if now.IsZero() {
		return ErrInvalidInput
	}
	nowMicros := now.UnixMicro()
	var epoch, sessionCutoff, tokenCutoff, shareCutoff int64
	if err := tx.QueryRowContext(ctx, `SELECT global_epoch FROM m1_install_state WHERE id = 1`).Scan(&epoch); err != nil || epoch < 0 || epoch == math.MaxInt64 {
		return ErrAuditIntegrity
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM m1_sessions`).Scan(&sessionCutoff); err != nil || sessionCutoff < 0 {
		return ErrInternal
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM m1_api_tokens`).Scan(&tokenCutoff); err != nil || tokenCutoff < 0 {
		return ErrInternal
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM m2_resource_shares`).Scan(&shareCutoff); err != nil || shareCutoff < 0 {
		return ErrInternal
	}
	sessionDelete, err := tx.ExecContext(ctx, `DELETE FROM m1_sessions WHERE id <= ?`, sessionCutoff)
	if err != nil {
		return ErrInternal
	}
	sessionsDeleted, err := sessionDelete.RowsAffected()
	if err != nil || sessionsDeleted < 0 {
		return ErrInternal
	}
	tokenDelete, err := tx.ExecContext(ctx, `DELETE FROM m1_api_tokens WHERE id <= ?`, tokenCutoff)
	if err != nil {
		return ErrInternal
	}
	tokensDeleted, err := tokenDelete.RowsAffected()
	if err != nil || tokensDeleted < 0 {
		return ErrInternal
	}
	shareUpdate, err := tx.ExecContext(ctx, `UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id <= ? AND revoked_at IS NULL`, nowMicros, nowMicros, shareCutoff)
	if err != nil {
		return ErrInternal
	}
	sharesRevoked, err := shareUpdate.RowsAffected()
	if err != nil || sharesRevoked < 0 {
		return ErrInternal
	}
	shareProjection, shareRows, err := m.legacySealShareProjectionTx(ctx, tx, shareCutoff)
	if err != nil {
		return err
	}

	type sealedUser struct {
		projection userAuthorityProjection
		hash       []byte
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, username, password_hash, reset_required, role, status, auth_version, created_at, updated_at FROM m1_users ORDER BY CASE WHEN id = ? THEN 0 ELSE 1 END, id`, recoveryUserID)
	if err != nil {
		return ErrInternal
	}
	users := make([]sealedUser, 0)
	for rows.Next() {
		var user sealedUser
		var reset int64
		projection := &user.projection
		if err := rows.Scan(&projection.ID, &projection.Username, &projection.PasswordHash, &reset, &projection.Role, &projection.Status, &projection.AuthVersion, &projection.CreatedAt, &projection.UpdatedAt); err != nil || reset != 0 && reset != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		projection.ResetRequired = reset == 1
		if !validUserAuthorityProjection(*projection) || projection.AuthVersion == math.MaxInt64 || nowMicros < projection.UpdatedAt {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if projection.ID == recoveryUserID {
			if projection.Role != RoleAdmin || projection.Status != UserStatusActive {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			user.hash = recoveryHash
		} else {
			user.hash = blockedHash
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil || len(users) == 0 || users[0].projection.ID != recoveryUserID {
		return ErrAuditIntegrity
	}

	result, err := tx.ExecContext(ctx, `UPDATE m1_install_state SET global_epoch = global_epoch + 1, updated_at = ? WHERE id = 1 AND global_epoch = ?`, nowMicros, epoch)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-legacy-seal", Source: SourceCLI}, Event: auditEvent{
		TargetType: "install", TargetID: "1", Action: "operator.legacy_seal", Result: "success", Reason: "legacy_authority_sealed",
		Before: map[string]interface{}{"global_epoch": epoch}, After: map[string]interface{}{
			"api_id_cutoff": tokenCutoff, "api_rows_deleted": tokensDeleted, "global_epoch": epoch + 1,
			"key_set_binding": m.keySetBinding(), "legacy_head_event_hash": hex.EncodeToString(legacyHeadHash), "legacy_head_event_id": legacyHeadID,
			"login_id_cutoff": sessionCutoff, "login_rows_deleted": sessionsDeleted, "recovery_user_id": recoveryUserID,
			"share_id_cutoff": shareCutoff, "share_projection": shareProjection, "share_rows_bound": shareRows, "share_rows_revoked": sharesRevoked,
			"user_rows_bound": int64(len(users)),
		},
	}}); err != nil {
		return err
	}
	for _, user := range users {
		role, status, reset := RoleUser, user.projection.Status, "1"
		if user.projection.ID == recoveryUserID {
			role, status, reset = RoleAdmin, UserStatusActive, "0"
		}
		update, err := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, reset_required = ?, role = ?, status = ?, auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`, user.hash, reset, role, status, nowMicros, user.projection.ID, user.projection.AuthVersion)
		if err != nil {
			return ErrInternal
		}
		if changed, err := update.RowsAffected(); err != nil || changed != 1 {
			return ErrAuditIntegrity
		}
		projection, err := readUserAuthorityProjection(ctx, tx, user.projection.ID)
		if err != nil {
			return err
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-legacy-seal", Source: SourceCLI}, Event: auditEvent{
			TargetType: "user", TargetID: strconv.FormatInt(user.projection.ID, 10), Action: "user.authority_seal", Result: "success", Reason: "legacy_user_authority_sealed", After: m.userAuthorityAuditState(projection),
		}}); err != nil {
			return err
		}
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return err
	}
	if err := tx.Commit(); err == nil {
		return nil
	}
	_ = tx.Rollback()
	confirmed, err := m.confirmLegacySeal(context.Background(), username, passwordValue)
	if err == nil && confirmed {
		return nil
	}
	return ErrInternal
}

func (m *Manager) confirmLegacySeal(ctx context.Context, username string, passwordValue []byte) (bool, error) {
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false, ErrInternal
	}
	defer rollback(tx)
	return m.confirmLegacySealTx(ctx, tx, username, passwordValue)
}

func (m *Manager) confirmLegacySealTx(ctx context.Context, tx *sql.Tx, username string, passwordValue []byte) (bool, error) {
	var seals int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal'`).Scan(&seals); err != nil || seals < 0 || seals > 1 {
		return false, ErrAuditIntegrity
	}
	if seals == 0 {
		return false, nil
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return false, err
	}
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil || boundary.recoveryUser <= 0 {
		return false, ErrAuditIntegrity
	}
	projection, err := readUserAuthorityProjection(ctx, tx, boundary.recoveryUser)
	if err != nil || projection.Username != username || projection.Role != RoleAdmin || projection.Status != UserStatusActive || projection.ResetRequired {
		return false, ErrAuditIntegrity
	}
	verification, err := m.password.Verify(ctx, string(projection.PasswordHash), passwordValue)
	if err != nil || !verification.Valid {
		return false, ErrAuditIntegrity
	}
	return true, nil
}

func (m *Manager) verifyLegacyAuthorityCandidateTx(ctx context.Context, tx *sql.Tx, username string) (int64, []byte, int64, error) {
	var sealEvents int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal'`).Scan(&sealEvents); err != nil || sealEvents != 0 {
		return 0, nil, 0, ErrAuditIntegrity
	}
	var headID int64
	var headHash, anchor []byte
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash, &anchor); err != nil || headID <= 0 || len(headHash) != sha256.Size || len(anchor) != sha256.Size || subtle.ConstantTimeCompare(anchor, m.auditAnchor(headID, headHash)) != 1 {
		return 0, nil, 0, ErrAuditIntegrity
	}
	if err := m.verifyAuditEventsTx(ctx, tx, headID, headHash, false, false); err != nil {
		return 0, nil, 0, err
	}
	var installed sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT installed_at FROM m1_install_state WHERE id = 1`).Scan(&installed); err != nil || !installed.Valid {
		return 0, nil, 0, ErrAuditIntegrity
	}
	var invalidPreinstall int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE event_id < (SELECT event_id FROM m1_audit_events WHERE action = 'install.bootstrap') AND NOT (action = 'auth.denied' AND auth_method = 'bootstrap' AND target_type = 'bootstrap' AND reason IN ('bootstrap_request_rejected', 'bootstrap_secret_rejected'))`).Scan(&invalidPreinstall); err != nil || invalidPreinstall != 0 {
		return 0, nil, 0, ErrAuditIntegrity
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action = 'install.bootstrap'`)
	_, _, _, record, err := m.verifyStoredAuditEventRow(row)
	if err != nil || validateLegacyHistoricalAuditSchema(record) != nil {
		return 0, nil, 0, ErrAuditIntegrity
	}
	if _, hasBinding := record.Event.After["key_set_binding"]; hasBinding {
		return 0, nil, 0, ErrAuditIntegrity
	}
	bootstrapUsername, usernameOK := auditStringField(record.Event.After, "username")
	bootstrapID, idOK := auditPositiveDecimal(record.Event.TargetID)
	if !usernameOK || !idOK {
		return 0, nil, 0, ErrAuditIntegrity
	}
	var durableBootstrapUsername string
	if err := tx.QueryRowContext(ctx, `SELECT username FROM m1_users WHERE id = ?`, bootstrapID).Scan(&durableBootstrapUsername); err != nil || durableBootstrapUsername != bootstrapUsername {
		return 0, nil, 0, ErrAuditIntegrity
	}
	var recoveryID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM m1_users WHERE username = ? AND role = 'admin' AND status = 'active' AND reset_required = '0'`, username).Scan(&recoveryID); err != nil || recoveryID <= 0 {
		return 0, nil, 0, ErrAuditIntegrity
	}
	if err := m.verifyLegacyRecoveryAdministratorTx(ctx, tx, bootstrapID, bootstrapUsername, recoveryID); err != nil {
		return 0, nil, 0, err
	}
	return headID, append([]byte(nil), headHash...), recoveryID, nil
}

func (m *Manager) verifyLegacyRecoveryAdministratorTx(ctx context.Context, tx *sql.Tx, bootstrapID int64, bootstrapUsername string, recoveryID int64) error {
	states := map[int64]userAuditState{
		bootstrapID: {ID: bootstrapID, Username: bootstrapUsername, Role: RoleAdmin, Status: UserStatusActive},
	}
	actions := "'user.create', 'user.password.change', 'user.password.reset', 'user.password.rehash', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require'"
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_id, action, before_json, after_json FROM m1_audit_events WHERE target_type = 'user' AND action IN (`+actions+`) ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	for rows.Next() {
		var item userAuthorityTransition
		var method, targetID, beforeJSON, afterJSON string
		if err := rows.Scan(&item.eventID, &item.occurred, &item.actor, &method, &targetID, &item.action, &beforeJSON, &afterJSON); err != nil {
			return ErrAuditIntegrity
		}
		item.target, _ = auditPositiveDecimal(targetID)
		item.method = AuthMethod(method)
		current, exists := states[item.target]
		if item.target <= 0 || item.eventID <= 0 || item.occurred <= 0 || decodeCanonicalObject(beforeJSON, &item.before) != nil || decodeCanonicalObject(afterJSON, &item.after) != nil {
			return ErrAuditIntegrity
		}
		next, nextOK := readUserAuditState(item.target, item.after)
		if !nextOK || next.UpdatedAt != item.occurred {
			return ErrAuditIntegrity
		}
		if item.action == "user.create" {
			if exists || !validUserAuthorityCreation(states, item, next) {
				return ErrAuditIntegrity
			}
		} else {
			if !exists {
				return ErrAuditIntegrity
			}
			if current.Binding == "" {
				previous, previousOK := readUserAuditState(item.target, item.before)
				if item.target != bootstrapID || !previousOK || previous.Username != current.Username || previous.Role != current.Role ||
					previous.Status != current.Status || previous.ResetRequired {
					return ErrAuditIntegrity
				}
				current = previous
				states[item.target] = previous
			}
			if !validUserAuthorityMutation(states, item, current, next) {
				return ErrAuditIntegrity
			}
		}
		states[item.target] = next
		administrators := 0
		for _, state := range states {
			if activeAuditAdministrator(state) {
				administrators++
			}
		}
		if administrators < 1 {
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	state, exists := states[recoveryID]
	if !exists || !activeAuditAdministrator(state) {
		return ErrAuditIntegrity
	}
	projection, err := readUserAuthorityProjection(ctx, tx, recoveryID)
	if err != nil || projection.Username != state.Username || projection.ResetRequired != state.ResetRequired || projection.Role != state.Role || projection.Status != state.Status {
		return ErrAuditIntegrity
	}
	if state.Binding == "" {
		return nil
	}
	if projection.AuthVersion != state.AuthVersion || projection.CreatedAt != state.CreatedAt || projection.UpdatedAt != state.UpdatedAt ||
		subtle.ConstantTimeCompare([]byte(m.userAuthorityBinding(projection)), []byte(state.Binding)) != 1 ||
		subtle.ConstantTimeCompare([]byte(m.userPasswordBinding(projection.ID, projection.PasswordHash)), []byte(state.Password)) != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func legacySealBoundaryTx(ctx context.Context, query rowQueryer) (legacySealBoundary, error) {
	var count int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal'`).Scan(&count); err != nil || count < 0 || count > 1 {
		return legacySealBoundary{}, ErrAuditIntegrity
	}
	if count == 0 {
		return legacySealBoundary{}, nil
	}
	var boundary legacySealBoundary
	var afterJSON string
	if err := query.QueryRowContext(ctx, `SELECT event_id, after_json FROM m1_audit_events WHERE action = 'operator.legacy_seal'`).Scan(&boundary.eventID, &afterJSON); err != nil {
		return legacySealBoundary{}, ErrAuditIntegrity
	}
	var after map[string]interface{}
	if decodeCanonicalObject(afterJSON, &after) != nil {
		return legacySealBoundary{}, ErrAuditIntegrity
	}
	var sessionOK, tokenOK, shareOK, recoveryOK, usersOK bool
	boundary.sessionCutoff, sessionOK = auditIntegerField(after, "login_id_cutoff")
	boundary.tokenCutoff, tokenOK = auditIntegerField(after, "api_id_cutoff")
	boundary.shareCutoff, shareOK = auditIntegerField(after, "share_id_cutoff")
	boundary.recoveryUser, recoveryOK = auditIntegerField(after, "recovery_user_id")
	boundary.userRows, usersOK = auditIntegerField(after, "user_rows_bound")
	if boundary.eventID <= 0 || !sessionOK || boundary.sessionCutoff < 0 || !tokenOK || boundary.tokenCutoff < 0 || !shareOK || boundary.shareCutoff < 0 || !recoveryOK || boundary.recoveryUser <= 0 || !usersOK || boundary.userRows <= 0 {
		return legacySealBoundary{}, ErrAuditIntegrity
	}
	return boundary, nil
}

func (m *Manager) legacySealShareProjectionTx(ctx context.Context, query restoreProjectionQueryer, cutoff int64) (string, int64, error) {
	rows, err := query.QueryContext(ctx, `SELECT id, resource_id, creator_user_id, token_hmac, key_id, expires_at, revoked_at, created_at, updated_at FROM m2_resource_shares WHERE id <= ? ORDER BY id`, cutoff)
	if err != nil {
		return "", 0, ErrInternal
	}
	defer rows.Close()
	mac := hmac.New(sha256.New, m.keys.Audit.Material)
	writeMACPart(mac, []byte("gfp-authn-v1"))
	writeMACPart(mac, []byte(m.keys.Audit.ID))
	writeMACPart(mac, []byte("legacy-seal-share-projection-v1"))
	writeMACPart(mac, encodeInt64(cutoff))
	var count int64
	for rows.Next() {
		share, err := scanShareProjection(rows)
		if err != nil || !share.RevokedAt.Valid {
			return "", 0, ErrAuditIntegrity
		}
		writeMACPart(mac, encodeInt64(share.ID))
		writeMACPart(mac, encodeInt64(share.ResourceID))
		writeMACPart(mac, encodeInt64(share.CreatorUserID))
		writeMACPart(mac, share.TokenHMAC)
		writeMACPart(mac, []byte(share.KeyID))
		writeNullableProjectionInt(mac, share.ExpiresAt)
		writeNullableProjectionInt(mac, share.RevokedAt)
		writeMACPart(mac, encodeInt64(share.CreatedAt))
		writeMACPart(mac, encodeInt64(share.UpdatedAt))
		count++
	}
	if err := rows.Err(); err != nil {
		return "", 0, ErrInternal
	}
	return hex.EncodeToString(mac.Sum(nil)), count, nil
}

func (m *Manager) verifyLegacySealProjectionTx(ctx context.Context, tx *sql.Tx) error {
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil || boundary.eventID == 0 {
		return err
	}
	var previousHash []byte
	var afterJSON string
	if err := tx.QueryRowContext(ctx, `SELECT previous_hash, after_json FROM m1_audit_events WHERE event_id = ?`, boundary.eventID).Scan(&previousHash, &afterJSON); err != nil || len(previousHash) != sha256.Size {
		return ErrAuditIntegrity
	}
	var after map[string]interface{}
	if decodeCanonicalObject(afterJSON, &after) != nil {
		return ErrAuditIntegrity
	}
	legacyID, legacyIDOK := auditIntegerField(after, "legacy_head_event_id")
	legacyHash, legacyHashOK := auditStringField(after, "legacy_head_event_hash")
	keyBinding, keyOK := auditStringField(after, "key_set_binding")
	shareProjection, projectionOK := auditStringField(after, "share_projection")
	shareRows, shareRowsOK := auditIntegerField(after, "share_rows_bound")
	if !legacyIDOK || legacyID != boundary.eventID-1 || !legacyHashOK || subtle.ConstantTimeCompare([]byte(legacyHash), []byte(hex.EncodeToString(previousHash))) != 1 ||
		!keyOK || subtle.ConstantTimeCompare([]byte(keyBinding), []byte(m.keySetBinding())) != 1 || !projectionOK || !shareRowsOK || shareRows < 0 {
		return ErrAuditIntegrity
	}
	var survivingSessions, survivingTokens int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_sessions WHERE id <= ?`, boundary.sessionCutoff).Scan(&survivingSessions); err != nil || survivingSessions != 0 {
		return ErrAuditIntegrity
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_api_tokens WHERE id <= ?`, boundary.tokenCutoff).Scan(&survivingTokens); err != nil || survivingTokens != 0 {
		return ErrAuditIntegrity
	}
	durableProjection, durableRows, err := m.legacySealShareProjectionTx(ctx, tx, boundary.shareCutoff)
	if err != nil || durableRows != shareRows || subtle.ConstantTimeCompare([]byte(durableProjection), []byte(shareProjection)) != 1 {
		return ErrAuditIntegrity
	}
	var authoritySeals int64
	var firstSeal, lastSeal sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), MIN(event_id), MAX(event_id) FROM m1_audit_events WHERE action = 'user.authority_seal'`).Scan(&authoritySeals, &firstSeal, &lastSeal); err != nil ||
		authoritySeals != boundary.userRows || !firstSeal.Valid || firstSeal.Int64 != boundary.eventID+1 || !lastSeal.Valid || lastSeal.Int64 != boundary.eventID+boundary.userRows {
		return ErrAuditIntegrity
	}
	return nil
}
