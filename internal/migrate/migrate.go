package migrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	mysqlLockTimeout = 30
	mysqlReleaseWait = 5 * time.Second
	sqliteLockWait   = 30 * time.Second
	sqliteLockRetry  = 10 * time.Millisecond
)

const mysqlLockExpression = `CONCAT('gfp-schema-', LEFT(SHA2(DATABASE(), 256), 53))`

const sqliteLedgerSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER NOT NULL PRIMARY KEY,
    name TEXT NOT NULL,
    checksum TEXT NOT NULL,
    dirty INTEGER NOT NULL CHECK (dirty IN (0, 1)),
    applied_at INTEGER NOT NULL
)`

const sqliteLockSQL = `CREATE TABLE IF NOT EXISTS schema_migration_lock (
    id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1)
)`

const mysqlLedgerSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (
    version BIGINT NOT NULL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    checksum CHAR(64) NOT NULL,
    dirty TINYINT UNSIGNED NOT NULL,
    applied_at BIGINT NOT NULL
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`

// PlannedMigration describes a pending migration. Statements is detached from
// the package catalog and may be changed by the caller.
type PlannedMigration struct {
	Version    int64
	Name       string
	Checksum   string
	Statements []string
}

type ledgerRow struct {
	version   int64
	name      string
	checksum  string
	dirty     int64
	appliedAt int64
}

type queryer interface {
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
}

// Plan validates the existing ledger and returns pending migrations without
// creating tables, acquiring write locks, or otherwise mutating the database.
func Plan(ctx context.Context, db *sql.DB, dialect Dialect) ([]PlannedMigration, error) {
	if db == nil {
		return nil, ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return nil, err
	}

	exists, err := ledgerExists(ctx, db, dialect)
	if err != nil {
		return nil, fmt.Errorf("migrate: inspect ledger: %w", err)
	}
	if !exists {
		return pendingPlan(dialect, nil)
	}

	rows, err := readLedger(ctx, db)
	if err != nil {
		return nil, err
	}
	return pendingPlan(dialect, rows)
}

// DryRun is an alias for Plan. It performs no database mutations.
func DryRun(ctx context.Context, db *sql.DB, dialect Dialect) ([]PlannedMigration, error) {
	return Plan(ctx, db, dialect)
}

// Apply validates the complete ledger and applies every pending migration in
// order. Calling Apply again after success is a no-op.
func Apply(ctx context.Context, db *sql.DB, dialect Dialect) error {
	if db == nil {
		return ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}

	switch dialect {
	case SQLite:
		return applySQLite(ctx, db)
	case MySQL:
		return applyMySQL(ctx, db)
	default:
		return &DialectError{Dialect: dialect}
	}
}

func validateDialect(dialect Dialect) error {
	switch dialect {
	case SQLite, MySQL:
		return nil
	default:
		return &DialectError{Dialect: dialect}
	}
}

func ledgerExists(ctx context.Context, db schemaQueryer, dialect Dialect) (bool, error) {
	var marker int
	var err error
	switch dialect {
	case SQLite:
		err = db.QueryRowContext(ctx, `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&marker)
	case MySQL:
		err = db.QueryRowContext(ctx, `SELECT 1 FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'schema_migrations'`).Scan(&marker)
	default:
		return false, &DialectError{Dialect: dialect}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func readLedger(ctx context.Context, q queryer) ([]ledgerRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT version, name, checksum, dirty, applied_at FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, fmt.Errorf("migrate: read ledger: %w", err)
	}
	defer rows.Close()

	var result []ledgerRow
	for rows.Next() {
		var row ledgerRow
		if err := rows.Scan(&row.version, &row.name, &row.checksum, &row.dirty, &row.appliedAt); err != nil {
			return nil, fmt.Errorf("migrate: scan ledger: %w", err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migrate: iterate ledger: %w", err)
	}
	return result, nil
}

func pendingPlan(dialect Dialect, rows []ledgerRow) ([]PlannedMigration, error) {
	if err := validateLedger(dialect, rows); err != nil {
		return nil, err
	}

	applied := make(map[int64]struct{}, len(rows))
	for _, row := range rows {
		applied[row.version] = struct{}{}
	}

	plan := make([]PlannedMigration, 0, len(initialCatalog)-len(rows))
	for _, migration := range initialCatalog {
		if _, ok := applied[migration.version]; ok {
			continue
		}
		checksum, err := migration.Checksum(dialect)
		if err != nil {
			return nil, err
		}
		statements, err := migration.Statements(dialect)
		if err != nil {
			return nil, err
		}
		plan = append(plan, PlannedMigration{
			Version:    migration.version,
			Name:       migration.name,
			Checksum:   checksum,
			Statements: statements,
		})
	}
	return plan, nil
}

func validateLedger(dialect Dialect, rows []ledgerRow) error {
	latest := int64(0)
	byVersion := make(map[int64]Migration, len(initialCatalog))
	for _, migration := range initialCatalog {
		byVersion[migration.version] = migration
		if migration.version > latest {
			latest = migration.version
		}
	}

	for i, row := range rows {
		if row.dirty != 0 {
			expectedChecksum := ""
			if migration, ok := byVersion[row.version]; ok && migration.name == row.name {
				expectedChecksum, _ = migration.Checksum(dialect)
			}
			return &DirtyMigrationError{
				Version: row.version,
				Name:    row.name,
				Repair: RepairPlan{
					Dialect:          dialect,
					Version:          row.version,
					Name:             row.name,
					ExpectedChecksum: expectedChecksum,
					ManualForwardFix: "inspect partial schema effects, create and review a forward-fix migration, then clear dirty only after the repaired schema and checksum are independently verified",
				},
			}
		}
		if row.version > latest {
			return &NewerVersionError{Version: row.version, LatestVersion: latest}
		}
		migration, ok := byVersion[row.version]
		if !ok {
			return &CatalogMismatchError{Version: row.version, Detail: "version is not present in the local catalog"}
		}
		if i >= len(initialCatalog) || initialCatalog[i].version != row.version {
			return &CatalogMismatchError{Version: row.version, Detail: "applied migrations are not a contiguous catalog prefix"}
		}
		if row.name != migration.name {
			return &CatalogMismatchError{Version: row.version, Detail: fmt.Sprintf("expected name %q, got %q", migration.name, row.name)}
		}
		expected, err := migration.Checksum(dialect)
		if err != nil {
			return err
		}
		if row.checksum != expected {
			return &ChecksumMismatchError{Version: row.version, Name: row.name, Expected: expected, Actual: row.checksum}
		}
	}
	return nil
}

func applySQLite(ctx context.Context, db *sql.DB) error {
	lockDeadline := time.Now().Add(sqliteLockWait)
	conn, err := reserveSQLiteConnection(ctx, db, lockDeadline)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := verifySQLiteSettingsWithLockRetry(ctx, conn, lockDeadline); err != nil {
		return err
	}

	if err := acquireSQLiteLock(ctx, conn, lockDeadline); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.ExecContext(context.Background(), `ROLLBACK`)
	}()

	exists, err := ledgerExists(ctx, conn, SQLite)
	if err != nil {
		return fmt.Errorf("migrate: inspect SQLite ledger under lock: %w", err)
	}
	var rows []ledgerRow
	if exists {
		rows, err = readLedger(ctx, conn)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return &SchemaDriftError{Object: "migration prefix", Detail: "ledger exists without an applied catalog prefix"}
		}
	} else {
		objects, err := queryStrings(ctx, conn, `SELECT name FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND type IN ('table', 'view', 'trigger') ORDER BY name`)
		if err != nil {
			return fmt.Errorf("migrate: inspect pristine SQLite database: %w", err)
		}
		if len(objects) != 0 {
			return &SchemaDriftError{Object: "migration prefix", Detail: "database without a ledger contains user objects"}
		}
		if _, err := conn.ExecContext(ctx, sqliteLockSQL); err != nil {
			return fmt.Errorf("migrate: create SQLite lock table: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migration_lock (id) VALUES (1)`); err != nil {
			return fmt.Errorf("migrate: initialize SQLite lock row: %w", err)
		}
		if _, err := conn.ExecContext(ctx, sqliteLedgerSQL); err != nil {
			return fmt.Errorf("migrate: create SQLite ledger: %w", err)
		}
	}
	plan, err := pendingPlan(SQLite, rows)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		if err := verifySQLiteCatalogPrefixWith(ctx, conn, len(rows)); err != nil {
			return err
		}
	}
	initialPrefix := len(rows)

	for _, migration := range plan {
		if err := validateMigrationDataBoundary(ctx, conn, migration.Version); err != nil {
			if migration.Version == 7 && initialPrefix > 0 && initialPrefix < 6 && errors.Is(err, ErrLegacyTokenAuthorityTransitionRequired) {
				boundaryRows, readErr := readLedger(ctx, conn)
				if readErr != nil {
					return readErr
				}
				if len(boundaryRows) != 6 {
					return &CatalogMismatchError{Version: 7, Detail: "installed SQLite upgrade did not reach the exact v6 transition boundary"}
				}
				if verifyErr := validateLedger(SQLite, boundaryRows); verifyErr != nil {
					return verifyErr
				}
				if verifyErr := verifySQLiteCatalogPrefixWith(ctx, conn, 6); verifyErr != nil {
					return verifyErr
				}
				if _, commitErr := conn.ExecContext(ctx, `COMMIT`); commitErr != nil {
					return fmt.Errorf("migrate: commit SQLite legacy token transition boundary: %w", commitErr)
				}
			}
			if migration.Version == 8 && initialPrefix > 0 && initialPrefix <= 7 && errors.Is(err, ErrContentAuthorityTransitionRequired) {
				boundaryRows, readErr := readLedger(ctx, conn)
				if readErr != nil {
					return readErr
				}
				if len(boundaryRows) != 7 {
					return &CatalogMismatchError{Version: 8, Detail: "installed SQLite upgrade did not reach the exact v7 transition boundary"}
				}
				if verifyErr := validateLedger(SQLite, boundaryRows); verifyErr != nil {
					return verifyErr
				}
				if verifyErr := verifySQLiteCatalogPrefixWith(ctx, conn, 7); verifyErr != nil {
					return verifyErr
				}
				if _, commitErr := conn.ExecContext(ctx, `COMMIT`); commitErr != nil {
					return fmt.Errorf("migrate: commit SQLite content authority transition boundary: %w", commitErr)
				}
			}
			if migration.Version == 10 && initialPrefix > 0 && initialPrefix <= 9 && errors.Is(err, ErrShareAuthorityTransitionRequired) {
				boundaryRows, readErr := readLedger(ctx, conn)
				if readErr != nil {
					return readErr
				}
				if len(boundaryRows) != 9 {
					return &CatalogMismatchError{Version: 10, Detail: "installed SQLite upgrade did not reach the exact v9 transition boundary"}
				}
				if verifyErr := validateLedger(SQLite, boundaryRows); verifyErr != nil {
					return verifyErr
				}
				if verifyErr := verifySQLiteCatalogPrefixWith(ctx, conn, 9); verifyErr != nil {
					return verifyErr
				}
				if _, commitErr := conn.ExecContext(ctx, `COMMIT`); commitErr != nil {
					return fmt.Errorf("migrate: commit SQLite Share authority transition boundary: %w", commitErr)
				}
			}
			return err
		}
		appliedAt := time.Now().UTC().UnixMicro()
		if _, err := conn.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`,
			migration.Version, migration.Name, migration.Checksum, appliedAt,
		); err != nil {
			return fmt.Errorf("migrate: mark version %d dirty: %w", migration.Version, err)
		}

		if _, err := conn.ExecContext(ctx, `SAVEPOINT apply_migration`); err != nil {
			return preserveSQLiteFailure(conn, &MigrationError{Version: migration.Version, Name: migration.Name, Statement: 0, Cause: err})
		}

		for i, statement := range migration.Statements {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return preserveSQLiteFailure(conn, &MigrationError{Version: migration.Version, Name: migration.Name, Statement: i + 1, Cause: err})
			}
		}

		if _, err := conn.ExecContext(ctx,
			`UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = ?`,
			appliedAt, migration.Version,
		); err != nil {
			return preserveSQLiteFailure(conn, &MigrationError{Version: migration.Version, Name: migration.Name, Statement: len(migration.Statements) + 1, Cause: err})
		}
		if _, err := conn.ExecContext(ctx, `RELEASE SAVEPOINT apply_migration`); err != nil {
			return preserveSQLiteFailure(conn, &MigrationError{Version: migration.Version, Name: migration.Name, Statement: len(migration.Statements) + 1, Cause: err})
		}
	}

	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return fmt.Errorf("migrate: commit SQLite migrations: %w", err)
	}
	return nil
}

func verifySQLiteSettingsWithLockRetry(ctx context.Context, conn *sql.Conn, deadline time.Time) error {
	for {
		err := verifyDatabaseSettingsConn(ctx, conn, SQLite)
		if err == nil || !isSQLiteLockError(err) {
			return err
		}
		if waitErr := waitForSQLiteLock(ctx, deadline, err); waitErr != nil {
			return waitErr
		}
	}
}

func reserveSQLiteConnection(ctx context.Context, db *sql.DB, deadline time.Time) (*sql.Conn, error) {
	for {
		conn, err := db.Conn(ctx)
		if err == nil {
			return conn, nil
		}
		if !isSQLiteLockError(err) {
			return nil, fmt.Errorf("migrate: reserve SQLite connection: %w", err)
		}
		if waitErr := waitForSQLiteLock(ctx, deadline, err); waitErr != nil {
			return nil, waitErr
		}
	}
}

func acquireSQLiteLock(ctx context.Context, conn *sql.Conn, deadline time.Time) error {
	for {
		if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err == nil {
			break
		} else if !isSQLiteLockError(err) {
			return fmt.Errorf("%w: begin SQLite lock transaction: %v", ErrLockUnavailable, err)
		} else if waitErr := waitForSQLiteLock(ctx, deadline, err); waitErr != nil {
			return waitErr
		}
	}

	return nil
}

func isSQLiteLockError(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database is locked") ||
		strings.Contains(message, "database table is locked") ||
		strings.Contains(message, "database schema is locked")
}

func waitForSQLiteLock(ctx context.Context, deadline time.Time, cause error) error {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return fmt.Errorf("%w: SQLite lock wait timed out: %v", ErrLockUnavailable, cause)
	}
	delay := sqliteLockRetry
	if remaining < delay {
		delay = remaining
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("%w: SQLite lock wait canceled: %v", ErrLockUnavailable, ctx.Err())
	case <-timer.C:
		return nil
	}
}

func preserveSQLiteFailure(conn *sql.Conn, migrationErr *MigrationError) error {
	if _, err := conn.ExecContext(context.Background(), `ROLLBACK TO SAVEPOINT apply_migration`); err != nil {
		migrationErr.StateErr = fmt.Errorf("rollback migration savepoint: %w", err)
		_, _ = conn.ExecContext(context.Background(), `ROLLBACK`)
		return migrationErr
	}
	if _, err := conn.ExecContext(context.Background(), `RELEASE SAVEPOINT apply_migration`); err != nil {
		migrationErr.StateErr = fmt.Errorf("release migration savepoint: %w", err)
		_, _ = conn.ExecContext(context.Background(), `ROLLBACK`)
		return migrationErr
	}
	if _, err := conn.ExecContext(context.Background(), `COMMIT`); err != nil {
		migrationErr.StateErr = fmt.Errorf("commit dirty ledger row: %w", err)
	}
	return migrationErr
}

func applyMySQL(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migrate: reserve MySQL connection: %w", err)
	}
	defer conn.Close()
	if err := verifyDatabaseSettingsConn(ctx, conn, MySQL); err != nil {
		return err
	}

	var acquired sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(`+mysqlLockExpression+`, ?)`, mysqlLockTimeout).Scan(&acquired); err != nil {
		return fmt.Errorf("%w: MySQL GET_LOCK: %v", ErrLockUnavailable, err)
	}
	if !acquired.Valid || acquired.Int64 != 1 {
		return fmt.Errorf("%w: MySQL GET_LOCK returned %v", ErrLockUnavailable, acquired)
	}

	applyErr := applyMySQLLocked(ctx, conn)
	var released sql.NullInt64
	releaseCtx, cancelRelease := context.WithTimeout(context.Background(), mysqlReleaseWait)
	releaseErr := conn.QueryRowContext(releaseCtx, `SELECT RELEASE_LOCK(`+mysqlLockExpression+`)`).Scan(&released)
	cancelRelease()
	if releaseErr == nil && (!released.Valid || released.Int64 != 1) {
		releaseErr = fmt.Errorf("RELEASE_LOCK returned %v", released)
	}
	if releaseErr != nil {
		_ = conn.Raw(func(interface{}) error { return driver.ErrBadConn })
		releaseErr = fmt.Errorf("%w: %v", ErrLockRelease, releaseErr)
		if applyErr != nil {
			return &combinedError{primary: applyErr, secondary: releaseErr}
		}
		return releaseErr
	}
	return applyErr
}

func applyMySQLLocked(ctx context.Context, conn *sql.Conn) error {
	var version, versionComment string
	if err := conn.QueryRowContext(ctx, `SELECT VERSION(), @@version_comment`).Scan(&version, &versionComment); err != nil {
		return fmt.Errorf("migrate: classify MySQL under migration lock: %w", err)
	}
	compatibility, err := ClassifyMySQLVersion(version, versionComment)
	if err != nil {
		return err
	}
	if err := verifyMySQLExecutableObjectAuthorityConn(ctx, conn, compatibility); err != nil {
		return err
	}
	exists, err := ledgerExists(ctx, conn, MySQL)
	if err != nil {
		return fmt.Errorf("migrate: inspect MySQL ledger under lock: %w", err)
	}
	var rows []ledgerRow
	if exists {
		rows, err = readLedger(ctx, conn)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if err := verifyEmptyMySQLLedgerWith(ctx, conn, compatibility); err != nil {
				return err
			}
		}
	} else {
		var objects int
		if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()`).Scan(&objects); err != nil {
			return fmt.Errorf("migrate: inspect pristine MySQL database: %w", err)
		}
		if objects != 0 {
			return &SchemaDriftError{Object: "migration prefix", Detail: "database without a ledger contains user objects"}
		}
		if _, err := conn.ExecContext(ctx, mysqlLedgerSQL); err != nil {
			return fmt.Errorf("migrate: create MySQL ledger: %w", err)
		}
	}
	plan, err := pendingPlan(MySQL, rows)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		if err := verifyMySQLCatalogPrefixWith(ctx, conn, len(rows), compatibility); err != nil {
			return err
		}
	}

	for _, migration := range plan {
		if err := validateMigrationDataBoundary(ctx, conn, migration.Version); err != nil {
			return err
		}
		appliedAt := time.Now().UTC().UnixMicro()
		if _, err := conn.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`,
			migration.Version, migration.Name, migration.Checksum, appliedAt,
		); err != nil {
			return fmt.Errorf("migrate: mark version %d dirty: %w", migration.Version, err)
		}
		// Explicit commits keep the ledger durable even if the DSN disables
		// autocommit. MySQL DDL may commit implicitly, but the ledger must not
		// depend on the first migration statement being DDL.
		if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
			return fmt.Errorf("migrate: commit dirty marker for version %d: %w", migration.Version, err)
		}
		for i, statement := range migration.Statements {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return &MigrationError{Version: migration.Version, Name: migration.Name, Statement: i + 1, Cause: err}
			}
		}
		if _, err := conn.ExecContext(ctx,
			`UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = ?`,
			appliedAt, migration.Version,
		); err != nil {
			return &MigrationError{Version: migration.Version, Name: migration.Name, Statement: len(migration.Statements) + 1, Cause: err}
		}
		if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
			return &MigrationError{Version: migration.Version, Name: migration.Name, Statement: len(migration.Statements) + 1, Cause: err}
		}
	}
	return nil
}

func validateMigrationDataBoundary(ctx context.Context, query schemaQueryer, version int64) error {
	switch version {
	case 5:
		var resources int64
		if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m2_resources`).Scan(&resources); err != nil {
			return fmt.Errorf("migrate: inspect Resource authority boundary: %w", err)
		}
		if resources != 0 {
			return &ResourceAuthorityTransitionError{Resources: resources}
		}
	case 7:
		var installed int64
		if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_install_state WHERE installed_at IS NOT NULL`).Scan(&installed); err != nil {
			return fmt.Errorf("migrate: inspect legacy token authority boundary: %w", err)
		}
		if installed != 0 {
			return &LegacyTokenAuthorityTransitionError{}
		}
	case 8:
		var installed int64
		if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_install_state WHERE installed_at IS NOT NULL`).Scan(&installed); err != nil {
			return fmt.Errorf("migrate: inspect content authority boundary: %w", err)
		}
		if installed != 0 {
			return &ContentAuthorityTransitionError{}
		}
	case 10:
		var installed int64
		if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_install_state WHERE installed_at IS NOT NULL`).Scan(&installed); err != nil {
			return fmt.Errorf("migrate: inspect Share authority boundary: %w", err)
		}
		if installed != 0 {
			return &ShareAuthorityTransitionError{}
		}
	}
	return nil
}

var _ queryer = (*sql.DB)(nil)
var _ queryer = (*sql.Tx)(nil)
var _ queryer = (*sql.Conn)(nil)
