//go:build !linux

package backupartifact

import (
	"context"
	"errors"
	"testing"
)

func TestReferenceBackendIsFailClosedOffLinux(t *testing.T) {
	if _, err := InitReferenceBackend("relative", testBackendID); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("init error = %v", err)
	}
	if _, err := OpenReferenceBackend("relative"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("open error = %v", err)
	}
	if err := ProbeReferenceBackendUnknown("relative"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("probe error = %v", err)
	}
	if _, err := ReconcileReferenceCommit(context.Background(), "relative", nil, nil, nil); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("reconcile error = %v", err)
	}
}
