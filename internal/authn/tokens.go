package authn

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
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
	expires := request.ExpiresAt.UTC()
	if request.ExpiresAt.IsZero() || !expires.After(now) {
		return TokenCredentials{}, fmt.Errorf("%w: expiry must be in the future", ErrInvalidInput)
	}
	request.ExpiresAt = expires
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
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return TokenCredentials{}, err
	}
	if p1Active {
		return TokenCredentials{}, ErrPermissionDenied
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_api_tokens (lookup_id, secret_hmac, key_id, user_id, name, scopes, auth_version, expires_at, revoked_at, last_used_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?)`,
		lookup, keyedHMAC(m.keys.Tokens, "api-token", lookup, secret), m.keys.Tokens.ID, validated.UserID, request.Name, encodedScopes, validated.AuthVersion, request.ExpiresAt.UnixMicro(), now.UnixMicro())
	if err != nil {
		return TokenCredentials{}, ErrInternal
	}
	tokenID, err := result.LastInsertId()
	if err != nil || tokenID <= 0 {
		return TokenCredentials{}, ErrInternal
	}
	after, err := m.tokenCredentialAuditAfter(ctx, tx, tokenID)
	if err != nil {
		return TokenCredentials{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "api_token", TargetID: fmt.Sprint(tokenID), Action: "token.create", Result: "success", Reason: "api_token_created", After: after}}); err != nil {
		return TokenCredentials{}, err
	}
	if err := commit(tx); err != nil {
		return TokenCredentials{}, err
	}
	return TokenCredentials{Token: raw, Metadata: APIToken{ID: tokenID, UserID: validated.UserID, Name: request.Name, Scopes: scopes, AuthVersion: validated.AuthVersion, ExpiresAt: request.ExpiresAt, CreatedAt: now, KeyID: m.keys.Tokens.ID}}, nil
}

func (m *Manager) AuthenticateToken(ctx context.Context, raw string, metadata AuditMetadata, requiredScopes ...Scope) (principal TokenPrincipal, resultErr error) {
	if err := validateContext(ctx); err != nil {
		return TokenPrincipal{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return TokenPrincipal{}, err
	}
	defer func() {
		reason := ""
		switch {
		case errors.Is(resultErr, ErrUnauthenticated):
			reason = "credential_rejected"
		case errors.Is(resultErr, ErrInsufficientScope):
			reason = "scope_rejected"
		}
		if reason != "" {
			m.emitAuthenticationDenial(AuthenticationDenialRequest{Method: AuthMethodAPIToken, Reason: reason, Audit: metadata})
		}
	}()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	required, _, err := normalizeScopes(requiredScopes, true)
	if err != nil {
		return TokenPrincipal{}, err
	}
	parsed, err := parseCredential(raw, tokenPrefix)
	if err != nil {
		return TokenPrincipal{}, ErrUnauthenticated
	}
	var candidateMAC []byte
	dummyMAC := keyedHMAC(m.keys.Tokens, "token-candidate-dummy", parsed.lookup, parsed.secret)
	if err := m.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT secret_hmac FROM m1_api_tokens WHERE lookup_id = ?), ?)`, parsed.lookup, dummyMAC).Scan(&candidateMAC); err != nil {
		return TokenPrincipal{}, ErrInternal
	}
	if len(candidateMAC) != 32 || subtle.ConstantTimeCompare(keyedHMAC(m.keys.Tokens, "api-token", parsed.lookup, parsed.secret), candidateMAC) != 1 {
		return TokenPrincipal{}, ErrUnauthenticated
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return TokenPrincipal{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return TokenPrincipal{}, err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return TokenPrincipal{}, err
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return TokenPrincipal{}, err
	}
	if p1Active {
		return TokenPrincipal{}, ErrUnauthenticated
	}
	var storedMAC []byte
	var keyID, encodedScopes, status string
	var tokenAuth, currentAuth, reset, created int64
	var expires, revoked, lastUsed sql.NullInt64
	query := `SELECT t.id, t.user_id, u.username, u.role, t.auth_version, u.auth_version, t.secret_hmac, t.key_id, t.scopes, t.created_at, t.expires_at, t.revoked_at, t.last_used_at, u.status, u.reset_required FROM m1_api_tokens t JOIN m1_users u ON u.id = t.user_id WHERE t.lookup_id = ?`
	if m.dialect == "mysql" {
		query += ` FOR UPDATE`
	}
	err = tx.QueryRowContext(ctx, query, parsed.lookup).
		Scan(&principal.TokenID, &principal.UserID, &principal.Username, &principal.Role, &tokenAuth, &currentAuth, &storedMAC, &keyID, &encodedScopes, &created, &expires, &revoked, &lastUsed, &status, &reset)
	actual := keyedHMAC(m.keys.Tokens, "api-token", parsed.lookup, parsed.secret)
	if err != nil || keyID != m.keys.Tokens.ID || len(storedMAC) != 32 || subtle.ConstantTimeCompare(actual, storedMAC) != 1 {
		return TokenPrincipal{}, ErrAuditIntegrity
	}
	last := fromMicros(created)
	if lastUsed.Valid {
		last = fromMicros(lastUsed.Int64)
	}
	now := m.now()
	invalid := status != UserStatusActive || !validRole(principal.Role) || reset != 0 || revoked.Valid || !expires.Valid || tokenAuth != currentAuth || clockRewound(now, fromMicros(created), last)
	expired := expires.Valid && expiredWithSkew(now, fromMicros(expires.Int64))
	if invalid || expired {
		if err := m.expireTokenTx(ctx, tx, now, principal.TokenID, principal.UserID, expired && !revoked.Valid, metadata); err != nil {
			return TokenPrincipal{}, err
		}
		return TokenPrincipal{}, ErrUnauthenticated
	}
	principal.AuthVersion = tokenAuth
	principal.Scopes, err = parseScopes(encodedScopes)
	if err != nil {
		return TokenPrincipal{}, ErrAuditIntegrity
	}
	if !hasScopes(principal.Scopes, required) {
		return TokenPrincipal{}, ErrInsufficientScope
	}
	if !now.Before(last.Add(LastUseWriteInterval)) {
		before, _, projectionErr := readTokenCredentialProjection(ctx, tx, principal.TokenID)
		if projectionErr != nil || before.LastUsedAt.Valid != lastUsed.Valid || before.LastUsedAt.Valid && before.LastUsedAt.Int64 != lastUsed.Int64 {
			return TokenPrincipal{}, ErrAuditIntegrity
		}
		var result sql.Result
		if lastUsed.Valid {
			result, err = tx.ExecContext(ctx, `UPDATE m1_api_tokens SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL AND last_used_at = ? AND EXISTS (SELECT 1 FROM m1_users u WHERE u.id = m1_api_tokens.user_id AND u.status = 'active' AND u.role IN ('admin', 'user') AND u.reset_required = '0' AND u.auth_version = ?)`, now.UnixMicro(), principal.TokenID, lastUsed.Int64, currentAuth)
		} else {
			result, err = tx.ExecContext(ctx, `UPDATE m1_api_tokens SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL AND last_used_at IS NULL AND EXISTS (SELECT 1 FROM m1_users u WHERE u.id = m1_api_tokens.user_id AND u.status = 'active' AND u.role IN ('admin', 'user') AND u.reset_required = '0' AND u.auth_version = ?)`, now.UnixMicro(), principal.TokenID, currentAuth)
		}
		if err != nil {
			return TokenPrincipal{}, ErrInternal
		}
		changed, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			return TokenPrincipal{}, ErrInternal
		}
		if changed != 1 {
			return TokenPrincipal{}, ErrUnauthenticated
		}
		after := before
		after.LastUsedAt = sql.NullInt64{Int64: now.UnixMicro(), Valid: true}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &principal.UserID, AuthMethod: AuthMethodAPIToken, Metadata: metadata, Event: auditEvent{
			TargetType: "api_token", TargetID: fmt.Sprint(principal.TokenID), Action: "token.use", Result: "success", Reason: "token_use_recorded",
			Before: m.tokenMutableAuditState(before), After: m.tokenMutableAuditState(after),
		}}); err != nil {
			return TokenPrincipal{}, err
		}
	}
	if err := commit(tx); err != nil {
		return TokenPrincipal{}, err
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
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if p1Active {
		return ErrPermissionDenied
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

func (m *Manager) expireTokenTx(ctx context.Context, tx *sql.Tx, now time.Time, tokenID, userID int64, expire bool, metadata AuditMetadata) error {
	if !expire {
		return nil
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), tokenID)
	if err != nil {
		return ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return ErrInternal
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &userID, AuthMethod: AuthMethodAPIToken, Metadata: metadata, Event: auditEvent{TargetType: "api_token", TargetID: fmt.Sprint(tokenID), Action: "token.expire", Result: "success", Reason: "credential_expired", Before: map[string]interface{}{"revoked": false}, After: map[string]interface{}{"revoked": true}}}); err != nil {
		return err
	}
	return commit(tx)
}
