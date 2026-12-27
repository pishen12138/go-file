package startup

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func quickParent(root string) bool {
	parent := filepath.Dir(root)
	resolved, err := filepath.EvalSymlinks(parent)
	return err == nil && resolved == parent && safeLinuxFileAncestors(root)
}

func quickDirectory(path string) bool {
	resolved, err := filepath.EvalSymlinks(path)
	var st unix.Stat_t
	return err == nil && resolved == path && unix.Lstat(path, &st) == nil && st.Mode == unix.S_IFDIR|0700 && st.Uid == uint32(os.Geteuid()) && st.Gid == uint32(os.Getegid()) && safeLinuxFileAncestors(filepath.Join(path, "check"))
}

func quickSettings(path string) ([]byte, error) {
	return readStableLinuxFile(path, maximumConfigFileBytes, 0600, true)
}
