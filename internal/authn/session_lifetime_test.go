package authn

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"testing"
	"time"

	"go-file/internal/migrate"
	"go-file/internal/password"
)

func TestSessionLifetimeOptionsDefaultAndBounds(t *testing.T) {
	tests := []struct {
		name         string
		idle         time.Duration
		absolute     time.Duration
		wantIdle     time.Duration
		wantAbsolute time.Duration
		wantError    bool
	}{
		{name: "defaults", wantIdle: SessionIdleLifetime, wantAbsolute: SessionAbsoluteLifetime},
		{name: "minimum", idle: time.Second, absolute: time.Second, wantIdle: time.Second, wantAbsolute: time.Second},
		{name: "custom", idle: 5 * time.Minute, absolute: 2 * time.Hour, wantIdle: 5 * time.Minute, wantAbsolute: 2 * time.Hour},
		{name: "idle omitted", absolute: time.Hour, wantIdle: SessionIdleLifetime, wantAbsolute: time.Hour},
		{name: "absolute omitted", idle: 5 * time.Minute, wantIdle: 5 * time.Minute, wantAbsolute: SessionAbsoluteLifetime},
		{name: "idle negative", idle: -time.Second, absolute: time.Hour, wantError: true},
		{name: "absolute negative", idle: time.Second, absolute: -time.Second, wantError: true},
		{name: "idle above maximum", idle: SessionIdleLifetime + time.Second, absolute: SessionAbsoluteLifetime, wantError: true},
		{name: "absolute above maximum", idle: time.Minute, absolute: SessionAbsoluteLifetime + time.Second, wantError: true},
		{name: "idle above absolute", idle: 2 * time.Minute, absolute: time.Minute, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			idle, absolute, err := validatedSessionLifetimes(test.idle, test.absolute)
			if (err != nil) != test.wantError {
				t.Fatalf("validatedSessionLifetimes() error = %v, wantError %v", err, test.wantError)
			}
			if test.wantError {
				if !errors.Is(err, ErrInvalidOptions) {
					t.Fatalf("error = %v, want ErrInvalidOptions", err)
				}
				return
			}
			if idle != test.wantIdle || absolute != test.wantAbsolute {
				t.Fatalf("lifetimes = %v/%v, want %v/%v", idle, absolute, test.wantIdle, test.wantAbsolute)
			}
		})
	}
}

func TestConfiguredSessionLifetimesAreApplied(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	manager := managerWithSessionLifetimes(t, environment, 5*time.Minute, 2*time.Hour)
	credentials := loginWithManager(t, manager, "admin", testPassword)

	if got := credentials.Session.IdleExpiresAt.Sub(credentials.Session.CreatedAt); got != 5*time.Minute {
		t.Fatalf("idle lifetime = %v, want 5m", got)
	}
	if got := credentials.Session.AbsoluteExpiresAt.Sub(credentials.Session.CreatedAt); got != 2*time.Hour {
		t.Fatalf("absolute lifetime = %v, want 2h", got)
	}
	if !credentials.Cookie.Expires.Equal(credentials.Session.AbsoluteExpiresAt) || credentials.Cookie.MaxAge != int((2*time.Hour)/time.Second) {
		t.Fatalf("cookie deadline = %v/%d, session absolute = %v", credentials.Cookie.Expires, credentials.Cookie.MaxAge, credentials.Session.AbsoluteExpiresAt)
	}
}

func TestSessionTimeoutTighteningAppliesAfterRestart(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	credentials := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	restarted := managerWithSessionLifetimes(t, environment, 5*time.Minute, 2*time.Hour)

	environment.clock.Set(credentials.Session.CreatedAt.Add(5*time.Minute + ClockSkew + time.Second))
	if _, err := restarted.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateSession() error = %v, want ErrUnauthenticated", err)
	}
	var revoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m1_sessions WHERE id = ?`, credentials.Session.SessionID).Scan(&revoked); err != nil || !revoked.Valid {
		t.Fatalf("tightened session revoked_at = %v, %v", revoked, err)
	}
}

func TestSessionTimeoutTighteningRejectsExistingActor(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	credentials := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	restarted := managerWithSessionLifetimes(t, environment, 5*time.Minute, 2*time.Hour)
	environment.clock.Set(credentials.Session.CreatedAt.Add(5*time.Minute + ClockSkew + time.Second))

	actor := credentials.Session.Actor
	actor.manager = restarted
	actor.proof = restarted.newActor(actorSession, actor.credentialID, actor.userID, actor.lookup, actor.credentialMAC, requestAudit(SourceWeb), actor.browserOrigin).proof
	if _, err := restarted.BindActor(context.Background(), actor, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("BindActor() error = %v, want ErrUnauthenticated", err)
	}
	var revoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m1_sessions WHERE id = ?`, credentials.Session.SessionID).Scan(&revoked); err != nil || !revoked.Valid {
		t.Fatalf("tightened actor session revoked_at = %v, %v", revoked, err)
	}
}

func TestSessionTimeoutRelaxationDoesNotReviveExpiredSession(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	short := managerWithSessionLifetimes(t, environment, time.Minute, time.Hour)
	credentials := loginWithManager(t, short, "admin", testPassword)
	environment.clock.Set(credentials.Session.CreatedAt.Add(time.Minute + ClockSkew + time.Second))
	if _, err := short.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("short AuthenticateSession() error = %v", err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("relaxed AuthenticateSession() error = %v, want terminal denial", err)
	}
}

func TestDormantSessionDoesNotReviveAfterPolicyRelaxation(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	credentials := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	managerWithSessionLifetimes(t, environment, time.Minute, time.Hour)
	relaxed := managerWithSessionLifetimes(t, environment, SessionIdleLifetime, SessionAbsoluteLifetime)

	environment.clock.Set(credentials.Session.CreatedAt.Add(time.Minute + ClockSkew + time.Second))
	if _, err := relaxed.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("relaxed AuthenticateSession() error = %v, want dormant session denial", err)
	}
}

func TestSessionRotationPreservesConfiguredAbsoluteDeadline(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	manager := managerWithSessionLifetimes(t, environment, 10*time.Minute, time.Hour)
	credentials := loginWithManager(t, manager, "admin", testPassword)
	environment.clock.Set(credentials.Session.CreatedAt.Add(2 * time.Minute))

	rotated, err := manager.RotateSession(context.Background(), credentials.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("RotateSession() error = %v", err)
	}
	if !rotated.Session.CreatedAt.Equal(credentials.Session.CreatedAt) || !rotated.Session.AbsoluteExpiresAt.Equal(credentials.Session.AbsoluteExpiresAt) {
		t.Fatalf("rotated created/absolute = %v/%v, want %v/%v", rotated.Session.CreatedAt, rotated.Session.AbsoluteExpiresAt, credentials.Session.CreatedAt, credentials.Session.AbsoluteExpiresAt)
	}
	if !rotated.Cookie.Expires.Equal(credentials.Session.AbsoluteExpiresAt) {
		t.Fatalf("rotated cookie expires = %v, want %v", rotated.Cookie.Expires, credentials.Session.AbsoluteExpiresAt)
	}
}

func TestSessionLifetimeHistoryIsIndependentOfCurrentPolicy(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	idle, absolute := time.Minute, time.Hour
	manager := managerWithSessionLifetimes(t, environment, idle, absolute)
	credentials := loginWithManager(t, manager, "admin", testPassword)
	environment.clock.Set(credentials.Session.CreatedAt.Add(idle / 2))
	if _, err := manager.AuthenticateSession(context.Background(), credentials.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("AuthenticateSession() error = %v", err)
	}

	options := maintenanceOptions(environment)
	options.SessionIdle, options.SessionAbsolute = idle, absolute
	maintenance, err := NewMaintenance(options)
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(configured lifetimes) error = %v", err)
	}

	defaults, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer defaults.Close()
	if _, err := defaults.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(default lifetimes) error = %v", err)
	}

	tightened := managerWithSessionLifetimes(t, environment, 30*time.Second, absolute)
	if _, err := tightened.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(tightened lifetime after use) error = %v", err)
	}
}

func managerWithSessionLifetimes(t *testing.T, environment testEnvironment, idle, absolute time.Duration) *Manager {
	t.Helper()
	db, err := sql.Open("sqlite3", environment.dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(4)
	t.Cleanup(func() { _ = db.Close() })
	hasher, err := password.New(password.Options{MaxConcurrency: 4, Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := New(Options{
		DB: db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader,
		PasswordHasher: hasher, Keys: environment.keys, ShareHMACKey: environment.shareKey, BootstrapSecret: environment.secret,
		SessionIdle: idle, SessionAbsolute: absolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func loginWithManager(t *testing.T, manager *Manager, username string, passwordValue []byte) SessionCredentials {
	t.Helper()
	metadata := requestAudit(SourceWeb)
	preauth, err := manager.BeginLogin(context.Background(), metadata)
	if err != nil {
		t.Fatalf("BeginLogin() error = %v", err)
	}
	credentials, err := manager.Login(context.Background(), LoginRequest{
		Username: username, Password: passwordValue, PreAuthCookie: preauth.Cookie.Value,
		PreAuthCSRF: preauth.CSRFToken, Audit: metadata,
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	return credentials
}
