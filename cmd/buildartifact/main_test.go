package main

import (
	"os"
	"strings"
	"testing"
)

const testRevision = "0123456789abcdef0123456789abcdef01234567"

func TestValidateBuildOptionsFailsClosed(t *testing.T) {
	valid := buildOptions{
		artifact: "go-file",
		version:  "v1.2.3",
		revision: testRevision,
		output:   "build/go-file",
		goos:     "linux",
		goarch:   "amd64",
		goamd64:  "v1",
		cgo:      "1",
	}
	if err := validateBuildOptions(valid, "linux"); err != nil {
		t.Fatalf("validateBuildOptions(valid) error = %v", err)
	}

	tests := []struct {
		name     string
		hostGOOS string
		mutate   func(*buildOptions)
	}{
		{name: "missing artifact", hostGOOS: "linux", mutate: func(options *buildOptions) { options.artifact = "" }},
		{name: "unknown artifact", hostGOOS: "linux", mutate: func(options *buildOptions) { options.artifact = "./cmd/backupartifact" }},
		{name: "missing version", hostGOOS: "linux", mutate: func(options *buildOptions) { options.version = "" }},
		{name: "invalid version", hostGOOS: "linux", mutate: func(options *buildOptions) { options.version = "1.2.3" }},
		{name: "missing revision", hostGOOS: "linux", mutate: func(options *buildOptions) { options.revision = "" }},
		{name: "short revision", hostGOOS: "linux", mutate: func(options *buildOptions) { options.revision = "0123456" }},
		{name: "missing output", hostGOOS: "linux", mutate: func(options *buildOptions) { options.output = "" }},
		{name: "missing goos", hostGOOS: "linux", mutate: func(options *buildOptions) { options.goos = "" }},
		{name: "Windows target", hostGOOS: "linux", mutate: func(options *buildOptions) { options.goos = "windows" }},
		{name: "Darwin target", hostGOOS: "linux", mutate: func(options *buildOptions) { options.goos = "darwin" }},
		{name: "missing goarch", hostGOOS: "linux", mutate: func(options *buildOptions) { options.goarch = "" }},
		{name: "Linux arm64 target", hostGOOS: "linux", mutate: func(options *buildOptions) { options.goarch = "arm64"; options.goamd64 = "" }},
		{name: "missing cgo", hostGOOS: "linux", mutate: func(options *buildOptions) { options.cgo = "" }},
		{name: "static cgo combination", hostGOOS: "linux", mutate: func(options *buildOptions) { options.cgo = "0" }},
		{name: "invalid cgo", hostGOOS: "linux", mutate: func(options *buildOptions) { options.cgo = "2" }},
		{name: "missing goamd64", hostGOOS: "linux", mutate: func(options *buildOptions) { options.goamd64 = "" }},
		{name: "nonbaseline goamd64", hostGOOS: "linux", mutate: func(options *buildOptions) { options.goamd64 = "v3" }},
		{name: "Windows builder", hostGOOS: "windows", mutate: func(options *buildOptions) {}},
		{name: "Darwin builder", hostGOOS: "darwin", mutate: func(options *buildOptions) {}},
		{name: "other non-Linux builder", hostGOOS: "freebsd", mutate: func(options *buildOptions) {}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := valid
			test.mutate(&options)
			if err := validateBuildOptions(options, test.hostGOOS); err == nil {
				t.Fatal("validateBuildOptions succeeded")
			}
		})
	}
}

func TestArtifactGoCommandUsesRequiredVersion(t *testing.T) {
	if err := verifyGoCommandVersion(); err != nil {
		t.Fatal(err)
	}
}

func TestStaticBuildFlagIsRejected(t *testing.T) {
	if _, err := parseBuildOptions([]string{"-static", "-cgo=1"}); err == nil {
		t.Fatal("parseBuildOptions accepted the removed static build strategy")
	}
}

func TestLinuxBuildStrategy(t *testing.T) {
	options := buildOptions{
		artifact: "go-file",
		version:  "v1.2.3",
		revision: testRevision,
		output:   "build/go-file",
		goos:     "linux",
		goarch:   "amd64",
		goamd64:  "v1",
		cgo:      "1",
	}
	arguments := strings.Join(buildArguments(options), " ")
	if !strings.Contains(arguments, "-buildmode=pie") {
		t.Fatalf("linux build arguments do not select PIE: %s", arguments)
	}
	if !strings.HasSuffix(arguments, " -o build/go-file .") {
		t.Fatalf("application build arguments select the wrong package: %s", arguments)
	}

	options.artifact = "backupartifact"
	options.output = "build/backupartifact"
	helperArguments := strings.Join(buildArguments(options), " ")
	if !strings.HasSuffix(helperArguments, " -o build/backupartifact ./cmd/backupartifact") {
		t.Fatalf("helper build arguments select the wrong package: %s", helperArguments)
	}
	for _, forbidden := range []string{"-static", "extldflags", "netgo", "osusergo"} {
		if strings.Contains(arguments, forbidden) {
			t.Fatalf("linux build arguments contain %q: %s", forbidden, arguments)
		}
	}

	environment := buildEnvironment(
		[]string{"GOOS=windows", "GOARCH=386", "GOAMD64=v4", "GOARM64=v9.5", "CGO_ENABLED=0", "GOTOOLCHAIN=auto", "GOEXPERIMENT=boringcrypto", "GOFIPS140=latest", "GOFLAGS=-overlay=outside.json", "GOWORK=outside.work", "GOPRIVATE=example.invalid", "GONOSUMDB=example.invalid", "GIT_DIR=outside.git"},
		options.goos,
		options.goarch,
		options.goamd64,
		options.cgo,
	)
	for name, expected := range map[string]string{
		"GOOS":         "linux",
		"GOARCH":       "amd64",
		"GOAMD64":      "v1",
		"CGO_ENABLED":  "1",
		"GOENV":        "off",
		"GOEXPERIMENT": "",
		"GOFIPS140":    "off",
		"GOFLAGS":      "",
		"GONOSUMDB":    "",
		"GOPRIVATE":    "",
		"GOPROXY":      "https://proxy.golang.org",
		"GOSUMDB":      "sum.golang.org",
		"GOTOOLCHAIN":  "local",
		"GOWORK":       "off",
	} {
		if actual := environmentValue(environment, name); actual != expected {
			t.Errorf("%s = %q, want %q", name, actual, expected)
		}
	}
	if actual := environmentValue(environment, "GOARM64"); actual != "" {
		t.Errorf("GOARM64 = %q, want empty", actual)
	}
	if actual := environmentValue(cleanGitEnvironment(environment), "GIT_DIR"); actual != "" {
		t.Errorf("GIT_DIR = %q, want removed", actual)
	}
}

func TestCheckoutIsRequiredForRevisionBinding(t *testing.T) {
	directory := t.TempDir()
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(directory); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(workingDirectory); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})

	if err := verifyRevision(testRevision); err == nil {
		t.Fatal("verifyRevision accepted a source tree without a Git checkout")
	}
}

func environmentValue(environment []string, name string) string {
	prefix := name + "="
	for _, entry := range environment {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	return ""
}
