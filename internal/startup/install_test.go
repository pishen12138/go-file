package startup

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go-file/internal/authn"
)

func TestInstallNeverListensAndRejectsReinstall(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	config.BootstrapSecret = nil
	passwordPath := filepath.Join(t.TempDir(), "admin-password")
	listenCalls := 0
	var output bytes.Buffer
	dependencies := testDependencies()
	dependencies.Output = &output
	dependencies.ReadProtectedFile = func(path string, maximum int64) ([]byte, error) {
		if path != passwordPath || maximum < int64(len("correct horse battery staple")) {
			t.Fatalf("ReadProtectedFile(%q, %d)", path, maximum)
		}
		return []byte("correct horse battery staple"), nil
	}
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return nil, errors.New("install must not listen")
	}

	if err := install(context.Background(), config, dependencies, "linux", "admin", passwordPath); err != nil {
		t.Fatalf("install() error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if listenCalls != 0 || output.String() != "PASS installation complete\n" {
		t.Fatalf("install listener/output = %d/%q", listenCalls, output.String())
	}

	output.Reset()
	err := install(context.Background(), config, dependencies, "linux", "admin", passwordPath)
	if !errors.Is(err, authn.ErrAlreadyInstalled) || listenCalls != 0 || output.Len() != 0 {
		t.Fatalf("reinstall error/listener/output = %v/%d/%q", err, listenCalls, output.String())
	}
}

func TestInstallDirectDualInitializesDisabledHTTPAuthorityWithoutListening(t *testing.T) {
	config := validStartupConfig(t, DirectDualMode)
	config.BootstrapSecret = nil
	passwordPath := filepath.Join(t.TempDir(), "admin-password")
	listenCalls := 0
	tlsCalls := 0
	dependencies := testDependencies()
	dependencies.Output = io.Discard
	dependencies.ReadProtectedFile = func(string, int64) ([]byte, error) {
		return []byte("correct horse battery staple"), nil
	}
	dependencies.SecureLoadKeyPair = func(certFile, keyFile string) (tls.Certificate, error) {
		tlsCalls++
		if certFile != config.TLSCertFile || keyFile != config.TLSKeyFile {
			t.Fatalf("SecureLoadKeyPair(%q, %q)", certFile, keyFile)
		}
		return tls.Certificate{Certificate: [][]byte{{1}}}, nil
	}
	dependencies.Listen = func(string, string) (net.Listener, error) {
		listenCalls++
		return nil, errors.New("install must not listen")
	}
	if err := install(context.Background(), config, dependencies, "linux", "admin", passwordPath); err != nil {
		t.Fatal(err)
	}
	if tlsCalls != 1 || listenCalls != 0 {
		t.Fatalf("install TLS/listen calls = %d/%d", tlsCalls, listenCalls)
	}
	db := openPreparedDatabase(t, config.DatabaseSource)
	defer db.Close()
	var desired string
	var version, bindEvents int64
	if err := db.QueryRow(`SELECT desired_state, state_version FROM m1_http_listener_control WHERE id = 1`).Scan(&desired, &version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'listener.http.bind'`).Scan(&bindEvents); err != nil {
		t.Fatal(err)
	}
	if desired != string(authn.HTTPListenerDisabled) || version != 1 || bindEvents != 1 {
		t.Fatalf("installed listener authority = %q version=%d bind events=%d", desired, version, bindEvents)
	}
}

func TestRunInstallUsesEnvironmentConfigurationWithoutListening(t *testing.T) {
	environ := validDirectHTTPEnvironment(t)
	var intakeRoot string
	for _, entry := range environ {
		if strings.HasPrefix(entry, "GFP_INTAKE_ROOT=") {
			intakeRoot = strings.TrimPrefix(entry, "GFP_INTAKE_ROOT=")
			break
		}
	}
	if intakeRoot == "" {
		t.Fatal("test environment has no intake root")
	}
	if err := os.Mkdir(intakeRoot, 0700); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	dependencies := testDependencies()
	dependencies.Output = &output
	dependencies.LoadConfigFile = func(string) (Config, error) {
		t.Fatal("environment install loaded a configuration file")
		return Config{}, nil
	}
	dependencies.ReadInstallConsole = func() (string, []byte, error) {
		return "admin", []byte("correct horse battery staple"), nil
	}
	dependencies.Listen = func(string, string) (net.Listener, error) {
		t.Fatal("environment install attempted to listen")
		return nil, nil
	}
	if err := run(context.Background(), []string{"install"}, environ, dependencies, "linux"); err != nil {
		t.Fatalf("run(install) error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if output.String() != "PASS installation complete\n" {
		t.Fatalf("install output = %q", output.String())
	}
}

func TestInstallCredentialErrorsAreRedacted(t *testing.T) {
	const marker = "PASSWORD_FILE_CAUSE_MARKER_74e2"
	dependencies := testDependencies()
	dependencies.ReadProtectedFile = func(string, int64) ([]byte, error) { return nil, errors.New(marker) }
	_, value, err := installCredentials(dependencies, "admin", filepath.Join(t.TempDir(), "password"))
	eraseBytes(value)
	if err == nil || strings.Contains(err.Error(), marker) {
		t.Fatalf("installCredentials() error = %q, want redacted failure", err)
	}
}

func TestDoctorNeverListensOrMigrates(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	dependencies.Listen = func(string, string) (net.Listener, error) {
		t.Fatal("doctor attempted to listen")
		return nil, nil
	}
	db := createInstalledCurrentDatabase(t, config, dependencies)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	var output bytes.Buffer
	dependencies.Output = &output
	if err := doctor(context.Background(), config, dependencies, "linux"); err != nil {
		t.Fatalf("doctor() error = %v (cause %v)", err, errors.Unwrap(err))
	}
	want := "PASS configuration\nPASS protected inputs\nPASS database connection\nPASS database lease\nPASS database settings\nPASS database schema\nPASS authority state\n"
	if output.String() != want {
		t.Fatalf("doctor output = %q, want %q", output.String(), want)
	}
}

func TestDoctorRejectsBootstrapSecretBeforeDatabaseCapabilities(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	var output bytes.Buffer
	dependencies := testDependencies()
	dependencies.Output = &output
	dependencies.AcquireDoctorLease = func(context.Context, Config) (io.Closer, error) {
		t.Fatal("doctor acquired a lease with bootstrap configured")
		return nil, nil
	}
	err := doctor(context.Background(), config, dependencies, "linux")
	if !errors.Is(err, ErrBootstrapForbidden) || output.Len() != 0 {
		t.Fatalf("doctor(bootstrap) error/output = %v/%q", err, output.String())
	}
}

func TestInstallEnvironmentFailuresPrecedeDatabaseMutation(t *testing.T) {
	t.Run("TLS", func(t *testing.T) {
		config := validStartupConfig(t, DirectHTTPSMode)
		config.BootstrapSecret = nil
		dependencies := testDependencies()
		dependencies.SecureLoadKeyPair = func(string, string) (tls.Certificate, error) {
			return tls.Certificate{}, errors.New("malformed TLS detail")
		}
		err := install(context.Background(), config, dependencies, "linux", "admin", filepath.Join(t.TempDir(), "password"))
		if err == nil || strings.Contains(err.Error(), "malformed TLS detail") {
			t.Fatalf("install(TLS) error = %v, want redacted failure", err)
		}
		if _, statErr := os.Lstat(config.DatabaseSource); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("TLS failure created database: %v", statErr)
		}
	})

	t.Run("intake", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows does not enforce Unix intake mode bits")
		}
		config := validStartupConfig(t, ProxyMode)
		config.BootstrapSecret = nil
		if err := os.Chmod(config.IntakeRoot, 0777); err != nil {
			t.Fatal(err)
		}
		err := install(context.Background(), config, testDependencies(), "linux", "admin", filepath.Join(t.TempDir(), "password"))
		if err == nil {
			t.Fatal("install(unsafe intake) succeeded")
		}
		if _, statErr := os.Lstat(config.DatabaseSource); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("intake failure created database: %v", statErr)
		}
	})
}
