//go:build linux

package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go-file/internal/backupartifact"
	"golang.org/x/sys/unix"
)

func platformSupported() bool {
	return true
}

func readLimitedRegularWithPolicy(path string, limit int64, secret bool) ([]byte, error) {
	parentFD, name, err := openSafeParent(path)
	if err != nil || limit < 1 {
		return nil, backupartifact.ErrUnsafePath
	}
	defer unix.Close(parentFD)
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(parentFD, name, how)
	if err != nil {
		return nil, backupartifact.ErrUnsafePath
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	var before unix.Stat_t
	if err := unix.Fstat(fd, &before); err != nil || !safeOpenedFile(before, limit, secret) || hasPOSIXACL(fd) {
		return nil, backupartifact.ErrUnsafePath
	}
	contents, err := io.ReadAll(io.LimitReader(file, limit+1))
	var after unix.Stat_t
	if err != nil || len(contents) == 0 || int64(len(contents)) > limit || unix.Fstat(fd, &after) != nil || !sameFile(before, after) || hasPOSIXACL(fd) {
		return nil, backupartifact.ErrUnsafePath
	}
	return contents, nil
}

func writeCreateOnly(path string, data []byte) error {
	parentFD, name, err := openSafeParent(path)
	if err != nil || len(data) == 0 {
		return backupartifact.ErrUnsafePath
	}
	defer unix.Close(parentFD)
	fd, err := unix.Openat(parentFD, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0o600)
	if errors.Is(err, unix.EEXIST) {
		return backupartifact.ErrArtifactExists
	}
	if err != nil {
		return backupartifact.ErrUnsafePath
	}
	file := os.NewFile(uintptr(fd), path)
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = unix.Unlinkat(parentFD, name, 0)
		}
	}()
	if err := unix.Fchmod(fd, 0o600); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := unix.Fsync(parentFD); err != nil {
		return err
	}
	ok = true
	return nil
}

func openSafeParent(path string) (int, string, error) {
	if !canonicalAbsolutePath(path) || !safeFileAncestors(path) {
		return -1, "", backupartifact.ErrUnsafePath
	}
	name := filepath.Base(path)
	if name == "." || name == ".." || strings.ContainsAny(name, `/\\\x00`) {
		return -1, "", backupartifact.ErrUnsafePath
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW),
		Resolve: unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	parentFD, err := unix.Openat2(unix.AT_FDCWD, filepath.Dir(path), how)
	if err != nil {
		return -1, "", backupartifact.ErrUnsafePath
	}
	var stat unix.Stat_t
	if err := unix.Fstat(parentFD, &stat); err != nil || !safeOpenedDirectory(stat) || hasPOSIXACL(parentFD) {
		unix.Close(parentFD)
		return -1, "", backupartifact.ErrUnsafePath
	}
	return parentFD, name, nil
}

func safeOpenedDirectory(stat unix.Stat_t) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
	stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
	return stat.Mode&unix.S_IFMT == unix.S_IFDIR && ownerOK && (stat.Mode&0o022 == 0 || stickyRoot)
}

func safeOpenedFile(stat unix.Stat_t, maximum int64, secret bool) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
	mode := stat.Mode & 0o7777
	modeOK := mode&0o022 == 0
	if secret {
		modeOK = mode == 0o400 || mode == 0o600
	}
	return stat.Mode&unix.S_IFMT == unix.S_IFREG && ownerOK && modeOK && stat.Nlink == 1 && stat.Size > 0 && stat.Size <= maximum
}

func safeFileAncestors(path string) bool {
	for current := filepath.Dir(path); ; current = filepath.Dir(current) {
		fd, err := unix.Open(current, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return false
		}
		var stat unix.Stat_t
		statErr := unix.Fstat(fd, &stat)
		acl := hasPOSIXACL(fd)
		_ = unix.Close(fd)
		ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
		stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
		if statErr != nil || acl || stat.Mode&unix.S_IFMT != unix.S_IFDIR || !ownerOK || stat.Mode&0o022 != 0 && !stickyRoot {
			return false
		}
		next := filepath.Dir(current)
		if next == current {
			return true
		}
	}
}

func hasPOSIXACL(fd int) bool {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		_, err := unix.Fgetxattr(fd, name, nil)
		if err == nil || !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) && !errors.Is(err, unix.EOPNOTSUPP) {
			return true
		}
	}
	return false
}

func sameFile(left, right unix.Stat_t) bool {
	return left.Dev == right.Dev && left.Ino == right.Ino && left.Mode == right.Mode && left.Uid == right.Uid && left.Gid == right.Gid &&
		left.Nlink == right.Nlink && left.Size == right.Size && left.Mtim == right.Mtim && left.Ctim == right.Ctim
}
