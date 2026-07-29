//go:build linux

package intake

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

const artifactAttributeName = "user.go-file-artifact"

func platformCapacity(root, tempDir string) (Capacity, error) {
	var rootStat, tempStat unix.Stat_t
	if err := unix.Stat(root, &rootStat); err != nil {
		return Capacity{}, fmt.Errorf("intake: stat root filesystem: %w", err)
	}
	if err := unix.Stat(tempDir, &tempStat); err != nil {
		return Capacity{}, fmt.Errorf("intake: stat temp filesystem: %w", err)
	}
	if rootStat.Dev != tempStat.Dev {
		return Capacity{}, fmt.Errorf("%w: root and temp are on different filesystems", ErrUnsafeStorage)
	}

	var stat unix.Statfs_t
	if err := unix.Statfs(root, &stat); err != nil {
		return Capacity{}, fmt.Errorf("intake: statfs root: %w", err)
	}
	blockSize := uint64(stat.Bsize)
	return Capacity{
		TotalBytes:      saturatedMultiply(uint64(stat.Blocks), blockSize),
		AvailableBytes:  saturatedMultiply(uint64(stat.Bavail), blockSize),
		TotalInodes:     uint64(stat.Files),
		AvailableInodes: uint64(stat.Ffree),
		InodesAvailable: stat.Files != 0,
	}, nil
}

func openExclusivePrivate(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

func openPrivateForVerification(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

func renameExclusive(source, target string) error {
	return unix.Renameat2(unix.AT_FDCWD, source, unix.AT_FDCWD, target, unix.RENAME_NOREPLACE)
}

func isExclusiveRenameConflict(err error) bool { return errors.Is(err, unix.EEXIST) }

func validatePlacementDirectories(tempDir, stagedDir string) error {
	var temp, staged unix.Stat_t
	if err := unix.Stat(tempDir, &temp); err != nil {
		return err
	}
	if err := unix.Stat(stagedDir, &staged); err != nil {
		return err
	}
	if temp.Dev != staged.Dev {
		return fmt.Errorf("%w: temp and staged directories are on different filesystems", ErrUnsafeStorage)
	}
	return nil
}

func bindPrivateArtifact(file *os.File, artifactID string) error {
	return unix.Fsetxattr(int(file.Fd()), artifactAttributeName, []byte(artifactID), 0)
}

func verifyPrivateArtifact(file *os.File, artifactID string) error {
	value := make([]byte, len(artifactID)+1)
	count, err := unix.Fgetxattr(int(file.Fd()), artifactAttributeName, value)
	if err != nil {
		if errors.Is(err, unix.ENODATA) {
			return fmt.Errorf("%w: %w", ErrUnsafeStorage, errArtifactIdentityMissing)
		}
		return fmt.Errorf("%w: read artifact identity: %v", ErrUnsafeStorage, err)
	}
	if count != len(artifactID) || !bytes.Equal(value[:count], []byte(artifactID)) {
		return fmt.Errorf("%w: artifact identity mismatch", ErrUnsafeStorage)
	}
	return nil
}

func acquireRootLease(root string) (*os.File, error) {
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), root)
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := validatePrivateDirectoryOwner(file); err != nil {
		_ = unix.Flock(fd, unix.LOCK_UN)
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func verifyRootLease(root string, file *os.File) error {
	pathInfo, err := os.Lstat(root)
	if err != nil {
		return err
	}
	leaseInfo, err := file.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(pathInfo, leaseInfo) {
		return fmt.Errorf("%w: intake root identity changed", ErrUnsafeStorage)
	}
	return nil
}

func releaseRootLease(file *os.File) error {
	if file == nil {
		return nil
	}
	unlockErr := unix.Flock(int(file.Fd()), unix.LOCK_UN)
	closeErr := file.Close()
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}

func syncStagedDirectory(path string) (Durability, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", err
	}
	directory := os.NewFile(uintptr(fd), path)
	syncErr := directory.Sync()
	closeErr := directory.Close()
	if syncErr != nil {
		return "", syncErr
	}
	if closeErr != nil {
		return "", closeErr
	}
	return DurabilityFileAndDirectorySynced, nil
}

func validatePlatformPath(path string) error {
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		return classified(ErrUnsafeStorage, "lstat platform path", err)
	}
	if stat.Mode&unix.S_IFMT == unix.S_IFLNK {
		return fmt.Errorf("%w: symlink in storage path", ErrUnsafeStorage)
	}
	if stat.Mode&unix.S_IFMT == unix.S_IFDIR && !safeLinuxStorageAncestor(stat, uint32(os.Geteuid())) {
		return fmt.Errorf("%w: storage ancestor can be renamed by another user", ErrUnsafeStorage)
	}
	return nil
}

func safeLinuxStorageAncestor(stat unix.Stat_t, serviceUID uint32) bool {
	if stat.Mode&unix.S_IFMT != unix.S_IFDIR || stat.Uid != 0 && stat.Uid != serviceUID {
		return false
	}
	return stat.Mode&0022 == 0 || stat.Mode&unix.S_ISVTX != 0
}

func validatePrivatePathOwner(path string, directory bool) error {
	var stat unix.Stat_t
	if err := unix.Lstat(path, &stat); err != nil {
		return classified(ErrUnsafeStorage, "inspect private path owner", err)
	}
	wantType := uint32(unix.S_IFREG)
	if directory {
		wantType = unix.S_IFDIR
	}
	if stat.Mode&unix.S_IFMT != wantType || stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("%w: private path has the wrong type or owner", ErrUnsafeStorage)
	}
	return nil
}

func validatePrivateFileOwner(file *os.File) error {
	var stat unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &stat); err != nil {
		return classified(ErrUnsafeStorage, "inspect private file owner", err)
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		return fmt.Errorf("%w: private file has the wrong type, owner, or link count", ErrUnsafeStorage)
	}
	return nil
}

func validatePrivateDirectoryOwner(file *os.File) error {
	var stat unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &stat); err != nil {
		return classified(ErrUnsafeStorage, "inspect private directory owner", err)
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFDIR || stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("%w: private directory has the wrong type or owner", ErrUnsafeStorage)
	}
	return nil
}
