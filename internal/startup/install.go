package startup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
)

func install(ctx context.Context, config Config, dependencies Dependencies, goos, username, passwordFile string) error {
	if ctx == nil {
		return startupFailure("validate context", errors.New("context is required"))
	}
	if err := ctx.Err(); err != nil {
		return startupFailure("validate context", err)
	}
	if nilInterface(dependencies.Random) || dependencies.Clock == nil {
		return startupFailure("validate dependencies", errors.New("random reader and clock are required"))
	}
	if dependencies.Clock().IsZero() {
		return startupFailure("validate dependencies", errors.New("clock must return a non-zero time"))
	}
	if err := validateConfig(config); err != nil {
		return startupFailure("validate configuration", err)
	}
	if goos != "linux" {
		return startupFailure("validate platform", ErrUnsupportedPlatform)
	}
	if len(config.BootstrapSecret) != 0 {
		return startupFailure("validate bootstrap policy", ErrBootstrapForbidden)
	}
	if err := preflightInstallEnvironment(ctx, config, dependencies); err != nil {
		return err
	}

	db, err := OpenDatabase(ctx, config.DatabaseDialect, config.DatabaseSource, config.MySQLCAFile)
	if err != nil {
		return startupFailure("open database", err)
	}
	defer db.Close()
	lease, err := acquireDatabaseLease(ctx, db, config.DatabaseDialect, config.DatabaseSource)
	if err != nil {
		return startupFailure("acquire exclusive database lease", err)
	}
	defer lease.Close()

	preflight, err := inspectMigrationPreflight(ctx, db, config.DatabaseDialect)
	if err != nil {
		return startupFailure("authenticate database before migration", err)
	}
	var authorityPhase *authn.Maintenance
	installedBeforeMigration := false
	if !preflight.pristine {
		installedBeforeMigration, err = inspectInstallation(ctx, db)
		if err != nil {
			return startupFailure("inspect pre-migration installation state", err)
		}
		authorityPhase, err = authn.NewMaintenance(authn.MaintenanceOptions{
			DB: db, Dialect: config.DatabaseDialect, Clock: dependencies.Clock, Keys: config.Keys, ShareHMACKey: config.ShareHMACKey,
			SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
		})
		if err != nil {
			return startupFailure("construct pre-migration audit verifier", err)
		}
		defer authorityPhase.Close()
		if err := authorityPhase.VerifyRestoreComplete(ctx); err != nil {
			return startupFailure("verify pre-migration audit chain", err)
		}
		if installedBeforeMigration {
			return startupFailure("inspect installation state", authn.ErrAlreadyInstalled)
		}
	}
	username, passwordValue, err := installCredentials(dependencies, username, passwordFile)
	if err != nil {
		return startupFailure("read installation credentials", err)
	}
	defer eraseBytes(passwordValue)
	if err := ApplyMigrations(ctx, db, config.DatabaseDialect); err != nil {
		return startupFailure("apply checked migrations", err)
	}
	if config.DatabaseDialect == migrate.MySQL {
		compatibility, err := migrate.InspectMySQLCompatibility(ctx, db)
		if err != nil {
			return startupFailure("classify MySQL compatibility", err)
		}
		if notice := compatibility.Notice(); notice != "" && dependencies.Warn != nil {
			dependencies.Warn(notice)
		}
	}
	installed, err := inspectInstallation(ctx, db)
	if err != nil {
		return startupFailure("inspect installation state", err)
	}
	if installed {
		return startupFailure("inspect installation state", authn.ErrAlreadyInstalled)
	}

	sharedRandom := &synchronizedReader{reader: dependencies.Random}
	hasher, err := password.New(password.Options{Rand: sharedRandom})
	if err != nil {
		return startupFailure("construct password hasher", err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: config.DatabaseDialect, Clock: dependencies.Clock, Random: sharedRandom, PasswordHasher: hasher,
		Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
		OperatorHTTPListener: operatorHTTPListenerConfig(config),
	})
	if err != nil {
		return startupFailure("construct authentication manager", err)
	}
	defer manager.Close()
	state, err := manager.EnsureInstallState(ctx)
	if err != nil {
		return startupFailure("ensure installation state", err)
	}
	if state.InstalledAt != nil {
		return startupFailure("inspect installation state", authn.ErrAlreadyInstalled)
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
		return startupFailure("construct private intake", err)
	}
	defer intakeService.Close()
	if err := intakeService.ReconcileStartup(ctx); err != nil {
		return startupFailure("reconcile private intake", err)
	}
	if err := manager.ReconcileResources(ctx); err != nil {
		return startupFailure("reconcile committed resources", err)
	}
	if _, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{
		Username: username,
		Password: passwordValue,
		Audit: authn.AuditMetadata{
			RequestID: "gfp-install-console",
			Source:    authn.SourceCLI,
		},
	}); err != nil {
		return startupFailure("bootstrap console administrator", err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		return startupFailure("verify installed audit chain", err)
	}
	if err := manager.VerifyStorageQuota(ctx); err != nil {
		return startupFailure("verify storage quota", err)
	}
	return writeLine(dependencies.Output, "PASS installation complete")
}

func preflightInstallEnvironment(ctx context.Context, config Config, dependencies Dependencies) error {
	if config.Mode == DirectHTTPSMode || config.Mode == DirectDualMode {
		if dependencies.SecureLoadKeyPair == nil {
			return startupFailure("validate dependencies", errors.New("secure TLS loader is required"))
		}
		if _, err := dependencies.SecureLoadKeyPair(config.TLSCertFile, config.TLSKeyFile); err != nil {
			return startupFailure("load TLS key pair", err)
		}
	}
	if nilInterface(dependencies.Random) {
		return startupFailure("validate dependencies", errors.New("random reader is required"))
	}
	service, err := intake.New(
		config.IntakeRoot,
		emptyInstallStore{},
		intake.FilesystemCapacityChecker{},
		intake.AuditFunc(func(context.Context, intake.AuditEvent) error { return nil }),
		dependencies.Random,
		intake.Options{MaxFileSize: config.MaxUploadBytes},
	)
	if err != nil {
		return startupFailure("prepare private intake", err)
	}
	defer service.Close()
	if err := service.ReconcileStartup(ctx); err != nil {
		return startupFailure("verify empty private intake", err)
	}
	if err := service.CheckReady(ctx); err != nil {
		return startupFailure("verify private intake capability", err)
	}
	return nil
}

type emptyInstallStore struct{}

func (emptyInstallStore) Reserve(context.Context, intake.Reservation, intake.AuditEvent) error {
	return intake.ErrStore
}
func (emptyInstallStore) ExpectArtifact(context.Context, intake.Reservation) error {
	return intake.ErrStore
}
func (emptyInstallStore) BindArtifact(context.Context, intake.ArtifactBinding) error {
	return intake.ErrStore
}
func (emptyInstallStore) CommitWithAudit(context.Context, intake.Result, intake.AuditEvent) (int64, error) {
	return 0, intake.ErrStore
}
func (emptyInstallStore) Fail(context.Context, intake.Failure, intake.AuditEvent) error {
	return intake.ErrStore
}
func (emptyInstallStore) ListRecovery(context.Context, intake.RecoveryQuery) ([]intake.RecoveryRecord, error) {
	return nil, nil
}
func (emptyInstallStore) LookupRecovery(context.Context, string) (intake.RecoveryRecord, bool, error) {
	return intake.RecoveryRecord{}, false, nil
}
func (emptyInstallStore) ConfirmCommit(context.Context, intake.Result) error { return intake.ErrStore }
func (emptyInstallStore) RollbackRecovery(context.Context, intake.RecoveryRecord) error {
	return intake.ErrStore
}

func installCredentials(dependencies Dependencies, username, passwordFile string) (string, []byte, error) {
	if username == "" {
		if dependencies.ReadInstallConsole == nil {
			return "", nil, errors.New("console credential reader is required")
		}
		consoleUsername, passwordValue, err := dependencies.ReadInstallConsole()
		if err != nil {
			eraseBytes(passwordValue)
			return "", nil, err
		}
		username = consoleUsername
		if !validInstallUsername(username) || !validInstallPassword(passwordValue) {
			eraseBytes(passwordValue)
			return "", nil, errors.New("installation credentials are invalid")
		}
		return username, passwordValue, nil
	}
	if !validInstallUsername(username) || !canonicalAbsolutePath(passwordFile) || dependencies.ReadProtectedFile == nil {
		return "", nil, errors.New("installation credentials are invalid")
	}
	passwordValue, err := dependencies.ReadProtectedFile(passwordFile, password.MaxPasswordLength+1)
	if err != nil || !validInstallPassword(passwordValue) {
		eraseBytes(passwordValue)
		return "", nil, errors.New("installation credentials are invalid")
	}
	return username, passwordValue, nil
}

func validInstallUsername(value string) bool {
	if value == "" || len(value) > 191 || !utf8.ValidString(value) || strings.TrimSpace(value) != value {
		return false
	}
	for _, current := range value {
		if unicode.IsControl(current) {
			return false
		}
	}
	return true
}

func validInstallPassword(value []byte) bool {
	return len(value) > 0 && len(value) <= password.MaxPasswordLength && len(bytes.TrimSpace(value)) != 0 && bytes.IndexAny(value, "\r\n") < 0
}

func readConsoleLine(input *os.File, maximum int) ([]byte, error) {
	if input == nil || maximum < 1 {
		return nil, errors.New("console input is invalid")
	}
	value := make([]byte, 0, 64)
	one := make([]byte, 1)
	for len(value) <= maximum {
		count, err := input.Read(one)
		if count == 1 {
			if one[0] == '\n' {
				if len(value) > 0 && value[len(value)-1] == '\r' {
					value = value[:len(value)-1]
				}
				return value, nil
			}
			value = append(value, one[0])
		}
		if err != nil {
			if errors.Is(err, io.EOF) && len(value) > 0 {
				return value, nil
			}
			eraseBytes(value)
			return nil, errors.New("console input is invalid")
		}
	}
	eraseBytes(value)
	return nil, errors.New("console input is invalid")
}

func printPrompt(output *os.File, prompt string) error {
	if output == nil {
		return errors.New("console output is invalid")
	}
	_, err := fmt.Fprint(output, prompt)
	return err
}

func installConsoleValues(input, output *os.File, readPassword func(*os.File) ([]byte, error)) (string, []byte, error) {
	if readPassword == nil || printPrompt(output, "Administrator username: ") != nil {
		return "", nil, errors.New("console is unavailable")
	}
	username, err := readConsoleLine(input, 191)
	if err != nil || !validInstallUsername(string(username)) {
		eraseBytes(username)
		return "", nil, errors.New("installation credentials are invalid")
	}
	if printPrompt(output, "Administrator password: ") != nil {
		eraseBytes(username)
		return "", nil, errors.New("console is unavailable")
	}
	first, err := readPassword(input)
	_, _ = fmt.Fprintln(output)
	if err != nil || !validInstallPassword(first) {
		eraseBytes(username)
		eraseBytes(first)
		return "", nil, errors.New("installation credentials are invalid")
	}
	if printPrompt(output, "Confirm administrator password: ") != nil {
		eraseBytes(username)
		eraseBytes(first)
		return "", nil, errors.New("console is unavailable")
	}
	second, err := readPassword(input)
	_, _ = fmt.Fprintln(output)
	if err != nil || !bytes.Equal(first, second) {
		eraseBytes(username)
		eraseBytes(first)
		eraseBytes(second)
		return "", nil, errors.New("installation credentials are invalid")
	}
	eraseBytes(second)
	return string(username), first, nil
}

func doctor(ctx context.Context, config Config, dependencies Dependencies, goos string) error {
	if ctx == nil {
		return startupFailure("validate context", errors.New("context is required"))
	}
	if err := ctx.Err(); err != nil {
		return startupFailure("validate context", err)
	}
	if err := validateConfig(config); err != nil {
		return startupFailure("validate configuration", err)
	}
	if dependencies.Clock == nil || dependencies.Clock().IsZero() {
		return startupFailure("validate dependencies", errors.New("non-zero clock is required"))
	}
	if goos != "linux" {
		return startupFailure("validate platform", ErrUnsupportedPlatform)
	}
	if len(config.BootstrapSecret) != 0 {
		return startupFailure("validate bootstrap policy", ErrBootstrapForbidden)
	}
	for _, phase := range []string{"PASS configuration", "PASS protected inputs"} {
		if err := writeLine(dependencies.Output, phase); err != nil {
			return err
		}
	}
	if dependencies.AcquireDoctorLease == nil || dependencies.OpenDoctorDatabase == nil {
		return startupFailure("validate dependencies", errors.New("doctor database capabilities are required"))
	}
	lease, err := dependencies.AcquireDoctorLease(ctx, config)
	if err != nil {
		return startupFailure("acquire existing database lease", err)
	}
	defer lease.Close()
	db, err := dependencies.OpenDoctorDatabase(ctx, config)
	if err != nil {
		return startupFailure("open database", err)
	}
	defer db.Close()
	if err := writeLine(dependencies.Output, "PASS database connection"); err != nil {
		return err
	}
	if err := writeLine(dependencies.Output, "PASS database lease"); err != nil {
		return err
	}
	if err := migrate.VerifyDatabaseSettings(ctx, db, config.DatabaseDialect); err != nil {
		return startupFailure("verify database settings", err)
	}
	if err := writeLine(dependencies.Output, "PASS database settings"); err != nil {
		return err
	}
	if err := VerifyCurrentSchema(ctx, db, config.DatabaseDialect); err != nil {
		return startupFailure("verify current schema", err)
	}
	if err := writeLine(dependencies.Output, "PASS database schema"); err != nil {
		return err
	}
	installed, err := inspectInstallation(ctx, db)
	if err != nil || !installed {
		if err == nil {
			err = ErrUnsafeInstallState
		}
		return startupFailure("inspect installation state", err)
	}
	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: config.DatabaseDialect, Clock: dependencies.Clock, Keys: config.Keys, ShareHMACKey: config.ShareHMACKey,
		SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		return startupFailure("construct authority verifier", err)
	}
	defer maintenance.Close()
	if err := maintenance.VerifyRestoreComplete(ctx); err != nil {
		return startupFailure("verify authority and audit state", err)
	}
	return writeLine(dependencies.Output, "PASS authority state")
}
