//go:build linux

package intake

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLinuxIntakeRejectsNonPrivateRootMode(t *testing.T) {
	root := filepath.Join(t.TempDir(), "intake")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0755); err != nil {
		t.Fatal(err)
	}
	service, err := New(root, newFakeStore(), goodCapacity(), newFakeAudit(), &sequenceReader{}, Options{})
	if service != nil {
		_ = service.Close()
	}
	if service != nil || !errors.Is(err, ErrUnsafeStorage) {
		t.Fatalf("New(0755 root) = %v, %v; want ErrUnsafeStorage", service, err)
	}
}

func TestSafeLinuxStorageAncestorOwnershipChain(t *testing.T) {
	const serviceUID = uint32(1000)
	tests := []struct {
		name string
		uid  uint32
		mode uint32
		want bool
	}{
		{name: "root filesystem", uid: 0, mode: unix.S_IFDIR | 0755, want: true},
		{name: "root owned var", uid: 0, mode: unix.S_IFDIR | 0755, want: true},
		{name: "root owned sticky var tmp", uid: 0, mode: unix.S_IFDIR | unix.S_ISVTX | 0777, want: true},
		{name: "service private chain", uid: serviceUID, mode: unix.S_IFDIR | 0700, want: true},
		{name: "attacker owned 0755 ancestor", uid: 2000, mode: unix.S_IFDIR | 0755},
		{name: "attacker owned sticky ancestor", uid: 2000, mode: unix.S_IFDIR | unix.S_ISVTX | 0777},
		{name: "service writable non sticky ancestor", uid: serviceUID, mode: unix.S_IFDIR | 0770},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stat := unix.Stat_t{Uid: test.uid, Mode: test.mode}
			if got := safeLinuxStorageAncestor(stat, serviceUID); got != test.want {
				t.Fatalf("safeLinuxStorageAncestor(uid=%d, mode=%#o) = %v, want %v", test.uid, test.mode, got, test.want)
			}
		})
	}
}
