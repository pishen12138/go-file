//go:build linux

package startup

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type doctorFileState struct {
	Mode    os.FileMode
	Size    int64
	ModTime int64
}

func TestDoctorSQLiteIsReadOnlyAndVerifiesAuthority(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledCurrentDatabase(t, config, dependencies)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	lockPath := config.DatabaseSource + ".gfp-runtime.lock"
	if err := os.WriteFile(lockPath, []byte("existing lease\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(lockPath, 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshotDoctorDirectory(t, filepath.Dir(config.DatabaseSource))
	lockBefore, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	dependencies.Output = &output
	dependencies.AcquireDoctorLease = acquireDoctorDatabaseLease
	dependencies.OpenDoctorDatabase = openDoctorDatabase
	if err := doctor(context.Background(), config, dependencies, "linux"); err != nil {
		t.Fatalf("doctor() error = %v (cause %v)", err, errors.Unwrap(err))
	}
	if !strings.Contains(output.String(), "PASS authority state\n") {
		t.Fatalf("doctor output = %q", output.String())
	}
	after := snapshotDoctorDirectory(t, filepath.Dir(config.DatabaseSource))
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("doctor changed SQLite directory\nbefore: %#v\nafter:  %#v", before, after)
	}
	lockAfter, err := os.ReadFile(lockPath)
	if err != nil || !bytes.Equal(lockAfter, lockBefore) {
		t.Fatalf("doctor changed existing lease contents: %q, %v", lockAfter, err)
	}
}

func TestDoctorSQLiteUninstalledStateIsNotPass(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	db := migratedDatabase(t, config.DatabaseSource)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	lockPath := config.DatabaseSource + ".gfp-runtime.lock"
	if err := os.WriteFile(lockPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	dependencies := testDependencies()
	var output bytes.Buffer
	dependencies.Output = &output
	dependencies.AcquireDoctorLease = acquireDoctorDatabaseLease
	dependencies.OpenDoctorDatabase = openDoctorDatabase
	err := doctor(context.Background(), config, dependencies, "linux")
	if !errors.Is(err, ErrUnsafeInstallState) || strings.Contains(output.String(), "PASS authority state") {
		t.Fatalf("doctor(uninstalled) error/output = %v/%q", err, output.String())
	}
}

func TestDoctorSQLiteDoesNotCreateMissingLease(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledCurrentDatabase(t, config, dependencies)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	lockPath := config.DatabaseSource + ".gfp-runtime.lock"
	if _, err := os.Lstat(lockPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected preexisting lease: %v", err)
	}
	dependencies.AcquireDoctorLease = acquireDoctorDatabaseLease
	dependencies.OpenDoctorDatabase = openDoctorDatabase
	err := doctor(context.Background(), config, dependencies, "linux")
	if err == nil {
		t.Fatal("doctor without existing lease succeeded")
	}
	if _, statErr := os.Lstat(lockPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("doctor created missing lease: %v", statErr)
	}
}

func TestDoctorSQLiteRejectsWrongAuthorityKey(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	db := createInstalledCurrentDatabase(t, config, dependencies)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	config.BootstrapSecret = nil
	config.Keys.Audit.Material = bytes.Repeat([]byte{0x7e}, 32)
	if err := os.WriteFile(config.DatabaseSource+".gfp-runtime.lock", nil, 0600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	dependencies.Output = &output
	dependencies.AcquireDoctorLease = acquireDoctorDatabaseLease
	dependencies.OpenDoctorDatabase = openDoctorDatabase
	err := doctor(context.Background(), config, dependencies, "linux")
	if err == nil || strings.Contains(output.String(), "PASS authority state") {
		t.Fatalf("doctor(wrong key) error/output = %v/%q", err, output.String())
	}
}

func snapshotDoctorDirectory(t *testing.T, root string) map[string]doctorFileState {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	result := make(map[string]doctorFileState, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		result[entry.Name()] = doctorFileState{Mode: info.Mode(), Size: info.Size(), ModTime: info.ModTime().UnixNano()}
	}
	return result
}
