//go:build linux

package main

import (
	"errors"
	"io"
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
