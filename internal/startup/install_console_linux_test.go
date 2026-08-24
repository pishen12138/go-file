//go:build linux

package startup

import (
	"os"
	"testing"
)

func TestReadHiddenPasswordRejectsNonTTY(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "not-a-tty")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if value, err := readHiddenPassword(file); err == nil || len(value) != 0 {
		eraseBytes(value)
		t.Fatalf("readHiddenPassword(non-TTY) = %q, %v", value, err)
	}
}
