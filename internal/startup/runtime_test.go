package startup

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
)

func TestBuildSQLiteListensOnlyAfterSafetyGates(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	listener := newBlockingListener()
	listenCalls := 0
	dependencies := testDependencies()
	dependencies.Listen = func(network, address string) (net.Listener, error) {
		listenCalls++
		if network != config.Network || address != config.Address {
			t.Fatalf("Listen(%q, %q), want (%q, %q)", network, address, config.Network, config.Address)
		}
		return listener, nil
	}

	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatalf("Build() error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if listenCalls != 1 {
		t.Fatalf("Listen calls = %d, want 1", listenCalls)
	}
	t.Cleanup(func() { _ = runtime.Close() })

	if runtime.Server.Addr != config.Address || runtime.Server.Handler == nil {
		t.Fatalf("server address/handler = %q/%v", runtime.Server.Addr, runtime.Server.Handler)
	}
	assertServerConfig(t, runtime.Server)

	var stateRows int
	if err := runtime.db.QueryRow(`SELECT COUNT(*) FROM m1_install_state WHERE id = 1 AND installed_at IS NULL`).Scan(&stateRows); err != nil || stateRows != 1 {
		t.Fatalf("fresh install state rows = %d, %v", stateRows, err)
	}
	var runtimeRows int
	if err := runtime.db.QueryRow(`SELECT COUNT(*) FROM m6_runtime_instances`).Scan(&runtimeRows); err != nil || runtimeRows != 0 {
		t.Fatalf("pre-bootstrap runtime rows = %d, %v; want 0", runtimeRows, err)
	}
	if err := runtime.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := runtime.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if listener.CloseCount() != 1 {
		t.Fatalf("listener close count = %d, want 1", listener.CloseCount())
	}
}

func TestReconcileStartupPurgesClassifiesStorageOutcome(t *testing.T) {
	storageErr := errors.New("storage outcome uncertain")
	claim := authn.PurgeClaim{
		JobID: 1, ResourceID: 2, BlobID: 2, ClaimID: "claim", ClaimExpiresAt: time.Unix(1, 0),
		StorageKey: strings.Repeat("a", 64), ArtifactID: strings.Repeat("b", 64), ArtifactIdentity: strings.Repeat("c", 48),
		Size: 3, SHA256: bytes.Repeat([]byte{0x12}, sha256.Size),
	}
	for _, test := range []struct {
		name          string
		outcome       intake.PurgeOutcome
		storageErr    error
		markErr       error
		wantErr       error
		wantMarks     int
		wantCompletes int
	}{
		{name: "durably removed", outcome: intake.PurgeDurablyRemoved, wantCompletes: 1},
		{name: "already absent", outcome: intake.PurgeAlreadyAbsent, wantCompletes: 1},
		{name: "unknown", outcome: intake.PurgeUnknown, storageErr: storageErr, wantErr: storageErr, wantMarks: 1},
		{name: "unknown already reconciled", outcome: intake.PurgeUnknown, storageErr: storageErr, markErr: authn.ErrConflict, wantErr: storageErr, wantMarks: 1},
		{name: "identity or I/O uncertain", outcome: intake.PurgeNotRemoved, storageErr: intake.ErrUnsafeStorage, wantErr: intake.ErrUnsafeStorage},
		{name: "ordinary failure", outcome: intake.PurgeNotRemoved, storageErr: storageErr, wantErr: storageErr},
		{name: "never complete with error", outcome: intake.PurgeDurablyRemoved, storageErr: storageErr, wantErr: storageErr},
	} {
		t.Run(test.name, func(t *testing.T) {
			authority := &fakeStartupPurgeAuthority{claim: claim, markErr: test.markErr}
			storage := &fakeStartupPurgeStorage{outcome: test.outcome, err: test.storageErr}
			err := reconcileStartupPurges(context.Background(), authority, storage)
			if !errors.Is(err, test.wantErr) || test.wantErr == nil && err != nil {
				t.Fatalf("reconcileStartupPurges() error = %v, want %v", err, test.wantErr)
			}
			if authority.marks != test.wantMarks || authority.completes != test.wantCompletes {
				t.Fatalf("marks/completes = %d/%d, want %d/%d", authority.marks, authority.completes, test.wantMarks, test.wantCompletes)
			}
			if storage.descriptor.SHA256 != hex.EncodeToString(claim.SHA256) {
				t.Fatalf("descriptor SHA256 = %q", storage.descriptor.SHA256)
			}
		})
	}
}

type fakeStartupPurgeAuthority struct {
	claim            authn.PurgeClaim
	markErr          error
	marks, completes int
}

func (fake *fakeStartupPurgeAuthority) NextPurgeReconciliation(context.Context) (authn.PurgeClaim, error) {
	if fake.completes != 0 {
		return authn.PurgeClaim{}, authn.ErrNotFound
	}
	return fake.claim, nil
}

func (fake *fakeStartupPurgeAuthority) MarkPurgeReconcileRequired(context.Context, authn.PurgeClaim) error {
	fake.marks++
	return fake.markErr
}

func (fake *fakeStartupPurgeAuthority) CompletePurge(context.Context, authn.PurgeClaim) error {
	fake.completes++
	return nil
}

type fakeStartupPurgeStorage struct {
	outcome    intake.PurgeOutcome
	err        error
	descriptor intake.BlobDescriptor
}

func (fake *fakeStartupPurgeStorage) PurgeVerifiedBlob(_ context.Context, descriptor intake.BlobDescriptor) (intake.PurgeOutcome, error) {
	fake.descriptor = descriptor
	return fake.outcome, fake.err
}

func TestBuildPreListenFailuresNeverListen(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*testing.T, *Config, *Dependencies)
	}{
		{name: "invalid config", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.Address = ""
		}},
		{name: "TLS key pair", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			*config = validStartupConfig(t, DirectMode)
			dependencies.SecureLoadKeyPair = func(string, string) (tls.Certificate, error) {
				return tls.Certificate{}, errors.New("certificate secret detail")
			}
		}},
		{name: "database open", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.DatabaseSource = filepath.Join(t.TempDir(), "missing", "startup.db")
		}},
		{name: "SQLite with MySQL CA", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.MySQLCAFile = filepath.Join(t.TempDir(), "mysql-ca.pem")
		}},
		{name: "session idle zero", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.SessionIdle = 0
		}},
		{name: "session absolute above maximum", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.SessionAbsolute = authn.SessionAbsoluteLifetime + time.Second
		}},
		{name: "session idle above absolute", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.SessionIdle = time.Minute
			config.SessionAbsolute = 30 * time.Second
		}},
		{name: "share HMAC zero", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.ShareHMACKey = make([]byte, 32)
		}},
		{name: "share HMAC reuses auth key", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.ShareHMACKey = append([]byte(nil), config.Keys.Sessions.Material...)
		}},
		{name: "share HMAC reuses bootstrap", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.ShareHMACKey = append([]byte(nil), config.BootstrapSecret...)
		}},
		{name: "dirty migration", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			db := migratedDatabase(t, config.DatabaseSource)
			if _, err := db.Exec(`UPDATE schema_migrations SET dirty = 1 WHERE version = 1`); err != nil {
				t.Fatal(err)
			}
			_ = db.Close()
		}},
		{name: "legacy schema", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			db := openPreparedDatabase(t, config.DatabaseSource)
			if _, err := db.Exec(`CREATE TABLE users (id INTEGER)`); err != nil {
				t.Fatal(err)
			}
			_ = db.Close()
		}},
		{name: "missing bootstrap", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.BootstrapSecret = nil
		}},
		{name: "nonexact bootstrap", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.BootstrapSecret = bytes.Repeat([]byte{0x55}, 33)
		}},
		{name: "unsafe fresh data", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			db := migratedDatabase(t, config.DatabaseSource)
			now := time.Now().UnixMicro()
			if _, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('orphan', 'x', 0, 'admin', 'active', 1, ?, ?)`, now, now); err != nil {
				t.Fatal(err)
			}
			_ = db.Close()
		}},
		{name: "unsafe fresh epoch", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			db := migratedDatabase(t, config.DatabaseSource)
			now := time.Now().UnixMicro()
			if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, NULL, 1, ?, ?)`, now, now); err != nil {
				t.Fatal(err)
			}
			_ = db.Close()
		}},
		{name: "installed bootstrap forbidden", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			db := migratedDatabase(t, config.DatabaseSource)
			now := time.Now().UnixMicro()
			if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, ?, 0, ?, ?)`, now, now, now); err != nil {
				t.Fatal(err)
			}
			_ = db.Close()
		}},
		{name: "installed audit corruption", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			db := migratedDatabase(t, config.DatabaseSource)
			now := time.Now().UnixMicro()
			if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, ?, 0, ?, ?)`, now, now, now); err != nil {
				t.Fatal(err)
			}
			_ = db.Close()
			config.BootstrapSecret = nil
		}},
		{name: "authentication manager", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.Keys.Sessions.Material = make([]byte, 32)
		}},
		{name: "random source", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			dependencies.Random = errorReader{}
		}},
		{name: "intake root", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.IntakeRoot = filepath.Join(t.TempDir(), "missing")
		}},
		{name: "origin policy", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.AllowedHosts = []string{"FILES.example"}
		}},
		{name: "proxy policy", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.TrustedProxyCIDRs = []string{"not-a-cidr"}
		}},
		{name: "proxy prefix zero", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.TrustedProxyCIDRs = []string{"0.0.0.0/0"}
		}},
		{name: "proxy full without acknowledgement", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.HTTPAccess = HTTPAccessFull
		}},
		{name: "proxy disabled with acknowledgement", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.InsecureHTTPAcknowledged = true
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := validStartupConfig(t, ProxyMode)
			dependencies := testDependencies()
			calls := 0
			dependencies.Listen = func(string, string) (net.Listener, error) {
				calls++
				return newBlockingListener(), nil
			}
			test.prepare(t, &config, &dependencies)
			runtime, err := build(context.Background(), config, dependencies, "linux")
			if runtime != nil || err == nil {
				if runtime != nil {
					_ = runtime.Close()
				}
				t.Fatalf("Build() = %v, %v; want nil runtime and error", runtime, err)
			}
			if calls != 0 {
				t.Fatalf("Listen calls = %d, want 0", calls)
			}
			var startupErr *StartupError
			if !errors.As(err, &startupErr) || startupErr.Stage == "" {
				t.Fatalf("error = %#v, want staged StartupError", err)
			}
			for _, secret := range []string{"certificate secret detail", string(config.BootstrapSecret)} {
				if secret != "" && strings.Contains(err.Error(), secret) {
					t.Fatalf("safe error leaked a secret: %q", err)
				}
			}
		})
	}
}

func TestBuildDirectDualTLSGateFailsBeforeEitherBind(t *testing.T) {
	config := validStartupConfig(t, DirectDualMode)
	dependencies := testDependencies()
	loadCalls := 0
	listenCalls := 0
	dependencies.SecureLoadKeyPair = func(string, string) (tls.Certificate, error) {
		loadCalls++
		return tls.Certificate{}, errors.New("dual certificate failure")
	}
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return newBlockingListener(), nil
	}
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if runtime != nil || err == nil || loadCalls != 1 || listenCalls != 0 {
		t.Fatalf("Build() = %v, %v; TLS loads=%d listener calls=%d", runtime, err, loadCalls, listenCalls)
	}
}

func TestBuildDirectDualFreshInstallBindsOnlyHTTPSAfterGates(t *testing.T) {
	config := validStartupConfig(t, DirectDualMode)
	httpsListener := newBlockingListener()
	var addresses []string
	loadCalls := 0
	dependencies := testDependencies()
	dependencies.SecureLoadKeyPair = func(certFile, keyFile string) (tls.Certificate, error) {
		loadCalls++
		if certFile != config.TLSCertFile || keyFile != config.TLSKeyFile {
			t.Fatalf("SecureLoadKeyPair(%q, %q)", certFile, keyFile)
		}
		return tls.Certificate{Certificate: [][]byte{{1}}}, nil
	}
	dependencies.Listen = func(network, address string) (net.Listener, error) {
		if network != "tcp" {
			t.Fatalf("network = %q", network)
		}
		addresses = append(addresses, address)
		return httpsListener, nil
	}
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	if loadCalls != 1 || !reflect.DeepEqual(addresses, []string{config.HTTPSAddress}) {
		t.Fatalf("TLS loads/listen addresses = %d/%v", loadCalls, addresses)
	}
	if len(runtime.endpoints) != 1 || runtime.HTTPServer != nil || runtime.HTTPSServer == nil || runtime.Server != runtime.HTTPSServer {
		t.Fatalf("dual servers = endpoints %d HTTP=%p HTTPS=%p compatibility=%p", len(runtime.endpoints), runtime.HTTPServer, runtime.HTTPSServer, runtime.Server)
	}
	if runtime.HTTPSServer.TLSConfig == nil || runtime.httpListener == nil || runtime.httpListener.EffectiveState() != authn.HTTPListenerDisabled {
		t.Fatal("fresh dual transport did not retain HTTPS with cleartext HTTP disabled")
	}
	assertServerConfig(t, runtime.HTTPSServer)
}

func TestBuildDirectDualEnabledHTTPBindFailureClosesHTTPSWithoutServing(t *testing.T) {
	config := validStartupConfig(t, DirectDualMode)
	dependencies := testDependencies()
	enableInstalledDualHTTP(t, config, dependencies)
	config.BootstrapSecret = nil
	first := newBlockingListener()
	calls := 0
	var addresses []string
	dependencies.Listen = func(_ string, address string) (net.Listener, error) {
		calls++
		addresses = append(addresses, address)
		if calls == 1 {
			return first, nil
		}
		return nil, errors.New("second bind failed")
	}
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if runtime != nil || err == nil || calls != 2 || first.CloseCount() != 1 || !reflect.DeepEqual(addresses, []string{config.HTTPSAddress, config.HTTPAddress}) {
		t.Fatalf("Build() = %v, %v; calls=%d first closes=%d", runtime, err, calls, first.CloseCount())
	}
	select {
	case <-first.accepted:
		t.Fatal("first listener began serving before second bind succeeded")
	default:
	}
}

func TestBuildDoesNotMutateCallerSecret(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	want := append([]byte(nil), config.BootstrapSecret...)
	dependencies := testDependencies()
	listener := newBlockingListener()
	dependencies.Listen = func(string, string) (net.Listener, error) { return listener, nil }
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	_ = runtime.Close()
	if !bytes.Equal(config.BootstrapSecret, want) {
		t.Fatal("Build mutated caller-owned bootstrap secret")
	}
}

func TestBuildVerifiesInstalledAuditBeforeTighteningSessions(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	dependencies.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	first, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	encodedSecret := base64.RawURLEncoding.EncodeToString(config.BootstrapSecret)
	body := strings.NewReader(`{"username":"admin","password":"correct horse battery staple","bootstrap_secret":"` + encodedSecret + `"}`)
	request := trustedProxyRequest(http.MethodPost, "/bootstrap")
	request.Body = io.NopCloser(body)
	request.ContentLength = int64(body.Len())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Length", fmt.Sprint(body.Len()))
	response := httptest.NewRecorder()
	first.Server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		_ = first.Close()
		t.Fatalf("bootstrap status/body = %d/%q", response.Code, response.Body.String())
	}
	var activeRuntimeRows int
	if err := first.db.QueryRow(`SELECT COUNT(*) FROM m6_runtime_instances WHERE current_marker = 1 AND state = 'active'`).Scan(&activeRuntimeRows); err != nil || activeRuntimeRows != 1 {
		_ = first.Close()
		t.Fatalf("post-bootstrap active runtime rows = %d, %v; want 1", activeRuntimeRows, err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	db := openPreparedDatabase(t, config.DatabaseSource)
	var releasedRuntimeRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM m6_runtime_instances WHERE current_marker IS NULL AND state = 'released'`).Scan(&releasedRuntimeRows); err != nil || releasedRuntimeRows != 1 {
		_ = db.Close()
		t.Fatalf("released runtime rows = %d, %v; want 1", releasedRuntimeRows, err)
	}
	now := dependencies.Clock().UnixMicro()
	idle := dependencies.Clock().Add(6 * time.Hour).UnixMicro()
	absolute := dependencies.Clock().Add(12 * time.Hour).UnixMicro()
	if _, err := db.Exec(`INSERT INTO m1_sessions (lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) VALUES (?, ?, ?, 1, ?, ?, ?, NULL, 1, 0, ?)`, bytes.Repeat([]byte{0x71}, 16), bytes.Repeat([]byte{0x72}, 32), bytes.Repeat([]byte{0x73}, 32), idle, absolute, now, now); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = 1`); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	config.SessionIdle = time.Minute
	config.SessionAbsolute = time.Hour
	listenCalls := 0
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return newBlockingListener(), nil
	}
	if runtime, err := build(context.Background(), config, dependencies, "linux"); runtime != nil || !errors.Is(err, authn.ErrAuditIntegrity) || listenCalls != 0 {
		if runtime != nil {
			_ = runtime.Close()
		}
		t.Fatalf("Build(corrupt installed audit) = %v, %v; listener calls=%d", runtime, err, listenCalls)
	}
	db = openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	var storedIdle, storedAbsolute int64
	if err := db.QueryRow(`SELECT idle_expires_at, absolute_expires_at FROM m1_sessions WHERE user_id = 1`).Scan(&storedIdle, &storedAbsolute); err != nil {
		t.Fatal(err)
	}
	if storedIdle != idle || storedAbsolute != absolute {
		t.Fatalf("corrupt startup changed session deadlines to %d/%d, want %d/%d", storedIdle, storedAbsolute, idle, absolute)
	}
}

func TestRuntimeLeaseHolderReadinessTracksClosing(t *testing.T) {
	holder := &runtimeLeaseHolder{}
	if err := holder.CheckReady(); err != nil {
		t.Fatalf("CheckReady() before installation error = %v", err)
	}
	if err := holder.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := holder.CheckReady(); !errors.Is(err, authn.ErrServiceUnavailable) {
		t.Fatalf("CheckReady() after close error = %v, want ErrServiceUnavailable", err)
	}
}

func TestBuildAuthenticatesInstalledAuditBeforePendingMigrations(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledV1Database(t, config, dependencies)
	created := dependencies.Clock().UnixMicro()
	if _, err := db.Exec(`INSERT INTO m1_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, revoked_at, last_used_at, created_at) VALUES (?, ?, 'startup-token', 1, 1, 'legacy', 'read', NULL, NULL, NULL, ?)`, bytes.Repeat([]byte{0x81}, 16), bytes.Repeat([]byte{0x82}, 32), created); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = 1`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	config.BootstrapSecret = nil
	listenCalls := 0
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return newBlockingListener(), nil
	}
	if runtime, err := build(context.Background(), config, dependencies, "linux"); runtime != nil || !errors.Is(err, authn.ErrAuditIntegrity) || listenCalls != 0 {
		if runtime != nil {
			_ = runtime.Close()
		}
		t.Fatalf("Build(v1 corrupt audit) = %v, %v; listener calls=%d", runtime, err, listenCalls)
	}

	db = openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	var migrations int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil || migrations != 1 {
		t.Fatalf("migration rows = %d, %v; want 1", migrations, err)
	}
	var expiresAt, revokedAt sql.NullInt64
	if err := db.QueryRow(`SELECT expires_at, revoked_at FROM m1_api_tokens WHERE name = 'legacy'`).Scan(&expiresAt, &revokedAt); err != nil || expiresAt.Valid || revokedAt.Valid {
		t.Fatalf("legacy token expiry/revocation = %v/%v, %v; want NULL/NULL", expiresAt, revokedAt, err)
	}
	if sqliteColumnExists(t, db, "m1_upload_intakes", "artifact_expected") || startupTableExists(t, db, "m2_resources") || startupTableExists(t, db, "m2_resource_shares") {
		t.Fatal("corrupt pre-migration audit allowed pending schema mutation")
	}
}

func TestBuildStopsAuthenticatedV1AtLegacyTokenTransitionBoundary(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledV1Database(t, config, dependencies)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	listenCalls := 0
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return newBlockingListener(), nil
	}
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if runtime != nil || !errors.Is(err, migrate.ErrLegacyTokenAuthorityTransitionRequired) || listenCalls != 0 {
		if runtime != nil {
			_ = runtime.Close()
		}
		t.Fatalf("Build(authenticated v1) = %v, %v; listener calls=%d", runtime, err, listenCalls)
	}
	db = openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	var migrations int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil || migrations != 6 {
		t.Fatalf("migration rows = %d, %v; want clean v6", migrations, err)
	}
	if !sqliteColumnExists(t, db, "m1_upload_intakes", "artifact_expected") || !startupTableExists(t, db, "m2_resources") || !startupTableExists(t, db, "m2_resource_shares") || !startupTableExists(t, db, "m2_resource_projection_versions") {
		t.Fatal("authenticated v1 installation did not reach the clean v6 transition boundary")
	}
	if startupTableExists(t, db, "m3_groups") {
		t.Fatal("ordinary startup crossed the authenticated v7 transition boundary")
	}
}

func TestResourceAuthorityOperatorFlowNeverListensAndAllowsStartup(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledV1Database(t, config, dependencies)
	if err := migrate.Apply(context.Background(), db, migrate.SQLite); !errors.Is(err, migrate.ErrLegacyTokenAuthorityTransitionRequired) {
		t.Fatalf("prepare installed v6 error = %v, want transition required", err)
	}
	if err := migrate.VerifyCatalogPrefixSchema(context.Background(), db, migrate.SQLite, 6); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v6 Resource fixture) error = %v", err)
	}
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: dependencies.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	audit := authn.AuditMetadata{RequestID: "resource-authority-startup-test", Source: authn.SourceWeb}
	preauth, err := manager.BeginLogin(context.Background(), audit)
	if err != nil {
		t.Fatal(err)
	}
	session, err := manager.Login(context.Background(), authn.LoginRequest{Username: "admin", Password: []byte("correct horse battery staple"), PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: audit})
	if err != nil {
		t.Fatal(err)
	}
	bound, err := manager.BindActor(context.Background(), session.Session.Actor, audit)
	if err != nil {
		t.Fatal(err)
	}
	service, err := intake.New(config.IntakeRoot, manager.IntakeStore(), sufficientTestCapacity(), manager.IntakeAudit(), rand.Reader, intake.Options{MaxFileSize: config.MaxUploadBytes})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("startup Resource authority transition")
	size := int64(len(payload))
	upload, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "authority.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	rewriteStartupResourceCreateAsV4(t, db, config, upload)
	if _, err := db.Exec(`DROP TABLE m2_resource_projection_versions`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE m1_http_listener_control`); err != nil {
		t.Fatal(err)
	}
	if result, err := db.Exec(`DELETE FROM schema_migrations WHERE version IN (5, 6)`); err != nil {
		t.Fatal(err)
	} else if changed, err := result.RowsAffected(); err != nil || changed != 2 {
		t.Fatalf("deleted v5-v6 ledger rows = %d, %v", changed, err)
	}
	var auditCount int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if err := migrate.VerifyCatalogPrefixSchema(context.Background(), db, migrate.SQLite, 4); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v4 fixture) error = %v", err)
	}
	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{DB: db, Dialect: migrate.SQLite, Clock: dependencies.Clock, Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(v4 fixture) error = %v", err)
	}
	if err := maintenance.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	config.BootstrapSecret = nil
	listenCalls := 0
	operatorDependencies := testDependencies()
	operatorDependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return nil, errors.New("operator must not listen")
	}
	var output bytes.Buffer
	operatorDependencies.Output = &output
	if err := runResourceAuthorityTransition(context.Background(), config, operatorDependencies, "linux", ""); err != nil {
		t.Fatalf("runResourceAuthorityTransition(inspect) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	digest := strings.TrimSpace(output.String())
	if len(digest) != sha256.Size*2 || strings.ToLower(digest) != digest {
		t.Fatalf("inspection digest = %q", digest)
	}
	output.Reset()
	if err := runResourceAuthorityTransition(context.Background(), config, operatorDependencies, "linux", ""); err != nil || strings.TrimSpace(output.String()) != digest {
		t.Fatalf("second inspection = %q, %v; want %q", strings.TrimSpace(output.String()), err, digest)
	}
	if listenCalls != 0 {
		t.Fatalf("operator listener calls = %d, want 0", listenCalls)
	}
	if err := runResourceAuthorityTransition(context.Background(), config, operatorDependencies, "linux", strings.Repeat("0", sha256.Size*2)); !errors.Is(err, authn.ErrInvalidInput) {
		t.Fatalf("runResourceAuthorityTransition(wrong digest) error = %v, want ErrInvalidInput", err)
	}

	db = openPreparedDatabase(t, config.DatabaseSource)
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET original_filename = 'changed-after-inspection.bin' WHERE id = ?`, upload.ResourceID); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runResourceAuthorityTransition(context.Background(), config, operatorDependencies, "linux", digest); !errors.Is(err, authn.ErrInvalidInput) {
		t.Fatalf("runResourceAuthorityTransition(changed inventory) error = %v, want ErrInvalidInput", err)
	}

	db = openPreparedDatabase(t, config.DatabaseSource)
	var migrations, audits, markerTables int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'm2_resource_projection_versions'`).Scan(&markerTables); err != nil {
		t.Fatal(err)
	}
	if migrations != 4 || audits != auditCount || markerTables != 0 {
		t.Fatalf("rejected operator attempts changed ledger=%d audits=%d marker tables=%d", migrations, audits-auditCount, markerTables)
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET original_filename = 'authority.bin' WHERE id = ?`, upload.ResourceID); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runResourceAuthorityTransition(context.Background(), config, operatorDependencies, "linux", digest); err != nil {
		t.Fatalf("runResourceAuthorityTransition(apply) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if err := runResourceAuthorityTransition(context.Background(), config, operatorDependencies, "linux", digest); !errors.Is(err, migrate.ErrResourceAuthorityTransitionComplete) {
		t.Fatalf("runResourceAuthorityTransition(repeat) error = %v, want complete", err)
	}
	output.Reset()
	if err := runLegacyTokenAuthorityTransition(context.Background(), config, operatorDependencies, "linux", ""); err != nil {
		t.Fatalf("runLegacyTokenAuthorityTransition(inspect) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	legacyTokenDigest := strings.TrimSpace(output.String())
	if len(legacyTokenDigest) != sha256.Size*2 || strings.ToLower(legacyTokenDigest) != legacyTokenDigest {
		t.Fatalf("legacy token inspection digest = %q", legacyTokenDigest)
	}
	if err := runLegacyTokenAuthorityTransition(context.Background(), config, operatorDependencies, "linux", legacyTokenDigest); err != nil {
		t.Fatalf("runLegacyTokenAuthorityTransition(apply) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if listenCalls != 0 {
		t.Fatalf("operator listener calls = %d, want 0", listenCalls)
	}

	startupDependencies := testDependencies()
	startupListenCalls := 0
	startupDependencies.Listen = func(string, string) (net.Listener, error) {
		startupListenCalls++
		return newBlockingListener(), nil
	}
	runtime, err := build(context.Background(), config, startupDependencies, "linux")
	if runtime != nil || !errors.Is(err, migrate.ErrContentAuthorityTransitionRequired) || startupListenCalls != 0 {
		if runtime != nil {
			_ = runtime.Close()
		}
		t.Fatalf("Build(before Content Authority transition) = %v, %v; listener calls=%d", runtime, err, startupListenCalls)
	}
	output.Reset()
	if err := runContentAuthorityTransition(context.Background(), config, operatorDependencies, "linux", ""); err != nil {
		t.Fatalf("runContentAuthorityTransition(inspect) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	contentDigest := strings.TrimSpace(output.String())
	if len(contentDigest) != sha256.Size*2 || strings.ToLower(contentDigest) != contentDigest {
		t.Fatalf("content authority inspection digest = %q", contentDigest)
	}
	if err := runContentAuthorityTransition(context.Background(), config, operatorDependencies, "linux", contentDigest); err != nil {
		t.Fatalf("runContentAuthorityTransition(apply) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if listenCalls != 0 {
		t.Fatalf("operator listener calls after Content Authority transition = %d, want 0", listenCalls)
	}
	output.Reset()
	if err := runShareAuthorityTransition(context.Background(), config, operatorDependencies, "linux", ""); err != nil {
		t.Fatalf("runShareAuthorityTransition(inspect) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	shareDigest := strings.TrimSpace(output.String())
	if len(shareDigest) != sha256.Size*2 || strings.ToLower(shareDigest) != shareDigest {
		t.Fatalf("share authority inspection digest = %q", shareDigest)
	}
	if err := runShareAuthorityTransition(context.Background(), config, operatorDependencies, "linux", shareDigest); err != nil {
		t.Fatalf("runShareAuthorityTransition(apply) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	runtime, err = build(context.Background(), config, startupDependencies, "linux")
	if err != nil {
		t.Fatalf("Build(after Content Authority transition) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if startupListenCalls != 1 {
		_ = runtime.Close()
		t.Fatalf("normal startup listener calls = %d, want 1", startupListenCalls)
	}
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyTokenAuthorityOperatorRoutesTransitionInstalledV6(t *testing.T) {
	environ := append(validDirectEnvironment(t), "GFP_BOOTSTRAP_SECRET="+encodedTestSecret(6))
	config, err := ParseConfig(nil, environ)
	if err != nil {
		t.Fatal(err)
	}
	dependencies := testDependencies()
	db := createInstalledV1Database(t, config, dependencies)
	err = migrate.Apply(context.Background(), db, migrate.SQLite)
	if !errors.Is(err, migrate.ErrLegacyTokenAuthorityTransitionRequired) {
		t.Fatalf("prepare installed v6 error = %v, want transition required", err)
	}
	if err := migrate.VerifyCatalogPrefixSchema(context.Background(), db, migrate.SQLite, 6); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v6 fixture) error = %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.EraseSecrets()
	environ = removeEnvironment(environ, "GFP_BOOTSTRAP_SECRET")

	listenCalls := 0
	operatorDependencies := testDependencies()
	operatorDependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return nil, errors.New("operator must not listen")
	}
	var output bytes.Buffer
	operatorDependencies.Output = &output
	inspectArgs := []string{"operator", "legacy-token-authority-inspect"}
	if err := run(context.Background(), inspectArgs, environ, operatorDependencies, "linux"); err != nil {
		t.Fatalf("run(legacy token inspect) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	digest := strings.TrimSpace(output.String())
	if len(digest) != sha256.Size*2 || strings.ToLower(digest) != digest {
		t.Fatalf("legacy token inspection digest = %q", digest)
	}
	output.Reset()
	if err := run(context.Background(), inspectArgs, environ, operatorDependencies, "linux"); err != nil || strings.TrimSpace(output.String()) != digest {
		t.Fatalf("second legacy token inspection = %q, %v; want %q", strings.TrimSpace(output.String()), err, digest)
	}
	wrongDigest := strings.Repeat("0", sha256.Size*2)
	if wrongDigest == digest {
		wrongDigest = strings.Repeat("1", sha256.Size*2)
	}
	transitionArgs := []string{"operator", "legacy-token-authority-transition", wrongDigest}
	if err := run(context.Background(), transitionArgs, environ, operatorDependencies, "linux"); !errors.Is(err, authn.ErrInvalidInput) {
		t.Fatalf("run(legacy token transition wrong digest) error = %v, want ErrInvalidInput", err)
	}
	db = openPreparedDatabase(t, config.DatabaseSource)
	if startupTableExists(t, db, "m3_groups") {
		t.Fatal("rejected legacy token transition created v7 tables")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	transitionArgs[2] = digest
	if err := run(context.Background(), transitionArgs, environ, operatorDependencies, "linux"); err != nil {
		t.Fatalf("run(legacy token transition) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if listenCalls != 0 {
		t.Fatalf("operator listener calls = %d, want 0", listenCalls)
	}
	db = openPreparedDatabase(t, config.DatabaseSource)
	preflight, err := inspectMigrationPreflight(context.Background(), db, migrate.SQLite)
	if err != nil || preflight.current {
		t.Fatalf("post-transition v7 preflight = %+v, %v; want clean non-current boundary", preflight, err)
	}
	if err := migrate.VerifyCatalogPrefixSchema(context.Background(), db, migrate.SQLite, 7); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(post-transition v7) error = %v", err)
	}
	for _, table := range []string{
		"m3_groups", "m3_user_group_memberships", "m3_user_policy_overrides", "m3_api_tokens", "m3_api_token_scopes", "m3_api_token_authority",
	} {
		if !startupTableExists(t, db, table) {
			t.Errorf("transitioned v7 inventory is missing %q", table)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	output.Reset()
	contentInspectArgs := []string{"operator", "content-authority-inspect"}
	if err := run(context.Background(), contentInspectArgs, environ, operatorDependencies, "linux"); err != nil {
		t.Fatalf("run(content authority inspect) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	contentDigest := strings.TrimSpace(output.String())
	if len(contentDigest) != sha256.Size*2 || strings.ToLower(contentDigest) != contentDigest {
		t.Fatalf("content authority inspection digest = %q", contentDigest)
	}
	if err := run(context.Background(), []string{"operator", "content-authority-transition", contentDigest}, environ, operatorDependencies, "linux"); err != nil {
		t.Fatalf("run(content authority transition) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if listenCalls != 0 {
		t.Fatalf("operator listener calls after content transition = %d, want 0", listenCalls)
	}
	db = openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	preflight, err = inspectMigrationPreflight(context.Background(), db, migrate.SQLite)
	if err != nil || preflight.current {
		t.Fatalf("post-content-transition v9 preflight = %+v, %v; want clean non-current boundary", preflight, err)
	}
}

func rewriteStartupResourceCreateAsV4(t *testing.T, db *sql.DB, config Config, upload intake.Result) {
	t.Helper()
	var ownerID, eventID, occurredAt int64
	var artifactID, authMethod, targetType, targetID, action, result, reason, requestID, source string
	var beforeJSON, previousHash []byte
	if err := db.QueryRow(`SELECT user_id, artifact_id FROM m1_upload_intakes WHERE id = ?`, upload.ResourceID).Scan(&ownerID, &artifactID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT event_id, occurred_at, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, previous_hash FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action = 'resource.create'`, fmt.Sprint(upload.ResourceID)).Scan(
		&eventID, &occurredAt, &authMethod, &targetType, &targetID, &action, &result, &reason, &requestID, &source, &beforeJSON, &previousHash); err != nil {
		t.Fatal(err)
	}
	var headID int64
	if err := db.QueryRow(`SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&headID); err != nil || headID != eventID {
		t.Fatalf("resource.create event/head = %d/%d, %v", eventID, headID, err)
	}
	binding := startupLegacyHMAC(config.Keys.Audit, "resource-artifact-v2", startupLegacyInt64(upload.ResourceID), startupLegacyInt64(ownerID), []byte(upload.StorageKey), []byte(artifactID), []byte(upload.ArtifactIdentity), startupLegacyInt64(upload.Size), []byte(upload.SHA256))
	afterJSON, err := json.Marshal(map[string]interface{}{"binding": hex.EncodeToString(binding), "owner_id": ownerID, "sha256": upload.SHA256, "size": upload.Size})
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := json.Marshal(startupLegacyAuditEvent{
		EventID: eventID, OccurredAt: occurredAt, ActorUserID: &ownerID, AuthMethod: authMethod, TargetType: targetType, TargetID: targetID,
		Action: action, Result: result, Reason: reason, RequestID: requestID, Source: source, Before: json.RawMessage(beforeJSON), After: json.RawMessage(afterJSON),
	})
	if err != nil {
		t.Fatal(err)
	}
	eventHash := startupLegacyHMAC(config.Keys.Audit, "audit-event", previousHash, canonical)
	anchor := startupLegacyHMAC(config.Keys.Audit, "audit-head-anchor", startupLegacyInt64(1), startupLegacyInt64(eventID), eventHash)
	if result, err := db.Exec(`UPDATE m1_audit_events SET after_json = ?, event_hash = ? WHERE event_id = ?`, afterJSON, eventHash, eventID); err != nil {
		t.Fatal(err)
	} else if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		t.Fatalf("rewritten resource.create rows = %d, %v", changed, err)
	}
	if result, err := db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1 AND last_event_id = ?`, eventHash, anchor, eventID); err != nil {
		t.Fatal(err)
	} else if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		t.Fatalf("rewritten audit head rows = %d, %v", changed, err)
	}
}

func TestBuildRejectsWrongAuthorityKeyBeforePendingMigrations(t *testing.T) {
	for _, test := range startupAuthorityKeyMutations() {
		t.Run(test.name, func(t *testing.T) {
			config := validStartupConfig(t, ProxyMode)
			dependencies := testDependencies()
			db := createInstalledV1Database(t, config, dependencies)
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			config.BootstrapSecret = nil
			test.mutate(&config)
			listenCalls := 0
			dependencies.Listen = func(string, string) (net.Listener, error) {
				listenCalls++
				return newBlockingListener(), nil
			}
			if runtime, err := build(context.Background(), config, dependencies, "linux"); runtime != nil || !errors.Is(err, authn.ErrAuditIntegrity) || listenCalls != 0 {
				if runtime != nil {
					_ = runtime.Close()
				}
				t.Fatalf("Build(v1 wrong authority key) = %v, %v; listener calls=%d", runtime, err, listenCalls)
			}
			db = openPreparedDatabase(t, config.DatabaseSource)
			defer db.Close()
			var migrations int64
			if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil || migrations != 1 {
				t.Fatalf("migration rows after wrong authority key = %d, %v; want 1", migrations, err)
			}
			if sqliteColumnExists(t, db, "m1_upload_intakes", "artifact_expected") || startupTableExists(t, db, "m2_resources") {
				t.Fatal("wrong authority key allowed pending migration mutation")
			}
		})
	}
}

func TestBuildRejectsV1SchemaDriftBeforePendingMigrations(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledV1Database(t, config, dependencies)
	created := dependencies.Clock().UnixMicro()
	if _, err := db.Exec(`INSERT INTO m1_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, revoked_at, last_used_at, created_at) VALUES (?, ?, 'startup-token', 1, 1, 'legacy', 'read', NULL, NULL, NULL, ?)`, bytes.Repeat([]byte{0x83}, 16), bytes.Repeat([]byte{0x84}, 32), created); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP INDEX m1_sessions_expiry_idx`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	config.BootstrapSecret = nil
	listenCalls := 0
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return newBlockingListener(), nil
	}
	if runtime, err := build(context.Background(), config, dependencies, "linux"); runtime != nil || !errors.Is(err, migrate.ErrSchemaDrift) || listenCalls != 0 {
		if runtime != nil {
			_ = runtime.Close()
		}
		t.Fatalf("Build(v1 schema drift) = %v, %v; listener calls=%d", runtime, err, listenCalls)
	}

	db = openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	var migrations int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil || migrations != 1 {
		t.Fatalf("migration rows after schema drift = %d, %v; want 1", migrations, err)
	}
	var expiresAt, revokedAt sql.NullInt64
	if err := db.QueryRow(`SELECT expires_at, revoked_at FROM m1_api_tokens WHERE name = 'legacy'`).Scan(&expiresAt, &revokedAt); err != nil || expiresAt.Valid || revokedAt.Valid {
		t.Fatalf("legacy token expiry/revocation = %v/%v, %v; want NULL/NULL", expiresAt, revokedAt, err)
	}
	if sqliteColumnExists(t, db, "m1_upload_intakes", "artifact_expected") || startupTableExists(t, db, "m2_resources") || startupTableExists(t, db, "m2_resource_shares") {
		t.Fatal("schema drift allowed pending migration mutation")
	}
}

func TestBuildRejectsShareProjectionTamperingBeforeListening(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	dependencies.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	first, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	encodedSecret := base64.RawURLEncoding.EncodeToString(config.BootstrapSecret)
	body := strings.NewReader(`{"username":"admin","password":"correct horse battery staple","bootstrap_secret":"` + encodedSecret + `"}`)
	request := trustedProxyRequest(http.MethodPost, "/bootstrap")
	request.Body = io.NopCloser(body)
	request.ContentLength = int64(body.Len())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Length", fmt.Sprint(body.Len()))
	response := httptest.NewRecorder()
	first.Server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		_ = first.Close()
		t.Fatalf("bootstrap status/body = %d/%q", response.Code, response.Body.String())
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	db := openPreparedDatabase(t, config.DatabaseSource)
	if _, err := db.Exec(`UPDATE m6_share_authority SET legacy_inventory_digest = ? WHERE id = 1`, strings.Repeat("7", 64)); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	config.BootstrapSecret = nil
	listenCalls := 0
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return newBlockingListener(), nil
	}
	if runtime, err := build(context.Background(), config, dependencies, "linux"); runtime != nil || !errors.Is(err, authn.ErrAuditIntegrity) || listenCalls != 0 {
		if runtime != nil {
			_ = runtime.Close()
		}
		t.Fatalf("Build(tampered Share projection) = %v, %v; listener calls=%d", runtime, err, listenCalls)
	}
}

func TestBuildRejectsUserAuthorityTamperingBeforeListening(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledCurrentDatabase(t, config, dependencies)
	if _, err := db.Exec(`UPDATE m1_users SET password_hash = ? WHERE username = 'admin'`, []byte("tampered-verifier")); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	listenCalls := 0
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return newBlockingListener(), nil
	}
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if runtime != nil {
		_ = runtime.Close()
	}
	if runtime != nil || !errors.Is(err, authn.ErrAuditIntegrity) || listenCalls != 0 {
		t.Fatalf("Build(tampered user authority) = %v, %v; listener calls=%d", runtime, err, listenCalls)
	}
}

func TestBuildDatabaseLeaseExcludesSecondRuntimeAndReleasesOnClose(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	firstDependencies := testDependencies()
	firstDependencies.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	first, err := build(context.Background(), config, firstDependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}

	secondListenCalls := 0
	secondDependencies := testDependencies()
	secondDependencies.Listen = func(string, string) (net.Listener, error) {
		secondListenCalls++
		return newBlockingListener(), nil
	}
	second, err := build(context.Background(), config, secondDependencies, "linux")
	if second != nil || !errors.Is(err, errDatabaseLeaseHeld) || secondListenCalls != 0 {
		if second != nil {
			_ = second.Close()
		}
		_ = first.Close()
		t.Fatalf("second Build() = %v, %v; listen calls=%d", second, err, secondListenCalls)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	third, err := build(context.Background(), config, secondDependencies, "linux")
	if err != nil {
		t.Fatalf("Build() after lease release error = %v", err)
	}
	if err := third.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBuildInstalledReentryRejectsSecretAndSucceedsWithoutIt(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	firstListener := newBlockingListener()
	dependencies.Listen = func(string, string) (net.Listener, error) { return firstListener, nil }
	first, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}

	encodedSecret := base64.RawURLEncoding.EncodeToString(config.BootstrapSecret)
	body := strings.NewReader(`{"username":"admin","password":"correct horse battery staple","bootstrap_secret":"` + encodedSecret + `"}`)
	request := trustedProxyRequest(http.MethodPost, "/bootstrap")
	request.Body = io.NopCloser(body)
	request.ContentLength = int64(body.Len())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Length", fmt.Sprint(body.Len()))
	response := httptest.NewRecorder()
	first.Server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		_ = first.Close()
		t.Fatalf("bootstrap status/body = %d/%q", response.Code, response.Body.String())
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	secondDependencies := testDependencies()
	secondDependencies.Random = bytes.NewReader(bytes.Repeat([]byte{0x7b}, 1<<20))
	secondDependencies.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	if runtime, err := build(context.Background(), config, secondDependencies, "linux"); runtime != nil || !errors.Is(err, ErrBootstrapForbidden) {
		if runtime != nil {
			_ = runtime.Close()
		}
		t.Fatalf("installed Build with secret = %v, %v; want forbidden", runtime, err)
	}

	config.BootstrapSecret = nil
	second, err := build(context.Background(), config, secondDependencies, "linux")
	if err != nil {
		t.Fatalf("installed Build without secret error = %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRebindOperatorNeverListensAndLeavesNormalStartupValid(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	dependencies.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	first, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	encodedSecret := base64.RawURLEncoding.EncodeToString(config.BootstrapSecret)
	body := strings.NewReader(`{"username":"admin","password":"correct horse battery staple","bootstrap_secret":"` + encodedSecret + `"}`)
	request := trustedProxyRequest(http.MethodPost, "/bootstrap")
	request.Body = io.NopCloser(body)
	request.ContentLength = int64(body.Len())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Length", fmt.Sprint(body.Len()))
	response := httptest.NewRecorder()
	first.Server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		_ = first.Close()
		t.Fatalf("bootstrap status/body = %d/%q", response.Code, response.Body.String())
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	listenCalls := 0
	operatorDependencies := testDependencies()
	operatorDependencies.ReadHiddenPassword = func() ([]byte, error) { return []byte("new recovery password for restore"), nil }
	operatorDependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return nil, errors.New("operator must not listen")
	}
	if err := runRestoreRebind(context.Background(), config, operatorDependencies, "linux", "admin", ""); err != nil {
		t.Fatalf("runRestoreRebind() error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if listenCalls != 0 {
		t.Fatalf("operator listener calls = %d, want 0", listenCalls)
	}

	restartedDependencies := testDependencies()
	restartedDependencies.Random = bytes.NewReader(bytes.Repeat([]byte{0x7b}, 1<<20))
	restartedDependencies.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	restarted, err := build(context.Background(), config, restartedDependencies, "linux")
	if err != nil {
		t.Fatalf("normal startup after restore rebind error = %v", err)
	}
	if err := restarted.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRebindRejectsWrongAuthorityKeyBeforeMutation(t *testing.T) {
	for _, test := range startupAuthorityKeyMutations() {
		t.Run(test.name, func(t *testing.T) {
			config := validStartupConfig(t, ProxyMode)
			dependencies := testDependencies()
			db := createInstalledCurrentDatabase(t, config, dependencies)
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			config.BootstrapSecret = nil
			test.mutate(&config)
			listenCalls := 0
			dependencies.Listen = func(string, string) (net.Listener, error) {
				listenCalls++
				return nil, errors.New("operator must not listen")
			}
			err := runRestoreRebind(context.Background(), config, dependencies, "linux", "admin", "")
			if !errors.Is(err, authn.ErrAuditIntegrity) || listenCalls != 0 {
				t.Fatalf("runRestoreRebind(wrong authority key) error = %v (cause %v); listener calls=%d", err, errors.Unwrap(err), listenCalls)
			}
			db = openPreparedDatabase(t, config.DatabaseSource)
			defer db.Close()
			var restoreEvents int64
			if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action IN ('operator.restore_begin', 'operator.restore_finalize')`).Scan(&restoreEvents); err != nil || restoreEvents != 0 {
				t.Fatalf("restore events after wrong authority key = %d, %v; want 0", restoreEvents, err)
			}
		})
	}
}

func TestRestoreRebindRecoversInterruptedUploadBeforeRestoreInterval(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := migratedDatabase(t, config.DatabaseSource)
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: dependencies.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, BootstrapSecret: append([]byte(nil), config.BootstrapSecret...),
		SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnsureInstallState(context.Background()); err != nil {
		t.Fatal(err)
	}
	audit := authn.AuditMetadata{RequestID: "0123456789abcdef0123456789abcdef", Source: authn.SourceWeb}
	if _, err := manager.BootstrapNetwork(context.Background(), authn.BootstrapNetworkRequest{
		BootstrapRequest: authn.BootstrapRequest{Username: "admin", Password: []byte("correct horse battery staple"), Audit: audit},
		Secret:           append([]byte(nil), config.BootstrapSecret...),
	}); err != nil {
		t.Fatal(err)
	}
	preauth, err := manager.BeginLogin(context.Background(), audit)
	if err != nil {
		t.Fatal(err)
	}
	session, err := manager.Login(context.Background(), authn.LoginRequest{Username: "admin", Password: []byte("correct horse battery staple"), PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: audit})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := manager.BindActor(context.Background(), session.Session.Actor, audit)
	if err != nil {
		t.Fatal(err)
	}
	service, err := intake.New(config.IntakeRoot, &panicBeforeCommitStore{Store: manager.IntakeStore()}, sufficientTestCapacity(), manager.IntakeAudit(), rand.Reader, intake.Options{MaxFileSize: config.MaxUploadBytes})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("interrupted restored upload")
	func() {
		defer func() {
			if recovered := recover(); recovered != panicBeforeCommit {
				t.Fatalf("upload panic = %v, want %q", recovered, panicBeforeCommit)
			}
		}()
		size := int64(len(payload))
		_, _ = service.Upload(context.Background(), intake.Request{Principal: actor, OriginalFilename: "interrupted.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	}()
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	var storageKey string
	if err := db.QueryRow(`SELECT storage_key FROM m1_upload_intakes WHERE status = 'reserved'`).Scan(&storageKey); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	config.BootstrapSecret = nil
	operatorDependencies := testDependencies()
	operatorDependencies.ReadHiddenPassword = func() ([]byte, error) { return []byte("new recovery password for restore"), nil }
	operatorDependencies.Listen = func(string, string) (net.Listener, error) {
		t.Fatal("operator attempted to listen")
		return nil, nil
	}
	if err := runRestoreRebind(context.Background(), config, operatorDependencies, "linux", "admin", ""); err != nil {
		var startupErr *StartupError
		if !errors.As(err, &startupErr) || startupErr.Stage != "reconcile interrupted restored uploads" {
			t.Fatalf("first runRestoreRebind() error = %v (cause %v)", err, errors.Unwrap(err))
		}
		if err := runRestoreRebind(context.Background(), config, operatorDependencies, "linux", "admin", ""); err != nil {
			t.Fatalf("rerun after cleanup confirmation error = %v (cause %v)", err, errors.Unwrap(err))
		}
	}
	db = openPreparedDatabase(t, config.DatabaseSource)
	var status string
	var artifactExpected, recoveryID, beginID, finalizeID int64
	if err := db.QueryRow(`SELECT status, CASE WHEN artifact_expected = '1' THEN 1 ELSE 0 END FROM m1_upload_intakes WHERE storage_key = ?`, storageKey).Scan(&status, &artifactExpected); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT event_id FROM m1_audit_events WHERE action = 'upload.recovery_rolled_back' AND target_id = ?`, storageKey).Scan(&recoveryID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT MIN(event_id) FROM m1_audit_events WHERE action = 'operator.restore_begin'`).Scan(&beginID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT MIN(event_id) FROM m1_audit_events WHERE action = 'operator.restore_finalize'`).Scan(&finalizeID); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || artifactExpected != 0 || recoveryID <= 0 || recoveryID >= beginID || beginID >= finalizeID {
		t.Fatalf("restore recovery state = %q/%d events %d/%d/%d", status, artifactExpected, recoveryID, beginID, finalizeID)
	}
	if _, err := os.Lstat(filepath.Join(config.IntakeRoot, intake.StagedDirectoryName, storageKey)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("interrupted staged file remains: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	rerunDependencies := testDependencies()
	rerunDependencies.ReadHiddenPassword = func() ([]byte, error) { return []byte("another recovery password for restore"), nil }
	if err := runRestoreRebind(context.Background(), config, rerunDependencies, "linux", "admin", ""); err != nil {
		t.Fatalf("rerun runRestoreRebind() error = %v (cause %v)", err, errors.Unwrap(err))
	}
	db = openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	var recoveryCount, beginCount, finalizeCount int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'upload.recovery_rolled_back'`).Scan(&recoveryCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_begin'`).Scan(&beginCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_finalize'`).Scan(&finalizeCount); err != nil {
		t.Fatal(err)
	}
	if recoveryCount != 1 || beginCount != 2 || finalizeCount != 2 {
		t.Fatalf("rerun audit counts recovery/begin/finalize = %d/%d/%d", recoveryCount, beginCount, finalizeCount)
	}
}

func TestRunRecognizesOnlyExactRestoreRebindCommand(t *testing.T) {
	for _, args := range [][]string{
		{"operator"},
		{"restore-rebind"},
		{"Operator", "restore-rebind"},
		{"operator", "restore-rebind", "extra"},
		{"legacy-seal"},
		{"operator", "legacy-seal"},
		{"Operator", "legacy-seal", "admin"},
		{"operator", "Legacy-seal", "admin"},
		{"operator", "legacy-seal", "admin", "extra"},
	} {
		if err := Run(context.Background(), args, nil, testDependencies()); !errors.Is(err, ErrInvalidStartupConfig) {
			t.Fatalf("Run(%q) error = %v, want ErrInvalidStartupConfig", args, err)
		}
	}
}

func TestLegacySealOperatorNeverListensAndRejectsModernInstallation(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledCurrentDatabase(t, config, dependencies)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	listenCalls := 0
	operatorDependencies := testDependencies()
	operatorDependencies.ReadHiddenPassword = func() ([]byte, error) { return []byte("new recovery administrator password"), nil }
	operatorDependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return nil, errors.New("operator must not listen")
	}
	err := runLegacySeal(context.Background(), config, operatorDependencies, "linux", "admin", "")
	var startupErr *StartupError
	if !errors.As(err, &startupErr) || startupErr.Stage != "seal legacy authority" || !errors.Is(err, authn.ErrAuditIntegrity) || listenCalls != 0 {
		t.Fatalf("runLegacySeal(modern database) error = %v (cause %v), stage=%v, listener calls=%d", err, errors.Unwrap(err), startupErr, listenCalls)
	}
	db = openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	var seals int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal'`).Scan(&seals); err != nil || seals != 0 {
		t.Fatalf("failed legacy seal events = %d, %v; want 0", seals, err)
	}
}

func TestLegacySealOperatorExactRouteSealsWithoutListening(t *testing.T) {
	environ := validDirectEnvironment(t)
	config, err := ParseConfig(nil, environ)
	if err != nil {
		t.Fatal(err)
	}
	defer config.EraseSecrets()
	createMinimalLegacyDatabase(t, config)
	listenCalls := 0
	dependencies := testDependencies()
	dependencies.ReadHiddenPassword = func() ([]byte, error) { return []byte("new recovery administrator password"), nil }
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return nil, errors.New("operator must not listen")
	}
	if err := run(context.Background(), []string{"operator", "legacy-seal", "admin"}, environ, dependencies, "linux"); err != nil {
		t.Fatalf("run(operator legacy-seal) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if listenCalls != 0 {
		t.Fatalf("operator listener calls = %d, want 0", listenCalls)
	}

	db := openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: dependencies.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	metadata := authn.AuditMetadata{RequestID: "startup-legacy-seal-login", Source: authn.SourceCLI}
	preauth, err := manager.BeginLogin(context.Background(), metadata)
	if err != nil {
		t.Fatal(err)
	}
	credentials, err := manager.Login(context.Background(), authn.LoginRequest{
		Username: "admin", Password: []byte("new recovery administrator password"),
		PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata,
	})
	if err != nil {
		t.Fatalf("Login(sealed recovery administrator) error = %v", err)
	}
	if _, err := manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(sealed startup route) error = %v", err)
	}
	policy, err := manager.ResolveEffectivePolicy(context.Background(), credentials.Session.Actor)
	if err != nil || policy.Group.SystemKey == nil || *policy.Group.SystemKey != authn.SystemGroupDefaultAdmin {
		t.Fatalf("ResolveEffectivePolicy(sealed startup route) = %+v, %v", policy, err)
	}
	var groups, memberships, overrides, authorities, transitions int64
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM m3_groups), (SELECT COUNT(*) FROM m3_user_group_memberships), (SELECT COUNT(*) FROM m3_user_policy_overrides), (SELECT COUNT(*) FROM m3_api_token_authority), (SELECT COUNT(*) FROM m1_audit_events WHERE action = 'api_token_authority.transition')`).Scan(&groups, &memberships, &overrides, &authorities, &transitions); err != nil {
		t.Fatal(err)
	}
	if groups != 2 || memberships != 1 || overrides != 1 || authorities != 1 || transitions != 1 {
		t.Fatalf("sealed startup P1 groups/memberships/overrides/authority/transitions = %d/%d/%d/%d/%d", groups, memberships, overrides, authorities, transitions)
	}
}

func TestRestoreRebindOperatorRejectsZeroClockBeforeOpeningDatabase(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	dependencies.Clock = func() time.Time { return time.Time{} }
	dependencies.Listen = func(string, string) (net.Listener, error) {
		t.Fatal("operator attempted to listen")
		return nil, nil
	}
	err := runRestoreRebind(context.Background(), config, dependencies, "linux", "admin", "")
	var startupErr *StartupError
	if !errors.As(err, &startupErr) || startupErr.Stage != "validate dependencies" {
		t.Fatalf("runRestoreRebind(zero clock) error = %v, want dependency-stage failure", err)
	}
}

func TestBuildRestartsAfterNondurablePreinstallDenial(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	dependencies.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	first, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}

	wrongSecret := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x7b}, 32))
	body := strings.NewReader(`{"username":"admin","password":"correct horse battery staple","bootstrap_secret":"` + wrongSecret + `"}`)
	request := trustedProxyRequest(http.MethodPost, "/bootstrap")
	request.Body = io.NopCloser(body)
	request.ContentLength = int64(body.Len())
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Length", fmt.Sprint(body.Len()))
	response := httptest.NewRecorder()
	first.Server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		_ = first.Close()
		t.Fatalf("wrong-secret bootstrap status/body = %d/%q", response.Code, response.Body.String())
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	listenCalls := 0
	restartedDependencies := testDependencies()
	restartedDependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return newBlockingListener(), nil
	}
	restarted, err := build(context.Background(), config, restartedDependencies, "linux")
	if err != nil {
		t.Fatalf("Build() after preinstall denial error = %v", err)
	}
	if listenCalls != 1 {
		_ = restarted.Close()
		t.Fatalf("listener calls = %d, want 1", listenCalls)
	}
	if err := restarted.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := OpenDatabase(context.Background(), migrate.SQLite, config.DatabaseSource)
	if err != nil {
		t.Fatal(err)
	}
	zero := make([]byte, 32)
	if _, err := db.Exec(`INSERT INTO m1_audit_events
		(event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash)
		VALUES (1, 1, NULL, 'bootstrap', 'bootstrap', 'invalid', 'auth.denied', 'denied', 'bootstrap_secret_rejected', 'corrupt-preinstall', 'api', '{}', '{}', ?, ?)`, zero, zero); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	listenCalls = 0
	if runtime, err := build(context.Background(), config, restartedDependencies, "linux"); runtime != nil || err == nil || listenCalls != 0 {
		if runtime != nil {
			_ = runtime.Close()
		}
		t.Fatalf("Build(orphan preinstall event) = %v, %v; listener calls=%d", runtime, err, listenCalls)
	}
}

func TestBuildListenFailureClosesReturnedListener(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	listener := newBlockingListener()
	dependencies := testDependencies()
	calls := 0
	dependencies.Listen = func(string, string) (net.Listener, error) {
		calls++
		return listener, errors.New("listen address detail")
	}
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if runtime != nil || err == nil || calls != 1 || listener.CloseCount() != 1 {
		t.Fatalf("Build() = %v, %v; calls/closes = %d/%d", runtime, err, calls, listener.CloseCount())
	}
	if strings.Contains(err.Error(), "listen address detail") {
		t.Fatalf("listen error leaked its cause: %q", err)
	}
}

func TestBuildRejectsProductionWindowsBeforeListen(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	calls := 0
	dependencies := testDependencies()
	dependencies.Listen = func(string, string) (net.Listener, error) {
		calls++
		return newBlockingListener(), nil
	}
	_, err := build(context.Background(), config, dependencies, "windows")
	if !errors.Is(err, ErrUnsupportedPlatform) || calls != 0 {
		t.Fatalf("Build() error/calls = %v/%d, want unsupported platform/0", err, calls)
	}
}

func TestRuntimeHandlerExcludesLegacyRoutesAndRequiresTrustedProxy(t *testing.T) {
	runtime := buildTestRuntime(t, ProxyMode)

	untrusted := httptest.NewRequest(http.MethodGet, "http://files.example/healthz", nil)
	untrusted.RemoteAddr = "198.51.100.10:4444"
	untrustedResponse := httptest.NewRecorder()
	runtime.Server.Handler.ServeHTTP(untrustedResponse, untrusted)
	if untrustedResponse.Code != http.StatusBadRequest {
		t.Fatalf("untrusted proxy status = %d, want %d", untrustedResponse.Code, http.StatusBadRequest)
	}
	if untrustedResponse.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("untrusted plaintext proxy response emitted HSTS")
	}
	if strings.Contains(strings.ToLower(untrustedResponse.Body.String()), "proxy") {
		t.Fatalf("untrusted proxy response disclosed policy: %q", untrustedResponse.Body.String())
	}

	index := trustedProxyRequest(http.MethodGet, "/")
	indexResponse := httptest.NewRecorder()
	runtime.Server.Handler.ServeHTTP(indexResponse, index)
	if indexResponse.Code != http.StatusOK || !strings.Contains(indexResponse.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("browser UI status/content type = %d/%q", indexResponse.Code, indexResponse.Header().Get("Content-Type"))
	}

	legacyPaths := []string{"/api/file/list", "/api/image/upload", "/static/index.html"}
	for _, path := range legacyPaths {
		request := trustedProxyRequest(http.MethodGet, path)
		response := httptest.NewRecorder()
		runtime.Server.Handler.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Errorf("legacy route %q status = %d, want %d", path, response.Code, http.StatusNotFound)
		}
	}

	health := trustedProxyRequest(http.MethodGet, "/healthz")
	healthResponse := httptest.NewRecorder()
	runtime.Server.Handler.ServeHTTP(healthResponse, health)
	if healthResponse.Code != http.StatusNoContent {
		t.Fatalf("trusted proxy health status = %d, want %d", healthResponse.Code, http.StatusNoContent)
	}
	if got := healthResponse.Header().Get("Strict-Transport-Security"); got != httpsecurity.StrictTransportPolicy {
		t.Fatalf("trusted proxy HSTS = %q, want %q", got, httpsecurity.StrictTransportPolicy)
	}
	ready := trustedProxyRequest(http.MethodGet, "/readyz")
	readyResponse := httptest.NewRecorder()
	runtime.Server.Handler.ServeHTTP(readyResponse, ready)
	if readyResponse.Code != http.StatusNoContent {
		t.Fatalf("trusted proxy readiness status = %d, want %d", readyResponse.Code, http.StatusNoContent)
	}
}

func TestBuildDirectModePreloadsTLSAndTrustsNoProxy(t *testing.T) {
	config := validStartupConfig(t, DirectMode)
	loaded := tls.Certificate{Certificate: [][]byte{{1, 2, 3}}}
	dependencies := testDependencies()
	dependencies.SecureLoadKeyPair = func(certFile, keyFile string) (tls.Certificate, error) {
		if certFile != config.TLSCertFile || keyFile != config.TLSKeyFile {
			t.Fatalf("LoadKeyPair(%q, %q)", certFile, keyFile)
		}
		return loaded, nil
	}
	listener := newBlockingListener()
	dependencies.Listen = func(string, string) (net.Listener, error) { return listener, nil }

	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	if runtime.Server.TLSConfig == nil || runtime.Server.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("TLS config = %#v", runtime.Server.TLSConfig)
	}
	if len(runtime.Server.TLSConfig.Certificates) != 1 || !bytes.Equal(runtime.Server.TLSConfig.Certificates[0].Certificate[0], loaded.Certificate[0]) {
		t.Fatalf("preloaded certificate = %#v", runtime.Server.TLSConfig.Certificates)
	}
	protocols := make(map[string]bool, len(runtime.Server.TLSConfig.NextProtos))
	for _, protocol := range runtime.Server.TLSConfig.NextProtos {
		protocols[protocol] = true
	}
	if !protocols["h2"] || !protocols["http/1.1"] || runtime.Server.TLSNextProto["h2"] == nil {
		t.Fatalf("HTTP/2 TLS configuration = NextProtos %q, TLSNextProto %#v", runtime.Server.TLSConfig.NextProtos, runtime.Server.TLSNextProto)
	}

	request := httptest.NewRequest(http.MethodGet, "https://files.example/not-a-route", nil)
	request.RemoteAddr = "198.51.100.10:4444"
	request.Header.Set("X-Forwarded-For", "203.0.113.20")
	request.Header.Set("X-Forwarded-Proto", "http")
	request.TLS = &tls.ConnectionState{}
	response := httptest.NewRecorder()
	runtime.Server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("direct route status = %d, want %d", response.Code, http.StatusNotFound)
	}
	if got := response.Header().Get("Strict-Transport-Security"); got != httpsecurity.StrictTransportPolicy {
		t.Fatalf("direct HSTS = %q, want %q", got, httpsecurity.StrictTransportPolicy)
	}
}

func TestBuildDirectHTTPDoesNotLoadTLSAndServesFullHTTP(t *testing.T) {
	config := validStartupConfig(t, DirectHTTPMode)
	dependencies := testDependencies()
	loadCalls := 0
	dependencies.SecureLoadKeyPair = func(string, string) (tls.Certificate, error) {
		loadCalls++
		return tls.Certificate{}, errors.New("must not load TLS")
	}
	listener := newBlockingListener()
	dependencies.Listen = func(string, string) (net.Listener, error) { return listener, nil }
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	if loadCalls != 0 || runtime.Server.TLSConfig != nil || runtime.serveTLS {
		t.Fatalf("direct HTTP TLS state = calls %d config %#v serveTLS %v", loadCalls, runtime.Server.TLSConfig, runtime.serveTLS)
	}
	r := httptest.NewRequest(http.MethodGet, "http://files.example/", nil)
	r.RemoteAddr = "198.51.100.10:4444"
	result := httptest.NewRecorder()
	runtime.Server.Handler.ServeHTTP(result, r)
	if result.Code != http.StatusOK || result.Header().Get("X-GFP-Insecure-Transport") != "true" || result.Header().Get("Strict-Transport-Security") != "" {
		t.Fatalf("direct HTTP response = %d insecure=%q HSTS=%q", result.Code, result.Header().Get("X-GFP-Insecure-Transport"), result.Header().Get("Strict-Transport-Security"))
	}
}

func TestBuildDirectDualDisablesHSTSOnHTTPAndHTTPS(t *testing.T) {
	runtime := buildTestRuntime(t, DirectDualMode)
	tests := []struct {
		name         string
		target       string
		wantStatus   int
		wantInsecure string
	}{
		{name: "HTTP normal", target: "http://files.example/", wantStatus: http.StatusOK, wantInsecure: "true"},
		{name: "HTTPS normal", target: "https://files.example/", wantStatus: http.StatusOK},
		{name: "HTTPS error", target: "https://files.example/not-a-route", wantStatus: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.target, nil)
			request.RemoteAddr = "198.51.100.10:4444"
			request.Header.Set("X-Forwarded-Proto", "https")
			response := httptest.NewRecorder()
			runtime.Server.Handler.ServeHTTP(response, request)
			if response.Code != test.wantStatus || response.Header().Get("X-GFP-Insecure-Transport") != test.wantInsecure || response.Header().Get("Strict-Transport-Security") != "" {
				t.Fatalf("response = %d insecure=%q HSTS=%q", response.Code, response.Header().Get("X-GFP-Insecure-Transport"), response.Header().Get("Strict-Transport-Security"))
			}
		})
	}
}

func TestRuntimeServeGracefulCancellation(t *testing.T) {
	for _, mode := range []Mode{ProxyMode, DirectMode, DirectHTTPMode, DirectDualMode} {
		t.Run(string(mode), func(t *testing.T) {
			runtime := buildTestRuntime(t, mode)
			listeners := runtimeBlockingListeners(t, runtime)
			ctx, cancel := context.WithCancel(context.Background())
			result := make(chan error, 1)
			go func() { result <- runtime.Serve(ctx) }()
			for _, listener := range listeners {
				waitForStartupSignal(t, listener.accepted, "server did not begin accepting")
			}
			cancel()
			select {
			case err := <-result:
				if err != nil {
					t.Fatalf("Serve() error = %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Serve() did not stop after cancellation")
			}
			for _, listener := range listeners {
				if listener.CloseCount() != 1 {
					t.Fatalf("listener close count = %d, want 1", listener.CloseCount())
				}
			}
			if err := runtime.db.Ping(); err == nil {
				t.Fatal("database remains open after Serve")
			}
			if err := runtime.Close(); err != nil {
				t.Fatalf("second close = %v", err)
			}
		})
	}
}

func TestRuntimeDirectDualServerFailureStopsPeerAndClosesSharedResources(t *testing.T) {
	runtime := buildTestRuntime(t, DirectDualMode)
	listeners := runtimeBlockingListeners(t, runtime)
	transition, err := runtime.httpListener.Prepare(context.Background(), authn.HTTPListenerEnabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := transition.Commit(); err != nil {
		t.Fatal(err)
	}
	httpListener := runtimeHTTPBlockingListener(t, runtime)
	result := make(chan error, 1)
	go func() { result <- runtime.Serve(context.Background()) }()
	for _, listener := range listeners {
		waitForStartupSignal(t, listener.accepted, "dual server did not begin accepting")
	}
	waitForStartupSignal(t, httpListener.accepted, "HTTP server did not begin accepting")
	serveFailure := errors.New("HTTP listener failure")
	httpListener.Fail(serveFailure)
	select {
	case err := <-result:
		if !errors.Is(err, serveFailure) {
			t.Fatalf("Serve() error = %v, want listener failure", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("HTTPS peer did not stop after HTTP server failure")
	}
	for _, listener := range listeners {
		if listener.CloseCount() != 1 {
			t.Fatalf("listener close count = %d, want 1", listener.CloseCount())
		}
	}
	if httpListener.CloseCount() != 1 {
		t.Fatalf("HTTP listener close count = %d, want 1", httpListener.CloseCount())
	}
	if err := runtime.db.Ping(); err == nil {
		t.Fatal("database remains open after server failure")
	}
}

func TestRuntimeStaticListenerUnexpectedClosedFailureIsNotNormalized(t *testing.T) {
	for _, mode := range []Mode{DirectHTTPSMode, DirectDualMode} {
		t.Run(string(mode), func(t *testing.T) {
			runtime := buildTestRuntime(t, mode)
			listener := runtimeBlockingListeners(t, runtime)[0]
			result := make(chan error, 1)
			go func() { result <- runtime.Serve(context.Background()) }()
			waitForStartupSignal(t, listener.accepted, "static listener did not begin accepting")
			listener.Fail(net.ErrClosed)
			select {
			case err := <-result:
				if !errors.Is(err, net.ErrClosed) {
					t.Fatalf("Serve() error = %v, want net.ErrClosed", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Runtime did not fail-stop after static listener closed")
			}
			if listener.CloseCount() != 1 {
				t.Fatalf("listener close count = %d, want 1", listener.CloseCount())
			}
			if err := runtime.db.Ping(); err == nil {
				t.Fatal("database remains open after static listener failure")
			}
		})
	}
}

func TestRuntimeDirectDualControlledDisableKeepsHTTPSAndAllowsNewGeneration(t *testing.T) {
	runtime := buildTestRuntime(t, DirectDualMode)
	httpsListener := runtimeBlockingListeners(t, runtime)[0]
	firstTransition, err := runtime.httpListener.Prepare(context.Background(), authn.HTTPListenerEnabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := firstTransition.Commit(); err != nil {
		t.Fatal(err)
	}
	firstHTTP := runtimeHTTPBlockingListener(t, runtime)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveResult := make(chan error, 1)
	go func() { serveResult <- runtime.Serve(ctx) }()
	waitForStartupSignal(t, httpsListener.accepted, "HTTPS server did not begin accepting")
	waitForStartupSignal(t, firstHTTP.accepted, "first HTTP generation did not begin accepting")

	disable, err := runtime.httpListener.Prepare(context.Background(), authn.HTTPListenerDisabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := disable.Commit(); err != nil {
		t.Fatal(err)
	}
	if runtime.httpListener.EffectiveState() != authn.HTTPListenerDisabled || firstHTTP.CloseCount() != 1 {
		t.Fatalf("disabled listener state/close count = %q/%d", runtime.httpListener.EffectiveState(), firstHTTP.CloseCount())
	}
	select {
	case err := <-serveResult:
		t.Fatalf("controlled HTTP disable stopped HTTPS runtime: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if httpsListener.CloseCount() != 0 {
		t.Fatalf("HTTPS listener closed during HTTP disable: %d", httpsListener.CloseCount())
	}

	enable, err := runtime.httpListener.Prepare(context.Background(), authn.HTTPListenerEnabled)
	if err != nil {
		t.Fatal(err)
	}
	secondHTTP := preparedHTTPBlockingListener(t, enable)
	if secondHTTP == firstHTTP {
		t.Fatal("HTTP re-enable reused a stopped generation")
	}
	if err := enable.Commit(); err != nil {
		t.Fatal(err)
	}
	waitForStartupSignal(t, secondHTTP.accepted, "second HTTP generation did not begin accepting")
	cancel()
	select {
	case err := <-serveResult:
		if err != nil {
			t.Fatalf("Serve() cancellation error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve() did not stop after cancellation")
	}
}

func TestDynamicHTTPListenerAbortReleasesPreparedBind(t *testing.T) {
	bound := newBlockingListener()
	controller := newDynamicHTTPListener("tcp", "127.0.0.1:3000", func(network, address string) (net.Listener, error) {
		if network != "tcp" || address != "127.0.0.1:3000" {
			t.Fatalf("Listen(%q, %q)", network, address)
		}
		return bound, nil
	})
	controller.setServerFactory(func() *http.Server { return newHTTPServer("127.0.0.1:3000", http.NotFoundHandler()) })
	transition, err := controller.Prepare(context.Background(), authn.HTTPListenerEnabled)
	if err != nil {
		t.Fatal(err)
	}
	if controller.EffectiveState() != authn.HTTPListenerDisabled || bound.CloseCount() != 0 {
		t.Fatal("prepared listener became effective before commit")
	}
	transition.Abort()
	if controller.EffectiveState() != authn.HTTPListenerDisabled || bound.CloseCount() != 1 {
		t.Fatalf("aborted listener state/close count = %q/%d", controller.EffectiveState(), bound.CloseCount())
	}
	if err := transition.Commit(); !errors.Is(err, errHTTPListenerTransition) {
		t.Fatalf("Commit() after Abort error = %v, want errHTTPListenerTransition", err)
	}
}

func TestDynamicHTTPListenerConcurrentPrepareHasSingleReservation(t *testing.T) {
	bound := newBlockingListener()
	listenEntered := make(chan struct{})
	releaseListen := make(chan struct{})
	controller := newDynamicHTTPListener("tcp", "127.0.0.1:3000", func(string, string) (net.Listener, error) {
		close(listenEntered)
		<-releaseListen
		return bound, nil
	})
	controller.setServerFactory(func() *http.Server { return newHTTPServer("127.0.0.1:3000", http.NotFoundHandler()) })
	type prepareResult struct {
		transition interface {
			Commit() error
			Abort()
		}
		err error
	}
	firstResult := make(chan prepareResult, 1)
	go func() {
		transition, err := controller.Prepare(context.Background(), authn.HTTPListenerEnabled)
		firstResult <- prepareResult{transition: transition, err: err}
	}()
	waitForStartupSignal(t, listenEntered, "first Prepare did not begin binding")
	if transition, err := controller.Prepare(context.Background(), authn.HTTPListenerEnabled); transition != nil || !errors.Is(err, errHTTPListenerTransition) {
		t.Fatalf("concurrent Prepare() = %T, %v; want one rejected reservation", transition, err)
	}
	close(releaseListen)
	first := <-firstResult
	if first.err != nil || first.transition == nil {
		t.Fatalf("first Prepare() = %T, %v", first.transition, first.err)
	}
	first.transition.Abort()
	if bound.CloseCount() != 1 {
		t.Fatalf("reserved listener close count = %d, want 1", bound.CloseCount())
	}
}

func TestDynamicHTTPListenerBindFailureRollsBackReservation(t *testing.T) {
	wantErr := errors.New("bind failed")
	bound := newBlockingListener()
	calls := 0
	controller := newDynamicHTTPListener("tcp", "127.0.0.1:3000", func(string, string) (net.Listener, error) {
		calls++
		if calls == 1 {
			return nil, wantErr
		}
		return bound, nil
	})
	controller.setServerFactory(func() *http.Server { return newHTTPServer("127.0.0.1:3000", http.NotFoundHandler()) })
	if transition, err := controller.Prepare(context.Background(), authn.HTTPListenerEnabled); transition != nil || !errors.Is(err, wantErr) {
		t.Fatalf("first Prepare() = %T, %v", transition, err)
	}
	transition, err := controller.Prepare(context.Background(), authn.HTTPListenerEnabled)
	if err != nil {
		t.Fatalf("Prepare() after bind failure error = %v", err)
	}
	transition.Abort()
	if calls != 2 || bound.CloseCount() != 1 {
		t.Fatalf("retry calls/close count = %d/%d", calls, bound.CloseCount())
	}
}

func TestDynamicHTTPListenerRealFailureRemainsFatalDuringStop(t *testing.T) {
	generation := &dynamicHTTPGeneration{done: make(chan struct{})}
	generation.requestStop()
	wantErr := errors.New("accept failed")
	if unexpected := generation.complete(wantErr); !unexpected {
		t.Fatal("real Serve failure was classified as a controlled stop")
	}
}

func TestDynamicHTTPListenerUnexpectedExitRetainsGenerationUntilShutdown(t *testing.T) {
	bound := newBlockingListener()
	controller := newDynamicHTTPListener("tcp", "127.0.0.1:3000", func(string, string) (net.Listener, error) {
		return bound, nil
	})
	controller.setServerFactory(func() *http.Server { return newHTTPServer("127.0.0.1:3000", http.NotFoundHandler()) })
	transition, err := controller.Prepare(context.Background(), authn.HTTPListenerEnabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := transition.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := controller.Start(); err != nil {
		t.Fatal(err)
	}
	waitForStartupSignal(t, bound.accepted, "HTTP listener did not begin accepting")
	wantErr := errors.New("unexpected accept failure")
	bound.Fail(wantErr)
	select {
	case err := <-controller.Failures():
		if !errors.Is(err, wantErr) {
			t.Fatalf("failure = %v, want %v", err, wantErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("HTTP listener failure was not reported")
	}
	controller.mu.Lock()
	retained := controller.current != nil
	controller.mu.Unlock()
	if !retained {
		t.Fatal("failed generation was released before process shutdown")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := controller.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	controller.mu.Lock()
	retained = controller.current != nil
	controller.mu.Unlock()
	if retained || bound.CloseCount() != 1 {
		t.Fatalf("shutdown retained generation/close count = %v/%d", retained, bound.CloseCount())
	}
}

func TestBuildDirectDualRestoresDurableEnabledHTTPAfterRestart(t *testing.T) {
	config := validStartupConfig(t, DirectDualMode)
	dependencies := testDependencies()
	enableInstalledDualHTTP(t, config, dependencies)
	config.BootstrapSecret = nil
	httpsListener, httpListener := newBlockingListener(), newBlockingListener()
	var addresses []string
	dependencies.Listen = func(_ string, address string) (net.Listener, error) {
		addresses = append(addresses, address)
		switch address {
		case config.HTTPSAddress:
			return httpsListener, nil
		case config.HTTPAddress:
			return httpListener, nil
		default:
			t.Fatalf("unexpected listener address %q", address)
			return nil, nil
		}
	}
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(addresses, []string{config.HTTPSAddress, config.HTTPAddress}) || runtime.HTTPServer != nil || runtime.HTTPSServer == nil || runtime.httpListener.EffectiveState() != authn.HTTPListenerEnabled {
		_ = runtime.Close()
		t.Fatalf("restart addresses/servers/state = %v %p/%p %q", addresses, runtime.HTTPServer, runtime.HTTPSServer, runtime.httpListener.EffectiveState())
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- runtime.Serve(ctx) }()
	waitForStartupSignal(t, httpsListener.accepted, "restarted HTTPS listener did not serve")
	waitForStartupSignal(t, httpListener.accepted, "restarted HTTP listener did not serve")
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("Serve() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("restarted dual runtime did not stop")
	}
}

func TestRuntimeCloseDrainsActiveHandlersBeforeDatabaseClose(t *testing.T) {
	runtime := buildTestRuntime(t, ProxyMode)
	authority := &trackedAuthorityCloser{closed: make(chan struct{})}
	runtime.authority = authority
	entered := make(chan struct{})
	release := make(chan struct{})
	handlerDone := make(chan error, 1)
	runtime.requests.handler = http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		if err := runtime.db.Ping(); err != nil {
			handlerDone <- err
			return
		}
		response.WriteHeader(http.StatusNoContent)
		handlerDone <- nil
	})

	go runtime.Server.Handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://files.example/healthz", nil))
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not start")
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- runtime.Close() }()
	select {
	case err := <-closeDone:
		t.Fatalf("Close() returned before active handler drained: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := runtime.db.Ping(); err != nil {
		t.Fatalf("database closed while handler was active: %v", err)
	}
	select {
	case <-authority.closed:
		t.Fatal("authority secrets erased while handler was active")
	default:
	}

	close(release)
	if err := <-handlerDone; err != nil {
		t.Fatalf("active handler lost database before completion: %v", err)
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close() did not finish after handler drained")
	}
	select {
	case <-authority.closed:
	default:
		t.Fatal("authority secrets were not erased after handler drain")
	}
	if authority.CloseCount() != 1 {
		t.Fatalf("authority close count = %d, want 1", authority.CloseCount())
	}
	if err := runtime.db.Ping(); err == nil {
		t.Fatal("database remains open after Close")
	}
}

type trackedAuthorityCloser struct {
	mu     sync.Mutex
	closed chan struct{}
	count  int
}

func (closer *trackedAuthorityCloser) Close() error {
	closer.mu.Lock()
	defer closer.mu.Unlock()
	closer.count++
	if closer.count == 1 {
		close(closer.closed)
	}
	return nil
}

func (closer *trackedAuthorityCloser) CloseCount() int {
	closer.mu.Lock()
	defer closer.mu.Unlock()
	return closer.count
}

func TestRuntimeCloseTimeoutRetainsDatabaseUntilHandlerExits(t *testing.T) {
	runtime := buildTestRuntime(t, ProxyMode)
	runtime.drainTimeout = 50 * time.Millisecond
	entered := make(chan struct{})
	release := make(chan struct{})
	runtime.requests.handler = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(entered)
		<-release
	})
	go runtime.Server.Handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://files.example/healthz", nil))
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not start")
	}
	started := time.Now()
	if err := runtime.Close(); !errors.Is(err, errRequestDrainTimeout) {
		t.Fatalf("Close() error = %v; want errRequestDrainTimeout", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("Close() remained blocked for %v", elapsed)
	}
	if err := runtime.db.Ping(); err != nil {
		t.Fatalf("database was released while handler remained active: %v", err)
	}

	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for runtime.db.Ping() == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := runtime.db.Ping(); err == nil {
		t.Fatal("database remained open after timed-out handler exited")
	}
}

func assertServerConfig(t *testing.T, server *http.Server) {
	t.Helper()
	if server.ReadHeaderTimeout != 5*time.Second || server.ReadTimeout != 0 ||
		server.WriteTimeout != 30*time.Minute || server.IdleTimeout != 60*time.Second ||
		server.MaxHeaderBytes != 32<<10 || !server.DisableGeneralOptionsHandler ||
		server.ErrorLog == nil || server.ErrorLog.Writer() != io.Discard {
		t.Fatalf("hardened server config = %#v", server)
	}
}

func validStartupConfig(t *testing.T, mode Mode) Config {
	t.Helper()
	root := filepath.Join(t.TempDir(), "intake")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	config := Config{
		Mode:            mode,
		Network:         "tcp",
		Address:         "127.0.0.1:0",
		DatabaseDialect: migrate.SQLite,
		DatabaseSource:  filepath.Join(t.TempDir(), "startup.db"),
		IntakeRoot:      root,
		HostPolicy:      httpsecurity.HostPolicyAllowlist,
		AllowedHosts:    []string{"files.example"},
		HTTPAccess:      HTTPAccessDisabled,
		Keys:            testKeys(),
		ShareHMACKey:    bytes.Repeat([]byte{0x66}, 32),
		BootstrapSecret: bytes.Repeat([]byte{0x55}, 32),
		MaxUploadBytes:  1 << 20,
		SessionIdle:     authn.SessionIdleLifetime,
		SessionAbsolute: authn.SessionAbsoluteLifetime,
	}
	if mode == DirectMode {
		config.TLSCertFile = filepath.Join(t.TempDir(), "server.crt")
		config.TLSKeyFile = filepath.Join(t.TempDir(), "server.key")
	} else if mode == ProxyMode {
		config.TrustedProxyCIDRs = []string{"127.0.0.0/8"}
	} else if mode == DirectHTTPMode {
		config.HTTPAccess = HTTPAccessFull
		config.InsecureHTTPAcknowledged = true
	} else if mode == DirectDualMode {
		config.Address = ""
		config.HTTPAddress = "127.0.0.1:3000"
		config.HTTPSAddress = "127.0.0.1:3443"
		config.TLSCertFile = filepath.Join(t.TempDir(), "server.crt")
		config.TLSKeyFile = filepath.Join(t.TempDir(), "server.key")
		config.HTTPAccess = HTTPAccessFull
		config.InsecureHTTPAcknowledged = true
	}
	return config
}

func testDependencies() Dependencies {
	return Dependencies{
		Random: bytes.NewReader(bytes.Repeat([]byte{0x7a}, 1<<20)),
		Clock: func() time.Time {
			return time.Date(2026, 7, 26, 12, 0, 0, 123456000, time.UTC)
		},
		Listen: func(string, string) (net.Listener, error) { return newBlockingListener(), nil },
		SecureLoadKeyPair: func(string, string) (tls.Certificate, error) {
			return tls.Certificate{Certificate: [][]byte{{1}}}, nil
		},
		ReadHiddenPassword: func() ([]byte, error) { return []byte("correct horse battery staple"), nil },
		AcquireDoctorLease: func(context.Context, Config) (io.Closer, error) { return noDoctorLease{}, nil },
		OpenDoctorDatabase: func(ctx context.Context, config Config) (*sql.DB, error) {
			return OpenDatabase(ctx, config.DatabaseDialect, config.DatabaseSource, config.MySQLCAFile)
		},
	}
}

func testKeys() authn.KeySet {
	return authn.KeySet{
		Sessions: authn.HMACKey{ID: "startup-session", Material: bytes.Repeat([]byte{0x11}, 32)},
		Tokens:   authn.HMACKey{ID: "startup-token", Material: bytes.Repeat([]byte{0x22}, 32)},
		Audit:    authn.HMACKey{ID: "startup-audit", Material: bytes.Repeat([]byte{0x33}, 32)},
		CSRF:     authn.HMACKey{ID: "startup-csrf", Material: bytes.Repeat([]byte{0x44}, 32)},
	}
}

type startupAuthorityKeyMutation struct {
	name   string
	mutate func(*Config)
}

func startupAuthorityKeyMutations() []startupAuthorityKeyMutation {
	return []startupAuthorityKeyMutation{
		{name: "session key", mutate: func(config *Config) { config.Keys.Sessions.Material = bytes.Repeat([]byte{0x71}, 32) }},
		{name: "token key", mutate: func(config *Config) { config.Keys.Tokens.Material = bytes.Repeat([]byte{0x72}, 32) }},
		{name: "audit key", mutate: func(config *Config) { config.Keys.Audit.Material = bytes.Repeat([]byte{0x73}, 32) }},
		{name: "CSRF key", mutate: func(config *Config) { config.Keys.CSRF.Material = bytes.Repeat([]byte{0x74}, 32) }},
		{name: "share key", mutate: func(config *Config) { config.ShareHMACKey = bytes.Repeat([]byte{0x75}, 32) }},
	}
}

func buildTestRuntime(t *testing.T, mode Mode) *Runtime {
	t.Helper()
	config := validStartupConfig(t, mode)
	dependencies := testDependencies()
	dependencies.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	return runtime
}

func enableInstalledDualHTTP(t *testing.T, config Config, dependencies Dependencies) {
	t.Helper()
	db := migratedDatabase(t, config.DatabaseSource)
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: dependencies.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, BootstrapSecret: append([]byte(nil), config.BootstrapSecret...),
		SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
		OperatorHTTPListener: &authn.OperatorHTTPListenerConfig{Network: config.Network, Address: config.HTTPAddress},
	})
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	defer manager.Close()
	defer db.Close()
	ctx := context.Background()
	if _, err := manager.EnsureInstallState(ctx); err != nil {
		t.Fatal(err)
	}
	audit := authn.AuditMetadata{RequestID: "0123456789abcdef0123456789abcdef", Source: authn.SourceWeb}
	if _, err := manager.BootstrapNetwork(ctx, authn.BootstrapNetworkRequest{
		BootstrapRequest: authn.BootstrapRequest{Username: "admin", Password: []byte("correct horse battery staple"), Audit: audit},
		Secret:           append([]byte(nil), config.BootstrapSecret...),
	}); err != nil {
		t.Fatal(err)
	}
	preauth, err := manager.BeginLogin(ctx, audit)
	if err != nil {
		t.Fatal(err)
	}
	session, err := manager.Login(ctx, authn.LoginRequest{
		Username: "admin", Password: []byte("correct horse battery staple"), PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: audit,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SetHTTPListenerControl(ctx, session.Session.Actor, authn.HTTPListenerControlRequest{
		DesiredState: authn.HTTPListenerEnabled, ExpectedVersion: 1, CurrentPassword: []byte("correct horse battery staple"),
		RiskConfirmation: authn.HTTPListenerEnableRiskConfirmation, Audit: audit,
	}); err != nil {
		t.Fatal(err)
	}
}

func runtimeHTTPBlockingListener(t *testing.T, runtime *Runtime) *blockingListener {
	t.Helper()
	runtime.httpListener.mu.Lock()
	defer runtime.httpListener.mu.Unlock()
	if runtime.httpListener.current == nil {
		t.Fatal("runtime has no effective HTTP generation")
	}
	listener, ok := runtime.httpListener.current.listener.Listener.(*blockingListener)
	if !ok {
		t.Fatalf("HTTP listener = %T", runtime.httpListener.current.listener.Listener)
	}
	return listener
}

func preparedHTTPBlockingListener(t *testing.T, transition interface{ Commit() error }) *blockingListener {
	t.Helper()
	dynamic, ok := transition.(*dynamicHTTPTransition)
	if !ok || dynamic.generation == nil {
		t.Fatalf("prepared transition = %T", transition)
	}
	listener, ok := dynamic.generation.listener.Listener.(*blockingListener)
	if !ok {
		t.Fatalf("prepared HTTP listener = %T", dynamic.generation.listener.Listener)
	}
	return listener
}

func runtimeBlockingListeners(t *testing.T, runtime *Runtime) []*blockingListener {
	t.Helper()
	listeners := make([]*blockingListener, len(runtime.endpoints))
	for index, endpoint := range runtime.endpoints {
		listener, ok := endpoint.listener.Listener.(*blockingListener)
		if !ok {
			t.Fatalf("listener %d = %T", index, endpoint.listener.Listener)
		}
		listeners[index] = listener
	}
	return listeners
}

func waitForStartupSignal(t *testing.T, signal <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal(message)
	}
}

func trustedProxyRequest(method, path string) *http.Request {
	request := httptest.NewRequest(method, "http://files.example"+path, nil)
	request.RemoteAddr = "127.0.0.1:4444"
	request.Header.Set("X-Forwarded-For", "203.0.113.20")
	request.Header.Set("X-Forwarded-Proto", "https")
	if httpsecurity.IsStateChangingMethod(method) {
		request.Header.Set("Origin", "https://files.example")
		request.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	return request
}

func openPreparedDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := OpenDatabase(context.Background(), migrate.SQLite, path)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func migratedDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	db := openPreparedDatabase(t, path)
	if err := ApplyMigrations(context.Background(), db, migrate.SQLite); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	return db
}

func createInstalledV1Database(t *testing.T, config Config, dependencies Dependencies) *sql.DB {
	t.Helper()
	db := openPreparedDatabase(t, config.DatabaseSource)
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER NOT NULL PRIMARY KEY, name TEXT NOT NULL, checksum TEXT NOT NULL, dirty INTEGER NOT NULL CHECK (dirty IN (0, 1)), applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migration_lock (id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migration_lock (id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	v1 := migrate.Catalog()[0]
	statements, err := v1.Statements(migrate.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	checksum, err := v1.Checksum(migrate.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 0, ?)`, v1.Version(), v1.Name(), checksum, dependencies.Clock().UnixMicro()); err != nil {
		t.Fatal(err)
	}
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: dependencies.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, BootstrapSecret: append([]byte(nil), config.BootstrapSecret...),
		SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnsureInstallState(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.BootstrapNetwork(context.Background(), authn.BootstrapNetworkRequest{
		BootstrapRequest: authn.BootstrapRequest{Username: "admin", Password: []byte("correct horse battery staple"), Audit: authn.AuditMetadata{RequestID: "0123456789abcdef0123456789abcdef", Source: authn.SourceWeb}},
		Secret:           append([]byte(nil), config.BootstrapSecret...),
	}); err != nil {
		t.Fatal(err)
	}
	return db
}

func createInstalledCurrentDatabase(t *testing.T, config Config, dependencies Dependencies) *sql.DB {
	t.Helper()
	db := migratedDatabase(t, config.DatabaseSource)
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: dependencies.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, BootstrapSecret: append([]byte(nil), config.BootstrapSecret...),
		SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.EnsureInstallState(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.BootstrapNetwork(context.Background(), authn.BootstrapNetworkRequest{
		BootstrapRequest: authn.BootstrapRequest{Username: "admin", Password: []byte("correct horse battery staple"), Audit: authn.AuditMetadata{RequestID: "0123456789abcdef0123456789abcdef", Source: authn.SourceWeb}},
		Secret:           append([]byte(nil), config.BootstrapSecret...),
	}); err != nil {
		t.Fatal(err)
	}
	return db
}

type startupLegacyAuditEvent struct {
	EventID     int64           `json:"event_id"`
	OccurredAt  int64           `json:"occurred_at"`
	ActorUserID *int64          `json:"actor_user_id"`
	AuthMethod  string          `json:"auth_method"`
	TargetType  string          `json:"target_type"`
	TargetID    string          `json:"target_id"`
	Action      string          `json:"action"`
	Result      string          `json:"result"`
	Reason      string          `json:"reason"`
	RequestID   string          `json:"request_id"`
	Source      string          `json:"source_channel"`
	Before      json.RawMessage `json:"before"`
	After       json.RawMessage `json:"after"`
}

func createMinimalLegacyDatabase(t *testing.T, config Config) {
	t.Helper()
	db := openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	applyStartupMigrationPrefix(t, db, 7)
	occurred := time.Date(2026, 7, 25, 12, 0, 0, 123456000, time.UTC).UnixMicro()
	actorID := int64(1)
	beforeJSON := json.RawMessage(`{}`)
	afterJSON := json.RawMessage(`{"role":"admin","status":"active","username":"admin"}`)
	canonical, err := json.Marshal(startupLegacyAuditEvent{
		EventID: 1, OccurredAt: occurred, ActorUserID: &actorID, AuthMethod: string(authn.AuthMethodBootstrap),
		TargetType: "user", TargetID: "1", Action: "install.bootstrap", Result: "success", Reason: "initial_administrator_created",
		RequestID: "startup-legacy-bootstrap", Source: string(authn.SourceCLI), Before: beforeJSON, After: afterJSON,
	})
	if err != nil {
		t.Fatal(err)
	}
	previousHash := make([]byte, sha256.Size)
	eventHash := startupLegacyHMAC(config.Keys.Audit, "audit-event", previousHash, canonical)
	anchor := startupLegacyHMAC(config.Keys.Audit, "audit-head-anchor", startupLegacyInt64(1), startupLegacyInt64(1), eventHash)
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, statement := range []struct {
		query string
		args  []interface{}
	}{
		{`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, ?, 0, ?, ?)`, []interface{}{occurred, occurred, occurred}},
		{`INSERT INTO m1_users (id, username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES (1, 'admin', ?, 0, 'admin', 'active', 1, ?, ?)`, []interface{}{[]byte("legacy-password-verifier"), occurred, occurred}},
		{`INSERT INTO m1_audit_events (event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (1, ?, 1, 'bootstrap', 'user', '1', 'install.bootstrap', 'success', 'initial_administrator_created', 'startup-legacy-bootstrap', 'cli', ?, ?, ?, ?)`, []interface{}{occurred, string(beforeJSON), string(afterJSON), previousHash, eventHash}},
		{`INSERT INTO m1_audit_head (id, last_event_id, last_event_hash, anchor_hmac, updated_at) VALUES (1, 1, ?, ?, ?)`, []interface{}{eventHash, anchor, occurred}},
	} {
		if _, err := tx.Exec(statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func applyStartupMigrationPrefix(t *testing.T, db *sql.DB, applied int) {
	t.Helper()
	catalog := migrate.Catalog()
	if applied < 1 || applied > len(catalog) {
		t.Fatalf("invalid startup migration prefix %d", applied)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER NOT NULL PRIMARY KEY, name TEXT NOT NULL, checksum TEXT NOT NULL, dirty INTEGER NOT NULL CHECK (dirty IN (0, 1)), applied_at INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migration_lock (id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migration_lock (id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	for _, migration := range catalog[:applied] {
		statements, err := migration.Statements(migrate.SQLite)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("apply startup migration %d: %v", migration.Version(), err)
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

func startupLegacyHMAC(key authn.HMACKey, domain string, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, key.Material)
	startupLegacyMACPart(mac, []byte("gfp-authn-v1"))
	startupLegacyMACPart(mac, []byte(key.ID))
	startupLegacyMACPart(mac, []byte(domain))
	for _, part := range parts {
		startupLegacyMACPart(mac, part)
	}
	return mac.Sum(nil)
}

func startupLegacyMACPart(mac hash.Hash, value []byte) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = mac.Write(length[:])
	_, _ = mac.Write(value)
}

func startupLegacyInt64(value int64) []byte {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	return encoded[:]
}

func sqliteColumnExists(t *testing.T, db *sql.DB, table, column string) bool {
	t.Helper()
	rows, err := db.Query(`PRAGMA table_info("` + table + `")`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var ordinal, notNull, primaryKey int64
		var name, columnType string
		var defaultValue interface{}
		if err := rows.Scan(&ordinal, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatal(err)
		}
		if name == column {
			return true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return false
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("random source failed") }

func sufficientTestCapacity() intake.CapacityChecker {
	return intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30}, nil
	})
}

const panicBeforeCommit = "startup restore commit interruption"

type panicBeforeCommitStore struct{ intake.Store }

func (*panicBeforeCommitStore) CommitWithAudit(context.Context, intake.Result, intake.AuditEvent) (int64, error) {
	panic(panicBeforeCommit)
}

type blockingListener struct {
	closed     chan struct{}
	accepted   chan struct{}
	failed     chan error
	closeOnce  sync.Once
	acceptOnce sync.Once
	failOnce   sync.Once

	mu         sync.Mutex
	closeCount int
}

func newBlockingListener() *blockingListener {
	return &blockingListener{closed: make(chan struct{}), accepted: make(chan struct{}), failed: make(chan error, 1)}
}

func (listener *blockingListener) Accept() (net.Conn, error) {
	listener.acceptOnce.Do(func() { close(listener.accepted) })
	select {
	case <-listener.closed:
		return nil, net.ErrClosed
	case err := <-listener.failed:
		return nil, err
	}
}

func (listener *blockingListener) Fail(err error) {
	listener.failOnce.Do(func() { listener.failed <- err })
}

func (listener *blockingListener) Close() error {
	listener.closeOnce.Do(func() {
		listener.mu.Lock()
		listener.closeCount++
		listener.mu.Unlock()
		close(listener.closed)
	})
	return nil
}

func (listener *blockingListener) Addr() net.Addr {
	return testAddress("127.0.0.1:0")
}

func (listener *blockingListener) CloseCount() int {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	return listener.closeCount
}

type testAddress string

func (address testAddress) Network() string { return "tcp" }
func (address testAddress) String() string  { return string(address) }

var _ net.Listener = (*blockingListener)(nil)
var _ io.Reader = errorReader{}
