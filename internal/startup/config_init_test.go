package startup

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInitializeConfigFileCreatesSafeNonServingSkeletonWithoutOverwrite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows production initialization is fail-closed")
	}
	path := filepath.Join(t.TempDir(), "gfp.yaml")
	initialize := func(path string) error { return initializeConfigFile(path, func(string) error { return nil }) }
	if err := initialize(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	unsafeMode := runtime.GOOS != "windows" && info.Mode().Perm()&0022 != 0
	if err != nil || !info.Mode().IsRegular() || unsafeMode {
		t.Fatalf("initialized configuration info = %#v, %v", info, err)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(contents)
	if !strings.Contains(text, "mode: direct-https") || !strings.Contains(text, "files.example.invalid") || strings.Contains(text, "bootstrap_secret:") || strings.Contains(text, "password:") {
		t.Fatalf("unsafe configuration template:\n%s", text)
	}
	if err := initialize(path); err == nil {
		t.Fatal("InitializeConfigFile() overwrote an existing file")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != text {
		t.Fatalf("existing configuration changed: %v", err)
	}
}

func TestInitializeConfigFileRejectsRelativePath(t *testing.T) {
	if err := InitializeConfigFile("gfp.yaml"); !errors.Is(err, ErrInvalidStartupConfig) {
		t.Fatalf("InitializeConfigFile(relative) error = %v", err)
	}
}
