//go:build windows

package startup

import (
	"fmt"
	"io"
	"os"
)

func readMySQLCAFile(path string, maximum int64) ([]byte, error) {
	pathInfo, err := os.Lstat(path)
	if err != nil || isLinkOrReparsePoint(pathInfo) || !pathInfo.Mode().IsRegular() || pathInfo.Size() < 1 || pathInfo.Size() > maximum {
		return nil, fmt.Errorf("unsafe MySQL CA file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	openInfo, err := file.Stat()
	if err != nil || !openInfo.Mode().IsRegular() || !os.SameFile(pathInfo, openInfo) {
		return nil, fmt.Errorf("MySQL CA file changed before reading")
	}
	contents, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(contents)) > maximum {
		return nil, fmt.Errorf("read MySQL CA file")
	}
	after, err := file.Stat()
	if err != nil || !os.SameFile(openInfo, after) || openInfo.Size() != after.Size() || !openInfo.ModTime().Equal(after.ModTime()) {
		return nil, fmt.Errorf("MySQL CA file changed while reading")
	}
	return contents, nil
}
