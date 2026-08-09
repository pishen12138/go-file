//go:build !linux

package startup

func readSecretFile(string, int64) ([]byte, error) {
	return nil, ErrUnsupportedPlatform
}
