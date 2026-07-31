//go:build windows

package intake

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsRetainedArtifactBlocksRenameAndHardLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "artifact")
	file, err := openExclusivePrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	artifactID := strings.Repeat("a", keyBytes*2)
	if err := bindPrivateArtifact(file, artifactID); err != nil {
		t.Fatalf("bindPrivateArtifact() error = %v", err)
	}
	if err := os.Rename(path, path+".moved-before-restrict"); err == nil {
		t.Fatal("production creation handle allowed pathname rename")
	}
	file, err = restrictPrivateFile(file)
	if err != nil {
		t.Fatalf("restrictPrivateFile() error = %v", err)
	}
	if err := verifyPrivateArtifact(file, artifactID); err != nil {
		t.Fatalf("verifyPrivateArtifact() error = %v", err)
	}
	if err := os.Rename(path, path+".moved"); err == nil {
		t.Fatal("retained payload handle allowed pathname rename")
	}
	link := path + ".link"
	if err := os.Link(path, link); err != nil {
		t.Skipf("test volume does not support hard links: %v", err)
	}
	if err := validatePrivateFileOwner(file); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("validatePrivateFileOwner() error = %v; want multi-link ErrUnsafeStorage", err)
	}
}

func TestWindowsExclusiveDefaultStreamAllowsArtifactStream(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exclusive-artifact")
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(pointer, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE|windows.WRITE_DAC, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	file := os.NewFile(uintptr(handle), path)
	defer func() { _ = file.Close() }()
	if err := securePrivateFile(file); err != nil {
		t.Fatalf("securePrivateFile() error = %v", err)
	}
	artifactID := strings.Repeat("c", keyBytes*2)
	if err := bindPrivateArtifact(file, artifactID); err != nil {
		t.Fatalf("bindPrivateArtifact() with exclusive default stream error = %v", err)
	}
	file, err = restrictPrivateFile(file)
	if err != nil {
		t.Fatalf("restrictPrivateFile() with exclusive default stream error = %v", err)
	}
	if err := verifyPrivateArtifact(file, artifactID); err != nil {
		t.Fatalf("verifyPrivateArtifact() with exclusive default stream error = %v", err)
	}
	if err := os.Link(path, path+".link"); err != nil {
		t.Skipf("test volume does not support hard links: %v", err)
	}
	if err := validatePrivateFileOwner(file); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("validatePrivateFileOwner() error = %v; want multi-link ErrUnsafeStorage", err)
	}
}

func TestWindowsVerificationRejectsMultipleLinks(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "artifact")
	if err := os.WriteFile(path, []byte("payload"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "artifact-link")
	if err := os.Link(path, link); err != nil {
		t.Skipf("test volume does not support hard links: %v", err)
	}
	file, err := openPrivateForVerification(path)
	if file != nil {
		_ = file.Close()
	}
	if !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("openPrivateForVerification() error = %v; want ErrUnsafeStorage", err)
	}
}

func TestWindowsArtifactBindingRejectsMismatchedPath(t *testing.T) {
	directory := t.TempDir()
	firstPath := filepath.Join(directory, "first")
	secondPath := filepath.Join(directory, "second")
	first, err := openExclusivePrivate(firstPath)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if err := os.WriteFile(secondPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	var duplicate windows.Handle
	if err := windows.DuplicateHandle(windows.CurrentProcess(), windows.Handle(first.Fd()), windows.CurrentProcess(), &duplicate, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		t.Fatal(err)
	}
	mismatched := os.NewFile(uintptr(duplicate), secondPath)
	defer mismatched.Close()
	if err := bindPrivateArtifact(mismatched, strings.Repeat("b", keyBytes*2)); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("bindPrivateArtifact() error = %v; want ErrUnsafeStorage", err)
	}
	if _, err := os.Lstat(secondPath + ":gfp-artifact"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mismatched path gained an artifact stream: %v", err)
	}
}

func TestWindowsStartupRecoversPartialPreBindArtifactStream(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("d", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "partial-stream.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, TempDirectoryName, key+".upload")
	file, err := openExclusivePrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := openArtifactStream(file, windows.GENERIC_WRITE, windows.CREATE_NEW)
	if err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if _, err := stream.Write([]byte("partial")); err != nil {
		_ = stream.Close()
		_ = file.Close()
		t.Fatal(err)
	}
	if err := stream.Close(); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	if err := service.ReconcileStartup(context.Background()); !errors.Is(err, errCleanupDurabilityPending) {
		t.Fatalf("first ReconcileStartup() error = %v; want cleanup durability pending", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial pre-bind artifact remains: %v", err)
	}
	if store.reservedCount() != 0 || store.failedCount() != 1 {
		t.Fatalf("states reserved=%d failed=%d; want 0/1", store.reservedCount(), store.failedCount())
	}
	store.mu.Lock()
	pending := store.states[key].artifactExpected && store.states[key].cleanupPending
	store.mu.Unlock()
	if !pending {
		t.Fatal("unbarriered deletion did not retain cleanup-pending state")
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := New(root, store, goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
	if err != nil {
		t.Fatalf("New(restart) error = %v", err)
	}
	t.Cleanup(func() { _ = restarted.Close() })
	if err := restarted.ReconcileStartup(context.Background()); err != nil {
		t.Fatalf("second ReconcileStartup() error = %v", err)
	}
	store.mu.Lock()
	pending = store.states[key].artifactExpected || store.states[key].cleanupPending
	store.mu.Unlock()
	if pending {
		t.Fatal("restart absence proof did not clear cleanup-pending state")
	}
}

func TestWindowsStorageAncestorRejectsUntrustedDeleteChild(t *testing.T) {
	path := t.TempDir()
	everyone, err := windows.CreateWellKnownSid(windows.WinWorldSid)
	if err != nil {
		t.Fatal(err)
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.ACCESS_MASK(0x40), // FILE_DELETE_CHILD
		AccessMode:        windows.SET_ACCESS,
		Inheritance:       windows.NO_INHERITANCE,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(everyone),
		},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	if err := validateWindowsAncestorSecurity(path); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("validateWindowsAncestorSecurity() error = %v; want ErrUnsafeStorage", err)
	}
}
