package backupartifact

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"sync"
)

type memoryArtifact struct {
	createRequest []byte
	policy        []byte
	envelope      []byte
	signature     []byte
	receipt       []byte
	ciphertext    []byte
}

type memoryBackend struct {
	mu       sync.Mutex
	artifact *memoryArtifact
	staging  bool
	claimed  bool
	unknown  error
}

type memoryCreateSession struct {
	backend       *memoryBackend
	createRequest []byte
	ciphertext    bytes.Buffer
	closed        bool
}

type forgedReceiptBackend struct {
	*memoryBackend
}

type forgedReceiptSession struct {
	CreateSession
}

type suffixBackend struct {
	*memoryBackend
	suffix *countedByteReader
}

type transformCiphertextBackend struct {
	*memoryBackend
	transform func(io.ReadCloser) io.ReadCloser
}

type forgedClaimResponseBackend struct {
	*memoryBackend
}

type lifecycleBackend struct {
	*memoryBackend
	abortErr  error
	commitErr error
	aborts    int
}

type lifecycleSession struct {
	CreateSession
	backend *lifecycleBackend
}

type combinedReadCloser struct {
	io.Reader
	closer io.Closer
}

func newMemoryBackend() *memoryBackend {
	return &memoryBackend{}
}

func (*memoryBackend) backupArtifactBackend() {}

func (backend *memoryBackend) Capabilities(ctx context.Context) (BackendCapabilities, error) {
	if err := contextError(ctx); err != nil {
		return BackendCapabilities{}, err
	}
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if backend.unknown != nil {
		return BackendCapabilities{}, backend.unknown
	}
	return BackendCapabilities{
		BackendID: testBackendID, BackendKind: "reference-filesystem", CreateOnly: true,
		ImmutableReadback: true, ClaimOnce: true, OffHost: false, ProductionCapable: false,
	}, nil
}

func (backend *memoryBackend) BeginCreate(ctx context.Context, requestBytes []byte) (CreateSession, []byte, error) {
	if err := contextError(ctx); err != nil {
		return nil, nil, err
	}
	request, err := decodeCreateRequest(requestBytes)
	if err != nil || request.BackendID != testBackendID {
		return nil, nil, ErrInvalidRecord
	}
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if backend.unknown != nil {
		return nil, nil, backend.unknown
	}
	if backend.artifact != nil || backend.staging {
		return nil, nil, ErrArtifactExists
	}
	backend.staging = true
	ready, err := encodeCreateReady(CreateReady{
		ArtifactID: request.ArtifactID, BackendID: testBackendID, ProductionCapable: false,
		RequestSHA256: HashCanonical(requestBytes), Schema: CreateReadySchema, StageID: "ffeeddccbbaa00998877665544332211",
	})
	if err != nil {
		backend.staging = false
		return nil, nil, err
	}
	return &memoryCreateSession{backend: backend, createRequest: append([]byte(nil), requestBytes...)}, ready, nil
}

func (session *memoryCreateSession) Write(data []byte) (int, error) {
	if session.closed {
		return 0, io.ErrClosedPipe
	}
	return session.ciphertext.Write(data)
}

func (session *memoryCreateSession) Close() error {
	if session.closed {
		return nil
	}
	session.closed = true
	return nil
}

func (session *memoryCreateSession) Abort() error {
	session.backend.mu.Lock()
	defer session.backend.mu.Unlock()
	session.backend.staging = false
	return nil
}

func (session *memoryCreateSession) Commit(ctx context.Context, policyBytes, envelopeBytes, signatureBytes []byte) ([]byte, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if !session.closed {
		return nil, ErrInvalidRecord
	}
	request, requestErr := decodeCreateRequest(session.createRequest)
	policy, policyErr := DecodePolicy(policyBytes)
	envelope, envelopeErr := decodeEnvelope(envelopeBytes)
	signature, signatureErr := decodeSignature(signatureBytes)
	digest := sha256.Sum256(session.ciphertext.Bytes())
	ciphertextHash := hex.EncodeToString(digest[:])
	if requestErr != nil || policyErr != nil || envelopeErr != nil || signatureErr != nil || request.ArtifactID != policy.ArtifactID ||
		request.PolicySHA256 != HashCanonical(policyBytes) || envelope.ArtifactID != policy.ArtifactID || envelope.PolicySHA256 != HashCanonical(policyBytes) ||
		envelope.PayloadSHA256 != policy.PayloadSHA256 || envelope.PayloadSize != policy.PayloadSize || envelope.CiphertextSHA256 != ciphertextHash ||
		envelope.CiphertextSize != uint64(session.ciphertext.Len()) || signature.EnvelopeSHA256 != HashCanonical(envelopeBytes) || signature.KeyID != policy.SigningKeyID {
		return nil, ErrArtifactTampered
	}
	receiptBytes, err := encodeReceipt(StorageReceipt{
		ArtifactID: policy.ArtifactID, BackendID: testBackendID, BackendKind: "reference-filesystem",
		CiphertextSHA256: ciphertextHash, CiphertextSize: uint64(session.ciphertext.Len()), CreateRequestSHA256: HashCanonical(session.createRequest),
		EnvelopeSHA256: HashCanonical(envelopeBytes), PolicySHA256: HashCanonical(policyBytes), ProductionCapable: false,
		Schema: ReceiptSchema, SignatureSHA256: HashCanonical(signatureBytes),
		StorageRevision: hashParts(session.createRequest, policyBytes, envelopeBytes, signatureBytes, []byte(ciphertextHash)),
	})
	if err != nil {
		return nil, err
	}
	session.backend.mu.Lock()
	defer session.backend.mu.Unlock()
	if session.backend.artifact != nil {
		return nil, ErrArtifactExists
	}
	session.backend.artifact = &memoryArtifact{
		createRequest: append([]byte(nil), session.createRequest...), policy: append([]byte(nil), policyBytes...),
		envelope: append([]byte(nil), envelopeBytes...), signature: append([]byte(nil), signatureBytes...),
		receipt: append([]byte(nil), receiptBytes...), ciphertext: append([]byte(nil), session.ciphertext.Bytes()...),
	}
	session.backend.staging = false
	return receiptBytes, nil
}

func (session *memoryCreateSession) FinalizeCommit(valid bool) error {
	if !valid {
		session.backend.mu.Lock()
		session.backend.unknown = ErrCommitUnknown
		session.backend.mu.Unlock()
		return ErrCommitUnknown
	}
	return nil
}

func (backend *memoryBackend) Readback(ctx context.Context, requestBytes []byte) (Readback, error) {
	if err := contextError(ctx); err != nil {
		return Readback{}, err
	}
	request, err := decodeReadbackRequest(requestBytes)
	if err != nil || request.BackendID != testBackendID {
		return Readback{}, ErrInvalidRecord
	}
	backend.mu.Lock()
	if backend.unknown != nil {
		backend.mu.Unlock()
		return Readback{}, backend.unknown
	}
	if backend.artifact == nil {
		backend.mu.Unlock()
		return Readback{}, ErrArtifactNotFound
	}
	artifact := *backend.artifact
	artifact.createRequest = append([]byte(nil), artifact.createRequest...)
	artifact.policy = append([]byte(nil), artifact.policy...)
	artifact.envelope = append([]byte(nil), artifact.envelope...)
	artifact.signature = append([]byte(nil), artifact.signature...)
	artifact.receipt = append([]byte(nil), artifact.receipt...)
	artifact.ciphertext = append([]byte(nil), artifact.ciphertext...)
	backend.mu.Unlock()
	policy, policyErr := DecodePolicy(artifact.policy)
	receipt, receiptErr := decodeReceipt(artifact.receipt)
	if policyErr != nil || receiptErr != nil || request.ArtifactID != policy.ArtifactID || request.PolicySHA256 != HashCanonical(artifact.policy) {
		return Readback{}, ErrArtifactTampered
	}
	response, err := encodeReadbackResponse(ReadbackResponse{
		ArtifactID: request.ArtifactID, BackendID: testBackendID, ProductionCapable: false,
		ReceiptSHA256: HashCanonical(artifact.receipt), RequestSHA256: HashCanonical(requestBytes), Schema: ReadbackResponseSchema,
		StorageRevision: receipt.StorageRevision,
	})
	if err != nil {
		return Readback{}, err
	}
	claimOnce := func(claimCtx context.Context, claimBytes []byte) ([]byte, error) {
		if err := contextError(claimCtx); err != nil {
			return nil, err
		}
		var claim Claim
		if err := decodeCanonical(claimBytes, &claim); err != nil {
			return nil, err
		}
		if err := claim.validate(); err != nil || claim.ArtifactID != request.ArtifactID || claim.BackendID != testBackendID ||
			claim.ReadbackResponseSHA256 != HashCanonical(response) || claim.ReceiptSHA256 != HashCanonical(artifact.receipt) ||
			claim.RegistrySHA256 != request.RegistrySHA256 || claim.StorageRevision != receipt.StorageRevision || !policyHasRecipient(policy, claim.IdentityKeyID) {
			return nil, ErrArtifactTampered
		}
		backend.mu.Lock()
		defer backend.mu.Unlock()
		if backend.claimed {
			return nil, ErrReplay
		}
		backend.claimed = true
		return encodeClaimResponse(ClaimResponse{
			ArtifactID: claim.ArtifactID, BackendID: testBackendID, ClaimID: claim.ClaimID, ProductionCapable: false,
			RequestSHA256: HashCanonical(claimBytes), Schema: ClaimResponseSchema, StorageRevision: receipt.StorageRevision,
		})
	}
	readback := Readback{
		CreateRequest: artifact.createRequest, Policy: artifact.policy, Envelope: artifact.envelope, Signature: artifact.signature,
		Receipt: artifact.receipt, Response: response, Ciphertext: io.NopCloser(bytes.NewReader(artifact.ciphertext)),
		claimOnce: claimOnce, finalizeRead: func() error { return nil },
		markClaimUnknown: func() {
			backend.mu.Lock()
			backend.unknown = ErrClaimUnknown
			backend.mu.Unlock()
		},
	}
	readback.initializeClose()
	return readback, nil
}

func (backend *memoryBackend) tamperCiphertext(testingT interface {
	Helper()
	Fatal(...any)
}) {
	testingT.Helper()
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if backend.artifact == nil || len(backend.artifact.ciphertext) == 0 {
		testingT.Fatal("artifact ciphertext is unavailable")
	}
	backend.artifact.ciphertext[len(backend.artifact.ciphertext)-1] ^= 1
}

func (backend *forgedReceiptBackend) BeginCreate(ctx context.Context, request []byte) (CreateSession, []byte, error) {
	session, ready, err := backend.memoryBackend.BeginCreate(ctx, request)
	if err != nil {
		return nil, nil, err
	}
	return &forgedReceiptSession{CreateSession: session}, ready, nil
}

func (session *forgedReceiptSession) Commit(ctx context.Context, policy, envelope, signature []byte) ([]byte, error) {
	receiptBytes, err := session.CreateSession.Commit(ctx, policy, envelope, signature)
	if err != nil {
		return nil, err
	}
	receipt, err := decodeReceipt(receiptBytes)
	if err != nil {
		return nil, err
	}
	receipt.CiphertextSize++
	return encodeReceipt(receipt)
}

func (backend *suffixBackend) Readback(ctx context.Context, request []byte) (Readback, error) {
	readback, err := backend.memoryBackend.Readback(ctx, request)
	if err != nil {
		return Readback{}, err
	}
	original := readback.Ciphertext
	readback.Ciphertext = &combinedReadCloser{Reader: io.MultiReader(original, backend.suffix), closer: original}
	readback.initializeClose()
	return readback, nil
}

func (backend *transformCiphertextBackend) Readback(ctx context.Context, request []byte) (Readback, error) {
	readback, err := backend.memoryBackend.Readback(ctx, request)
	if err != nil {
		return Readback{}, err
	}
	readback.Ciphertext = backend.transform(readback.Ciphertext)
	readback.initializeClose()
	return readback, nil
}

func (backend *forgedClaimResponseBackend) Readback(ctx context.Context, request []byte) (Readback, error) {
	readback, err := backend.memoryBackend.Readback(ctx, request)
	if err != nil {
		return Readback{}, err
	}
	claim := readback.claimOnce
	readback.claimOnce = func(ctx context.Context, request []byte) ([]byte, error) {
		response, err := claim(ctx, request)
		if err != nil {
			return nil, err
		}
		return append(response, '\n'), nil
	}
	return readback, nil
}

func (backend *lifecycleBackend) BeginCreate(ctx context.Context, request []byte) (CreateSession, []byte, error) {
	session, ready, err := backend.memoryBackend.BeginCreate(ctx, request)
	if err != nil {
		return nil, nil, err
	}
	return &lifecycleSession{CreateSession: session, backend: backend}, ready, nil
}

func (session *lifecycleSession) Abort() error {
	session.backend.aborts++
	if session.backend.abortErr != nil {
		return session.backend.abortErr
	}
	return session.CreateSession.Abort()
}

func (session *lifecycleSession) Commit(ctx context.Context, policy, envelope, signature []byte) ([]byte, error) {
	if session.backend.commitErr != nil {
		return nil, session.backend.commitErr
	}
	return session.CreateSession.Commit(ctx, policy, envelope, signature)
}

func (session *lifecycleSession) FinalizeCommit(valid bool) error {
	return session.CreateSession.FinalizeCommit(valid)
}

func (reader *combinedReadCloser) Close() error {
	return reader.closer.Close()
}

var _ Backend = (*memoryBackend)(nil)
var _ Backend = (*forgedReceiptBackend)(nil)
var _ Backend = (*suffixBackend)(nil)
var _ Backend = (*transformCiphertextBackend)(nil)
var _ Backend = (*forgedClaimResponseBackend)(nil)
var _ Backend = (*lifecycleBackend)(nil)
var _ CreateSession = (*memoryCreateSession)(nil)
var _ CreateSession = (*lifecycleSession)(nil)
