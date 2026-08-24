//go:build !linux && !windows

package startup

import "os"

func validProductionConfigOwner(os.FileInfo) bool { return false }

func validOpenedProductionConfig(*os.File, os.FileInfo) bool { return false }
