package authn

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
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
	maxAuditStringBytes  = 16 << 10
	maxAuditPayloadBytes = 32 << 10
)

var auditReasonCodes = map[string]bool{
	"indexing_setting_changed":                          true,
	"active_content":                                    true,
	"api_token_created":                                 true,
	"api_token_revoked":                                 true,
	"api_credential_v2_created":                         true,
	"api_credential_v2_expired":                         true,
	"api_credential_v2_revoked":                         true,
	"api_credential_v2_use_recorded":                    true,
	"fresh_api_token_authority_enabled":                 true,
	"legacy_api_token_authority_disabled":               true,
	"group_created":                                     true,
	"group_deleted":                                     true,
	"group_replaced":                                    true,
	"membership_assigned":                               true,
	"membership_changed":                                true,
	"policy_override_initialized":                       true,
	"policy_override_replaced":                          true,
	"policy_override_cleared":                           true,
	"publication_block_cleared":                         true,
	"publication_block_cleared_for_publish":             true,
	"publication_blocked":                               true,
	"publication_created":                               true,
	"publication_hidden":                                true,
	"publication_public_id_rotated":                     true,
	"publication_republished":                           true,
	"publication_revoked":                               true,
	"publication_revoked_account_disabled":              true,
	"publication_revoked_resource_recycled":             true,
	"publication_revoked_restore":                       true,
	"publication_unhidden":                              true,
	"publication_unpublished":                           true,
	"purge_identity_mismatch":                           true,
	"purge_intent_recorded":                             true,
	"purge_job_claimed":                                 true,
	"purge_completed":                                   true,
	"purge_outcome_unknown":                             true,
	"restored_v2_credentials_invalidated":               true,
	"restored_password_invalidated":                     true,
	"user_credentials_revoked":                          true,
	"audit_integrity_probe":                             true,
	"authenticated_session_created":                     true,
	"capacity_limit":                                    true,
	"concurrency_limit":                                 true,
	"credentials_revoked":                               true,
	"credentials_rejected":                              true,
	"credential_rejected":                               true,
	"credential_expired":                                true,
	"current_session_revoked":                           true,
	"expected_size_required":                            true,
	"file_too_large":                                    true,
	"global_session_epoch_incremented":                  true,
	"initial_administrator_created":                     true,
	"invalid_request":                                   true,
	"insufficient_scope":                                true,
	"interrupted_upload_rolled_back":                    true,
	"password_verified":                                 true,
	"password_changed_credentials_revoked":              true,
	"password_verifier_rehashed":                        true,
	"password_reset_required":                           true,
	"parser_limit":                                      true,
	"payload_io":                                        true,
	"placement_failure":                                 true,
	"preauth_consumed":                                  true,
	"preauth_created":                                   true,
	"preauth_deleted":                                   true,
	"preauth_expired":                                   true,
	"preauth_rejected":                                  true,
	"query_shape_probe":                                 true,
	"request_failed":                                    true,
	"resource_created":                                  true,
	"resource_adopted":                                  true,
	"resource_deleted":                                  true,
	"permanent_delete_requested":                        true,
	"resource_restored":                                 true,
	"resource_projection_authenticated":                 true,
	"operator_accepted_legacy_unauthenticated_metadata": true,
	"restored_artifact_rebound":                         true,
	"restored_artifact_rebind_prepared":                 true,
	"restored_credentials_invalidated":                  true,
	"restored_operation_started":                        true,
	"legacy_share_disabled":                             true,
	"legacy_authority_sealed":                           true,
	"legacy_user_authority_sealed":                      true,
	"operator_http_listener_bound":                      true,
	"cleartext_http_enabled":                            true,
	"cleartext_http_disabled":                           true,
	"legacy_resource_projection_cutover":                true,
	"fresh_content_authority_enabled":                   true,
	"legacy_share_authority_disabled":                   true,
	"fresh_share_authority_enabled":                     true,
	"root_folder_created":                               true,
	"folder_created":                                    true,
	"folder_replaced":                                   true,
	"resource_v2_replaced":                              true,
	"resource_v2_initialized":                           true,
	"tag_created":                                       true,
	"tag_replaced":                                      true,
	"tag_deleted":                                       true,
	"restored_http_listener_disabled":                   true,
	"share_created":                                     true,
	"share_expired":                                     true,
	"share_revoked":                                     true,
	"share_revoked_account_disabled":                    true,
	"share_revoked_resource_recycled":                   true,
	"share_revoked_restore":                             true,
	"store_failure":                                     true,
	"session_credential_rotated":                        true,
	"session_credential_reissued":                       true,
	"session_lifetime_policy_tightened":                 true,
	"session_use_recorded":                              true,
	"token_use_recorded":                                true,
	"size_mismatch":                                     true,
	"scope_rejected":                                    true,
	"type_mismatch":                                     true,
	"unauthenticated":                                   true,
	"unsafe_storage":                                    true,
	"upload_committed":                                  true,
	"upload_failed":                                     true,
	"upload_rejected":                                   true,
	"upload_reservation_created":                        true,
	"user_disabled":                                     true,
	"administrator_demoted":                             true,
	"administrator_reset_password":                      true,
	"ambiguous_credentials":                             true,
	"authentication_method_rejected":                    true,
	"bootstrap_already_complete":                        true,
	"bootstrap_request_rejected":                        true,
	"bootstrap_secret_rejected":                         true,
	"credentials_missing":                               true,
	"csrf_rejected":                                     true,
	"origin_rejected":                                   true,
	"ordinary_user_created":                             true,
	"user_enabled":                                      true,
	"user_promoted":                                     true,
	"verification_failure":                              true,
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
	if err := m.lockAuditAppendTx(ctx, tx); err != nil {
		return err
	}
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

// lockAuditAppendTx keeps MySQL audit writers on the same install-before-head
// lock prefix used by complete online authority verification.
func (m *Manager) lockAuditAppendTx(ctx context.Context, tx *sql.Tx) error {
	if m.dialect != migrate.MySQL {
		return nil
	}
	for _, query := range []string{
		`SELECT id FROM m1_install_state WHERE id = 1 FOR UPDATE`,
		`SELECT id FROM m1_audit_head WHERE id = 1 FOR UPDATE`,
	} {
		var id int64
		if err := tx.QueryRowContext(ctx, query).Scan(&id); err != nil || id != 1 {
			return ErrAuditIntegrity
		}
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
	eventID, _, eventHash, headRecord, err := m.verifyStoredAuditEventRow(row)
	if err != nil {
		return err
	}
	if eventID != headID || subtle.ConstantTimeCompare(eventHash, headHash) != 1 {
		return ErrAuditIntegrity
	}
	if headRecord.Event.Action == "upload.restore_rebind.prepare" {
		if !restoreAuditPair(headRecord, headID, record) {
			return ErrAuditIntegrity
		}
	} else if record.Event.Action == "upload.restore_rebind" {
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
		keySetBinding, keySetOK := auditStringField(event.After, "key_set_binding")
		stateValue := make(map[string]interface{}, len(event.After)-1)
		for name, value := range event.After {
			if name != "key_set_binding" {
				stateValue[name] = value
			}
		}
		state, stateOK := readUserAuditState(userID, stateValue)
		valid = event.TargetType == "user" && event.Result == "success" && event.Reason == "initial_administrator_created" &&
			record.AuthMethod == AuthMethodBootstrap && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK &&
			auditExactFields(event.Before) && auditExactFields(event.After, "auth_version", "binding", "created_at", "key_set_binding", "reset_required", "role", "status", "updated_at", "username", "verifier_binding") &&
			keySetOK && validLowerHex(keySetBinding, 64) && stateOK && state.AuthVersion == 1 && !state.ResetRequired && state.Role == RoleAdmin && state.Status == UserStatusActive && state.CreatedAt == state.UpdatedAt

	case "user.authority_seal":
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		_, stateOK := readUserAuditState(targetID, event.After)
		valid = event.TargetType == "user" && event.Result == "success" && event.Reason == "legacy_user_authority_sealed" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI && targetOK &&
			auditExactFields(event.Before) && stateOK

	case "session.login":
		userID, userOK := auditIntegerField(event.After, "user_id")
		preAuthID, preAuthOK := auditIntegerField(event.After, "preauth_session_id")
		authVersion, authOK := auditIntegerField(event.After, "auth_version")
		epoch, epochOK := auditIntegerField(event.After, "global_epoch")
		created, createdOK := auditIntegerField(event.After, "created_at")
		absolute, absoluteOK := auditIntegerField(event.After, "absolute_expires_at")
		idle, idleOK := auditIntegerField(event.After, "idle_expires_at")
		lastSeen, lastSeenOK := auditIntegerField(event.After, "last_seen_at")
		binding, bindingOK := auditStringField(event.After, "binding")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		preAuthFieldsOK := auditExactFields(event.After, "absolute_expires_at", "auth_version", "binding", "created_at", "global_epoch", "idle_expires_at", "last_seen_at", "user_id")
		if _, present := event.After["preauth_session_id"]; present {
			preAuthFieldsOK = preAuthOK && preAuthID > 0 && auditExactFields(event.After, "absolute_expires_at", "auth_version", "binding", "created_at", "global_epoch", "idle_expires_at", "last_seen_at", "preauth_session_id", "user_id")
		}
		valid = event.TargetType == "session" && event.Result == "success" && event.Reason == "password_verified" &&
			record.AuthMethod == AuthMethodPassword && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK &&
			auditExactFields(event.Before) && preAuthFieldsOK && userOK && userID > 0 && authOK && authVersion > 0 && epochOK && epoch >= 0 &&
			createdOK && created > 0 && lastSeenOK && lastSeen >= created && idleOK && idle >= lastSeen && absoluteOK && absolute >= idle && bindingOK && validLowerHex(binding, 64)

	case "preauth.create":
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		state, stateOK := readPreAuthAuditState(targetID, event.After)
		valid = event.TargetType == "preauth" && event.Result == "success" && event.Reason == "preauth_created" &&
			record.AuthMethod == AuthMethodPassword && record.ActorUserID == nil && targetOK && auditExactFields(event.Before) && stateOK && state.RevokedAt == nil

	case "preauth.consume", "preauth.expire":
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		before, beforeOK := readPreAuthAuditState(targetID, event.Before)
		after, afterOK := readPreAuthAuditState(targetID, event.After)
		transitionOK := beforeOK && afterOK && before.RevokedAt == nil && after.RevokedAt != nil && before.CreatedAt == after.CreatedAt &&
			before.ExpiresAt == after.ExpiresAt && before.GlobalEpoch == after.GlobalEpoch && before.Binding != after.Binding
		if event.Action == "preauth.consume" {
			transitionOK = transitionOK && event.Reason == "preauth_consumed" && record.AuthMethod == AuthMethodPassword && record.ActorUserID == nil
		} else {
			transitionOK = transitionOK && event.Reason == "preauth_expired" && record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceSystem
		}
		valid = event.TargetType == "preauth" && event.Result == "success" && targetOK && transitionOK

	case "preauth.delete":
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		before, beforeOK := readPreAuthAuditState(targetID, event.Before)
		valid = event.TargetType == "preauth" && event.Result == "success" && event.Reason == "preauth_deleted" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceSystem && targetOK && beforeOK && before.RevokedAt != nil && auditExactFields(event.After)

	case "session.rotate", "session.reissue":
		oldID, oldOK := auditIntegerField(event.Before, "session_id")
		newID, newOK := auditIntegerField(event.After, "session_id")
		userID, userOK := auditIntegerField(event.After, "user_id")
		authVersion, authOK := auditIntegerField(event.After, "auth_version")
		epoch, epochOK := auditIntegerField(event.After, "global_epoch")
		created, createdOK := auditIntegerField(event.After, "created_at")
		absolute, absoluteOK := auditIntegerField(event.After, "absolute_expires_at")
		idle, idleOK := auditIntegerField(event.After, "idle_expires_at")
		lastSeen, lastSeenOK := auditIntegerField(event.After, "last_seen_at")
		binding, bindingOK := auditStringField(event.After, "binding")
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		reasonOK := event.Action == "session.rotate" && event.Reason == "session_credential_rotated" || event.Action == "session.reissue" && event.Reason == "session_credential_reissued"
		valid = event.TargetType == "session" && event.Result == "success" && reasonOK &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK && newID == targetID &&
			auditExactFields(event.Before, "session_id") && auditExactFields(event.After, "absolute_expires_at", "auth_version", "binding", "created_at", "global_epoch", "idle_expires_at", "last_seen_at", "session_id", "user_id") &&
			oldOK && oldID > 0 && newOK && newID > 0 && userOK && userID > 0 && authOK && authVersion > 0 && epochOK && epoch >= 0 &&
			createdOK && created > 0 && lastSeenOK && lastSeen >= created && idleOK && idle >= lastSeen && absoluteOK && absolute >= idle && bindingOK && validLowerHex(binding, 64)

	case "session.use", "session.policy_tighten":
		beforeAbsolute, beforeIdle, beforeLastSeen, beforeBinding, beforeOK := readSessionMutableAuditState(event.Before)
		afterAbsolute, afterIdle, afterLastSeen, afterBinding, afterOK := readSessionMutableAuditState(event.After)
		_, targetOK := auditPositiveDecimal(event.TargetID)
		transitionOK := false
		if event.Action == "session.use" {
			transitionOK = event.Reason == "session_use_recorded" && record.AuthMethod == AuthMethodSession && record.ActorUserID != nil &&
				afterAbsolute == beforeAbsolute && afterLastSeen > beforeLastSeen && afterIdle >= beforeIdle
		} else {
			transitionOK = event.Reason == "session_lifetime_policy_tightened" && record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceSystem &&
				afterLastSeen == beforeLastSeen && afterAbsolute <= beforeAbsolute && afterIdle <= beforeIdle && (afterAbsolute < beforeAbsolute || afterIdle < beforeIdle)
		}
		deadlinesOK := beforeAbsolute >= beforeIdle && afterAbsolute >= afterIdle
		if event.Action == "session.use" {
			deadlinesOK = deadlinesOK && beforeIdle >= beforeLastSeen && afterIdle >= afterLastSeen
		}
		valid = event.TargetType == "session" && event.Result == "success" && targetOK && beforeOK && afterOK && transitionOK && deadlinesOK &&
			beforeBinding != afterBinding && validLowerHex(beforeBinding, 64) && validLowerHex(afterBinding, 64)

	case "token.use":
		beforeLastUsed, beforeBinding, beforeOK := readTokenMutableAuditState(event.Before)
		afterLastUsed, afterBinding, afterOK := readTokenMutableAuditState(event.After)
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "api_token" && event.Result == "success" && event.Reason == "token_use_recorded" &&
			record.AuthMethod == AuthMethodAPIToken && record.ActorUserID != nil && targetOK && beforeOK && afterOK &&
			afterLastUsed != nil && (beforeLastUsed == nil || *afterLastUsed > *beforeLastUsed) &&
			beforeBinding != afterBinding && validLowerHex(beforeBinding, 64) && validLowerHex(afterBinding, 64)

	case "session.logout":
		before, beforeOK := auditBoolField(event.Before, "revoked")
		after, afterOK := auditBoolField(event.After, "revoked")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "session" && event.Result == "success" && event.Reason == "current_session_revoked" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && targetOK &&
			auditExactFields(event.Before, "revoked") && auditExactFields(event.After, "revoked") && beforeOK && !before && afterOK && after

	case "session.expire":
		before, beforeOK := auditBoolField(event.Before, "revoked")
		after, afterOK := auditBoolField(event.After, "revoked")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "session" && event.Result == "success" && event.Reason == "credential_expired" &&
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
		createdAt, createdOK := auditIntegerField(event.After, "created_at")
		expiresAt, expiresOK := auditIntegerField(event.After, "expires_at")
		scopes, scopesOK := auditStringField(event.After, "scopes")
		binding, bindingOK := auditStringField(event.After, "binding")
		_, scopeErr := parseScopes(scopes)
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "api_token" && event.Result == "success" && event.Reason == "api_token_created" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK &&
			auditExactFields(event.Before) && auditExactFields(event.After, "auth_version", "binding", "created_at", "expires_at", "scopes", "user_id") &&
			userOK && userID > 0 && authOK && authVersion > 0 && createdOK && createdAt > 0 && expiresOK && expiresAt > createdAt &&
			scopesOK && scopeErr == nil && bindingOK && validLowerHex(binding, 64)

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

	case "token.expire":
		before, beforeOK := auditBoolField(event.Before, "revoked")
		after, afterOK := auditBoolField(event.After, "revoked")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "api_token" && event.Result == "success" && event.Reason == "credential_expired" &&
			record.AuthMethod == AuthMethodAPIToken && record.ActorUserID != nil && targetOK &&
			auditExactFields(event.Before, "revoked") && auditExactFields(event.After, "revoked") && beforeOK && !before && afterOK && after

	case "user.create":
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		newState, newOK := readUserAuditState(targetID, event.After)
		valid = event.TargetType == "user" && event.Result == "success" && event.Reason == "ordinary_user_created" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && targetOK && targetID > 0 && auditExactFields(event.Before) && newOK &&
			newState.AuthVersion == 1 && !newState.ResetRequired && newState.Role == RoleUser && newState.Status == UserStatusActive && newState.CreatedAt == newState.UpdatedAt

	case "user.password.change", "user.password.reset", "user.password.rehash", "credentials.revoke", "user.enable", "user.disable", "user.promote", "user.demote", "user.password_reset.require":
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		oldState, oldOK := readUserAuditState(targetID, event.Before)
		newState, newOK := readUserAuditState(targetID, event.After)
		transitionOK := oldOK && newOK && newState.Username == oldState.Username && newState.CreatedAt == oldState.CreatedAt && newState.UpdatedAt >= oldState.UpdatedAt
		methodOK := record.AuthMethod == AuthMethodSession
		switch event.Action {
		case "user.password.change":
			transitionOK = transitionOK && event.Reason == "password_changed_credentials_revoked" && record.ActorUserID != nil && *record.ActorUserID == targetID &&
				oldState.Status == UserStatusActive && !oldState.ResetRequired && newState.AuthVersion == oldState.AuthVersion+1 &&
				!newState.ResetRequired && newState.Role == oldState.Role && newState.Status == oldState.Status && newState.Password != oldState.Password
		case "user.password.reset":
			transitionOK = transitionOK && event.Reason == "administrator_reset_password" && newState.AuthVersion == oldState.AuthVersion+1 &&
				!newState.ResetRequired && newState.Role == oldState.Role && newState.Status == oldState.Status && newState.Password != oldState.Password
		case "user.password.rehash":
			methodOK = record.AuthMethod == AuthMethodPassword
			transitionOK = transitionOK && event.Reason == "password_verifier_rehashed" && record.ActorUserID != nil && *record.ActorUserID == targetID &&
				newState.AuthVersion == oldState.AuthVersion && newState.ResetRequired == oldState.ResetRequired && newState.Role == oldState.Role &&
				newState.Status == oldState.Status && newState.Password != oldState.Password
		case "credentials.revoke":
			transitionOK = transitionOK && event.Reason == "credentials_revoked" && newState.AuthVersion == oldState.AuthVersion+1 && newState.ResetRequired == oldState.ResetRequired && newState.Role == oldState.Role && newState.Status == oldState.Status && newState.Password == oldState.Password
		case "user.disable":
			transitionOK = transitionOK && event.Reason == "user_disabled" && newState.AuthVersion == oldState.AuthVersion+1 && oldState.Status != UserStatusDisabled && newState.Status == UserStatusDisabled && newState.ResetRequired == oldState.ResetRequired && newState.Role == oldState.Role && newState.Password == oldState.Password
		case "user.enable":
			transitionOK = transitionOK && event.Reason == "user_enabled" && newState.AuthVersion == oldState.AuthVersion+1 && oldState.Status == UserStatusDisabled && newState.Status == UserStatusActive && newState.ResetRequired == oldState.ResetRequired && newState.Role == oldState.Role && newState.Password == oldState.Password
		case "user.demote":
			transitionOK = transitionOK && event.Reason == "administrator_demoted" && newState.AuthVersion == oldState.AuthVersion+1 && oldState.Role == RoleAdmin && newState.Role == RoleUser && newState.ResetRequired == oldState.ResetRequired && newState.Status == oldState.Status && newState.Password == oldState.Password
		case "user.promote":
			transitionOK = transitionOK && event.Reason == "user_promoted" && newState.AuthVersion == oldState.AuthVersion+1 && oldState.Role == RoleUser && newState.Role == RoleAdmin && newState.ResetRequired == oldState.ResetRequired && newState.Status == oldState.Status && newState.Password == oldState.Password
		case "user.password_reset.require":
			transitionOK = transitionOK && event.Reason == "password_reset_required" && newState.AuthVersion == oldState.AuthVersion+1 && !oldState.ResetRequired && newState.ResetRequired && newState.Role == oldState.Role && newState.Status == oldState.Status && newState.Password == oldState.Password
		}
		valid = event.TargetType == "user" && event.Result == "success" && methodOK && record.ActorUserID != nil && targetOK && transitionOK

	case "user.restore_rebind":
		targetID, targetOK := auditPositiveDecimal(event.TargetID)
		oldState, oldOK := readUserAuditState(targetID, event.Before)
		newState, newOK := readUserAuditState(targetID, event.After)
		valid = event.TargetType == "user" && event.Result == "success" && event.Reason == "restored_password_invalidated" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI &&
			targetOK && oldOK && newOK && newState.Username == oldState.Username && newState.CreatedAt == oldState.CreatedAt &&
			newState.UpdatedAt >= oldState.UpdatedAt && newState.AuthVersion == oldState.AuthVersion+1 &&
			newState.Role == oldState.Role && newState.Status == oldState.Status && newState.Password != oldState.Password

	case "session.global_invalidate":
		oldEpoch, oldOK := auditIntegerField(event.Before, "global_epoch")
		newEpoch, newOK := auditIntegerField(event.After, "global_epoch")
		valid = event.TargetType == "install" && event.TargetID == "1" && event.Result == "success" && event.Reason == "global_session_epoch_incremented" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && auditExactFields(event.Before, "global_epoch") &&
			auditExactFields(event.After, "global_epoch") && oldOK && oldEpoch >= 0 && newOK && newEpoch == oldEpoch+1

	case "resource.create":
		binding, bindingOK := auditStringField(event.After, "binding")
		bindingVersion, versionOK := auditIntegerField(event.After, "binding_version")
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		size, sizeOK := auditIntegerField(event.After, "size")
		sha256, shaOK := auditStringField(event.After, "sha256")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		fieldsOK := auditExactFields(event.After, "binding", "owner_id", "size", "sha256") ||
			auditExactFields(event.After, "binding", "binding_version", "owner_id", "size", "sha256") && versionOK && bindingVersion == resourceBindingVersion
		valid = event.TargetType == "resource" && event.Result == "success" && event.Reason == "resource_created" &&
			auditResourceActor(record) && *record.ActorUserID == ownerID && targetOK && auditExactFields(event.Before) && fieldsOK &&
			bindingOK && validLowerHex(binding, 64) && ownerOK && ownerID > 0 && sizeOK && size >= 0 && shaOK && validLowerHex(sha256, 64)

	case "resource.adopt":
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		size, sizeOK := auditIntegerField(event.After, "size")
		sha256, shaOK := auditStringField(event.After, "sha256")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "resource" && event.Result == "success" && event.Reason == "resource_adopted" &&
			record.AuthMethod == AuthMethodSystem && record.Metadata.Source == SourceSystem && record.ActorUserID != nil && *record.ActorUserID == ownerID &&
			targetOK && auditExactFields(event.Before) && auditExactFields(event.After, "owner_id", "size", "sha256") &&
			ownerOK && ownerID > 0 && sizeOK && size >= 0 && shaOK && validLowerHex(sha256, 64)

	case "resource.seal":
		binding, bindingOK := auditStringField(event.After, "binding")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "resource" && event.Result == "success" && event.Reason == "resource_projection_authenticated" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceSystem && targetOK &&
			auditExactFields(event.Before) && auditExactFields(event.After, "binding") && bindingOK && validLowerHex(binding, 64)

	case "resource.authority_transition":
		binding, bindingOK := auditStringField(event.After, "binding")
		bindingVersion, versionOK := auditIntegerField(event.After, "binding_version")
		inventoryDigest, digestOK := auditStringField(event.After, "inventory_digest")
		metadataDisposition, dispositionOK := auditStringField(event.After, "metadata_disposition")
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		status, statusOK := auditStringField(event.After, "status")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "resource" && event.Result == "success" && event.Reason == "operator_accepted_legacy_unauthenticated_metadata" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI && targetOK &&
			auditExactFields(event.Before, "binding_version") && event.Before["binding_version"] == nil &&
			auditExactFields(event.After, "binding", "binding_version", "inventory_digest", "metadata_disposition", "owner_id", "status") &&
			bindingOK && validLowerHex(binding, 64) && versionOK && bindingVersion == resourceBindingVersion && digestOK && validLowerHex(inventoryDigest, 64) &&
			dispositionOK && metadataDisposition == "original_filename_and_content_type_accepted_by_operator" && ownerOK && ownerID > 0 &&
			statusOK && (status == ResourceStatusActive || status == ResourceStatusDeleted)

	case "resource.delete":
		beforeBinding, beforeBindingOK := auditStringField(event.Before, "binding")
		beforeVersion, beforeVersionOK := auditIntegerField(event.Before, "binding_version")
		beforeStatus, beforeOK := auditStringField(event.Before, "status")
		afterBinding, afterBindingOK := auditStringField(event.After, "binding")
		afterVersion, afterVersionOK := auditIntegerField(event.After, "binding_version")
		afterStatus, afterOK := auditStringField(event.After, "status")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		fieldsOK := auditExactFields(event.Before, "status") && auditExactFields(event.After, "status") ||
			auditExactFields(event.Before, "binding", "binding_version", "status") && auditExactFields(event.After, "binding", "binding_version", "status") &&
				beforeBindingOK && validLowerHex(beforeBinding, 64) && afterBindingOK && validLowerHex(afterBinding, 64) &&
				beforeVersionOK && beforeVersion == resourceBindingVersion && afterVersionOK && afterVersion == resourceBindingVersion
		valid = event.TargetType == "resource" && event.Result == "success" && event.Reason == "resource_deleted" &&
			auditResourceActor(record) && targetOK && fieldsOK &&
			beforeOK && beforeStatus == ResourceStatusActive && afterOK && afterStatus == ResourceStatusDeleted

	case "resource.restore":
		beforeBinding, beforeBindingOK := auditStringField(event.Before, "binding")
		beforeVersion, beforeVersionOK := auditIntegerField(event.Before, "binding_version")
		beforeStatus, beforeOK := auditStringField(event.Before, "status")
		afterBinding, afterBindingOK := auditStringField(event.After, "binding")
		afterVersion, afterVersionOK := auditIntegerField(event.After, "binding_version")
		afterStatus, afterOK := auditStringField(event.After, "status")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "resource" && event.Result == "success" && event.Reason == "resource_restored" &&
			auditResourceActor(record) && targetOK &&
			auditExactFields(event.Before, "binding", "binding_version", "status") &&
			auditExactFields(event.After, "binding", "binding_version", "status") &&
			beforeBindingOK && validLowerHex(beforeBinding, 64) && beforeVersionOK && beforeVersion == resourceBindingVersion && beforeOK && beforeStatus == ResourceStatusDeleted &&
			afterBindingOK && validLowerHex(afterBinding, 64) && afterVersionOK && afterVersion == resourceBindingVersion && afterOK && afterStatus == ResourceStatusActive

	case "resource.purge_request":
		beforeState, beforeOK := auditStringField(event.Before, "state")
		afterState, afterOK := auditStringField(event.After, "state")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "resource" && event.Result == "success" && event.Reason == "permanent_delete_requested" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && record.Metadata.Source == SourceWeb && targetOK && auditExactFields(event.Before, "state") && auditExactFields(event.After, "state") &&
			beforeOK && beforeState == "recycled" && afterOK && afterState == "purge_pending"

	case "purge_job.claim", "purge_job.intent", "purge_job.reconcile", "purge_job.complete":
		jobID, targetOK := auditPositiveDecimal(event.TargetID)
		beforeResourceID, beforeResourceOK := auditIntegerField(event.Before, "resource_id")
		beforeBlobID, beforeBlobOK := auditIntegerField(event.Before, "blob_id")
		beforeState, beforeStateOK := auditStringField(event.Before, "state")
		beforeBinding, beforeBindingOK := auditNullableStringField(event.Before, "claim_binding")
		beforeExpiry, beforeExpiryOK := auditNullableIntegerField(event.Before, "claim_expires_at")
		afterResourceID, afterResourceOK := auditIntegerField(event.After, "resource_id")
		afterBlobID, afterBlobOK := auditIntegerField(event.After, "blob_id")
		afterState, afterStateOK := auditStringField(event.After, "state")
		afterBinding, afterBindingOK := auditStringField(event.After, "claim_binding")
		afterExpiry, afterExpiryOK := auditIntegerField(event.After, "claim_expires_at")
		common := event.TargetType == "purge_job" && event.Result == "success" && record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil &&
			record.Metadata.Source == SourceSystem && record.Metadata.RequestID == purgeWorkerRequestID && targetOK && jobID > 0 &&
			auditExactFields(event.Before, "resource_id", "blob_id", "state", "claim_binding", "claim_expires_at") &&
			auditExactFields(event.After, "resource_id", "blob_id", "state", "claim_binding", "claim_expires_at") &&
			beforeResourceOK && beforeResourceID > 0 && beforeBlobOK && beforeBlobID > 0 && beforeStateOK && beforeBindingOK && beforeExpiryOK &&
			afterResourceOK && afterResourceID == beforeResourceID && afterBlobOK && afterBlobID == beforeBlobID && afterStateOK &&
			afterBindingOK && validLowerHex(afterBinding, 64) && afterExpiryOK && afterExpiry > 0
		switch event.Action {
		case "purge_job.claim":
			pending := beforeState == "pending" && beforeBinding == nil && beforeExpiry == nil
			takeover := beforeState == "claimed" && beforeBinding != nil && validLowerHex(*beforeBinding, 64) && beforeExpiry != nil && afterExpiry > *beforeExpiry
			valid = common && event.Reason == "purge_job_claimed" && afterState == "claimed" && (pending || takeover)
		case "purge_job.intent":
			valid = common && event.Reason == "purge_intent_recorded" && beforeState == "claimed" && afterState == "purge_intent" && beforeBinding != nil && *beforeBinding == afterBinding && beforeExpiry != nil && *beforeExpiry == afterExpiry
		case "purge_job.reconcile":
			transitionOK := event.Reason == "purge_identity_mismatch" && beforeState == "claimed" || event.Reason == "purge_outcome_unknown" && beforeState == "purge_intent"
			valid = common && transitionOK && afterState == "reconcile_required" && beforeBinding != nil && *beforeBinding == afterBinding && beforeExpiry != nil && *beforeExpiry == afterExpiry
		case "purge_job.complete":
			valid = common && event.Reason == "purge_completed" && (beforeState == "purge_intent" || beforeState == "reconcile_required") && afterState == "purged" && beforeBinding != nil && *beforeBinding == afterBinding && beforeExpiry != nil && *beforeExpiry == afterExpiry
		}

	case "share.create":
		binding, bindingOK := auditStringField(event.After, "binding")
		createdAt, createdOK := auditIntegerField(event.After, "created_at")
		creatorUserID, creatorOK := auditIntegerField(event.After, "creator_user_id")
		resourceID, resourceOK := auditIntegerField(event.After, "resource_id")
		expiresAt, expiresOK := auditNullableIntegerField(event.After, "expires_at")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "share" && event.Result == "success" && event.Reason == "share_created" &&
			auditShareActor(record) && targetOK && auditExactFields(event.Before) && auditExactFields(event.After, "binding", "created_at", "creator_user_id", "expires_at", "resource_id") &&
			bindingOK && validLowerHex(binding, 64) && createdOK && createdAt > 0 && creatorOK && creatorUserID == *record.ActorUserID &&
			resourceOK && resourceID > 0 && expiresOK && (expiresAt == nil || *expiresAt > createdAt)

	case "share.revoke":
		beforeBinding, beforeBindingOK := auditStringField(event.Before, "binding")
		beforeResourceID, beforeResourceOK := auditIntegerField(event.Before, "resource_id")
		beforeRevokedAt, beforeRevokedOK := auditNullableIntegerField(event.Before, "revoked_at")
		afterBinding, afterBindingOK := auditStringField(event.After, "binding")
		afterResourceID, afterResourceOK := auditIntegerField(event.After, "resource_id")
		afterRevokedAt, afterRevokedOK := auditIntegerField(event.After, "revoked_at")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "share" && event.Result == "success" && event.Reason == "share_revoked" &&
			auditShareActor(record) && targetOK && auditExactFields(event.Before, "binding", "resource_id", "revoked_at") && auditExactFields(event.After, "binding", "resource_id", "revoked_at") &&
			beforeBindingOK && validLowerHex(beforeBinding, 64) && afterBindingOK && validLowerHex(afterBinding, 64) &&
			beforeResourceOK && beforeResourceID > 0 && afterResourceOK && afterResourceID == beforeResourceID &&
			beforeRevokedOK && beforeRevokedAt == nil && afterRevokedOK && afterRevokedAt > 0

	case "share.restore_revoke", "share.authority_transition_revoke":
		beforeBinding, beforeBindingOK := auditStringField(event.Before, "binding")
		beforeResourceID, beforeResourceOK := auditIntegerField(event.Before, "resource_id")
		beforeRevokedAt, beforeRevokedOK := auditNullableIntegerField(event.Before, "revoked_at")
		afterBinding, afterBindingOK := auditStringField(event.After, "binding")
		afterResourceID, afterResourceOK := auditIntegerField(event.After, "resource_id")
		afterRevokedAt, afterRevokedOK := auditIntegerField(event.After, "revoked_at")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		metadataOK := event.Action == "share.restore_revoke" && record.Metadata.RequestID == "operator-restore-rebind" ||
			event.Action == "share.authority_transition_revoke" && record.Metadata.RequestID == resourceAuthorityRequestID
		valid = event.TargetType == "share" && event.Result == "success" && event.Reason == "share_revoked" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI && targetOK &&
			metadataOK &&
			auditExactFields(event.Before, "binding", "resource_id", "revoked_at") && auditExactFields(event.After, "binding", "resource_id", "revoked_at") &&
			beforeBindingOK && validLowerHex(beforeBinding, 64) && afterBindingOK && validLowerHex(afterBinding, 64) &&
			beforeResourceOK && beforeResourceID > 0 && afterResourceOK && afterResourceID == beforeResourceID &&
			beforeRevokedOK && beforeRevokedAt == nil && afterRevokedOK && afterRevokedAt > 0

	case "share.authority_transition":
		binding, bindingOK := auditStringField(event.After, "binding")
		disposition, dispositionOK := auditStringField(event.After, "credential_disposition")
		resourceID, resourceOK := auditIntegerField(event.After, "resource_id")
		revokedAt, revokedOK := auditNullableIntegerField(event.After, "revoked_at")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		dispositionOK = dispositionOK && auditReasonIn(disposition, "already_revoked", "expired", "revoked_by_transition")
		revocationOK := disposition == "expired" && revokedAt == nil || disposition != "expired" && revokedAt != nil && *revokedAt > 0
		valid = event.TargetType == "share" && event.Result == "success" && event.Reason == "operator_accepted_legacy_unauthenticated_metadata" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI && record.Metadata.RequestID == resourceAuthorityRequestID && targetOK &&
			auditExactFields(event.Before, "binding_version") && event.Before["binding_version"] == nil &&
			auditExactFields(event.After, "binding", "credential_disposition", "resource_id", "revoked_at") &&
			bindingOK && validLowerHex(binding, 64) && dispositionOK && revocationOK && resourceOK && resourceID > 0 && revokedOK

	case "share.expire":
		beforeBinding, beforeBindingOK := auditStringField(event.Before, "binding")
		beforeResourceID, beforeResourceOK := auditIntegerField(event.Before, "resource_id")
		beforeRevokedAt, beforeRevokedOK := auditNullableIntegerField(event.Before, "revoked_at")
		afterBinding, afterBindingOK := auditStringField(event.After, "binding")
		afterResourceID, afterResourceOK := auditIntegerField(event.After, "resource_id")
		afterRevokedAt, afterRevokedOK := auditIntegerField(event.After, "revoked_at")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "share" && event.Result == "success" && event.Reason == "share_expired" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceSystem && targetOK &&
			auditExactFields(event.Before, "binding", "resource_id", "revoked_at") && auditExactFields(event.After, "binding", "resource_id", "revoked_at") &&
			beforeBindingOK && validLowerHex(beforeBinding, 64) && afterBindingOK && validLowerHex(afterBinding, 64) &&
			beforeResourceOK && beforeResourceID > 0 && afterResourceOK && afterResourceID == beforeResourceID &&
			beforeRevokedOK && beforeRevokedAt == nil && afterRevokedOK && afterRevokedAt > 0

	case "share.legacy_disable":
		_, wasRevokedOK := auditBoolField(event.Before, "revoked")
		binding, bindingOK := auditStringField(event.After, "binding")
		resourceID, resourceOK := auditIntegerField(event.After, "resource_id")
		revokedAt, revokedOK := auditIntegerField(event.After, "revoked_at")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "share" && event.Result == "success" && event.Reason == "legacy_share_disabled" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceSystem && targetOK &&
			auditExactFields(event.Before, "revoked") && auditExactFields(event.After, "binding", "resource_id", "revoked_at") &&
			wasRevokedOK && bindingOK && validLowerHex(binding, 64) && resourceOK && resourceID > 0 && revokedOK && revokedAt > 0

	case "upload.reserved":
		ownerID, size, _, _, stateOK := parseIntakeReservationAuditState(event.After, event.TargetID)
		valid = event.TargetType == "upload" && event.Result == "success" && event.Reason == "upload_reservation_created" && auditUploadActor(record, ownerID) &&
			validLowerHex(event.TargetID, 64) && auditExactFields(event.Before) && stateOK && ownerID > 0 && size >= 0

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

	case "upload.restore_rebind.prepare":
		priorIdentity, priorOK := auditStringField(event.Before, "artifact_identity")
		artifactID, artifactOK := auditStringField(event.After, "artifact_id")
		newIdentity, newOK := auditStringField(event.After, "artifact_identity")
		_, markerOK := auditBoolField(event.After, "marker_restore_required")
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		resourceID, resourceOK := auditIntegerField(event.After, "resource_id")
		size, sizeOK := auditIntegerField(event.After, "size")
		sha256, shaOK := auditStringField(event.After, "sha256")
		valid = event.TargetType == "upload" && event.Result == "success" && event.Reason == "restored_artifact_rebind_prepared" &&
			record.AuthMethod == AuthMethodSystem && record.Metadata.Source == SourceCLI && record.ActorUserID == nil && validLowerHex(event.TargetID, 64) &&
			auditExactFields(event.Before, "artifact_identity") && auditExactFields(event.After, "artifact_id", "artifact_identity", "marker_restore_required", "owner_id", "resource_id", "sha256", "size") &&
			priorOK && (priorIdentity == "" || validLowerHex(priorIdentity, 48)) && artifactOK && validLowerHex(artifactID, 64) && artifactID != event.TargetID &&
			newOK && validLowerHex(newIdentity, 48) && markerOK && ownerOK && ownerID > 0 && resourceOK && resourceID > 0 &&
			sizeOK && size >= 0 && shaOK && validLowerHex(sha256, 64)

	case "upload.restore_rebind":
		priorIdentity, priorOK := auditStringField(event.Before, "artifact_identity")
		prepareEventID, prepareOK := auditIntegerField(event.Before, "prepare_event_id")
		artifactID, artifactOK := auditStringField(event.After, "artifact_id")
		newIdentity, newOK := auditStringField(event.After, "artifact_identity")
		_, markerOK := auditBoolField(event.After, "marker_restored")
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		resourceID, resourceOK := auditIntegerField(event.After, "resource_id")
		size, sizeOK := auditIntegerField(event.After, "size")
		sha256, shaOK := auditStringField(event.After, "sha256")
		valid = event.TargetType == "upload" && event.Result == "success" && event.Reason == "restored_artifact_rebound" &&
			record.AuthMethod == AuthMethodSystem && record.Metadata.Source == SourceCLI && record.ActorUserID == nil && validLowerHex(event.TargetID, 64) &&
			auditExactFields(event.Before, "artifact_identity", "prepare_event_id") && auditExactFields(event.After, "artifact_id", "artifact_identity", "marker_restored", "owner_id", "resource_id", "sha256", "size") &&
			priorOK && (priorIdentity == "" || validLowerHex(priorIdentity, 48)) && prepareOK && prepareEventID > 0 &&
			artifactOK && validLowerHex(artifactID, 64) && artifactID != event.TargetID && newOK && validLowerHex(newIdentity, 48) &&
			markerOK && ownerOK && ownerID > 0 && resourceOK && resourceID > 0 && sizeOK && size >= 0 && shaOK && validLowerHex(sha256, 64)

	case "operator.restore_finalize":
		beforeEpoch, beforeOK := auditIntegerField(event.Before, "global_epoch")
		afterEpoch, afterOK := auditIntegerField(event.After, "global_epoch")
		anonymousCutoff, anonymousCutoffOK := auditIntegerField(event.After, "anonymous_login_id_cutoff")
		anonymousDeleted, anonymousDeletedOK := auditIntegerField(event.After, "anonymous_login_rows_deleted")
		loginCutoff, loginCutoffOK := auditIntegerField(event.After, "login_id_cutoff")
		loginBound, loginBoundOK := auditIntegerField(event.After, "login_rows_bound")
		loginProjection, loginProjectionOK := auditStringField(event.After, "login_projection")
		apiCutoff, apiCutoffOK := auditIntegerField(event.After, "api_id_cutoff")
		apiBound, apiBoundOK := auditIntegerField(event.After, "api_rows_bound")
		apiProjection, apiProjectionOK := auditStringField(event.After, "api_projection")
		loginRows, loginOK := auditIntegerField(event.After, "login_rows_revoked")
		apiRows, apiOK := auditIntegerField(event.After, "api_rows_revoked")
		shareRows, shareOK := auditIntegerField(event.After, "share_rows_revoked")
		recoveryID, recoveryOK := auditIntegerField(event.After, "recovery_user_id")
		userCount, userCountOK := auditIntegerField(event.After, "user_rows_rebound")
		valid = event.TargetType == "install" && event.TargetID == "1" && event.Result == "success" && event.Reason == "restored_credentials_invalidated" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI &&
			auditExactFields(event.Before, "global_epoch") && auditExactFields(event.After, "anonymous_login_id_cutoff", "anonymous_login_rows_deleted", "api_id_cutoff", "api_projection", "api_rows_bound", "api_rows_revoked", "global_epoch", "login_id_cutoff", "login_projection", "login_rows_bound", "login_rows_revoked", "share_rows_revoked", "recovery_user_id", "user_rows_rebound") &&
			beforeOK && beforeEpoch >= 0 && afterOK && afterEpoch == beforeEpoch+1 && anonymousCutoffOK && anonymousCutoff >= 0 && anonymousDeletedOK && anonymousDeleted >= 0 &&
			loginCutoffOK && loginCutoff == anonymousCutoff && loginBoundOK && loginBound >= 0 && loginProjectionOK && validLowerHex(loginProjection, 64) &&
			apiCutoffOK && apiCutoff >= 0 && apiBoundOK && apiBound >= 0 && apiProjectionOK && validLowerHex(apiProjection, 64) && loginOK && loginRows >= 0 && apiOK && apiRows >= 0 && shareOK && shareRows >= 0 && recoveryOK && recoveryID > 0 && userCountOK && userCount >= 1

	case "operator.restore_begin":
		valid = event.TargetType == "install" && event.TargetID == "1" && event.Result == "success" && event.Reason == "restored_operation_started" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI &&
			auditExactFields(event.Before) && auditExactFields(event.After)

	case "listener.http.bind":
		after, _, afterOK := readHTTPListenerAuditState(event.After, false)
		valid = event.TargetType == "http_listener" && event.TargetID == "1" && event.Result == "success" && event.Reason == "operator_http_listener_bound" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceSystem && record.Metadata.RequestID == httpListenerBindRequestID &&
			auditExactFields(event.Before) && afterOK && after.DesiredState == HTTPListenerDisabled && after.StateVersion == 1

	case "listener.http.enable", "listener.http.disable":
		before, _, beforeOK := readHTTPListenerAuditState(event.Before, false)
		after, risk, afterOK := readHTTPListenerAuditState(event.After, true)
		desired, acknowledgement, reason := HTTPListenerEnabled, HTTPListenerEnableRiskConfirmation, "cleartext_http_enabled"
		if event.Action == "listener.http.disable" {
			desired, acknowledgement, reason = HTTPListenerDisabled, HTTPListenerDisableRiskConfirmation, "cleartext_http_disabled"
		}
		valid = event.TargetType == "http_listener" && event.TargetID == "1" && event.Result == "success" && event.Reason == reason &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && record.Metadata.Source == SourceWeb && beforeOK && afterOK &&
			before.ContractVersion == after.ContractVersion && before.OperatorBinding == after.OperatorBinding && before.DesiredState != desired && after.DesiredState == desired &&
			after.StateVersion == before.StateVersion+1 && after.UpdatedAt >= before.UpdatedAt && risk == acknowledgement

	case "listener.http.restore_disable":
		before, _, beforeOK := readHTTPListenerAuditState(event.Before, false)
		after, _, afterOK := readHTTPListenerAuditState(event.After, false)
		valid = event.TargetType == "http_listener" && event.TargetID == "1" && event.Result == "success" && event.Reason == "restored_http_listener_disabled" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI && record.Metadata.RequestID == "operator-restore-rebind" &&
			beforeOK && afterOK && before.ContractVersion == after.ContractVersion && before.OperatorBinding == after.OperatorBinding &&
			before.DesiredState == HTTPListenerEnabled && after.DesiredState == HTTPListenerDisabled && after.StateVersion == before.StateVersion+1 && after.UpdatedAt >= before.UpdatedAt

	case "operator.legacy_seal":
		beforeEpoch, beforeOK := auditIntegerField(event.Before, "global_epoch")
		afterEpoch, afterOK := auditIntegerField(event.After, "global_epoch")
		legacyHeadID, legacyHeadOK := auditIntegerField(event.After, "legacy_head_event_id")
		legacyHeadHash, legacyHashOK := auditStringField(event.After, "legacy_head_event_hash")
		keySetBinding, keySetOK := auditStringField(event.After, "key_set_binding")
		sessionCutoff, sessionCutoffOK := auditIntegerField(event.After, "login_id_cutoff")
		sessionDeleted, sessionDeletedOK := auditIntegerField(event.After, "login_rows_deleted")
		apiCutoff, apiCutoffOK := auditIntegerField(event.After, "api_id_cutoff")
		apiDeleted, apiDeletedOK := auditIntegerField(event.After, "api_rows_deleted")
		shareCutoff, shareCutoffOK := auditIntegerField(event.After, "share_id_cutoff")
		shareBound, shareBoundOK := auditIntegerField(event.After, "share_rows_bound")
		shareRevoked, shareRevokedOK := auditIntegerField(event.After, "share_rows_revoked")
		shareProjection, shareProjectionOK := auditStringField(event.After, "share_projection")
		userRows, userRowsOK := auditIntegerField(event.After, "user_rows_bound")
		recoveryUserID, recoveryUserOK := auditIntegerField(event.After, "recovery_user_id")
		valid = event.TargetType == "install" && event.TargetID == "1" && event.Result == "success" && event.Reason == "legacy_authority_sealed" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI &&
			auditExactFields(event.Before, "global_epoch") &&
			auditExactFields(event.After, "api_id_cutoff", "api_rows_deleted", "global_epoch", "key_set_binding", "legacy_head_event_hash", "legacy_head_event_id", "login_id_cutoff", "login_rows_deleted", "recovery_user_id", "share_id_cutoff", "share_projection", "share_rows_bound", "share_rows_revoked", "user_rows_bound") &&
			beforeOK && beforeEpoch >= 0 && afterOK && afterEpoch == beforeEpoch+1 &&
			legacyHeadOK && legacyHeadID > 0 && legacyHashOK && validLowerHex(legacyHeadHash, 64) && keySetOK && validLowerHex(keySetBinding, 64) &&
			sessionCutoffOK && sessionCutoff >= 0 && sessionDeletedOK && sessionDeleted >= 0 &&
			apiCutoffOK && apiCutoff >= 0 && apiDeletedOK && apiDeleted >= 0 &&
			shareCutoffOK && shareCutoff >= 0 && shareBoundOK && shareBound >= 0 && shareRevokedOK && shareRevoked >= 0 && shareProjectionOK && validLowerHex(shareProjection, 64) &&
			userRowsOK && userRows > 0 && recoveryUserOK && recoveryUserID > 0

	case "content_authority.transition":
		binding, bindingOK := auditStringField(event.After, "binding")
		contract, contractOK := auditIntegerField(event.After, "contract_version")
		inventory, inventoryOK := auditStringField(event.After, "inventory_digest")
		legacy, legacyOK := auditStringField(event.After, "legacy_state")
		updated, updatedOK := auditIntegerField(event.After, "updated_at")
		v2, v2OK := auditStringField(event.After, "v2_state")
		freshActor := record.AuthMethod == AuthMethodBootstrap && record.ActorUserID != nil &&
			(record.Metadata.Source == SourceCLI || record.Metadata.Source == SourceWeb || record.Metadata.Source == SourceAPI)
		systemActor := record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI && record.Metadata.RequestID == contentAuthorityRequestID
		valid = event.TargetType == contentAuthorityTarget && event.TargetID == "1" && event.Result == "success" && auditReasonIn(event.Reason, contentAuthorityReason, contentAuthorityFreshReason) &&
			(event.Reason == contentAuthorityFreshReason && freshActor || event.Reason == contentAuthorityReason && systemActor) &&
			auditExactFields(event.Before) && auditExactFields(event.After, "binding", "contract_version", "inventory_digest", "legacy_state", "updated_at", "v2_state") &&
			bindingOK && validLowerHex(binding, 64) && contractOK && contract == contentAuthorityContractVersion && inventoryOK && validLowerHex(inventory, 64) &&
			legacyOK && legacy == "projection_only" && updatedOK && updated > 0 && v2OK && v2 == "enabled"

	case "share_authority.transition":
		binding, bindingOK := auditStringField(event.After, "binding")
		contract, contractOK := auditIntegerField(event.After, "contract_version")
		inventory, inventoryOK := auditStringField(event.After, "inventory_digest")
		cutoff, cutoffOK := auditIntegerField(event.After, "legacy_share_id_cutoff")
		legacy, legacyOK := auditStringField(event.After, "legacy_state")
		updated, updatedOK := auditIntegerField(event.After, "updated_at")
		v2, v2OK := auditStringField(event.After, "v2_state")
		freshActor := record.AuthMethod == AuthMethodBootstrap && record.ActorUserID != nil &&
			(record.Metadata.Source == SourceCLI || record.Metadata.Source == SourceWeb)
		systemActor := record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI && record.Metadata.RequestID == shareAuthorityRequestID
		valid = event.TargetType == shareAuthorityTarget && event.TargetID == "1" && event.Result == "success" && auditReasonIn(event.Reason, shareAuthorityReason, shareAuthorityFreshReason) &&
			(event.Reason == shareAuthorityFreshReason && freshActor || event.Reason == shareAuthorityReason && systemActor) &&
			auditExactFields(event.Before) && auditExactFields(event.After, "binding", "contract_version", "inventory_digest", "legacy_share_id_cutoff", "legacy_state", "updated_at", "v2_state") &&
			bindingOK && validLowerHex(binding, 64) && contractOK && contract == shareAuthorityContractVersion && inventoryOK && validLowerHex(inventory, 64) &&
			cutoffOK && cutoff >= 0 && legacyOK && legacy == "disabled" && updatedOK && updated > 0 && v2OK && v2 == "enabled"

	case "folder.root.create":
		_, rootOK := auditPositiveDecimal(event.TargetID)
		binding, bindingOK := auditStringField(event.After, "binding")
		created, createdOK := auditIntegerField(event.After, "created_at")
		owner, ownerOK := auditIntegerField(event.After, "owner_id")
		updated, updatedOK := auditIntegerField(event.After, "updated_at")
		bootstrapActor := record.AuthMethod == AuthMethodBootstrap && record.ActorUserID != nil && *record.ActorUserID == owner
		sessionActor := record.AuthMethod == AuthMethodSession && record.ActorUserID != nil
		systemActor := record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI && record.Metadata.RequestID == contentAuthorityRequestID
		valid = event.TargetType == "folder" && event.Result == "success" && event.Reason == "root_folder_created" && rootOK &&
			auditExactFields(event.Before) && auditExactFields(event.After, "binding", "created_at", "owner_id", "updated_at") && bindingOK && validLowerHex(binding, 64) &&
			createdOK && created > 0 && ownerOK && owner > 0 && updatedOK && updated == created &&
			(bootstrapActor || sessionActor || systemActor)

	case "folder.create", "folder.replace":
		_, targetOK := auditPositiveDecimal(event.TargetID)
		before, beforeOK := readFolderMutationAuditState(event.Before)
		after, afterOK := readFolderMutationAuditState(event.After)
		create := event.Action == "folder.create" && event.Reason == "folder_created" && auditExactFields(event.Before) && afterOK && after.createdAt == after.updatedAt
		replace := event.Action == "folder.replace" && event.Reason == "folder_replaced" && beforeOK && afterOK && before.ownerID == after.ownerID && before.createdAt == after.createdAt && after.updatedAt >= before.updatedAt && before.binding != after.binding
		valid = event.TargetType == "folder" && event.Result == "success" && targetOK && record.AuthMethod == AuthMethodSession && record.ActorUserID != nil &&
			*record.ActorUserID == after.ownerID && (create || replace)

	case "tag.create", "tag.replace", "tag.delete":
		_, targetOK := auditPositiveDecimal(event.TargetID)
		before, beforeOK := readTagMutationAuditState(event.Before)
		after, afterOK := readTagMutationAuditState(event.After)
		transitionOK := false
		ownerID := int64(0)
		switch event.Action {
		case "tag.create":
			ownerID = after.ownerID
			transitionOK = event.Reason == "tag_created" && auditExactFields(event.Before) && afterOK && after.createdAt == after.updatedAt
		case "tag.replace":
			ownerID = after.ownerID
			transitionOK = event.Reason == "tag_replaced" && beforeOK && afterOK && before.ownerID == after.ownerID && before.createdAt == after.createdAt && after.updatedAt >= before.updatedAt && before.binding != after.binding
		case "tag.delete":
			ownerID = before.ownerID
			transitionOK = event.Reason == "tag_deleted" && beforeOK && auditExactFields(event.After)
		}
		valid = event.TargetType == "tag" && event.Result == "success" && targetOK && record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID == ownerID && transitionOK

	case "resource_v2.initialize", "resource_v2.replace":
		_, targetOK := auditPositiveDecimal(event.TargetID)
		before, beforeOK := readResourceV2MutationAuditState(event.Before)
		after, afterOK := readResourceV2MutationAuditState(event.After)
		transitionOK := false
		methodOK := record.AuthMethod == AuthMethodSession
		if event.Action == "resource_v2.initialize" {
			transitionOK = event.Reason == "resource_v2_initialized" && auditExactFields(event.Before) && afterOK && after.state == "active" && after.recycledAt == nil && after.updatedAt >= after.createdAt
			methodOK = methodOK || record.AuthMethod == AuthMethodAPIToken
		} else {
			transitionOK = beforeOK && afterOK && before.ownerID == after.ownerID && before.createdAt == after.createdAt && after.updatedAt >= before.updatedAt && before.binding != after.binding
			transitionOK = transitionOK && event.Reason == "resource_v2_replaced" && before.state == after.state &&
				((before.recycledAt == nil && after.recycledAt == nil) || (before.recycledAt != nil && after.recycledAt != nil && *before.recycledAt == *after.recycledAt))
		}
		valid = event.TargetType == "resource_v2" && event.Result == "success" && targetOK && methodOK && record.ActorUserID != nil && *record.ActorUserID == after.ownerID && transitionOK
	}
	if !valid && publicationAuditSchemaValid(record) {
		valid = true
	}
	if !valid && shareV2AuditSchemaValid(record) {
		valid = true
	}
	if !valid && validateP1AuditSchema(record) {
		valid = true
	}
	if !valid && siteIndexingAuditValid(record) {
		valid = true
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
	case "resource.create":
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		size, sizeOK := auditIntegerField(event.After, "size")
		sha256, shaOK := auditStringField(event.After, "sha256")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "resource" && event.Result == "success" && event.Reason == "resource_created" &&
			auditResourceActor(record) && *record.ActorUserID == ownerID && targetOK && auditExactFields(event.Before) && auditExactFields(event.After, "owner_id", "size", "sha256") &&
			ownerOK && ownerID > 0 && sizeOK && size >= 0 && shaOK && validLowerHex(sha256, 64)
	case "token.create":
		userID, userOK := auditIntegerField(event.After, "user_id")
		authVersion, authOK := auditIntegerField(event.After, "auth_version")
		scopes, scopesOK := auditStringField(event.After, "scopes")
		_, scopeErr := parseScopes(scopes)
		_, targetOK := auditPositiveDecimal(event.TargetID)
		_, expiresPresent := event.After["expires_at"]
		expiresAt, expiresOK := auditIntegerField(event.After, "expires_at")
		fieldsOK := auditExactFields(event.After, "scopes", "user_id", "auth_version") ||
			auditExactFields(event.After, "scopes", "user_id", "auth_version", "expires_at") && expiresPresent && expiresOK && expiresAt > 0
		valid = event.TargetType == "api_token" && event.Result == "success" && event.Reason == "api_token_created" &&
			record.AuthMethod == AuthMethodSession && record.ActorUserID != nil && *record.ActorUserID == userID && targetOK &&
			auditExactFields(event.Before) && fieldsOK &&
			userOK && userID > 0 && authOK && authVersion > 0 && scopesOK && scopeErr == nil
	case "upload.failed":
		ownerID, ownerOK := auditIntegerField(event.After, "owner_id")
		storageKey, storageOK := auditStringField(event.After, "storage_key")
		valid = event.TargetType == "upload" && event.Result == "failure" && auditUploadFailureReason(event.Reason) && auditUploadActor(record, ownerID) &&
			validLowerHex(event.TargetID, 64) && auditExactFields(event.Before) && auditExactFields(event.After, "owner_id", "storage_key") &&
			ownerOK && ownerID > 0 && storageOK && storageKey == event.TargetID
	case "share.create":
		resourceID, resourceOK := auditIntegerField(event.After, "resource_id")
		expiresAt, expiresOK := auditNullableIntegerField(event.After, "expires_at")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "share" && event.Result == "success" && event.Reason == "share_created" &&
			auditResourceActor(record) && targetOK && auditExactFields(event.Before) && auditExactFields(event.After, "expires_at", "resource_id") &&
			resourceOK && resourceID > 0 && expiresOK && (expiresAt == nil || *expiresAt > 0)
	case "share.revoke":
		beforeResourceID, beforeResourceOK := auditIntegerField(event.Before, "resource_id")
		afterResourceID, afterResourceOK := auditIntegerField(event.After, "resource_id")
		beforeRevoked, beforeRevokedOK := auditBoolField(event.Before, "revoked")
		afterRevoked, afterRevokedOK := auditBoolField(event.After, "revoked")
		_, targetOK := auditPositiveDecimal(event.TargetID)
		valid = event.TargetType == "share" && event.Result == "success" && event.Reason == "share_revoked" &&
			auditResourceActor(record) && targetOK && auditExactFields(event.Before, "resource_id", "revoked") && auditExactFields(event.After, "resource_id", "revoked") &&
			beforeResourceOK && beforeResourceID > 0 && afterResourceOK && afterResourceID == beforeResourceID &&
			beforeRevokedOK && !beforeRevoked && afterRevokedOK && afterRevoked
	case "operator.restore_finalize":
		beforeEpoch, beforeOK := auditIntegerField(event.Before, "global_epoch")
		afterEpoch, afterOK := auditIntegerField(event.After, "global_epoch")
		loginRows, loginOK := auditIntegerField(event.After, "login_rows_revoked")
		apiRows, apiOK := auditIntegerField(event.After, "api_rows_revoked")
		shareRows, shareOK := auditIntegerField(event.After, "share_rows_revoked")
		anonymousCutoff, anonymousCutoffOK := auditIntegerField(event.After, "anonymous_login_id_cutoff")
		anonymousDeleted, anonymousDeletedOK := auditIntegerField(event.After, "anonymous_login_rows_deleted")
		loginCutoff, loginCutoffOK := auditIntegerField(event.After, "login_id_cutoff")
		loginBound, loginBoundOK := auditIntegerField(event.After, "login_rows_bound")
		loginProjection, loginProjectionOK := auditStringField(event.After, "login_projection")
		apiCutoff, apiCutoffOK := auditIntegerField(event.After, "api_id_cutoff")
		apiBound, apiBoundOK := auditIntegerField(event.After, "api_rows_bound")
		apiProjection, apiProjectionOK := auditStringField(event.After, "api_projection")
		oldModern := auditExactFields(event.After, "anonymous_login_id_cutoff", "anonymous_login_rows_deleted", "api_id_cutoff", "api_projection", "api_rows_bound", "api_rows_revoked", "global_epoch", "login_id_cutoff", "login_projection", "login_rows_bound", "login_rows_revoked", "share_rows_revoked") &&
			anonymousCutoffOK && anonymousCutoff >= 0 && anonymousDeletedOK && anonymousDeleted >= 0 && loginCutoffOK && loginCutoff == anonymousCutoff && loginBoundOK && loginBound >= 0 && loginProjectionOK && validLowerHex(loginProjection, 64) &&
			apiCutoffOK && apiCutoff >= 0 && apiBoundOK && apiBound >= 0 && apiProjectionOK && validLowerHex(apiProjection, 64)
		valid = event.TargetType == "install" && event.TargetID == "1" && event.Result == "success" && event.Reason == "restored_credentials_invalidated" &&
			record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil && record.Metadata.Source == SourceCLI &&
			auditExactFields(event.Before, "global_epoch") && (auditExactFields(event.After, "api_rows_revoked", "global_epoch", "login_rows_revoked", "share_rows_revoked") || oldModern) &&
			beforeOK && beforeEpoch >= 0 && afterOK && afterEpoch == beforeEpoch+1 && loginOK && loginRows >= 0 && apiOK && apiRows >= 0 && shareOK && shareRows >= 0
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

func auditNullableIntegerField(value map[string]interface{}, name string) (*int64, bool) {
	raw, ok := value[name]
	if !ok {
		return nil, false
	}
	if raw == nil {
		return nil, true
	}
	parsed, ok := auditIntegerField(value, name)
	if !ok {
		return nil, false
	}
	return &parsed, true
}

func auditBoolField(value map[string]interface{}, name string) (bool, bool) {
	typed, ok := value[name].(bool)
	return typed, ok
}

func auditStringField(value map[string]interface{}, name string) (string, bool) {
	typed, ok := value[name].(string)
	return typed, ok
}

type folderMutationAuditState struct {
	binding                                 string
	createdAt, ownerID, parentID, updatedAt int64
}

func readFolderMutationAuditState(value map[string]interface{}) (folderMutationAuditState, bool) {
	var state folderMutationAuditState
	var bindingOK, createdOK, ownerOK, parentOK, updatedOK bool
	state.binding, bindingOK = auditStringField(value, "binding")
	state.createdAt, createdOK = auditIntegerField(value, "created_at")
	state.ownerID, ownerOK = auditIntegerField(value, "owner_id")
	state.parentID, parentOK = auditIntegerField(value, "parent_id")
	state.updatedAt, updatedOK = auditIntegerField(value, "updated_at")
	valid := auditExactFields(value, "binding", "created_at", "owner_id", "parent_id", "updated_at") && bindingOK && validLowerHex(state.binding, 64) &&
		createdOK && state.createdAt > 0 && ownerOK && state.ownerID > 0 && parentOK && state.parentID > 0 && updatedOK && state.updatedAt >= state.createdAt
	return state, valid
}

type tagMutationAuditState struct {
	binding                       string
	createdAt, ownerID, updatedAt int64
}

func readTagMutationAuditState(value map[string]interface{}) (tagMutationAuditState, bool) {
	var state tagMutationAuditState
	var bindingOK, createdOK, ownerOK, updatedOK bool
	state.binding, bindingOK = auditStringField(value, "binding")
	state.createdAt, createdOK = auditIntegerField(value, "created_at")
	state.ownerID, ownerOK = auditIntegerField(value, "owner_id")
	state.updatedAt, updatedOK = auditIntegerField(value, "updated_at")
	valid := auditExactFields(value, "binding", "created_at", "owner_id", "updated_at") && bindingOK && validLowerHex(state.binding, 64) &&
		createdOK && state.createdAt > 0 && ownerOK && state.ownerID > 0 && updatedOK && state.updatedAt >= state.createdAt
	return state, valid
}

type resourceV2MutationAuditState struct {
	binding, metadataBinding      string
	state                         string
	createdAt, ownerID, updatedAt int64
	recycledAt                    *int64
}

func readResourceV2MutationAuditState(value map[string]interface{}) (resourceV2MutationAuditState, bool) {
	var state resourceV2MutationAuditState
	var bindingOK, createdOK, metadataOK, ownerOK, recycledOK, stateOK, updatedOK bool
	state.binding, bindingOK = auditStringField(value, "binding")
	state.createdAt, createdOK = auditIntegerField(value, "created_at")
	state.metadataBinding, metadataOK = auditStringField(value, "metadata_binding")
	state.ownerID, ownerOK = auditIntegerField(value, "owner_id")
	state.recycledAt, recycledOK = auditNullableIntegerField(value, "recycled_at")
	state.state, stateOK = auditStringField(value, "state")
	state.updatedAt, updatedOK = auditIntegerField(value, "updated_at")
	valid := auditExactFields(value, "binding", "created_at", "metadata_binding", "owner_id", "recycled_at", "state", "updated_at") &&
		bindingOK && validLowerHex(state.binding, 64) && createdOK && state.createdAt > 0 && metadataOK && validLowerHex(state.metadataBinding, 64) &&
		ownerOK && state.ownerID > 0 && recycledOK && stateOK && (state.state == "active" && state.recycledAt == nil || state.state == "recycled" && state.recycledAt != nil && *state.recycledAt >= state.createdAt) &&
		updatedOK && state.updatedAt >= state.createdAt
	return state, valid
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

func auditResourceActor(record auditRecord) bool {
	return record.ActorUserID != nil && (record.AuthMethod == AuthMethodSession || record.AuthMethod == AuthMethodAPIToken)
}

func auditShareActor(record auditRecord) bool {
	return record.ActorUserID != nil && record.AuthMethod == AuthMethodSession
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
	if strings.Contains(value, sessionPrefix) || strings.Contains(value, tokenPrefix) || strings.Contains(value, tokenV2Prefix) || strings.Contains(value, sharePrefix) || strings.Contains(value, shareV2Prefix) ||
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
	return m.verifyAuditChain(ctx, false)
}

func (m *Manager) verifyAuditChain(ctx context.Context, allowPendingRestore bool) (int64, error) {
	if err := validateContext(ctx); err != nil {
		return 0, err
	}
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, ErrAuditIntegrity
	}
	defer rollback(tx)
	return m.verifyAuditChainTx(ctx, tx, allowPendingRestore)
}

// verifyAuditChainTx verifies all installed authority against one database
// snapshot. Online authentication and actor-authorized mutations use this
// before trusting any durable principal state.
func (m *Manager) verifyAuditChainTx(ctx context.Context, tx *sql.Tx, allowPendingRestore bool) (int64, error) {
	return m.verifyAuditChainStateTx(ctx, tx, allowPendingRestore, false, false)
}

func (m *Manager) verifyAuditChainStateTx(ctx context.Context, tx *sql.Tx, allowPendingRestore, allowPendingContentTransition, allowPendingShareTransition bool) (int64, error) {
	var installed sql.NullInt64
	installStatePresent := true
	if err := tx.QueryRowContext(ctx, `SELECT installed_at FROM m1_install_state WHERE id = 1`).Scan(&installed); err == sql.ErrNoRows {
		installStatePresent = false
	} else if err != nil {
		return 0, ErrAuditIntegrity
	}
	var headID int64
	var headHash, anchor []byte
	err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash, &anchor)
	if err == sql.ErrNoRows && !installStatePresent {
		var events int64
		if countErr := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events`).Scan(&events); countErr == nil && events == 0 {
			if listenerErr := m.verifyHTTPListenerControlProjectionTx(ctx, tx); listenerErr != nil {
				return 0, fmt.Errorf("%w: HTTP listener control projection", listenerErr)
			}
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
		if err := m.verifyHTTPListenerControlProjectionTx(ctx, tx); err != nil {
			return 0, fmt.Errorf("%w: HTTP listener control projection", err)
		}
		return 0, nil
	}
	if err := m.verifyAuditEventsTx(ctx, tx, headID, headHash, allowPendingRestore, true); err != nil {
		return 0, fmt.Errorf("%w: audit events", err)
	}
	var bootstrapEvents, invalidPreinstall int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'install.bootstrap'`).Scan(&bootstrapEvents); err != nil {
		return 0, ErrAuditIntegrity
	}
	if err := m.verifyHTTPListenerControlProjectionTx(ctx, tx); err != nil {
		return 0, fmt.Errorf("%w: HTTP listener control projection", err)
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
	if installed.Valid {
		if err := m.verifyConfiguredKeySetTx(ctx, tx); err != nil {
			return 0, fmt.Errorf("%w: configured key set", err)
		}
		if err := m.verifyUserAuthorityProjectionsTx(ctx, tx); err != nil {
			return 0, fmt.Errorf("%w: user authority projection", err)
		}
		if err := m.verifyP1AuthorityTx(ctx, tx); err != nil {
			return 0, fmt.Errorf("%w: P1 authority projection", err)
		}
		if err := m.verifySiteIndexingTx(ctx, tx); err != nil {
			return 0, fmt.Errorf("%w: site indexing projection", err)
		}
		contentState, err := contentSchemaStateTx(ctx, tx)
		if err != nil {
			return 0, fmt.Errorf("%w: content authority schema", err)
		}
		var contentTransitions int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = ?`, contentAuthorityAction).Scan(&contentTransitions); err != nil || contentTransitions < 0 || contentTransitions > 1 {
			return 0, fmt.Errorf("%w: content authority transition inventory", ErrAuditIntegrity)
		}
		switch contentState {
		case contentSchemaAbsent:
			if contentTransitions != 0 {
				return 0, fmt.Errorf("%w: content authority transition ledger", ErrAuditIntegrity)
			}
		case contentSchemaDirty:
			if !allowPendingContentTransition || contentTransitions != 0 {
				return 0, fmt.Errorf("%w: content authority transition ledger", ErrAuditIntegrity)
			}
		case contentSchemaClean:
			if contentTransitions != 1 {
				return 0, fmt.Errorf("%w: unsealed content authority projection", ErrAuditIntegrity)
			}
			if err := m.verifyContentAuthorityRowsTx(ctx, tx, allowPendingRestore); err != nil {
				return 0, fmt.Errorf("%w: content authority projection", err)
			}
		default:
			return 0, fmt.Errorf("%w: content authority schema", ErrAuditIntegrity)
		}
		publicationState, err := publicationSchemaStateTx(ctx, tx)
		if err != nil {
			return 0, fmt.Errorf("%w: publication authority schema", err)
		}
		switch publicationState {
		case publicationSchemaAbsent:
			var events int64
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action IN ('publication.create', 'publication.unpublish', 'publication.republish', 'publication.rotate', 'publication.hide', 'publication.unhide', 'publication.revoke', 'publication.system_revoke', 'publication.block_set', 'publication.block_clear')`).Scan(&events); err != nil || events != 0 {
				return 0, fmt.Errorf("%w: publication authority without schema", ErrAuditIntegrity)
			}
		case publicationSchemaDirty:
			return 0, fmt.Errorf("%w: dirty publication authority schema", ErrAuditIntegrity)
		case publicationSchemaClean:
			if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
				return 0, fmt.Errorf("%w: publication authority projection", err)
			}
		default:
			return 0, fmt.Errorf("%w: publication authority schema", ErrAuditIntegrity)
		}
		shareState, err := shareSchemaStateTx(ctx, tx)
		if err != nil {
			return 0, fmt.Errorf("%w: Share authority schema", err)
		}
		var shareTransitions int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = ?`, shareAuthorityAction).Scan(&shareTransitions); err != nil || shareTransitions < 0 || shareTransitions > 1 {
			return 0, fmt.Errorf("%w: Share authority transition inventory", ErrAuditIntegrity)
		}
		switch shareState {
		case shareAuthoritySchemaAbsent:
			var events int64
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'share_v2' OR action IN ('share_v2.create', 'share_v2.revoke')`).Scan(&events); err != nil || shareTransitions != 0 || events != 0 {
				return 0, fmt.Errorf("%w: Share authority transition ledger", ErrAuditIntegrity)
			}
		case shareAuthoritySchemaDirty:
			if !allowPendingShareTransition || shareTransitions != 0 {
				return 0, fmt.Errorf("%w: Share authority transition ledger", ErrAuditIntegrity)
			}
		case shareAuthoritySchemaClean:
			if shareTransitions != 1 {
				return 0, fmt.Errorf("%w: unsealed Share authority projection", ErrAuditIntegrity)
			}
			if err := m.verifyShareAuthorityRowsTx(ctx, tx, allowPendingRestore); err != nil {
				return 0, fmt.Errorf("%w: Share authority projection", err)
			}
		default:
			return 0, fmt.Errorf("%w: Share authority schema", ErrAuditIntegrity)
		}
	}
	if err := m.verifyRecyclePurgeRowsTx(ctx, tx); err != nil {
		return 0, fmt.Errorf("%w: recycle purge projection", err)
	}
	return headID, nil
}

// RecordAuthenticationDenial validates package-defined boundary failures.
// Authentication failures are operational telemetry, not durable authority:
// unauthenticated requests must not be able to grow the replayed audit chain.
func (m *Manager) RecordAuthenticationDenial(ctx context.Context, request AuthenticationDenialRequest) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return err
	}
	allowed := false
	switch request.Method {
	case AuthMethodBootstrap:
		allowed = auditReasonIn(request.Reason, "bootstrap_request_rejected", "bootstrap_secret_rejected", "bootstrap_already_complete")
	case AuthMethodPassword:
		allowed = auditReasonIn(request.Reason, "ambiguous_credentials", "credentials_missing", "csrf_rejected", "origin_rejected", "preauth_rejected")
	case AuthMethodSession:
		allowed = auditReasonIn(request.Reason, "ambiguous_credentials", "authentication_method_rejected", "credentials_missing", "csrf_rejected", "origin_rejected")
	case AuthMethodAPIToken:
		allowed = auditReasonIn(request.Reason, "ambiguous_credentials", "authentication_method_rejected")
	}
	if !allowed {
		return ErrInvalidInput
	}
	request.Audit = metadata
	m.emitAuthenticationDenial(request)
	return nil
}

func (m *Manager) emitAuthenticationDenial(request AuthenticationDenialRequest) {
	if m.denialSink == nil || !validOperationalAuthenticationDenial(request.Method, request.Reason) {
		return
	}
	now := m.now()
	key := authenticationDenialKey{method: request.Method, reason: request.Reason}
	m.denialMu.Lock()
	last, seen := m.denialLast[key]
	if seen && now.Before(last.Add(denialSinkInterval)) {
		m.denialMu.Unlock()
		return
	}
	m.denialLast[key] = now
	m.denialMu.Unlock()
	defer func() { _ = recover() }()
	m.denialSink(request)
}

func validOperationalAuthenticationDenial(method AuthMethod, reason string) bool {
	switch method {
	case AuthMethodBootstrap:
		return auditReasonIn(reason, "bootstrap_request_rejected", "bootstrap_secret_rejected", "bootstrap_already_complete")
	case AuthMethodPassword:
		return auditReasonIn(reason, "ambiguous_credentials", "credentials_missing", "credentials_rejected", "csrf_rejected", "origin_rejected", "preauth_rejected")
	case AuthMethodSession:
		return auditReasonIn(reason, "ambiguous_credentials", "authentication_method_rejected", "credential_rejected", "credentials_missing", "csrf_rejected", "origin_rejected")
	case AuthMethodAPIToken:
		return auditReasonIn(reason, "ambiguous_credentials", "authentication_method_rejected", "credential_rejected", "scope_rejected")
	default:
		return false
	}
}

func (m *Manager) verifyAuditEventsTx(ctx context.Context, tx *sql.Tx, expectedID int64, expectedHash []byte, allowPendingRestore, verifyProjections bool) error {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	previousHash := make([]byte, 32)
	var previousID int64
	var pendingRestore auditRecord
	var pendingRestoreID int64
	operatorRestorePending := false
	legacyRestoreUnrebound := false
	reboundUsers := make(map[int64]bool)
	recoveryUser := int64(0)
	legacyAuthoritySealed := false
	var expectedEpoch int64
	for rows.Next() {
		eventID, storedPrevious, storedHash, record, err := m.verifyStoredAuditEventRow(rows)
		if err != nil || eventID != previousID+1 || subtle.ConstantTimeCompare(previousHash, storedPrevious) != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if pendingRestoreID != 0 {
			if !restoreAuditPair(pendingRestore, pendingRestoreID, record) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			pendingRestoreID = 0
		} else if record.Event.Action == "upload.restore_rebind" {
			_ = rows.Close()
			return ErrAuditIntegrity
		} else if record.Event.Action == "upload.restore_rebind.prepare" {
			pendingRestore = record
			pendingRestoreID = eventID
		}
		if (legacyAuthoritySealed || isP1AuditAction(record.Event.Action)) && validateAuditSchema(record) != nil &&
			(record.Event.Action != "operator.restore_finalize" || validateLegacyHistoricalAuditSchema(record) != nil) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		switch record.Event.Action {
		case "operator.restore_begin":
			if operatorRestorePending {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			operatorRestorePending = true
			reboundUsers = make(map[int64]bool)
			recoveryUser = 0
		case "user.restore_rebind":
			id, ok := auditPositiveDecimal(record.Event.TargetID)
			reset, resetOK := auditBoolField(record.Event.After, "reset_required")
			role, roleOK := auditStringField(record.Event.After, "role")
			status, statusOK := auditStringField(record.Event.After, "status")
			if !operatorRestorePending || !ok || !resetOK || !roleOK || !statusOK || reboundUsers[id] ||
				!reset && (recoveryUser != 0 || role != RoleAdmin || status != UserStatusActive) ||
				reset && recoveryUser == 0 {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			if !reset {
				recoveryUser = id
			}
			reboundUsers[id] = true
		case "upload.restore_rebind.prepare", "upload.restore_rebind", "share.restore_revoke", "listener.http.restore_disable", "credential_v2.restore_revoke":
			if !operatorRestorePending {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		case "share_v2.revoke":
			cause, _ := auditStringField(record.Event.After, "revocation_cause")
			if cause == "restore" && !operatorRestorePending {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		case "publication.system_revoke":
			authority, _ := auditStringField(record.Event.After, "authority")
			if authority == "restore" && !operatorRestorePending {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		case "operator.restore_finalize":
			recoveryID, recoveryOK := auditIntegerField(record.Event.After, "recovery_user_id")
			userCount, countOK := auditIntegerField(record.Event.After, "user_rows_rebound")
			legacy := validateLegacyHistoricalAuditSchema(record) == nil
			if !operatorRestorePending || pendingRestoreID != 0 ||
				!(legacy && recoveryUser == 0 && len(reboundUsers) == 0) &&
					(recoveryUser == 0 || !recoveryOK || recoveryID != recoveryUser || !countOK || userCount != int64(len(reboundUsers))) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			legacyRestoreUnrebound = legacy
			operatorRestorePending = false
		default:
			if operatorRestorePending {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		}
		switch record.Event.Action {
		case "preauth.create", "session.login", "session.rotate", "session.reissue":
			epoch, ok := auditIntegerField(record.Event.After, "global_epoch")
			_, modernBinding := record.Event.After["binding"]
			if (!ok || epoch != expectedEpoch) && (legacyAuthoritySealed || modernBinding) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		}
		if record.Event.Action == "session.global_invalidate" || record.Event.Action == "operator.restore_finalize" || record.Event.Action == "operator.legacy_seal" {
			beforeEpoch, beforeOK := auditIntegerField(record.Event.Before, "global_epoch")
			afterEpoch, afterOK := auditIntegerField(record.Event.After, "global_epoch")
			if !beforeOK || !afterOK || beforeEpoch != expectedEpoch || afterEpoch != beforeEpoch+1 {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			expectedEpoch = afterEpoch
		}
		if record.Event.Action == "operator.legacy_seal" {
			if legacyAuthoritySealed {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			legacyAuthoritySealed = true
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
	if (pendingRestoreID != 0 || operatorRestorePending || legacyRestoreUnrebound) && !allowPendingRestore {
		return ErrAuditIntegrity
	}
	var durableEpoch int64
	if err := tx.QueryRowContext(ctx, `SELECT global_epoch FROM m1_install_state WHERE id = 1`).Scan(&durableEpoch); err != nil || durableEpoch != expectedEpoch {
		return ErrAuditIntegrity
	}
	var bootstrapEvents int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'install.bootstrap'`).Scan(&bootstrapEvents); err != nil || bootstrapEvents < 0 || bootstrapEvents > 1 {
		return ErrAuditIntegrity
	}
	if bootstrapEvents == 0 {
		return nil
	}
	if !verifyProjections {
		return nil
	}
	if err := m.verifyLegacySealProjectionTx(ctx, tx); err != nil {
		return fmt.Errorf("%w: legacy seal projection", err)
	}
	if err := m.verifyRestoreBearerProjectionsTx(ctx, tx); err != nil {
		return fmt.Errorf("%w: restore bearer projection", err)
	}
	if err := m.verifyPreAuthProjectionsTx(ctx, tx); err != nil {
		return fmt.Errorf("%w: preauth projection", err)
	}
	if err := m.verifyPostRestoreCredentialProjectionsTx(ctx, tx); err != nil {
		return fmt.Errorf("%w: post-restore credential projection", err)
	}
	return nil
}

func isP1AuditAction(action string) bool {
	switch action {
	case "group.create", "group.update", "group.delete", "membership.assign", "membership.change",
		"policy_override.initialize", "policy_override.replace", "policy_override.clear",
		"credential_v2.create", "credential_v2.use", "credential_v2.revoke", "credential_v2.expire",
		"credential_v2.restore_revoke", "api_token_authority.transition", "content_authority.transition", "folder.root.create",
		"folder.create", "folder.replace", "resource_v2.initialize", "resource_v2.replace", "tag.create", "tag.replace", "tag.delete",
		"publication.create", "publication.unpublish", "publication.republish", "publication.rotate", "publication.hide", "publication.unhide",
		"publication.revoke", "publication.system_revoke", "publication.block_set", "publication.block_clear", "share_authority.transition",
		"share_v2.create", "share_v2.revoke", "site_indexing.set":
		return true
	default:
		return false
	}
}

type contentSchemaState int

const (
	contentSchemaAbsent contentSchemaState = iota
	contentSchemaDirty
	contentSchemaClean
)

func contentSchemaStateTx(ctx context.Context, query rowQueryer) (contentSchemaState, error) {
	var dirty int64
	err := query.QueryRowContext(ctx, `SELECT dirty FROM schema_migrations WHERE version = 8`).Scan(&dirty)
	if err == sql.ErrNoRows {
		return contentSchemaAbsent, nil
	}
	if err != nil {
		return contentSchemaAbsent, ErrAuditIntegrity
	}
	switch dirty {
	case 0:
		return contentSchemaClean, nil
	case 1:
		return contentSchemaDirty, nil
	default:
		return contentSchemaAbsent, ErrAuditIntegrity
	}
}

func contentSchemaCleanTx(ctx context.Context, query rowQueryer) (bool, error) {
	state, err := contentSchemaStateTx(ctx, query)
	return state == contentSchemaClean, err
}

func (m *Manager) verifyRestoreBearerProjectionsTx(ctx context.Context, tx *sql.Tx) error {
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, after_json FROM m1_audit_events WHERE event_id > ? AND action = 'operator.restore_finalize' ORDER BY event_id`, boundary.eventID)
	if err != nil {
		return ErrAuditIntegrity
	}
	type projection struct {
		eventID int64
		after   map[string]interface{}
	}
	var projections []projection
	for rows.Next() {
		var eventID int64
		var afterJSON string
		if err := rows.Scan(&eventID, &afterJSON); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		var after map[string]interface{}
		if decodeCanonicalObject(afterJSON, &after) != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		projections = append(projections, projection{eventID: eventID, after: after})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	for _, projection := range projections {
		after := projection.after
		anonymousCutoff, anonymousCutoffOK := auditIntegerField(after, "anonymous_login_id_cutoff")
		anonymousDeleted, anonymousDeletedOK := auditIntegerField(after, "anonymous_login_rows_deleted")
		loginCutoff, loginCutoffOK := auditIntegerField(after, "login_id_cutoff")
		loginBound, loginBoundOK := auditIntegerField(after, "login_rows_bound")
		loginProjection, loginProjectionOK := auditStringField(after, "login_projection")
		apiCutoff, apiCutoffOK := auditIntegerField(after, "api_id_cutoff")
		apiBound, apiBoundOK := auditIntegerField(after, "api_rows_bound")
		apiProjection, apiProjectionOK := auditStringField(after, "api_projection")
		if !anonymousCutoffOK || anonymousCutoff < 0 || !anonymousDeletedOK || anonymousDeleted < 0 ||
			!loginCutoffOK || loginCutoff < 0 || anonymousCutoff != loginCutoff || !loginBoundOK || loginBound < 0 || !loginProjectionOK ||
			!apiCutoffOK || apiCutoff < 0 || !apiBoundOK || apiBound < 0 || !apiProjectionOK {
			return ErrAuditIntegrity
		}
		var survivingAnonymous int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_sessions WHERE user_id IS NULL AND id <= ?`, anonymousCutoff).Scan(&survivingAnonymous); err != nil || survivingAnonymous != 0 {
			return ErrAuditIntegrity
		}
		durableLoginProjection, durableLoginBound, err := m.restoreSessionProjectionTx(ctx, tx, loginCutoff)
		if err != nil {
			return err
		}
		durableAPIProjection, durableAPIBound, err := m.restoreTokenProjectionTx(ctx, tx, apiCutoff)
		if err != nil {
			return err
		}
		if durableLoginBound != loginBound || durableAPIBound != apiBound ||
			subtle.ConstantTimeCompare([]byte(durableLoginProjection), []byte(loginProjection)) != 1 ||
			subtle.ConstantTimeCompare([]byte(durableAPIProjection), []byte(apiProjection)) != 1 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

type auditEventScanner interface {
	Scan(...interface{}) error
}

func (m *Manager) verifyAuditEventRow(scanner auditEventScanner) (int64, []byte, []byte, error) {
	eventID, storedPrevious, storedHash, _, err := m.verifyStoredAuditEventRow(scanner)
	return eventID, storedPrevious, storedHash, err
}

func (m *Manager) verifyStoredAuditEventRow(scanner auditEventScanner) (int64, []byte, []byte, auditRecord, error) {
	eventID, _, storedPrevious, storedHash, record, err := m.verifyStoredAuditEventRowAt(scanner)
	return eventID, storedPrevious, storedHash, record, err
}

func (m *Manager) verifyStoredAuditEventRowAt(scanner auditEventScanner) (int64, int64, []byte, []byte, auditRecord, error) {
	var eventID, occurred int64
	var actor sql.NullInt64
	var authMethod, targetType, action, result, requestID, source string
	var targetID, reason, beforeJSON, afterJSON sql.NullString
	var storedPrevious, storedHash []byte
	if err := scanner.Scan(&eventID, &occurred, &actor, &authMethod, &targetType, &targetID, &action, &result, &reason, &requestID, &source, &beforeJSON, &afterJSON, &storedPrevious, &storedHash); err == sql.ErrNoRows {
		return 0, 0, nil, nil, auditRecord{}, ErrAuditIntegrity
	} else if err != nil {
		return 0, 0, nil, nil, auditRecord{}, ErrAuditIntegrity
	}
	if len(storedPrevious) != 32 || len(storedHash) != 32 || !targetID.Valid || !reason.Valid || !beforeJSON.Valid || !afterJSON.Valid {
		return 0, 0, nil, nil, auditRecord{}, ErrAuditIntegrity
	}
	var before, after map[string]interface{}
	if decodeCanonicalObject(beforeJSON.String, &before) != nil || decodeCanonicalObject(afterJSON.String, &after) != nil {
		return 0, 0, nil, nil, auditRecord{}, ErrAuditIntegrity
	}
	var actorID *int64
	if actor.Valid {
		value := actor.Int64
		actorID = &value
	}
	record := auditRecord{ActorUserID: actorID, AuthMethod: AuthMethod(authMethod), Metadata: AuditMetadata{RequestID: requestID, Source: Source(source)}, Event: auditEvent{TargetType: targetType, TargetID: targetID.String, Action: action, Result: result, Reason: reason.String, Before: before, After: after}}
	_, canonicalBefore, canonicalAfter, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil || !bytes.Equal(canonicalBefore, []byte(beforeJSON.String)) || !bytes.Equal(canonicalAfter, []byte(afterJSON.String)) || subtle.ConstantTimeCompare(keyedHMAC(m.keys.Audit, "audit-event", storedPrevious, canonical), storedHash) != 1 {
		return 0, 0, nil, nil, auditRecord{}, ErrAuditIntegrity
	}
	return eventID, occurred, storedPrevious, storedHash, record, nil
}

func restoreAuditPair(prepared auditRecord, preparedID int64, committed auditRecord) bool {
	if preparedID <= 0 || prepared.Event.Action != "upload.restore_rebind.prepare" || committed.Event.Action != "upload.restore_rebind" ||
		prepared.ActorUserID != nil || committed.ActorUserID != nil || prepared.AuthMethod != committed.AuthMethod ||
		prepared.Metadata != committed.Metadata || prepared.Event.TargetType != committed.Event.TargetType || prepared.Event.TargetID != committed.Event.TargetID {
		return false
	}
	preparedPrior, preparedPriorOK := auditStringField(prepared.Event.Before, "artifact_identity")
	committedPrior, committedPriorOK := auditStringField(committed.Event.Before, "artifact_identity")
	committedPrepareID, prepareIDOK := auditIntegerField(committed.Event.Before, "prepare_event_id")
	preparedMarker, preparedMarkerOK := auditBoolField(prepared.Event.After, "marker_restore_required")
	committedMarker, committedMarkerOK := auditBoolField(committed.Event.After, "marker_restored")
	if !preparedPriorOK || !committedPriorOK || preparedPrior != committedPrior || !prepareIDOK || committedPrepareID != preparedID ||
		!preparedMarkerOK || !committedMarkerOK || preparedMarker != committedMarker {
		return false
	}
	for _, field := range []string{"artifact_id", "artifact_identity", "sha256"} {
		preparedValue, preparedOK := auditStringField(prepared.Event.After, field)
		committedValue, committedOK := auditStringField(committed.Event.After, field)
		if !preparedOK || !committedOK || preparedValue != committedValue {
			return false
		}
	}
	for _, field := range []string{"owner_id", "resource_id", "size"} {
		preparedValue, preparedOK := auditIntegerField(prepared.Event.After, field)
		committedValue, committedOK := auditIntegerField(committed.Event.After, field)
		if !preparedOK || !committedOK || preparedValue != committedValue {
			return false
		}
	}
	return true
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
