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

func TestDurableResultDeliveryFailureIsUnknown(t *testing.T) {
	for _, unknown := range []error{backupartifact.ErrCommitUnknown, backupartifact.ErrClaimUnknown} {
		err := writeDurableResult(failingWriter{}, result{ProductionGate: "NO_GO", Status: "DURABLE"}, unknown)
		if !errors.Is(err, unknown) {
			t.Fatalf("delivery error = %v, want %v", err, unknown)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}
