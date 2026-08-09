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
	if !filepath.IsAbs(path) || maximum < 1 {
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
	if err := unix.Fstat(fd, &before); err != nil || !safeLinuxSecretFile(before, uint32(os.Geteuid()), maximum) {
		return nil, errInvalidSecretFile
	}
	contents, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(contents)) > maximum {
		eraseBytes(contents)
		return nil, errInvalidSecretFile
	}
	var after unix.Stat_t
	if err := unix.Fstat(fd, &after); err != nil || !sameLinuxSecretFile(before, after) {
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

func safeLinuxSecretFile(stat unix.Stat_t, serviceUID uint32, maximum int64) bool {
	permissions := stat.Mode & 07777
	return stat.Mode&unix.S_IFMT == unix.S_IFREG &&
		(stat.Uid == 0 || stat.Uid == serviceUID) &&
		(permissions == 0400 || permissions == 0440) &&
		stat.Nlink == 1 && stat.Size > 0 && stat.Size <= maximum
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
