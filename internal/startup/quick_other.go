//go:build !linux

package startup

func quickParent(string) bool { return false }

func quickDirectory(string) bool           { return false }
func quickSettings(string) ([]byte, error) { return nil, ErrUnsupportedPlatform }
