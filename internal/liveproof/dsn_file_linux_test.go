//go:build mysql84integration && linux

package liveproof

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

const maximumLiveProofDSNBytes = 4096

func readLiveProofDSN(path string) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", errors.New("GFP_MYSQL_DSN_FILE must be an absolute canonical path")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return "", errors.New("GFP_MYSQL_DSN_FILE must not contain symbolic links")
	}
	for directory := filepath.Dir(path); ; directory = filepath.Dir(directory) {
		var state unix.Stat_t
		if unix.Lstat(directory, &state) != nil || state.Mode&unix.S_IFMT != unix.S_IFDIR || state.Uid != 0 || state.Mode&0o022 != 0 {
			return "", errors.New("GFP_MYSQL_DSN_FILE ancestors must be root-owned directories not writable by group or other")
		}
		if directory == string(filepath.Separator) {
			break
		}
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return "", errors.New("could not open GFP_MYSQL_DSN_FILE")
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		_ = unix.Close(fd)
		return "", errors.New("could not inspect GFP_MYSQL_DSN_FILE")
	}
	defer file.Close()
	var state unix.Stat_t
	if unix.Fstat(fd, &state) != nil || state.Mode&unix.S_IFMT != unix.S_IFREG || state.Uid != 0 || state.Nlink != 1 || state.Mode&0o7777 != 0o400 {
		return "", errors.New("GFP_MYSQL_DSN_FILE must be a root-owned mode 0400 regular file without additional hard links")
	}
	contents, err := io.ReadAll(io.LimitReader(file, maximumLiveProofDSNBytes+1))
	if err != nil || len(contents) == 0 || len(contents) > maximumLiveProofDSNBytes || bytes.IndexAny(contents, "\x00\r\n") >= 0 {
		return "", errors.New("GFP_MYSQL_DSN_FILE content is invalid")
	}
	return string(contents), nil
}

func TestReadLiveProofDSN(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("the formal DSN-file contract requires root ownership")
	}
	root, err := os.MkdirTemp("/root", "gfp-liveproof-dsn-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "app.dsn")
	const value = "gfp_app:synthetic-password@tcp(127.0.0.1:3306)/gfp_evidence?tls=true"
	if err := os.WriteFile(path, []byte(value), 0o400); err != nil {
		t.Fatal(err)
	}
	if got, err := readLiveProofDSN(path); err != nil || got != value {
		t.Fatalf("readLiveProofDSN() = %q, %v", got, err)
	}

	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLiveProofDSN(path); err == nil {
		t.Fatal("readLiveProofDSN accepted mode 0600")
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "app-link.dsn")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readLiveProofDSN(link); err == nil {
		t.Fatal("readLiveProofDSN accepted a symbolic link")
	}
	if err := os.WriteFile(path, []byte(value+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	if _, err := readLiveProofDSN(path); err == nil {
		t.Fatal("readLiveProofDSN accepted a newline")
	}
}
