//go:build !linux && !windows

package intake

import (
	"errors"
	"os"
)

var errUnsupportedPlatform = errors.New("intake: filesystem operations support only Linux and Windows")

func platformCapacity(string, string) (Capacity, error) { return Capacity{}, errUnsupportedPlatform }
func openExclusivePrivate(string) (*os.File, error)     { return nil, errUnsupportedPlatform }
func openPrivateForVerification(string) (*os.File, error) {
	return nil, errUnsupportedPlatform
}
func renameExclusive(string, string) error              { return errUnsupportedPlatform }
func isExclusiveRenameConflict(error) bool              { return false }
func validatePlacementDirectories(string, string) error { return errUnsupportedPlatform }
func bindPrivateArtifact(*os.File, string) error        { return errUnsupportedPlatform }
func verifyPrivateArtifact(*os.File, string) error      { return errUnsupportedPlatform }
func verifyRootLease(string, *os.File) error            { return errUnsupportedPlatform }
func syncStagedDirectory(string) (Durability, error)    { return "", errUnsupportedPlatform }
func validatePlatformPath(string) error                 { return errUnsupportedPlatform }
func validatePrivatePathOwner(string, bool) error       { return errUnsupportedPlatform }
func validatePrivateFileOwner(*os.File) error           { return errUnsupportedPlatform }
func acquireRootLease(string) (*os.File, error)         { return nil, errUnsupportedPlatform }
func releaseRootLease(file *os.File) error {
	if file == nil {
		return nil
	}
	return file.Close()
}
