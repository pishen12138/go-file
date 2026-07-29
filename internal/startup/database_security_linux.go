//go:build linux

package startup

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func validateSQLiteAncestorPlatformSecurity(path string) error {
	var ancestor unix.Stat_t
	if err := unix.Lstat(path, &ancestor); err != nil {
		return &StartupDatabaseError{Operation: "inspect SQLite ancestor security", Cause: err}
	}
	if !safeLinuxSQLiteAncestor(ancestor, uint32(os.Geteuid())) {
		return invalidDatabaseConfig("SQLite path", "have only root-owned or service-owned ancestors that cannot be renamed by other users")
	}
	return nil
}

func safeLinuxSQLiteAncestor(ancestor unix.Stat_t, serviceUID uint32) bool {
	if ancestor.Mode&unix.S_IFMT != unix.S_IFDIR || (ancestor.Uid != 0 && ancestor.Uid != serviceUID) {
		return false
	}
	return ancestor.Mode&0022 == 0 || ancestor.Mode&unix.S_ISVTX != 0
}

func validateSQLitePlatformSecurity(path string, allowMissing bool) error {
	var parent unix.Stat_t
	if err := unix.Lstat(filepath.Dir(path), &parent); err != nil {
		return &StartupDatabaseError{Operation: "inspect SQLite parent security", Cause: err}
	}
	if parent.Mode&unix.S_IFMT != unix.S_IFDIR || parent.Uid != uint32(os.Geteuid()) || parent.Mode&0022 != 0 {
		return invalidDatabaseConfig("SQLite parent", "be owned by the service user and not writable by group or others")
	}

	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) && allowMissing {
		return nil
	}
	if err != nil {
		return &StartupDatabaseError{Operation: "open SQLite file securely", Cause: err}
	}
	defer unix.Close(fd)
	var file unix.Stat_t
	if err := unix.Fstat(fd, &file); err != nil {
		return &StartupDatabaseError{Operation: "inspect SQLite file security", Cause: err}
	}
	if file.Mode&unix.S_IFMT != unix.S_IFREG || file.Uid != uint32(os.Geteuid()) || file.Mode&0777 != 0600 || file.Nlink != 1 {
		return invalidDatabaseConfig("SQLite file", "be a single-link regular file owned by the service user with mode 0600")
	}
	return nil
}
