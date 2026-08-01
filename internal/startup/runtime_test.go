package startup

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/migrate"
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
		t.Fatalf("Build() error = %v", err)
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
			dependencies.LoadKeyPair = func(string, string) (tls.Certificate, error) {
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
			config.ExpectedOrigin = "http://files.example"
		}},
		{name: "proxy policy", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.TrustedProxyCIDRs = []string{"not-a-cidr"}
		}},
		{name: "proxy prefix zero", prepare: func(t *testing.T, config *Config, dependencies *Dependencies) {
			config.TrustedProxyCIDRs = []string{"0.0.0.0/0"}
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

func TestBuildRestartsAfterVerifiedPreinstallDenial(t *testing.T) {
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
	if _, err := db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = 1`); err != nil {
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
		t.Fatalf("Build(corrupt preinstall audit) = %v, %v; listener calls=%d", runtime, err, listenCalls)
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

	legacyPaths := []string{"/", "/api/file/list", "/api/image/upload", "/static/index.html"}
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
}

func TestBuildDirectModePreloadsTLSAndTrustsNoProxy(t *testing.T) {
	config := validStartupConfig(t, DirectMode)
	loaded := tls.Certificate{Certificate: [][]byte{{1, 2, 3}}}
	dependencies := testDependencies()
	dependencies.LoadKeyPair = func(certFile, keyFile string) (tls.Certificate, error) {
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

func TestRuntimeServeGracefulCancellation(t *testing.T) {
	for _, mode := range []Mode{ProxyMode, DirectMode} {
		t.Run(string(mode), func(t *testing.T) {
			runtime := buildTestRuntime(t, mode)
			listener := runtime.listener.Listener.(*blockingListener)
			ctx, cancel := context.WithCancel(context.Background())
			result := make(chan error, 1)
			go func() { result <- runtime.Serve(ctx) }()
			select {
			case <-listener.accepted:
			case <-time.After(5 * time.Second):
				t.Fatal("server did not begin accepting")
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
			if listener.CloseCount() != 1 {
				t.Fatalf("listener close count = %d, want 1", listener.CloseCount())
			}
			if err := runtime.db.Ping(); err == nil {
				t.Fatal("database remains open after Serve")
			}
			if err := runtime.Close(); err != nil || listener.CloseCount() != 1 {
				t.Fatalf("second close = %v, listener closes %d", err, listener.CloseCount())
			}
		})
	}
}

func TestRuntimeCloseDrainsActiveHandlersBeforeDatabaseClose(t *testing.T) {
	runtime := buildTestRuntime(t, ProxyMode)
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
	if err := runtime.db.Ping(); err == nil {
		t.Fatal("database remains open after Close")
	}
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
		ExpectedOrigin:  "https://files.example",
		Keys:            testKeys(),
		BootstrapSecret: bytes.Repeat([]byte{0x55}, 32),
		MaxUploadBytes:  1 << 20,
		SessionIdle:     authn.SessionIdleLifetime,
		SessionAbsolute: authn.SessionAbsoluteLifetime,
	}
	if mode == DirectMode {
		config.TLSCertFile = "server.crt"
		config.TLSKeyFile = "server.key"
	} else {
		config.TrustedProxyCIDRs = []string{"127.0.0.0/8"}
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
		LoadKeyPair: func(string, string) (tls.Certificate, error) {
			return tls.Certificate{Certificate: [][]byte{{1}}}, nil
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

func buildTestRuntime(t *testing.T, mode Mode) *Runtime {
	t.Helper()
	config := validStartupConfig(t, mode)
	listener := newBlockingListener()
	dependencies := testDependencies()
	dependencies.Listen = func(string, string) (net.Listener, error) { return listener, nil }
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runtime.Close() })
	return runtime
}

func trustedProxyRequest(method, path string) *http.Request {
	request := httptest.NewRequest(method, "http://files.example"+path, nil)
	request.RemoteAddr = "127.0.0.1:4444"
	request.Header.Set("X-Forwarded-For", "203.0.113.20")
	request.Header.Set("X-Forwarded-Proto", "https")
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

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("random source failed") }

type blockingListener struct {
	closed     chan struct{}
	accepted   chan struct{}
	closeOnce  sync.Once
	acceptOnce sync.Once

	mu         sync.Mutex
	closeCount int
}

func newBlockingListener() *blockingListener {
	return &blockingListener{closed: make(chan struct{}), accepted: make(chan struct{})}
}

func (listener *blockingListener) Accept() (net.Conn, error) {
	listener.acceptOnce.Do(func() { close(listener.accepted) })
	<-listener.closed
	return nil, net.ErrClosed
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
