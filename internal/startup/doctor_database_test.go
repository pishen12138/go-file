package startup

import (
	"bytes"
	"context"
	"os"
	"testing"
)

func TestOpenDoctorSQLiteDatabaseIsQueryOnly(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledCurrentDatabase(t, config, dependencies)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(config.DatabaseSource)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(config.DatabaseSource)
	if err != nil {
		t.Fatal(err)
	}

	db, err = openDoctorDatabase(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(context.Background(), `UPDATE m1_install_state SET updated_at = updated_at WHERE id = 1`); err == nil {
		_ = db.Close()
		t.Fatal("query-only doctor connection accepted a write")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(config.DatabaseSource)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("doctor changed database bytes: %v", err)
	}
	afterInfo, err := os.Stat(config.DatabaseSource)
	if err != nil || !afterInfo.ModTime().Equal(info.ModTime()) {
		t.Fatalf("doctor changed database mtime: %v", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Lstat(config.DatabaseSource + suffix); !os.IsNotExist(err) {
			t.Fatalf("doctor created SQLite sidecar %q: %v", suffix, err)
		}
	}
}
