//go:build !linux && !windows

package startup

import "os"

func readInstallConsole() (string, []byte, error) { return "", nil, ErrUnsupportedPlatform }

func readHiddenPassword(*os.File) ([]byte, error) { return nil, ErrUnsupportedPlatform }
