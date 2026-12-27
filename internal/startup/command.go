package startup

import (
	"fmt"
	"io"
	"path/filepath"
)

type commandKind uint8

const (
	commandServe commandKind = iota + 1
	commandQuickHTTP
	commandQuickRestore
	commandHelp
	commandVersion
	commandConfigInit
	commandConfigValidate
	commandDoctor
	commandInstall
	commandRestoreRebind
	commandLegacySeal
	commandResourceInspect
	commandResourceTransition
	commandLegacyTokenInspect
	commandLegacyTokenTransition
	commandContentAuthorityInspect
	commandContentAuthorityTransition
	commandShareAuthorityInspect
	commandShareAuthorityTransition
)

type command struct {
	kind          commandKind
	configPath    string
	operand       string
	adminUsername string
	passwordFile  string
}

const helpText = `Usage:
  gfp                         Serve using GFP_* environment configuration
  gfp help
  gfp version
  gfp serve [--config ABS]
  gfp quick-http [ABS]        Single-directory SQLite; plaintext HTTP on all IPv4 interfaces (default ./data)
  gfp config init --config ABS
  gfp config validate --config ABS
  gfp doctor --config ABS
  gfp install [--config ABS] [--admin-username USER --admin-password-file ABS]

Offline operator commands:
  gfp quick-restore ABS USER  Rebind a restored quick-http directory; invalidates prior credentials
  gfp operator restore-rebind USER [--password-file ABS] [--config ABS]
  gfp operator legacy-seal USER [--password-file ABS] [--config ABS]
  gfp operator resource-authority-inspect [--config ABS]
	gfp operator resource-authority-transition DIGEST [--config ABS]
	gfp operator legacy-token-authority-inspect [--config ABS]
	gfp operator legacy-token-authority-transition DIGEST [--config ABS]
	gfp operator content-authority-inspect [--config ABS]
	gfp operator content-authority-transition DIGEST [--config ABS]
	gfp operator share-authority-inspect [--config ABS]
	gfp operator share-authority-transition DIGEST [--config ABS]

When --config is supplied, the strict YAML file is the complete GFP source;
GFP_* environment variables are rejected rather than merged. Passwords are
never accepted on the command line. Running gfp with no arguments retains the
legacy environment-configured serve behavior.
`

func parseCommand(args []string) (command, error) {
	if len(args) == 0 {
		return command{kind: commandServe}, nil
	}
	switch args[0] {
	case "quick-restore":
		if len(args) != 3 || !canonicalAbsolutePath(args[1]) || !validInstallUsername(args[2]) {
			return command{}, invalidConfig("quick restore arguments")
		}
		return command{kind: commandQuickRestore, operand: args[1], adminUsername: args[2]}, nil
	case "quick-http":
		if len(args) == 1 {
			path, err := filepath.Abs("data")
			return command{kind: commandQuickHTTP, operand: path}, err
		}
		if len(args) != 2 || !canonicalAbsolutePath(args[1]) {
			return command{}, invalidConfig("quick data directory")
		}
		return command{kind: commandQuickHTTP, operand: args[1]}, nil
	case "help", "-h", "--help":
		if len(args) != 1 {
			return command{}, invalidConfig("command")
		}
		return command{kind: commandHelp}, nil
	case "version", "-version", "--version":
		if len(args) != 1 {
			return command{}, invalidConfig("command")
		}
		return command{kind: commandVersion}, nil
	case "serve":
		configPath, err := parseOptionalConfig(args[1:])
		return command{kind: commandServe, configPath: configPath}, err
	case "config":
		if len(args) < 2 {
			return command{}, invalidConfig("command")
		}
		configPath, err := parseRequiredConfig(args[2:])
		if err != nil {
			return command{}, err
		}
		switch args[1] {
		case "init":
			return command{kind: commandConfigInit, configPath: configPath}, nil
		case "validate":
			return command{kind: commandConfigValidate, configPath: configPath}, nil
		default:
			return command{}, invalidConfig("command")
		}
	case "doctor":
		configPath, err := parseRequiredConfig(args[1:])
		return command{kind: commandDoctor, configPath: configPath}, err
	case "install":
		return parseInstallCommand(args[1:])
	case "operator":
		return parseOperatorCommand(args[1:])
	default:
		return command{}, invalidConfig("command")
	}
}

func parseOptionalConfig(args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	if len(args) != 2 || args[0] != "--config" || !canonicalAbsolutePath(args[1]) {
		return "", invalidConfig("command")
	}
	return args[1], nil
}

func parseRequiredConfig(args []string) (string, error) {
	path, err := parseOptionalConfig(args)
	if err != nil || path == "" {
		return "", invalidConfig("command")
	}
	return path, nil
}

func parseInstallCommand(args []string) (command, error) {
	parsed := command{kind: commandInstall}
	if len(args) >= 2 && args[0] == "--config" {
		if !canonicalAbsolutePath(args[1]) {
			return command{}, invalidConfig("command")
		}
		parsed.configPath = args[1]
		args = args[2:]
	}
	if len(args) == 0 {
		return parsed, nil
	}
	if len(args) != 4 || args[0] != "--admin-username" || args[1] == "" || args[2] != "--admin-password-file" || !canonicalAbsolutePath(args[3]) {
		return command{}, invalidConfig("command")
	}
	parsed.adminUsername = args[1]
	parsed.passwordFile = args[3]
	return parsed, nil
}

func parseOperatorCommand(args []string) (command, error) {
	if len(args) == 0 {
		return command{}, invalidConfig("command")
	}
	kind := commandKind(0)
	operandCount := 0
	switch args[0] {
	case "restore-rebind":
		kind = commandRestoreRebind
		operandCount = 1
	case "legacy-seal":
		kind = commandLegacySeal
		operandCount = 1
	case "resource-authority-inspect":
		kind = commandResourceInspect
	case "resource-authority-transition":
		kind = commandResourceTransition
		operandCount = 1
	case "legacy-token-authority-inspect":
		kind = commandLegacyTokenInspect
	case "legacy-token-authority-transition":
		kind = commandLegacyTokenTransition
		operandCount = 1
	case "content-authority-inspect":
		kind = commandContentAuthorityInspect
	case "content-authority-transition":
		kind = commandContentAuthorityTransition
		operandCount = 1
	case "share-authority-inspect":
		kind = commandShareAuthorityInspect
	case "share-authority-transition":
		kind = commandShareAuthorityTransition
		operandCount = 1
	default:
		return command{}, invalidConfig("command")
	}
	remaining := args[1:]
	if len(remaining) < operandCount {
		return command{}, invalidConfig("command")
	}
	parsed := command{kind: kind}
	if operandCount == 1 {
		parsed.operand = remaining[0]
		if parsed.operand == "" || parsed.operand[0] == '-' {
			return command{}, invalidConfig("command")
		}
		remaining = remaining[1:]
	}
	if (kind == commandLegacySeal || kind == commandRestoreRebind) && len(remaining) >= 2 && remaining[0] == "--password-file" {
		if !canonicalAbsolutePath(remaining[1]) {
			return command{}, invalidConfig("command")
		}
		parsed.passwordFile = remaining[1]
		remaining = remaining[2:]
	}
	configPath, err := parseOptionalConfig(remaining)
	if err != nil {
		return command{}, err
	}
	parsed.configPath = configPath
	return parsed, nil
}

func canonicalAbsolutePath(path string) bool {
	return path != "" && filepath.IsAbs(path) && filepath.Clean(path) == path
}

func writeLine(output io.Writer, value string) error {
	if nilInterface(output) {
		return startupFailure("validate output", fmt.Errorf("output is required"))
	}
	if _, err := fmt.Fprintln(output, value); err != nil {
		return startupFailure("write command output", err)
	}
	return nil
}
