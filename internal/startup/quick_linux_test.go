package startup

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuickHTTP(t *testing.T) {
	if os.Geteuid() == 0 {
		if _, err := quickConfig(t.TempDir()); err == nil {
			t.Fatal("accepted root")
		}
		return
	}
	root := filepath.Join(t.TempDir(), "data")
	deps := testDependencies()
	deps.Random = SystemDependencies().Random
	start := func() *Runtime {
		t.Helper()
		cfg, err := quickConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		defer cfg.EraseSecrets()
		if cfg.Address != "0.0.0.0:3000" {
			t.Fatal(cfg.Address)
		}
		rt, err := build(context.Background(), cfg, deps, "linux")
		if err != nil {
			t.Fatal(err, errors.Unwrap(err))
		}
		return rt
	}
	first := start()
	key := filepath.Join(root, "secrets", "setup.key")
	token, err := readSecretFile(key, 44)
	if err != nil || len(token) != 43 {
		t.Fatal("setup key unavailable")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second := start()
	status := httptest.NewRecorder()
	second.Server.Handler.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3000/setup/status", nil))
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"setup_available":true`) {
		t.Fatalf("unexpected setup status %d", status.Code)
	}
	if _, err := os.Stat(key); err != nil {
		t.Fatal("setup status consumed token")
	}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:3000/bootstrap", strings.NewReader(`{"username":"admin","password":"test password for quick mode","bootstrap_secret":"`+string(token)+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:3000")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res := httptest.NewRecorder()
	second.Server.Handler.ServeHTTP(res, req)
	if res.Code != 201 {
		t.Fatalf("bootstrap status %d", res.Code)
	}
	if _, err := os.Lstat(key); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("setup key retained")
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	third := start()
	if err := third.Close(); err != nil {
		t.Fatal(err)
	}
	deps.Output = io.Discard
	deps.ReadHiddenPassword = func() ([]byte, error) { return []byte("new quick recovery administrator password"), nil }
	if err := run(context.Background(), []string{"quick-restore", root, "admin"}, nil, deps, "linux"); err != nil {
		t.Fatal(err, errors.Unwrap(err))
	}
	if err := start().Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "gfp.sqlite")); err != nil {
		t.Fatal(err)
	}
	if _, err := quickConfig(root); err == nil {
		t.Fatal("missing database reinitialized")
	}
}

func TestQuickRestoreRefusesEmptyDirectory(t *testing.T) {
	root := t.TempDir()
	if err := run(context.Background(), []string{"quick-restore", root, "admin"}, nil, testDependencies(), "linux"); err == nil {
		t.Fatal("accepted missing restore source")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) > 0 {
		t.Fatal("restore initialized an empty directory")
	}
}

func TestQuickRejectsExistingData(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "existing"), []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := quickConfig(root); err == nil {
		t.Fatal("accepted non-empty directory")
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 1 {
		t.Fatal("modified existing directory")
	}
	if err := run(context.Background(), []string{"quick-http", root}, []string{"GFP_HOST_POLICY=any"}, Dependencies{}, "linux"); !errors.Is(err, ErrInvalidStartupConfig) {
		t.Fatal(err)
	}
}

func TestQuickRejectsMissingKeysAndUnsafeConfig(t *testing.T) {
	if os.Geteuid() == 0 {
		return
	}
	root := filepath.Join(t.TempDir(), "data")
	config, err := quickConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	defer config.EraseSecrets()
	if err := os.WriteFile(config.DatabaseSource, []byte("not a new instance"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "config.yaml")
	for _, value := range []string{quickDefaults + "---\nversion: 1\n", quickDefaults + "unknown: true\n", strings.Replace(quickDefaults, "allowed_hosts: []", "", 1)} {
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := quickConfig(root); err == nil {
			t.Fatal("accepted invalid quick settings")
		}
	}
	if err := os.WriteFile(path, []byte(quickDefaults), 0600); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(root, "secrets", "audit.key")
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	if _, err := quickConfig(root); err == nil {
		t.Fatal("accepted missing audit key")
	}
	if _, err := os.Lstat(key); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("replaced missing key")
	}
}
