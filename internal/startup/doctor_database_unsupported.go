//go:build !linux

package startup

import "io"

func acquireExistingSQLiteDatabaseLease(string) (io.Closer, error) {
	return nil, ErrUnsupportedPlatform
}
