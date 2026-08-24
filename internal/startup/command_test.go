package startup

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCommandTreeAndFixedConfigPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gfp.yaml")
	passwordPath := filepath.Join(t.TempDir(), "admin-password")
	tests := []struct {
		args []string
		kind commandKind
	}{
		{nil, commandServe},
		{[]string{"help"}, commandHelp},
		{[]string{"version"}, commandVersion},
		{[]string{"serve"}, commandServe},
		{[]string{"serve", "--config", path}, commandServe},
		{[]string{"config", "init", "--config", path}, commandConfigInit},
		{[]string{"config", "validate", "--config", path}, commandConfigValidate},
		{[]string{"doctor", "--config", path}, commandDoctor},
		{[]string{"install"}, commandInstall},
		{[]string{"install", "--config", path}, commandInstall},
		{[]string{"install", "--admin-username", "admin", "--admin-password-file", passwordPath}, commandInstall},
		{[]string{"install", "--config", path, "--admin-username", "admin", "--admin-password-file", passwordPath}, commandInstall},
		{[]string{"operator", "restore-rebind", "--config", path}, commandRestoreRebind},
		{[]string{"operator", "legacy-seal", "admin", "--config", path}, commandLegacySeal},
		{[]string{"operator", "legacy-seal", "admin", "--password-file", passwordPath, "--config", path}, commandLegacySeal},
		{[]string{"operator", "resource-authority-inspect", "--config", path}, commandResourceInspect},
		{[]string{"operator", "resource-authority-transition", strings.Repeat("a", 64), "--config", path}, commandResourceTransition},
	}
	for _, test := range tests {
		parsed, err := parseCommand(test.args)
		if err != nil || parsed.kind != test.kind {
			t.Errorf("parseCommand(%q) = %#v, %v; want kind %d", test.args, parsed, err, test.kind)
		}
		if len(test.args) > 3 && test.args[0] == "operator" && test.args[1] == "legacy-seal" && test.args[3] == "--password-file" && parsed.passwordFile != passwordPath {
			t.Errorf("parseCommand(%q) password file = %q", test.args, parsed.passwordFile)
		}
	}
}

func TestParseCommandRejectsUnknownDuplicateAndSecretArguments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gfp.yaml")
	passwordPath := filepath.Join(t.TempDir(), "admin-password")
	tests := [][]string{
		{"unknown"},
		{"serve", "--unknown", path},
		{"serve", "--config", path, "--config", path},
		{"serve", "--config", "relative.yaml"},
		{"--config", path, "serve"},
		{"config", "validate"},
		{"doctor", "--config", path, "extra"},
		{"install", "--config", path, "--config", path},
		{"install", "--config", path, "--admin-username", "admin"},
		{"install", "--config", path, "--admin-password-file", passwordPath},
		{"install", "--admin-username", "admin", "--admin-password-file", passwordPath, "--config", path},
		{"install", "--config", path, "--admin-password-file", passwordPath, "--admin-username", "admin"},
		{"install", "--config", path, "--admin-password", "secret"},
		{"install", "--config", path, "secret"},
		{"install", "--admin-username", "admin"},
		{"install", "--admin-password-file", passwordPath},
		{"install", "--admin-password", "secret"},
		{"install", "--admin-username", "admin", "--admin-password-file", "relative"},
		{"operator", "restore-rebind", "--config", path, "extra"},
		{"operator", "legacy-seal", "--config", path, "admin"},
		{"operator", "legacy-seal", "admin", "--password-file", "relative"},
		{"operator", "legacy-seal", "admin", "--config", path, "--password-file", passwordPath},
	}
	for _, args := range tests {
		if _, err := parseCommand(args); !errors.Is(err, ErrInvalidStartupConfig) {
			t.Errorf("parseCommand(%q) error = %v, want ErrInvalidStartupConfig", args, err)
		}
	}
}

func TestRunHelpIsCompleteAndDoesNotLoadConfiguration(t *testing.T) {
	var output bytes.Buffer
	dependencies := Dependencies{Output: &output}
	if err := Run(context.Background(), []string{"help"}, []string{"GFP_UNKNOWN=ignored-for-help"}, dependencies); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{
		"gfp help", "gfp version", "gfp serve [--config ABS]", "gfp config init --config ABS",
		"gfp config validate --config ABS", "gfp doctor --config ABS", "gfp install [--config ABS]",
		"gfp operator restore-rebind [--config ABS]",
	} {
		if !strings.Contains(output.String(), command) {
			t.Errorf("help does not contain %q", command)
		}
	}
	if !strings.Contains(output.String(), "no arguments") || !strings.Contains(output.String(), "never accepted on the command line") {
		t.Fatalf("help omits compatibility or password safety notice:\n%s", output.String())
	}
}

func TestFileConfigurationRejectsGFPEnvironmentInsteadOfMerging(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gfp.yaml")
	dependencies := Dependencies{
		Output: &bytes.Buffer{},
		LoadConfigFile: func(string) (Config, error) {
			t.Fatal("configuration loader called after conflicting environment")
			return Config{}, nil
		},
	}
	err := Run(context.Background(), []string{"config", "validate", "--config", path}, []string{"TZ=UTC", "GFP_LISTEN_ADDR=127.0.0.1:1"}, dependencies)
	if !errors.Is(err, ErrInvalidStartupConfig) {
		t.Fatalf("Run() error = %v, want ErrInvalidStartupConfig", err)
	}
}
