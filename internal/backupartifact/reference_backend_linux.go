//go:build linux

package backupartifact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

const referenceBackendSchema = "GFP_BACKUP_REFERENCE_BACKEND_V1"

var artifactMembers = []string{"ciphertext.age", "create-request.json", "envelope.json", "policy.json", "receipt.json", "signature.json"}

var renameNoReplace = unix.Renameat2

type referenceBackendConfig struct {
	BackendID         string `json:"backend_id"`
	BackendKind       string `json:"backend_kind"`
	ClaimOnce         bool   `json:"claim_once"`
	CreateOnly        bool   `json:"create_only"`
	ImmutableReadback bool   `json:"immutable_readback"`
	OffHost           bool   `json:"off_host"`
	ProductionCapable bool   `json:"production_capable"`
	Schema            string `json:"schema"`
}

type ReferenceBackend struct {
	mu     sync.Mutex
	rootFD int
	config referenceBackendConfig
}

type referenceCreateSession struct {
	backend       *ReferenceBackend
	artifactID    string
	createRequest []byte
	stageID       string
	rootFD        int
	stagingFD     int
	artifactsFD   int
	stageFD       int
	ciphertext    *os.File
	written       uint64
	closed        bool
	committed     bool
}

func InitReferenceBackend(root, backendID string) (*ReferenceBackend, error) {
	if !canonicalAbsolutePath(root) || !validID(backendID) || !safeMember(filepath.Base(root)) || !safeLinuxAncestors(filepath.Dir(root)) {
		return nil, ErrUnsafePath
	}
	parentFD, err := openSecureDirectory(filepath.Dir(root))
	if err != nil {
		return nil, err
	}
	defer unix.Close(parentFD)
	rootName := filepath.Base(root)
	if err := unix.Mkdirat(parentFD, rootName, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, ErrArtifactExists
		}
		return nil, fmt.Errorf("backupartifact: initialize reference backend: %w", err)
	}
	rootFD, err := openDirectoryAt(parentFD, rootName)
	if err != nil {
		_ = unix.Unlinkat(parentFD, rootName, unix.AT_REMOVEDIR)
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			cleanupNewRoot(parentFD, rootFD, rootName)
		}
	}()
	for _, name := range []string{".claim-staging", ".staging", "artifacts", "claims"} {
		if err := unix.Mkdirat(rootFD, name, 0o700); err != nil {
			return nil, fmt.Errorf("backupartifact: initialize reference backend: %w", err)
		}
	}
	config := referenceBackendConfig{
		BackendID: backendID, BackendKind: "reference-filesystem", ClaimOnce: true, CreateOnly: true,
		ImmutableReadback: true, OffHost: false, ProductionCapable: false, Schema: referenceBackendSchema,
	}
	configBytes, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	if err := writeCreateOnlyAt(rootFD, "backend.json", configBytes); err != nil {
		return nil, err
	}
	if err := unix.Fsync(rootFD); err != nil {
		return nil, fmt.Errorf("backupartifact: synchronize reference backend: %w", err)
	}
	if err := unix.Fsync(parentFD); err != nil {
		return nil, fmt.Errorf("backupartifact: synchronize reference backend parent: %w", err)
	}
	if err := unix.Close(rootFD); err != nil {
		return nil, fmt.Errorf("backupartifact: close initialized reference backend: %w", err)
	}
	rootFD = -1
	cleanup = false
	return OpenReferenceBackend(root)
}

func OpenReferenceBackend(root string) (*ReferenceBackend, error) {
	if !canonicalAbsolutePath(root) || !safeLinuxAncestors(filepath.Dir(root)) {
		return nil, ErrUnsafePath
	}
	rootFD, err := openSecureDirectory(root)
	if err != nil {
		return nil, err
	}
	keepOpen := false
	defer func() {
		if !keepOpen {
			_ = unix.Close(rootFD)
		}
	}()
	if err := exactMembersAt(rootFD, []string{".claim-staging", ".staging", "artifacts", "backend.json", "claims"}); err != nil {
		return nil, err
	}
	for _, name := range []string{".claim-staging", ".staging", "artifacts", "claims"} {
		fd, err := openDirectoryAt(rootFD, name)
		if err != nil {
			return nil, err
		}
		if name == ".staging" || name == ".claim-staging" {
			if err := exactMembersAt(fd, nil); err != nil {
				unix.Close(fd)
				return nil, err
			}
		}
		unix.Close(fd)
	}
	configBytes, err := readSmallFileAt(rootFD, "backend.json")
	if err != nil {
		return nil, err
	}
	var config referenceBackendConfig
	if err := decodeCanonical(configBytes, &config); err != nil || config.Schema != referenceBackendSchema || !validID(config.BackendID) ||
		config.BackendKind != "reference-filesystem" || !config.CreateOnly || !config.ImmutableReadback || !config.ClaimOnce || config.OffHost || config.ProductionCapable {
		return nil, ErrInvalidRecord
	}
	keepOpen = true
	return &ReferenceBackend{rootFD: rootFD, config: config}, nil
}

func (*ReferenceBackend) backupArtifactBackend() {}

func (backend *ReferenceBackend) Close() error {
	if backend == nil {
		return nil
	}
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if backend.rootFD < 0 {
		return nil
	}
	err := unix.Close(backend.rootFD)
	backend.rootFD = -1
	return err
}

func (backend *ReferenceBackend) duplicateRoot() (int, error) {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if backend.rootFD < 0 {
		return -1, os.ErrClosed
	}
	fd, err := unix.FcntlInt(uintptr(backend.rootFD), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	if err := validatePrivateDirectoryFD(fd); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func (backend *ReferenceBackend) Capabilities(ctx context.Context) (BackendCapabilities, error) {
	if err := contextError(ctx); err != nil {
		return BackendCapabilities{}, err
	}
	rootFD, err := backend.duplicateRoot()
	if err != nil {
		return BackendCapabilities{}, err
	}
	unix.Close(rootFD)
	return BackendCapabilities{
		BackendID: backend.config.BackendID, BackendKind: backend.config.BackendKind,
		CreateOnly: true, ImmutableReadback: true, ClaimOnce: true, OffHost: false, ProductionCapable: false,
	}, nil
}

func (backend *ReferenceBackend) BeginCreate(ctx context.Context, requestBytes []byte) (CreateSession, []byte, error) {
	if err := contextError(ctx); err != nil {
		return nil, nil, err
	}
	request, err := decodeCreateRequest(requestBytes)
	if err != nil || request.BackendID != backend.config.BackendID {
		return nil, nil, ErrInvalidRecord
	}
	rootFD, err := backend.duplicateRoot()
	if err != nil {
		return nil, nil, err
	}
	stagingFD, err := openDirectoryAt(rootFD, ".staging")
	if err != nil {
		unix.Close(rootFD)
		return nil, nil, err
	}
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		unix.Close(stagingFD)
		unix.Close(rootFD)
		return nil, nil, err
	}
	if existsAt(artifactsFD, request.ArtifactID) {
		closeFDs(artifactsFD, stagingFD, rootFD)
		return nil, nil, ErrArtifactExists
	}
	stageID, err := randomID()
	if err != nil {
		closeFDs(artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	if err := unix.Mkdirat(stagingFD, stageID, 0o700); err != nil {
		closeFDs(artifactsFD, stagingFD, rootFD)
		return nil, nil, fmt.Errorf("backupartifact: create staging directory: %w", err)
	}
	stageFD, err := openDirectoryAt(stagingFD, stageID)
	if err != nil {
		_ = unix.Unlinkat(stagingFD, stageID, unix.AT_REMOVEDIR)
		closeFDs(artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	ciphertextFD, err := openCreateOnlyFileAt(stageFD, "ciphertext.age")
	if err != nil {
		closeFDs(stageFD)
		_ = unix.Unlinkat(stagingFD, stageID, unix.AT_REMOVEDIR)
		closeFDs(artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	readyBytes, err := encodeCreateReady(CreateReady{
		ArtifactID: request.ArtifactID, BackendID: backend.config.BackendID, ProductionCapable: false,
		RequestSHA256: HashCanonical(requestBytes), Schema: CreateReadySchema, StageID: stageID,
	})
	if err != nil {
		unix.Close(ciphertextFD)
		_ = unix.Unlinkat(stageFD, "ciphertext.age", 0)
		closeFDs(stageFD)
		_ = unix.Unlinkat(stagingFD, stageID, unix.AT_REMOVEDIR)
		closeFDs(artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	return &referenceCreateSession{
		backend: backend, artifactID: request.ArtifactID, createRequest: append([]byte(nil), requestBytes...), stageID: stageID,
		rootFD: rootFD, stagingFD: stagingFD, artifactsFD: artifactsFD, stageFD: stageFD,
		ciphertext: os.NewFile(uintptr(ciphertextFD), "ciphertext.age"),
	}, readyBytes, nil
}

func (session *referenceCreateSession) Write(data []byte) (int, error) {
	if session == nil || session.closed || session.ciphertext == nil {
		return 0, os.ErrClosed
	}
	remaining := uint64(maxArtifactCiphertextBytes) - session.written
	if uint64(len(data)) > remaining {
		return 0, ErrArtifactTampered
	}
	written, err := session.ciphertext.Write(data)
	session.written += uint64(written)
	return written, err
}

func (session *referenceCreateSession) Close() error {
	if session == nil || session.closed {
		return nil
	}
	session.closed = true
	if err := session.ciphertext.Sync(); err != nil {
		_ = session.ciphertext.Close()
		return err
	}
	return session.ciphertext.Close()
}

func (session *referenceCreateSession) Abort() error {
	if session == nil || session.committed || session.rootFD < 0 {
		return nil
	}
	if !session.closed && session.ciphertext != nil {
		_ = session.ciphertext.Close()
		session.closed = true
	}
	for _, member := range artifactMembers {
		_ = unix.Unlinkat(session.stageFD, member, 0)
	}
	err := unix.Unlinkat(session.stagingFD, session.stageID, unix.AT_REMOVEDIR)
	_ = unix.Fsync(session.stagingFD)
	session.releaseHandles()
	return err
}

func (session *referenceCreateSession) Commit(ctx context.Context, policyBytes, envelopeBytes, signatureBytes []byte) ([]byte, error) {
	if session == nil || !session.closed || session.committed {
		return nil, ErrInvalidRecord
	}
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	policy, err := DecodePolicy(policyBytes)
	if err != nil || policy.ArtifactID != session.artifactID {
		return nil, ErrInvalidRecord
	}
	envelope, err := decodeEnvelope(envelopeBytes)
	if err != nil {
		return nil, err
	}
	signature, err := decodeSignature(signatureBytes)
	if err != nil {
		return nil, err
	}
	request, err := decodeCreateRequest(session.createRequest)
	if err != nil || request.ArtifactID != policy.ArtifactID || request.PolicySHA256 != HashCanonical(policyBytes) ||
		envelope.ArtifactID != policy.ArtifactID || envelope.PolicySHA256 != HashCanonical(policyBytes) || envelope.PayloadSHA256 != policy.PayloadSHA256 || envelope.PayloadSize != policy.PayloadSize ||
		signature.EnvelopeSHA256 != HashCanonical(envelopeBytes) || signature.KeyID != policy.SigningKeyID {
		return nil, ErrArtifactTampered
	}
	digest, size, err := hashFileAt(session.stageFD, "ciphertext.age")
	if err != nil || digest != envelope.CiphertextSHA256 || size != envelope.CiphertextSize || size != session.written {
		return nil, ErrArtifactTampered
	}
	for name, data := range map[string][]byte{
		"create-request.json": session.createRequest, "policy.json": policyBytes, "envelope.json": envelopeBytes, "signature.json": signatureBytes,
	} {
		if err := writeCreateOnlyAt(session.stageFD, name, data); err != nil {
			return nil, err
		}
	}
	receipt := StorageReceipt{
		ArtifactID: policy.ArtifactID, BackendID: session.backend.config.BackendID, BackendKind: "reference-filesystem",
		CiphertextSHA256: digest, CiphertextSize: size, CreateRequestSHA256: HashCanonical(session.createRequest),
		EnvelopeSHA256: HashCanonical(envelopeBytes), PolicySHA256: HashCanonical(policyBytes), ProductionCapable: false,
		Schema: ReceiptSchema, SignatureSHA256: HashCanonical(signatureBytes),
		StorageRevision: hashParts(session.createRequest, policyBytes, envelopeBytes, signatureBytes, []byte(digest)),
	}
	receiptBytes, err := encodeReceipt(receipt)
	if err != nil {
		return nil, err
	}
	if err := writeCreateOnlyAt(session.stageFD, "receipt.json", receiptBytes); err != nil {
		return nil, err
	}
	if err := exactMembersAt(session.stageFD, artifactMembers); err != nil {
		return nil, err
	}
	if err := unix.Fsync(session.stageFD); err != nil {
		return nil, fmt.Errorf("backupartifact: synchronize staging directory: %w", err)
	}
	if err := renameNoReplace(session.stagingFD, session.stageID, session.artifactsFD, session.artifactID, unix.RENAME_NOREPLACE); err != nil {
		session.committed = true
		defer session.releaseHandles()
		return nil, ErrCommitUnknown
	}
	session.committed = true
	defer session.releaseHandles()
	if err := unix.Fsync(session.stagingFD); err != nil {
		return nil, ErrCommitUnknown
	}
	if err := unix.Fsync(session.artifactsFD); err != nil {
		return nil, ErrCommitUnknown
	}
	return receiptBytes, nil
}

func (session *referenceCreateSession) releaseHandles() {
	closeFDs(session.stageFD, session.artifactsFD, session.stagingFD, session.rootFD)
	session.stageFD = -1
	session.artifactsFD = -1
	session.stagingFD = -1
	session.rootFD = -1
}

func (backend *ReferenceBackend) Readback(ctx context.Context, requestBytes []byte) (Readback, error) {
	if err := contextError(ctx); err != nil {
		return Readback{}, err
	}
	request, err := decodeReadbackRequest(requestBytes)
	if err != nil || request.BackendID != backend.config.BackendID {
		return Readback{}, ErrInvalidRecord
	}
	rootFD, err := backend.duplicateRoot()
	if err != nil {
		return Readback{}, err
	}
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		unix.Close(rootFD)
		return Readback{}, err
	}
	artifactFD, err := openDirectoryAt(artifactsFD, request.ArtifactID)
	if err != nil {
		closeFDs(artifactsFD, rootFD)
		if errors.Is(err, unix.ENOENT) {
			return Readback{}, ErrArtifactNotFound
		}
		return Readback{}, err
	}
	var artifactStat unix.Stat_t
	if err := unix.Fstat(artifactFD, &artifactStat); err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, ErrArtifactTampered
	}
	if err := exactMembersAt(artifactFD, artifactMembers); err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	createRequest, err := readSmallFileAt(artifactFD, "create-request.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	policyBytes, err := readSmallFileAt(artifactFD, "policy.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	envelopeBytes, err := readSmallFileAt(artifactFD, "envelope.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	signatureBytes, err := readSmallFileAt(artifactFD, "signature.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	receiptBytes, err := readSmallFileAt(artifactFD, "receipt.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	policy, policyErr := DecodePolicy(policyBytes)
	envelope, envelopeErr := decodeEnvelope(envelopeBytes)
	signature, signatureErr := decodeSignature(signatureBytes)
	receipt, receiptErr := decodeReceipt(receiptBytes)
	storedRequest, createErr := decodeCreateRequest(createRequest)
	if policyErr != nil || envelopeErr != nil || signatureErr != nil || receiptErr != nil || createErr != nil ||
		policy.ArtifactID != request.ArtifactID || request.PolicySHA256 != HashCanonical(policyBytes) ||
		storedRequest.ArtifactID != request.ArtifactID || storedRequest.BackendID != backend.config.BackendID || storedRequest.PolicySHA256 != HashCanonical(policyBytes) ||
		envelope.ArtifactID != policy.ArtifactID || envelope.PolicySHA256 != HashCanonical(policyBytes) || envelope.PayloadSHA256 != policy.PayloadSHA256 || envelope.PayloadSize != policy.PayloadSize ||
		signature.EnvelopeSHA256 != HashCanonical(envelopeBytes) || signature.KeyID != policy.SigningKeyID ||
		receipt.ArtifactID != request.ArtifactID || receipt.BackendID != backend.config.BackendID || receipt.BackendKind != backend.config.BackendKind || receipt.ProductionCapable || receipt.CreateRequestSHA256 != HashCanonical(createRequest) ||
		receipt.EnvelopeSHA256 != HashCanonical(envelopeBytes) || receipt.PolicySHA256 != HashCanonical(policyBytes) || receipt.SignatureSHA256 != HashCanonical(signatureBytes) ||
		receipt.CiphertextSHA256 != envelope.CiphertextSHA256 || receipt.CiphertextSize != envelope.CiphertextSize ||
		receipt.StorageRevision != hashParts(createRequest, policyBytes, envelopeBytes, signatureBytes, []byte(receipt.CiphertextSHA256)) {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, ErrArtifactTampered
	}
	ciphertextFD, stat, err := openPrivateFileAt(artifactFD, "ciphertext.age", 0)
	if err != nil || stat.Size <= 0 || uint64(stat.Size) != envelope.CiphertextSize || uint64(stat.Size) != receipt.CiphertextSize {
		if err == nil {
			unix.Close(ciphertextFD)
		}
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, ErrArtifactTampered
	}
	claimsFD, err := openDirectoryAt(rootFD, "claims")
	if err != nil {
		unix.Close(ciphertextFD)
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	claimStagingFD, err := openDirectoryAt(rootFD, ".claim-staging")
	if err != nil {
		unix.Close(ciphertextFD)
		closeFDs(claimsFD, artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	responseBytes, err := encodeReadbackResponse(ReadbackResponse{
		ArtifactID: request.ArtifactID, BackendID: backend.config.BackendID, ProductionCapable: false,
		ReceiptSHA256: HashCanonical(receiptBytes), RequestSHA256: HashCanonical(requestBytes), Schema: ReadbackResponseSchema,
		StorageRevision: receipt.StorageRevision,
	})
	if err != nil {
		unix.Close(ciphertextFD)
		closeFDs(claimStagingFD, claimsFD, artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	closeFDs(artifactsFD, rootFD)
	var closeClaims sync.Once
	closeClaimsFD := func() error {
		closeClaims.Do(func() { closeFDs(claimStagingFD, claimsFD, artifactFD) })
		return nil
	}
	finalizeRead := func() error {
		var ciphertextAfter, artifactAfter unix.Stat_t
		if err := unix.Fstat(ciphertextFD, &ciphertextAfter); err != nil || !sameLinuxFile(stat, ciphertextAfter) || hasLinuxACL(ciphertextFD) ||
			unix.Fstat(artifactFD, &artifactAfter) != nil || !sameLinuxFile(artifactStat, artifactAfter) || hasLinuxACL(artifactFD) || exactMembersAt(artifactFD, artifactMembers) != nil {
			return ErrArtifactTampered
		}
		for name, expected := range map[string][]byte{
			"create-request.json": createRequest, "policy.json": policyBytes, "envelope.json": envelopeBytes,
			"signature.json": signatureBytes, "receipt.json": receiptBytes,
		} {
			actual, err := readSmallFileAt(artifactFD, name)
			if err != nil || !equalBytes(actual, expected) {
				return ErrArtifactTampered
			}
		}
		return nil
	}
	claim := func(claimCtx context.Context, claimBytes []byte) ([]byte, error) {
		defer closeClaimsFD()
		if err := contextError(claimCtx); err != nil {
			return nil, err
		}
		var claim Claim
		if err := decodeCanonical(claimBytes, &claim); err != nil {
			return nil, err
		}
		if err := claim.validate(); err != nil || claim.ArtifactID != request.ArtifactID || claim.BackendID != backend.config.BackendID ||
			claim.ReadbackResponseSHA256 != HashCanonical(responseBytes) || claim.ReceiptSHA256 != HashCanonical(receiptBytes) ||
			claim.RegistrySHA256 != request.RegistrySHA256 || claim.StorageRevision != receipt.StorageRevision || !policyHasRecipient(policy, claim.IdentityKeyID) {
			return nil, ErrArtifactTampered
		}
		if err := publishClaim(claimStagingFD, claimsFD, claim, claimBytes); err != nil {
			return nil, err
		}
		return encodeClaimResponse(ClaimResponse{
			ArtifactID: claim.ArtifactID, BackendID: backend.config.BackendID, ClaimID: claim.ClaimID, ProductionCapable: false,
			RequestSHA256: HashCanonical(claimBytes), Schema: ClaimResponseSchema, StorageRevision: receipt.StorageRevision,
		})
	}
	readback := Readback{
		CreateRequest: createRequest, Policy: policyBytes, Envelope: envelopeBytes, Signature: signatureBytes,
		Receipt: receiptBytes, Response: responseBytes, Ciphertext: os.NewFile(uintptr(ciphertextFD), "ciphertext.age"),
		claimOnce: claim, finalizeRead: finalizeRead, closeResource: closeClaimsFD,
	}
	readback.initializeClose()
	return readback, nil
}

func openSecureDirectory(path string) (int, error) {
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, path, how)
	if err != nil {
		return -1, ErrUnsafePath
	}
	if err := validatePrivateDirectoryFD(fd); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func openDirectoryAt(parentFD int, name string) (int, error) {
	if !safeMember(name) {
		return -1, ErrUnsafePath
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(parentFD, name, how)
	if err != nil {
		return -1, err
	}
	if err := validatePrivateDirectoryFD(fd); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func openCreateOnlyFileAt(parentFD int, name string) (int, error) {
	if !safeMember(name) {
		return -1, ErrUnsafePath
	}
	fd, err := unix.Openat(parentFD, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if errors.Is(err, unix.EEXIST) {
		return -1, ErrArtifactExists
	}
	if err != nil {
		return -1, err
	}
	if err := unix.Fchmod(fd, 0o600); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func openPrivateFileAt(parentFD int, name string, maximum int64) (int, unix.Stat_t, error) {
	if !safeMember(name) {
		return -1, unix.Stat_t{}, ErrUnsafePath
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(parentFD, name, how)
	if err != nil {
		return -1, unix.Stat_t{}, err
	}
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Uid != uint32(os.Geteuid()) || stat.Gid != uint32(os.Getegid()) || stat.Nlink != 1 || stat.Mode&0o7777 != 0o600 || stat.Size <= 0 || maximum > 0 && stat.Size > maximum || hasLinuxACL(fd) {
		unix.Close(fd)
		return -1, unix.Stat_t{}, ErrUnsafePath
	}
	return fd, stat, nil
}

func writeCreateOnlyAt(parentFD int, name string, data []byte) error {
	fd, err := openCreateOnlyFileAt(parentFD, name)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), name)
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = unix.Unlinkat(parentFD, name, 0)
		}
	}()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}

func readSmallFileAt(parentFD int, name string) ([]byte, error) {
	fd, before, err := openPrivateFileAt(parentFD, name, maxRecordBytes)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxRecordBytes+1))
	var after unix.Stat_t
	if err != nil || len(data) == 0 || len(data) > maxRecordBytes || unix.Fstat(fd, &after) != nil || !sameLinuxFile(before, after) || hasLinuxACL(fd) {
		return nil, ErrArtifactTampered
	}
	return data, nil
}

func hashFileAt(parentFD int, name string) (string, uint64, error) {
	fd, before, err := openPrivateFileAt(parentFD, name, 0)
	if err != nil {
		return "", 0, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	hash := sha256.New()
	written, err := io.Copy(hash, file)
	var after unix.Stat_t
	if err != nil || written <= 0 || unix.Fstat(fd, &after) != nil || !sameLinuxFile(before, after) || hasLinuxACL(fd) {
		return "", 0, ErrArtifactTampered
	}
	return hex.EncodeToString(hash.Sum(nil)), uint64(written), nil
}

func exactMembersAt(directoryFD int, expected []string) error {
	duplicateFD, err := unix.Openat(directoryFD, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	if err := validatePrivateDirectoryFD(duplicateFD); err != nil {
		unix.Close(duplicateFD)
		return err
	}
	directory := os.NewFile(uintptr(duplicateFD), "directory")
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		return err
	}
	actual := make([]string, len(entries))
	for index, entry := range entries {
		actual[index] = entry.Name()
	}
	sort.Strings(actual)
	want := append([]string(nil), expected...)
	sort.Strings(want)
	if strings.Join(actual, "\n") != strings.Join(want, "\n") {
		return ErrArtifactTampered
	}
	return nil
}

func validatePrivateDirectoryFD(fd int) error {
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || stat.Mode&unix.S_IFMT != unix.S_IFDIR || stat.Uid != uint32(os.Geteuid()) || stat.Gid != uint32(os.Getegid()) || stat.Mode&0o7777 != 0o700 || hasLinuxACL(fd) {
		return ErrUnsafePath
	}
	return nil
}

func safeLinuxAncestors(path string) bool {
	for current := path; ; current = filepath.Dir(current) {
		fd, err := unix.Open(current, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return false
		}
		var stat unix.Stat_t
		statErr := unix.Fstat(fd, &stat)
		acl := hasLinuxACL(fd)
		unix.Close(fd)
		ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
		stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
		if statErr != nil || acl || stat.Mode&unix.S_IFMT != unix.S_IFDIR || !ownerOK || stat.Mode&0o022 != 0 && !stickyRoot {
			return false
		}
		next := filepath.Dir(current)
		if next == current {
			return true
		}
	}
}

func hasLinuxACL(fd int) bool {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		_, err := unix.Fgetxattr(fd, name, nil)
		if err == nil || !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) && !errors.Is(err, unix.EOPNOTSUPP) {
			return true
		}
	}
	return false
}

func sameLinuxFile(left, right unix.Stat_t) bool {
	return left.Dev == right.Dev && left.Ino == right.Ino && left.Mode == right.Mode && left.Uid == right.Uid && left.Gid == right.Gid &&
		left.Nlink == right.Nlink && left.Size == right.Size && left.Mtim == right.Mtim && left.Ctim == right.Ctim
}

func safeMember(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

func existsAt(parentFD int, name string) bool {
	var stat unix.Stat_t
	return unix.Fstatat(parentFD, name, &stat, unix.AT_SYMLINK_NOFOLLOW) == nil
}

func publishClaim(stagingFD, claimsFD int, claim Claim, claimBytes []byte) error {
	stageID, err := randomID()
	if err != nil {
		return err
	}
	stageName := stageID + ".json"
	finalName := claim.ArtifactID + ".json"
	if err := writeCreateOnlyAt(stagingFD, stageName, claimBytes); err != nil {
		return err
	}
	stored, err := readSmallFileAt(stagingFD, stageName)
	if err != nil || !equalBytes(stored, claimBytes) {
		_ = removeClaimStage(stagingFD, stageName)
		return ErrArtifactTampered
	}
	if err := unix.Fsync(stagingFD); err != nil {
		return ErrClaimUnknown
	}
	if err := renameNoReplace(stagingFD, stageName, claimsFD, finalName, unix.RENAME_NOREPLACE); err != nil {
		if !errors.Is(err, unix.EEXIST) {
			return ErrClaimUnknown
		}
		outcome := validateExistingClaim(claimsFD, finalName, claim)
		if err := removeClaimStage(stagingFD, stageName); err != nil {
			return ErrClaimUnknown
		}
		if err := unix.Fsync(claimsFD); err != nil {
			return ErrClaimUnknown
		}
		return outcome
	}
	if err := unix.Fsync(stagingFD); err != nil {
		return ErrClaimUnknown
	}
	if err := unix.Fsync(claimsFD); err != nil {
		return ErrClaimUnknown
	}
	return nil
}

func removeClaimStage(stagingFD int, name string) error {
	if err := unix.Unlinkat(stagingFD, name, 0); err != nil {
		return err
	}
	return unix.Fsync(stagingFD)
}

func validateExistingClaim(claimsFD int, name string, expected Claim) error {
	data, err := readSmallFileAt(claimsFD, name)
	if err != nil {
		return ErrArtifactTampered
	}
	var existing Claim
	if err := decodeCanonical(data, &existing); err != nil || existing.validate() != nil ||
		existing.ArtifactID != expected.ArtifactID || existing.BackendID != expected.BackendID ||
		existing.IdentityKeyID != expected.IdentityKeyID || existing.ReceiptSHA256 != expected.ReceiptSHA256 ||
		existing.RegistrySHA256 != expected.RegistrySHA256 || existing.StorageRevision != expected.StorageRevision {
		return ErrArtifactTampered
	}
	if existing.ClaimID == expected.ClaimID {
		return nil
	}
	return ErrReplay
}

func canonicalAbsolutePath(path string) bool {
	return path != "" && filepath.IsAbs(path) && filepath.Clean(path) == path
}

func closeFDs(descriptors ...int) {
	for _, descriptor := range descriptors {
		if descriptor >= 0 {
			_ = unix.Close(descriptor)
		}
	}
}

func cleanupNewRoot(parentFD, rootFD int, rootName string) {
	if rootFD >= 0 {
		_ = unix.Unlinkat(rootFD, "backend.json", 0)
		_ = unix.Unlinkat(rootFD, ".claim-staging", unix.AT_REMOVEDIR)
		_ = unix.Unlinkat(rootFD, "claims", unix.AT_REMOVEDIR)
		_ = unix.Unlinkat(rootFD, "artifacts", unix.AT_REMOVEDIR)
		_ = unix.Unlinkat(rootFD, ".staging", unix.AT_REMOVEDIR)
		_ = unix.Close(rootFD)
	}
	_ = unix.Unlinkat(parentFD, rootName, unix.AT_REMOVEDIR)
}
