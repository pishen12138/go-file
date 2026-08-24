package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

type schemaQueryer interface {
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}

var schemaColumns = map[string][]string{
	"schema_migrations":               {"version", "name", "checksum", "dirty", "applied_at"},
	"schema_migration_lock":           {"id"},
	"m1_install_state":                {"id", "installed_at", "global_epoch", "created_at", "updated_at"},
	"m1_http_listener_control":        {"id", "contract_version", "operator_binding", "desired_state", "state_version", "projection_binding", "updated_at"},
	"m1_users":                        {"id", "username", "password_hash", "reset_required", "role", "status", "auth_version", "created_at", "updated_at"},
	"m1_sessions":                     {"id", "lookup_id", "secret_hmac", "csrf_hmac", "user_id", "idle_expires_at", "absolute_expires_at", "last_seen_at", "revoked_at", "auth_version", "global_epoch", "created_at"},
	"m1_api_tokens":                   {"id", "lookup_id", "secret_hmac", "key_id", "user_id", "auth_version", "name", "scopes", "expires_at", "revoked_at", "last_used_at", "created_at"},
	"m1_audit_head":                   {"id", "last_event_id", "last_event_hash", "anchor_hmac", "updated_at"},
	"m1_audit_events":                 {"event_id", "occurred_at", "actor_user_id", "auth_method", "target_type", "target_id", "action", "result", "reason", "request_id", "source_channel", "before_json", "after_json", "previous_hash", "event_hash"},
	"m1_upload_intakes":               {"id", "lookup_id", "user_id", "original_filename", "storage_key", "artifact_id", "content_type", "expected_size", "received_size", "content_sha256", "status", "expires_at", "created_at", "updated_at", "artifact_expected", "artifact_identity"},
	"m1_quota_reservations":           {"id", "intake_id", "user_id", "reserved_bytes", "expires_at", "released_at", "created_at"},
	"m2_resources":                    {"id", "owner_id", "status", "deleted_at", "created_at", "updated_at"},
	"m2_resource_projection_versions": {"resource_id", "binding_version"},
	"m2_resource_shares":              {"id", "resource_id", "creator_user_id", "token_hmac", "key_id", "expires_at", "revoked_at", "created_at", "updated_at"},
}

var requiredUniqueColumns = map[string][][]string{
	"m1_users":              {{"username"}},
	"m1_sessions":           {{"lookup_id"}},
	"m1_api_tokens":         {{"lookup_id"}},
	"m1_audit_events":       {{"event_hash"}},
	"m1_upload_intakes":     {{"lookup_id"}, {"storage_key"}, {"artifact_id"}},
	"m1_quota_reservations": {{"intake_id"}},
	"m2_resource_shares":    {{"token_hmac"}},
}

type foreignKeySpec struct {
	name, table, column, referencedTable, referencedColumn, onUpdate, onDelete string
}

type mysqlSchemaPrivilege struct {
	pattern   string
	privilege string
}

const (
	mysqlExecutableGuardSchema  = "gfp_guard"
	mysqlExecutableGuardRoutine = "executable_objects_v1"
	mysqlExecutableGuardMarker  = "gfp-executable-guard-v1"
	mysqlApplicationAccount     = "gfp_app@%"
)

var requiredMySQLSchemaPrivileges = map[string]bool{
	"ALTER":      true,
	"CREATE":     true,
	"DELETE":     true,
	"DROP":       true,
	"INDEX":      true,
	"INSERT":     true,
	"REFERENCES": true,
	"SELECT":     true,
	"UPDATE":     true,
}

var requiredMySQLGlobalPrivileges = map[string]bool{
	"SHOW_ROUTINE": true,
	"USAGE":        true,
}

var requiredForeignKeys = []foreignKeySpec{
	{name: "m1_sessions_user_fk", table: "m1_sessions", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
	{name: "m1_api_tokens_user_fk", table: "m1_api_tokens", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m1_upload_intakes_user_fk", table: "m1_upload_intakes", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
	{name: "m1_quota_reservations_intake_fk", table: "m1_quota_reservations", column: "intake_id", referencedTable: "m1_upload_intakes", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m1_quota_reservations_user_fk", table: "m1_quota_reservations", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
	{name: "m2_resources_intake_fk", table: "m2_resources", column: "id", referencedTable: "m1_upload_intakes", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m2_resources_owner_fk", table: "m2_resources", column: "owner_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m2_resource_shares_resource_fk", table: "m2_resource_shares", column: "resource_id", referencedTable: "m2_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m2_resource_shares_creator_fk", table: "m2_resource_shares", column: "creator_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m2_resource_projection_versions_resource_fk", table: "m2_resource_projection_versions", column: "resource_id", referencedTable: "m2_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
}

var requiredCheckFragments = map[string][]string{
	"m1_install_state":                {"id=1"},
	"m1_http_listener_control":        {"typeof(id)='integer'andid=1", "typeof(contract_version)='integer'andcontract_version=1", "typeof(operator_binding)='blob'andlength(operator_binding)=32", "typeof(desired_state)='text'anddesired_statein('enabled','disabled')", "typeof(state_version)='integer'andstate_version>0", "typeof(projection_binding)='blob'andlength(projection_binding)=32", "typeof(updated_at)='integer'andupdated_at>0"},
	"m1_audit_head":                   {"id=1"},
	"m1_users":                        {"reset_requiredin(0,1)", "rolein('admin','user')", "statusin('active','disabled')"},
	"m1_upload_intakes":               {"expected_size>=0", "received_size>=0", "statusin('reserved','staged','failed')", "artifact_expectedin(0,1)"},
	"m1_quota_reservations":           {"reserved_bytes>=0"},
	"m2_resources":                    {"statusin('active','deleted')", "(status='active'anddeleted_atisnull)or(status='deleted'anddeleted_atisnotnull)"},
	"m2_resource_projection_versions": {"binding_version=1"},
	"m2_resource_shares":              {"typeof(token_hmac)='blob'andlength(token_hmac)=32", "length(cast(key_idasblob))between1and64", "key_idnotglob'*[^ -~]*'"},
}

// VerifyLiveSchema validates the structures that enforce authentication,
// audit, intake, resource, and transaction invariants. It performs no writes.
func VerifyLiveSchema(ctx context.Context, db *sql.DB, dialect Dialect) error {
	if db == nil {
		return ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}
	if ctx == nil {
		return &SchemaDriftError{Object: "context", Detail: "nil context"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if dialect == SQLite {
		return verifySQLiteSchema(ctx, db)
	}
	return verifyMySQLSchema(ctx, db)
}

// VerifyCatalogPrefixSchema verifies the exact schema produced by the first
// applied migrations. Startup uses it before applying pending migrations so
// upgrade SQL never runs against an altered historical schema.
func VerifyCatalogPrefixSchema(ctx context.Context, db *sql.DB, dialect Dialect, applied int) error {
	if db == nil {
		return ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}
	if ctx == nil {
		return &SchemaDriftError{Object: "context", Detail: "nil context"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if applied < 1 || applied > len(initialCatalog) {
		return &SchemaDriftError{Object: "migration prefix", Detail: "applied version is outside the catalog"}
	}
	if dialect == SQLite {
		return verifySQLiteCatalogPrefix(ctx, db, applied)
	}
	return verifyMySQLCatalogPrefix(ctx, db, applied)
}

// VerifyEmptyLedgerSchema admits the only safe MySQL initialization residue:
// an exact, empty migration ledger left by an implicit DDL commit before v1.
func VerifyEmptyLedgerSchema(ctx context.Context, db *sql.DB, dialect Dialect) error {
	if db == nil {
		return ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}
	if ctx == nil {
		return &SchemaDriftError{Object: "context", Detail: "nil context"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if dialect != MySQL {
		return &SchemaDriftError{Object: "empty migration ledger", Detail: "resumable empty ledgers are supported only for MySQL implicit DDL commits"}
	}
	compatibility, err := InspectMySQLCompatibility(ctx, db)
	if err != nil {
		return err
	}
	if err := verifyMySQLExecutableObjectAuthority(ctx, db, compatibility); err != nil {
		return err
	}
	return verifyEmptyMySQLLedgerWith(ctx, db, compatibility)
}

func verifyEmptyMySQLLedgerWith(ctx context.Context, db schemaQueryer, compatibility MySQLCompatibility) error {
	rows, err := db.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("empty migration ledger", err)
	}
	defer rows.Close()
	var tables int
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			return schemaQueryError("empty migration ledger", err)
		}
		tables++
		if table != "schema_migrations" || !strings.EqualFold(engine, "InnoDB") || !strings.EqualFold(rowFormat, "Dynamic") || !strings.EqualFold(collation, "utf8mb4_bin") {
			return &SchemaDriftError{Object: "empty migration ledger", Detail: "table inventory or storage semantics differ"}
		}
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("empty migration ledger", err)
	}
	if tables != 1 {
		return &SchemaDriftError{Object: "empty migration ledger", Detail: "table inventory differs"}
	}
	var views, ledgerRows int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM information_schema.views WHERE table_schema = DATABASE()), (SELECT COUNT(*) FROM schema_migrations)`).Scan(&views, &ledgerRows); err != nil {
		return schemaQueryError("empty migration ledger", err)
	}
	if views != 0 || ledgerRows != 0 {
		return &SchemaDriftError{Object: "empty migration ledger", Detail: "ledger is not empty or an executable schema object is present"}
	}
	if err := verifyMySQLColumns(ctx, db, "schema_migrations", expectedMySQLColumns["schema_migrations"]); err != nil {
		return err
	}
	return verifyMySQLTableIndexes(ctx, db, "schema_migrations", expectedMySQLIndexes["schema_migrations"], compatibility)
}

func catalogPrefixTables(applied int, sqlite bool) []string {
	tables := []string{
		"m1_api_tokens", "m1_audit_events", "m1_audit_head", "m1_install_state", "m1_quota_reservations",
		"m1_sessions", "m1_upload_intakes", "m1_users", "schema_migrations",
	}
	if sqlite {
		tables = append(tables, "schema_migration_lock")
	}
	if applied >= 4 {
		tables = append(tables, "m2_resource_shares", "m2_resources")
	}
	if applied >= 5 {
		tables = append(tables, "m2_resource_projection_versions")
	}
	if applied >= 6 {
		tables = append(tables, "m1_http_listener_control")
	}
	sort.Strings(tables)
	return tables
}

func catalogPrefixColumns(applied int) map[string][]string {
	result := make(map[string][]string)
	for table, columns := range schemaColumns {
		if applied < 4 && strings.HasPrefix(table, "m2_") {
			continue
		}
		if applied < 5 && table == "m2_resource_projection_versions" {
			continue
		}
		if applied < 6 && table == "m1_http_listener_control" {
			continue
		}
		copyColumns := append([]string(nil), columns...)
		if table == "m1_upload_intakes" && applied < 3 {
			copyColumns = copyColumns[:len(copyColumns)-2]
		}
		result[table] = copyColumns
	}
	return result
}

func catalogPrefixForeignKeys(applied int) []foreignKeySpec {
	count := 5
	if applied >= 4 {
		count = 9
	}
	if applied >= 5 {
		count = len(requiredForeignKeys)
	}
	return append([]foreignKeySpec(nil), requiredForeignKeys[:count]...)
}

func verifySQLiteCatalogPrefix(ctx context.Context, db *sql.DB, applied int) error {
	return verifySQLiteCatalogPrefixWith(ctx, db, applied)
}

func verifySQLiteCatalogPrefixWith(ctx context.Context, db schemaQueryer, applied int) error {
	tables, err := queryStrings(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return schemaQueryError("tables", err)
	}
	if err := compareInventory("tables", tables, catalogPrefixTables(applied, true)); err != nil {
		return err
	}
	views, err := queryStrings(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'view' ORDER BY name`)
	if err != nil {
		return schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}
	triggers, err := queryStrings(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'trigger' ORDER BY name`)
	if err != nil {
		return schemaQueryError("triggers", err)
	}
	if len(triggers) != 0 {
		return &SchemaDriftError{Object: "triggers", Detail: "unexpected trigger present"}
	}
	expectedDDL, err := sqliteCatalogPrefixDefinitions(applied)
	if err != nil {
		return err
	}
	for table, columns := range catalogPrefixColumns(applied) {
		actualColumns, err := sqliteColumns(ctx, db, table)
		if err != nil {
			return err
		}
		if err := compareInventory(table+" columns", actualColumns, columns); err != nil {
			return err
		}
		var ddl string
		if err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
			return schemaQueryError(table+" definition", err)
		}
		want, ok := expectedDDL[table]
		if !ok || normalizeDDL(ddl) != normalizeDDL(want) {
			return &SchemaDriftError{Object: table, Detail: "table definition differs from applied catalog prefix"}
		}
	}
	if err := verifySQLiteIndexSet(ctx, db, catalogPrefixSQLiteIndexes(applied), catalogPrefixSQLiteIndexDefinitions(applied)); err != nil {
		return err
	}
	if err := verifySQLiteForeignKeySet(ctx, db, catalogPrefixColumns(applied), catalogPrefixForeignKeys(applied)); err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return schemaQueryError("foreign key check", err)
	}
	defer rows.Close()
	if rows.Next() {
		return &SchemaDriftError{Object: "foreign keys", Detail: "existing rows violate a foreign key"}
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("foreign key check", err)
	}
	var lockRows, lockMarker int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN id = 1 THEN 1 ELSE 0 END), 0) FROM schema_migration_lock`).Scan(&lockRows, &lockMarker); err != nil {
		return schemaQueryError("schema migration lock row", err)
	}
	if lockRows != 1 || lockMarker != 1 {
		return &SchemaDriftError{Object: "schema migration lock row", Detail: "lock row inventory differs"}
	}
	return verifySQLiteCatalogPrefixDomains(ctx, db, applied)
}

func verifySQLiteCatalogPrefixDomains(ctx context.Context, db schemaQueryer, applied int) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_install_state.id", query: `SELECT 1 FROM m1_install_state WHERE id <> 1 LIMIT 1`},
		{object: "m1_audit_head.id", query: `SELECT 1 FROM m1_audit_head WHERE id <> 1 LIMIT 1`},
		{object: "m1_users.reset_required", query: `SELECT 1 FROM m1_users WHERE reset_required NOT IN (0, 1) LIMIT 1`},
		{object: "m1_users.role", query: `SELECT 1 FROM m1_users WHERE role NOT IN ('admin', 'user') LIMIT 1`},
		{object: "m1_users.status", query: `SELECT 1 FROM m1_users WHERE status NOT IN ('active', 'disabled') LIMIT 1`},
		{object: "m1_upload_intakes.status", query: `SELECT 1 FROM m1_upload_intakes WHERE status NOT IN ('reserved', 'staged', 'failed') LIMIT 1`},
		{object: "m1_upload_intakes.expected_size", query: `SELECT 1 FROM m1_upload_intakes WHERE expected_size < 0 LIMIT 1`},
		{object: "m1_upload_intakes.received_size", query: `SELECT 1 FROM m1_upload_intakes WHERE received_size < 0 LIMIT 1`},
		{object: "m1_quota_reservations.reserved_bytes", query: `SELECT 1 FROM m1_quota_reservations WHERE reserved_bytes < 0 LIMIT 1`},
	}
	if applied >= 3 {
		checks = append(checks,
			struct{ object, query string }{object: "m1_upload_intakes.artifact_expected", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_expected NOT IN (0, 1) OR status = 'staged' AND artifact_expected <> 1 LIMIT 1`},
			struct{ object, query string }{object: "m1_upload_intakes.artifact_identity", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL AND (length(artifact_identity) <> 48 OR artifact_identity GLOB '*[^0-9a-f]*' OR status <> 'failed' AND artifact_expected <> 1) LIMIT 1`},
		)
	}
	if applied >= 4 {
		checks = append(checks,
			struct{ object, query string }{object: "m2_resources.state", query: `SELECT 1 FROM m2_resources WHERE status NOT IN ('active', 'deleted') OR status = 'active' AND deleted_at IS NOT NULL OR status = 'deleted' AND deleted_at IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.token_hmac", query: `SELECT 1 FROM m2_resource_shares WHERE typeof(token_hmac) <> 'blob' OR length(token_hmac) <> 32 LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.key_id", query: `SELECT 1 FROM m2_resource_shares WHERE typeof(key_id) <> 'text' OR length(CAST(key_id AS BLOB)) NOT BETWEEN 1 AND 64 OR key_id GLOB '*[^ -~]*' LIMIT 1`},
		)
	}
	if applied >= 5 {
		checks = append(checks, struct{ object, query string }{object: "m2_resource_projection_versions.binding_version", query: `SELECT 1 FROM m2_resource_projection_versions WHERE binding_version <> 1 LIMIT 1`})
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	if applied >= 6 {
		return verifyHTTPListenerControlDomain(ctx, db, SQLite)
	}
	return nil
}

func sqliteCatalogPrefixDefinitions(applied int) (map[string]string, error) {
	expected := map[string]string{"schema_migrations": sqliteLedgerSQL, "schema_migration_lock": sqliteLockSQL}
	for index := 0; index < applied; index++ {
		statements, err := initialCatalog[index].Statements(SQLite)
		if err != nil {
			return nil, err
		}
		for _, statement := range statements {
			for table := range catalogPrefixColumns(applied) {
				if strings.HasPrefix(statement, "CREATE TABLE "+table+" ") {
					expected[table] = statement
					continue
				}
				prefix := "ALTER TABLE " + table + " ADD COLUMN "
				if !strings.HasPrefix(statement, prefix) {
					continue
				}
				definition, ok := expected[table]
				if !ok {
					return nil, &SchemaDriftError{Object: table, Detail: "add-column migration precedes table creation"}
				}
				insertion := strings.LastIndex(definition, "\n    FOREIGN KEY")
				if insertion < 0 {
					insertion = strings.LastIndex(definition, ")")
				}
				if insertion < 0 {
					return nil, &SchemaDriftError{Object: table, Detail: "catalog table definition is malformed"}
				}
				expected[table] = definition[:insertion] + "\n    " + strings.TrimPrefix(statement, prefix) + "," + definition[insertion:]
			}
		}
	}
	return expected, nil
}

func catalogPrefixSQLiteIndexes(applied int) map[string][]indexSpec {
	result := make(map[string][]indexSpec)
	for table, indexes := range expectedSQLiteIndexes {
		if applied < 4 && strings.HasPrefix(table, "m2_") {
			continue
		}
		if applied < 5 && table == "m2_resource_projection_versions" {
			continue
		}
		if applied < 6 && table == "m1_http_listener_control" {
			continue
		}
		result[table] = append([]indexSpec(nil), indexes...)
	}
	return result
}

func catalogPrefixSQLiteIndexDefinitions(applied int) map[string]string {
	result := make(map[string]string)
	for _, migration := range initialCatalog[:applied] {
		for _, statement := range migration.sqlite {
			fields := strings.Fields(statement)
			if len(fields) >= 3 && strings.EqualFold(fields[0], "CREATE") && strings.EqualFold(fields[1], "INDEX") {
				result[fields[2]] = statement
			}
		}
	}
	return result
}

func verifySQLiteIndexSet(ctx context.Context, db schemaQueryer, expectedByTable map[string][]indexSpec, expectedDefinitions map[string]string) error {
	for table, expected := range expectedByTable {
		rows, err := db.QueryContext(ctx, `PRAGMA index_list("`+table+`")`)
		if err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		type sqliteIndex struct {
			name, origin string
			unique       bool
		}
		var indexes []sqliteIndex
		for rows.Next() {
			var sequence, unique, partial int
			var name, origin string
			if err := rows.Scan(&sequence, &name, &unique, &origin, &partial); err != nil {
				_ = rows.Close()
				return schemaQueryError(table+" indexes", err)
			}
			if partial != 0 {
				_ = rows.Close()
				return &SchemaDriftError{Object: table + " indexes", Detail: "partial index is not allowed"}
			}
			indexes = append(indexes, sqliteIndex{name: name, origin: origin, unique: unique == 1})
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		var actual []indexSpec
		for _, index := range indexes {
			columns, err := queryStrings(ctx, db, `SELECT name FROM pragma_index_info(?) ORDER BY seqno`, index.name)
			if err != nil {
				return schemaQueryError(table+" indexes", err)
			}
			name := ""
			if index.origin == "c" {
				name = index.name
				var definition string
				if err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?`, index.name).Scan(&definition); err != nil {
					return schemaQueryError(table+" indexes", err)
				}
				if normalizeDDL(definition) != normalizeDDL(expectedDefinitions[index.name]) {
					return &SchemaDriftError{Object: index.name, Detail: "index definition differs from applied catalog prefix"}
				}
			}
			actual = append(actual, indexSpec{name: name, unique: index.unique, columns: columns})
		}
		if err := compareIndexSpecs(table+" indexes", actual, expected, true); err != nil {
			return err
		}
	}
	return nil
}

func verifySQLiteForeignKeySet(ctx context.Context, db schemaQueryer, columns map[string][]string, expected []foreignKeySpec) error {
	var actual []foreignKeySpec
	for table := range columns {
		rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_list("`+table+`")`)
		if err != nil {
			return schemaQueryError(table+" foreign keys", err)
		}
		for rows.Next() {
			var id, sequence int
			var referencedTable, column, referencedColumn, onUpdate, onDelete, match string
			if err := rows.Scan(&id, &sequence, &referencedTable, &column, &referencedColumn, &onUpdate, &onDelete, &match); err != nil {
				_ = rows.Close()
				return schemaQueryError(table+" foreign keys", err)
			}
			actual = append(actual, foreignKeySpec{table: table, column: column, referencedTable: referencedTable, referencedColumn: referencedColumn, onUpdate: strings.ToUpper(onUpdate), onDelete: strings.ToUpper(onDelete)})
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" foreign keys", err)
		}
	}
	return compareForeignKeySet(actual, expected)
}

func verifyMySQLCatalogPrefix(ctx context.Context, db *sql.DB, applied int) error {
	compatibility, err := InspectMySQLCompatibility(ctx, db)
	if err != nil {
		return err
	}
	if err := verifyMySQLExecutableObjectAuthority(ctx, db, compatibility); err != nil {
		return err
	}
	return verifyMySQLCatalogPrefixWith(ctx, db, applied, compatibility)
}

func verifyMySQLCatalogPrefixWith(ctx context.Context, db schemaQueryer, applied int, compatibility MySQLCompatibility) error {
	rows, err := db.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("tables", err)
	}
	var tables []string
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			_ = rows.Close()
			return schemaQueryError("tables", err)
		}
		tables = append(tables, table)
		if !strings.EqualFold(engine, "InnoDB") || !strings.EqualFold(rowFormat, "Dynamic") || !strings.EqualFold(collation, "utf8mb4_bin") {
			_ = rows.Close()
			return &SchemaDriftError{Object: table, Detail: "table storage semantics differ from the catalog"}
		}
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError("tables", err)
	}
	if err := compareInventory("tables", tables, catalogPrefixTables(applied, false)); err != nil {
		return err
	}
	views, err := queryStrings(ctx, db, `SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}
	for table, expected := range catalogPrefixMySQLColumns(applied) {
		if err := verifyMySQLColumns(ctx, db, table, expected); err != nil {
			return err
		}
	}
	if err := verifyMySQLIndexSet(ctx, db, catalogPrefixMySQLIndexes(applied), compatibility); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeySet(ctx, db, catalogPrefixForeignKeys(applied)); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeyPrefixRows(ctx, db, applied); err != nil {
		return err
	}
	if compatibility.EnforcedCheckConstraint && applied < 4 {
		var checkCount int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.table_constraints WHERE table_schema = DATABASE() AND constraint_type = 'CHECK'`).Scan(&checkCount); err != nil {
			return schemaQueryError("checks", err)
		}
		if checkCount != 0 {
			return &SchemaDriftError{Object: "checks", Detail: "unexpected check constraint present before resource migration"}
		}
	}
	if compatibility.EnforcedCheckConstraint && applied >= 4 {
		if err := verifyMySQLChecksForVersion(ctx, db, applied); err != nil {
			return err
		}
	}
	return verifyMySQLCatalogPrefixDomains(ctx, db, applied)
}

func catalogPrefixMySQLColumns(applied int) map[string][]mysqlColumnSpec {
	result := make(map[string][]mysqlColumnSpec)
	for table, columns := range expectedMySQLColumns {
		if applied < 4 && strings.HasPrefix(table, "m2_") {
			continue
		}
		if applied < 5 && table == "m2_resource_projection_versions" {
			continue
		}
		if applied < 6 && table == "m1_http_listener_control" {
			continue
		}
		copyColumns := append([]mysqlColumnSpec(nil), columns...)
		if table == "m1_api_tokens" && applied < 2 {
			copyColumns[8].nullable = true
		}
		if table == "m1_upload_intakes" && applied < 3 {
			copyColumns = copyColumns[:len(copyColumns)-2]
		}
		result[table] = copyColumns
	}
	return result
}

func catalogPrefixMySQLIndexes(applied int) map[string][]indexSpec {
	result := make(map[string][]indexSpec)
	for table, indexes := range expectedMySQLIndexes {
		if applied < 4 && strings.HasPrefix(table, "m2_") {
			continue
		}
		if applied < 5 && table == "m2_resource_projection_versions" {
			continue
		}
		if applied < 6 && table == "m1_http_listener_control" {
			continue
		}
		result[table] = append([]indexSpec(nil), indexes...)
	}
	return result
}

func verifyMySQLIndexSet(ctx context.Context, db schemaQueryer, expectedByTable map[string][]indexSpec, compatibility MySQLCompatibility) error {
	for table, expected := range expectedByTable {
		if err := verifyMySQLTableIndexes(ctx, db, table, expected, compatibility); err != nil {
			return err
		}
	}
	return nil
}

func verifyMySQLForeignKeySet(ctx context.Context, db schemaQueryer, expected []foreignKeySpec) error {
	rows, err := db.QueryContext(ctx, `SELECT k.constraint_name, k.table_name, k.column_name, k.referenced_table_schema, k.referenced_table_name, k.referenced_column_name, DATABASE(), r.update_rule, r.delete_rule FROM information_schema.key_column_usage k JOIN information_schema.referential_constraints r ON r.constraint_schema = k.constraint_schema AND r.constraint_name = k.constraint_name WHERE k.table_schema = DATABASE() AND k.referenced_table_name IS NOT NULL ORDER BY k.table_name, k.constraint_name, k.ordinal_position`)
	if err != nil {
		return schemaQueryError("foreign keys", err)
	}
	defer rows.Close()
	var actual []foreignKeySpec
	for rows.Next() {
		var spec foreignKeySpec
		var referencedSchema, currentSchema string
		if err := rows.Scan(&spec.name, &spec.table, &spec.column, &referencedSchema, &spec.referencedTable, &spec.referencedColumn, &currentSchema, &spec.onUpdate, &spec.onDelete); err != nil {
			return schemaQueryError("foreign keys", err)
		}
		if referencedSchema != currentSchema {
			return &SchemaDriftError{Object: "foreign keys", Detail: "cross-schema reference present"}
		}
		actual = append(actual, spec)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("foreign keys", err)
	}
	return compareMySQLForeignKeySet(actual, expected)
}

func verifyMySQLForeignKeyPrefixRows(ctx context.Context, db schemaQueryer, applied int) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_sessions.user_id", query: `SELECT 1 FROM m1_sessions child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_api_tokens.user_id", query: `SELECT 1 FROM m1_api_tokens child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_upload_intakes.user_id", query: `SELECT 1 FROM m1_upload_intakes child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_quota_reservations.intake_id", query: `SELECT 1 FROM m1_quota_reservations child LEFT JOIN m1_upload_intakes parent ON parent.id = child.intake_id WHERE parent.id IS NULL LIMIT 1`},
		{object: "m1_quota_reservations.user_id", query: `SELECT 1 FROM m1_quota_reservations child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
	}
	if applied >= 4 {
		checks = append(checks,
			struct{ object, query string }{object: "m2_resources.id", query: `SELECT 1 FROM m2_resources child LEFT JOIN m1_upload_intakes parent ON parent.id = child.id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resources.owner_id", query: `SELECT 1 FROM m2_resources child LEFT JOIN m1_users parent ON parent.id = child.owner_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.resource_id", query: `SELECT 1 FROM m2_resource_shares child LEFT JOIN m2_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.creator_user_id", query: `SELECT 1 FROM m2_resource_shares child LEFT JOIN m1_users parent ON parent.id = child.creator_user_id WHERE parent.id IS NULL LIMIT 1`},
		)
	}
	if applied >= 5 {
		checks = append(checks, struct{ object, query string }{object: "m2_resource_projection_versions.resource_id", query: `SELECT 1 FROM m2_resource_projection_versions child LEFT JOIN m2_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`})
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row violates foreign key"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" rows", err)
		}
	}
	return nil
}

func verifyMySQLCatalogPrefixDomains(ctx context.Context, db schemaQueryer, applied int) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_install_state.id", query: `SELECT 1 FROM m1_install_state WHERE id <> '1' LIMIT 1`},
		{object: "m1_audit_head.id", query: `SELECT 1 FROM m1_audit_head WHERE id <> '1' LIMIT 1`},
		{object: "m1_users.reset_required", query: `SELECT 1 FROM m1_users WHERE reset_required NOT IN ('0', '1') LIMIT 1`},
		{object: "m1_users.role", query: `SELECT 1 FROM m1_users WHERE role NOT IN ('admin', 'user') LIMIT 1`},
		{object: "m1_users.status", query: `SELECT 1 FROM m1_users WHERE status NOT IN ('active', 'disabled') LIMIT 1`},
		{object: "m1_upload_intakes.status", query: `SELECT 1 FROM m1_upload_intakes WHERE status NOT IN ('reserved', 'staged', 'failed') LIMIT 1`},
		{object: "m1_upload_intakes.expected_size", query: `SELECT 1 FROM m1_upload_intakes WHERE expected_size > 9223372036854775807 LIMIT 1`},
		{object: "m1_upload_intakes.received_size", query: `SELECT 1 FROM m1_upload_intakes WHERE received_size > 9223372036854775807 LIMIT 1`},
		{object: "m1_quota_reservations.reserved_bytes", query: `SELECT 1 FROM m1_quota_reservations WHERE reserved_bytes > 9223372036854775807 LIMIT 1`},
	}
	if applied >= 3 {
		checks = append(checks,
			struct{ object, query string }{object: "m1_upload_intakes.artifact_expected", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_expected NOT IN ('0', '1') OR status = 'staged' AND artifact_expected <> '1' LIMIT 1`},
			struct{ object, query string }{object: "m1_upload_intakes.artifact_identity", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL AND (CHAR_LENGTH(artifact_identity) <> 48 OR artifact_identity <> LOWER(artifact_identity) OR artifact_identity REGEXP '[^0-9a-f]' OR status <> 'failed' AND artifact_expected <> '1') LIMIT 1`},
		)
	}
	if applied >= 4 {
		checks = append(checks,
			struct{ object, query string }{object: "m2_resources.state", query: `SELECT 1 FROM m2_resources WHERE status NOT IN ('active', 'deleted') OR status = 'active' AND deleted_at IS NOT NULL OR status = 'deleted' AND deleted_at IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.token_hmac", query: `SELECT 1 FROM m2_resource_shares WHERE OCTET_LENGTH(token_hmac) <> 32 LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.key_id", query: `SELECT 1 FROM m2_resource_shares WHERE CHAR_LENGTH(key_id) NOT BETWEEN 1 AND 64 LIMIT 1`},
		)
	}
	if applied >= 5 {
		checks = append(checks, struct{ object, query string }{object: "m2_resource_projection_versions.binding_version", query: `SELECT 1 FROM m2_resource_projection_versions WHERE binding_version <> 1 LIMIT 1`})
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	if applied >= 6 {
		return verifyHTTPListenerControlDomain(ctx, db, MySQL)
	}
	return nil
}

func verifyHTTPListenerControlDomain(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	query := `SELECT 1 FROM m1_http_listener_control WHERE typeof(id) <> 'integer' OR id <> 1 OR typeof(contract_version) <> 'integer' OR contract_version <> 1 OR typeof(operator_binding) <> 'blob' OR length(operator_binding) <> 32 OR typeof(desired_state) <> 'text' OR desired_state NOT IN ('enabled', 'disabled') OR typeof(state_version) <> 'integer' OR state_version <= 0 OR typeof(projection_binding) <> 'blob' OR length(projection_binding) <> 32 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`
	if dialect == MySQL {
		query = `SELECT 1 FROM m1_http_listener_control WHERE id <> '1' OR contract_version <> '1' OR LENGTH(operator_binding) <> 32 OR desired_state NOT IN ('enabled', 'disabled') OR state_version <= 0 OR LENGTH(projection_binding) <> 32 OR updated_at <= 0 LIMIT 1`
	}
	var present int
	err := db.QueryRowContext(ctx, query).Scan(&present)
	if err == nil {
		return &SchemaDriftError{Object: "m1_http_listener_control", Detail: "existing row is outside the supported domain"}
	}
	if err != sql.ErrNoRows {
		return schemaQueryError("m1_http_listener_control domain", err)
	}
	return nil
}

func verifySQLiteSchema(ctx context.Context, db *sql.DB) error {
	return verifySQLiteCatalogPrefixWith(ctx, db, len(initialCatalog))
}

func verifySQLiteDataDomains(ctx context.Context, db *sql.DB) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_upload_intakes.artifact_expected", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_expected NOT IN (0, 1) OR status = 'staged' AND artifact_expected <> 1 LIMIT 1`},
		{object: "m1_upload_intakes.artifact_identity", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL AND (length(artifact_identity) <> 48 OR artifact_identity GLOB '*[^0-9a-f]*' OR status <> 'failed' AND artifact_expected <> 1) LIMIT 1`},
		{object: "m2_resources.state", query: `SELECT 1 FROM m2_resources WHERE status NOT IN ('active', 'deleted') OR status = 'active' AND deleted_at IS NOT NULL OR status = 'deleted' AND deleted_at IS NULL LIMIT 1`},
		{object: "m2_resource_projection_versions.binding_version", query: `SELECT 1 FROM m2_resource_projection_versions WHERE binding_version <> 1 LIMIT 1`},
		{object: "m2_resource_shares.token_hmac", query: `SELECT 1 FROM m2_resource_shares WHERE typeof(token_hmac) <> 'blob' OR length(token_hmac) <> 32 LIMIT 1`},
		{object: "m2_resource_shares.key_id", query: `SELECT 1 FROM m2_resource_shares WHERE typeof(key_id) <> 'text' OR length(CAST(key_id AS BLOB)) NOT BETWEEN 1 AND 64 OR key_id GLOB '*[^ -~]*' LIMIT 1`},
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	return verifyHTTPListenerControlDomain(ctx, db, SQLite)
}

func verifyMySQLSchema(ctx context.Context, db *sql.DB) error {
	compatibility, err := InspectMySQLCompatibility(ctx, db)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("tables", err)
	}
	var tables []string
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			rows.Close()
			return schemaQueryError("tables", err)
		}
		tables = append(tables, table)
		if !strings.EqualFold(engine, "InnoDB") {
			rows.Close()
			return &SchemaDriftError{Object: table, Detail: "engine is not InnoDB"}
		}
		if !strings.EqualFold(rowFormat, "Dynamic") {
			rows.Close()
			return &SchemaDriftError{Object: table, Detail: "row format is not DYNAMIC"}
		}
		if !strings.EqualFold(collation, "utf8mb4_bin") {
			rows.Close()
			return &SchemaDriftError{Object: table, Detail: "table collation is not utf8mb4_bin"}
		}
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError("tables", err)
	}
	if err := compareInventory("tables", tables, expectedTables(false)); err != nil {
		return err
	}
	views, err := queryStrings(ctx, db, `SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}
	if err := verifyMySQLExecutableObjectAuthority(ctx, db, compatibility); err != nil {
		return err
	}
	for table, expected := range expectedMySQLColumns {
		if err := verifyMySQLColumns(ctx, db, table, expected); err != nil {
			return err
		}
	}
	if err := verifyMySQLIndexInventory(ctx, db, compatibility); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeys(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeyRows(ctx, db); err != nil {
		return err
	}
	if compatibility.EnforcedCheckConstraint {
		if err := verifyMySQLChecks(ctx, db); err != nil {
			return err
		}
	}
	return verifyMySQLDataDomains(ctx, db)
}

// VerifyMySQLExecutableObjects authenticates the metadata authority used to
// reject executable objects which MySQL otherwise filters by caller privilege.
// It performs no writes.
func VerifyMySQLExecutableObjects(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return ErrNilDatabase
	}
	compatibility, err := InspectMySQLCompatibility(ctx, db)
	if err != nil {
		return err
	}
	return verifyMySQLExecutableObjectAuthority(ctx, db, compatibility)
}

func verifyMySQLExecutableObjectAuthority(ctx context.Context, db *sql.DB, compatibility MySQLCompatibility) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	defer conn.Close()
	return verifyMySQLExecutableObjectAuthorityConn(ctx, conn, compatibility)
}

func verifyMySQLExecutableObjectAuthorityConn(ctx context.Context, conn *sql.Conn, compatibility MySQLCompatibility) error {
	if compatibility.Major != 8 || compatibility.Minor != 4 {
		return &DatabaseSettingsError{
			Dialect: MySQL, Setting: "executable object guard", Expected: "Oracle MySQL 8.4.x", Actual: fmt.Sprintf("%d.%d.%d", compatibility.Major, compatibility.Minor, compatibility.Patch),
		}
	}
	partialRevokesAvailable := compatibility.Major > 8 || compatibility.Major == 8 && (compatibility.Minor > 0 || compatibility.Patch >= 16)
	var currentUser, database, currentRole string
	var partialRevokesValue int
	var err error
	if partialRevokesAvailable {
		err = conn.QueryRowContext(ctx, `SELECT CURRENT_USER(), DATABASE(), CURRENT_ROLE(), @@GLOBAL.partial_revokes`).Scan(&currentUser, &database, &currentRole, &partialRevokesValue)
	} else {
		err = conn.QueryRowContext(ctx, `SELECT CURRENT_USER(), DATABASE(), CURRENT_ROLE()`).Scan(&currentUser, &database, &currentRole)
	}
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	grantee, ok := mysqlCurrentGrantee(currentUser)
	if !ok {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account identity is not canonical"}
	}
	if currentUser != mysqlApplicationAccount {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account identity differs from the deployment contract"}
	}
	if !safeMySQLGuardDatabase(database) {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database name is outside the guard contract"}
	}
	if !strings.EqualFold(strings.TrimSpace(currentRole), "NONE") {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account has an active role"}
	}
	if partialRevokesValue != 0 && partialRevokesValue != 1 {
		return &SchemaDriftError{Object: "executable object authority", Detail: "partial_revokes setting is invalid"}
	}
	partialRevokes := partialRevokesValue == 1
	query := `SELECT table_schema, privilege_type, is_grantable FROM information_schema.schema_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY) ORDER BY CAST(table_schema AS BINARY), privilege_type`
	if partialRevokesAvailable {
		query = `SELECT table_schema, privilege_type, is_grantable, @@GLOBAL.partial_revokes FROM information_schema.schema_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY) ORDER BY CAST(table_schema AS BINARY), privilege_type`
	}
	rows, err := conn.QueryContext(ctx, query, grantee)
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	defer rows.Close()
	var privileges []mysqlSchemaPrivilege
	for rows.Next() {
		var privilege mysqlSchemaPrivilege
		var grantable string
		if partialRevokesAvailable {
			var observedPartialRevokes int
			err = rows.Scan(&privilege.pattern, &privilege.privilege, &grantable, &observedPartialRevokes)
			if err == nil && observedPartialRevokes != partialRevokesValue {
				return &SchemaDriftError{Object: "executable object authority", Detail: "partial_revokes changed during verification"}
			}
		} else {
			err = rows.Scan(&privilege.pattern, &privilege.privilege, &grantable)
		}
		if err != nil {
			return schemaQueryError("executable object authority", err)
		}
		if !strings.EqualFold(grantable, "NO") {
			return &SchemaDriftError{Object: "executable object authority", Detail: "database account has a grant option"}
		}
		privileges = append(privileges, privilege)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	globalRows, err := conn.QueryContext(ctx, `SELECT privilege_type, is_grantable FROM information_schema.user_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY) ORDER BY privilege_type`, grantee)
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	var globalPrivileges []string
	for globalRows.Next() {
		var privilege, grantable string
		if err := globalRows.Scan(&privilege, &grantable); err != nil {
			_ = globalRows.Close()
			return schemaQueryError("executable object authority", err)
		}
		if !strings.EqualFold(grantable, "NO") {
			_ = globalRows.Close()
			return &SchemaDriftError{Object: "executable object authority", Detail: "database account has a grant option"}
		}
		globalPrivileges = append(globalPrivileges, privilege)
	}
	if err := globalRows.Close(); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	var tablePrivileges, columnPrivileges, applicableRoles int
	if err := conn.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM information_schema.table_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY)), (SELECT COUNT(*) FROM information_schema.column_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY)), (SELECT COUNT(*) FROM information_schema.applicable_roles)`, grantee, grantee).Scan(&tablePrivileges, &columnPrivileges, &applicableRoles); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	if tablePrivileges != 0 || columnPrivileges != 0 || applicableRoles != 0 {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account has table, column, or role authority outside the contract"}
	}
	grantRows, err := conn.QueryContext(ctx, `SHOW GRANTS`)
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	var grantStatements []string
	for grantRows.Next() {
		var statement string
		if err := grantRows.Scan(&statement); err != nil {
			_ = grantRows.Close()
			return schemaQueryError("executable object authority", err)
		}
		grantStatements = append(grantStatements, statement)
	}
	if err := grantRows.Close(); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	if !mysqlHasExactGrantStatements(grantStatements, database, partialRevokes) {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account grant statements differ from the deployment contract"}
	}
	if partialRevokesAvailable {
		var finalPartialRevokes int
		if err := conn.QueryRowContext(ctx, `SELECT @@GLOBAL.partial_revokes`).Scan(&finalPartialRevokes); err != nil {
			return schemaQueryError("executable object authority", err)
		}
		if finalPartialRevokes != partialRevokesValue {
			return &SchemaDriftError{Object: "executable object authority", Detail: "partial_revokes changed during verification"}
		}
	}
	if !mysqlHasExactSchemaPrivileges(privileges, database, partialRevokes) || !sameStringSet(globalPrivileges, requiredMySQLGlobalPrivileges) {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account privilege inventory differs from the deployment contract"}
	}
	if err := verifyMySQLGuardRoutine(ctx, conn, database); err != nil {
		return err
	}
	return verifyMySQLExecutableObjectInventory(ctx, conn, database)
}

func mysqlHasExactSchemaPrivileges(privileges []mysqlSchemaPrivilege, database string, partialRevokes bool) bool {
	matchingPatterns := make(map[string][]string)
	for _, privilege := range privileges {
		if !mysqlSchemaGrantMatches(privilege.pattern, database, partialRevokes) && !mysqlSchemaGrantMatches(privilege.pattern, mysqlExecutableGuardSchema, partialRevokes) {
			return false
		}
		matchingPatterns[privilege.pattern] = append(matchingPatterns[privilege.pattern], privilege.privilege)
	}
	if len(matchingPatterns) != 2 {
		return false
	}
	appMatches, guardMatches := 0, 0
	for pattern, privileges := range matchingPatterns {
		switch {
		case mysqlSchemaGrantMatches(pattern, database, partialRevokes):
			if !sameStringSet(privileges, requiredMySQLSchemaPrivileges) {
				return false
			}
			appMatches++
		case mysqlSchemaGrantMatches(pattern, mysqlExecutableGuardSchema, partialRevokes):
			if !sameStringSet(privileges, map[string]bool{"EXECUTE": true}) {
				return false
			}
			guardMatches++
		default:
			return false
		}
	}
	return appMatches == 1 && guardMatches == 1
}

func sameStringSet(actual []string, expected map[string]bool) bool {
	if len(actual) != len(expected) {
		return false
	}
	seen := make(map[string]bool, len(actual))
	for _, value := range actual {
		value = strings.ToUpper(value)
		if !expected[value] || seen[value] {
			return false
		}
		seen[value] = true
	}
	return true
}

func mysqlHasExactGrantStatements(actual []string, database string, partialRevokes bool) bool {
	if !safeMySQLGuardDatabase(database) {
		return false
	}
	appSchema := mysqlGrantSchemaPattern(database, partialRevokes)
	guardSchema := mysqlGrantSchemaPattern(mysqlExecutableGuardSchema, partialRevokes)
	account := "`gfp_app`@`%`"
	expected := map[string]bool{
		"GRANT USAGE ON *.* TO " + account:        true,
		"GRANT SHOW_ROUTINE ON *.* TO " + account: true,
		"GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, DROP, REFERENCES, INDEX, ALTER ON `" + appSchema + "`.* TO " + account: true,
		"GRANT EXECUTE ON `" + guardSchema + "`.* TO " + account:                                                              true,
	}
	return sameExactStringSet(actual, expected)
}

func mysqlGrantSchemaPattern(database string, partialRevokes bool) string {
	if partialRevokes {
		return database
	}
	return strings.ReplaceAll(database, "_", `\_`)
}

func sameExactStringSet(actual []string, expected map[string]bool) bool {
	if len(actual) != len(expected) {
		return false
	}
	seen := make(map[string]bool, len(actual))
	for _, value := range actual {
		if !expected[value] || seen[value] {
			return false
		}
		seen[value] = true
	}
	return true
}

func safeMySQLGuardDatabase(database string) bool {
	if database == "" || len(database) > 64 {
		return false
	}
	for index := 0; index < len(database); index++ {
		character := database[index]
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character == '_' {
			continue
		}
		return false
	}
	return true
}

func mysqlGuardRoutineBody(database string) string {
	return `SELECT '` + database + `' AS guarded_schema, '` + mysqlExecutableGuardMarker + `' AS object_name, 'guard' AS object_type
  UNION ALL SELECT '` + database + `', trigger_name, 'trigger' FROM information_schema.triggers WHERE BINARY trigger_schema = BINARY '` + database + `'
  UNION ALL SELECT '` + database + `', event_name, 'event' FROM information_schema.events WHERE BINARY event_schema = BINARY '` + database + `'
  UNION ALL SELECT '` + database + `', routine_name, LOWER(routine_type) FROM information_schema.routines WHERE BINARY routine_schema = BINARY '` + database + `'`
}

func mysqlGuardRoutineDefinitionMatches(actual, database string) bool {
	actual = normalizeDDL(actual)
	expected := normalizeDDL(mysqlGuardRoutineBody(database))
	return actual == expected || strings.TrimSuffix(actual, ";") == expected && strings.HasSuffix(actual, ";")
}

func verifyMySQLGuardRoutine(ctx context.Context, db schemaQueryer, database string) error {
	var routineType, routineBody, securityType, dataAccess, deterministic, definer string
	var definition sql.NullString
	err := db.QueryRowContext(ctx, `SELECT routine_type, routine_body, security_type, sql_data_access, is_deterministic, definer, routine_definition FROM information_schema.routines WHERE routine_schema = ? AND routine_name = ?`, mysqlExecutableGuardSchema, mysqlExecutableGuardRoutine).Scan(&routineType, &routineBody, &securityType, &dataAccess, &deterministic, &definer, &definition)
	if err != nil {
		return schemaQueryError("executable object guard", err)
	}
	if !strings.EqualFold(routineType, "PROCEDURE") || !strings.EqualFold(routineBody, "SQL") || !strings.EqualFold(securityType, "DEFINER") || !strings.EqualFold(dataAccess, "READS SQL DATA") || !strings.EqualFold(deterministic, "NO") || definer != "root@localhost" || !definition.Valid || !mysqlGuardRoutineDefinitionMatches(definition.String, database) {
		return &SchemaDriftError{Object: "executable object guard", Detail: "guard routine definition or authority differs"}
	}
	return nil
}

func verifyMySQLExecutableObjectInventory(ctx context.Context, db schemaQueryer, database string) error {
	rows, err := db.QueryContext(ctx, `CALL `+mysqlExecutableGuardSchema+`.`+mysqlExecutableGuardRoutine+`()`) // Identifiers are repository constants.
	if err != nil {
		return schemaQueryError("executable objects", err)
	}
	defer rows.Close()
	return verifyMySQLExecutableObjectRows(rows, database)
}

func verifyMySQLExecutableObjectRows(rows *sql.Rows, database string) error {
	columns, err := rows.Columns()
	if err != nil || len(columns) != 3 || columns[0] != "guarded_schema" || columns[1] != "object_name" || columns[2] != "object_type" {
		return &SchemaDriftError{Object: "executable objects", Detail: "guard result schema differs"}
	}
	guardRows := 0
	for rows.Next() {
		var guardedSchema, objectName, objectType string
		if err := rows.Scan(&guardedSchema, &objectName, &objectType); err != nil {
			return schemaQueryError("executable objects", err)
		}
		if guardedSchema == database && objectName == mysqlExecutableGuardMarker && objectType == "guard" {
			guardRows++
			continue
		}
		return &SchemaDriftError{Object: "executable objects", Detail: "unexpected trigger, event, procedure, or function present"}
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("executable objects", err)
	}
	if guardRows != 1 {
		return &SchemaDriftError{Object: "executable objects", Detail: "guard sentinel inventory differs"}
	}
	return nil
}

func mysqlSchemaGrantMatches(pattern, database string, partialRevokes bool) bool {
	if pattern == "" || database == "" || !utf8.ValidString(pattern) || !utf8.ValidString(database) {
		return false
	}
	if partialRevokes {
		return pattern == database
	}
	literal := make([]byte, 0, len(pattern))
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '_', '%':
			return false
		case '\\':
			if i+1 == len(pattern) {
				literal = append(literal, pattern[i])
				continue
			}
			i++
			literal = append(literal, pattern[i])
		default:
			literal = append(literal, pattern[i])
		}
	}
	return string(literal) == database
}

func mysqlCurrentGrantee(currentUser string) (string, bool) {
	separator := strings.LastIndexByte(currentUser, '@')
	if separator <= 0 || separator == len(currentUser)-1 || strings.ContainsAny(currentUser, "'\\\x00") {
		return "", false
	}
	return "'" + currentUser[:separator] + "'@'" + currentUser[separator+1:] + "'", true
}

func verifySQLiteTableDefinitions(ctx context.Context, db *sql.DB) error {
	expected := map[string]string{
		"schema_migrations":     sqliteLedgerSQL,
		"schema_migration_lock": sqliteLockSQL,
	}
	for _, migration := range Catalog() {
		statements, err := migration.Statements(SQLite)
		if err != nil {
			return schemaQueryError("SQLite catalog", err)
		}
		for _, statement := range statements {
			for table := range schemaColumns {
				if strings.HasPrefix(statement, "CREATE TABLE "+table+" ") {
					expected[table] = statement
					continue
				}
				prefix := "ALTER TABLE " + table + " ADD COLUMN "
				if strings.HasPrefix(statement, prefix) {
					definition, ok := expected[table]
					if !ok {
						return &SchemaDriftError{Object: table, Detail: "add-column migration precedes table creation"}
					}
					insertion := strings.LastIndex(definition, "\n    FOREIGN KEY")
					if insertion < 0 {
						insertion = strings.LastIndex(definition, ")")
					}
					if insertion < 0 {
						return &SchemaDriftError{Object: table, Detail: "catalog table definition is malformed"}
					}
					expected[table] = definition[:insertion] + "\n    " + strings.TrimPrefix(statement, prefix) + "," + definition[insertion:]
				}
			}
		}
	}
	for table := range schemaColumns {
		var ddl string
		if err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
			return schemaQueryError(table+" definition", err)
		}
		want, ok := expected[table]
		if !ok || normalizeDDL(ddl) != normalizeDDL(want) {
			return &SchemaDriftError{Object: table, Detail: fmt.Sprintf("table definition differs: want %s got %s", normalizeDDL(want), normalizeDDL(ddl))}
		}
	}
	return nil
}

func expectedTables(sqlite bool) []string {
	tables := make([]string, 0, len(schemaColumns))
	for table := range schemaColumns {
		if !sqlite && table == "schema_migration_lock" {
			continue
		}
		tables = append(tables, table)
	}
	sort.Strings(tables)
	return tables
}

func queryStrings(ctx context.Context, db schemaQueryer, query string, arguments ...interface{}) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func sqliteColumns(ctx context.Context, db schemaQueryer, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info("`+table+`")`)
	if err != nil {
		return nil, schemaQueryError(table+" columns", err)
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var cid, notNull, primary int
		var name, dataType string
		var defaultValue interface{}
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primary); err != nil {
			return nil, schemaQueryError(table+" columns", err)
		}
		columns = append(columns, name)
	}
	return columns, rows.Err()
}

func verifyMySQLColumns(ctx context.Context, db schemaQueryer, table string, expected []mysqlColumnSpec) error {
	rows, err := db.QueryContext(ctx, `SELECT column_name, column_type, is_nullable, column_default, extra, character_set_name, collation_name FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? ORDER BY ordinal_position`, table)
	if err != nil {
		return schemaQueryError(table+" columns", err)
	}
	defer rows.Close()
	actual := make([]mysqlColumnSpec, 0, len(expected))
	for rows.Next() {
		var spec mysqlColumnSpec
		var nullable string
		var defaultValue, charset, collation sql.NullString
		if err := rows.Scan(&spec.name, &spec.columnType, &nullable, &defaultValue, &spec.extra, &charset, &collation); err != nil {
			return schemaQueryError(table+" columns", err)
		}
		spec.columnType, spec.extra = normalizeMySQLColumnType(spec.columnType), strings.ToLower(spec.extra)
		spec.nullable = strings.EqualFold(nullable, "YES")
		spec.hasDefault = defaultValue.Valid
		if defaultValue.Valid {
			spec.defaultValue = defaultValue.String
		}
		if charset.Valid {
			spec.charset = strings.ToLower(charset.String)
		}
		if collation.Valid {
			spec.collation = strings.ToLower(collation.String)
		}
		actual = append(actual, spec)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError(table+" columns", err)
	}
	if len(actual) != len(expected) {
		return &SchemaDriftError{Object: table + " columns", Detail: "column inventory differs"}
	}
	for index := range expected {
		want := expected[index]
		want.columnType = normalizeMySQLColumnType(want.columnType)
		if actual[index] != want {
			return &SchemaDriftError{Object: table + "." + expected[index].name, Detail: "column definition differs"}
		}
	}
	return nil
}

func verifyMySQLChecks(ctx context.Context, db schemaQueryer) error {
	return verifyMySQLChecksForVersion(ctx, db, len(initialCatalog))
}

func verifyMySQLChecksForVersion(ctx context.Context, db schemaQueryer, applied int) error {
	for table := range catalogPrefixColumns(applied) {
		rows, err := db.QueryContext(ctx, `SELECT tc.constraint_name, cc.check_clause, tc.enforced FROM information_schema.table_constraints tc JOIN information_schema.check_constraints cc ON cc.constraint_schema = tc.constraint_schema AND cc.constraint_name = tc.constraint_name WHERE tc.table_schema = DATABASE() AND tc.table_name = ? AND tc.constraint_type = 'CHECK' ORDER BY tc.constraint_name`, table)
		if err != nil {
			return schemaQueryError(table+" checks", err)
		}
		actual := make(map[string]string)
		for rows.Next() {
			var name, clause, enforced string
			if err := rows.Scan(&name, &clause, &enforced); err != nil {
				rows.Close()
				return schemaQueryError(table+" checks", err)
			}
			if !strings.EqualFold(enforced, "YES") {
				rows.Close()
				return &SchemaDriftError{Object: table + "." + name, Detail: "check constraint is not enforced"}
			}
			if _, exists := actual[name]; exists {
				rows.Close()
				return &SchemaDriftError{Object: table + " checks", Detail: "check constraint inventory differs"}
			}
			actual[name] = normalizeCheck(clause)
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" checks", err)
		}
		expected := expectedMySQLChecks[table]
		if len(actual) != len(expected) {
			return &SchemaDriftError{Object: table + " checks", Detail: "check constraint inventory differs"}
		}
		for name, acceptedClauses := range expected {
			clause, ok := actual[name]
			if !ok {
				return &SchemaDriftError{Object: table + " checks", Detail: "check constraint inventory differs"}
			}
			matched := false
			for _, accepted := range acceptedClauses {
				if clause == normalizeCheck(accepted) {
					matched = true
					break
				}
			}
			if !matched {
				return &SchemaDriftError{Object: table + "." + name, Detail: "check constraint differs"}
			}
		}
	}
	return nil
}

func verifySQLiteChecks(ctx context.Context, db *sql.DB) error {
	for table, fragments := range requiredCheckFragments {
		var ddl string
		if err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
			return schemaQueryError(table+" checks", err)
		}
		if err := requireDDLFragments(table, ddl, fragments); err != nil {
			return err
		}
	}
	return nil
}

func requireDDLFragments(table, ddl string, fragments []string) error {
	normalized := normalizeDDL(ddl)
	for _, fragment := range fragments {
		if !strings.Contains(normalized, normalizeDDL(fragment)) {
			return &SchemaDriftError{Object: table, Detail: "required CHECK constraint is absent"}
		}
	}
	return nil
}

func normalizeDDL(value string) string {
	var normalized strings.Builder
	for index := 0; index < len(value); {
		if end, ok := skipIfNotExists(value, index); ok {
			index = end
			continue
		}
		if value[index] == '_' {
			lower := strings.ToLower(value[index:])
			for _, introducer := range []string{"_utf8mb4", "_utf8mb3", "_ascii"} {
				if strings.HasPrefix(lower, introducer) && index+len(introducer) < len(value) && isSQLStringQuote(value[index+len(introducer)]) {
					index += len(introducer)
					goto next
				}
			}
		}
		switch value[index] {
		case ' ', '\t', '\r', '\n':
			index++
		case '\'', '"':
			end := quotedSQLEnd(value, index)
			if end <= index+1 || value[end-1] != value[index] {
				normalized.WriteString(value[index:])
				index = len(value)
				continue
			}
			normalized.WriteString(value[index:end])
			index = end
		case '`':
			end := quotedSQLEnd(value, index)
			if end <= index+1 || value[end-1] != value[index] {
				normalized.WriteString(value[index:])
				index = len(value)
				continue
			}
			identifier := value[index+1 : end-1]
			if simpleSQLIdentifier(identifier) {
				normalized.WriteString(strings.ToLower(identifier))
			} else {
				normalized.WriteString(value[index:end])
			}
			index = end
		default:
			character := value[index]
			if character >= 'A' && character <= 'Z' {
				character += 'a' - 'A'
			}
			normalized.WriteByte(character)
			index++
		}
	next:
	}
	return normalized.String()
}

func normalizeCheck(value string) string {
	value = normalizeMySQLMetadataLiterals(value)
	value = normalizeDDL(value)
	for len(value) >= 2 && value[0] == '(' && value[len(value)-1] == ')' && balancedOuterParentheses(value) {
		value = value[1 : len(value)-1]
	}
	return value
}

// MySQL 8.4 may expose simple character-set literals in CHECK_CLAUSE with the
// delimiter quotes backslash-escaped. Decode only the identifier-like literals
// used by this catalog; unfamiliar escapes remain unequal and fail closed.
func normalizeMySQLMetadataLiterals(value string) string {
	var normalized strings.Builder
	for index := 0; index < len(value); {
		matched := false
		lower := strings.ToLower(value[index:])
		for _, introducer := range []string{"_utf8mb4", "_utf8mb3", "_ascii"} {
			prefix := introducer + `\'`
			if !strings.HasPrefix(lower, prefix) {
				continue
			}
			start := index + len(prefix)
			endOffset := strings.Index(value[start:], `\'`)
			if endOffset < 1 {
				continue
			}
			end := start + endOffset
			if !simpleMySQLMetadataLiteral(value[start:end]) {
				continue
			}
			normalized.WriteString(value[index : index+len(introducer)])
			normalized.WriteByte('\'')
			normalized.WriteString(value[start:end])
			normalized.WriteByte('\'')
			index = end + 2
			matched = true
			break
		}
		if matched {
			continue
		}
		normalized.WriteByte(value[index])
		index++
	}
	return normalized.String()
}

func simpleMySQLMetadataLiteral(value string) bool {
	if value == "" {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func balancedOuterParentheses(value string) bool {
	depth := 0
	for index := 0; index < len(value); index++ {
		switch value[index] {
		case '\'', '"', '`':
			index = quotedSQLEnd(value, index) - 1
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && index != len(value)-1 {
				return false
			}
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func normalizeMySQLColumnType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	open := strings.IndexByte(value, '(')
	if open < 0 {
		return value
	}
	base := strings.TrimSpace(value[:open])
	switch base {
	case "tinyint", "smallint", "mediumint", "int", "integer", "bigint":
	default:
		return value
	}
	close := strings.IndexByte(value[open+1:], ')')
	if close < 0 {
		return value
	}
	close += open + 1
	width := value[open+1 : close]
	if width == "" {
		return value
	}
	for index := range width {
		if width[index] < '0' || width[index] > '9' {
			return value
		}
	}
	suffix := strings.TrimSpace(value[close+1:])
	if suffix == "" {
		return base
	}
	return base + " " + suffix
}

func skipIfNotExists(value string, start int) (int, bool) {
	index := start
	for wordIndex, word := range []string{"if", "not", "exists"} {
		if wordIndex != 0 {
			spaceStart := index
			for index < len(value) && isSQLSpace(value[index]) {
				index++
			}
			if index == spaceStart {
				return start, false
			}
		}
		if index+len(word) > len(value) || !strings.EqualFold(value[index:index+len(word)], word) {
			return start, false
		}
		if (index > 0 && wordIndex == 0 && isSQLIdentifierByte(value[index-1])) || (index+len(word) < len(value) && isSQLIdentifierByte(value[index+len(word)])) {
			return start, false
		}
		index += len(word)
	}
	return index, true
}

func quotedSQLEnd(value string, start int) int {
	quote := value[start]
	for index := start + 1; index < len(value); index++ {
		if value[index] == '\\' && quote != '`' && index+1 < len(value) {
			index++
			continue
		}
		if value[index] != quote {
			continue
		}
		if index+1 < len(value) && value[index+1] == quote {
			index++
			continue
		}
		return index + 1
	}
	return len(value)
}

func simpleSQLIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for index := range value {
		if !isSQLIdentifierByte(value[index]) {
			return false
		}
	}
	return true
}

func isSQLStringQuote(value byte) bool { return value == '\'' || value == '"' }

func isSQLSpace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\r' || value == '\n'
}

func isSQLIdentifierByte(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9' || value == '_' || value == '$'
}

func verifySQLiteIndexInventory(ctx context.Context, db *sql.DB) error {
	return verifySQLiteIndexSet(ctx, db, expectedSQLiteIndexes, catalogPrefixSQLiteIndexDefinitions(len(initialCatalog)))
}

func verifyMySQLIndexInventory(ctx context.Context, db *sql.DB, compatibility MySQLCompatibility) error {
	for table, expected := range expectedMySQLIndexes {
		if err := verifyMySQLTableIndexes(ctx, db, table, expected, compatibility); err != nil {
			return err
		}
	}
	return nil
}

func verifyMySQLTableIndexes(ctx context.Context, db schemaQueryer, table string, expected []indexSpec, compatibility MySQLCompatibility) error {
	query := `SELECT index_name, non_unique, column_name, sub_part, collation, index_type FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? ORDER BY index_name, seq_in_index`
	visible := compatibility.Major >= 8
	if visible {
		query = `SELECT index_name, non_unique, column_name, sub_part, collation, index_type, is_visible FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? ORDER BY index_name, seq_in_index`
	}
	rows, err := db.QueryContext(ctx, query, table)
	if err != nil {
		return schemaQueryError(table+" indexes", err)
	}
	grouped := make(map[string]indexSpec)
	for rows.Next() {
		var name, indexType string
		var column, collation sql.NullString
		var nonUnique int
		var prefix sql.NullInt64
		visibility := "YES"
		if visible {
			err = rows.Scan(&name, &nonUnique, &column, &prefix, &collation, &indexType, &visibility)
		} else {
			err = rows.Scan(&name, &nonUnique, &column, &prefix, &collation, &indexType)
		}
		if err != nil {
			rows.Close()
			return schemaQueryError(table+" indexes", err)
		}
		if !column.Valid || prefix.Valid || !collation.Valid || !strings.EqualFold(collation.String, "A") || !strings.EqualFold(indexType, "BTREE") || !strings.EqualFold(visibility, "YES") {
			rows.Close()
			return &SchemaDriftError{Object: table + " indexes", Detail: "index storage semantics differ from the catalog"}
		}
		spec := grouped[name]
		spec.name, spec.unique = name, nonUnique == 0
		spec.columns = append(spec.columns, column.String)
		grouped[name] = spec
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError(table+" indexes", err)
	}
	actual := make([]indexSpec, 0, len(grouped))
	for _, spec := range grouped {
		actual = append(actual, spec)
	}
	if err := compareIndexSpecs(table+" indexes", actual, expected, true); err != nil {
		return err
	}
	return nil
}

func compareIndexSpecs(object string, actual, expected []indexSpec, includeName bool) error {
	canonical := func(spec indexSpec) string {
		name := ""
		if includeName {
			name = spec.name + ":"
		}
		return fmt.Sprintf("%s%t:%s", name, spec.unique, strings.Join(spec.columns, ","))
	}
	actualValues := make([]string, len(actual))
	expectedValues := make([]string, len(expected))
	for index := range actual {
		actualValues[index] = canonical(actual[index])
	}
	for index := range expected {
		expectedValues[index] = canonical(expected[index])
	}
	sort.Strings(actualValues)
	sort.Strings(expectedValues)
	if err := compareInventory(object, actualValues, expectedValues); err != nil {
		return &SchemaDriftError{Object: object, Detail: "index inventory differs"}
	}
	return nil
}

func verifySQLiteUniqueIndexes(ctx context.Context, db *sql.DB) error {
	for table, required := range requiredUniqueColumns {
		indexes, err := sqliteUniqueIndexes(ctx, db, table)
		if err != nil {
			return err
		}
		if err := requireColumnSets(table+" unique indexes", indexes, required); err != nil {
			return err
		}
	}
	return nil
}

func sqliteUniqueIndexes(ctx context.Context, db *sql.DB, table string) ([][]string, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA index_list("`+table+`")`)
	if err != nil {
		return nil, schemaQueryError(table+" indexes", err)
	}
	type indexEntry struct {
		name   string
		unique int
	}
	var entries []indexEntry
	for rows.Next() {
		var sequence, unique, partial int
		var name, origin string
		if err := rows.Scan(&sequence, &name, &unique, &origin, &partial); err != nil {
			rows.Close()
			return nil, schemaQueryError(table+" indexes", err)
		}
		entries = append(entries, indexEntry{name: name, unique: unique})
	}
	if err := rows.Close(); err != nil {
		return nil, schemaQueryError(table+" indexes", err)
	}
	var result [][]string
	for _, entry := range entries {
		if entry.unique != 1 {
			continue
		}
		columns, err := queryStrings(ctx, db, `SELECT name FROM pragma_index_info(?) ORDER BY seqno`, entry.name)
		if err != nil {
			return nil, schemaQueryError(table+" indexes", err)
		}
		result = append(result, columns)
	}
	return result, nil
}

func verifyMySQLUniqueIndexes(ctx context.Context, db *sql.DB) error {
	for table, required := range requiredUniqueColumns {
		rows, err := db.QueryContext(ctx, `SELECT index_name, column_name FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND non_unique = 0 ORDER BY index_name, seq_in_index`, table)
		if err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		grouped := make(map[string][]string)
		for rows.Next() {
			var name, column string
			if err := rows.Scan(&name, &column); err != nil {
				rows.Close()
				return schemaQueryError(table+" indexes", err)
			}
			grouped[name] = append(grouped[name], column)
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		actual := make([][]string, 0, len(grouped))
		for _, columns := range grouped {
			actual = append(actual, columns)
		}
		if err := requireColumnSets(table+" unique indexes", actual, required); err != nil {
			return err
		}
	}
	return nil
}

func verifySQLiteForeignKeys(ctx context.Context, db *sql.DB) error {
	var actual []foreignKeySpec
	for table := range schemaColumns {
		rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_list("`+table+`")`)
		if err != nil {
			return schemaQueryError(table+" foreign keys", err)
		}
		for rows.Next() {
			var id, sequence int
			var referencedTable, column, referencedColumn, onUpdate, onDelete, match string
			if err := rows.Scan(&id, &sequence, &referencedTable, &column, &referencedColumn, &onUpdate, &onDelete, &match); err != nil {
				rows.Close()
				return schemaQueryError(table+" foreign keys", err)
			}
			actual = append(actual, foreignKeySpec{table: table, column: column, referencedTable: referencedTable, referencedColumn: referencedColumn, onUpdate: strings.ToUpper(onUpdate), onDelete: strings.ToUpper(onDelete)})
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" foreign keys", err)
		}
	}
	return compareForeignKeys(actual)
}

func verifyMySQLForeignKeys(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT k.constraint_name, k.table_name, k.column_name, k.referenced_table_schema, k.referenced_table_name, k.referenced_column_name, DATABASE(), r.update_rule, r.delete_rule FROM information_schema.key_column_usage k JOIN information_schema.referential_constraints r ON r.constraint_schema = k.constraint_schema AND r.constraint_name = k.constraint_name WHERE k.table_schema = DATABASE() AND k.referenced_table_name IS NOT NULL ORDER BY k.table_name, k.constraint_name, k.ordinal_position`)
	if err != nil {
		return schemaQueryError("foreign keys", err)
	}
	defer rows.Close()
	var actual []foreignKeySpec
	for rows.Next() {
		var spec foreignKeySpec
		var referencedSchema, currentSchema string
		if err := rows.Scan(&spec.name, &spec.table, &spec.column, &referencedSchema, &spec.referencedTable, &spec.referencedColumn, &currentSchema, &spec.onUpdate, &spec.onDelete); err != nil {
			return schemaQueryError("foreign keys", err)
		}
		if referencedSchema != currentSchema {
			return &SchemaDriftError{Object: "foreign keys", Detail: "cross-schema reference present"}
		}
		actual = append(actual, spec)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("foreign keys", err)
	}
	return compareMySQLForeignKeySet(actual, requiredForeignKeys)
}

func verifyMySQLForeignKeyRows(ctx context.Context, db *sql.DB) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_sessions.user_id", query: `SELECT 1 FROM m1_sessions child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_api_tokens.user_id", query: `SELECT 1 FROM m1_api_tokens child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_upload_intakes.user_id", query: `SELECT 1 FROM m1_upload_intakes child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_quota_reservations.intake_id", query: `SELECT 1 FROM m1_quota_reservations child LEFT JOIN m1_upload_intakes parent ON parent.id = child.intake_id WHERE parent.id IS NULL LIMIT 1`},
		{object: "m1_quota_reservations.user_id", query: `SELECT 1 FROM m1_quota_reservations child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m2_resources.id", query: `SELECT 1 FROM m2_resources child LEFT JOIN m1_upload_intakes parent ON parent.id = child.id WHERE parent.id IS NULL LIMIT 1`},
		{object: "m2_resources.owner_id", query: `SELECT 1 FROM m2_resources child LEFT JOIN m1_users parent ON parent.id = child.owner_id WHERE parent.id IS NULL LIMIT 1`},
		{object: "m2_resource_shares.resource_id", query: `SELECT 1 FROM m2_resource_shares child LEFT JOIN m2_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
		{object: "m2_resource_shares.creator_user_id", query: `SELECT 1 FROM m2_resource_shares child LEFT JOIN m1_users parent ON parent.id = child.creator_user_id WHERE parent.id IS NULL LIMIT 1`},
		{object: "m2_resource_projection_versions.resource_id", query: `SELECT 1 FROM m2_resource_projection_versions child LEFT JOIN m2_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row violates foreign key"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" rows", err)
		}
	}
	return nil
}

func verifyMySQLDataDomains(ctx context.Context, db *sql.DB) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_install_state.id", query: `SELECT 1 FROM m1_install_state WHERE id <> '1' LIMIT 1`},
		{object: "m1_audit_head.id", query: `SELECT 1 FROM m1_audit_head WHERE id <> '1' LIMIT 1`},
		{object: "m1_users.reset_required", query: `SELECT 1 FROM m1_users WHERE reset_required NOT IN ('0', '1') LIMIT 1`},
		{object: "m1_users.role", query: `SELECT 1 FROM m1_users WHERE role NOT IN ('admin', 'user') LIMIT 1`},
		{object: "m1_users.status", query: `SELECT 1 FROM m1_users WHERE status NOT IN ('active', 'disabled') LIMIT 1`},
		{object: "m1_upload_intakes.status", query: `SELECT 1 FROM m1_upload_intakes WHERE status NOT IN ('reserved', 'staged', 'failed') LIMIT 1`},
		{object: "m1_upload_intakes.artifact_expected", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_expected NOT IN ('0', '1') OR status = 'staged' AND artifact_expected <> '1' LIMIT 1`},
		{object: "m1_upload_intakes.artifact_identity", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL AND (CHAR_LENGTH(artifact_identity) <> 48 OR artifact_identity <> LOWER(artifact_identity) OR artifact_identity REGEXP '[^0-9a-f]' OR status <> 'failed' AND artifact_expected <> '1') LIMIT 1`},
		{object: "m1_upload_intakes.expected_size", query: `SELECT 1 FROM m1_upload_intakes WHERE expected_size > 9223372036854775807 LIMIT 1`},
		{object: "m1_upload_intakes.received_size", query: `SELECT 1 FROM m1_upload_intakes WHERE received_size > 9223372036854775807 LIMIT 1`},
		{object: "m1_quota_reservations.reserved_bytes", query: `SELECT 1 FROM m1_quota_reservations WHERE reserved_bytes > 9223372036854775807 LIMIT 1`},
		{object: "m2_resources.state", query: `SELECT 1 FROM m2_resources WHERE status NOT IN ('active', 'deleted') OR status = 'active' AND deleted_at IS NOT NULL OR status = 'deleted' AND deleted_at IS NULL LIMIT 1`},
		{object: "m2_resource_projection_versions.binding_version", query: `SELECT 1 FROM m2_resource_projection_versions WHERE binding_version <> 1 LIMIT 1`},
		{object: "m2_resource_shares.token_hmac", query: `SELECT 1 FROM m2_resource_shares WHERE OCTET_LENGTH(token_hmac) <> 32 LIMIT 1`},
		{object: "m2_resource_shares.key_id", query: `SELECT 1 FROM m2_resource_shares WHERE CHAR_LENGTH(key_id) NOT BETWEEN 1 AND 64 LIMIT 1`},
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	return verifyHTTPListenerControlDomain(ctx, db, MySQL)
}

func compareForeignKeys(actual []foreignKeySpec) error {
	return compareForeignKeySet(actual, requiredForeignKeys)
}

func compareForeignKeySet(actual, expected []foreignKeySpec) error {
	return compareForeignKeySpecs(actual, expected, false)
}

func compareMySQLForeignKeySet(actual, expected []foreignKeySpec) error {
	return compareForeignKeySpecs(actual, expected, true)
}

func compareForeignKeySpecs(actual, expected []foreignKeySpec, includeName bool) error {
	key := func(spec foreignKeySpec) string {
		onUpdate := strings.ToUpper(spec.onUpdate)
		if onUpdate == "RESTRICT" {
			onUpdate = "NO ACTION"
		}
		name := ""
		if includeName {
			name = spec.name
		}
		return strings.Join([]string{name, spec.table, spec.column, spec.referencedTable, spec.referencedColumn, onUpdate, strings.ToUpper(spec.onDelete)}, ":")
	}
	want := make(map[string]int, len(expected))
	for _, spec := range expected {
		want[key(spec)]++
	}
	if len(actual) != len(expected) {
		return &SchemaDriftError{Object: "foreign keys", Detail: "foreign key inventory differs"}
	}
	for _, spec := range actual {
		canonical := key(spec)
		if want[canonical] == 0 {
			return &SchemaDriftError{Object: "foreign keys", Detail: "foreign key inventory differs"}
		}
		want[canonical]--
	}
	for _, count := range want {
		if count != 0 {
			return &SchemaDriftError{Object: "foreign keys", Detail: "foreign key inventory differs"}
		}
	}
	return nil
}

func requireColumnSets(object string, actual, required [][]string) error {
	present := make(map[string]bool, len(actual))
	for _, columns := range actual {
		present[strings.Join(columns, ",")] = true
	}
	for _, columns := range required {
		if !present[strings.Join(columns, ",")] {
			return &SchemaDriftError{Object: object, Detail: "required unique index is absent"}
		}
	}
	return nil
}

func compareInventory(object string, actual, expected []string) error {
	if len(actual) != len(expected) {
		return &SchemaDriftError{Object: object, Detail: "inventory differs"}
	}
	for index := range expected {
		if actual[index] != expected[index] {
			return &SchemaDriftError{Object: object, Detail: "inventory differs"}
		}
	}
	return nil
}

func schemaQueryError(object string, err error) error {
	return &SchemaDriftError{Object: object, Detail: fmt.Sprintf("could not verify structure: %v", err)}
}
