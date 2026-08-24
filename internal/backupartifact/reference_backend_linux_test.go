//go:build linux

package backupartifact

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReferenceBackendRejectsUnsafePathAndNonemptyStaging(t *testing.T) {
	if _, err := InitReferenceBackend("relative", testBackendID); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("relative root error = %v", err)
	}
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	if capabilities, err := backend.Capabilities(context.Background()); err != nil || capabilities.ProductionCapable || capabilities.OffHost {
		t.Fatalf("reference capabilities = %+v, %v", capabilities, err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".staging", "unexpected"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); err == nil {
		t.Fatal("nonempty staging accepted")
	}
}

func TestReferenceBackendRejectsSymlinkAndWeakPermissions(t *testing.T) {
	parent := privateTempDir(t)
	realRoot := filepath.Join(parent, "real")
	backend, err := InitReferenceBackend(realRoot, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(parent, "link")
	if err := os.Symlink(realRoot, link); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(link); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("symlink root error = %v", err)
	}
	if err := os.Chmod(realRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(realRoot); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("weak root mode error = %v", err)
	}
}

func TestReferenceBackendSealReadbackAndClaim(t *testing.T) {
	payload := []byte("linux-reference-integration")
	fixture := newFixture(t, payload, 2)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), fixture.policy, fixture.otherIdentity); err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatalf("same claim ID was not idempotent: %v", err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, "00110011001100110011001100110011"); !errors.Is(err, ErrReplay) {
		t.Fatalf("replay error = %v", err)
	}
}

func TestReferenceBackendRejectsChangedMemberModeAndHardlink(t *testing.T) {
	payload := []byte("linux-reference-metadata")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	ciphertext := filepath.Join(root, "artifacts", testArtifactID, "ciphertext.age")
	if err := os.Chmod(ciphertext, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), fixture.policy, fixture.identity); err == nil {
		t.Fatal("weak ciphertext mode accepted")
	}
	if err := os.Chmod(ciphertext, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "ciphertext-link")
	if err := os.Link(ciphertext, link); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), fixture.policy, fixture.identity); err == nil {
		t.Fatal("multiply linked ciphertext accepted")
	}
}

func TestReferenceBackendUsesPinnedRootAfterPathReplacement(t *testing.T) {
	payload := []byte("pinned-reference-root")
	fixture := newFixture(t, payload, 1)
	parent := privateTempDir(t)
	root := filepath.Join(parent, "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	moved := filepath.Join(parent, "moved")
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(moved, "artifacts", testArtifactID)); err != nil {
		t.Fatalf("artifact was not written under pinned root: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement root was used: %v", entries)
	}
}

func TestReferenceBackendRenameUncertaintyPreservesPublishedArtifact(t *testing.T) {
	payload := []byte("uncertain-rename")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	originalRename := renameNoReplace
	renameNoReplace = func(oldFD int, oldPath string, newFD int, newPath string, flags uint) error {
		if err := originalRename(oldFD, oldPath, newFD, newPath, flags); err != nil {
			return err
		}
		return errors.New("injected lost rename acknowledgement")
	}
	t.Cleanup(func() { renameNoReplace = originalRename })
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("uncertain rename error = %v", err)
	}
	renameNoReplace = originalRename
	for _, member := range artifactMembers {
		if _, err := os.Stat(filepath.Join(root, "artifacts", testArtifactID, member)); err != nil {
			t.Fatalf("published member %q was removed: %v", member, err)
		}
	}
}

func TestReferenceBackendRejectsDamagedExistingClaim(t *testing.T) {
	payload := []byte("damaged-claim")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	claimPath := filepath.Join(root, "claims", testArtifactID+".json")
	if err := os.WriteFile(claimPath, []byte("not-a-claim"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("damaged existing claim error = %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".claim-staging"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("claim staging was not cleaned: %v", entries)
	}
}

func TestSafeMemberAcceptsCanonicalIDsAndRejectsPathSyntax(t *testing.T) {
	for _, member := range []string{testArtifactID, testBackendID, testClaimID, "0123456789abcdef", "backend-x0"} {
		if !safeMember(member) {
			t.Fatalf("safeMember(%q) = false", member)
		}
	}
	for _, member := range []string{"", ".", "..", "a/b", `a\b`, "a\x00b"} {
		if safeMember(member) {
			t.Fatalf("safeMember(%q) = true", member)
		}
	}
}

func privateTempDir(t *testing.T) string {
	t.Helper()
	path := t.TempDir()
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}
