package authn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestBeginLoginPreAuthCapacityAndExpiryCleanup(t *testing.T) {
	environment := newTestEnvironment(t, 8)
	bootstrapAdmin(t, environment)
	authenticated := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)

	now := environment.clock.Now()
	insertAnonymousSessions(t, environment.manager, MaxOutstandingPreAuthSessions)
	auditEvents := tableRowCount(t, environment.db, "m1_audit_events")
	if _, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb)); !errors.Is(err, ErrPreAuthCapacity) {
		t.Fatalf("BeginLogin() at capacity error = %v, want ErrPreAuthCapacity", err)
	}
	if got := anonymousSessionCount(t, environment.db); got != MaxOutstandingPreAuthSessions {
		t.Fatalf("anonymous sessions after rejected insertion = %d, want %d", got, MaxOutstandingPreAuthSessions)
	}
	assertSessionExists(t, environment.db, authenticated.Session.SessionID)

	// Expiration is terminal only after the full skew allowance.
	environment.clock.Set(now.Add(PreAuthLifetime + ClockSkew))
	if _, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb)); !errors.Is(err, ErrPreAuthCapacity) {
		t.Fatalf("BeginLogin() at expiry skew boundary error = %v, want ErrPreAuthCapacity", err)
	}
	environment.clock.Set(now.Add(PreAuthLifetime + ClockSkew + time.Microsecond))
	if _, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb)); err != nil {
		t.Fatalf("BeginLogin() after terminal expiry error = %v", err)
	}
	if got := anonymousSessionCount(t, environment.db); got != 1 {
		t.Fatalf("anonymous sessions after expiry cleanup = %d, want 1", got)
	}
	assertSessionExists(t, environment.db, authenticated.Session.SessionID)
	if got := tableRowCount(t, environment.db, "m1_audit_events"); got != auditEvents {
		t.Fatalf("audit event count after preauth cleanup = %d, want unchanged %d", got, auditEvents)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() after preauth cleanup error = %v", err)
	}
	var preAuthEvents int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'preauth'`).Scan(&preAuthEvents); err != nil || preAuthEvents != 0 {
		t.Fatalf("durable preauth event count = %d, %v; want 0", preAuthEvents, err)
	}
}

func TestUnauditedPreAuthRowsAuthenticateAllAuthorizationInputs(t *testing.T) {
	tests := []struct {
		name      string
		statement string
		value     interface{}
	}{
		{name: "created time", statement: `UPDATE m1_sessions SET created_at = created_at + 1 WHERE id = ?`},
		{name: "expiry", statement: `UPDATE m1_sessions SET absolute_expires_at = absolute_expires_at + 1 WHERE id = ?`},
		{name: "epoch", statement: `UPDATE m1_sessions SET global_epoch = global_epoch + 1 WHERE id = ?`},
		{name: "auth version", statement: `UPDATE m1_sessions SET auth_version = auth_version + 1 WHERE id = ?`},
		{name: "session HMAC", statement: `UPDATE m1_sessions SET secret_hmac = ? WHERE id = ?`, value: bytes.Repeat([]byte{0x91}, sha256.Size)},
		{name: "CSRF HMAC", statement: `UPDATE m1_sessions SET csrf_hmac = ? WHERE id = ?`, value: bytes.Repeat([]byte{0x92}, sha256.Size)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 3)
			bootstrapAdmin(t, environment)
			before := tableRowCount(t, environment.db, "m1_audit_events")
			preauth, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}
			if got := tableRowCount(t, environment.db, "m1_audit_events"); got != before {
				t.Fatalf("BeginLogin changed audit event count from %d to %d", before, got)
			}
			arguments := []interface{}{preauth.Session.SessionID}
			if test.value != nil {
				arguments = []interface{}{test.value, preauth.Session.SessionID}
			}
			if _, err := environment.db.Exec(test.statement, arguments...); err != nil {
				t.Fatal(err)
			}
			if err := environment.manager.VerifyPreAuthCSRF(context.Background(), preauth.Cookie.Value, preauth.CSRFToken); !errors.Is(err, ErrCSRF) {
				t.Fatalf("VerifyPreAuthCSRF(tampered row) error = %v, want ErrCSRF", err)
			}
			_, err = environment.manager.Login(context.Background(), LoginRequest{
				Username: "admin", Password: testPassword, PreAuthCookie: preauth.Cookie.Value,
				PreAuthCSRF: preauth.CSRFToken, Audit: requestAudit(SourceWeb),
			})
			if !errors.Is(err, ErrCSRF) {
				t.Fatalf("Login(tampered preauth row) error = %v, want ErrCSRF", err)
			}
			if got := tableRowCount(t, environment.db, "m1_audit_events"); got != before {
				t.Fatalf("tampered preauth changed audit event count from %d to %d", before, got)
			}
		})
	}
}

func TestBeginLoginReclaimsRevokedPreAuthButNotAuthenticatedHistory(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	user, userPassword := addUser(t, environment, "history", "user")
	metadata := requestAudit(SourceWeb)
	preauth, err := environment.manager.BeginLogin(context.Background(), metadata)
	if err != nil {
		t.Fatal(err)
	}
	authenticated, err := environment.manager.Login(context.Background(), LoginRequest{Username: "admin", Password: testPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.Login(context.Background(), LoginRequest{Username: "admin", Password: testPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata}); !errors.Is(err, ErrCSRF) {
		t.Fatalf("replayed preauth error = %v, want ErrCSRF", err)
	}

	if err := environment.manager.Logout(context.Background(), authenticated.Session.Actor, metadata); err != nil {
		t.Fatal(err)
	}
	orphaned := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
	if _, err := environment.db.Exec(`DELETE FROM m1_users WHERE id = ?`, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.BeginLogin(context.Background(), metadata); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_sessions WHERE id = ?`, preauth.Session.SessionID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("consumed preauth row count = %d, error = %v; want 0", count, err)
	}
	assertSessionExists(t, environment.db, authenticated.Session.SessionID)
	assertSessionExists(t, environment.db, orphaned.Session.SessionID)
	if _, err := environment.manager.Login(context.Background(), LoginRequest{Username: "admin", Password: testPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata}); !errors.Is(err, ErrCSRF) {
		t.Fatalf("replayed reclaimed preauth error = %v, want ErrCSRF", err)
	}
}

func TestBeginLoginConcurrentManagersCannotExceedCapacity(t *testing.T) {
	environment := newTestEnvironment(t, 32)
	bootstrapAdmin(t, environment)
	insertAnonymousSessions(t, environment.manager, MaxOutstandingPreAuthSessions-1)
	second := secondManager(t, environment)

	const callers = 32
	start := make(chan struct{})
	results := make(chan error, callers)
	var wait sync.WaitGroup
	for index := 0; index < callers; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			manager := environment.manager
			if index%2 != 0 {
				manager = second
			}
			_, err := manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
			results <- err
		}(index)
	}
	close(start)
	wait.Wait()
	close(results)

	successes := 0
	capacityErrors := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrPreAuthCapacity):
			capacityErrors++
		default:
			t.Errorf("concurrent BeginLogin() error = %v", err)
		}
	}
	if successes != 1 || capacityErrors != callers-1 {
		t.Fatalf("concurrent results: successes=%d capacity_errors=%d", successes, capacityErrors)
	}
	if got := anonymousSessionCount(t, environment.db); got != MaxOutstandingPreAuthSessions {
		t.Fatalf("anonymous sessions after concurrent calls = %d, want %d", got, MaxOutstandingPreAuthSessions)
	}
}

func TestBeginLoginCapacitySurvivesManagerRestart(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	now := environment.clock.Now()
	insertAnonymousSessions(t, environment.manager, MaxOutstandingPreAuthSessions)
	restarted := secondManager(t, environment)

	if _, err := restarted.BeginLogin(context.Background(), requestAudit(SourceWeb)); !errors.Is(err, ErrPreAuthCapacity) {
		t.Fatalf("restarted BeginLogin() at capacity error = %v, want ErrPreAuthCapacity", err)
	}
	environment.clock.Set(now.Add(PreAuthLifetime + ClockSkew + time.Microsecond))
	if _, err := restarted.BeginLogin(context.Background(), requestAudit(SourceWeb)); err != nil {
		t.Fatalf("restarted BeginLogin() cleanup error = %v", err)
	}
	if got := anonymousSessionCount(t, environment.db); got != 1 {
		t.Fatalf("anonymous sessions after restarted cleanup = %d, want 1", got)
	}
}

func insertAnonymousSessions(t *testing.T, manager *Manager, count int) {
	t.Helper()
	for index := 0; index < count; index++ {
		if _, err := manager.BeginLogin(context.Background(), requestAudit(SourceWeb)); err != nil {
			t.Fatalf("BeginLogin(seed %d) error = %v", index, err)
		}
	}
}

func anonymousSessionCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_sessions WHERE user_id IS NULL`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func tableRowCount(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func assertSessionExists(t *testing.T, db *sql.DB, sessionID int64) {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_sessions WHERE id = ?`, sessionID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("session %d count = %d, error = %v; want 1", sessionID, count, err)
	}
}
