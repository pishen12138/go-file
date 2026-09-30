package migrate

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// LegacyTokenAuthorityOperation inventories legacy token authority when seal
// is false and writes all v7 projection, audit, and authority rows when true.
// The migration coordinator owns the transaction and schema lock.
type LegacyTokenAuthorityOperation func(context.Context, *sql.Tx, bool) (string, error)

// InspectLegacyTokenAuthorityTransition returns the deterministic legacy token
// inventory digest from an exact clean v6 database without persisting changes.
func InspectLegacyTokenAuthorityTransition(ctx context.Context, db *sql.DB, dialect Dialect, operation LegacyTokenAuthorityOperation) (string, error) {
	if err := validateLegacyTokenAuthorityOperation(ctx, db, dialect, operation); err != nil {
		return "", err
	}
	switch dialect {
	case SQLite:
		return inspectSQLiteLegacyTokenAuthority(ctx, db, operation)
	case MySQL:
		return inspectMySQLLegacyTokenAuthority(ctx, db, operation)
	default:
		return "", &DialectError{Dialect: dialect}
	}
}

// ApplyLegacyTokenAuthorityTransition moves an exact clean v6 database to v7.
// SQLite commits the DDL and callback DML atomically. MySQL records dirty v7
// before implicit-commit DDL and resumes only an exact six-statement prefix.
func ApplyLegacyTokenAuthorityTransition(ctx context.Context, db *sql.DB, dialect Dialect, operation LegacyTokenAuthorityOperation) error {
	if err := validateLegacyTokenAuthorityOperation(ctx, db, dialect, operation); err != nil {
		return err
	}
	switch dialect {
	case SQLite:
		return applySQLiteLegacyTokenAuthority(ctx, db, operation)
	case MySQL:
		return applyMySQLLegacyTokenAuthority(ctx, db, operation)
	default:
		return &DialectError{Dialect: dialect}
	}
}

func validateLegacyTokenAuthorityOperation(ctx context.Context, db *sql.DB, dialect Dialect, operation LegacyTokenAuthorityOperation) error {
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
		return &SchemaDriftError{Object: "legacy token authority transition", Detail: "authority operation is required"}
	}
	return VerifyDatabaseSettings(ctx, db, dialect)
}

func inspectSQLiteLegacyTokenAuthority(ctx context.Context, db *sql.DB, operation LegacyTokenAuthorityOperation) (string, error) {
	tx, err := beginSQLiteResourceAuthorityTx(ctx, db, "legacy token authority inspection")
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err := verifyExactLegacyTokenV6(ctx, tx, SQLite); err != nil {
		return "", err
	}
	digest, err := operation(ctx, tx, false)
	if err != nil {
		return "", err
	}
	if !validLegacyInventoryDigest(digest) {
		return "", &SchemaDriftError{Object: "legacy token inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	return digest, nil
}

func applySQLiteLegacyTokenAuthority(ctx context.Context, db *sql.DB, operation LegacyTokenAuthorityOperation) error {
	tx, err := beginSQLiteResourceAuthorityTx(ctx, db, "legacy token authority transition")
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := verifyExactLegacyTokenV6(ctx, tx, SQLite); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT legacy_token_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: begin legacy token authority inspection savepoint: %w", err)
	}
	digest, err := operation(ctx, tx, false)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT legacy_token_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: roll back legacy token authority inspection: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `RELEASE SAVEPOINT legacy_token_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: release legacy token authority inspection savepoint: %w", err)
	}
	if !validLegacyInventoryDigest(digest) {
		return &SchemaDriftError{Object: "legacy token inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	migration := initialCatalog[6]
	checksum, _ := migration.Checksum(SQLite)
	appliedAt := time.Now().UTC().UnixMicro()
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.version, migration.name, checksum, appliedAt); err != nil {
		return fmt.Errorf("migrate: mark legacy token authority transition dirty: %w", err)
	}
	for index, statement := range migration.sqlite {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return &MigrationError{Version: migration.version, Name: migration.name, Statement: index + 1, Cause: err}
		}
	}
	sealedDigest, err := operation(ctx, tx, true)
	if err != nil {
		return err
	}
	if !validLegacyInventoryDigest(sealedDigest) || sealedDigest != digest {
		return &SchemaDriftError{Object: "legacy token inventory digest", Detail: "inspection and seal digests differ"}
	}
	if err := verifyLegacyTokenAuthorityPostconditions(ctx, tx, SQLite, digest); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = 7 AND dirty = 1`, appliedAt)
	if err != nil {
		return fmt.Errorf("migrate: clear legacy token authority transition dirty state: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &SchemaDriftError{Object: "legacy token authority transition ledger", Detail: "dirty v7 row was changed by the callback"}
	}
	if err := verifyLegacyTokenCleanLedger(ctx, tx, SQLite); err != nil {
		return err
	}
	if err := verifySQLiteCatalogPrefixWith(ctx, tx, 7); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit legacy token authority transition: %w", err)
	}
	return nil
}

func verifyExactLegacyTokenV6(ctx context.Context, tx *sql.Tx, dialect Dialect) error {
	rows, err := readLedger(ctx, tx)
	if err != nil {
		return err
	}
	if len(rows) > 6 {
		if err := validateLedger(dialect, rows); err != nil {
			return err
		}
		if dialect == SQLite {
			if err := verifySQLiteCatalogPrefixWith(ctx, tx, len(rows)); err != nil {
				return err
			}
		}
		return ErrLegacyTokenAuthorityTransitionComplete
	}
	if len(rows) != 6 {
		return &CatalogMismatchError{Version: 7, Detail: "legacy token authority transition requires an exact clean v6 catalog prefix"}
	}
	if err := validateLedger(dialect, rows); err != nil {
		return err
	}
	if dialect == SQLite {
		return verifySQLiteCatalogPrefixWith(ctx, tx, 6)
	}
	compatibility, err := inspectMySQLCompatibilityQuery(ctx, tx)
	if err != nil {
		return err
	}
	return verifyMySQLCatalogPrefixWith(ctx, tx, 6, compatibility)
}

func inspectMySQLLegacyTokenAuthority(ctx context.Context, db *sql.DB, operation LegacyTokenAuthorityOperation) (digest string, resultErr error) {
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
	state, _, err := classifyMySQLLegacyTokenAuthorityState(ctx, tx)
	if err != nil {
		return "", err
	}
	if state != legacyTokenTransitionV6 {
		return "", ErrLegacyTokenAuthorityTransitionComplete
	}
	digest, err = operation(ctx, tx, false)
	if err != nil {
		return "", err
	}
	if !validLegacyInventoryDigest(digest) {
		return "", &SchemaDriftError{Object: "legacy token inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	return digest, nil
}

type legacyTokenTransitionState int

const (
	legacyTokenTransitionV6 legacyTokenTransitionState = iota + 1
	legacyTokenTransitionDirtyV7
	legacyTokenTransitionCleanV7
)

func applyMySQLLegacyTokenAuthority(ctx context.Context, db *sql.DB, operation LegacyTokenAuthorityOperation) (resultErr error) {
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
	state, completedDDL, err := classifyMySQLLegacyTokenAuthorityState(ctx, tx)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if state == legacyTokenTransitionCleanV7 {
		_ = tx.Rollback()
		return ErrLegacyTokenAuthorityTransitionComplete
	}
	digest, err := operation(ctx, tx, false)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if !validLegacyInventoryDigest(digest) {
		_ = tx.Rollback()
		return &SchemaDriftError{Object: "legacy token inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	if err := tx.Rollback(); err != nil {
		return fmt.Errorf("migrate: roll back legacy token authority inspection: %w", err)
	}

	migration := initialCatalog[6]
	checksum, _ := migration.Checksum(MySQL)
	if state == legacyTokenTransitionV6 {
		if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.version, migration.name, checksum, time.Now().UTC().UnixMicro()); err != nil {
			return fmt.Errorf("migrate: mark MySQL legacy token authority transition dirty: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
			return fmt.Errorf("migrate: commit MySQL legacy token authority dirty marker: %w", err)
		}
	}
	for index := completedDDL; index < len(migration.mysql); index++ {
		if _, err := conn.ExecContext(ctx, migration.mysql[index]); err != nil {
			return &MigrationError{Version: migration.version, Name: migration.name, Statement: index + 1, Cause: err}
		}
	}

	tx, err = conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	sealedDigest, err := operation(ctx, tx, true)
	if err != nil {
		return err
	}
	if !validLegacyInventoryDigest(sealedDigest) || sealedDigest != digest {
		return &SchemaDriftError{Object: "legacy token inventory digest", Detail: "inspection and seal digests differ"}
	}
	if err := verifyLegacyTokenAuthorityPostconditions(ctx, tx, MySQL, digest); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = 7 AND dirty = 1`, time.Now().UTC().UnixMicro())
	if err != nil {
		return fmt.Errorf("migrate: clear MySQL legacy token authority dirty state: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &SchemaDriftError{Object: "legacy token authority transition ledger", Detail: "dirty v7 row was changed by the callback"}
	}
	if err := verifyLegacyTokenCleanLedger(ctx, tx, MySQL); err != nil {
		return err
	}
	compatibility, err := inspectMySQLCompatibilityQuery(ctx, tx)
	if err != nil {
		return err
	}
	if err := verifyMySQLCatalogPrefixWith(ctx, tx, 7, compatibility); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit MySQL legacy token authority seal: %w", err)
	}
	return nil
}

func classifyMySQLLegacyTokenAuthorityState(ctx context.Context, query schemaQueryer) (legacyTokenTransitionState, int, error) {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return 0, 0, err
	}
	compatibility, err := inspectMySQLCompatibilityQuery(ctx, query)
	if err != nil {
		return 0, 0, err
	}
	if len(rows) > 7 {
		if err := validateLedger(MySQL, rows); err != nil {
			return 0, 0, err
		}
		if err := verifyMySQLCatalogPrefixWith(ctx, query, len(rows), compatibility); err != nil {
			return 0, 0, err
		}
		return legacyTokenTransitionCleanV7, len(mysqlLegacyTokenTableOrder), nil
	}
	if len(rows) == 6 {
		if err := validateLedger(MySQL, rows); err != nil {
			return 0, 0, err
		}
		if err := verifyMySQLCatalogPrefixWith(ctx, query, 6, compatibility); err != nil {
			return 0, 0, err
		}
		return legacyTokenTransitionV6, 0, nil
	}
	if len(rows) != 7 {
		return 0, 0, &CatalogMismatchError{Version: 7, Detail: "legacy token authority transition requires exact v6 or its own v7 state"}
	}
	if err := validateLedger(MySQL, rows[:6]); err != nil {
		return 0, 0, err
	}
	migration := initialCatalog[6]
	checksum, _ := migration.Checksum(MySQL)
	row := rows[6]
	if row.version != 7 || row.name != migration.name || row.checksum != checksum || row.dirty != 0 && row.dirty != 1 {
		return 0, 0, &CatalogMismatchError{Version: 7, Detail: "transition ledger row does not match the v7 catalog"}
	}
	if row.dirty == 0 {
		if err := verifyMySQLCatalogPrefixWith(ctx, query, 7, compatibility); err != nil {
			return 0, 0, err
		}
		return legacyTokenTransitionCleanV7, 6, nil
	}
	completed, err := verifyMySQLLegacyTokenDDLPrefix(ctx, query, compatibility)
	if err != nil {
		return 0, 0, err
	}
	return legacyTokenTransitionDirtyV7, completed, nil
}

var mysqlLegacyTokenTableOrder = []string{
	"m3_groups",
	"m3_user_group_memberships",
	"m3_user_policy_overrides",
	"m3_api_tokens",
	"m3_api_token_scopes",
	"m3_api_token_authority",
}

func verifyMySQLLegacyTokenDDLPrefix(ctx context.Context, query schemaQueryer, compatibility MySQLCompatibility) (int, error) {
	rows, err := query.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return 0, schemaQueryError("legacy token authority DDL prefix", err)
	}
	var tables []string
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			_ = rows.Close()
			return 0, schemaQueryError("legacy token authority DDL prefix", err)
		}
		tables = append(tables, table)
		if !strings.EqualFold(engine, "InnoDB") || !strings.EqualFold(rowFormat, "Dynamic") || !strings.EqualFold(collation, "utf8mb4_bin") {
			_ = rows.Close()
			return 0, &SchemaDriftError{Object: table, Detail: "table storage semantics differ from the catalog"}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, schemaQueryError("legacy token authority DDL prefix", err)
	}
	if err := rows.Close(); err != nil {
		return 0, schemaQueryError("legacy token authority DDL prefix", err)
	}
	present := make(map[string]bool, len(tables))
	for _, table := range tables {
		present[table] = true
	}
	completed := 0
	for completed < len(mysqlLegacyTokenTableOrder) && present[mysqlLegacyTokenTableOrder[completed]] {
		completed++
	}
	for _, table := range mysqlLegacyTokenTableOrder[completed:] {
		if present[table] {
			return 0, &SchemaDriftError{Object: "legacy token authority DDL prefix", Detail: "v7 tables are not a catalog statement prefix"}
		}
	}
	want := append(catalogPrefixTables(6, false), mysqlLegacyTokenTableOrder[:completed]...)
	sort.Strings(want)
	if err := compareInventory("legacy token authority DDL prefix", tables, want); err != nil {
		return 0, err
	}
	views, err := queryStrings(ctx, query, `SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return 0, schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return 0, &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}
	for table, columns := range catalogPrefixMySQLColumns(6) {
		if err := verifyMySQLColumns(ctx, query, table, columns); err != nil {
			return 0, err
		}
	}
	if err := verifyMySQLIndexSet(ctx, query, catalogPrefixMySQLIndexes(6), compatibility); err != nil {
		return 0, err
	}
	if compatibility.EnforcedCheckConstraint {
		for table := range catalogPrefixColumns(6) {
			if err := verifyMySQLTableChecks(ctx, query, table); err != nil {
				return 0, err
			}
		}
	}
	if err := verifyMySQLForeignKeyPrefixRows(ctx, query, 6); err != nil {
		return 0, err
	}
	if err := verifyMySQLCatalogPrefixDomains(ctx, query, 6); err != nil {
		return 0, err
	}
	for _, table := range mysqlLegacyTokenTableOrder[:completed] {
		if err := verifyMySQLColumns(ctx, query, table, expectedMySQLColumns[table]); err != nil {
			return 0, err
		}
		if err := verifyMySQLTableIndexes(ctx, query, table, expectedMySQLIndexes[table], compatibility); err != nil {
			return 0, err
		}
		if compatibility.EnforcedCheckConstraint {
			if err := verifyMySQLTableChecks(ctx, query, table); err != nil {
				return 0, err
			}
		}
		var tableRows int64
		if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&tableRows); err != nil || tableRows != 0 {
			return 0, &SchemaDriftError{Object: table, Detail: "dirty v7 DDL prefix contains callback data"}
		}
	}
	foreignKeyCount := 10
	switch {
	case completed >= 6:
		foreignKeyCount = 16
	case completed >= 5:
		foreignKeyCount = 15
	case completed >= 4:
		foreignKeyCount = 14
	case completed >= 3:
		foreignKeyCount = 13
	case completed >= 2:
		foreignKeyCount = 12
	}
	if err := verifyMySQLForeignKeySet(ctx, query, catalogPrefixMySQLForeignKeys(7)[:foreignKeyCount]); err != nil {
		return 0, err
	}
	return completed, nil
}

func verifyLegacyTokenAuthorityPostconditions(ctx context.Context, query schemaQueryer, dialect Dialect, digest string) error {
	checks := []struct {
		object string
		query  string
		args   []interface{}
	}{
		{object: "user group membership cardinality", query: `SELECT COUNT(*) FROM m1_users u WHERE (SELECT COUNT(*) FROM m3_user_group_memberships m WHERE m.user_id = u.id) <> 1`},
		{object: "user group membership inventory", query: `SELECT COUNT(*) FROM m3_user_group_memberships m LEFT JOIN m1_users u ON u.id = m.user_id LEFT JOIN m3_groups g ON g.id = m.group_id WHERE u.id IS NULL OR g.id IS NULL`},
		{object: "user default group assignment", query: `SELECT COUNT(*) FROM m1_users u WHERE (SELECT COUNT(*) FROM m3_user_group_memberships m JOIN m3_groups g ON g.id = m.group_id WHERE m.user_id = u.id AND g.system_key = CASE u.role WHEN 'admin' THEN 'default_admin' ELSE 'default_user' END) <> 1`},
		{object: "user policy override cardinality", query: `SELECT COUNT(*) FROM m1_users u WHERE (SELECT COUNT(*) FROM m3_user_policy_overrides p WHERE p.user_id = u.id AND p.policy_version = 1 AND p.can_login IS NULL AND p.can_upload_web IS NULL AND p.can_upload_api IS NULL AND p.can_publish_public IS NULL AND p.can_create_private_share IS NULL AND p.can_share_folder IS NULL AND p.can_create_api_token IS NULL AND p.storage_quota_bytes IS NULL AND p.max_file_size_bytes IS NULL AND p.max_file_count IS NULL AND p.monthly_egress_bytes IS NULL AND p.download_bandwidth_bps IS NULL AND p.max_share_lifetime_seconds IS NULL AND p.max_share_downloads IS NULL AND p.created_at = p.updated_at) <> 1`},
		{object: "user policy override inventory", query: `SELECT COUNT(*) FROM m3_user_policy_overrides p LEFT JOIN m1_users u ON u.id = p.user_id WHERE u.id IS NULL`},
		{object: "default admin policy", query: `SELECT COUNT(*) FROM m3_groups WHERE system_key = 'default_admin' AND name = 'Default administrators' AND status = 'active' AND policy_version = 1 AND can_login = '1' AND can_upload_web = '1' AND can_upload_api = '1' AND can_publish_public = '1' AND can_create_private_share = '1' AND can_share_folder = '1' AND can_create_api_token = '1' AND storage_quota_bytes = 0 AND max_file_size_bytes = 0 AND max_file_count = 0 AND monthly_egress_bytes = 0 AND download_bandwidth_bps = 0 AND max_share_lifetime_seconds = 0 AND max_share_downloads = 0 AND created_at = updated_at`},
		{object: "default user policy", query: `SELECT COUNT(*) FROM m3_groups WHERE system_key = 'default_user' AND name = 'Default users' AND status = 'active' AND policy_version = 1 AND can_login = '1' AND can_upload_web = '1' AND can_upload_api = '1' AND can_publish_public = '1' AND can_create_private_share = '1' AND can_share_folder = '1' AND can_create_api_token = '1' AND storage_quota_bytes = 0 AND max_file_size_bytes = 0 AND max_file_count = 0 AND monthly_egress_bytes = 0 AND download_bandwidth_bps = 0 AND max_share_lifetime_seconds = 0 AND max_share_downloads = 0 AND created_at = updated_at`},
		{object: "API token authority", query: `SELECT COUNT(*) FROM m3_api_token_authority WHERE id = 1 AND contract_version = 1 AND legacy_v1_state = 'disabled' AND v2_state = 'enabled' AND legacy_inventory_digest = ?`, args: []interface{}{digest}},
	}
	for _, check := range checks {
		var count int64
		if err := query.QueryRowContext(ctx, check.query, check.args...).Scan(&count); err != nil {
			return fmt.Errorf("migrate: verify %s: %w", check.object, err)
		}
		want := int64(0)
		if check.object == "default admin policy" || check.object == "default user policy" || check.object == "API token authority" {
			want = 1
		}
		if count != want {
			return &SchemaDriftError{Object: check.object, Detail: "transition callback did not establish required authority"}
		}
	}
	var groups, tokens, scopes, authorityRows int64
	if err := query.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM m3_groups), (SELECT COUNT(*) FROM m3_api_tokens), (SELECT COUNT(*) FROM m3_api_token_scopes), (SELECT COUNT(*) FROM m3_api_token_authority)`).Scan(&groups, &tokens, &scopes, &authorityRows); err != nil {
		return fmt.Errorf("migrate: verify legacy token authority inventory: %w", err)
	}
	if groups != 2 || tokens != 0 || scopes != 0 || authorityRows != 1 {
		return &SchemaDriftError{Object: "legacy token authority inventory", Detail: "default groups, v2 tokens, v2 token scopes, or authority singleton inventory differs"}
	}
	if err := verifyLegacyTokenCutoverEvent(ctx, query, digest); err != nil {
		return err
	}
	if dialect == SQLite {
		return verifyM3PolicyDomains(ctx, query, SQLite)
	}
	return verifyM3PolicyDomains(ctx, query, MySQL)
}

func verifyLegacyTokenCutoverEvent(ctx context.Context, query schemaQueryer, digest string) error {
	var eventID, occurredAt, updatedAt int64
	var actor sql.NullInt64
	var authMethod, targetType, targetID, action, result, reason, requestID, source, beforeJSON, afterJSON string
	var authorityBinding []byte
	if err := query.QueryRowContext(ctx, `SELECT e.event_id, e.occurred_at, e.actor_user_id, e.auth_method, e.target_type, e.target_id, e.action, e.result, e.reason, e.request_id, e.source_channel, e.before_json, e.after_json, a.projection_binding, a.updated_at FROM m3_api_token_authority a JOIN m1_audit_events e ON e.event_id = a.cutover_event_id WHERE a.id = 1`).
		Scan(&eventID, &occurredAt, &actor, &authMethod, &targetType, &targetID, &action, &result, &reason, &requestID, &source, &beforeJSON, &afterJSON, &authorityBinding, &updatedAt); err != nil {
		return fmt.Errorf("migrate: verify legacy token cutover event: %w", err)
	}
	if eventID <= 0 || occurredAt != updatedAt || actor.Valid || authMethod != "system" || targetType != "api_token_authority" || targetID != "1" ||
		action != "api_token_authority.transition" || result != "success" || reason != "legacy_api_token_authority_disabled" ||
		requestID != "legacy-token-authority-transition" || source != "cli" || len(authorityBinding) != 32 {
		return &SchemaDriftError{Object: "legacy token cutover event", Detail: "event metadata does not match the authority transition"}
	}
	var before map[string]json.RawMessage
	if err := json.Unmarshal([]byte(beforeJSON), &before); err != nil || before == nil || len(before) != 0 {
		return &SchemaDriftError{Object: "legacy token cutover event", Detail: "before metadata is not an empty object"}
	}
	var after map[string]json.RawMessage
	if err := json.Unmarshal([]byte(afterJSON), &after); err != nil || len(after) != 6 {
		return &SchemaDriftError{Object: "legacy token cutover event", Detail: "after metadata structure differs"}
	}
	var binding, inventory, legacyState, v2State string
	var contractVersion, metadataUpdatedAt int64
	fields := []struct {
		name  string
		value interface{}
	}{
		{name: "binding", value: &binding},
		{name: "contract_version", value: &contractVersion},
		{name: "inventory_digest", value: &inventory},
		{name: "legacy_state", value: &legacyState},
		{name: "updated_at", value: &metadataUpdatedAt},
		{name: "v2_state", value: &v2State},
	}
	for _, field := range fields {
		raw, ok := after[field.name]
		if !ok || json.Unmarshal(raw, field.value) != nil {
			return &SchemaDriftError{Object: "legacy token cutover event", Detail: "after metadata structure differs"}
		}
	}
	decodedBinding, err := hex.DecodeString(binding)
	if err != nil || len(decodedBinding) != 32 || binding != hex.EncodeToString(authorityBinding) || contractVersion != 1 || inventory != digest ||
		legacyState != "disabled" || metadataUpdatedAt != updatedAt || v2State != "enabled" {
		return &SchemaDriftError{Object: "legacy token cutover event", Detail: "after metadata does not match the authority row"}
	}
	var transitions int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'api_token_authority.transition'`).Scan(&transitions); err != nil {
		return fmt.Errorf("migrate: verify legacy token cutover event inventory: %w", err)
	}
	if transitions != 1 {
		return &SchemaDriftError{Object: "legacy token cutover event", Detail: "transition event inventory differs"}
	}
	return nil
}

func verifyLegacyTokenCleanLedger(ctx context.Context, query queryer, dialect Dialect) error {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return err
	}
	if len(rows) != 7 {
		return &CatalogMismatchError{Version: 7, Detail: "legacy token authority callback changed the migration ledger"}
	}
	return validateLedger(dialect, rows)
}

func validLegacyInventoryDigest(digest string) bool {
	if len(digest) != 64 {
		return false
	}
	for index := range digest {
		if digest[index] < '0' || digest[index] > '9' && digest[index] < 'a' || digest[index] > 'f' {
			return false
		}
	}
	return true
}
