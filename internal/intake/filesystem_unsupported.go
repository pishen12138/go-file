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
func snapshotVerifiedPrivateFile(*os.File, int64, string) (*os.File, error) {
	return nil, errUnsupportedPlatform
}
func openPrivateRoot(string) (*privateDirectory, error) { return nil, errUnsupportedPlatform }
func securePrivateDirectory(*os.File) error             { return errUnsupportedPlatform }
func openPrivateDirectory(*os.File, string, string) (*privateDirectory, error) {
	return nil, errUnsupportedPlatform
}
func (*privateDirectory) OpenExclusive(string) (*os.File, error) { return nil, errUnsupportedPlatform }
func (*privateDirectory) OpenForVerification(string) (*os.File, error) {
	return nil, errUnsupportedPlatform
}
func (*privateDirectory) OpenForInspection(string) (*os.File, error) {
	return nil, errUnsupportedPlatform
}
func (*privateDirectory) OpenReader() (*os.File, error) { return nil, errUnsupportedPlatform }
func (*privateDirectory) Remove(string) error           { return errUnsupportedPlatform }
func (*privateDirectory) Sync() (Durability, error)     { return "", errUnsupportedPlatform }
func (*privateDirectory) VerifyPath() error             { return errUnsupportedPlatform }
func (d *privateDirectory) Close() error {
	if d == nil || d.file == nil {
		return nil
	}
	var guardErr error
	if d.guard != nil {
		guardErr = d.guard.Close()
	}
	return errors.Join(guardErr, d.file.Close())
}
func verifyPrivateEntryIdentity(*privateDirectory, string, *os.File) error {
	return errUnsupportedPlatform
}
func removeVerifiedPrivateFile(*privateDirectory, string, *os.File) error {
	return errUnsupportedPlatform
}
func capturePrivateFileState(*os.File) (privateFileState, error) {
	return privateFileState{}, errUnsupportedPlatform
}
func capturePrivateFileIdentity(*os.File) (privateFileIdentity, error) {
	return privateFileIdentity{}, errUnsupportedPlatform
}
func retainPrivateArtifact(*os.File, string) (*privateArtifactGuard, error) {
	return nil, errUnsupportedPlatform
}
func bindAndRetainPrivateArtifact(*os.File, string) (*privateArtifactGuard, error) {
	return nil, errUnsupportedPlatform
}
func createAndRetainPrivateArtifact(*os.File, string) (*privateArtifactGuard, error) {
	return nil, errUnsupportedPlatform
}
func restrictPrivateFile(*os.File) (*os.File, error) { return nil, errUnsupportedPlatform }
func lockPrivatePayload(*os.File) error              { return errUnsupportedPlatform }
func verifyRetainedPrivateArtifact(*os.File, *privateArtifactGuard, string) error {
	return errUnsupportedPlatform
}
func syncVerifiedPrivateFile(*os.File) error { return errUnsupportedPlatform }
func renameExclusive(*privateDirectory, string, *privateDirectory, string) error {
	return errUnsupportedPlatform
}
func renameRetainedExclusive(*os.File, *privateDirectory, string, *privateDirectory, string) error {
	return errUnsupportedPlatform
}
func isExclusiveRenameConflict(error) bool              { return false }
func validatePlacementDirectories(string, string) error { return errUnsupportedPlatform }
func validatePlacementDirectoryHandles(*privateDirectory, *privateDirectory) error {
	return errUnsupportedPlatform
}
func bindPrivateArtifact(*os.File, string) error   { return errUnsupportedPlatform }
func verifyPrivateArtifact(*os.File, string) error { return errUnsupportedPlatform }
func privateArtifactMatches(*os.File, string) (bool, error) {
	return false, errUnsupportedPlatform
}
func verifyRootLease(string, *os.File) error            { return errUnsupportedPlatform }
func syncStagedDirectory(string) (Durability, error)    { return "", errUnsupportedPlatform }
func validatePlatformPath(string) error                 { return errUnsupportedPlatform }
func validatePrivatePathOwner(string, bool) error       { return errUnsupportedPlatform }
func securePrivatePath(string, bool) error              { return errUnsupportedPlatform }
func makePrivateDirectoryPlatform(string) (bool, error) { return false, errUnsupportedPlatform }
func recoverableUnboundArtifactError(error) bool        { return false }
func securePrivateFile(*os.File) error                  { return errUnsupportedPlatform }
func validatePrivateFileOwner(*os.File) error           { return errUnsupportedPlatform }
func acquireRootLease(string) (*os.File, error)         { return nil, errUnsupportedPlatform }
func releaseRootLease(file *os.File) error {
	if file == nil {
		return nil
	}
	return file.Close()
}
