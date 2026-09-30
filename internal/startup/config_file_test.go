package startup

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigFileStrictYAML(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(string) string
	}{
		{name: "duplicate", mutate: func(value string) string { return strings.Replace(value, "version: 1", "version: 1\nversion: 1", 1) }},
		{name: "unknown", mutate: func(value string) string {
			return strings.Replace(value, "version: 1", "version: 1\nunknown: value", 1)
		}},
		{name: "alias", mutate: func(value string) string {
			return strings.Replace(value, "version: 1", "version: &version 1", 1) + "copy: *version\n"
		}},
		{name: "merge key", mutate: func(value string) string { return strings.Replace(value, "transport:", "transport:\n  <<: {}", 1) }},
		{name: "explicit tag", mutate: func(value string) string { return strings.Replace(value, "version: 1", "version: !!int 1", 1) }},
		{name: "multiple documents", mutate: func(value string) string { return value + "---\nversion: 1\n" }},
		{name: "noncanonical integer", mutate: func(value string) string {
			return strings.Replace(value, "max_upload_bytes: 1048576", "max_upload_bytes: 01048576", 1)
		}},
		{name: "negative bandwidth", mutate: func(value string) string {
			return strings.Replace(value, "max_upload_bytes: 1048576", "max_upload_bytes: 1048576\n  download_bandwidth_bps: -1", 1)
		}},
		{name: "too many concurrent downloads", mutate: func(value string) string {
			return strings.Replace(value, "max_upload_bytes: 1048576", "max_upload_bytes: 1048576\n  max_downloads: 4097", 1)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path, dependencies := writeStrictTestConfig(t, test.mutate(strictTestConfig(t)))
			config, err := loadConfigFile(path, dependencies)
			config.EraseSecrets()
			if !errors.Is(err, ErrInvalidStartupConfig) {
				t.Fatalf("loadConfigFile() error = %v, want ErrInvalidStartupConfig", err)
			}
		})
	}
}

func TestLoadConfigFileDownloadLimits(t *testing.T) {
	value := strings.Replace(strictTestConfig(t), "max_upload_bytes: 1048576", "max_upload_bytes: 1048576\n  download_bandwidth_bps: 4096\n  max_downloads: 8\n  max_downloads_per_ip: 2\n  max_downloads_per_share: 3", 1)
	path, dependencies := writeStrictTestConfig(t, value)
	config, err := loadConfigFile(path, dependencies)
	if err != nil {
		t.Fatal(err)
	}
	defer config.EraseSecrets()
	if config.DownloadBandwidthBPS != 4096 || config.MaxDownloads != 8 || config.MaxDownloadsPerIP != 2 || config.MaxDownloadsPerShare != 3 {
		t.Fatalf("download limits = %+v", config)
	}
}

func TestLoadConfigFileRejectsSymlinkAndUnsafeMode(t *testing.T) {
	t.Run("symlink", func(t *testing.T) {
		target, dependencies := writeStrictTestConfig(t, strictTestConfig(t))
		link := filepath.Join(filepath.Dir(target), "linked.yaml")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		config, err := loadConfigFile(link, dependencies)
		config.EraseSecrets()
		if !errors.Is(err, ErrInvalidStartupConfig) {
			t.Fatalf("loadConfigFile(symlink) error = %v", err)
		}
	})

	t.Run("mode", func(t *testing.T) {
		path, dependencies := writeStrictTestConfig(t, strictTestConfig(t))
		if err := os.Chmod(path, 0666); err != nil {
			t.Fatal(err)
		}
		dependencies.validateOwner = func(info os.FileInfo) bool { return info.Mode().Perm() == 0600 }
		config, err := loadConfigFile(path, dependencies)
		config.EraseSecrets()
		if !errors.Is(err, ErrInvalidStartupConfig) {
			t.Fatalf("loadConfigFile(unsafe mode) error = %v", err)
		}
	})
}

func TestLoadConfigFileAndSummaryNeverExposeSensitiveValues(t *testing.T) {
	const marker = "sensitive-marker-61cb"
	value := strings.Replace(strictTestConfig(t), "files.example", marker+".example", 1)
	path, dependencies := writeStrictTestConfig(t, value)
	config, err := loadConfigFile(path, dependencies)
	if err != nil {
		t.Fatal(err)
	}
	defer config.EraseSecrets()
	var output bytes.Buffer
	if err := writeConfigSummary(&output, config); err != nil {
		t.Fatal(err)
	}
	for _, sensitive := range []string{marker, path, config.DatabaseSource, string(config.Keys.Sessions.Material)} {
		if sensitive != "" && strings.Contains(output.String(), sensitive) {
			t.Fatalf("summary leaked sensitive value %q: %q", sensitive, output.String())
		}
	}
}

func TestLoadConfigFileValidatesMySQLCAContents(t *testing.T) {
	root := t.TempDir()
	value := strictTestConfig(t)
	start, end := strings.Index(value, "database:\n"), strings.Index(value, "storage:\n")
	if start < 0 || end <= start {
		t.Fatal("strict test configuration has no database block")
	}
	value = value[:start] + "database:\n  dialect: mysql\n  mysql_dsn_file: " + yamlQuote(filepath.Join(root, "mysql.dsn")) +
		"\n  mysql_ca_file: " + yamlQuote(filepath.Join(root, "mysql-ca.pem")) + "\n" + value[end:]
	path, dependencies := writeStrictTestConfig(t, value)
	readSecret := dependencies.readSecret
	dependencies.readSecret = func(path string, maximum int64) ([]byte, error) {
		if filepath.Base(path) == "mysql.dsn" {
			return []byte(testMySQLDSN), nil
		}
		return readSecret(path, maximum)
	}
	validated := false
	dependencies.validateMySQLCA = func(path, address string) error {
		validated = true
		if filepath.Base(path) != "mysql-ca.pem" || address != "127.0.0.1:3306" {
			t.Fatalf("validateMySQLCA(%q, %q)", path, address)
		}
		return errors.New("malformed CA")
	}
	config, err := loadConfigFile(path, dependencies)
	config.EraseSecrets()
	if !validated || !errors.Is(err, ErrInvalidStartupConfig) {
		t.Fatalf("loadConfigFile(MySQL CA) validated/error = %v/%v", validated, err)
	}
}

func TestLoadConfigFileDirectDualAddressesAreStrictAndExclusive(t *testing.T) {
	valid := strictDirectDualTestConfig(t)
	path, dependencies := writeStrictTestConfig(t, valid)
	config, err := loadConfigFile(path, dependencies)
	if err != nil {
		t.Fatalf("loadConfigFile(direct dual) error = %v", err)
	}
	config.EraseSecrets()
	if config.Mode != DirectDualMode || config.Address != "" || config.HTTPAddress != "127.0.0.1:3000" || config.HTTPSAddress != "[::1]:3443" || !config.InsecureHTTPAcknowledged {
		t.Fatalf("direct dual configuration = %#v", config)
	}

	tests := []struct {
		name   string
		mutate func(string) string
	}{
		{name: "single address present", mutate: func(value string) string {
			return strings.Replace(value, "  http_listen_address:", "  listen_address: \"127.0.0.1:4000\"\n  http_listen_address:", 1)
		}},
		{name: "HTTP address missing", mutate: func(value string) string {
			return strings.Replace(value, "  http_listen_address: \"127.0.0.1:3000\"\n", "", 1)
		}},
		{name: "HTTPS address missing", mutate: func(value string) string {
			return strings.Replace(value, "  https_listen_address: \"[::1]:3443\"\n", "", 1)
		}},
		{name: "same address", mutate: func(value string) string {
			return strings.Replace(value, "[::1]:3443", "127.0.0.1:3000", 1)
		}},
		{name: "same port", mutate: func(value string) string {
			return strings.Replace(value, "[::1]:3443", "127.0.0.2:3000", 1)
		}},
		{name: "noncanonical address", mutate: func(value string) string {
			return strings.Replace(value, "[::1]:3443", "[0:0:0:0:0:0:0:1]:3443", 1)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path, dependencies := writeStrictTestConfig(t, test.mutate(valid))
			config, err := loadConfigFile(path, dependencies)
			config.EraseSecrets()
			if !errors.Is(err, ErrInvalidStartupConfig) {
				t.Fatalf("loadConfigFile() error = %v, want ErrInvalidStartupConfig", err)
			}
		})
	}
}

func TestLoadConfigFileSingleListenerModesRejectDualAddressKeys(t *testing.T) {
	for _, key := range []string{"http_listen_address", "https_listen_address"} {
		t.Run(key, func(t *testing.T) {
			value := strings.Replace(strictTestConfig(t), "  listen_address:", "  "+key+": \"127.0.0.1:4000\"\n  listen_address:", 1)
			path, dependencies := writeStrictTestConfig(t, value)
			config, err := loadConfigFile(path, dependencies)
			config.EraseSecrets()
			if !errors.Is(err, ErrInvalidStartupConfig) {
				t.Fatalf("loadConfigFile(%s) error = %v", key, err)
			}
		})
	}
}

func writeStrictTestConfig(t *testing.T, value string) (string, configFileDependencies) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gfp.yaml")
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	return path, configFileDependencies{
		validateOwner:  func(os.FileInfo) bool { return true },
		validateOpened: func(*os.File, os.FileInfo) bool { return true },
		readSecret: func(path string, _ int64) ([]byte, error) {
			for index, name := range []string{"session.key", "token.key", "audit.key", "csrf.key", "share.key"} {
				if filepath.Base(path) == name {
					return []byte(base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{byte(index + 1)}, 32))), nil
				}
			}
			return nil, errors.New("unexpected protected file")
		},
		validateTLS:     func(string, string) error { return nil },
		validateMySQLCA: func(string, string) error { return nil },
	}
}

func strictTestConfig(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	return `version: 1
transport:
  mode: trusted-proxy
  listen_address: "127.0.0.1:3000"
  trusted_proxy_cidrs:
    - "127.0.0.0/8"
  http_access: disabled
database:
  dialect: sqlite
  sqlite_path: ` + yamlQuote(filepath.Join(root, "gfp.sqlite")) + `
storage:
  intake_root: ` + yamlQuote(filepath.Join(root, "intake")) + `
  max_upload_bytes: 1048576
security:
  host_policy: allowlist
  allowed_hosts:
    - "files.example"
  session_hmac_key_file: ` + yamlQuote(filepath.Join(root, "session.key")) + `
  token_hmac_key_file: ` + yamlQuote(filepath.Join(root, "token.key")) + `
  audit_hmac_key_file: ` + yamlQuote(filepath.Join(root, "audit.key")) + `
  csrf_hmac_key_file: ` + yamlQuote(filepath.Join(root, "csrf.key")) + `
  share_hmac_key_file: ` + yamlQuote(filepath.Join(root, "share.key")) + `
  session_idle_timeout_seconds: 1800
  session_absolute_timeout_seconds: 86400
`
}

func strictDirectDualTestConfig(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	value := strictTestConfig(t)
	start, end := strings.Index(value, "transport:\n"), strings.Index(value, "database:\n")
	if start < 0 || end <= start {
		t.Fatal("strict test configuration has no transport block")
	}
	transport := `transport:
  mode: direct-dual
  http_listen_address: "127.0.0.1:3000"
  https_listen_address: "[::1]:3443"
  tls_cert_file: ` + yamlQuote(filepath.Join(root, "server.crt")) + `
  tls_key_file: ` + yamlQuote(filepath.Join(root, "server.key")) + `
  http_access: full
  insecure_http_acknowledgement: "I ACCEPT INSECURE HTTP"
`
	return value[:start] + transport + value[end:]
}
