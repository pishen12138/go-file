//go:build linux

package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLinuxOpenVerifiedBlobReturnsSealedImmutableSnapshot(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("immutable verified download payload")
	result, err := service.Upload(context.Background(), textRequest("owner-1", "snapshot.txt", payload, bytes.NewReader(payload)))
	if err != nil {
		t.Fatal(err)
	}
	blob, err := service.OpenVerifiedBlob(context.Background(), descriptorForResult(store, result))
	if err != nil {
		t.Fatal(err)
	}
	defer blob.Close()

	mutated := bytes.Repeat([]byte("x"), len(payload))
	path := filepath.Join(root, StagedDirectoryName, result.StorageKey)
	if err := os.WriteFile(path, mutated, 0600); err != nil {
		t.Fatalf("mutate authoritative staged inode: %v", err)
	}
	read, err := io.ReadAll(blob)
	if err != nil || !bytes.Equal(read, payload) {
		t.Fatalf("verified snapshot = %q, %v; want original %q", read, err, payload)
	}

	concrete, ok := blob.(*verifiedBlob)
	if !ok || concrete.file == nil {
		t.Fatal("verified blob did not retain a snapshot file")
	}
	if _, err := concrete.file.WriteAt([]byte("!"), 0); err == nil {
		t.Fatal("sealed snapshot accepted a write")
	}
	if err := concrete.file.Truncate(0); err == nil {
		t.Fatal("sealed snapshot accepted truncation")
	}
}

func TestLinuxIntakeRejectsNonPrivateRootMode(t *testing.T) {
	root := filepath.Join(t.TempDir(), "intake")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0755); err != nil {
		t.Fatal(err)
	}
	service, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
	if service != nil {
		_ = service.Close()
	}
	if service != nil || !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("New(0755 root) = %v, %v; want ErrUnsafeStorage", service, err)
	}
}

func TestLinuxSuccessfulUploadUsesReadableRetainedHandle(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("successful Linux upload\n")
	result, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, StagedDirectoryName, result.StorageKey))
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("staged payload = %q, %v", got, err)
	}
}

func TestSafeLinuxStorageAncestorOwnershipChain(t *testing.T) {
	const serviceUID = uint32(1000)
	tests := []struct {
		name string
		uid  uint32
		mode uint32
		want bool
	}{
		{name: "root filesystem", uid: 0, mode: unix.S_IFDIR | 0755, want: true},
		{name: "root owned var", uid: 0, mode: unix.S_IFDIR | 0755, want: true},
		{name: "root owned sticky var tmp", uid: 0, mode: unix.S_IFDIR | unix.S_ISVTX | 0777, want: true},
		{name: "service private chain", uid: serviceUID, mode: unix.S_IFDIR | 0700, want: true},
		{name: "attacker owned 0755 ancestor", uid: 2000, mode: unix.S_IFDIR | 0755},
		{name: "attacker owned sticky ancestor", uid: 2000, mode: unix.S_IFDIR | unix.S_ISVTX | 0777},
		{name: "service writable non sticky ancestor", uid: serviceUID, mode: unix.S_IFDIR | 0770},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stat := unix.Stat_t{Uid: test.uid, Mode: test.mode}
			if got := safeLinuxStorageAncestor(stat, serviceUID); got != test.want {
				t.Fatalf("safeLinuxStorageAncestor(uid=%d, mode=%#o) = %v, want %v", test.uid, test.mode, got, test.want)
			}
		})
	}
}

func TestLinuxRetainedDirectoriesResistPathnameReplacement(t *testing.T) {
	for _, replaced := range []string{"root", TempDirectoryName, StagedDirectoryName} {
		t.Run(replaced, func(t *testing.T) {
			store := newFakeStore()
			service, root, _ := newTestService(t, store, goodCapacity(), Options{})
			payload := []byte("descriptor relative payload")
			var detached, replacement string
			service.beforePlacement = func() {
				switch replaced {
				case "root":
					detached = root + "-detached"
					replacement = root
				case TempDirectoryName:
					detached = filepath.Join(root, "temp-detached")
					replacement = filepath.Join(root, TempDirectoryName)
				case StagedDirectoryName:
					detached = filepath.Join(root, "staged-detached")
					replacement = filepath.Join(root, StagedDirectoryName)
				}
				if err := os.Rename(replacement, detached); err != nil {
					t.Fatalf("replace %s pathname: %v", replaced, err)
				}
				if err := os.Mkdir(replacement, 0700); err != nil {
					t.Fatalf("create replacement %s: %v", replaced, err)
				}
				if err := os.WriteFile(filepath.Join(replacement, "sentinel"), []byte("replacement"), 0600); err != nil {
					t.Fatalf("write replacement sentinel: %v", err)
				}
			}

			_, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
			if !errors.Is(err, ErrUnsafeStorage) {
				t.Fatalf("Upload() error = %v; want ErrUnsafeStorage", err)
			}
			if store.commitCalls != 0 || store.reservedCount() != 0 || store.failedCount() != 1 {
				t.Fatalf("store state commits=%d reserved=%d failed=%d; want 0/0/1", store.commitCalls, store.reservedCount(), store.failedCount())
			}
			sentinel, readErr := os.ReadFile(filepath.Join(replacement, "sentinel"))
			if readErr != nil || string(sentinel) != "replacement" {
				t.Fatalf("replacement sentinel = %q, %v; want untouched", sentinel, readErr)
			}
			for _, directory := range detachedArtifactDirectories(detached, replaced) {
				entries, readErr := os.ReadDir(directory)
				if readErr != nil {
					t.Fatalf("read detached %s artifact directory: %v", replaced, readErr)
				}
				for _, entry := range entries {
					if strings.HasSuffix(entry.Name(), ".upload") || len(entry.Name()) == keyBytes*2 {
						t.Fatalf("detached %s retained artifact entry %q", replaced, entry.Name())
					}
				}
			}
		})
	}
}

func TestLinuxStagedReplacementDuringCommitFailsClosed(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("commit identity payload")
	replacement := []byte("unowned replacement")
	var movedPath, stagedPath string
	store.commitHook = func() {
		reservations := store.reservationsLocked()
		if len(reservations) != 1 {
			t.Fatalf("reservations during commit = %d; want one", len(reservations))
		}
		stagedPath = filepath.Join(root, StagedDirectoryName, reservations[0].StorageKey)
		movedPath = stagedPath + ".moved"
		if err := os.Rename(stagedPath, movedPath); err != nil {
			t.Fatalf("move verified staged file: %v", err)
		}
		if err := os.WriteFile(stagedPath, replacement, 0600); err != nil {
			t.Fatalf("write staged replacement: %v", err)
		}
	}

	result, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if result.StorageKey == "" || !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("Upload() result=%+v error=%v; want result identity and ErrUnsafeStorage", result, err)
	}
	if store.committedCount() != 1 || !service.unavailable.Load() {
		t.Fatalf("committed=%d unavailable=%v; want committed recovery state and fail-stop", store.committedCount(), service.unavailable.Load())
	}
	got, readErr := os.ReadFile(stagedPath)
	if readErr != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("staged replacement = %q, %v; want preserved", got, readErr)
	}
	got, readErr = os.ReadFile(movedPath)
	if readErr != nil || !bytes.Equal(got, payload) {
		t.Fatalf("moved verified artifact = %q, %v; want preserved", got, readErr)
	}
}

func TestLinuxStagedMutationDuringCommitFailsClosed(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("commit mutation payload")
	store.commitHook = func() {
		reservations := store.reservationsLocked()
		if len(reservations) != 1 {
			t.Fatalf("reservations during commit = %d; want one", len(reservations))
		}
		path := filepath.Join(root, StagedDirectoryName, reservations[0].StorageKey)
		if err := os.WriteFile(path, bytes.Repeat([]byte("x"), len(payload)), 0600); err != nil {
			t.Fatalf("mutate staged file during commit: %v", err)
		}
	}

	result, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if result.StorageKey == "" || !errors.Is(err, ErrVerification) {
		t.Fatalf("Upload() result=%+v error=%v; want result identity and ErrVerification", result, err)
	}
	if store.committedCount() != 1 || !service.unavailable.Load() {
		t.Fatalf("committed=%d unavailable=%v; want committed recovery state and fail-stop", store.committedCount(), service.unavailable.Load())
	}
}

func TestLinuxSameSizeContentMutationFailsVerification(t *testing.T) {
	original := []byte("original staged payload")
	mutated := bytes.Repeat([]byte("x"), len(original))
	path := filepath.Join(t.TempDir(), "staged")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	checksum := sha256.Sum256(original)
	if err := os.WriteFile(path, mutated, 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyPrivateFileContent(context.Background(), file, int64(len(original)), hex.EncodeToString(checksum[:])); !errors.Is(err, ErrVerification) {
		t.Fatalf("verifyPrivateFileContent() error = %v; want ErrVerification", err)
	}
}

func TestLinuxPrivateFileVerificationHonorsCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staged")
	if err := os.WriteFile(path, []byte("payload"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := verifyPrivateFileContent(ctx, file, 7, strings.Repeat("0", sha256.Size*2)); !errors.Is(err, context.Canceled) {
		t.Fatalf("verifyPrivateFileContent() error = %v; want context.Canceled", err)
	}
}

func TestLinuxCanonicalStagedReplacementBeforeCommitFailsClosed(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("canonical commit payload")
	stagedPath := filepath.Join(root, StagedDirectoryName)
	detachedPath := filepath.Join(root, "staged-detached-before-commit")
	service.beforeCommit = func() {
		if err := os.Rename(stagedPath, detachedPath); err != nil {
			t.Fatalf("detach canonical staged directory: %v", err)
		}
		if err := os.Mkdir(stagedPath, 0700); err != nil {
			t.Fatalf("create staged replacement: %v", err)
		}
	}

	_, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("Upload() error = %v; want ErrUnsafeStorage", err)
	}
	if store.commitCalls != 0 || store.reservedCount() != 0 || store.failedCount() != 1 || !service.unavailable.Load() {
		t.Fatalf("store state commits=%d reserved=%d failed=%d unavailable=%v; want 0/0/1/true", store.commitCalls, store.reservedCount(), store.failedCount(), service.unavailable.Load())
	}
}

func TestLinuxCleanupReplacementDoesNotReleaseReservation(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("d", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "cleanup.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	name := key + ".upload"
	path := filepath.Join(root, TempDirectoryName, name)
	movedPath := path + ".moved"
	replacement := []byte("unowned replacement")
	identity := writeBoundArtifact(t, path, []byte("partial"), reservation.ArtifactID)
	reservation.ArtifactIdentity = identity
	if err := store.BindArtifact(context.Background(), ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatal(err)
	}
	removeAttempted := false
	service.tempStorage.beforeRemove = func() {
		removeAttempted = true
		if err := os.Rename(path, movedPath); err != nil {
			t.Fatalf("move verified cleanup file: %v", err)
		}
		if err := os.WriteFile(path, replacement, 0600); err != nil {
			t.Fatalf("write cleanup replacement: %v", err)
		}
	}

	err := service.compensate(reservation, name, "", ErrPayloadIO)
	if !errors.Is(err, ErrUnsafeStorage) || store.failCalls != 0 || store.reservedCount() != 1 || !removeAttempted || !service.unavailable.Load() {
		t.Fatalf("compensate() error=%v failCalls=%d reserved=%d removeAttempted=%v unavailable=%v; want fail-closed outstanding reservation", err, store.failCalls, store.reservedCount(), removeAttempted, service.unavailable.Load())
	}
	got, readErr := os.ReadFile(path)
	if readErr != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("cleanup replacement = %q, %v; want preserved", got, readErr)
	}
	got, readErr = os.ReadFile(movedPath)
	if readErr != nil || string(got) != "partial" {
		t.Fatalf("moved owned artifact = %q, %v; want preserved", got, readErr)
	}
}

func TestLinuxArtifactIdentityHasStableGeneration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "artifact")
	file, err := openExclusivePrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	before, err := capturePrivateFileIdentity(file)
	if err != nil || before.values[2] == 0 {
		t.Fatalf("initial identity = %#v, %v", before, err)
	}
	if err := bindPrivateArtifact(file, strings.Repeat("a", keyBytes*2)); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	after, err := capturePrivateFileIdentity(file)
	if err != nil || after != before {
		t.Fatalf("identity after write = %#v, want %#v, err=%v", after, before, err)
	}
}

func TestLinuxMovedArtifactBeforeCleanupDoesNotReleaseReservation(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("e", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "moved.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	name := key + ".upload"
	path := filepath.Join(root, TempDirectoryName, name)
	movedPath := filepath.Join(root, TempDirectoryName, "unexpected-owned-artifact")
	writeBoundArtifact(t, path, []byte("partial"), reservation.ArtifactID)
	if err := os.Rename(path, movedPath); err != nil {
		t.Fatalf("move artifact before cleanup: %v", err)
	}

	err := service.compensate(reservation, name, "", ErrPayloadIO)
	if !errors.Is(err, ErrUnsafeStorage) || store.failCalls != 0 || store.reservedCount() != 1 || !service.unavailable.Load() {
		t.Fatalf("compensate() error=%v failCalls=%d reserved=%d unavailable=%v; want fail-closed outstanding reservation", err, store.failCalls, store.reservedCount(), service.unavailable.Load())
	}
	got, readErr := os.ReadFile(movedPath)
	if readErr != nil || string(got) != "partial" {
		t.Fatalf("moved owned artifact = %q, %v; want preserved for reconciliation", got, readErr)
	}
}

func TestLinuxStartupMovedArtifactDoesNotRollbackReservation(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("f", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "recovery.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	expectedPath := filepath.Join(root, TempDirectoryName, key+".upload")
	movedPath := filepath.Join(root, TempDirectoryName, "unexpected-recovery-artifact")
	writeBoundArtifact(t, expectedPath, []byte("partial"), reservation.ArtifactID)
	if err := os.Rename(expectedPath, movedPath); err != nil {
		t.Fatalf("move recovery artifact: %v", err)
	}

	err := service.ReconcileStartup(context.Background())
	if !errors.Is(err, ErrUnsafeStorage) || store.reservedCount() != 1 || store.failedCount() != 0 {
		t.Fatalf("ReconcileStartup() error=%v reserved=%d failed=%d; want fail-closed outstanding reservation", err, store.reservedCount(), store.failedCount())
	}
}

func TestLinuxStartupDisappearanceDuringRemovalDoesNotRollbackReservation(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("a", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "disappeared.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	name := key + ".upload"
	path := filepath.Join(root, TempDirectoryName, name)
	movedPath := filepath.Join(root, TempDirectoryName, "unexpected-during-recovery")
	identity := writeBoundArtifact(t, path, []byte("partial"), reservation.ArtifactID)
	if err := store.BindArtifact(context.Background(), ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatal(err)
	}
	service.beforeRecoveryRemoval = func() {
		if err := os.Rename(path, movedPath); err != nil {
			t.Fatalf("move artifact during recovery: %v", err)
		}
	}

	err := service.ReconcileStartup(context.Background())
	if !errors.Is(err, ErrUnsafeStorage) || store.reservedCount() != 1 || store.failedCount() != 0 {
		t.Fatalf("ReconcileStartup() error=%v reserved=%d failed=%d; want fail-closed outstanding reservation", err, store.reservedCount(), store.failedCount())
	}
}

func TestLinuxStartupReplaysQuarantinedArtifactRemoval(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("b", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "quarantined.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	name := key + ".upload"
	path := filepath.Join(root, TempDirectoryName, name)
	identity := writeBoundArtifact(t, path, []byte("partial"), reservation.ArtifactID)
	if err := store.BindArtifact(context.Background(), ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatal(err)
	}
	removingPath := filepath.Join(root, TempDirectoryName, privateRemovalName(name))
	if err := os.Rename(path, removingPath); err != nil {
		t.Fatal(err)
	}

	if err := service.ReconcileStartup(context.Background()); err != nil {
		t.Fatalf("ReconcileStartup() error = %v", err)
	}
	if _, err := os.Lstat(removingPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("quarantined artifact remains: %v", err)
	}
	if store.reservedCount() != 0 || store.failedCount() != 1 {
		t.Fatalf("states reserved=%d failed=%d; want 0/1", store.reservedCount(), store.failedCount())
	}
}

func TestLinuxUncertainCommitTamperDuringConfirmationIsNotSuccess(t *testing.T) {
	store := newFakeStore()
	store.commitErr = errors.New("connection lost after commit")
	store.commitThenErr = true
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("uncertain commit payload")
	key := strings.Repeat("0", keyBytes*2)
	stagedPath := filepath.Join(root, StagedDirectoryName, key)
	movedPath := stagedPath + ".moved"
	store.confirmHook = func() {
		if err := os.Rename(stagedPath, movedPath); err != nil {
			t.Fatalf("move staged file during confirmation: %v", err)
		}
		if err := os.WriteFile(stagedPath, []byte("replacement"), 0600); err != nil {
			t.Fatalf("write staged replacement during confirmation: %v", err)
		}
	}

	result, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if result.StorageKey != key || !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("Upload() result=%+v error=%v; want key and commit-unknown unsafe-storage error", result, err)
	}
	if store.committedCount() != 1 || !service.unavailable.Load() {
		t.Fatalf("committed=%d unavailable=%v; want committed recovery state and fail-stop", store.committedCount(), service.unavailable.Load())
	}
}

func detachedArtifactDirectories(detached, replaced string) []string {
	if replaced == "root" {
		return []string{
			filepath.Join(detached, TempDirectoryName),
			filepath.Join(detached, StagedDirectoryName),
		}
	}
	return []string{detached}
}
