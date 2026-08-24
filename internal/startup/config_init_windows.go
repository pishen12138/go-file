//go:build windows

package startup

import (
	"golang.org/x/sys/windows"
)

func renameNoReplace(oldPath, newPath string) error {
	oldPointer, err := windows.UTF16PtrFromString(oldPath)
	if err != nil {
		return err
	}
	newPointer, err := windows.UTF16PtrFromString(newPath)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(oldPointer, newPointer, windows.MOVEFILE_WRITE_THROUGH)
}

func validateConfigInitParent(string) error { return ErrUnsupportedPlatform }

func syncConfigDirectory(string) error { return nil }
