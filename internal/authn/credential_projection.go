package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"sort"
	"strconv"
)

type sessionCredentialProjection struct {
	ID                int64
	Lookup            []byte
	SecretHMAC        []byte
	CSRFHMAC          []byte
	UserID            int64
	AuthVersion       int64
	GlobalEpoch       int64
	IdleExpiresAt     int64
	AbsoluteExpiresAt int64
	LastSeenAt        int64
	CreatedAt         int64
}

type tokenCredentialProjection struct {
	ID          int64
	Lookup      []byte
	SecretHMAC  []byte
	KeyID       string
	UserID      int64
	AuthVersion int64
	Name        string
	Scopes      string
	ExpiresAt   int64
	LastUsedAt  sql.NullInt64
	CreatedAt   int64
}

type credentialCreation struct {
	eventID         int64
	userID          int64
	authVersion     int64
	globalEpoch     int64
	createdAt       int64
	absoluteExpires int64
}

func (m *Manager) keySetBinding() string {
	sessionProof := keyedHMAC(m.keys.Sessions, "installed-key-component-v1")
	tokenProof := keyedHMAC(m.keys.Tokens, "installed-key-component-v1")
	csrfProof := keyedHMAC(m.keys.CSRF, "installed-key-component-v1")
	shareKey := HMACKey{ID: shareHMACKeyID, Material: m.shareHMACKey}
	shareProof := keyedHMAC(shareKey, "installed-key-component-v1")
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "installed-key-set-v1",
		[]byte(m.keys.Sessions.ID), sessionProof,
		[]byte(m.keys.Tokens.ID), tokenProof,
		[]byte(m.keys.Audit.ID),
		[]byte(m.keys.CSRF.ID), csrfProof,
		[]byte(shareHMACKeyID), shareProof))
}

func (m *Manager) sessionCredentialBinding(projection sessionCredentialProjection) string {
	parts := [][]byte{
		encodeInt64(projection.ID), projection.Lookup, projection.SecretHMAC, projection.CSRFHMAC,
		encodeInt64(projection.UserID), encodeInt64(projection.AuthVersion), encodeInt64(projection.GlobalEpoch),
		encodeInt64(projection.IdleExpiresAt), encodeInt64(projection.AbsoluteExpiresAt),
		encodeInt64(projection.LastSeenAt), encodeInt64(projection.CreatedAt),
	}
	sessionProof := keyedHMAC(m.keys.Sessions, "session-credential-projection-v2", parts...)
	tokenProof := keyedHMAC(m.keys.Tokens, "session-credential-projection-v2", parts...)
	csrfProof := keyedHMAC(m.keys.CSRF, "session-credential-projection-v2", parts...)
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "session-credential-projection-v2", sessionProof, tokenProof, csrfProof))
}

func (m *Manager) tokenCredentialBinding(projection tokenCredentialProjection) string {
	parts := [][]byte{
		encodeInt64(projection.ID), projection.Lookup, projection.SecretHMAC, []byte(projection.KeyID),
		encodeInt64(projection.UserID), encodeInt64(projection.AuthVersion), []byte(projection.Name),
		[]byte(projection.Scopes), encodeInt64(projection.ExpiresAt), encodeNullableInt64(projection.LastUsedAt), encodeInt64(projection.CreatedAt),
	}
	tokenProof := keyedHMAC(m.keys.Tokens, "api-token-credential-projection-v2", parts...)
	sessionProof := keyedHMAC(m.keys.Sessions, "api-token-credential-projection-v2", parts...)
	csrfProof := keyedHMAC(m.keys.CSRF, "api-token-credential-projection-v2", parts...)
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "api-token-credential-projection-v2", sessionProof, tokenProof, csrfProof))
}

func (m *Manager) sessionCredentialAuditAfter(ctx context.Context, query rowQueryer, sessionID int64, extra map[string]interface{}) (map[string]interface{}, error) {
	projection, _, err := readSessionCredentialProjection(ctx, query, sessionID)
	if err != nil {
		return nil, err
	}
	after := map[string]interface{}{
		"absolute_expires_at": projection.AbsoluteExpiresAt,
		"auth_version":        projection.AuthVersion,
		"binding":             m.sessionCredentialBinding(projection),
		"created_at":          projection.CreatedAt,
		"global_epoch":        projection.GlobalEpoch,
		"idle_expires_at":     projection.IdleExpiresAt,
		"last_seen_at":        projection.LastSeenAt,
		"user_id":             projection.UserID,
	}
	for name, value := range extra {
		after[name] = value
	}
	return after, nil
}

func (m *Manager) tokenCredentialAuditAfter(ctx context.Context, query rowQueryer, tokenID int64) (map[string]interface{}, error) {
	projection, _, err := readTokenCredentialProjection(ctx, query, tokenID)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"auth_version": projection.AuthVersion,
		"binding":      m.tokenCredentialBinding(projection),
		"created_at":   projection.CreatedAt,
		"expires_at":   projection.ExpiresAt,
		"scopes":       projection.Scopes,
		"user_id":      projection.UserID,
	}, nil
}

func readSessionCredentialProjection(ctx context.Context, query rowQueryer, sessionID int64) (sessionCredentialProjection, int64, error) {
	var projection sessionCredentialProjection
	var durableAbsolute int64
	err := query.QueryRowContext(ctx, `SELECT id, lookup_id, secret_hmac, csrf_hmac, user_id, auth_version, global_epoch, idle_expires_at, absolute_expires_at, last_seen_at, created_at FROM m1_sessions WHERE id = ? AND user_id IS NOT NULL`, sessionID).
		Scan(&projection.ID, &projection.Lookup, &projection.SecretHMAC, &projection.CSRFHMAC, &projection.UserID, &projection.AuthVersion, &projection.GlobalEpoch, &projection.IdleExpiresAt, &durableAbsolute, &projection.LastSeenAt, &projection.CreatedAt)
	if err != nil {
		return sessionCredentialProjection{}, 0, ErrAuditIntegrity
	}
	projection.AbsoluteExpiresAt = durableAbsolute
	if !validSessionCredentialProjection(projection) {
		return sessionCredentialProjection{}, 0, ErrAuditIntegrity
	}
	return projection, durableAbsolute, nil
}

func readTokenCredentialProjection(ctx context.Context, query rowQueryer, tokenID int64) (tokenCredentialProjection, int64, error) {
	var projection tokenCredentialProjection
	var expires sql.NullInt64
	err := query.QueryRowContext(ctx, `SELECT id, lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, last_used_at, created_at FROM m1_api_tokens WHERE id = ?`, tokenID).
		Scan(&projection.ID, &projection.Lookup, &projection.SecretHMAC, &projection.KeyID, &projection.UserID, &projection.AuthVersion, &projection.Name, &projection.Scopes, &expires, &projection.LastUsedAt, &projection.CreatedAt)
	if err != nil || !expires.Valid {
		return tokenCredentialProjection{}, 0, ErrAuditIntegrity
	}
	projection.ExpiresAt = expires.Int64
	if !validTokenCredentialProjection(projection) {
		return tokenCredentialProjection{}, 0, ErrAuditIntegrity
	}
	return projection, expires.Int64, nil
}

func validSessionCredentialProjection(projection sessionCredentialProjection) bool {
	return projection.ID > 0 && len(projection.Lookup) == lookupLength && len(projection.SecretHMAC) == sha256.Size && len(projection.CSRFHMAC) == sha256.Size &&
		projection.UserID > 0 && projection.AuthVersion > 0 && projection.GlobalEpoch >= 0 && projection.AbsoluteExpiresAt > 0 && projection.CreatedAt > 0 &&
		projection.LastSeenAt >= projection.CreatedAt && projection.IdleExpiresAt >= projection.CreatedAt && projection.AbsoluteExpiresAt >= projection.IdleExpiresAt
}

func validTokenCredentialProjection(projection tokenCredentialProjection) bool {
	_, scopeErr := parseScopes(projection.Scopes)
	return projection.ID > 0 && len(projection.Lookup) == lookupLength && len(projection.SecretHMAC) == sha256.Size && validKeyID(projection.KeyID) &&
		projection.UserID > 0 && projection.AuthVersion > 0 && validateName(projection.Name) == nil && scopeErr == nil &&
		projection.ExpiresAt > 0 && projection.CreatedAt > 0 && projection.ExpiresAt > projection.CreatedAt &&
		(!projection.LastUsedAt.Valid || projection.LastUsedAt.Int64 > projection.CreatedAt)
}

func (m *Manager) verifyConfiguredKeySetTx(ctx context.Context, query rowQueryer) error {
	boundary, err := legacySealBoundaryTx(ctx, query)
	if err != nil {
		return ErrAuditIntegrity
	}
	action := "install.bootstrap"
	if boundary.eventID != 0 {
		action = "operator.legacy_seal"
	}
	row := query.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action = ?`, action)
	_, _, _, record, err := m.verifyStoredAuditEventRow(row)
	if err != nil {
		return ErrAuditIntegrity
	}
	binding, ok := auditStringField(record.Event.After, "key_set_binding")
	if !ok || subtle.ConstantTimeCompare([]byte(binding), []byte(m.keySetBinding())) != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyPostRestoreCredentialProjectionsTx(ctx context.Context, tx *sql.Tx) error {
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return ErrAuditIntegrity
	}
	afterEventID, sessionCutoff, tokenCutoff := boundary.eventID, boundary.sessionCutoff, boundary.tokenCutoff
	if afterEventID == 0 {
		if err := tx.QueryRowContext(ctx, `SELECT event_id FROM m1_audit_events WHERE action = 'install.bootstrap'`).Scan(&afterEventID); err != nil || afterEventID <= 0 {
			return ErrAuditIntegrity
		}
	}
	sessionEvents, sessionProjections, err := m.readPostRestoreSessionEvents(ctx, tx, afterEventID, sessionCutoff)
	if err != nil {
		return err
	}
	tokenEvents, tokenProjections, err := m.readPostRestoreTokenEvents(ctx, tx, afterEventID, tokenCutoff)
	if err != nil {
		return err
	}
	if err := m.verifySessionMutableProjectionsTx(ctx, tx, afterEventID, sessionEvents, sessionProjections); err != nil {
		return err
	}
	if err := m.verifyTokenMutableProjectionsTx(ctx, tx, afterEventID, tokenEvents, tokenProjections); err != nil {
		return err
	}
	if err := verifyPostRestoreSessionRows(ctx, tx, sessionCutoff, sessionEvents); err != nil {
		return err
	}
	if err := verifyPostRestoreTokenRows(ctx, tx, tokenCutoff, tokenEvents); err != nil {
		return err
	}
	return verifyCredentialRevocations(ctx, tx, afterEventID, sessionEvents, tokenEvents)
}

type credentialRevocation struct {
	eventID  int64
	occurred int64
	cutoff   int64
}

func verifyCredentialRevocations(ctx context.Context, tx *sql.Tx, bootstrapEventID int64, sessionEvents, tokenEvents map[int64]credentialCreation) error {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, before_json, after_json FROM m1_audit_events WHERE event_id > ? AND action IN ('session.logout', 'session.expire', 'session.rotate', 'session.reissue', 'token.revoke', 'token.expire', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require', 'user.password.change', 'user.password.reset', 'operator.restore_finalize') ORDER BY event_id`, bootstrapEventID)
	if err != nil {
		return ErrAuditIntegrity
	}
	directSessions := make(map[int64]credentialRevocation)
	directTokens := make(map[int64]credentialRevocation)
	userRevocations := make(map[int64][]credentialRevocation)
	var restoreSessions, restoreTokens []credentialRevocation
	for rows.Next() {
		var event credentialRevocation
		var actor sql.NullInt64
		var method, targetType, targetID, action, beforeJSON, afterJSON string
		if err := rows.Scan(&event.eventID, &event.occurred, &actor, &method, &targetType, &targetID, &action, &beforeJSON, &afterJSON); err != nil || event.eventID <= bootstrapEventID || event.occurred <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		var id int64
		var ok bool
		switch action {
		case "session.logout", "session.expire":
			id, ok = auditPositiveDecimal(targetID)
			creation, exists := sessionEvents[id]
			if !ok || !exists || targetType != "session" || !actor.Valid || actor.Int64 != creation.userID || method != string(AuthMethodSession) || recordDirectRevocation(directSessions, sessionEvents, id, event) != nil {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		case "session.rotate", "session.reissue":
			var before map[string]interface{}
			if targetType != "session" || decodeCanonicalObject(beforeJSON, &before) != nil {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			id, ok = auditIntegerField(before, "session_id")
			newID, newOK := auditPositiveDecimal(targetID)
			oldCreation, oldExists := sessionEvents[id]
			newCreation, newExists := sessionEvents[newID]
			validSequence := oldExists && newExists && newCreation.eventID == event.eventID && oldCreation.userID == newCreation.userID &&
				oldCreation.createdAt == newCreation.createdAt && oldCreation.absoluteExpires == newCreation.absoluteExpires &&
				oldCreation.globalEpoch == newCreation.globalEpoch
			if !ok || !newOK || id == newID || !validSequence || !actor.Valid || actor.Int64 != oldCreation.userID || method != string(AuthMethodSession) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			if action == "session.rotate" {
				if oldCreation.authVersion != newCreation.authVersion || recordDirectRevocation(directSessions, sessionEvents, id, event) != nil {
					_ = rows.Close()
					return ErrAuditIntegrity
				}
			} else if userEvent, ok := latestUserRevocationBefore(userRevocations[oldCreation.userID], event.eventID); !ok || userEvent.eventID != event.eventID-1 {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		case "token.revoke", "token.expire":
			id, ok = auditPositiveDecimal(targetID)
			creation, exists := tokenEvents[id]
			expectedMethod := string(AuthMethodAPIToken)
			if action == "token.revoke" {
				expectedMethod = string(AuthMethodSession)
			}
			if !ok || !exists || targetType != "api_token" || !actor.Valid || actor.Int64 != creation.userID || method != expectedMethod || recordDirectRevocation(directTokens, tokenEvents, id, event) != nil {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		case "credentials.revoke", "user.enable", "user.disable", "user.promote", "user.demote", "user.password_reset.require", "user.password.change", "user.password.reset":
			id, ok = auditPositiveDecimal(targetID)
			if !ok || targetType != "user" || !actor.Valid || method != string(AuthMethodSession) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			userRevocations[id] = append(userRevocations[id], event)
		case "operator.restore_finalize":
			var after map[string]interface{}
			if targetType != "install" || targetID != "1" || actor.Valid || method != string(AuthMethodSystem) || decodeCanonicalObject(afterJSON, &after) != nil {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			loginCutoff, loginOK := auditIntegerField(after, "login_id_cutoff")
			apiCutoff, apiOK := auditIntegerField(after, "api_id_cutoff")
			if !loginOK || loginCutoff < 0 || !apiOK || apiCutoff < 0 || len(restoreSessions) > 0 && loginCutoff < restoreSessions[len(restoreSessions)-1].cutoff || len(restoreTokens) > 0 && apiCutoff < restoreTokens[len(restoreTokens)-1].cutoff {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			sessionRestore, tokenRestore := event, event
			sessionRestore.cutoff, tokenRestore.cutoff = loginCutoff, apiCutoff
			restoreSessions = append(restoreSessions, sessionRestore)
			restoreTokens = append(restoreTokens, tokenRestore)
		default:
			_ = rows.Close()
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
	if err := verifyCredentialRevocationRows(ctx, tx, "m1_sessions", sessionEvents, directSessions, userRevocations, restoreSessions); err != nil {
		return err
	}
	return verifyCredentialRevocationRows(ctx, tx, "m1_api_tokens", tokenEvents, directTokens, userRevocations, restoreTokens)
}

func latestUserRevocationBefore(events []credentialRevocation, eventID int64) (credentialRevocation, bool) {
	index := sort.Search(len(events), func(index int) bool { return events[index].eventID >= eventID })
	if index == 0 {
		return credentialRevocation{}, false
	}
	return events[index-1], true
}

func recordDirectRevocation(target map[int64]credentialRevocation, creations map[int64]credentialCreation, id int64, event credentialRevocation) error {
	creation, exists := creations[id]
	if !exists || id <= 0 || event.eventID <= creation.eventID {
		return ErrAuditIntegrity
	}
	if _, duplicate := target[id]; duplicate {
		return ErrAuditIntegrity
	}
	target[id] = event
	return nil
}

func verifyCredentialRevocationRows(ctx context.Context, tx *sql.Tx, table string, creations map[int64]credentialCreation, direct map[int64]credentialRevocation, users map[int64][]credentialRevocation, restores []credentialRevocation) error {
	for id, creation := range creations {
		var expected credentialRevocation
		if candidate, ok := direct[id]; ok {
			expected = candidate
		}
		userEvents := users[creation.userID]
		if index := sort.Search(len(userEvents), func(index int) bool { return userEvents[index].eventID > creation.eventID }); index < len(userEvents) && (expected.eventID == 0 || userEvents[index].eventID < expected.eventID) {
			expected = userEvents[index]
		}
		if index := sort.Search(len(restores), func(index int) bool {
			return restores[index].eventID > creation.eventID && restores[index].cutoff >= id
		}); index < len(restores) && (expected.eventID == 0 || restores[index].eventID < expected.eventID) {
			expected = restores[index]
		}
		if candidate, ok := direct[id]; ok && expected.eventID != candidate.eventID {
			return ErrAuditIntegrity
		}
		var revoked sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT revoked_at FROM `+table+` WHERE id = ?`, id).Scan(&revoked); err != nil || revoked.Valid != (expected.eventID != 0) || revoked.Valid && revoked.Int64 != expected.occurred {
			return ErrAuditIntegrity
		}
		if expected.eventID != 0 {
			targetType, useAction := "session", "session.use"
			if table == "m1_api_tokens" {
				targetType, useAction = "api_token", "token.use"
			}
			var usesAfterTerminal int64
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE event_id > ? AND target_type = ? AND target_id = ? AND action = ?`, expected.eventID, targetType, strconv.FormatInt(id, 10), useAction).Scan(&usesAfterTerminal); err != nil || usesAfterTerminal != 0 {
				return ErrAuditIntegrity
			}
		}
	}
	return nil
}

func (m *Manager) readPostRestoreSessionEvents(ctx context.Context, tx *sql.Tx, afterEventID, cutoff int64) (map[int64]credentialCreation, map[int64]sessionCredentialProjection, error) {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, target_id, actor_user_id, action, after_json FROM m1_audit_events WHERE event_id > ? AND target_type = 'session' AND action IN ('session.login', 'session.rotate', 'session.reissue') AND result = 'success' ORDER BY event_id`, afterEventID)
	if err != nil {
		return nil, nil, ErrAuditIntegrity
	}
	type storedEvent struct {
		eventID  int64
		occurred int64
		id       int64
		actor    int64
		action   string
		after    map[string]interface{}
	}
	stored := make([]storedEvent, 0)
	seen := make(map[int64]struct{})
	for rows.Next() {
		var eventID int64
		var targetID, action, afterJSON string
		var actor sql.NullInt64
		var occurred int64
		if err := rows.Scan(&eventID, &occurred, &targetID, &actor, &action, &afterJSON); err != nil {
			return nil, nil, ErrAuditIntegrity
		}
		id, ok := auditPositiveDecimal(targetID)
		if !ok || id <= cutoff || eventID <= afterEventID || !actor.Valid {
			return nil, nil, ErrAuditIntegrity
		}
		if _, duplicate := seen[id]; duplicate {
			_ = rows.Close()
			return nil, nil, ErrAuditIntegrity
		}
		var after map[string]interface{}
		if decodeCanonicalObject(afterJSON, &after) != nil {
			_ = rows.Close()
			return nil, nil, ErrAuditIntegrity
		}
		seen[id] = struct{}{}
		stored = append(stored, storedEvent{eventID: eventID, occurred: occurred, id: id, actor: actor.Int64, action: action, after: after})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, nil, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return nil, nil, ErrAuditIntegrity
	}
	events := make(map[int64]credentialCreation, len(stored))
	projections := make(map[int64]sessionCredentialProjection, len(stored))
	for _, event := range stored {
		after := event.after
		userID, userOK := auditIntegerField(after, "user_id")
		authVersion, authOK := auditIntegerField(after, "auth_version")
		epoch, epochOK := auditIntegerField(after, "global_epoch")
		created, createdOK := auditIntegerField(after, "created_at")
		absolute, absoluteOK := auditIntegerField(after, "absolute_expires_at")
		idle, idleOK := auditIntegerField(after, "idle_expires_at")
		lastSeen, lastSeenOK := auditIntegerField(after, "last_seen_at")
		binding, bindingOK := auditStringField(after, "binding")
		projection, _, projectionErr := readSessionCredentialProjection(ctx, tx, event.id)
		projection.AbsoluteExpiresAt = absolute
		projection.IdleExpiresAt = idle
		projection.LastSeenAt = lastSeen
		if !userOK || !authOK || !epochOK || !createdOK || !absoluteOK || !idleOK || !lastSeenOK || !bindingOK || projectionErr != nil || event.actor != userID || event.occurred != lastSeen ||
			projection.UserID != userID || projection.AuthVersion != authVersion || projection.GlobalEpoch != epoch || projection.CreatedAt != created ||
			!validSessionCredentialProjection(projection) || projection.IdleExpiresAt < projection.LastSeenAt ||
			subtle.ConstantTimeCompare([]byte(binding), []byte(m.sessionCredentialBinding(projection))) != 1 {
			return nil, nil, ErrAuditIntegrity
		}
		if event.action == "session.login" {
			fieldsOK := auditExactFields(after, "absolute_expires_at", "auth_version", "binding", "created_at", "global_epoch", "idle_expires_at", "last_seen_at", "user_id")
			if _, present := after["preauth_session_id"]; present {
				preAuthID, ok := auditIntegerField(after, "preauth_session_id")
				fieldsOK = ok && preAuthID > 0 && auditExactFields(after, "absolute_expires_at", "auth_version", "binding", "created_at", "global_epoch", "idle_expires_at", "last_seen_at", "preauth_session_id", "user_id")
			}
			if created != event.occurred || !fieldsOK {
				return nil, nil, ErrAuditIntegrity
			}
		} else {
			oldSessionID, ok := auditIntegerField(after, "session_id")
			if !ok || oldSessionID != event.id || !auditExactFields(after, "absolute_expires_at", "auth_version", "binding", "created_at", "global_epoch", "idle_expires_at", "last_seen_at", "session_id", "user_id") {
				return nil, nil, ErrAuditIntegrity
			}
			if event.action == "session.reissue" && verifySessionReissueCause(ctx, tx, event.eventID, event.actor) != nil {
				return nil, nil, ErrAuditIntegrity
			}
		}
		events[event.id] = credentialCreation{eventID: event.eventID, userID: userID, authVersion: authVersion, globalEpoch: epoch, createdAt: created, absoluteExpires: absolute}
		projections[event.id] = projection
	}
	return events, projections, nil
}

func verifySessionReissueCause(ctx context.Context, tx *sql.Tx, eventID, userID int64) error {
	var actor sql.NullInt64
	var targetType, targetID, action, afterJSON string
	if err := tx.QueryRowContext(ctx, `SELECT actor_user_id, target_type, target_id, action, after_json FROM m1_audit_events WHERE event_id = ?`, eventID-1).Scan(&actor, &targetType, &targetID, &action, &afterJSON); err != nil {
		return ErrAuditIntegrity
	}
	targetUserID, targetOK := auditPositiveDecimal(targetID)
	var after map[string]interface{}
	decodeOK := decodeCanonicalObject(afterJSON, &after) == nil
	afterState, afterOK := readUserAuditState(userID, after)
	if !actor.Valid || actor.Int64 != userID || !targetOK || targetUserID != userID || targetType != "user" ||
		(action != "user.password.change" && action != "user.promote" && action != "user.demote") || !decodeOK || !afterOK || afterState.AuthVersion <= 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) sessionMutableAuditState(projection sessionCredentialProjection) map[string]interface{} {
	return map[string]interface{}{
		"absolute_expires_at": projection.AbsoluteExpiresAt,
		"binding":             m.sessionCredentialBinding(projection),
		"idle_expires_at":     projection.IdleExpiresAt,
		"last_seen_at":        projection.LastSeenAt,
	}
}

func readSessionMutableAuditState(value map[string]interface{}) (absolute, idle, lastSeen int64, binding string, ok bool) {
	absolute, absoluteOK := auditIntegerField(value, "absolute_expires_at")
	idle, idleOK := auditIntegerField(value, "idle_expires_at")
	lastSeen, lastOK := auditIntegerField(value, "last_seen_at")
	binding, bindingOK := auditStringField(value, "binding")
	ok = auditExactFields(value, "absolute_expires_at", "binding", "idle_expires_at", "last_seen_at") &&
		absoluteOK && absolute > 0 && idleOK && idle > 0 && lastOK && lastSeen > 0 && bindingOK && validLowerHex(binding, sha256.Size*2)
	return
}

func (m *Manager) verifySessionMutableProjectionsTx(ctx context.Context, tx *sql.Tx, afterEventID int64, creations map[int64]credentialCreation, projections map[int64]sessionCredentialProjection) error {
	epochTransitions, err := readGlobalEpochTransitionsTx(ctx, tx, afterEventID)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, target_id, action, before_json, after_json FROM m1_audit_events WHERE event_id > ? AND target_type = 'session' AND action IN ('session.use', 'session.policy_tighten') ORDER BY event_id`, afterEventID)
	if err != nil {
		return ErrAuditIntegrity
	}
	for rows.Next() {
		var eventID, occurred int64
		var actor sql.NullInt64
		var targetID, action, beforeJSON, afterJSON string
		if err := rows.Scan(&eventID, &occurred, &actor, &targetID, &action, &beforeJSON, &afterJSON); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		id, idOK := auditPositiveDecimal(targetID)
		current, exists := projections[id]
		creation, creationExists := creations[id]
		var before, after map[string]interface{}
		if !idOK || !exists || !creationExists || eventID <= afterEventID || eventID <= creation.eventID || decodeCanonicalObject(beforeJSON, &before) != nil || decodeCanonicalObject(afterJSON, &after) != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		beforeAbsolute, beforeIdle, beforeLast, beforeBinding, beforeOK := readSessionMutableAuditState(before)
		afterAbsolute, afterIdle, afterLast, afterBinding, afterOK := readSessionMutableAuditState(after)
		if !beforeOK || !afterOK || current.AbsoluteExpiresAt != beforeAbsolute || current.IdleExpiresAt != beforeIdle || current.LastSeenAt != beforeLast ||
			subtle.ConstantTimeCompare([]byte(beforeBinding), []byte(m.sessionCredentialBinding(current))) != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		next := current
		next.AbsoluteExpiresAt, next.IdleExpiresAt, next.LastSeenAt = afterAbsolute, afterIdle, afterLast
		if !validSessionCredentialProjection(next) || subtle.ConstantTimeCompare([]byte(afterBinding), []byte(m.sessionCredentialBinding(next))) != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		switch action {
		case "session.use":
			beforeWindow, afterWindow := beforeIdle-beforeLast, afterIdle-afterLast
			minimumInterval := LastUseWriteInterval.Microseconds()
			if halfWindow := beforeWindow / 2; halfWindow < minimumInterval {
				minimumInterval = halfWindow
			}
			expectedWindow := beforeWindow
			if remaining := beforeAbsolute - afterLast; remaining < expectedWindow {
				expectedWindow = remaining
			}
			if !actor.Valid || actor.Int64 != current.UserID || afterLast != occurred || afterLast <= beforeLast || afterLast >= beforeIdle ||
				beforeWindow <= 0 || minimumInterval <= 0 || afterLast-beforeLast < minimumInterval || afterWindow != expectedWindow ||
				afterIdle < beforeIdle || afterAbsolute != beforeAbsolute ||
				epochInvalidatedBetween(epochTransitions, creation.globalEpoch, creation.eventID, eventID) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		case "session.policy_tighten":
			if actor.Valid || afterLast != beforeLast || afterIdle > beforeIdle || afterAbsolute > beforeAbsolute || afterIdle == beforeIdle && afterAbsolute == beforeAbsolute {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		default:
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		projections[id] = next
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	for id, projection := range projections {
		durable, _, err := readSessionCredentialProjection(ctx, tx, id)
		if err != nil || subtle.ConstantTimeCompare([]byte(m.sessionCredentialBinding(durable)), []byte(m.sessionCredentialBinding(projection))) != 1 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

type globalEpochTransition struct {
	eventID int64
	before  int64
	after   int64
}

func readGlobalEpochTransitionsTx(ctx context.Context, tx *sql.Tx, afterEventID int64) ([]globalEpochTransition, error) {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, before_json, after_json FROM m1_audit_events WHERE event_id > ? AND action IN ('session.global_invalidate', 'operator.restore_finalize') ORDER BY event_id`, afterEventID)
	if err != nil {
		return nil, ErrAuditIntegrity
	}
	defer rows.Close()
	transitions := make([]globalEpochTransition, 0)
	for rows.Next() {
		var transition globalEpochTransition
		var beforeJSON, afterJSON string
		var before, after map[string]interface{}
		if err := rows.Scan(&transition.eventID, &beforeJSON, &afterJSON); err != nil ||
			decodeCanonicalObject(beforeJSON, &before) != nil || decodeCanonicalObject(afterJSON, &after) != nil {
			return nil, ErrAuditIntegrity
		}
		var beforeOK, afterOK bool
		transition.before, beforeOK = auditIntegerField(before, "global_epoch")
		transition.after, afterOK = auditIntegerField(after, "global_epoch")
		if !beforeOK || !afterOK || transition.eventID <= afterEventID || transition.before < 0 || transition.after != transition.before+1 {
			return nil, ErrAuditIntegrity
		}
		transitions = append(transitions, transition)
	}
	if err := rows.Err(); err != nil {
		return nil, ErrAuditIntegrity
	}
	return transitions, nil
}

func epochInvalidatedBetween(transitions []globalEpochTransition, epoch, creationEventID, useEventID int64) bool {
	for _, transition := range transitions {
		if transition.eventID > creationEventID && transition.eventID < useEventID && transition.before >= epoch {
			return true
		}
	}
	return false
}

func (m *Manager) tokenMutableAuditState(projection tokenCredentialProjection) map[string]interface{} {
	return map[string]interface{}{"binding": m.tokenCredentialBinding(projection), "last_used_at": nullableInt64Value(projection.LastUsedAt)}
}

func nullableInt64Value(value sql.NullInt64) interface{} {
	if !value.Valid {
		return nil
	}
	return value.Int64
}

func readTokenMutableAuditState(value map[string]interface{}) (lastUsed *int64, binding string, ok bool) {
	lastUsed, lastOK := auditNullableIntegerField(value, "last_used_at")
	binding, bindingOK := auditStringField(value, "binding")
	ok = auditExactFields(value, "binding", "last_used_at") && lastOK && (lastUsed == nil || *lastUsed > 0) && bindingOK && validLowerHex(binding, sha256.Size*2)
	return
}

func (m *Manager) verifyTokenMutableProjectionsTx(ctx context.Context, tx *sql.Tx, afterEventID int64, creations map[int64]credentialCreation, projections map[int64]tokenCredentialProjection) error {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, target_id, before_json, after_json FROM m1_audit_events WHERE event_id > ? AND target_type = 'api_token' AND action = 'token.use' ORDER BY event_id`, afterEventID)
	if err != nil {
		return ErrAuditIntegrity
	}
	for rows.Next() {
		var eventID, occurred int64
		var actor sql.NullInt64
		var targetID, beforeJSON, afterJSON string
		if err := rows.Scan(&eventID, &occurred, &actor, &targetID, &beforeJSON, &afterJSON); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		id, idOK := auditPositiveDecimal(targetID)
		current, exists := projections[id]
		creation, creationExists := creations[id]
		var before, after map[string]interface{}
		if !idOK || !exists || !creationExists || eventID <= afterEventID || eventID <= creation.eventID || !actor.Valid || actor.Int64 != current.UserID ||
			decodeCanonicalObject(beforeJSON, &before) != nil || decodeCanonicalObject(afterJSON, &after) != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		beforeLast, beforeBinding, beforeOK := readTokenMutableAuditState(before)
		afterLast, afterBinding, afterOK := readTokenMutableAuditState(after)
		if !beforeOK || !afterOK || nullableInt64Value(current.LastUsedAt) != nullablePointerValue(beforeLast) ||
			subtle.ConstantTimeCompare([]byte(beforeBinding), []byte(m.tokenCredentialBinding(current))) != 1 || afterLast == nil || *afterLast != occurred ||
			(beforeLast != nil && *afterLast <= *beforeLast) || *afterLast < current.CreatedAt ||
			(beforeLast == nil && *afterLast-current.CreatedAt < LastUseWriteInterval.Microseconds()) ||
			(beforeLast != nil && *afterLast-*beforeLast < LastUseWriteInterval.Microseconds()) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		next := current
		next.LastUsedAt = sql.NullInt64{Int64: *afterLast, Valid: true}
		if subtle.ConstantTimeCompare([]byte(afterBinding), []byte(m.tokenCredentialBinding(next))) != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		projections[id] = next
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	for id, projection := range projections {
		durable, _, err := readTokenCredentialProjection(ctx, tx, id)
		if err != nil || subtle.ConstantTimeCompare([]byte(m.tokenCredentialBinding(durable)), []byte(m.tokenCredentialBinding(projection))) != 1 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func nullablePointerValue(value *int64) interface{} {
	if value == nil {
		return nil
	}
	return *value
}

func (m *Manager) readPostRestoreTokenEvents(ctx context.Context, tx *sql.Tx, afterEventID, cutoff int64) (map[int64]credentialCreation, map[int64]tokenCredentialProjection, error) {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, target_id, actor_user_id, after_json FROM m1_audit_events WHERE event_id > ? AND target_type = 'api_token' AND action = 'token.create' AND result = 'success' ORDER BY event_id`, afterEventID)
	if err != nil {
		return nil, nil, ErrAuditIntegrity
	}
	type storedEvent struct {
		eventID  int64
		occurred int64
		id       int64
		actor    int64
		after    map[string]interface{}
	}
	stored := make([]storedEvent, 0)
	seen := make(map[int64]struct{})
	for rows.Next() {
		var eventID int64
		var targetID, afterJSON string
		var actor sql.NullInt64
		var occurred int64
		if err := rows.Scan(&eventID, &occurred, &targetID, &actor, &afterJSON); err != nil {
			return nil, nil, ErrAuditIntegrity
		}
		id, ok := auditPositiveDecimal(targetID)
		if !ok || id <= cutoff || eventID <= afterEventID || !actor.Valid {
			return nil, nil, ErrAuditIntegrity
		}
		if _, duplicate := seen[id]; duplicate {
			_ = rows.Close()
			return nil, nil, ErrAuditIntegrity
		}
		var after map[string]interface{}
		if decodeCanonicalObject(afterJSON, &after) != nil || !auditExactFields(after, "auth_version", "binding", "created_at", "expires_at", "scopes", "user_id") {
			_ = rows.Close()
			return nil, nil, ErrAuditIntegrity
		}
		seen[id] = struct{}{}
		stored = append(stored, storedEvent{eventID: eventID, occurred: occurred, id: id, actor: actor.Int64, after: after})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, nil, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return nil, nil, ErrAuditIntegrity
	}
	events := make(map[int64]credentialCreation, len(stored))
	projections := make(map[int64]tokenCredentialProjection, len(stored))
	for _, event := range stored {
		after := event.after
		userID, userOK := auditIntegerField(after, "user_id")
		authVersion, authOK := auditIntegerField(after, "auth_version")
		created, createdOK := auditIntegerField(after, "created_at")
		expires, expiresOK := auditIntegerField(after, "expires_at")
		scopes, scopesOK := auditStringField(after, "scopes")
		binding, bindingOK := auditStringField(after, "binding")
		projection, durableExpires, projectionErr := readTokenCredentialProjection(ctx, tx, event.id)
		projection.ExpiresAt = expires
		projection.LastUsedAt = sql.NullInt64{}
		if !userOK || !authOK || !createdOK || !expiresOK || !scopesOK || !bindingOK || projectionErr != nil || event.actor != userID || event.occurred != created ||
			projection.UserID != userID || projection.AuthVersion != authVersion || projection.CreatedAt != created || projection.Scopes != scopes ||
			durableExpires != expires || subtle.ConstantTimeCompare([]byte(binding), []byte(m.tokenCredentialBinding(projection))) != 1 {
			return nil, nil, ErrAuditIntegrity
		}
		events[event.id] = credentialCreation{eventID: event.eventID, userID: userID, authVersion: authVersion, createdAt: created, absoluteExpires: expires}
		projections[event.id] = projection
	}
	return events, projections, nil
}

func verifyPostRestoreSessionRows(ctx context.Context, tx *sql.Tx, cutoff int64, events map[int64]credentialCreation) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, user_id, auth_version FROM m1_sessions WHERE id > ? ORDER BY id`, cutoff)
	if err != nil {
		return ErrAuditIntegrity
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var id, authVersion int64
		var userID sql.NullInt64
		if err := rows.Scan(&id, &userID, &authVersion); err != nil {
			return ErrAuditIntegrity
		}
		if !userID.Valid {
			if authVersion != 0 {
				return ErrAuditIntegrity
			}
			continue
		}
		if _, ok := events[id]; !ok {
			return ErrAuditIntegrity
		}
		found++
	}
	if err := rows.Err(); err != nil || found != len(events) {
		return ErrAuditIntegrity
	}
	return nil
}

func verifyPostRestoreTokenRows(ctx context.Context, tx *sql.Tx, cutoff int64, events map[int64]credentialCreation) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m1_api_tokens WHERE id > ? ORDER BY id`, cutoff)
	if err != nil {
		return ErrAuditIntegrity
	}
	defer rows.Close()
	found := 0
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return ErrAuditIntegrity
		}
		if _, ok := events[id]; !ok {
			return ErrAuditIntegrity
		}
		found++
	}
	if err := rows.Err(); err != nil || found != len(events) {
		return ErrAuditIntegrity
	}
	return nil
}
