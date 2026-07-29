//go:build linux

package startup

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

type sqliteDatabaseLease struct{ file *os.File }

func acquireSQLiteDatabaseLease(source string) (*sqliteDatabaseLease, error) {
	path, err := filepath.Abs(filepath.Clean(source + ".gfp-runtime.lock"))
	if err != nil {
		return nil, err
	}
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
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
	if err := unix.Fstat(fd, &stat); err != nil {
		return nil, err
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Uid != uint32(os.Geteuid()) || stat.Mode&0777 != 0600 || stat.Nlink != 1 {
		return nil, fmt.Errorf("startup: unsafe SQLite lease file")
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return nil, errDatabaseLeaseHeld
	}
	keep = true
	return &sqliteDatabaseLease{file: file}, nil
}

func (lease *sqliteDatabaseLease) Close() error {
	if lease == nil || lease.file == nil {
		return nil
	}
	unlockErr := unix.Flock(int(lease.file.Fd()), unix.LOCK_UN)
	closeErr := lease.file.Close()
	lease.file = nil
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}
