//go:build linux

package startup

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestSafeLinuxSQLiteAncestorOwnershipChain(t *testing.T) {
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
		{name: "attacker owned read only ancestor", uid: 2000, mode: unix.S_IFDIR | 0755},
		{name: "attacker owned sticky ancestor", uid: 2000, mode: unix.S_IFDIR | unix.S_ISVTX | 0777},
		{name: "root writable non sticky ancestor", uid: 0, mode: unix.S_IFDIR | 0777},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stat := unix.Stat_t{Uid: test.uid, Mode: test.mode}
			if got := safeLinuxSQLiteAncestor(stat, serviceUID); got != test.want {
				t.Fatalf("safeLinuxSQLiteAncestor(uid=%d, mode=%#o) = %v, want %v", test.uid, test.mode, got, test.want)
			}
		})
	}
}
