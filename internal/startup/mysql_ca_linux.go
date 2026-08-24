//go:build linux

package startup

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func readMySQLCAFile(path string, maximum int64) ([]byte, error) {
	serviceUID := uint32(os.Geteuid())
	serviceGID := uint32(os.Getegid())
	for current := filepath.Dir(path); ; current = filepath.Dir(current) {
		fd, err := unix.Open(current, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return nil, fmt.Errorf("unsafe MySQL CA ancestor")
		}
		var ancestor unix.Stat_t
		statErr := unix.Fstat(fd, &ancestor)
		acl := hasLinuxPOSIXACL(fd)
		_ = unix.Close(fd)
		if statErr != nil || acl || !safeLinuxMySQLCAAncestor(ancestor, serviceUID, serviceGID) {
			return nil, fmt.Errorf("unsafe MySQL CA ancestor")
		}
		next := filepath.Dir(current)
		if next == current {
			break
		}
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK),
		Resolve: unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, path, how)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()

	var before unix.Stat_t
	if err := unix.Fstat(fd, &before); err != nil || !safeLinuxMySQLCA(before, serviceUID, serviceGID, maximum) || hasLinuxPOSIXACL(fd) {
		return nil, fmt.Errorf("unsafe MySQL CA file")
	}
	contents, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(contents)) > maximum {
		return nil, fmt.Errorf("read MySQL CA file")
	}
	var after unix.Stat_t
	if err := unix.Fstat(fd, &after); err != nil || !sameLinuxMySQLCA(before, after) || hasLinuxPOSIXACL(fd) {
		return nil, fmt.Errorf("MySQL CA file changed while reading")
	}
	return contents, nil
}

func safeLinuxMySQLCAAncestor(stat unix.Stat_t, serviceUID, serviceGID uint32) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == serviceUID && stat.Gid == serviceGID
	stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
	return stat.Mode&unix.S_IFMT == unix.S_IFDIR &&
		ownerOK && (stat.Mode&0022 == 0 || stickyRoot)
}

func safeLinuxMySQLCA(stat unix.Stat_t, serviceUID, serviceGID uint32, maximum int64) bool {
	ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == serviceUID && stat.Gid == serviceGID
	mode := stat.Mode & 07777
	return stat.Mode&unix.S_IFMT == unix.S_IFREG &&
		ownerOK && (mode == 0444 || mode == 0400) && stat.Nlink == 1 &&
		stat.Size > 0 && stat.Size <= maximum
}

func sameLinuxMySQLCA(before, after unix.Stat_t) bool {
	return before.Dev == after.Dev && before.Ino == after.Ino && before.Mode == after.Mode &&
		before.Uid == after.Uid && before.Gid == after.Gid && before.Nlink == after.Nlink &&
		before.Size == after.Size && before.Mtim == after.Mtim && before.Ctim == after.Ctim
}
