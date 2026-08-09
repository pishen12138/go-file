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

// Mode identifies the network security boundary in front of the HTTP server.
type Mode string

const (
	DirectMode Mode = "direct"
	ProxyMode  Mode = "proxy"

	// ModeDirect and ModeProxy are aliases with noun-first naming.
	ModeDirect = DirectMode
	ModeProxy  = ProxyMode
)

// Config is validated again by Build because startup must not rely on callers
// preserving security invariants after parsing configuration.
type Config struct {
	Mode        Mode
	Network     string
	Address     string
	TLSCertFile string
	TLSKeyFile  string

	DatabaseDialect migrate.Dialect
	DatabaseSource  string
	MySQLCAFile     string
	IntakeRoot      string

	ExpectedOrigin    string
	TrustedProxyCIDRs []string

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
	Random      io.Reader
	Input       io.Reader
	Clock       func() time.Time
	Listen      func(network, address string) (net.Listener, error)
	LoadKeyPair func(certFile, keyFile string) (tls.Certificate, error)
	Warn        func(string)
}

// SystemDependencies returns production implementations of all capabilities.
func SystemDependencies() Dependencies {
	warningLogger := log.New(os.Stderr, "", 0)
	return Dependencies{
		Random:      rand.Reader,
		Input:       os.Stdin,
		Clock:       time.Now,
		Listen:      net.Listen,
		LoadKeyPair: tls.LoadX509KeyPair,
		Warn:        func(message string) { warningLogger.Print(message) },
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
	if nilInterface(dependencies.Random) || dependencies.Clock == nil || dependencies.Listen == nil || dependencies.LoadKeyPair == nil {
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
	if config.Mode == DirectMode {
		certificate, err := dependencies.LoadKeyPair(config.TLSCertFile, config.TLSKeyFile)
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
	origin, err := httpsecurity.NewOriginValidator(config.ExpectedOrigin)
	if err != nil {
		return nil, startupFailure("construct origin policy", err)
	}
	proxyCIDRs := config.TrustedProxyCIDRs
	if config.Mode == DirectMode {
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
	handler, err := secureapp.New(secureapp.Options{
		Auth:                  manager,
		Intake:                intakeService,
		OriginValidator:       origin,
		TrustedProxyEvaluator: proxyEvaluator,
		RequireTrustedProxy:   config.Mode == ProxyMode,
		Clock:                 dependencies.Clock,
		RequestIDRandom:       sharedRandom,
		MaxUploadBytes:        config.MaxUploadBytes,
		PublicOrigin:          config.ExpectedOrigin,
		Ready:                 ready,
	})
	if err != nil {
		return nil, startupFailure("construct secure application", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, startupFailure("validate context", err)
	}

	requests := newRequestTracker(handler)
	server := newHTTPServer(config.Address, requests)
	server.TLSConfig = tlsConfig
	if config.Mode == DirectMode {
		if err := http2.ConfigureServer(server, &http2.Server{
			MaxConcurrentStreams: maximumConnections,
			NewWriteScheduler: func() http2.WriteScheduler {
				return http2.NewPriorityWriteScheduler(nil)
			},
		}); err != nil {
			return nil, startupFailure("configure HTTP/2", err)
		}
	}
	listener, err := dependencies.Listen(config.Network, config.Address)
	if err != nil {
		if listener != nil {
			_ = listener.Close()
		}
		return nil, startupFailure("listen", err)
	}
	if nilInterface(listener) {
		return nil, startupFailure("listen", errors.New("listener is required"))
	}
	if err := ctx.Err(); err != nil {
		_ = listener.Close()
		return nil, startupFailure("validate context", err)
	}

	closeDB = false
	closeDatabaseLease = false
	closeIntake = false
	closeManager = false
	return &Runtime{
		Server:        server,
		listener:      newOnceListener(listener),
		db:            db,
		databaseLease: databaseLease,
		intake:        intakeService,
		authority:     manager,
		requests:      requests,
		direct:        config.Mode == DirectMode,
		drainTimeout:  requestDrainTimeout,
	}, nil
}

func validateConfig(config Config) error {
	if config.Mode != DirectMode && config.Mode != ProxyMode {
		return fmt.Errorf("%w: mode", ErrInvalidStartupConfig)
	}
	if config.Network != "tcp" || config.Address == "" || config.DatabaseSource == "" || config.IntakeRoot == "" || config.ExpectedOrigin == "" {
		return fmt.Errorf("%w: required network, address, database, intake, or origin field", ErrInvalidStartupConfig)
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
	if config.Mode == DirectMode {
		if config.TLSCertFile == "" || config.TLSKeyFile == "" || len(config.TrustedProxyCIDRs) != 0 {
			return fmt.Errorf("%w: direct transport", ErrInvalidStartupConfig)
		}
	} else if config.TLSCertFile != "" || config.TLSKeyFile != "" || !validProxyCIDRs(config.TrustedProxyCIDRs) {
		return fmt.Errorf("%w: proxy transport", ErrInvalidStartupConfig)
	}
	return nil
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
