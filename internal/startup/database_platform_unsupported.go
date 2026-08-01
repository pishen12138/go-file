//go:build !linux && !windows

package startup

import (
	"io"
)

func validateSQLiteAncestorPlatformSecurity(string) error { return ErrUnsupportedPlatform }

func validateSQLitePlatformSecurity(string, bool) error { return ErrUnsupportedPlatform }

func acquireSQLiteDatabaseLease(string) (io.Closer, error) {
	return nil, ErrUnsupportedPlatform
}

func readMySQLCAFile(string, int64) ([]byte, error) { return nil, ErrUnsupportedPlatform }
