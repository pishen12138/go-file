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
	"unsafe"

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
	security, err := privateWindowsSecurityAttributes(false)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		pointer,
		windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE|windows.WRITE_DAC,
		windows.FILE_SHARE_READ,
		security,
		windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(handle), path)
	if err := securePrivateFile(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func openPrivateForVerification(path string) (*os.File, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		pointer,
		windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE,
		windows.FILE_SHARE_READ,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(handle), path)
	if err := validatePrivateFileOwner(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// Windows opens staged payloads without write sharing, so the retained handle
// is already immutable to other openers for its lifetime.
func snapshotVerifiedPrivateFile(source *os.File, _ int64, _ string) (*os.File, error) {
	return source, nil
}

func openPrivateRoot(path string) (*privateDirectory, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(pointer, windows.GENERIC_READ|windows.WRITE_DAC, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	directory := &privateDirectory{path: path, file: os.NewFile(uintptr(handle), path), beforeRemove: func() {}}
	if err := verifyHandlePathIdentity(path, directory.file, true); err != nil {
		_ = directory.Close()
		return nil, err
	}
	owner, _, err := privateWindowsSecurity(true)
	if err != nil {
		_ = directory.Close()
		return nil, err
	}
	if err := validateWindowsHandleOwner(directory.file, owner); err != nil {
		_ = directory.Close()
		return nil, err
	}
	return directory, nil
}

func securePrivateDirectory(file *os.File) error {
	owner, acl, err := privateWindowsSecurity(true)
	if err != nil {
		return err
	}
	if err := validateWindowsHandleOwner(file, owner); err != nil {
		return err
	}
	if err := windows.SetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		return classified(ErrUnsafeStorage, "protect private Windows directory DACL", err)
	}
	return validateWindowsHandleSecurity(file, true)
}

func openPrivateDirectory(_ *os.File, path, name string) (*privateDirectory, error) {
	if err := validatePrivateEntryName(name); err != nil {
		return nil, err
	}
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(pointer, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(handle), path)
	guardHandle, err := windows.CreateFile(pointer, 0, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	directory := &privateDirectory{path: path, file: file, guard: os.NewFile(uintptr(guardHandle), path), beforeRemove: func() {}}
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
	return d.openRelative(name, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.DELETE|windows.WRITE_DAC, windows.FILE_CREATE, windows.FILE_SHARE_READ, true)
}

func (d *privateDirectory) OpenForVerification(name string) (*os.File, error) {
	if err := validatePrivateEntryName(name); err != nil {
		return nil, err
	}
	file, err := d.openRelative(name, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.DELETE, windows.FILE_OPEN, windows.FILE_SHARE_READ, false)
	if err != nil {
		return nil, err
	}
	if err := validatePrivateFileOwner(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func (d *privateDirectory) OpenForInspection(name string) (*os.File, error) {
	if err := validatePrivateEntryName(name); err != nil {
		return nil, err
	}
	file, err := d.openRelative(name, windows.FILE_GENERIC_READ, windows.FILE_OPEN, windows.FILE_SHARE_READ, false)
	if err != nil {
		return nil, err
	}
	if err := validatePrivateFileOwner(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func (d *privateDirectory) OpenReader() (*os.File, error) { return os.Open(d.path) }

func (d *privateDirectory) Remove(name string) error {
	if err := validatePrivateEntryName(name); err != nil {
		return err
	}
	return os.Remove(filepath.Join(d.path, name))
}

func (d *privateDirectory) Sync() (Durability, error) { return syncStagedDirectory(d.path) }

func (d *privateDirectory) VerifyPath() error {
	if err := verifyHandlePathIdentity(d.path, d.file, true); err != nil {
		return err
	}
	if d.guard != nil {
		match, err := sameWindowsHandleIdentity(windows.Handle(d.file.Fd()), windows.Handle(d.guard.Fd()))
		if err != nil || !match {
			return fmt.Errorf("%w: private directory guard identity differs", ErrUnsafeStorage)
		}
	}
	return validateWindowsHandleSecurity(d.file, true)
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

func (d *privateDirectory) openRelative(name string, access, disposition, share uint32, create bool) (*os.File, error) {
	objectName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	attributes := &windows.OBJECT_ATTRIBUTES{
		Length:        uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})),
		RootDirectory: windows.Handle(d.file.Fd()),
		ObjectName:    objectName,
		Attributes:    windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE,
	}
	if create {
		security, err := privateWindowsSecurityDescriptor(false)
		if err != nil {
			return nil, err
		}
		attributes.SecurityDescriptor = security
	}
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	var allocation int64
	err = windows.NtCreateFile(&handle, access, attributes, &status, &allocation, windows.FILE_ATTRIBUTE_NORMAL, share, disposition, windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if errors.Is(err, windows.STATUS_OBJECT_NAME_NOT_FOUND) || errors.Is(err, windows.STATUS_OBJECT_PATH_NOT_FOUND) {
		return nil, fmt.Errorf("%w: %v", os.ErrNotExist, err)
	}
	if errors.Is(err, windows.STATUS_OBJECT_NAME_COLLISION) {
		return nil, fmt.Errorf("%w: %v", os.ErrExist, err)
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), filepath.Join(d.path, name)), nil
}

func verifyPrivateEntryIdentity(directory *privateDirectory, name string, file *os.File) error {
	return verifyHandlePathIdentity(filepath.Join(directory.path, name), file, false)
}

func removeVerifiedPrivateFile(directory *privateDirectory, name string, file *os.File) error {
	if err := verifyPrivateEntryIdentity(directory, name, file); err != nil {
		return err
	}
	if err := validatePrivateFileOwner(file); err != nil {
		return err
	}
	links, err := windowsFileLinkCount(file)
	if err != nil {
		return err
	}
	if links != 1 {
		return fmt.Errorf("%w: cleanup target has %d links", ErrUnsafeStorage, links)
	}
	directory.beforeRemove()
	if err := verifyPrivateEntryIdentity(directory, name, file); err != nil {
		return err
	}
	deleteFile := byte(1)
	if err := windows.SetFileInformationByHandle(
		windows.Handle(file.Fd()),
		windows.FileDispositionInfo,
		&deleteFile,
		1,
	); err != nil {
		return err
	}
	return nil
}

func capturePrivateFileState(file *os.File) (privateFileState, error) {
	if err := validatePrivateFileOwner(file); err != nil {
		return privateFileState{}, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info); err != nil {
		return privateFileState{}, err
	}
	identity, err := windowsHandleIdentity(windows.Handle(file.Fd()))
	if err != nil {
		return privateFileState{}, err
	}
	var basic windowsFileBasicInformation
	if err := windows.GetFileInformationByHandleEx(windows.Handle(file.Fd()), windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err != nil {
		return privateFileState{}, err
	}
	return privateFileState{values: [8]uint64{
		identity.VolumeSerialNumber,
		*(*uint64)(unsafe.Pointer(&identity.FileID[0])),
		*(*uint64)(unsafe.Pointer(&identity.FileID[8])),
		uint64(info.FileSizeHigh)<<32 | uint64(info.FileSizeLow),
		uint64(info.LastWriteTime.HighDateTime)<<32 | uint64(info.LastWriteTime.LowDateTime),
		uint64(basic.ChangeTime),
		uint64(info.NumberOfLinks),
	}}, nil
}

func capturePrivateFileIdentity(file *os.File) (privateFileIdentity, error) {
	identity, err := windowsHandleIdentity(windows.Handle(file.Fd()))
	if err != nil {
		return privateFileIdentity{}, err
	}
	return privateFileIdentity{values: [3]uint64{
		identity.VolumeSerialNumber,
		*(*uint64)(unsafe.Pointer(&identity.FileID[0])),
		*(*uint64)(unsafe.Pointer(&identity.FileID[8])),
	}}, nil
}

func retainPrivateArtifact(file *os.File, artifactID string) (*privateArtifactGuard, error) {
	stream, err := openArtifactStreamShared(file, windows.GENERIC_READ, windows.OPEN_EXISTING, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %w", ErrUnsafeStorage, errArtifactIdentityMissing)
		}
		return nil, fmt.Errorf("%w: retain artifact identity: %v", ErrUnsafeStorage, err)
	}
	guard := &privateArtifactGuard{file: stream}
	if err := verifyRetainedPrivateArtifact(file, guard, artifactID); err != nil {
		_ = guard.Close()
		return nil, err
	}
	return guard, nil
}

func bindAndRetainPrivateArtifact(file *os.File, artifactID string) (*privateArtifactGuard, error) {
	stream, err := openArtifactStreamShared(file, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.CREATE_NEW, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE)
	if err != nil {
		return nil, err
	}
	guard := &privateArtifactGuard{file: stream}
	if _, err := stream.Write([]byte(artifactID)); err != nil {
		_ = guard.Close()
		return nil, err
	}
	if err := stream.Sync(); err != nil {
		_ = guard.Close()
		return nil, err
	}
	if err := verifyRetainedPrivateArtifact(file, guard, artifactID); err != nil {
		_ = guard.Close()
		return nil, err
	}
	return guard, nil
}

func createAndRetainPrivateArtifact(file *os.File, artifactID string) (*privateArtifactGuard, error) {
	return bindAndRetainPrivateArtifact(file, artifactID)
}

func restrictPrivateFile(file *os.File) (*os.File, error) {
	if file == nil {
		return nil, fmt.Errorf("%w: payload handle is absent", ErrUnsafeStorage)
	}
	expected, err := capturePrivateFileIdentity(file)
	if err != nil {
		return nil, err
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		return nil, err
	}
	restricted, err := openPrivateForVerification(path)
	if err != nil {
		return nil, err
	}
	actual, err := capturePrivateFileIdentity(restricted)
	if err != nil {
		_ = restricted.Close()
		return nil, err
	}
	if actual != expected {
		_ = restricted.Close()
		return nil, fmt.Errorf("%w: restricted payload handle identity changed", ErrUnsafeStorage)
	}
	return restricted, nil
}

func lockPrivatePayload(file *os.File) error {
	overlapped := new(windows.Overlapped)
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, ^uint32(0), ^uint32(0), overlapped)
}

func verifyRetainedPrivateArtifact(file *os.File, guard *privateArtifactGuard, artifactID string) error {
	if guard == nil || guard.file == nil {
		return fmt.Errorf("%w: artifact identity guard is absent", ErrUnsafeStorage)
	}
	match, err := sameWindowsHandleIdentity(windows.Handle(file.Fd()), windows.Handle(guard.file.Fd()))
	if err != nil || !match {
		if err != nil {
			return fmt.Errorf("%w: compare retained artifact identity: %v", ErrUnsafeStorage, err)
		}
		return fmt.Errorf("%w: retained artifact stream identity differs from payload", ErrUnsafeStorage)
	}
	if _, err := guard.file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("%w: rewind retained artifact identity: %v", ErrUnsafeStorage, err)
	}
	value, err := io.ReadAll(io.LimitReader(guard.file, int64(len(artifactID)+1)))
	if err != nil || !bytes.Equal(value, []byte(artifactID)) {
		return fmt.Errorf("%w: retained artifact identity mismatch", ErrUnsafeStorage)
	}
	return nil
}

func syncVerifiedPrivateFile(file *os.File) error { return file.Sync() }

func renameExclusive(source *privateDirectory, sourceName string, target *privateDirectory, targetName string) error {
	if err := validatePrivateEntryName(sourceName); err != nil {
		return err
	}
	if err := validatePrivateEntryName(targetName); err != nil {
		return err
	}
	sourcePointer, err := windows.UTF16PtrFromString(filepath.Join(source.path, sourceName))
	if err != nil {
		return err
	}
	targetPointer, err := windows.UTF16PtrFromString(filepath.Join(target.path, targetName))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(sourcePointer, targetPointer, windows.MOVEFILE_WRITE_THROUGH)
}

type windowsFileRenameInformation struct {
	ReplaceIfExists uint32
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [1]uint16
}

func renameRetainedExclusive(file *os.File, source *privateDirectory, sourceName string, target *privateDirectory, targetName string) error {
	if err := validatePrivateEntryName(targetName); err != nil {
		return err
	}
	if err := verifyPrivateEntryIdentity(source, sourceName, file); err != nil {
		return err
	}
	encoded, err := windows.UTF16FromString(targetName)
	if err != nil {
		return err
	}
	nameBytes := (len(encoded) - 1) * 2
	var header windowsFileRenameInformation
	bufferSize := int(unsafe.Offsetof(header.FileName)) + nameBytes
	buffer := make([]byte, bufferSize)
	information := (*windowsFileRenameInformation)(unsafe.Pointer(&buffer[0]))
	information.RootDirectory = windows.Handle(target.file.Fd())
	information.FileNameLength = uint32(nameBytes)
	destination := unsafe.Slice(&information.FileName[0], len(encoded)-1)
	copy(destination, encoded[:len(encoded)-1])
	var status windows.IO_STATUS_BLOCK
	return windows.NtSetInformationFile(windows.Handle(file.Fd()), &status, &buffer[0], uint32(len(buffer)), windows.FileRenameInformation)
}

func isExclusiveRenameConflict(err error) bool {
	return errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, windows.STATUS_OBJECT_NAME_COLLISION)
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

func validatePlacementDirectoryHandles(tempDir, stagedDir *privateDirectory) error {
	return validatePlacementDirectories(tempDir.path, stagedDir.path)
}

func artifactStreamPath(file *os.File) string { return file.Name() + ":gfp-artifact" }

func bindPrivateArtifact(file *os.File, artifactID string) error {
	stream, err := openArtifactStreamShared(file, windows.GENERIC_WRITE, windows.CREATE_NEW, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE)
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
	stream, err := openArtifactStreamShared(file, windows.GENERIC_READ, windows.OPEN_EXISTING, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %w", ErrUnsafeStorage, errArtifactIdentityMissing)
		}
		return fmt.Errorf("%w: read artifact identity: %v", ErrUnsafeStorage, err)
	}
	defer stream.Close()
	value, err := io.ReadAll(io.LimitReader(stream, int64(len(artifactID)+1)))
	if err != nil || !bytes.Equal(value, []byte(artifactID)) {
		return fmt.Errorf("%w: %w", ErrUnsafeStorage, errArtifactIdentityInvalid)
	}
	return nil
}

func privateArtifactMatches(file *os.File, artifactID string) (bool, error) {
	stream, err := openArtifactStreamShared(file, windows.GENERIC_READ, windows.OPEN_EXISTING, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer stream.Close()
	value, err := io.ReadAll(io.LimitReader(stream, int64(len(artifactID)+1)))
	if err != nil {
		return false, err
	}
	return bytes.Equal(value, []byte(artifactID)), nil
}

func openArtifactStream(file *os.File, access, disposition uint32) (*os.File, error) {
	return openArtifactStreamShared(file, access, disposition, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE)
}

func openArtifactStreamShared(file *os.File, access, disposition, share uint32) (*os.File, error) {
	if err := verifyHandlePathIdentity(file.Name(), file, false); err != nil {
		return nil, err
	}
	path := artifactStreamPath(file)
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		pointer,
		access,
		share,
		nil,
		disposition,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return nil, err
	}
	stream := os.NewFile(uintptr(handle), path)
	match, identityErr := sameWindowsHandleIdentity(windows.Handle(file.Fd()), handle)
	if identityErr != nil || !match {
		_ = stream.Close()
		if identityErr != nil {
			return nil, fmt.Errorf("%w: compare artifact stream identity: %v", ErrUnsafeStorage, identityErr)
		}
		return nil, fmt.Errorf("%w: artifact stream identity differs from payload", ErrUnsafeStorage)
	}
	return stream, nil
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
	return verifyHandlePathIdentity(filepath.Join(root, rootLeaseName), file, false)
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
	return validateWindowsAncestorSecurity(path)
}

func securePrivatePath(path string, directory bool) error {
	owner, acl, err := privateWindowsSecurity(directory)
	if err != nil {
		return err
	}
	if err := validateWindowsOwner(path, owner); err != nil {
		return err
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		return classified(ErrUnsafeStorage, "protect private Windows DACL", err)
	}
	return validatePrivatePathOwner(path, directory)
}

func makePrivateDirectoryPlatform(path string) (bool, error) {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	security, err := privateWindowsSecurityAttributes(true)
	if err != nil {
		return false, err
	}
	if err := windows.CreateDirectory(pointer, security); err != nil {
		return false, err
	}
	return true, nil
}

func recoverableUnboundArtifactError(err error) bool {
	return errors.Is(err, errArtifactIdentityMissing) || errors.Is(err, errArtifactIdentityInvalid)
}

func securePrivateFile(file *os.File) error {
	owner, acl, err := privateWindowsSecurity(false)
	if err != nil {
		return err
	}
	if err := validateWindowsHandleOwner(file, owner); err != nil {
		return err
	}
	if err := windows.SetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		return classified(ErrUnsafeStorage, "protect private Windows file DACL", err)
	}
	return validateWindowsHandleSecurity(file, false)
}

func validatePrivatePathOwner(path string, directory bool) error {
	owner, expected, err := privateWindowsSecurity(directory)
	if err != nil {
		return err
	}
	security, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect private Windows security", err)
	}
	return validateWindowsSecurity(security, owner, expected)
}

func validatePrivateFileOwner(file *os.File) error {
	var information windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &information); err != nil {
		return err
	}
	if information.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return fmt.Errorf("%w: private file is a reparse point or directory", ErrUnsafeStorage)
	}
	if information.NumberOfLinks != 1 {
		return fmt.Errorf("%w: private file has %d links, want 1", ErrUnsafeStorage, information.NumberOfLinks)
	}
	return validateWindowsHandleSecurity(file, false)
}

func privateWindowsSecurity(directory bool) (*windows.SID, *windows.ACL, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, nil, err
	}
	owner, err := user.User.Sid.Copy()
	if err != nil {
		return nil, nil, err
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return nil, nil, err
	}
	administrators, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, nil, err
	}
	inheritance := uint32(windows.NO_INHERITANCE)
	if directory {
		inheritance = windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT
	}
	entries := make([]windows.EXPLICIT_ACCESS, 0, 3)
	for _, entry := range []struct {
		sid  *windows.SID
		kind windows.TRUSTEE_TYPE
	}{{owner, windows.TRUSTEE_IS_USER}, {system, windows.TRUSTEE_IS_USER}, {administrators, windows.TRUSTEE_IS_GROUP}} {
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.ACCESS_MASK(0x001f01ff),
			AccessMode:        windows.SET_ACCESS,
			Inheritance:       inheritance,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  entry.kind,
				TrusteeValue: windows.TrusteeValueFromSID(entry.sid),
			},
		})
	}
	acl, err := windows.ACLFromEntries(entries, nil)
	return owner, acl, err
}

func privateWindowsSecurityAttributes(directory bool) (*windows.SecurityAttributes, error) {
	descriptor, err := privateWindowsSecurityDescriptor(directory)
	if err != nil {
		return nil, err
	}
	return &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: descriptor,
	}, nil
}

func privateWindowsSecurityDescriptor(directory bool) (*windows.SECURITY_DESCRIPTOR, error) {
	owner, acl, err := privateWindowsSecurity(directory)
	if err != nil {
		return nil, err
	}
	descriptor, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, err
	}
	if err := descriptor.SetOwner(owner, false); err != nil {
		return nil, err
	}
	if err := descriptor.SetDACL(acl, true, false); err != nil {
		return nil, err
	}
	if err := descriptor.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return nil, err
	}
	descriptor, err = descriptor.ToSelfRelative()
	if err != nil {
		return nil, err
	}
	return descriptor, nil
}

func validateWindowsOwner(path string, expected *windows.SID) error {
	security, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect private Windows owner", err)
	}
	owner, _, err := security.Owner()
	if err != nil || !allowedWindowsOwner(owner, expected) {
		return fmt.Errorf("%w: private Windows path has the wrong owner", ErrUnsafeStorage)
	}
	return nil
}

func validateWindowsHandleOwner(file *os.File, expected *windows.SID) error {
	security, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect private Windows file owner", err)
	}
	owner, _, err := security.Owner()
	if err != nil || !allowedWindowsOwner(owner, expected) {
		return fmt.Errorf("%w: private Windows file has the wrong owner", ErrUnsafeStorage)
	}
	return nil
}

func validateWindowsHandleSecurity(file *os.File, directory bool) error {
	owner, expected, err := privateWindowsSecurity(directory)
	if err != nil {
		return err
	}
	security, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect private Windows file security", err)
	}
	return validateWindowsSecurity(security, owner, expected)
}

func validateWindowsSecurity(security *windows.SECURITY_DESCRIPTOR, expectedOwner *windows.SID, expectedACL *windows.ACL) error {
	owner, _, err := security.Owner()
	if err != nil || !allowedWindowsOwner(owner, expectedOwner) {
		return fmt.Errorf("%w: private Windows path has the wrong owner", ErrUnsafeStorage)
	}
	control, _, err := security.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return fmt.Errorf("%w: private Windows DACL is not protected", ErrUnsafeStorage)
	}
	actualACL, _, err := security.DACL()
	if err != nil || !sameWindowsACL(actualACL, expectedACL) {
		return fmt.Errorf("%w: private Windows DACL differs from the service allowlist", ErrUnsafeStorage)
	}
	return nil
}

func allowedWindowsOwner(actual, service *windows.SID) bool {
	if actual == nil {
		return false
	}
	return actual.Equals(service) || actual.IsWellKnown(windows.WinLocalSystemSid) || actual.IsWellKnown(windows.WinBuiltinAdministratorsSid)
}

const trustedInstallerSID = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"

func validateWindowsAncestorSecurity(path string) error {
	security, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect Windows storage ancestor security", err)
	}
	service, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	owner, _, err := security.Owner()
	if err != nil || owner == nil || !allowedWindowsAncestorPrincipal(owner, service.User.Sid) {
		return fmt.Errorf("%w: Windows storage ancestor has an untrusted owner", ErrUnsafeStorage)
	}
	acl, _, err := security.DACL()
	if err != nil || acl == nil {
		return fmt.Errorf("%w: Windows storage ancestor has no DACL", ErrUnsafeStorage)
	}
	return validateWindowsAncestorACL(acl, service.User.Sid)
}

func validateWindowsAncestorACL(acl *windows.ACL, service *windows.SID) error {
	header := (*windowsACLHeader)(unsafe.Pointer(acl))
	if header.Size < uint16(unsafe.Sizeof(windowsACLHeader{})) {
		return fmt.Errorf("%w: malformed Windows storage ancestor DACL", ErrUnsafeStorage)
	}
	bytes := unsafe.Slice((*byte)(unsafe.Pointer(acl)), int(header.Size))
	offset := int(unsafe.Sizeof(windowsACLHeader{}))
	for index := uint16(0); index < header.ACECount; index++ {
		if offset+8 > len(bytes) {
			return fmt.Errorf("%w: malformed Windows storage ancestor ACE", ErrUnsafeStorage)
		}
		aceType, aceFlags := bytes[offset], bytes[offset+1]
		aceSize := int(*(*uint16)(unsafe.Pointer(&bytes[offset+2])))
		if aceSize < 8 || offset+aceSize > len(bytes) {
			return fmt.Errorf("%w: malformed Windows storage ancestor ACE", ErrUnsafeStorage)
		}
		mask := *(*uint32)(unsafe.Pointer(&bytes[offset+4]))
		const dangerous = uint32(windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_ALL | windows.GENERIC_WRITE | 0x40 | 0x02) // FILE_DELETE_CHILD, FILE_WRITE_DATA
		if aceFlags&0x08 == 0 && mask&dangerous != 0 {                                                                                                 // INHERIT_ONLY_ACE does not apply to this directory.
			sidOffset, allowedACE := windowsAllowedACESIDOffset(bytes[offset:offset+aceSize], aceType)
			if allowedACE {
				if sidOffset < 0 || sidOffset >= aceSize {
					return fmt.Errorf("%w: malformed Windows storage ancestor trustee", ErrUnsafeStorage)
				}
				sid := (*windows.SID)(unsafe.Pointer(&bytes[offset+sidOffset]))
				if !sid.IsValid() || sidOffset+sid.Len() > aceSize || !allowedWindowsAncestorPrincipal(sid, service) {
					return fmt.Errorf("%w: Windows storage ancestor grants deletion control to an untrusted principal", ErrUnsafeStorage)
				}
			}
		}
		offset += aceSize
	}
	if offset > len(bytes) {
		return fmt.Errorf("%w: malformed Windows storage ancestor DACL", ErrUnsafeStorage)
	}
	return nil
}

func windowsAllowedACESIDOffset(ace []byte, aceType byte) (int, bool) {
	switch aceType {
	case 0, 9: // ACCESS_ALLOWED_ACE_TYPE, ACCESS_ALLOWED_CALLBACK_ACE_TYPE
		return 8, true
	case 5, 11: // ACCESS_ALLOWED_OBJECT_ACE_TYPE, ACCESS_ALLOWED_CALLBACK_OBJECT_ACE_TYPE
		if len(ace) < 12 {
			return -1, true
		}
		flags := *(*uint32)(unsafe.Pointer(&ace[8]))
		offset := 12
		if flags&1 != 0 {
			offset += 16
		}
		if flags&2 != 0 {
			offset += 16
		}
		return offset, true
	default:
		return 0, false
	}
}

func allowedWindowsAncestorPrincipal(actual, service *windows.SID) bool {
	return actual != nil && (actual.Equals(service) || actual.IsWellKnown(windows.WinLocalSystemSid) || actual.IsWellKnown(windows.WinBuiltinAdministratorsSid) || actual.String() == trustedInstallerSID)
}

type windowsACLHeader struct {
	Revision byte
	_        byte
	Size     uint16
	ACECount uint16
	_        uint16
}

func sameWindowsACL(left, right *windows.ACL) bool {
	if left == nil || right == nil {
		return false
	}
	leftHeader := (*windowsACLHeader)(unsafe.Pointer(left))
	rightHeader := (*windowsACLHeader)(unsafe.Pointer(right))
	if leftHeader.Size == 0 || leftHeader.Size != rightHeader.Size {
		return false
	}
	leftBytes := unsafe.Slice((*byte)(unsafe.Pointer(left)), int(leftHeader.Size))
	rightBytes := unsafe.Slice((*byte)(unsafe.Pointer(right)), int(rightHeader.Size))
	return bytes.Equal(leftBytes, rightBytes)
}

func windowsFileLinkCount(file *os.File) (uint32, error) {
	var information windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &information); err != nil {
		return 0, err
	}
	return information.NumberOfLinks, nil
}

type windowsFileIdentity struct {
	VolumeSerialNumber uint64
	FileID             [16]byte
}

type windowsFileBasicInformation struct {
	CreationTime   int64
	LastAccessTime int64
	LastWriteTime  int64
	ChangeTime     int64
	FileAttributes uint32
	_              uint32
}

func windowsHandleIdentity(handle windows.Handle) (windowsFileIdentity, error) {
	var identity windowsFileIdentity
	err := windows.GetFileInformationByHandleEx(handle, windows.FileIdInfo, (*byte)(unsafe.Pointer(&identity)), uint32(unsafe.Sizeof(identity)))
	return identity, err
}

func sameWindowsHandleIdentity(left, right windows.Handle) (bool, error) {
	leftIdentity, err := windowsHandleIdentity(left)
	if err != nil {
		return false, err
	}
	rightIdentity, err := windowsHandleIdentity(right)
	if err != nil {
		return false, err
	}
	return leftIdentity == rightIdentity, nil
}

func verifyHandlePathIdentity(path string, retained *os.File, directory bool) error {
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	flags := uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if directory {
		flags |= windows.FILE_FLAG_BACKUP_SEMANTICS
	}
	handle, err := windows.CreateFile(pointer, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	var information windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &information); err != nil {
		return err
	}
	if information.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || directory != (information.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) {
		return fmt.Errorf("%w: private path type changed", ErrUnsafeStorage)
	}
	match, err := sameWindowsHandleIdentity(windows.Handle(retained.Fd()), handle)
	if err != nil {
		return err
	}
	if !match {
		return fmt.Errorf("%w: private path identity changed", ErrUnsafeStorage)
	}
	return nil
}
