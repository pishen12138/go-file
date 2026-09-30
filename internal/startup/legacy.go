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

type migrationPreflight struct {
	pristine bool
	current  bool
}

// inspectMigrationPreflight classifies the database without mutating it. A
// catalog prefix is accepted only with the exact table inventory expected at
// that version; views, triggers, partial schemas, and unknown objects fail.
func inspectMigrationPreflight(ctx context.Context, db *sql.DB, dialect migrate.Dialect) (migrationPreflight, error) {
	if err := migrate.VerifyDatabaseSettings(ctx, db, dialect); err != nil {
		return migrationPreflight{}, &StartupDatabaseError{Operation: "verify database settings", Cause: err}
	}
	if err := RejectPreM2LegacyTables(ctx, db, dialect); err != nil {
		return migrationPreflight{}, err
	}
	if dialect == migrate.MySQL {
		if err := migrate.VerifyMySQLExecutableObjects(ctx, db); err != nil {
			return migrationPreflight{}, &StartupDatabaseError{Operation: "verify executable object inventory", Cause: err}
		}
	}
	objects, err := databaseObjects(ctx, db, dialect)
	if err != nil {
		return migrationPreflight{}, &StartupDatabaseError{Operation: "inspect database objects", Cause: err}
	}
	plan, err := migrate.Plan(ctx, db, dialect)
	if err != nil {
		return migrationPreflight{}, &StartupDatabaseError{Operation: "verify migration plan", Cause: err}
	}
	catalog := migrate.Catalog()
	applied := len(catalog) - len(plan)
	if applied < 0 || applied > len(catalog) {
		return migrationPreflight{}, ErrUnsafeInstallState
	}
	if applied == 0 {
		if len(objects) == 0 {
			return migrationPreflight{pristine: true}, nil
		}
		if dialect != migrate.MySQL || len(objects) != 1 || objects["schema_migrations"] != "table" {
			return migrationPreflight{}, ErrUnsafeInstallState
		}
		if err := migrate.VerifyEmptyLedgerSchema(ctx, db, dialect); err != nil {
			return migrationPreflight{}, &StartupDatabaseError{Operation: "verify empty migration ledger", Cause: err}
		}
		return migrationPreflight{pristine: true}, nil
	}
	expected := map[string]bool{
		"schema_migrations":     true,
		"m1_install_state":      true,
		"m1_users":              true,
		"m1_sessions":           true,
		"m1_api_tokens":         true,
		"m1_audit_head":         true,
		"m1_audit_events":       true,
		"m1_upload_intakes":     true,
		"m1_quota_reservations": true,
	}
	if dialect == migrate.SQLite {
		expected["schema_migration_lock"] = true
	}
	if applied >= 4 {
		expected["m2_resources"] = true
		expected["m2_resource_shares"] = true
	}
	if applied >= 5 {
		expected["m2_resource_projection_versions"] = true
	}
	if applied >= 6 {
		expected["m1_http_listener_control"] = true
	}
	if applied >= 7 {
		expected["m3_groups"] = true
		expected["m3_user_group_memberships"] = true
		expected["m3_user_policy_overrides"] = true
		expected["m3_api_tokens"] = true
		expected["m3_api_token_scopes"] = true
		expected["m3_api_token_authority"] = true
	}
	if applied >= 8 {
		expected["m4_folders"] = true
		expected["m4_blobs"] = true
		expected["m4_resources"] = true
		expected["m4_tags"] = true
		expected["m4_resource_tags"] = true
		expected["m4_content_authority"] = true
	}
	if applied >= 9 {
		expected["m5_publications"] = true
		expected["m5_publication_public_ids"] = true
		expected["m5_publication_heads"] = true
		expected["m5_publication_blocks"] = true
		expected["m5_publication_counters"] = true
		expected["m5_publication_access_events"] = true
	}
	if applied >= 10 {
		expected["m6_shares"] = true
		expected["m6_share_download_policies"] = true
		expected["m6_share_counters"] = true
		expected["m6_runtime_instances"] = true
		expected["m6_transfer_attempts"] = true
		expected["m6_share_access_events"] = true
		expected["m6_share_authority"] = true
	}
	if applied >= 11 {
		expected["storage_quota_accounts"] = true
		expected["storage_quota_reservations"] = true
		expected["storage_quota_objects"] = true
	}
	if applied >= 12 {
		expected["transfer_buckets"] = true
		expected["traffic_attempts"] = true
		expected["traffic_attempt_reservations"] = true
	}
	if applied >= 13 {
		expected["recycle_entries"] = true
		expected["purge_jobs"] = true
	}
	if applied >= 14 {
		expected["resource_derivatives"] = true
	}
	if applied >= 15 {
		expected["site_indexing_setting"] = true
	}
	if len(objects) != len(expected) {
		return migrationPreflight{}, ErrUnsafeInstallState
	}
	for name, kind := range objects {
		if kind != "table" || !expected[name] {
			return migrationPreflight{}, ErrUnsafeInstallState
		}
	}
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, dialect, applied); err != nil {
		return migrationPreflight{}, &StartupDatabaseError{Operation: "verify catalog prefix schema", Cause: err}
	}
	return migrationPreflight{current: applied == len(catalog)}, nil
}

func databaseObjects(ctx context.Context, db *sql.DB, dialect migrate.Dialect) (map[string]string, error) {
	var query string
	switch dialect {
	case migrate.SQLite:
		query = `SELECT name, type FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND type IN ('table', 'view', 'trigger')`
	case migrate.MySQL:
		query = `SELECT table_name, CASE WHEN table_type = 'BASE TABLE' THEN 'table' ELSE 'view' END FROM information_schema.tables WHERE table_schema = DATABASE()`
	default:
		return nil, &migrate.DialectError{Dialect: dialect}
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	objects := make(map[string]string)
	for rows.Next() {
		var name, kind string
		if err := rows.Scan(&name, &kind); err != nil {
			return nil, err
		}
		kind = strings.ToLower(kind)
		if name == "" || objects[name] != "" {
			return nil, ErrUnsafeInstallState
		}
		objects[name] = kind
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return objects, nil
}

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
	if _, err := inspectMigrationPreflight(ctx, db, dialect); err != nil {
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

// VerifyCurrentSchema applies no migration. Offline restore commands use it so
// schema migration and restored-data mutation remain separate operator steps.
func VerifyCurrentSchema(ctx context.Context, db *sql.DB, dialect migrate.Dialect) error {
	if err := migrate.VerifyDatabaseSettings(ctx, db, dialect); err != nil {
		return &StartupDatabaseError{Operation: "verify database settings", Cause: err}
	}
	if err := RejectPreM2LegacyTables(ctx, db, dialect); err != nil {
		return err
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
