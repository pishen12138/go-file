package startup

import (
	"bufio"
	"bytes"
	"context"
	"errors"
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
	operatorRestore := len(args) == 2 && args[0] == "operator" && args[1] == "restore-rebind"
	operatorLegacySeal := len(args) == 3 && args[0] == "operator" && args[1] == "legacy-seal"
	parseArgs := args
	if operatorRestore || operatorLegacySeal {
		parseArgs = nil
	}
	config, err := ParseConfig(parseArgs, environ)
	if err != nil {
		return err
	}
	defer config.EraseSecrets()
	if operatorRestore {
		return runRestoreRebind(ctx, config, dependencies, goos)
	}
	if operatorLegacySeal {
		return runLegacySeal(ctx, config, dependencies, goos, args[2])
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

func runLegacySeal(ctx context.Context, config Config, dependencies Dependencies, goos, username string) error {
	if ctx == nil {
		return startupFailure("validate context", errors.New("context is required"))
	}
	if err := ctx.Err(); err != nil {
		return startupFailure("validate context", err)
	}
	if nilInterface(dependencies.Random) || nilInterface(dependencies.Input) || dependencies.Clock == nil {
		return startupFailure("validate dependencies", errors.New("random reader, input, and clock are required"))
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
	passwordValue, err := readOperatorPassword(dependencies.Input)
	if err != nil {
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
	if err := maintenance.LegacySeal(ctx, username, passwordValue); err != nil {
		return startupFailure("seal legacy authority", err)
	}
	return nil
}

func readOperatorPassword(input io.Reader) ([]byte, error) {
	if nilInterface(input) {
		return nil, errors.New("input is required")
	}
	reader := bufio.NewReaderSize(input, password.MaxPasswordLength+3)
	value, err := reader.ReadSlice('\n')
	if err != nil && err != io.EOF {
		eraseBytes(value)
		return nil, errors.New("password input is invalid")
	}
	if len(value) > password.MaxPasswordLength+2 {
		eraseBytes(value)
		return nil, errors.New("password input is invalid")
	}
	if len(value) > 0 && value[len(value)-1] == '\n' {
		value = value[:len(value)-1]
		if len(value) > 0 && value[len(value)-1] == '\r' {
			value = value[:len(value)-1]
		}
	}
	if len(value) == 0 || len(value) > password.MaxPasswordLength || bytes.IndexByte(value, '\r') >= 0 || bytes.IndexByte(value, '\n') >= 0 {
		eraseBytes(value)
		return nil, errors.New("password input is invalid")
	}
	return value, nil
}

func runRestoreRebind(ctx context.Context, config Config, dependencies Dependencies, goos string) error {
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
	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: config.DatabaseDialect, Clock: dependencies.Clock, Keys: config.Keys, ShareHMACKey: config.ShareHMACKey,
		SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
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
	if err := maintenance.FinalizeRestore(ctx); err != nil {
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
