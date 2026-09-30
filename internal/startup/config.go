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
	defaultListenAddress         = "127.0.0.1:3000"
	defaultMaxUpload             = int64(1 << 30)
	defaultDownloadBandwidthBPS  = int64(128 << 20)
	maximumDSNSecretFileBytes    = int64(64 << 10)
	maximumEncodedSecretFileSize = int64(44)
	insecureHTTPAcknowledgement  = "I ACCEPT INSECURE HTTP"
)

var acceptedEnvironmentNames = map[string]bool{
	"GFP_DATABASE_DIALECT":                 true,
	"GFP_SQLITE_PATH":                      true,
	"GFP_MYSQL_DSN":                        true,
	"GFP_MYSQL_DSN_FILE":                   true,
	"GFP_MYSQL_CA_FILE":                    true,
	"GFP_INTAKE_ROOT":                      true,
	"GFP_LISTEN_ADDR":                      true,
	"GFP_HTTP_LISTEN_ADDR":                 true,
	"GFP_HTTPS_LISTEN_ADDR":                true,
	"GFP_TRANSPORT_MODE":                   true,
	"GFP_TLS_CERT_FILE":                    true,
	"GFP_TLS_KEY_FILE":                     true,
	"GFP_TRUSTED_PROXY_CIDRS":              true,
	"GFP_HOST_POLICY":                      true,
	"GFP_ALLOWED_HOSTS":                    true,
	"GFP_HTTP_ACCESS":                      true,
	"GFP_INSECURE_HTTP_ACKNOWLEDGEMENT":    true,
	"GFP_SESSION_HMAC_KEY":                 true,
	"GFP_SESSION_HMAC_KEY_FILE":            true,
	"GFP_TOKEN_HMAC_KEY":                   true,
	"GFP_TOKEN_HMAC_KEY_FILE":              true,
	"GFP_AUDIT_HMAC_KEY":                   true,
	"GFP_AUDIT_HMAC_KEY_FILE":              true,
	"GFP_CSRF_HMAC_KEY":                    true,
	"GFP_CSRF_HMAC_KEY_FILE":               true,
	"GFP_SHARE_HMAC_KEY":                   true,
	"GFP_SHARE_HMAC_KEY_FILE":              true,
	"GFP_BOOTSTRAP_SECRET":                 true,
	"GFP_BOOTSTRAP_SECRET_FILE":            true,
	"GFP_MAX_UPLOAD_BYTES":                 true,
	"GFP_DOWNLOAD_BANDWIDTH_BPS":           true,
	"GFP_MAX_DOWNLOADS":                    true,
	"GFP_MAX_DOWNLOADS_PER_IP":             true,
	"GFP_MAX_DOWNLOADS_PER_SHARE":          true,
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
	listenAddress, listenPresent := values["GFP_LISTEN_ADDR"]
	httpAddress, httpAddressPresent := values["GFP_HTTP_LISTEN_ADDR"]
	httpsAddress, httpsAddressPresent := values["GFP_HTTPS_LISTEN_ADDR"]

	dialect, present := values["GFP_DATABASE_DIALECT"]
	if !present {
		return config, invalidConfig("database dialect")
	}
	switch dialect {
	case string(migrate.SQLite):
		config.DatabaseDialect = migrate.SQLite
		source, sqlitePresent := values["GFP_SQLITE_PATH"]
		_, mysqlPresent := values["GFP_MYSQL_DSN"]
		_, mysqlFilePresent := values["GFP_MYSQL_DSN_FILE"]
		_, mysqlCAPresent := values["GFP_MYSQL_CA_FILE"]
		if !sqlitePresent || mysqlPresent || mysqlFilePresent || mysqlCAPresent || !filepath.IsAbs(source) {
			return config, invalidConfig("SQLite database")
		}
		config.DatabaseSource = source
	case string(migrate.MySQL):
		config.DatabaseDialect = migrate.MySQL
		encodedSource, mysqlPresent, sourceValid := configuredSecret(values, "GFP_MYSQL_DSN", maximumDSNSecretFileBytes)
		caFile, mysqlCAPresent := values["GFP_MYSQL_CA_FILE"]
		_, sqlitePresent := values["GFP_SQLITE_PATH"]
		if !sourceValid || !mysqlPresent || !mysqlCAPresent || sqlitePresent || len(encodedSource) == 0 || !filepath.IsAbs(caFile) {
			eraseBytes(encodedSource)
			return config, invalidConfig("MySQL database")
		}
		source := string(encodedSource)
		eraseBytes(encodedSource)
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

	hostMode, present := values["GFP_HOST_POLICY"]
	if !present {
		return config, invalidConfig("host policy")
	}
	allowedValue, allowedPresent := values["GFP_ALLOWED_HOSTS"]
	switch httpsecurity.HostPolicyMode(hostMode) {
	case httpsecurity.HostPolicyAny:
		if allowedPresent {
			return config, invalidConfig("host policy")
		}
		config.HostPolicy = httpsecurity.HostPolicyAny
	case httpsecurity.HostPolicyAllowlist:
		allowed, valid := parseAllowedHosts(allowedValue, allowedPresent)
		if !valid {
			return config, invalidConfig("allowed hosts")
		}
		config.HostPolicy = httpsecurity.HostPolicyAllowlist
		config.AllowedHosts = allowed
	default:
		return config, invalidConfig("host policy")
	}

	transportMode, present := values["GFP_TRANSPORT_MODE"]
	if !present {
		return config, invalidConfig("transport mode")
	}
	certFile, certPresent := values["GFP_TLS_CERT_FILE"]
	keyFile, keyPresent := values["GFP_TLS_KEY_FILE"]
	proxyValue, proxyPresent := values["GFP_TRUSTED_PROXY_CIDRS"]
	switch Mode(transportMode) {
	case DirectHTTPMode:
		if certPresent || keyPresent || proxyPresent || httpAddressPresent || httpsAddressPresent {
			return config, invalidConfig("direct HTTP")
		}
		config.Mode = DirectHTTPMode
	case DirectHTTPSMode:
		if !certPresent || !keyPresent || proxyPresent || httpAddressPresent || httpsAddressPresent || !filepath.IsAbs(certFile) || !filepath.IsAbs(keyFile) {
			return config, invalidConfig("direct HTTPS")
		}
		config.Mode = DirectHTTPSMode
		config.TLSCertFile = certFile
		config.TLSKeyFile = keyFile
	case DirectDualMode:
		if listenPresent || !httpAddressPresent || !httpsAddressPresent || !certPresent || !keyPresent || proxyPresent || !validDualListenAddresses(httpAddress, httpsAddress) || !filepath.IsAbs(certFile) || !filepath.IsAbs(keyFile) {
			return config, invalidConfig("direct dual")
		}
		config.Mode = DirectDualMode
		config.HTTPAddress = httpAddress
		config.HTTPSAddress = httpsAddress
		config.TLSCertFile = certFile
		config.TLSKeyFile = keyFile
	case TrustedProxyMode:
		if certPresent || keyPresent || !proxyPresent || httpAddressPresent || httpsAddressPresent {
			return config, invalidConfig("trusted proxy")
		}
		proxyCIDRs, valid := parseProxyCIDRs(proxyValue)
		if !valid {
			return config, invalidConfig("trusted proxy CIDRs")
		}
		config.Mode = TrustedProxyMode
		config.TrustedProxyCIDRs = proxyCIDRs
	default:
		return config, invalidConfig("transport mode")
	}
	if config.Mode != DirectDualMode {
		if !listenPresent {
			listenAddress = defaultListenAddress
		}
		if !validListenAddress(listenAddress) {
			return config, invalidConfig("listen address")
		}
		config.Address = listenAddress
	}

	httpAccess, accessPresent := values["GFP_HTTP_ACCESS"]
	acknowledgement, acknowledgementPresent := values["GFP_INSECURE_HTTP_ACKNOWLEDGEMENT"]
	if !accessPresent {
		return config, invalidConfig("HTTP access")
	}
	switch HTTPAccess(httpAccess) {
	case HTTPAccessDisabled:
		if acknowledgementPresent || config.Mode == DirectHTTPMode || config.Mode == DirectDualMode {
			return config, invalidConfig("HTTP access")
		}
		config.HTTPAccess = HTTPAccessDisabled
	case HTTPAccessFull:
		if !acknowledgementPresent || acknowledgement != insecureHTTPAcknowledgement || config.Mode == DirectHTTPSMode {
			return config, invalidConfig("HTTP access acknowledgement")
		}
		config.HTTPAccess = HTTPAccessFull
		config.InsecureHTTPAcknowledged = true
	default:
		return config, invalidConfig("HTTP access")
	}

	config.MaxUploadBytes = defaultMaxUpload
	if encodedMaximum, maximumPresent := values["GFP_MAX_UPLOAD_BYTES"]; maximumPresent {
		maximum, parseErr := strconv.ParseInt(encodedMaximum, 10, 64)
		if parseErr != nil || maximum < 1 || maximum > intake.HardMaxFileSize || strconv.FormatInt(maximum, 10) != encodedMaximum {
			return config, invalidConfig("maximum upload size")
		}
		config.MaxUploadBytes = maximum
	}
	for _, limit := range []struct {
		name  string
		value *int
	}{
		{"GFP_MAX_DOWNLOADS", &config.MaxDownloads},
		{"GFP_MAX_DOWNLOADS_PER_IP", &config.MaxDownloadsPerIP},
		{"GFP_MAX_DOWNLOADS_PER_SHARE", &config.MaxDownloadsPerShare},
	} {
		if raw, present := values[limit.name]; present {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed < 1 || parsed > 4096 || strconv.Itoa(parsed) != raw {
				return config, invalidConfig("download concurrency")
			}
			*limit.value = parsed
		}
	}
	config.DownloadBandwidthBPS = defaultDownloadBandwidthBPS
	if raw, present := values["GFP_DOWNLOAD_BANDWIDTH_BPS"]; present {
		parsed, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || parsed < 1 || strconv.FormatInt(parsed, 10) != raw {
			return config, invalidConfig("download bandwidth")
		}
		config.DownloadBandwidthBPS = parsed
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

	config.Keys.Sessions.ID = "session-hmac-v1"
	config.Keys.Tokens.ID = "token-hmac-v1"
	config.Keys.Audit.ID = "audit-hmac-v1"
	config.Keys.CSRF.ID = "csrf-hmac-v1"
	keySpecs := []struct {
		environmentName string
		destination     *[]byte
	}{
		{"GFP_SESSION_HMAC_KEY", &config.Keys.Sessions.Material},
		{"GFP_TOKEN_HMAC_KEY", &config.Keys.Tokens.Material},
		{"GFP_AUDIT_HMAC_KEY", &config.Keys.Audit.Material},
		{"GFP_CSRF_HMAC_KEY", &config.Keys.CSRF.Material},
		{"GFP_SHARE_HMAC_KEY", &config.ShareHMACKey},
	}
	for index, spec := range keySpecs {
		encoded, keyPresent, sourceValid := configuredSecret(values, spec.environmentName, maximumEncodedSecretFileSize)
		if !sourceValid || !keyPresent {
			eraseBytes(encoded)
			return config, invalidConfig("HMAC keys")
		}
		material, valid := decodeSecret(encoded)
		eraseBytes(encoded)
		if !valid {
			return config, invalidConfig("HMAC keys")
		}
		for prior := 0; prior < index; prior++ {
			if bytes.Equal(material, *keySpecs[prior].destination) {
				eraseBytes(material)
				return config, invalidConfig("HMAC keys")
			}
		}
		*spec.destination = material
	}

	encodedBootstrap, bootstrapPresent, bootstrapSourceValid := configuredSecret(values, "GFP_BOOTSTRAP_SECRET", maximumEncodedSecretFileSize)
	if !bootstrapSourceValid {
		eraseBytes(encodedBootstrap)
		return config, invalidConfig("bootstrap secret")
	}
	if bootstrapPresent {
		bootstrap, valid := decodeSecret(encodedBootstrap)
		eraseBytes(encodedBootstrap)
		if !valid {
			return config, invalidConfig("bootstrap secret")
		}
		for _, spec := range keySpecs {
			if bytes.Equal(bootstrap, *spec.destination) {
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
		&c.ShareHMACKey,
		&c.BootstrapSecret,
	}
	for _, material := range materials {
		eraseBytes(*material)
		*material = nil
	}
}

func configuredSecret(values map[string]string, environmentName string, maximumFileBytes int64) ([]byte, bool, bool) {
	direct, directPresent := values[environmentName]
	path, filePresent := values[environmentName+"_FILE"]
	if directPresent && filePresent {
		return nil, true, false
	}
	if directPresent {
		return []byte(direct), true, true
	}
	if !filePresent {
		return nil, false, true
	}
	contents, err := readSecretFile(path, maximumFileBytes)
	if err != nil {
		return nil, true, false
	}
	return contents, true, true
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

func validDualListenAddresses(httpAddress, httpsAddress string) bool {
	if !canonicalListenAddress(httpAddress) || !canonicalListenAddress(httpsAddress) || httpAddress == httpsAddress {
		return false
	}
	_, httpPort, _ := net.SplitHostPort(httpAddress)
	_, httpsPort, _ := net.SplitHostPort(httpsAddress)
	return httpPort != httpsPort
}

func canonicalListenAddress(address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.String() != host {
		return false
	}
	portNumber, err := strconv.Atoi(port)
	return err == nil && portNumber >= 1 && portNumber <= 65535 && strconv.Itoa(portNumber) == port && net.JoinHostPort(host, port) == address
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

func parseAllowedHosts(value string, present bool) ([]string, bool) {
	if !present || value == "" || strings.ContainsAny(value, " \t\r\n\v\f") {
		return nil, false
	}
	allowed := strings.Split(value, ",")
	if _, err := httpsecurity.NewHostPolicy(httpsecurity.HostPolicyAllowlist, allowed); err != nil {
		return nil, false
	}
	return append([]string(nil), allowed...), true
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

func decodeSecret(encoded []byte) ([]byte, bool) {
	if len(encoded) != 43 {
		return nil, false
	}
	decoded := make([]byte, base64.RawURLEncoding.DecodedLen(len(encoded)))
	decodedLength, err := base64.RawURLEncoding.Strict().Decode(decoded, encoded)
	decoded = decoded[:decodedLength]
	canonical := make([]byte, base64.RawURLEncoding.EncodedLen(len(decoded)))
	base64.RawURLEncoding.Encode(canonical, decoded)
	valid := err == nil && len(decoded) == 32 && bytes.Equal(canonical, encoded) && !allZeroBytes(decoded)
	eraseBytes(canonical)
	if !valid {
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
