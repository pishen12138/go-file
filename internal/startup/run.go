package startup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"runtime"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
)

// Run parses configuration, constructs the complete application before
// listening, and owns runtime cleanup. Returned errors expose only a stable
// startup stage through Error while retaining their cause for local tests.
func Run(ctx context.Context, args, environ []string, dependencies Dependencies) error {
	return run(ctx, args, environ, dependencies, runtime.GOOS)
}

func run(ctx context.Context, args, environ []string, dependencies Dependencies, goos string) error {
	parsed, err := parseCommand(args)
	if err != nil {
		return err
	}
	switch parsed.kind {
	case commandHelp:
		if nilInterface(dependencies.Output) {
			return startupFailure("validate output", errors.New("output is required"))
		}
		if _, err := io.WriteString(dependencies.Output, helpText); err != nil {
			return startupFailure("write command output", err)
		}
		return nil
	case commandVersion:
		if dependencies.Version == "" {
			return startupFailure("validate version", errors.New("version is required"))
		}
		return writeLine(dependencies.Output, dependencies.Version)
	case commandConfigInit:
		if err := rejectFileConfigEnvironment(environ); err != nil {
			return err
		}
		if dependencies.InitializeConfigFile == nil {
			return startupFailure("validate dependencies", errors.New("configuration initializer is required"))
		}
		if err := dependencies.InitializeConfigFile(parsed.configPath); err != nil {
			return startupFailure("initialize configuration", err)
		}
		return writeLine(dependencies.Output, "PASS configuration initialized")
	}

	var config Config
	if parsed.kind == commandQuickHTTP || parsed.kind == commandQuickRestore {
		if err := rejectFileConfigEnvironment(environ); err != nil {
			return err
		}
		if goos != "linux" {
			return ErrUnsupportedPlatform
		}
		if parsed.kind == commandQuickRestore {
			config, err := loadQuickConfig(parsed.operand, false)
			if err != nil {
				return err
			}
			defer config.EraseSecrets()
			if err := writeLine(dependencies.Output, "Restoring: old credentials and links will be revoked. Enter a new administrator password:"); err != nil {
				return err
			}
			return runRestoreRebind(ctx, config, dependencies, goos, parsed.adminUsername, "")
		}
		config, err = quickConfig(parsed.operand)
		if err == nil && dependencies.Warn != nil {
			dependencies.Warn("Quick HTTP: passwords and files travel in plaintext. Restrict access to a trusted LAN. For first setup read secrets/setup.key in the data directory.")
		}
	} else if parsed.configPath != "" {
		if err := rejectFileConfigEnvironment(environ); err != nil {
			return err
		}
		if dependencies.LoadConfigFile == nil {
			return startupFailure("validate dependencies", errors.New("configuration loader is required"))
		}
		config, err = dependencies.LoadConfigFile(parsed.configPath)
	} else {
		config, err = ParseConfig(nil, environ)
	}
	if err != nil {
		return err
	}
	defer config.EraseSecrets()

	switch parsed.kind {
	case commandConfigValidate:
		return writeConfigSummary(dependencies.Output, config)
	case commandDoctor:
		return doctor(ctx, config, dependencies, goos)
	case commandInstall:
		return install(ctx, config, dependencies, goos, parsed.adminUsername, parsed.passwordFile)
	case commandRestoreRebind:
		return runRestoreRebind(ctx, config, dependencies, goos, parsed.operand, parsed.passwordFile)
	case commandLegacySeal:
		return runLegacySeal(ctx, config, dependencies, goos, parsed.operand, parsed.passwordFile)
	case commandResourceInspect:
		return runResourceAuthorityTransition(ctx, config, dependencies, goos, "")
	case commandResourceTransition:
		return runResourceAuthorityTransition(ctx, config, dependencies, goos, parsed.operand)
	case commandLegacyTokenInspect:
		return runLegacyTokenAuthorityTransition(ctx, config, dependencies, goos, "")
	case commandLegacyTokenTransition:
		return runLegacyTokenAuthorityTransition(ctx, config, dependencies, goos, parsed.operand)
	case commandContentAuthorityInspect:
		return runContentAuthorityTransition(ctx, config, dependencies, goos, "")
	case commandContentAuthorityTransition:
		return runContentAuthorityTransition(ctx, config, dependencies, goos, parsed.operand)
	case commandShareAuthorityInspect:
		return runShareAuthorityTransition(ctx, config, dependencies, goos, "")
	case commandShareAuthorityTransition:
		return runShareAuthorityTransition(ctx, config, dependencies, goos, parsed.operand)
	case commandServe, commandQuickHTTP:
	default:
		return invalidConfig("command")
	}

	runtime, err := build(ctx, config, dependencies, goos)
	if err != nil {
		return err
	}
	defer runtime.Close()

	if err := runtime.Serve(ctx); err != nil {
		return startupFailure("serve", err)
	}
	return nil
}

func runContentAuthorityTransition(ctx context.Context, config Config, dependencies Dependencies, goos, expectedDigest string) error {
	if ctx == nil {
		return startupFailure("validate context", errors.New("context is required"))
	}
	if err := ctx.Err(); err != nil {
		return startupFailure("validate context", err)
	}
	if dependencies.Clock == nil || expectedDigest == "" && nilInterface(dependencies.Output) {
		return startupFailure("validate dependencies", errors.New("clock and inspect output are required"))
	}
	if dependencies.Clock().IsZero() {
		return startupFailure("validate dependencies", errors.New("clock must return a non-zero time"))
	}
	if expectedDigest != "" && !canonicalAuthorityDigest(expectedDigest) {
		return startupFailure("validate content authority confirmation", authn.ErrInvalidInput)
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
		return startupFailure("construct maintenance coordinator", err)
	}
	defer maintenance.Close()
	operation := maintenance.ContentAuthorityTransitionOperation(expectedDigest)
	if expectedDigest == "" {
		digest, err := migrate.InspectContentAuthorityTransition(ctx, db, config.DatabaseDialect, operation)
		if err != nil {
			return startupFailure("inspect content authority inventory", err)
		}
		if _, err := fmt.Fprintln(dependencies.Output, digest); err != nil {
			return startupFailure("write content authority inventory digest", err)
		}
		return nil
	}
	if err := migrate.ApplyContentAuthorityTransition(ctx, db, config.DatabaseDialect, operation); err != nil {
		return startupFailure("transition content authority", err)
	}
	if err := ApplyMigrations(ctx, db, config.DatabaseDialect); err != nil {
		if !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) || migrate.VerifyCatalogPrefixSchema(ctx, db, config.DatabaseDialect, 9) != nil {
			return startupFailure("verify transitioned schema", err)
		}
	}
	return nil
}

func runShareAuthorityTransition(ctx context.Context, config Config, dependencies Dependencies, goos, expectedDigest string) error {
	if ctx == nil {
		return startupFailure("validate context", errors.New("context is required"))
	}
	if err := ctx.Err(); err != nil {
		return startupFailure("validate context", err)
	}
	if dependencies.Clock == nil || expectedDigest == "" && nilInterface(dependencies.Output) {
		return startupFailure("validate dependencies", errors.New("clock and inspect output are required"))
	}
	if dependencies.Clock().IsZero() {
		return startupFailure("validate dependencies", errors.New("clock must return a non-zero time"))
	}
	if expectedDigest != "" && !canonicalAuthorityDigest(expectedDigest) {
		return startupFailure("validate share authority confirmation", authn.ErrInvalidInput)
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
		return startupFailure("construct maintenance coordinator", err)
	}
	defer maintenance.Close()
	operation := maintenance.ShareAuthorityTransitionOperation(expectedDigest)
	if expectedDigest == "" {
		digest, err := migrate.InspectShareAuthorityTransition(ctx, db, config.DatabaseDialect, operation)
		if err != nil {
			return startupFailure("inspect share authority inventory", err)
		}
		if _, err := fmt.Fprintln(dependencies.Output, digest); err != nil {
			return startupFailure("write share authority inventory digest", err)
		}
		return nil
	}
	if err := migrate.ApplyShareAuthorityTransition(ctx, db, config.DatabaseDialect, operation); err != nil {
		return startupFailure("transition share authority", err)
	}
	if err := ApplyMigrations(ctx, db, config.DatabaseDialect); err != nil {
		return startupFailure("verify transitioned schema", err)
	}
	return nil
}

func runLegacyTokenAuthorityTransition(ctx context.Context, config Config, dependencies Dependencies, goos, expectedDigest string) error {
	if ctx == nil {
		return startupFailure("validate context", errors.New("context is required"))
	}
	if err := ctx.Err(); err != nil {
		return startupFailure("validate context", err)
	}
	if dependencies.Clock == nil || expectedDigest == "" && nilInterface(dependencies.Output) {
		return startupFailure("validate dependencies", errors.New("clock and inspect output are required"))
	}
	if dependencies.Clock().IsZero() {
		return startupFailure("validate dependencies", errors.New("clock must return a non-zero time"))
	}
	if expectedDigest != "" && !canonicalAuthorityDigest(expectedDigest) {
		return startupFailure("validate legacy token authority confirmation", authn.ErrInvalidInput)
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
		return startupFailure("construct maintenance coordinator", err)
	}
	defer maintenance.Close()
	operation := maintenance.LegacyTokenAuthorityTransitionOperation(expectedDigest)
	if expectedDigest != "" {
		maintenanceOperation := operation
		operation = func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
			digest, err := maintenanceOperation(ctx, tx, seal)
			if err == nil && !seal && digest != expectedDigest {
				return digest, authn.ErrInvalidInput
			}
			return digest, err
		}
	}
	if expectedDigest == "" {
		digest, err := migrate.InspectLegacyTokenAuthorityTransition(ctx, db, config.DatabaseDialect, operation)
		if err != nil {
			return startupFailure("inspect legacy token authority inventory", err)
		}
		if _, err := fmt.Fprintln(dependencies.Output, digest); err != nil {
			return startupFailure("write legacy token authority inventory digest", err)
		}
		return nil
	}
	if err := migrate.ApplyLegacyTokenAuthorityTransition(ctx, db, config.DatabaseDialect, operation); err != nil {
		return startupFailure("transition legacy token authority", err)
	}
	if err := ApplyMigrations(ctx, db, config.DatabaseDialect); err != nil {
		if !errors.Is(err, migrate.ErrContentAuthorityTransitionRequired) || migrate.VerifyCatalogPrefixSchema(ctx, db, config.DatabaseDialect, 7) != nil {
			return startupFailure("verify transitioned schema", err)
		}
	}
	return nil
}

func canonicalAuthorityDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for index := range value {
		if value[index] < '0' || value[index] > '9' && value[index] < 'a' || value[index] > 'f' {
			return false
		}
	}
	return true
}

func runResourceAuthorityTransition(ctx context.Context, config Config, dependencies Dependencies, goos, expectedDigest string) error {
	if ctx == nil {
		return startupFailure("validate context", errors.New("context is required"))
	}
	if err := ctx.Err(); err != nil {
		return startupFailure("validate context", err)
	}
	if dependencies.Clock == nil || expectedDigest == "" && nilInterface(dependencies.Output) {
		return startupFailure("validate dependencies", errors.New("clock and inspect output are required"))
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
		return startupFailure("construct maintenance coordinator", err)
	}
	defer maintenance.Close()
	operation, err := maintenance.ResourceAuthorityTransitionOperation(expectedDigest)
	if err != nil {
		return startupFailure("validate Resource authority confirmation", err)
	}
	if expectedDigest == "" {
		digest, err := migrate.InspectResourceAuthorityTransition(ctx, db, config.DatabaseDialect, operation)
		if err != nil {
			return startupFailure("inspect Resource authority inventory", err)
		}
		if _, err := fmt.Fprintln(dependencies.Output, digest); err != nil {
			return startupFailure("write Resource authority inventory digest", err)
		}
		return nil
	}
	if err := migrate.ApplyResourceAuthorityTransition(ctx, db, config.DatabaseDialect, operation); err != nil {
		return startupFailure("transition Resource authority", err)
	}
	if err := ApplyMigrations(ctx, db, config.DatabaseDialect); err != nil {
		if !errors.Is(err, migrate.ErrLegacyTokenAuthorityTransitionRequired) || migrate.VerifyCatalogPrefixSchema(ctx, db, config.DatabaseDialect, 6) != nil {
			return startupFailure("verify transitioned schema", err)
		}
	}
	return nil
}

func runLegacySeal(ctx context.Context, config Config, dependencies Dependencies, goos, username, passwordFile string) error {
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
	var passwordValue []byte
	var err error
	if passwordFile != "" {
		if dependencies.ReadProtectedFile == nil {
			return startupFailure("validate dependencies", errors.New("protected file reader is required"))
		}
		passwordValue, err = dependencies.ReadProtectedFile(passwordFile, password.MaxPasswordLength+1)
	} else if dependencies.ReadHiddenPassword == nil {
		err = errors.New("hidden password reader is required")
	} else {
		passwordValue, err = dependencies.ReadHiddenPassword()
	}
	if err == nil && !validInstallPassword(passwordValue) {
		err = errors.New("password input is invalid")
	}
	if err != nil {
		eraseBytes(passwordValue)
		return startupFailure("read recovery administrator password", err)
	}
	defer eraseBytes(passwordValue)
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
	if err := VerifyCurrentSchema(ctx, db, config.DatabaseDialect); err != nil {
		if !errors.Is(err, ErrMigrationsIncomplete) || migrate.VerifyCatalogPrefixSchema(ctx, db, config.DatabaseDialect, 7) != nil {
			return startupFailure("verify current schema", err)
		}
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
	if err != nil || !installed {
		if err == nil {
			err = ErrUnsafeInstallState
		}
		return startupFailure("inspect installation state", err)
	}
	sharedRandom := &synchronizedReader{reader: dependencies.Random}
	hasher, err := password.New(password.Options{Rand: sharedRandom})
	if err != nil {
		return startupFailure("construct password hasher", err)
	}
	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: config.DatabaseDialect, Clock: dependencies.Clock, Keys: config.Keys, ShareHMACKey: config.ShareHMACKey,
		Random: sharedRandom, PasswordHasher: hasher, SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		return startupFailure("construct maintenance coordinator", err)
	}
	defer maintenance.Close()
	if err := maintenance.LegacySeal(ctx, username, passwordValue); err != nil {
		return startupFailure("seal legacy authority", err)
	}
	return nil
}

func runRestoreRebind(ctx context.Context, config Config, dependencies Dependencies, goos, username, passwordFile string) error {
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
	var passwordValue []byte
	var err error
	if passwordFile != "" {
		if dependencies.ReadProtectedFile == nil {
			return startupFailure("validate dependencies", errors.New("protected file reader is required"))
		}
		passwordValue, err = dependencies.ReadProtectedFile(passwordFile, password.MaxPasswordLength+1)
	} else if dependencies.ReadHiddenPassword == nil {
		err = errors.New("hidden password reader is required")
	} else {
		passwordValue, err = dependencies.ReadHiddenPassword()
	}
	if err == nil && !validInstallPassword(passwordValue) {
		err = errors.New("password input is invalid")
	}
	if err != nil {
		eraseBytes(passwordValue)
		return startupFailure("read recovery administrator password", err)
	}
	defer eraseBytes(passwordValue)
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
	if err := VerifyCurrentSchema(ctx, db, config.DatabaseDialect); err != nil {
		return startupFailure("verify current schema", err)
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
	if err != nil || !installed {
		if err == nil {
			err = ErrUnsafeInstallState
		}
		return startupFailure("inspect installation state", err)
	}
	sharedRandom := &synchronizedReader{reader: dependencies.Random}
	hasher, err := password.New(password.Options{Rand: sharedRandom})
	if err != nil {
		return startupFailure("construct password hasher", err)
	}
	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: config.DatabaseDialect, Clock: dependencies.Clock, Keys: config.Keys, ShareHMACKey: config.ShareHMACKey,
		Random: sharedRandom, PasswordHasher: hasher, SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		return startupFailure("construct maintenance coordinator", err)
	}
	defer maintenance.Close()
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		return startupFailure("verify audit chain", err)
	}
	pending, err := maintenance.RestorePending(ctx)
	if err != nil {
		return startupFailure("inspect restore state", err)
	}
	var intakeService *intake.Service
	if !pending {
		recoveryStore, err := maintenance.RecoveryStore()
		if err != nil {
			return startupFailure("construct verified recovery store", err)
		}
		intakeService, err = newRestoreIntakeService(config, dependencies, recoveryStore)
		if err != nil {
			return startupFailure("construct private intake", err)
		}
		if err := intakeService.ReconcileRestoreRecovery(ctx); err != nil {
			_ = intakeService.Close()
			return startupFailure("reconcile interrupted restored uploads", err)
		}
		if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
			_ = intakeService.Close()
			return startupFailure("verify recovered audit chain", err)
		}
	}
	if err := maintenance.BeginRestore(ctx); err != nil {
		if intakeService != nil {
			_ = intakeService.Close()
		}
		return startupFailure("reconcile resources and begin restore transaction", err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		if intakeService != nil {
			_ = intakeService.Close()
		}
		return startupFailure("construct verified restore store", err)
	}
	if intakeService == nil {
		intakeService, err = newRestoreIntakeService(config, dependencies, store)
		if err != nil {
			return startupFailure("construct private intake", err)
		}
	}
	defer intakeService.Close()
	if err := intakeService.RebindRestoredArtifacts(ctx, store); err != nil {
		return startupFailure("rebind restored artifacts", err)
	}
	if err := maintenance.FinalizeRestore(ctx, username, passwordValue); err != nil {
		return startupFailure("invalidate restored credentials", err)
	}
	if err := maintenance.VerifyRestoreComplete(ctx); err != nil {
		return startupFailure("verify rebound audit chain", err)
	}
	return nil
}

func newRestoreIntakeService(config Config, dependencies Dependencies, store intake.Store) (*intake.Service, error) {
	sharedRandom := &synchronizedReader{reader: dependencies.Random}
	return intake.New(config.IntakeRoot, store, intake.FilesystemCapacityChecker{}, intake.AuditFunc(func(context.Context, intake.AuditEvent) error {
		return errors.New("operator restore does not record rejected uploads")
	}), sharedRandom, intake.Options{MaxFileSize: config.MaxUploadBytes})
}
