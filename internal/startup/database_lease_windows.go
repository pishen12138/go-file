//go:build windows

package startup

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

type sqliteDatabaseLease struct{ file *os.File }

func acquireSQLiteDatabaseLease(source string) (*sqliteDatabaseLease, error) {
	path, err := filepath.Abs(filepath.Clean(source + ".gfp-runtime.lock"))
	if err != nil {
		return nil, err
	}
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(pointer, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	overlapped := new(windows.Overlapped)
	if err := windows.LockFileEx(handle, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, overlapped); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, errDatabaseLeaseHeld
	}
	return &sqliteDatabaseLease{file: os.NewFile(uintptr(handle), path)}, nil
}

func (lease *sqliteDatabaseLease) Close() error {
	if lease == nil || lease.file == nil {
		return nil
	}
	overlapped := new(windows.Overlapped)
	unlockErr := windows.UnlockFileEx(windows.Handle(lease.file.Fd()), 0, 1, 0, overlapped)
	closeErr := lease.file.Close()
	lease.file = nil
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}
