package backupartifact

import (
	"context"
	"io"
	"sync"
)

type BackendCapabilities struct {
	BackendID         string
	BackendKind       string
	CreateOnly        bool
	ImmutableReadback bool
	ClaimOnce         bool
	OffHost           bool
	ProductionCapable bool
}

type Backend interface {
	backupArtifactBackend()
	Capabilities(context.Context) (BackendCapabilities, error)
	BeginCreate(context.Context, []byte) (CreateSession, []byte, error)
	Readback(context.Context, []byte) (Readback, error)
}

type CreateSession interface {
	io.WriteCloser
	Commit(context.Context, []byte, []byte, []byte) ([]byte, error)
	Abort() error
}

type Readback struct {
	CreateRequest []byte
	Policy        []byte
	Envelope      []byte
	Signature     []byte
	Receipt       []byte
	Response      []byte
	Ciphertext    io.ReadCloser
	claimOnce     func(context.Context, []byte) ([]byte, error)
	finalizeRead  func() error
	finalizeState *readbackFinalizeState
	closeResource func() error
	closeState    *readbackCloseState
}

type readbackFinalizeState struct {
	once sync.Once
	err  error
}

type readbackCloseState struct {
	once sync.Once
	err  error
	fn   func() error
}

func (readback *Readback) Close() error {
	if readback == nil {
		return nil
	}
	if readback.closeState == nil {
		return ErrInvalidRecord
	}
	readback.closeState.once.Do(func() { readback.closeState.err = readback.closeState.fn() })
	return readback.closeState.err
}

func (readback *Readback) claim(ctx context.Context, claim []byte) ([]byte, error) {
	if readback == nil || readback.claimOnce == nil {
		return nil, ErrInvalidRecord
	}
	claimOnce := readback.claimOnce
	readback.claimOnce = nil
	return claimOnce(ctx, claim)
}

func (readback *Readback) finishRead() error {
	if readback == nil || readback.finalizeRead == nil {
		return ErrInvalidRecord
	}
	if readback.finalizeState == nil {
		readback.finalizeState = &readbackFinalizeState{}
	}
	readback.finalizeState.once.Do(func() { readback.finalizeState.err = readback.finalizeRead() })
	return readback.finalizeState.err
}

func (readback *Readback) initializeClose() {
	ciphertext := readback.Ciphertext
	resource := readback.closeResource
	readback.closeState = &readbackCloseState{fn: func() error {
		var closeErr error
		if ciphertext != nil {
			closeErr = ciphertext.Close()
		}
		if resource != nil {
			if err := resource(); closeErr == nil {
				closeErr = err
			}
		}
		return closeErr
	}}
}
