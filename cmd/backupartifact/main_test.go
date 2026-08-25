package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"go-file/internal/backupartifact"
	"go-file/internal/buildinfo"
)

func TestRunRejectsUnknownDuplicateAndRelativePaths(t *testing.T) {
	tests := []struct {
		arguments []string
		names     []string
	}{
		{arguments: []string{"--registry", "relative"}, names: []string{"registry"}},
		{arguments: []string{"--registry", `C:\one`, "--registry", `C:\two`}, names: []string{"registry"}},
		{arguments: []string{"--unknown", `C:\one`}, names: []string{"registry"}},
		{arguments: []string{"operand"}, names: []string{"registry"}},
	}
	for _, test := range tests {
		if _, err := parseFlags(test.arguments, test.names...); err == nil {
			t.Fatalf("arguments %q accepted", test.arguments)
		}
	}
}

func TestHelpStatesReferenceBackendIsNotProductionCapable(t *testing.T) {
	var output bytes.Buffer
	if err := run([]string{"help"}, strings.NewReader(""), &output); err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"production_capable=false", "standard input", "never provides plaintext output"} {
		if !strings.Contains(output.String(), required) {
			t.Fatalf("help is missing %q", required)
		}
	}
}

func TestVersionUsesCandidateBuildIdentity(t *testing.T) {
	oldVersion, oldRevision := buildinfo.Version, buildinfo.Revision
	buildinfo.Version = "v1.2.3"
	buildinfo.Revision = "0123456789abcdef0123456789abcdef01234567"
	t.Cleanup(func() {
		buildinfo.Version, buildinfo.Revision = oldVersion, oldRevision
	})

	var output bytes.Buffer
	if err := run([]string{"--version"}, strings.NewReader(""), &output); err != nil {
		t.Fatal(err)
	}
	want := "backupartifact v1.2.3 (0123456789abcdef0123456789abcdef01234567)\n"
	if output.String() != want {
		t.Fatalf("version = %q, want %q", output.String(), want)
	}
}

func TestInvalidBuildIdentityFailsBeforeVersionOutput(t *testing.T) {
	oldVersion, oldRevision := buildinfo.Version, buildinfo.Revision
	buildinfo.Version, buildinfo.Revision = "", ""
	t.Cleanup(func() {
		buildinfo.Version, buildinfo.Revision = oldVersion, oldRevision
	})

	var stdout, stderr bytes.Buffer
	if status := realMain([]string{"--version"}, strings.NewReader(""), &stdout, &stderr); status != 1 {
		t.Fatalf("realMain status = %d, want 1", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("invalid build emitted stdout %q", stdout.String())
	}
	if got, want := stderr.String(), "backupartifact: invalid build metadata\n"; got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

func TestResultIsCanonicalAndHasNoNewline(t *testing.T) {
	var output bytes.Buffer
	err := writeResult(&output, result{ProductionCapable: false, ProductionGate: "NO_GO", Status: "CHECKED_NOT_CLAIMED"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"claimed":false,"production_capable":false,"production_gate":"NO_GO","status":"CHECKED_NOT_CLAIMED"}`
	if output.String() != want {
		t.Fatalf("result = %q, want %q", output.String(), want)
	}
}

func TestLegacyApplicationStatusCannotBeConfusedWithV2Evidence(t *testing.T) {
	legacy := backupartifact.Policy{ArtifactKind: backupartifact.ArtifactKindApplication, Schema: backupartifact.PolicySchemaV1}
	v2 := backupartifact.Policy{ArtifactKind: backupartifact.ArtifactKindApplication, Schema: backupartifact.PolicySchemaV2}
	transport := backupartifact.Policy{ArtifactKind: backupartifact.ArtifactKindTransport, Schema: backupartifact.PolicySchemaV1}

	if got, want := legacyApplicationStatus(legacy, "POLICY_VALID"), "LEGACY_APPLICATION_POLICY_VALID_REFERENCE_READBACK_ONLY"; got != want {
		t.Fatalf("legacy policy status = %q, want %q", got, want)
	}
	if got, want := legacyApplicationStatus(legacy, "VERIFIED_CLAIMED"), "LEGACY_APPLICATION_VERIFIED_CLAIMED_REFERENCE_READBACK_ONLY"; got != want {
		t.Fatalf("legacy claim status = %q, want %q", got, want)
	}
	if got, want := legacyApplicationStatus(legacy, "COMMIT_RECONCILED_CHECKED_NOT_CLAIMED"), "LEGACY_APPLICATION_COMMIT_RECONCILED_CHECKED_NOT_CLAIMED_REFERENCE_READBACK_ONLY"; got != want {
		t.Fatalf("legacy reconcile status = %q, want %q", got, want)
	}
	if got := legacyApplicationStatus(v2, "POLICY_VALID"); got != "POLICY_VALID" {
		t.Fatalf("V2 policy status = %q", got)
	}
	if got := legacyApplicationStatus(transport, "CHECKED_NOT_CLAIMED"); got != "CHECKED_NOT_CLAIMED" {
		t.Fatalf("transport status = %q", got)
	}
}

func TestDurableResultDeliveryFailureIsUnknown(t *testing.T) {
	for _, unknown := range []error{backupartifact.ErrCommitUnknown, backupartifact.ErrClaimUnknown} {
		for _, writer := range []io.Writer{failingWriter{}, shortWriter{}} {
			err := writeDurableResult(writer, result{ProductionGate: "NO_GO", Status: "DURABLE"}, unknown)
			if !errors.Is(err, unknown) {
				t.Fatalf("delivery error = %v, want %v", err, unknown)
			}
			if _, short := writer.(shortWriter); short && !errors.Is(err, io.ErrShortWrite) {
				t.Fatalf("short delivery error = %v, want io.ErrShortWrite", err)
			}
		}
	}
}

func TestWriteResultRejectsSilentShortWrite(t *testing.T) {
	if err := writeResult(shortWriter{}, result{ProductionGate: "NO_GO", Status: "DURABLE"}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write error = %v, want io.ErrShortWrite", err)
	}
}

func TestUnknownStateErrorsAreDistinctAndDominant(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{err: errors.Join(backupartifact.ErrArtifactTampered, backupartifact.ErrStagingUnknown), want: "backupartifact: artifact staging cleanup outcome is unknown"},
		{err: errors.Join(backupartifact.ErrArtifactTampered, backupartifact.ErrCommitUnknown), want: "backupartifact: artifact commit outcome is unknown"},
		{err: errors.Join(backupartifact.ErrArtifactTampered, backupartifact.ErrClaimUnknown), want: "backupartifact: artifact claim outcome is unknown"},
		{err: errors.Join(backupartifact.ErrStagingUnknown, backupartifact.ErrCommitUnknown), want: "backupartifact: artifact commit outcome is unknown"},
		{err: errors.Join(backupartifact.ErrClaimUnknown, backupartifact.ErrStagingUnknown), want: "backupartifact: artifact staging cleanup outcome is unknown"},
		{err: errors.Join(backupartifact.ErrClaimUnknown, backupartifact.ErrStagingUnknown, backupartifact.ErrCommitUnknown), want: "backupartifact: artifact commit outcome is unknown"},
	}
	for _, test := range tests {
		if got := redactedError(test.err); got != test.want {
			t.Fatalf("redacted error = %q, want %q", got, test.want)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

type shortWriter struct{}

func (shortWriter) Write(data []byte) (int, error) {
	return len(data) - 1, nil
}
