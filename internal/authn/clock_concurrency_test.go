package authn

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"go-file/internal/migrate"
	"go-file/internal/password"
)

func TestClockSkewAndTerminalSessionExpiry(t *testing.T) {
	environment := newTestEnvironment(t, 8)
	bootstrapAdmin(t, environment)
	credentials := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	created := credentials.Session.CreatedAt
	for _, seconds := range []int{-59, -60} {
		environment.clock.Set(created.Add(time.Duration(seconds) * time.Second))
		if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); err != nil {
			t.Fatalf("session clock %ds error = %v", seconds, err)
		}
	}
	environment.clock.Set(created.Add(-61 * time.Second))
	if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("session clock -61s error = %v", err)
	}
	environment.clock.Set(credentials.Session.IdleExpiresAt.Add(59 * time.Second))
	if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("session expiry +59s error = %v", err)
	}
	environment.clock.Set(credentials.Session.IdleExpiresAt.Add(60 * time.Second))
	if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("session expiry +60s error = %v", err)
	}
	environment.clock.Set(credentials.Session.IdleExpiresAt.Add(61 * time.Second))
	if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("session expiry +61s error = %v", err)
	}
	var revoked int64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m1_sessions WHERE id = ?`, credentials.Session.SessionID).Scan(&revoked); err != nil || revoked == 0 {
		t.Fatalf("terminal session revoked_at = %d, %v", revoked, err)
	}
	environment.clock.Set(credentials.Session.IdleExpiresAt.Add(-time.Second))
	if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("rewound expired session error = %v", err)
	}
}

func TestClockSkewAndTerminalTokenExpiry(t *testing.T) {
	environment := newTestEnvironment(t, 8)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	created := environment.clock.Now()
	expires := created.Add(5 * time.Minute)
	token := createToken(t, environment, session.Session.Actor, "short", []Scope{ScopeUpload}, &expires)
	for _, seconds := range []int{-59, -60} {
		environment.clock.Set(created.Add(time.Duration(seconds) * time.Second))
		if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
			t.Fatalf("token clock %ds error = %v", seconds, err)
		}
	}
	environment.clock.Set(created.Add(-61 * time.Second))
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("token clock -61s error = %v", err)
	}
	for _, seconds := range []int{59, 60} {
		environment.clock.Set(expires.Add(time.Duration(seconds) * time.Second))
		if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
			t.Fatalf("token expiry +%ds error = %v", seconds, err)
		}
	}
	environment.clock.Set(expires.Add(61 * time.Second))
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("token expiry +61s error = %v", err)
	}
	var revoked int64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m1_api_tokens WHERE id = ?`, token.Metadata.ID).Scan(&revoked); err != nil || revoked == 0 {
		t.Fatalf("terminal token revoked_at = %d, %v", revoked, err)
	}
	environment.clock.Set(expires.Add(-time.Second))
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("rewound expired token error = %v", err)
	}
}

func TestConcurrentSessionLastSeenCASAndRevoke(t *testing.T) {
	environment := newTestEnvironment(t, 120)
	bootstrapAdmin(t, environment)
	credentials := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	environment.clock.Set(credentials.Session.CreatedAt.Add(2 * time.Minute))
	second := secondManager(t, environment)
	runConcurrent(t, 100, func(index int) error {
		manager := environment.manager
		if index%2 == 1 {
			manager = second
		}
		_, err := manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb))
		return err
	})

	start := make(chan struct{})
	errorsChannel := make(chan error, 101)
	var wait sync.WaitGroup
	for i := 0; i < 100; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			manager := environment.manager
			if index%2 == 1 {
				manager = second
			}
			_, err := manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb))
			if err != nil && !errors.Is(err, ErrUnauthenticated) {
				errorsChannel <- err
			}
		}(i)
	}
	wait.Add(1)
	go func() {
		defer wait.Done()
		<-start
		errorsChannel <- environment.manager.Logout(context.Background(), credentials.Session.Actor, requestAudit(SourceWeb))
	}()
	close(start)
	wait.Wait()
	close(errorsChannel)
	for err := range errorsChannel {
		if err != nil {
			t.Fatalf("concurrent session/revoke error = %v", err)
		}
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("post-logout AuthenticateSession() error = %v", err)
	}
}

func TestConcurrentTokenLastUsedCASAndRevoke(t *testing.T) {
	environment := newTestEnvironment(t, 120)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "concurrent", []Scope{ScopeUpload}, nil)
	environment.clock.Set(environment.clock.Now().Add(2 * time.Minute))
	second := secondManager(t, environment)
	runConcurrent(t, 100, func(index int) error {
		manager := environment.manager
		if index%2 == 1 {
			manager = second
		}
		_, err := manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload)
		return err
	})

	start := make(chan struct{})
	errorsChannel := make(chan error, 101)
	var wait sync.WaitGroup
	for i := 0; i < 100; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			manager := environment.manager
			if index%2 == 1 {
				manager = second
			}
			_, err := manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload)
			if err != nil && !errors.Is(err, ErrUnauthenticated) {
				errorsChannel <- err
			}
		}(i)
	}
	wait.Add(1)
	go func() {
		defer wait.Done()
		<-start
		errorsChannel <- environment.manager.RevokeToken(context.Background(), session.Session.Actor, token.Metadata.ID, requestAudit(SourceWeb))
	}()
	close(start)
	wait.Wait()
	close(errorsChannel)
	for err := range errorsChannel {
		if err != nil {
			t.Fatalf("concurrent token/revoke error = %v", err)
		}
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("post-revoke AuthenticateToken() error = %v", err)
	}
}

func runConcurrent(t *testing.T, count int, operation func(int) error) {
	t.Helper()
	start := make(chan struct{})
	errorsChannel := make(chan error, count)
	var wait sync.WaitGroup
	for i := 0; i < count; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			if err := operation(index); err != nil {
				errorsChannel <- err
			}
		}(i)
	}
	close(start)
	wait.Wait()
	close(errorsChannel)
	for err := range errorsChannel {
		t.Fatalf("concurrent operation error = %v", err)
	}
}

func secondManager(t *testing.T, environment testEnvironment) *Manager {
	t.Helper()
	db, err := sql.Open("sqlite3", environment.dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(120)
	t.Cleanup(func() { _ = db.Close() })
	hasher, err := password.New(password.Options{MaxConcurrency: 32, Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := New(Options{DB: db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader, PasswordHasher: hasher, Keys: environment.keys, ShareHMACKey: environment.shareKey, BootstrapSecret: environment.secret})
	if err != nil {
		t.Fatal(err)
	}
	return manager
}
