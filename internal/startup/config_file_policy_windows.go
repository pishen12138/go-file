//go:build windows

package startup

import "os"

func validProductionConfigOwner(info os.FileInfo) bool {
	return info.Mode().IsRegular()
}

func validOpenedProductionConfig(file *os.File, info os.FileInfo) bool {
	return file != nil && info.Mode().IsRegular()
}
