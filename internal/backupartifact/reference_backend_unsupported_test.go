//go:build !linux

package backupartifact

import (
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
}
