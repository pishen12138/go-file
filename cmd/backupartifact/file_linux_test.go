//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"go-file/internal/backupartifact"
	"golang.org/x/sys/unix"
)

func TestReadSecretRejectsSymlinkWeakModeAndHardlink(t *testing.T) {
	root := t.TempDir()
	secret := filepath.Join(root, "secret")
	if err := os.WriteFile(secret, []byte("secret-value"), 0o600); err != nil {
		t.Fatal(err)
	}
	if contents, err := readSecret(secret, 256); err != nil || string(contents) != "secret-value" {
		t.Fatalf("private secret read = %q, %v", contents, err)
	}
	link := filepath.Join(root, "secret-symlink")
	if err := os.Symlink(secret, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readSecret(link, 256); !errors.Is(err, backupartifact.ErrUnsafePath) {
		t.Fatalf("symlink error = %v", err)
	}
	if err := os.Chmod(secret, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := readSecret(secret, 256); !errors.Is(err, backupartifact.ErrUnsafePath) {
		t.Fatalf("weak mode error = %v", err)
	}
	if err := os.Chmod(secret, 0o600); err != nil {
		t.Fatal(err)
	}
	hardlink := filepath.Join(root, "secret-hardlink")
	if err := os.Link(secret, hardlink); err != nil {
		t.Fatal(err)
	}
	if _, err := readSecret(secret, 256); !errors.Is(err, backupartifact.ErrUnsafePath) {
		t.Fatalf("hardlink error = %v", err)
	}
}

func TestReadRecordRejectsSymlinkAndWorldWritableFile(t *testing.T) {
	root := t.TempDir()
	record := filepath.Join(root, "record.json")
	if err := os.WriteFile(record, []byte(`{"schema":"test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "record-link.json")
	if err := os.Symlink(record, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readRecord(link); !errors.Is(err, backupartifact.ErrUnsafePath) {
		t.Fatalf("record symlink error = %v", err)
	}
	if err := os.Chmod(record, 0o622); err != nil {
		t.Fatal(err)
	}
	if _, err := readRecord(record); !errors.Is(err, backupartifact.ErrUnsafePath) {
		t.Fatalf("world-writable record error = %v", err)
	}
}

func TestApplicationPayloadFIFOsMeasureTypedSources(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "fifos")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	names := []string{".ready", ".start", "mysql.sql", "app-data.tar", "secrets.tar", "mysql-tls.tar", "deploy-config.tar", "environment.env", "images.txt", "bind-files.txt"}
	for _, name := range names {
		if err := unix.Mkfifo(filepath.Join(directory, name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ready, err := os.OpenFile(filepath.Join(directory, ".ready"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer ready.Close()
	start, err := os.OpenFile(filepath.Join(directory, ".start"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	type openedSources struct {
		sources backupartifact.ApplicationPayloadSources
		close   func()
		err     error
	}
	opened := make(chan openedSources, 1)
	go func() {
		sources, closeSources, openErr := openApplicationPayloadFIFOs(context.Background(), directory)
		opened <- openedSources{sources: sources, close: closeSources, err: openErr}
	}()
	readySignal := make([]byte, len("READY\n"))
	if _, err := io.ReadFull(ready, readySignal); err != nil || string(readySignal) != "READY\n" {
		t.Fatalf("readiness = %q, %v", readySignal, err)
	}

	dataNames := append([]string(nil), names[2:]...)
	sort.Strings(dataNames)
	writers := make(map[string]*os.File, len(dataNames))
	for _, name := range dataNames {
		writer, openErr := os.OpenFile(filepath.Join(directory, name), os.O_RDWR, 0)
		if openErr != nil {
			t.Fatal(openErr)
		}
		writers[name] = writer
	}
	if _, err := start.Write([]byte("START\n")); err != nil {
		t.Fatal(err)
	}
	if err := start.Close(); err != nil {
		t.Fatal(err)
	}
	result := <-opened
	if result.err != nil {
		t.Fatal(result.err)
	}
	defer result.close()

	contents := map[string][]byte{
		"mysql.sql": []byte("sql"), "app-data.tar": []byte("app"), "secrets.tar": []byte("secrets"),
		"mysql-tls.tar": []byte("tls"), "deploy-config.tar": []byte("deploy"), "environment.env": []byte("env"),
		"images.txt": []byte("images"), "bind-files.txt": []byte("binds"),
	}
	measurement := make(chan backupartifact.ApplicationPayloadMeasurement, 1)
	measurementErr := make(chan error, 1)
	go func() {
		value, measureErr := backupartifact.MeasureApplicationPayload(context.Background(), result.sources)
		measurement <- value
		measurementErr <- measureErr
	}()
	for _, name := range []string{"mysql.sql", "app-data.tar", "secrets.tar", "mysql-tls.tar", "deploy-config.tar", "environment.env", "images.txt", "bind-files.txt"} {
		if _, err := writers[name].Write(contents[name]); err != nil {
			t.Fatal(err)
		}
		if err := writers[name].Close(); err != nil {
			t.Fatal(err)
		}
	}
	got := <-measurement
	if err := <-measurementErr; err != nil {
		t.Fatal(err)
	}
	wantSources := backupartifact.ApplicationPayloadSources{
		MySQLSQL: bytes.NewReader(contents["mysql.sql"]), AppDataTar: bytes.NewReader(contents["app-data.tar"]),
		SecretsTar: bytes.NewReader(contents["secrets.tar"]), MySQLTLSTar: bytes.NewReader(contents["mysql-tls.tar"]),
		DeployConfigTar: bytes.NewReader(contents["deploy-config.tar"]), EnvironmentEnv: bytes.NewReader(contents["environment.env"]),
		ImagesTXT: bytes.NewReader(contents["images.txt"]), BindFilesTXT: bytes.NewReader(contents["bind-files.txt"]),
	}
	want, err := backupartifact.MeasureApplicationPayload(context.Background(), wantSources)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("FIFO measurement = %#v, want %#v", got, want)
	}
}

func TestApplicationPayloadFIFOsRejectNonFIFOAndUnexpectedMember(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(string) error
	}{
		{name: "regular member", mutate: func(directory string) error {
			return os.WriteFile(filepath.Join(directory, "mysql.sql"), []byte("plaintext"), 0o600)
		}},
		{name: "unexpected member", mutate: func(directory string) error {
			if err := unix.Mkfifo(filepath.Join(directory, "mysql.sql"), 0o600); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(directory, "extra"), []byte("x"), 0o600)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "fifos")
			if err := os.Mkdir(directory, 0o700); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{".ready", ".start", "app-data.tar", "bind-files.txt", "deploy-config.tar", "environment.env", "images.txt", "mysql-tls.tar", "secrets.tar"} {
				if err := unix.Mkfifo(filepath.Join(directory, name), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := test.mutate(directory); err != nil {
				t.Fatal(err)
			}
			if _, closeSources, err := openApplicationPayloadFIFOs(context.Background(), directory); !errors.Is(err, backupartifact.ErrUnsafePath) {
				closeSources()
				t.Fatalf("error = %v, want ErrUnsafePath", err)
			}
		})
	}
}

func TestApplicationPayloadFIFOsRejectUnsafeStartHandshake(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(string, *os.File) error
	}{
		{name: "trailing data", mutate: func(_ string, start *os.File) error {
			_, err := start.Write([]byte("START\nx"))
			return err
		}},
		{name: "mode change", mutate: func(directory string, start *os.File) error {
			if err := os.Chmod(filepath.Join(directory, ".start"), 0o620); err != nil {
				return err
			}
			_, err := start.Write([]byte("START\n"))
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "fifos")
			if err := os.Mkdir(directory, 0o700); err != nil {
				t.Fatal(err)
			}
			names := []string{".ready", ".start", "mysql.sql", "app-data.tar", "secrets.tar", "mysql-tls.tar", "deploy-config.tar", "environment.env", "images.txt", "bind-files.txt"}
			for _, name := range names {
				if err := unix.Mkfifo(filepath.Join(directory, name), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			ready, err := os.OpenFile(filepath.Join(directory, ".ready"), os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer ready.Close()
			start, err := os.OpenFile(filepath.Join(directory, ".start"), os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			opened := make(chan error, 1)
			go func() {
				_, closeSources, openErr := openApplicationPayloadFIFOs(context.Background(), directory)
				closeSources()
				opened <- openErr
			}()
			readySignal := make([]byte, len("READY\n"))
			if _, err := io.ReadFull(ready, readySignal); err != nil || string(readySignal) != "READY\n" {
				t.Fatalf("readiness = %q, %v", readySignal, err)
			}
			writers := make([]*os.File, 0, len(names)-2)
			for _, name := range names[2:] {
				writer, err := os.OpenFile(filepath.Join(directory, name), os.O_RDWR, 0)
				if err != nil {
					t.Fatal(err)
				}
				writers = append(writers, writer)
				defer writer.Close()
			}
			if err := test.mutate(directory, start); err != nil {
				t.Fatal(err)
			}
			if err := start.Close(); err != nil {
				t.Fatal(err)
			}
			if err := <-opened; !errors.Is(err, backupartifact.ErrUnsafePath) {
				t.Fatalf("handshake error = %v, want ErrUnsafePath", err)
			}
		})
	}
}

func TestSamePayloadFIFOAllowsIOTimeChangesButRejectsSecurityMetadataChanges(t *testing.T) {
	before := unix.Stat_t{Dev: 1, Ino: 2, Nlink: 1, Mode: unix.S_IFIFO | 0o600, Uid: 3, Gid: 4}
	after := before
	after.Atim.Sec++
	after.Mtim.Sec++
	after.Ctim.Sec++
	if !samePayloadFIFO(before, after) {
		t.Fatal("FIFO I/O timestamp changes were rejected")
	}
	for _, mutate := range []func(*unix.Stat_t){
		func(stat *unix.Stat_t) { stat.Dev++ },
		func(stat *unix.Stat_t) { stat.Ino++ },
		func(stat *unix.Stat_t) { stat.Nlink++ },
		func(stat *unix.Stat_t) { stat.Mode = unix.S_IFIFO | 0o620 },
		func(stat *unix.Stat_t) { stat.Uid++ },
		func(stat *unix.Stat_t) { stat.Gid++ },
		func(stat *unix.Stat_t) { stat.Rdev++ },
	} {
		changed := before
		mutate(&changed)
		if samePayloadFIFO(before, changed) {
			t.Fatalf("changed FIFO security metadata was accepted: %#v", changed)
		}
	}
}

func TestReconcilePreflightPreservesRootUnknownBeforeInputErrors(t *testing.T) {
	parent := t.TempDir()
	if err := os.Chmod(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	rootStates := []struct {
		name     string
		unknown  error
		evidence string
	}{
		{name: "commit", unknown: backupartifact.ErrCommitUnknown, evidence: "commits"},
		{name: "staging", unknown: backupartifact.ErrStagingUnknown, evidence: ".staging"},
		{name: "claim", unknown: backupartifact.ErrClaimUnknown, evidence: ".claim-staging"},
	}
	argumentErrors := []struct {
		name      string
		arguments func(string) []string
	}{
		{name: "missing flag", arguments: func(root string) []string {
			return []string{"--root", root, "--registry", missing, "--identity-file", missing}
		}},
		{name: "relative path", arguments: func(root string) []string {
			return []string{"--root", root, "--policy", "relative", "--registry", missing, "--identity-file", missing}
		}},
		{name: "duplicate flag", arguments: func(root string) []string {
			return []string{"--root", root, "--policy", missing, "--policy", missing, "--registry", missing, "--identity-file", missing}
		}},
		{name: "unknown flag", arguments: func(root string) []string {
			return []string{"--root", root, "--policy", missing, "--registry", missing, "--identity-file", missing, "--unknown", "value"}
		}},
		{name: "missing file", arguments: func(root string) []string {
			return []string{"--root", root, "--policy", missing, "--registry", missing, "--identity-file", missing}
		}},
		{name: "unrelated trailing token", arguments: func(root string) []string {
			return []string{"--root", root, "--policy", missing, "--registry", missing, "--identity-file", missing, "trailing"}
		}},
	}
	for _, state := range rootStates {
		root := filepath.Join(parent, "backend-"+state.name)
		backend, err := backupartifact.InitReferenceBackend(root, "1234567890abcdef1234567890abcdef")
		if err != nil {
			t.Fatal(err)
		}
		if err := backend.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, state.evidence, "unknown"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, input := range argumentErrors {
			t.Run(state.name+"/"+input.name, func(t *testing.T) {
				err := reconcileCommit(input.arguments(root), io.Discard)
				if !errors.Is(err, state.unknown) {
					t.Fatalf("reconcile preflight error = %v, want %v", err, state.unknown)
				}
			})
		}
	}
	root := filepath.Join(parent, "backend-no-root-probe")
	backend, err := backupartifact.InitReferenceBackend(root, "abcdef1234567890abcdef1234567890")
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".staging", "unknown"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	otherRoot := filepath.Join(parent, "other-root")
	invalidRoots := [][]string{
		{"--root", root, "--policy", missing, "--registry", missing, "--identity-file", missing, "--root"},
		{"--root", root, "--root", otherRoot, "--policy", missing, "--registry", missing, "--identity-file", missing},
		{"--root", "relative", "--root", root, "--policy", missing, "--registry", missing, "--identity-file", missing},
		{"--root", root, "--root", "relative", "--policy", missing, "--registry", missing, "--identity-file", missing},
	}
	for _, arguments := range invalidRoots {
		err := reconcileCommit(arguments, io.Discard)
		if errors.Is(err, backupartifact.ErrCommitUnknown) || errors.Is(err, backupartifact.ErrStagingUnknown) || errors.Is(err, backupartifact.ErrClaimUnknown) {
			t.Fatalf("invalid root arguments probed backend: %v", err)
		}
	}
}
