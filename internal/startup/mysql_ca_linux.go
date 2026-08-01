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
	for current := filepath.Dir(path); ; current = filepath.Dir(current) {
		var ancestor unix.Stat_t
		if err := unix.Lstat(current, &ancestor); err != nil || !safeLinuxMySQLCAAncestor(ancestor, serviceUID) {
			return nil, fmt.Errorf("unsafe MySQL CA ancestor")
		}
		next := filepath.Dir(current)
		if next == current {
			break
		}
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()

	var before unix.Stat_t
	if err := unix.Fstat(fd, &before); err != nil || !safeLinuxMySQLCA(before, serviceUID, maximum) {
		return nil, fmt.Errorf("unsafe MySQL CA file")
	}
	contents, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(contents)) > maximum {
		return nil, fmt.Errorf("read MySQL CA file")
	}
	var after unix.Stat_t
	if err := unix.Fstat(fd, &after); err != nil || !sameLinuxMySQLCA(before, after) {
		return nil, fmt.Errorf("MySQL CA file changed while reading")
	}
	return contents, nil
}

func safeLinuxMySQLCAAncestor(stat unix.Stat_t, serviceUID uint32) bool {
	return stat.Mode&unix.S_IFMT == unix.S_IFDIR &&
		(stat.Uid == 0 || stat.Uid == serviceUID) &&
		(stat.Mode&0022 == 0 || stat.Mode&unix.S_ISVTX != 0)
}

func safeLinuxMySQLCA(stat unix.Stat_t, serviceUID uint32, maximum int64) bool {
	return stat.Mode&unix.S_IFMT == unix.S_IFREG &&
		(stat.Uid == 0 || stat.Uid == serviceUID) &&
		stat.Mode&0222 == 0 && stat.Nlink == 1 &&
		stat.Size > 0 && stat.Size <= maximum
}

func sameLinuxMySQLCA(before, after unix.Stat_t) bool {
	return before.Dev == after.Dev && before.Ino == after.Ino && before.Mode == after.Mode &&
		before.Uid == after.Uid && before.Gid == after.Gid && before.Nlink == after.Nlink &&
		before.Size == after.Size && before.Mtim == after.Mtim && before.Ctim == after.Ctim
}
