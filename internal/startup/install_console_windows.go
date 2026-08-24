//go:build windows

package startup

import (
	"errors"
	"os"

	"go-file/internal/password"

	"golang.org/x/sys/windows"
)

func readInstallConsole() (string, []byte, error) {
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode); err != nil {
		return "", nil, errors.New("console is unavailable")
	}
	return installConsoleValues(os.Stdin, os.Stderr, readHiddenPassword)
}

func readHiddenPassword(input *os.File) (value []byte, err error) {
	if input == nil {
		return nil, errors.New("console is unavailable")
	}
	handle := windows.Handle(input.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return nil, errors.New("console is unavailable")
	}
	if err := windows.SetConsoleMode(handle, mode&^windows.ENABLE_ECHO_INPUT); err != nil {
		return nil, errors.New("console is unavailable")
	}
	value, err = readConsoleLine(input, password.MaxPasswordLength)
	if restoreErr := windows.SetConsoleMode(handle, mode); restoreErr != nil {
		eraseBytes(value)
		return nil, errors.New("console is unavailable")
	}
	return value, err
}
