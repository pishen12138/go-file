package intake

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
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

type verifiedBlob struct {
	file     *os.File
	guard    *privateArtifactGuard
	size     int64
	close    sync.Once
	closeErr error
	unlock   func()
}

const removalSuffix = ".removing"

func privateRemovalName(name string) string { return name + removalSuffix }

func (identity privateFileIdentity) String() string {
	return fmt.Sprintf("%016x%016x%016x", identity.values[0], identity.values[1], identity.values[2])
}

func (identity privateFileIdentity) matches(value string) bool {
	if value == identity.String() {
		return true
	}
	// Linux identities written before the generation field was populated used
	// zero in the final slot. Keep those durable records verifiable.
	first, firstErr := strconv.ParseUint(value[:min(len(value), 16)], 16, 64)
	second, secondErr := strconv.ParseUint(value[min(len(value), 16):min(len(value), 32)], 16, 64)
	third, thirdErr := strconv.ParseUint(value[min(len(value), 32):], 16, 64)
	return runtime.GOOS == "linux" && len(value) == 48 && firstErr == nil && secondErr == nil && thirdErr == nil && first == identity.values[0] && second == identity.values[1] && third == 0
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

func (blob *verifiedBlob) Read(data []byte) (int, error) {
	if blob == nil || blob.file == nil {
		return 0, os.ErrClosed
	}
	read, err := blob.file.Read(data)
	if err != nil && !errors.Is(err, io.EOF) {
		return read, fmt.Errorf("%w: read verified blob", ErrVerification)
	}
	return read, err
}

func (blob *verifiedBlob) Size() int64 {
	if blob == nil {
		return 0
	}
	return blob.size
}

func (blob *verifiedBlob) Close() error {
	if blob == nil {
		return nil
	}
	blob.close.Do(func() {
		if err := closeVerifiedPrivateFile(blob.file, blob.guard); err != nil {
			blob.closeErr = fmt.Errorf("%w: close verified blob", ErrVerification)
		}
		if blob.unlock != nil {
			blob.unlock()
			blob.unlock = nil
		}
	})
	return blob.closeErr
}

var _ io.ReadCloser = (*verifiedBlob)(nil)
var _ VerifiedBlob = (*verifiedBlob)(nil)

func validatePrivateEntryName(name string) error {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) || strings.IndexByte(name, 0) >= 0 {
		return fmt.Errorf("%w: invalid private entry name", ErrUnsafeStorage)
	}
	return nil
}
