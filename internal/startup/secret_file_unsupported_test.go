//go:build !linux

package startup

import (
	"errors"
	"testing"
)

func TestSecretFilesFailClosedOnUnsupportedPlatforms(t *testing.T) {
	contents, err := readSecretFile("ignored", 64)
	if contents != nil || !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("readSecretFile() = %q, %v", contents, err)
	}
}
