package migrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"time"
)

// ResourceAuthorityOperation verifies the v4 authority inventory when seal is
// false and writes authenticated v5 markers when seal is true. The migration
// coordinator owns the transaction and schema lock.
type ResourceAuthorityOperation func(context.Context, *sql.Tx, bool) (string, error)

// InspectResourceAuthorityTransition returns the authenticated deterministic
// inventory digest without changing schema, ledger, audit, or marker state.
func InspectResourceAuthorityTransition(ctx context.Context, db *sql.DB, dialect Dialect, operation ResourceAuthorityOperation) (string, error) {
	if err := validateResourceAuthorityOperation(ctx, db, dialect, operation); err != nil {
		return "", err
	}
	switch dialect {
	case SQLite:
		return inspectSQLiteResourceAuthority(ctx, db, operation)
	case MySQL:
		return inspectMySQLResourceAuthority(ctx, db, operation)
	default:
		return "", &DialectError{Dialect: dialect}
	}
}

// ApplyResourceAuthorityTransition is the only supported path across a
// nonempty v4 Resource boundary. SQLite commits DDL, markers, audit events, and
// the clean v5 ledger row atomically. MySQL records a dirty v5 row before its
// implicit-commit DDL, then atomically seals DML and clears dirty; interrupted
// dirty-v5 states are safe and deterministically resumable only here.
func ApplyResourceAuthorityTransition(ctx context.Context, db *sql.DB, dialect Dialect, operation ResourceAuthorityOperation) error {
	if err := validateResourceAuthorityOperation(ctx, db, dialect, operation); err != nil {
		return err
	}
	switch dialect {
	case SQLite:
		return applySQLiteResourceAuthority(ctx, db, operation)
	case MySQL:
		return applyMySQLResourceAuthority(ctx, db, operation)
	default:
		return &DialectError{Dialect: dialect}
	}
}

func validateResourceAuthorityOperation(ctx context.Context, db *sql.DB, dialect Dialect, operation ResourceAuthorityOperation) error {
	if db == nil {
		return ErrNilDatabase
	}
	if ctx == nil {
		return &SchemaDriftError{Object: "context", Detail: "nil context"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}
	if operation == nil {
		return &SchemaDriftError{Object: "Resource authority transition", Detail: "authority operation is required"}
	}
	return VerifyDatabaseSettings(ctx, db, dialect)
}

func inspectSQLiteResourceAuthority(ctx context.Context, db *sql.DB, operation ResourceAuthorityOperation) (string, error) {
	tx, err := beginSQLiteResourceAuthorityTx(ctx, db, "inspection")
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err := verifyExactCatalogPrefixTx(ctx, tx, SQLite, 4); err != nil {
		return "", err
	}
	return operation(ctx, tx, false)
}

func applySQLiteResourceAuthority(ctx context.Context, db *sql.DB, operation ResourceAuthorityOperation) error {
	tx, err := beginSQLiteResourceAuthorityTx(ctx, db, "transition")
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := verifyExactCatalogPrefixTx(ctx, tx, SQLite, 4); err != nil {
		return err
	}
	if _, err := operation(ctx, tx, false); err != nil {
		return err
	}
	migration := initialCatalog[4]
	checksum, err := migration.Checksum(SQLite)
	if err != nil {
		return err
	}
	appliedAt := time.Now().UTC().UnixMicro()
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.version, migration.name, checksum, appliedAt); err != nil {
		return fmt.Errorf("migrate: mark Resource authority transition dirty: %w", err)
	}
	statements, _ := migration.Statements(SQLite)
	for index, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return &MigrationError{Version: migration.version, Name: migration.name, Statement: index + 1, Cause: err}
		}
	}
	if _, err := operation(ctx, tx, true); err != nil {
		return err
	}
	if err := verifyResourceAuthorityPostconditions(ctx, tx, SQLite); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = 5 AND dirty = 1`, appliedAt); err != nil {
		return fmt.Errorf("migrate: clear Resource authority transition dirty state: %w", err)
	}
	if err := verifySQLiteCatalogPrefixWith(ctx, tx, 5); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit Resource authority transition: %w", err)
	}
	return nil
}

func beginSQLiteResourceAuthorityTx(ctx context.Context, db *sql.DB, purpose string) (*sql.Tx, error) {
	deadline := time.Now().Add(sqliteLockWait)
	for {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			if !isSQLiteLockError(err) {
				return nil, fmt.Errorf("migrate: begin Resource authority %s: %w", purpose, err)
			}
			if waitErr := waitForSQLiteLock(ctx, deadline, err); waitErr != nil {
				return nil, waitErr
			}
			continue
		}
		if err := lockSQLiteResourceAuthorityTx(ctx, tx); err == nil {
			return tx, nil
		} else {
			_ = tx.Rollback()
			if !isSQLiteLockError(err) {
				return nil, err
			}
			if waitErr := waitForSQLiteLock(ctx, deadline, err); waitErr != nil {
				return nil, waitErr
			}
		}
	}
}

func lockSQLiteResourceAuthorityTx(ctx context.Context, tx *sql.Tx) error {
	result, err := tx.ExecContext(ctx, `UPDATE schema_migration_lock SET id = id WHERE id = 1`)
	if err != nil {
		return fmt.Errorf("migrate: acquire SQLite Resource authority lock: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &SchemaDriftError{Object: "schema migration lock row", Detail: "lock row inventory differs"}
	}
	return nil
}

func inspectMySQLResourceAuthority(ctx context.Context, db *sql.DB, operation ResourceAuthorityOperation) (digest string, resultErr error) {
	conn, release, err := acquireMySQLResourceAuthorityLock(ctx, db)
	if err != nil {
		return "", err
	}
	defer func() { resultErr = combineMySQLAuthorityTransitionError(resultErr, release()) }()
	if err := verifyMySQLResourceAuthorityGuardConn(ctx, conn); err != nil {
		return "", err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	state, err := classifyMySQLResourceAuthorityState(ctx, tx)
	if err != nil {
		return "", err
	}
	if state != resourceTransitionV4 {
		return "", ErrResourceAuthorityTransitionComplete
	}
	return operation(ctx, tx, false)
}

type resourceTransitionState int

const (
	resourceTransitionV4 resourceTransitionState = iota + 1
	resourceTransitionDirtyV5
	resourceTransitionCleanV5
)

func applyMySQLResourceAuthority(ctx context.Context, db *sql.DB, operation ResourceAuthorityOperation) (resultErr error) {
	conn, release, err := acquireMySQLResourceAuthorityLock(ctx, db)
	if err != nil {
		return err
	}
	defer func() { resultErr = combineMySQLAuthorityTransitionError(resultErr, release()) }()
	if err := verifyMySQLResourceAuthorityGuardConn(ctx, conn); err != nil {
		return err
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	state, err := classifyMySQLResourceAuthorityState(ctx, tx)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if state == resourceTransitionCleanV5 {
		_ = tx.Rollback()
		return ErrResourceAuthorityTransitionComplete
	}
	if _, err := operation(ctx, tx, false); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit Resource authority preflight: %w", err)
	}

	migration := initialCatalog[4]
	checksum, _ := migration.Checksum(MySQL)
	if state == resourceTransitionV4 {
		if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.version, migration.name, checksum, time.Now().UTC().UnixMicro()); err != nil {
			return fmt.Errorf("migrate: mark MySQL Resource authority transition dirty: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
			return fmt.Errorf("migrate: commit MySQL Resource authority dirty marker: %w", err)
		}
	}

	var markerTable int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'm2_resource_projection_versions'`).Scan(&markerTable); err != nil || markerTable < 0 || markerTable > 1 {
		return &SchemaDriftError{Object: "m2_resource_projection_versions", Detail: "could not classify interrupted transition schema"}
	}
	if markerTable == 0 {
		statements, _ := migration.Statements(MySQL)
		for index, statement := range statements {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return &MigrationError{Version: migration.version, Name: migration.name, Statement: index + 1, Cause: err}
			}
		}
	}

	tx, err = conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := operation(ctx, tx, true); err != nil {
		return err
	}
	if err := verifyResourceAuthorityPostconditions(ctx, tx, MySQL); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = 5 AND dirty = 1`, time.Now().UTC().UnixMicro()); err != nil {
		return fmt.Errorf("migrate: clear MySQL Resource authority dirty state: %w", err)
	}
	compatibility, err := inspectMySQLCompatibilityQuery(ctx, tx)
	if err != nil {
		return err
	}
	if err := verifyMySQLCatalogPrefixWith(ctx, tx, 5, compatibility); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit MySQL Resource authority seal: %w", err)
	}
	return nil
}

func classifyMySQLResourceAuthorityState(ctx context.Context, query schemaQueryer) (resourceTransitionState, error) {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return 0, err
	}
	if len(rows) == 4 {
		if err := validateLedger(MySQL, rows); err != nil {
			return 0, err
		}
		compatibility, err := inspectMySQLCompatibilityQuery(ctx, query)
		if err != nil {
			return 0, err
		}
		if err := verifyMySQLCatalogPrefixWith(ctx, query, 4, compatibility); err != nil {
			return 0, err
		}
		return resourceTransitionV4, nil
	}
	if len(rows) > 5 {
		if err := validateLedger(MySQL, rows); err != nil {
			return 0, err
		}
		return resourceTransitionCleanV5, nil
	}
	if len(rows) != 5 {
		return 0, &CatalogMismatchError{Version: 5, Detail: "Resource authority transition requires an exact v4 prefix or its own dirty v5 state"}
	}
	if err := validateLedger(MySQL, rows[:4]); err != nil {
		return 0, err
	}
	migration := initialCatalog[4]
	checksum, _ := migration.Checksum(MySQL)
	row := rows[4]
	if row.version != 5 || row.name != migration.name || row.checksum != checksum || row.dirty != 0 && row.dirty != 1 {
		return 0, &CatalogMismatchError{Version: 5, Detail: "transition ledger row does not match the v5 catalog"}
	}
	if row.dirty == 0 {
		return resourceTransitionCleanV5, nil
	}
	var unknownTables int
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name NOT IN ('schema_migrations','m1_install_state','m1_users','m1_sessions','m1_api_tokens','m1_audit_head','m1_audit_events','m1_upload_intakes','m1_quota_reservations','m2_resources','m2_resource_shares','m2_resource_projection_versions')`).Scan(&unknownTables); err != nil || unknownTables != 0 {
		return 0, &SchemaDriftError{Object: "Resource authority transition", Detail: "dirty v5 table inventory differs"}
	}
	return resourceTransitionDirtyV5, nil
}

func verifyExactCatalogPrefixTx(ctx context.Context, tx *sql.Tx, dialect Dialect, applied int) error {
	rows, err := readLedger(ctx, tx)
	if err != nil {
		return err
	}
	if len(rows) != applied {
		if len(rows) > applied && len(rows) <= len(initialCatalog) {
			return ErrResourceAuthorityTransitionComplete
		}
		return &CatalogMismatchError{Version: int64(applied), Detail: "Resource authority transition requires an exact v4 catalog prefix"}
	}
	if err := validateLedger(dialect, rows); err != nil {
		return err
	}
	if dialect == SQLite {
		return verifySQLiteCatalogPrefixWith(ctx, tx, applied)
	}
	compatibility, err := inspectMySQLCompatibilityQuery(ctx, tx)
	if err != nil {
		return err
	}
	return verifyMySQLCatalogPrefixWith(ctx, tx, applied, compatibility)
}

func inspectMySQLCompatibilityQuery(ctx context.Context, query schemaQueryer) (MySQLCompatibility, error) {
	var version, versionComment string
	if err := query.QueryRowContext(ctx, `SELECT VERSION(), @@version_comment`).Scan(&version, &versionComment); err != nil {
		return MySQLCompatibility{}, &DatabaseSettingsError{Dialect: MySQL, Setting: "VERSION()", Expected: "MySQL 5.7.x, 8.x, or 9.x", Actual: "unavailable", Cause: err}
	}
	return ClassifyMySQLVersion(version, versionComment)
}

func verifyMySQLResourceAuthorityGuardConn(ctx context.Context, conn *sql.Conn) error {
	compatibility, err := inspectMySQLCompatibilityQuery(ctx, conn)
	if err != nil {
		return err
	}
	return verifyMySQLExecutableObjectAuthorityConn(ctx, conn, compatibility)
}

func verifyResourceAuthorityPostconditions(ctx context.Context, query schemaQueryer, dialect Dialect) error {
	cast := "CAST(r.id AS CHAR)"
	if dialect == SQLite {
		cast = "CAST(r.id AS TEXT)"
	}
	checks := []struct {
		object string
		query  string
	}{
		{object: "Resource projection marker cardinality", query: `SELECT COUNT(*) FROM m2_resources r WHERE (SELECT COUNT(*) FROM m2_resource_projection_versions v WHERE v.resource_id = r.id AND v.binding_version = 1) <> 1`},
		{object: "Resource projection marker inventory", query: `SELECT COUNT(*) FROM m2_resource_projection_versions v LEFT JOIN m2_resources r ON r.id = v.resource_id WHERE r.id IS NULL OR v.binding_version <> 1`},
		{object: "Resource authority transition audit cardinality", query: `SELECT COUNT(*) FROM m2_resources r WHERE (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_type = 'resource' AND a.target_id = ` + cast + ` AND a.action = 'resource.authority_transition') <> 1`},
		{object: "Resource authority transition audit inventory", query: `SELECT COUNT(*) FROM m1_audit_events a LEFT JOIN m2_resources r ON a.target_type = 'resource' AND a.target_id = ` + cast + ` WHERE a.action = 'resource.authority_transition' AND r.id IS NULL`},
	}
	for _, check := range checks {
		var invalid int64
		if err := query.QueryRowContext(ctx, check.query).Scan(&invalid); err != nil {
			return fmt.Errorf("migrate: verify %s: %w", check.object, err)
		}
		if invalid != 0 {
			return &SchemaDriftError{Object: check.object, Detail: "transition callback did not establish exact one-to-one authority"}
		}
	}
	return nil
}

func acquireMySQLResourceAuthorityLock(ctx context.Context, db *sql.DB) (*sql.Conn, func() error, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, nil, err
	}
	var acquired sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(`+mysqlLockExpression+`, ?)`, mysqlLockTimeout).Scan(&acquired); err != nil || !acquired.Valid || acquired.Int64 != 1 {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("%w: MySQL Resource authority schema lock", ErrLockUnavailable)
	}
	release := func() error {
		var released sql.NullInt64
		releaseCtx, cancel := context.WithTimeout(context.Background(), mysqlReleaseWait)
		err := conn.QueryRowContext(releaseCtx, `SELECT RELEASE_LOCK(`+mysqlLockExpression+`)`).Scan(&released)
		cancel()
		if err == nil && (!released.Valid || released.Int64 != 1) {
			err = fmt.Errorf("RELEASE_LOCK returned %v", released)
		}
		if err != nil {
			_ = conn.Raw(func(interface{}) error { return driver.ErrBadConn })
		}
		_ = conn.Close()
		if err != nil {
			return fmt.Errorf("%w: %v", ErrLockRelease, err)
		}
		return nil
	}
	return conn, release, nil
}

func combineMySQLAuthorityTransitionError(primary, release error) error {
	if release == nil {
		return primary
	}
	if primary == nil {
		return release
	}
	return &combinedError{primary: primary, secondary: release}
}
