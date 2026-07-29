//go:build windows

package intake

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func platformCapacity(root, tempDir string) (Capacity, error) {
	rootVolume, err := volumePath(root)
	if err != nil {
		return Capacity{}, fmt.Errorf("intake: resolve root volume: %w", err)
	}
	tempVolume, err := volumePath(tempDir)
	if err != nil {
		return Capacity{}, fmt.Errorf("intake: resolve temp volume: %w", err)
	}
	if !strings.EqualFold(rootVolume, tempVolume) {
		return Capacity{}, fmt.Errorf("%w: root and temp are on different volumes", ErrUnsafeStorage)
	}

	rootPointer, err := windows.UTF16PtrFromString(rootVolume)
	if err != nil {
		return Capacity{}, err
	}
	var available, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(rootPointer, &available, &total, &free); err != nil {
		return Capacity{}, fmt.Errorf("intake: get disk free space: %w", err)
	}
	return Capacity{TotalBytes: total, AvailableBytes: available}, nil
}

func volumePath(path string) (string, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	buffer := make([]uint16, 32768)
	if err := windows.GetVolumePathName(pointer, &buffer[0], uint32(len(buffer))); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buffer), nil
}

func openExclusivePrivate(path string) (*os.File, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		pointer,
		windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil,
		windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}

func openPrivateForVerification(path string) (*os.File, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		pointer,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, err
	}
	var information windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &information); err != nil {
		windows.CloseHandle(handle)
		return nil, err
	}
	if information.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("%w: staged file is a reparse point or directory", ErrUnsafeStorage)
	}
	return os.NewFile(uintptr(handle), path), nil
}

func renameExclusive(source, target string) error {
	sourcePointer, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	targetPointer, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(sourcePointer, targetPointer, windows.MOVEFILE_WRITE_THROUGH)
}

func isExclusiveRenameConflict(err error) bool {
	return errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS)
}

func validatePlacementDirectories(tempDir, stagedDir string) error {
	tempVolume, err := volumePath(tempDir)
	if err != nil {
		return err
	}
	stagedVolume, err := volumePath(stagedDir)
	if err != nil {
		return err
	}
	if !strings.EqualFold(tempVolume, stagedVolume) {
		return fmt.Errorf("%w: temp and staged directories are on different volumes", ErrUnsafeStorage)
	}
	return nil
}

func artifactStreamPath(file *os.File) string { return file.Name() + ":gfp-artifact" }

func bindPrivateArtifact(file *os.File, artifactID string) error {
	stream, err := os.OpenFile(artifactStreamPath(file), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err := stream.Write([]byte(artifactID)); err != nil {
		_ = stream.Close()
		return err
	}
	if err := stream.Sync(); err != nil {
		_ = stream.Close()
		return err
	}
	return stream.Close()
}

func verifyPrivateArtifact(file *os.File, artifactID string) error {
	stream, err := os.Open(artifactStreamPath(file))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %w", ErrUnsafeStorage, errArtifactIdentityMissing)
		}
		return fmt.Errorf("%w: read artifact identity: %v", ErrUnsafeStorage, err)
	}
	defer stream.Close()
	value, err := io.ReadAll(io.LimitReader(stream, int64(len(artifactID)+1)))
	if err != nil || !bytes.Equal(value, []byte(artifactID)) {
		return fmt.Errorf("%w: artifact identity mismatch", ErrUnsafeStorage)
	}
	return nil
}

func acquireRootLease(root string) (*os.File, error) {
	path := filepath.Join(root, rootLeaseName)
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		pointer,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, err
	}
	overlapped := new(windows.Overlapped)
	if err := windows.LockFileEx(handle, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, overlapped); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}

func verifyRootLease(root string, file *os.File) error {
	pathInfo, err := os.Lstat(filepath.Join(root, rootLeaseName))
	if err != nil {
		return err
	}
	leaseInfo, err := file.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(pathInfo, leaseInfo) {
		return fmt.Errorf("%w: intake lease identity changed", ErrUnsafeStorage)
	}
	return nil
}

func releaseRootLease(file *os.File) error {
	if file == nil {
		return nil
	}
	overlapped := new(windows.Overlapped)
	unlockErr := windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, overlapped)
	closeErr := file.Close()
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}

func syncStagedDirectory(string) (Durability, error) {
	return DurabilityFileSyncedDirectoryUnsupported, nil
}

func validatePlatformPath(path string) error {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return classified(ErrUnsafeStorage, "encode platform path", err)
	}
	attributes, err := windows.GetFileAttributes(pointer)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect platform path", err)
	}
	if attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("%w: reparse point in storage path", ErrUnsafeStorage)
	}
	return nil
}

func validatePrivatePathOwner(string, bool) error { return nil }

func validatePrivateFileOwner(*os.File) error { return nil }
