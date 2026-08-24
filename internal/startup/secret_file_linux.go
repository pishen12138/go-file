//go:build linux

package startup

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

var errInvalidSecretFile = errors.New("startup: secret file rejected")

func readSecretFile(path string, maximum int64) ([]byte, error) {
	contents, err := readStableLinuxFile(path, maximum, 0400, true)
	if err != nil {
		eraseBytes(contents)
		return nil, errInvalidSecretFile
	}
	contents, valid := normalizeSecretFileContents(contents)
	if !valid {
		eraseBytes(contents)
		return nil, errInvalidSecretFile
	}
	return contents, nil
}

func readStableLinuxFile(path string, maximum int64, mode uint32, protected bool) ([]byte, error) {
	return readStableLinuxFileWithHook(path, maximum, mode, protected, nil)
}

func readStableLinuxFileWithHook(path string, maximum int64, mode uint32, protected bool, afterOpen func()) ([]byte, error) {
	if !canonicalAbsolutePath(path) || maximum < 1 {
		return nil, errInvalidSecretFile
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK),
		Resolve: unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, path, how)
	if err != nil {
		return nil, errInvalidSecretFile
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	var before unix.Stat_t
	if err := unix.Fstat(fd, &before); err != nil || !safeLinuxOpenedFile(before, uint32(os.Geteuid()), uint32(os.Getegid()), maximum, mode, protected) || hasLinuxPOSIXACL(fd) || !safeLinuxFileAncestors(path) {
		return nil, errInvalidSecretFile
	}
	if afterOpen != nil {
		afterOpen()
	}
	contents, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(contents)) > maximum {
		eraseBytes(contents)
		return nil, errInvalidSecretFile
	}
	var after unix.Stat_t
	if err := unix.Fstat(fd, &after); err != nil || !sameLinuxSecretFile(before, after) || hasLinuxPOSIXACL(fd) {
		eraseBytes(contents)
		return nil, errInvalidSecretFile
	}
	return contents, nil
}

func safeLinuxFileAncestors(path string) bool {
	serviceUID := uint32(os.Geteuid())
	serviceGID := uint32(os.Getegid())
	for current := filepath.Dir(path); ; current = filepath.Dir(current) {
		fd, err := unix.Open(current, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return false
		}
		var stat unix.Stat_t
		statErr := unix.Fstat(fd, &stat)
		acl := hasLinuxPOSIXACL(fd)
		_ = unix.Close(fd)
		ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == serviceUID && stat.Gid == serviceGID
		stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
		if statErr != nil || acl || stat.Mode&unix.S_IFMT != unix.S_IFDIR || !ownerOK || stat.Mode&0022 != 0 && !stickyRoot {
			return false
		}
		next := filepath.Dir(current)
		if next == current {
			return true
		}
	}
}

func safeLinuxOpenedFile(stat unix.Stat_t, serviceUID, serviceGID uint32, maximum int64, mode uint32, protected bool) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == serviceUID && stat.Gid == serviceGID
	if !protected {
		ownerOK = true
	}
	actualMode := stat.Mode & 07777
	modeOK := actualMode == mode || !protected && mode == 0444 && actualMode == 0400
	return stat.Mode&unix.S_IFMT == unix.S_IFREG && ownerOK && modeOK &&
		stat.Nlink == 1 && stat.Size > 0 && stat.Size <= maximum
}

func hasLinuxPOSIXACL(fd int) bool {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		_, err := unix.Fgetxattr(fd, name, nil)
		if err == nil || !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) && !errors.Is(err, unix.EOPNOTSUPP) {
			return true
		}
	}
	return false
}

func sameLinuxSecretFile(before, after unix.Stat_t) bool {
	return before.Dev == after.Dev && before.Ino == after.Ino && before.Mode == after.Mode &&
		before.Uid == after.Uid && before.Gid == after.Gid && before.Nlink == after.Nlink &&
		before.Size == after.Size && before.Mtim == after.Mtim && before.Ctim == after.Ctim
}

func normalizeSecretFileContents(contents []byte) ([]byte, bool) {
	if len(contents) == 0 || bytes.IndexByte(contents, 0) >= 0 || bytes.IndexByte(contents, '\r') >= 0 {
		return contents, false
	}
	if contents[len(contents)-1] == '\n' {
		contents = contents[:len(contents)-1]
	}
	if len(contents) == 0 || bytes.IndexByte(contents, '\n') >= 0 {
		return contents, false
	}
	return contents, true
}
