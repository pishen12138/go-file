package authn

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go-file/internal/migrate"
)

var sensitiveAuditNameParts = []string{
	"password", "passwd", "token", "authorization", "secret", "cookie",
	"csrf", "credential", "apikey", "keymaterial", "privatekey", "signingkey",
	"pwd", "capability", "referer", "referrer",
}

const (
	maxAuditValueDepth   = 8
	maxAuditValueNodes   = 256
	maxAuditStringBytes  = 4096
	maxAuditPayloadBytes = 16 << 10
)

var auditReasonCodes = map[string]bool{
	"active_content":                       true,
	"api_token_created":                    true,
	"api_token_revoked":                    true,
	"audit_integrity_probe":                true,
	"authenticated_session_created":        true,
	"capacity_limit":                       true,
	"concurrency_limit":                    true,
	"credentials_revoked":                  true,
	"credentials_rejected":                 true,
	"credential_rejected":                  true,
	"current_session_revoked":              true,
	"expected_size_required":               true,
	"file_too_large":                       true,
	"global_session_epoch_incremented":     true,
	"initial_administrator_created":        true,
	"invalid_request":                      true,
	"insufficient_scope":                   true,
	"interrupted_upload_rolled_back":       true,
	"password_verified":                    true,
	"password_changed_credentials_revoked": true,
	"password_reset_required":              true,
	"parser_limit":                         true,
	"payload_io":                           true,
	"placement_failure":                    true,
	"preauth_rejected":                     true,
	"query_shape_probe":                    true,
	"request_failed":                       true,
	"store_failure":                        true,
	"session_credential_rotated":           true,
	"size_mismatch":                        true,
	"scope_rejected":                       true,
	"type_mismatch":                        true,
	"unauthenticated":                      true,
	"unsafe_storage":                       true,
	"upload_committed":                     true,
	"upload_failed":                        true,
	"upload_rejected":                      true,
	"upload_reservation_created":           true,
	"user_disabled":                        true,
	"administrator_demoted":                true,
	"administrator_reset_password":         true,
	"ambiguous_credentials":                true,
	"authentication_method_rejected":       true,
	"bootstrap_already_complete":           true,
	"bootstrap_request_rejected":           true,
	"bootstrap_secret_rejected":            true,
	"credentials_missing":                  true,
	"csrf_rejected":                        true,
	"origin_rejected":                      true,
	"ordinary_user_created":                true,
	"user_enabled":                         true,
	"user_promoted":                        true,
	"verification_failure":                 true,
}

type storedAuditEvent struct {
	EventID     int64           `json:"event_id"`
	OccurredAt  int64           `json:"occurred_at"`
	ActorUserID *int64          `json:"actor_user_id"`
	AuthMethod  string          `json:"auth_method"`
	TargetType  string          `json:"target_type"`
	TargetID    string          `json:"target_id"`
	Action      string          `json:"action"`
	Result      string          `json:"result"`
	Reason      string          `json:"reason"`
	RequestID   string          `json:"request_id"`
	Source      string          `json:"source_channel"`
	Before      json.RawMessage `json:"before"`
	After       json.RawMessage `json:"after"`
}

// appendActorAudit revalidates the backing credential in the append transaction.
// Callers construct events from package-owned facts, never from public input.
func (m *Manager) appendActorAudit(ctx context.Context, actor Actor, metadata AuditMetadata, event auditEvent) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return err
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
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	userID := validated.UserID
	if err := m.appendAuditTx(ctx, tx, m.now(), auditRecord{ActorUserID: &userID, AuthMethod: validated.Method, Metadata: metadata, Event: event}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) appendAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, record auditRecord) error {
	var lastID int64
	var previousHash, anchor []byte
	var installed sql.NullInt64
	query := `SELECT h.last_event_id, h.last_event_hash, h.anchor_hmac, i.installed_at FROM m1_audit_head h JOIN m1_install_state i ON i.id = h.id WHERE h.id = 1`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query).Scan(&lastID, &previousHash, &anchor, &installed); err == sql.ErrNoRows {
		return ErrAuditIntegrity
	} else if err != nil {
		return ErrAudit
	}
	if lastID < 0 || len(previousHash) != 32 || len(anchor) != 32 || subtle.ConstantTimeCompare(anchor, m.auditAnchor(lastID, previousHash)) != 1 || lastID == int64(^uint64(0)>>1) {
		return ErrAuditIntegrity
	}
	// Appends authenticate the anchored tail in constant work. Startup and the
	// explicit verifier remain responsible for checking the complete history.
	if err := m.verifyAuditAppendTailTx(ctx, tx, lastID, previousHash, installed.Valid, record); err != nil {
		return err
	}
	eventID := lastID + 1
	stored, beforeJSON, afterJSON, canonical, err := canonicalAuditEvent(eventID, now, record)
	if err != nil {
		return err
	}
	eventHash := keyedHMAC(m.keys.Audit, "audit-event", previousHash, canonical)
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events
		(event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		stored.EventID, stored.OccurredAt, nullableInt64(stored.ActorUserID), stored.AuthMethod, stored.TargetType,
		stored.TargetID, stored.Action, stored.Result, stored.Reason, stored.RequestID,
		stored.Source, string(beforeJSON), string(afterJSON), previousHash, eventHash)
	if err != nil {
		return ErrAudit
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAudit
	}
	newAnchor := m.auditAnchor(eventID, eventHash)
	update, err := tx.ExecContext(ctx, `UPDATE m1_audit_head SET last_event_id = ?, last_event_hash = ?, anchor_hmac = ?, updated_at = ? WHERE id = 1 AND last_event_id = ? AND last_event_hash = ? AND anchor_hmac = ?`,
		eventID, eventHash, newAnchor, stored.OccurredAt, lastID, previousHash, anchor)
	if err != nil {
		return ErrAudit
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return ErrAudit
	}
	return nil
}

func (m *Manager) verifyAuditAppendTailTx(ctx context.Context, tx *sql.Tx, headID int64, headHash []byte, installed bool, record auditRecord) error {
	if headID == 0 {
		if !allZero(headHash) || record.Event.Action != "install.bootstrap" && !preinstallBootstrapDenial(record) {
			return ErrAuditIntegrity
		}
		if installed && preinstallBootstrapDenial(record) {
			return ErrAuditIntegrity
		}
		var eventID int64
		err := tx.QueryRowContext(ctx, `SELECT event_id FROM m1_audit_events LIMIT 1`).Scan(&eventID)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return ErrAudit
		}
		return ErrAuditIntegrity
	}

	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, headID)
	eventID, _, eventHash, err := m.verifyAuditEventRow(row)
	if err != nil {
		return err
	}
	if eventID != headID || subtle.ConstantTimeCompare(eventHash, headHash) != 1 {
		return ErrAuditIntegrity
	}
	if !installed {
		if record.Event.Action != "install.bootstrap" && !preinstallBootstrapDenial(record) {
			return ErrAuditIntegrity
		}
		return nil
	}
	if record.Event.Action == "install.bootstrap" {
		var bootstrapEvents int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'install.bootstrap'`).Scan(&bootstrapEvents); err != nil || bootstrapEvents != 0 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func preinstallBootstrapDenial(record auditRecord) bool {
	return record.AuthMethod == AuthMethodBootstrap && record.ActorUserID == nil && record.Event.TargetType == "bootstrap" &&
		record.Event.Action == "auth.denied" && record.Event.Result == "denied" &&
		auditReasonIn(record.Event.Reason, "bootstrap_request_rejected", "bootstrap_secret_rejected")
}

func (m *Manager) initializeAuditHead(ctx context.Context, tx *sql.Tx, now time.Time) error {
	zero := make([]byte, 32)
	anchor := m.auditAnchor(0, zero)
	statement := `INSERT OR IGNORE INTO m1_audit_head (id, last_event_id, last_event_hash, anchor_hmac, updated_at) VALUES (1, 0, ?, ?, ?)`
	if m.dialect == migrate.MySQL {
		statement = `INSERT IGNORE INTO m1_audit_head (id, last_event_id, last_event_hash, anchor_hmac, updated_at) VALUES (1, 0, ?, ?, ?)`
	}
	if _, err := tx.ExecContext(ctx, statement, zero, anchor, now.UnixMicro()); err != nil {
		return ErrAudit
	}
	return nil
}

func (m *Manager) auditAnchor(eventID int64, eventHash []byte) []byte {
	// A later external checkpoint is still required to detect restoration of a
	// complete, previously valid database snapshot. The local anchor detects
	// deletion, truncation, and head rollback that cannot recompute this HMAC.
	return keyedHMAC(m.keys.Audit, "audit-head-anchor", encodeInt64(1), encodeInt64(eventID), eventHash)
}

func (m *Manager) verifyAuditPresence(ctx context.Context, query rowQueryer) error {
	var installed sql.NullInt64
	var eventID int64
	var eventHash, anchor []byte
	if err := query.QueryRowContext(ctx, `SELECT i.installed_at, h.last_event_id, h.last_event_hash, h.anchor_hmac FROM m1_install_state i JOIN m1_audit_head h ON h.id = i.id WHERE i.id = 1`).Scan(&installed, &eventID, &eventHash, &anchor); err != nil || !installed.Valid || eventID <= 0 || len(eventHash) != 32 || len(anchor) != 32 || subtle.ConstantTimeCompare(anchor, m.auditAnchor(eventID, eventHash)) != 1 {
		return ErrAuditIntegrity
	}
	row := query.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, eventID)
	durableID, _, durableHash, err := m.verifyAuditEventRow(row)
	if err != nil || durableID != eventID || subtle.ConstantTimeCompare(durableHash, eventHash) != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func canonicalAuditEvent(eventID int64, now time.Time, record auditRecord) (storedAuditEvent, []byte, []byte, []byte, error) {
	return canonicalAuditEventWithHistory(eventID, now, record, false)
}

func canonicalHistoricalAuditEvent(eventID int64, now time.Time, record auditRecord) (storedAuditEvent, []byte, []byte, []byte, error) {
	return canonicalAuditEventWithHistory(eventID, now, record, true)
}

func canonicalAuditEventWithHistory(eventID int64, now time.Time, record auditRecord, historical bool) (storedAuditEvent, []byte, []byte, []byte, error) {
	event := record.Event
	if eventID <= 0 || (record.ActorUserID != nil && *record.ActorUserID <= 0) {
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	switch record.AuthMethod {
	case AuthMethodBootstrap, AuthMethodPassword, AuthMethodSession, AuthMethodAPIToken, AuthMethodSystem:
	default:
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	if !validAuditWord(event.TargetType, 191) || !validAuditText(event.TargetID, 255) ||
		!validAuditWord(event.Action, 191) || !validAuditReason(event.Reason) ||
		!validBoundedASCII(record.Metadata.RequestID, maxRequestIDLength) {
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	for _, value := range []string{event.TargetType, event.TargetID, event.Action, event.Reason, record.Metadata.RequestID} {
		if looksLikeRawCredential(value) {
			return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
		}
	}
	switch event.Result {
	case "success", "failure", "denied":
	default:
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	switch record.Metadata.Source {
	case SourceWeb, SourceAPI, SourceCLI, SourceSystem:
	default:
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	budget := auditValueBudget{remaining: maxAuditValueNodes}
	if err := validateAuditValue(event.Before, 0, &budget); err != nil {
		return storedAuditEvent{}, nil, nil, nil, err
	}
	if err := validateAuditValue(event.After, 0, &budget); err != nil {
		return storedAuditEvent{}, nil, nil, nil, err
	}
	if err := validateAuditSchema(record); err != nil {
		if !historical || validateLegacyHistoricalAuditSchema(record) != nil {
			return storedAuditEvent{}, nil, nil, nil, err
		}
	}
	if event.Before == nil {
		event.Before = map[string]interface{}{}
	}
	if event.After == nil {
		event.After = map[string]interface{}{}
	}
	beforeJSON, err := json.Marshal(event.Before)
	if err != nil {
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	afterJSON, err := json.Marshal(event.After)
	if err != nil {
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	if len(beforeJSON)+len(afterJSON) > maxAuditPayloadBytes {
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	stored := storedAuditEvent{
		EventID: eventID, OccurredAt: now.UTC().UnixMicro(), ActorUserID: record.ActorUserID,
		AuthMethod: string(record.AuthMethod), TargetType: event.TargetType,
		TargetID: event.TargetID, Action: event.Action, Result: event.Result,
		Reason: event.Reason, RequestID: record.Metadata.RequestID, Source: string(record.Metadata.Source),
		Before: beforeJSON, After: afterJSON,
	}
	canonical, err := json.Marshal(stored)
	if err != nil {
		return storedAuditEvent{}, nil, nil, nil, ErrInvalidAuditEvent
	}
	return stored, beforeJSON, afterJSON, canonical, nil
}

func validateAuditSchema(record auditRecord) error {
	event := record.Event
	valid := false
	switch event.Action {
	case "install.bootstrap":
		userID, targetOK := auditPositiveDecimal(event.TargetID)
		username, usernameOK := auditStringField(event.After, "username")
		role, roleOK := auditStringField(event.After, "role")
		status, statusOK := auditStringField(event.After, "status")
		valid = event.TargetType == "user" && event.Result == "success" && event.Reason == "initial_administrator_created" &&
			record.AuthMethod == AuthMethodBootstrap && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK &&
			auditExactFields(event.Before) && auditExactFields(event.After, "username", "role", "status") &&
			usernameOK && validateUsername(username) == nil && roleOK && role == RoleAdmin && statusOK && status == UserStatusActive

	case "session.login":
		userID, userOK := auditIntegerField(event.After, "user_id")
		preAuthID, preAuthOK := auditIntegerField(event.After, "preauth_session_id")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "session" && event.Result == "success" && event.Reason == "password_verified" &&
			record.AuthMethod == AuthMethodPassword && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK &&
			auditExactFields(event.Before) && auditExactFields(event.After, "preauth_session_id", "user_id") &&
			userOK && userID > 0 && preAuthOK && preAuthID > 0

	case "session.rotate":
		oldID, oldOK := auditIntegerField(event.Before, "session_id")
		newID, newOK := auditIntegerField(event.After, "session_id")
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "session" && event.Result == "success" && event.Reason == "session_credential_rotated" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && targetOK && newID == targetID &&
			auditExactFields(event.Before, "session_id") && auditExactFields(event.After, "session_id") && oldOK && oldID > 0 && newOK && newID > 0

	case "session.logout":
		before, beforeOK := auditBoolField(event.Before, "revoked")
		after, afterOK := auditBoolField(event.After, "revoked")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "session" && event.Result == "success" && event.Reason == "current_session_revoked" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && targetOK &&
			auditExactFields(event.Before, "revoked") && auditExactFields(event.After, "revoked") && beforeOK && !before && afterOK && after

	case "auth.denied":
		methodOK := (event.TargetType == "login" && record.AuthMethod == AuthMethodPassword && auditReasonIn(event.Reason, "preauth_rejected", "credentials_rejected")) ||
			(event.TargetType == "session" && record.AuthMethod == AuthMethodSession && event.Reason == "credential_rejected") ||
			(event.TargetType == "api_token" && record.AuthMethod == AuthMethodAPIToken && auditReasonIn(event.Reason, "credential_rejected", "scope_rejected")) ||
			(event.TargetType == "bootstrap" && record.AuthMethod == AuthMethodBootstrap && auditReasonIn(event.Reason, "bootstrap_request_rejected", "bootstrap_secret_rejected", "bootstrap_already_complete")) ||
			(event.TargetType == "login" && record.AuthMethod == AuthMethodPassword && auditReasonIn(event.Reason, "ambiguous_credentials", "credentials_missing", "csrf_rejected", "origin_rejected")) ||
			(event.TargetType == "session" && record.AuthMethod == AuthMethodSession && auditReasonIn(event.Reason, "ambiguous_credentials", "authentication_method_rejected", "credentials_missing", "csrf_rejected", "origin_rejected")) ||
			(event.TargetType == "api_token" && record.AuthMethod == AuthMethodAPIToken && auditReasonIn(event.Reason, "ambiguous_credentials", "authentication_method_rejected"))
		valid = event.Result == "denied" && record.ActorUserID == nil && methodOK && validLowerHex(event.TargetID, 64) &&
			auditExactFields(event.Before) && auditExactFields(event.After)

	case "token.create":
		userID, userOK := auditIntegerField(event.After, "user_id")
		authVersion, authOK := auditIntegerField(event.After, "auth_version")
		expiresAt, expiresOK := auditIntegerField(event.After, "expires_at")
		scopes, scopesOK := auditStringField(event.After, "scopes")
		_, scopeErr := parseScopes(scopes)
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "api_token" && event.Result == "success" && event.Reason == "api_token_created" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK &&
			auditExactFields(event.Before) && auditExactFields(event.After, "scopes", "user_id", "auth_version", "expires_at") &&
			userOK && userID > 0 && authOK && authVersion > 0 && expiresOK && expiresAt > 0 && scopesOK && scopeErr == nil

	case "token.revoke":
		beforeRevoked, beforeRevokedOK := auditBoolField(event.Before, "revoked")
		afterRevoked, afterRevokedOK := auditBoolField(event.After, "revoked")
		beforeUserID, beforeUserOK := auditIntegerField(event.Before, "user_id")
		afterUserID, afterUserOK := auditIntegerField(event.After, "user_id")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "api_token" && event.Result == "success" && event.Reason == "api_token_revoked" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID == beforeUserID && targetOK &&
			auditExactFields(event.Before, "revoked", "user_id") && auditExactFields(event.After, "revoked", "user_id") &&
			beforeRevokedOK && !beforeRevoked && afterRevokedOK && afterRevoked && beforeUserOK && beforeUserID > 0 && afterUserOK && afterUserID == beforeUserID

	case "user.password.change":
		oldAuth, oldAuthOK := auditIntegerField(event.Before, "auth_version")
		newAuth, newAuthOK := auditIntegerField(event.After, "auth_version")
		oldStatus, oldStatusOK := auditStringField(event.Before, "status")
		newStatus, newStatusOK := auditStringField(event.After, "status")
		oldUsername, oldUsernameOK := auditStringField(event.Before, "username")
		newUsername, newUsernameOK := auditStringField(event.After, "username")
		reset, resetOK := auditBoolField(event.After, "reset_required")
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "user" && event.Result == "success" && event.Reason == "password_changed_credentials_revoked" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID == targetID && targetOK &&
			auditExactFields(event.Before, "auth_version", "status", "username") && auditExactFields(event.After, "auth_version", "reset_required", "status", "username") &&
			oldAuthOK && oldAuth > 0 && newAuthOK && newAuth == oldAuth+1 && oldStatusOK && oldStatus == UserStatusActive && newStatusOK && newStatus == oldStatus &&
			oldUsernameOK && validateUsername(oldUsername) == nil && newUsernameOK && newUsername == oldUsername && resetOK && !reset

	case "user.password.reset":
		oldState, oldOK := readAuditPasswordState(event.Before, true)
		newState, newOK := readAuditPasswordState(event.After, true)
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "user" && event.Result == "success" && event.Reason == "administrator_reset_password" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && targetOK && oldOK && newOK &&
			newState.authVersion == oldState.authVersion+1 && !newState.resetRequired && newState.status == oldState.status && newState.username == oldState.username

	case "user.create":
		newState, newOK := readAuditUserState(event.After)
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "user" && event.Result == "success" && event.Reason == "ordinary_user_created" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && targetOK && targetID > 0 && auditExactFields(event.Before) && newOK &&
			newState.authVersion == 1 && !newState.resetRequired && newState.role == RoleUser && newState.status == UserStatusActive

	case "credentials.revoke", "user.enable", "user.disable", "user.promote", "user.demote", "user.password_reset.require":
		oldState, oldOK := readAuditUserState(event.Before)
		newState, newOK := readAuditUserState(event.After)
		_, targetOK := auditPositiveDecimal(event.TargetID)
		transitionOK := newState.authVersion == oldState.authVersion+1 && newState.username == oldState.username
		switch event.Action {
		case "credentials.revoke":
			transitionOK = transitionOK && event.Reason == "credentials_revoked" && newState.resetRequired == oldState.resetRequired && newState.role == oldState.role && newState.status == oldState.status
		case "user.disable":
			transitionOK = transitionOK && event.Reason == "user_disabled" && oldState.status != UserStatusDisabled && newState.status == UserStatusDisabled && newState.resetRequired == oldState.resetRequired && newState.role == oldState.role
		case "user.enable":
			transitionOK = transitionOK && event.Reason == "user_enabled" && oldState.status == UserStatusDisabled && newState.status == UserStatusActive && newState.resetRequired == oldState.resetRequired && newState.role == oldState.role
		case "user.demote":
			transitionOK = transitionOK && event.Reason == "administrator_demoted" && oldState.role == RoleAdmin && newState.role == RoleUser && newState.resetRequired == oldState.resetRequired && newState.status == oldState.status
		case "user.promote":
			transitionOK = transitionOK && event.Reason == "user_promoted" && oldState.role == RoleUser && newState.role == RoleAdmin && newState.resetRequired == oldState.resetRequired && newState.status == oldState.status
		case "user.password_reset.require":
			transitionOK = transitionOK && event.Reason == "password_reset_required" && !oldState.resetRequired && newState.resetRequired && newState.role == oldState.role && newState.status == oldState.status
		}
		valid = event.TargetType == "user" && event.Result == "success" && record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && targetOK && oldOK && newOK && transitionOK

	case "session.global_invalidate":
		oldEpoch, oldOK := auditIntegerField(event.Before, "global_epoch")
		newEpoch, newOK := auditIntegerField(event.After, "global_epoch")
		valid = event.TargetType == "install" && event.TargetID == "1" && event.Result == "success" && event.Reason == "global_session_epoch_incremented" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && auditExactFields(event.Before, "global_epoch") &&
			auditExactFields(event.After, "global_epoch") && oldOK && oldEpoch >= 0 && newOK && newEpoch == oldEpoch+1

	case "upload.reserved":
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		storageKey, storageOK := auditStringField(event.After, "storage_key")
		size, sizeOK := auditIntegerField(event.After, "size")
		valid = event.TargetType == "upload" && event.Result == "success" && event.Reason == "upload_reservation_created" && auditUploadActor(record, ownerID) &&
			validLowerHex(event.TargetID, 64) && auditExactFields(event.Before) && auditExactFields(event.After, "owner_id", "storage_key", "size") &&
			ownerOK && ownerID > 0 && storageOK && storageKey == event.TargetID && sizeOK && size >= 0

	case "upload.committed":
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		size, sizeOK := auditIntegerField(event.After, "size")
		sha256, shaOK := auditStringField(event.After, "sha256")
		durability, durabilityOK := auditStringField(event.After, "durability")
		valid = event.TargetType == "upload" && event.Result == "success" && event.Reason == "upload_committed" && auditUploadActor(record, ownerID) &&
			validLowerHex(event.TargetID, 64) && auditExactFields(event.Before) && auditExactFields(event.After, "owner_id", "size", "sha256", "durability") &&
			ownerOK && ownerID > 0 && sizeOK && size >= 0 && shaOK && validLowerHex(sha256, 64) && durabilityOK &&
			auditReasonIn(durability, "file_and_directory_synced", "file_synced_directory_unsupported")

	case "upload.failed":
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		storageKey, storageOK := auditStringField(event.After, "storage_key")
		artifactExpected, expectedOK := auditBoolField(event.Before, "artifact_expected")
		artifactIdentity, identityOK := auditStringField(event.Before, "artifact_identity")
		cleanupPending, cleanupOK := auditBoolField(event.After, "cleanup_pending")
		valid = event.TargetType == "upload" && event.Result == "failure" && auditUploadFailureReason(event.Reason) && auditUploadActor(record, ownerID) &&
			validLowerHex(event.TargetID, 64) && auditExactFields(event.Before, "artifact_expected", "artifact_identity") && auditExactFields(event.After, "cleanup_pending", "owner_id", "storage_key") &&
			ownerOK && ownerID > 0 && storageOK && storageKey == event.TargetID && expectedOK && identityOK && (artifactIdentity == "" || validLowerHex(artifactIdentity, 48)) && cleanupOK && (!cleanupPending || artifactExpected)

	case "upload.rejected":
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "upload" && event.Result == "denied" && auditUploadFailureReason(event.Reason) && auditUploadActor(record, ownerID) &&
			targetOK && targetID == ownerID && auditExactFields(event.Before) && auditExactFields(event.After, "owner_id") && ownerOK && ownerID > 0

	case "upload.recovery_rolled_back":
		valid = event.TargetType == "upload" && event.Result == "success" && event.Reason == "interrupted_upload_rolled_back" &&
			record.AuthMethod == AuthMethodSystem && record.Metadata.Source == SourceSystem && validLowerHex(event.TargetID, 64) &&
			auditExactFields(event.Before) && auditExactFields(event.After)
	}
	if !valid {
		return ErrInvalidAuditEvent
	}
	return nil
}

// validateLegacyHistoricalAuditSchema recognizes only schemas emitted by an
// earlier release. It is never used when appending a new event.
func validateLegacyHistoricalAuditSchema(record auditRecord) error {
	event := record.Event
	valid := false
	switch event.Action {
	case "token.create":
		userID, userOK := auditIntegerField(event.After, "user_id")
		authVersion, authOK := auditIntegerField(event.After, "auth_version")
		scopes, scopesOK := auditStringField(event.After, "scopes")
		_, scopeErr := parseScopes(scopes)
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "api_token" && event.Result == "success" && event.Reason == "api_token_created" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK &&
			auditExactFields(event.Before) && auditExactFields(event.After, "scopes", "user_id", "auth_version") &&
			userOK && userID > 0 && authOK && authVersion > 0 && scopesOK && scopeErr == nil
	case "upload.failed":
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		storageKey, storageOK := auditStringField(event.After, "storage_key")
		valid = event.TargetType == "upload" && event.Result == "failure" && auditUploadFailureReason(event.Reason) && auditUploadActor(record, ownerID) &&
			validLowerHex(event.TargetID, 64) && auditExactFields(event.Before) && auditExactFields(event.After, "owner_id", "storage_key") &&
			ownerOK && ownerID > 0 && storageOK && storageKey == event.TargetID
	}
	if !valid {
		return ErrInvalidAuditEvent
	}
	return nil
}

type auditUserState struct {
	authVersion   int64
	resetRequired bool
	role          string
	status        string
	username      string
}

func readAuditUserState(value map[string]interface{}) (auditUserState, bool) {
	state := auditUserState{}
	var authOK, resetOK, roleOK, statusOK, usernameOK bool
	state.authVersion, authOK = auditIntegerField(value, "auth_version")
	state.resetRequired, resetOK = auditBoolField(value, "reset_required")
	state.role, roleOK = auditStringField(value, "role")
	state.status, statusOK = auditStringField(value, "status")
	state.username, usernameOK = auditStringField(value, "username")
	valid := auditExactFields(value, "auth_version", "reset_required", "role", "status", "username") && authOK && state.authVersion > 0 &&
		resetOK && roleOK && validRole(state.role) && statusOK && validAuditUserStatus(state.status) && usernameOK && validateUsername(state.username) == nil
	return state, valid
}

type auditPasswordState struct {
	authVersion   int64
	resetRequired bool
	status        string
	username      string
}

func readAuditPasswordState(value map[string]interface{}, includeReset bool) (auditPasswordState, bool) {
	state := auditPasswordState{}
	var authOK, resetOK, statusOK, usernameOK bool
	state.authVersion, authOK = auditIntegerField(value, "auth_version")
	state.resetRequired, resetOK = auditBoolField(value, "reset_required")
	state.status, statusOK = auditStringField(value, "status")
	state.username, usernameOK = auditStringField(value, "username")
	names := []string{"auth_version", "status", "username"}
	if includeReset {
		names = append(names, "reset_required")
	}
	valid := auditExactFields(value, names...) && authOK && state.authVersion > 0 && statusOK && validAuditUserStatus(state.status) &&
		usernameOK && validateUsername(state.username) == nil && (!includeReset || resetOK)
	return state, valid
}

func auditExactFields(value map[string]interface{}, names ...string) bool {
	if len(value) != len(names) {
		return false
	}
	for _, name := range names {
		if _, ok := value[name]; !ok {
			return false
		}
	}
	return true
}

func auditIntegerField(value map[string]interface{}, name string) (int64, bool) {
	raw, ok := value[name]
	if !ok {
		return 0, false
	}
	switch typed := raw.(type) {
	case int:
		return int64(typed), true
	case int8:
		return int64(typed), true
	case int16:
		return int64(typed), true
	case int32:
		return int64(typed), true
	case int64:
		return typed, true
	case uint:
		if uint64(typed) <= uint64(^uint64(0)>>1) {
			return int64(typed), true
		}
	case uint8:
		return int64(typed), true
	case uint16:
		return int64(typed), true
	case uint32:
		return int64(typed), true
	case uint64:
		if typed <= uint64(^uint64(0)>>1) {
			return int64(typed), true
		}
	case json.Number:
		parsed, err := strconv.ParseInt(string(typed), 10, 64)
		return parsed, err == nil
	}
	return 0, false
}

func auditBoolField(value map[string]interface{}, name string) (bool, bool) {
	typed, ok := value[name].(bool)
	return typed, ok
}

func auditStringField(value map[string]interface{}, name string) (string, bool) {
	typed, ok := value[name].(string)
	return typed, ok
}

func auditPositiveDecimal(value string) (int64, bool) {
	parsed, err := strconv.ParseInt(value, 10, 64)
	return parsed, err == nil && parsed > 0 && strconv.FormatInt(parsed, 10) == value
}

func validLowerHex(value string, size int) bool {
	if len(value) != size {
		return false
	}
	for index := range value {
		if !((value[index] >= '0' && value[index] <= '9') || (value[index] >= 'a' && value[index] <= 'f')) {
			return false
		}
	}
	return true
}

func validAuditUserStatus(value string) bool {
	return value == UserStatusActive || value == UserStatusDisabled
}

func auditReasonIn(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}

func auditUploadActor(record auditRecord, ownerID int64) bool {
	return record.ActorUserID != nil && *record.ActorUserID == ownerID && (record.AuthMethod == AuthMethodSession || record.AuthMethod == AuthMethodAPIToken)
}

func auditUploadFailureReason(value string) bool {
	return auditReasonIn(value, "unauthenticated", "concurrency_limit", "capacity_limit", "file_too_large", "expected_size_required", "size_mismatch", "active_content", "type_mismatch", "parser_limit", "unsafe_storage", "placement_failure", "verification_failure", "payload_io", "store_failure", "invalid_request", "request_failed")
}

type auditValueBudget struct{ remaining int }

func validateAuditValue(value interface{}, depth int, budget *auditValueBudget) error {
	if budget == nil || budget.remaining <= 0 || depth > maxAuditValueDepth {
		return ErrInvalidAuditEvent
	}
	budget.remaining--
	switch typed := value.(type) {
	case nil, bool, float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return nil
	case json.Number:
		if len(typed) > maxAuditStringBytes {
			return ErrInvalidAuditEvent
		}
		return nil
	case string:
		if len(typed) > maxAuditStringBytes || !utf8.ValidString(typed) || looksLikeRawCredential(typed) {
			return ErrInvalidAuditEvent
		}
		for _, value := range typed {
			if unicode.IsControl(value) {
				return ErrInvalidAuditEvent
			}
		}
		return nil
	case map[string]interface{}:
		for key, child := range typed {
			if !validAuditWord(key, 191) || sensitiveAuditName(normalizeAuditName(key)) {
				return ErrInvalidAuditEvent
			}
			if err := validateAuditValue(child, depth+1, budget); err != nil {
				return err
			}
		}
		return nil
	case []interface{}:
		for _, child := range typed {
			if err := validateAuditValue(child, depth+1, budget); err != nil {
				return err
			}
		}
		return nil
	default:
		return ErrInvalidAuditEvent
	}
}

func sensitiveAuditName(value string) bool {
	for _, part := range sensitiveAuditNameParts {
		if strings.Contains(value, part) {
			return true
		}
	}
	return false
}

func looksLikeRawCredential(value string) bool {
	if strings.Contains(value, sessionPrefix) || strings.Contains(value, tokenPrefix) ||
		strings.Contains(value, "$argon2id$") || strings.Contains(value, "$2a$") ||
		strings.Contains(value, "$2b$") || strings.Contains(value, "$2y$") ||
		strings.Contains(strings.ToLower(value), "authorization:") || strings.Contains(strings.ToLower(value), "password=") {
		return true
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return err == nil && len(value) == 43 && len(decoded) == secretLength && base64.RawURLEncoding.EncodeToString(decoded) == value
}

func normalizeAuditName(value string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

func validAuditWord(value string, maximum int) bool {
	if !validBoundedASCII(value, maximum) {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		if !((character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') || character == '_' || character == '-' || character == ':' || character == '.') {
			return false
		}
	}
	return true
}

func validAuditText(value string, maximum int) bool {
	if value == "" || len(value) > maximum || !utf8.ValidString(value) || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func validAuditReason(value string) bool {
	return auditReasonCodes[value]
}

func nullableInt64(value *int64) interface{} {
	if value == nil {
		return nil
	}
	return *value
}

// VerifyAuditChain is the full historical complement to the O(1) append check.
// It verifies the anchored head, every event, contiguous event IDs, canonical
// keyed hashes, and installed-state non-erasure.
func (m *Manager) VerifyAuditChain(ctx context.Context) (int64, error) {
	if err := validateContext(ctx); err != nil {
		return 0, err
	}
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, ErrAuditIntegrity
	}
	defer rollback(tx)
	var installed sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT installed_at FROM m1_install_state WHERE id = 1`).Scan(&installed); err != nil && err != sql.ErrNoRows {
		return 0, ErrAuditIntegrity
	}
	var headID int64
	var headHash, anchor []byte
	err = tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash, &anchor)
	if err == sql.ErrNoRows && !installed.Valid {
		var events int64
		if countErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events`).Scan(&events); countErr == nil && events == 0 {
			return 0, nil
		}
	}
	if err != nil || headID < 0 || len(headHash) != 32 || len(anchor) != 32 || subtle.ConstantTimeCompare(anchor, m.auditAnchor(headID, headHash)) != 1 {
		return 0, ErrAuditIntegrity
	}
	if headID == 0 {
		if installed.Valid {
			return 0, ErrAuditIntegrity
		}
		var events int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events`).Scan(&events); err != nil || events != 0 {
			return 0, ErrAuditIntegrity
		}
		return 0, nil
	}
	if err := m.verifyAuditEventsTx(ctx, tx, headID, headHash); err != nil {
		return 0, err
	}
	var bootstrapEvents, invalidPreinstall int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'install.bootstrap'`).Scan(&bootstrapEvents); err != nil {
		return 0, ErrAuditIntegrity
	}
	if installed.Valid {
		if bootstrapEvents != 1 {
			return 0, ErrAuditIntegrity
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE event_id < (SELECT event_id FROM m1_audit_events WHERE action = 'install.bootstrap') AND NOT (action = 'auth.denied' AND auth_method = 'bootstrap' AND target_type = 'bootstrap' AND reason IN ('bootstrap_request_rejected', 'bootstrap_secret_rejected'))`).Scan(&invalidPreinstall); err != nil || invalidPreinstall != 0 {
			return 0, ErrAuditIntegrity
		}
	} else {
		if bootstrapEvents != 0 {
			return 0, ErrAuditIntegrity
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE NOT (action = 'auth.denied' AND auth_method = 'bootstrap' AND target_type = 'bootstrap' AND reason IN ('bootstrap_request_rejected', 'bootstrap_secret_rejected'))`).Scan(&invalidPreinstall); err != nil || invalidPreinstall != 0 {
			return 0, ErrAuditIntegrity
		}
	}
	return headID, nil
}

// RecordAuthenticationDenial records only package-defined boundary failures.
// It accepts no target identifier or free-form audit payload from callers.
func (m *Manager) RecordAuthenticationDenial(ctx context.Context, request AuthenticationDenialRequest) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return err
	}
	targetType := ""
	allowed := false
	switch request.Method {
	case AuthMethodBootstrap:
		targetType = "bootstrap"
		allowed = auditReasonIn(request.Reason, "bootstrap_request_rejected", "bootstrap_secret_rejected", "bootstrap_already_complete")
	case AuthMethodPassword:
		targetType = "login"
		allowed = auditReasonIn(request.Reason, "ambiguous_credentials", "credentials_missing", "csrf_rejected", "origin_rejected", "preauth_rejected")
	case AuthMethodSession:
		targetType = "session"
		allowed = auditReasonIn(request.Reason, "ambiguous_credentials", "authentication_method_rejected", "credentials_missing", "csrf_rejected", "origin_rejected")
	case AuthMethodAPIToken:
		targetType = "api_token"
		allowed = auditReasonIn(request.Reason, "ambiguous_credentials", "authentication_method_rejected")
	}
	if !allowed {
		return ErrInvalidInput
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrAudit
	}
	defer rollback(tx)
	now := m.now()
	if request.Method == AuthMethodBootstrap {
		if err := m.ensureInstallStateTx(ctx, tx, now.UnixMicro()); err != nil {
			return ErrAudit
		}
		if err := m.initializeAuditHead(ctx, tx, now); err != nil {
			return err
		}
	} else if err := m.verifyAuditPresence(ctx, tx); err != nil {
		return err
	}
	pseudonym := hex.EncodeToString(keyedHMAC(m.keys.Audit, "audit-boundary-denial", []byte(request.Method), []byte(targetType)))
	if err := m.appendDeniedAuthTx(ctx, tx, now, request.Method, targetType, pseudonym, request.Reason, metadata); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) verifyAuditEventsTx(ctx context.Context, tx *sql.Tx, expectedID int64, expectedHash []byte) error {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	previousHash := make([]byte, 32)
	var previousID int64
	for rows.Next() {
		eventID, storedPrevious, storedHash, err := m.verifyAuditEventRow(rows)
		if err != nil || eventID != previousID+1 || subtle.ConstantTimeCompare(previousHash, storedPrevious) != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		previousID = eventID
		previousHash = append(previousHash[:0], storedHash...)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	if previousID != expectedID || len(expectedHash) != 32 || subtle.ConstantTimeCompare(previousHash, expectedHash) != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

type auditEventScanner interface {
	Scan(...interface{}) error
}

func (m *Manager) verifyAuditEventRow(scanner auditEventScanner) (int64, []byte, []byte, error) {
	var eventID, occurred int64
	var actor sql.NullInt64
	var authMethod, targetType, action, result, requestID, source string
	var targetID, reason, beforeJSON, afterJSON sql.NullString
	var storedPrevious, storedHash []byte
	if err := scanner.Scan(&eventID, &occurred, &actor, &authMethod, &targetType, &targetID, &action, &result, &reason, &requestID, &source, &beforeJSON, &afterJSON, &storedPrevious, &storedHash); err == sql.ErrNoRows {
		return 0, nil, nil, ErrAuditIntegrity
	} else if err != nil {
		return 0, nil, nil, ErrAuditIntegrity
	}
	if len(storedPrevious) != 32 || len(storedHash) != 32 || !targetID.Valid || !reason.Valid || !beforeJSON.Valid || !afterJSON.Valid {
		return 0, nil, nil, ErrAuditIntegrity
	}
	var before, after map[string]interface{}
	if decodeCanonicalObject(beforeJSON.String, &before) != nil || decodeCanonicalObject(afterJSON.String, &after) != nil {
		return 0, nil, nil, ErrAuditIntegrity
	}
	var actorID *int64
	if actor.Valid {
		value := actor.Int64
		actorID = &value
	}
	record := auditRecord{ActorUserID: actorID, AuthMethod: AuthMethod(authMethod), Metadata: AuditMetadata{RequestID: requestID, Source: Source(source)}, Event: auditEvent{TargetType: targetType, TargetID: targetID.String, Action: action, Result: result, Reason: reason.String, Before: before, After: after}}
	_, canonicalBefore, canonicalAfter, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil || !bytes.Equal(canonicalBefore, []byte(beforeJSON.String)) || !bytes.Equal(canonicalAfter, []byte(afterJSON.String)) || subtle.ConstantTimeCompare(keyedHMAC(m.keys.Audit, "audit-event", storedPrevious, canonical), storedHash) != 1 {
		return 0, nil, nil, ErrAuditIntegrity
	}
	return eventID, storedPrevious, storedHash, nil
}

func decodeCanonicalObject(value string, destination *map[string]interface{}) error {
	decoder := json.NewDecoder(strings.NewReader(value))
	decoder.UseNumber()
	if err := decoder.Decode(destination); err != nil || *destination == nil {
		return ErrAuditIntegrity
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		return ErrAuditIntegrity
	}
	return nil
}
