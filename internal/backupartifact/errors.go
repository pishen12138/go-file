package backupartifact

import "errors"

var (
	ErrInvalidRecord       = errors.New("backupartifact: invalid closed record")
	ErrInvalidPayload      = errors.New("backupartifact: invalid application payload")
	ErrNonCanonicalRecord  = errors.New("backupartifact: record is not canonical")
	ErrInvalidKey          = errors.New("backupartifact: invalid key material")
	ErrKeyNotActive        = errors.New("backupartifact: key is not active")
	ErrKeyRevoked          = errors.New("backupartifact: key is revoked")
	ErrKeyPurpose          = errors.New("backupartifact: key purpose mismatch")
	ErrArtifactExists      = errors.New("backupartifact: artifact already exists")
	ErrArtifactNotFound    = errors.New("backupartifact: artifact not found")
	ErrArtifactTampered    = errors.New("backupartifact: artifact verification failed")
	ErrIncorrectRecipient  = errors.New("backupartifact: identity is not an artifact recipient")
	ErrReplay              = errors.New("backupartifact: artifact claim already exists")
	ErrBackendBusy         = errors.New("backupartifact: reference backend is already in use")
	ErrUnsafePath          = errors.New("backupartifact: unsafe reference backend path")
	ErrReferenceOnly       = errors.New("backupartifact: backend is not production capable")
	ErrStagingUnknown      = errors.New("backupartifact: artifact staging cleanup outcome is unknown")
	ErrCommitUnknown       = errors.New("backupartifact: artifact commit outcome is unknown")
	ErrClaimUnknown        = errors.New("backupartifact: artifact claim outcome is unknown")
	ErrUnsupportedPlatform = errors.New("backupartifact: reference backend is unsupported on this platform")
)
