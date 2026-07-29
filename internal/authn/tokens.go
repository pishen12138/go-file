package authn

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"fmt"
	"sort"
	"strings"
	"time"
)

const tokenPrefix = "gfp_v1_"

func normalizeScopes(scopes []Scope, allowEmpty bool) ([]Scope, string, error) {
	if len(scopes) == 0 && !allowEmpty {
		return nil, "", fmt.Errorf("%w: at least one scope is required", ErrInvalidInput)
	}
	seen := make(map[Scope]bool, len(scopes))
	for _, scope := range scopes {
		switch scope {
		case ScopeUpload:
		default:
			return nil, "", fmt.Errorf("%w: unknown scope", ErrInvalidInput)
		}
		if seen[scope] {
			return nil, "", fmt.Errorf("%w: duplicate scope", ErrInvalidInput)
		}
		seen[scope] = true
	}
	normalized := append([]Scope(nil), scopes...)
	sort.Slice(normalized, func(i, j int) bool { return normalized[i] < normalized[j] })
	values := make([]string, len(normalized))
	for i := range normalized {
		values[i] = string(normalized[i])
	}
	return normalized, strings.Join(values, ","), nil
}

func parseScopes(encoded string) ([]Scope, error) {
	if encoded == "" {
		return nil, ErrUnauthenticated
	}
	parts := strings.Split(encoded, ",")
	scopes := make([]Scope, len(parts))
	for i := range parts {
		scopes[i] = Scope(parts[i])
	}
	normalized, canonical, err := normalizeScopes(scopes, false)
	if err != nil || canonical != encoded {
		return nil, ErrUnauthenticated
	}
	return normalized, nil
}

func (m *Manager) CreateToken(ctx context.Context, actor Actor, request CreateTokenRequest) (TokenCredentials, error) {
	if err := validateContext(ctx); err != nil {
		return TokenCredentials{}, err
	}
	if err := validateName(request.Name); err != nil {
		return TokenCredentials{}, err
	}
	scopes, encodedScopes, err := normalizeScopes(request.Scopes, false)
	if err != nil {
		return TokenCredentials{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return TokenCredentials{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	if err := m.verifyAuditPresence(ctx, m.db); err != nil {
		return TokenCredentials{}, err
	}
	now := m.now()
	if request.ExpiresAt != nil {
		expires := request.ExpiresAt.UTC()
		if !expires.After(now) {
			return TokenCredentials{}, fmt.Errorf("%w: expiry must be in the future", ErrInvalidInput)
		}
		request.ExpiresAt = &expires
	}
	lookup, err := m.randomBytes(lookupLength)
	if err != nil {
		return TokenCredentials{}, err
	}
	secret, err := m.randomBytes(secretLength)
	if err != nil {
		return TokenCredentials{}, err
	}
	raw := tokenPrefix + base64.RawURLEncoding.EncodeToString(lookup) + "_" + base64.RawURLEncoding.EncodeToString(secret)
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return TokenCredentials{}, ErrInternal
	}
	defer rollback(tx)
	requirements := actorRequirements{sessionOnly: true}
	validated, err := m.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return TokenCredentials{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_api_tokens (lookup_id, secret_hmac, key_id, user_id, name, scopes, auth_version, expires_at, revoked_at, last_used_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?)`,
		lookup, keyedHMAC(m.keys.Tokens, "api-token", lookup, secret), m.keys.Tokens.ID, validated.UserID, request.Name, encodedScopes, validated.AuthVersion, nullableTimeMicros(request.ExpiresAt), now.UnixMicro())
	if err != nil {
		return TokenCredentials{}, ErrInternal
	}
	tokenID, err := result.LastInsertId()
	if err != nil || tokenID <= 0 {
		return TokenCredentials{}, ErrInternal
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "api_token", TargetID: fmt.Sprint(tokenID), Action: "token.create", Result: "success", Reason: "api_token_created", After: map[string]interface{}{"scopes": encodedScopes, "user_id": validated.UserID, "auth_version": validated.AuthVersion}}}); err != nil {
		return TokenCredentials{}, err
	}
	if err := commit(tx); err != nil {
		return TokenCredentials{}, err
	}
	return TokenCredentials{Token: raw, Metadata: APIToken{ID: tokenID, UserID: validated.UserID, Name: request.Name, Scopes: scopes, AuthVersion: validated.AuthVersion, ExpiresAt: request.ExpiresAt, CreatedAt: now, KeyID: m.keys.Tokens.ID}}, nil
}

func (m *Manager) AuthenticateToken(ctx context.Context, raw string, metadata AuditMetadata, requiredScopes ...Scope) (TokenPrincipal, error) {
	if err := validateContext(ctx); err != nil {
		return TokenPrincipal{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return TokenPrincipal{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	if err := m.verifyAuditPresence(ctx, m.db); err != nil {
		return TokenPrincipal{}, err
	}
	required, _, err := normalizeScopes(requiredScopes, true)
	if err != nil {
		return TokenPrincipal{}, err
	}
	parsed, parseErr := parseCredential(raw, tokenPrefix)
	if parseErr != nil {
		if err := m.auditDeniedAuth(ctx, AuthMethodAPIToken, "api_token", m.credentialPseudonym(nil), "credential_rejected", metadata); err != nil {
			return TokenPrincipal{}, err
		}
		return TokenPrincipal{}, ErrUnauthenticated
	}
	var principal TokenPrincipal
	var storedMAC []byte
	var keyID, encodedScopes, status string
	var tokenAuth, currentAuth, reset, created int64
	var expires, revoked, lastUsed sql.NullInt64
	err = m.db.QueryRowContext(ctx, `SELECT t.id, t.user_id, u.username, u.role, t.auth_version, u.auth_version, t.secret_hmac, t.key_id, t.scopes, t.created_at, t.expires_at, t.revoked_at, t.last_used_at, u.status, u.reset_required FROM m1_api_tokens t JOIN m1_users u ON u.id = t.user_id WHERE t.lookup_id = ?`, parsed.lookup).
		Scan(&principal.TokenID, &principal.UserID, &principal.Username, &principal.Role, &tokenAuth, &currentAuth, &storedMAC, &keyID, &encodedScopes, &created, &expires, &revoked, &lastUsed, &status, &reset)
	actual := keyedHMAC(m.keys.Tokens, "api-token", parsed.lookup, parsed.secret)
	if err != nil || keyID != m.keys.Tokens.ID || len(storedMAC) != 32 || subtle.ConstantTimeCompare(actual, storedMAC) != 1 {
		if auditErr := m.auditDeniedAuth(ctx, AuthMethodAPIToken, "api_token", m.credentialPseudonym(parsed.lookup), "credential_rejected", metadata); auditErr != nil {
			return TokenPrincipal{}, auditErr
		}
		return TokenPrincipal{}, ErrUnauthenticated
	}
	last := fromMicros(created)
	if lastUsed.Valid {
		last = fromMicros(lastUsed.Int64)
	}
	now := m.now()
	invalid := status != UserStatusActive || !validRole(principal.Role) || reset != 0 || revoked.Valid || tokenAuth != currentAuth || clockRewound(now, fromMicros(created), last)
	expired := expires.Valid && expiredWithSkew(now, fromMicros(expires.Int64))
	if invalid || expired {
		if err := m.terminalTokenDenial(ctx, principal.TokenID, parsed.lookup, expired, metadata); err != nil {
			return TokenPrincipal{}, err
		}
		return TokenPrincipal{}, ErrUnauthenticated
	}
	principal.AuthVersion = tokenAuth
	principal.Scopes, err = parseScopes(encodedScopes)
	if err != nil {
		if auditErr := m.auditDeniedAuth(ctx, AuthMethodAPIToken, "api_token", m.credentialPseudonym(parsed.lookup), "scope_rejected", metadata); auditErr != nil {
			return TokenPrincipal{}, auditErr
		}
		return TokenPrincipal{}, ErrUnauthenticated
	}
	if !hasScopes(principal.Scopes, required) {
		if err := m.auditDeniedAuth(ctx, AuthMethodAPIToken, "api_token", m.credentialPseudonym(parsed.lookup), "scope_rejected", metadata); err != nil {
			return TokenPrincipal{}, err
		}
		return TokenPrincipal{}, ErrInsufficientScope
	}
	if !now.Before(last) && (!lastUsed.Valid || !now.Before(last.Add(LastUseWriteInterval))) {
		var result sql.Result
		if lastUsed.Valid {
			result, err = m.db.ExecContext(ctx, `UPDATE m1_api_tokens SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL AND last_used_at = ? AND EXISTS (SELECT 1 FROM m1_users u WHERE u.id = m1_api_tokens.user_id AND u.status = 'active' AND u.role IN ('admin', 'user') AND u.reset_required = '0' AND u.auth_version = ?)`, now.UnixMicro(), principal.TokenID, lastUsed.Int64, currentAuth)
		} else {
			result, err = m.db.ExecContext(ctx, `UPDATE m1_api_tokens SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL AND last_used_at IS NULL AND EXISTS (SELECT 1 FROM m1_users u WHERE u.id = m1_api_tokens.user_id AND u.status = 'active' AND u.role IN ('admin', 'user') AND u.reset_required = '0' AND u.auth_version = ?)`, now.UnixMicro(), principal.TokenID, currentAuth)
		}
		if err != nil {
			return TokenPrincipal{}, ErrInternal
		}
		changed, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			return TokenPrincipal{}, ErrInternal
		}
		if changed == 0 {
			var rereadRevoked sql.NullInt64
			var rereadUsed sql.NullInt64
			var rereadAuth, rereadCurrent, rereadReset int64
			var rereadRole, rereadStatus string
			if err := m.db.QueryRowContext(ctx, `SELECT t.revoked_at, t.last_used_at, t.auth_version, u.auth_version, u.role, u.status, u.reset_required FROM m1_api_tokens t JOIN m1_users u ON u.id = t.user_id WHERE t.id = ?`, principal.TokenID).Scan(&rereadRevoked, &rereadUsed, &rereadAuth, &rereadCurrent, &rereadRole, &rereadStatus, &rereadReset); err != nil || rereadRevoked.Valid || !rereadUsed.Valid || rereadAuth != rereadCurrent || rereadCurrent != currentAuth || !validRole(rereadRole) || rereadStatus != UserStatusActive || rereadReset != 0 || clockRewound(now, fromMicros(created), fromMicros(rereadUsed.Int64)) {
				return TokenPrincipal{}, ErrUnauthenticated
			}
		}
	}
	principal.Actor = m.newActor(actorToken, principal.TokenID, principal.UserID, parsed.lookup, storedMAC, metadata)
	return principal, nil
}

func (m *Manager) RevokeToken(ctx context.Context, actor Actor, tokenID int64, metadata AuditMetadata) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if tokenID <= 0 {
		return fmt.Errorf("%w: invalid token ID", ErrInvalidInput)
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return err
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
	requirements := actorRequirements{sessionOnly: true}
	validated, err := m.validateActorTx(ctx, tx, actor, requirements)
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	var userID int64
	var name string
	var revoked sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT user_id, name, revoked_at FROM m1_api_tokens WHERE id = ?`, tokenID).Scan(&userID, &name, &revoked); err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil {
		return ErrInternal
	}
	if userID != validated.UserID {
		return ErrPermissionDenied
	}
	if revoked.Valid {
		return ErrRevoked
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), tokenID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrRevoked
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "api_token", TargetID: fmt.Sprint(tokenID), Action: "token.revoke", Result: "success", Reason: "api_token_revoked", Before: map[string]interface{}{"revoked": false, "user_id": userID}, After: map[string]interface{}{"revoked": true, "user_id": userID}}}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) terminalTokenDenial(ctx context.Context, tokenID int64, lookup []byte, expire bool, metadata AuditMetadata) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrAudit
	}
	defer rollback(tx)
	if expire {
		if _, err := tx.ExecContext(ctx, `UPDATE m1_api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, m.now().UnixMicro(), tokenID); err != nil {
			return ErrInternal
		}
	}
	if err := m.appendDeniedAuthTx(ctx, tx, m.now(), AuthMethodAPIToken, "api_token", m.credentialPseudonym(lookup), "credential_rejected", metadata); err != nil {
		return err
	}
	return commit(tx)
}

func nullableTimeMicros(value *time.Time) interface{} {
	if value == nil {
		return nil
	}
	return value.UTC().UnixMicro()
}
