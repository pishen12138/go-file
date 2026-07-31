package intake

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// privateDirectory retains the directory identity used for private artifact
// operations. On Linux file is a dirfd; other platforms preserve their native
// path-based behavior behind the same boundary.
type privateDirectory struct {
	path         string
	file         *os.File
	guard        *os.File
	beforeRemove func()
}

type privateFileState struct {
	values [8]uint64
}

type privateFileIdentity struct {
	values [3]uint64
}

type privateArtifactGuard struct {
	file *os.File
}

const removalSuffix = ".removing"

func privateRemovalName(name string) string { return name + removalSuffix }

func (identity privateFileIdentity) String() string {
	return fmt.Sprintf("%016x%016x%016x", identity.values[0], identity.values[1], identity.values[2])
}

func validatePrivateFileIdentity(value string) error {
	if len(value) != 48 || strings.ToLower(value) != value {
		return fmt.Errorf("%w: invalid private file identity", ErrStore)
	}
	for _, character := range value {
		if character < '0' || character > '9' && character < 'a' || character > 'f' {
			return fmt.Errorf("%w: invalid private file identity", ErrStore)
		}
	}
	return nil
}

func (guard *privateArtifactGuard) Close() error {
	if guard == nil || guard.file == nil {
		return nil
	}
	return guard.file.Close()
}

func closeVerifiedPrivateFile(file *os.File, guard *privateArtifactGuard) error {
	var err error
	if guard != nil {
		err = guard.Close()
	}
	if file != nil {
		err = errors.Join(err, file.Close())
	}
	return err
}

func validatePrivateEntryName(name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) || strings.IndexByte(name, 0) >= 0 {
		return fmt.Errorf("%w: invalid private entry name", ErrUnsafeStorage)
	}
	return nil
}
