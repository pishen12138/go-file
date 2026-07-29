package startup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"go-file/internal/migrate"
)

var (
	// ErrPreM2LegacyTables reports an unsupported pre-M2 GORM schema.
	ErrPreM2LegacyTables = errors.New("startup: pre-M2 legacy table present")
	// ErrMigrationsIncomplete reports a successful apply that left work pending.
	ErrMigrationsIncomplete = errors.New("startup: migrations remain pending")
)

var preM2LegacyTables = map[string]struct{}{
	"files":   {},
	"images":  {},
	"users":   {},
	"options": {},
}

// LegacyTableError identifies a pre-M2 GORM table without exposing data or
// connection details.
type LegacyTableError struct {
	Table string
}

func (e *LegacyTableError) Error() string {
	return fmt.Sprintf("%v: %s", ErrPreM2LegacyTables, e.Table)
}

func (e *LegacyTableError) Unwrap() error { return ErrPreM2LegacyTables }

// StartupDatabaseError adds a safe startup operation to an error. Error does
// not include the underlying driver's message, while Unwrap preserves errors.Is
// and errors.As behavior.
type StartupDatabaseError struct {
	Operation string
	Cause     error
}

func (e *StartupDatabaseError) Error() string {
	return fmt.Sprintf("startup: %s failed", e.Operation)
}

func (e *StartupDatabaseError) Unwrap() error { return e.Cause }

// PendingMigrationsError reports an invariant violation after migration apply.
type PendingMigrationsError struct {
	Count int
}

func (e *PendingMigrationsError) Error() string {
	return fmt.Sprintf("%v: %d", ErrMigrationsIncomplete, e.Count)
}

func (e *PendingMigrationsError) Unwrap() error { return ErrMigrationsIncomplete }

// RejectPreM2LegacyTables fails if an exact, case-insensitive pre-M2 GORM
// table name exists. It does not inspect or mutate table contents.
func RejectPreM2LegacyTables(ctx context.Context, db *sql.DB, dialect migrate.Dialect) error {
	if db == nil {
		return &StartupDatabaseError{Operation: "inspect legacy tables", Cause: migrate.ErrNilDatabase}
	}

	query, err := legacyTableQuery(dialect)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return &StartupDatabaseError{Operation: "inspect legacy tables", Cause: err}
	}
	defer rows.Close()

	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return &StartupDatabaseError{Operation: "inspect legacy tables", Cause: err}
		}
		table = strings.ToLower(table)
		if _, blocked := preM2LegacyTables[table]; blocked {
			return &LegacyTableError{Table: table}
		}
	}
	if err := rows.Err(); err != nil {
		return &StartupDatabaseError{Operation: "inspect legacy tables", Cause: err}
	}
	return nil
}

func legacyTableQuery(dialect migrate.Dialect) (string, error) {
	switch dialect {
	case migrate.SQLite:
		return `SELECT name FROM sqlite_master
WHERE type = 'table' AND lower(name) IN ('files', 'images', 'users', 'options')`, nil
	case migrate.MySQL:
		return `SELECT table_name FROM information_schema.tables
WHERE table_schema = DATABASE()
  AND lower(table_name) IN ('files', 'images', 'users', 'options')`, nil
	default:
		return "", &migrate.DialectError{Dialect: dialect}
	}
}

// ApplyMigrations verifies connection semantics, rejects unsupported legacy
// schemas, applies the catalog, and confirms that no migration remains pending.
func ApplyMigrations(ctx context.Context, db *sql.DB, dialect migrate.Dialect) error {
	if err := migrate.VerifyDatabaseSettings(ctx, db, dialect); err != nil {
		return &StartupDatabaseError{Operation: "verify database settings", Cause: err}
	}
	if err := RejectPreM2LegacyTables(ctx, db, dialect); err != nil {
		return err
	}
	if err := migrate.Apply(ctx, db, dialect); err != nil {
		return &StartupDatabaseError{Operation: "apply migrations", Cause: err}
	}
	plan, err := migrate.Plan(ctx, db, dialect)
	if err != nil {
		return &StartupDatabaseError{Operation: "verify migration plan", Cause: err}
	}
	if len(plan) != 0 {
		return &PendingMigrationsError{Count: len(plan)}
	}
	if err := migrate.VerifyLiveSchema(ctx, db, dialect); err != nil {
		return &StartupDatabaseError{Operation: "verify live schema", Cause: err}
	}
	return nil
}
