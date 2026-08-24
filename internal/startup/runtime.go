package startup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/secureapp"

	"golang.org/x/net/http2"
)

// Mode identifies the listener transport selected for this deployment.
type Mode string

const (
	DirectHTTPMode   Mode = "direct-http"
	DirectHTTPSMode  Mode = "direct-https"
	DirectDualMode   Mode = "direct-dual"
	TrustedProxyMode Mode = "trusted-proxy"

	// Internal aliases retain source compatibility; configuration accepts only
	// the explicit values above.
	DirectMode = DirectHTTPSMode
	ProxyMode  = TrustedProxyMode
)

type HTTPAccess string

const (
	HTTPAccessDisabled HTTPAccess = "disabled"
	HTTPAccessFull     HTTPAccess = "full"
)

// Config is validated again by Build because startup must not rely on callers
// preserving security invariants after parsing configuration.
type Config struct {
	Mode         Mode
	Network      string
	Address      string
	HTTPAddress  string
	HTTPSAddress string
	TLSCertFile  string
	TLSKeyFile   string

	DatabaseDialect migrate.Dialect
	DatabaseSource  string
	MySQLCAFile     string
	IntakeRoot      string

	HostPolicy               httpsecurity.HostPolicyMode
	AllowedHosts             []string
	TrustedProxyCIDRs        []string
	HTTPAccess               HTTPAccess
	InsecureHTTPAcknowledged bool

	Keys            authn.KeySet
	ShareHMACKey    []byte
	BootstrapSecret []byte
	MaxUploadBytes  int64
	SessionIdle     time.Duration
	SessionAbsolute time.Duration
}

// Dependencies are the process capabilities used at startup. Random is
// serialized by Build before it is shared with independently concurrent
// consumers.
type Dependencies struct {
	Random            io.Reader
	Output            io.Writer
	Version           string
	Clock             func() time.Time
	Listen            func(network, address string) (net.Listener, error)
	SecureLoadKeyPair func(certFile, keyFile string) (tls.Certificate, error)
	Warn              func(string)

	LoadConfigFile       func(string) (Config, error)
	InitializeConfigFile func(string) error
	ReadProtectedFile    func(string, int64) ([]byte, error)
	ReadInstallConsole   func() (string, []byte, error)
	ReadHiddenPassword   func() ([]byte, error)
	AcquireDoctorLease   func(context.Context, Config) (io.Closer, error)
	OpenDoctorDatabase   func(context.Context, Config) (*sql.DB, error)
}

// SystemDependencies returns production implementations of all capabilities.
func SystemDependencies() Dependencies {
	warningLogger := log.New(os.Stderr, "", 0)
	return Dependencies{
		Random:               rand.Reader,
		Output:               os.Stdout,
		Clock:                time.Now,
		Listen:               net.Listen,
		SecureLoadKeyPair:    secureLoadKeyPair,
		Warn:                 func(message string) { warningLogger.Print(message) },
		LoadConfigFile:       LoadConfigFile,
		InitializeConfigFile: InitializeConfigFile,
		ReadProtectedFile:    readSecretFile,
		ReadInstallConsole:   readInstallConsole,
		ReadHiddenPassword:   func() ([]byte, error) { return readHiddenPassword(os.Stdin) },
		AcquireDoctorLease:   acquireDoctorDatabaseLease,
		OpenDoctorDatabase:   openDoctorDatabase,
	}
}

var (
	ErrInvalidStartupConfig = errors.New("startup: invalid configuration")
	ErrUnsupportedPlatform  = errors.New("startup: unsupported production platform")
	ErrUnsafeInstallState   = errors.New("startup: unsafe installation state")
	ErrBootstrapRequired    = errors.New("startup: bootstrap secret is required")
	ErrBootstrapForbidden   = errors.New("startup: bootstrap secret is forbidden")
)

// StartupError identifies a stable, non-secret startup stage. The underlying
// error remains available to errors.Is/errors.As but is not rendered.
type StartupError struct {
	Stage string
	cause error
}

func (err *StartupError) Error() string { return fmt.Sprintf("startup: %s failed", err.Stage) }

func (err *StartupError) Unwrap() error { return err.cause }

type synchronizedReader struct {
	mu     sync.Mutex
	reader io.Reader
}

func (reader *synchronizedReader) Read(destination []byte) (int, error) {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	return reader.reader.Read(destination)
}

// Build applies every startup safety gate before acquiring the listener.
func Build(ctx context.Context, config Config, dependencies Dependencies) (*Runtime, error) {
	return build(ctx, config, dependencies, runtime.GOOS)
}

func build(ctx context.Context, config Config, dependencies Dependencies, goos string) (*Runtime, error) {
	if ctx == nil {
		return nil, startupFailure("validate context", errors.New("context is required"))
	}
	if err := ctx.Err(); err != nil {
		return nil, startupFailure("validate context", err)
	}
	if nilInterface(dependencies.Random) || dependencies.Clock == nil || dependencies.Listen == nil ||
		(config.Mode == DirectHTTPSMode || config.Mode == DirectDualMode) && dependencies.SecureLoadKeyPair == nil {
		return nil, startupFailure("validate dependencies", errors.New("all dependencies are required"))
	}
	if dependencies.Clock().IsZero() {
		return nil, startupFailure("validate dependencies", errors.New("clock must return a non-zero time"))
	}
	if err := validateConfig(config); err != nil {
		return nil, startupFailure("validate configuration", err)
	}
	if goos != "linux" {
		return nil, startupFailure("validate platform", ErrUnsupportedPlatform)
	}

	var tlsConfig *tls.Config
	if config.Mode == DirectHTTPSMode || config.Mode == DirectDualMode {
		certificate, err := dependencies.SecureLoadKeyPair(config.TLSCertFile, config.TLSKeyFile)
		if err != nil {
			return nil, startupFailure("load TLS key pair", err)
		}
		tlsConfig = &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{certificate},
		}
	}

	db, err := OpenDatabase(ctx, config.DatabaseDialect, config.DatabaseSource, config.MySQLCAFile)
	if err != nil {
		return nil, startupFailure("open database", err)
	}
	closeDB := true
	defer func() {
		if closeDB {
			_ = db.Close()
		}
	}()
	databaseLease, err := acquireDatabaseLease(ctx, db, config.DatabaseDialect, config.DatabaseSource)
	if err != nil {
		return nil, startupFailure("acquire exclusive database lease", err)
	}
	closeDatabaseLease := true
	defer func() {
		if closeDatabaseLease {
			_ = databaseLease.Close()
		}
	}()

	preflight, err := inspectMigrationPreflight(ctx, db, config.DatabaseDialect)
	if err != nil {
		return nil, startupFailure("authenticate database before migration", err)
	}
	var authorityPhase *authn.Maintenance
	if preflight.pristine {
		if len(config.BootstrapSecret) != 32 {
			return nil, startupFailure("validate bootstrap policy", ErrBootstrapRequired)
		}
	} else {
		installed, err := inspectInstallation(ctx, db)
		if err != nil {
			return nil, startupFailure("inspect pre-migration installation state", err)
		}
		if installed && len(config.BootstrapSecret) != 0 {
			return nil, startupFailure("validate bootstrap policy", ErrBootstrapForbidden)
		}
		if !installed && len(config.BootstrapSecret) != 32 {
			return nil, startupFailure("validate bootstrap policy", ErrBootstrapRequired)
		}
		if !preflight.current || !installed {
			authorityPhase, err = authn.NewMaintenance(authn.MaintenanceOptions{
				DB: db, Dialect: config.DatabaseDialect, Clock: dependencies.Clock, Keys: config.Keys, ShareHMACKey: config.ShareHMACKey,
				SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
			})
			if err != nil {
				return nil, startupFailure("construct pre-migration audit verifier", err)
			}
			defer authorityPhase.Close()
			if err := authorityPhase.VerifyRestoreComplete(ctx); err != nil {
				return nil, startupFailure("verify pre-migration audit chain", err)
			}
		}
	}

	if err := ApplyMigrations(ctx, db, config.DatabaseDialect); err != nil {
		return nil, startupFailure("apply checked migrations", err)
	}
	if config.DatabaseDialect == migrate.MySQL {
		compatibility, err := migrate.InspectMySQLCompatibility(ctx, db)
		if err != nil {
			return nil, startupFailure("classify MySQL compatibility", err)
		}
		if notice := compatibility.Notice(); notice != "" && dependencies.Warn != nil {
			dependencies.Warn(notice)
		}
	}
	installed, err := inspectInstallation(ctx, db)
	if err != nil {
		return nil, startupFailure("inspect installation state", err)
	}
	if installed {
		if len(config.BootstrapSecret) != 0 {
			return nil, startupFailure("validate bootstrap policy", ErrBootstrapForbidden)
		}
		if authorityPhase != nil {
			if err := authorityPhase.ReconcileLegacyResources(ctx); err != nil {
				return nil, startupFailure("reconcile authenticated projections", err)
			}
		}
	} else if len(config.BootstrapSecret) != 32 {
		return nil, startupFailure("validate bootstrap policy", ErrBootstrapRequired)
	}

	sharedRandom := &synchronizedReader{reader: dependencies.Random}
	hasher, err := password.New(password.Options{Rand: sharedRandom})
	if err != nil {
		return nil, startupFailure("construct password hasher", err)
	}
	bootstrapSecret := append([]byte(nil), config.BootstrapSecret...)
	var denialSink func(authn.AuthenticationDenialRequest)
	if dependencies.Warn != nil {
		denialSink = func(event authn.AuthenticationDenialRequest) {
			dependencies.Warn(fmt.Sprintf("authentication denial method=%s reason=%s source=%s request_id=%s", event.Method, event.Reason, event.Audit.Source, event.Audit.RequestID))
		}
	}
	manager, err := authn.New(authn.Options{
		DB:                       db,
		Dialect:                  config.DatabaseDialect,
		Clock:                    dependencies.Clock,
		Random:                   sharedRandom,
		PasswordHasher:           hasher,
		Keys:                     config.Keys,
		ShareHMACKey:             config.ShareHMACKey,
		BootstrapSecret:          bootstrapSecret,
		AuthenticationDenialSink: denialSink,
		SessionIdle:              config.SessionIdle,
		SessionAbsolute:          config.SessionAbsolute,
		OperatorHTTPListener:     operatorHTTPListenerConfig(config),
	})
	eraseBytes(bootstrapSecret)
	if err != nil {
		return nil, startupFailure("construct authentication manager", err)
	}
	closeManager := true
	defer func() {
		if closeManager {
			_ = manager.Close()
		}
	}()
	if !installed {
		if _, err := manager.EnsureInstallState(ctx); err != nil {
			return nil, startupFailure("ensure installation state", err)
		}
	}
	httpDesiredState := authn.HTTPListenerDisabled
	if config.Mode == DirectDualMode && installed {
		state, err := manager.EnsureHTTPListenerControl(ctx)
		if err != nil {
			return nil, startupFailure("ensure HTTP listener control", err)
		}
		httpDesiredState = state.DesiredState
	}

	intakeService, err := intake.New(
		config.IntakeRoot,
		manager.IntakeStore(),
		intake.FilesystemCapacityChecker{},
		manager.IntakeAudit(),
		sharedRandom,
		intake.Options{MaxFileSize: config.MaxUploadBytes},
	)
	if err != nil {
		return nil, startupFailure("construct private intake", err)
	}
	closeIntake := true
	defer func() {
		if closeIntake {
			_ = intakeService.Close()
		}
	}()
	if err := intakeService.ReconcileStartup(ctx); err != nil {
		return nil, startupFailure("reconcile private intake", err)
	}
	if err := manager.ReconcileResources(ctx); err != nil {
		return nil, startupFailure("reconcile committed resources", err)
	}
	hostPolicy, err := httpsecurity.NewHostPolicy(config.HostPolicy, config.AllowedHosts)
	if err != nil {
		return nil, startupFailure("construct host policy", err)
	}
	proxyCIDRs := config.TrustedProxyCIDRs
	if config.Mode != TrustedProxyMode {
		proxyCIDRs = nil
	}
	proxyEvaluator, err := httpsecurity.NewTrustedProxyEvaluator(proxyCIDRs)
	if err != nil {
		return nil, startupFailure("construct proxy policy", err)
	}
	ready := func(requestContext context.Context) error {
		checkContext, cancel := context.WithTimeout(requestContext, 3*time.Second)
		defer cancel()
		if err := db.PingContext(checkContext); err != nil {
			return err
		}
		return intakeService.CheckReady(checkContext)
	}
	var httpListener *dynamicHTTPListener
	if config.Mode == DirectDualMode {
		httpListener = newDynamicHTTPListener(config.Network, config.HTTPAddress, dependencies.Listen)
	}
	applicationOptions := secureapp.Options{
		Auth:                  manager,
		Intake:                intakeService,
		HostPolicy:            hostPolicy,
		TrustedProxyEvaluator: proxyEvaluator,
		RequireTrustedProxy:   config.Mode == TrustedProxyMode,
		Clock:                 dependencies.Clock,
		RequestIDRandom:       sharedRandom,
		MaxUploadBytes:        config.MaxUploadBytes,
		HTTPAccessFull:        config.HTTPAccess == HTTPAccessFull,
		HSTSEnabled:           hstsEnabled(config),
		Ready:                 ready,
	}
	if httpListener != nil {
		applicationOptions.HTTPListenerControl = httpListener
	}
	handler, err := secureapp.New(applicationOptions)
	if err != nil {
		return nil, startupFailure("construct secure application", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, startupFailure("validate context", err)
	}

	requests := newRequestTracker(handler)
	if httpListener != nil {
		httpListener.setServerFactory(func() *http.Server {
			return newHTTPServer(config.HTTPAddress, requests)
		})
	}
	serverFor := func(address string, serveTLS bool) (*http.Server, error) {
		server := newHTTPServer(address, requests)
		if !serveTLS {
			return server, nil
		}
		server.TLSConfig = tlsConfig.Clone()
		if err := http2.ConfigureServer(server, &http2.Server{
			MaxConcurrentStreams: maximumConnections,
			NewWriteScheduler: func() http2.WriteScheduler {
				return http2.NewPriorityWriteScheduler(nil)
			},
		}); err != nil {
			return nil, err
		}
		return server, nil
	}
	type endpointSpec struct {
		address  string
		serveTLS bool
	}
	specs := []endpointSpec{{address: config.Address, serveTLS: config.Mode == DirectHTTPSMode}}
	if config.Mode == DirectDualMode {
		specs = []endpointSpec{{address: config.HTTPSAddress, serveTLS: true}}
	}
	endpoints := make([]runtimeServer, len(specs))
	for index, spec := range specs {
		server, serverErr := serverFor(spec.address, spec.serveTLS)
		if serverErr != nil {
			return nil, startupFailure("configure HTTP/2", serverErr)
		}
		endpoints[index] = runtimeServer{server: server, serveTLS: spec.serveTLS}
	}
	for index, spec := range specs {
		listener, listenErr := dependencies.Listen(config.Network, spec.address)
		if listenErr != nil {
			if listener != nil {
				_ = listener.Close()
			}
			for prior := 0; prior < index; prior++ {
				_ = endpoints[prior].listener.Close()
			}
			return nil, startupFailure("listen", listenErr)
		}
		if nilInterface(listener) {
			for prior := 0; prior < index; prior++ {
				_ = endpoints[prior].listener.Close()
			}
			return nil, startupFailure("listen", errors.New("listener is required"))
		}
		endpoints[index].listener = newOnceListener(listener)
		if err := ctx.Err(); err != nil {
			for bound := 0; bound <= index; bound++ {
				_ = endpoints[bound].listener.Close()
			}
			return nil, startupFailure("validate context", err)
		}
	}
	if httpListener != nil && httpDesiredState == authn.HTTPListenerEnabled {
		transition, prepareErr := httpListener.Prepare(ctx, authn.HTTPListenerEnabled)
		if prepareErr != nil {
			for index := range endpoints {
				_ = endpoints[index].listener.Close()
			}
			return nil, startupFailure("listen", prepareErr)
		}
		if commitErr := transition.Commit(); commitErr != nil {
			transition.Abort()
			for index := range endpoints {
				_ = endpoints[index].listener.Close()
			}
			return nil, startupFailure("prepare HTTP listener", commitErr)
		}
	}

	server := endpoints[0].server
	var httpServer, httpsServer *http.Server
	for _, endpoint := range endpoints {
		if endpoint.serveTLS {
			httpsServer = endpoint.server
		} else {
			httpServer = endpoint.server
		}
	}
	if config.Mode == DirectDualMode {
		server = httpsServer
	}
	closeDB = false
	closeDatabaseLease = false
	closeIntake = false
	closeManager = false
	return &Runtime{
		Server:        server,
		HTTPServer:    httpServer,
		HTTPSServer:   httpsServer,
		endpoints:     endpoints,
		listener:      endpoints[0].listener,
		db:            db,
		databaseLease: databaseLease,
		intake:        intakeService,
		authority:     manager,
		requests:      requests,
		httpListener:  httpListener,
		serveTLS:      endpoints[0].serveTLS,
		drainTimeout:  requestDrainTimeout,
	}, nil
}

func operatorHTTPListenerConfig(config Config) *authn.OperatorHTTPListenerConfig {
	if config.Mode != DirectDualMode {
		return nil
	}
	return &authn.OperatorHTTPListenerConfig{Network: config.Network, Address: config.HTTPAddress}
}

func validateConfig(config Config) error {
	if config.Mode != DirectHTTPMode && config.Mode != DirectHTTPSMode && config.Mode != DirectDualMode && config.Mode != TrustedProxyMode {
		return fmt.Errorf("%w: mode", ErrInvalidStartupConfig)
	}
	if config.Network != "tcp" || config.DatabaseSource == "" || config.IntakeRoot == "" {
		return fmt.Errorf("%w: required network, address, database, or intake field", ErrInvalidStartupConfig)
	}
	if config.DatabaseDialect != migrate.SQLite && config.DatabaseDialect != migrate.MySQL {
		return fmt.Errorf("%w: database dialect", ErrInvalidStartupConfig)
	}
	if config.MaxUploadBytes < 1 || config.MaxUploadBytes > intake.HardMaxFileSize {
		return fmt.Errorf("%w: maximum upload size", ErrInvalidStartupConfig)
	}
	if config.SessionIdle < time.Second || config.SessionIdle > authn.SessionIdleLifetime || config.SessionAbsolute < time.Second || config.SessionAbsolute > authn.SessionAbsoluteLifetime || config.SessionIdle > config.SessionAbsolute {
		return fmt.Errorf("%w: session lifetimes", ErrInvalidStartupConfig)
	}
	if len(config.ShareHMACKey) != 32 || allZeroBytes(config.ShareHMACKey) {
		return fmt.Errorf("%w: share HMAC key", ErrInvalidStartupConfig)
	}
	for _, material := range [][]byte{
		config.Keys.Sessions.Material,
		config.Keys.Tokens.Material,
		config.Keys.Audit.Material,
		config.Keys.CSRF.Material,
		config.BootstrapSecret,
	} {
		if bytes.Equal(config.ShareHMACKey, material) {
			return fmt.Errorf("%w: share HMAC key must be dedicated", ErrInvalidStartupConfig)
		}
	}
	if config.DatabaseDialect == migrate.MySQL {
		if !filepath.IsAbs(config.MySQLCAFile) {
			return fmt.Errorf("%w: MySQL CA file", ErrInvalidStartupConfig)
		}
	} else if config.MySQLCAFile != "" {
		return fmt.Errorf("%w: SQLite with MySQL CA file", ErrInvalidStartupConfig)
	}
	if _, err := httpsecurity.NewHostPolicy(config.HostPolicy, config.AllowedHosts); err != nil {
		return fmt.Errorf("%w: host policy", ErrInvalidStartupConfig)
	}
	switch config.Mode {
	case DirectHTTPMode:
		if config.Address == "" || config.HTTPAddress != "" || config.HTTPSAddress != "" || config.TLSCertFile != "" || config.TLSKeyFile != "" || len(config.TrustedProxyCIDRs) != 0 || config.HTTPAccess != HTTPAccessFull || !config.InsecureHTTPAcknowledged {
			return fmt.Errorf("%w: direct HTTP transport", ErrInvalidStartupConfig)
		}
	case DirectHTTPSMode:
		if config.Address == "" || config.HTTPAddress != "" || config.HTTPSAddress != "" || !filepath.IsAbs(config.TLSCertFile) || !filepath.IsAbs(config.TLSKeyFile) || len(config.TrustedProxyCIDRs) != 0 || config.HTTPAccess != HTTPAccessDisabled || config.InsecureHTTPAcknowledged {
			return fmt.Errorf("%w: direct HTTPS transport", ErrInvalidStartupConfig)
		}
	case DirectDualMode:
		if config.Address != "" || !validDualListenAddresses(config.HTTPAddress, config.HTTPSAddress) || !filepath.IsAbs(config.TLSCertFile) || !filepath.IsAbs(config.TLSKeyFile) || len(config.TrustedProxyCIDRs) != 0 || config.HTTPAccess != HTTPAccessFull || !config.InsecureHTTPAcknowledged {
			return fmt.Errorf("%w: direct dual transport", ErrInvalidStartupConfig)
		}
	case TrustedProxyMode:
		validAccess := config.HTTPAccess == HTTPAccessDisabled || config.HTTPAccess == HTTPAccessFull
		acknowledgementMatches := config.InsecureHTTPAcknowledged == (config.HTTPAccess == HTTPAccessFull)
		if config.Address == "" || config.HTTPAddress != "" || config.HTTPSAddress != "" || config.TLSCertFile != "" || config.TLSKeyFile != "" || !validProxyCIDRs(config.TrustedProxyCIDRs) || !validAccess || !acknowledgementMatches {
			return fmt.Errorf("%w: trusted proxy transport", ErrInvalidStartupConfig)
		}
	}
	return nil
}

func hstsEnabled(config Config) bool {
	return config.Mode == DirectHTTPSMode || config.Mode == TrustedProxyMode && config.HTTPAccess == HTTPAccessDisabled
}

func inspectInstallation(ctx context.Context, db *sql.DB) (bool, error) {
	var installedAt sql.NullInt64
	var globalEpoch int64
	err := db.QueryRowContext(ctx, `SELECT installed_at, global_epoch FROM m1_install_state WHERE id = 1`).Scan(&installedAt, &globalEpoch)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, ErrUnsafeInstallState
	}
	if installedAt.Valid {
		return true, nil
	}
	if err == nil && globalEpoch != 0 {
		return false, ErrUnsafeInstallState
	}

	for _, table := range []string{
		"m1_users",
		"m1_sessions",
		"m1_api_tokens",
		"m1_upload_intakes",
		"m1_quota_reservations",
	} {
		var count int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil || count != 0 {
			return false, ErrUnsafeInstallState
		}
	}
	return false, nil
}

func startupFailure(stage string, cause error) error {
	return &StartupError{Stage: stage, cause: cause}
}

func eraseBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

func nilInterface(value interface{}) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}
