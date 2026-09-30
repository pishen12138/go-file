package startup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"go-file/internal/migrate"

	_ "github.com/mattn/go-sqlite3"
)

func TestRejectPreM2LegacyTables(t *testing.T) {
	for _, table := range []string{"files", "images", "users", "options"} {
		t.Run(table, func(t *testing.T) {
			db := openStartupSQLite(t, true)
			mixedCase := strings.ToUpper(table[:1]) + table[1:]
			if _, err := db.Exec(`CREATE TABLE "` + mixedCase + `" (id INTEGER)`); err != nil {
				t.Fatal(err)
			}
			tablesBefore := startupTableCount(t, db)

			err := ApplyMigrations(context.Background(), db, migrate.SQLite)
			if !errors.Is(err, ErrPreM2LegacyTables) {
				t.Fatalf("ApplyMigrations error = %v, want ErrPreM2LegacyTables", err)
			}
			var legacyErr *LegacyTableError
			if !errors.As(err, &legacyErr) || legacyErr.Table != table {
				t.Fatalf("legacy error = %#v, want table %q", legacyErr, table)
			}
			if startupTableExists(t, db, "schema_migrations") {
				t.Fatal("legacy preflight created the migration ledger")
			}
			if tablesAfter := startupTableCount(t, db); tablesAfter != tablesBefore {
				t.Fatalf("legacy preflight changed table count from %d to %d", tablesBefore, tablesAfter)
			}
			for _, modern := range []string{"m1_install_state", "m1_users", "m1_api_tokens", "m1_upload_intakes", "m1_quota_reservations", "m1_audit_events"} {
				if startupTableExists(t, db, modern) {
					t.Errorf("legacy preflight created modern table %q", modern)
				}
			}
		})
	}
}

func TestRejectPreM2LegacyTablesAllowsOtherSchemas(t *testing.T) {
	db := openStartupSQLite(t, true)
	for _, table := range []string{"archive_files", "m1_users", "schema_migrations"} {
		if _, err := db.Exec(`CREATE TABLE "` + table + `" (id INTEGER)`); err != nil {
			t.Fatal(err)
		}
	}
	if err := RejectPreM2LegacyTables(context.Background(), db, migrate.SQLite); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyTableQueriesAreDialectSpecific(t *testing.T) {
	sqliteQuery, err := legacyTableQuery(migrate.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sqliteQuery, "sqlite_master") || strings.Contains(sqliteQuery, "information_schema") {
		t.Fatalf("unexpected SQLite query: %s", sqliteQuery)
	}

	mysqlQuery, err := legacyTableQuery(migrate.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mysqlQuery, "information_schema.tables") || !strings.Contains(mysqlQuery, "DATABASE()") {
		t.Fatalf("unexpected MySQL query: %s", mysqlQuery)
	}
	if _, err := legacyTableQuery(migrate.Dialect("postgres")); !errors.Is(err, migrate.ErrUnsupportedDialect) {
		t.Fatalf("unsupported dialect error = %v", err)
	}
}

func TestApplyMigrationsSQLiteAndReentry(t *testing.T) {
	db := openStartupSQLite(t, true)
	ctx := context.Background()
	if err := ApplyMigrations(ctx, db, migrate.SQLite); err != nil {
		t.Fatal(err)
	}
	preflight, err := inspectMigrationPreflight(ctx, db, migrate.SQLite)
	if err != nil || !preflight.current {
		t.Fatalf("second v9 preflight = %+v, %v; want current", preflight, err)
	}
	for _, table := range []string{
		"m3_groups", "m3_user_group_memberships", "m3_user_policy_overrides", "m3_api_tokens", "m3_api_token_scopes", "m3_api_token_authority",
		"m4_folders", "m4_blobs", "m4_resources", "m4_tags", "m4_resource_tags", "m4_content_authority",
		"m5_publications", "m5_publication_public_ids", "m5_publication_heads", "m5_publication_blocks", "m5_publication_counters", "m5_publication_access_events",
	} {
		if !startupTableExists(t, db, table) {
			t.Errorf("v9 inventory is missing %q", table)
		}
	}
	if err := ApplyMigrations(ctx, db, migrate.SQLite); err != nil {
		t.Fatalf("reentry: %v", err)
	}
	plan, err := migrate.Plan(ctx, db, migrate.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 0 {
		t.Fatalf("plan length = %d, want 0", len(plan))
	}
}

func TestApplyMigrationsPreservesDirtyError(t *testing.T) {
	db := openStartupSQLite(t, true)
	ctx := context.Background()
	if err := ApplyMigrations(ctx, db, migrate.SQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE schema_migrations SET dirty = 1 WHERE version = 1`); err != nil {
		t.Fatal(err)
	}

	err := ApplyMigrations(ctx, db, migrate.SQLite)
	if !errors.Is(err, migrate.ErrDirtyMigration) {
		t.Fatalf("ApplyMigrations error = %v, want ErrDirtyMigration", err)
	}
	if strings.Contains(err.Error(), "dirty migration") {
		t.Fatalf("safe startup error exposed its cause: %q", err)
	}
}

func TestApplyMigrationsBadSettingsDoNotMutate(t *testing.T) {
	db := openStartupSQLite(t, false)
	err := ApplyMigrations(context.Background(), db, migrate.SQLite)
	if !errors.Is(err, migrate.ErrDatabaseSettings) {
		t.Fatalf("ApplyMigrations error = %v, want ErrDatabaseSettings", err)
	}
	if startupTableCount(t, db) != 0 {
		t.Fatal("settings preflight mutated the database")
	}
}

func openStartupSQLite(t *testing.T, foreignKeys bool) *sql.DB {
	t.Helper()
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "startup.db"))
	values := url.Values{
		"mode":          {"rwc"},
		"_busy_timeout": {"30000"},
		"_journal_mode": {"WAL"},
		"_synchronous":  {"FULL"},
	}
	if foreignKeys {
		values.Set("_foreign_keys", "on")
	}
	db, err := sql.Open("sqlite3", "file:"+path+"?"+values.Encode())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(4)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func startupTableCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func startupTableExists(t *testing.T, db *sql.DB, table string) bool {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil {
		t.Fatal(fmt.Errorf("inspect table: %w", err))
	}
	return count != 0
}
