package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

var schemaColumns = map[string][]string{
	"schema_migrations":     {"version", "name", "checksum", "dirty", "applied_at"},
	"schema_migration_lock": {"id"},
	"m1_install_state":      {"id", "installed_at", "global_epoch", "created_at", "updated_at"},
	"m1_users":              {"id", "username", "password_hash", "reset_required", "role", "status", "auth_version", "created_at", "updated_at"},
	"m1_sessions":           {"id", "lookup_id", "secret_hmac", "csrf_hmac", "user_id", "idle_expires_at", "absolute_expires_at", "last_seen_at", "revoked_at", "auth_version", "global_epoch", "created_at"},
	"m1_api_tokens":         {"id", "lookup_id", "secret_hmac", "key_id", "user_id", "auth_version", "name", "scopes", "expires_at", "revoked_at", "last_used_at", "created_at"},
	"m1_audit_head":         {"id", "last_event_id", "last_event_hash", "anchor_hmac", "updated_at"},
	"m1_audit_events":       {"event_id", "occurred_at", "actor_user_id", "auth_method", "target_type", "target_id", "action", "result", "reason", "request_id", "source_channel", "before_json", "after_json", "previous_hash", "event_hash"},
	"m1_upload_intakes":     {"id", "lookup_id", "user_id", "original_filename", "storage_key", "artifact_id", "content_type", "expected_size", "received_size", "content_sha256", "status", "expires_at", "created_at", "updated_at", "artifact_expected", "artifact_identity"},
	"m1_quota_reservations": {"id", "intake_id", "user_id", "reserved_bytes", "expires_at", "released_at", "created_at"},
}

var requiredUniqueColumns = map[string][][]string{
	"m1_users":              {{"username"}},
	"m1_sessions":           {{"lookup_id"}},
	"m1_api_tokens":         {{"lookup_id"}},
	"m1_audit_events":       {{"event_hash"}},
	"m1_upload_intakes":     {{"lookup_id"}, {"storage_key"}, {"artifact_id"}},
	"m1_quota_reservations": {{"intake_id"}},
}

type foreignKeySpec struct {
	table, column, referencedTable, referencedColumn, onUpdate, onDelete string
}

type mysqlSchemaPrivilege struct {
	pattern   string
	privilege string
}

var requiredForeignKeys = []foreignKeySpec{
	{table: "m1_sessions", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
	{table: "m1_api_tokens", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{table: "m1_upload_intakes", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
	{table: "m1_quota_reservations", column: "intake_id", referencedTable: "m1_upload_intakes", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{table: "m1_quota_reservations", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
}

var requiredCheckFragments = map[string][]string{
	"m1_install_state":      {"id=1"},
	"m1_audit_head":         {"id=1"},
	"m1_users":              {"reset_requiredin(0,1)", "rolein('admin','user')", "statusin('active','disabled')"},
	"m1_upload_intakes":     {"expected_size>=0", "received_size>=0", "statusin('reserved','staged','failed')", "artifact_expectedin(0,1)"},
	"m1_quota_reservations": {"reserved_bytes>=0"},
}

// VerifyLiveSchema validates the structures that enforce M1 authentication,
// audit, intake, and transaction invariants. It performs no writes.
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

func verifySQLiteSchema(ctx context.Context, db *sql.DB) error {
	tables, err := queryStrings(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return schemaQueryError("tables", err)
	}
	if err := compareInventory("tables", tables, expectedTables(true)); err != nil {
		return err
	}
	triggers, err := queryStrings(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'trigger' ORDER BY name`)
	if err != nil {
		return schemaQueryError("triggers", err)
	}
	if len(triggers) != 0 {
		return &SchemaDriftError{Object: "triggers", Detail: "unexpected trigger present"}
	}
	for table, expected := range schemaColumns {
		columns, err := sqliteColumns(ctx, db, table)
		if err != nil {
			return err
		}
		if err := compareInventory(table+" columns", columns, expected); err != nil {
			return err
		}
	}
	if err := verifySQLiteTableDefinitions(ctx, db); err != nil {
		return err
	}
	if err := verifySQLiteChecks(ctx, db); err != nil {
		return err
	}
	if err := verifySQLiteIndexInventory(ctx, db); err != nil {
		return err
	}
	if err := verifySQLiteForeignKeys(ctx, db); err != nil {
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
		return err
	}
	return verifySQLiteDataDomains(ctx, db)
}

func verifySQLiteDataDomains(ctx context.Context, db *sql.DB) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_upload_intakes.artifact_expected", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_expected NOT IN (0, 1) OR status = 'staged' AND artifact_expected <> 1 LIMIT 1`},
		{object: "m1_upload_intakes.artifact_identity", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL AND (length(artifact_identity) <> 48 OR artifact_identity GLOB '*[^0-9a-f]*' OR status <> 'failed' AND artifact_expected <> 1) LIMIT 1`},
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
	return nil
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
	if err := verifyMySQLTriggerVisibility(ctx, db, compatibility); err != nil {
		return err
	}
	var triggerCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.triggers WHERE trigger_schema = DATABASE()`).Scan(&triggerCount); err != nil {
		return schemaQueryError("triggers", err)
	}
	if triggerCount != 0 {
		return &SchemaDriftError{Object: "triggers", Detail: "unexpected trigger present"}
	}
	for table, expected := range expectedMySQLColumns {
		if err := verifyMySQLColumns(ctx, db, table, expected); err != nil {
			return err
		}
	}
	if err := verifyMySQLIndexInventory(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeys(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeyRows(ctx, db); err != nil {
		return err
	}
	return verifyMySQLDataDomains(ctx, db)
}

func verifyMySQLTriggerVisibility(ctx context.Context, db *sql.DB, compatibility MySQLCompatibility) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return schemaQueryError("trigger visibility", err)
	}
	defer conn.Close()

	partialRevokesAvailable := compatibility.Major > 8 || compatibility.Major == 8 && (compatibility.Minor > 0 || compatibility.Patch >= 16)
	var currentUser, database string
	var partialRevokesValue int
	if partialRevokesAvailable {
		err = conn.QueryRowContext(ctx, `SELECT CURRENT_USER(), DATABASE(), @@GLOBAL.partial_revokes`).Scan(&currentUser, &database, &partialRevokesValue)
	} else {
		err = conn.QueryRowContext(ctx, `SELECT CURRENT_USER(), DATABASE()`).Scan(&currentUser, &database)
	}
	if err != nil {
		return schemaQueryError("trigger visibility", err)
	}
	grantee, ok := mysqlCurrentGrantee(currentUser)
	if !ok {
		return &SchemaDriftError{Object: "trigger visibility", Detail: "database account identity is not canonical"}
	}
	if partialRevokesValue != 0 && partialRevokesValue != 1 {
		return &SchemaDriftError{Object: "trigger visibility", Detail: "partial_revokes setting is invalid"}
	}
	partialRevokes := partialRevokesValue == 1
	query := `SELECT table_schema, privilege_type FROM information_schema.schema_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY) ORDER BY CAST(table_schema AS BINARY), privilege_type`
	if partialRevokesAvailable {
		query = `SELECT table_schema, privilege_type, @@GLOBAL.partial_revokes FROM information_schema.schema_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY) ORDER BY CAST(table_schema AS BINARY), privilege_type`
	}
	rows, err := conn.QueryContext(ctx, query, grantee)
	if err != nil {
		return schemaQueryError("trigger visibility", err)
	}
	defer rows.Close()
	var privileges []mysqlSchemaPrivilege
	for rows.Next() {
		var privilege mysqlSchemaPrivilege
		if partialRevokesAvailable {
			var observedPartialRevokes int
			err = rows.Scan(&privilege.pattern, &privilege.privilege, &observedPartialRevokes)
			if err == nil && observedPartialRevokes != partialRevokesValue {
				return &SchemaDriftError{Object: "trigger visibility", Detail: "partial_revokes changed during verification"}
			}
		} else {
			err = rows.Scan(&privilege.pattern, &privilege.privilege)
		}
		if err != nil {
			return schemaQueryError("trigger visibility", err)
		}
		privileges = append(privileges, privilege)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("trigger visibility", err)
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError("trigger visibility", err)
	}
	if partialRevokesAvailable {
		var finalPartialRevokes int
		if err := conn.QueryRowContext(ctx, `SELECT @@GLOBAL.partial_revokes`).Scan(&finalPartialRevokes); err != nil {
			return schemaQueryError("trigger visibility", err)
		}
		if finalPartialRevokes != partialRevokesValue {
			return &SchemaDriftError{Object: "trigger visibility", Detail: "partial_revokes changed during verification"}
		}
	}
	if !mysqlHasExactSchemaTriggerPrivilege(privileges, database, partialRevokes) {
		return &SchemaDriftError{Object: "trigger visibility", Detail: "database account lacks a direct current-schema TRIGGER privilege"}
	}
	return nil
}

func mysqlHasExactSchemaTriggerPrivilege(privileges []mysqlSchemaPrivilege, database string, partialRevokes bool) bool {
	matchingPatterns := make(map[string]bool)
	for _, privilege := range privileges {
		if !mysqlSchemaGrantMatches(privilege.pattern, database, partialRevokes) {
			continue
		}
		matchingPatterns[privilege.pattern] = matchingPatterns[privilege.pattern] || privilege.privilege == "TRIGGER"
	}
	if len(matchingPatterns) == 0 {
		return false
	}
	for _, hasTrigger := range matchingPatterns {
		if !hasTrigger {
			return false
		}
	}
	return true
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

func queryStrings(ctx context.Context, db *sql.DB, query string, arguments ...interface{}) ([]string, error) {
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

func sqliteColumns(ctx context.Context, db *sql.DB, table string) ([]string, error) {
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

func verifyMySQLColumns(ctx context.Context, db *sql.DB, table string, expected []mysqlColumnSpec) error {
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
	value = normalizeDDL(value)
	for len(value) >= 2 && value[0] == '(' && value[len(value)-1] == ')' && balancedOuterParentheses(value) {
		value = value[1 : len(value)-1]
	}
	return value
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
	for table, expected := range expectedSQLiteIndexes {
		rows, err := db.QueryContext(ctx, `PRAGMA index_list("`+table+`")`)
		if err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		type sqliteIndex struct {
			name   string
			unique bool
		}
		var indexes []sqliteIndex
		for rows.Next() {
			var sequence, unique, partial int
			var name, origin string
			if err := rows.Scan(&sequence, &name, &unique, &origin, &partial); err != nil {
				rows.Close()
				return schemaQueryError(table+" indexes", err)
			}
			if partial != 0 {
				rows.Close()
				return &SchemaDriftError{Object: table + " indexes", Detail: "partial index is not allowed"}
			}
			indexes = append(indexes, sqliteIndex{name: name, unique: unique == 1})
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
			actual = append(actual, indexSpec{unique: index.unique, columns: columns})
		}
		if err := compareIndexSpecs(table+" indexes", actual, expected, false); err != nil {
			return err
		}
	}
	return nil
}

func verifyMySQLIndexInventory(ctx context.Context, db *sql.DB) error {
	for table, expected := range expectedMySQLIndexes {
		rows, err := db.QueryContext(ctx, `SELECT index_name, non_unique, column_name, sub_part FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? ORDER BY index_name, seq_in_index`, table)
		if err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		grouped := make(map[string]indexSpec)
		for rows.Next() {
			var name, column string
			var nonUnique int
			var prefix sql.NullInt64
			if err := rows.Scan(&name, &nonUnique, &column, &prefix); err != nil {
				rows.Close()
				return schemaQueryError(table+" indexes", err)
			}
			if prefix.Valid {
				rows.Close()
				return &SchemaDriftError{Object: table + " indexes", Detail: "prefix index is not allowed"}
			}
			spec := grouped[name]
			spec.name, spec.unique = name, nonUnique == 0
			spec.columns = append(spec.columns, column)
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
	rows, err := db.QueryContext(ctx, `SELECT k.table_name, k.column_name, k.referenced_table_schema, k.referenced_table_name, k.referenced_column_name, DATABASE(), r.update_rule, r.delete_rule FROM information_schema.key_column_usage k JOIN information_schema.referential_constraints r ON r.constraint_schema = k.constraint_schema AND r.constraint_name = k.constraint_name WHERE k.table_schema = DATABASE() AND k.referenced_table_name IS NOT NULL ORDER BY k.table_name, k.constraint_name, k.ordinal_position`)
	if err != nil {
		return schemaQueryError("foreign keys", err)
	}
	defer rows.Close()
	var actual []foreignKeySpec
	for rows.Next() {
		var spec foreignKeySpec
		var referencedSchema, currentSchema string
		if err := rows.Scan(&spec.table, &spec.column, &referencedSchema, &spec.referencedTable, &spec.referencedColumn, &currentSchema, &spec.onUpdate, &spec.onDelete); err != nil {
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
	return compareForeignKeys(actual)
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
	return nil
}

func compareForeignKeys(actual []foreignKeySpec) error {
	key := func(spec foreignKeySpec) string {
		onUpdate := strings.ToUpper(spec.onUpdate)
		if onUpdate == "RESTRICT" {
			onUpdate = "NO ACTION"
		}
		return strings.Join([]string{spec.table, spec.column, spec.referencedTable, spec.referencedColumn, onUpdate, strings.ToUpper(spec.onDelete)}, ":")
	}
	want := make(map[string]int, len(requiredForeignKeys))
	for _, spec := range requiredForeignKeys {
		want[key(spec)]++
	}
	if len(actual) != len(requiredForeignKeys) {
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
