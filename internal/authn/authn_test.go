package authn

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/httpsecurity"
	"go-file/internal/migrate"
	"go-file/internal/password"

	"github.com/go-sql-driver/mysql"
	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

var testPassword = []byte("correct horse battery staple")

type lockedClock struct {
	mu  sync.Mutex
	now time.Time
}

func (clock *lockedClock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()
	return clock.now
}

func (clock *lockedClock) Set(value time.Time) {
	clock.mu.Lock()
	clock.now = value
	clock.mu.Unlock()
}

type testEnvironment struct {
	db       *sql.DB
	dsn      string
	manager  *Manager
	clock    *lockedClock
	keys     KeySet
	shareKey []byte
	secret   []byte
}

func newTestEnvironment(t *testing.T, connections int) testEnvironment {
	return newTestEnvironmentAtVersion(t, connections, 6)
}

func newP1TestEnvironment(t *testing.T, connections int) testEnvironment {
	return newTestEnvironmentAtVersion(t, connections, 7)
}

func newTestEnvironmentAtVersion(t *testing.T, connections, version int) testEnvironment {
	t.Helper()
	name := strings.NewReplacer("/", "-", " ", "-").Replace(t.Name())
	dsn := fmt.Sprintf("file:authn-review-%s-v%d?mode=memory&cache=shared&_foreign_keys=on&_busy_timeout=10000", name, version)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(connections)
	t.Cleanup(func() { _ = db.Close() })
	applyTestMigrationPrefix(t, db, version)
	hasher, err := password.New(password.Options{MaxConcurrency: 32, Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	clock := &lockedClock{now: time.Date(2026, 7, 26, 12, 0, 0, 123456000, time.UTC)}
	keys := KeySet{
		Sessions: HMACKey{ID: "session-2026", Material: bytes.Repeat([]byte{0x11}, 32)},
		Tokens:   HMACKey{ID: "token-2026", Material: bytes.Repeat([]byte{0x22}, 32)},
		Audit:    HMACKey{ID: "audit-2026", Material: bytes.Repeat([]byte{0x33}, 32)},
		CSRF:     HMACKey{ID: "csrf-2026", Material: bytes.Repeat([]byte{0x44}, 32)},
	}
	shareKey := bytes.Repeat([]byte{0x66}, 32)
	secret := bytes.Repeat([]byte{0x5a}, 32)
	manager, err := New(Options{DB: db, Dialect: migrate.SQLite, Clock: clock.Now, Random: rand.Reader, PasswordHasher: hasher, Keys: keys, ShareHMACKey: shareKey, BootstrapSecret: secret})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return testEnvironment{db: db, dsn: dsn, manager: manager, clock: clock, keys: keys, shareKey: shareKey, secret: secret}
}

func applyTestMigrationPrefix(t *testing.T, db *sql.DB, version int) {
	t.Helper()
	catalog := migrate.Catalog()
	if version < 1 || version > len(catalog) {
		t.Fatalf("invalid test migration version %d", version)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (
    version INTEGER NOT NULL PRIMARY KEY,
    name TEXT NOT NULL,
    checksum TEXT NOT NULL,
    dirty INTEGER NOT NULL CHECK (dirty IN (0, 1)),
    applied_at INTEGER NOT NULL
)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migration_lock (id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migration_lock (id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	for _, migration := range catalog[:version] {
		statements, err := migration.Statements(migrate.SQLite)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("apply test migration %d: %v", migration.Version(), err)
			}
		}
		checksum, err := migration.Checksum(migrate.SQLite)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 0, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
			t.Fatal(err)
		}
	}
}

func requestAudit(source Source) AuditMetadata {
	return AuditMetadata{RequestID: "0123456789abcdef0123456789abcdef", Source: source}
}

func maintenanceOptions(environment testEnvironment) MaintenanceOptions {
	return MaintenanceOptions{DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Keys: environment.keys, ShareHMACKey: environment.shareKey, Random: rand.Reader, PasswordHasher: environment.manager.password}
}

func bootstrapAdmin(t *testing.T, environment testEnvironment) User {
	t.Helper()
	user, err := environment.manager.BootstrapConsole(context.Background(), BootstrapRequest{Username: "admin", Password: testPassword, Audit: requestAudit(SourceCLI)})
	if err != nil {
		t.Fatalf("BootstrapConsole() error = %v", err)
	}
	return user
}

func beginAndLogin(t *testing.T, environment testEnvironment, username string, passwordValue []byte, source Source) SessionCredentials {
	t.Helper()
	metadata := requestAudit(source)
	preauth, err := environment.manager.BeginLogin(context.Background(), metadata)
	if err != nil {
		t.Fatalf("BeginLogin() error = %v", err)
	}
	credentials, err := environment.manager.Login(context.Background(), LoginRequest{Username: username, Password: passwordValue, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	return credentials
}

func TestBrowserSessionsAreCryptographicallyBoundToOrigin(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	metadata := requestAudit(SourceWeb)
	first := BrowserBinding{Origin: "https://first.example"}
	second := BrowserBinding{Origin: "https://second.example"}

	preauth, err := environment.manager.BeginLogin(context.Background(), metadata, first)
	if err != nil {
		t.Fatal(err)
	}
	if preauth.Credential == "" || preauth.ExpiresAt.IsZero() || preauth.Credential != preauth.Cookie.Value {
		t.Fatalf("transport-neutral credentials = %#v", preauth)
	}
	wrong := LoginRequest{
		Username: "admin", Password: testPassword, PreAuthCookie: preauth.Credential,
		PreAuthCSRF: preauth.CSRFToken, Binding: second, Audit: metadata,
	}
	if _, err := environment.manager.Login(context.Background(), wrong); !errors.Is(err, ErrCSRF) {
		t.Fatalf("cross-origin preauth Login() error = %v", err)
	}

	credentials, err := environment.manager.Login(context.Background(), LoginRequest{
		Username: "admin", Password: testPassword, PreAuthCookie: preauth.Credential,
		PreAuthCSRF: preauth.CSRFToken, Binding: first, Audit: metadata,
	})
	if err != nil {
		t.Fatalf("same-origin Login() error = %v", err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), credentials.Credential, metadata, second); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("cross-origin AuthenticateSession() error = %v", err)
	}
	principal, err := environment.manager.AuthenticateSession(context.Background(), credentials.Credential, metadata, first)
	if err != nil {
		t.Fatalf("same-origin AuthenticateSession() error = %v", err)
	}
	if err := environment.manager.VerifyCSRF(context.Background(), principal.Actor, credentials.CSRFToken, second); !errors.Is(err, ErrCSRF) {
		t.Fatalf("cross-origin VerifyCSRF() error = %v", err)
	}
	if err := environment.manager.VerifyCSRF(context.Background(), principal.Actor, credentials.CSRFToken, first); err != nil {
		t.Fatalf("same-origin VerifyCSRF() error = %v", err)
	}
}

func addUser(t *testing.T, environment testEnvironment, username, role string) (User, []byte) {
	t.Helper()
	value := []byte(username + " secure password")
	adminSession := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	user, err := environment.manager.CreateUser(context.Background(), adminSession.Session.Actor, CreateUserRequest{Username: username, Password: value, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatalf("CreateUser(%q) error = %v", username, err)
	}
	if role == RoleAdmin {
		if _, err := environment.manager.SetUserRole(context.Background(), adminSession.Session.Actor, SetUserRoleRequest{UserID: user.ID, Role: RoleAdmin, Audit: requestAudit(SourceWeb)}); err != nil {
			t.Fatalf("SetUserRole(%q) error = %v", username, err)
		}
		user.Role = RoleAdmin
		user.AuthVersion++
		user.UpdatedAt = environment.clock.Now()
	} else if role != RoleUser {
		t.Fatalf("unsupported test user role %q", role)
	}
	return user, value
}

func createToken(t *testing.T, environment testEnvironment, actor Actor, name string, scopes []Scope, expiry *time.Time) TokenCredentials {
	t.Helper()
	expiresAt := environment.clock.Now().Add(time.Hour)
	if expiry != nil {
		expiresAt = *expiry
	}
	credentials, err := environment.manager.CreateToken(context.Background(), actor, CreateTokenRequest{Name: name, Scopes: scopes, ExpiresAt: expiresAt, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatalf("CreateToken() error = %v", err)
	}
	return credentials
}

func authenticateToken(t *testing.T, environment testEnvironment, raw string, scopes ...Scope) TokenPrincipal {
	t.Helper()
	principal, err := environment.manager.AuthenticateToken(context.Background(), raw, requestAudit(SourceAPI), scopes...)
	if err != nil {
		t.Fatalf("AuthenticateToken() error = %v", err)
	}
	return principal
}

func TestBootstrapConsoleNetworkConcurrencyAndRestart(t *testing.T) {
	t.Run("network always requires configured exact secret", func(t *testing.T) {
		environment := newTestEnvironment(t, 2)
		request := BootstrapNetworkRequest{BootstrapRequest: BootstrapRequest{Username: "admin", Password: testPassword, Audit: requestAudit(SourceWeb)}}
		if _, err := environment.manager.BootstrapNetwork(context.Background(), request); !errors.Is(err, ErrBootstrapDenied) {
			t.Fatalf("secretless network bootstrap error = %v", err)
		}
		request.Secret = bytes.Repeat([]byte{0x5b}, 32)
		if _, err := environment.manager.BootstrapNetwork(context.Background(), request); !errors.Is(err, ErrBootstrapDenied) {
			t.Fatalf("wrong-secret network bootstrap error = %v", err)
		}
		request.Secret = environment.secret
		user, err := environment.manager.BootstrapNetwork(context.Background(), request)
		if err != nil || user.Role != "admin" {
			t.Fatalf("BootstrapNetwork() = %+v, %v", user, err)
		}
		if _, err := environment.manager.BootstrapNetwork(context.Background(), request); !errors.Is(err, ErrAlreadyInstalled) {
			t.Fatalf("consumed network secret error = %v", err)
		}
	})

	t.Run("console is explicit and secretless", func(t *testing.T) {
		environment := newTestEnvironment(t, 1)
		if _, err := environment.manager.BootstrapConsole(context.Background(), BootstrapRequest{Username: "admin", Password: testPassword, Audit: requestAudit(SourceCLI)}); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("one concurrent winner", func(t *testing.T) {
		environment := newTestEnvironment(t, 8)
		const callers = 16
		start := make(chan struct{})
		results := make(chan error, callers)
		var wait sync.WaitGroup
		for i := 0; i < callers; i++ {
			wait.Add(1)
			go func(index int) {
				defer wait.Done()
				<-start
				_, err := environment.manager.BootstrapNetwork(context.Background(), BootstrapNetworkRequest{
					BootstrapRequest: BootstrapRequest{Username: fmt.Sprintf("admin%d", index), Password: testPassword, Audit: requestAudit(SourceWeb)},
					Secret:           environment.secret,
				})
				results <- err
			}(i)
		}
		close(start)
		wait.Wait()
		close(results)
		successes := 0
		for err := range results {
			if err == nil {
				successes++
			} else if !errors.Is(err, ErrAlreadyInstalled) {
				t.Errorf("loser error = %v", err)
			}
		}
		if successes != 1 {
			t.Fatalf("successes = %d, want 1", successes)
		}
	})

	t.Run("restart cannot reuse bootstrap", func(t *testing.T) {
		environment := newTestEnvironment(t, 2)
		bootstrapAdmin(t, environment)
		hasher, _ := password.New(password.Options{Rand: rand.Reader})
		restarted, err := New(Options{DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader, PasswordHasher: hasher, Keys: environment.keys, ShareHMACKey: environment.shareKey, BootstrapSecret: environment.secret})
		if err != nil {
			t.Fatal(err)
		}
		_, err = restarted.BootstrapNetwork(context.Background(), BootstrapNetworkRequest{BootstrapRequest: BootstrapRequest{Username: "other", Password: testPassword, Audit: requestAudit(SourceWeb)}, Secret: bytes.Repeat([]byte{0x01}, 32)})
		if !errors.Is(err, ErrAlreadyInstalled) {
			t.Fatalf("restart bootstrap error = %v", err)
		}
	})
}

func TestInstallationStatusIsReadOnlyAndVerifiesInstalledAudit(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	withoutSecret, err := New(Options{
		DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now,
		Random: rand.Reader, PasswordHasher: hasher, Keys: environment.keys, ShareHMACKey: environment.shareKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	if status, err := withoutSecret.InstallationStatus(context.Background()); err != nil || status.Installed || status.SetupAvailable {
		t.Fatalf("status without process bootstrap secret = %+v, %v", status, err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		status, err := environment.manager.InstallationStatus(context.Background())
		if err != nil || status.Installed || !status.SetupAvailable {
			t.Fatalf("preinstall status %d = %+v, %v", attempt, status, err)
		}
	}
	for _, table := range []string{"m1_install_state", "m1_audit_head", "m1_audit_events", "m1_users"} {
		var count int64
		if err := environment.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s rows after status = %d, %v", table, count, err)
		}
	}

	bootstrapAdmin(t, environment)
	status, err := environment.manager.InstallationStatus(context.Background())
	if err != nil || !status.Installed || status.SetupAvailable {
		t.Fatalf("installed status = %+v, %v", status, err)
	}
	var installedAt, updatedAt int64
	if err := environment.db.QueryRow(`SELECT installed_at, updated_at FROM m1_install_state WHERE id = 1`).Scan(&installedAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.InstallationStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	var installedAfter, updatedAfter int64
	if err := environment.db.QueryRow(`SELECT installed_at, updated_at FROM m1_install_state WHERE id = 1`).Scan(&installedAfter, &updatedAfter); err != nil {
		t.Fatal(err)
	}
	if installedAfter != installedAt || updatedAfter != updatedAt {
		t.Fatalf("status mutated install state: before=%d/%d after=%d/%d", installedAt, updatedAt, installedAfter, updatedAfter)
	}

	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE action = 'install.bootstrap'`); err != nil {
		t.Fatal(err)
	}
	if status, err := environment.manager.InstallationStatus(context.Background()); !errors.Is(err, ErrAuditIntegrity) || status.Installed {
		t.Fatalf("tampered installed status = %+v, %v; want ErrAuditIntegrity", status, err)
	}
}

func TestEnsureInstallStateAtomicallyInitializesPreinstallAuditHead(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_initial_audit_head BEFORE INSERT ON m1_audit_head BEGIN SELECT RAISE(ABORT, 'storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.EnsureInstallState(context.Background()); !errors.Is(err, ErrAudit) {
		t.Fatalf("EnsureInstallState(rejected head) error = %v, want ErrAudit", err)
	}
	for _, table := range []string{"m1_install_state", "m1_audit_head"} {
		var count int64
		if err := environment.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s rows after rollback = %d, %v; want 0", table, count, err)
		}
	}
	if _, err := environment.db.Exec(`DROP TRIGGER reject_initial_audit_head`); err != nil {
		t.Fatal(err)
	}
	state, err := environment.manager.EnsureInstallState(context.Background())
	if err != nil || state.InstalledAt != nil || state.GlobalEpoch != 0 {
		t.Fatalf("EnsureInstallState() = %+v, %v", state, err)
	}
	var headID int64
	var headHash, anchor []byte
	if err := environment.db.QueryRow(`SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash, &anchor); err != nil {
		t.Fatal(err)
	}
	if headID != 0 || !bytes.Equal(headHash, make([]byte, 32)) || !bytes.Equal(anchor, environment.manager.auditAnchor(0, headHash)) {
		t.Fatal("EnsureInstallState created an invalid preinstall audit head")
	}
	if _, err := environment.db.Exec(`DELETE FROM m1_audit_head`); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.EnsureInstallState(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("EnsureInstallState(missing existing head) error = %v, want ErrAuditIntegrity", err)
	}
	var heads int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_head`).Scan(&heads); err != nil || heads != 0 {
		t.Fatalf("audit heads after failed reentry = %d, %v; want 0", heads, err)
	}
}

func TestBootstrapDenialsDoNotCreatePreinstallAuthority(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	request := BootstrapNetworkRequest{BootstrapRequest: BootstrapRequest{Username: "admin", Password: testPassword, Audit: requestAudit(SourceWeb)}}
	for _, secret := range [][]byte{nil, bytes.Repeat([]byte{0x7b}, 32)} {
		request.Secret = secret
		if _, err := environment.manager.BootstrapNetwork(context.Background(), request); !errors.Is(err, ErrBootstrapDenied) {
			t.Fatalf("BootstrapNetwork(wrong secret) error = %v", err)
		}
	}
	if count, err := environment.manager.VerifyAuditChain(context.Background()); err != nil || count != 0 {
		t.Fatalf("VerifyAuditChain(preinstall) = %d, %v; want 0, nil", count, err)
	}
	restarted := secondManager(t, environment)
	if count, err := restarted.VerifyAuditChain(context.Background()); err != nil || count != 0 {
		t.Fatalf("restarted VerifyAuditChain(preinstall) = %d, %v; want 0, nil", count, err)
	}
	request.Secret = environment.secret
	if _, err := environment.manager.BootstrapNetwork(context.Background(), request); err != nil {
		t.Fatalf("BootstrapNetwork(correct secret) error = %v", err)
	}
	if count, err := environment.manager.VerifyAuditChain(context.Background()); err != nil || count != 1 {
		t.Fatalf("VerifyAuditChain(installed) = %d, %v; want 1, nil", count, err)
	}
	var bootstraps, denials int64
	if err := environment.db.QueryRow(`SELECT SUM(action = 'install.bootstrap'), SUM(action = 'auth.denied') FROM m1_audit_events`).Scan(&bootstraps, &denials); err != nil {
		t.Fatal(err)
	}
	if bootstraps != 1 || denials != 0 {
		t.Fatalf("bootstrap/denial events = %d/%d, want 1/0", bootstraps, denials)
	}
}

func TestChangePasswordAtomicallyRotatesSession(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "before-password-change", []Scope{ScopeUpload}, nil)
	newPassword := []byte("replacement secure password")
	replacement, err := environment.manager.ChangePassword(context.Background(), session.Session.Actor, ChangePasswordRequest{NewPassword: newPassword, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}
	if replacement.Cookie.Value == "" || replacement.CSRFToken == "" || replacement.Cookie.Value == session.Cookie.Value {
		t.Fatal("ChangePassword() did not return replacement session credentials")
	}
	if !replacement.Session.CreatedAt.Equal(session.Session.CreatedAt) || !replacement.Session.AbsoluteExpiresAt.Equal(session.Session.AbsoluteExpiresAt) || replacement.Session.AuthVersion != session.Session.AuthVersion+1 {
		t.Fatalf("replacement session lifetime/version = %+v, original = %+v", replacement.Session, session.Session)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("old session error = %v", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("old token error = %v", err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), replacement.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("replacement session error = %v", err)
	}
	beginAndLogin(t, environment, "admin", newPassword, SourceWeb)
	for action, want := range map[string]int64{"user.password.change": 1, "session.reissue": 1} {
		var count int64
		if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = ?`, action).Scan(&count); err != nil || count != want {
			t.Fatalf("%s audit count = %d, %v; want %d", action, count, err, want)
		}
	}
}

func TestPreAuthLoginFixationCSRFAndDeniedAudit(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	metadata := requestAudit(SourceWeb)
	if _, err := environment.manager.Login(context.Background(), LoginRequest{Username: "admin", Password: testPassword, Audit: metadata}); !errors.Is(err, ErrCSRF) {
		t.Fatalf("direct Login() error = %v, want ErrCSRF", err)
	}
	preauth, err := environment.manager.BeginLogin(context.Background(), metadata)
	if err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.VerifyPreAuthCSRF(context.Background(), preauth.Cookie.Value, preauth.CSRFToken); err != nil {
		t.Fatalf("VerifyPreAuthCSRF() error = %v", err)
	}
	wrongCSRF := strings.Repeat("A", 43)
	if _, err := environment.manager.Login(context.Background(), LoginRequest{Username: "admin", Password: testPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: wrongCSRF, Audit: metadata}); !errors.Is(err, ErrCSRF) {
		t.Fatalf("wrong-CSRF Login() error = %v", err)
	}

	preauth, _ = environment.manager.BeginLogin(context.Background(), metadata)
	credentials, err := environment.manager.Login(context.Background(), LoginRequest{Username: "admin", Password: testPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata})
	if err != nil {
		t.Fatal(err)
	}
	if credentials.Cookie.Value == preauth.Cookie.Value || credentials.Session.UserID == 0 {
		t.Fatal("login reused anonymous session or failed to bind a user")
	}
	if err := environment.manager.VerifyPreAuthCSRF(context.Background(), preauth.Cookie.Value, preauth.CSRFToken); !errors.Is(err, ErrCSRF) {
		t.Fatalf("consumed preauth error = %v", err)
	}
	if _, err := environment.manager.Login(context.Background(), LoginRequest{Username: "admin", Password: testPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata}); !errors.Is(err, ErrCSRF) {
		t.Fatalf("replayed preauth error = %v", err)
	}

	for _, attempt := range []struct {
		username string
		password []byte
	}{{"admin", []byte("wrong password")}, {"missing", []byte("wrong password")}} {
		pre, _ := environment.manager.BeginLogin(context.Background(), metadata)
		if _, err := environment.manager.Login(context.Background(), LoginRequest{Username: attempt.username, Password: attempt.password, PreAuthCookie: pre.Cookie.Value, PreAuthCSRF: pre.CSRFToken, Audit: metadata}); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("denied login error = %v", err)
		}
	}
	var denied int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'auth.denied'`).Scan(&denied); err != nil || denied != 0 {
		t.Fatalf("auth.denied count = %d, %v; want 0", denied, err)
	}
}

func TestDeniedLoginDoesNotDependOnDurableAuditAppend(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	bootstrapAdmin(t, environment)
	metadata := requestAudit(SourceWeb)
	preauth, _ := environment.manager.BeginLogin(context.Background(), metadata)
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_auth_audit BEFORE INSERT ON m1_audit_events BEGIN SELECT RAISE(ABORT, 'reject audit'); END`); err != nil {
		t.Fatal(err)
	}
	_, err := environment.manager.Login(context.Background(), LoginRequest{Username: "admin", Password: []byte("wrong password"), PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
	}
	if err := environment.manager.VerifyPreAuthCSRF(context.Background(), preauth.Cookie.Value, preauth.CSRFToken); !errors.Is(err, ErrCSRF) {
		t.Fatalf("denied login did not consume preauth: %v", err)
	}
}

func TestAuthenticationDenialSinkIsBoundedAndNonAuthoritative(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	bootstrapAdmin(t, environment)
	var denials []AuthenticationDenialRequest
	environment.manager.denialSink = func(request AuthenticationDenialRequest) {
		denials = append(denials, request)
	}
	before := tableRowCount(t, environment.db, "m1_audit_events")
	request := AuthenticationDenialRequest{Method: AuthMethodSession, Reason: "credentials_missing", Audit: requestAudit(SourceWeb)}
	for attempt := 0; attempt < 10; attempt++ {
		if err := environment.manager.RecordAuthenticationDenial(context.Background(), request); err != nil {
			t.Fatal(err)
		}
	}
	if len(denials) != 1 {
		t.Fatalf("sampled denial count = %d, want 1", len(denials))
	}
	environment.clock.Set(environment.clock.Now().Add(denialSinkInterval))
	if err := environment.manager.RecordAuthenticationDenial(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if len(denials) != 2 {
		t.Fatalf("denial count after interval = %d, want 2", len(denials))
	}
	if after := tableRowCount(t, environment.db, "m1_audit_events"); after != before {
		t.Fatalf("audit event count changed from %d to %d", before, after)
	}
	environment.manager.denialSink = func(AuthenticationDenialRequest) { panic("sink failure") }
	environment.clock.Set(environment.clock.Now().Add(denialSinkInterval))
	if err := environment.manager.RecordAuthenticationDenial(context.Background(), request); err != nil {
		t.Fatalf("panicking denial sink escaped: %v", err)
	}
}

func TestUntrustedSessionAndTokenDenialsDoNotWriteAudit(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	bootstrapAdmin(t, environment)
	before := tableRowCount(t, environment.db, "m1_audit_events")
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_denied_auth BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'auth.denied' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), "malformed", requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateSession() error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), "malformed", requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateToken() error = %v, want ErrUnauthenticated", err)
	}
	if after := tableRowCount(t, environment.db, "m1_audit_events"); after != before {
		t.Fatalf("audit event count changed from %d to %d", before, after)
	}
}

func TestPasswordVerifierIsNotUsedBeforeAuthorityAuthentication(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	owner := bootstrapAdmin(t, environment)
	preauth, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_users SET password_hash = ? WHERE id = ?`, []byte(`$argon2id$v=19$m=262144,t=10,p=16$MDEyMzQ1Njc4OWFiY2RlZg$MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY`), owner.ID); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < cap(environment.manager.loginSlots); index++ {
		environment.manager.loginSlots <- struct{}{}
	}
	defer func() {
		for index := 0; index < cap(environment.manager.loginSlots); index++ {
			<-environment.manager.loginSlots
		}
	}()
	_, err = environment.manager.Login(context.Background(), LoginRequest{
		Username: owner.Username, Password: testPassword, PreAuthCookie: preauth.Cookie.Value,
		PreAuthCSRF: preauth.CSRFToken, Audit: requestAudit(SourceWeb),
	})
	if !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("Login(tampered verifier with full KDF slots) error = %v, want ErrAuditIntegrity", err)
	}
	if err := environment.manager.VerifyPreAuthCSRF(context.Background(), preauth.Cookie.Value, preauth.CSRFToken); err != nil {
		t.Fatalf("authority rejection consumed pre-auth state: %v", err)
	}
}

func TestPreAuthCSRFComposesWithOriginAndFetchMetadata(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	bootstrapAdmin(t, environment)
	preauth, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	validator, err := httpsecurity.NewOriginValidator("https://app.example")
	if err != nil {
		t.Fatal(err)
	}
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if err := validator.Validate(request); err != nil {
			http.Error(writer, "forbidden", http.StatusForbidden)
			return
		}
		cookie, err := request.Cookie(SessionCookieName)
		if err != nil || environment.manager.VerifyPreAuthCSRF(request.Context(), cookie.Value, request.Header.Get("X-CSRF-Token")) != nil {
			http.Error(writer, "forbidden", http.StatusForbidden)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodPost, "https://app.example/login", nil)
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Sec-Fetch-Site", "same-origin")
	request.Header.Set("X-CSRF-Token", preauth.CSRFToken)
	request.AddCookie(&preauth.Cookie)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("combined valid status = %d", recorder.Code)
	}
	for _, missing := range []string{"Origin", "Sec-Fetch-Site", "X-CSRF-Token"} {
		clone := request.Clone(context.Background())
		clone.Header = request.Header.Clone()
		clone.Header.Del(missing)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, clone)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("missing %s status = %d", missing, recorder.Code)
		}
	}
}

func TestForwardedOrLoopbackAddressCannotBypassNetworkSecret(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	request := httptest.NewRequest(http.MethodPost, "https://app.example/bootstrap", nil)
	request.RemoteAddr = "127.0.0.1:1234"
	request.Header.Set("Forwarded", "for=127.0.0.1;proto=https")
	request.Header.Set("X-Forwarded-For", "127.0.0.1")
	bootstrap := BootstrapNetworkRequest{BootstrapRequest: BootstrapRequest{Username: "admin", Password: testPassword, Audit: requestAudit(SourceWeb)}}
	if _, err := environment.manager.BootstrapNetwork(request.Context(), bootstrap); !errors.Is(err, ErrBootstrapDenied) {
		t.Fatalf("loopback/proxy secretless bootstrap error = %v", err)
	}
}

func TestLoginRehashHMACOnlyAndStrictTokenState(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	user := bootstrapAdmin(t, environment)
	legacy, err := bcrypt.GenerateFromPassword(testPassword, 12)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_users SET password_hash = ? WHERE id = ?`, legacy, user.ID); err != nil {
		t.Fatal(err)
	}
	rewriteBootstrapAuthority(t, environment, user.ID)
	credentials := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	var passwordHash string
	if err := environment.db.QueryRow(`SELECT password_hash FROM m1_users WHERE id = ?`, user.ID).Scan(&passwordHash); err != nil || !strings.HasPrefix(passwordHash, "$argon2id$") {
		t.Fatalf("rehash = %q, %v", passwordHash, err)
	}
	parsedSession, err := parseCredential(credentials.Cookie.Value, sessionPrefix)
	if err != nil {
		t.Fatal(err)
	}
	var sessionMAC, csrfMAC []byte
	if err := environment.db.QueryRow(`SELECT secret_hmac, csrf_hmac FROM m1_sessions WHERE id = ?`, credentials.Session.SessionID).Scan(&sessionMAC, &csrfMAC); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(sessionMAC, parsedSession.secret) || len(sessionMAC) != 32 || len(csrfMAC) != 32 || credentials.Cookie.Name != SessionCookieName || !credentials.Cookie.Secure || !credentials.Cookie.HttpOnly || credentials.Cookie.Path != "/" {
		t.Fatal("unsafe session persistence or cookie semantics")
	}
	if err := environment.manager.VerifyCSRF(context.Background(), credentials.Session.Actor, credentials.CSRFToken); err != nil {
		t.Fatalf("VerifyCSRF() error = %v", err)
	}
	if _, err := environment.manager.CreateToken(context.Background(), credentials.Session.Actor, CreateTokenRequest{Name: "bad", Scopes: []Scope{"Upload"}, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("noncanonical scope error = %v", err)
	}
	token := createToken(t, environment, credentials.Session.Actor, "upload", []Scope{ScopeUpload}, nil)
	parsedToken, err := parseCredential(token.Token, tokenPrefix)
	if err != nil {
		t.Fatal(err)
	}
	var tokenMAC []byte
	var tokenAuth int64
	var scopes string
	if err := environment.db.QueryRow(`SELECT secret_hmac, auth_version, scopes FROM m1_api_tokens WHERE id = ?`, token.Metadata.ID).Scan(&tokenMAC, &tokenAuth, &scopes); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(tokenMAC, parsedToken.secret) || len(tokenMAC) != 32 || tokenAuth != user.AuthVersion || scopes != "upload" {
		t.Fatalf("unsafe token row: auth=%d scopes=%q", tokenAuth, scopes)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
		t.Fatalf("AuthenticateToken() error = %v", err)
	}
}

func TestSensitiveMutationAuditFailureRollsBack(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	var oldHash string
	if err := environment.db.QueryRow(`SELECT password_hash FROM m1_users WHERE id = ?`, session.Session.UserID).Scan(&oldHash); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_password_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'user.password.change' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	_, err := environment.manager.ChangePassword(context.Background(), session.Session.Actor, ChangePasswordRequest{NewPassword: []byte("replacement secure password"), Audit: requestAudit(SourceWeb)})
	if !errors.Is(err, ErrAudit) {
		t.Fatalf("ChangePassword() error = %v, want ErrAudit", err)
	}
	var currentHash string
	var authVersion int64
	if err := environment.db.QueryRow(`SELECT password_hash, auth_version FROM m1_users WHERE id = ?`, session.Session.UserID).Scan(&currentHash, &authVersion); err != nil {
		t.Fatal(err)
	}
	if currentHash != oldHash || authVersion != 1 {
		t.Fatal("password mutation committed despite audit failure")
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("session revoked despite rollback: %v", err)
	}
}

func TestUserRoleAndStatusFailClosed(t *testing.T) {
	t.Run("schema rejects unknown values", func(t *testing.T) {
		environment := newTestEnvironment(t, 1)
		now := environment.clock.Now().UnixMicro()
		for _, test := range []struct {
			username, role, status string
		}{
			{username: "unknown-role", role: "operator", status: UserStatusActive},
			{username: "unknown-status", role: RoleUser, status: "pending"},
		} {
			if _, err := environment.db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES (?, X'01', 0, ?, ?, 1, ?, ?)`, test.username, test.role, test.status, now, now); err == nil {
				t.Fatalf("schema accepted role=%q status=%q", test.role, test.status)
			}
		}
	})

	for _, test := range []struct {
		name, column, value string
	}{
		{name: "unknown role", column: "role", value: "operator"},
		{name: "unknown status", column: "status", value: "pending"},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 1)
			user := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, user.Username, testPassword, SourceWeb)
			token := createToken(t, environment, session.Session.Actor, "runtime-state", []Scope{ScopeUpload}, nil)
			if _, err := environment.db.Exec(`PRAGMA ignore_check_constraints = ON`); err != nil {
				t.Fatal(err)
			}
			statement := fmt.Sprintf(`UPDATE m1_users SET %s = ? WHERE id = ?`, test.column)
			if _, err := environment.db.Exec(statement, test.value, user.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("AuthenticateSession() error = %v, want ErrAuditIntegrity", err)
			}
			if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("AuthenticateToken() error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestManagerAndMaintenanceCloseEraseOwnedSecrets(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	managerMaterials := [][]byte{
		environment.manager.keys.Sessions.Material,
		environment.manager.keys.Tokens.Material,
		environment.manager.keys.Audit.Material,
		environment.manager.keys.CSRF.Material,
		environment.manager.shareHMACKey,
		environment.manager.bootstrapMAC,
		environment.manager.dummyHash,
	}
	if err := environment.manager.Close(); err != nil {
		t.Fatalf("Manager.Close() error = %v", err)
	}
	if err := environment.manager.Close(); err != nil {
		t.Fatalf("second Manager.Close() error = %v", err)
	}
	for index, material := range managerMaterials {
		if !allZero(material) {
			t.Fatalf("Manager secret %d was not erased", index)
		}
	}
	if environment.manager.keys.Sessions.Material != nil || environment.manager.keys.Tokens.Material != nil ||
		environment.manager.keys.Audit.Material != nil || environment.manager.keys.CSRF.Material != nil ||
		environment.manager.shareHMACKey != nil || environment.manager.bootstrapMAC != nil || environment.manager.dummyHash != nil ||
		!environment.manager.bootstrapConsumed {
		t.Fatal("Manager retained secret state after Close")
	}

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	maintenanceMaterials := [][]byte{
		maintenance.manager.keys.Sessions.Material,
		maintenance.manager.keys.Tokens.Material,
		maintenance.manager.keys.Audit.Material,
		maintenance.manager.keys.CSRF.Material,
		maintenance.manager.shareHMACKey,
	}
	maintenance.verified = true
	maintenance.restoreStarted = true
	if err := maintenance.Close(); err != nil {
		t.Fatalf("Maintenance.Close() error = %v", err)
	}
	if err := maintenance.Close(); err != nil {
		t.Fatalf("second Maintenance.Close() error = %v", err)
	}
	for index, material := range maintenanceMaterials {
		if !allZero(material) {
			t.Fatalf("Maintenance secret %d was not erased", index)
		}
	}
	if maintenance.verified || maintenance.restoreStarted {
		t.Fatal("Maintenance retained verification state after Close")
	}
}

func TestPasswordVerificationCapacityDoesNotBlockEstablishedCredentials(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "capacity", []Scope{ScopeUpload}, nil)
	preauth, err := environment.manager.BeginLogin(context.Background(), requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < cap(environment.manager.loginSlots); i++ {
		environment.manager.loginSlots <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(environment.manager.loginSlots); i++ {
			<-environment.manager.loginSlots
		}
	}()

	_, err = environment.manager.Login(context.Background(), LoginRequest{
		Username: "admin", Password: testPassword, PreAuthCookie: preauth.Cookie.Value,
		PreAuthCSRF: preauth.CSRFToken, Audit: requestAudit(SourceWeb),
	})
	if !errors.Is(err, ErrAuthenticationCapacity) {
		t.Fatalf("Login() error = %v, want ErrAuthenticationCapacity", err)
	}
	if err := environment.manager.VerifyPreAuthCSRF(context.Background(), preauth.Cookie.Value, preauth.CSRFToken); err != nil {
		t.Fatalf("capacity rejection consumed pre-auth state: %v", err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("AuthenticateSession() while login slots full = %v", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
		t.Fatalf("AuthenticateToken() while login slots full = %v", err)
	}
}

func TestValidationStringLengthContractsUseUnicodeCodePoints(t *testing.T) {
	for _, contract := range []struct {
		name     string
		validate func(string) error
		limit    int
	}{
		{name: "username", validate: validateUsername, limit: 191},
		{name: "token name", validate: validateName, limit: 255},
		{name: "group name", validate: validateGroupName, limit: 255},
	} {
		for _, boundary := range []struct {
			name  string
			value string
			valid bool
		}{
			{name: "ASCII maximum", value: strings.Repeat("a", contract.limit), valid: true},
			{name: "ASCII over maximum", value: strings.Repeat("a", contract.limit+1)},
			{name: "multibyte maximum", value: strings.Repeat("\u754c", contract.limit), valid: true},
			{name: "multibyte over maximum", value: strings.Repeat("\u754c", contract.limit+1)},
		} {
			t.Run(contract.name+"/"+boundary.name, func(t *testing.T) {
				err := contract.validate(boundary.value)
				if boundary.valid && err != nil {
					t.Fatalf("maximum-length value was rejected: %v", err)
				}
				if !boundary.valid && !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("over-length value error = %v, want ErrInvalidInput", err)
				}
			})
		}
	}
}

func TestCreateUserDistinguishesConflictFromDatabaseFailure(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	request := CreateUserRequest{Username: "ordinary", Password: []byte("ordinary secure password"), Audit: requestAudit(SourceWeb)}
	if _, err := environment.manager.CreateUser(context.Background(), session.Session.Actor, request); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if _, err := environment.manager.CreateUser(context.Background(), session.Session.Actor, request); !errors.Is(err, ErrNoChange) {
		t.Fatalf("duplicate CreateUser() error = %v; want ErrNoChange", err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_user_insert BEFORE INSERT ON m1_users WHEN NEW.username = 'broken' BEGIN SELECT RAISE(ABORT, 'storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	request.Username = "broken"
	if _, err := environment.manager.CreateUser(context.Background(), session.Session.Actor, request); !errors.Is(err, ErrInternal) {
		t.Fatalf("failed CreateUser() error = %v; want ErrInternal", err)
	}
}

func TestMySQLDuplicateKeyClassification(t *testing.T) {
	if !mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry for key 'm1_users_username_uq'"}, "m1_users_username_uq") {
		t.Fatal("expected MySQL username unique index was not classified as a duplicate key")
	}
	if !mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'ordinary' for key 'm1_users.m1_users_username_uq'"}, "m1_users_username_uq") {
		t.Fatal("qualified MySQL username unique index was not classified as a duplicate key")
	}
	for _, index := range []string{"m1_upload_intakes_lookup_id_uq", "m1_upload_intakes_storage_key_uq", "m1_upload_intakes_artifact_id_uq"} {
		if !mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry for key '" + index + "'"}, "m1_upload_intakes_lookup_id_uq", "m1_upload_intakes_storage_key_uq", "m1_upload_intakes_artifact_id_uq") {
			t.Fatalf("expected MySQL intake unique index %q was not classified as a duplicate key", index)
		}
	}
	if mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry for key 'PRIMARY'"}, "m1_users_username_uq", "m1_upload_intakes_lookup_id_uq", "m1_upload_intakes_storage_key_uq", "m1_upload_intakes_artifact_id_uq") ||
		mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry for key 'other_unique_index'"}, "m1_users_username_uq", "m1_upload_intakes_lookup_id_uq", "m1_upload_intakes_storage_key_uq", "m1_upload_intakes_artifact_id_uq") ||
		mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry for key 'm1_users_username_uq_backup'"}, "m1_users_username_uq") ||
		mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1062, Message: "Duplicate entry for key 'other_m1_users_username_uq'"}, "m1_users_username_uq") ||
		mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1062, Message: "duplicate text without a key marker"}, "m1_users_username_uq") ||
		mysqlDuplicateKeyError(&mysql.MySQLError{Number: 1205, Message: "lock timeout"}, "m1_users_username_uq") ||
		mysqlDuplicateKeyError(errors.New("duplicate text only"), "m1_users_username_uq") {
		t.Fatal("unrelated error was classified as the username duplicate")
	}
}
