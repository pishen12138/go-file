package backupartifact

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"sort"
	"testing"

	"filippo.io/age"
)

const (
	testArtifactID    = "00112233445566778899aabbccddeeff"
	testPolicyID      = "102132435465768798a9bacbdcedfe0f"
	testBackupPointID = "ffeeddccbbaa99887766554433221100"
	testBackendID     = "1234567890abcdef1234567890abcdef"
	testClaimID       = "abcdef0123456789abcdef0123456789"
)

type fixture struct {
	backend       *memoryBackend
	identity      *X25519Identity
	otherIdentity *X25519Identity
	policy        []byte
	registry      KeyRegistry
	registryBytes []byte
	signingKey    *BackupSigningKey
}

func TestSealCheckAndClaimMultiRecipient(t *testing.T) {
	payload := bytes.Repeat([]byte("streamed-payload\x00"), 8192)
	fixture := newFixture(t, payload, 2)
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey)
	if err != nil {
		t.Fatal(err)
	}
	if sealed.ArtifactID != testArtifactID || sealed.ProductionCapable {
		t.Fatalf("sealed result = %+v", sealed)
	}
	for _, identity := range []*X25519Identity{fixture.identity, fixture.otherIdentity} {
		checked, err := service.Check(context.Background(), fixture.policy, identity)
		if err != nil {
			t.Fatalf("check %s: %v", identity.KeyID(), err)
		}
		if checked.Claimed || checked.ProductionCapable || checked.IdentityKeyID != identity.KeyID() {
			t.Fatalf("checked result = %+v", checked)
		}
	}
	claimed, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID)
	if err != nil {
		t.Fatal(err)
	}
	if !claimed.Claimed || claimed.ProductionCapable {
		t.Fatalf("claimed result = %+v", claimed)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, "00110011001100110011001100110011"); !errors.Is(err, ErrReplay) {
		t.Fatalf("second claim error = %v, want replay", err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrArtifactExists) {
		t.Fatalf("second seal error = %v, want exists", err)
	}
}

func TestCheckRejectsWrongRecipientAndTampering(t *testing.T) {
	payload := []byte("authenticated payload")
	fixture := newFixture(t, payload, 1)
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	wrong, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	parsedWrong, err := ParseX25519Identity([]byte(wrong.String()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), fixture.policy, parsedWrong); !errors.Is(err, ErrIncorrectRecipient) {
		t.Fatalf("wrong recipient error = %v", err)
	}

	fixture.backend.tamperCiphertext(t)
	if _, err := service.Check(context.Background(), fixture.policy, fixture.identity); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("tampered ciphertext error = %v", err)
	}
}

func TestKeyStatesAndPurposesFailClosed(t *testing.T) {
	payload := []byte("key-state payload")
	fixture := newFixture(t, payload, 1)
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}

	decryptOnly := fixture.registry
	decryptOnly.Keys = append([]KeyRecord(nil), fixture.registry.Keys...)
	setKeyState(t, &decryptOnly, fixture.identity.KeyID(), KeyStateDecryptOnly)
	decryptOnlyBytes, err := EncodeKeyRegistry(decryptOnly)
	if err != nil {
		t.Fatal(err)
	}
	decryptService, err := NewService(fixture.backend, decryptOnlyBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decryptService.Check(context.Background(), fixture.policy, fixture.identity); err != nil {
		t.Fatalf("decrypt-only check: %v", err)
	}
	if _, err := decryptService.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrKeyNotActive) {
		t.Fatalf("decrypt-only seal error = %v", err)
	}

	revoked := fixture.registry
	revoked.Keys = append([]KeyRecord(nil), fixture.registry.Keys...)
	setKeyState(t, &revoked, fixture.identity.KeyID(), KeyStateRevoked)
	revokedBytes, err := EncodeKeyRegistry(revoked)
	if err != nil {
		t.Fatal(err)
	}
	revokedService, err := NewService(fixture.backend, revokedBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := revokedService.Check(context.Background(), fixture.policy, fixture.identity); !errors.Is(err, ErrKeyRevoked) {
		t.Fatalf("revoked check error = %v", err)
	}

	publication := fixture.registry
	publication.Keys = append([]KeyRecord(nil), fixture.registry.Keys...)
	for index := range publication.Keys {
		if publication.Keys[index].KeyID == fixture.signingKey.KeyID() {
			publication.Keys[index].Purpose = PurposePublicationApproval
		}
	}
	publicationBytes, err := EncodeKeyRegistry(publication)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidatePolicy(fixture.policy, publicationBytes); !errors.Is(err, ErrKeyPurpose) {
		t.Fatalf("publication key policy error = %v", err)
	}
}

func TestClosedRecordsRejectDuplicateUnknownTrailingAndNoncanonical(t *testing.T) {
	payload := []byte("strict-json")
	fixture := newFixture(t, payload, 1)
	tests := []struct {
		name string
		data []byte
	}{
		{name: "duplicate", data: bytes.Replace(fixture.registryBytes, []byte(`{"keys":`), []byte(`{"keys":[],"keys":`), 1)},
		{name: "unknown", data: bytes.Replace(fixture.registryBytes, []byte(`{"keys":`), []byte(`{"extra":true,"keys":`), 1)},
		{name: "trailing whitespace", data: append(append([]byte(nil), fixture.registryBytes...), '\n')},
		{name: "leading whitespace", data: append([]byte(" "), fixture.registryBytes...)},
		{name: "bom", data: append([]byte{0xef, 0xbb, 0xbf}, fixture.registryBytes...)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := DecodeKeyRegistry(test.data); err == nil {
				t.Fatal("invalid record accepted")
			}
		})
	}
}

func TestPolicyRejectsDecryptOnlyRecipientAndPurposeReuse(t *testing.T) {
	payload := []byte("policy")
	fixture := newFixture(t, payload, 1)
	registry := fixture.registry
	registry.Keys = append([]KeyRecord(nil), fixture.registry.Keys...)
	setKeyState(t, &registry, fixture.identity.KeyID(), KeyStateDecryptOnly)
	if _, err := NewPolicy(policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID()), registry); !errors.Is(err, ErrKeyNotActive) {
		t.Fatalf("decrypt-only policy error = %v", err)
	}

	publicKey := fixture.signingKey.key.Public().(ed25519.PublicKey)
	reused := append([]KeyRecord(nil), fixture.registry.Keys...)
	reused = append(reused, KeyRecord{
		Algorithm: AlgorithmEd25519, KeyID: fixture.signingKey.KeyID(), PublicKey: base64.RawURLEncoding.EncodeToString(publicKey),
		Purpose: PurposePublicationApproval, State: KeyStateActive,
	})
	sort.Slice(reused, func(left, right int) bool { return reused[left].KeyID < reused[right].KeyID })
	registry.Keys = reused
	if _, err := EncodeKeyRegistry(registry); err == nil {
		t.Fatal("cross-purpose public key reuse accepted")
	}
}

func TestPolicyRejectsPayloadAboveProtocolMaximum(t *testing.T) {
	payload := []byte("policy-limit")
	fixture := newFixture(t, payload, 1)
	spec := policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.PayloadSize = maxArtifactPayloadBytes + 1
	if _, err := NewPolicy(spec, fixture.registry); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("oversized policy error = %v", err)
	}
}

func TestApplicationPolicyRequiresCanonicalPayloadContract(t *testing.T) {
	payload := bytes.Repeat([]byte("policy-contract"), 64)
	fixture := newFixture(t, payload, 1)
	spec := policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	if _, err := NewPolicy(spec, fixture.registry); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("wrong application contract error = %v", err)
	}
	spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
	policyBytes, err := NewPolicy(spec, fixture.registry)
	if err != nil {
		t.Fatalf("canonical application contract rejected: %v", err)
	}
	policy, err := DecodePolicy(policyBytes)
	if err != nil {
		t.Fatal(err)
	}
	if policy.Schema != PolicySchemaV2 {
		t.Fatalf("application policy schema = %q, want %q", policy.Schema, PolicySchemaV2)
	}

	transport, err := DecodePolicy(fixture.policy)
	if err != nil {
		t.Fatal(err)
	}
	transport.Schema = PolicySchemaV2
	if _, err := EncodePolicy(transport); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("V2 transport policy error = %v, want ErrInvalidRecord", err)
	}

	tooSmall := spec
	tooSmall.PayloadSize = applicationPayloadMinimumBytes - 1
	if _, err := NewPolicy(tooSmall, fixture.registry); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("undersized V2 policy error = %v, want ErrInvalidRecord", err)
	}
}

func TestLegacyV1ApplicationPolicyRetainsOpaquePayloadSemantics(t *testing.T) {
	payload := []byte("legacy-opaque-application-payload")
	fixture := newFixture(t, payload, 1)
	spec := policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	spec.PayloadContractSHA256 = stringsOf("44", 32)
	policyBytes := legacyV1ApplicationPolicy(t, spec, fixture.registry)
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), policyBytes, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("new legacy V1 application seal error = %v, want ErrInvalidRecord", err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	rebindStoredArtifactPolicy(t, fixture, policyBytes)
	if _, err := service.Check(context.Background(), policyBytes, fixture.identity); err != nil {
		t.Fatal(err)
	}
	if result, err := service.VerifyAndClaim(context.Background(), policyBytes, fixture.identity, testClaimID); err != nil || !result.Claimed {
		t.Fatalf("legacy V1 claim = %+v, error = %v", result, err)
	}
}

func newFixture(t *testing.T, payload []byte, recipientCount int) fixture {
	t.Helper()
	backend := newMemoryBackend()
	identities := make([]*X25519Identity, 0, recipientCount)
	keys := make([]KeyRecord, 0, recipientCount+1)
	for index := 0; index < recipientCount; index++ {
		identity, err := age.GenerateX25519Identity()
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := ParseX25519Identity([]byte(identity.String()))
		if err != nil {
			t.Fatal(err)
		}
		identities = append(identities, parsed)
		recipient := identity.Recipient().String()
		keys = append(keys, KeyRecord{
			Algorithm: AlgorithmAgeX25519, KeyID: EncryptionKeyID(recipient), Purpose: PurposeBackupEncryption,
			Recipient: recipient, State: KeyStateActive,
		})
	}
	seed := bytes.Repeat([]byte{0x42}, ed25519.SeedSize)
	privateKey := ed25519.NewKeyFromSeed(seed)
	keyFile, err := BackupSigningKeyFile(seed)
	if err != nil {
		t.Fatal(err)
	}
	signingKey, err := ParseBackupSigningKey([]byte(keyFile))
	if err != nil {
		t.Fatal(err)
	}
	keys = append(keys, KeyRecord{
		Algorithm: AlgorithmEd25519, KeyID: signingKey.KeyID(), PublicKey: base64.RawURLEncoding.EncodeToString(privateKey.Public().(ed25519.PublicKey)),
		Purpose: PurposeBackupSigning, State: KeyStateActive,
	})
	sort.Slice(keys, func(left, right int) bool { return keys[left].KeyID < keys[right].KeyID })
	registry := KeyRegistry{Keys: keys, RegistryID: "aabbccddeeff00112233445566778899", RegistryVersion: 1, Schema: RegistrySchema}
	registryBytes, err := EncodeKeyRegistry(registry)
	if err != nil {
		t.Fatal(err)
	}
	recipientIDs := make([]string, len(identities))
	for index, identity := range identities {
		recipientIDs[index] = identity.KeyID()
	}
	policy, err := NewPolicy(policySpec(payload, recipientIDs, signingKey.KeyID()), registry)
	if err != nil {
		t.Fatal(err)
	}
	result := fixture{
		backend: backend, identity: identities[0], policy: policy, registry: registry,
		registryBytes: registryBytes, signingKey: signingKey,
	}
	if len(identities) > 1 {
		result.otherIdentity = identities[1]
	}
	return result
}

func TestSealStopsAtPolicyPayloadBoundaryAndAborts(t *testing.T) {
	payload := []byte("bounded")
	fixture := newFixture(t, payload, 1)
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	reader := &countedByteReader{value: 'x'}
	if _, err := service.Seal(context.Background(), fixture.policy, reader, fixture.signingKey); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("unbounded payload error = %v", err)
	}
	if reader.count != uint64(len(payload))+1 {
		t.Fatalf("read %d bytes, want hard stop at %d", reader.count, len(payload)+1)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatalf("staging was not aborted after oversized input: %v", err)
	}
}

func TestClaimRequiresMatchingVerifiedReadback(t *testing.T) {
	payload := []byte("claim-bound")
	fixture := newFixture(t, payload, 1)
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	policy, _ := DecodePolicy(fixture.policy)
	requestBytes, err := encodeReadbackRequest(ReadbackRequest{
		ArtifactID: policy.ArtifactID, BackendID: testBackendID, PolicySHA256: HashCanonical(fixture.policy),
		RegistrySHA256: HashCanonical(fixture.registryBytes), RequestID: "11223344556677889900aabbccddeeff", Schema: ReadbackRequestSchema,
	})
	if err != nil {
		t.Fatal(err)
	}
	readback, err := fixture.backend.Readback(context.Background(), requestBytes)
	if err != nil {
		t.Fatal(err)
	}
	defer readback.Close()
	receipt, _ := decodeReceipt(readback.Receipt)
	forged, err := encodeClaim(Claim{
		ArtifactID: policy.ArtifactID, BackendID: testBackendID, ClaimID: testClaimID, IdentityKeyID: fixture.identity.KeyID(),
		ReadbackResponseSHA256: stringsOf("33", 32), ReceiptSHA256: HashCanonical(readback.Receipt), RegistrySHA256: HashCanonical(fixture.registryBytes),
		Schema: ClaimSchema, StorageRevision: receipt.StorageRevision,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readback.claim(context.Background(), forged); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("forged claim error = %v", err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); err != nil {
		t.Fatalf("forged claim consumed durable claim: %v", err)
	}
}

func TestSealRejectsBackendForgedReceipt(t *testing.T) {
	payload := []byte("receipt-bound")
	fixture := newFixture(t, payload, 1)
	service, err := NewService(&forgedReceiptBackend{memoryBackend: fixture.backend}, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("forged receipt commit error = %v", err)
	}
	if _, err := fixture.backend.Capabilities(context.Background()); !errors.Is(err, ErrCommitUnknown) {
		t.Fatalf("forged receipt did not quarantine backend: %v", err)
	}
}

func TestClaimRejectsForgedResponseAndQuarantinesBackend(t *testing.T) {
	payload := []byte("claim-response-bound")
	fixture := newFixture(t, payload, 1)
	baseService, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := baseService.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	backend := &forgedClaimResponseBackend{memoryBackend: fixture.backend}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAndClaim(context.Background(), fixture.policy, fixture.identity, testClaimID); !errors.Is(err, ErrClaimUnknown) || !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("forged claim response error = %v", err)
	}
	if _, err := backend.Capabilities(context.Background()); !errors.Is(err, ErrClaimUnknown) {
		t.Fatalf("forged claim response did not quarantine backend: %v", err)
	}
}

func TestSealPromotesFailedAbortToStagingUnknown(t *testing.T) {
	payload := []byte("staging-unknown")
	fixture := newFixture(t, payload, 1)
	injected := errors.New("injected abort failure")
	backend := &lifecycleBackend{memoryBackend: fixture.backend, abortErr: injected}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Seal(context.Background(), fixture.policy, bytes.NewReader([]byte("wrong")), fixture.signingKey)
	if !errors.Is(err, ErrStagingUnknown) || !errors.Is(err, ErrArtifactTampered) || !errors.Is(err, injected) {
		t.Fatalf("failed abort error = %v", err)
	}
	if backend.aborts != 1 || !backend.staging {
		t.Fatalf("abort count = %d, staging = %t", backend.aborts, backend.staging)
	}
}

func TestSealDoesNotAbortCommitUnknown(t *testing.T) {
	payload := []byte("commit-unknown")
	fixture := newFixture(t, payload, 1)
	injected := errors.New("injected commit acknowledgement loss")
	backend := &lifecycleBackend{memoryBackend: fixture.backend, commitErr: errors.Join(ErrCommitUnknown, injected)}
	service, err := NewService(backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey)
	if !errors.Is(err, ErrCommitUnknown) || !errors.Is(err, injected) {
		t.Fatalf("commit unknown error = %v", err)
	}
	if backend.aborts != 0 || !backend.staging {
		t.Fatalf("abort count = %d, staging evidence = %t", backend.aborts, backend.staging)
	}
}

func TestCheckStopsAtCiphertextBoundary(t *testing.T) {
	payload := []byte("ciphertext-bound")
	fixture := newFixture(t, payload, 1)
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	suffix := &countedByteReader{value: 'x'}
	boundedService, err := NewService(&suffixBackend{memoryBackend: fixture.backend, suffix: suffix}, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := boundedService.Check(context.Background(), fixture.policy, fixture.identity); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("trailing ciphertext error = %v", err)
	}
	if suffix.count != 1 {
		t.Fatalf("read %d trailing ciphertext bytes, want 1", suffix.count)
	}
}

func TestAgeHeaderReaderStopsAtHeaderBoundary(t *testing.T) {
	header := append([]byte("age-encryption.org/v1\n-> X25519 key\n"), bytes.Repeat([]byte("A"), maxAgeHeaderBytes)...)
	reader := &countingReader{reader: bytes.NewReader(header)}
	bounded := &ageHeaderBoundReader{reader: reader, remaining: maxAgeHeaderBytes, lineStart: true}
	if _, err := io.ReadAll(bounded); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("oversized header error = %v", err)
	}
	if reader.count != maxAgeHeaderBytes {
		t.Fatalf("read %d header bytes, want %d", reader.count, maxAgeHeaderBytes)
	}
}

type countedByteReader struct {
	count uint64
	value byte
}

func (reader *countedByteReader) Read(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	data[0] = reader.value
	reader.count++
	return 1, nil
}

var _ io.Reader = (*countedByteReader)(nil)

func policySpec(payload []byte, recipientIDs []string, signingKeyID string) PolicySpec {
	digest := sha256.Sum256(payload)
	return PolicySpec{
		ArtifactID: testArtifactID, ArtifactKind: ArtifactKindTransport, BackupPointID: testBackupPointID,
		CandidateSHA256: stringsOf("11", 32), CapturedAt: "2026-08-24T12:00:00Z",
		PayloadContractSHA256: stringsOf("22", 32), PayloadSHA256: hex.EncodeToString(digest[:]), PayloadSize: uint64(len(payload)),
		PolicyID: testPolicyID, RecipientKeyIDs: recipientIDs, SigningKeyID: signingKeyID, TransportMode: "direct-https",
	}
}

func legacyV1ApplicationPolicy(t *testing.T, spec PolicySpec, registry KeyRegistry) []byte {
	t.Helper()
	spec.ArtifactKind = ArtifactKindTransport
	policyBytes, err := NewPolicy(spec, registry)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := DecodePolicy(policyBytes)
	if err != nil {
		t.Fatal(err)
	}
	policy.ArtifactKind = ArtifactKindApplication
	policyBytes, err = EncodePolicy(policy)
	if err != nil {
		t.Fatal(err)
	}
	return policyBytes
}

func stringsOf(value string, count int) string {
	var output bytes.Buffer
	for index := 0; index < count; index++ {
		output.WriteString(value)
	}
	return output.String()
}

func setKeyState(t *testing.T, registry *KeyRegistry, keyID, state string) {
	t.Helper()
	for index := range registry.Keys {
		if registry.Keys[index].KeyID == keyID {
			registry.Keys[index].State = state
			return
		}
	}
	t.Fatalf("key %q not found", keyID)
}
