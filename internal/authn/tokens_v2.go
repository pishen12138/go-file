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

const tokenV2Prefix = "gfp_v2_"

func normalizeTokenV2Scopes(scopes []TokenScope, allowEmpty bool) ([]TokenScope, string, error) {
	if len(scopes) == 0 && !allowEmpty {
		return nil, "", fmt.Errorf("%w: at least one scope is required", ErrInvalidInput)
	}
	if len(scopes) > 3 {
		return nil, "", fmt.Errorf("%w: at most three scopes are allowed", ErrInvalidInput)
	}
	seen := make(map[TokenScope]bool, len(scopes))
	for _, scope := range scopes {
		switch scope {
		case TokenScopeUploadFile, TokenScopeUploadImage, TokenScopePublishPublic:
		default:
			return nil, "", fmt.Errorf("%w: unknown scope", ErrInvalidInput)
		}
		if seen[scope] {
			return nil, "", fmt.Errorf("%w: duplicate scope", ErrInvalidInput)
		}
		seen[scope] = true
	}
	normalized := sortedTokenScopes(scopes)
	values := make([]string, len(normalized))
	for index := range normalized {
		values[index] = string(normalized[index])
	}
	return normalized, strings.Join(values, ","), nil
}

func parseTokenV2Scopes(encoded string) ([]TokenScope, error) {
	scopes := stringsToTokenScopes(encoded)
	normalized, canonical, err := normalizeTokenV2Scopes(scopes, false)
	if err != nil || canonical != encoded {
		return nil, ErrUnauthenticated
	}
	return normalized, nil
}

func (m *Manager) tokenV2SecretHMAC(lookup, secret []byte) []byte {
	return keyedHMAC(m.keys.Tokens, "api-token-v2", lookup, secret)
}

func canonicalTokenV2Expiry(now, requested time.Time) (time.Time, error) {
	if requested.IsZero() {
		return time.Time{}, fmt.Errorf("%w: expiry must be in the next 90 days", ErrInvalidInput)
	}
	created := fromMicros(now.UTC().UnixMicro())
	expires := fromMicros(requested.UTC().UnixMicro())
	if !expires.After(created) || expires.After(created.Add(TokenMaxLifetime)) {
		return time.Time{}, fmt.Errorf("%w: expiry must be in the next 90 days", ErrInvalidInput)
	}
	return expires, nil
}

func (m *Manager) CreateTokenV2(ctx context.Context, actor Actor, request CreateTokenV2Request) (TokenV2Credentials, error) {
	if err := validateContext(ctx); err != nil {
		return TokenV2Credentials{}, err
	}
	if err := validateName(request.Name); err != nil {
		return TokenV2Credentials{}, err
	}
	scopes, encodedScopes, err := normalizeTokenV2Scopes(request.Scopes, false)
	if err != nil {
		return TokenV2Credentials{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return TokenV2Credentials{}, err
	}
	lookup, err := m.randomBytes(lookupLength)
	if err != nil {
		return TokenV2Credentials{}, err
	}
	secret, err := m.randomBytes(secretLength)
	if err != nil {
		return TokenV2Credentials{}, err
	}
	raw := tokenV2Prefix + base64.RawURLEncoding.EncodeToString(lookup) + "_" + base64.RawURLEncoding.EncodeToString(secret)
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return TokenV2Credentials{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true, capability: CapabilityCreateAPIToken})
	if err != nil {
		return TokenV2Credentials{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	now := m.now()
	expires, err := canonicalTokenV2Expiry(now, request.ExpiresAt)
	if err != nil {
		return TokenV2Credentials{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m3_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, last_used_at, revoked_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, NULL, NULL, ?)`,
		lookup, m.tokenV2SecretHMAC(lookup, secret), m.keys.Tokens.ID, validated.UserID, validated.AuthVersion,
		request.Name, expires.UnixMicro(), now.UnixMicro())
	if err != nil {
		return TokenV2Credentials{}, ErrInternal
	}
	tokenID, err := result.LastInsertId()
	if err != nil || tokenID <= 0 {
		return TokenV2Credentials{}, ErrInternal
	}
	for _, scope := range scopes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, ?)`, tokenID, string(scope)); err != nil {
			return TokenV2Credentials{}, ErrInternal
		}
	}
	projection, err := m.readTokenV2Projection(ctx, tx, tokenID)
	if err != nil {
		return TokenV2Credentials{}, err
	}
	if projection.Scopes != encodedScopes {
		return TokenV2Credentials{}, ErrAuditIntegrity
	}
	storedScopes, err := parseTokenV2Scopes(projection.Scopes)
	if err != nil {
		return TokenV2Credentials{}, ErrAuditIntegrity
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{
		TargetType: "credential_v2", TargetID: canonicalID(tokenID), Action: "credential_v2.create", Result: "success", Reason: "api_credential_v2_created", After: m.tokenV2AuditState(projection),
	}}); err != nil {
		return TokenV2Credentials{}, err
	}
	if err := commit(tx); err != nil {
		return TokenV2Credentials{}, err
	}
	return TokenV2Credentials{Secret: raw, Metadata: tokenV2Metadata(projection, storedScopes)}, nil
}

func tokenV2Metadata(value tokenV2Projection, scopes []TokenScope) APITokenV2 {
	result := APITokenV2{ID: value.ID, UserID: value.UserID, Name: value.Name, Scopes: append([]TokenScope(nil), scopes...), ExpiresAt: fromMicros(value.ExpiresAt), CreatedAt: fromMicros(value.CreatedAt)}
	if value.LastUsedAt.Valid {
		timestamp := fromMicros(value.LastUsedAt.Int64)
		result.LastUsedAt = &timestamp
	}
	if value.RevokedAt.Valid {
		timestamp := fromMicros(value.RevokedAt.Int64)
		result.RevokedAt = &timestamp
	}
	return result
}

func (m *Manager) ListTokensV2(ctx context.Context, actor Actor, page PageRequest) (TokenV2Page, error) {
	if err := validateContext(ctx); err != nil {
		return TokenV2Page{}, err
	}
	before, limit, err := pageValues(page)
	if err != nil {
		return TokenV2Page{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return TokenV2Page{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return TokenV2Page{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m3_api_tokens WHERE user_id = ? AND id < ? ORDER BY id DESC LIMIT ?`, validated.UserID, before, limit+1)
	if err != nil {
		return TokenV2Page{}, ErrInternal
	}
	ids := make([]int64, 0, limit+1)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return TokenV2Page{}, ErrInternal
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return TokenV2Page{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return TokenV2Page{}, ErrInternal
	}
	hasMore := len(ids) > limit
	if hasMore {
		ids = ids[:limit]
	}
	tokens := make([]APITokenV2, 0, len(ids))
	for _, id := range ids {
		projection, err := m.readTokenV2Projection(ctx, tx, id)
		if err != nil {
			return TokenV2Page{}, err
		}
		scopes, err := parseTokenV2Scopes(projection.Scopes)
		if err != nil {
			return TokenV2Page{}, ErrAuditIntegrity
		}
		tokens = append(tokens, tokenV2Metadata(projection, scopes))
	}
	return TokenV2Page{Tokens: tokens, HasMore: hasMore, NextBeforeID: nextPageID(ids, hasMore)}, nil
}

func (m *Manager) RevokeTokenV2(ctx context.Context, actor Actor, request RevokeTokenV2Request) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if request.TokenID <= 0 {
		return ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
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
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := m.readTokenV2Projection(ctx, tx, request.TokenID)
	if err != nil || before.UserID != validated.UserID {
		return ErrNotFound
	}
	if before.RevokedAt.Valid {
		return nil
	}
	now := m.now()
	result, err := tx.ExecContext(ctx, `UPDATE m3_api_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL`, now.UnixMicro(), request.TokenID, validated.UserID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	after, err := m.readTokenV2Projection(ctx, tx, request.TokenID)
	if err != nil {
		return err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{
		TargetType: "credential_v2", TargetID: canonicalID(request.TokenID), Action: "credential_v2.revoke", Result: "success", Reason: "api_credential_v2_revoked",
		Before: m.tokenV2AuditState(before), After: m.tokenV2AuditState(after),
	}}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) AuthenticateTokenV2(ctx context.Context, raw string, metadata AuditMetadata, requiredScopes ...TokenScope) (principal TokenV2Principal, resultErr error) {
	if err := validateContext(ctx); err != nil {
		return TokenV2Principal{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return TokenV2Principal{}, err
	}
	defer func() {
		reason := ""
		if errors.Is(resultErr, ErrUnauthenticated) {
			reason = "credential_rejected"
		} else if errors.Is(resultErr, ErrInsufficientScope) {
			reason = "scope_rejected"
		}
		if reason != "" {
			m.emitAuthenticationDenial(AuthenticationDenialRequest{Method: AuthMethodAPIToken, Reason: reason, Audit: metadata})
		}
	}()
	required, _, err := normalizeTokenV2Scopes(requiredScopes, true)
	if err != nil {
		return TokenV2Principal{}, err
	}
	parsed, err := parseCredential(raw, tokenV2Prefix)
	if err != nil {
		return TokenV2Principal{}, ErrUnauthenticated
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	var candidate []byte
	dummy := keyedHMAC(m.keys.Tokens, "token-v2-candidate-dummy", parsed.lookup, parsed.secret)
	if err := m.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT secret_hmac FROM m3_api_tokens WHERE lookup_id = ?), ?)`, parsed.lookup, dummy).Scan(&candidate); err != nil {
		return TokenV2Principal{}, ErrInternal
	}
	if len(candidate) != 32 || subtle.ConstantTimeCompare(candidate, m.tokenV2SecretHMAC(parsed.lookup, parsed.secret)) != 1 {
		return TokenV2Principal{}, ErrUnauthenticated
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return TokenV2Principal{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return TokenV2Principal{}, err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return TokenV2Principal{}, err
	}
	var tokenID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM m3_api_tokens WHERE lookup_id = ?`, parsed.lookup).Scan(&tokenID); err != nil || tokenID <= 0 {
		return TokenV2Principal{}, ErrAuditIntegrity
	}
	projection, err := m.readTokenV2Projection(ctx, tx, tokenID)
	if err != nil || subtle.ConstantTimeCompare(projection.SecretHMAC, m.tokenV2SecretHMAC(parsed.lookup, parsed.secret)) != 1 {
		return TokenV2Principal{}, ErrAuditIntegrity
	}
	var reset, currentAuth int64
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT username, role, status, reset_required, auth_version FROM m1_users WHERE id = ?`, projection.UserID).
		Scan(&principal.Username, &principal.Role, &status, &reset, &currentAuth); err != nil {
		return TokenV2Principal{}, ErrAuditIntegrity
	}
	now := m.now()
	last := fromMicros(projection.CreatedAt)
	if projection.LastUsedAt.Valid {
		last = fromMicros(projection.LastUsedAt.Int64)
	}
	invalid := projection.RevokedAt.Valid || status != UserStatusActive || reset != 0 || projection.AuthVersion != currentAuth ||
		!validRole(principal.Role) || clockRewound(now, fromMicros(projection.CreatedAt), last)
	expired := expiredWithSkew(now, fromMicros(projection.ExpiresAt))
	if invalid || expired {
		if expired && !projection.RevokedAt.Valid {
			if _, err := tx.ExecContext(ctx, `UPDATE m3_api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), projection.ID); err != nil {
				return TokenV2Principal{}, ErrInternal
			}
			after, err := m.readTokenV2Projection(ctx, tx, projection.ID)
			if err != nil {
				return TokenV2Principal{}, err
			}
			if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &projection.UserID, AuthMethod: AuthMethodAPIToken, Metadata: metadata, Event: auditEvent{
				TargetType: "credential_v2", TargetID: canonicalID(projection.ID), Action: "credential_v2.expire", Result: "success", Reason: "api_credential_v2_expired",
				Before: m.tokenV2AuditState(projection), After: m.tokenV2AuditState(after),
			}}); err != nil {
				return TokenV2Principal{}, err
			}
			if err := commit(tx); err != nil {
				return TokenV2Principal{}, err
			}
		}
		return TokenV2Principal{}, ErrUnauthenticated
	}
	policy, err := m.effectivePolicyTx(ctx, tx, projection.UserID)
	if err != nil {
		return TokenV2Principal{}, err
	}
	if policy.Group.Status != GroupStatusActive || !policy.Capabilities.CanLogin {
		return TokenV2Principal{}, ErrPermissionDenied
	}
	principal.TokenID, principal.UserID, principal.AuthVersion = projection.ID, projection.UserID, projection.AuthVersion
	principal.Scopes, err = parseTokenV2Scopes(projection.Scopes)
	if err != nil {
		return TokenV2Principal{}, ErrAuditIntegrity
	}
	if !hasTokenV2Scopes(principal.Scopes, required) {
		return TokenV2Principal{}, ErrInsufficientScope
	}
	for _, scope := range required {
		allowed := true
		switch scope {
		case TokenScopeUploadFile, TokenScopeUploadImage:
			allowed = policy.Capabilities.CanUploadAPI
		case TokenScopePublishPublic:
			allowed = policy.Capabilities.CanPublishPublic
		}
		if !allowed {
			return TokenV2Principal{}, ErrPermissionDenied
		}
	}
	if !now.Before(last.Add(LastUseWriteInterval)) {
		before := projection
		var result sql.Result
		if projection.LastUsedAt.Valid {
			result, err = tx.ExecContext(ctx, `UPDATE m3_api_tokens SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL AND last_used_at = ?`, now.UnixMicro(), projection.ID, projection.LastUsedAt.Int64)
		} else {
			result, err = tx.ExecContext(ctx, `UPDATE m3_api_tokens SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL AND last_used_at IS NULL`, now.UnixMicro(), projection.ID)
		}
		if err != nil {
			return TokenV2Principal{}, ErrInternal
		}
		if changed, err := result.RowsAffected(); err != nil || changed != 1 {
			return TokenV2Principal{}, ErrUnauthenticated
		}
		after, err := m.readTokenV2Projection(ctx, tx, projection.ID)
		if err != nil {
			return TokenV2Principal{}, err
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &projection.UserID, AuthMethod: AuthMethodAPIToken, Metadata: metadata, Event: auditEvent{
			TargetType: "credential_v2", TargetID: canonicalID(projection.ID), Action: "credential_v2.use", Result: "success", Reason: "api_credential_v2_use_recorded",
			Before: m.tokenV2AuditState(before), After: m.tokenV2AuditState(after),
		}}); err != nil {
			return TokenV2Principal{}, err
		}
		projection = after
	}
	if err := commit(tx); err != nil {
		return TokenV2Principal{}, err
	}
	principal.Actor = m.newActor(actorTokenV2, projection.ID, projection.UserID, projection.Lookup, projection.SecretHMAC, metadata)
	return principal, nil
}

func (m *Manager) validateTokenV2ActorTx(ctx context.Context, tx *sql.Tx, actor Actor, requirements actorRequirements) (validatedActor, error) {
	projection, err := m.readTokenV2Projection(ctx, tx, actor.credentialID)
	if err != nil || projection.UserID != actor.userID || subtle.ConstantTimeCompare(projection.Lookup, actor.lookup) != 1 ||
		subtle.ConstantTimeCompare(projection.SecretHMAC, actor.credentialMAC) != 1 {
		return validatedActor{}, ErrUnauthenticated
	}
	var username, role, status string
	var reset, currentAuth int64
	if err := tx.QueryRowContext(ctx, `SELECT username, role, status, reset_required, auth_version FROM m1_users WHERE id = ?`, projection.UserID).
		Scan(&username, &role, &status, &reset, &currentAuth); err != nil {
		return validatedActor{}, ErrUnauthenticated
	}
	last := fromMicros(projection.CreatedAt)
	if projection.LastUsedAt.Valid {
		last = fromMicros(projection.LastUsedAt.Int64)
	}
	now := m.now()
	if projection.RevokedAt.Valid || status != UserStatusActive || reset != 0 || currentAuth != projection.AuthVersion ||
		!validRole(role) || clockRewound(now, fromMicros(projection.CreatedAt), last) || expiredWithSkew(now, fromMicros(projection.ExpiresAt)) {
		return validatedActor{}, ErrUnauthenticated
	}
	policy, err := m.effectivePolicyTx(ctx, tx, projection.UserID)
	if err != nil || policy.Group.Status != GroupStatusActive || !policy.Capabilities.CanLogin {
		return validatedActor{}, ErrUnauthenticated
	}
	if requirements.admin && role != RoleAdmin || requirements.sessionOnly {
		return validatedActor{}, ErrPermissionDenied
	}
	if requirements.capability != "" {
		allowed, known := capabilityAllowed(policy.Capabilities, requirements.capability)
		if !known || !allowed {
			return validatedActor{}, ErrPermissionDenied
		}
	}
	scopes, err := parseTokenV2Scopes(projection.Scopes)
	if err != nil {
		return validatedActor{}, ErrUnauthenticated
	}
	if !hasTokenV2Scopes(scopes, requirements.v2Scopes) {
		return validatedActor{}, ErrInsufficientScope
	}
	switch requirements.capability {
	case "", CapabilityLogin:
	case CapabilityUploadAPI:
		if !hasTokenV2Scopes(scopes, []TokenScope{TokenScopeUploadFile}) && !hasTokenV2Scopes(scopes, []TokenScope{TokenScopeUploadImage}) {
			return validatedActor{}, ErrInsufficientScope
		}
	case CapabilityPublishPublic:
		if !hasTokenV2Scopes(scopes, []TokenScope{TokenScopePublishPublic}) {
			return validatedActor{}, ErrInsufficientScope
		}
	default:
		return validatedActor{}, ErrPermissionDenied
	}
	return validatedActor{UserID: projection.UserID, Username: username, Role: role, AuthVersion: currentAuth, Method: AuthMethodAPIToken}, nil
}

var _ = sort.Slice
var _ = time.Second
