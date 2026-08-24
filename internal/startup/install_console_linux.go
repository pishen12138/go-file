//go:build linux

package startup

import (
	"errors"
	"os"

	"go-file/internal/password"

	"golang.org/x/sys/unix"
)

func readInstallConsole() (string, []byte, error) {
	if _, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS); err != nil {
		return "", nil, errors.New("console is unavailable")
	}
	return installConsoleValues(os.Stdin, os.Stderr, readHiddenPassword)
}

func readHiddenPassword(input *os.File) (value []byte, err error) {
	if input == nil {
		return nil, errors.New("console is unavailable")
	}
	fd := int(input.Fd())
	state, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, errors.New("console is unavailable")
	}
	hidden := *state
	hidden.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &hidden); err != nil {
		return nil, errors.New("console is unavailable")
	}
	value, err = readConsoleLine(input, password.MaxPasswordLength)
	if restoreErr := unix.IoctlSetTermios(fd, unix.TCSETS, state); restoreErr != nil {
		eraseBytes(value)
		return nil, errors.New("console is unavailable")
	}
	return value, err
}
