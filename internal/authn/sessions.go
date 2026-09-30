package authn

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go-file/internal/migrate"
)

const sessionPrefix = "gfs_v1_"

type parsedCredential struct {
	lookup []byte
	secret []byte
}

// BeginLogin creates an anonymous, server-side pre-authentication session.
// Login accepts no direct password exchange without this cookie and CSRF token.
func (m *Manager) BeginLogin(ctx context.Context, metadata AuditMetadata, bindings ...BrowserBinding) (SessionCredentials, error) {
	if err := validateContext(ctx); err != nil {
		return SessionCredentials{}, err
	}
	if _, err := m.normalizeAuditMetadata(ctx, metadata); err != nil {
		return SessionCredentials{}, err
	}
	origin, err := normalizeBrowserBinding(bindings)
	if err != nil {
		return SessionCredentials{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	defer rollback(tx)
	if m.dialect == migrate.SQLite {
		// Acquire SQLite's single-writer reservation before any reads without
		// changing a durable row or firing row-level update behavior.
		if _, err := tx.ExecContext(ctx, `UPDATE m1_install_state SET global_epoch = global_epoch WHERE id = 0`); err != nil {
			return SessionCredentials{}, ErrInternal
		}
	} else {
		// Serialize the global count-and-insert decision across MySQL pools and
		// processes.
		var installID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM m1_install_state WHERE id = 1 FOR UPDATE`).Scan(&installID); err != nil {
			if err == sql.ErrNoRows {
				return SessionCredentials{}, ErrNotInstalled
			}
			return SessionCredentials{}, ErrInternal
		}
	}
	state, err := m.installState(ctx, tx)
	if err != nil || state.InstalledAt == nil {
		return SessionCredentials{}, ErrNotInstalled
	}
	if err := m.verifyAuditPresence(ctx, tx); err != nil {
		return SessionCredentials{}, err
	}
	cutoff := now.Add(-ClockSkew).UnixMicro()
	if err := m.cleanupPreAuthTx(ctx, tx, now.UnixMicro(), cutoff); err != nil {
		return SessionCredentials{}, err
	}
	var outstanding int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_sessions WHERE user_id IS NULL AND auth_version = 0 AND revoked_at IS NULL AND global_epoch = ? AND idle_expires_at >= ? AND absolute_expires_at >= ?`, state.GlobalEpoch, cutoff, cutoff).Scan(&outstanding); err != nil {
		return SessionCredentials{}, ErrInternal
	}
	if outstanding >= MaxOutstandingPreAuthSessions {
		if err := commit(tx); err != nil {
			return SessionCredentials{}, err
		}
		return SessionCredentials{}, ErrPreAuthCapacity
	}
	raw, lookup, secret, csrf, err := m.newSessionMaterial()
	if err != nil {
		return SessionCredentials{}, err
	}
	expires := now.Add(PreAuthLifetime)
	placeholder := make([]byte, 32)
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_sessions (lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) VALUES (?, ?, ?, NULL, ?, ?, ?, NULL, 0, ?, ?)`,
		lookup, placeholder, placeholder, expires.UnixMicro(), expires.UnixMicro(), now.UnixMicro(), state.GlobalEpoch, now.UnixMicro())
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		return SessionCredentials{}, ErrInternal
	}
	secretMAC := m.preAuthSessionHMAC(id, state.GlobalEpoch, now.UnixMicro(), expires.UnixMicro(), lookup, secret, origin)
	csrfMAC := m.preAuthCSRFHMAC(id, state.GlobalEpoch, now.UnixMicro(), expires.UnixMicro(), lookup, secretMAC, csrf, origin)
	update, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET secret_hmac = ?, csrf_hmac = ? WHERE id = ? AND secret_hmac = ? AND csrf_hmac = ?`, secretMAC, csrfMAC, id, placeholder, placeholder)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	if changed, err := update.RowsAffected(); err != nil || changed != 1 {
		return SessionCredentials{}, ErrInternal
	}
	if err := commit(tx); err != nil {
		return SessionCredentials{}, err
	}
	cookie := sessionCookie(raw, now, expires)
	return SessionCredentials{Credential: raw, ExpiresAt: expires, Cookie: cookie, CSRFToken: base64.RawURLEncoding.EncodeToString(csrf), Session: SessionPrincipal{SessionID: id, CreatedAt: now, LastSeenAt: now, IdleExpiresAt: expires, AbsoluteExpiresAt: expires}}, nil
}

func (m *Manager) VerifyPreAuthCSRF(ctx context.Context, rawSession, csrfToken string, bindings ...BrowserBinding) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	parsed, csrf, err := parseSessionAndCSRF(rawSession, csrfToken)
	if err != nil {
		return ErrCSRF
	}
	origin, err := normalizeBrowserBinding(bindings)
	if err != nil {
		return ErrCSRF
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrCSRF
	}
	defer rollback(tx)
	if err := m.lockAuditAppendTx(ctx, tx); err != nil {
		return ErrCSRF
	}
	if err := m.verifyAuditPresence(ctx, tx); err != nil {
		return ErrCSRF
	}
	var id, created, lastSeen, idle, absolute, authVersion, epoch, currentEpoch int64
	var secretMAC, csrfMAC []byte
	var userID, revoked sql.NullInt64
	query := `SELECT s.id, s.user_id, s.secret_hmac, s.csrf_hmac, s.created_at, s.last_seen_at, s.idle_expires_at, s.absolute_expires_at, s.revoked_at, s.auth_version, s.global_epoch, i.global_epoch FROM m1_sessions s JOIN m1_install_state i ON i.id = 1 WHERE s.lookup_id = ?`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	err = tx.QueryRowContext(ctx, query, parsed.lookup).
		Scan(&id, &userID, &secretMAC, &csrfMAC, &created, &lastSeen, &idle, &absolute, &revoked, &authVersion, &epoch, &currentEpoch)
	if err != nil || userID.Valid || revoked.Valid || authVersion != 0 || epoch != currentEpoch || created != lastSeen || idle != absolute ||
		!m.validPreAuthHMACs(id, epoch, created, absolute, parsed.lookup, parsed.secret, csrf, secretMAC, csrfMAC, origin) {
		return ErrCSRF
	}
	now := m.now()
	if clockRewound(now, fromMicros(created), fromMicros(lastSeen)) {
		return ErrCSRF
	}
	if expiredWithSkew(now, fromMicros(idle)) || expiredWithSkew(now, fromMicros(absolute)) {
		projection, err := readPreAuthProjection(ctx, tx, id)
		if err != nil || m.retirePreAuthTx(ctx, tx, now.UnixMicro(), projection, false, AuditMetadata{}) != nil || commit(tx) != nil {
			return ErrCSRF
		}
		return ErrCSRF
	}
	return nil
}

func (m *Manager) Login(ctx context.Context, request LoginRequest) (SessionCredentials, error) {
	if err := validateContext(ctx); err != nil {
		return SessionCredentials{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return SessionCredentials{}, err
	}
	origin, err := normalizeBrowserBinding([]BrowserBinding{request.Binding})
	if request.Binding.Origin == "" {
		origin, err = normalizeBrowserBinding(nil)
	}
	if err != nil {
		return SessionCredentials{}, err
	}
	parsed, csrf, preAuthErr := parseSessionAndCSRF(request.PreAuthCookie, request.PreAuthCSRF)
	inputValid := validateUsername(request.Username) == nil && validatePasswordInput(request.Password) == nil
	if preAuthErr != nil || !m.validPreAuth(ctx, parsed, csrf, origin) {
		m.emitAuthenticationDenial(AuthenticationDenialRequest{Method: AuthMethodPassword, Reason: "preauth_rejected", Audit: metadata})
		return SessionCredentials{}, ErrCSRF
	}
	var user User
	var encoded []byte
	var reset int64
	queryErr := sql.ErrNoRows
	if inputValid {
		m.usageMu.Lock()
		user, encoded, reset, queryErr = m.readAuthenticatedUserCandidate(ctx, request.Username)
		m.usageMu.Unlock()
		if queryErr != nil && queryErr != sql.ErrNoRows {
			return SessionCredentials{}, queryErr
		}
		select {
		case m.loginSlots <- struct{}{}:
			defer func() { <-m.loginSlots }()
		default:
			return SessionCredentials{}, ErrAuthenticationCapacity
		}
	}
	verified := false
	needsRehash := false
	if queryErr == nil {
		verification, verifyErr := m.password.Verify(ctx, string(encoded), request.Password)
		verified = verifyErr == nil && verification.Valid
		needsRehash = verified && verification.NeedsRehash
		if verifyErr != nil && ctx.Err() == nil {
			if _, dummyErr := m.password.Verify(ctx, string(m.dummyHash), request.Password); dummyErr != nil && ctx.Err() == nil {
				return SessionCredentials{}, ErrInternal
			}
		}
	} else if inputValid {
		_, _ = m.password.Verify(ctx, string(m.dummyHash), request.Password)
	}
	if ctx.Err() != nil {
		return SessionCredentials{}, ctx.Err()
	}
	var rehash string
	if needsRehash {
		rehash, err = m.password.Hash(ctx, request.Password)
		if err != nil {
			if ctx.Err() != nil {
				return SessionCredentials{}, ctx.Err()
			}
			return SessionCredentials{}, ErrInternal
		}
	}
	raw, lookup, secret, newCSRF, err := m.newSessionMaterial()
	if err != nil {
		return SessionCredentials{}, err
	}
	denialReason := ""
	defer func() {
		if denialReason != "" {
			m.emitAuthenticationDenial(AuthenticationDenialRequest{Method: AuthMethodPassword, Reason: denialReason, Audit: metadata})
		}
	}()
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return SessionCredentials{}, err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return SessionCredentials{}, err
	}
	_, validPreAuth, consumeErr := m.consumePreAuthTx(ctx, tx, parsed, csrf, preAuthErr, now, metadata, origin)
	if consumeErr != nil {
		return SessionCredentials{}, consumeErr
	}
	if !validPreAuth {
		if err := commit(tx); err != nil {
			return SessionCredentials{}, err
		}
		denialReason = "preauth_rejected"
		return SessionCredentials{}, ErrCSRF
	}
	if !inputValid || queryErr != nil || !verified || user.Status != UserStatusActive || !validRole(user.Role) || reset != 0 {
		if err := commit(tx); err != nil {
			return SessionCredentials{}, err
		}
		if queryErr == nil && verified && reset != 0 {
			return SessionCredentials{}, ErrPasswordResetRequired
		}
		denialReason = "credentials_rejected"
		return SessionCredentials{}, ErrInvalidCredentials
	}
	var currentHash []byte
	var currentReset int64
	lockQuery := `SELECT username, password_hash, reset_required, role, status, auth_version FROM m1_users WHERE id = ?`
	if m.dialect == migrate.MySQL {
		lockQuery += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, lockQuery, user.ID).Scan(&user.Username, &currentHash, &currentReset, &user.Role, &user.Status, &user.AuthVersion); err != nil || !bytes.Equal(currentHash, encoded) || currentReset != 0 || user.Status != UserStatusActive || !validRole(user.Role) {
		if err := commit(tx); err != nil {
			return SessionCredentials{}, err
		}
		denialReason = "credentials_rejected"
		return SessionCredentials{}, ErrInvalidCredentials
	}
	beforeUser, err := readUserAuthorityProjection(ctx, tx, user.ID)
	if err != nil || !bytes.Equal(beforeUser.PasswordHash, currentHash) {
		return SessionCredentials{}, ErrAuditIntegrity
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return SessionCredentials{}, err
	}
	if p1Active {
		policy, err := m.effectivePolicyTx(ctx, tx, user.ID)
		if err != nil || policy.Group.Status != GroupStatusActive || !policy.Capabilities.CanLogin {
			if err := commit(tx); err != nil {
				return SessionCredentials{}, err
			}
			denialReason = "credentials_rejected"
			return SessionCredentials{}, ErrInvalidCredentials
		}
	}
	if rehash != "" {
		result, updateErr := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, updated_at = ? WHERE id = ? AND password_hash = ?`, []byte(rehash), now.UnixMicro(), user.ID, currentHash)
		if updateErr != nil {
			return SessionCredentials{}, ErrInternal
		}
		if changed, rowsErr := result.RowsAffected(); rowsErr != nil || changed != 1 {
			return SessionCredentials{}, ErrInvalidCredentials
		}
		afterUser, projectionErr := readUserAuthorityProjection(ctx, tx, user.ID)
		if projectionErr != nil {
			return SessionCredentials{}, projectionErr
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &user.ID, AuthMethod: AuthMethodPassword, Metadata: metadata, Event: auditEvent{
			TargetType: "user", TargetID: fmt.Sprint(user.ID), Action: "user.password.rehash", Result: "success", Reason: "password_verifier_rehashed",
			Before: m.userAuthorityAuditState(beforeUser), After: m.userAuthorityAuditState(afterUser),
		}}); err != nil {
			return SessionCredentials{}, err
		}
	}
	credentials, err := m.insertAuthenticatedSessionTx(ctx, tx, now, now, now.Add(m.sessionAbsolute), user, raw, lookup, secret, newCSRF, origin)
	if err != nil {
		return SessionCredentials{}, err
	}
	after, err := m.sessionCredentialAuditAfter(ctx, tx, credentials.Session.SessionID, nil)
	if err != nil {
		return SessionCredentials{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &user.ID, AuthMethod: AuthMethodPassword, Metadata: metadata, Event: auditEvent{
		TargetType: "session", TargetID: fmt.Sprint(credentials.Session.SessionID), Action: "session.login", Result: "success", Reason: "password_verified", After: after,
	}}); err != nil {
		return SessionCredentials{}, err
	}
	if err := commit(tx); err != nil {
		return SessionCredentials{}, err
	}
	credentials.Session.Actor = m.newActor(actorSession, credentials.Session.SessionID, user.ID, lookup, m.sessionSecretHMAC(origin, lookup, secret), metadata, origin)
	return credentials, nil
}

func (m *Manager) validPreAuth(ctx context.Context, parsed parsedCredential, csrf []byte, origin string) bool {
	var id, created, lastSeen, idle, absolute, authVersion, epoch, currentEpoch int64
	var secretMAC, csrfMAC []byte
	var userID, revoked sql.NullInt64
	err := m.db.QueryRowContext(ctx, `SELECT s.id, s.user_id, s.secret_hmac, s.csrf_hmac, s.created_at, s.last_seen_at, s.idle_expires_at, s.absolute_expires_at, s.revoked_at, s.auth_version, s.global_epoch, i.global_epoch FROM m1_sessions s JOIN m1_install_state i ON i.id = 1 WHERE s.lookup_id = ?`, parsed.lookup).
		Scan(&id, &userID, &secretMAC, &csrfMAC, &created, &lastSeen, &idle, &absolute, &revoked, &authVersion, &epoch, &currentEpoch)
	if err != nil || userID.Valid || revoked.Valid || authVersion != 0 || epoch != currentEpoch || created != lastSeen || idle != absolute || len(secretMAC) != 32 || len(csrfMAC) != 32 ||
		!m.validPreAuthHMACs(id, epoch, created, absolute, parsed.lookup, parsed.secret, csrf, secretMAC, csrfMAC, origin) {
		return false
	}
	now := m.now()
	return !clockRewound(now, fromMicros(created), fromMicros(lastSeen))
}

func (m *Manager) consumePreAuthTx(ctx context.Context, tx *sql.Tx, parsed parsedCredential, csrf []byte, parseErr error, now time.Time, metadata AuditMetadata, origin string) (int64, bool, error) {
	if parseErr != nil {
		return 0, false, nil
	}
	var id, created, lastSeen, idle, absolute, authVersion, epoch, currentEpoch int64
	var userID, revoked sql.NullInt64
	var secretMAC, csrfMAC []byte
	query := `SELECT s.id, s.user_id, s.secret_hmac, s.csrf_hmac, s.created_at, s.last_seen_at, s.idle_expires_at, s.absolute_expires_at, s.revoked_at, s.auth_version, s.global_epoch, i.global_epoch FROM m1_sessions s JOIN m1_install_state i ON i.id = 1 WHERE s.lookup_id = ?`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, parsed.lookup).Scan(&id, &userID, &secretMAC, &csrfMAC, &created, &lastSeen, &idle, &absolute, &revoked, &authVersion, &epoch, &currentEpoch); err != nil || userID.Valid || revoked.Valid || authVersion != 0 || epoch != currentEpoch {
		return 0, false, nil
	}
	invalid := created != lastSeen || idle != absolute ||
		!m.validPreAuthHMACs(id, epoch, created, absolute, parsed.lookup, parsed.secret, csrf, secretMAC, csrfMAC, origin) ||
		clockRewound(now, fromMicros(created), fromMicros(lastSeen))
	expired := expiredWithSkew(now, fromMicros(idle)) || expiredWithSkew(now, fromMicros(absolute))
	if invalid || expired {
		if expired {
			before, err := readPreAuthProjection(ctx, tx, id)
			if err != nil {
				return 0, false, err
			}
			if err := m.retirePreAuthTx(ctx, tx, now.UnixMicro(), before, false, metadata); err != nil {
				return 0, false, err
			}
		}
		return 0, false, nil
	}
	before, err := readPreAuthProjection(ctx, tx, id)
	if err != nil {
		return 0, false, err
	}
	if err := m.retirePreAuthTx(ctx, tx, now.UnixMicro(), before, true, metadata); err != nil {
		return 0, false, err
	}
	return id, true, nil
}

func (m *Manager) preAuthSessionHMAC(id, epoch, created, expires int64, lookup, secret []byte, origin string) []byte {
	return keyedHMAC(m.keys.Sessions, "preauth-session-secret-v3", encodeInt64(id), encodeInt64(epoch), encodeInt64(created), encodeInt64(expires), lookup, secret, []byte(origin))
}

func (m *Manager) preAuthCSRFHMAC(id, epoch, created, expires int64, lookup, secretMAC, csrf []byte, origin string) []byte {
	return keyedHMAC(m.keys.CSRF, "preauth-session-csrf-v3", encodeInt64(id), encodeInt64(epoch), encodeInt64(created), encodeInt64(expires), lookup, secretMAC, csrf, []byte(origin))
}

func (m *Manager) validPreAuthHMACs(id, epoch, created, expires int64, lookup, secret, csrf, storedSecret, storedCSRF []byte, origin string) bool {
	if id <= 0 {
		return false
	}
	expectedSecret := m.preAuthSessionHMAC(id, epoch, created, expires, lookup, secret, origin)
	expectedCSRF := m.preAuthCSRFHMAC(id, epoch, created, expires, lookup, expectedSecret, csrf, origin)
	return subtle.ConstantTimeCompare(expectedSecret, storedSecret) == 1 && subtle.ConstantTimeCompare(expectedCSRF, storedCSRF) == 1
}

func (m *Manager) newSessionMaterial() (string, []byte, []byte, []byte, error) {
	lookup, err := m.randomBytes(lookupLength)
	if err != nil {
		return "", nil, nil, nil, err
	}
	secret, err := m.randomBytes(secretLength)
	if err != nil {
		return "", nil, nil, nil, err
	}
	csrf, err := m.randomBytes(secretLength)
	if err != nil {
		return "", nil, nil, nil, err
	}
	raw := sessionPrefix + base64.RawURLEncoding.EncodeToString(lookup) + "_" + base64.RawURLEncoding.EncodeToString(secret)
	return raw, lookup, secret, csrf, nil
}

func (m *Manager) insertAuthenticatedSessionTx(ctx context.Context, tx *sql.Tx, now, created, absolute time.Time, user User, raw string, lookup, secret, csrf []byte, origin string) (SessionCredentials, error) {
	state, err := m.installState(ctx, tx)
	if err != nil || state.InstalledAt == nil {
		return SessionCredentials{}, ErrNotInstalled
	}
	if policyAbsolute := created.Add(m.sessionAbsolute); policyAbsolute.Before(absolute) {
		absolute = policyAbsolute
	}
	if !now.Before(absolute) {
		return SessionCredentials{}, ErrUnauthenticated
	}
	idle := now.Add(m.sessionIdle)
	if idle.After(absolute) {
		idle = absolute
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_sessions (lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?)`,
		lookup, m.sessionSecretHMAC(origin, lookup, secret), m.sessionCSRFHMAC(origin, lookup, csrf), user.ID,
		idle.UnixMicro(), absolute.UnixMicro(), now.UnixMicro(), user.AuthVersion, state.GlobalEpoch, created.UnixMicro())
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		return SessionCredentials{}, ErrInternal
	}
	principal := SessionPrincipal{SessionID: id, UserID: user.ID, Username: user.Username, Role: user.Role, AuthVersion: user.AuthVersion, GlobalEpoch: state.GlobalEpoch, LastSeenAt: now, IdleExpiresAt: idle, AbsoluteExpiresAt: absolute, CreatedAt: created}
	return SessionCredentials{Credential: raw, ExpiresAt: absolute, Cookie: sessionCookie(raw, now, absolute), CSRFToken: base64.RawURLEncoding.EncodeToString(csrf), Session: principal}, nil
}

func (m *Manager) sessionSecretHMAC(origin string, lookup, secret []byte) []byte {
	return keyedHMAC(m.keys.Sessions, "session-secret-v2", lookup, secret, []byte(origin))
}

func (m *Manager) sessionCSRFHMAC(origin string, lookup, csrf []byte) []byte {
	return keyedHMAC(m.keys.CSRF, "session-csrf-v2", lookup, csrf, []byte(origin))
}

func sessionCookie(raw string, now, absolute time.Time) http.Cookie {
	remaining := absolute.Sub(now)
	maxAge := int(remaining / time.Second)
	if remaining > 0 && maxAge == 0 {
		maxAge = 1
	}
	if maxAge < 0 {
		maxAge = 0
	}
	return http.Cookie{Name: SessionCookieName, Value: raw, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: absolute, MaxAge: maxAge}
}

func parseSessionAndCSRF(rawSession, csrfToken string) (parsedCredential, []byte, error) {
	parsed, err := parseCredential(rawSession, sessionPrefix)
	if err != nil {
		return parsedCredential{}, nil, err
	}
	csrf, err := base64.RawURLEncoding.Strict().DecodeString(csrfToken)
	if err != nil || len(csrf) != secretLength || base64.RawURLEncoding.EncodeToString(csrf) != csrfToken {
		return parsedCredential{}, nil, ErrCSRF
	}
	return parsed, csrf, nil
}

func parseCredential(raw, prefix string) (parsedCredential, error) {
	if len(raw) != len(prefix)+22+1+43 || !strings.HasPrefix(raw, prefix) {
		return parsedCredential{}, ErrUnauthenticated
	}
	encoded := raw[len(prefix):]
	if encoded[22] != '_' {
		return parsedCredential{}, ErrUnauthenticated
	}
	encodedLookup, encodedSecret := encoded[:22], encoded[23:]
	lookup, err := base64.RawURLEncoding.Strict().DecodeString(encodedLookup)
	if err != nil || len(lookup) != lookupLength || base64.RawURLEncoding.EncodeToString(lookup) != encodedLookup {
		return parsedCredential{}, ErrUnauthenticated
	}
	secret, err := base64.RawURLEncoding.Strict().DecodeString(encodedSecret)
	if err != nil || len(secret) != secretLength || base64.RawURLEncoding.EncodeToString(secret) != encodedSecret {
		return parsedCredential{}, ErrUnauthenticated
	}
	return parsedCredential{lookup: lookup, secret: secret}, nil
}

func (m *Manager) AuthenticateSession(ctx context.Context, raw string, metadata AuditMetadata, bindings ...BrowserBinding) (principal SessionPrincipal, resultErr error) {
	if err := validateContext(ctx); err != nil {
		return SessionPrincipal{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return SessionPrincipal{}, err
	}
	origin, err := normalizeBrowserBinding(bindings)
	if err != nil {
		return SessionPrincipal{}, ErrUnauthenticated
	}
	defer func() {
		if errors.Is(resultErr, ErrUnauthenticated) {
			m.emitAuthenticationDenial(AuthenticationDenialRequest{Method: AuthMethodSession, Reason: "credential_rejected", Audit: metadata})
		}
	}()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	parsed, parseErr := parseCredential(raw, sessionPrefix)
	if parseErr != nil {
		return SessionPrincipal{}, ErrUnauthenticated
	}
	var candidateMAC []byte
	dummyMAC := keyedHMAC(m.keys.Sessions, "session-candidate-dummy-v2", parsed.lookup, parsed.secret, []byte(origin))
	candidateErr := m.db.QueryRowContext(ctx, `SELECT COALESCE((SELECT secret_hmac FROM m1_sessions WHERE lookup_id = ? AND user_id IS NOT NULL), ?)`, parsed.lookup, dummyMAC).Scan(&candidateMAC)
	if candidateErr != nil {
		return SessionPrincipal{}, ErrInternal
	}
	if len(candidateMAC) != 32 || subtle.ConstantTimeCompare(m.sessionSecretHMAC(origin, parsed.lookup, parsed.secret), candidateMAC) != 1 {
		return SessionPrincipal{}, ErrUnauthenticated
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionPrincipal{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return SessionPrincipal{}, err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return SessionPrincipal{}, err
	}
	var storedMAC []byte
	var revoked sql.NullInt64
	var status string
	var reset, currentAuth, currentEpoch int64
	principal, storedMAC, revoked, status, reset, currentAuth, currentEpoch, err = m.readSession(ctx, tx, parsed.lookup)
	if err != nil || subtle.ConstantTimeCompare(m.sessionSecretHMAC(origin, parsed.lookup, parsed.secret), storedMAC) != 1 {
		return SessionPrincipal{}, ErrAuditIntegrity
	}
	now := m.now()
	invalid := revoked.Valid || status != UserStatusActive || !validRole(principal.Role) || reset != 0 || principal.AuthVersion != currentAuth || principal.GlobalEpoch != currentEpoch || clockRewound(now, principal.CreatedAt, principal.LastSeenAt)
	principal.IdleExpiresAt, principal.AbsoluteExpiresAt = m.effectiveSessionDeadlines(principal.CreatedAt, principal.LastSeenAt, principal.IdleExpiresAt, principal.AbsoluteExpiresAt)
	expired := expiredWithSkew(now, principal.IdleExpiresAt) || expiredWithSkew(now, principal.AbsoluteExpiresAt)
	if invalid || expired {
		if err := m.expireSessionTx(ctx, tx, now, principal.SessionID, principal.UserID, expired && !revoked.Valid, metadata); err != nil {
			return SessionPrincipal{}, err
		}
		return SessionPrincipal{}, ErrUnauthenticated
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return SessionPrincipal{}, err
	}
	if p1Active {
		policy, err := m.effectivePolicyTx(ctx, tx, principal.UserID)
		if err != nil {
			return SessionPrincipal{}, err
		}
		if policy.Group.Status != GroupStatusActive || !policy.Capabilities.CanLogin {
			return SessionPrincipal{}, ErrPermissionDenied
		}
	}
	if now.Before(principal.IdleExpiresAt) && !now.Before(principal.LastSeenAt.Add(m.sessionLastUseWriteInterval())) {
		window := m.sessionIdle
		if durableWindow := principal.IdleExpiresAt.Sub(principal.LastSeenAt); durableWindow < window {
			window = durableWindow
		}
		idle := now.Add(window)
		if idle.After(principal.AbsoluteExpiresAt) {
			idle = principal.AbsoluteExpiresAt
		}
		before, _, projectionErr := readSessionCredentialProjection(ctx, tx, principal.SessionID)
		if projectionErr != nil || before.LastSeenAt != principal.LastSeenAt.UnixMicro() || before.IdleExpiresAt != principal.IdleExpiresAt.UnixMicro() || before.AbsoluteExpiresAt != principal.AbsoluteExpiresAt.UnixMicro() ||
			before.AuthVersion != currentAuth || before.GlobalEpoch != currentEpoch || subtle.ConstantTimeCompare(before.Lookup, parsed.lookup) != 1 || subtle.ConstantTimeCompare(before.SecretHMAC, storedMAC) != 1 {
			return SessionPrincipal{}, ErrUnauthenticated
		}
		result, updateErr := tx.ExecContext(ctx, `UPDATE m1_sessions SET last_seen_at = ?, idle_expires_at = ? WHERE id = ? AND revoked_at IS NULL AND last_seen_at = ? AND idle_expires_at = ? AND absolute_expires_at = ? AND auth_version = ? AND global_epoch = ? AND EXISTS (SELECT 1 FROM m1_users u WHERE u.id = m1_sessions.user_id AND u.status = 'active' AND u.role IN ('admin', 'user') AND u.reset_required = '0' AND u.auth_version = ?) AND EXISTS (SELECT 1 FROM m1_install_state i WHERE i.id = 1 AND i.global_epoch = ?)`,
			now.UnixMicro(), idle.UnixMicro(), principal.SessionID, before.LastSeenAt, before.IdleExpiresAt, before.AbsoluteExpiresAt, currentAuth, currentEpoch, currentAuth, currentEpoch)
		if updateErr != nil {
			return SessionPrincipal{}, ErrInternal
		}
		changed, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			return SessionPrincipal{}, ErrInternal
		}
		if changed == 1 {
			after := before
			after.LastSeenAt, after.IdleExpiresAt = now.UnixMicro(), idle.UnixMicro()
			if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &principal.UserID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{
				TargetType: "session", TargetID: fmt.Sprint(principal.SessionID), Action: "session.use", Result: "success", Reason: "session_use_recorded",
				Before: m.sessionMutableAuditState(before), After: m.sessionMutableAuditState(after),
			}}); err != nil {
				return SessionPrincipal{}, err
			}
			principal.LastSeenAt, principal.IdleExpiresAt = now, idle
		} else {
			return SessionPrincipal{}, ErrUnauthenticated
		}
	}
	if err := commit(tx); err != nil {
		return SessionPrincipal{}, err
	}
	principal.Actor = m.newActor(actorSession, principal.SessionID, principal.UserID, parsed.lookup, storedMAC, metadata, origin)
	return principal, nil
}

func (m *Manager) readSession(ctx context.Context, query rowQueryer, lookup []byte) (SessionPrincipal, []byte, sql.NullInt64, string, int64, int64, int64, error) {
	var principal SessionPrincipal
	var storedMAC []byte
	var revoked sql.NullInt64
	var status string
	var reset, currentAuth, currentEpoch int64
	err := query.QueryRowContext(ctx, `SELECT s.id, s.user_id, u.username, u.role, s.auth_version, s.global_epoch, s.last_seen_at, s.idle_expires_at, s.absolute_expires_at, s.created_at, s.secret_hmac, s.revoked_at, u.status, u.reset_required, u.auth_version, i.global_epoch FROM m1_sessions s JOIN m1_users u ON u.id = s.user_id JOIN m1_install_state i ON i.id = 1 WHERE s.lookup_id = ?`, lookup).
		Scan(&principal.SessionID, &principal.UserID, &principal.Username, &principal.Role, &principal.AuthVersion, &principal.GlobalEpoch, newMicroTime(&principal.LastSeenAt), newMicroTime(&principal.IdleExpiresAt), newMicroTime(&principal.AbsoluteExpiresAt), newMicroTime(&principal.CreatedAt), &storedMAC, &revoked, &status, &reset, &currentAuth, &currentEpoch)
	if err == sql.ErrNoRows {
		return SessionPrincipal{}, nil, sql.NullInt64{}, "", 0, 0, 0, ErrUnauthenticated
	}
	if err != nil || len(storedMAC) != 32 {
		return SessionPrincipal{}, nil, sql.NullInt64{}, "", 0, 0, 0, ErrInternal
	}
	return principal, storedMAC, revoked, status, reset, currentAuth, currentEpoch, nil
}

func (m *Manager) VerifyCSRF(ctx context.Context, actor Actor, csrfToken string, bindings ...BrowserBinding) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if !m.actorProofValid(actor) || actor.kind != actorSession {
		return ErrCSRF
	}
	origin, err := normalizeBrowserBinding(bindings)
	if err != nil || actor.browserOrigin != origin {
		return ErrCSRF
	}
	csrf, err := base64.RawURLEncoding.Strict().DecodeString(csrfToken)
	if err != nil || len(csrf) != secretLength || base64.RawURLEncoding.EncodeToString(csrf) != csrfToken {
		return ErrCSRF
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrCSRF
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{}); err != nil {
		return finishActorValidation(tx, err, ErrCSRF)
	}
	var stored []byte
	var revoked sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT csrf_hmac, revoked_at FROM m1_sessions WHERE id = ? AND lookup_id = ?`, actor.credentialID, actor.lookup).Scan(&stored, &revoked); err != nil || revoked.Valid || subtle.ConstantTimeCompare(m.sessionCSRFHMAC(origin, actor.lookup, csrf), stored) != 1 {
		return ErrCSRF
	}
	return nil
}

func (m *Manager) RotateSession(ctx context.Context, actor Actor, metadata AuditMetadata) (SessionCredentials, error) {
	if err := validateContext(ctx); err != nil {
		return SessionCredentials{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return SessionCredentials{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	raw, lookup, secret, csrf, err := m.newSessionMaterial()
	if err != nil {
		return SessionCredentials{}, err
	}
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{})
	if err != nil {
		return SessionCredentials{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if actor.kind != actorSession {
		return SessionCredentials{}, ErrUnauthenticated
	}
	var created, absolute int64
	if err := tx.QueryRowContext(ctx, `SELECT created_at, absolute_expires_at FROM m1_sessions WHERE id = ?`, actor.credentialID).Scan(&created, &absolute); err != nil || !now.Before(fromMicros(absolute)) {
		return SessionCredentials{}, ErrUnauthenticated
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), actor.credentialID)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return SessionCredentials{}, ErrUnauthenticated
	}
	user := User{ID: validated.UserID, Username: validated.Username, Role: validated.Role, Status: UserStatusActive, AuthVersion: validated.AuthVersion}
	credentials, err := m.insertAuthenticatedSessionTx(ctx, tx, now, fromMicros(created), fromMicros(absolute), user, raw, lookup, secret, csrf, actor.browserOrigin)
	if err != nil {
		return SessionCredentials{}, err
	}
	after, err := m.sessionCredentialAuditAfter(ctx, tx, credentials.Session.SessionID, map[string]interface{}{"session_id": credentials.Session.SessionID})
	if err != nil {
		return SessionCredentials{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &user.ID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{TargetType: "session", TargetID: fmt.Sprint(credentials.Session.SessionID), Action: "session.rotate", Result: "success", Reason: "session_credential_rotated", Before: map[string]interface{}{"session_id": actor.credentialID}, After: after}}); err != nil {
		return SessionCredentials{}, err
	}
	if err := commit(tx); err != nil {
		return SessionCredentials{}, err
	}
	credentials.Session.Actor = m.newActor(actorSession, credentials.Session.SessionID, user.ID, lookup, m.sessionSecretHMAC(actor.browserOrigin, lookup, secret), metadata, actor.browserOrigin)
	return credentials, nil
}

func (m *Manager) Logout(ctx context.Context, actor Actor, metadata AuditMetadata) error {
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
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if actor.kind != actorSession {
		return ErrUnauthenticated
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), actor.credentialID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrUnauthenticated
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{TargetType: "session", TargetID: fmt.Sprint(actor.credentialID), Action: "session.logout", Result: "success", Reason: "current_session_revoked", Before: map[string]interface{}{"revoked": false}, After: map[string]interface{}{"revoked": true}}}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) expireSessionTx(ctx context.Context, tx *sql.Tx, now time.Time, sessionID, userID int64, expire bool, metadata AuditMetadata) error {
	if !expire {
		return nil
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), sessionID)
	if err != nil {
		return ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return ErrInternal
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &userID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{TargetType: "session", TargetID: fmt.Sprint(sessionID), Action: "session.expire", Result: "success", Reason: "credential_expired", Before: map[string]interface{}{"revoked": false}, After: map[string]interface{}{"revoked": true}}}); err != nil {
		return err
	}
	return commit(tx)
}

type microTimeScanner struct{ destination *time.Time }

func newMicroTime(destination *time.Time) *microTimeScanner {
	return &microTimeScanner{destination: destination}
}

func (scanner *microTimeScanner) Scan(source interface{}) error {
	var value int64
	switch typed := source.(type) {
	case int64:
		value = typed
	case []byte:
		parsed, err := parseInt64(string(typed))
		if err != nil {
			return err
		}
		value = parsed
	default:
		return fmt.Errorf("invalid timestamp")
	}
	*scanner.destination = fromMicros(value)
	return nil
}

func parseInt64(value string) (int64, error) {
	if value == "" {
		return 0, fmt.Errorf("empty integer")
	}
	var result int64
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' || result > (1<<63-1-int64(value[i]-'0'))/10 {
			return 0, fmt.Errorf("invalid integer")
		}
		result = result*10 + int64(value[i]-'0')
	}
	return result, nil
}
