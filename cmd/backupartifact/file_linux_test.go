//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go-file/internal/backupartifact"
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
