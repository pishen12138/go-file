//go:build linux

package startup

import (
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func acquireExistingSQLiteDatabaseLease(source string) (io.Closer, error) {
	path := source + ".gfp-runtime.lock"
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	keep := false
	defer func() {
		if !keep {
			_ = file.Close()
		}
	}()
	var stat unix.Stat_t
	statErr := unix.Fstat(fd, &stat)
	ownerOK := stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
	if statErr != nil || stat.Mode&unix.S_IFMT != unix.S_IFREG || !ownerOK || stat.Mode&07777 != 0600 || stat.Nlink != 1 || hasLinuxPOSIXACL(fd) {
		return nil, errDatabaseLeaseHeld
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return nil, errDatabaseLeaseHeld
	}
	keep = true
	return &sqliteDatabaseLease{file: file}, nil
}
