package startup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/migrate"

	"gopkg.in/yaml.v3"
)

const maximumConfigFileBytes = int64(128 << 10)

type yamlConfig struct {
	Version   int64               `yaml:"version"`
	Transport yamlTransportConfig `yaml:"transport"`
	Database  yamlDatabaseConfig  `yaml:"database"`
	Storage   yamlStorageConfig   `yaml:"storage"`
	Security  yamlSecurityConfig  `yaml:"security"`
}

type yamlTransportConfig struct {
	Mode                        string   `yaml:"mode"`
	ListenAddress               *string  `yaml:"listen_address,omitempty"`
	HTTPListenAddress           *string  `yaml:"http_listen_address,omitempty"`
	HTTPSListenAddress          *string  `yaml:"https_listen_address,omitempty"`
	TLSCertFile                 string   `yaml:"tls_cert_file,omitempty"`
	TLSKeyFile                  string   `yaml:"tls_key_file,omitempty"`
	TrustedProxyCIDRs           []string `yaml:"trusted_proxy_cidrs,omitempty"`
	HTTPAccess                  string   `yaml:"http_access"`
	InsecureHTTPAcknowledgement string   `yaml:"insecure_http_acknowledgement,omitempty"`
}

type yamlDatabaseConfig struct {
	Dialect      string `yaml:"dialect"`
	SQLitePath   string `yaml:"sqlite_path,omitempty"`
	MySQLDSNFile string `yaml:"mysql_dsn_file,omitempty"`
	MySQLCAFile  string `yaml:"mysql_ca_file,omitempty"`
}

type yamlStorageConfig struct {
	IntakeRoot           string `yaml:"intake_root"`
	MaxUploadBytes       int64  `yaml:"max_upload_bytes"`
	DownloadBandwidthBPS int64  `yaml:"download_bandwidth_bps,omitempty"`
	MaxDownloads         int    `yaml:"max_downloads,omitempty"`
	MaxDownloadsPerIP    int    `yaml:"max_downloads_per_ip,omitempty"`
	MaxDownloadsPerShare int    `yaml:"max_downloads_per_share,omitempty"`
}

type yamlSecurityConfig struct {
	HostPolicy                    string   `yaml:"host_policy"`
	AllowedHosts                  []string `yaml:"allowed_hosts,omitempty"`
	SessionHMACKeyFile            string   `yaml:"session_hmac_key_file"`
	TokenHMACKeyFile              string   `yaml:"token_hmac_key_file"`
	AuditHMACKeyFile              string   `yaml:"audit_hmac_key_file"`
	CSRFHMACKeyFile               string   `yaml:"csrf_hmac_key_file"`
	ShareHMACKeyFile              string   `yaml:"share_hmac_key_file"`
	BootstrapSecretFile           string   `yaml:"bootstrap_secret_file,omitempty"`
	SessionIdleTimeoutSeconds     int64    `yaml:"session_idle_timeout_seconds"`
	SessionAbsoluteTimeoutSeconds int64    `yaml:"session_absolute_timeout_seconds"`
}

type configFileDependencies struct {
	validateOwner   func(os.FileInfo) bool
	validateOpened  func(*os.File, os.FileInfo) bool
	readSecret      func(string, int64) ([]byte, error)
	validateTLS     func(string, string) error
	validateMySQLCA func(string, string) error
}

// LoadConfigFile loads a complete strict YAML configuration from a protected
// production file. It does not consult process environment variables.
func LoadConfigFile(path string) (Config, error) {
	return loadConfigFile(path, configFileDependencies{
		validateOwner:  validProductionConfigOwner,
		validateOpened: validOpenedProductionConfig,
		readSecret:     readSecretFile,
		validateTLS: func(certFile, keyFile string) error {
			_, err := secureLoadKeyPair(certFile, keyFile)
			return err
		},
		validateMySQLCA: func(caFile, address string) error {
			_, err := dedicatedMySQLTLSConfig(caFile, address)
			return err
		},
	})
}

func loadConfigFile(path string, dependencies configFileDependencies) (config Config, err error) {
	defer func() {
		if err != nil {
			config.EraseSecrets()
			config = Config{}
		}
	}()
	if !canonicalAbsolutePath(path) || dependencies.validateOwner == nil || dependencies.validateOpened == nil || dependencies.readSecret == nil || dependencies.validateTLS == nil || dependencies.validateMySQLCA == nil {
		return config, invalidConfig("file")
	}
	contents, err := readConfigFile(path, dependencies.validateOwner, dependencies.validateOpened)
	if err != nil {
		return config, invalidConfig("file")
	}
	defer eraseBytes(contents)

	var document yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(contents))
	if err := decoder.Decode(&document); err != nil || validateYAMLDocument(&document) != nil {
		return config, invalidConfig("YAML")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return config, invalidConfig("YAML documents")
	}

	var file yamlConfig
	typedDecoder := yaml.NewDecoder(bytes.NewReader(contents))
	typedDecoder.KnownFields(true)
	if err := typedDecoder.Decode(&file); err != nil {
		return config, invalidConfig("YAML fields")
	}
	if err := typedDecoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return config, invalidConfig("YAML documents")
	}
	return convertYAMLConfig(file, dependencies)
}

func readConfigFile(path string, validateOwner func(os.FileInfo) bool, validateOpened func(*os.File, os.FileInfo) bool) ([]byte, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return nil, errors.New("configuration path rejected")
	}
	before, err := os.Lstat(path)
	if err != nil || isLinkOrReparsePoint(before) || !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > maximumConfigFileBytes || !validateOwner(before) {
		return nil, errors.New("configuration file rejected")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("configuration file rejected")
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(before, opened) || !validateOwner(opened) || !validateOpened(file, opened) {
		return nil, errors.New("configuration file rejected")
	}
	contents, err := io.ReadAll(io.LimitReader(file, maximumConfigFileBytes+1))
	if err != nil || int64(len(contents)) > maximumConfigFileBytes {
		eraseBytes(contents)
		return nil, errors.New("configuration file rejected")
	}
	after, err := file.Stat()
	if err != nil || !os.SameFile(opened, after) || opened.Size() != after.Size() || !opened.ModTime().Equal(after.ModTime()) || !validateOwner(after) || !validateOpened(file, after) {
		eraseBytes(contents)
		return nil, errors.New("configuration file rejected")
	}
	current, err := os.Lstat(path)
	if err != nil || isLinkOrReparsePoint(current) || !os.SameFile(after, current) || !validateOwner(current) {
		eraseBytes(contents)
		return nil, errors.New("configuration file rejected")
	}
	return contents, nil
}

func validateYAMLDocument(document *yaml.Node) error {
	if document == nil || document.Kind != yaml.DocumentNode || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return errors.New("root must be a mapping")
	}
	return validateYAMLNode(document.Content[0])
}

func validateYAMLNode(node *yaml.Node) error {
	if node == nil || node.Kind == yaml.AliasNode || node.Alias != nil || node.Anchor != "" || node.Style&yaml.TaggedStyle != 0 {
		return errors.New("YAML references and tags are forbidden")
	}
	switch node.Kind {
	case yaml.MappingNode:
		if len(node.Content)%2 != 0 {
			return errors.New("invalid mapping")
		}
		seen := make(map[string]bool, len(node.Content)/2)
		for index := 0; index < len(node.Content); index += 2 {
			key := node.Content[index]
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Value == "" || key.Value == "<<" || seen[key.Value] {
				return errors.New("invalid or duplicate mapping key")
			}
			seen[key.Value] = true
			if err := validateYAMLNode(key); err != nil {
				return err
			}
			if err := validateYAMLNode(node.Content[index+1]); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			if err := validateYAMLNode(child); err != nil {
				return err
			}
		}
	case yaml.ScalarNode:
		if !utf8.ValidString(node.Value) || strings.IndexByte(node.Value, 0) >= 0 || node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			return errors.New("invalid scalar")
		}
		switch node.Tag {
		case "!!str":
		case "!!int":
			value, err := strconv.ParseInt(node.Value, 10, 64)
			if err != nil || strconv.FormatInt(value, 10) != node.Value {
				return errors.New("noncanonical integer")
			}
		default:
			return errors.New("unsupported scalar type")
		}
	default:
		return errors.New("unsupported YAML node")
	}
	return nil
}

func convertYAMLConfig(file yamlConfig, dependencies configFileDependencies) (Config, error) {
	config := Config{
		Network:              "tcp",
		Address:              yamlString(file.Transport.ListenAddress),
		HTTPAddress:          yamlString(file.Transport.HTTPListenAddress),
		HTTPSAddress:         yamlString(file.Transport.HTTPSListenAddress),
		Mode:                 Mode(file.Transport.Mode),
		TLSCertFile:          file.Transport.TLSCertFile,
		TLSKeyFile:           file.Transport.TLSKeyFile,
		HTTPAccess:           HTTPAccess(file.Transport.HTTPAccess),
		HostPolicy:           httpsecurity.HostPolicyMode(file.Security.HostPolicy),
		AllowedHosts:         append([]string(nil), file.Security.AllowedHosts...),
		TrustedProxyCIDRs:    append([]string(nil), file.Transport.TrustedProxyCIDRs...),
		IntakeRoot:           file.Storage.IntakeRoot,
		MaxUploadBytes:       file.Storage.MaxUploadBytes,
		DownloadBandwidthBPS: file.Storage.DownloadBandwidthBPS,
		MaxDownloads:         file.Storage.MaxDownloads,
		MaxDownloadsPerIP:    file.Storage.MaxDownloadsPerIP,
		MaxDownloadsPerShare: file.Storage.MaxDownloadsPerShare,
		Keys: authn.KeySet{
			Sessions: authn.HMACKey{ID: "session-hmac-v1"},
			Tokens:   authn.HMACKey{ID: "token-hmac-v1"},
			Audit:    authn.HMACKey{ID: "audit-hmac-v1"},
			CSRF:     authn.HMACKey{ID: "csrf-hmac-v1"},
		},
	}
	if config.DownloadBandwidthBPS == 0 {
		config.DownloadBandwidthBPS = defaultDownloadBandwidthBPS
	}
	valid := file.Version == 1 && canonicalAbsolutePath(config.IntakeRoot) &&
		file.Storage.MaxUploadBytes >= 1 && file.Storage.MaxUploadBytes <= intake.HardMaxFileSize &&
		config.DownloadBandwidthBPS >= 0 && config.MaxDownloads >= 0 && config.MaxDownloads <= 4096 &&
		config.MaxDownloadsPerIP >= 0 && config.MaxDownloadsPerIP <= 4096 && config.MaxDownloadsPerShare >= 0 && config.MaxDownloadsPerShare <= 4096
	if !valid {
		return config, invalidConfig("file values")
	}
	idle, idleValid := durationFromYAMLSeconds(file.Security.SessionIdleTimeoutSeconds, authn.SessionIdleLifetime)
	absolute, absoluteValid := durationFromYAMLSeconds(file.Security.SessionAbsoluteTimeoutSeconds, authn.SessionAbsoluteLifetime)
	if !idleValid || !absoluteValid || idle > absolute {
		return config, invalidConfig("session timeouts")
	}
	config.SessionIdle = idle
	config.SessionAbsolute = absolute

	switch config.Mode {
	case DirectHTTPMode:
		if file.Transport.ListenAddress == nil || file.Transport.HTTPListenAddress != nil || file.Transport.HTTPSListenAddress != nil || !validListenAddress(config.Address) || config.HTTPAccess != HTTPAccessFull || file.Transport.InsecureHTTPAcknowledgement != insecureHTTPAcknowledgement || config.TLSCertFile != "" || config.TLSKeyFile != "" || len(config.TrustedProxyCIDRs) != 0 {
			return config, invalidConfig("direct HTTP")
		}
		config.InsecureHTTPAcknowledged = true
	case DirectHTTPSMode:
		if file.Transport.ListenAddress == nil || file.Transport.HTTPListenAddress != nil || file.Transport.HTTPSListenAddress != nil || !validListenAddress(config.Address) || config.HTTPAccess != HTTPAccessDisabled || file.Transport.InsecureHTTPAcknowledgement != "" || len(config.TrustedProxyCIDRs) != 0 || !canonicalAbsolutePath(config.TLSCertFile) || !canonicalAbsolutePath(config.TLSKeyFile) {
			return config, invalidConfig("direct HTTPS")
		}
		if dependencies.validateTLS(config.TLSCertFile, config.TLSKeyFile) != nil {
			return config, invalidConfig("TLS files")
		}
	case DirectDualMode:
		if file.Transport.ListenAddress != nil || file.Transport.HTTPListenAddress == nil || file.Transport.HTTPSListenAddress == nil || !validDualListenAddresses(config.HTTPAddress, config.HTTPSAddress) || config.HTTPAccess != HTTPAccessFull || file.Transport.InsecureHTTPAcknowledgement != insecureHTTPAcknowledgement || len(config.TrustedProxyCIDRs) != 0 || !canonicalAbsolutePath(config.TLSCertFile) || !canonicalAbsolutePath(config.TLSKeyFile) {
			return config, invalidConfig("direct dual")
		}
		if dependencies.validateTLS(config.TLSCertFile, config.TLSKeyFile) != nil {
			return config, invalidConfig("TLS files")
		}
		config.InsecureHTTPAcknowledged = true
	case TrustedProxyMode:
		if file.Transport.ListenAddress == nil || file.Transport.HTTPListenAddress != nil || file.Transport.HTTPSListenAddress != nil || !validListenAddress(config.Address) || config.TLSCertFile != "" || config.TLSKeyFile != "" || !validProxyCIDRs(config.TrustedProxyCIDRs) {
			return config, invalidConfig("trusted proxy")
		}
		if config.HTTPAccess == HTTPAccessFull {
			if file.Transport.InsecureHTTPAcknowledgement != insecureHTTPAcknowledgement {
				return config, invalidConfig("HTTP access acknowledgement")
			}
			config.InsecureHTTPAcknowledged = true
		} else if config.HTTPAccess != HTTPAccessDisabled || file.Transport.InsecureHTTPAcknowledgement != "" {
			return config, invalidConfig("HTTP access")
		}
	default:
		return config, invalidConfig("transport mode")
	}

	switch config.HostPolicy {
	case httpsecurity.HostPolicyAny:
		if len(config.AllowedHosts) != 0 {
			return config, invalidConfig("host policy")
		}
	case httpsecurity.HostPolicyAllowlist:
		if len(config.AllowedHosts) == 0 {
			return config, invalidConfig("allowed hosts")
		}
	default:
		return config, invalidConfig("host policy")
	}
	if _, err := httpsecurity.NewHostPolicy(config.HostPolicy, config.AllowedHosts); err != nil {
		return config, invalidConfig("allowed hosts")
	}

	switch migrate.Dialect(file.Database.Dialect) {
	case migrate.SQLite:
		if !canonicalAbsolutePath(file.Database.SQLitePath) || file.Database.MySQLDSNFile != "" || file.Database.MySQLCAFile != "" {
			return config, invalidConfig("SQLite database")
		}
		config.DatabaseDialect = migrate.SQLite
		config.DatabaseSource = file.Database.SQLitePath
	case migrate.MySQL:
		if file.Database.SQLitePath != "" || !canonicalAbsolutePath(file.Database.MySQLDSNFile) || !canonicalAbsolutePath(file.Database.MySQLCAFile) {
			return config, invalidConfig("MySQL database")
		}
		encoded, err := dependencies.readSecret(file.Database.MySQLDSNFile, maximumDSNSecretFileBytes)
		if err != nil {
			return config, invalidConfig("MySQL DSN file")
		}
		config.DatabaseSource = string(encoded)
		eraseBytes(encoded)
		mysqlConfig, err := canonicalMySQLConfig(config.DatabaseSource)
		if err != nil || dependencies.validateMySQLCA(file.Database.MySQLCAFile, mysqlConfig.Addr) != nil {
			return config, invalidConfig("MySQL database")
		}
		config.DatabaseDialect = migrate.MySQL
		config.MySQLCAFile = file.Database.MySQLCAFile
	default:
		return config, invalidConfig("database dialect")
	}

	keyFiles := []struct {
		path        string
		destination *[]byte
	}{
		{file.Security.SessionHMACKeyFile, &config.Keys.Sessions.Material},
		{file.Security.TokenHMACKeyFile, &config.Keys.Tokens.Material},
		{file.Security.AuditHMACKeyFile, &config.Keys.Audit.Material},
		{file.Security.CSRFHMACKeyFile, &config.Keys.CSRF.Material},
		{file.Security.ShareHMACKeyFile, &config.ShareHMACKey},
	}
	for index, keyFile := range keyFiles {
		if !canonicalAbsolutePath(keyFile.path) {
			return config, invalidConfig("HMAC key files")
		}
		encoded, err := dependencies.readSecret(keyFile.path, maximumEncodedSecretFileSize)
		if err != nil {
			return config, invalidConfig("HMAC key files")
		}
		material, ok := decodeSecret(encoded)
		eraseBytes(encoded)
		if !ok {
			return config, invalidConfig("HMAC key files")
		}
		for prior := 0; prior < index; prior++ {
			if bytes.Equal(material, *keyFiles[prior].destination) {
				eraseBytes(material)
				return config, invalidConfig("HMAC key files")
			}
		}
		*keyFile.destination = material
	}
	if file.Security.BootstrapSecretFile != "" {
		if !canonicalAbsolutePath(file.Security.BootstrapSecretFile) {
			return config, invalidConfig("bootstrap secret file")
		}
		encoded, err := dependencies.readSecret(file.Security.BootstrapSecretFile, maximumEncodedSecretFileSize)
		if err != nil {
			return config, invalidConfig("bootstrap secret file")
		}
		material, ok := decodeSecret(encoded)
		eraseBytes(encoded)
		if !ok {
			return config, invalidConfig("bootstrap secret file")
		}
		for _, keyFile := range keyFiles {
			if bytes.Equal(material, *keyFile.destination) {
				eraseBytes(material)
				return config, invalidConfig("bootstrap secret file")
			}
		}
		config.BootstrapSecret = material
	}
	if err := validateConfig(config); err != nil {
		return config, invalidConfig("file values")
	}
	return config, nil
}

func yamlString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func durationFromYAMLSeconds(value int64, maximumDuration time.Duration) (time.Duration, bool) {
	maximum := int64(maximumDuration / time.Second)
	if value < 1 || value > maximum {
		return 0, false
	}
	return time.Duration(value) * time.Second, true
}

func rejectFileConfigEnvironment(environ []string) error {
	seen := make(map[string]bool)
	for _, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		name = strings.ToUpper(name)
		if name == "" {
			continue
		}
		if seen[name] {
			return invalidConfig("duplicate environment names")
		}
		seen[name] = true
		if strings.HasPrefix(name, "GFP_") || legacyEnvironmentNames[name] {
			return invalidConfig("environment with configuration file")
		}
	}
	return nil
}

func writeConfigSummary(output io.Writer, config Config) error {
	if nilInterface(output) {
		return startupFailure("validate output", errors.New("output is required"))
	}
	lines := []string{
		"PASS configuration",
		"PASS protected inputs",
		fmt.Sprintf("SUMMARY transport=%s database=%s host_policy=%s", config.Mode, config.DatabaseDialect, config.HostPolicy),
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(output, line); err != nil {
			return startupFailure("write command output", err)
		}
	}
	return nil
}
