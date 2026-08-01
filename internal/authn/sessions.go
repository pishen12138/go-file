package authn

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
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
func (m *Manager) BeginLogin(ctx context.Context, metadata AuditMetadata) (SessionCredentials, error) {
	if err := validateContext(ctx); err != nil {
		return SessionCredentials{}, err
	}
	if _, err := m.normalizeAuditMetadata(ctx, metadata); err != nil {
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
	if _, err := tx.ExecContext(ctx, `DELETE FROM m1_sessions WHERE user_id IS NULL AND auth_version = 0 AND (revoked_at IS NOT NULL OR idle_expires_at < ? OR absolute_expires_at < ?)`, cutoff, cutoff); err != nil {
		return SessionCredentials{}, ErrInternal
	}
	var outstanding int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_sessions WHERE user_id IS NULL AND auth_version = 0 AND revoked_at IS NULL AND idle_expires_at >= ? AND absolute_expires_at >= ?`, cutoff, cutoff).Scan(&outstanding); err != nil {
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
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_sessions (lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) VALUES (?, ?, ?, NULL, ?, ?, ?, NULL, 0, ?, ?)`,
		lookup, keyedHMAC(m.keys.Sessions, "session-secret", lookup, secret), keyedHMAC(m.keys.CSRF, "session-csrf", lookup, csrf), expires.UnixMicro(), expires.UnixMicro(), now.UnixMicro(), state.GlobalEpoch, now.UnixMicro())
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		return SessionCredentials{}, ErrInternal
	}
	if err := commit(tx); err != nil {
		return SessionCredentials{}, err
	}
	cookie := sessionCookie(raw, now, expires)
	return SessionCredentials{Cookie: cookie, CSRFToken: base64.RawURLEncoding.EncodeToString(csrf), Session: SessionPrincipal{SessionID: id, CreatedAt: now, LastSeenAt: now, IdleExpiresAt: expires, AbsoluteExpiresAt: expires}}, nil
}

func (m *Manager) VerifyPreAuthCSRF(ctx context.Context, rawSession, csrfToken string) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	if err := m.verifyAuditPresence(ctx, m.db); err != nil {
		return ErrCSRF
	}
	parsed, csrf, err := parseSessionAndCSRF(rawSession, csrfToken)
	if err != nil {
		return ErrCSRF
	}
	var id, created, lastSeen, idle, absolute int64
	var secretMAC, csrfMAC []byte
	var userID, revoked sql.NullInt64
	err = m.db.QueryRowContext(ctx, `SELECT id, user_id, secret_hmac, csrf_hmac, created_at, last_seen_at, idle_expires_at, absolute_expires_at, revoked_at FROM m1_sessions WHERE lookup_id = ?`, parsed.lookup).
		Scan(&id, &userID, &secretMAC, &csrfMAC, &created, &lastSeen, &idle, &absolute, &revoked)
	if err != nil || userID.Valid || revoked.Valid || subtle.ConstantTimeCompare(keyedHMAC(m.keys.Sessions, "session-secret", parsed.lookup, parsed.secret), secretMAC) != 1 || subtle.ConstantTimeCompare(keyedHMAC(m.keys.CSRF, "session-csrf", parsed.lookup, csrf), csrfMAC) != 1 {
		return ErrCSRF
	}
	now := m.now()
	if clockRewound(now, fromMicros(created), fromMicros(lastSeen)) {
		return ErrCSRF
	}
	if expiredWithSkew(now, fromMicros(idle)) || expiredWithSkew(now, fromMicros(absolute)) {
		_, _ = m.db.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), id)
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
	parsed, csrf, preAuthErr := parseSessionAndCSRF(request.PreAuthCookie, request.PreAuthCSRF)
	inputValid := validateUsername(request.Username) == nil && validatePasswordInput(request.Password) == nil
	if preAuthErr != nil || !m.validPreAuth(ctx, parsed, csrf) {
		m.mutationMu.Lock()
		m.usageMu.Lock()
		tx, err := m.db.BeginTx(ctx, nil)
		if err != nil {
			m.usageMu.Unlock()
			m.mutationMu.Unlock()
			return SessionCredentials{}, ErrAudit
		}
		if err := m.appendDeniedAuthTx(ctx, tx, m.now(), AuthMethodPassword, "login", m.usernamePseudonym(request.Username), "preauth_rejected", metadata); err != nil {
			_ = tx.Rollback()
			m.usageMu.Unlock()
			m.mutationMu.Unlock()
			return SessionCredentials{}, err
		}
		err = tx.Commit()
		m.usageMu.Unlock()
		m.mutationMu.Unlock()
		if err != nil {
			return SessionCredentials{}, ErrAudit
		}
		return SessionCredentials{}, ErrCSRF
	}
	var user User
	var encoded []byte
	var reset int64
	queryErr := sql.ErrNoRows
	if inputValid {
		queryErr = m.db.QueryRowContext(ctx, `SELECT id, username, password_hash, reset_required, role, status, auth_version, created_at, updated_at FROM m1_users WHERE username = ?`, request.Username).
			Scan(&user.ID, &user.Username, &encoded, &reset, &user.Role, &user.Status, &user.AuthVersion, newMicroTime(&user.CreatedAt), newMicroTime(&user.UpdatedAt))
	}
	if inputValid {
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
	} else if inputValid {
		_, _ = m.password.Verify(ctx, m.dummyHash, request.Password)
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
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	if err := m.verifyAuditPresence(ctx, m.db); err != nil {
		return SessionCredentials{}, err
	}
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	defer rollback(tx)
	preAuthID, validPreAuth := m.consumePreAuthTx(ctx, tx, parsed, csrf, preAuthErr, now)
	if !validPreAuth {
		if err := m.appendDeniedAuthTx(ctx, tx, now, AuthMethodPassword, "login", m.usernamePseudonym(request.Username), "preauth_rejected", metadata); err != nil {
			return SessionCredentials{}, err
		}
		if err := commit(tx); err != nil {
			return SessionCredentials{}, err
		}
		return SessionCredentials{}, ErrCSRF
	}
	if !inputValid || queryErr != nil || !verified || user.Status != UserStatusActive || !validRole(user.Role) || reset != 0 {
		if err := m.appendDeniedAuthTx(ctx, tx, now, AuthMethodPassword, "login", m.usernamePseudonym(request.Username), "credentials_rejected", metadata); err != nil {
			return SessionCredentials{}, err
		}
		if err := commit(tx); err != nil {
			return SessionCredentials{}, err
		}
		if queryErr == nil && verified && reset != 0 {
			return SessionCredentials{}, ErrPasswordResetRequired
		}
		return SessionCredentials{}, ErrInvalidCredentials
	}
	var currentHash []byte
	var currentReset int64
	lockQuery := `SELECT username, password_hash, reset_required, role, status, auth_version FROM m1_users WHERE id = ?`
	if m.dialect == migrate.MySQL {
		lockQuery += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, lockQuery, user.ID).Scan(&user.Username, &currentHash, &currentReset, &user.Role, &user.Status, &user.AuthVersion); err != nil || !bytes.Equal(currentHash, encoded) || currentReset != 0 || user.Status != UserStatusActive || !validRole(user.Role) {
		if err := m.appendDeniedAuthTx(ctx, tx, now, AuthMethodPassword, "login", m.usernamePseudonym(request.Username), "credentials_rejected", metadata); err != nil {
			return SessionCredentials{}, err
		}
		if err := commit(tx); err != nil {
			return SessionCredentials{}, err
		}
		return SessionCredentials{}, ErrInvalidCredentials
	}
	if rehash != "" {
		result, updateErr := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, updated_at = ? WHERE id = ? AND password_hash = ?`, []byte(rehash), now.UnixMicro(), user.ID, currentHash)
		if updateErr != nil {
			return SessionCredentials{}, ErrInternal
		}
		if changed, rowsErr := result.RowsAffected(); rowsErr != nil || changed != 1 {
			return SessionCredentials{}, ErrInvalidCredentials
		}
	}
	credentials, err := m.insertAuthenticatedSessionTx(ctx, tx, now, now, now.Add(m.sessionAbsolute), user, raw, lookup, secret, newCSRF)
	if err != nil {
		return SessionCredentials{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &user.ID, AuthMethod: AuthMethodPassword, Metadata: metadata, Event: auditEvent{
		TargetType: "session", TargetID: fmt.Sprint(credentials.Session.SessionID), Action: "session.login", Result: "success", Reason: "password_verified", After: map[string]interface{}{"preauth_session_id": preAuthID, "user_id": user.ID},
	}}); err != nil {
		return SessionCredentials{}, err
	}
	if err := commit(tx); err != nil {
		return SessionCredentials{}, err
	}
	credentials.Session.Actor = m.newActor(actorSession, credentials.Session.SessionID, user.ID, lookup, keyedHMAC(m.keys.Sessions, "session-secret", lookup, secret), metadata)
	return credentials, nil
}

func (m *Manager) validPreAuth(ctx context.Context, parsed parsedCredential, csrf []byte) bool {
	var created, lastSeen, idle, absolute int64
	var secretMAC, csrfMAC []byte
	var userID, revoked sql.NullInt64
	err := m.db.QueryRowContext(ctx, `SELECT user_id, secret_hmac, csrf_hmac, created_at, last_seen_at, idle_expires_at, absolute_expires_at, revoked_at FROM m1_sessions WHERE lookup_id = ?`, parsed.lookup).
		Scan(&userID, &secretMAC, &csrfMAC, &created, &lastSeen, &idle, &absolute, &revoked)
	if err != nil || userID.Valid || revoked.Valid || len(secretMAC) != 32 || len(csrfMAC) != 32 ||
		subtle.ConstantTimeCompare(keyedHMAC(m.keys.Sessions, "session-secret", parsed.lookup, parsed.secret), secretMAC) != 1 ||
		subtle.ConstantTimeCompare(keyedHMAC(m.keys.CSRF, "session-csrf", parsed.lookup, csrf), csrfMAC) != 1 {
		return false
	}
	now := m.now()
	return !clockRewound(now, fromMicros(created), fromMicros(lastSeen)) &&
		!expiredWithSkew(now, fromMicros(idle)) && !expiredWithSkew(now, fromMicros(absolute))
}

func (m *Manager) consumePreAuthTx(ctx context.Context, tx *sql.Tx, parsed parsedCredential, csrf []byte, parseErr error, now time.Time) (int64, bool) {
	if parseErr != nil {
		return 0, false
	}
	var id, created, lastSeen, idle, absolute int64
	var userID, revoked sql.NullInt64
	var secretMAC, csrfMAC []byte
	query := `SELECT id, user_id, secret_hmac, csrf_hmac, created_at, last_seen_at, idle_expires_at, absolute_expires_at, revoked_at FROM m1_sessions WHERE lookup_id = ?`
	if m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, parsed.lookup).Scan(&id, &userID, &secretMAC, &csrfMAC, &created, &lastSeen, &idle, &absolute, &revoked); err != nil || userID.Valid || revoked.Valid {
		return 0, false
	}
	invalid := subtle.ConstantTimeCompare(keyedHMAC(m.keys.Sessions, "session-secret", parsed.lookup, parsed.secret), secretMAC) != 1 || subtle.ConstantTimeCompare(keyedHMAC(m.keys.CSRF, "session-csrf", parsed.lookup, csrf), csrfMAC) != 1 || clockRewound(now, fromMicros(created), fromMicros(lastSeen))
	expired := expiredWithSkew(now, fromMicros(idle)) || expiredWithSkew(now, fromMicros(absolute))
	if invalid || expired {
		if expired {
			_, _ = tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), id)
		}
		return 0, false
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), id)
	if err != nil {
		return 0, false
	}
	changed, err := result.RowsAffected()
	return id, err == nil && changed == 1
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

func (m *Manager) insertAuthenticatedSessionTx(ctx context.Context, tx *sql.Tx, now, created, absolute time.Time, user User, raw string, lookup, secret, csrf []byte) (SessionCredentials, error) {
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
		lookup, keyedHMAC(m.keys.Sessions, "session-secret", lookup, secret), keyedHMAC(m.keys.CSRF, "session-csrf", lookup, csrf), user.ID,
		idle.UnixMicro(), absolute.UnixMicro(), now.UnixMicro(), user.AuthVersion, state.GlobalEpoch, created.UnixMicro())
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		return SessionCredentials{}, ErrInternal
	}
	principal := SessionPrincipal{SessionID: id, UserID: user.ID, Username: user.Username, Role: user.Role, AuthVersion: user.AuthVersion, GlobalEpoch: state.GlobalEpoch, LastSeenAt: now, IdleExpiresAt: idle, AbsoluteExpiresAt: absolute, CreatedAt: created}
	return SessionCredentials{Cookie: sessionCookie(raw, now, absolute), CSRFToken: base64.RawURLEncoding.EncodeToString(csrf), Session: principal}, nil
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

func (m *Manager) AuthenticateSession(ctx context.Context, raw string, metadata AuditMetadata) (SessionPrincipal, error) {
	if err := validateContext(ctx); err != nil {
		return SessionPrincipal{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return SessionPrincipal{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	if err := m.verifyAuditPresence(ctx, m.db); err != nil {
		return SessionPrincipal{}, err
	}
	parsed, parseErr := parseCredential(raw, sessionPrefix)
	if parseErr != nil {
		if err := m.auditDeniedAuth(ctx, AuthMethodSession, "session", m.credentialPseudonym(nil), "credential_rejected", metadata); err != nil {
			return SessionPrincipal{}, err
		}
		return SessionPrincipal{}, ErrUnauthenticated
	}
	principal, storedMAC, revoked, status, reset, currentAuth, currentEpoch, err := m.readSession(ctx, m.db, parsed.lookup)
	if err != nil || subtle.ConstantTimeCompare(keyedHMAC(m.keys.Sessions, "session-secret", parsed.lookup, parsed.secret), storedMAC) != 1 {
		if auditErr := m.auditDeniedAuth(ctx, AuthMethodSession, "session", m.credentialPseudonym(parsed.lookup), "credential_rejected", metadata); auditErr != nil {
			return SessionPrincipal{}, auditErr
		}
		return SessionPrincipal{}, ErrUnauthenticated
	}
	now := m.now()
	invalid := revoked.Valid || status != UserStatusActive || !validRole(principal.Role) || reset != 0 || principal.AuthVersion != currentAuth || principal.GlobalEpoch != currentEpoch || clockRewound(now, principal.CreatedAt, principal.LastSeenAt)
	principal.IdleExpiresAt, principal.AbsoluteExpiresAt = m.effectiveSessionDeadlines(principal.CreatedAt, principal.LastSeenAt, principal.IdleExpiresAt, principal.AbsoluteExpiresAt)
	expired := expiredWithSkew(now, principal.IdleExpiresAt) || expiredWithSkew(now, principal.AbsoluteExpiresAt)
	if invalid || expired {
		if err := m.terminalSessionDenial(ctx, principal.SessionID, parsed.lookup, expired, metadata); err != nil {
			return SessionPrincipal{}, err
		}
		return SessionPrincipal{}, ErrUnauthenticated
	}
	if now.Before(principal.IdleExpiresAt) && !now.Before(principal.LastSeenAt.Add(m.sessionLastUseWriteInterval())) {
		idle := now.Add(m.sessionIdle)
		if idle.After(principal.AbsoluteExpiresAt) {
			idle = principal.AbsoluteExpiresAt
		}
		result, updateErr := m.db.ExecContext(ctx, `UPDATE m1_sessions SET last_seen_at = ?, idle_expires_at = ? WHERE id = ? AND revoked_at IS NULL AND last_seen_at = ? AND auth_version = ? AND global_epoch = ? AND EXISTS (SELECT 1 FROM m1_users u WHERE u.id = m1_sessions.user_id AND u.status = 'active' AND u.role IN ('admin', 'user') AND u.reset_required = '0' AND u.auth_version = ?) AND EXISTS (SELECT 1 FROM m1_install_state i WHERE i.id = 1 AND i.global_epoch = ?)`, now.UnixMicro(), idle.UnixMicro(), principal.SessionID, principal.LastSeenAt.UnixMicro(), currentAuth, currentEpoch, currentAuth, currentEpoch)
		if updateErr != nil {
			return SessionPrincipal{}, ErrInternal
		}
		changed, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			return SessionPrincipal{}, ErrInternal
		}
		if changed == 1 {
			principal.LastSeenAt, principal.IdleExpiresAt = now, idle
		} else {
			principal, storedMAC, revoked, status, reset, currentAuth, currentEpoch, err = m.readSession(ctx, m.db, parsed.lookup)
			principal.IdleExpiresAt, principal.AbsoluteExpiresAt = m.effectiveSessionDeadlines(principal.CreatedAt, principal.LastSeenAt, principal.IdleExpiresAt, principal.AbsoluteExpiresAt)
			if err != nil || revoked.Valid || status != UserStatusActive || !validRole(principal.Role) || reset != 0 || principal.AuthVersion != currentAuth || principal.GlobalEpoch != currentEpoch || subtle.ConstantTimeCompare(keyedHMAC(m.keys.Sessions, "session-secret", parsed.lookup, parsed.secret), storedMAC) != 1 || clockRewound(now, principal.CreatedAt, principal.LastSeenAt) || expiredWithSkew(now, principal.IdleExpiresAt) || expiredWithSkew(now, principal.AbsoluteExpiresAt) {
				return SessionPrincipal{}, ErrUnauthenticated
			}
		}
	}
	principal.Actor = m.newActor(actorSession, principal.SessionID, principal.UserID, parsed.lookup, storedMAC, metadata)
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

func (m *Manager) VerifyCSRF(ctx context.Context, actor Actor, csrfToken string) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if !m.actorProofValid(actor) || actor.kind != actorSession {
		return ErrCSRF
	}
	csrf, err := base64.RawURLEncoding.Strict().DecodeString(csrfToken)
	if err != nil || len(csrf) != secretLength || base64.RawURLEncoding.EncodeToString(csrf) != csrfToken {
		return ErrCSRF
	}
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
	if err := tx.QueryRowContext(ctx, `SELECT csrf_hmac, revoked_at FROM m1_sessions WHERE id = ? AND lookup_id = ?`, actor.credentialID, actor.lookup).Scan(&stored, &revoked); err != nil || revoked.Valid || subtle.ConstantTimeCompare(keyedHMAC(m.keys.CSRF, "session-csrf", actor.lookup, csrf), stored) != 1 {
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
	credentials, err := m.insertAuthenticatedSessionTx(ctx, tx, now, fromMicros(created), fromMicros(absolute), user, raw, lookup, secret, csrf)
	if err != nil {
		return SessionCredentials{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &user.ID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{TargetType: "session", TargetID: fmt.Sprint(credentials.Session.SessionID), Action: "session.rotate", Result: "success", Reason: "session_credential_rotated", Before: map[string]interface{}{"session_id": actor.credentialID}, After: map[string]interface{}{"session_id": credentials.Session.SessionID}}}); err != nil {
		return SessionCredentials{}, err
	}
	if err := commit(tx); err != nil {
		return SessionCredentials{}, err
	}
	credentials.Session.Actor = m.newActor(actorSession, credentials.Session.SessionID, user.ID, lookup, keyedHMAC(m.keys.Sessions, "session-secret", lookup, secret), metadata)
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

func (m *Manager) usernamePseudonym(username string) string {
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "audit-login-username", []byte(username)))
}

func (m *Manager) credentialPseudonym(lookup []byte) string {
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "audit-credential-lookup", lookup))
}

func (m *Manager) appendDeniedAuthTx(ctx context.Context, tx *sql.Tx, now time.Time, method AuthMethod, targetType, pseudonym, reason string, metadata AuditMetadata) error {
	return m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: method, Metadata: metadata, Event: auditEvent{TargetType: targetType, TargetID: pseudonym, Action: "auth.denied", Result: "denied", Reason: reason}})
}

func (m *Manager) auditDeniedAuth(ctx context.Context, method AuthMethod, targetType, pseudonym, reason string, metadata AuditMetadata) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrAudit
	}
	defer rollback(tx)
	if err := m.appendDeniedAuthTx(ctx, tx, m.now(), method, targetType, pseudonym, reason, metadata); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return ErrAudit
	}
	return nil
}

func (m *Manager) terminalSessionDenial(ctx context.Context, sessionID int64, lookup []byte, expire bool, metadata AuditMetadata) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrAudit
	}
	defer rollback(tx)
	if expire {
		if _, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, m.now().UnixMicro(), sessionID); err != nil {
			return ErrInternal
		}
	}
	if err := m.appendDeniedAuthTx(ctx, tx, m.now(), AuthMethodSession, "session", m.credentialPseudonym(lookup), "credential_rejected", metadata); err != nil {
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
