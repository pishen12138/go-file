//go:build linux

package intake

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newPurgeArtifact(t *testing.T) (*Service, string, BlobDescriptor, []byte) {
	t.Helper()
	store := newFakeStore()
	service, root, _ := newTestService(t, store, goodCapacity(), Options{})
	payload := []byte("exact purge payload")
	result, err := service.Upload(context.Background(), textRequest("owner-1", "purge.txt", payload, bytes.NewReader(payload)))
	if err != nil {
		t.Fatal(err)
	}
	return service, root, descriptorForResult(store, result), payload
}

func TestLinuxPurgeVerifiedBlobDurableAndAbsent(t *testing.T) {
	for _, quarantined := range []bool{false, true} {
		t.Run(map[bool]string{false: "canonical", true: "quarantined"}[quarantined], func(t *testing.T) {
			service, root, descriptor, _ := newPurgeArtifact(t)
			canonical := filepath.Join(root, StagedDirectoryName, descriptor.StorageKey)
			removing := canonical + removalSuffix
			if quarantined {
				if err := os.Rename(canonical, removing); err != nil {
					t.Fatal(err)
				}
			}
			if outcome, err := service.PurgeVerifiedBlob(context.Background(), descriptor); outcome != PurgeDurablyRemoved || err != nil {
				t.Fatalf("PurgeVerifiedBlob() = %v, %v", outcome, err)
			}
			for _, path := range []string{canonical, removing} {
				if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("purged entry %s: %v", path, err)
				}
			}
			if outcome, err := service.PurgeVerifiedBlob(context.Background(), descriptor); outcome != PurgeAlreadyAbsent || err != nil {
				t.Fatalf("repeat purge = %v, %v", outcome, err)
			}
		})
	}
}

func TestLinuxPurgeVerifiedBlobRejectsDescriptorMismatch(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*BlobDescriptor)
	}{
		{"marker", func(d *BlobDescriptor) { d.ArtifactID = strings.Repeat("f", keyBytes*2) }},
		{"native identity", func(d *BlobDescriptor) { d.ArtifactIdentity = strings.Repeat("f", 48) }},
		{"size", func(d *BlobDescriptor) { d.Size++ }},
		{"checksum", func(d *BlobDescriptor) { d.SHA256 = strings.Repeat("f", 64) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, root, descriptor, payload := newPurgeArtifact(t)
			path := filepath.Join(root, StagedDirectoryName, descriptor.StorageKey)
			test.change(&descriptor)
			if outcome, err := service.PurgeVerifiedBlob(context.Background(), descriptor); outcome != PurgeNotRemoved || err == nil {
				t.Fatalf("mismatched purge = %v, %v", outcome, err)
			}
			if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, payload) {
				t.Fatalf("mismatched purge changed object: %q, %v", got, err)
			}
		})
	}
}

func TestLinuxPurgeVerifiedBlobRejectsBothNames(t *testing.T) {
	service, root, descriptor, payload := newPurgeArtifact(t)
	path := filepath.Join(root, StagedDirectoryName, descriptor.StorageKey)
	if err := os.WriteFile(path+removalSuffix, []byte("collision"), 0600); err != nil {
		t.Fatal(err)
	}
	if outcome, err := service.PurgeVerifiedBlob(context.Background(), descriptor); outcome != PurgeNotRemoved || !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("collision purge = %v, %v", outcome, err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("collision changed canonical: %q, %v", got, err)
	}
	if got, err := os.ReadFile(path + removalSuffix); err != nil || string(got) != "collision" {
		t.Fatalf("collision changed quarantine: %q, %v", got, err)
	}
}

func TestLinuxPurgeVerifiedBlobRevalidatesAfterRemoveHook(t *testing.T) {
	service, root, descriptor, payload := newPurgeArtifact(t)
	path := filepath.Join(root, StagedDirectoryName, descriptor.StorageKey)
	service.stagedStorage.beforeRemove = func() {
		if err := os.WriteFile(path, bytes.Repeat([]byte("x"), len(payload)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if outcome, err := service.PurgeVerifiedBlob(context.Background(), descriptor); outcome != PurgeNotRemoved || !errors.Is(err, ErrVerification) {
		t.Fatalf("mutated purge = %v, %v", outcome, err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("mutated entry was removed: %v", err)
	}
}

func TestLinuxPurgeVerifiedBlobRejectsReplacementAfterRemoveHook(t *testing.T) {
	service, root, descriptor, payload := newPurgeArtifact(t)
	path := filepath.Join(root, StagedDirectoryName, descriptor.StorageKey)
	moved := path + ".moved"
	service.stagedStorage.beforeRemove = func() {
		if err := os.Rename(path, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if outcome, err := service.PurgeVerifiedBlob(context.Background(), descriptor); outcome != PurgeNotRemoved || !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("replacement purge = %v, %v", outcome, err)
	}
	if got, err := os.ReadFile(moved); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("replacement purge changed verified object: %q, %v", got, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "replacement" {
		t.Fatalf("replacement purge changed replacement: %q, %v", got, err)
	}
}

func TestLinuxPurgeVerifiedBlobCancellationBeforeMutation(t *testing.T) {
	service, root, descriptor, payload := newPurgeArtifact(t)
	ctx, cancel := context.WithCancel(context.Background())
	service.stagedStorage.beforeRemove = cancel
	if outcome, err := service.PurgeVerifiedBlob(ctx, descriptor); outcome != PurgeNotRemoved || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled purge = %v, %v", outcome, err)
	}
	path := filepath.Join(root, StagedDirectoryName, descriptor.StorageKey)
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("canceled purge changed object: %q, %v", got, err)
	}
}

func TestLinuxPurgeVerifiedBlobUnknownOnQuarantineRace(t *testing.T) {
	service, root, descriptor, payload := newPurgeArtifact(t)
	path := filepath.Join(root, StagedDirectoryName, descriptor.StorageKey)
	service.stagedStorage.beforeRemove = func() {
		if err := os.WriteFile(path+removalSuffix, []byte("conflict"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if outcome, err := service.PurgeVerifiedBlob(context.Background(), descriptor); outcome != PurgeUnknown || err == nil {
		t.Fatalf("racing quarantine purge = %v, %v", outcome, err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("racing quarantine changed canonical: %q, %v", got, err)
	}
}

func TestLinuxPurgeVerifiedBlobWaitsForOpenReader(t *testing.T) {
	service, root, descriptor, _ := newPurgeArtifact(t)
	blob, err := service.OpenVerifiedBlob(context.Background(), descriptor)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	started := make(chan struct{})
	go func() {
		close(started)
		outcome, err := service.PurgeVerifiedBlob(context.Background(), descriptor)
		if outcome != PurgeDurablyRemoved || err != nil {
			result <- errors.New("purge did not durably remove blob")
			return
		}
		result <- nil
	}()
	<-started
	select {
	case err := <-result:
		t.Fatalf("purge completed before reader closed: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if _, err := os.Lstat(filepath.Join(root, StagedDirectoryName, descriptor.StorageKey)); err != nil {
		t.Fatalf("purge changed entry while reader open: %v", err)
	}
	if err := blob.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("purge did not resume after reader closed")
	}
}
