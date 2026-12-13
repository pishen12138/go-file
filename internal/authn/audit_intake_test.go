package authn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

func TestAnchoredAuditDeletionRollbackOrderingAndActorImmutability(t *testing.T) {
	t.Run("actor identity survives user deletion but authority fails closed", func(t *testing.T) {
		environment := newTestEnvironment(t, 3)
		bootstrapAdmin(t, environment)
		user, userPassword := addUser(t, environment, "delete-me", "user")
		session := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
		if err := environment.manager.appendActorAudit(context.Background(), session.Session.Actor, requestAudit(SourceWeb), auditEvent{TargetType: "upload", TargetID: session.Session.Actor.OwnerID(), Action: "upload.rejected", Result: "denied", Reason: "invalid_request", After: map[string]interface{}{"owner_id": user.ID}}); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`DELETE FROM m1_users WHERE id = ?`, user.ID); err != nil {
			t.Fatalf("user deletion blocked by audit actor FK: %v", err)
		}
		var retained int64
		if err := environment.db.QueryRow(`SELECT actor_user_id FROM m1_audit_events WHERE action = 'upload.rejected'`).Scan(&retained); err != nil || retained != user.ID {
			t.Fatalf("retained actor = %d, %v", retained, err)
		}
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain() error = %v, want ErrAuditIntegrity", err)
		}
	})

	tests := []struct {
		name   string
		tamper func(*testing.T, testEnvironment)
	}{
		{name: "full erasure", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events`)
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_head`)
		}},
		{name: "head deletion", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_head`)
		}},
		{name: "all event deletion", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events`)
		}},
		{name: "suffix truncation", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
		{name: "head rollback without anchor", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_head SET last_event_id = 1, last_event_hash = (SELECT event_hash FROM m1_audit_events WHERE event_id = 1) WHERE id = 1`)
		}},
		{name: "event ordering", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_events SET event_id = 99 WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 3)
			bootstrapAdmin(t, environment)
			beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
			test.tamper(t, environment)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain() error = %v", err)
			}
			if _, err := environment.manager.EnsureInstallState(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("EnsureInstallState() error = %v", err)
			}
			if _, err := environment.manager.GlobalEpoch(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("GlobalEpoch() error = %v", err)
			}
		})
	}
}

func TestMiddleAuditTamperingIsDetectedByFullVerification(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.CreateToken(context.Background(), session.Session.Actor, CreateTokenRequest{Name: "bounded-append", Scopes: []Scope{ScopeUpload}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("CreateToken() error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain() error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.EnsureInstallState(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("EnsureInstallState() error = %v, want ErrAuditIntegrity", err)
	}
}

func TestInstalledAuthorityKeySetContinuity(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	bootstrapAdmin(t, environment)
	for _, test := range []struct {
		name   string
		mutate func(*KeySet, *[]byte)
	}{
		{name: "session key", mutate: func(keys *KeySet, _ *[]byte) { keys.Sessions.Material = bytes.Repeat([]byte{0x71}, 32) }},
		{name: "token key", mutate: func(keys *KeySet, _ *[]byte) { keys.Tokens.Material = bytes.Repeat([]byte{0x72}, 32) }},
		{name: "audit key", mutate: func(keys *KeySet, _ *[]byte) { keys.Audit.Material = bytes.Repeat([]byte{0x73}, 32) }},
		{name: "CSRF key", mutate: func(keys *KeySet, _ *[]byte) { keys.CSRF.Material = bytes.Repeat([]byte{0x74}, 32) }},
		{name: "share key", mutate: func(_ *KeySet, shareKey *[]byte) { *shareKey = bytes.Repeat([]byte{0x75}, 32) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			keys := cloneKeys(environment.keys)
			shareKey := append([]byte(nil), environment.shareKey...)
			test.mutate(&keys, &shareKey)
			manager, err := New(Options{
				DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: randReader{}, PasswordHasher: environment.manager.password,
				Keys: keys, ShareHMACKey: shareKey,
			})
			if manager != nil || !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("New(wrong authority key) = %v, %v; want nil, ErrAuditIntegrity", manager, err)
			}
			maintenance, err := NewMaintenance(MaintenanceOptions{DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Keys: keys, ShareHMACKey: shareKey})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := maintenance.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(wrong authority key) error = %v, want ErrAuditIntegrity", err)
			}
			if err := maintenance.VerifyRestoreComplete(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyRestoreComplete(wrong authority key) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestInstalledDatabaseRequiresAuthenticatedKeySetBinding(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	owner := bootstrapAdmin(t, environment)
	rewriteBootstrapWithoutKeySetBinding(t, environment, owner)

	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(missing key-set binding) error = %v, want ErrAuditIntegrity", err)
	}
	manager, err := New(Options{
		DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: randReader{}, PasswordHasher: environment.manager.password,
		Keys: environment.keys, ShareHMACKey: environment.shareKey,
	})
	if manager != nil || !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("New(missing key-set binding) = %v, %v; want nil, ErrAuditIntegrity", manager, err)
	}
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("maintenance VerifyAuditChain(missing key-set binding) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestUserAuthorityProjectionRejectsEveryFieldTamper(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*testing.T, testEnvironment, User)
	}{
		{name: "id", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET id = id + 100 WHERE id = ?`, user.ID)
			mustExec(t, err)
		}},
		{name: "username", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET username = 'authority-tamper' WHERE id = ?`, user.ID)
			mustExec(t, err)
		}},
		{name: "password hash", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET password_hash = ? WHERE id = ?`, []byte("tampered-verifier"), user.ID)
			mustExec(t, err)
		}},
		{name: "role", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET role = 'user' WHERE id = ?`, user.ID)
			mustExec(t, err)
		}},
		{name: "status", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET status = 'disabled' WHERE id = ?`, user.ID)
			mustExec(t, err)
		}},
		{name: "reset required", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET reset_required = 1 WHERE id = ?`, user.ID)
			mustExec(t, err)
		}},
		{name: "auth version", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET auth_version = auth_version + 1 WHERE id = ?`, user.ID)
			mustExec(t, err)
		}},
		{name: "created time", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET created_at = created_at - 1 WHERE id = ?`, user.ID)
			mustExec(t, err)
		}},
		{name: "updated time", mutate: func(t *testing.T, environment testEnvironment, user User) {
			_, err := environment.db.Exec(`UPDATE m1_users SET updated_at = updated_at + 1 WHERE id = ?`, user.ID)
			mustExec(t, err)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 3)
			user := bootstrapAdmin(t, environment)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain(baseline) error = %v", err)
			}
			test.mutate(t, environment, user)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(tampered user) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestCredentialProjectionRejectsTamperingAndRevivalBeforeRestore(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*testing.T, testEnvironment, SessionCredentials, TokenCredentials)
	}{
		{name: "session mutable state", mutate: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET last_seen_at = last_seen_at + 1, idle_expires_at = idle_expires_at + 1 WHERE id = ?`, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "token immutable state", mutate: func(t *testing.T, environment testEnvironment, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET name = 'tampered-name' WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "logged out session revival", mutate: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials) {
			if err := environment.manager.Logout(context.Background(), session.Session.Actor, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
			_, err := environment.db.Exec(`UPDATE m1_sessions SET revoked_at = NULL WHERE id = ?`, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "revoked token revival", mutate: func(t *testing.T, environment testEnvironment, session SessionCredentials, token TokenCredentials) {
			if err := environment.manager.RevokeToken(context.Background(), session.Session.Actor, token.Metadata.ID, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET revoked_at = NULL WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			token := createToken(t, environment, session.Session.Actor, "pre-restore", []Scope{ScopeUpload}, nil)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain(baseline) error = %v", err)
			}
			test.mutate(t, environment, session, token)
			var restoreEvents int64
			if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_finalize'`).Scan(&restoreEvents); err != nil || restoreEvents != 0 {
				t.Fatalf("restore finalization count = %d, %v; want 0", restoreEvents, err)
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(tampered pre-restore credential) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestOnlineAuthorityTamperingFailsClosedImmediately(t *testing.T) {
	t.Run("password hash before login", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		preauth, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`UPDATE m1_users SET password_hash = ? WHERE id = ?`, []byte("tampered-verifier"), owner.ID); err != nil {
			t.Fatal(err)
		}
		_, err = environment.manager.Login(context.Background(), LoginRequest{Username: owner.Username, Password: testPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: requestAudit(SourceWeb)})
		if !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("Login(tampered password authority) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("role before administrator action", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		if _, err := environment.db.Exec(`UPDATE m1_users SET role = 'user' WHERE id = ?`, owner.ID); err != nil {
			t.Fatal(err)
		}
		_, err := environment.manager.CreateUser(context.Background(), session.Session.Actor, CreateUserRequest{Username: "blocked-admin-action", Password: []byte("blocked secure password"), Audit: requestAudit(SourceWeb)})
		if !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("CreateUser(tampered role) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("session owner before authentication", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		other, _ := addUser(t, environment, "session-owner-tamper", RoleUser)
		if _, err := environment.db.Exec(`UPDATE m1_sessions SET user_id = ? WHERE id = ?`, other.ID, session.Session.SessionID); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("AuthenticateSession(tampered owner) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("token owner before authentication", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		other, _ := addUser(t, environment, "token-owner-tamper", RoleUser)
		token := createToken(t, environment, session.Session.Actor, "owner-tamper", []Scope{ScopeUpload}, nil)
		if _, err := environment.db.Exec(`UPDATE m1_api_tokens SET user_id = ? WHERE id = ?`, other.ID, token.Metadata.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("AuthenticateToken(tampered owner) error = %v, want ErrAuditIntegrity", err)
		}
	})
}

func TestAuthorityProjectionBindingsRequireEveryAuthenticationKey(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	preauth, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	preauthProjection, err := readPreAuthProjection(context.Background(), environment.db, preauth.Session.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	session, err := environment.manager.Login(context.Background(), LoginRequest{Username: owner.Username, Password: testPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	token := createToken(t, environment, session.Session.Actor, "key-isolation", []Scope{ScopeUpload}, nil)
	userProjection, err := readUserAuthorityProjection(context.Background(), environment.db, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	sessionProjection, _, err := readSessionCredentialProjection(context.Background(), environment.db, session.Session.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	tokenProjection, _, err := readTokenCredentialProjection(context.Background(), environment.db, token.Metadata.ID)
	if err != nil {
		t.Fatal(err)
	}
	baseline := []string{
		environment.manager.userPasswordBinding(owner.ID, userProjection.PasswordHash),
		environment.manager.userAuthorityBinding(userProjection),
		environment.manager.preAuthBinding(preauthProjection),
		environment.manager.sessionCredentialBinding(sessionProjection),
		environment.manager.tokenCredentialBinding(tokenProjection),
	}
	for _, keyName := range []string{"sessions", "tokens", "audit", "csrf"} {
		t.Run(keyName, func(t *testing.T) {
			probe := &Manager{keys: cloneKeys(environment.manager.keys), shareHMACKey: append([]byte(nil), environment.manager.shareHMACKey...)}
			var material []byte
			switch keyName {
			case "sessions":
				material = probe.keys.Sessions.Material
			case "tokens":
				material = probe.keys.Tokens.Material
			case "audit":
				material = probe.keys.Audit.Material
			case "csrf":
				material = probe.keys.CSRF.Material
			}
			material[0] ^= 0xff
			changed := []string{
				probe.userPasswordBinding(owner.ID, userProjection.PasswordHash),
				probe.userAuthorityBinding(userProjection),
				probe.preAuthBinding(preauthProjection),
				probe.sessionCredentialBinding(sessionProjection),
				probe.tokenCredentialBinding(tokenProjection),
			}
			for index := range baseline {
				if changed[index] == baseline[index] {
					t.Fatalf("projection binding %d did not depend on %s key", index, keyName)
				}
			}
		})
	}
}

func TestSessionUseCannotCrossTerminalAuthorityBoundaries(t *testing.T) {
	for _, test := range []struct {
		name       string
		useTime    func(sessionCredentialProjection) time.Time
		invalidate bool
	}{
		{name: "global invalidation", useTime: func(before sessionCredentialProjection) time.Time {
			return fromMicros(before.LastSeenAt).Add(LastUseWriteInterval)
		}, invalidate: true},
		{name: "idle deadline", useTime: func(before sessionCredentialProjection) time.Time {
			return fromMicros(before.IdleExpiresAt).Add(time.Microsecond)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			before, _, err := readSessionCredentialProjection(context.Background(), environment.db, session.Session.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			if test.invalidate {
				if _, err := environment.manager.InvalidateAllSessions(context.Background(), session.Session.Actor, requestAudit(SourceWeb)); err != nil {
					t.Fatal(err)
				}
			}
			used := test.useTime(before)
			window := environment.manager.sessionIdle
			if durableWindow := fromMicros(before.IdleExpiresAt).Sub(fromMicros(before.LastSeenAt)); durableWindow < window {
				window = durableWindow
			}
			idle := used.Add(window)
			if idle.After(fromMicros(before.AbsoluteExpiresAt)) {
				idle = fromMicros(before.AbsoluteExpiresAt)
			}
			after := before
			after.LastSeenAt, after.IdleExpiresAt = used.UnixMicro(), idle.UnixMicro()
			if _, err := environment.db.Exec(`UPDATE m1_sessions SET last_seen_at = ?, idle_expires_at = ? WHERE id = ?`, after.LastSeenAt, after.IdleExpiresAt, session.Session.SessionID); err != nil {
				t.Fatal(err)
			}
			environment.clock.Set(used)
			appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
				TargetType: "session", TargetID: strconv.FormatInt(session.Session.SessionID, 10), Action: "session.use", Result: "success", Reason: "session_use_recorded",
				Before: environment.manager.sessionMutableAuditState(before), After: environment.manager.sessionMutableAuditState(after),
			}})
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(forged use) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestTokenUseProjectionIsSparseExactAndMonotonic(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "monotonic-use", []Scope{ScopeUpload}, nil)

	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
		t.Fatal(err)
	}
	var uses int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'token.use'`).Scan(&uses); err != nil || uses != 0 {
		t.Fatalf("token.use count at creation = %d, %v; want 0", uses, err)
	}

	firstUse := token.Metadata.CreatedAt.Add(LastUseWriteInterval)
	environment.clock.Set(firstUse)
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(firstUse.Add(LastUseWriteInterval - time.Microsecond))
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'token.use'`).Scan(&uses); err != nil || uses != 1 {
		t.Fatalf("sparse token.use count = %d, %v; want 1", uses, err)
	}

	secondUse := firstUse.Add(LastUseWriteInterval)
	environment.clock.Set(secondUse)
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
		t.Fatal(err)
	}
	var lastUsed int64
	if err := environment.db.QueryRow(`SELECT last_used_at FROM m1_api_tokens WHERE id = ?`, token.Metadata.ID).Scan(&lastUsed); err != nil || lastUsed != secondUse.UnixMicro() {
		t.Fatalf("last_used_at = %d, %v; want %d", lastUsed, err, secondUse.UnixMicro())
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'token.use'`).Scan(&uses); err != nil || uses != 2 {
		t.Fatalf("token.use count = %d, %v; want 2", uses, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(token.use) error = %v", err)
	}
}

func TestTokenUseProjectionRejectsEveryUnauditedMutation(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*testing.T, testEnvironment, TokenCredentials, int64)
	}{
		{name: "clearing", mutate: func(t *testing.T, environment testEnvironment, token TokenCredentials, _ int64) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET last_used_at = NULL WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "rewind", mutate: func(t *testing.T, environment testEnvironment, token TokenCredentials, used int64) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET last_used_at = ? WHERE id = ?`, used-1, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "forward", mutate: func(t *testing.T, environment testEnvironment, token TokenCredentials, used int64) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET last_used_at = ? WHERE id = ?`, used+1, token.Metadata.ID)
			mustExec(t, err)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			token := createToken(t, environment, session.Session.Actor, "last-use-tamper", []Scope{ScopeUpload}, nil)
			environment.clock.Set(token.Metadata.CreatedAt.Add(LastUseWriteInterval))
			if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
				t.Fatal(err)
			}
			used := environment.clock.Now().UnixMicro()
			test.mutate(t, environment, token, used)
			if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("AuthenticateToken(tampered last use) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestCredentialProjectionRejectsHMACValidImpossibleHistories(t *testing.T) {
	t.Run("token creation timestamp mismatch", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		token := createToken(t, environment, session.Session.Actor, "timestamp-mismatch", []Scope{ScopeUpload}, nil)
		after, err := environment.manager.tokenCredentialAuditAfter(context.Background(), environment.db, token.Metadata.ID)
		if err != nil {
			t.Fatal(err)
		}
		record := auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "api_token", TargetID: strconv.FormatInt(token.Metadata.ID, 10), Action: "token.create", Result: "success", Reason: "api_token_created", After: after,
		}}
		rewriteAuditTail(t, environment, token.Metadata.CreatedAt.Add(time.Microsecond), record)
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(timestamp mismatch) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("token revoke claims another user", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		ownerSession := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		other, _ := addUser(t, environment, "false-token-owner", RoleUser)
		token := createToken(t, environment, ownerSession.Session.Actor, "revoke-owner", []Scope{ScopeUpload}, nil)
		if err := environment.manager.RevokeToken(context.Background(), ownerSession.Session.Actor, token.Metadata.ID, requestAudit(SourceWeb)); err != nil {
			t.Fatal(err)
		}
		record := auditRecord{ActorUserID: &other.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "api_token", TargetID: strconv.FormatInt(token.Metadata.ID, 10), Action: "token.revoke", Result: "success", Reason: "api_token_revoked",
			Before: map[string]interface{}{"revoked": false, "user_id": other.ID}, After: map[string]interface{}{"revoked": true, "user_id": other.ID},
		}}
		rewriteAuditTail(t, environment, environment.clock.Now(), record)
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(false token owner) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("rotation crosses users", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		ownerSession := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		other, passwordValue := addUser(t, environment, "rotation-other", RoleUser)
		otherSession := beginAndLogin(t, environment, other.Username, passwordValue, SourceWeb)
		var lookup []byte
		if _, err := environment.db.Exec(`INSERT INTO m1_sessions (lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) SELECT ?, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, NULL, auth_version, global_epoch, created_at FROM m1_sessions WHERE id = ?`, bytes.Repeat([]byte{0x9a}, lookupLength), otherSession.Session.SessionID); err != nil {
			t.Fatal(err)
		}
		if err := environment.db.QueryRow(`SELECT lookup_id FROM m1_sessions WHERE lookup_id = ?`, bytes.Repeat([]byte{0x9a}, lookupLength)).Scan(&lookup); err != nil || len(lookup) != lookupLength {
			t.Fatalf("inserted rotation lookup = %x, %v", lookup, err)
		}
		var newID int64
		if err := environment.db.QueryRow(`SELECT id FROM m1_sessions WHERE lookup_id = ?`, lookup).Scan(&newID); err != nil {
			t.Fatal(err)
		}
		after, err := environment.manager.sessionCredentialAuditAfter(context.Background(), environment.db, newID, map[string]interface{}{"session_id": newID})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`UPDATE m1_sessions SET revoked_at = ? WHERE id = ?`, environment.clock.Now().UnixMicro(), ownerSession.Session.SessionID); err != nil {
			t.Fatal(err)
		}
		appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &other.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "session", TargetID: strconv.FormatInt(newID, 10), Action: "session.rotate", Result: "success", Reason: "session_credential_rotated",
			Before: map[string]interface{}{"session_id": ownerSession.Session.SessionID}, After: after,
		}})
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(cross-user rotation) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("duplicate terminal revoke", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		token := createToken(t, environment, session.Session.Actor, "duplicate-revoke", []Scope{ScopeUpload}, nil)
		if err := environment.manager.RevokeToken(context.Background(), session.Session.Actor, token.Metadata.ID, requestAudit(SourceWeb)); err != nil {
			t.Fatal(err)
		}
		appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "api_token", TargetID: strconv.FormatInt(token.Metadata.ID, 10), Action: "token.revoke", Result: "success", Reason: "api_token_revoked",
			Before: map[string]interface{}{"revoked": false, "user_id": owner.ID}, After: map[string]interface{}{"revoked": true, "user_id": owner.ID},
		}})
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(duplicate revoke) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("session use precedes session creation", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		oldSession := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		var created, absolute, authVersion, epoch int64
		if err := environment.db.QueryRow(`SELECT created_at, absolute_expires_at, auth_version, global_epoch FROM m1_sessions WHERE id = ?`, oldSession.Session.SessionID).
			Scan(&created, &absolute, &authVersion, &epoch); err != nil {
			t.Fatal(err)
		}
		rotation := environment.clock.Now().Add(time.Second)
		used := rotation.Add(environment.manager.sessionLastUseWriteInterval())
		initialIdle := rotation.Add(environment.manager.sessionIdle)
		finalIdle := used.Add(environment.manager.sessionIdle)
		if initialIdle.After(fromMicros(absolute)) {
			initialIdle = fromMicros(absolute)
		}
		if finalIdle.After(fromMicros(absolute)) {
			finalIdle = fromMicros(absolute)
		}
		lookup := bytes.Repeat([]byte{0x91}, lookupLength)
		secretMAC := bytes.Repeat([]byte{0x92}, sha256.Size)
		csrfMAC := bytes.Repeat([]byte{0x93}, sha256.Size)
		result, err := environment.db.Exec(`INSERT INTO m1_sessions (lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?)`,
			lookup, secretMAC, csrfMAC, owner.ID, finalIdle.UnixMicro(), absolute, used.UnixMicro(), authVersion, epoch, created)
		if err != nil {
			t.Fatal(err)
		}
		newID, err := result.LastInsertId()
		if err != nil || newID <= 0 {
			t.Fatalf("LastInsertId() = %d, %v", newID, err)
		}
		if _, err := environment.db.Exec(`UPDATE m1_sessions SET revoked_at = ? WHERE id = ?`, rotation.UnixMicro(), oldSession.Session.SessionID); err != nil {
			t.Fatal(err)
		}
		initial := sessionCredentialProjection{
			ID: newID, Lookup: lookup, SecretHMAC: secretMAC, CSRFHMAC: csrfMAC, UserID: owner.ID,
			AuthVersion: authVersion, GlobalEpoch: epoch, IdleExpiresAt: initialIdle.UnixMicro(), AbsoluteExpiresAt: absolute,
			LastSeenAt: rotation.UnixMicro(), CreatedAt: created,
		}
		final := initial
		final.IdleExpiresAt, final.LastSeenAt = finalIdle.UnixMicro(), used.UnixMicro()
		environment.clock.Set(used)
		appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "session", TargetID: strconv.FormatInt(newID, 10), Action: "session.use", Result: "success", Reason: "session_use_recorded",
			Before: environment.manager.sessionMutableAuditState(initial), After: environment.manager.sessionMutableAuditState(final),
		}})
		environment.clock.Set(rotation)
		appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "session", TargetID: strconv.FormatInt(newID, 10), Action: "session.rotate", Result: "success", Reason: "session_credential_rotated",
			Before: map[string]interface{}{"session_id": oldSession.Session.SessionID},
			After: map[string]interface{}{
				"absolute_expires_at": initial.AbsoluteExpiresAt, "auth_version": initial.AuthVersion, "binding": environment.manager.sessionCredentialBinding(initial),
				"created_at": initial.CreatedAt, "global_epoch": initial.GlobalEpoch, "idle_expires_at": initial.IdleExpiresAt,
				"last_seen_at": initial.LastSeenAt, "session_id": initial.ID, "user_id": initial.UserID,
			},
		}})
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(session use before creation) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("token use precedes token creation", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		created := environment.clock.Now()
		used := created.Add(LastUseWriteInterval)
		expires := created.Add(time.Hour)
		lookup := bytes.Repeat([]byte{0xa1}, lookupLength)
		secretMAC := bytes.Repeat([]byte{0xa2}, sha256.Size)
		result, err := environment.db.Exec(`INSERT INTO m1_api_tokens (lookup_id, secret_hmac, key_id, user_id, name, scopes, auth_version, expires_at, revoked_at, last_used_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?)`,
			lookup, secretMAC, environment.keys.Tokens.ID, owner.ID, "use-before-create", string(ScopeUpload), owner.AuthVersion, expires.UnixMicro(), used.UnixMicro(), created.UnixMicro())
		if err != nil {
			t.Fatal(err)
		}
		tokenID, err := result.LastInsertId()
		if err != nil || tokenID <= 0 {
			t.Fatalf("LastInsertId() = %d, %v", tokenID, err)
		}
		initial := tokenCredentialProjection{
			ID: tokenID, Lookup: lookup, SecretHMAC: secretMAC, KeyID: environment.keys.Tokens.ID, UserID: owner.ID,
			AuthVersion: owner.AuthVersion, Name: "use-before-create", Scopes: string(ScopeUpload), ExpiresAt: expires.UnixMicro(), CreatedAt: created.UnixMicro(),
		}
		final := initial
		final.LastUsedAt = sql.NullInt64{Int64: used.UnixMicro(), Valid: true}
		environment.clock.Set(used)
		appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodAPIToken, Metadata: requestAudit(SourceAPI), Event: auditEvent{
			TargetType: "api_token", TargetID: strconv.FormatInt(tokenID, 10), Action: "token.use", Result: "success", Reason: "token_use_recorded",
			Before: environment.manager.tokenMutableAuditState(initial), After: environment.manager.tokenMutableAuditState(final),
		}})
		environment.clock.Set(created)
		appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "api_token", TargetID: strconv.FormatInt(tokenID, 10), Action: "token.create", Result: "success", Reason: "api_token_created",
			After: map[string]interface{}{
				"auth_version": initial.AuthVersion, "binding": environment.manager.tokenCredentialBinding(initial), "created_at": initial.CreatedAt,
				"expires_at": initial.ExpiresAt, "scopes": initial.Scopes, "user_id": initial.UserID,
			},
		}})
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(token use before creation) error = %v, want ErrAuditIntegrity", err)
		}
	})
}

func TestOperatorRestoreRejectsUnrelatedAuditActivity(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	appendAuditWithoutRestoreTailPolicy(t, environment, recoveryAuditFixture(strings.Repeat("9", 64)))
	if _, err := maintenance.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(unrelated restore activity) error = %v, want ErrAuditIntegrity", err)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyRestoreComplete(unrelated restore activity) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestModernInstallationRejectsHistoricalLegacyTokenCreationAudit(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "legacy-audit", []Scope{ScopeUpload}, nil)

	var eventID, occurred, authVersion int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT e.event_id, e.occurred_at, e.previous_hash, t.auth_version FROM m1_audit_events e JOIN m1_api_tokens t ON t.id = ? WHERE e.action = 'token.create' AND e.target_id = CAST(t.id AS TEXT)`, token.Metadata.ID).Scan(&eventID, &occurred, &previousHash, &authVersion); err != nil {
		t.Fatal(err)
	}
	actorID := session.Session.UserID
	record := auditRecord{
		ActorUserID: &actorID,
		AuthMethod:  AuthMethodSession,
		Metadata:    requestAudit(SourceWeb),
		Event: auditEvent{
			TargetType: "api_token", TargetID: fmt.Sprint(token.Metadata.ID), Action: "token.create", Result: "success", Reason: "api_token_created",
			After: map[string]interface{}{"scopes": string(ScopeUpload), "user_id": actorID, "auth_version": authVersion},
		},
	}
	_, _, legacyAfter, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil {
		t.Fatalf("canonicalHistoricalAuditEvent() error = %v", err)
	}
	if _, _, _, _, err := canonicalAuditEvent(eventID, fromMicros(occurred), record); !errors.Is(err, ErrInvalidAuditEvent) {
		t.Fatalf("new-event validation accepted legacy schema: %v", err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	anchor := environment.manager.auditAnchor(eventID, eventHash)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET after_json = ?, event_hash = ? WHERE event_id = ?`, legacyAfter, eventHash, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1`, eventHash, anchor); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(legacy token.create) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestPostRestoreLegacyTokenCreationAuditIsRejected(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	finalizeEmptyRestore(t, environment)
	session := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "legacy-post-restore", []Scope{ScopeUpload}, nil)

	var eventID, occurred, authVersion int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT e.event_id, e.occurred_at, e.previous_hash, t.auth_version FROM m1_audit_events e JOIN m1_api_tokens t ON t.id = ? WHERE e.action = 'token.create' AND e.target_id = CAST(t.id AS TEXT)`, token.Metadata.ID).Scan(&eventID, &occurred, &previousHash, &authVersion); err != nil {
		t.Fatal(err)
	}
	record := auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
		TargetType: "api_token", TargetID: strconv.FormatInt(token.Metadata.ID, 10), Action: "token.create", Result: "success", Reason: "api_token_created",
		After: map[string]interface{}{"auth_version": authVersion, "scopes": string(ScopeUpload), "user_id": owner.ID},
	}}
	_, _, afterJSON, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil {
		t.Fatal(err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET after_json = ?, event_hash = ? WHERE event_id = ?`, afterJSON, eventHash, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1 AND last_event_id = ?`, eventHash, environment.manager.auditAnchor(eventID, eventHash), eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(post-restore legacy token.create) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestAuditZeroHeadRejectsRemainingEvents(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	request := BootstrapNetworkRequest{BootstrapRequest: BootstrapRequest{Username: "admin", Password: testPassword, Audit: requestAudit(SourceWeb)}, Secret: environment.secret}
	if _, err := environment.manager.BootstrapNetwork(context.Background(), request); err != nil {
		t.Fatalf("BootstrapNetwork() error = %v", err)
	}
	zero := make([]byte, 32)
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_id = 0, last_event_hash = ?, anchor_hmac = ? WHERE id = 1`, zero, environment.manager.auditAnchor(0, zero)); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(zero head with event) error = %v", err)
	}
}

func TestAuditAppendRejectsTamperedHeadOrTail(t *testing.T) {
	tests := []struct {
		name   string
		tamper func(*testing.T, testEnvironment)
	}{
		{name: "current tail content", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
		{name: "current tail hash", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_events SET event_hash = zeroblob(32) WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
		{name: "head", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = zeroblob(32) WHERE id = 1`)
		}},
		{name: "deleted suffix", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
		{name: "all events deleted", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events`)
		}},
		{name: "full erasure", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events`)
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_head`)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 2)
			bootstrapAdmin(t, environment)
			seedAuditHistory(t, environment, 3)
			test.tamper(t, environment)
			tx, err := environment.db.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer rollback(tx)
			err = environment.manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), recoveryAuditFixture("cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"))
			if !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("appendAuditTx() error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestAuthenticationRejectsTamperedCurrentAuditEvent(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "tail-check", []Scope{ScopeUpload}, nil)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("AuthenticateSession() error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("AuthenticateToken() error = %v, want ErrAuditIntegrity", err)
	}
}

func TestMalformedStoredTokenScopesFailAuthorityVerification(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "bad-scopes", []Scope{ScopeUpload}, nil)
	if _, err := environment.db.Exec(`UPDATE m1_api_tokens SET scopes = 'unknown' WHERE id = ?`, token.Metadata.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("AuthenticateToken() error = %v, want ErrAuditIntegrity", err)
	}
	var denied int
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'auth.denied' AND reason = 'scope_rejected'`).Scan(&denied); err != nil || denied != 0 {
		t.Fatalf("scope denial audit count = %d, %v; want 0", denied, err)
	}
}

func TestIntakeServiceSQLStoreCommitAuditFailureAndReconciliation(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	uploadToken := createToken(t, environment, session.Session.Actor, "upload", []Scope{ScopeUpload}, nil)
	principal := authenticateToken(t, environment, uploadToken.Token, ScopeUpload)
	bound, err := environment.manager.BindActor(context.Background(), principal.Actor, requestAudit(SourceAPI))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	payload := []byte("plain upload content\n")
	size := int64(len(payload))
	result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "note.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	var status string
	var artifactExpected int64
	var received int64
	var released int64
	if err := environment.db.QueryRow(`SELECT i.status, i.received_size, i.artifact_expected, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, result.StorageKey).Scan(&status, &received, &artifactExpected, &released); err != nil {
		t.Fatal(err)
	}
	if status != "staged" || received != size || artifactExpected != 1 || released == 0 {
		t.Fatalf("intake state status=%q received=%d artifact_expected=%d released=%d", status, received, artifactExpected, released)
	}
	if result.ResourceID <= 0 {
		t.Fatalf("ResourceID = %d; want positive intake-backed resource ID", result.ResourceID)
	}
	var resourceOwner, resourceCreated, resourceUpdated int64
	var resourceStatus string
	if err := environment.db.QueryRow(`SELECT owner_id, status, created_at, updated_at FROM m2_resources WHERE id = ?`, result.ResourceID).Scan(&resourceOwner, &resourceStatus, &resourceCreated, &resourceUpdated); err != nil || resourceOwner != principal.UserID || resourceStatus != ResourceStatusActive || resourceCreated <= 0 || resourceUpdated != resourceCreated {
		t.Fatalf("resource row = owner %d status %q times %d/%d, %v", resourceOwner, resourceStatus, resourceCreated, resourceUpdated, err)
	}
	var commitAudits, resourceAudits, uploadEventID, resourceEventID int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'upload.committed' AND target_id = ?`, result.StorageKey).Scan(&commitAudits); err != nil || commitAudits != 1 {
		t.Fatalf("commit audit count = %d, %v", commitAudits, err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'resource.create' AND target_id = ?`, strconv.FormatInt(result.ResourceID, 10)).Scan(&resourceAudits); err != nil || resourceAudits != 1 {
		t.Fatalf("resource audit count = %d, %v", resourceAudits, err)
	}
	if err := environment.db.QueryRow(`SELECT MIN(CASE WHEN action = 'upload.committed' THEN event_id END), MIN(CASE WHEN action = 'resource.create' THEN event_id END) FROM m1_audit_events WHERE target_id IN (?, ?)`, result.StorageKey, strconv.FormatInt(result.ResourceID, 10)).Scan(&uploadEventID, &resourceEventID); err != nil || resourceEventID != uploadEventID+1 {
		t.Fatalf("commit audit order = %d/%d, %v", uploadEventID, resourceEventID, err)
	}
	commitEvent := intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: result.StorageKey, Size: result.Size, SHA256: result.SHA256}
	if resourceID, err := environment.manager.IntakeStore().CommitWithAudit(context.Background(), result, commitEvent); err != nil || resourceID != result.ResourceID {
		t.Fatalf("idempotent CommitWithAudit() error = %v", err)
	}
	if err := environment.manager.IntakeStore().ConfirmCommit(context.Background(), result); err != nil {
		t.Fatalf("ConfirmCommit() error = %v", err)
	}
	wrongDurability := result
	if result.Durability == intake.DurabilityFileAndDirectorySynced {
		wrongDurability.Durability = intake.DurabilityFileSyncedDirectoryUnsupported
	} else {
		wrongDurability.Durability = intake.DurabilityFileAndDirectorySynced
	}
	if err := environment.manager.IntakeStore().ConfirmCommit(context.Background(), wrongDurability); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ConfirmCommit(wrong durability) error = %v; want ErrAuditIntegrity", err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'upload.committed' AND target_id = ?`, result.StorageKey).Scan(&commitAudits); err != nil || commitAudits != 1 {
		t.Fatalf("reconciled commit audit count = %d, %v", commitAudits, err)
	}
	if _, err := environment.db.Exec(`UPDATE m2_resources SET status = 'deleted', deleted_at = ?, updated_at = ? WHERE id = ?`, resourceUpdated+1, resourceUpdated+1, result.ResourceID); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.IntakeStore().ConfirmCommit(context.Background(), result); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ConfirmCommit(deleted resource) error = %v; want ErrAuditIntegrity", err)
	}
}

func TestV8IntakeCommitAndDeleteDualWrite(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	payload := []byte("v8 dual write")
	size := int64(len(payload))
	result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "v8.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	var rootID, blobCount, resourceCount int64
	var artifactID string
	if err := environment.db.QueryRow(`SELECT id FROM m4_folders WHERE owner_user_id = ? AND parent_folder_id IS NULL`, owner.ID).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT artifact_id FROM m1_upload_intakes WHERE id = ?`, result.ResourceID).Scan(&artifactID); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_blobs WHERE id = ? AND owner_user_id = ? AND source_intake_id = ? AND storage_key = ? AND artifact_id = ? AND artifact_identity = ? AND size_bytes = ? AND sha256 = ? AND declared_mime = 'text/plain' AND detected_mime IS NULL AND state = 'accounted'`, result.ResourceID, owner.ID, result.ResourceID, result.StorageKey, artifactID, result.ArtifactIdentity, size, mustDecodeHex(t, result.SHA256)).Scan(&blobCount); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_resources WHERE id = ? AND legacy_m2_resource_id = ? AND owner_user_id = ? AND folder_id = ? AND blob_id = ? AND name = 'v8.txt' AND title = '' AND description = '' AND kind = 'file' AND state = 'active' AND recycled_at IS NULL`, result.ResourceID, result.ResourceID, owner.ID, rootID, result.ResourceID).Scan(&resourceCount); err != nil {
		t.Fatal(err)
	}
	if blobCount != 1 || resourceCount != 1 {
		t.Fatalf("v8 m4 projection counts blob=%d resource=%d", blobCount, resourceCount)
	}
	restarted := secondManager(t, environment)
	if _, err := restarted.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("restarted VerifyAuditChain(upload) error = %v", err)
	}
	restartedPrincipal, err := restarted.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("restarted AuthenticateSession() error = %v", err)
	}
	if _, err := environment.manager.IntakeStore().CommitWithAudit(context.Background(), result, intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: result.StorageKey, Size: result.Size, SHA256: result.SHA256}); err != nil {
		t.Fatalf("idempotent CommitWithAudit() error = %v", err)
	}
	if err := restarted.DeleteResource(context.Background(), restartedPrincipal.Actor, result.ResourceID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource() error = %v", err)
	}
	var m2Status, m4State string
	var m2Deleted, m4Recycled sql.NullInt64
	if err := environment.db.QueryRow(`SELECT status, deleted_at FROM m2_resources WHERE id = ?`, result.ResourceID).Scan(&m2Status, &m2Deleted); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT state, recycled_at FROM m4_resources WHERE id = ?`, result.ResourceID).Scan(&m4State, &m4Recycled); err != nil {
		t.Fatal(err)
	}
	var blobState string
	if err := environment.db.QueryRow(`SELECT state FROM m4_blobs WHERE id = ?`, result.ResourceID).Scan(&blobState); err != nil {
		t.Fatal(err)
	}
	if m2Status != ResourceStatusDeleted || !m2Deleted.Valid || m4State != "recycled" || !m4Recycled.Valid || m4Recycled.Int64 != m2Deleted.Int64 || blobState != "accounted" {
		t.Fatalf("delete projections m2=%q/%v m4=%q/%v blob=%q", m2Status, m2Deleted, m4State, m4Recycled, blobState)
	}
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = maintenance.Close() })
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("maintenance VerifyAuditChain() error = %v", err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatalf("BeginRestore() error = %v", err)
	}
	restoreStore, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := restoreStore.LookupRestoreArtifact(context.Background(), result.StorageKey)
	if err != nil || !found {
		t.Fatalf("LookupRestoreArtifact() = %+v, %v, found=%v", record, err, found)
	}
	newIdentity := strings.Repeat("e", 48)
	if newIdentity == record.PriorIdentity {
		newIdentity = strings.Repeat("f", 48)
	}
	prepared, needed, err := restoreStore.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: record, NewIdentity: newIdentity, MarkerRestored: true})
	if err != nil || !needed {
		t.Fatalf("PrepareRestoreArtifact() = %+v, %v, needed=%v", prepared, err, needed)
	}
	if err := restoreStore.CommitRestoreArtifact(context.Background(), prepared); err != nil {
		t.Fatalf("CommitRestoreArtifact() error = %v", err)
	}
	var legacyIdentity, contentIdentity, restoredState string
	if err := environment.db.QueryRow(`SELECT artifact_identity FROM m1_upload_intakes WHERE id = ?`, result.ResourceID).Scan(&legacyIdentity); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT b.artifact_identity, r.state FROM m4_blobs b JOIN m4_resources r ON r.blob_id = b.id WHERE r.id = ?`, result.ResourceID).Scan(&contentIdentity, &restoredState); err != nil {
		t.Fatal(err)
	}
	if legacyIdentity != newIdentity || contentIdentity != newIdentity || restoredState != "recycled" {
		t.Fatalf("restored projections legacy=%q content=%q state=%q", legacyIdentity, contentIdentity, restoredState)
	}
	if err := maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatalf("FinalizeRestore() error = %v", err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestV8DualWriteFailuresRollBackAllProjections(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	storageKey := strings.Repeat("a", 64)
	reservation := intake.Reservation{StorageKey: storageKey, ArtifactID: intakeArtifactID(storageKey), OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "rollback.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	identity := strings.Repeat("c", 48)
	if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: storageKey, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_v8_upload_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'resource.create' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	result := intake.Result{StorageKey: storageKey, ArtifactIdentity: identity, OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: reservation.OriginalFilename, MIME: reservation.DeclaredMIME, Size: 3, SHA256: strings.Repeat("b", 64), Durability: intake.DurabilityFileSyncedDirectoryUnsupported}
	if _, err := store.CommitWithAudit(context.Background(), result, intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: storageKey, Size: 3, SHA256: result.SHA256}); !errors.Is(err, intake.ErrCommitAborted) {
		t.Fatalf("CommitWithAudit() error = %v, want ErrCommitAborted", err)
	}
	if _, err := environment.db.Exec(`DROP TRIGGER reject_v8_upload_audit`); err != nil {
		t.Fatal(err)
	}
	var status string
	var released sql.NullInt64
	var legacyResources, blobs, resources int64
	if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, storageKey).Scan(&status, &released); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m2_resources), (SELECT COUNT(*) FROM m4_blobs), (SELECT COUNT(*) FROM m4_resources)`).Scan(&legacyResources, &blobs, &resources); err != nil {
		t.Fatal(err)
	}
	if status != "reserved" || released.Valid || legacyResources != 0 || blobs != 0 || resources != 0 {
		t.Fatalf("upload rollback status=%q released=%v m2=%d blobs=%d resources=%d", status, released, legacyResources, blobs, resources)
	}

	service := newIntakeService(t, environment)
	payload := []byte("delete and restore rollback")
	size := int64(len(payload))
	committed, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "committed.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_v8_delete_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'resource.delete' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, committed.ResourceID, requestAudit(SourceWeb)); !errors.Is(err, ErrAudit) {
		t.Fatalf("DeleteResource() error = %v, want ErrAudit", err)
	}
	if _, err := environment.db.Exec(`DROP TRIGGER reject_v8_delete_audit`); err != nil {
		t.Fatal(err)
	}
	var m2State, m4State string
	if err := environment.db.QueryRow(`SELECT legacy.status, content.state FROM m2_resources legacy JOIN m4_resources content ON content.id = legacy.id WHERE legacy.id = ?`, committed.ResourceID).Scan(&m2State, &m4State); err != nil {
		t.Fatal(err)
	}
	if m2State != ResourceStatusActive || m4State != "active" {
		t.Fatalf("delete rollback m2=%q m4=%q", m2State, m4State)
	}

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = maintenance.Close() })
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	restoreStore, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := restoreStore.LookupRestoreArtifact(context.Background(), committed.StorageKey)
	if err != nil || !found {
		t.Fatalf("LookupRestoreArtifact() = %+v, %v, found=%v", record, err, found)
	}
	newIdentity := strings.Repeat("d", 48)
	if newIdentity == record.PriorIdentity {
		newIdentity = strings.Repeat("e", 48)
	}
	prepared, needed, err := restoreStore.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: record, NewIdentity: newIdentity})
	if err != nil || !needed {
		t.Fatalf("PrepareRestoreArtifact() = %+v, %v, needed=%v", prepared, err, needed)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_v8_restore_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'upload.restore_rebind' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	if err := restoreStore.CommitRestoreArtifact(context.Background(), prepared); !errors.Is(err, ErrAudit) {
		t.Fatalf("CommitRestoreArtifact() error = %v, want ErrAudit", err)
	}
	var legacyIdentity, contentIdentity string
	if err := environment.db.QueryRow(`SELECT intake.artifact_identity, blob.artifact_identity FROM m1_upload_intakes intake JOIN m4_blobs blob ON blob.id = intake.id WHERE intake.id = ?`, committed.ResourceID).Scan(&legacyIdentity, &contentIdentity); err != nil {
		t.Fatal(err)
	}
	if legacyIdentity != record.PriorIdentity || contentIdentity != record.PriorIdentity {
		t.Fatalf("restore rollback legacy=%q content=%q want=%q", legacyIdentity, contentIdentity, record.PriorIdentity)
	}
}

func TestOrdinaryIntakeStoreDoesNotExposeRestoreAuthority(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	if _, ok := environment.manager.IntakeStore().(intake.RestoreStore); ok {
		t.Fatal("ordinary IntakeStore exposes restore authority")
	}
}

func mustDecodeHex(t *testing.T, value string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestIntakeCommitAuditRollbackAndFailedUploadRelease(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	storageKey := strings.Repeat("a", 64)
	reservation := intake.Reservation{StorageKey: storageKey, ArtifactID: intakeArtifactID(storageKey), OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "a.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatalf("ExpectArtifact() error = %v", err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_upload_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'resource.create' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	artifactIdentity := strings.Repeat("c", 48)
	if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: storageKey, ArtifactID: reservation.ArtifactID, Identity: artifactIdentity}); err != nil {
		t.Fatalf("BindArtifact() error = %v", err)
	}
	result := intake.Result{StorageKey: storageKey, ArtifactIdentity: artifactIdentity, OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "a.txt", MIME: "text/plain", Size: 3, SHA256: strings.Repeat("b", 64), Durability: intake.DurabilityFileSyncedDirectoryUnsupported}
	event := intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: storageKey, Size: 3, SHA256: result.SHA256}
	if _, err := store.CommitWithAudit(context.Background(), result, event); !errors.Is(err, intake.ErrCommitAborted) {
		t.Fatalf("CommitWithAudit() error = %v", err)
	}
	var status string
	var released interface{}
	if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, storageKey).Scan(&status, &released); err != nil {
		t.Fatal(err)
	}
	if status != "reserved" || released != nil {
		t.Fatalf("commit rollback state status=%q released=%v", status, released)
	}
	var resources, uploadAudits int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m2_resources`).Scan(&resources); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'upload.committed' AND target_id = ?`, storageKey).Scan(&uploadAudits); err != nil {
		t.Fatal(err)
	}
	if resources != 0 || uploadAudits != 0 {
		t.Fatalf("resource audit rollback left resources=%d upload_audits=%d", resources, uploadAudits)
	}
	if _, err := environment.db.Exec(`DROP TRIGGER reject_upload_audit`); err != nil {
		t.Fatal(err)
	}

	service := newIntakeService(t, environment)
	declared := int64(10)
	_, uploadErr := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "short.txt", DeclaredMIME: "text/plain", ExpectedSize: &declared, Payload: bytes.NewReader([]byte("tiny"))})
	if uploadErr == nil {
		t.Fatal("short upload unexpectedly succeeded")
	}
	var failed, failedReleased int64
	if err := environment.db.QueryRow(`SELECT COUNT(*), COUNT(q.released_at) FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.status = 'failed'`).Scan(&failed, &failedReleased); err != nil {
		t.Fatal(err)
	}
	if failed == 0 || failedReleased != failed {
		t.Fatalf("failed intakes=%d released=%d", failed, failedReleased)
	}
	if err := migrate.VerifyCatalogPrefixSchema(context.Background(), environment.db, migrate.SQLite, 6); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v6 after bound upload failure) error = %v", err)
	}
}

func TestRestoreArtifactStoreAuditsExactIdentityCompareAndSwap(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	payload := []byte("restore SQL compare and swap")
	size := int64(len(payload))
	result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "restore.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	records, err := store.ListRestoreArtifacts(context.Background(), "")
	if err != nil || len(records) != 1 {
		t.Fatalf("ListRestoreArtifacts() = %+v, %v", records, err)
	}
	record := records[0]
	if record.StorageKey != result.StorageKey || record.PriorIdentity != result.ArtifactIdentity || record.Size != result.Size || record.SHA256 != result.SHA256 {
		t.Fatalf("restore record = %+v, upload = %+v", record, result)
	}
	newIdentity := strings.Repeat("a", 48)
	if newIdentity == record.PriorIdentity {
		newIdentity = strings.Repeat("b", 48)
	}
	binding := intake.RestoreArtifactBinding{RestoreArtifactRecord: record, NewIdentity: newIdentity, MarkerRestored: true}
	prepared, needed, err := store.PrepareRestoreArtifact(context.Background(), binding)
	if err != nil || !needed {
		t.Fatalf("PrepareRestoreArtifact() = %+v, %v, needed=%v", prepared, err, needed)
	}
	if err := store.CommitRestoreArtifact(context.Background(), prepared); err != nil {
		t.Fatalf("CommitRestoreArtifact() error = %v", err)
	}
	var identity string
	var auditCount int64
	if err := environment.db.QueryRow(`SELECT artifact_identity FROM m1_upload_intakes WHERE storage_key = ?`, result.StorageKey).Scan(&identity); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.restore_rebind' AND auth_method = 'system' AND source_channel = 'cli' AND reason = 'restored_artifact_rebound'`, result.StorageKey).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if identity != newIdentity || auditCount != 1 {
		t.Fatalf("rebind identity/audits = %q/%d", identity, auditCount)
	}
	current, found, err := store.LookupRestoreArtifact(context.Background(), result.StorageKey)
	if err != nil || !found || current.PriorIdentity != newIdentity {
		t.Fatalf("LookupRestoreArtifact(current) = %+v, %v, found=%v", current, err, found)
	}
	currentBinding := intake.RestoreArtifactBinding{RestoreArtifactRecord: current, NewIdentity: current.PriorIdentity}
	if err := maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatalf("FinalizeRestore() error = %v", err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(after rebind) error = %v", err)
	}
	if _, err := store.ListRestoreArtifacts(context.Background(), ""); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("stale ListRestoreArtifacts() error = %v, want ErrAuditIntegrity", err)
	}
	if _, _, err := store.LookupRestoreArtifact(context.Background(), result.StorageKey); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("stale LookupRestoreArtifact() error = %v, want ErrAuditIntegrity", err)
	}
	if _, _, err := store.PrepareRestoreArtifact(context.Background(), currentBinding); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("stale PrepareRestoreArtifact() error = %v, want ErrAuditIntegrity", err)
	}
	tamperedIdentity := strings.Repeat("8", 48)
	if tamperedIdentity == newIdentity {
		tamperedIdentity = strings.Repeat("7", 48)
	}
	if _, err := environment.db.Exec(`UPDATE m1_upload_intakes SET artifact_identity = ? WHERE storage_key = ?`, tamperedIdentity, result.StorageKey); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyCommittedResourceProjection(post-restore identity tamper) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestFinalizeRestoreInvalidatesAllRestoredBearerAuthority(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "restored", []Scope{ScopeUpload}, nil)
	other, otherPassword := addUser(t, environment, "restored-other", RoleUser)
	resource := insertStagedResource(t, environment, owner.ID, 43)
	share, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	pendingLogin, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	beforeEpoch, err := environment.manager.GlobalEpoch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := store.LookupRestoreArtifact(context.Background(), resource.StorageKey)
	if err != nil || !found {
		t.Fatalf("LookupRestoreArtifact() = %+v, %v, found=%v", record, err, found)
	}
	prepareAndCommitRestoreArtifact(t, store, record, record.PriorIdentity)
	if err := maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateSession(after restore) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateToken(after restore) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), share.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(after restore) error = %v, want ErrNotFound", err)
	}
	for username, oldPassword := range map[string][]byte{owner.Username: testPassword, other.Username: otherPassword} {
		preauth, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := environment.manager.Login(context.Background(), LoginRequest{Username: username, Password: oldPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("Login(%s old password) error = %v, want ErrInvalidCredentials", username, err)
		}
	}
	var otherReset int64
	if err := environment.db.QueryRow(`SELECT reset_required FROM m1_users WHERE id = ?`, other.ID).Scan(&otherReset); err != nil || otherReset != 1 {
		t.Fatalf("restored ordinary user reset_required = %d, %v", otherReset, err)
	}
	var epoch int64
	var activeSessions, activeTokens, activeShares int64
	if err := environment.db.QueryRow(`SELECT global_epoch FROM m1_install_state WHERE id = 1`).Scan(&epoch); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_sessions WHERE revoked_at IS NULL`).Scan(&activeSessions); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_api_tokens WHERE revoked_at IS NULL`).Scan(&activeTokens); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m2_resource_shares WHERE revoked_at IS NULL`).Scan(&activeShares); err != nil {
		t.Fatal(err)
	}
	if epoch != beforeEpoch+1 || activeSessions != 0 || activeTokens != 0 || activeShares != 0 {
		t.Fatalf("restore authority state = epoch %d active %d/%d/%d", epoch, activeSessions, activeTokens, activeShares)
	}
	var beforeJSON, afterJSON string
	if err := environment.db.QueryRow(`SELECT before_json, after_json FROM m1_audit_events WHERE action = 'operator.restore_finalize'`).Scan(&beforeJSON, &afterJSON); err != nil {
		t.Fatal(err)
	}
	var after map[string]interface{}
	if decodeCanonicalObject(afterJSON, &after) != nil {
		t.Fatalf("decode restore finalize audit: %s", afterJSON)
	}
	apiCutoff, apiCutoffOK := auditIntegerField(after, "api_id_cutoff")
	apiBound, apiBoundOK := auditIntegerField(after, "api_rows_bound")
	apiProjection, apiProjectionOK := auditStringField(after, "api_projection")
	anonymousCutoff, anonymousCutoffOK := auditIntegerField(after, "anonymous_login_id_cutoff")
	anonymousDeleted, anonymousDeletedOK := auditIntegerField(after, "anonymous_login_rows_deleted")
	loginCutoff, loginCutoffOK := auditIntegerField(after, "login_id_cutoff")
	loginBound, loginBoundOK := auditIntegerField(after, "login_rows_bound")
	loginProjection, loginProjectionOK := auditStringField(after, "login_projection")
	if beforeJSON != fmt.Sprintf(`{"global_epoch":%d}`, beforeEpoch) || !auditExactFields(after, "anonymous_login_id_cutoff", "anonymous_login_rows_deleted", "api_id_cutoff", "api_projection", "api_rows_bound", "api_rows_revoked", "global_epoch", "login_id_cutoff", "login_projection", "login_rows_bound", "login_rows_revoked", "share_rows_revoked", "recovery_user_id", "user_rows_rebound") ||
		!anonymousCutoffOK || anonymousCutoff != pendingLogin.Session.SessionID || anonymousCutoff != loginCutoff || !anonymousDeletedOK || anonymousDeleted != 1 ||
		!apiCutoffOK || apiCutoff != token.Metadata.ID || !apiBoundOK || apiBound != 1 || !apiProjectionOK || !validLowerHex(apiProjection, 64) ||
		!loginCutoffOK || loginCutoff < session.Session.SessionID || !loginBoundOK || loginBound < 1 || !loginProjectionOK || !validLowerHex(loginProjection, 64) {
		t.Fatalf("restore finalize audit = %s -> %s", beforeJSON, afterJSON)
	}
	var survivingPending int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_sessions WHERE id = ?`, pendingLogin.Session.SessionID).Scan(&survivingPending); err != nil || survivingPending != 0 {
		t.Fatalf("restored pending login rows = %d, %v; want 0", survivingPending, err)
	}
	fresh := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
	if _, err := environment.manager.AuthenticateSession(context.Background(), fresh.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("AuthenticateSession(fresh post-restore login) error = %v", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(fresh post-restore login) error = %v", err)
	}
}

func TestFinalizeRestoreRejectsSnapshotPasswordReuseWithoutCompletingRestore(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.FinalizeRestore(context.Background(), "admin", testPassword); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("FinalizeRestore(snapshot password) error = %v, want ErrInvalidInput", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("normal startup after rejected restore = %v, want ErrAuditIntegrity", err)
	}
	resumed, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resumed.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := resumed.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := resumed.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatal(err)
	}
	if err := resumed.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestOldCompletedRestoreRequiresOfflineCredentialRebind(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	ctx := context.Background()
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err := environment.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	var previousID, epoch int64
	var previousHash []byte
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash FROM m1_audit_head WHERE id = 1`).Scan(&previousID, &previousHash); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT global_epoch FROM m1_install_state WHERE id = 1`).Scan(&epoch); err != nil {
		t.Fatal(err)
	}
	loginProjection, loginCount, err := environment.manager.restoreSessionProjectionTx(ctx, tx, 0)
	if err != nil {
		t.Fatal(err)
	}
	apiProjection, apiCount, err := environment.manager.restoreTokenProjectionTx(ctx, tx, 0)
	if err != nil {
		t.Fatal(err)
	}
	record := auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
		TargetType: "install", TargetID: "1", Action: "operator.restore_finalize", Result: "success", Reason: "restored_credentials_invalidated",
		Before: map[string]interface{}{"global_epoch": epoch}, After: map[string]interface{}{
			"anonymous_login_id_cutoff": int64(0), "anonymous_login_rows_deleted": int64(0),
			"api_id_cutoff": int64(0), "api_projection": apiProjection, "api_rows_bound": apiCount, "api_rows_revoked": int64(0),
			"global_epoch": epoch + 1, "login_id_cutoff": int64(0), "login_projection": loginProjection,
			"login_rows_bound": loginCount, "login_rows_revoked": int64(0), "share_rows_revoked": int64(0),
		},
	}}
	if validateAuditSchema(record) == nil || validateLegacyHistoricalAuditSchema(record) != nil {
		t.Fatal("old restore audit shape was not distinguished from the new schema")
	}
	stored, beforeJSON, afterJSON, canonical, err := canonicalHistoricalAuditEvent(previousID+1, environment.clock.Now(), record)
	if err != nil {
		t.Fatal(err)
	}
	hash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events (event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		stored.EventID, stored.OccurredAt, stored.AuthMethod, stored.TargetType, stored.TargetID, stored.Action, stored.Result, stored.Reason, stored.RequestID, stored.Source, string(beforeJSON), string(afterJSON), previousHash, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE m1_audit_head SET last_event_id = ?, last_event_hash = ?, anchor_hmac = ?, updated_at = ? WHERE id = 1`, stored.EventID, hash, environment.manager.auditAnchor(stored.EventID, hash), stored.OccurredAt); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE m1_install_state SET global_epoch = ?, updated_at = ? WHERE id = 1`, epoch+1, stored.OccurredAt); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(ctx); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ordinary startup with old restore = %v, want ErrAuditIntegrity", err)
	}
	resumed, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := resumed.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("offline verification of old restore: %v", err)
	}
	if err := resumed.BeginRestore(ctx); err != nil {
		t.Fatal(err)
	}
	if err := resumed.FinalizeRestore(ctx, "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatal(err)
	}
	if err := resumed.VerifyRestoreComplete(ctx); err != nil {
		t.Fatal(err)
	}
	beginAndLogin(t, environment, "admin", []byte("new recovery password for restore"), SourceWeb)
}

func TestRestoreSelectsOtherAdministratorAndResetsSnapshotAccounts(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	other, otherOldPassword := addUser(t, environment, "recovery-admin", RoleAdmin)
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(ctx); err != nil {
		t.Fatal(err)
	}
	newPassword := []byte("new alternate recovery password")
	if err := maintenance.FinalizeRestore(ctx, other.Username, newPassword); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.VerifyRestoreComplete(ctx); err != nil {
		t.Fatal(err)
	}
	var oldAdminReset, recoveryReset int64
	if err := environment.db.QueryRow(`SELECT reset_required FROM m1_users WHERE username = 'admin'`).Scan(&oldAdminReset); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT reset_required FROM m1_users WHERE id = ?`, other.ID).Scan(&recoveryReset); err != nil || oldAdminReset != 1 || recoveryReset != 0 {
		t.Fatalf("restored administrators reset_required = %d/%d (%v)", oldAdminReset, recoveryReset, err)
	}
	for username, oldPassword := range map[string][]byte{"admin": testPassword, other.Username: otherOldPassword} {
		preauth, err := environment.manager.BeginLogin(ctx, requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := environment.manager.Login(ctx, LoginRequest{Username: username, Password: oldPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("Login(%s snapshot password) = %v", username, err)
		}
	}
	beginAndLogin(t, environment, other.Username, newPassword, SourceWeb)
}

func TestVerifyRestoreCompleteRejectsRevivedBearerProjection(t *testing.T) {
	for _, test := range []struct {
		name   string
		tamper func(*testing.T, testEnvironment, SessionCredentials, TokenCredentials, int64)
	}{
		{name: "API token", tamper: func(t *testing.T, environment testEnvironment, _ SessionCredentials, token TokenCredentials, _ int64) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET revoked_at = NULL WHERE id = ?`, token.Metadata.ID)
			if err != nil {
				t.Fatal(err)
			}
		}},
		{name: "session and epoch", tamper: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials, priorEpoch int64) {
			if _, err := environment.db.Exec(`UPDATE m1_sessions SET revoked_at = NULL, global_epoch = ? WHERE id = ?`, priorEpoch, session.Session.SessionID); err != nil {
				t.Fatal(err)
			}
			if _, err := environment.db.Exec(`UPDATE m1_install_state SET global_epoch = ? WHERE id = 1`, priorEpoch); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			token := createToken(t, environment, session.Session.Actor, "restore-tamper", []Scope{ScopeUpload}, nil)
			priorEpoch, err := environment.manager.GlobalEpoch(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			maintenance, err := NewMaintenance(maintenanceOptions(environment))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
				t.Fatal(err)
			}
			if err := maintenance.BeginRestore(context.Background()); err != nil {
				t.Fatal(err)
			}
			if err := maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
				t.Fatal(err)
			}
			if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
				t.Fatalf("VerifyRestoreComplete(baseline) error = %v", err)
			}
			test.tamper(t, environment, session, token, priorEpoch)
			if err := maintenance.VerifyRestoreComplete(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyRestoreComplete(tampered) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestPostRestoreCredentialProjectionRejectsTampering(t *testing.T) {
	tests := []struct {
		name   string
		tamper func(*testing.T, testEnvironment, User, SessionCredentials, TokenCredentials)
	}{
		{name: "session owner", tamper: func(t *testing.T, environment testEnvironment, other User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET user_id = ? WHERE id = ?`, other.ID, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "session lookup ID", tamper: func(t *testing.T, environment testEnvironment, _ User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET lookup_id = ? WHERE id = ?`, bytes.Repeat([]byte{0x86}, lookupLength), session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "session auth version", tamper: func(t *testing.T, environment testEnvironment, _ User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET auth_version = auth_version + 1 WHERE id = ?`, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "session global epoch", tamper: func(t *testing.T, environment testEnvironment, _ User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET global_epoch = global_epoch + 1 WHERE id = ?`, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "session secret HMAC", tamper: func(t *testing.T, environment testEnvironment, _ User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET secret_hmac = ? WHERE id = ?`, bytes.Repeat([]byte{0x81}, sha256.Size), session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "session CSRF HMAC", tamper: func(t *testing.T, environment testEnvironment, _ User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET csrf_hmac = ? WHERE id = ?`, bytes.Repeat([]byte{0x82}, sha256.Size), session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "session creation time", tamper: func(t *testing.T, environment testEnvironment, _ User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET created_at = created_at + 1 WHERE id = ?`, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "session expiry extension", tamper: func(t *testing.T, environment testEnvironment, _ User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET absolute_expires_at = absolute_expires_at + 1 WHERE id = ?`, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "token owner", tamper: func(t *testing.T, environment testEnvironment, other User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET user_id = ? WHERE id = ?`, other.ID, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token lookup ID", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET lookup_id = ? WHERE id = ?`, bytes.Repeat([]byte{0x87}, lookupLength), token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token auth version", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET auth_version = auth_version + 1 WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token scope", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET scopes = '' WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token key ID", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET key_id = 'tampered-token-key' WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token name", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET name = 'tampered-name' WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token secret HMAC", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET secret_hmac = ? WHERE id = ?`, bytes.Repeat([]byte{0x83}, sha256.Size), token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token creation time", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET created_at = created_at + 1 WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token expiry extension", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET expires_at = expires_at + 1 WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "token expiry shortening", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET expires_at = expires_at - 1 WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
		{name: "unexplained session row", tamper: func(t *testing.T, environment testEnvironment, _ User, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`INSERT INTO m1_sessions (lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) SELECT ?, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at FROM m1_sessions WHERE id = ?`, bytes.Repeat([]byte{0x84}, lookupLength), session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "unexplained token row", tamper: func(t *testing.T, environment testEnvironment, _ User, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`INSERT INTO m1_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, revoked_at, last_used_at, created_at) SELECT ?, secret_hmac, key_id, user_id, auth_version, 'unexplained', scopes, expires_at, revoked_at, last_used_at, created_at FROM m1_api_tokens WHERE id = ?`, bytes.Repeat([]byte{0x85}, lookupLength), token.Metadata.ID)
			mustExec(t, err)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			preRestore := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			other, _ := addUser(t, environment, "projection-other", RoleUser)
			finalizeEmptyRestore(t, environment)
			session := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
			token := createToken(t, environment, session.Session.Actor, "projection", []Scope{ScopeUpload}, nil)
			if _, err := environment.manager.AuthenticateSession(context.Background(), preRestore.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("restored session remains valid: %v", err)
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain(baseline) error = %v", err)
			}
			test.tamper(t, environment, other, session, token)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(tampered projection) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestCredentialProjectionRejectsUnauditedExpiryTightening(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	finalizeEmptyRestore(t, environment)
	session := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "tightened", []Scope{ScopeUpload}, nil)
	if _, err := environment.db.Exec(`UPDATE m1_sessions SET absolute_expires_at = absolute_expires_at - 1 WHERE id = ?`, session.Session.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_api_tokens SET expires_at = expires_at - 1 WHERE id = ?`, token.Metadata.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(tightened expiry) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestPostRestoreCredentialProjectionRejectsUnexplainedEventsAndAnonymousRevival(t *testing.T) {
	t.Run("unexplained credential event", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		finalizeEmptyRestore(t, environment)
		session := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
		projection, _, err := readSessionCredentialProjection(context.Background(), environment.db, session.Session.SessionID)
		if err != nil {
			t.Fatal(err)
		}
		after := map[string]interface{}{
			"absolute_expires_at": projection.AbsoluteExpiresAt, "auth_version": projection.AuthVersion,
			"binding": environment.manager.sessionCredentialBinding(projection), "created_at": projection.CreatedAt,
			"global_epoch": projection.GlobalEpoch, "idle_expires_at": projection.IdleExpiresAt, "last_seen_at": projection.LastSeenAt,
			"preauth_session_id": int64(1), "user_id": projection.UserID,
		}
		appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodPassword, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "session", TargetID: strconv.FormatInt(session.Session.SessionID, 10), Action: "session.login", Result: "success", Reason: "password_verified", After: after,
		}})
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(unexplained credential event) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("unexplained token event", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		finalizeEmptyRestore(t, environment)
		session := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
		token := createToken(t, environment, session.Session.Actor, "duplicate-event", []Scope{ScopeUpload}, nil)
		projection, _, err := readTokenCredentialProjection(context.Background(), environment.db, token.Metadata.ID)
		if err != nil {
			t.Fatal(err)
		}
		after := map[string]interface{}{
			"auth_version": projection.AuthVersion, "binding": environment.manager.tokenCredentialBinding(projection),
			"created_at": projection.CreatedAt, "expires_at": projection.ExpiresAt, "scopes": projection.Scopes, "user_id": projection.UserID,
		}
		appendAuditWithoutRestoreTailPolicy(t, environment, auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
			TargetType: "api_token", TargetID: strconv.FormatInt(token.Metadata.ID, 10), Action: "token.create", Result: "success", Reason: "api_token_created", After: after,
		}})
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(unexplained token event) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("anonymous row revived at cutoff", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		bootstrapAdmin(t, environment)
		pending, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		var lookup, secretHMAC, csrfHMAC []byte
		var idle, absolute, lastSeen, epoch, created int64
		if err := environment.db.QueryRow(`SELECT lookup_id, secret_hmac, csrf_hmac, idle_expires_at, absolute_expires_at, last_seen_at, global_epoch, created_at FROM m1_sessions WHERE id = ?`, pending.Session.SessionID).Scan(&lookup, &secretHMAC, &csrfHMAC, &idle, &absolute, &lastSeen, &epoch, &created); err != nil {
			t.Fatal(err)
		}
		finalizeEmptyRestore(t, environment)
		if _, err := environment.db.Exec(`INSERT INTO m1_sessions (id, lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) VALUES (?, ?, ?, ?, NULL, ?, ?, ?, NULL, 0, ?, ?)`, pending.Session.SessionID, lookup, secretHMAC, csrfHMAC, idle, absolute, lastSeen, epoch, created); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(revived anonymous row) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("anonymous credential reinserted above cutoff", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		bootstrapAdmin(t, environment)
		pending, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		var lookup, secretHMAC, csrfHMAC []byte
		var idle, absolute, lastSeen, epoch, created int64
		if err := environment.db.QueryRow(`SELECT lookup_id, secret_hmac, csrf_hmac, idle_expires_at, absolute_expires_at, last_seen_at, global_epoch, created_at FROM m1_sessions WHERE id = ?`, pending.Session.SessionID).Scan(&lookup, &secretHMAC, &csrfHMAC, &idle, &absolute, &lastSeen, &epoch, &created); err != nil {
			t.Fatal(err)
		}
		finalizeEmptyRestore(t, environment)
		if _, err := environment.db.Exec(`INSERT INTO m1_sessions (lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) VALUES (?, ?, ?, NULL, ?, ?, ?, NULL, 0, ?, ?)`, lookup, secretHMAC, csrfHMAC, idle, absolute, lastSeen, epoch, created); err != nil {
			t.Fatal(err)
		}
		if err := environment.manager.VerifyPreAuthCSRF(context.Background(), pending.Cookie.Value, pending.CSRFToken); !errors.Is(err, ErrCSRF) {
			t.Fatalf("VerifyPreAuthCSRF(reinserted restored credential) error = %v, want ErrCSRF", err)
		}
	})
}

func TestPostRestoreCredentialRevocationCannotBeReversed(t *testing.T) {
	for _, test := range []struct {
		name   string
		revoke func(*testing.T, testEnvironment, SessionCredentials, TokenCredentials)
		revive func(*testing.T, testEnvironment, SessionCredentials, TokenCredentials)
	}{
		{name: "session logout", revoke: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials) {
			if err := environment.manager.Logout(context.Background(), session.Session.Actor, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
		}, revive: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET revoked_at = NULL WHERE id = ?`, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "session rotation", revoke: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials) {
			if _, err := environment.manager.RotateSession(context.Background(), session.Session.Actor, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
		}, revive: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET revoked_at = NULL WHERE id = ?`, session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "token revoke", revoke: func(t *testing.T, environment testEnvironment, session SessionCredentials, token TokenCredentials) {
			if err := environment.manager.RevokeToken(context.Background(), session.Session.Actor, token.Metadata.ID, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
		}, revive: func(t *testing.T, environment testEnvironment, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET revoked_at = NULL WHERE id = ?`, token.Metadata.ID)
			mustExec(t, err)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			finalizeEmptyRestore(t, environment)
			session := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
			token := createToken(t, environment, session.Session.Actor, "revocation", []Scope{ScopeUpload}, nil)
			test.revoke(t, environment, session, token)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain(revoked) error = %v", err)
			}
			test.revive(t, environment, session, token)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(revived) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestPostRestoreCredentialExpiryCannotBeReversed(t *testing.T) {
	for _, test := range []struct {
		name   string
		expire func(*testing.T, testEnvironment, SessionCredentials, TokenCredentials)
		revive func(*testing.T, testEnvironment, SessionCredentials, TokenCredentials)
	}{
		{name: "session expiry", expire: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials) {
			environment.clock.Set(session.Session.IdleExpiresAt.Add(ClockSkew + time.Microsecond))
			if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("AuthenticateSession(expired) error = %v", err)
			}
		}, revive: func(t *testing.T, environment testEnvironment, session SessionCredentials, _ TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_sessions SET revoked_at = NULL, last_seen_at = ?, idle_expires_at = ? WHERE id = ?`, environment.clock.Now().UnixMicro(), environment.clock.Now().Add(time.Hour).UnixMicro(), session.Session.SessionID)
			mustExec(t, err)
		}},
		{name: "token expiry", expire: func(t *testing.T, environment testEnvironment, _ SessionCredentials, token TokenCredentials) {
			environment.clock.Set(token.Metadata.ExpiresAt.Add(ClockSkew + time.Microsecond))
			if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("AuthenticateToken(expired) error = %v", err)
			}
		}, revive: func(t *testing.T, environment testEnvironment, _ SessionCredentials, token TokenCredentials) {
			_, err := environment.db.Exec(`UPDATE m1_api_tokens SET revoked_at = NULL, last_used_at = ? WHERE id = ?`, environment.clock.Now().UnixMicro(), token.Metadata.ID)
			mustExec(t, err)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			finalizeEmptyRestore(t, environment)
			session := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
			token := createToken(t, environment, session.Session.Actor, "expiring", []Scope{ScopeUpload}, nil)
			test.expire(t, environment, session, token)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain(expired) error = %v", err)
			}
			test.revive(t, environment, session, token)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(revived expiry) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestPostRestoreUserCredentialRevocationCannotBeReversed(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	finalizeEmptyRestore(t, environment)
	session := beginAndLogin(t, environment, owner.Username, []byte("new recovery password for restore"), SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "user-revocation", []Scope{ScopeUpload}, nil)
	if err := environment.manager.RevokeUserCredentials(context.Background(), session.Session.Actor, UserMutationRequest{UserID: owner.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(user credentials revoked) error = %v", err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_sessions SET revoked_at = NULL, auth_version = 1 WHERE id = ?`, session.Session.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_api_tokens SET revoked_at = NULL, auth_version = 1 WHERE id = ?`, token.Metadata.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_users SET auth_version = 1 WHERE id = ?`, owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(revived user credentials) error = %v, want ErrAuditIntegrity", err)
	}
}

func finalizeEmptyRestore(t *testing.T, environment testEnvironment) {
	t.Helper()
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestFinalizeRestoreSerializesWithInFlightStoreOperation(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	resource := insertStagedResource(t, environment, owner.ID, 44)
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := store.LookupRestoreArtifact(context.Background(), resource.StorageKey)
	if err != nil || !found {
		t.Fatalf("LookupRestoreArtifact() = %+v, %v, found=%v", record, err, found)
	}
	identity := strings.Repeat("6", 48)
	if identity == record.PriorIdentity {
		identity = strings.Repeat("5", 48)
	}
	prepared, needed, err := store.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: record, NewIdentity: identity})
	if err != nil || !needed {
		t.Fatalf("PrepareRestoreArtifact() = %+v, %v, needed=%v", prepared, err, needed)
	}

	environment.manager.mutationMu.Lock()
	commitDone := make(chan error, 1)
	go func() { commitDone <- store.CommitRestoreArtifact(context.Background(), prepared) }()
	deadline := time.Now().Add(5 * time.Second)
	for maintenance.mu.TryLock() {
		maintenance.mu.Unlock()
		if time.Now().After(deadline) {
			environment.manager.mutationMu.Unlock()
			t.Fatal("restore commit did not acquire maintenance usage lock")
		}
		runtime.Gosched()
	}
	finalizeDone := make(chan error, 1)
	go func() {
		finalizeDone <- maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore"))
	}()
	environment.manager.mutationMu.Unlock()
	select {
	case err := <-commitDone:
		if err != nil {
			t.Fatalf("CommitRestoreArtifact() error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("CommitRestoreArtifact() deadlocked")
	}
	select {
	case err := <-finalizeDone:
		if err != nil {
			t.Fatalf("FinalizeRestore() error = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("FinalizeRestore() deadlocked")
	}
	if _, err := store.ListRestoreArtifacts(context.Background(), ""); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("stale ListRestoreArtifacts() error = %v, want ErrAuditIntegrity", err)
	}
}

func TestRestoreArtifactStoreAuditFailureRollsBackIdentity(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	payload := []byte("restore audit rollback")
	size := int64(len(payload))
	result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "rollback.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := store.LookupRestoreArtifact(context.Background(), result.StorageKey)
	if err != nil || !found {
		t.Fatalf("LookupRestoreArtifact() = %+v, %v, found=%v", record, err, found)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_restore_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'upload.restore_rebind' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	newIdentity := strings.Repeat("d", 48)
	if newIdentity == record.PriorIdentity {
		newIdentity = strings.Repeat("e", 48)
	}
	prepared, needed, err := store.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: record, NewIdentity: newIdentity})
	if err != nil || !needed {
		t.Fatalf("PrepareRestoreArtifact() = %+v, %v, needed=%v", prepared, err, needed)
	}
	err = store.CommitRestoreArtifact(context.Background(), prepared)
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("RebindRestoreArtifact() error = %v, want ErrAudit", err)
	}
	var identity string
	if err := environment.db.QueryRow(`SELECT artifact_identity FROM m1_upload_intakes WHERE storage_key = ?`, result.StorageKey).Scan(&identity); err != nil {
		t.Fatal(err)
	}
	if identity != record.PriorIdentity {
		t.Fatalf("audit failure persisted identity %q, want %q", identity, record.PriorIdentity)
	}
}

func TestRestoreArtifactPendingIntentFailsClosedAndResumes(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	payload := []byte("restore pending intent")
	size := int64(len(payload))
	result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "pending.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.RestoreStore(); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("RestoreStore(before verification) error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := store.LookupRestoreArtifact(context.Background(), result.StorageKey)
	if err != nil || !found {
		t.Fatalf("LookupRestoreArtifact() = %+v, %v, found=%v", record, err, found)
	}
	newIdentity := strings.Repeat("f", 48)
	if newIdentity == record.PriorIdentity {
		newIdentity = strings.Repeat("e", 48)
	}
	proposed := intake.RestoreArtifactBinding{RestoreArtifactRecord: record, NewIdentity: newIdentity}
	prepared, needed, err := store.PrepareRestoreArtifact(context.Background(), proposed)
	if err != nil || !needed || prepared.PrepareEventID <= 0 {
		t.Fatalf("PrepareRestoreArtifact() = %+v, %v, needed=%v", prepared, err, needed)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("normal VerifyAuditChain(pending) error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("maintenance VerifyAuditChain(pending) error = %v", err)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyRestoreComplete(pending) error = %v, want ErrAuditIntegrity", err)
	}
	if _, _, err := store.PrepareRestoreArtifact(context.Background(), proposed); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("invalidated PrepareRestoreArtifact() error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("maintenance VerifyAuditChain(reacquire) error = %v", err)
	}
	store, err = maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), recoveryAuditFixture(strings.Repeat("d", 64))); !errors.Is(err, ErrAuditIntegrity) {
		_ = tx.Rollback()
		t.Fatalf("unrelated append after prepare error = %v, want ErrAuditIntegrity", err)
	}
	_ = tx.Rollback()
	resumed, needed, err := store.PrepareRestoreArtifact(context.Background(), proposed)
	if err != nil || !needed || resumed != prepared {
		t.Fatalf("resumed PrepareRestoreArtifact() = %+v, %v, needed=%v; want %+v", resumed, err, needed, prepared)
	}
	if err := store.CommitRestoreArtifact(context.Background(), resumed); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyRestoreComplete(before finalize) error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("normal VerifyAuditChain(before finalize) error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("maintenance VerifyAuditChain(after commit) error = %v", err)
	}
	if err := maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatalf("FinalizeRestore() error = %v", err)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatalf("VerifyRestoreComplete(after finalize) error = %v", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("normal VerifyAuditChain(after finalize) error = %v", err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	store, err = maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	secondRecord, found, err := store.LookupRestoreArtifact(context.Background(), result.StorageKey)
	if err != nil || !found {
		t.Fatalf("LookupRestoreArtifact(after commit) = %+v, %v, found=%v", secondRecord, err, found)
	}
	secondIdentity := strings.Repeat("c", 48)
	if secondIdentity == secondRecord.PriorIdentity {
		secondIdentity = strings.Repeat("b", 48)
	}
	if _, _, err := store.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: secondRecord, NewIdentity: secondIdentity}); err != nil {
		t.Fatalf("second PrepareRestoreArtifact() error = %v", err)
	}
	appendAuditWithoutRestoreTailPolicy(t, environment, recoveryAuditFixture(strings.Repeat("a", 64)))
	if _, err := maintenance.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("maintenance VerifyAuditChain(buried prepare) error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("normal VerifyAuditChain(buried prepare) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestRestoreArtifactMultiArtifactResume(t *testing.T) {
	for _, pendingLaterArtifact := range []bool{false, true} {
		name := "without pending prepare"
		if pendingLaterArtifact {
			name = "with later artifact pending"
		}
		t.Run(name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			insertStagedResource(t, environment, owner.ID, 45)
			insertStagedResource(t, environment, owner.ID, 46)
			maintenance, err := NewMaintenance(maintenanceOptions(environment))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
				t.Fatal(err)
			}
			if err := maintenance.BeginRestore(context.Background()); err != nil {
				t.Fatal(err)
			}
			store, err := maintenance.RestoreStore()
			if err != nil {
				t.Fatal(err)
			}
			records, err := store.ListRestoreArtifacts(context.Background(), "")
			if err != nil || len(records) != 2 {
				t.Fatalf("ListRestoreArtifacts() = %+v, %v", records, err)
			}
			firstIdentity := strings.Repeat("1", 48)
			secondIdentity := strings.Repeat("2", 48)
			prepareAndCommitRestoreArtifact(t, store, records[0], firstIdentity)
			var pending intake.RestoreArtifactBinding
			if pendingLaterArtifact {
				var needed bool
				pending, needed, err = store.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: records[1], NewIdentity: secondIdentity})
				if err != nil || !needed || pending.PrepareEventID <= 0 {
					t.Fatalf("PrepareRestoreArtifact(later) = %+v, %v, needed=%v", pending, err, needed)
				}
			}

			resumed, err := NewMaintenance(maintenanceOptions(environment))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := resumed.VerifyAuditChain(context.Background()); err != nil {
				t.Fatal(err)
			}
			if err := resumed.BeginRestore(context.Background()); err != nil {
				t.Fatal(err)
			}
			resumedStore, err := resumed.RestoreStore()
			if err != nil {
				t.Fatal(err)
			}
			current, err := resumedStore.ListRestoreArtifacts(context.Background(), "")
			if err != nil || len(current) != 2 {
				t.Fatalf("resumed ListRestoreArtifacts() = %+v, %v", current, err)
			}
			if _, needed, err := resumedStore.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: current[0], NewIdentity: firstIdentity}); err != nil || needed {
				t.Fatalf("PrepareRestoreArtifact(completed first) error = %v, needed=%v", err, needed)
			}
			prepared, needed, err := resumedStore.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: current[1], NewIdentity: secondIdentity})
			if err != nil || !needed {
				t.Fatalf("PrepareRestoreArtifact(second) = %+v, %v, needed=%v", prepared, err, needed)
			}
			if pendingLaterArtifact && prepared != pending {
				t.Fatalf("resumed pending binding = %+v, want %+v", prepared, pending)
			}
			if err := resumedStore.CommitRestoreArtifact(context.Background(), prepared); err != nil {
				t.Fatal(err)
			}
			for _, record := range current {
				var prepares, commits int64
				if err := environment.db.QueryRow(`SELECT
					SUM(CASE WHEN action = 'upload.restore_rebind.prepare' THEN 1 ELSE 0 END),
					SUM(CASE WHEN action = 'upload.restore_rebind' THEN 1 ELSE 0 END)
					FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ?`, record.StorageKey).Scan(&prepares, &commits); err != nil {
					t.Fatal(err)
				}
				if prepares != 1 || commits != 1 {
					t.Fatalf("restore pairs for %q = %d/%d, want 1/1", record.StorageKey, prepares, commits)
				}
			}
			if err := resumed.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
				t.Fatalf("FinalizeRestore() error = %v", err)
			}
		})
	}
}

func TestFinalizeRestoreRequiresCurrentIntervalArtifactCoverage(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	insertStagedResource(t, environment, owner.ID, 47)
	insertStagedResource(t, environment, owner.ID, 48)
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatal(err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	records, err := store.ListRestoreArtifacts(context.Background(), "")
	if err != nil || len(records) != 2 {
		t.Fatalf("ListRestoreArtifacts() = %+v, %v", records, err)
	}
	prepareAndCommitRestoreArtifact(t, store, records[0], strings.Repeat("3", 48))
	if err := maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("FinalizeRestore(partial coverage) error = %v, want ErrAuditIntegrity", err)
	}
	var finalizes int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_finalize'`).Scan(&finalizes); err != nil {
		t.Fatal(err)
	}
	if finalizes != 0 {
		t.Fatalf("partial restore persisted %d finalize events", finalizes)
	}
}

func prepareAndCommitRestoreArtifact(t *testing.T, store intake.RestoreStore, record intake.RestoreArtifactRecord, newIdentity string) intake.RestoreArtifactBinding {
	t.Helper()
	prepared, needed, err := store.PrepareRestoreArtifact(context.Background(), intake.RestoreArtifactBinding{RestoreArtifactRecord: record, NewIdentity: newIdentity})
	if err != nil || !needed {
		t.Fatalf("PrepareRestoreArtifact() = %+v, %v, needed=%v", prepared, err, needed)
	}
	if err := store.CommitRestoreArtifact(context.Background(), prepared); err != nil {
		t.Fatalf("CommitRestoreArtifact() error = %v", err)
	}
	return prepared
}

func TestRestoreArtifactInventoryRejectsProjectionTamperingAndDuplicateIdentity(t *testing.T) {
	t.Run("owner differs from authenticated upload audit", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
		bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		service := newIntakeService(t, environment)
		payload := []byte("restore owner authority")
		size := int64(len(payload))
		result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "owner.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
		if err != nil {
			t.Fatal(err)
		}
		other, _ := addUser(t, environment, "restore-other", RoleUser)
		if _, err := environment.db.Exec(`UPDATE m1_upload_intakes SET user_id = ? WHERE storage_key = ?`, other.ID, result.StorageKey); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`UPDATE m2_resources SET owner_id = ? WHERE id = ?`, other.ID, result.ResourceID); err != nil {
			t.Fatal(err)
		}
		maintenance, err := NewMaintenance(maintenanceOptions(environment))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := maintenance.BeginRestore(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("BeginRestore(tampered owner) error = %v, want ErrAuditIntegrity", err)
		}
		if _, err := maintenance.RestoreStore(); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("RestoreStore(tampered owner) error = %v, want ErrAuditIntegrity", err)
		}
		if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyCommittedResourceProjection(tampered owner) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("duplicate prior native identity", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
		bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		service := newIntakeService(t, environment)
		results := make([]intake.Result, 0, 2)
		for index := 0; index < 2; index++ {
			payload := []byte(fmt.Sprintf("duplicate restore identity %d", index))
			size := int64(len(payload))
			result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: fmt.Sprintf("duplicate-%d.bin", index), DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
			if err != nil {
				t.Fatal(err)
			}
			results = append(results, result)
		}
		if _, err := environment.db.Exec(`UPDATE m1_upload_intakes SET artifact_identity = ? WHERE storage_key = ?`, results[0].ArtifactIdentity, results[1].StorageKey); err != nil {
			t.Fatal(err)
		}
		maintenance, err := NewMaintenance(maintenanceOptions(environment))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := maintenance.BeginRestore(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("BeginRestore(duplicate identity) error = %v, want ErrAuditIntegrity", err)
		}
		if _, err := maintenance.RestoreStore(); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("RestoreStore(duplicate identity) error = %v, want ErrAuditIntegrity", err)
		}
	})
}

func appendAuditWithoutRestoreTailPolicy(t *testing.T, environment testEnvironment, record auditRecord) {
	t.Helper()
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	var headID int64
	var previousHash []byte
	if err := tx.QueryRow(`SELECT last_event_id, last_event_hash FROM m1_audit_head WHERE id = 1`).Scan(&headID, &previousHash); err != nil {
		t.Fatal(err)
	}
	stored, beforeJSON, afterJSON, canonical, err := canonicalAuditEvent(headID+1, environment.clock.Now(), record)
	if err != nil {
		t.Fatal(err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	if _, err := tx.Exec(`INSERT INTO m1_audit_events
		(event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		stored.EventID, stored.OccurredAt, nullableInt64(stored.ActorUserID), stored.AuthMethod, stored.TargetType, stored.TargetID,
		stored.Action, stored.Result, stored.Reason, stored.RequestID, stored.Source, string(beforeJSON), string(afterJSON), previousHash, eventHash); err != nil {
		t.Fatal(err)
	}
	anchor := environment.manager.auditAnchor(stored.EventID, eventHash)
	if _, err := tx.Exec(`UPDATE m1_audit_head SET last_event_id = ?, last_event_hash = ?, anchor_hmac = ?, updated_at = ? WHERE id = 1`, stored.EventID, eventHash, anchor, stored.OccurredAt); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func rewriteAuditTail(t *testing.T, environment testEnvironment, occurred time.Time, record auditRecord) {
	t.Helper()
	var eventID int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT h.last_event_id, e.previous_hash FROM m1_audit_head h JOIN m1_audit_events e ON e.event_id = h.last_event_id WHERE h.id = 1`).Scan(&eventID, &previousHash); err != nil {
		t.Fatal(err)
	}
	stored, beforeJSON, afterJSON, canonical, err := canonicalAuditEvent(eventID, occurred, record)
	if err != nil {
		t.Fatal(err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET occurred_at = ?, actor_user_id = ?, auth_method = ?, target_type = ?, target_id = ?, action = ?, result = ?, reason = ?, request_id = ?, source_channel = ?, before_json = ?, after_json = ?, event_hash = ? WHERE event_id = ?`,
		stored.OccurredAt, nullableInt64(stored.ActorUserID), stored.AuthMethod, stored.TargetType, stored.TargetID, stored.Action, stored.Result, stored.Reason,
		stored.RequestID, stored.Source, string(beforeJSON), string(afterJSON), eventHash, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ?, updated_at = ? WHERE id = 1 AND last_event_id = ?`, eventHash, environment.manager.auditAnchor(eventID, eventHash), stored.OccurredAt, eventID); err != nil {
		t.Fatal(err)
	}
}

func rewriteBootstrapWithoutKeySetBinding(t *testing.T, environment testEnvironment, owner User) {
	t.Helper()
	var eventID, occurred int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT event_id, occurred_at, previous_hash FROM m1_audit_events WHERE action = 'install.bootstrap'`).Scan(&eventID, &occurred, &previousHash); err != nil {
		t.Fatal(err)
	}
	record := auditRecord{ActorUserID: &owner.ID, AuthMethod: AuthMethodBootstrap, Metadata: requestAudit(SourceCLI), Event: auditEvent{
		TargetType: "user", TargetID: strconv.FormatInt(owner.ID, 10), Action: "install.bootstrap", Result: "success", Reason: "initial_administrator_created",
		After: map[string]interface{}{"role": owner.Role, "status": owner.Status, "username": owner.Username},
	}}
	_, beforeJSON, afterJSON, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil {
		t.Fatal(err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET before_json = ?, after_json = ?, event_hash = ? WHERE event_id = ?`, beforeJSON, afterJSON, eventHash, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1 AND last_event_id = ?`, eventHash, environment.manager.auditAnchor(eventID, eventHash), eventID); err != nil {
		t.Fatal(err)
	}
}

func rewriteBootstrapAuthority(t *testing.T, environment testEnvironment, userID int64) {
	t.Helper()
	projection, err := readUserAuthorityProjection(context.Background(), environment.db, userID)
	if err != nil {
		t.Fatal(err)
	}
	var eventID, occurred int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT event_id, occurred_at, previous_hash FROM m1_audit_events WHERE action = 'install.bootstrap'`).Scan(&eventID, &occurred, &previousHash); err != nil {
		t.Fatal(err)
	}
	after := environment.manager.userAuthorityAuditState(projection)
	after["key_set_binding"] = environment.manager.keySetBinding()
	record := auditRecord{ActorUserID: &userID, AuthMethod: AuthMethodBootstrap, Metadata: requestAudit(SourceCLI), Event: auditEvent{
		TargetType: "user", TargetID: strconv.FormatInt(userID, 10), Action: "install.bootstrap", Result: "success", Reason: "initial_administrator_created", After: after,
	}}
	_, beforeJSON, afterJSON, canonical, err := canonicalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil {
		t.Fatal(err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET before_json = ?, after_json = ?, event_hash = ? WHERE event_id = ?`, beforeJSON, afterJSON, eventHash, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1 AND last_event_id = ?`, eventHash, environment.manager.auditAnchor(eventID, eventHash), eventID); err != nil {
		t.Fatal(err)
	}
}

func TestIntakeCommitCanceledBeforeTransactionIsAborted(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	store := environment.manager.IntakeStore()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := store.CommitWithAudit(ctx, intake.Result{}, intake.AuditEvent{})
	if !errors.Is(err, intake.ErrCommitAborted) || errors.Is(err, intake.ErrCommitUnknown) {
		t.Fatalf("CommitWithAudit(canceled) error = %v; want known abort", err)
	}
}

func TestIntakeStartupRecoveryRollsBackWithSystemAudit(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "intake")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	capacity := intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30}, nil
	})
	crashService, err := intake.New(root, &panicCommitStore{Store: environment.manager.IntakeStore()}, capacity, environment.manager.IntakeAudit(), &intakeSequenceReader{}, intake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	payload := []byte("SQL recovery content\n")
	func() {
		defer func() {
			if recovered := recover(); recovered != panicCommitValue {
				t.Fatalf("recovered panic = %v; want simulated commit crash", recovered)
			}
		}()
		size := int64(len(payload))
		_, _ = crashService.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "recovered.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	}()
	if err := crashService.Close(); err != nil {
		t.Fatal(err)
	}
	var validKey string
	if err := environment.db.QueryRow(`SELECT storage_key FROM m1_upload_intakes WHERE status = 'reserved'`).Scan(&validKey); err != nil {
		t.Fatal(err)
	}
	missingKey := strings.Repeat("d", 64)
	reservation := intake.Reservation{
		StorageKey: missingKey, ArtifactID: intakeArtifactID(missingKey), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "recovered.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatalf("Reserve(%s) error = %v", missingKey, err)
	}
	service, err := intake.New(root, store, capacity, environment.manager.IntakeAudit(), &intakeSequenceReader{}, intake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	if err := service.ReconcileStartup(context.Background()); runtime.GOOS == "windows" {
		if !errors.Is(err, intake.ErrPlacement) {
			t.Fatalf("first ReconcileStartup() error = %v; want fail-closed placement error", err)
		}
		if closeErr := service.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		service, err = intake.New(root, store, capacity, environment.manager.IntakeAudit(), &intakeSequenceReader{}, intake.Options{})
		if err != nil {
			t.Fatalf("New(durability restart) error = %v", err)
		}
		if err := service.ReconcileStartup(context.Background()); err != nil {
			t.Fatalf("second ReconcileStartup() error = %v", err)
		}
	} else if err != nil {
		t.Fatalf("ReconcileStartup() error = %v", err)
	}
	var validStatus, missingStatus string
	var validReleased, missingReleased sql.NullInt64
	if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, validKey).Scan(&validStatus, &validReleased); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, missingKey).Scan(&missingStatus, &missingReleased); err != nil {
		t.Fatal(err)
	}
	if validStatus != "failed" || !validReleased.Valid || missingStatus != "failed" || !missingReleased.Valid {
		t.Fatalf("recovery state valid=%q/%v missing=%q/%v", validStatus, validReleased.Valid, missingStatus, missingReleased.Valid)
	}
	if _, err := os.Lstat(filepath.Join(root, intake.StagedDirectoryName, validKey)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("interrupted staged blob remains after rollback: %v", err)
	}
	var count int64
	var method, source string
	if err := environment.db.QueryRow(`SELECT COUNT(*), MIN(auth_method), MIN(source_channel) FROM m1_audit_events WHERE action = 'upload.recovery_rolled_back'`).Scan(&count, &method, &source); err != nil {
		t.Fatal(err)
	}
	if count != 2 || method != string(AuthMethodSystem) || source != string(SourceSystem) {
		t.Fatalf("recovery audit = count %d method %q source %q", count, method, source)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'upload.recovered'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("system commit audit count = %d, %v; want zero", count, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() after recovery error = %v", err)
	}
}

func TestIntakeFailureAndRecoveryAuditRollbackAtomically(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()

	for _, test := range []struct {
		key    string
		action string
		apply  func(intake.Reservation) error
	}{
		{
			key: strings.Repeat("e", 64), action: "upload.failed",
			apply: func(reservation intake.Reservation) error {
				failure := intake.Failure{StorageKey: reservation.StorageKey, OwnerID: reservation.OwnerID, Principal: reservation.Principal, Reason: "request_failed"}
				event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: reservation.OwnerID, Principal: reservation.Principal, StorageKey: reservation.StorageKey, Reason: failure.Reason}
				return store.Fail(context.Background(), failure, event)
			},
		},
		{
			key: strings.Repeat("f", 64), action: "upload.recovery_rolled_back",
			apply: func(reservation intake.Reservation) error {
				return store.RollbackRecovery(context.Background(), intake.RecoveryRecord{StorageKey: reservation.StorageKey, ArtifactID: reservation.ArtifactID, OwnerID: reservation.OwnerID, OriginalFilename: reservation.OriginalFilename, DeclaredMIME: reservation.DeclaredMIME, ExpectedSize: reservation.ExpectedSize, Status: "reserved"})
			},
		},
	} {
		t.Run(test.action, func(t *testing.T) {
			reservation := intake.Reservation{StorageKey: test.key, ArtifactID: intakeArtifactID(test.key), OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "atomic.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
			if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
				t.Fatal(err)
			}
			triggerName := "reject_" + strings.ReplaceAll(test.action, ".", "_")
			if _, err := environment.db.Exec(`CREATE TRIGGER ` + triggerName + ` BEFORE INSERT ON m1_audit_events WHEN NEW.action = '` + test.action + `' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
				t.Fatal(err)
			}
			if err := test.apply(reservation); err == nil {
				t.Fatal("terminal transition unexpectedly succeeded")
			}
			if _, err := environment.db.Exec(`DROP TRIGGER ` + triggerName); err != nil {
				t.Fatal(err)
			}
			var status string
			var released sql.NullInt64
			if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, reservation.StorageKey).Scan(&status, &released); err != nil {
				t.Fatal(err)
			}
			if status != "reserved" || released.Valid {
				t.Fatalf("audit rollback state status=%q released=%v", status, released.Valid)
			}
		})
	}
}

func TestIntakeCleanupPendingTransitionsAreAtomicAndIdempotent(t *testing.T) {
	environment := newTestEnvironment(t, 6)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()

	for index, transition := range []string{"failure", "recovery"} {
		t.Run(transition, func(t *testing.T) {
			key := fmt.Sprintf("%064x", index+100)
			reservation := intake.Reservation{
				StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
				OriginalFilename: transition + ".txt", DeclaredMIME: "text/plain", ExpectedSize: 3,
			}
			if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
				t.Fatal(err)
			}
			if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
				t.Fatal(err)
			}
			identity := strings.Repeat(fmt.Sprintf("%x", index+10), 48)
			if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
				t.Fatal(err)
			}

			var original intake.RecoveryRecord
			if transition == "failure" {
				failure := intake.Failure{StorageKey: key, OwnerID: reservation.OwnerID, Principal: bound, Reason: "request_failed", ArtifactExpected: true, ArtifactIdentity: identity, CleanupPending: true}
				event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: reservation.OwnerID, Principal: bound, StorageKey: key, Reason: failure.Reason}
				if err := store.Fail(context.Background(), failure, event); err != nil {
					t.Fatal(err)
				}
				if err := store.Fail(context.Background(), failure, event); err != nil {
					t.Fatalf("idempotent Fail() error = %v", err)
				}
			} else {
				original = intake.RecoveryRecord{StorageKey: key, ArtifactID: reservation.ArtifactID, OwnerID: reservation.OwnerID, OriginalFilename: reservation.OriginalFilename, DeclaredMIME: reservation.DeclaredMIME, ExpectedSize: reservation.ExpectedSize, Status: "reserved", ArtifactExpected: true, ArtifactIdentity: identity, CleanupPending: true}
				if err := store.RollbackRecovery(context.Background(), original); err != nil {
					t.Fatal(err)
				}
				if err := store.RollbackRecovery(context.Background(), original); err != nil {
					t.Fatalf("idempotent cleanup-pending RollbackRecovery() error = %v", err)
				}
			}

			record, present, err := store.LookupRecovery(context.Background(), key)
			if err != nil || !present {
				t.Fatalf("LookupRecovery(cleanup pending) = %+v, %v, %v", record, present, err)
			}
			if record.Status != "failed" || !record.ArtifactExpected || !record.CleanupPending || record.ArtifactIdentity != identity {
				t.Fatalf("cleanup-pending record = %+v", record)
			}
			var status string
			var expected, released, failedAudits, recoveryAudits int64
			if err := environment.db.QueryRow(`SELECT i.status, i.artifact_expected, COUNT(q.released_at), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_id = i.storage_key AND a.action = 'upload.failed'), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_id = i.storage_key AND a.action = 'upload.recovery_rolled_back') FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ? GROUP BY i.id`, key).Scan(&status, &expected, &released, &failedAudits, &recoveryAudits); err != nil {
				t.Fatal(err)
			}
			if status != "failed" || expected != 1 || released != 1 || failedAudits+recoveryAudits != 1 {
				t.Fatalf("pending SQL state status=%q expected=%d released=%d audits=%d/%d", status, expected, released, failedAudits, recoveryAudits)
			}
			if transition == "failure" && (failedAudits != 1 || recoveryAudits != 0) || transition == "recovery" && (failedAudits != 0 || recoveryAudits != 1) {
				t.Fatalf("pending audit actions failed=%d recovery=%d", failedAudits, recoveryAudits)
			}

			if err := store.RollbackRecovery(context.Background(), record); err != nil {
				t.Fatalf("RollbackRecovery(absence proof) error = %v", err)
			}
			if err := store.RollbackRecovery(context.Background(), record); err != nil {
				t.Fatalf("idempotent RollbackRecovery(absence proof) error = %v", err)
			}
			if err := environment.db.QueryRow(`SELECT artifact_expected FROM m1_upload_intakes WHERE storage_key = ?`, key).Scan(&expected); err != nil || expected != 0 {
				t.Fatalf("cleared artifact_expected = %d, %v; want 0", expected, err)
			}
			if _, present, err := store.LookupRecovery(context.Background(), key); err != nil || present {
				t.Fatalf("LookupRecovery(cleared) present=%v error=%v", present, err)
			}
		})
	}
	if err := migrate.VerifyCatalogPrefixSchema(context.Background(), environment.db, migrate.SQLite, 6); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v6) error = %v", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestIntakeFailureReplayRequiresExactTransition(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	key := strings.Repeat("9", 64)
	reservation := intake.Reservation{
		StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "replay.txt", DeclaredMIME: "text/plain", ExpectedSize: 3,
	}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	identity := strings.Repeat("a", 48)
	if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatal(err)
	}
	failure := intake.Failure{StorageKey: key, OwnerID: reservation.OwnerID, Principal: bound, Reason: "request_failed", ArtifactExpected: true, ArtifactIdentity: identity}
	event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: reservation.OwnerID, Principal: bound, StorageKey: key, Reason: failure.Reason}
	if err := store.Fail(context.Background(), failure, event); err != nil {
		t.Fatal(err)
	}
	if err := store.Fail(context.Background(), failure, event); err != nil {
		t.Fatalf("exact Fail() replay error = %v", err)
	}

	changedPrecondition := failure
	changedPrecondition.ArtifactExpected = false
	if err := store.Fail(context.Background(), changedPrecondition, event); err == nil {
		t.Fatal("Fail() accepted a changed artifact precondition")
	}
	changedReason := failure
	changedReason.Reason = "size_mismatch"
	changedEvent := event
	changedEvent.Reason = changedReason.Reason
	if err := store.Fail(context.Background(), changedReason, changedEvent); err == nil {
		t.Fatal("Fail() accepted a changed failure reason")
	}
	var audits int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE target_id = ? AND action = 'upload.failed'`, key).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("failure audits = %d, %v; want 1", audits, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestIntakeCleanupPendingAllowsRecoveryIdentityBinding(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	key := strings.Repeat("8", 64)
	reservation := intake.Reservation{
		StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "reappeared.txt", DeclaredMIME: "text/plain", ExpectedSize: 0,
	}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	failure := intake.Failure{StorageKey: key, OwnerID: reservation.OwnerID, Principal: bound, Reason: "payload_io", ArtifactExpected: true, CleanupPending: true}
	event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: reservation.OwnerID, Principal: bound, StorageKey: key, Reason: failure.Reason}
	if err := store.Fail(context.Background(), failure, event); err != nil {
		t.Fatal(err)
	}
	identity := strings.Repeat("b", 48)
	if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatalf("BindArtifact(cleanup pending) error = %v", err)
	}
	record, present, err := store.LookupRecovery(context.Background(), key)
	if err != nil || !present || record.Status != "failed" || !record.CleanupPending || record.ArtifactIdentity != identity {
		t.Fatalf("LookupRecovery() = %+v, %v, %v", record, present, err)
	}
	if err := store.RollbackRecovery(context.Background(), record); err != nil {
		t.Fatalf("RollbackRecovery() error = %v", err)
	}
}

func TestIntakeRecoveryPaginationCoversMixedStates(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	want := make([]string, 0, 150)
	for index := 0; index < 150; index++ {
		key := fmt.Sprintf("%064x", index+1000)
		reservation := intake.Reservation{
			StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
			OriginalFilename: fmt.Sprintf("page-%03d.txt", index), DeclaredMIME: "text/plain", ExpectedSize: 3,
		}
		if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
			t.Fatalf("Reserve(%d) error = %v", index, err)
		}
		switch {
		case index%31 == 0:
			if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
				t.Fatal(err)
			}
			identity := fmt.Sprintf("%048x", index+1)
			if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
				t.Fatal(err)
			}
			result := intake.Result{StorageKey: key, ArtifactIdentity: identity, OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: reservation.OriginalFilename, MIME: reservation.DeclaredMIME, Size: reservation.ExpectedSize, SHA256: strings.Repeat("a", 64), Durability: intake.DurabilityFileAndDirectorySynced}
			event := intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Size: result.Size, SHA256: result.SHA256}
			if _, err := store.CommitWithAudit(context.Background(), result, event); err != nil {
				t.Fatal(err)
			}
			want = append(want, key)
		case index%17 == 0:
			failure := intake.Failure{StorageKey: key, OwnerID: bound.OwnerID(), Principal: bound, Reason: "request_failed"}
			event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Reason: failure.Reason}
			if err := store.Fail(context.Background(), failure, event); err != nil {
				t.Fatal(err)
			}
		case index%11 == 0:
			if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
				t.Fatal(err)
			}
			failure := intake.Failure{StorageKey: key, OwnerID: bound.OwnerID(), Principal: bound, Reason: "request_failed", ArtifactExpected: true, CleanupPending: true}
			event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Reason: failure.Reason}
			if err := store.Fail(context.Background(), failure, event); err != nil {
				t.Fatal(err)
			}
			want = append(want, key)
		default:
			want = append(want, key)
		}
	}

	got := make([]string, 0, len(want))
	query := intake.RecoveryQuery{IncludeStaged: true}
	for {
		records, err := store.ListRecovery(context.Background(), query)
		if err != nil {
			t.Fatalf("ListRecovery(after %q) error = %v", query.AfterStorageKey, err)
		}
		for _, record := range records {
			got = append(got, record.StorageKey)
		}
		if len(records) < intake.RecoveryBatchSize {
			break
		}
		query.AfterStorageKey = records[len(records)-1].StorageKey
	}
	match := len(got) == len(want)
	for index := 0; match && index < len(got); index++ {
		match = got[index] == want[index]
	}
	if !match {
		t.Fatalf("paginated recovery keys = %d, want %d; first mismatch in mixed-state ordering", len(got), len(want))
	}
	if len(got) <= intake.RecoveryBatchSize {
		t.Fatalf("paginated recovery returned %d records; test did not cross batch boundary", len(got))
	}
}

func TestIntakeReservationAuditRollsBackAtomically(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_upload_reserved BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'upload.reserved' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	reservation := intake.Reservation{
		StorageKey: strings.Repeat("9", 64), ArtifactID: strings.Repeat("8", 64), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "atomic.txt", DeclaredMIME: "text/plain", ExpectedSize: 3,
	}
	if err := environment.manager.IntakeStore().Reserve(context.Background(), reservation, reservationAudit(reservation)); err == nil {
		t.Fatal("Reserve() unexpectedly succeeded")
	}
	var intakes, quotas int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_upload_intakes WHERE storage_key = ?`, reservation.StorageKey).Scan(&intakes); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_quota_reservations`).Scan(&quotas); err != nil {
		t.Fatal(err)
	}
	if intakes != 0 || quotas != 0 {
		t.Fatalf("audit failure left intakes=%d quotas=%d", intakes, quotas)
	}
}

func newIntakeService(t *testing.T, environment testEnvironment) *intake.Service {
	t.Helper()
	root, err := os.MkdirTemp("", "authn-intake-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	capacity := intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30, TempBytes: 0}, nil
	})
	service, err := intake.New(root, environment.manager.IntakeStore(), capacity, environment.manager.IntakeAudit(), &intakeSequenceReader{}, intake.Options{})
	if err != nil {
		t.Fatalf("intake.New() error = %v", err)
	}
	t.Cleanup(func() { _ = service.Close() })
	return service
}

func reservationAudit(reservation intake.Reservation) intake.AuditEvent {
	return intake.AuditEvent{Action: intake.AuditReserved, OwnerID: reservation.OwnerID, Principal: reservation.Principal, StorageKey: reservation.StorageKey, Size: reservation.ExpectedSize}
}

func intakeArtifactID(storageKey string) string {
	digest := sha256.Sum256([]byte("artifact:" + storageKey))
	return hex.EncodeToString(digest[:])
}

const panicCommitValue = "simulated commit crash"

type panicCommitStore struct{ intake.Store }

func (*panicCommitStore) CommitWithAudit(context.Context, intake.Result, intake.AuditEvent) (int64, error) {
	panic(panicCommitValue)
}

type intakeSequenceReader struct {
	mu   sync.Mutex
	next byte
}

func (reader *intakeSequenceReader) Read(value []byte) (int, error) {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	for index := range value {
		value[index] = reader.next
	}
	reader.next++
	return len(value), nil
}

type randReader struct{}

func (randReader) Read(value []byte) (int, error) {
	for index := range value {
		value[index] = byte(index + 1)
	}
	return len(value), nil
}
