//go:build linux

package startup

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func validateConfigInitParent(path string) error {
	if os.Geteuid() != 0 {
		return ErrInvalidStartupConfig
	}
	for current := path; ; current = filepath.Dir(current) {
		fd, err := unix.Open(current, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return ErrInvalidStartupConfig
		}
		var stat unix.Stat_t
		statErr := unix.Fstat(fd, &stat)
		acl := hasLinuxPOSIXACL(fd)
		_ = unix.Close(fd)
		if statErr != nil || acl || stat.Mode&unix.S_IFMT != unix.S_IFDIR || stat.Uid != 0 || stat.Gid != 0 || stat.Mode&0022 != 0 {
			return ErrInvalidStartupConfig
		}
		next := filepath.Dir(current)
		if next == current {
			return nil
		}
	}
}

func renameNoReplace(oldPath, newPath string) error {
	return unix.Renameat2(unix.AT_FDCWD, oldPath, unix.AT_FDCWD, newPath, unix.RENAME_NOREPLACE)
}

func syncConfigDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
