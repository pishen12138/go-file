//go:build !linux && !windows

package intake

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestUnsupportedPlatformNewFailsWithoutFilesystemMutation(t *testing.T) {
	root := filepath.Join(t.TempDir(), "intake")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	service, err := New(root, unsupportedStore{}, unsupportedCapacity{}, unsupportedAudit{}, &unsupportedReader{}, Options{})
	if service != nil || !errors.Is(err, ErrUnsafeStorage) || !errors.Is(err, errUnsupportedPlatform) {
		t.Fatalf("New() = %v, %v; want fail-closed unsupported platform", service, err)
	}
	entries, readErr := os.ReadDir(root)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("unsupported New mutated root: entries=%v error=%v", entries, readErr)
	}
}

type unsupportedStore struct{}

func (unsupportedStore) Reserve(context.Context, Reservation, AuditEvent) error    { return nil }
func (unsupportedStore) ExpectArtifact(context.Context, Reservation) error         { return nil }
func (unsupportedStore) BindArtifact(context.Context, ArtifactBinding) error       { return nil }
func (unsupportedStore) CommitWithAudit(context.Context, Result, AuditEvent) error { return nil }
func (unsupportedStore) Fail(context.Context, Failure, AuditEvent) error           { return nil }
func (unsupportedStore) ListRecovery(context.Context, RecoveryQuery) ([]RecoveryRecord, error) {
	return nil, nil
}
func (unsupportedStore) LookupRecovery(context.Context, string) (RecoveryRecord, bool, error) {
	return RecoveryRecord{}, false, nil
}
func (unsupportedStore) ConfirmCommit(context.Context, Result) error            { return nil }
func (unsupportedStore) RollbackRecovery(context.Context, RecoveryRecord) error { return nil }

type unsupportedCapacity struct{}

func (unsupportedCapacity) Capacity(context.Context, string, string) (Capacity, error) {
	return Capacity{}, nil
}

type unsupportedAudit struct{}

func (unsupportedAudit) Record(context.Context, AuditEvent) error { return nil }

type unsupportedReader struct{}

func (*unsupportedReader) Read([]byte) (int, error) { return 0, io.EOF }
