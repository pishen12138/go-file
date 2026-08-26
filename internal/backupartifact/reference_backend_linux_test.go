//go:build linux

package backupartifact

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"golang.org/x/sys/unix"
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
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrStagingUnknown) {
		t.Fatalf("nonempty staging error = %v, want ErrStagingUnknown", err)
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

func TestReferenceBackendSerializesInstancesAndOperations(t *testing.T) {
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrBackendBusy) {
		t.Fatalf("second backend open error = %v", err)
	}
	request, err := encodeCreateRequest(CreateRequest{
		ArtifactID: testArtifactID, BackendID: testBackendID, PolicySHA256: stringsOf("11", 32),
		RequestID: "abcdefabcdefabcdefabcdefabcdefab", Schema: CreateRequestSchema,
	})
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := backend.BeginCreate(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Capabilities(context.Background()); !errors.Is(err, ErrBackendBusy) {
		t.Fatalf("concurrent operation error = %v", err)
	}
	if err := backend.Close(); !errors.Is(err, ErrBackendBusy) {
		t.Fatalf("close with active operation error = %v", err)
	}
	if err := session.Abort(); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Capabilities(context.Background()); err != nil {
		t.Fatalf("backend remained busy after abort: %v", err)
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
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, service = reconcileSealedReference(t, backend, root, fixture, fixture.otherIdentity)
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
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("clean success state did not reopen: %v", err)
	}
	defer backend.Close()
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), fixture.policy, fixture.otherIdentity); err != nil {
		t.Fatalf("reopened artifact readback: %v", err)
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
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, service = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	defer backend.Close()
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
	if _, err := backend.Capabilities(context.Background()); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("commit-unknown backend was not quarantined: %v", err)
	}
	renameNoReplace = originalRename
	for _, member := range artifactMembers {
		if _, err := os.Stat(filepath.Join(root, "artifacts", testArtifactID, member)); err != nil {
			t.Fatalf("published member %q was removed: %v", member, err)
		}
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("commit intent was not preserved across reopen: %v", err)
	}
	unexpectedStage := filepath.Join(root, ".staging", "unexpected")
	if err := os.WriteFile(unexpectedStage, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrStagingUnknown) {
		t.Fatalf("reconciliation with artifact staging error = %v", err)
	}
	if _, err := os.Stat(unexpectedStage); err != nil {
		t.Fatalf("failed reconciliation removed staging evidence: %v", err)
	}
	if err := os.Remove(unexpectedStage); err != nil {
		t.Fatal(err)
	}
	wrongPolicy, err := DecodePolicy(fixture.policy)
	if err != nil {
		t.Fatal(err)
	}
	wrongPolicy.CandidateSHA256 = stringsOf("44", 32)
	wrongPolicyBytes, err := EncodePolicy(wrongPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, wrongPolicyBytes, fixture.registryBytes, fixture.identity); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("wrong reconciliation policy error = %v", err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("wrong-policy reconciliation removed commit intent: %v", err)
	}
	wrong, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	wrongIdentity, err := ParseX25519Identity([]byte(wrong.String()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, wrongIdentity); !errors.Is(err, ErrIncorrectRecipient) {
		t.Fatalf("wrong reconciliation recipient error = %v", err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("failed reconciliation removed commit intent: %v", err)
	}
	if result, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); err != nil || result.Claimed {
		t.Fatalf("commit reconciliation = %+v, error = %v", result, err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("reconciled backend did not reopen: %v", err)
	}
	defer backend.Close()
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), fixture.policy, fixture.identity); err != nil {
		t.Fatalf("reconciled artifact readback: %v", err)
	}
}

func TestReferenceBackendReconcileValidatesInputsBeforeRecovery(t *testing.T) {
	payload := []byte("validate-before-recovery")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	journalBefore := snapshotDirectoryContents(t, filepath.Join(root, "commits"))
	stagingBefore := snapshotDirectoryContents(t, filepath.Join(root, ".staging"))
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, []byte("invalid-registry"), fixture.identity); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("pending invalid registry error = %v", err)
	}
	if got := snapshotDirectoryContents(t, filepath.Join(root, "commits")); !equalByteMaps(got, journalBefore) {
		t.Fatalf("invalid registry changed commit journal")
	}
	if got := snapshotDirectoryContents(t, filepath.Join(root, ".staging")); !equalByteMaps(got, stagingBefore) {
		t.Fatalf("invalid registry changed artifact staging")
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); err != nil {
		t.Fatalf("valid reconciliation: %v", err)
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, []byte("invalid-registry"), fixture.identity); !errors.Is(err, ErrInvalidRecord) || errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("finalized invalid registry error = %v", err)
	}
	wrongPolicy, err := DecodePolicy(fixture.policy)
	if err != nil {
		t.Fatal(err)
	}
	wrongPolicy.CandidateSHA256 = stringsOf("99", 32)
	wrongPolicyBytes, err := EncodePolicy(wrongPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, wrongPolicyBytes, fixture.registryBytes, fixture.identity); !errors.Is(err, ErrArtifactTampered) || errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("finalized wrong policy error = %v", err)
	}
	wrong, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	wrongIdentity, err := ParseX25519Identity([]byte(wrong.String()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, wrongIdentity); !errors.Is(err, ErrIncorrectRecipient) || errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("finalized wrong identity error = %v", err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("input failures quarantined finalized root: %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestReferenceBackendUnknownProbeIsReadOnly(t *testing.T) {
	payload := []byte("read-only-unknown-probe")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	originalJournalFsync, originalClaimFsync := journalFsync, claimFsync
	journalFsync = func(int) error {
		t.Fatal("read-only probe called journal fsync")
		return nil
	}
	claimFsync = func(int) error {
		t.Fatal("read-only probe called claim fsync")
		return nil
	}
	t.Cleanup(func() {
		journalFsync, claimFsync = originalJournalFsync, originalClaimFsync
	})
	if err := ProbeReferenceBackendUnknown(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("read-only probe error = %v", err)
	}
}

func TestReferenceBackendRejectsArtifactSourceReappearanceAfterRename(t *testing.T) {
	payload := []byte("artifact-source-reappearance")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	originalRename := renameNoReplace
	renameNoReplace = func(oldFD int, oldPath string, newFD int, newPath string, flags uint) error {
		if err := originalRename(oldFD, oldPath, newFD, newPath, flags); err != nil {
			return err
		}
		if newPath != testArtifactID {
			return nil
		}
		source := filepath.Join(root, ".staging", oldPath)
		if err := os.Mkdir(source, 0o700); err != nil {
			return err
		}
		for _, member := range artifactMembers {
			data, err := os.ReadFile(filepath.Join(root, "artifacts", testArtifactID, member))
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(source, member), data, 0o600); err != nil {
				return err
			}
		}
		return nil
	}
	t.Cleanup(func() { renameNoReplace = originalRename })
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("source reappearance error = %v", err)
	}
	if entries, err := os.ReadDir(filepath.Join(root, "commits")); err != nil || len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), commitIntentSuffix) {
		t.Fatalf("source reappearance journal = %v, error = %v", entries, err)
	}
	if _, err := backend.Capabilities(context.Background()); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("source reappearance did not quarantine backend: %v", err)
	}
}

func TestReferenceBackendReconcilesIntentBeforePublicationRename(t *testing.T) {
	payload := []byte("intent-before-publication")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	originalRename := renameNoReplace
	renameNoReplace = func(int, string, int, string, uint) error {
		return errors.New("injected pre-publication crash")
	}
	t.Cleanup(func() { renameNoReplace = originalRename })
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("pre-publication failure = %v, want ErrCommitUnknown", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	stages, err := os.ReadDir(filepath.Join(root, ".staging"))
	if err != nil || len(stages) != 1 {
		t.Fatalf("pending stage entries = %v, error = %v", stages, err)
	}
	if _, err := os.Stat(filepath.Join(root, "artifacts", testArtifactID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("artifact was published before reconciliation: %v", err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("ordinary open accepted pre-publication intent: %v", err)
	}
	wrongPolicy, err := DecodePolicy(fixture.policy)
	if err != nil {
		t.Fatal(err)
	}
	wrongPolicy.CandidateSHA256 = stringsOf("55", 32)
	wrongPolicyBytes, err := EncodePolicy(wrongPolicy)
	if err != nil {
		t.Fatal(err)
	}
	before := map[string]map[string][]byte{
		".commit-staging": snapshotDirectoryContents(t, filepath.Join(root, ".commit-staging")),
		".staging":        snapshotDirectoryContents(t, filepath.Join(root, ".staging")),
		"artifacts":       snapshotDirectoryContents(t, filepath.Join(root, "artifacts")),
		"commits":         snapshotDirectoryContents(t, filepath.Join(root, "commits")),
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, wrongPolicyBytes, fixture.registryBytes, fixture.identity); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("wrong pre-publication policy error = %v", err)
	}
	for name, expected := range before {
		if actual := snapshotDirectoryContents(t, filepath.Join(root, name)); !equalByteMaps(actual, expected) {
			t.Fatalf("wrong policy changed %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "artifacts", testArtifactID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("wrong policy published artifact: %v", err)
	}
	renameNoReplace = originalRename
	if result, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); err != nil || result.Claimed {
		t.Fatalf("pre-publication reconciliation = %+v, error = %v", result, err)
	}
	if stages, err := os.ReadDir(filepath.Join(root, ".staging")); err != nil || len(stages) != 0 {
		t.Fatalf("reconciled stage entries = %v, error = %v", stages, err)
	}
	if _, err := os.Stat(filepath.Join(root, "artifacts", testArtifactID)); err != nil {
		t.Fatalf("reconciled artifact missing: %v", err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("reconciled backend did not reopen: %v", err)
	}
	defer backend.Close()
}

func TestReferenceBackendRebuildsPartialStagedCommitIntent(t *testing.T) {
	payload := []byte("partial-staged-commit-intent")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	originalRename := journalRenameNoReplace
	journalRenameNoReplace = func(int, string, int, string, uint) error {
		return errors.New("injected intent publication failure")
	}
	t.Cleanup(func() { journalRenameNoReplace = originalRename })
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("intent publication error = %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".commit-staging"))
	if err != nil || len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), commitIntentSuffix) {
		t.Fatalf("staged intent entries = %v, error = %v", entries, err)
	}
	stagedIntent := filepath.Join(root, ".commit-staging", entries[0].Name())
	if err := os.WriteFile(stagedIntent, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("ordinary open accepted partial staged intent: %v", err)
	}
	journalRenameNoReplace = originalRename
	if result, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); err != nil || result.Claimed {
		t.Fatalf("partial staged intent reconciliation = %+v, error = %v", result, err)
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".commit-staging")); err != nil || len(entries) != 0 {
		t.Fatalf("commit staging after recovery = %v, error = %v", entries, err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("backend did not reopen after intent recovery: %v", err)
	}
	defer backend.Close()
}

func TestReferenceBackendRebuildsSecondArtifactStagedIntent(t *testing.T) {
	payload := []byte("second-artifact-staged-intent")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, _ = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	secondPolicy, err := DecodePolicy(fixture.policy)
	if err != nil {
		t.Fatal(err)
	}
	secondPolicy.ArtifactID = stringsOf("66", 16)
	secondPolicy.PolicyID = stringsOf("77", 16)
	secondPolicyBytes, err := EncodePolicy(secondPolicy)
	if err != nil {
		t.Fatal(err)
	}
	originalRename := journalRenameNoReplace
	journalRenameNoReplace = func(int, string, int, string, uint) error {
		return errors.New("injected second intent publication failure")
	}
	t.Cleanup(func() { journalRenameNoReplace = originalRename })
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), secondPolicyBytes, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("second intent publication error = %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	journalRenameNoReplace = originalRename
	if result, err := ReconcileReferenceCommit(context.Background(), root, secondPolicyBytes, fixture.registryBytes, fixture.identity); err != nil || result.ArtifactID != secondPolicy.ArtifactID {
		t.Fatalf("second artifact reconciliation = %+v, %v", result, err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("multi-artifact root did not reopen: %v", err)
	}
	defer backend.Close()
}

func TestReferenceBackendRejectsOrphanStagedIntentBeforeMutation(t *testing.T) {
	payload := []byte("orphan-staged-intent")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, _ = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	orphanName := stringsOf("88", 16) + commitIntentSuffix
	orphanPath := filepath.Join(root, ".commit-staging", orphanName)
	if err := os.WriteFile(orphanPath, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	commitsBefore := snapshotDirectoryContents(t, filepath.Join(root, "commits"))
	stagingBefore := snapshotDirectoryContents(t, filepath.Join(root, ".commit-staging"))
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("orphan staged intent error = %v", err)
	}
	if commitsAfter := snapshotDirectoryContents(t, filepath.Join(root, "commits")); !equalByteMaps(commitsAfter, commitsBefore) {
		t.Fatal("orphan staged intent changed published journal")
	}
	if stagingAfter := snapshotDirectoryContents(t, filepath.Join(root, ".commit-staging")); !equalByteMaps(stagingAfter, stagingBefore) {
		t.Fatal("orphan staged intent changed staging evidence")
	}
}

func TestReferenceBackendCommitIntentRenameAcknowledgmentLossConverges(t *testing.T) {
	payload := []byte("intent-rename-ack-loss")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	originalRename := journalRenameNoReplace
	journalRenameNoReplace = func(oldFD int, oldPath string, newFD int, newPath string, flags uint) error {
		if err := originalRename(oldFD, oldPath, newFD, newPath, flags); err != nil {
			return err
		}
		return errors.New("injected intent rename acknowledgment loss")
	}
	t.Cleanup(func() { journalRenameNoReplace = originalRename })
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatalf("intent acknowledgment loss did not converge: %v", err)
	}
	journalRenameNoReplace = originalRename
	backend, _ = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	defer backend.Close()
}

func TestReferenceBackendReconcilesV2ApplicationBeforePublicationRename(t *testing.T) {
	var encoded bytes.Buffer
	if _, err := streamApplicationPayload(context.Background(), &encoded, applicationPayloadTestMembers(applicationPayloadTestContents(), 0)); err != nil {
		t.Fatal(err)
	}
	payload := encoded.Bytes()
	fixture := newFixture(t, payload, 1)
	spec := policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
	policy, err := NewPolicy(spec, fixture.registry)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	originalRename := renameNoReplace
	renameNoReplace = func(int, string, int, string, uint) error {
		return errors.New("injected V2 pre-publication crash")
	}
	t.Cleanup(func() { renameNoReplace = originalRename })
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SealApplicationPayload(context.Background(), policy, applicationPayloadTestSources(applicationPayloadTestContents()), fixture.signingKey); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("V2 pre-publication seal error = %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	renameNoReplace = originalRename
	if result, err := ReconcileReferenceCommit(context.Background(), root, policy, fixture.registryBytes, fixture.identity); err != nil || result.Claimed {
		t.Fatalf("V2 reconciliation = %+v, error = %v", result, err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := service.Check(context.Background(), policy, fixture.identity); err != nil || result.Claimed {
		t.Fatalf("V2 reconciled readback = %+v, error = %v", result, err)
	}
	if result, err := service.VerifyAndClaim(context.Background(), policy, fixture.identity, testClaimID); err != nil || !result.Claimed {
		t.Fatalf("V2 reconciled claim = %+v, error = %v", result, err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := service.VerifyAndClaim(context.Background(), policy, fixture.identity, testClaimID); err != nil || !result.Claimed {
		t.Fatalf("V2 reopened idempotent claim = %+v, error = %v", result, err)
	}
}

func TestReferenceBackendRejectsFinalizedArtifactInodeReplacement(t *testing.T) {
	payload := []byte("replaced-finalized-artifact")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, _ = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(root, "artifacts", testArtifactID)
	original := artifact + "-original"
	if err := os.Rename(artifact, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(artifact, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, member := range artifactMembers {
		data, err := os.ReadFile(filepath.Join(original, member))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(artifact, member), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("replaced finalized artifact error = %v", err)
	}
}

func TestReferenceBackendRejectsFinalizedMemberTamper(t *testing.T) {
	for _, member := range artifactMembers {
		t.Run(member, func(t *testing.T) {
			payload := []byte("finalized-member-tamper-" + member)
			fixture := newFixture(t, payload, 1)
			root := filepath.Join(privateTempDir(t), "backend")
			backend, err := InitReferenceBackend(root, testBackendID)
			if err != nil {
				t.Fatal(err)
			}
			service, err := NewService(backend, fixture.registryBytes)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
				t.Fatal(err)
			}
			backend, _ = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
			if err := backend.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, "artifacts", testArtifactID, member)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)-1] ^= 1
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
				t.Fatalf("finalized member tamper error = %v", err)
			}
		})
	}
}

func TestReferenceBackendRejectsArtifactWithoutJournalPair(t *testing.T) {
	payload := []byte("artifact-without-journal")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, _ = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "commits"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if err := os.Remove(filepath.Join(root, "commits", entry.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("artifact without journal pair error = %v", err)
	}
}

func TestReferenceBackendFinalProofSyncFailureIsReprovenOnOpen(t *testing.T) {
	payload := []byte("final-proof-sync-failure")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	originalFsync := journalFsync
	injected := false
	journalFsync = func(fd int) error {
		entries, err := os.ReadDir(filepath.Join(root, "commits"))
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !injected && strings.HasSuffix(entry.Name(), commitFinalSuffix) {
				injected = true
				return errors.New("injected final journal sync failure")
			}
		}
		return originalFsync(fd)
	}
	t.Cleanup(func() { journalFsync = originalFsync })
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("final journal sync error = %v", err)
	}
	if !injected {
		t.Fatal("final journal sync fault was not injected")
	}
	journalFsync = originalFsync
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("visible final proof was not durably reproven on open: %v", err)
	}
	defer backend.Close()
}

func TestReferenceBackendRebuildsPartialFinalProofStaging(t *testing.T) {
	payload := []byte("partial-final-proof-staging")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "commits"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("pending journal entries = %v, error = %v", entries, err)
	}
	stageID := strings.TrimSuffix(entries[0].Name(), commitIntentSuffix)
	partial := filepath.Join(root, ".commit-staging", stageID+commitFinalSuffix)
	if err := os.WriteFile(partial, []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("ordinary open accepted partial final staging: %v", err)
	}
	if result, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); err != nil || result.Claimed {
		t.Fatalf("partial final staging reconciliation = %+v, error = %v", result, err)
	}
	if staged, err := os.ReadDir(filepath.Join(root, ".commit-staging")); err != nil || len(staged) != 0 {
		t.Fatalf("final staging after reconciliation = %v, error = %v", staged, err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("backend did not reopen after staged proof rebuild: %v", err)
	}
	defer backend.Close()
}

func TestReferenceBackendFinalProofRenameAcknowledgmentLossConverges(t *testing.T) {
	payload := []byte("final-proof-rename-ack-loss")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	originalRename := renameNoReplace
	renameNoReplace = func(oldFD int, oldPath string, newFD int, newPath string, flags uint) error {
		if err := originalRename(oldFD, oldPath, newFD, newPath, flags); err != nil {
			return err
		}
		return errors.New("injected final proof rename acknowledgment loss")
	}
	t.Cleanup(func() { renameNoReplace = originalRename })
	if result, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); err != nil || result.Claimed {
		t.Fatalf("lost final rename acknowledgment reconciliation = %+v, error = %v", result, err)
	}
	renameNoReplace = originalRename
	if staged, err := os.ReadDir(filepath.Join(root, ".commit-staging")); err != nil || len(staged) != 0 {
		t.Fatalf("final staging after lost acknowledgment = %v, error = %v", staged, err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
}

func TestReferenceBackendReconcileConvergesReappearedFinalProofSource(t *testing.T) {
	payload := []byte("reappeared-final-proof-source")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, _ = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "commits"))
	if err != nil {
		t.Fatal(err)
	}
	finalName := ""
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), commitFinalSuffix) {
			finalName = entry.Name()
		}
	}
	if finalName == "" {
		t.Fatal("final proof is missing")
	}
	finalBytes, err := os.ReadFile(filepath.Join(root, "commits", finalName))
	if err != nil {
		t.Fatal(err)
	}
	reappeared := filepath.Join(root, ".commit-staging", finalName)
	if err := os.WriteFile(reappeared, finalBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("ordinary open accepted reappeared final source: %v", err)
	}
	wrongPolicy, err := DecodePolicy(fixture.policy)
	if err != nil {
		t.Fatal(err)
	}
	wrongPolicy.CandidateSHA256 = stringsOf("aa", 32)
	wrongPolicyBytes, err := EncodePolicy(wrongPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileReferenceCommit(context.Background(), root, wrongPolicyBytes, fixture.registryBytes, fixture.identity); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("wrong policy with reappeared final source error = %v", err)
	}
	if stored, err := os.ReadFile(reappeared); err != nil || !bytes.Equal(stored, finalBytes) {
		t.Fatalf("wrong policy changed reappeared final source: %q, %v", stored, err)
	}
	if result, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); err != nil || result.Claimed {
		t.Fatalf("final source convergence = %+v, %v", result, err)
	}
	if _, err := os.Stat(reappeared); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reappeared final source remains: %v", err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("converged root did not reopen: %v", err)
	}
	defer backend.Close()
}

func TestReferenceBackendRejectsMutationDuringFinalProof(t *testing.T) {
	payload := []byte("mutation-during-final-proof")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	originalFinalize := finalizeCommitJournal
	finalizeCommitJournal = func(rootFD, fd int, name string, data []byte) error {
		path := filepath.Join(root, "artifacts", testArtifactID, "ciphertext.age")
		ciphertext, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		ciphertext[len(ciphertext)-1] ^= 1
		if err := os.WriteFile(path, ciphertext, 0o600); err != nil {
			return err
		}
		return originalFinalize(rootFD, fd, name, data)
	}
	t.Cleanup(func() { finalizeCommitJournal = originalFinalize })
	if _, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, fixture.identity); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("mutation during final proof error = %v", err)
	}
	finalizeCommitJournal = originalFinalize
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("post-final mutation evidence reopened cleanly: %v", err)
	}
}

func TestReferenceBackendRejectsCanonicalClaimBindingTamper(t *testing.T) {
	payload := []byte("canonical-claim-tamper")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, service = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	claimPath := filepath.Join(root, "claims", testArtifactID+".json")
	stored, err := os.ReadFile(claimPath)
	if err != nil {
		t.Fatal(err)
	}
	var record referenceClaimRecord
	if err := decodeCanonical(stored, &record); err != nil {
		t.Fatal(err)
	}
	responseBytes, err := decodeReferenceClaimPart(record.ReadbackResponse)
	if err != nil {
		t.Fatal(err)
	}
	response, err := decodeReadbackResponse(responseBytes)
	if err != nil {
		t.Fatal(err)
	}
	response.ReceiptSHA256 = stringsOf("55", 32)
	responseBytes, err = encodeReadbackResponse(response)
	if err != nil {
		t.Fatal(err)
	}
	record.ReadbackResponse = base64.RawURLEncoding.EncodeToString(responseBytes)
	stored, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claimPath, stored, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrArtifactTampered) || errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("canonical claim binding tamper open error = %v", err)
	}
}

func TestReferenceBackendRejectsSelfConsistentClaimOutsidePolicy(t *testing.T) {
	payload := []byte("claim-recipient-closure")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, service = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	claimPath := filepath.Join(root, "claims", testArtifactID+".json")
	stored, err := os.ReadFile(claimPath)
	if err != nil {
		t.Fatal(err)
	}
	var record referenceClaimRecord
	if err := decodeCanonical(stored, &record); err != nil {
		t.Fatal(err)
	}
	claimBytes, err := decodeReferenceClaimPart(record.Claim)
	if err != nil {
		t.Fatal(err)
	}
	var claim Claim
	if err := decodeCanonical(claimBytes, &claim); err != nil {
		t.Fatal(err)
	}
	other, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	claim.IdentityKeyID = EncryptionKeyID(other.Recipient().String())
	claimBytes, err = json.Marshal(claim)
	if err != nil {
		t.Fatal(err)
	}
	record.Claim = base64.RawURLEncoding.EncodeToString(claimBytes)
	stored, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claimPath, stored, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrArtifactTampered) || errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("self-consistent out-of-policy claim error = %v", err)
	}
}

func TestReferenceBackendRejectsMalformedCommitJournal(t *testing.T) {
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	name := "00112233445566778899aabbccddeeff" + commitIntentSuffix
	path := filepath.Join(root, "commits", name)
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("malformed commit journal error = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("malformed commit evidence was removed: %v", err)
	}
}

func TestReferenceBackendV1RootIsLegacyReadbackOnly(t *testing.T) {
	payload := []byte("legacy-v1-root-readback")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	commitEntries, err := os.ReadDir(filepath.Join(root, "commits"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range commitEntries {
		if err := os.Remove(filepath.Join(root, "commits", entry.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(root, "commits")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, ".commit-staging")); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, "backend.json")
	configBytes, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config referenceBackendConfig
	if err := decodeCanonical(configBytes, &config); err != nil {
		t.Fatal(err)
	}
	config.Schema = legacyReferenceBackendSchema
	configBytes, err = json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, configBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateReferenceBackendForCreate(context.Background(), root); !errors.Is(err, ErrReferenceOnly) {
		t.Fatalf("legacy create preflight error = %v, want ErrReferenceOnly", err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("legacy V1 root did not reopen: %v", err)
	}
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), fixture.policy, fixture.identity); err != nil {
		t.Fatalf("legacy V1 root readback: %v", err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrReferenceOnly) {
		t.Fatalf("legacy V1 root accepted new seal: %v", err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatalf("legacy V1 root claim: %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	claimPath := filepath.Join(root, "claims", testArtifactID+".json")
	wrapped, err := os.ReadFile(claimPath)
	if err != nil {
		t.Fatal(err)
	}
	var claimRecord referenceClaimRecord
	if err := decodeCanonical(wrapped, &claimRecord); err != nil {
		t.Fatal(err)
	}
	rawClaim, err := decodeReferenceClaimPart(claimRecord.Claim)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claimPath, rawClaim, 0o600); err != nil {
		t.Fatal(err)
	}
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatalf("legacy raw claim was not idempotent: %v", err)
	}
}

func TestReferenceBackendPendingCommitDominatesRootTamper(t *testing.T) {
	payload := []byte("pending-commit-root-tamper")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(root, "unexpected")
	if err := os.WriteFile(extra, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("pending commit plus root tamper error = %v", err)
	}
	if _, err := os.Stat(extra); err != nil {
		t.Fatalf("root tamper evidence was removed: %v", err)
	}
}

func TestReferenceBackendUnknownEvidenceDominatesDamagedConfigAndRoot(t *testing.T) {
	t.Run("pending-commit-damaged-config", func(t *testing.T) {
		payload := []byte("pending-commit-damaged-config")
		fixture := newFixture(t, payload, 1)
		root := filepath.Join(privateTempDir(t), "backend")
		backend, err := InitReferenceBackend(root, testBackendID)
		if err != nil {
			t.Fatal(err)
		}
		service, err := NewService(backend, fixture.registryBytes)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
			t.Fatal(err)
		}
		if err := backend.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "backend.json"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrInvalidRecord) {
			t.Fatalf("pending commit plus damaged config error = %v", err)
		}
	})
	for _, test := range []struct {
		name      string
		directory string
		unknown   error
	}{
		{name: "artifact-staging-root-tamper", directory: ".staging", unknown: ErrStagingUnknown},
		{name: "claim-staging-root-tamper", directory: ".claim-staging", unknown: ErrClaimUnknown},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := filepath.Join(privateTempDir(t), "backend")
			backend, err := InitReferenceBackend(root, testBackendID)
			if err != nil {
				t.Fatal(err)
			}
			if err := backend.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, test.directory, "unknown"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "unexpected"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := OpenReferenceBackend(root); !errors.Is(err, test.unknown) || !errors.Is(err, ErrArtifactTampered) {
				t.Fatalf("unknown evidence plus root tamper error = %v", err)
			}
		})
	}
}

func TestReferenceBackendRejectsPreexistingClaimBeforeCreate(t *testing.T) {
	payload := []byte("preexisting-claim-before-create")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	if err := os.WriteFile(filepath.Join(root, "claims", testArtifactID+".json"), []byte("orphan"), 0o600); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrArtifactExists) {
		t.Fatalf("preexisting claim create error = %v, want ErrArtifactExists", err)
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".staging")); err != nil || len(entries) != 0 {
		t.Fatalf("preexisting claim created staging evidence: %v, error = %v", entries, err)
	}
}

func TestReferenceBackendFailedAbortIsStagingUnknownAndQuarantined(t *testing.T) {
	payload := []byte("failed-abort")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	originalUnlink := abortUnlinkAt
	abortUnlinkAt = func(directoryFD int, name string, flags int) error {
		if name == "ciphertext.age" {
			return errors.New("injected ciphertext unlink failure")
		}
		return originalUnlink(directoryFD, name, flags)
	}
	t.Cleanup(func() { abortUnlinkAt = originalUnlink })
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Seal(context.Background(), fixture.policy, bytes.NewReader([]byte("wrong")), fixture.signingKey)
	if !errors.Is(err, ErrStagingUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("failed abort error = %v", err)
	}
	if _, err := backend.Capabilities(context.Background()); !errors.Is(err, ErrStagingUnknown) {
		t.Fatalf("staging-unknown backend was not quarantined: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".staging"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("staging evidence count = %d, want 1", len(entries))
	}
	if _, err := os.Stat(filepath.Join(root, ".staging", entries[0].Name(), "ciphertext.age")); err != nil {
		t.Fatalf("ciphertext staging evidence was removed: %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	abortUnlinkAt = originalUnlink
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrStagingUnknown) {
		t.Fatalf("nonempty artifact staging reopen error = %v", err)
	}
}

func TestReferenceBackendReprovesAbortSyncFailureOnOpen(t *testing.T) {
	payload := []byte("abort-parent-sync-failure")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	originalFsync := abortFsync
	fsyncCalls := 0
	abortFsync = func(fd int) error {
		fsyncCalls++
		if fsyncCalls == 1 {
			return errors.New("injected staging parent sync failure")
		}
		return originalFsync(fd)
	}
	t.Cleanup(func() { abortFsync = originalFsync })
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader([]byte("wrong")), fixture.signingKey); !errors.Is(err, ErrStagingUnknown) {
		t.Fatalf("abort sync failure error = %v", err)
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".staging")); err != nil || len(entries) != 0 {
		t.Fatalf("abort sync failure retained visible stage = %v, error = %v", entries, err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	abortFsync = originalFsync
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("open did not reprove empty staging parent: %v", err)
	}
	defer backend.Close()
}

func TestReferenceBackendClaimAcknowledgmentLossIsClaimUnknownAndRetryableAfterReopen(t *testing.T) {
	payload := []byte("uncertain-claim")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, service = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	originalLink := claimLinkCreateOnly
	claimLinkCreateOnly = func(oldFD int, newFD int, newPath string) error {
		if err := originalLink(oldFD, newFD, newPath); err != nil {
			return err
		}
		return errors.New("injected lost claim rename acknowledgement")
	}
	t.Cleanup(func() { claimLinkCreateOnly = originalLink })
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); !errors.Is(err, ErrClaimUnknown) {
		t.Fatalf("uncertain claim error = %v", err)
	}
	if _, err := backend.Capabilities(context.Background()); !errors.Is(err, ErrClaimUnknown) {
		t.Fatalf("claim-unknown backend was not quarantined: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "claims", testArtifactID+".json")); err != nil {
		t.Fatalf("published claim was not preserved: %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	claimLinkCreateOnly = originalLink
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("backend could not reopen after published claim acknowledgment loss: %v", err)
	}
	defer backend.Close()
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatalf("same claim ID was not idempotent after reopen: %v", err)
	}
}

func TestReferenceBackendClaimLinkFailureLeavesNoStageAndIsRetryable(t *testing.T) {
	payload := []byte("claim-link-failure")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, service = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	originalLink := claimLinkCreateOnly
	claimLinkCreateOnly = func(int, int, string) error {
		return errors.New("injected claim link failure")
	}
	t.Cleanup(func() { claimLinkCreateOnly = originalLink })
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); !errors.Is(err, ErrClaimUnknown) {
		t.Fatalf("claim link failure error = %v", err)
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".claim-staging")); err != nil || len(entries) != 0 {
		t.Fatalf("anonymous claim left visible staging = %v, error = %v", entries, err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	claimLinkCreateOnly = originalLink
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("claim link failure did not converge on reopen: %v", err)
	}
	defer backend.Close()
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatalf("claim retry after link failure: %v", err)
	}
}

func TestReferenceBackendClaimSyncFailureConverges(t *testing.T) {
	payload := []byte("claim-parent-sync-failure")
	fixture := newFixture(t, payload, 1)
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, service = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	originalFsync := claimFsync
	fsyncCalls := 0
	claimFsync = func(fd int) error {
		fsyncCalls++
		if fsyncCalls == 1 {
			return errors.New("injected first claim parent sync failure")
		}
		return originalFsync(fd)
	}
	t.Cleanup(func() { claimFsync = originalFsync })
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); !errors.Is(err, ErrClaimUnknown) {
		t.Fatalf("claim sync failure error = %v", err)
	}
	if fsyncCalls != 1 {
		t.Fatalf("claim publication fsync calls = %d, want one claims parent", fsyncCalls)
	}
	if _, err := backend.Capabilities(context.Background()); !errors.Is(err, ErrClaimUnknown) {
		t.Fatalf("claim sync failure did not quarantine backend: %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	claimFsync = originalFsync
	backend, err = OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("claim sync failure did not converge on reopen: %v", err)
	}
	defer backend.Close()
	service, err = NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatalf("converged claim was not idempotent: %v", err)
	}
}

func TestReferenceBackendClassifiesNonemptyClaimStagingOnOpen(t *testing.T) {
	root := filepath.Join(privateTempDir(t), "backend")
	backend, err := InitReferenceBackend(root, testBackendID)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".claim-staging", "unknown.json"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrClaimUnknown) {
		t.Fatalf("nonempty claim staging reopen error = %v", err)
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
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend, service = reconcileSealedReference(t, backend, root, fixture, fixture.identity)
	defer backend.Close()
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

func TestLinkAnonymousFileFallsBackOnEmptyPathENOENT(t *testing.T) {
	originalLink := anonymousLinkAt
	calls := 0
	anonymousLinkAt = func(oldFD int, oldPath string, newFD int, newPath string, flags int) error {
		calls++
		if calls == 1 {
			if oldFD != 42 || oldPath != "" || newFD != 84 || newPath != "claim.json" || flags != unix.AT_EMPTY_PATH {
				t.Fatalf("empty-path link call = (%d, %q, %d, %q, %d)", oldFD, oldPath, newFD, newPath, flags)
			}
			return unix.ENOENT
		}
		if oldFD != unix.AT_FDCWD || oldPath != "/proc/self/fd/42" || newFD != 84 || newPath != "claim.json" || flags != unix.AT_SYMLINK_FOLLOW {
			t.Fatalf("fallback link call = (%d, %q, %d, %q, %d)", oldFD, oldPath, newFD, newPath, flags)
		}
		return unix.EXDEV
	}
	t.Cleanup(func() { anonymousLinkAt = originalLink })
	if err := linkAnonymousFileAt(42, 84, "claim.json"); !errors.Is(err, unix.EXDEV) {
		t.Fatalf("fallback error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("anonymous link calls = %d, want 2", calls)
	}
}

func TestLinkAnonymousFilePublishesAsUnprivilegedUID(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires an unprivileged uid")
	}
	root := privateTempDir(t)
	directoryFD, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(directoryFD)
	fileFD, err := unix.Openat(directoryFD, ".", unix.O_RDWR|unix.O_TMPFILE|unix.O_CLOEXEC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fileFD)
	contents := []byte("anonymous-link-fallback")
	if written, err := unix.Write(fileFD, contents); err != nil || written != len(contents) {
		t.Fatalf("write anonymous file = %d, %v", written, err)
	}
	if err := unix.Fsync(fileFD); err != nil {
		t.Fatal(err)
	}
	var anonymousStat unix.Stat_t
	if err := unix.Fstat(fileFD, &anonymousStat); err != nil {
		t.Fatal(err)
	}
	if err := linkAnonymousFileAt(fileFD, directoryFD, "published"); err != nil {
		t.Fatalf("unprivileged anonymous link: %v", err)
	}
	if err := unix.Fsync(directoryFD); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(filepath.Join(root, "published"))
	if err != nil || !bytes.Equal(stored, contents) {
		t.Fatalf("published contents = %q, %v", stored, err)
	}
	var publishedStat unix.Stat_t
	if err := unix.Fstatat(directoryFD, "published", &publishedStat, unix.AT_SYMLINK_NOFOLLOW); err != nil ||
		anonymousStat.Dev != publishedStat.Dev || anonymousStat.Ino != publishedStat.Ino || publishedStat.Nlink != 1 {
		t.Fatalf("published inode = %+v, anonymous = %+v, error = %v", publishedStat, anonymousStat, err)
	}
}

func snapshotDirectoryContents(t *testing.T, path string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	contents := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		contents[entry.Name()], err = os.ReadFile(filepath.Join(path, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
	}
	return contents
}

func equalByteMaps(left, right map[string][]byte) bool {
	if len(left) != len(right) {
		return false
	}
	for name, contents := range left {
		if !bytes.Equal(contents, right[name]) {
			return false
		}
	}
	return true
}

func privateTempDir(t *testing.T) string {
	t.Helper()
	path := t.TempDir()
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func reconcileSealedReference(t *testing.T, backend *ReferenceBackend, root string, fixture fixture, identity *X25519Identity) (*ReferenceBackend, *Service) {
	t.Helper()
	if _, err := backend.Capabilities(context.Background()); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("sealed backend was not pending independent reconciliation: %v", err)
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReferenceBackend(root); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("pending commit did not survive reopen: %v", err)
	}
	if result, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, identity); err != nil || result.Claimed {
		t.Fatalf("commit reconciliation = %+v, error = %v", result, err)
	}
	// Repeat the full readback to model a lost reconciliation response.
	if result, err := ReconcileReferenceCommit(context.Background(), root, fixture.policy, fixture.registryBytes, identity); err != nil || result.Claimed {
		t.Fatalf("idempotent commit reconciliation = %+v, error = %v", result, err)
	}
	backend, err := OpenReferenceBackend(root)
	if err != nil {
		t.Fatalf("reconciled backend did not reopen: %v", err)
	}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		_ = backend.Close()
		t.Fatal(err)
	}
	return backend, service
}
