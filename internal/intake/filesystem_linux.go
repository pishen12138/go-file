//go:build linux

package intake

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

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
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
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

func openPrivateRoot(path string) (*privateDirectory, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	directory := &privateDirectory{path: path, file: os.NewFile(uintptr(fd), path), beforeRemove: func() {}}
	if err := directory.VerifyPath(); err != nil {
		_ = directory.Close()
		return nil, err
	}
	return directory, nil
}

func securePrivateDirectory(file *os.File) error {
	if err := validatePrivateDirectoryOwner(file); err != nil {
		return err
	}
	return file.Chmod(0700)
}

func openPrivateDirectory(root *os.File, path, name string) (*privateDirectory, error) {
	if err := validatePrivateEntryName(name); err != nil {
		return nil, err
	}
	how := &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV,
	}
	fd, err := unix.Openat2(int(root.Fd()), name, how)
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) {
		fd, err = unix.Openat(int(root.Fd()), name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	}
	if err != nil {
		return nil, err
	}
	directory := &privateDirectory{path: path, file: os.NewFile(uintptr(fd), path), beforeRemove: func() {}}
	if err := directory.VerifyPath(); err != nil {
		_ = directory.Close()
		return nil, err
	}
	return directory, nil
}

func (d *privateDirectory) OpenExclusive(name string) (*os.File, error) {
	if err := validatePrivateEntryName(name); err != nil {
		return nil, err
	}
	fd, err := unix.Openat(int(d.file.Fd()), name, unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func (d *privateDirectory) OpenForVerification(name string) (*os.File, error) {
	if err := validatePrivateEntryName(name); err != nil {
		return nil, err
	}
	fd, err := unix.Openat(int(d.file.Fd()), name, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func (d *privateDirectory) OpenForInspection(name string) (*os.File, error) {
	if err := validatePrivateEntryName(name); err != nil {
		return nil, err
	}
	fd, err := unix.Openat(int(d.file.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func (d *privateDirectory) OpenReader() (*os.File, error) {
	fd, err := unix.Openat(int(d.file.Fd()), ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), d.path), nil
}

func (d *privateDirectory) Remove(name string) error {
	if err := validatePrivateEntryName(name); err != nil {
		return err
	}
	return unix.Unlinkat(int(d.file.Fd()), name, 0)
}

func (d *privateDirectory) Sync() (Durability, error) {
	if err := d.file.Sync(); err != nil {
		return "", err
	}
	return DurabilityFileAndDirectorySynced, nil
}

func (d *privateDirectory) VerifyPath() error {
	pathInfo, err := os.Lstat(d.path)
	if err != nil {
		return err
	}
	handleInfo, err := d.file.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(pathInfo, handleInfo) {
		return fmt.Errorf("%w: private directory identity changed", ErrUnsafeStorage)
	}
	if pathInfo.Mode().Perm() != 0700 {
		return fmt.Errorf("%w: private directory mode is %04o, want 0700", ErrUnsafeStorage, pathInfo.Mode().Perm())
	}
	return validatePrivateDirectoryOwner(d.file)
}

func (d *privateDirectory) Close() error {
	if d == nil || d.file == nil {
		return nil
	}
	var guardErr error
	if d.guard != nil {
		guardErr = d.guard.Close()
	}
	return errors.Join(guardErr, d.file.Close())
}

func verifyPrivateEntryIdentity(directory *privateDirectory, name string, file *os.File) error {
	current, err := directory.OpenForVerification(name)
	if err != nil {
		return err
	}
	defer current.Close()
	expectedInfo, err := file.Stat()
	if err != nil {
		return err
	}
	currentInfo, err := current.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(expectedInfo, currentInfo) {
		return fmt.Errorf("%w: private entry identity changed", ErrUnsafeStorage)
	}
	return nil
}

func removeVerifiedPrivateFile(directory *privateDirectory, name string, file *os.File) error {
	return removeVerifiedPrivateFileChecked(directory, name, file, nil, nil)
}

func removeVerifiedPrivateFileChecked(directory *privateDirectory, name string, file *os.File, beforeMutation func() error, mutationStarted *bool) error {
	if err := verifyPrivateEntryIdentity(directory, name, file); err != nil {
		return err
	}
	directory.beforeRemove()
	if err := verifyPrivateEntryIdentity(directory, name, file); err != nil {
		return err
	}
	if beforeMutation != nil {
		if err := beforeMutation(); err != nil {
			return err
		}
	}
	if strings.HasSuffix(name, removalSuffix) {
		if mutationStarted != nil {
			*mutationStarted = true
		}
		if err := directory.Remove(name); err != nil {
			return err
		}
		return verifyPrivateFileUnlinked(file)
	}
	removing := privateRemovalName(name)
	if mutationStarted != nil {
		*mutationStarted = true
	}
	if err := unix.Renameat2(int(directory.file.Fd()), name, int(directory.file.Fd()), removing, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	if err := verifyPrivateEntryIdentity(directory, removing, file); err != nil {
		restoreErr := unix.Renameat2(int(directory.file.Fd()), removing, int(directory.file.Fd()), name, unix.RENAME_NOREPLACE)
		if restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restore changed cleanup target: %w", restoreErr))
		}
		return err
	}
	if err := directory.Remove(removing); err != nil {
		return err
	}
	return verifyPrivateFileUnlinked(file)
}

func verifyPrivateFileUnlinked(file *os.File) error {
	var stat unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &stat); err != nil {
		return err
	}
	if stat.Nlink != 0 {
		return fmt.Errorf("%w: quarantined cleanup target remains linked", ErrUnsafeStorage)
	}
	return nil
}

func capturePrivateFileState(file *os.File) (privateFileState, error) {
	var stat unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &stat); err != nil {
		return privateFileState{}, err
	}
	return privateFileState{values: [8]uint64{
		stat.Dev,
		stat.Ino,
		uint64(stat.Size),
		uint64(stat.Mtim.Sec),
		uint64(stat.Mtim.Nsec),
		uint64(stat.Ctim.Sec),
		uint64(stat.Ctim.Nsec),
		uint64(stat.Nlink),
	}}, nil
}

func capturePrivateFileIdentity(file *os.File) (privateFileIdentity, error) {
	var stat unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &stat); err != nil {
		return privateFileIdentity{}, err
	}
	var statx unix.Statx_t
	var generation uint64
	if err := unix.Statx(int(file.Fd()), "", unix.AT_EMPTY_PATH|unix.AT_STATX_SYNC_AS_STAT, unix.STATX_BTIME, &statx); err == nil && statx.Mask&unix.STATX_BTIME != 0 {
		generation = uint64(statx.Btime.Sec)*1_000_000_000 + uint64(statx.Btime.Nsec)
	}
	return privateFileIdentity{values: [3]uint64{stat.Dev, stat.Ino, generation}}, nil
}

func retainPrivateArtifact(file *os.File, artifactID string) (*privateArtifactGuard, error) {
	if err := verifyPrivateArtifact(file, artifactID); err != nil {
		return nil, err
	}
	return &privateArtifactGuard{}, nil
}

func bindAndRetainPrivateArtifact(file *os.File, artifactID string) (*privateArtifactGuard, error) {
	if err := bindPrivateArtifact(file, artifactID); err != nil {
		return nil, err
	}
	return retainPrivateArtifact(file, artifactID)
}

func createAndRetainPrivateArtifact(file *os.File, artifactID string) (*privateArtifactGuard, error) {
	if err := unix.Fsetxattr(int(file.Fd()), artifactAttributeName, []byte(artifactID), unix.XATTR_CREATE); err != nil {
		return nil, fmt.Errorf("%w: create restored artifact identity: %v", ErrUnsafeStorage, err)
	}
	return retainPrivateArtifact(file, artifactID)
}

func restrictPrivateFile(file *os.File) (*os.File, error) { return file, nil }
func lockPrivatePayload(*os.File) error                   { return nil }

func snapshotVerifiedPrivateFile(source *os.File, expectedSize int64, expectedChecksum string) (*os.File, error) {
	if source == nil || expectedSize < 0 {
		return nil, fmt.Errorf("%w: invalid verified snapshot source", ErrVerification)
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return nil, classified(ErrVerification, "rewind verified snapshot source", err)
	}
	fd, err := unix.MemfdCreate("gfp-verified-blob", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, classified(ErrVerification, "create verified snapshot", err)
	}
	snapshot := os.NewFile(uintptr(fd), "gfp-verified-blob")
	closed := false
	defer func() {
		if !closed {
			_ = snapshot.Close()
		}
	}()
	hasher := sha256.New()
	written, err := io.CopyBuffer(io.MultiWriter(snapshot, hasher), io.LimitReader(source, expectedSize+1), make([]byte, streamBuffer))
	if err != nil {
		return nil, classified(ErrVerification, "copy verified snapshot", err)
	}
	if written != expectedSize || hex.EncodeToString(hasher.Sum(nil)) != expectedChecksum {
		return nil, fmt.Errorf("%w: verified snapshot checksum or size changed", ErrVerification)
	}
	if _, err := snapshot.Seek(0, io.SeekStart); err != nil {
		return nil, classified(ErrVerification, "rewind verified snapshot", err)
	}
	seals := unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	if _, err := unix.FcntlInt(snapshot.Fd(), unix.F_ADD_SEALS, seals); err != nil {
		return nil, classified(ErrVerification, "seal verified snapshot", err)
	}
	actualSeals, err := unix.FcntlInt(snapshot.Fd(), unix.F_GET_SEALS, 0)
	if err != nil || actualSeals&seals != seals {
		return nil, fmt.Errorf("%w: verified snapshot seals differ", ErrVerification)
	}
	closed = true
	return snapshot, nil
}

func verifyRetainedPrivateArtifact(file *os.File, _ *privateArtifactGuard, artifactID string) error {
	return verifyPrivateArtifact(file, artifactID)
}

func syncVerifiedPrivateFile(file *os.File) error { return file.Sync() }

func renameExclusive(source *privateDirectory, sourceName string, target *privateDirectory, targetName string) error {
	if err := validatePrivateEntryName(sourceName); err != nil {
		return err
	}
	if err := validatePrivateEntryName(targetName); err != nil {
		return err
	}
	return unix.Renameat2(int(source.file.Fd()), sourceName, int(target.file.Fd()), targetName, unix.RENAME_NOREPLACE)
}

func renameRetainedExclusive(file *os.File, source *privateDirectory, sourceName string, target *privateDirectory, targetName string) error {
	if err := verifyPrivateEntryIdentity(source, sourceName, file); err != nil {
		return err
	}
	return renameExclusive(source, sourceName, target, targetName)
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

func validatePlacementDirectoryHandles(tempDir, stagedDir *privateDirectory) error {
	var temp, staged unix.Stat_t
	if err := unix.Fstat(int(tempDir.file.Fd()), &temp); err != nil {
		return err
	}
	if err := unix.Fstat(int(stagedDir.file.Fd()), &staged); err != nil {
		return err
	}
	if temp.Dev != staged.Dev {
		return fmt.Errorf("%w: retained temp and staged directories are on different filesystems", ErrUnsafeStorage)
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
		return fmt.Errorf("%w: %w", ErrUnsafeStorage, errArtifactIdentityInvalid)
	}
	return nil
}

func privateArtifactMatches(file *os.File, artifactID string) (bool, error) {
	value := make([]byte, len(artifactID)+1)
	count, err := unix.Fgetxattr(int(file.Fd()), artifactAttributeName, value)
	if errors.Is(err, unix.ENODATA) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return count == len(artifactID) && bytes.Equal(value[:count], []byte(artifactID)), nil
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

func securePrivatePath(string, bool) error { return nil }

func makePrivateDirectoryPlatform(path string) (bool, error) {
	if err := os.Mkdir(path, 0700); err != nil {
		return false, err
	}
	return true, nil
}

func recoverableUnboundArtifactError(err error) bool {
	return errors.Is(err, errArtifactIdentityMissing)
}

func securePrivateFile(file *os.File) error { return validatePrivateFileOwner(file) }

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
