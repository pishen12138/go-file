package startup

import (
	"bytes"
	"encoding/base64"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/migrate"
)

const (
	defaultListenAddress = "127.0.0.1:3000"
	defaultMaxUpload     = int64(1 << 30)
)

var acceptedEnvironmentNames = map[string]bool{
	"GFP_DATABASE_DIALECT":                 true,
	"GFP_SQLITE_PATH":                      true,
	"GFP_MYSQL_DSN":                        true,
	"GFP_MYSQL_CA_FILE":                    true,
	"GFP_INTAKE_ROOT":                      true,
	"GFP_ORIGIN":                           true,
	"GFP_LISTEN_ADDR":                      true,
	"GFP_TLS_MODE":                         true,
	"GFP_TLS_CERT_FILE":                    true,
	"GFP_TLS_KEY_FILE":                     true,
	"GFP_TRUSTED_PROXY_CIDRS":              true,
	"GFP_SESSION_HMAC_KEY":                 true,
	"GFP_TOKEN_HMAC_KEY":                   true,
	"GFP_AUDIT_HMAC_KEY":                   true,
	"GFP_CSRF_HMAC_KEY":                    true,
	"GFP_BOOTSTRAP_SECRET":                 true,
	"GFP_MAX_UPLOAD_BYTES":                 true,
	"GFP_SESSION_IDLE_TIMEOUT_SECONDS":     true,
	"GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS": true,
}

var legacyEnvironmentNames = map[string]bool{
	"PORT":              true,
	"GIN_MODE":          true,
	"SESSION_SECRET":    true,
	"SQLITE_PATH":       true,
	"UPLOAD_PATH":       true,
	"SQL_DSN":           true,
	"REDIS_CONN_STRING": true,
}

// ParseConfig parses only the supplied process inputs. It never reads process
// arguments or environment variables itself.
func ParseConfig(args, environ []string) (config Config, err error) {
	defer func() {
		if err != nil {
			config.EraseSecrets()
			config = Config{}
		}
	}()

	if len(args) != 0 {
		return config, invalidConfig("arguments")
	}

	values, err := parseEnvironment(environ)
	if err != nil {
		return config, err
	}

	config.Network = "tcp"
	config.Address = defaultListenAddress
	if address, present := values["GFP_LISTEN_ADDR"]; present {
		if !validListenAddress(address) {
			return config, invalidConfig("listen address")
		}
		config.Address = address
	}

	dialect, present := values["GFP_DATABASE_DIALECT"]
	if !present {
		return config, invalidConfig("database dialect")
	}
	switch dialect {
	case string(migrate.SQLite):
		config.DatabaseDialect = migrate.SQLite
		source, sqlitePresent := values["GFP_SQLITE_PATH"]
		_, mysqlPresent := values["GFP_MYSQL_DSN"]
		_, mysqlCAPresent := values["GFP_MYSQL_CA_FILE"]
		if !sqlitePresent || mysqlPresent || mysqlCAPresent || !filepath.IsAbs(source) {
			return config, invalidConfig("SQLite database")
		}
		config.DatabaseSource = source
	case string(migrate.MySQL):
		config.DatabaseDialect = migrate.MySQL
		source, mysqlPresent := values["GFP_MYSQL_DSN"]
		caFile, mysqlCAPresent := values["GFP_MYSQL_CA_FILE"]
		_, sqlitePresent := values["GFP_SQLITE_PATH"]
		if !mysqlPresent || !mysqlCAPresent || sqlitePresent || source == "" || !filepath.IsAbs(caFile) {
			return config, invalidConfig("MySQL database")
		}
		if _, configErr := canonicalMySQLConfig(source); configErr != nil {
			return config, invalidConfig("MySQL database")
		}
		config.DatabaseSource = source
		config.MySQLCAFile = caFile
	default:
		return config, invalidConfig("database dialect")
	}

	intakeRoot, present := values["GFP_INTAKE_ROOT"]
	if !present || !filepath.IsAbs(intakeRoot) {
		return config, invalidConfig("intake root")
	}
	config.IntakeRoot = intakeRoot

	originValue, present := values["GFP_ORIGIN"]
	if !present {
		return config, invalidConfig("origin")
	}
	origin, originErr := httpsecurity.NewOriginValidator(originValue)
	if originErr != nil || origin.ExpectedOrigin() != originValue {
		return config, invalidConfig("origin")
	}
	config.ExpectedOrigin = originValue

	tlsMode, present := values["GFP_TLS_MODE"]
	if !present {
		return config, invalidConfig("TLS mode")
	}
	certFile, certPresent := values["GFP_TLS_CERT_FILE"]
	keyFile, keyPresent := values["GFP_TLS_KEY_FILE"]
	proxyValue, proxyPresent := values["GFP_TRUSTED_PROXY_CIDRS"]
	switch tlsMode {
	case string(DirectMode):
		if !certPresent || !keyPresent || proxyPresent || !filepath.IsAbs(certFile) || !filepath.IsAbs(keyFile) {
			return config, invalidConfig("direct TLS")
		}
		config.Mode = DirectMode
		config.TLSCertFile = certFile
		config.TLSKeyFile = keyFile
	case string(ProxyMode):
		if certPresent || keyPresent || !proxyPresent {
			return config, invalidConfig("proxy TLS")
		}
		proxyCIDRs, valid := parseProxyCIDRs(proxyValue)
		if !valid {
			return config, invalidConfig("trusted proxy CIDRs")
		}
		config.Mode = ProxyMode
		config.TrustedProxyCIDRs = proxyCIDRs
	default:
		return config, invalidConfig("TLS mode")
	}

	config.MaxUploadBytes = defaultMaxUpload
	if encodedMaximum, maximumPresent := values["GFP_MAX_UPLOAD_BYTES"]; maximumPresent {
		maximum, parseErr := strconv.ParseInt(encodedMaximum, 10, 64)
		if parseErr != nil || maximum < 1 || maximum > intake.HardMaxFileSize || strconv.FormatInt(maximum, 10) != encodedMaximum {
			return config, invalidConfig("maximum upload size")
		}
		config.MaxUploadBytes = maximum
	}
	config.SessionIdle = authn.SessionIdleLifetime
	config.SessionAbsolute = authn.SessionAbsoluteLifetime
	if encodedIdle, idlePresent := values["GFP_SESSION_IDLE_TIMEOUT_SECONDS"]; idlePresent {
		idle, valid := parseCanonicalSeconds(encodedIdle, authn.SessionIdleLifetime)
		if !valid {
			return config, invalidConfig("session idle timeout")
		}
		config.SessionIdle = idle
	}
	if encodedAbsolute, absolutePresent := values["GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS"]; absolutePresent {
		absolute, valid := parseCanonicalSeconds(encodedAbsolute, authn.SessionAbsoluteLifetime)
		if !valid {
			return config, invalidConfig("session absolute timeout")
		}
		config.SessionAbsolute = absolute
	}
	if config.SessionIdle > config.SessionAbsolute {
		return config, invalidConfig("session timeouts")
	}

	keySpecs := []struct {
		environmentName string
		id              string
		destination     *authn.HMACKey
	}{
		{"GFP_SESSION_HMAC_KEY", "session-hmac-v1", &config.Keys.Sessions},
		{"GFP_TOKEN_HMAC_KEY", "token-hmac-v1", &config.Keys.Tokens},
		{"GFP_AUDIT_HMAC_KEY", "audit-hmac-v1", &config.Keys.Audit},
		{"GFP_CSRF_HMAC_KEY", "csrf-hmac-v1", &config.Keys.CSRF},
	}
	for index, spec := range keySpecs {
		encoded, keyPresent := values[spec.environmentName]
		if !keyPresent {
			return config, invalidConfig("HMAC keys")
		}
		material, valid := decodeSecret(encoded)
		if !valid {
			return config, invalidConfig("HMAC keys")
		}
		for prior := 0; prior < index; prior++ {
			if bytes.Equal(material, keySpecs[prior].destination.Material) {
				eraseBytes(material)
				return config, invalidConfig("HMAC keys")
			}
		}
		spec.destination.ID = spec.id
		spec.destination.Material = material
	}

	if encodedBootstrap, bootstrapPresent := values["GFP_BOOTSTRAP_SECRET"]; bootstrapPresent {
		bootstrap, valid := decodeSecret(encodedBootstrap)
		if !valid {
			return config, invalidConfig("bootstrap secret")
		}
		for _, spec := range keySpecs {
			if bytes.Equal(bootstrap, spec.destination.Material) {
				eraseBytes(bootstrap)
				return config, invalidConfig("bootstrap secret")
			}
		}
		config.BootstrapSecret = bootstrap
	}

	return config, nil
}

// EraseSecrets destroys the secret byte slices owned by c and releases them.
func (c *Config) EraseSecrets() {
	if c == nil {
		return
	}
	materials := []*[]byte{
		&c.Keys.Sessions.Material,
		&c.Keys.Tokens.Material,
		&c.Keys.Audit.Material,
		&c.Keys.CSRF.Material,
		&c.BootstrapSecret,
	}
	for _, material := range materials {
		eraseBytes(*material)
		*material = nil
	}
}

func parseEnvironment(environ []string) (map[string]string, error) {
	values := make(map[string]string)
	seen := make(map[string]bool, len(environ))
	for _, entry := range environ {
		name, value, found := strings.Cut(entry, "=")
		if !found {
			value = ""
		}
		if name == "" {
			continue
		}
		canonicalName := strings.ToUpper(name)
		if seen[canonicalName] {
			return nil, invalidConfig("duplicate environment names")
		}
		seen[canonicalName] = true
		if legacyEnvironmentNames[canonicalName] {
			return nil, invalidConfig("legacy environment")
		}
		if strings.HasPrefix(canonicalName, "GFP_") {
			if !acceptedEnvironmentNames[canonicalName] {
				return nil, invalidConfig("unknown environment")
			}
			values[canonicalName] = value
		}
	}
	return values, nil
}

func validListenAddress(address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 || strconv.Itoa(portNumber) != port {
		return false
	}
	return true
}

func parseProxyCIDRs(value string) ([]string, bool) {
	if value == "" || strings.ContainsAny(value, " \t\r\n\v\f") {
		return nil, false
	}
	cidrs := strings.Split(value, ",")
	if !validProxyCIDRs(cidrs) {
		return nil, false
	}
	return append([]string(nil), cidrs...), true
}

func validProxyCIDRs(cidrs []string) bool {
	if len(cidrs) == 0 {
		return false
	}
	seen := make(map[string]bool, len(cidrs))
	for _, cidr := range cidrs {
		if cidr == "" {
			return false
		}
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			return false
		}
		prefix, _ := network.Mask.Size()
		canonical := network.String()
		if prefix == 0 || canonical != cidr || seen[canonical] {
			return false
		}
		seen[canonical] = true
	}
	if _, err := httpsecurity.NewTrustedProxyEvaluator(cidrs); err != nil {
		return false
	}
	return true
}

func decodeSecret(encoded string) ([]byte, bool) {
	if len(encoded) != 43 {
		return nil, false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != encoded || allZeroBytes(decoded) {
		eraseBytes(decoded)
		return nil, false
	}
	return decoded, true
}

func allZeroBytes(value []byte) bool {
	var combined byte
	for _, current := range value {
		combined |= current
	}
	return combined == 0
}

func parseCanonicalSeconds(encoded string, maximum time.Duration) (time.Duration, bool) {
	seconds, err := strconv.ParseInt(encoded, 10, 64)
	if err != nil || seconds < 1 || strconv.FormatInt(seconds, 10) != encoded || seconds > int64(maximum/time.Second) {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

func invalidConfig(stage string) error {
	return &StartupError{Stage: "configuration " + stage, cause: ErrInvalidStartupConfig}
}
