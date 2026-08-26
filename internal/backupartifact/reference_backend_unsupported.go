//go:build !linux

package backupartifact

import "context"

type ReferenceBackend struct{}

func InitReferenceBackend(string, string) (*ReferenceBackend, error) {
	return nil, ErrUnsupportedPlatform
}

func OpenReferenceBackend(string) (*ReferenceBackend, error) {
	return nil, ErrUnsupportedPlatform
}

func ProbeReferenceBackendUnknown(string) error {
	return ErrUnsupportedPlatform
}

func ValidateReferenceBackendForCreate(context.Context, string) (BackendCapabilities, error) {
	return BackendCapabilities{}, ErrUnsupportedPlatform
}

func ReconcileReferenceCommit(context.Context, string, []byte, []byte, *X25519Identity) (VerifyResult, error) {
	return VerifyResult{}, ErrUnsupportedPlatform
}

func (*ReferenceBackend) Close() error {
	return ErrUnsupportedPlatform
}

func (*ReferenceBackend) backupArtifactBackend() {}

func (*ReferenceBackend) Capabilities(context.Context) (BackendCapabilities, error) {
	return BackendCapabilities{}, ErrUnsupportedPlatform
}

func (*ReferenceBackend) BeginCreate(context.Context, []byte) (CreateSession, []byte, error) {
	return nil, nil, ErrUnsupportedPlatform
}

func (*ReferenceBackend) Readback(context.Context, []byte) (Readback, error) {
	return Readback{}, ErrUnsupportedPlatform
}
