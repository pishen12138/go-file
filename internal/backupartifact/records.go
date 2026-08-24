package backupartifact

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"filippo.io/age"
)

const (
	RegistrySchema         = "GFP_BACKUP_KEY_REGISTRY_V1"
	PolicySchemaV1         = "GFP_BACKUP_POLICY_V1"
	PolicySchemaV2         = "GFP_BACKUP_POLICY_V2"
	EnvelopeSchema         = "GFP_BACKUP_ENVELOPE_V1"
	SignatureSchema        = "GFP_BACKUP_SIGNATURE_V1"
	ReceiptSchema          = "GFP_BACKUP_REFERENCE_STORAGE_RECEIPT_V1"
	CreateRequestSchema    = "GFP_BACKUP_REFERENCE_CREATE_REQUEST_V1"
	CreateReadySchema      = "GFP_BACKUP_REFERENCE_CREATE_READY_V1"
	ReadbackRequestSchema  = "GFP_BACKUP_REFERENCE_READBACK_REQUEST_V1"
	ReadbackResponseSchema = "GFP_BACKUP_REFERENCE_READBACK_RESPONSE_V1"
	ClaimSchema            = "GFP_BACKUP_REFERENCE_CLAIM_REQUEST_V1"
	ClaimResponseSchema    = "GFP_BACKUP_REFERENCE_CLAIM_RESPONSE_V1"

	PurposeBackupEncryption    = "backup-encryption"
	PurposeBackupSigning       = "backup-signing"
	PurposePublicationApproval = "publication-approval"

	KeyStateActive      = "active"
	KeyStateDecryptOnly = "decrypt-only"
	KeyStateRevoked     = "revoked"

	AlgorithmAgeX25519 = "age-X25519"
	AlgorithmEd25519   = "Ed25519"

	ArtifactKindApplication = "application-backup"
	ArtifactKindTransport   = "transport-identity"
)

const (
	maxRecordBytes             = 1 << 20
	maxAgeHeaderBytes          = 1 << 20
	maxArtifactPayloadBytes    = 1 << 40
	maxArtifactCiphertextBytes = maxArtifactPayloadBytes + (maxArtifactPayloadBytes/65536+1)*16 + maxAgeHeaderBytes
)

type KeyRecord struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key,omitempty"`
	Purpose   string `json:"purpose"`
	Recipient string `json:"recipient,omitempty"`
	State     string `json:"state"`
}

type KeyRegistry struct {
	Keys            []KeyRecord `json:"keys"`
	RegistryID      string      `json:"registry_id"`
	RegistryVersion uint64      `json:"registry_version"`
	Schema          string      `json:"schema"`
}

type RecipientRecord struct {
	KeyID     string `json:"key_id"`
	Recipient string `json:"recipient"`
}

type Policy struct {
	ArtifactID            string            `json:"artifact_id"`
	ArtifactKind          string            `json:"artifact_kind"`
	BackupPointID         string            `json:"backup_point_id"`
	CandidateSHA256       string            `json:"candidate_sha256"`
	CapturedAt            string            `json:"captured_at"`
	PayloadContractSHA256 string            `json:"payload_contract_sha256"`
	PayloadSHA256         string            `json:"payload_sha256"`
	PayloadSize           uint64            `json:"payload_size"`
	PolicyID              string            `json:"policy_id"`
	RecipientSetSHA256    string            `json:"recipient_set_sha256"`
	Recipients            []RecipientRecord `json:"recipients"`
	Schema                string            `json:"schema"`
	SigningKeyID          string            `json:"signing_key_id"`
	TransportMode         string            `json:"transport_mode"`
}

type PolicySpec struct {
	ArtifactID            string
	ArtifactKind          string
	BackupPointID         string
	CandidateSHA256       string
	CapturedAt            string
	PayloadContractSHA256 string
	PayloadSHA256         string
	PayloadSize           uint64
	PolicyID              string
	RecipientKeyIDs       []string
	SigningKeyID          string
	TransportMode         string
}

type Envelope struct {
	ArtifactID          string `json:"artifact_id"`
	CiphertextSHA256    string `json:"ciphertext_sha256"`
	CiphertextSize      uint64 `json:"ciphertext_size"`
	EncryptionAlgorithm string `json:"encryption_algorithm"`
	PayloadSHA256       string `json:"payload_sha256"`
	PayloadSize         uint64 `json:"payload_size"`
	PolicySHA256        string `json:"policy_sha256"`
	Schema              string `json:"schema"`
}

type Signature struct {
	Algorithm      string `json:"algorithm"`
	EnvelopeSHA256 string `json:"envelope_sha256"`
	KeyID          string `json:"key_id"`
	Schema         string `json:"schema"`
	Signature      string `json:"signature"`
}

type StorageReceipt struct {
	ArtifactID          string `json:"artifact_id"`
	BackendID           string `json:"backend_id"`
	BackendKind         string `json:"backend_kind"`
	CiphertextSHA256    string `json:"ciphertext_sha256"`
	CiphertextSize      uint64 `json:"ciphertext_size"`
	CreateRequestSHA256 string `json:"create_request_sha256"`
	EnvelopeSHA256      string `json:"envelope_sha256"`
	PolicySHA256        string `json:"policy_sha256"`
	ProductionCapable   bool   `json:"production_capable"`
	Schema              string `json:"schema"`
	SignatureSHA256     string `json:"signature_sha256"`
	StorageRevision     string `json:"storage_revision"`
}

type CreateRequest struct {
	ArtifactID   string `json:"artifact_id"`
	BackendID    string `json:"backend_id"`
	PolicySHA256 string `json:"policy_sha256"`
	RequestID    string `json:"request_id"`
	Schema       string `json:"schema"`
}

type CreateReady struct {
	ArtifactID        string `json:"artifact_id"`
	BackendID         string `json:"backend_id"`
	ProductionCapable bool   `json:"production_capable"`
	RequestSHA256     string `json:"request_sha256"`
	Schema            string `json:"schema"`
	StageID           string `json:"stage_id"`
}

type ReadbackRequest struct {
	ArtifactID     string `json:"artifact_id"`
	BackendID      string `json:"backend_id"`
	PolicySHA256   string `json:"policy_sha256"`
	RegistrySHA256 string `json:"registry_sha256"`
	RequestID      string `json:"request_id"`
	Schema         string `json:"schema"`
}

type ReadbackResponse struct {
	ArtifactID        string `json:"artifact_id"`
	BackendID         string `json:"backend_id"`
	ProductionCapable bool   `json:"production_capable"`
	ReceiptSHA256     string `json:"receipt_sha256"`
	RequestSHA256     string `json:"request_sha256"`
	Schema            string `json:"schema"`
	StorageRevision   string `json:"storage_revision"`
}

type Claim struct {
	ArtifactID             string `json:"artifact_id"`
	BackendID              string `json:"backend_id"`
	ClaimID                string `json:"claim_id"`
	IdentityKeyID          string `json:"identity_key_id"`
	ReadbackResponseSHA256 string `json:"readback_response_sha256"`
	ReceiptSHA256          string `json:"receipt_sha256"`
	RegistrySHA256         string `json:"registry_sha256"`
	Schema                 string `json:"schema"`
	StorageRevision        string `json:"storage_revision"`
}

type ClaimResponse struct {
	ArtifactID        string `json:"artifact_id"`
	BackendID         string `json:"backend_id"`
	ClaimID           string `json:"claim_id"`
	ProductionCapable bool   `json:"production_capable"`
	RequestSHA256     string `json:"request_sha256"`
	Schema            string `json:"schema"`
	StorageRevision   string `json:"storage_revision"`
}

func EncodeKeyRegistry(registry KeyRegistry) ([]byte, error) {
	if err := registry.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(registry)
}

func DecodeKeyRegistry(data []byte) (KeyRegistry, error) {
	var registry KeyRegistry
	if err := decodeCanonical(data, &registry); err != nil {
		return KeyRegistry{}, err
	}
	if err := registry.validate(); err != nil {
		return KeyRegistry{}, err
	}
	return registry, nil
}

func EncodePolicy(policy Policy) ([]byte, error) {
	if err := policy.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(policy)
}

func DecodePolicy(data []byte) (Policy, error) {
	var policy Policy
	if err := decodeCanonical(data, &policy); err != nil {
		return Policy{}, err
	}
	if err := policy.validate(); err != nil {
		return Policy{}, err
	}
	return policy, nil
}

func NewPolicy(spec PolicySpec, registry KeyRegistry) ([]byte, error) {
	recipientIDs := append([]string(nil), spec.RecipientKeyIDs...)
	sort.Strings(recipientIDs)
	recipients := make([]RecipientRecord, 0, len(recipientIDs))
	last := ""
	for _, keyID := range recipientIDs {
		if keyID == last {
			return nil, ErrInvalidRecord
		}
		record, ok := RegistryKey(registry, keyID)
		if !ok || record.Purpose != PurposeBackupEncryption || record.Algorithm != AlgorithmAgeX25519 {
			return nil, ErrKeyPurpose
		}
		if record.State == KeyStateRevoked {
			return nil, ErrKeyRevoked
		}
		if record.State != KeyStateActive {
			return nil, ErrKeyNotActive
		}
		recipients = append(recipients, RecipientRecord{KeyID: record.KeyID, Recipient: record.Recipient})
		last = keyID
	}
	signing, ok := RegistryKey(registry, spec.SigningKeyID)
	if !ok || signing.Purpose != PurposeBackupSigning || signing.Algorithm != AlgorithmEd25519 {
		return nil, ErrKeyPurpose
	}
	if signing.State == KeyStateRevoked {
		return nil, ErrKeyRevoked
	}
	if signing.State != KeyStateActive {
		return nil, ErrKeyNotActive
	}
	recipientBytes, err := json.Marshal(recipients)
	if err != nil {
		return nil, err
	}
	policySchema := PolicySchemaV1
	if spec.ArtifactKind == ArtifactKindApplication {
		policySchema = PolicySchemaV2
	}
	policy := Policy{
		ArtifactID: spec.ArtifactID, ArtifactKind: spec.ArtifactKind, BackupPointID: spec.BackupPointID,
		CandidateSHA256: spec.CandidateSHA256, CapturedAt: spec.CapturedAt,
		PayloadContractSHA256: spec.PayloadContractSHA256, PayloadSHA256: spec.PayloadSHA256, PayloadSize: spec.PayloadSize,
		PolicyID: spec.PolicyID, RecipientSetSHA256: hashDomain("gfp:backup-recipient-set:v1\n", recipientBytes),
		Recipients: recipients, Schema: policySchema, SigningKeyID: spec.SigningKeyID, TransportMode: spec.TransportMode,
	}
	return EncodePolicy(policy)
}

func encodeEnvelope(envelope Envelope) ([]byte, error) {
	if err := envelope.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(envelope)
}

func decodeEnvelope(data []byte) (Envelope, error) {
	var envelope Envelope
	if err := decodeCanonical(data, &envelope); err != nil {
		return Envelope{}, err
	}
	if err := envelope.validate(); err != nil {
		return Envelope{}, err
	}
	return envelope, nil
}

func encodeSignature(signature Signature) ([]byte, error) {
	if err := signature.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(signature)
}

func decodeSignature(data []byte) (Signature, error) {
	var signature Signature
	if err := decodeCanonical(data, &signature); err != nil {
		return Signature{}, err
	}
	if err := signature.validate(); err != nil {
		return Signature{}, err
	}
	return signature, nil
}

func encodeReceipt(receipt StorageReceipt) ([]byte, error) {
	if err := receipt.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(receipt)
}

func decodeReceipt(data []byte) (StorageReceipt, error) {
	var receipt StorageReceipt
	if err := decodeCanonical(data, &receipt); err != nil {
		return StorageReceipt{}, err
	}
	if err := receipt.validate(); err != nil {
		return StorageReceipt{}, err
	}
	return receipt, nil
}

func encodeClaim(claim Claim) ([]byte, error) {
	if err := claim.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(claim)
}

func encodeCreateRequest(request CreateRequest) ([]byte, error) {
	if err := request.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(request)
}

func decodeCreateRequest(data []byte) (CreateRequest, error) {
	var request CreateRequest
	if err := decodeCanonical(data, &request); err != nil {
		return CreateRequest{}, err
	}
	return request, request.validate()
}

func encodeCreateReady(ready CreateReady) ([]byte, error) {
	if err := ready.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(ready)
}

func decodeCreateReady(data []byte) (CreateReady, error) {
	var ready CreateReady
	if err := decodeCanonical(data, &ready); err != nil {
		return CreateReady{}, err
	}
	return ready, ready.validate()
}

func encodeReadbackRequest(request ReadbackRequest) ([]byte, error) {
	if err := request.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(request)
}

func decodeReadbackRequest(data []byte) (ReadbackRequest, error) {
	var request ReadbackRequest
	if err := decodeCanonical(data, &request); err != nil {
		return ReadbackRequest{}, err
	}
	return request, request.validate()
}

func encodeReadbackResponse(response ReadbackResponse) ([]byte, error) {
	if err := response.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(response)
}

func decodeReadbackResponse(data []byte) (ReadbackResponse, error) {
	var response ReadbackResponse
	if err := decodeCanonical(data, &response); err != nil {
		return ReadbackResponse{}, err
	}
	return response, response.validate()
}

func encodeClaimResponse(response ClaimResponse) ([]byte, error) {
	if err := response.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(response)
}

func decodeClaimResponse(data []byte) (ClaimResponse, error) {
	var response ClaimResponse
	if err := decodeCanonical(data, &response); err != nil {
		return ClaimResponse{}, err
	}
	return response, response.validate()
}

func decodeCanonical(data []byte, destination any) error {
	if len(data) == 0 || len(data) > maxRecordBytes || !utf8.Valid(data) || bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
		return ErrInvalidRecord
	}
	if err := rejectDuplicateNames(data); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRecord, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ErrInvalidRecord
	}
	canonical, err := json.Marshal(destination)
	if err != nil || !bytes.Equal(canonical, data) {
		return ErrNonCanonicalRecord
	}
	return nil
}

func rejectDuplicateNames(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := scanValue(decoder); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ErrInvalidRecord
	}
	return nil
}

func scanValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return ErrInvalidRecord
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		if token == nil {
			return ErrInvalidRecord
		}
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			name, ok := mustToken(decoder).(string)
			if !ok {
				return ErrInvalidRecord
			}
			if _, duplicate := seen[name]; duplicate {
				return ErrInvalidRecord
			}
			seen[name] = struct{}{}
			if err := scanValue(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := scanValue(decoder); err != nil {
				return err
			}
		}
	default:
		return ErrInvalidRecord
	}
	if _, err := decoder.Token(); err != nil {
		return ErrInvalidRecord
	}
	return nil
}

func mustToken(decoder *json.Decoder) any {
	token, err := decoder.Token()
	if err != nil {
		return nil
	}
	return token
}

func (registry KeyRegistry) validate() error {
	if registry.Schema != RegistrySchema || !validID(registry.RegistryID) || registry.RegistryVersion == 0 || registry.RegistryVersion > 9007199254740991 || len(registry.Keys) == 0 {
		return ErrInvalidRecord
	}
	last := ""
	publicMaterial := make(map[string]string)
	for _, key := range registry.Keys {
		if last != "" && key.KeyID <= last {
			return ErrInvalidRecord
		}
		last = key.KeyID
		if err := key.validate(); err != nil {
			return err
		}
		material := key.Recipient
		if key.PublicKey != "" {
			material = key.Algorithm + ":" + key.PublicKey
		}
		if purpose, duplicate := publicMaterial[material]; duplicate && purpose != key.Purpose {
			return ErrKeyPurpose
		}
		publicMaterial[material] = key.Purpose
	}
	return nil
}

func (key KeyRecord) validate() error {
	switch key.Algorithm {
	case AlgorithmAgeX25519:
		if key.Purpose != PurposeBackupEncryption || key.PublicKey != "" || key.Recipient == "" || !validEncryptionState(key.State) {
			return ErrInvalidRecord
		}
		recipient, err := age.ParseX25519Recipient(key.Recipient)
		if err != nil || recipient.String() != key.Recipient || key.KeyID != EncryptionKeyID(key.Recipient) {
			return ErrInvalidRecord
		}
	case AlgorithmEd25519:
		if key.Recipient != "" || (key.Purpose != PurposeBackupSigning && key.Purpose != PurposePublicationApproval) || (key.State != KeyStateActive && key.State != KeyStateRevoked) {
			return ErrInvalidRecord
		}
		publicKey, err := decodeRawBase64(key.PublicKey, ed25519.PublicKeySize)
		if err != nil || key.KeyID != SigningKeyID(ed25519.PublicKey(publicKey)) {
			return ErrInvalidRecord
		}
	default:
		return ErrInvalidRecord
	}
	return nil
}

func (policy Policy) validate() error {
	if (policy.Schema != PolicySchemaV1 && policy.Schema != PolicySchemaV2) || !validID(policy.ArtifactID) || !validID(policy.PolicyID) || !validID(policy.BackupPointID) ||
		!validHash(policy.CandidateSHA256) || !validHash(policy.PayloadContractSHA256) || !validHash(policy.PayloadSHA256) ||
		policy.PayloadSize == 0 || policy.PayloadSize > maxArtifactPayloadBytes || !validTimestamp(policy.CapturedAt) ||
		(policy.ArtifactKind != ArtifactKindApplication && policy.ArtifactKind != ArtifactKindTransport) || !validTransportMode(policy.TransportMode) ||
		!validSigningKeyID(policy.SigningKeyID) || len(policy.Recipients) == 0 {
		return ErrInvalidRecord
	}
	if policy.Schema == PolicySchemaV2 && (policy.ArtifactKind != ArtifactKindApplication || policy.PayloadContractSHA256 != ApplicationPayloadContractSHA256()) {
		return ErrInvalidRecord
	}
	if policy.Schema == PolicySchemaV2 && policy.PayloadSize < applicationPayloadMinimumBytes {
		return ErrInvalidRecord
	}
	last := ""
	seenRecipients := make(map[string]struct{})
	for _, recipient := range policy.Recipients {
		if recipient.KeyID <= last || recipient.KeyID != EncryptionKeyID(recipient.Recipient) {
			return ErrInvalidRecord
		}
		parsed, err := age.ParseX25519Recipient(recipient.Recipient)
		if err != nil || parsed.String() != recipient.Recipient {
			return ErrInvalidRecord
		}
		if _, duplicate := seenRecipients[recipient.Recipient]; duplicate {
			return ErrInvalidRecord
		}
		seenRecipients[recipient.Recipient] = struct{}{}
		last = recipient.KeyID
	}
	encoded, err := json.Marshal(policy.Recipients)
	if err != nil || policy.RecipientSetSHA256 != hashDomain("gfp:backup-recipient-set:v1\n", encoded) {
		return ErrInvalidRecord
	}
	return nil
}

func (envelope Envelope) validate() error {
	if envelope.Schema != EnvelopeSchema || !validID(envelope.ArtifactID) || !validHash(envelope.CiphertextSHA256) ||
		envelope.CiphertextSize == 0 || envelope.CiphertextSize > maxArtifactCiphertextBytes || envelope.EncryptionAlgorithm != AlgorithmAgeX25519 ||
		!validHash(envelope.PayloadSHA256) || envelope.PayloadSize == 0 || envelope.PayloadSize > maxArtifactPayloadBytes || !validHash(envelope.PolicySHA256) {
		return ErrInvalidRecord
	}
	return nil
}

func (signature Signature) validate() error {
	if signature.Algorithm != AlgorithmEd25519 || !validHash(signature.EnvelopeSHA256) || !validSigningKeyID(signature.KeyID) || signature.Schema != SignatureSchema {
		return ErrInvalidRecord
	}
	_, err := decodeRawBase64(signature.Signature, ed25519.SignatureSize)
	return err
}

func (receipt StorageReceipt) validate() error {
	if receipt.Schema != ReceiptSchema || !validID(receipt.ArtifactID) || !validID(receipt.BackendID) || receipt.BackendKind != "reference-filesystem" || receipt.ProductionCapable ||
		!validHash(receipt.CiphertextSHA256) || receipt.CiphertextSize == 0 || receipt.CiphertextSize > maxArtifactCiphertextBytes || !validHash(receipt.CreateRequestSHA256) || !validHash(receipt.EnvelopeSHA256) || !validHash(receipt.PolicySHA256) ||
		!validHash(receipt.SignatureSHA256) || !validHash(receipt.StorageRevision) {
		return ErrInvalidRecord
	}
	return nil
}

func (claim Claim) validate() error {
	if claim.Schema != ClaimSchema || !validID(claim.ArtifactID) || !validID(claim.BackendID) || !validID(claim.ClaimID) || !validEncryptionKeyID(claim.IdentityKeyID) ||
		!validHash(claim.ReadbackResponseSHA256) || !validHash(claim.ReceiptSHA256) || !validHash(claim.RegistrySHA256) || !validHash(claim.StorageRevision) {
		return ErrInvalidRecord
	}
	return nil
}

func (request CreateRequest) validate() error {
	if request.Schema != CreateRequestSchema || !validID(request.ArtifactID) || !validID(request.BackendID) || !validHash(request.PolicySHA256) || !validID(request.RequestID) {
		return ErrInvalidRecord
	}
	return nil
}

func (ready CreateReady) validate() error {
	if ready.Schema != CreateReadySchema || !validID(ready.ArtifactID) || !validID(ready.BackendID) || ready.ProductionCapable || !validHash(ready.RequestSHA256) || !validID(ready.StageID) {
		return ErrInvalidRecord
	}
	return nil
}

func (request ReadbackRequest) validate() error {
	if request.Schema != ReadbackRequestSchema || !validID(request.ArtifactID) || !validID(request.BackendID) || !validHash(request.PolicySHA256) || !validHash(request.RegistrySHA256) || !validID(request.RequestID) {
		return ErrInvalidRecord
	}
	return nil
}

func (response ReadbackResponse) validate() error {
	if response.Schema != ReadbackResponseSchema || !validID(response.ArtifactID) || !validID(response.BackendID) || response.ProductionCapable ||
		!validHash(response.ReceiptSHA256) || !validHash(response.RequestSHA256) || !validHash(response.StorageRevision) {
		return ErrInvalidRecord
	}
	return nil
}

func (response ClaimResponse) validate() error {
	if response.Schema != ClaimResponseSchema || !validID(response.ArtifactID) || !validID(response.BackendID) || !validID(response.ClaimID) || response.ProductionCapable ||
		!validHash(response.RequestSHA256) || !validHash(response.StorageRevision) {
		return ErrInvalidRecord
	}
	return nil
}

func EncryptionKeyID(recipient string) string {
	digest := sha256.Sum256([]byte(recipient))
	return "age-x25519:" + hex.EncodeToString(digest[:])
}

func SigningKeyID(publicKey ed25519.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(der)
	return "ed25519:" + hex.EncodeToString(digest[:])
}

func RegistryKey(registry KeyRegistry, keyID string) (KeyRecord, bool) {
	index := sort.Search(len(registry.Keys), func(index int) bool { return registry.Keys[index].KeyID >= keyID })
	if index >= len(registry.Keys) || registry.Keys[index].KeyID != keyID {
		return KeyRecord{}, false
	}
	return registry.Keys[index], true
}

func HashCanonical(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func hashDomain(domain string, data []byte) string {
	hash := sha256.New()
	_, _ = io.WriteString(hash, domain)
	_, _ = hash.Write(data)
	return hex.EncodeToString(hash.Sum(nil))
}

func validID(value string) bool {
	return len(value) == 32 && validLowerHex(value)
}

func validHash(value string) bool {
	return len(value) == sha256.Size*2 && validLowerHex(value)
}

func validSigningKeyID(value string) bool {
	return strings.HasPrefix(value, "ed25519:") && validHash(strings.TrimPrefix(value, "ed25519:"))
}

func validEncryptionKeyID(value string) bool {
	return strings.HasPrefix(value, "age-x25519:") && validHash(strings.TrimPrefix(value, "age-x25519:"))
}

func validLowerHex(value string) bool {
	if value == "" {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && hex.EncodeToString(decoded) == value
}

func validTimestamp(value string) bool {
	parsed, err := time.Parse("2006-01-02T15:04:05Z", value)
	return err == nil && parsed.UTC().Format("2006-01-02T15:04:05Z") == value
}

func validTransportMode(value string) bool {
	return value == "direct-http" || value == "direct-https" || value == "direct-dual" || value == "trusted-proxy"
}

func validEncryptionState(value string) bool {
	return value == KeyStateActive || value == KeyStateDecryptOnly || value == KeyStateRevoked
}

func decodeRawBase64(value string, size int) ([]byte, error) {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || len(decoded) != size || base64.RawURLEncoding.EncodeToString(decoded) != value {
		return nil, ErrInvalidRecord
	}
	return decoded, nil
}
