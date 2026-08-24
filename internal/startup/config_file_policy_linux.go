//go:build linux

package startup

import (
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

func validProductionConfigOwner(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == 0 && stat.Gid == 0 && info.Mode().Perm()&0022 == 0 && stat.Nlink == 1
}

func validOpenedProductionConfig(file *os.File, _ os.FileInfo) bool {
	if file == nil {
		return false
	}
	var stat syscall.Stat_t
	return syscall.Fstat(int(file.Fd()), &stat) == nil && stat.Uid == 0 && stat.Gid == 0 &&
		stat.Mode&syscall.S_IFMT == syscall.S_IFREG && stat.Mode&0022 == 0 && stat.Nlink == 1 &&
		!hasLinuxPOSIXACL(int(file.Fd())) && safeProductionConfigAncestors(file.Name())
}

func safeProductionConfigAncestors(path string) bool {
	for current := filepath.Dir(path); ; current = filepath.Dir(current) {
		fd, err := unix.Open(current, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return false
		}
		var stat unix.Stat_t
		statErr := unix.Fstat(fd, &stat)
		acl := hasLinuxPOSIXACL(fd)
		_ = unix.Close(fd)
		stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
		if statErr != nil || acl || stat.Mode&unix.S_IFMT != unix.S_IFDIR || stat.Uid != 0 || stat.Gid != 0 || stat.Mode&0022 != 0 && !stickyRoot {
			return false
		}
		next := filepath.Dir(current)
		if next == current {
			return true
		}
	}
}
