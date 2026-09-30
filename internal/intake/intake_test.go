//go:build linux || windows

package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestUploadStreamsAfterReservation(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := bytes.Repeat([]byte("streaming payload line\n"), 200000)
	reader := &boundedReader{
		reader:  bytes.NewReader(payload),
		maximum: streamBuffer,
		store:   store,
	}

	result, err := service.Upload(context.Background(), textRequest("owner-1", "large.txt", payload, reader))
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if reader.readBeforeReserve {
		t.Fatal("payload was read before Store.Reserve")
	}
	if reader.maximumSeen > streamBuffer {
		t.Fatalf("largest payload Read buffer = %d; want <= %d", reader.maximumSeen, streamBuffer)
	}
	if reader.calls < 3 {
		t.Fatalf("payload Read calls = %d; want streaming reads", reader.calls)
	}
	staged, err := os.ReadFile(filepath.Join(root, StagedDirectoryName, result.StorageKey))
	if err != nil {
		t.Fatalf("read staged payload: %v", err)
	}
	if !bytes.Equal(staged, payload) {
		t.Fatal("staged payload differs from source")
	}
}

func TestUploadMetadataIsCanonicalAndDefensivelyCopied(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("metadata payload")
	request := textRequest("owner-1", "metadata.txt", payload, bytes.NewReader(payload))
	request.Metadata = Metadata{FolderID: 12, Title: "Quarterly report", Description: "Source archive", TagIDs: []int64{3, 8, 21}}

	result, err := service.Upload(context.Background(), request)
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	want := request.Metadata
	reserved := store.reservation(result.StorageKey)
	if !sameMetadata(reserved.Metadata, want) || !sameMetadata(result.Metadata, want) {
		t.Fatalf("metadata reservation=%+v result=%+v want=%+v", reserved.Metadata, result.Metadata, want)
	}
	request.Metadata.TagIDs[0] = 99
	result.Metadata.TagIDs[0] = 100
	reserved = store.reservation(result.StorageKey)
	store.mu.Lock()
	committed := store.states[result.StorageKey].result
	store.mu.Unlock()
	if reserved.Metadata.TagIDs[0] != 3 || committed.Metadata.TagIDs[0] != 3 {
		t.Fatalf("metadata aliases caller slices: reservation=%v committed=%v", reserved.Metadata.TagIDs, committed.Metadata.TagIDs)
	}

	for _, tags := range [][]int64{{2, 1}, {1, 1}, {0}} {
		invalidStore := newFakeStore()
		invalidService, _, _ := newTestService(t, invalidStore, goodCapacity(), Options{})
		invalid := textRequest("owner-1", "invalid.txt", payload, panicReader{})
		invalid.Metadata.TagIDs = tags
		if _, err := invalidService.Upload(context.Background(), invalid); !errors.Is(err, ErrInvalidRequest) {
			t.Fatalf("Upload(tags=%v) error = %v; want ErrInvalidRequest", tags, err)
		}
		if invalidStore.reserveCalls != 0 {
			t.Fatalf("Upload(tags=%v) reserve calls = %d; want zero", tags, invalidStore.reserveCalls)
		}
	}
}

func TestUploadImageValidationRunsAfterReservationAndCompensates(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("not an image")
	size := int64(len(payload))
	validated := false
	request := Request{
		Principal: principal("owner-1"), OriginalFilename: "image.png", DeclaredMIME: "image/png",
		ExpectedSize: &size, Payload: bytes.NewReader(payload), Metadata: Metadata{Image: &ImageMetadata{DetectedMIME: "image/png"}},
		Validate: func(_ context.Context, complete []byte) error {
			validated = true
			if store.reserveCalls != 1 || !bytes.Equal(complete, payload) {
				t.Fatalf("validation reserve calls/payload = %d/%q", store.reserveCalls, complete)
			}
			return ErrTypeMismatch
		},
	}
	if _, err := service.Upload(context.Background(), request); !errors.Is(err, ErrTypeMismatch) {
		t.Fatalf("Upload() error = %v; want ErrTypeMismatch", err)
	}
	if !validated || store.commitCalls != 0 {
		t.Fatalf("validated/commit calls = %v/%d", validated, store.commitCalls)
	}
	assertFailedAndClean(t, store, root)

	missingStore := newFakeStore()
	missingService, _, _ := newTestService(t, missingStore, goodCapacity(), Options{})
	request.Payload = panicReader{}
	request.Validate = nil
	if _, err := missingService.Upload(context.Background(), request); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("Upload(without validator) error = %v; want ErrInvalidRequest", err)
	}
	if missingStore.reserveCalls != 0 {
		t.Fatalf("reserve calls after missing validator = %d; want 0", missingStore.reserveCalls)
	}
}

func TestExpectedSizeMismatchCompensates(t *testing.T) {
	tests := []struct {
		name     string
		expected int64
	}{
		{name: "under expected", expected: 6},
		{name: "over expected", expected: 4},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service, root, _ := newTestService(t, store, goodCapacity(), Options{})
			request := Request{
				Principal:        principal("owner-1"),
				OriginalFilename: "note.txt",
				DeclaredMIME:     "text/plain",
				ExpectedSize:     sizePointer(test.expected),
				Payload:          strings.NewReader("hello"),
			}

			_, err := service.Upload(context.Background(), request)
			if !errors.Is(err, ErrSizeMismatch) {
				t.Fatalf("Upload() error = %v; want ErrSizeMismatch", err)
			}
			assertFailedAndClean(t, store, root)
		})
	}
}

func TestMaximumSizePolicy(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{MaxFileSize: 4})

	tooLargeExpected := int64(5)
	_, err := service.Upload(context.Background(), Request{
		Principal:        principal("owner-1"),
		OriginalFilename: "note.txt",
		DeclaredMIME:     "text/plain",
		ExpectedSize:     &tooLargeExpected,
		Payload:          panicReader{},
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("Upload(expected over limit) error = %v; want ErrFileTooLarge", err)
	}
	if store.reserveCalls != 0 {
		t.Fatalf("Reserve calls = %d; oversized declaration was reserved", store.reserveCalls)
	}

	expected := int64(4)
	_, err = service.Upload(context.Background(), Request{
		Principal:        principal("owner-1"),
		OriginalFilename: "note.txt",
		DeclaredMIME:     "text/plain",
		ExpectedSize:     &expected,
		Payload:          strings.NewReader("hello"),
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("Upload(actual over limit) error = %v; want ErrFileTooLarge", err)
	}
	assertFailedAndClean(t, store, root)

	if _, err := New(t.TempDir(), newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{MaxFileSize: HardMaxFileSize + 1}); !errors.Is(err, ErrInvalidOptions) {
		t.Fatalf("New(over hard max) error = %v; want ErrInvalidOptions", err)
	}
	defaultService, _, _ := newTestService(t, newFakeStore(), goodCapacity(), Options{})
	if defaultService.maxFileSize != HardMaxFileSize {
		t.Fatalf("default max = %d; want %d", defaultService.maxFileSize, HardMaxFileSize)
	}
	if RequestMetadataAllowance != 1<<20 {
		t.Fatalf("RequestMetadataAllowance = %d; want 1 MiB", RequestMetadataAllowance)
	}
}

func TestArbitraryFileBytesAreAccepted(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		mime     string
		payload  string
	}{
		{name: "HTML extension and MIME", filename: "page.html", mime: "text/html", payload: "<!doctype html><title>x</title>"},
		{name: "SVG extension and MIME", filename: "image.svg", mime: "image/svg+xml", payload: `<svg xmlns="http://www.w3.org/2000/svg"/>`},
		{name: "JavaScript extension and MIME", filename: "script.js", mime: "text/javascript", payload: `alert("x")`},
		{name: "disguised HTML", filename: "note.txt", mime: "text/plain", payload: "safe prefix <script>alert(1)</script>"},
		{name: "disguised JavaScript", filename: "note.txt", mime: "text/plain", payload: `console.log("x")`},
		{name: "disguised module JavaScript", filename: "note.txt", mime: "text/plain", payload: `module.exports = require("child_process")`},
		{name: "binary", filename: "payload.bin", mime: "application/octet-stream", payload: "\x00\xff\x01\x02"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service, _, _ := newTestService(t, store, goodCapacity(), Options{})
			expected := int64(len(test.payload))
			result, err := service.Upload(context.Background(), Request{
				Principal:        principal("owner-1"),
				OriginalFilename: test.filename,
				DeclaredMIME:     test.mime,
				ExpectedSize:     &expected,
				Payload:          strings.NewReader(test.payload),
			})
			if err != nil {
				t.Fatalf("Upload() error = %v", err)
			}
			if result.MIME != test.mime || result.Size != expected {
				t.Fatalf("Upload() result = %+v", result)
			}
		})
	}
}

func TestPayloadWriteAndSyncFailuresCompensateAndReleaseQuota(t *testing.T) {
	writeFailure := errors.New("injected payload write failure")
	for _, test := range []struct {
		name   string
		fault  error
		inject func(*Service, error)
		reset  func(*Service)
	}{
		{
			name: "write failure", fault: writeFailure,
			inject: func(service *Service, fault error) {
				service.payloadWriter = func(writer io.Writer) io.Writer {
					return &failAfterWriter{writer: writer, remaining: 4, err: fault}
				}
			},
			reset: func(service *Service) {
				service.payloadWriter = func(writer io.Writer) io.Writer { return writer }
			},
		},
		{
			name: "disk full during write", fault: syscall.ENOSPC,
			inject: func(service *Service, fault error) {
				service.payloadWriter = func(writer io.Writer) io.Writer {
					return &failAfterWriter{writer: writer, remaining: 4, err: fault}
				}
			},
			reset: func(service *Service) {
				service.payloadWriter = func(writer io.Writer) io.Writer { return writer }
			},
		},
		{
			name: "disk full during artifact binding sync", fault: syscall.ENOSPC,
			inject: func(service *Service, fault error) {
				service.syncArtifact = func(*os.File) error { return fault }
			},
			reset: func(service *Service) {
				service.syncArtifact = syncVerifiedPrivateFile
			},
		},
		{
			name: "disk full during payload sync", fault: syscall.ENOSPC,
			inject: func(service *Service, fault error) {
				service.syncPayload = func(*os.File) error { return fault }
			},
			reset: func(service *Service) {
				service.syncPayload = func(file *os.File) error { return file.Sync() }
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service, root, _ := newTestService(t, store, goodCapacity(), Options{})
			test.inject(service, test.fault)
			payload := []byte("passive payload long enough to fail")

			_, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
			if !errors.Is(err, ErrPayloadIO) || !errors.Is(err, test.fault) {
				t.Fatalf("Upload() error = %v; want ErrPayloadIO wrapping %v", err, test.fault)
			}
			if service.pending != 0 || service.pendingFiles != 0 {
				t.Fatalf("pending quota = %d bytes/%d files; want released", service.pending, service.pendingFiles)
			}
			if reason := store.failedReason(); reason != "payload_io" {
				t.Fatalf("failure audit reason = %q; want payload_io", reason)
			}
			assertFailedAndClean(t, store, root)

			test.reset(service)
			if runtime.GOOS == "windows" {
				if _, err := service.Upload(context.Background(), textRequest("owner-1", "blocked.txt", payload, bytes.NewReader(payload))); !errors.Is(err, ErrUnsafeStorage) {
					t.Fatalf("Upload() before cleanup-confirming restart error = %v; want ErrUnsafeStorage", err)
				}
				if err := service.Close(); err != nil {
					t.Fatal(err)
				}
				var err error
				service, err = New(root, store, goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
				if err != nil {
					t.Fatalf("New(cleanup-confirming restart) error = %v", err)
				}
				t.Cleanup(func() { _ = service.Close() })
				if err := service.ReconcileStartup(context.Background()); err != nil {
					t.Fatalf("ReconcileStartup(cleanup-confirming restart) error = %v", err)
				}
			}
			if _, err := service.Upload(context.Background(), textRequest("owner-1", "retry.txt", payload, bytes.NewReader(payload))); err != nil {
				t.Fatalf("Upload() after compensation error = %v", err)
			}
		})
	}
}

func TestArtifactFileIsSyncedBeforeDatabaseBinding(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	artifactSyncs := 0
	service.syncArtifact = func(file *os.File) error {
		artifactSyncs++
		return file.Sync()
	}
	store.bindHook = func() {
		if artifactSyncs != 1 {
			t.Fatalf("artifact syncs before BindArtifact = %d; want 1", artifactSyncs)
		}
	}
	payload := []byte("artifact binding durability")

	if _, err := service.Upload(context.Background(), textRequest("owner-1", "binding.txt", payload, bytes.NewReader(payload))); err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if artifactSyncs != 1 {
		t.Fatalf("total artifact syncs = %d; want 1", artifactSyncs)
	}
}

func TestDeclaredMIMENormalizationAndDefault(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		mime     string
		wantMIME string
		payload  []byte
	}{
		{
			name:     "ZIP",
			filename: "archive.zip", mime: "application/zip",
			wantMIME: "application/zip",
			payload:  []byte("PK\x03\x04not-a-complete-archive"),
		},
		{
			name:     "missing multipart content type defaults",
			filename: "payload.bin", mime: "application/octet-stream",
			wantMIME: "application/octet-stream",
			payload:  []byte{0, 1, 2, 3},
		},
		{
			name:     "parameters normalized",
			filename: "note.txt", mime: "Text/Plain; charset=utf-8",
			wantMIME: "text/plain",
			payload:  []byte("valid\x00\xffsuffix"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service, _, _ := newTestService(t, store, goodCapacity(), Options{})
			expected := int64(len(test.payload))
			result, err := service.Upload(context.Background(), Request{
				Principal: principal("owner-1"), OriginalFilename: test.filename,
				DeclaredMIME: test.mime, ExpectedSize: &expected,
				Payload: bytes.NewReader(test.payload),
			})
			if err != nil {
				t.Fatalf("Upload() error = %v", err)
			}
			if result.MIME != test.wantMIME {
				t.Fatalf("MIME = %q; want %q", result.MIME, test.wantMIME)
			}
		})
	}
	payload := []byte{0, 1, 2}
	request := textRequest("owner-1", "default.bin", payload, bytes.NewReader(payload))
	request.DeclaredMIME = ""
	service, _, _ := newTestService(t, newFakeStore(), goodCapacity(), Options{})
	result, err := service.Upload(context.Background(), request)
	if err != nil || result.MIME != "application/octet-stream" {
		t.Fatalf("default MIME result = %+v, %v", result, err)
	}
}

func TestDeclaredMIMEIsBoundedBeforeReservation(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("passive text")
	request := textRequest("owner-1", "note.txt", payload, panicReader{})
	request.DeclaredMIME = "text/plain; x=" + strings.Repeat("a", maxDeclaredMIMELength)

	if _, err := service.Upload(context.Background(), request); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("Upload() error = %v; want ErrInvalidRequest", err)
	}
	if store.reserveCalls != 0 {
		t.Fatalf("Reserve calls = %d; oversized MIME reached reservation", store.reserveCalls)
	}
}

func TestOriginalFilenameCannotAffectStoragePath(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("safe text")
	original := `../../temp/..\staged/attacker.txt`
	result, err := service.Upload(context.Background(), textRequest("owner-1", original, payload, bytes.NewReader(payload)))
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.OriginalFilename != original {
		t.Fatalf("OriginalFilename = %q; want metadata unchanged", result.OriginalFilename)
	}
	if len(result.StorageKey) != keyBytes*2 || strings.ContainsAny(result.StorageKey, `/\.`) {
		t.Fatalf("StorageKey = %q; want generated hex key", result.StorageKey)
	}

	entries, err := os.ReadDir(filepath.Join(root, StagedDirectoryName))
	if err != nil {
		t.Fatalf("ReadDir(staged): %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != result.StorageKey {
		t.Fatalf("staged entries = %v; want only generated key", entryNames(entries))
	}
	reservation := store.reservation(result.StorageKey)
	if reservation.OriginalFilename != original {
		t.Fatalf("reserved filename = %q; want %q", reservation.OriginalFilename, original)
	}
}

func TestSymlinkRootsAndParentsAreRejected(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatalf("Mkdir(target): %v", err)
	}
	rootLink := filepath.Join(base, "root-link")
	if err := os.Symlink(target, rootLink); err != nil {
		t.Skipf("OS disallows symlink creation: %v", err)
	}

	newAt := func(path string) error {
		_, err := New(path, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
		return err
	}
	if err := newAt(rootLink); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("New(symlink root) error = %v; want ErrUnsafeStorage", err)
	}

	realParent := filepath.Join(base, "real-parent")
	rootThroughParent := filepath.Join(realParent, "root")
	if err := os.MkdirAll(rootThroughParent, 0700); err != nil {
		t.Fatalf("MkdirAll(parent root): %v", err)
	}
	parentLink := filepath.Join(base, "parent-link")
	if err := os.Symlink(realParent, parentLink); err != nil {
		t.Fatalf("second symlink after successful first symlink: %v", err)
	}
	if err := newAt(filepath.Join(parentLink, "root")); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("New(symlink parent) error = %v; want ErrUnsafeStorage", err)
	}
}

func TestPerOwnerConcurrencyLimitRejectsFifthUpload(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	entered := make(chan struct{}, DefaultMaxConcurrentPerOwner)
	release := make(chan struct{})
	results := make(chan error, DefaultMaxConcurrentPerOwner)
	payload := []byte("hello")

	for i := 0; i < DefaultMaxConcurrentPerOwner; i++ {
		reader := &gatedReader{
			reader:  bytes.NewReader(payload),
			entered: entered,
			release: release,
		}
		go func() {
			_, err := service.Upload(context.Background(), textRequest("same-owner", "note.txt", payload, reader))
			results <- err
		}()
	}
	for i := 0; i < DefaultMaxConcurrentPerOwner; i++ {
		waitForSignal(t, entered, "upload did not enter payload reader")
	}

	_, err := service.Upload(context.Background(), textRequest("same-owner", "fifth.txt", payload, panicReader{}))
	if !errors.Is(err, ErrTooManyConcurrent) {
		t.Fatalf("fifth Upload() error = %v; want ErrTooManyConcurrent", err)
	}

	close(release)
	for i := 0; i < DefaultMaxConcurrentPerOwner; i++ {
		select {
		case err := <-results:
			if err != nil {
				t.Fatalf("blocked Upload() error = %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("blocked upload did not complete")
		}
	}

	result, err := service.Upload(context.Background(), textRequest("same-owner", "after.txt", payload, bytes.NewReader(payload)))
	if err != nil || result.StorageKey == "" {
		t.Fatalf("Upload(after release) result = %+v, error = %v", result, err)
	}
}

func TestGlobalConcurrencyLimitRejectsDifferentOwner(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{MaxConcurrentPerOwner: 1, MaxConcurrentUploads: 2})
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	results := make(chan error, 2)
	payload := []byte("hello")

	for _, owner := range []string{"owner-1", "owner-2"} {
		owner := owner
		go func() {
			reader := &gatedReader{reader: bytes.NewReader(payload), entered: entered, release: release}
			_, err := service.Upload(context.Background(), textRequest(owner, "note.txt", payload, reader))
			results <- err
		}()
	}
	waitForSignal(t, entered, "first upload did not enter payload reader")
	waitForSignal(t, entered, "second upload did not enter payload reader")

	_, err := service.Upload(context.Background(), textRequest("owner-3", "third.txt", payload, panicReader{}))
	if !errors.Is(err, ErrTooManyConcurrent) {
		t.Fatalf("third Upload() error = %v; want ErrTooManyConcurrent", err)
	}
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatalf("blocked Upload() error = %v", err)
		}
	}
	if _, err := service.Upload(context.Background(), textRequest("owner-3", "after.txt", payload, bytes.NewReader(payload))); err != nil {
		t.Fatalf("Upload(after release) error = %v", err)
	}
}

func TestCapacityWatermarksRejectBeforeReservation(t *testing.T) {
	gib := uint64(1 << 30)
	tests := []struct {
		name     string
		capacity CapacityChecker
	}{
		{
			name: "remaining ten percent",
			capacity: fixedCapacity(Capacity{
				TotalBytes: 100 * gib, AvailableBytes: 10 * gib,
			}),
		},
		{
			name: "remaining two GiB",
			capacity: fixedCapacity(Capacity{
				TotalBytes: 10 * gib, AvailableBytes: 2 * gib,
			}),
		},
		{
			name: "temp ten percent",
			capacity: fixedCapacity(Capacity{
				TotalBytes: 100 * gib, AvailableBytes: 80 * gib, TempBytes: 10 * gib,
			}),
		},
		{
			name: "inode five percent",
			capacity: fixedCapacity(Capacity{
				TotalBytes: 100 * gib, AvailableBytes: 80 * gib,
				TotalInodes: 100, AvailableInodes: 5, InodesAvailable: true,
			}),
		},
		{
			name: "checker error",
			capacity: CapacityCheckerFunc(func(context.Context, string, string) (Capacity, error) {
				return Capacity{}, errors.New("statfs failed")
			}),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service, _, _ := newTestService(t, store, test.capacity, Options{})
			expected := int64(1)
			_, err := service.Upload(context.Background(), Request{
				Principal:        principal("owner-1"),
				OriginalFilename: "a.txt",
				DeclaredMIME:     "text/plain",
				ExpectedSize:     &expected,
				Payload:          panicReader{},
			})
			if !errors.Is(err, ErrCapacity) {
				t.Fatalf("Upload() error = %v; want ErrCapacity", err)
			}
			if store.reserveCalls != 0 {
				t.Fatalf("Reserve calls = %d; want zero", store.reserveCalls)
			}
		})
	}
}

func TestGeneratedKeysAreUnique(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	keys := make(map[string]bool)
	for i := 0; i < 8; i++ {
		payload := []byte("x")
		result, err := service.Upload(context.Background(), textRequest("owner-1", fmt.Sprintf("%d.txt", i), payload, bytes.NewReader(payload)))
		if err != nil {
			t.Fatalf("Upload(%d) error = %v", i, err)
		}
		if keys[result.StorageKey] {
			t.Fatalf("duplicate storage key %q", result.StorageKey)
		}
		keys[result.StorageKey] = true
	}
}

func TestUncertainCommitLeavesPrivateBlobAndReservation(t *testing.T) {
	commitFailure := errors.New("database unavailable")
	store := newFakeStore()
	store.commitErr = commitFailure
	store.recoverErr = commitFailure
	service, root, audit := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("commit failure content")

	result, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, commitFailure) {
		t.Fatalf("Upload() error = %v; want ErrCommitUnknown wrapping commit failure", err)
	}
	var unknown *CommitUnknownError
	if !errors.As(err, &unknown) || !reflect.DeepEqual(unknown.Result, result) || unknown.Result.StorageKey == "" {
		t.Fatalf("CommitUnknownError = %#v, result = %+v; want exact reconciler result", unknown, result)
	}
	if store.failCalls != 0 {
		t.Fatalf("Fail calls = %d; uncertain commit must not fail reservation", store.failCalls)
	}
	if store.reservedCount() != 1 {
		t.Fatalf("reserved states = %d; want one recoverable reservation", store.reservedCount())
	}
	if len(audit.actions()) != 0 {
		t.Fatalf("external audit actions = %v; reservation audit belongs to Store transaction", audit.actions())
	}
	entries, readErr := os.ReadDir(filepath.Join(root, StagedDirectoryName))
	if readErr != nil || len(entries) != 1 {
		t.Fatalf("staged entries = %v, error = %v; want preserved blob", entryNames(entries), readErr)
	}
	info, statErr := entries[0].Info()
	if statErr != nil {
		t.Fatalf("inspect preserved staged entry: %v", statErr)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("preserved staged entry mode = %v; want private regular file", info.Mode())
	}
}

func TestUncertainResponseAfterCommitIsConfirmed(t *testing.T) {
	store := newFakeStore()
	store.commitErr = errors.New("connection lost after commit")
	store.commitThenErr = true
	service, root, externalAudit := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("committed before response loss")

	result, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if err != nil {
		t.Fatalf("Upload() error = %v; want reconciled success", err)
	}
	if store.failCalls != 0 || store.committedCount() != 1 || !store.hasCommitAudit(result.StorageKey) {
		t.Fatalf("Fail calls = %d, committed = %d, atomic audit = %v", store.failCalls, store.committedCount(), store.hasCommitAudit(result.StorageKey))
	}
	if result.ResourceID <= 0 {
		t.Fatalf("ResourceID = %d; want known ID preserved after uncertain response", result.ResourceID)
	}
	if externalAudit.hasAction(AuditCommitted) || externalAudit.hasAction(AuditFailed) {
		t.Fatalf("external audit actions = %v; unknown commit triggered a separate terminal event", externalAudit.actions())
	}
	staged, readErr := os.ReadFile(filepath.Join(root, StagedDirectoryName, result.StorageKey))
	if readErr != nil || !bytes.Equal(staged, payload) {
		t.Fatalf("preserved staged payload bytes = %d, error = %v", len(staged), readErr)
	}
}

func TestAtomicCommitAuditFailureRollsBackAndCompensates(t *testing.T) {
	auditFailure := errors.New("audit insert rejected")
	store := newFakeStore()
	store.commitAuditErr = auditFailure
	service, root, externalAudit := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("transactional audit content")

	_, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if !errors.Is(err, ErrStore) || !errors.Is(err, ErrCommitAborted) {
		t.Fatalf("Upload() error = %v; want known rolled-back commit", err)
	}
	if store.committedCount() != 0 || store.atomicAuditCount() != 0 {
		t.Fatalf("committed = %d, atomic audits = %d; audit failure did not roll back", store.committedCount(), store.atomicAuditCount())
	}
	assertFailedAndClean(t, store, root)
	if externalAudit.hasAction(AuditCommitted) {
		t.Fatal("committed event was sent through non-transactional Audit")
	}
}

func TestFailFailureIsSurfacedAndReservationRemainsRecoverable(t *testing.T) {
	failFailure := errors.New("release transaction unavailable")
	store := newFakeStore()
	store.failErr = failFailure
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})

	payload := []byte("short")
	expected := int64(len(payload) + 1)
	_, err := service.Upload(context.Background(), Request{
		Principal: principal("owner-1"), OriginalFilename: "note.txt",
		DeclaredMIME: "text/plain", ExpectedSize: &expected,
		Payload: bytes.NewReader(payload),
	})
	if !errors.Is(err, ErrSizeMismatch) || !errors.Is(err, failFailure) {
		t.Fatalf("Upload() error = %v; want size mismatch and surfaced Fail error", err)
	}
	if store.failCalls != 1 || store.reservedCount() != 1 {
		t.Fatalf("Fail calls = %d, reservations = %d; want failed release left recoverable reservation", store.failCalls, store.reservedCount())
	}
	assertDirectoryEmpty(t, filepath.Join(root, TempDirectoryName))
	assertDirectoryEmpty(t, filepath.Join(root, StagedDirectoryName))
}

func TestCrashAfterRenameLeavesReconcilerInputs(t *testing.T) {
	store := newFakeStore()
	store.panicMethod = "CommitWithAudit"
	store.panicValue = "simulated process death"
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("crash recovery content")

	func() {
		defer func() {
			if recovered := recover(); recovered != store.panicValue {
				t.Fatalf("recovered panic = %v; want simulated process death", recovered)
			}
		}()
		_, _ = service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	}()

	if store.failCalls != 0 || store.reservedCount() != 1 {
		t.Fatalf("Fail calls = %d, reservations = %d; crash state was altered", store.failCalls, store.reservedCount())
	}
	reservations := store.reservations()
	if len(reservations) != 1 {
		t.Fatalf("reservations = %d; want one", len(reservations))
	}
	reservation := reservations[0]
	path := filepath.Join(root, StagedDirectoryName, reservation.StorageKey)
	staged, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read crash-staged blob: %v", err)
	}
	digest := sha256.Sum256(staged)
	wantDigest := sha256.Sum256(payload)
	if !bytes.Equal(staged, payload) || reservation.ExpectedSize != int64(len(staged)) || digest != wantDigest {
		t.Fatalf("reconciler inputs = reservation %+v, staged bytes %d", reservation, len(staged))
	}

	nextDone := make(chan error, 1)
	go func() {
		_, err := service.Upload(context.Background(), textRequest("owner-1", "next.txt", payload, bytes.NewReader(payload)))
		nextDone <- err
	}()
	select {
	case err := <-nextDone:
		if !errors.Is(err, ErrUnsafeStorage) {
			t.Fatalf("Upload() after recovered store panic error = %v, want ErrUnsafeStorage", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Upload() after recovered store panic remained blocked on transition lock")
	}
}

func TestStorePanicsReleaseTransitionAndStopIntake(t *testing.T) {
	for _, panicValue := range []interface{}{"store panic", nil} {
		panicName := "non-nil"
		if panicValue == nil {
			panicName = "nil"
		}
		for _, test := range []struct {
			name      string
			method    string
			operation func(*testing.T, *Service, *fakeStore)
		}{
			{
				name: "reserve", method: "Reserve",
				operation: func(t *testing.T, service *Service, _ *fakeStore) {
					payload := []byte("reserve panic")
					_, _ = service.Upload(context.Background(), textRequest("owner-1", "reserve.txt", payload, bytes.NewReader(payload)))
				},
			},
			{
				name: "expect artifact", method: "ExpectArtifact",
				operation: func(t *testing.T, service *Service, _ *fakeStore) {
					payload := []byte("expect panic")
					_, _ = service.Upload(context.Background(), textRequest("owner-1", "expect.txt", payload, bytes.NewReader(payload)))
				},
			},
			{
				name: "commit", method: "CommitWithAudit",
				operation: func(t *testing.T, service *Service, _ *fakeStore) {
					payload := []byte("commit panic")
					_, _ = service.Upload(context.Background(), textRequest("owner-1", "commit.txt", payload, bytes.NewReader(payload)))
				},
			},
			{
				name: "confirm commit", method: "ConfirmCommit",
				operation: func(t *testing.T, service *Service, store *fakeStore) {
					store.commitErr = errors.New("commit outcome unknown")
					store.commitThenErr = true
					payload := []byte("confirm panic")
					_, _ = service.Upload(context.Background(), textRequest("owner-1", "confirm.txt", payload, bytes.NewReader(payload)))
				},
			},
			{
				name: "compensating fail", method: "Fail",
				operation: func(t *testing.T, service *Service, _ *fakeStore) {
					payload := []byte("short")
					expected := int64(len(payload) + 1)
					_, _ = service.Upload(context.Background(), Request{
						Principal: principal("owner-1"), OriginalFilename: "short.txt", DeclaredMIME: "text/plain",
						ExpectedSize: &expected, Payload: bytes.NewReader(payload),
					})
				},
			},
			{
				name: "fail without cleanup", method: "Fail",
				operation: func(t *testing.T, service *Service, _ *fakeStore) {
					reservation := Reservation{StorageKey: strings.Repeat("a", keyBytes*2), OwnerID: "owner-1", Principal: principal("owner-1")}
					_ = service.failWithoutCleanup(reservation, ErrPayloadIO)
				},
			},
		} {
			t.Run(test.name+"/"+panicName, func(t *testing.T) {
				store := newFakeStore()
				service, _, _ := newTestService(t, store, goodCapacity(), Options{})
				store.panicMethod = test.method
				store.panicValue = panicValue
				assertPanickingStoreStopsService(t, service, panicValue, func() { test.operation(t, service, store) })
			})
		}
	}
}

func TestArtifactExpectationFailureNeverCreatesOrReadsPayload(t *testing.T) {
	for _, test := range []struct {
		name          string
		expectErr     error
		expectThenErr bool
		wantFailed    int
		wantReserved  int
	}{
		{name: "known no-side-effect failure", expectErr: errors.New("expect rejected"), wantFailed: 1},
		{name: "unknown outcome without transition", expectErr: ErrExpectArtifactUnknown, wantReserved: 1},
		{name: "unknown outcome after transition", expectErr: ErrExpectArtifactUnknown, expectThenErr: true, wantReserved: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			store.expectErr = test.expectErr
			store.expectThenErr = test.expectThenErr
			service, root, _ := newTestService(t, store, goodCapacity(), Options{})
			payload := []byte("must not be read")
			_, err := service.Upload(context.Background(), textRequest("owner-1", "expect.txt", payload, panicReader{}))
			if !errors.Is(err, ErrStore) || !errors.Is(err, test.expectErr) {
				t.Fatalf("Upload() error = %v; want store error wrapping %v", err, test.expectErr)
			}
			if store.failedCount() != test.wantFailed || store.reservedCount() != test.wantReserved {
				t.Fatalf("states failed=%d reserved=%d; want %d/%d", store.failedCount(), store.reservedCount(), test.wantFailed, test.wantReserved)
			}
			assertDirectoryEmpty(t, filepath.Join(root, TempDirectoryName))
			assertDirectoryEmpty(t, filepath.Join(root, StagedDirectoryName))
		})
	}
}

func TestArtifactBindingFailuresRemainRestartRecoverable(t *testing.T) {
	for _, test := range []struct {
		name        string
		bindErr     error
		bindThenErr bool
	}{
		{name: "known outcome", bindErr: errors.New("binding rejected")},
		{name: "unknown outcome before transition", bindErr: ErrBindArtifactUnknown},
		{name: "unknown outcome after transition", bindErr: ErrBindArtifactUnknown, bindThenErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			store.bindErr = test.bindErr
			store.bindThenErr = test.bindThenErr
			service, root, _ := newTestService(t, store, goodCapacity(), Options{})
			payload := []byte("binding recovery payload")

			_, err := service.Upload(context.Background(), textRequest("owner-1", "binding.txt", payload, bytes.NewReader(payload)))
			if !errors.Is(err, ErrStore) || !errors.Is(err, test.bindErr) {
				t.Fatalf("Upload() error = %v; want store error wrapping %v", err, test.bindErr)
			}
			if store.reservedCount() != 1 || store.failedCount() != 0 || store.failCalls != 0 {
				t.Fatalf("binding failure states reserved=%d failed=%d fail_calls=%d; want 1/0/0", store.reservedCount(), store.failedCount(), store.failCalls)
			}
			reservation := store.reservations()[0]
			path := filepath.Join(root, TempDirectoryName, reservation.StorageKey+".upload")
			if _, err := os.Lstat(path); err != nil {
				t.Fatalf("recoverable bound artifact missing: %v", err)
			}
			if _, err := service.Upload(context.Background(), textRequest("owner-1", "blocked.txt", payload, bytes.NewReader(payload))); !errors.Is(err, ErrUnsafeStorage) {
				t.Fatalf("Upload() after binding uncertainty error = %v; want ErrUnsafeStorage", err)
			}

			if err := service.Close(); err != nil {
				t.Fatal(err)
			}
			store.bindErr = nil
			store.bindThenErr = false
			restarted, err := New(root, store, goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
			if err != nil {
				t.Fatalf("New(restart) error = %v", err)
			}
			t.Cleanup(func() { _ = restarted.Close() })
			restarted = reconcileStartupAfterDurabilityRestart(t, restarted, root, store)
			if store.reservedCount() != 0 || store.failedCount() != 1 {
				t.Fatalf("recovered binding states reserved=%d failed=%d; want 0/1", store.reservedCount(), store.failedCount())
			}
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("recovered bound artifact remains: %v", err)
			}
		})
	}
}

func TestPayloadPanicsAfterReservationStopIntake(t *testing.T) {
	for _, panicValue := range []interface{}{"payload panic", nil} {
		name := "non-nil"
		if panicValue == nil {
			name = "nil"
		}
		t.Run(name, func(t *testing.T) {
			store := newFakeStore()
			service, _, _ := newTestService(t, store, goodCapacity(), Options{})
			payload := []byte("payload panic")
			assertPanickingStoreStopsService(t, service, panicValue, func() {
				_, _ = service.Upload(context.Background(), textRequest("owner-1", "panic.txt", payload, valuePanicReader{value: panicValue}))
			})
			if store.reservedCount() != 1 || store.failCalls != 0 {
				t.Fatalf("panic recovery state reservations=%d fail_calls=%d, want 1/0", store.reservedCount(), store.failCalls)
			}
		})
	}
}

func TestRecoveryStorePanicsReleaseLocksAndStopIntake(t *testing.T) {
	for _, panicValue := range []interface{}{"store panic", nil} {
		panicName := "non-nil"
		if panicValue == nil {
			panicName = "nil"
		}
		for _, test := range []struct {
			name, method string
			prepare      func(*testing.T, *fakeStore, string)
		}{
			{name: "list", method: "ListRecovery"},
			{
				name: "rollback", method: "RollbackRecovery",
				prepare: func(t *testing.T, store *fakeStore, _ string) {
					key := strings.Repeat("b", keyBytes*2)
					reservation := Reservation{StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"), OriginalFilename: "rollback.txt", DeclaredMIME: "text/plain", ExpectedSize: 1}
					if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "lookup", method: "LookupRecovery",
				prepare: func(t *testing.T, _ *fakeStore, root string) {
					path := filepath.Join(root, StagedDirectoryName, strings.Repeat("c", keyBytes*2))
					if err := os.WriteFile(path, []byte("orphan"), 0600); err != nil {
						t.Fatal(err)
					}
				},
			},
		} {
			t.Run(test.name+"/"+panicName, func(t *testing.T) {
				store := newFakeStore()
				service, root, _ := newTestService(t, store, goodCapacity(), Options{})
				if test.prepare != nil {
					test.prepare(t, store, root)
				}
				store.panicMethod = test.method
				store.panicValue = panicValue
				assertPanickingStoreStopsService(t, service, panicValue, func() { _ = service.ReconcileStartup(context.Background()) })
			})
		}
	}
}

func TestStartupReconciliationRollsBackValidStagedUpload(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("recovered private content\n")
	key := strings.Repeat("a", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "recovered.txt", DeclaredMIME: "text/plain", ExpectedSize: int64(len(payload)),
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, StagedDirectoryName, key)
	artifactIdentity := writeBoundArtifact(t, path, payload, reservation.ArtifactID)
	if err := store.BindArtifact(context.Background(), ArtifactBinding{StorageKey: reservation.StorageKey, ArtifactID: reservation.ArtifactID, Identity: artifactIdentity}); err != nil {
		t.Fatal(err)
	}
	service = reconcileStartupAfterDurabilityRestart(t, service, root, store)
	if store.committedCount() != 0 || store.failedCount() != 1 || store.reservedCount() != 0 {
		t.Fatalf("reconciled states committed=%d failed=%d reserved=%d", store.committedCount(), store.failedCount(), store.reservedCount())
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("interrupted staged blob remains after rollback: %v", err)
	}
}

func TestRecoverySyncsMarkerBeforeBindingIdentity(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("0", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "recovered-binding.txt", DeclaredMIME: "text/plain", ExpectedSize: 0,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	tempName := key + ".upload"
	path := filepath.Join(root, TempDirectoryName, tempName)
	writeBoundArtifact(t, path, nil, reservation.ArtifactID)
	artifactSyncs := 0
	service.syncArtifact = func(file *os.File) error {
		artifactSyncs++
		return file.Sync()
	}
	store.bindHook = func() {
		if artifactSyncs != 1 {
			t.Fatalf("artifact syncs before recovery BindArtifact = %d; want 1", artifactSyncs)
		}
	}
	record := RecoveryRecord{
		StorageKey: key, ArtifactID: reservation.ArtifactID, OwnerID: reservation.OwnerID,
		OriginalFilename: reservation.OriginalFilename, DeclaredMIME: reservation.DeclaredMIME,
		ExpectedSize: reservation.ExpectedSize, Status: "reserved", ArtifactExpected: true,
	}
	removed, err := service.removeRecoveryEntry(context.Background(), service.tempStorage, tempName, &record, false)
	if runtime.GOOS == "windows" {
		if !errors.Is(err, errCleanupDurabilityPending) {
			t.Fatalf("removeRecoveryEntry() error = %v; want cleanup durability pending", err)
		}
	} else if err != nil || !removed {
		t.Fatalf("removeRecoveryEntry() = %v, %v; want removed", removed, err)
	}
	if artifactSyncs != 1 || record.ArtifactIdentity == "" {
		t.Fatalf("recovery artifact syncs/identity = %d/%q", artifactSyncs, record.ArtifactIdentity)
	}
}

func TestCrashAfterReservationAndTempCreationBeforeBindingIsRecovered(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("1", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "interrupted.txt", DeclaredMIME: "text/plain", ExpectedSize: 12,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	tempPath := filepath.Join(root, TempDirectoryName, key+".upload")
	file, err := openExclusivePrivate(tempPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := syncStagedDirectory(filepath.Join(root, TempDirectoryName)); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	restarted, err := New(root, store, goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
	if err != nil {
		t.Fatalf("New(restart) error = %v", err)
	}
	t.Cleanup(func() { _ = restarted.Close() })
	restarted = reconcileStartupAfterDurabilityRestart(t, restarted, root, store)
	if _, err := os.Lstat(tempPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unbound crash temp remains after rollback: %v", err)
	}
	if store.reservedCount() != 0 || store.failedCount() != 1 {
		t.Fatalf("recovery states reserved=%d failed=%d", store.reservedCount(), store.failedCount())
	}
}

func TestStartupRecoveryDoesNotBroadenUnboundTempCleanup(t *testing.T) {
	for _, test := range []struct {
		name       string
		payload    []byte
		artifactID string
		orphan     bool
	}{
		{name: "nonempty missing identity", payload: []byte("attacker data")},
		{name: "wrong identity", artifactID: strings.Repeat("9", keyBytes*2)},
		{name: "unexplained empty temp", orphan: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service, root, _ := newTestService(t, store, goodCapacity(), Options{})
			key := strings.Repeat("2", keyBytes*2)
			reservation := Reservation{
				StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
				OriginalFilename: "collision.txt", DeclaredMIME: "text/plain", ExpectedSize: int64(len(test.payload)),
			}
			if !test.orphan {
				if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(root, TempDirectoryName, key+".upload")
			if test.artifactID != "" {
				writeBoundArtifact(t, path, test.payload, test.artifactID)
			} else if err := os.WriteFile(path, test.payload, 0600); err != nil {
				t.Fatal(err)
			}
			if err := service.ReconcileStartup(context.Background()); !errors.Is(err, ErrUnsafeStorage) {
				t.Fatalf("ReconcileStartup() error = %v; want identity fail-close", err)
			}
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, test.payload) {
				t.Fatalf("ambiguous temp = %q, %v; want preserved", got, err)
			}
			if !test.orphan && (store.reservedCount() != 1 || store.failedCount() != 0) {
				t.Fatalf("ambiguous states reserved=%d failed=%d", store.reservedCount(), store.failedCount())
			}
		})
	}
}

func TestStartupReconciliationFailsMissingReservationAndRejectsOrphans(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("b", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "missing.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := service.ReconcileStartup(context.Background()); err != nil {
		t.Fatalf("ReconcileStartup(missing) error = %v", err)
	}
	if store.failedCount() != 1 || store.reservedCount() != 0 {
		t.Fatalf("reconciled states failed=%d reserved=%d", store.failedCount(), store.reservedCount())
	}

	orphan := filepath.Join(root, StagedDirectoryName, strings.Repeat("c", keyBytes*2))
	if err := os.WriteFile(orphan, []byte("orphan\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := service.ReconcileStartup(context.Background()); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("ReconcileStartup(orphan) error = %v; want ErrUnsafeStorage", err)
	}
}

func TestStartupExpectedMissingArtifactIsRecovered(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("6", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "missing-after-expect.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	if err := service.ReconcileStartup(context.Background()); err != nil {
		t.Fatalf("ReconcileStartup() error = %v", err)
	}
	if store.failedCount() != 1 || store.reservedCount() != 0 {
		t.Fatalf("states failed=%d reserved=%d; want 1/0", store.failedCount(), store.reservedCount())
	}
}

func TestStartupRecoveryAdoptsBoundArtifactIdentityBeforeRollback(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("3", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "bound-before-crash.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, TempDirectoryName, key+".upload")
	writeBoundArtifact(t, path, []byte("partial"), reservation.ArtifactID)

	service = reconcileStartupAfterDurabilityRestart(t, service, root, store)
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("bound crash artifact remains: %v", err)
	}
	if store.failedCount() != 1 || store.reservedCount() != 0 {
		t.Fatalf("states failed=%d reserved=%d; want 1/0", store.failedCount(), store.reservedCount())
	}
}

func TestStartupRecoveryReplaysAfterCleanupBeforeRollbackFailure(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("4", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "cleanup-replay.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, TempDirectoryName, key+".upload")
	identity := writeBoundArtifact(t, path, []byte("partial"), reservation.ArtifactID)
	if err := store.BindArtifact(context.Background(), ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatal(err)
	}
	store.recoverErr = errors.New("rollback unavailable")
	if err := service.ReconcileStartup(context.Background()); !errors.Is(err, ErrStore) {
		t.Fatalf("first ReconcileStartup() error = %v; want ErrStore", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleanup did not complete before rollback failure: %v", err)
	}
	store.recoverErr = nil
	if runtime.GOOS == "windows" {
		if err := service.Close(); err != nil {
			t.Fatal(err)
		}
		var err error
		service, err = New(root, store, goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
		if err != nil {
			t.Fatalf("New(replay restart) error = %v", err)
		}
		t.Cleanup(func() { _ = service.Close() })
	}
	if err := service.ReconcileStartup(context.Background()); err != nil {
		t.Fatalf("replayed ReconcileStartup() error = %v", err)
	}
	if store.failedCount() != 1 || store.reservedCount() != 0 {
		t.Fatalf("replayed states failed=%d reserved=%d; want 1/0", store.failedCount(), store.reservedCount())
	}
}

func TestStartupRecoveryBackfillsLegacyStagedIdentity(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("legacy staged\n")
	key := strings.Repeat("5", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "legacy.txt", DeclaredMIME: "text/plain", ExpectedSize: int64(len(payload)),
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, StagedDirectoryName, key)
	writeBoundArtifact(t, path, payload, reservation.ArtifactID)
	digest := sha256.Sum256(payload)
	store.mu.Lock()
	store.states[key].status = "committed"
	store.states[key].result = Result{StorageKey: key, Size: int64(len(payload)), SHA256: hex.EncodeToString(digest[:])}
	store.states[key].audit = AuditEvent{Action: AuditCommitted}
	store.mu.Unlock()

	if err := service.ReconcileStartup(context.Background()); err != nil {
		t.Fatalf("ReconcileStartup() error = %v", err)
	}
	store.mu.Lock()
	identity := store.states[key].artifactIdentity
	store.mu.Unlock()
	if identity == "" {
		t.Fatal("legacy staged native identity was not backfilled")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("legacy staged payload = %q, %v", got, err)
	}
}

func TestStartupRecoveryPreservesArtifactWithWrongIdentity(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("7", keyBytes*2)
	reservation := Reservation{
		StorageKey: key, ArtifactID: strings.Repeat("8", keyBytes*2), OwnerID: "owner-1", Principal: principal("owner-1"),
		OriginalFilename: "collision.txt", DeclaredMIME: "text/plain", ExpectedSize: 9,
	}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, StagedDirectoryName, key)
	want := []byte("collision")
	writeBoundArtifact(t, path, want, strings.Repeat("9", keyBytes*2))

	if err := service.ReconcileStartup(context.Background()); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("ReconcileStartup() error = %v; want identity failure", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("ambiguous staged file = %q, %v; want preserved", got, err)
	}
	if store.reservedCount() != 1 || store.failedCount() != 0 {
		t.Fatalf("ambiguous recovery state reserved=%d failed=%d", store.reservedCount(), store.failedCount())
	}
}

func TestStartupCleanupFailureLeavesReservationOutstanding(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("e", keyBytes*2)
	reservation := Reservation{StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"), OriginalFilename: "blocked.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, StagedDirectoryName, key), 0700); err != nil {
		t.Fatal(err)
	}

	if err := service.ReconcileStartup(context.Background()); !errors.Is(err, ErrPlacement) {
		t.Fatalf("ReconcileStartup() error = %v; want ErrPlacement", err)
	}
	if store.reservedCount() != 1 || store.failedCount() != 0 {
		t.Fatalf("cleanup failure states reserved=%d failed=%d", store.reservedCount(), store.failedCount())
	}
}

func TestCompensationCleanupFailureDoesNotReleaseReservation(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	key := strings.Repeat("f", keyBytes*2)
	reservation := Reservation{StorageKey: key, ArtifactID: testArtifactID(key), OwnerID: "owner-1", Principal: principal("owner-1"), OriginalFilename: "blocked.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
	if err := store.Reserve(context.Background(), reservation, reservedEvent(reservation)); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(root, TempDirectoryName, key+".upload")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}

	err := service.compensate(reservation, key+".upload", "", ErrPayloadIO)
	if !errors.Is(err, ErrUnsafeStorage) || store.failCalls != 0 || store.reservedCount() != 1 {
		t.Fatalf("compensate() error=%v failCalls=%d reserved=%d", err, store.failCalls, store.reservedCount())
	}
}

func TestTempCreationFailureStopsFurtherIntakeUntilRestart(t *testing.T) {
	store := newFakeStore()
	root := privateTestRoot(t)
	audit := newFakeAudit()
	keyMaterial := append(bytes.Repeat([]byte{0x42}, keyBytes), bytes.Repeat([]byte{0x52}, keyBytes)...)
	service, err := New(root, store, goodCapacity(), audit, bytes.NewReader(keyMaterial), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	key := hex.EncodeToString(keyMaterial[:keyBytes])
	blocked := filepath.Join(root, TempDirectoryName, key+".upload")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	payload := []byte("blocked")

	_, err = service.Upload(context.Background(), textRequest("owner-1", "blocked.txt", payload, panicReader{}))
	if !errors.Is(err, ErrPayloadIO) || store.reservedCount() != 1 || store.failedCount() != 0 || store.failCalls != 0 {
		t.Fatalf("first Upload() error=%v reserved=%d failCalls=%d", err, store.reservedCount(), store.failCalls)
	}
	reserveCalls := store.reserveCalls
	_, err = service.Upload(context.Background(), textRequest("owner-2", "after.txt", payload, panicReader{}))
	if !errors.Is(err, ErrUnsafeStorage) || store.reserveCalls != reserveCalls {
		t.Fatalf("second Upload() error=%v reserveCalls=%d, want fail-stop without reservation", err, store.reserveCalls)
	}
	if info, err := os.Lstat(blocked); err != nil {
		t.Fatalf("colliding entry was altered: %v", err)
	} else if !info.IsDir() {
		t.Fatalf("colliding entry mode = %v; want directory", info.Mode())
	}
}

func TestTempCreationConflictDoesNotDeleteRegularFile(t *testing.T) {
	store := newFakeStore()
	root := privateTestRoot(t)
	keyMaterial := append(bytes.Repeat([]byte{0x43}, keyBytes), bytes.Repeat([]byte{0x53}, keyBytes)...)
	service, err := New(root, store, goodCapacity(), newFakeAudit(), bytes.NewReader(keyMaterial), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	path := filepath.Join(root, TempDirectoryName, hex.EncodeToString(keyMaterial[:keyBytes])+".upload")
	want := []byte("preexisting private file")
	if err := os.WriteFile(path, want, 0600); err != nil {
		t.Fatal(err)
	}
	payload := []byte("blocked")
	if _, err := service.Upload(context.Background(), textRequest("owner-1", "blocked.txt", payload, panicReader{})); !errors.Is(err, ErrPayloadIO) {
		t.Fatalf("Upload() error = %v; want ErrPayloadIO", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("colliding regular file = %q, %v; want unchanged", got, err)
	}
	if store.failedCount() != 0 || store.reservedCount() != 1 {
		t.Fatalf("collision state failed=%d reserved=%d", store.failedCount(), store.reservedCount())
	}
}

func TestStreamingFailureDoesNotDeleteUnownedStagedFile(t *testing.T) {
	store := newFakeStore()
	root := privateTestRoot(t)
	keyMaterial := append(bytes.Repeat([]byte{0x44}, keyBytes), bytes.Repeat([]byte{0x54}, keyBytes)...)
	service, err := New(root, store, goodCapacity(), newFakeAudit(), bytes.NewReader(keyMaterial), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	path := filepath.Join(root, StagedDirectoryName, hex.EncodeToString(keyMaterial[:keyBytes]))
	want := []byte("preexisting staged file")
	if err := os.WriteFile(path, want, 0600); err != nil {
		t.Fatal(err)
	}
	payload := []byte("short")
	expected := int64(len(payload) + 1)
	_, err = service.Upload(context.Background(), textRequest("owner-1", "short.txt", make([]byte, expected), bytes.NewReader(payload)))
	if !errors.Is(err, ErrSizeMismatch) {
		t.Fatalf("Upload() error = %v; want ErrSizeMismatch", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("unowned staged file = %q, %v; want unchanged", got, err)
	}
}

func TestFailStopPreventsAdmittedUploadFromCommitting(t *testing.T) {
	store := newFakeStore()
	root := privateTestRoot(t)
	random := &sequenceReader{}
	service, err := New(root, store, goodCapacity(), newFakeAudit(), random, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	secondKey := make([]byte, keyBytes)
	for i := range secondKey {
		secondKey[i] = 2
	}
	conflictPath := filepath.Join(root, TempDirectoryName, hex.EncodeToString(secondKey)+".upload")
	conflict := []byte("preexisting conflict")
	if err := os.WriteFile(conflictPath, conflict, 0600); err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	firstPayload := []byte("first upload")
	firstDone := make(chan error, 1)
	go func() {
		_, uploadErr := service.Upload(context.Background(), textRequest("owner-1", "first.txt", firstPayload, &gatedReader{
			reader: bytes.NewReader(firstPayload), entered: entered, release: release,
		}))
		firstDone <- uploadErr
	}()
	waitForSignal(t, entered, "first upload did not enter payload reader")

	secondPayload := []byte("second upload")
	if _, err := service.Upload(context.Background(), textRequest("owner-2", "second.txt", secondPayload, panicReader{})); !errors.Is(err, ErrPayloadIO) {
		t.Fatalf("second Upload() error = %v; want ErrPayloadIO", err)
	}
	close(release)
	if err := <-firstDone; !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("first Upload() error = %v; want fail-stop ErrUnsafeStorage", err)
	}
	if store.commitCalls != 0 || store.reservedCount() != 1 || store.failedCount() != 1 {
		t.Fatalf("transition state commits=%d reserved=%d failed=%d", store.commitCalls, store.reservedCount(), store.failedCount())
	}
	got, err := os.ReadFile(conflictPath)
	if err != nil || !bytes.Equal(got, conflict) {
		t.Fatalf("conflicting temp file = %q, %v; want unchanged", got, err)
	}
}

func TestExclusiveRootLeaseIsReleasedByClose(t *testing.T) {
	root := privateTestRoot(t)
	first, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if second, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{}); second != nil || !errors.Is(err, ErrUnsafeStorage) {
		if second != nil {
			_ = second.Close()
		}
		t.Fatalf("second New() = %v, %v; want exclusive lease failure", second, err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	third, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
	if err != nil {
		t.Fatalf("New() after Close error = %v", err)
	}
	if err := third.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenVerifiedBlobReadsCommittedBytesAndClosesIdempotently(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte{0, 1, 2, 0xff, '<', 's', 'c', 'r', 'i', 'p', 't', '>'}
	result, err := service.Upload(context.Background(), Request{
		Principal: principal("owner-1"), OriginalFilename: "payload.bin", DeclaredMIME: "application/octet-stream",
		ExpectedSize: sizePointer(int64(len(payload))), Payload: bytes.NewReader(payload),
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	descriptor := descriptorForResult(store, result)
	blob, err := service.OpenVerifiedBlob(context.Background(), descriptor)
	if err != nil {
		t.Fatalf("OpenVerifiedBlob() error = %v", err)
	}
	if blob.Size() != int64(len(payload)) {
		t.Fatalf("Size() = %d; want %d", blob.Size(), len(payload))
	}
	got, err := io.ReadAll(blob)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("ReadAll() = %x, %v; want %x", got, err, payload)
	}
	if err := blob.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := blob.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestRebindRestoredArtifactsRepairsMissingMarkerAndNativeIdentity(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("restored artifact bytes\x00\xff")
	storageKey := strings.Repeat("a", keyBytes*2)
	artifactID := strings.Repeat("b", keyBytes*2)
	priorIdentity := strings.Repeat("c", 48)
	checksum := sha256.Sum256(payload)
	store.addCommittedRestore(storageKey, artifactID, priorIdentity, payload, checksum[:])
	path := filepath.Join(root, StagedDirectoryName, storageKey)
	writeUnboundArtifact(t, path, payload)

	if err := service.RebindRestoredArtifacts(context.Background(), store); err != nil {
		t.Fatalf("RebindRestoredArtifacts() error = %v", err)
	}
	record, found, err := store.LookupRestoreArtifact(context.Background(), storageKey)
	if err != nil || !found || record.PriorIdentity == priorIdentity {
		t.Fatalf("rebound record = %+v, %v, found=%v", record, err, found)
	}
	file, err := openPrivateForVerification(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyPrivateArtifact(file, artifactID); err != nil {
		_ = file.Close()
		t.Fatalf("verify restored marker: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	blob, err := service.OpenVerifiedBlob(context.Background(), BlobDescriptor{
		StorageKey: storageKey, ArtifactID: artifactID, ArtifactIdentity: record.PriorIdentity,
		Size: int64(len(payload)), SHA256: hex.EncodeToString(checksum[:]),
	})
	if err != nil {
		t.Fatalf("OpenVerifiedBlob() error = %v", err)
	}
	read, err := io.ReadAll(blob)
	if closeErr := blob.Close(); err != nil {
		t.Fatal(err)
	} else if closeErr != nil {
		t.Fatal(closeErr)
	}
	if !bytes.Equal(read, payload) {
		t.Fatal("rebound blob bytes changed")
	}
	if len(store.restoreBindings) != 1 || !store.restoreBindings[0].MarkerRestored {
		t.Fatalf("restore bindings = %+v", store.restoreBindings)
	}
	if err := service.RebindRestoredArtifacts(context.Background(), store); err != nil {
		t.Fatalf("idempotent RebindRestoredArtifacts() error = %v", err)
	}
	if len(store.restoreBindings) != 1 {
		t.Fatalf("idempotent restore bindings = %d, want 1", len(store.restoreBindings))
	}
}

func TestRebindRestoredArtifactsResumesAfterMarkerMutation(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("restore marker crash resume")
	storageKey := strings.Repeat("7", keyBytes*2)
	artifactID := strings.Repeat("8", keyBytes*2)
	checksum := sha256.Sum256(payload)
	store.addCommittedRestore(storageKey, artifactID, strings.Repeat("9", 48), payload, checksum[:])
	path := filepath.Join(root, StagedDirectoryName, storageKey)
	writeUnboundArtifact(t, path, payload)
	store.restoreCommitErr = errors.New("simulated crash after marker sync")

	if err := service.RebindRestoredArtifacts(context.Background(), store); !errors.Is(err, ErrStore) {
		t.Fatalf("first RebindRestoredArtifacts() error = %v, want ErrStore", err)
	}
	file, err := openPrivateForVerification(path)
	if err != nil {
		t.Fatal(err)
	}
	markerErr := verifyPrivateArtifact(file, artifactID)
	_ = file.Close()
	if markerErr != nil {
		t.Fatalf("marker was not durable before simulated crash: %v", markerErr)
	}
	if len(store.restorePending) != 1 || len(store.restoreBindings) != 0 {
		t.Fatalf("restore state pending/completed = %d/%d, want 1/0", len(store.restorePending), len(store.restoreBindings))
	}

	store.restoreCommitErr = nil
	if err := service.RebindRestoredArtifacts(context.Background(), store); err != nil {
		t.Fatalf("resumed RebindRestoredArtifacts() error = %v", err)
	}
	if len(store.restorePending) != 0 || len(store.restoreBindings) != 1 || !store.restoreBindings[0].MarkerRestored {
		t.Fatalf("resumed restore state pending=%d completed=%+v", len(store.restorePending), store.restoreBindings)
	}
}

func TestRebindRestoredArtifactsPreflightsEverythingBeforeMutation(t *testing.T) {
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	firstPayload := []byte("first valid restored artifact")
	secondPayload := []byte("second tampered restored artifact")
	firstKey := strings.Repeat("1", keyBytes*2)
	secondKey := strings.Repeat("2", keyBytes*2)
	firstArtifact := strings.Repeat("3", keyBytes*2)
	secondArtifact := strings.Repeat("4", keyBytes*2)
	firstChecksum := sha256.Sum256(firstPayload)
	secondChecksum := sha256.Sum256([]byte("expected second bytes"))
	store.addCommittedRestore(firstKey, firstArtifact, strings.Repeat("5", 48), firstPayload, firstChecksum[:])
	store.addCommittedRestore(secondKey, secondArtifact, strings.Repeat("6", 48), secondPayload, secondChecksum[:])
	writeUnboundArtifact(t, filepath.Join(root, StagedDirectoryName, firstKey), firstPayload)
	writeUnboundArtifact(t, filepath.Join(root, StagedDirectoryName, secondKey), secondPayload)

	err := service.RebindRestoredArtifacts(context.Background(), store)
	if !errors.Is(err, ErrVerification) {
		t.Fatalf("RebindRestoredArtifacts() error = %v, want ErrVerification", err)
	}
	if len(store.restoreBindings) != 0 {
		t.Fatalf("preflight failure persisted %d bindings", len(store.restoreBindings))
	}
	file, openErr := openPrivateForVerification(filepath.Join(root, StagedDirectoryName, firstKey))
	if openErr != nil {
		t.Fatal(openErr)
	}
	markerErr := verifyPrivateArtifact(file, firstArtifact)
	_ = file.Close()
	if !errors.Is(markerErr, errArtifactIdentityMissing) {
		t.Fatalf("first artifact marker error = %v, want still missing", markerErr)
	}
}

func TestRebindRestoredArtifactsRejectsConflictingMarkerAndExtraEntry(t *testing.T) {
	for _, test := range []struct {
		name    string
		prepare func(*testing.T, string, string, []byte)
	}{
		{
			name: "conflicting marker",
			prepare: func(t *testing.T, root, storageKey string, payload []byte) {
				writeBoundArtifact(t, filepath.Join(root, StagedDirectoryName, storageKey), payload, strings.Repeat("d", keyBytes*2))
			},
		},
		{
			name: "extra staged entry",
			prepare: func(t *testing.T, root, storageKey string, payload []byte) {
				writeUnboundArtifact(t, filepath.Join(root, StagedDirectoryName, storageKey), payload)
				writeUnboundArtifact(t, filepath.Join(root, StagedDirectoryName, strings.Repeat("e", keyBytes*2)), []byte("extra"))
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service, root, _ := newTestService(t, store, goodCapacity(), Options{})
			payload := []byte("restored bytes")
			storageKey := strings.Repeat("a", keyBytes*2)
			artifactID := strings.Repeat("b", keyBytes*2)
			checksum := sha256.Sum256(payload)
			store.addCommittedRestore(storageKey, artifactID, strings.Repeat("c", 48), payload, checksum[:])
			test.prepare(t, root, storageKey, payload)
			if err := service.RebindRestoredArtifacts(context.Background(), store); !errors.Is(err, ErrUnsafeStorage) {
				t.Fatalf("RebindRestoredArtifacts() error = %v, want ErrUnsafeStorage", err)
			}
			if len(store.restoreBindings) != 0 {
				t.Fatalf("unsafe restore persisted %d bindings", len(store.restoreBindings))
			}
		})
	}
}

func TestOpenVerifiedBlobFailsClosedOnDescriptorMismatch(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*BlobDescriptor)
		want   error
	}{
		{name: "native identity", mutate: func(descriptor *BlobDescriptor) {
			replacement := byte('0')
			if descriptor.ArtifactIdentity[0] == replacement {
				replacement = '1'
			}
			descriptor.ArtifactIdentity = string(replacement) + descriptor.ArtifactIdentity[1:]
		}, want: ErrUnsafeStorage},
		{name: "checksum", mutate: func(descriptor *BlobDescriptor) { descriptor.SHA256 = strings.Repeat("0", sha256.Size*2) }, want: ErrVerification},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service, _, _ := newTestService(t, store, goodCapacity(), Options{})
			payload := []byte("verified private bytes")
			result, err := service.Upload(context.Background(), textRequest("owner-1", "payload.bin", payload, bytes.NewReader(payload)))
			if err != nil {
				t.Fatal(err)
			}
			descriptor := descriptorForResult(store, result)
			test.mutate(&descriptor)
			blob, err := service.OpenVerifiedBlob(context.Background(), descriptor)
			if blob != nil || !errors.Is(err, test.want) {
				if blob != nil {
					_ = blob.Close()
				}
				t.Fatalf("OpenVerifiedBlob() = %v, %v; want nil and %v", blob, err, test.want)
			}
			if !service.unavailable.Load() {
				t.Fatal("descriptor mismatch did not make service unavailable")
			}
		})
	}
	service, _, _ := newTestService(t, newFakeStore(), goodCapacity(), Options{})
	if blob, err := service.OpenVerifiedBlob(context.Background(), BlobDescriptor{}); blob != nil || !errors.Is(err, ErrInvalidRequest) || service.unavailable.Load() {
		t.Fatalf("OpenVerifiedBlob(invalid) = %v, %v, unavailable=%v", blob, err, service.unavailable.Load())
	}
}

func TestServiceCloseWaitsForVerifiedBlob(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("reader holds service activity")
	result, err := service.Upload(context.Background(), textRequest("owner-1", "reader.bin", payload, bytes.NewReader(payload)))
	if err != nil {
		t.Fatal(err)
	}
	blob, err := service.OpenVerifiedBlob(context.Background(), descriptorForResult(store, result))
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan error, 1)
	go func() { closed <- service.Close() }()
	select {
	case err := <-closed:
		t.Fatalf("Service.Close() returned before blob close: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := blob.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("Service.Close() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Service.Close() did not resume after blob close")
	}
}

func TestCheckReadyValidatesLifecycle(t *testing.T) {
	service, _, _ := newTestService(t, newFakeStore(), goodCapacity(), Options{})
	if err := service.CheckReady(context.Background()); err != nil {
		t.Fatalf("CheckReady() error = %v", err)
	}
	if err := service.CheckReady(nil); !errors.Is(err, ErrNilContext) {
		t.Fatalf("CheckReady(nil) error = %v; want ErrNilContext", err)
	}
	unavailable, _, _ := newTestService(t, newFakeStore(), goodCapacity(), Options{})
	unavailable.unavailable.Store(true)
	if err := unavailable.CheckReady(context.Background()); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("CheckReady(unavailable) error = %v; want ErrUnsafeStorage", err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := service.CheckReady(context.Background()); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("CheckReady(closed) error = %v; want ErrUnsafeStorage", err)
	}
}

func descriptorForResult(store *fakeStore, result Result) BlobDescriptor {
	reservation := store.reservation(result.StorageKey)
	return BlobDescriptor{
		StorageKey: result.StorageKey, ArtifactID: reservation.ArtifactID, ArtifactIdentity: result.ArtifactIdentity,
		Size: result.Size, SHA256: result.SHA256,
	}
}

func TestNewCapabilityProbeCleansArtifactsAndPreservesConflicts(t *testing.T) {
	root := privateTestRoot(t)
	first, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Join(root, TempDirectoryName, probeSourceName),
		filepath.Join(root, StagedDirectoryName, probeConflictName),
		filepath.Join(root, StagedDirectoryName, probeTargetName),
	} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("successful New left probe %q: %v", path, err)
		}
	}

	conflictPath := filepath.Join(root, StagedDirectoryName, probeConflictName)
	want := []byte("preexisting conflict")
	if err := os.WriteFile(conflictPath, want, 0600); err != nil {
		t.Fatal(err)
	}
	if service, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{}); service != nil || !errors.Is(err, ErrUnsafeStorage) {
		if service != nil {
			_ = service.Close()
		}
		t.Fatalf("New(probe conflict) = %v, %v; want fail-close", service, err)
	}
	got, err := os.ReadFile(conflictPath)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("preexisting probe conflict = %q, %v; want preserved", got, err)
	}
	for _, path := range []string{
		filepath.Join(root, TempDirectoryName, probeSourceName),
		filepath.Join(root, StagedDirectoryName, probeTargetName),
	} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed New left generated probe %q: %v", path, err)
		}
	}
}

func TestNewRecoversKnownStaleCapabilityProbeStates(t *testing.T) {
	const sourceID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const conflictID = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	tests := []struct {
		name       string
		directory  string
		entry      string
		artifactID string
		unbound    bool
	}{
		{name: "source before binding", directory: TempDirectoryName, entry: probeSourceName, unbound: true},
		{name: "bound source", directory: TempDirectoryName, entry: probeSourceName, artifactID: sourceID},
		{name: "bound conflict", directory: StagedDirectoryName, entry: probeConflictName, artifactID: conflictID},
		{name: "renamed target", directory: StagedDirectoryName, entry: probeTargetName, artifactID: sourceID},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := privateTestRoot(t)
			service, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if err := service.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, test.directory, test.entry)
			file, err := openExclusivePrivate(path)
			if err != nil {
				t.Fatal(err)
			}
			if !test.unbound {
				if err := bindPrivateArtifact(file, test.artifactID); err != nil {
					_ = file.Close()
					t.Fatal(err)
				}
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}

			restarted, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
			if runtime.GOOS == "windows" {
				if restarted != nil || !errors.Is(err, errCleanupDurabilityPending) {
					t.Fatalf("first New(stale probe) = %v, %v; want cleanup durability pending", restarted, err)
				}
				restarted, err = New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
			}
			if err != nil {
				t.Fatalf("New(stale probe) error = %v", err)
			}
			if err := restarted.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("stale probe remains: %v", err)
			}
		})
	}
}

func TestCleanupFreshRootRetainsMarkerWhenPrivateDirectoryIsNotEmpty(t *testing.T) {
	root := privateTestRoot(t)
	if err := os.WriteFile(filepath.Join(root, rootMarkerName), []byte(rootMarkerContents), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, rootLeaseName), nil, 0600); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(root, TempDirectoryName)
	if err := os.Mkdir(temp, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(temp, "retained"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, StagedDirectoryName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := cleanupFreshIntakeRoot(root); err == nil {
		t.Fatal("cleanupFreshIntakeRoot(nonempty) succeeded")
	}
	for _, name := range []string{rootMarkerName, rootLeaseName} {
		if _, err := os.Lstat(filepath.Join(root, name)); err != nil {
			t.Fatalf("fresh-root metadata %q was removed after child cleanup failure: %v", name, err)
		}
	}
}

func TestStartupReconciliationIsRejectedAfterUploadActivity(t *testing.T) {
	service, _, _ := newTestService(t, newFakeStore(), goodCapacity(), Options{})
	payload := []byte("activity")
	if _, err := service.Upload(context.Background(), textRequest("owner-1", "activity.txt", payload, bytes.NewReader(payload))); err != nil {
		t.Fatal(err)
	}
	if err := service.ReconcileStartup(context.Background()); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("ReconcileStartup() error = %v; want ErrInvalidRequest", err)
	}
}

func TestNewRejectsNonDedicatedRoot(t *testing.T) {
	root := privateTestRoot(t)
	if err := os.WriteFile(filepath.Join(root, "unrelated.txt"), []byte("do not mutate"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{}); !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("New(non-dedicated root) error = %v; want ErrUnsafeStorage", err)
	}
	for _, name := range []string{rootMarkerName, rootLeaseName, TempDirectoryName, StagedDirectoryName} {
		if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("non-dedicated root was mutated with %q: %v", name, err)
		}
	}
}

func TestPrincipalContextReachesReservationResultAndAtomicAudit(t *testing.T) {
	store := newFakeStore()
	service, _, _ := newTestService(t, store, goodCapacity(), Options{})
	trusted := testPrincipal{owner: "owner-42", method: "bearer", source: "api-v1/request-7"}
	payload := []byte("principal context")
	request := textRequest(trusted.owner, "note.txt", payload, bytes.NewReader(payload))
	request.Principal = trusted

	result, err := service.Upload(context.Background(), request)
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	reservation := store.reservation(result.StorageKey)
	event := store.commitAudit(result.StorageKey)
	for name, got := range map[string]Principal{
		"reservation": reservation.Principal,
		"result":      result.Principal,
		"audit":       event.Principal,
	} {
		if got == nil || got.OwnerID() != trusted.owner || got.AuthMethod() != trusted.method || got.RequestSource() != trusted.source {
			t.Errorf("%s principal = %#v; want trusted context", name, got)
		}
	}
}

func TestChecksumModeAndPrivatePlacement(t *testing.T) {
	store := newFakeStore()
	service, root, audit := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("checksum content\n")
	result, err := service.Upload(context.Background(), textRequest("owner-1", "note.txt", payload, bytes.NewReader(payload)))
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}

	digest := sha256.Sum256(payload)
	if result.SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatalf("SHA256 = %q; want %x", result.SHA256, digest)
	}
	if result.Size != int64(len(payload)) {
		t.Fatalf("Size = %d; want %d", result.Size, len(payload))
	}
	wantDurability := DurabilityFileAndDirectorySynced
	if runtime.GOOS == "windows" {
		wantDurability = DurabilityFileSyncedDirectoryUnsupported
	}
	if result.Durability != wantDurability {
		t.Fatalf("Durability = %q; want %q", result.Durability, wantDurability)
	}
	path := filepath.Join(root, StagedDirectoryName, result.StorageKey)
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("Lstat(staged): %v", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("staged mode = %v; want regular non-symlink", info.Mode())
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("staged permissions = %04o; want 0600", info.Mode().Perm())
	}
	for _, directory := range []string{root, filepath.Join(root, TempDirectoryName), filepath.Join(root, StagedDirectoryName)} {
		info, err := os.Lstat(directory)
		if err != nil {
			t.Fatalf("Lstat(%s): %v", directory, err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("private path %s mode = %v", directory, info.Mode())
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
			t.Fatalf("private directory %s permissions = %04o; want 0700", directory, info.Mode().Perm())
		}
	}
	assertDirectoryEmpty(t, filepath.Join(root, TempDirectoryName))
	if len(audit.actions()) != 0 {
		t.Fatalf("external audit actions = %v; reservation and commit audits belong to Store transactions", audit.actions())
	}
	if !store.hasCommitAudit(result.StorageKey) {
		t.Fatal("atomic committed audit event was not persisted")
	}
	committed := store.committed(result.StorageKey)
	if !sameResult(committed, result) {
		t.Fatalf("committed result = %+v; want %+v", committed, result)
	}
}

func TestAuthenticationAndExpectedSizeAreRequired(t *testing.T) {
	service, _, _ := newTestService(t, newFakeStore(), goodCapacity(), Options{})
	size := int64(1)
	_, err := service.Upload(context.Background(), Request{
		OriginalFilename: "a.txt", DeclaredMIME: "text/plain",
		ExpectedSize: &size, Payload: panicReader{},
	})
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("anonymous Upload() error = %v; want ErrUnauthenticated", err)
	}
	_, err = service.Upload(context.Background(), Request{
		Principal: principal("owner-1"), OriginalFilename: "a.txt",
		DeclaredMIME: "text/plain", Payload: panicReader{},
	})
	if !errors.Is(err, ErrExpectedSize) {
		t.Fatalf("missing size Upload() error = %v; want ErrExpectedSize", err)
	}
}

func TestFilesystemCapacityCheckerReportsRealFilesystemAndTempUse(t *testing.T) {
	root := t.TempDir()
	tempDir := filepath.Join(root, "temp-usage")
	if err := os.Mkdir(tempDir, 0700); err != nil {
		t.Fatalf("Mkdir(temp): %v", err)
	}
	payload := bytes.Repeat([]byte("x"), 8193)
	if err := os.WriteFile(filepath.Join(tempDir, "one"), payload[:4096], 0600); err != nil {
		t.Fatalf("WriteFile(one): %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "two"), payload[4096:], 0600); err != nil {
		t.Fatalf("WriteFile(two): %v", err)
	}

	capacity, err := (FilesystemCapacityChecker{}).Capacity(context.Background(), root, tempDir)
	if err != nil {
		t.Fatalf("FilesystemCapacityChecker.Capacity() error = %v", err)
	}
	if capacity.TotalBytes == 0 || capacity.AvailableBytes == 0 || capacity.AvailableBytes > capacity.TotalBytes {
		t.Fatalf("capacity bytes = %+v; want a valid real snapshot", capacity)
	}
	if capacity.TempBytes != uint64(len(payload)) {
		t.Fatalf("TempBytes = %d; want %d", capacity.TempBytes, len(payload))
	}
	if runtime.GOOS == "linux" && (!capacity.InodesAvailable || capacity.TotalInodes == 0 || capacity.AvailableInodes == 0) {
		t.Fatalf("Linux inode capacity = %+v; want available inode data", capacity)
	}
	if runtime.GOOS == "windows" && capacity.InodesAvailable {
		t.Fatal("Windows checker overclaimed inode availability")
	}
}

func textRequest(owner, filename string, payload []byte, reader io.Reader) Request {
	size := int64(len(payload))
	return Request{
		Principal:        principal(owner),
		OriginalFilename: filename,
		DeclaredMIME:     "text/plain; charset=utf-8",
		ExpectedSize:     &size,
		Payload:          reader,
	}
}

func sizePointer(value int64) *int64 {
	return &value
}

func newTestService(t *testing.T, store *fakeStore, capacity CapacityChecker, options Options) (*Service, string, *fakeAudit) {
	t.Helper()
	root := privateTestRoot(t)
	audit := newFakeAudit()
	service, err := New(root, store, capacity, audit, &sequenceReader{}, options)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { _ = service.Close() })
	return service, root, audit
}

func reconcileStartupAfterDurabilityRestart(t *testing.T, service *Service, root string, store *fakeStore) *Service {
	t.Helper()
	err := service.ReconcileStartup(context.Background())
	if runtime.GOOS != "windows" {
		if err != nil {
			t.Fatalf("ReconcileStartup() error = %v", err)
		}
		return service
	}
	if !errors.Is(err, errCleanupDurabilityPending) {
		t.Fatalf("first ReconcileStartup() error = %v; want cleanup durability pending", err)
	}
	if err := service.Close(); err != nil {
		t.Fatalf("Close(before durability restart) error = %v", err)
	}
	restarted, err := New(root, store, goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
	if err != nil {
		t.Fatalf("New(durability restart) error = %v", err)
	}
	t.Cleanup(func() { _ = restarted.Close() })
	if err := restarted.ReconcileStartup(context.Background()); err != nil {
		t.Fatalf("ReconcileStartup(after durability restart) error = %v", err)
	}
	return restarted
}

func privateTestRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "intake")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatalf("Mkdir(private root): %v", err)
	}
	return root
}

func reservedEvent(reservation Reservation) AuditEvent {
	return AuditEvent{Action: AuditReserved, OwnerID: reservation.OwnerID, Principal: reservation.Principal, StorageKey: reservation.StorageKey, Size: reservation.ExpectedSize}
}

func testArtifactID(storageKey string) string {
	digest := sha256.Sum256([]byte("artifact:" + storageKey))
	return hex.EncodeToString(digest[:])
}

func writeBoundArtifact(t *testing.T, path string, payload []byte, artifactID string) string {
	t.Helper()
	file, err := openExclusivePrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := bindPrivateArtifact(file, artifactID); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if _, err := file.Write(payload); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	file, err = openPrivateForVerification(path)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := capturePrivateFileIdentity(file)
	if closeErr := file.Close(); err != nil {
		t.Fatal(err)
	} else if closeErr != nil {
		t.Fatal(closeErr)
	}
	return identity.String()
}

func writeUnboundArtifact(t *testing.T, path string, payload []byte) {
	t.Helper()
	file, err := openExclusivePrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(payload); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func goodCapacity() CapacityChecker {
	return fixedCapacity(Capacity{
		TotalBytes:      100 << 30,
		AvailableBytes:  80 << 30,
		TotalInodes:     100000,
		AvailableInodes: 90000,
		InodesAvailable: true,
	})
}

func fixedCapacity(capacity Capacity) CapacityChecker {
	return CapacityCheckerFunc(func(context.Context, string, string) (Capacity, error) {
		return capacity, nil
	})
}

func assertFailedAndClean(t *testing.T, store *fakeStore, root string) {
	t.Helper()
	if store.failCalls != 1 {
		t.Fatalf("Fail calls = %d; want 1", store.failCalls)
	}
	if store.failedCount() != 1 {
		t.Fatalf("failed states = %d; want 1", store.failedCount())
	}
	assertDirectoryEmpty(t, filepath.Join(root, TempDirectoryName))
	assertDirectoryEmpty(t, filepath.Join(root, StagedDirectoryName))
}

func assertDirectoryEmpty(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", directory, err)
	}
	if len(entries) != 0 {
		t.Fatalf("directory %s contains %v; want empty", directory, entryNames(entries))
	}
}

func entryNames(entries []os.DirEntry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func waitForSignal(t *testing.T, signal <-chan struct{}, failure string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(3 * time.Second):
		t.Fatal(failure)
	}
}

func assertPanickingStoreStopsService(t *testing.T, service *Service, panicValue interface{}, operation func()) {
	t.Helper()
	recovered, panicked := capturePanic(operation)
	if !panicked {
		t.Fatal("store panic was swallowed")
	}
	if panicValue != nil && recovered != panicValue {
		t.Fatalf("recovered panic = %v; want %v", recovered, panicValue)
	}
	if !service.transitionMu.TryLock() {
		t.Fatal("store panic left transition lock held")
	}
	unavailable := service.unavailable.Load()
	service.transitionMu.Unlock()
	if !unavailable {
		t.Fatal("store panic did not mark intake unavailable")
	}

	done := make(chan error, 1)
	go func() {
		payload := []byte("after panic")
		_, err := service.Upload(context.Background(), textRequest("owner-2", "after.txt", payload, bytes.NewReader(payload)))
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrUnsafeStorage) {
			t.Fatalf("Upload() after store panic error = %v; want ErrUnsafeStorage", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Upload() after store panic remained blocked")
	}
}

func capturePanic(operation func()) (value interface{}, panicked bool) {
	completed := false
	defer func() {
		value = recover()
		panicked = !completed
	}()
	operation()
	completed = true
	return nil, false
}

type fakeState struct {
	reservation      Reservation
	result           Result
	failure          Failure
	audit            AuditEvent
	status           string
	artifactExpected bool
	artifactIdentity string
	cleanupPending   bool
	resourceID       int64
}

type fakeStore struct {
	mu               sync.Mutex
	states           map[string]*fakeState
	reserveCalls     int
	expectCalls      int
	commitCalls      int
	failCalls        int
	reserveErr       error
	expectErr        error
	expectThenErr    bool
	commitErr        error
	commitAuditErr   error
	commitThenErr    bool
	bindErr          error
	bindThenErr      bool
	bindHook         func()
	panicMethod      string
	panicValue       interface{}
	failErr          error
	recoverErr       error
	commitHook       func()
	expectHook       func()
	confirmHook      func()
	restoreBindings  []RestoreArtifactBinding
	restorePending   map[string]RestoreArtifactBinding
	restoreCommitErr error
}

func (s *fakeStore) ExpectArtifact(_ context.Context, reservation Reservation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expectCalls++
	s.panicIf("ExpectArtifact")
	if s.expectHook != nil {
		s.expectHook()
	}
	state := s.states[reservation.StorageKey]
	if state == nil || state.status != "reserved" || !sameReservation(state.reservation, reservation) {
		return errors.New("not reserved")
	}
	if s.expectErr != nil {
		if s.expectThenErr {
			state.artifactExpected = true
		}
		return s.expectErr
	}
	state.artifactExpected = true
	return nil
}

func (s *fakeStore) BindArtifact(_ context.Context, binding ArtifactBinding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panicIf("BindArtifact")
	if s.bindHook != nil {
		s.bindHook()
	}
	state := s.states[binding.StorageKey]
	validPhase := state != nil && (state.status == "reserved" || state.status == "committed" || state.status == "failed" && state.artifactExpected && state.cleanupPending)
	if !validPhase || state.reservation.ArtifactID != binding.ArtifactID {
		return errors.New("artifact is not expected")
	}
	if state.artifactIdentity != "" && state.artifactIdentity != binding.Identity {
		return ErrUnsafeStorage
	}
	if s.bindErr != nil {
		if s.bindThenErr {
			state.artifactIdentity = binding.Identity
		}
		return s.bindErr
	}
	state.artifactIdentity = binding.Identity
	if state.status == "committed" {
		state.result.ArtifactIdentity = binding.Identity
	}
	return nil
}

func newFakeStore() *fakeStore {
	return &fakeStore{states: make(map[string]*fakeState), restorePending: make(map[string]RestoreArtifactBinding)}
}

func (s *fakeStore) addCommittedRestore(storageKey, artifactID, identity string, payload, checksum []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reservation := Reservation{StorageKey: storageKey, ArtifactID: artifactID, OwnerID: "owner-1", Principal: principal("owner-1"), OriginalFilename: "restored.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: int64(len(payload))}
	resourceID := int64(len(s.states) + 1)
	s.states[storageKey] = &fakeState{
		reservation: reservation, status: "committed", artifactExpected: true, artifactIdentity: identity, resourceID: resourceID,
		result: Result{StorageKey: storageKey, ArtifactIdentity: identity, OwnerID: reservation.OwnerID, Principal: reservation.Principal, OriginalFilename: reservation.OriginalFilename, MIME: reservation.DeclaredMIME, Size: int64(len(payload)), SHA256: hex.EncodeToString(checksum), Durability: DurabilityFileAndDirectorySynced},
		audit:  AuditEvent{Action: AuditCommitted, OwnerID: reservation.OwnerID, Principal: reservation.Principal, StorageKey: storageKey, Size: int64(len(payload)), SHA256: hex.EncodeToString(checksum)},
	}
}

func (s *fakeStore) ListRestoreArtifacts(_ context.Context, afterStorageKey string) ([]RestoreArtifactRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]string, 0, len(s.states))
	for key, state := range s.states {
		if key > afterStorageKey && state.status == "committed" && state.artifactExpected {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	records := make([]RestoreArtifactRecord, 0, len(keys))
	for _, key := range keys {
		state := s.states[key]
		records = append(records, RestoreArtifactRecord{ResourceID: state.resourceID, OwnerID: 1, StorageKey: key, ArtifactID: state.reservation.ArtifactID, PriorIdentity: state.artifactIdentity, Size: state.result.Size, SHA256: state.result.SHA256})
		if len(records) == RecoveryBatchSize {
			break
		}
	}
	return records, nil
}

func (s *fakeStore) LookupRestoreArtifact(_ context.Context, storageKey string) (RestoreArtifactRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[storageKey]
	if state == nil || state.status != "committed" || !state.artifactExpected {
		return RestoreArtifactRecord{}, false, nil
	}
	return RestoreArtifactRecord{ResourceID: state.resourceID, OwnerID: 1, StorageKey: storageKey, ArtifactID: state.reservation.ArtifactID, PriorIdentity: state.artifactIdentity, Size: state.result.Size, SHA256: state.result.SHA256}, true, nil
}

func (s *fakeStore) PrepareRestoreArtifact(_ context.Context, binding RestoreArtifactBinding) (RestoreArtifactBinding, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[binding.StorageKey]
	if state == nil || state.status != "committed" || state.resourceID != binding.ResourceID || binding.OwnerID != 1 || state.reservation.ArtifactID != binding.ArtifactID || state.artifactIdentity != binding.PriorIdentity || state.result.Size != binding.Size || state.result.SHA256 != binding.SHA256 {
		return RestoreArtifactBinding{}, false, ErrUnsafeStorage
	}
	if pending, found := s.restorePending[binding.StorageKey]; found {
		if pending.RestoreArtifactRecord != binding.RestoreArtifactRecord || pending.NewIdentity != binding.NewIdentity || !pending.MarkerRestored && binding.MarkerRestored {
			return RestoreArtifactBinding{}, false, ErrUnsafeStorage
		}
		return pending, true, nil
	}
	if binding.PriorIdentity == binding.NewIdentity && !binding.MarkerRestored {
		return binding, false, nil
	}
	binding.PrepareEventID = int64(len(s.restoreBindings) + len(s.restorePending) + 1)
	s.restorePending[binding.StorageKey] = binding
	return binding, true, nil
}

func (s *fakeStore) CommitRestoreArtifact(_ context.Context, binding RestoreArtifactBinding) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[binding.StorageKey]
	pending, found := s.restorePending[binding.StorageKey]
	if state == nil || !found || pending != binding || binding.PrepareEventID <= 0 || state.status != "committed" || state.resourceID != binding.ResourceID || binding.OwnerID != 1 || state.reservation.ArtifactID != binding.ArtifactID || state.artifactIdentity != binding.PriorIdentity || state.result.Size != binding.Size || state.result.SHA256 != binding.SHA256 {
		return ErrUnsafeStorage
	}
	if s.restoreCommitErr != nil {
		return s.restoreCommitErr
	}
	state.artifactIdentity = binding.NewIdentity
	state.result.ArtifactIdentity = binding.NewIdentity
	delete(s.restorePending, binding.StorageKey)
	s.restoreBindings = append(s.restoreBindings, binding)
	return nil
}

func (s *fakeStore) Reserve(_ context.Context, reservation Reservation, audit AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reserveCalls++
	s.panicIf("Reserve")
	if s.reserveErr != nil {
		return s.reserveErr
	}
	if _, exists := s.states[reservation.StorageKey]; exists {
		return ErrKeyConflict
	}
	s.states[reservation.StorageKey] = &fakeState{reservation: reservation, audit: audit, status: "reserved", resourceID: int64(s.reserveCalls)}
	return nil
}

func (s *fakeStore) CommitWithAudit(_ context.Context, result Result, audit AuditEvent) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commitCalls++
	s.panicIf("CommitWithAudit")
	if s.commitHook != nil {
		s.commitHook()
	}
	state, exists := s.states[result.StorageKey]
	if !exists {
		return 0, errors.New("not reserved")
	}
	if result.ResourceID > 0 && result.ResourceID != state.resourceID {
		return 0, errors.New("resource identity changed")
	}
	result.ResourceID = state.resourceID
	if state.status == "committed" && sameResult(state.result, result) && state.audit == audit {
		return state.resourceID, nil
	}
	if state.status != "reserved" || !state.artifactExpected {
		return 0, errors.New("not reserved")
	}
	if state.artifactIdentity == "" || state.artifactIdentity != result.ArtifactIdentity {
		return 0, errors.New("artifact identity changed")
	}
	if s.commitAuditErr != nil {
		return 0, fmt.Errorf("%w: audit insert: %v", ErrCommitAborted, s.commitAuditErr)
	}
	if s.commitErr != nil {
		if s.commitThenErr {
			state.result = result
			state.audit = audit
			state.status = "committed"
			return state.resourceID, s.commitErr
		}
		return 0, s.commitErr
	}
	state.result = result
	state.audit = audit
	state.status = "committed"
	state.artifactIdentity = result.ArtifactIdentity
	return state.resourceID, nil
}

func (s *fakeStore) Fail(_ context.Context, failure Failure, audit AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failCalls++
	s.panicIf("Fail")
	if s.failErr != nil {
		return s.failErr
	}
	state, exists := s.states[failure.StorageKey]
	if !exists {
		return errors.New("missing reservation")
	}
	if state.status == "failed" && sameFailure(state.failure, failure) && state.artifactIdentity == failure.ArtifactIdentity && state.artifactExpected == failure.CleanupPending && state.audit == audit {
		return nil
	}
	if state.status != "reserved" || state.artifactExpected != failure.ArtifactExpected || state.artifactIdentity != failure.ArtifactIdentity || failure.CleanupPending && !failure.ArtifactExpected {
		return errors.New("reservation phase changed")
	}
	state.status = "failed"
	state.failure = failure
	state.artifactExpected = failure.CleanupPending
	state.cleanupPending = failure.CleanupPending
	state.result = Result{}
	state.audit = audit
	return nil
}

func sameFailure(left, right Failure) bool {
	return left.StorageKey == right.StorageKey && left.OwnerID == right.OwnerID && left.Reason == right.Reason &&
		left.ArtifactExpected == right.ArtifactExpected && left.ArtifactIdentity == right.ArtifactIdentity && left.CleanupPending == right.CleanupPending &&
		left.Principal != nil && right.Principal != nil && left.Principal.OwnerID() == right.Principal.OwnerID() &&
		left.Principal.AuthMethod() == right.Principal.AuthMethod() && left.Principal.RequestSource() == right.Principal.RequestSource() &&
		sameMetadata(left.Metadata, right.Metadata)
}

func sameMetadata(left, right Metadata) bool {
	return reflect.DeepEqual(left, right)
}

func sameReservation(left, right Reservation) bool {
	return reflect.DeepEqual(left, right)
}

func sameResult(left, right Result) bool {
	return reflect.DeepEqual(left, right)
}

func (s *fakeStore) ListRecovery(_ context.Context, query RecoveryQuery) ([]RecoveryRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panicIf("ListRecovery")
	keys := make([]string, 0, len(s.states))
	for key := range s.states {
		if key > query.AfterStorageKey {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	records := make([]RecoveryRecord, 0, len(keys))
	for _, key := range keys {
		state := s.states[key]
		if state.status != "reserved" && !(query.IncludeStaged && state.status == "committed") && !(state.status == "failed" && state.artifactExpected) {
			continue
		}
		record := RecoveryRecord{StorageKey: key, ArtifactID: state.reservation.ArtifactID, OwnerID: state.reservation.OwnerID, OriginalFilename: state.reservation.OriginalFilename, DeclaredMIME: state.reservation.DeclaredMIME, ExpectedSize: state.reservation.ExpectedSize, Status: "reserved", ArtifactExpected: state.artifactExpected, ArtifactIdentity: state.artifactIdentity, Metadata: cloneMetadata(state.reservation.Metadata)}
		if state.status == "committed" {
			record.Status = "staged"
			record.ReceivedSize = state.result.Size
			record.SHA256 = state.result.SHA256
			record.ArtifactIdentity = state.artifactIdentity
		}
		if state.status == "failed" {
			record.Status = "failed"
			record.CleanupPending = state.cleanupPending
		}
		records = append(records, record)
		if len(records) == RecoveryBatchSize {
			break
		}
	}
	return records, nil
}

func (s *fakeStore) LookupRecovery(_ context.Context, key string) (RecoveryRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panicIf("LookupRecovery")
	state := s.states[key]
	if state == nil || (state.status != "reserved" && state.status != "committed" && !(state.status == "failed" && state.artifactExpected)) {
		return RecoveryRecord{}, false, nil
	}
	record := RecoveryRecord{StorageKey: key, ArtifactID: state.reservation.ArtifactID, OwnerID: state.reservation.OwnerID, OriginalFilename: state.reservation.OriginalFilename, DeclaredMIME: state.reservation.DeclaredMIME, ExpectedSize: state.reservation.ExpectedSize, Status: "reserved", ArtifactExpected: state.artifactExpected, ArtifactIdentity: state.artifactIdentity, Metadata: cloneMetadata(state.reservation.Metadata)}
	if state.status == "committed" {
		record.Status = "staged"
		record.ReceivedSize = state.result.Size
		record.SHA256 = state.result.SHA256
		record.ArtifactIdentity = state.artifactIdentity
	}
	if state.status == "failed" {
		record.Status = "failed"
		record.CleanupPending = state.cleanupPending
	}
	return record, true, nil
}

func (s *fakeStore) ConfirmCommit(_ context.Context, result Result) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panicIf("ConfirmCommit")
	if s.confirmHook != nil {
		s.confirmHook()
	}
	if s.recoverErr != nil {
		return s.recoverErr
	}
	state := s.states[result.StorageKey]
	if state != nil && state.status == "committed" && sameResult(state.result, result) && state.audit.Action == AuditCommitted {
		return nil
	}
	return errors.New("commit not confirmed")
}

func (s *fakeStore) RollbackRecovery(_ context.Context, record RecoveryRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panicIf("RollbackRecovery")
	if s.recoverErr != nil {
		return s.recoverErr
	}
	state := s.states[record.StorageKey]
	if state == nil {
		return errors.New("missing reservation")
	}
	if state.artifactIdentity != record.ArtifactIdentity {
		return errors.New("reservation phase changed")
	}
	if state.status == "failed" {
		if !state.artifactExpected {
			return nil
		}
		if record.Status == "reserved" && record.ArtifactExpected && record.CleanupPending {
			return nil
		}
		if !state.cleanupPending || record.Status != "failed" || !record.ArtifactExpected || !record.CleanupPending {
			return errors.New("cleanup is not pending")
		}
		state.artifactExpected = false
		state.cleanupPending = false
		return nil
	}
	if state.status != "reserved" {
		return errors.New("reservation phase changed")
	}
	if state.artifactExpected != record.ArtifactExpected {
		return errors.New("reservation phase changed")
	}
	state.status = "failed"
	state.artifactExpected = record.CleanupPending
	state.cleanupPending = record.CleanupPending
	state.result = Result{}
	state.audit = AuditEvent{Action: AuditFailed, OwnerID: record.OwnerID, StorageKey: record.StorageKey}
	return nil
}

func (s *fakeStore) panicIf(method string) {
	if s.panicMethod == method {
		panic(s.panicValue)
	}
}

func (s *fakeStore) reservedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, state := range s.states {
		if state.status == "reserved" {
			count++
		}
	}
	return count
}

func (s *fakeStore) failedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, state := range s.states {
		if state.status == "failed" {
			count++
		}
	}
	return count
}

func (s *fakeStore) reservation(key string) Reservation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.states[key].reservation
}

func (s *fakeStore) committed(key string) Result {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.states[key].result
}

func (s *fakeStore) committedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, state := range s.states {
		if state.status == "committed" {
			count++
		}
	}
	return count
}

func (s *fakeStore) atomicAuditCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, state := range s.states {
		if state.audit.Action == AuditCommitted {
			count++
		}
	}
	return count
}

func (s *fakeStore) commitAudit(key string) AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.states[key].audit
}

func (s *fakeStore) reservations() []Reservation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reservationsLocked()
}

func (s *fakeStore) reservationsLocked() []Reservation {
	reservations := make([]Reservation, 0)
	for _, state := range s.states {
		if state.status == "reserved" {
			reservations = append(reservations, state.reservation)
		}
	}
	return reservations
}

func (s *fakeStore) failedReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, state := range s.states {
		if state.status == "failed" {
			return state.audit.Reason
		}
	}
	return ""
}

func (s *fakeStore) hasCommitAudit(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[key]
	return state != nil && state.status == "committed" && state.audit.Action == AuditCommitted && state.audit.StorageKey == key
}

type fakeAudit struct {
	mu     sync.Mutex
	events []AuditEvent
	err    error
}

func newFakeAudit() *fakeAudit {
	return &fakeAudit{}
}

func (a *fakeAudit) Record(_ context.Context, event AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil {
		return a.err
	}
	a.events = append(a.events, event)
	return nil
}

func (a *fakeAudit) hasAction(action AuditAction) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, event := range a.events {
		if event.Action == action {
			return true
		}
	}
	return false
}

func (a *fakeAudit) actions() []AuditAction {
	a.mu.Lock()
	defer a.mu.Unlock()
	actions := make([]AuditAction, len(a.events))
	for i, event := range a.events {
		actions[i] = event.Action
	}
	return actions
}

type sequenceReader struct {
	next byte
}

type scriptedParserClock struct {
	mu        sync.Mutex
	current   time.Duration
	durations []time.Duration
	calls     int
}

type manualParserClock struct {
	mu      sync.Mutex
	current time.Duration
}

func (c *manualParserClock) Advance(elapsed time.Duration) {
	c.mu.Lock()
	c.current += elapsed
	c.mu.Unlock()
}

func (c *manualParserClock) Elapsed() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current
}

func (c *manualParserClock) Now() time.Time {
	return time.Unix(0, 0).Add(c.Elapsed())
}

type advancingReader struct {
	reader  io.Reader
	clock   *manualParserClock
	advance time.Duration
}

func (r *advancingReader) Read(buffer []byte) (int, error) {
	r.clock.Advance(r.advance)
	return r.reader.Read(buffer)
}

func (c *scriptedParserClock) Elapsed() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	value := c.current
	if c.calls%2 == 1 {
		index := c.calls / 2
		if index < len(c.durations) {
			c.current += c.durations[index]
		}
		value = c.current
	}
	c.calls++
	return value
}

func (c *scriptedParserClock) Now() time.Time {
	return time.Unix(0, 0).Add(c.Elapsed())
}

type failAfterWriter struct {
	writer    io.Writer
	remaining int
	err       error
}

func (w *failAfterWriter) Write(data []byte) (int, error) {
	if w.remaining <= 0 {
		return 0, w.err
	}
	if len(data) <= w.remaining {
		written, err := w.writer.Write(data)
		w.remaining -= written
		return written, err
	}
	written, err := w.writer.Write(data[:w.remaining])
	w.remaining -= written
	if err != nil {
		return written, err
	}
	return written, w.err
}

func (r *sequenceReader) Read(buffer []byte) (int, error) {
	for i := range buffer {
		buffer[i] = r.next
	}
	r.next++
	return len(buffer), nil
}

type boundedReader struct {
	reader            io.Reader
	maximum           int
	store             *fakeStore
	maximumSeen       int
	calls             int
	readBeforeReserve bool
}

func (r *boundedReader) Read(buffer []byte) (int, error) {
	if r.store.reservedCount() == 0 {
		r.readBeforeReserve = true
	}
	if len(buffer) > r.maximum {
		return 0, fmt.Errorf("read buffer %d exceeds %d", len(buffer), r.maximum)
	}
	if len(buffer) > r.maximumSeen {
		r.maximumSeen = len(buffer)
	}
	r.calls++
	return r.reader.Read(buffer)
}

type gatedReader struct {
	reader    io.Reader
	entered   chan<- struct{}
	release   <-chan struct{}
	announced bool
}

type smallChunkReader struct {
	reader  io.Reader
	maximum int
}

func (r *smallChunkReader) Read(buffer []byte) (int, error) {
	if len(buffer) > r.maximum {
		buffer = buffer[:r.maximum]
	}
	return r.reader.Read(buffer)
}

func (r *gatedReader) Read(buffer []byte) (int, error) {
	if !r.announced {
		r.announced = true
		r.entered <- struct{}{}
		<-r.release
	}
	return r.reader.Read(buffer)
}

type panicReader struct{}

func (panicReader) Read([]byte) (int, error) {
	panic("payload reader must not be called")
}

type valuePanicReader struct{ value interface{} }

func (r valuePanicReader) Read([]byte) (int, error) {
	panic(r.value)
}

type testPrincipal struct {
	owner  string
	method string
	source string
}

func principal(owner string) Principal {
	return testPrincipal{owner: owner, method: "session", source: "test-request"}
}

func (p testPrincipal) OwnerID() string       { return p.owner }
func (p testPrincipal) AuthMethod() string    { return p.method }
func (p testPrincipal) RequestSource() string { return p.source }

var (
	_ Store           = (*fakeStore)(nil)
	_ Audit           = (*fakeAudit)(nil)
	_ io.Reader       = (*sequenceReader)(nil)
	_ CapacityChecker = CapacityCheckerFunc(nil)
)
