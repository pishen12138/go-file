package backupartifact

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"

	"filippo.io/age"
)

const signatureDomain = "gfp:backup-artifact-envelope:v1\n"

type Service struct {
	backend       Backend
	registry      KeyRegistry
	registryBytes []byte
}

type SealResult struct {
	ArtifactID        string
	Envelope          []byte
	ProductionCapable bool
	Receipt           []byte
	Signature         []byte
}

type VerifyResult struct {
	ArtifactID        string
	Claimed           bool
	IdentityKeyID     string
	ProductionCapable bool
}

func NewService(backend Backend, registryBytes []byte) (*Service, error) {
	if backend == nil {
		return nil, errors.New("backupartifact: backend is required")
	}
	registry, err := DecodeKeyRegistry(registryBytes)
	if err != nil {
		return nil, err
	}
	return &Service{backend: backend, registry: registry, registryBytes: append([]byte(nil), registryBytes...)}, nil
}

func ValidatePolicy(policyBytes, registryBytes []byte) error {
	registry, err := DecodeKeyRegistry(registryBytes)
	if err != nil {
		return err
	}
	policy, err := DecodePolicy(policyBytes)
	if err != nil {
		return err
	}
	if _, err := policyRecipients(policy, registry, false); err != nil {
		return err
	}
	_, err = registrySigningPublicKey(registry, policy.SigningKeyID)
	return err
}

func (service *Service) Seal(ctx context.Context, policyBytes []byte, payload io.Reader, signingKey *BackupSigningKey) (result SealResult, resultErr error) {
	if ctx == nil || payload == nil {
		return SealResult{}, ErrInvalidRecord
	}
	return service.seal(ctx, policyBytes, signingKey, func(ctx context.Context, policy Policy, destination io.Writer) error {
		boundedPayload := &io.LimitedReader{R: payload, N: int64(policy.PayloadSize) + 1}
		return consumePayload(ctx, policy, boundedPayload, destination)
	}, false)
}

func (service *Service) SealApplicationPayload(ctx context.Context, policyBytes []byte, sources ApplicationPayloadSources, signingKey *BackupSigningKey) (result SealResult, resultErr error) {
	if ctx == nil {
		return SealResult{}, ErrInvalidRecord
	}
	members, err := applicationPayloadMembers(sources)
	if err != nil {
		return SealResult{}, err
	}
	return service.seal(ctx, policyBytes, signingKey, func(ctx context.Context, policy Policy, destination io.Writer) error {
		bounded := &maximumWriter{writer: destination, remaining: policy.PayloadSize}
		summary, err := streamApplicationPayload(ctx, bounded, members)
		if err != nil {
			return err
		}
		if bounded.remaining != 0 || summary.Size != policy.PayloadSize || summary.SHA256 != policy.PayloadSHA256 {
			return ErrArtifactTampered
		}
		return nil
	}, true)
}

type sealPayload func(context.Context, Policy, io.Writer) error

func (service *Service) seal(ctx context.Context, policyBytes []byte, signingKey *BackupSigningKey, writePayload sealPayload, applicationOnly bool) (result SealResult, resultErr error) {
	policy, err := DecodePolicy(policyBytes)
	if err != nil {
		return SealResult{}, err
	}
	if applicationOnly && (policy.Schema != PolicySchemaV2 || policy.ArtifactKind != ArtifactKindApplication || policy.PayloadContractSHA256 != ApplicationPayloadContractSHA256()) {
		return SealResult{}, ErrInvalidRecord
	}
	if !applicationOnly && policy.ArtifactKind == ArtifactKindApplication {
		return SealResult{}, ErrInvalidRecord
	}
	if _, err := validateSigningKey(service.registry, signingKey, policy.SigningKeyID); err != nil {
		return SealResult{}, err
	}
	recipients, err := policyRecipients(policy, service.registry, true)
	if err != nil {
		return SealResult{}, err
	}
	capabilities, err := service.backend.Capabilities(ctx)
	if err != nil {
		return SealResult{}, err
	}
	if !validReferenceCapabilities(capabilities) {
		return SealResult{}, ErrReferenceOnly
	}
	requestID, err := randomID()
	if err != nil {
		return SealResult{}, err
	}
	createRequestBytes, err := encodeCreateRequest(CreateRequest{
		ArtifactID: policy.ArtifactID, BackendID: capabilities.BackendID, PolicySHA256: HashCanonical(policyBytes),
		RequestID: requestID, Schema: CreateRequestSchema,
	})
	if err != nil {
		return SealResult{}, err
	}
	session, readyBytes, err := service.backend.BeginCreate(ctx, createRequestBytes)
	if err != nil {
		return SealResult{}, err
	}
	abortRequired := true
	defer func() {
		if !abortRequired {
			return
		}
		if abortErr := session.Abort(); abortErr != nil {
			result = SealResult{}
			resultErr = errors.Join(ErrStagingUnknown, resultErr, abortErr)
		}
	}()
	ready, err := decodeCreateReady(readyBytes)
	if err != nil || ready.ArtifactID != policy.ArtifactID || ready.BackendID != capabilities.BackendID || ready.ProductionCapable != capabilities.ProductionCapable || ready.RequestSHA256 != HashCanonical(createRequestBytes) {
		return SealResult{}, ErrArtifactTampered
	}

	ciphertextHash := sha256.New()
	ciphertextCounter := &countingWriter{writer: io.MultiWriter(session, ciphertextHash)}
	encrypted, err := age.Encrypt(ciphertextCounter, recipients...)
	if err != nil {
		return SealResult{}, fmt.Errorf("backupartifact: initialize encryption: %w", err)
	}
	payloadHash := sha256.New()
	payloadCounter := &countingWriter{writer: io.MultiWriter(encrypted, payloadHash)}
	if err := writePayload(ctx, policy, payloadCounter); err != nil {
		_ = encrypted.Close()
		return SealResult{}, err
	}
	if payloadCounter.count != policy.PayloadSize {
		_ = encrypted.Close()
		return SealResult{}, ErrArtifactTampered
	}
	if err := encrypted.Close(); err != nil {
		return SealResult{}, fmt.Errorf("backupartifact: finalize encryption: %w", err)
	}
	if err := session.Close(); err != nil {
		return SealResult{}, fmt.Errorf("backupartifact: finalize ciphertext: %w", err)
	}
	if payloadCounter.count != policy.PayloadSize || hex.EncodeToString(payloadHash.Sum(nil)) != policy.PayloadSHA256 {
		return SealResult{}, ErrArtifactTampered
	}
	envelope := Envelope{
		ArtifactID: policy.ArtifactID, CiphertextSHA256: hex.EncodeToString(ciphertextHash.Sum(nil)), CiphertextSize: ciphertextCounter.count,
		EncryptionAlgorithm: AlgorithmAgeX25519, PayloadSHA256: policy.PayloadSHA256, PayloadSize: policy.PayloadSize,
		PolicySHA256: HashCanonical(policyBytes), Schema: EnvelopeSchema,
	}
	envelopeBytes, err := encodeEnvelope(envelope)
	if err != nil {
		return SealResult{}, err
	}
	signed := append([]byte(signatureDomain), envelopeBytes...)
	detached := ed25519.Sign(signingKey.key, signed)
	signature := Signature{
		Algorithm: AlgorithmEd25519, EnvelopeSHA256: HashCanonical(envelopeBytes), KeyID: signingKey.keyID,
		Schema: SignatureSchema, Signature: base64.RawURLEncoding.EncodeToString(detached),
	}
	signatureBytes, err := encodeSignature(signature)
	if err != nil {
		return SealResult{}, err
	}
	receiptBytes, err := session.Commit(ctx, policyBytes, envelopeBytes, signatureBytes)
	if err != nil {
		if errors.Is(err, ErrCommitUnknown) {
			abortRequired = false
		}
		return SealResult{}, err
	}
	storedReceipt, err := decodeReceipt(receiptBytes)
	if err != nil || storedReceipt.ArtifactID != policy.ArtifactID || storedReceipt.BackendID != capabilities.BackendID || storedReceipt.BackendKind != capabilities.BackendKind ||
		storedReceipt.CiphertextSHA256 != envelope.CiphertextSHA256 || storedReceipt.CiphertextSize != envelope.CiphertextSize ||
		storedReceipt.CreateRequestSHA256 != HashCanonical(createRequestBytes) || storedReceipt.EnvelopeSHA256 != HashCanonical(envelopeBytes) ||
		storedReceipt.PolicySHA256 != HashCanonical(policyBytes) || storedReceipt.ProductionCapable != capabilities.ProductionCapable ||
		storedReceipt.SignatureSHA256 != HashCanonical(signatureBytes) || storedReceipt.StorageRevision != hashParts(createRequestBytes, policyBytes, envelopeBytes, signatureBytes, []byte(envelope.CiphertextSHA256)) {
		abortRequired = false
		return SealResult{}, errors.Join(ErrCommitUnknown, ErrArtifactTampered, session.FinalizeCommit(false))
	}
	abortRequired = false
	if err := session.FinalizeCommit(true); err != nil {
		return SealResult{}, errors.Join(ErrCommitUnknown, err)
	}
	return SealResult{
		ArtifactID: policy.ArtifactID, Envelope: envelopeBytes, ProductionCapable: capabilities.ProductionCapable,
		Receipt: receiptBytes, Signature: signatureBytes,
	}, nil
}

func (service *Service) Check(ctx context.Context, expectedPolicy []byte, identity *X25519Identity) (VerifyResult, error) {
	return service.verify(ctx, expectedPolicy, identity, "")
}

func (service *Service) VerifyAndClaim(ctx context.Context, expectedPolicy []byte, identity *X25519Identity, claimID string) (VerifyResult, error) {
	if !validID(claimID) {
		return VerifyResult{}, ErrInvalidRecord
	}
	return service.verify(ctx, expectedPolicy, identity, claimID)
}

func (service *Service) verify(ctx context.Context, expectedPolicy []byte, identity *X25519Identity, claimID string) (VerifyResult, error) {
	if ctx == nil {
		return VerifyResult{}, ErrInvalidRecord
	}
	policy, err := DecodePolicy(expectedPolicy)
	if err != nil {
		return VerifyResult{}, err
	}
	if _, err := policyRecipients(policy, service.registry, false); err != nil {
		return VerifyResult{}, err
	}
	if err := validateIdentity(policy, service.registry, identity); err != nil {
		return VerifyResult{}, err
	}
	capabilities, err := service.backend.Capabilities(ctx)
	if err != nil {
		return VerifyResult{}, err
	}
	if !validReferenceCapabilities(capabilities) {
		return VerifyResult{}, ErrReferenceOnly
	}
	requestID, err := randomID()
	if err != nil {
		return VerifyResult{}, err
	}
	readbackRequestBytes, err := encodeReadbackRequest(ReadbackRequest{
		ArtifactID: policy.ArtifactID, BackendID: capabilities.BackendID, PolicySHA256: HashCanonical(expectedPolicy),
		RegistrySHA256: HashCanonical(service.registryBytes), RequestID: requestID, Schema: ReadbackRequestSchema,
	})
	if err != nil {
		return VerifyResult{}, err
	}
	readback, err := service.backend.Readback(ctx, readbackRequestBytes)
	if err != nil {
		return VerifyResult{}, err
	}
	defer readback.Close()
	if !equalBytes(readback.Policy, expectedPolicy) {
		return VerifyResult{}, ErrArtifactTampered
	}
	envelope, err := decodeEnvelope(readback.Envelope)
	if err != nil {
		return VerifyResult{}, ErrArtifactTampered
	}
	signature, err := decodeSignature(readback.Signature)
	if err != nil {
		return VerifyResult{}, ErrArtifactTampered
	}
	receipt, err := decodeReceipt(readback.Receipt)
	if err != nil {
		return VerifyResult{}, ErrArtifactTampered
	}
	createRequest, err := decodeCreateRequest(readback.CreateRequest)
	if err != nil || createRequest.ArtifactID != policy.ArtifactID || createRequest.BackendID != capabilities.BackendID ||
		createRequest.PolicySHA256 != HashCanonical(expectedPolicy) || receipt.CreateRequestSHA256 != HashCanonical(readback.CreateRequest) {
		return VerifyResult{}, ErrArtifactTampered
	}
	readbackResponse, err := decodeReadbackResponse(readback.Response)
	if err != nil || readbackResponse.ArtifactID != policy.ArtifactID || readbackResponse.BackendID != capabilities.BackendID ||
		readbackResponse.ProductionCapable != capabilities.ProductionCapable || readbackResponse.ReceiptSHA256 != HashCanonical(readback.Receipt) ||
		readbackResponse.RequestSHA256 != HashCanonical(readbackRequestBytes) || readbackResponse.StorageRevision != receipt.StorageRevision {
		return VerifyResult{}, ErrArtifactTampered
	}
	if err := validateBindings(policy, expectedPolicy, readback.CreateRequest, envelope, readback.Envelope, signature, readback.Signature, receipt); err != nil {
		return VerifyResult{}, err
	}
	publicKey, err := registrySigningPublicKey(service.registry, signature.KeyID)
	if err != nil {
		return VerifyResult{}, err
	}
	signatureBytes, _ := decodeRawBase64(signature.Signature, ed25519.SignatureSize)
	if !ed25519.Verify(publicKey, append([]byte(signatureDomain), readback.Envelope...), signatureBytes) {
		return VerifyResult{}, ErrArtifactTampered
	}
	ciphertextHash := sha256.New()
	boundedCiphertext := &io.LimitedReader{R: readback.Ciphertext, N: int64(envelope.CiphertextSize) + 1}
	ciphertextCounter := &countingReader{reader: io.TeeReader(boundedCiphertext, ciphertextHash)}
	contextBoundCiphertext := contextReader{ctx: ctx, reader: ciphertextCounter}
	headerBoundCiphertext := &ageHeaderBoundReader{reader: contextBoundCiphertext, remaining: maxAgeHeaderBytes, lineStart: true}
	decrypted, err := age.Decrypt(headerBoundCiphertext, identity.identity)
	if err != nil {
		if contextErr := ctx.Err(); contextErr != nil {
			return VerifyResult{}, contextErr
		}
		return VerifyResult{}, ErrArtifactTampered
	}
	payloadHash := sha256.New()
	payloadCounter := &countingWriter{writer: payloadHash}
	boundedPayload := &io.LimitedReader{R: decrypted, N: int64(policy.PayloadSize) + 1}
	if err := consumePayload(ctx, policy, boundedPayload, payloadCounter); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return VerifyResult{}, err
		}
		return VerifyResult{}, ErrArtifactTampered
	}
	if _, err := copyContext(ctx, io.Discard, ciphertextCounter); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return VerifyResult{}, err
		}
		return VerifyResult{}, ErrArtifactTampered
	}
	if ciphertextCounter.count != envelope.CiphertextSize || hex.EncodeToString(ciphertextHash.Sum(nil)) != envelope.CiphertextSHA256 ||
		payloadCounter.count != policy.PayloadSize || hex.EncodeToString(payloadHash.Sum(nil)) != policy.PayloadSHA256 {
		return VerifyResult{}, ErrArtifactTampered
	}
	if err := readback.finishRead(); err != nil {
		if errors.Is(err, ErrCommitUnknown) {
			return VerifyResult{}, err
		}
		return VerifyResult{}, ErrArtifactTampered
	}
	if capabilities.BackendID != receipt.BackendID || capabilities.BackendKind != receipt.BackendKind || capabilities.ProductionCapable != receipt.ProductionCapable {
		return VerifyResult{}, ErrArtifactTampered
	}
	claimed := claimID != ""
	if claimed {
		claim := Claim{
			ArtifactID: policy.ArtifactID, BackendID: capabilities.BackendID, ClaimID: claimID, IdentityKeyID: identity.keyID,
			ReadbackResponseSHA256: HashCanonical(readback.Response), ReceiptSHA256: HashCanonical(readback.Receipt), RegistrySHA256: HashCanonical(service.registryBytes),
			Schema: ClaimSchema, StorageRevision: receipt.StorageRevision,
		}
		claimBytes, err := encodeClaim(claim)
		if err != nil {
			return VerifyResult{}, err
		}
		claimResponseBytes, err := readback.claim(ctx, claimBytes)
		if err != nil {
			return VerifyResult{}, err
		}
		claimResponse, err := decodeClaimResponse(claimResponseBytes)
		if err != nil || claimResponse.ArtifactID != policy.ArtifactID || claimResponse.BackendID != capabilities.BackendID || claimResponse.ClaimID != claimID ||
			claimResponse.ProductionCapable != capabilities.ProductionCapable || claimResponse.RequestSHA256 != HashCanonical(claimBytes) || claimResponse.StorageRevision != receipt.StorageRevision {
			readback.claimOutcomeUnknown()
			return VerifyResult{}, errors.Join(ErrClaimUnknown, ErrArtifactTampered)
		}
	}
	return VerifyResult{ArtifactID: policy.ArtifactID, Claimed: claimed, IdentityKeyID: identity.keyID, ProductionCapable: receipt.ProductionCapable}, nil
}

func validateBindings(policy Policy, policyBytes, createRequestBytes []byte, envelope Envelope, envelopeBytes []byte, signature Signature, signatureBytes []byte, receipt StorageReceipt) error {
	if envelope.ArtifactID != policy.ArtifactID || envelope.PolicySHA256 != HashCanonical(policyBytes) || envelope.PayloadSHA256 != policy.PayloadSHA256 || envelope.PayloadSize != policy.PayloadSize ||
		signature.EnvelopeSHA256 != HashCanonical(envelopeBytes) || signature.KeyID != policy.SigningKeyID || receipt.ArtifactID != policy.ArtifactID || receipt.ProductionCapable ||
		receipt.PolicySHA256 != HashCanonical(policyBytes) || !validHash(receipt.CreateRequestSHA256) || receipt.EnvelopeSHA256 != HashCanonical(envelopeBytes) || receipt.SignatureSHA256 != HashCanonical(signatureBytes) ||
		receipt.CiphertextSHA256 != envelope.CiphertextSHA256 || receipt.CiphertextSize != envelope.CiphertextSize ||
		receipt.StorageRevision != hashParts(createRequestBytes, policyBytes, envelopeBytes, signatureBytes, []byte(envelope.CiphertextSHA256)) {
		return ErrArtifactTampered
	}
	return nil
}

func validReferenceCapabilities(capabilities BackendCapabilities) bool {
	return validID(capabilities.BackendID) && capabilities.BackendKind == "reference-filesystem" && capabilities.CreateOnly &&
		capabilities.ImmutableReadback && capabilities.ClaimOnce && !capabilities.OffHost && !capabilities.ProductionCapable
}

type countingWriter struct {
	writer io.Writer
	count  uint64
}

func (writer *countingWriter) Write(data []byte) (int, error) {
	written, err := writer.writer.Write(data)
	writer.count += uint64(written)
	return written, err
}

type countingReader struct {
	reader io.Reader
	count  uint64
}

type maximumWriter struct {
	writer    io.Writer
	remaining uint64
}

func (writer *maximumWriter) Write(data []byte) (int, error) {
	if uint64(len(data)) > writer.remaining {
		return 0, ErrArtifactTampered
	}
	written, err := writer.writer.Write(data)
	writer.remaining -= uint64(written)
	return written, err
}

func (reader *countingReader) Read(data []byte) (int, error) {
	read, err := reader.reader.Read(data)
	reader.count += uint64(read)
	return read, err
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

const maxConsecutiveEmptyReads = 100

type ageHeaderBoundReader struct {
	reader    io.Reader
	remaining uint64
	prefix    [4]byte
	prefixLen int
	lineStart bool
	done      bool
}

func (reader *ageHeaderBoundReader) Read(data []byte) (int, error) {
	if reader.done {
		return reader.reader.Read(data)
	}
	if reader.remaining == 0 {
		return 0, ErrArtifactTampered
	}
	if uint64(len(data)) > reader.remaining {
		data = data[:reader.remaining]
	}
	read, err := reader.reader.Read(data)
	for index, value := range data[:read] {
		reader.remaining--
		if reader.lineStart {
			reader.prefixLen = 0
			reader.lineStart = false
		}
		if reader.prefixLen < len(reader.prefix) {
			reader.prefix[reader.prefixLen] = value
			reader.prefixLen++
		}
		if value == '\n' {
			reader.done = reader.prefixLen >= len(reader.prefix) && string(reader.prefix[:]) == "--- "
			reader.lineStart = true
			if reader.done {
				_ = index
				break
			}
		}
	}
	return read, err
}

func (reader contextReader) Read(data []byte) (int, error) {
	for emptyReads := 0; ; emptyReads++ {
		select {
		case <-reader.ctx.Done():
			return 0, reader.ctx.Err()
		default:
		}
		read, err := reader.reader.Read(data)
		if read != 0 || err != nil || len(data) == 0 {
			return read, err
		}
		if emptyReads+1 == maxConsecutiveEmptyReads {
			return 0, io.ErrNoProgress
		}
	}
}

func copyContext(ctx context.Context, destination io.Writer, source io.Reader) (int64, error) {
	return io.CopyBuffer(destination, contextReader{ctx: ctx, reader: source}, make([]byte, 64<<10))
}

func consumePayload(ctx context.Context, policy Policy, source io.Reader, destination io.Writer) error {
	if policy.Schema == PolicySchemaV2 {
		if _, err := validateApplicationPayload(ctx, io.TeeReader(source, destination)); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return err
			}
			if errors.Is(err, ErrInvalidPayload) {
				return ErrArtifactTampered
			}
			return fmt.Errorf("backupartifact: consume payload: %w", err)
		}
		return nil
	}
	if _, err := copyContext(ctx, destination, source); err != nil {
		return fmt.Errorf("backupartifact: consume payload: %w", err)
	}
	return nil
}

func equalBytes(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func hashParts(parts ...[]byte) string {
	var digest hash.Hash = sha256.New()
	for _, part := range parts {
		_, _ = digest.Write(part)
		_, _ = digest.Write([]byte{0})
	}
	return hex.EncodeToString(digest.Sum(nil))
}
