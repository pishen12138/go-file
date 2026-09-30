package authn

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go-file/internal/migrate"
)

type actorRequirements struct {
	admin       bool
	sessionOnly bool
	scopes      []Scope
	v2Scopes    []TokenScope
	capability  Capability
}

type validatedActor struct {
	UserID      int64
	Username    string
	Role        string
	AuthVersion int64
	Method      AuthMethod
	Scopes      []Scope
}

type terminalActorError struct{}

func (*terminalActorError) Error() string { return ErrUnauthenticated.Error() }
func (*terminalActorError) Unwrap() error { return ErrUnauthenticated }

func finishActorValidation(tx *sql.Tx, err, terminalResult error) error {
	var terminal *terminalActorError
	if !errors.As(err, &terminal) {
		return err
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return ErrInternal
	}
	return terminalResult
}

func (m *Manager) validateActorTx(ctx context.Context, tx *sql.Tx, actor Actor, requirements actorRequirements) (validatedActor, error) {
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return validatedActor{}, err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return validatedActor{}, err
	}
	if !m.actorProofValid(actor) {
		return validatedActor{}, ErrUnauthenticated
	}
	if requirements.sessionOnly && actor.kind == actorTokenV2 {
		return validatedActor{}, ErrUnauthenticated
	}
	if actor.kind == actorSession {
		return m.validateSessionActorTx(ctx, tx, actor, requirements)
	}
	if actor.kind == actorToken {
		return m.validateTokenActorTx(ctx, tx, actor, requirements)
	}
	if actor.kind == actorTokenV2 {
		return m.validateTokenV2ActorTx(ctx, tx, actor, requirements)
	}
	return validatedActor{}, ErrUnauthenticated
}

func (m *Manager) validateSessionActorTx(ctx context.Context, tx *sql.Tx, actor Actor, requirements actorRequirements) (validatedActor, error) {
	var userID, sessionAuth, sessionEpoch, created, lastSeen, idleExpires, absoluteExpires int64
	var currentAuth, currentEpoch, reset int64
	var lookup, storedMAC []byte
	var username, role, status string
	var revoked sql.NullInt64
	query := `SELECT s.user_id, s.lookup_id, s.secret_hmac, s.auth_version, s.global_epoch, s.created_at, s.last_seen_at, s.idle_expires_at, s.absolute_expires_at, s.revoked_at, u.username, u.role, u.status, u.reset_required, u.auth_version, i.global_epoch FROM m1_sessions s JOIN m1_users u ON u.id = s.user_id JOIN m1_install_state i ON i.id = 1 WHERE s.id = ?`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	err := tx.QueryRowContext(ctx, query, actor.credentialID).Scan(&userID, &lookup, &storedMAC, &sessionAuth, &sessionEpoch, &created, &lastSeen, &idleExpires, &absoluteExpires, &revoked, &username, &role, &status, &reset, &currentAuth, &currentEpoch)
	if err != nil || userID != actor.userID || subtle.ConstantTimeCompare(lookup, actor.lookup) != 1 || len(storedMAC) != 32 || subtle.ConstantTimeCompare(storedMAC, actor.credentialMAC) != 1 {
		return validatedActor{}, ErrUnauthenticated
	}
	now := m.now()
	if revoked.Valid || status != UserStatusActive || !validRole(role) || reset != 0 || sessionAuth != currentAuth || sessionEpoch != currentEpoch || clockRewound(now, fromMicros(created), fromMicros(lastSeen)) {
		return validatedActor{}, ErrUnauthenticated
	}
	idleDeadline, absoluteDeadline := m.effectiveSessionDeadlines(fromMicros(created), fromMicros(lastSeen), fromMicros(idleExpires), fromMicros(absoluteExpires))
	if expiredWithSkew(now, idleDeadline) || expiredWithSkew(now, absoluteDeadline) {
		result, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), actor.credentialID)
		if err != nil {
			return validatedActor{}, ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return validatedActor{}, ErrUnauthenticated
		}
		metadata := AuditMetadata{RequestID: actor.requestID, Source: actor.source}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &userID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{TargetType: "session", TargetID: fmt.Sprint(actor.credentialID), Action: "session.expire", Result: "success", Reason: "credential_expired", Before: map[string]interface{}{"revoked": false}, After: map[string]interface{}{"revoked": true}}}); err != nil {
			return validatedActor{}, err
		}
		return validatedActor{}, &terminalActorError{}
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return validatedActor{}, err
	}
	if p1Active {
		policy, err := m.effectivePolicyTx(ctx, tx, userID)
		if err != nil || !policy.Capabilities.CanLogin || policy.Group.Status != GroupStatusActive {
			return validatedActor{}, ErrUnauthenticated
		}
		if requirements.capability != "" {
			allowed, known := capabilityAllowed(policy.Capabilities, requirements.capability)
			if !known || !allowed {
				return validatedActor{}, ErrPermissionDenied
			}
		}
	} else if requirements.capability != "" {
		return validatedActor{}, ErrPermissionDenied
	}
	if requirements.admin && role != RoleAdmin {
		return validatedActor{}, ErrPermissionDenied
	}
	return validatedActor{UserID: userID, Username: username, Role: role, AuthVersion: currentAuth, Method: AuthMethodSession}, nil
}

func (m *Manager) validateTokenActorTx(ctx context.Context, tx *sql.Tx, actor Actor, requirements actorRequirements) (validatedActor, error) {
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return validatedActor{}, err
	}
	if p1Active {
		return validatedActor{}, ErrUnauthenticated
	}
	var userID, tokenAuth, currentAuth, reset, created int64
	var lookup, storedMAC []byte
	var username, role, status, encodedScopes, keyID string
	var expires, revoked, lastUsed sql.NullInt64
	query := `SELECT t.user_id, t.lookup_id, t.secret_hmac, t.key_id, t.scopes, t.auth_version, t.created_at, t.expires_at, t.revoked_at, t.last_used_at, u.username, u.role, u.status, u.reset_required, u.auth_version FROM m1_api_tokens t JOIN m1_users u ON u.id = t.user_id WHERE t.id = ?`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	err = tx.QueryRowContext(ctx, query, actor.credentialID).Scan(&userID, &lookup, &storedMAC, &keyID, &encodedScopes, &tokenAuth, &created, &expires, &revoked, &lastUsed, &username, &role, &status, &reset, &currentAuth)
	if err != nil || userID != actor.userID || subtle.ConstantTimeCompare(lookup, actor.lookup) != 1 || len(storedMAC) != 32 || subtle.ConstantTimeCompare(storedMAC, actor.credentialMAC) != 1 || keyID != m.keys.Tokens.ID {
		return validatedActor{}, ErrUnauthenticated
	}
	last := fromMicros(created)
	if lastUsed.Valid {
		last = fromMicros(lastUsed.Int64)
	}
	now := m.now()
	if revoked.Valid || !expires.Valid || status != UserStatusActive || !validRole(role) || reset != 0 || tokenAuth != currentAuth || clockRewound(now, fromMicros(created), last) {
		return validatedActor{}, ErrUnauthenticated
	}
	if expiredWithSkew(now, fromMicros(expires.Int64)) {
		result, err := tx.ExecContext(ctx, `UPDATE m1_api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), actor.credentialID)
		if err != nil {
			return validatedActor{}, ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return validatedActor{}, ErrUnauthenticated
		}
		metadata := AuditMetadata{RequestID: actor.requestID, Source: actor.source}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &userID, AuthMethod: AuthMethodAPIToken, Metadata: metadata, Event: auditEvent{TargetType: "api_token", TargetID: fmt.Sprint(actor.credentialID), Action: "token.expire", Result: "success", Reason: "credential_expired", Before: map[string]interface{}{"revoked": false}, After: map[string]interface{}{"revoked": true}}}); err != nil {
			return validatedActor{}, err
		}
		return validatedActor{}, &terminalActorError{}
	}
	scopes, err := parseScopes(encodedScopes)
	if err != nil {
		return validatedActor{}, ErrUnauthenticated
	}
	if requirements.sessionOnly {
		return validatedActor{}, ErrPermissionDenied
	}
	if requirements.admin && role != RoleAdmin {
		return validatedActor{}, ErrPermissionDenied
	}
	if !hasScopes(scopes, requirements.scopes) {
		return validatedActor{}, ErrInsufficientScope
	}
	return validatedActor{UserID: userID, Username: username, Role: role, AuthVersion: currentAuth, Method: AuthMethodAPIToken, Scopes: scopes}, nil
}

func clockRewound(now time.Time, values ...time.Time) bool {
	for _, value := range values {
		if now.Before(value.Add(-ClockSkew)) {
			return true
		}
	}
	return false
}

func expiredWithSkew(now, expiry time.Time) bool {
	return now.After(expiry.Add(ClockSkew))
}

func hasScopes(actual, required []Scope) bool {
	available := make(map[Scope]bool, len(actual))
	for _, scope := range actual {
		available[scope] = true
	}
	for _, scope := range required {
		if !available[scope] {
			return false
		}
	}
	return true
}

func hasTokenV2Scopes(actual, required []TokenScope) bool {
	available := make(map[TokenScope]bool, len(actual))
	for _, scope := range actual {
		available[scope] = true
	}
	for _, scope := range required {
		if !available[scope] {
			return false
		}
	}
	return true
}
