package backupartifact

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestApplicationPayloadRoundTripIsIndependentOfReadBoundaries(t *testing.T) {
	contents := applicationPayloadTestContents()
	var first, second bytes.Buffer
	firstSummary, err := streamApplicationPayload(context.Background(), &first, applicationPayloadTestMembers(contents, 0))
	if err != nil {
		t.Fatal(err)
	}
	secondSummary, err := streamApplicationPayload(context.Background(), &second, applicationPayloadTestMembers(contents, 7))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("payload encoding depends on source read boundaries")
	}
	if firstSummary.SHA256 != secondSummary.SHA256 || firstSummary.Size != secondSummary.Size || !slices.Equal(firstSummary.Members, secondSummary.Members) {
		t.Fatalf("summaries differ: %#v != %#v", firstSummary, secondSummary)
	}

	validated, err := validateApplicationPayload(context.Background(), bytes.NewReader(first.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if validated.SHA256 != firstSummary.SHA256 || validated.Size != firstSummary.Size || len(validated.Members) != len(firstSummary.Members) {
		t.Fatalf("validated summary = %#v, want %#v", validated, firstSummary)
	}
	for index := range validated.Members {
		if validated.Members[index] != firstSummary.Members[index] {
			t.Fatalf("member %d = %#v, want %#v", index, validated.Members[index], firstSummary.Members[index])
		}
	}
	if firstSummary.Size != uint64(first.Len()) {
		t.Fatalf("summary size = %d, encoded size = %d", firstSummary.Size, first.Len())
	}
	digest := sha256.Sum256(first.Bytes())
	if firstSummary.SHA256 != hex.EncodeToString(digest[:]) {
		t.Fatalf("summary digest = %s", firstSummary.SHA256)
	}
	if firstSummary.Members[0].Size != uint64(len(contents[0])) || firstSummary.Members[0].Name != "mysql.sql" {
		t.Fatalf("first member = %#v", firstSummary.Members[0])
	}
}

func TestApplicationPayloadTypedMeasurementUsesFixedOrder(t *testing.T) {
	contents := applicationPayloadTestContents()
	measurement, err := MeasureApplicationPayload(context.Background(), applicationPayloadTestSources(contents))
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	summary, err := streamApplicationPayload(context.Background(), &encoded, applicationPayloadTestMembers(contents, 0))
	if err != nil {
		t.Fatal(err)
	}
	if measurement.SHA256 != summary.SHA256 || measurement.Size != summary.Size {
		t.Fatalf("measurement = %#v, want SHA-256 %s size %d", measurement, summary.SHA256, summary.Size)
	}

	missing := applicationPayloadTestSources(contents)
	missing.SecretsTar = nil
	if _, err := MeasureApplicationPayload(context.Background(), missing); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("missing source error = %v, want ErrInvalidPayload", err)
	}
}

func TestApplicationPayloadUsesFixedMembersAndContract(t *testing.T) {
	wantNames := []string{"mysql.sql", "app-data.tar", "secrets.tar", "mysql-tls.tar", "deploy-config.tar", "environment.env", "images.txt", "bind-files.txt"}
	if got := applicationPayloadNames(); strings.Join(got, "\n") != strings.Join(wantNames, "\n") {
		t.Fatalf("member names = %q", got)
	}
	got := applicationPayloadNames()
	got[0] = "changed"
	if applicationPayloadNames()[0] != "mysql.sql" {
		t.Fatal("member name caller mutated canonical order")
	}
	if got, want := ApplicationPayloadContractSHA256(), "8619826ca54cad1403dec639bfc20939f9fd1415ad9c05fd54db37a80b17fa27"; got != want {
		t.Fatalf("contract SHA-256 = %q, want %q", got, want)
	}
}

func TestApplicationPayloadEmptyMemberGoldenVector(t *testing.T) {
	contents := make([][]byte, len(applicationPayloadMemberNames))
	var encoded bytes.Buffer
	summary, err := streamApplicationPayload(context.Background(), &encoded, applicationPayloadTestMembers(contents, 0))
	if err != nil {
		t.Fatal(err)
	}
	if encoded.Len() != applicationPayloadMinimumBytes || summary.Size != applicationPayloadMinimumBytes {
		t.Fatalf("empty payload size = %d, want %d", encoded.Len(), applicationPayloadMinimumBytes)
	}
	if got, want := summary.SHA256, "d2dd17519eefe443da50c4565eaa983cb99d89f3dc87252aa8e1690558b529ec"; got != want {
		t.Fatalf("empty payload SHA-256 = %q, want %q", got, want)
	}
	for _, member := range summary.Members {
		if member.Size != 0 || member.SHA256 != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
			t.Fatalf("empty member summary = %#v", member)
		}
	}
	validated, err := validateApplicationPayload(context.Background(), bytes.NewReader(encoded.Bytes()))
	if err != nil || validated.SHA256 != summary.SHA256 || validated.Size != summary.Size {
		t.Fatalf("golden validation = %#v, error = %v", validated, err)
	}
}

func TestApplicationPayloadWriterRejectsMissingUnknownDuplicateAndOutOfOrderMembersBeforeOutput(t *testing.T) {
	valid := applicationPayloadTestMembers(applicationPayloadTestContents(), 0)
	tests := []struct {
		name    string
		members []applicationPayloadMember
	}{
		{name: "missing", members: valid[:len(valid)-1]},
		{name: "unknown", members: mutatePayloadMember(valid, 2, "unknown.tar")},
		{name: "duplicate", members: mutatePayloadMember(valid, 2, valid[1].Name)},
		{name: "out of order", members: swapPayloadMembers(valid, 1, 2)},
		{name: "nil reader", members: nilPayloadMemberReader(valid, 3)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			if _, err := streamApplicationPayload(context.Background(), &output, test.members); !errors.Is(err, ErrInvalidPayload) {
				t.Fatalf("error = %v, want ErrInvalidPayload", err)
			}
			if output.Len() != 0 {
				t.Fatalf("invalid input wrote %d bytes", output.Len())
			}
		})
	}
}

func TestApplicationPayloadValidatorRejectsTamperTruncationAndTrailingData(t *testing.T) {
	var canonical bytes.Buffer
	if _, err := streamApplicationPayload(context.Background(), &canonical, applicationPayloadTestMembers(applicationPayloadTestContents(), 0)); err != nil {
		t.Fatal(err)
	}
	encoded := canonical.Bytes()
	memberEnd := bytes.IndexByte(encoded, payloadFrameMemberEnd)
	if memberEnd < 0 {
		t.Fatal("member end frame not found")
	}
	globalEnd := len(encoded) - payloadGlobalEndBytes
	tests := []struct {
		name    string
		payload []byte
	}{
		{name: "wrong magic", payload: mutatePayloadByte(encoded, 0)},
		{name: "unknown member", payload: mutatePayloadByte(encoded, len(applicationPayloadMagic)+3)},
		{name: "member digest", payload: mutatePayloadByte(encoded, memberEnd+1+1+4+8)},
		{name: "global size", payload: mutatePayloadByte(encoded, globalEnd+2)},
		{name: "manifest", payload: mutatePayloadByte(encoded, globalEnd+18)},
		{name: "truncated", payload: append([]byte(nil), encoded[:len(encoded)-1]...)},
		{name: "trailing member", payload: append(append([]byte(nil), encoded...), payloadFrameMemberBegin)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := validateApplicationPayload(context.Background(), bytes.NewReader(test.payload)); !errors.Is(err, ErrInvalidPayload) {
				t.Fatalf("error = %v, want ErrInvalidPayload", err)
			}
		})
	}
}

func TestApplicationPayloadValidatorRejectsEverySingleByteMutation(t *testing.T) {
	contents := applicationPayloadTestContents()
	contents[1] = []byte("small-app-data")
	var canonical bytes.Buffer
	if _, err := streamApplicationPayload(context.Background(), &canonical, applicationPayloadTestMembers(contents, 0)); err != nil {
		t.Fatal(err)
	}
	for index := range canonical.Bytes() {
		mutated := mutatePayloadByte(canonical.Bytes(), index)
		if _, err := validateApplicationPayload(context.Background(), bytes.NewReader(mutated)); !errors.Is(err, ErrInvalidPayload) {
			t.Fatalf("byte mutation at offset %d returned %v, want ErrInvalidPayload", index, err)
		}
	}
}

func TestApplicationPayloadValidatorRejectsNoncanonicalChunking(t *testing.T) {
	encoded := selfConsistentNoncanonicalChunkPayload(t)
	if _, err := validateApplicationPayload(context.Background(), bytes.NewReader(encoded)); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("error = %v, want ErrInvalidPayload", err)
	}
}

func TestApplicationPayloadPropagatesCancellationAndIOFailures(t *testing.T) {
	members := applicationPayloadTestMembers(applicationPayloadTestContents(), 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := streamApplicationPayload(ctx, io.Discard, members); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled write error = %v", err)
	}

	if _, err := streamApplicationPayload(context.Background(), failingPayloadWriter{}, members); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error = %v", err)
	}
	if _, err := validateApplicationPayload(context.Background(), errorPayloadReader{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("read error = %v", err)
	}
	if _, err := validateApplicationPayload(ctx, bytes.NewReader(nil)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled validation error = %v", err)
	}

	writeCtx, cancelWrite := context.WithCancel(context.Background())
	cancelingMembers := applicationPayloadTestMembers(applicationPayloadTestContents(), 0)
	cancelingMembers[0].Reader = &cancelAfterReadPayloadReader{reader: cancelingMembers[0].Reader, cancel: cancelWrite}
	if _, err := streamApplicationPayload(writeCtx, io.Discard, cancelingMembers); !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-stream canceled write error = %v", err)
	}

	var encoded bytes.Buffer
	if _, err := streamApplicationPayload(context.Background(), &encoded, applicationPayloadTestMembers(applicationPayloadTestContents(), 0)); err != nil {
		t.Fatal(err)
	}
	readCtx, cancelRead := context.WithCancel(context.Background())
	cancelingReader := &cancelAfterReadPayloadReader{reader: bytes.NewReader(encoded.Bytes()), cancel: cancelRead}
	if _, err := validateApplicationPayload(readCtx, cancelingReader); !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-stream canceled validation error = %v", err)
	}

	stalledMembers := applicationPayloadTestMembers(applicationPayloadTestContents(), 0)
	stalledMembers[0].Reader = zeroProgressPayloadReader{}
	if _, err := streamApplicationPayload(context.Background(), io.Discard, stalledMembers); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("zero-progress write error = %v", err)
	}
	if _, err := validateApplicationPayload(context.Background(), zeroProgressPayloadReader{}); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("zero-progress validation error = %v", err)
	}
}

func TestApplicationPayloadEncodedLimitFailsClosed(t *testing.T) {
	writer := &applicationPayloadWriter{destination: io.Discard, digest: sha256.New(), size: maxArtifactPayloadBytes}
	if err := writer.write([]byte{1}); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("writer limit error = %v", err)
	}
	reader := &applicationPayloadReader{source: bytes.NewReader([]byte{1}), digest: sha256.New(), size: maxArtifactPayloadBytes}
	var value [1]byte
	if err := reader.readFull(value[:]); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("reader limit error = %v", err)
	}
}

func TestApplicationPayloadGenericSealIsRejectedAndTypedSealValidatesCanonicalFraming(t *testing.T) {
	var encoded bytes.Buffer
	if _, err := streamApplicationPayload(context.Background(), &encoded, applicationPayloadTestMembers(applicationPayloadTestContents(), 0)); err != nil {
		t.Fatal(err)
	}
	payload := encoded.Bytes()
	fixture := newFixture(t, payload, 1)
	spec := policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
	policy, err := NewPolicy(spec, fixture.registry)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("generic application seal error = %v, want ErrInvalidRecord", err)
	}
	if _, err := service.SealApplicationPayload(context.Background(), policy, applicationPayloadTestSources(applicationPayloadTestContents()), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), policy, fixture.identity); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationPayloadTypedSealRegeneratesAndMatchesMeasurement(t *testing.T) {
	contents := applicationPayloadTestContents()
	measurement, err := MeasureApplicationPayload(context.Background(), applicationPayloadTestSources(contents))
	if err != nil {
		t.Fatal(err)
	}
	fixture := newFixture(t, []byte("fixture"), 1)
	spec := policySpec([]byte("fixture"), []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
	spec.PayloadSHA256 = measurement.SHA256
	spec.PayloadSize = measurement.Size
	policy, err := NewPolicy(spec, fixture.registry)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SealApplicationPayload(context.Background(), policy, applicationPayloadTestSources(contents), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Check(context.Background(), policy, fixture.identity); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationPayloadTypedSealRejectsEveryMemberMismatchAndAborts(t *testing.T) {
	contents := applicationPayloadTestContents()
	measurement, err := MeasureApplicationPayload(context.Background(), applicationPayloadTestSources(contents))
	if err != nil {
		t.Fatal(err)
	}
	for changed := range contents {
		t.Run(applicationPayloadMemberNames[changed], func(t *testing.T) {
			fixture := newFixture(t, []byte("fixture"), 1)
			spec := policySpec([]byte("fixture"), []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
			spec.ArtifactID = fmt.Sprintf("%032x", changed+1)
			spec.PolicyID = fmt.Sprintf("%032x", changed+101)
			spec.ArtifactKind = ArtifactKindApplication
			spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
			spec.PayloadSHA256 = measurement.SHA256
			spec.PayloadSize = measurement.Size
			policy, policyErr := NewPolicy(spec, fixture.registry)
			if policyErr != nil {
				t.Fatal(policyErr)
			}
			service, serviceErr := NewService(fixture.backend, fixture.registryBytes)
			if serviceErr != nil {
				t.Fatal(serviceErr)
			}
			mutated := make([][]byte, len(contents))
			for index := range contents {
				mutated[index] = append([]byte(nil), contents[index]...)
			}
			mutated[changed][0] ^= 1
			if _, sealErr := service.SealApplicationPayload(context.Background(), policy, applicationPayloadTestSources(mutated), fixture.signingKey); !errors.Is(sealErr, ErrArtifactTampered) {
				t.Fatalf("mismatch error = %v, want ErrArtifactTampered", sealErr)
			}
			if fixture.backend.staging {
				t.Fatal("mismatch retained backend staging")
			}
			if _, sealErr := service.Seal(context.Background(), fixture.policy, bytes.NewReader([]byte("fixture")), fixture.signingKey); sealErr != nil {
				t.Fatalf("seal after mismatch abort: %v", sealErr)
			}
		})
	}
}

func TestApplicationPayloadTypedSealRejectsSizeMismatchAndAborts(t *testing.T) {
	contents := applicationPayloadTestContents()
	measurement, err := MeasureApplicationPayload(context.Background(), applicationPayloadTestSources(contents))
	if err != nil {
		t.Fatal(err)
	}
	fixture := newFixture(t, []byte("fixture"), 1)
	spec := policySpec([]byte("fixture"), []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
	spec.PayloadSHA256 = measurement.SHA256
	spec.PayloadSize = measurement.Size
	policy, err := NewPolicy(spec, fixture.registry)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	contents[0] = append(contents[0], 0)
	if _, err := service.SealApplicationPayload(context.Background(), policy, applicationPayloadTestSources(contents), fixture.signingKey); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("size mismatch error = %v, want ErrArtifactTampered", err)
	}
	if fixture.backend.staging {
		t.Fatal("size mismatch retained backend staging")
	}
}

func TestApplicationPayloadCheckHandlesCiphertextCancellationAndNoProgress(t *testing.T) {
	payload := []byte("ciphertext-reader-behavior")
	fixture := newFixture(t, payload, 1)
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancelingService, err := NewService(&transformCiphertextBackend{
		memoryBackend: fixture.backend,
		transform: func(source io.ReadCloser) io.ReadCloser {
			return &cancelingCiphertextReader{source: source, cancel: cancel}
		},
	}, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cancelingService.Check(ctx, fixture.policy, fixture.identity); !errors.Is(err, context.Canceled) {
		t.Fatalf("ciphertext cancellation error = %v, want context.Canceled", err)
	}

	stalledService, err := NewService(&transformCiphertextBackend{
		memoryBackend: fixture.backend,
		transform: func(source io.ReadCloser) io.ReadCloser {
			return &stalledCiphertextReader{source: source}
		},
	}, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stalledService.Check(context.Background(), fixture.policy, fixture.identity); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("ciphertext no-progress error = %v, want ErrArtifactTampered", err)
	}
}

func TestApplicationPayloadSealRejectsNoncanonicalFramingAndAborts(t *testing.T) {
	payload := bytes.Repeat([]byte("not-canonical-framing"), 32)
	fixture := newFixture(t, payload, 1)
	spec := policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
	policy, err := NewPolicy(spec, fixture.registry)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), policy, bytes.NewReader(payload), fixture.signingKey); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("generic application payload error = %v, want ErrInvalidRecord", err)
	}
	transportPolicy, err := NewPolicy(policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID()), fixture.registry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), transportPolicy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatalf("failed application seal retained staging: %v", err)
	}
}

func TestApplicationPayloadReadbackAcceptsAuthenticReboundCanonicalFraming(t *testing.T) {
	var encoded bytes.Buffer
	if _, err := streamApplicationPayload(context.Background(), &encoded, applicationPayloadTestMembers(applicationPayloadTestContents(), 0)); err != nil {
		t.Fatal(err)
	}
	payload := encoded.Bytes()
	fixture := newFixture(t, payload, 1)
	spec := policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
	v2Policy, err := NewPolicy(spec, fixture.registry)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	rebindStoredArtifactPolicy(t, fixture, v2Policy)
	if _, err := service.Check(context.Background(), v2Policy, fixture.identity); err != nil {
		t.Fatalf("authentic canonical rebound readback: %v", err)
	}
}

func TestApplicationPayloadReadbackRejectsIndependentlyStoredNoncanonicalFraming(t *testing.T) {
	payload := bytes.Repeat([]byte("not-canonical-framing"), 32)
	fixture := newFixture(t, payload, 1)
	spec := policySpec(payload, []string{fixture.identity.KeyID()}, fixture.signingKey.KeyID())
	spec.ArtifactKind = ArtifactKindApplication
	spec.PayloadContractSHA256 = ApplicationPayloadContractSHA256()
	v2Policy, err := NewPolicy(spec, fixture.registry)
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(fixture.backend, fixture.registryBytes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), fixture.policy, bytes.NewReader(payload), fixture.signingKey); err != nil {
		t.Fatal(err)
	}
	rebindStoredArtifactPolicy(t, fixture, v2Policy)
	if _, err := service.Check(context.Background(), v2Policy, fixture.identity); !errors.Is(err, ErrArtifactTampered) {
		t.Fatalf("noncanonical readback error = %v, want ErrArtifactTampered", err)
	}
}

func applicationPayloadTestContents() [][]byte {
	return [][]byte{
		[]byte("CREATE DATABASE gfp;\n\x00"),
		bytes.Repeat([]byte("app-data"), applicationPayloadChunkBytes/8+1),
		[]byte("secrets"),
		[]byte("mysql-tls"),
		[]byte("deploy-config"),
		[]byte("APP_IMAGE=example@sha256:" + strings.Repeat("1", 64) + "\n"),
		[]byte("app_image_id=sha256:" + strings.Repeat("2", 64) + "\n"),
		[]byte("app:/run/secrets/gfp/audit_hmac_key sha256:" + strings.Repeat("3", 64) + "\n"),
	}
}

func applicationPayloadTestSources(contents [][]byte) ApplicationPayloadSources {
	return ApplicationPayloadSources{
		MySQLSQL: bytes.NewReader(contents[0]), AppDataTar: bytes.NewReader(contents[1]), SecretsTar: bytes.NewReader(contents[2]),
		MySQLTLSTar: bytes.NewReader(contents[3]), DeployConfigTar: bytes.NewReader(contents[4]), EnvironmentEnv: bytes.NewReader(contents[5]),
		ImagesTXT: bytes.NewReader(contents[6]), BindFilesTXT: bytes.NewReader(contents[7]),
	}
}

func selfConsistentNoncanonicalChunkPayload(t *testing.T) []byte {
	t.Helper()
	var encoded bytes.Buffer
	output := &applicationPayloadWriter{destination: &encoded, digest: sha256.New()}
	if err := output.write(applicationPayloadMagic); err != nil {
		t.Fatal(err)
	}
	summaries := make([]applicationPayloadMemberSummary, 0, len(applicationPayloadMemberNames))
	var memberDataSize uint64
	for index, name := range applicationPayloadMemberNames {
		if err := writePayloadMemberBegin(output, index, name); err != nil {
			t.Fatal(err)
		}
		data := []byte(nil)
		chunks := uint32(0)
		if index == 0 {
			data = []byte("xy")
			if err := writePayloadChunk(output, index, 0, data[:1]); err != nil {
				t.Fatal(err)
			}
			if err := writePayloadChunk(output, index, 1, data[1:]); err != nil {
				t.Fatal(err)
			}
			chunks = 2
		}
		digest := sha256.Sum256(data)
		if err := writePayloadMemberEnd(output, index, chunks, uint64(len(data)), digest[:]); err != nil {
			t.Fatal(err)
		}
		summaries = append(summaries, applicationPayloadMemberSummary{Name: name, SHA256: hex.EncodeToString(digest[:]), Size: uint64(len(data))})
		memberDataSize += uint64(len(data))
	}
	manifest := applicationPayloadManifestDigest(summaries)
	if err := writePayloadGlobalEnd(output, memberDataSize, output.size+payloadGlobalEndBytes, manifest); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

func applicationPayloadTestMembers(contents [][]byte, step int) []applicationPayloadMember {
	members := make([]applicationPayloadMember, len(applicationPayloadMemberNames))
	for index, name := range applicationPayloadMemberNames {
		var reader io.Reader = bytes.NewReader(contents[index])
		if step > 0 {
			reader = &steppedPayloadReader{content: contents[index], step: step}
		}
		members[index] = applicationPayloadMember{Name: name, Reader: reader}
	}
	return members
}

func mutatePayloadMember(source []applicationPayloadMember, index int, name string) []applicationPayloadMember {
	result := append([]applicationPayloadMember(nil), source...)
	result[index].Name = name
	return result
}

func swapPayloadMembers(source []applicationPayloadMember, left, right int) []applicationPayloadMember {
	result := append([]applicationPayloadMember(nil), source...)
	result[left], result[right] = result[right], result[left]
	return result
}

func nilPayloadMemberReader(source []applicationPayloadMember, index int) []applicationPayloadMember {
	result := append([]applicationPayloadMember(nil), source...)
	result[index].Reader = nil
	return result
}

func mutatePayloadByte(source []byte, index int) []byte {
	result := append([]byte(nil), source...)
	result[index] ^= 0xff
	return result
}

type steppedPayloadReader struct {
	content []byte
	offset  int
	step    int
}

func (reader *steppedPayloadReader) Read(output []byte) (int, error) {
	if reader.offset == len(reader.content) {
		return 0, io.EOF
	}
	count := reader.step
	if count > len(output) {
		count = len(output)
	}
	if count > len(reader.content)-reader.offset {
		count = len(reader.content) - reader.offset
	}
	copy(output, reader.content[reader.offset:reader.offset+count])
	reader.offset += count
	return count, nil
}

type failingPayloadWriter struct{}

func (failingPayloadWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

type errorPayloadReader struct{}

func (errorPayloadReader) Read([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

type zeroProgressPayloadReader struct{}

func (zeroProgressPayloadReader) Read([]byte) (int, error) {
	return 0, nil
}

type cancelAfterReadPayloadReader struct {
	reader io.Reader
	cancel context.CancelFunc
	done   bool
}

type cancelingCiphertextReader struct {
	source io.ReadCloser
	cancel context.CancelFunc
	done   bool
}

func (reader *cancelingCiphertextReader) Read(output []byte) (int, error) {
	if len(output) > 1 {
		output = output[:1]
	}
	read, err := reader.source.Read(output)
	if read > 0 && !reader.done {
		reader.done = true
		reader.cancel()
	}
	return read, err
}

func (reader *cancelingCiphertextReader) Close() error {
	return reader.source.Close()
}

type stalledCiphertextReader struct {
	source io.ReadCloser
}

func (*stalledCiphertextReader) Read([]byte) (int, error) {
	return 0, nil
}

func (reader *stalledCiphertextReader) Close() error {
	return reader.source.Close()
}

func (reader *cancelAfterReadPayloadReader) Read(output []byte) (int, error) {
	read, err := reader.reader.Read(output)
	if read > 0 && !reader.done {
		reader.done = true
		reader.cancel()
	}
	return read, err
}

func rebindStoredArtifactPolicy(t *testing.T, fixture fixture, policyBytes []byte) {
	t.Helper()
	fixture.backend.mu.Lock()
	defer fixture.backend.mu.Unlock()
	artifact := fixture.backend.artifact
	if artifact == nil {
		t.Fatal("stored artifact is unavailable")
	}
	request, err := decodeCreateRequest(artifact.createRequest)
	if err != nil {
		t.Fatal(err)
	}
	request.PolicySHA256 = HashCanonical(policyBytes)
	createRequestBytes, err := encodeCreateRequest(request)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := decodeEnvelope(artifact.envelope)
	if err != nil {
		t.Fatal(err)
	}
	envelope.PolicySHA256 = HashCanonical(policyBytes)
	envelopeBytes, err := encodeEnvelope(envelope)
	if err != nil {
		t.Fatal(err)
	}
	detached := ed25519.Sign(fixture.signingKey.key, append([]byte(signatureDomain), envelopeBytes...))
	signatureBytes, err := encodeSignature(Signature{
		Algorithm: AlgorithmEd25519, EnvelopeSHA256: HashCanonical(envelopeBytes), KeyID: fixture.signingKey.KeyID(),
		Schema: SignatureSchema, Signature: base64.RawURLEncoding.EncodeToString(detached),
	})
	if err != nil {
		t.Fatal(err)
	}
	receiptBytes, err := encodeReceipt(StorageReceipt{
		ArtifactID: envelope.ArtifactID, BackendID: testBackendID, BackendKind: "reference-filesystem",
		CiphertextSHA256: envelope.CiphertextSHA256, CiphertextSize: envelope.CiphertextSize,
		CreateRequestSHA256: HashCanonical(createRequestBytes), EnvelopeSHA256: HashCanonical(envelopeBytes),
		PolicySHA256: HashCanonical(policyBytes), ProductionCapable: false, Schema: ReceiptSchema,
		SignatureSHA256: HashCanonical(signatureBytes),
		StorageRevision: hashParts(createRequestBytes, policyBytes, envelopeBytes, signatureBytes, []byte(envelope.CiphertextSHA256)),
	})
	if err != nil {
		t.Fatal(err)
	}
	artifact.createRequest = createRequestBytes
	artifact.policy = append([]byte(nil), policyBytes...)
	artifact.envelope = envelopeBytes
	artifact.signature = signatureBytes
	artifact.receipt = receiptBytes
}
