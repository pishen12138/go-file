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

func TestSafeLinuxMySQLCA(t *testing.T) {
	const serviceUID = uint32(1000)
	const serviceGID = uint32(1000)
	tests := []struct {
		name string
		stat unix.Stat_t
		want bool
	}{
		{name: "root read only", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFREG | 0444, Nlink: 1, Size: 100}, want: true},
		{name: "service read only", stat: unix.Stat_t{Uid: serviceUID, Gid: serviceGID, Mode: unix.S_IFREG | 0400, Nlink: 1, Size: 100}, want: true},
		{name: "service writable", stat: unix.Stat_t{Uid: serviceUID, Gid: serviceGID, Mode: unix.S_IFREG | 0600, Nlink: 1, Size: 100}},
		{name: "owner group mismatch", stat: unix.Stat_t{Uid: serviceUID, Gid: 2000, Mode: unix.S_IFREG | 0400, Nlink: 1, Size: 100}},
		{name: "other owner", stat: unix.Stat_t{Uid: 2000, Gid: serviceGID, Mode: unix.S_IFREG | 0444, Nlink: 1, Size: 100}},
		{name: "noncanonical read only mode", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFREG | 0440, Nlink: 1, Size: 100}},
		{name: "multiple links", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFREG | 0444, Nlink: 2, Size: 100}},
		{name: "directory", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFDIR | 0555, Nlink: 1, Size: 100}},
		{name: "empty", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFREG | 0444, Nlink: 1}},
		{name: "too large", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFREG | 0444, Nlink: 1, Size: 101}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := safeLinuxMySQLCA(test.stat, serviceUID, serviceGID, 100); got != test.want {
				t.Fatalf("safeLinuxMySQLCA(%#v) = %v, want %v", test.stat, got, test.want)
			}
		})
	}
}

func TestSafeLinuxMySQLCAAncestor(t *testing.T) {
	const serviceUID = uint32(1000)
	const serviceGID = uint32(1000)
	tests := []struct {
		name string
		stat unix.Stat_t
		want bool
	}{
		{name: "root directory", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFDIR | 0755}, want: true},
		{name: "service directory", stat: unix.Stat_t{Uid: serviceUID, Gid: serviceGID, Mode: unix.S_IFDIR | 0700}, want: true},
		{name: "root sticky temporary directory", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFDIR | unix.S_ISVTX | 0777}, want: true},
		{name: "root writable", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFDIR | 0777}},
		{name: "owner group mismatch", stat: unix.Stat_t{Uid: serviceUID, Gid: 2000, Mode: unix.S_IFDIR | 0700}},
		{name: "other owner", stat: unix.Stat_t{Uid: 2000, Gid: serviceGID, Mode: unix.S_IFDIR | 0755}},
		{name: "regular file", stat: unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFREG | 0555}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := safeLinuxMySQLCAAncestor(test.stat, serviceUID, serviceGID); got != test.want {
				t.Fatalf("safeLinuxMySQLCAAncestor(%#v) = %v, want %v", test.stat, got, test.want)
			}
		})
	}
}
