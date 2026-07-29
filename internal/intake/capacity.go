package intake

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// FilesystemCapacityChecker reports real capacity for Windows and Linux.
// Its zero value is ready for use. TempBytes is measured by walking tempDir
// without following links; platform code supplies volume bytes and inode data
// where the operating system exposes it.
type FilesystemCapacityChecker struct{}

func (FilesystemCapacityChecker) Capacity(ctx context.Context, root, tempDir string) (Capacity, error) {
	if ctx == nil {
		return Capacity{}, ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return Capacity{}, err
	}
	if err := validateDirectoryAndParents(root); err != nil {
		return Capacity{}, err
	}
	if err := validateDirectoryAndParents(tempDir); err != nil {
		return Capacity{}, err
	}
	capacity, err := platformCapacity(root, tempDir)
	if err != nil {
		return Capacity{}, err
	}
	tempBytes, err := privateDirectoryBytes(ctx, tempDir)
	if err != nil {
		return Capacity{}, err
	}
	capacity.TempBytes = tempBytes
	return capacity, nil
}

func privateDirectoryBytes(ctx context.Context, root string) (uint64, error) {
	var total uint64
	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := validatePlatformPath(path); err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: link in private temp directory", ErrUnsafeStorage)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		size := uint64(info.Size())
		if size > ^uint64(0)-total {
			return fmt.Errorf("%w: temp usage overflow", ErrCapacity)
		}
		total += size
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("intake: measure temp directory: %w", err)
	}
	return total, nil
}

func saturatedMultiply(left, right uint64) uint64 {
	if left != 0 && right > ^uint64(0)/left {
		return ^uint64(0)
	}
	return left * right
}

var _ CapacityChecker = FilesystemCapacityChecker{}
