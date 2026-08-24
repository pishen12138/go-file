//go:build !linux && !windows

package startup

func validateConfigInitParent(string) error { return ErrUnsupportedPlatform }

func renameNoReplace(string, string) error { return ErrUnsupportedPlatform }

func syncConfigDirectory(string) error { return ErrUnsupportedPlatform }
