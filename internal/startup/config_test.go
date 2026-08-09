package startup

import (
	"bytes"
	"encoding/base64"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

func TestParseConfigValidConfigurations(t *testing.T) {
	tests := []struct {
		name  string
		build func(*testing.T) []string
		check func(*testing.T, Config)
	}{
		{
			name: "SQLite direct",
			build: func(t *testing.T) []string {
				environ := validDirectEnvironment(t)
				environ = appendEnvironment(environ, "GFP_LISTEN_ADDR", "[0:0:0:0:0:0:0:1]:8443")
				environ = append(environ,
					"GFP_MAX_UPLOAD_BYTES=1048576",
					"GFP_SESSION_IDLE_TIMEOUT_SECONDS=300",
					"GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS=3600",
					"GFP_BOOTSTRAP_SECRET="+encodedTestSecret(6),
					"UNRELATED_ENVIRONMENT=ignored",
				)
				return environ
			},
			check: func(t *testing.T, config Config) {
				if config.Mode != DirectMode || config.Network != "tcp" || config.Address != "[0:0:0:0:0:0:0:1]:8443" {
					t.Fatalf("network configuration = %#v", config)
				}
				if config.DatabaseDialect != migrate.SQLite || !filepath.IsAbs(config.DatabaseSource) {
					t.Fatalf("database configuration = %q, %q", config.DatabaseDialect, config.DatabaseSource)
				}
				if config.TLSCertFile == "" || config.TLSKeyFile == "" || config.TrustedProxyCIDRs != nil {
					t.Fatalf("direct TLS configuration = %#v", config)
				}
				if config.MaxUploadBytes != 1048576 || !bytes.Equal(config.BootstrapSecret, testSecret(6)) {
					t.Fatalf("optional configuration was not parsed")
				}
				if config.SessionIdle != 5*time.Minute || config.SessionAbsolute != time.Hour {
					t.Fatalf("session configuration = %v/%v", config.SessionIdle, config.SessionAbsolute)
				}
			},
		},
		{
			name:  "MySQL proxy",
			build: validProxyEnvironment,
			check: func(t *testing.T, config Config) {
				if config.Mode != ProxyMode || config.Network != "tcp" || config.Address != defaultListenAddress {
					t.Fatalf("network configuration = %#v", config)
				}
				if config.DatabaseDialect != migrate.MySQL || config.DatabaseSource != testMySQLDSN || !filepath.IsAbs(config.MySQLCAFile) {
					t.Fatalf("database configuration = %q, %q", config.DatabaseDialect, config.DatabaseSource)
				}
				if config.TLSCertFile != "" || config.TLSKeyFile != "" {
					t.Fatalf("proxy mode retained TLS files")
				}
				wantCIDRs := []string{"192.0.2.0/24", "2001:db8::/32"}
				if !reflect.DeepEqual(config.TrustedProxyCIDRs, wantCIDRs) {
					t.Fatalf("proxy CIDRs = %#v, want %#v", config.TrustedProxyCIDRs, wantCIDRs)
				}
				if config.MaxUploadBytes != 1<<30 || config.BootstrapSecret != nil || config.SessionIdle != 30*time.Minute || config.SessionAbsolute != 24*time.Hour {
					t.Fatalf("defaults = max %d, bootstrap %x", config.MaxUploadBytes, config.BootstrapSecret)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config, err := ParseConfig(nil, test.build(t))
			if err != nil {
				t.Fatalf("ParseConfig() error = %v", err)
			}
			t.Cleanup(config.EraseSecrets)
			test.check(t, config)
			assertTestKeys(t, config)
			if config.IntakeRoot == "" || config.ExpectedOrigin != "https://app.example" {
				t.Fatalf("common configuration = %#v", config)
			}
		})
	}
}

func TestParseConfigRejectsMissingAndConflictingFields(t *testing.T) {
	direct := validDirectEnvironment(t)
	proxy := validProxyEnvironment(t)
	tests := []struct {
		name string
		env  []string
		args []string
	}{
		{name: "argument", env: direct, args: []string{"serve"}},
		{name: "database dialect", env: removeEnvironment(direct, "GFP_DATABASE_DIALECT")},
		{name: "unsupported database dialect", env: replaceEnvironment(direct, "GFP_DATABASE_DIALECT", "SQLite")},
		{name: "SQLite path", env: removeEnvironment(direct, "GFP_SQLITE_PATH")},
		{name: "relative SQLite path", env: replaceEnvironment(direct, "GFP_SQLITE_PATH", "database.sqlite")},
		{name: "SQLite with MySQL DSN", env: appendEnvironment(direct, "GFP_MYSQL_DSN", testMySQLDSN)},
		{name: "SQLite with MySQL CA", env: appendEnvironment(direct, "GFP_MYSQL_CA_FILE", filepath.Join(t.TempDir(), "mysql-ca.pem"))},
		{name: "MySQL DSN", env: removeEnvironment(proxy, "GFP_MYSQL_DSN")},
		{name: "empty MySQL DSN", env: replaceEnvironment(proxy, "GFP_MYSQL_DSN", "")},
		{name: "MySQL CA", env: removeEnvironment(proxy, "GFP_MYSQL_CA_FILE")},
		{name: "relative MySQL CA", env: replaceEnvironment(proxy, "GFP_MYSQL_CA_FILE", "mysql-ca.pem")},
		{name: "MySQL with SQLite path", env: appendEnvironment(proxy, "GFP_SQLITE_PATH", filepath.Join(t.TempDir(), "database.sqlite"))},
		{name: "intake root", env: removeEnvironment(direct, "GFP_INTAKE_ROOT")},
		{name: "relative intake root", env: replaceEnvironment(direct, "GFP_INTAKE_ROOT", "intake")},
		{name: "origin", env: removeEnvironment(direct, "GFP_ORIGIN")},
		{name: "TLS mode", env: removeEnvironment(direct, "GFP_TLS_MODE")},
		{name: "unsupported TLS mode", env: replaceEnvironment(direct, "GFP_TLS_MODE", "DIRECT")},
		{name: "direct certificate", env: removeEnvironment(direct, "GFP_TLS_CERT_FILE")},
		{name: "direct key", env: removeEnvironment(direct, "GFP_TLS_KEY_FILE")},
		{name: "relative certificate", env: replaceEnvironment(direct, "GFP_TLS_CERT_FILE", "tls.crt")},
		{name: "relative key", env: replaceEnvironment(direct, "GFP_TLS_KEY_FILE", "tls.key")},
		{name: "direct proxy presence", env: appendEnvironment(direct, "GFP_TRUSTED_PROXY_CIDRS", "")},
		{name: "proxy CIDRs", env: removeEnvironment(proxy, "GFP_TRUSTED_PROXY_CIDRS")},
		{name: "proxy certificate presence", env: appendEnvironment(proxy, "GFP_TLS_CERT_FILE", "")},
		{name: "proxy key presence", env: appendEnvironment(proxy, "GFP_TLS_KEY_FILE", "")},
		{name: "session key", env: removeEnvironment(direct, "GFP_SESSION_HMAC_KEY")},
		{name: "token key", env: removeEnvironment(direct, "GFP_TOKEN_HMAC_KEY")},
		{name: "audit key", env: removeEnvironment(direct, "GFP_AUDIT_HMAC_KEY")},
		{name: "CSRF key", env: removeEnvironment(direct, "GFP_CSRF_HMAC_KEY")},
		{name: "share key", env: removeEnvironment(direct, "GFP_SHARE_HMAC_KEY")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertInvalidConfig(t, test.args, test.env)
		})
	}
}

func TestParseConfigRejectsLegacyUnknownAndDuplicateEnvironment(t *testing.T) {
	for _, name := range []string{
		"PORT", "GIN_MODE", "SESSION_SECRET", "SQLITE_PATH", "UPLOAD_PATH", "SQL_DSN", "REDIS_CONN_STRING",
	} {
		t.Run("legacy "+name, func(t *testing.T) {
			assertInvalidConfig(t, nil, append(validDirectEnvironment(t), strings.ToLower(name)+"="))
		})
	}

	tests := []struct {
		name  string
		entry string
	}{
		{name: "unknown GFP", entry: "gfp_unknown=anything"},
		{name: "duplicate configured name", entry: "gfp_origin=https://other.example"},
		{name: "duplicate unrelated name", entry: "path=other"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environ := validDirectEnvironment(t)
			if test.name == "duplicate unrelated name" {
				environ = append(environ, "PATH=one")
			}
			assertInvalidConfig(t, nil, append(environ, test.entry))
		})
	}
}

func TestParseConfigRejectsInvalidSecrets(t *testing.T) {
	valid := encodedTestSecret(1)
	tests := []struct {
		name  string
		field string
		value string
	}{
		{name: "padded", field: "GFP_SESSION_HMAC_KEY", value: valid + "="},
		{name: "31 bytes", field: "GFP_TOKEN_HMAC_KEY", value: base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 31))},
		{name: "33 bytes", field: "GFP_AUDIT_HMAC_KEY", value: base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 33))},
		{name: "zero", field: "GFP_CSRF_HMAC_KEY", value: base64.RawURLEncoding.EncodeToString(make([]byte, 32))},
		{name: "invalid alphabet", field: "GFP_SESSION_HMAC_KEY", value: strings.Repeat("!", 43)},
		{name: "noncanonical trailing bits", field: "GFP_SESSION_HMAC_KEY", value: valid[:42] + "B"},
		{name: "equal keys", field: "GFP_TOKEN_HMAC_KEY", value: valid},
		{name: "zero share", field: "GFP_SHARE_HMAC_KEY", value: base64.RawURLEncoding.EncodeToString(make([]byte, 32))},
		{name: "share reuses key", field: "GFP_SHARE_HMAC_KEY", value: valid},
		{name: "empty bootstrap", field: "GFP_BOOTSTRAP_SECRET", value: ""},
		{name: "bootstrap reuses key", field: "GFP_BOOTSTRAP_SECRET", value: valid},
		{name: "bootstrap reuses share", field: "GFP_BOOTSTRAP_SECRET", value: encodedTestSecret(5)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environ := validDirectEnvironment(t)
			if hasEnvironment(environ, test.field) {
				environ = replaceEnvironment(environ, test.field, test.value)
			} else {
				environ = appendEnvironment(environ, test.field, test.value)
			}
			assertInvalidConfig(t, nil, environ)
		})
	}
}

func TestParseConfigRejectsDirectAndFileSecretSources(t *testing.T) {
	for _, name := range []string{
		"GFP_SESSION_HMAC_KEY",
		"GFP_TOKEN_HMAC_KEY",
		"GFP_AUDIT_HMAC_KEY",
		"GFP_CSRF_HMAC_KEY",
		"GFP_SHARE_HMAC_KEY",
	} {
		t.Run(name, func(t *testing.T) {
			environ := appendEnvironment(validDirectEnvironment(t), name+"_FILE", filepath.Join(t.TempDir(), "secret"))
			assertInvalidConfig(t, nil, environ)
		})
	}

	t.Run("GFP_BOOTSTRAP_SECRET", func(t *testing.T) {
		environ := append(validDirectEnvironment(t),
			"GFP_BOOTSTRAP_SECRET="+encodedTestSecret(6),
			"GFP_BOOTSTRAP_SECRET_FILE="+filepath.Join(t.TempDir(), "secret"),
		)
		assertInvalidConfig(t, nil, environ)
	})

	t.Run("GFP_MYSQL_DSN", func(t *testing.T) {
		environ := appendEnvironment(validProxyEnvironment(t), "GFP_MYSQL_DSN_FILE", filepath.Join(t.TempDir(), "secret"))
		assertInvalidConfig(t, nil, environ)
	})
}

func TestParseConfigRejectsInvalidOriginListenCIDRsAndMaximum(t *testing.T) {
	direct := validDirectEnvironment(t)
	proxy := validProxyEnvironment(t)
	tests := []struct {
		name  string
		base  []string
		field string
		value string
	}{
		{name: "HTTP origin", base: direct, field: "GFP_ORIGIN", value: "http://app.example"},
		{name: "noncanonical origin slash", base: direct, field: "GFP_ORIGIN", value: "https://app.example/"},
		{name: "noncanonical origin case", base: direct, field: "GFP_ORIGIN", value: "https://APP.example"},
		{name: "origin default port", base: direct, field: "GFP_ORIGIN", value: "https://app.example:443"},
		{name: "hostname listen", base: direct, field: "GFP_LISTEN_ADDR", value: "localhost:3000"},
		{name: "missing listen port", base: direct, field: "GFP_LISTEN_ADDR", value: "127.0.0.1"},
		{name: "zero listen port", base: direct, field: "GFP_LISTEN_ADDR", value: "127.0.0.1:0"},
		{name: "noncanonical listen port", base: direct, field: "GFP_LISTEN_ADDR", value: "127.0.0.1:03000"},
		{name: "empty CIDRs", base: proxy, field: "GFP_TRUSTED_PROXY_CIDRS", value: ""},
		{name: "CIDR spaces", base: proxy, field: "GFP_TRUSTED_PROXY_CIDRS", value: "192.0.2.0/24, 2001:db8::/32"},
		{name: "CIDR blank", base: proxy, field: "GFP_TRUSTED_PROXY_CIDRS", value: "192.0.2.0/24,"},
		{name: "CIDR duplicate", base: proxy, field: "GFP_TRUSTED_PROXY_CIDRS", value: "192.0.2.0/24,192.0.2.0/24"},
		{name: "CIDR host bits", base: proxy, field: "GFP_TRUSTED_PROXY_CIDRS", value: "192.0.2.1/24"},
		{name: "CIDR prefix zero IPv4", base: proxy, field: "GFP_TRUSTED_PROXY_CIDRS", value: "0.0.0.0/0"},
		{name: "CIDR prefix zero IPv6", base: proxy, field: "GFP_TRUSTED_PROXY_CIDRS", value: "::/0"},
		{name: "CIDR malformed", base: proxy, field: "GFP_TRUSTED_PROXY_CIDRS", value: "not-a-cidr"},
		{name: "maximum empty", base: direct, field: "GFP_MAX_UPLOAD_BYTES", value: ""},
		{name: "maximum zero", base: direct, field: "GFP_MAX_UPLOAD_BYTES", value: "0"},
		{name: "maximum negative", base: direct, field: "GFP_MAX_UPLOAD_BYTES", value: "-1"},
		{name: "maximum leading zero", base: direct, field: "GFP_MAX_UPLOAD_BYTES", value: "01"},
		{name: "maximum plus", base: direct, field: "GFP_MAX_UPLOAD_BYTES", value: "+1"},
		{name: "maximum overflow", base: direct, field: "GFP_MAX_UPLOAD_BYTES", value: "9223372036854775808"},
		{name: "maximum above hard limit", base: direct, field: "GFP_MAX_UPLOAD_BYTES", value: "2147483649"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environ := replaceOrAppendEnvironment(test.base, test.field, test.value)
			assertInvalidConfig(t, nil, environ)
		})
	}

	for _, maximum := range []string{"1", "2147483648"} {
		t.Run("valid maximum "+maximum, func(t *testing.T) {
			config, err := ParseConfig(nil, appendEnvironment(direct, "GFP_MAX_UPLOAD_BYTES", maximum))
			if err != nil {
				t.Fatalf("ParseConfig() error = %v", err)
			}
			defer config.EraseSecrets()
			if strconvValue := config.MaxUploadBytes; strconvValue < 1 || strconvValue > intake.HardMaxFileSize {
				t.Fatalf("maximum = %d", strconvValue)
			}
		})
	}
}

func TestParseConfigRejectsInvalidSessionTimeouts(t *testing.T) {
	direct := validDirectEnvironment(t)
	tests := []struct {
		name  string
		field string
		value string
	}{
		{name: "idle empty", field: "GFP_SESSION_IDLE_TIMEOUT_SECONDS", value: ""},
		{name: "idle zero", field: "GFP_SESSION_IDLE_TIMEOUT_SECONDS", value: "0"},
		{name: "idle negative", field: "GFP_SESSION_IDLE_TIMEOUT_SECONDS", value: "-1"},
		{name: "idle leading zero", field: "GFP_SESSION_IDLE_TIMEOUT_SECONDS", value: "01"},
		{name: "idle plus", field: "GFP_SESSION_IDLE_TIMEOUT_SECONDS", value: "+1"},
		{name: "idle unit", field: "GFP_SESSION_IDLE_TIMEOUT_SECONDS", value: "1s"},
		{name: "idle above maximum", field: "GFP_SESSION_IDLE_TIMEOUT_SECONDS", value: "1801"},
		{name: "absolute empty", field: "GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS", value: ""},
		{name: "absolute zero", field: "GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS", value: "0"},
		{name: "absolute negative", field: "GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS", value: "-1"},
		{name: "absolute leading zero", field: "GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS", value: "086400"},
		{name: "absolute above maximum", field: "GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS", value: "86401"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertInvalidConfig(t, nil, appendEnvironment(direct, test.field, test.value))
		})
	}

	environ := appendEnvironment(direct, "GFP_SESSION_IDLE_TIMEOUT_SECONDS", "601")
	environ = appendEnvironment(environ, "GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS", "600")
	assertInvalidConfig(t, nil, environ)
}

func TestParseConfigErrorsDoNotLeakValues(t *testing.T) {
	const marker = "CONFIG_VALUE_LEAK_MARKER_7f93"
	tests := [][]string{
		replaceEnvironment(validDirectEnvironment(t), "GFP_ORIGIN", "https://app.example/"+marker),
		replaceEnvironment(validDirectEnvironment(t), "GFP_SESSION_HMAC_KEY", marker),
		replaceEnvironment(validProxyEnvironment(t), "GFP_TRUSTED_PROXY_CIDRS", marker),
		replaceEnvironment(validProxyEnvironment(t), "GFP_MYSQL_DSN", marker),
	}
	// Make the opaque DSN configuration fail through a conflicting field.
	tests[3] = appendEnvironment(tests[3], "GFP_SQLITE_PATH", filepath.Join(t.TempDir(), marker))
	for index, environ := range tests {
		_, err := ParseConfig(nil, environ)
		if err == nil || !errors.Is(err, ErrInvalidStartupConfig) {
			t.Fatalf("case %d error = %v", index, err)
		}
		if strings.Contains(err.Error(), marker) {
			t.Fatalf("case %d leaked an environment value: %q", index, err)
		}
		var startupErr *StartupError
		if !errors.As(err, &startupErr) || startupErr.Stage == "" {
			t.Fatalf("case %d did not return a staged error: %T", index, err)
		}
	}
}

func TestConfigEraseSecrets(t *testing.T) {
	environ := appendEnvironment(validDirectEnvironment(t), "GFP_BOOTSTRAP_SECRET", encodedTestSecret(6))
	config, err := ParseConfig(nil, environ)
	if err != nil {
		t.Fatalf("ParseConfig() error = %v", err)
	}
	aliases := [][]byte{
		config.Keys.Sessions.Material,
		config.Keys.Tokens.Material,
		config.Keys.Audit.Material,
		config.Keys.CSRF.Material,
		config.ShareHMACKey,
		config.BootstrapSecret,
	}
	config.EraseSecrets()
	for index, alias := range aliases {
		if !bytes.Equal(alias, make([]byte, len(alias))) {
			t.Fatalf("secret %d was not zeroed", index)
		}
	}
	if config.Keys.Sessions.Material != nil || config.Keys.Tokens.Material != nil ||
		config.Keys.Audit.Material != nil || config.Keys.CSRF.Material != nil || config.ShareHMACKey != nil || config.BootstrapSecret != nil {
		t.Fatal("secret slices were not nilled")
	}
	config.EraseSecrets()
	var nilConfig *Config
	nilConfig.EraseSecrets()
}

const testMySQLDSN = "user:password@tcp(127.0.0.1:3306)/files?parseTime=true&tls=true"

func validDirectEnvironment(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	return append([]string{
		"GFP_DATABASE_DIALECT=sqlite",
		"GFP_SQLITE_PATH=" + filepath.Join(root, "database.sqlite"),
		"GFP_INTAKE_ROOT=" + filepath.Join(root, "intake"),
		"GFP_ORIGIN=https://app.example",
		"GFP_TLS_MODE=direct",
		"GFP_TLS_CERT_FILE=" + filepath.Join(root, "tls.crt"),
		"GFP_TLS_KEY_FILE=" + filepath.Join(root, "tls.key"),
	}, testKeyEnvironment()...)
}

func validProxyEnvironment(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	return append([]string{
		"GFP_DATABASE_DIALECT=mysql",
		"GFP_MYSQL_DSN=" + testMySQLDSN,
		"GFP_MYSQL_CA_FILE=" + filepath.Join(root, "mysql-ca.pem"),
		"GFP_INTAKE_ROOT=" + filepath.Join(root, "intake"),
		"GFP_ORIGIN=https://app.example",
		"GFP_TLS_MODE=proxy",
		"GFP_TRUSTED_PROXY_CIDRS=192.0.2.0/24,2001:db8::/32",
	}, testKeyEnvironment()...)
}

func testKeyEnvironment() []string {
	return []string{
		"GFP_SESSION_HMAC_KEY=" + encodedTestSecret(1),
		"GFP_TOKEN_HMAC_KEY=" + encodedTestSecret(2),
		"GFP_AUDIT_HMAC_KEY=" + encodedTestSecret(3),
		"GFP_CSRF_HMAC_KEY=" + encodedTestSecret(4),
		"GFP_SHARE_HMAC_KEY=" + encodedTestSecret(5),
	}
}

func testSecret(value byte) []byte {
	return bytes.Repeat([]byte{value}, 32)
}

func encodedTestSecret(value byte) string {
	return base64.RawURLEncoding.EncodeToString(testSecret(value))
}

func assertTestKeys(t *testing.T, config Config) {
	t.Helper()
	tests := []struct {
		id       string
		material []byte
		wantID   string
		wantByte byte
	}{
		{config.Keys.Sessions.ID, config.Keys.Sessions.Material, "session-hmac-v1", 1},
		{config.Keys.Tokens.ID, config.Keys.Tokens.Material, "token-hmac-v1", 2},
		{config.Keys.Audit.ID, config.Keys.Audit.Material, "audit-hmac-v1", 3},
		{config.Keys.CSRF.ID, config.Keys.CSRF.Material, "csrf-hmac-v1", 4},
		{"share", config.ShareHMACKey, "share", 5},
	}
	for _, test := range tests {
		if test.id != test.wantID || !bytes.Equal(test.material, testSecret(test.wantByte)) {
			t.Fatalf("key = %q %x", test.id, test.material)
		}
	}
}

func assertInvalidConfig(t *testing.T, args, environ []string) {
	t.Helper()
	config, err := ParseConfig(args, environ)
	if err == nil {
		config.EraseSecrets()
		t.Fatal("ParseConfig() succeeded")
	}
	if !errors.Is(err, ErrInvalidStartupConfig) {
		t.Fatalf("error = %v, want ErrInvalidStartupConfig", err)
	}
	if !reflect.DeepEqual(config, Config{}) {
		config.EraseSecrets()
		t.Fatalf("invalid configuration result = %#v, want zero Config", config)
	}
}

func hasEnvironment(environ []string, name string) bool {
	for _, entry := range environ {
		entryName, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(entryName, name) {
			return true
		}
	}
	return false
}

func removeEnvironment(environ []string, name string) []string {
	result := make([]string, 0, len(environ))
	for _, entry := range environ {
		entryName, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(entryName, name) {
			result = append(result, entry)
		}
	}
	return result
}

func replaceEnvironment(environ []string, name, value string) []string {
	result := append([]string(nil), environ...)
	for index, entry := range result {
		entryName, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(entryName, name) {
			result[index] = name + "=" + value
			return result
		}
	}
	return result
}

func replaceOrAppendEnvironment(environ []string, name, value string) []string {
	if hasEnvironment(environ, name) {
		return replaceEnvironment(environ, name, value)
	}
	return appendEnvironment(environ, name, value)
}

func appendEnvironment(environ []string, name, value string) []string {
	return append(append([]string(nil), environ...), name+"="+value)
}
