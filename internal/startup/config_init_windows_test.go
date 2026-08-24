//go:build windows

package startup

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestWindowsConfigInitializationFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gfp.yaml")
	if err := InitializeConfigFile(path); !errors.Is(err, ErrInvalidStartupConfig) {
		t.Fatalf("InitializeConfigFile() error = %v, want fail-closed", err)
	}
}
