package migrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ContentAuthorityOperation inventories the legacy Resource projection when
// seal is false and writes the v2 content rows and audit event when seal is
// true. The coordinator owns the transaction and schema lock.
type ContentAuthorityOperation func(context.Context, *sql.Tx, bool) (string, error)

// InspectContentAuthorityTransition returns the callback's canonical legacy
// Resource inventory digest without persisting schema, ledger, or authority
// changes.
func InspectContentAuthorityTransition(ctx context.Context, db *sql.DB, dialect Dialect, operation ContentAuthorityOperation) (string, error) {
	if err := validateContentAuthorityOperation(ctx, db, dialect, operation); err != nil {
		return "", err
	}
	switch dialect {
	case SQLite:
		return inspectSQLiteContentAuthority(ctx, db, operation)
	case MySQL:
		return inspectMySQLContentAuthority(ctx, db, operation)
	default:
		return "", &DialectError{Dialect: dialect}
	}
}

// ApplyContentAuthorityTransition is the operator-controlled v7-to-v8 path
// for an installed database. SQLite seals DDL and callback DML atomically.
// MySQL durably records dirty v8 before resuming its implicit-commit DDL and
// only clears it after the callback and all postconditions have succeeded.
func ApplyContentAuthorityTransition(ctx context.Context, db *sql.DB, dialect Dialect, operation ContentAuthorityOperation) error {
	if err := validateContentAuthorityOperation(ctx, db, dialect, operation); err != nil {
		return err
	}
	switch dialect {
	case SQLite:
		return applySQLiteContentAuthority(ctx, db, operation)
	case MySQL:
		return applyMySQLContentAuthority(ctx, db, operation)
	default:
		return &DialectError{Dialect: dialect}
	}
}

func validateContentAuthorityOperation(ctx context.Context, db *sql.DB, dialect Dialect, operation ContentAuthorityOperation) error {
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
		return &SchemaDriftError{Object: "content authority transition", Detail: "authority operation is required"}
	}
	return VerifyDatabaseSettings(ctx, db, dialect)
}

type contentAuthorityTransitionState int

const (
	contentTransitionV7 contentAuthorityTransitionState = iota + 1
	contentTransitionDirtyV8
	contentTransitionCleanV8
)

const contentAuthorityTableCount = 6

var contentAuthorityTableOrder = []string{
	"m4_folders",
	"m4_blobs",
	"m4_resources",
	"m4_tags",
	"m4_resource_tags",
	"m4_content_authority",
}

func inspectSQLiteContentAuthority(ctx context.Context, db *sql.DB, operation ContentAuthorityOperation) (digest string, resultErr error) {
	// query_only makes the callback read-only even for SQLite drivers that do
	// not enforce sql.TxOptions.ReadOnly themselves.
	conn, err := db.Conn(ctx)
	if err != nil {
		return "", fmt.Errorf("migrate: reserve content authority inspection connection: %w", err)
	}
	defer conn.Close()
	var originalQueryOnly int
	if err := conn.QueryRowContext(ctx, `PRAGMA query_only`).Scan(&originalQueryOnly); err != nil || originalQueryOnly != 0 && originalQueryOnly != 1 {
		return "", &DatabaseSettingsError{Dialect: SQLite, Setting: "PRAGMA query_only", Expected: "0 or 1", Actual: "unavailable", Cause: err}
	}
	if originalQueryOnly == 0 {
		if _, err := conn.ExecContext(ctx, `PRAGMA query_only = ON`); err != nil {
			return "", &DatabaseSettingsError{Dialect: SQLite, Setting: "PRAGMA query_only", Expected: "1 during inspection", Actual: "unavailable", Cause: err}
		}
		defer func() {
			resetCtx, cancel := context.WithTimeout(context.Background(), mysqlReleaseWait)
			_, resetErr := conn.ExecContext(resetCtx, `PRAGMA query_only = OFF`)
			cancel()
			if resetErr == nil {
				return
			}
			_ = conn.Raw(func(interface{}) error { return driver.ErrBadConn })
			resetErr = fmt.Errorf("migrate: restore SQLite query_only after content authority inspection: %w", resetErr)
			if resultErr == nil {
				resultErr = resetErr
			} else {
				resultErr = &combinedError{primary: resultErr, secondary: resetErr}
			}
		}()
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", fmt.Errorf("migrate: begin content authority inspection: %w", err)
	}
	defer tx.Rollback()
	state, _, err := classifySQLiteContentAuthorityState(ctx, tx)
	if err != nil {
		return "", err
	}
	if state == contentTransitionCleanV8 {
		return "", ErrContentAuthorityTransitionComplete
	}
	digest, err = operation(ctx, tx, false)
	if err != nil {
		return "", err
	}
	if !validContentInventoryDigest(digest) {
		return "", &SchemaDriftError{Object: "content inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	return digest, nil
}

func applySQLiteContentAuthority(ctx context.Context, db *sql.DB, operation ContentAuthorityOperation) error {
	tx, err := beginSQLiteResourceAuthorityTx(ctx, db, "content authority transition")
	if err != nil {
		return err
	}
	defer tx.Rollback()

	state, completed, err := classifySQLiteContentAuthorityState(ctx, tx)
	if err != nil {
		return err
	}
	if state == contentTransitionCleanV8 {
		return ErrContentAuthorityTransitionComplete
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT content_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: begin content authority inspection savepoint: %w", err)
	}
	digest, err := operation(ctx, tx, false)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT content_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: roll back content authority inspection: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `RELEASE SAVEPOINT content_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: release content authority inspection savepoint: %w", err)
	}
	if !validContentInventoryDigest(digest) {
		return &SchemaDriftError{Object: "content inventory digest", Detail: "callback returned a non-canonical digest"}
	}

	migration := initialCatalog[7]
	checksum, err := migration.Checksum(SQLite)
	if err != nil {
		return err
	}
	appliedAt := time.Now().UTC().UnixMicro()
	if state == contentTransitionV7 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.version, migration.name, checksum, appliedAt); err != nil {
			return fmt.Errorf("migrate: mark content authority transition dirty: %w", err)
		}
		completed = 0
	}
	statements, err := migration.Statements(SQLite)
	if err != nil {
		return err
	}
	for index := completed; index < len(statements); index++ {
		if _, err := tx.ExecContext(ctx, statements[index]); err != nil {
			return &MigrationError{Version: migration.version, Name: migration.name, Statement: index + 1, Cause: err}
		}
	}
	if err := verifyContentDirtyLedger(ctx, tx, SQLite); err != nil {
		return err
	}

	sealedDigest, err := operation(ctx, tx, true)
	if err != nil {
		return err
	}
	if !validContentInventoryDigest(sealedDigest) || sealedDigest != digest {
		return &SchemaDriftError{Object: "content inventory digest", Detail: "inspection and seal digests differ"}
	}
	if err := verifyContentDirtyLedger(ctx, tx, SQLite); err != nil {
		return err
	}
	if err := verifyContentAuthorityPostconditions(ctx, tx, SQLite, digest); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = 8 AND dirty = 1`, appliedAt)
	if err != nil {
		return fmt.Errorf("migrate: clear content authority transition dirty state: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &SchemaDriftError{Object: "content authority transition ledger", Detail: "dirty v8 row was changed by the callback"}
	}
	if err := verifyContentCleanLedger(ctx, tx, SQLite); err != nil {
		return err
	}
	if err := verifySQLiteCatalogPrefixWith(ctx, tx, 8); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit content authority transition: %w", err)
	}
	return nil
}

func inspectMySQLContentAuthority(ctx context.Context, db *sql.DB, operation ContentAuthorityOperation) (digest string, resultErr error) {
	conn, release, err := acquireMySQLResourceAuthorityLock(ctx, db)
	if err != nil {
		return "", err
	}
	defer func() {
		// go-sql-driver/mysql closes a connection when a read-only write returns
		// ErrBadConn; the server has already released its advisory lock.
		if errors.Is(resultErr, driver.ErrBadConn) {
			_ = conn.Raw(func(interface{}) error { return driver.ErrBadConn })
			_ = conn.Close()
			return
		}
		resultErr = combineMySQLAuthorityTransitionError(resultErr, release())
	}()
	if err := verifyMySQLResourceAuthorityGuardConn(ctx, conn); err != nil {
		return "", err
	}
	compatibility, err := inspectMySQLCompatibilityQuery(ctx, conn)
	if err != nil {
		return "", err
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	state, _, err := classifyMySQLContentAuthorityState(ctx, tx, compatibility)
	if err != nil {
		return "", err
	}
	if state == contentTransitionCleanV8 {
		return "", ErrContentAuthorityTransitionComplete
	}
	digest, err = operation(ctx, tx, false)
	if err != nil {
		return "", err
	}
	if !validContentInventoryDigest(digest) {
		return "", &SchemaDriftError{Object: "content inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	return digest, nil
}

func applyMySQLContentAuthority(ctx context.Context, db *sql.DB, operation ContentAuthorityOperation) (resultErr error) {
	conn, release, err := acquireMySQLResourceAuthorityLock(ctx, db)
	if err != nil {
		return err
	}
	defer func() {
		if errors.Is(resultErr, driver.ErrBadConn) {
			_ = conn.Raw(func(interface{}) error { return driver.ErrBadConn })
			_ = conn.Close()
			return
		}
		resultErr = combineMySQLAuthorityTransitionError(resultErr, release())
	}()
	if err := verifyMySQLResourceAuthorityGuardConn(ctx, conn); err != nil {
		return err
	}
	compatibility, err := inspectMySQLCompatibilityQuery(ctx, conn)
	if err != nil {
		return err
	}

	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	state, completed, err := classifyMySQLContentAuthorityState(ctx, tx, compatibility)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if state == contentTransitionCleanV8 {
		_ = tx.Rollback()
		return ErrContentAuthorityTransitionComplete
	}
	digest, err := operation(ctx, tx, false)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if !validContentInventoryDigest(digest) {
		_ = tx.Rollback()
		return &SchemaDriftError{Object: "content inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	if err := tx.Rollback(); err != nil {
		return fmt.Errorf("migrate: roll back content authority inspection: %w", err)
	}

	migration := initialCatalog[7]
	checksum, err := migration.Checksum(MySQL)
	if err != nil {
		return err
	}
	if state == contentTransitionV7 {
		if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.version, migration.name, checksum, time.Now().UTC().UnixMicro()); err != nil {
			return fmt.Errorf("migrate: mark MySQL content authority transition dirty: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
			return fmt.Errorf("migrate: commit MySQL content authority dirty marker: %w", err)
		}
		completed = 0
	}
	statements, err := migration.Statements(MySQL)
	if err != nil {
		return err
	}
	for index := completed; index < len(statements); index++ {
		if _, err := conn.ExecContext(ctx, statements[index]); err != nil {
			return &MigrationError{Version: migration.version, Name: migration.name, Statement: index + 1, Cause: err}
		}
	}

	tx, err = conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := verifyContentDirtyLedger(ctx, tx, MySQL); err != nil {
		return err
	}
	if _, err := verifyMySQLContentDDLPrefix(ctx, tx, compatibility); err != nil {
		return err
	}
	sealedDigest, err := operation(ctx, tx, true)
	if err != nil {
		return err
	}
	if !validContentInventoryDigest(sealedDigest) || sealedDigest != digest {
		return &SchemaDriftError{Object: "content inventory digest", Detail: "inspection and seal digests differ"}
	}
	if err := verifyContentDirtyLedger(ctx, tx, MySQL); err != nil {
		return err
	}
	if err := verifyContentAuthorityPostconditions(ctx, tx, MySQL, digest); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = 8 AND dirty = 1`, time.Now().UTC().UnixMicro())
	if err != nil {
		return fmt.Errorf("migrate: clear MySQL content authority dirty state: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &SchemaDriftError{Object: "content authority transition ledger", Detail: "dirty v8 row was changed by the callback"}
	}
	if err := verifyContentCleanLedger(ctx, tx, MySQL); err != nil {
		return err
	}
	compatibility, err = inspectMySQLCompatibilityQuery(ctx, tx)
	if err != nil {
		return err
	}
	if err := verifyMySQLCatalogPrefixWith(ctx, tx, 8, compatibility); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit MySQL content authority seal: %w", err)
	}
	return nil
}

func classifySQLiteContentAuthorityState(ctx context.Context, query schemaQueryer) (contentAuthorityTransitionState, int, error) {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return 0, 0, err
	}
	if len(rows) > 8 {
		if err := validateLedger(SQLite, rows); err != nil {
			return 0, 0, err
		}
		if err := verifySQLiteCatalogPrefixWith(ctx, query, len(rows)); err != nil {
			return 0, 0, err
		}
		if err := verifyCompletedContentAuthority(ctx, query, SQLite); err != nil {
			return 0, 0, err
		}
		return contentTransitionCleanV8, len(initialCatalog[7].sqlite), nil
	}
	switch len(rows) {
	case 7:
		if err := validateLedger(SQLite, rows); err != nil {
			return 0, 0, err
		}
		if err := verifySQLiteCatalogPrefixWith(ctx, query, 7); err != nil {
			return 0, 0, err
		}
		return contentTransitionV7, 0, nil
	case 8:
		if err := validateLedger(SQLite, rows[:7]); err != nil {
			return 0, 0, err
		}
		if err := validateContentAuthorityLedgerRow(SQLite, rows[7]); err != nil {
			return 0, 0, err
		}
		if rows[7].dirty == 0 {
			if err := verifySQLiteCatalogPrefixWith(ctx, query, 8); err != nil {
				return 0, 0, err
			}
			if err := verifyCompletedContentAuthority(ctx, query, SQLite); err != nil {
				return 0, 0, err
			}
			return contentTransitionCleanV8, len(initialCatalog[7].sqlite), nil
		}
		completed, err := verifySQLiteContentDDLPrefix(ctx, query)
		if err != nil {
			return 0, 0, err
		}
		return contentTransitionDirtyV8, completed, nil
	default:
		return 0, 0, &CatalogMismatchError{Version: 8, Detail: "content authority transition requires an exact clean v7 catalog prefix or its own dirty v8 state"}
	}
}

func classifyMySQLContentAuthorityState(ctx context.Context, query schemaQueryer, compatibility MySQLCompatibility) (contentAuthorityTransitionState, int, error) {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return 0, 0, err
	}
	if len(rows) > 8 {
		if err := validateLedger(MySQL, rows); err != nil {
			return 0, 0, err
		}
		if err := verifyMySQLCatalogPrefixWith(ctx, query, len(rows), compatibility); err != nil {
			return 0, 0, err
		}
		if err := verifyCompletedContentAuthority(ctx, query, MySQL); err != nil {
			return 0, 0, err
		}
		return contentTransitionCleanV8, contentAuthorityTableCount, nil
	}
	switch len(rows) {
	case 7:
		if err := validateLedger(MySQL, rows); err != nil {
			return 0, 0, err
		}
		if err := verifyMySQLCatalogPrefixWith(ctx, query, 7, compatibility); err != nil {
			return 0, 0, err
		}
		return contentTransitionV7, 0, nil
	case 8:
		if err := validateLedger(MySQL, rows[:7]); err != nil {
			return 0, 0, err
		}
		if err := validateContentAuthorityLedgerRow(MySQL, rows[7]); err != nil {
			return 0, 0, err
		}
		if rows[7].dirty == 0 {
			if err := verifyMySQLCatalogPrefixWith(ctx, query, 8, compatibility); err != nil {
				return 0, 0, err
			}
			if err := verifyCompletedContentAuthority(ctx, query, MySQL); err != nil {
				return 0, 0, err
			}
			return contentTransitionCleanV8, contentAuthorityTableCount, nil
		}
		completed, err := verifyMySQLContentDDLPrefix(ctx, query, compatibility)
		if err != nil {
			return 0, 0, err
		}
		return contentTransitionDirtyV8, completed, nil
	default:
		return 0, 0, &CatalogMismatchError{Version: 8, Detail: "content authority transition requires an exact clean v7 catalog prefix or its own dirty v8 state"}
	}
}

func validateContentAuthorityLedgerRow(dialect Dialect, row ledgerRow) error {
	migration := initialCatalog[7]
	checksum, err := migration.Checksum(dialect)
	if err != nil {
		return err
	}
	if row.version != 8 || row.name != migration.name || row.checksum != checksum || row.dirty != 0 && row.dirty != 1 {
		return &CatalogMismatchError{Version: 8, Detail: "transition ledger row does not match the v8 catalog"}
	}
	return nil
}

func verifyContentDirtyLedger(ctx context.Context, query queryer, dialect Dialect) error {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return err
	}
	if len(rows) != 8 {
		return &CatalogMismatchError{Version: 8, Detail: "content authority callback changed the migration ledger cardinality"}
	}
	if err := validateLedger(dialect, rows[:7]); err != nil {
		return err
	}
	if err := validateContentAuthorityLedgerRow(dialect, rows[7]); err != nil {
		return err
	}
	if rows[7].dirty != 1 {
		return &SchemaDriftError{Object: "content authority transition ledger", Detail: "dirty v8 row is not dirty during seal"}
	}
	return nil
}

func verifyContentCleanLedger(ctx context.Context, query queryer, dialect Dialect) error {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return err
	}
	if len(rows) != 8 {
		return &CatalogMismatchError{Version: 8, Detail: "content authority transition changed the migration ledger cardinality"}
	}
	return validateLedger(dialect, rows)
}

func verifyMySQLContentDDLPrefix(ctx context.Context, query schemaQueryer, compatibility MySQLCompatibility) (int, error) {
	rows, err := query.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return 0, schemaQueryError("content authority DDL prefix", err)
	}
	var tables []string
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			_ = rows.Close()
			return 0, schemaQueryError("content authority DDL prefix", err)
		}
		tables = append(tables, table)
		if !strings.EqualFold(engine, "InnoDB") || !strings.EqualFold(rowFormat, "Dynamic") || !strings.EqualFold(collation, "utf8mb4_bin") {
			_ = rows.Close()
			return 0, &SchemaDriftError{Object: table, Detail: "table storage semantics differ from the catalog"}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, schemaQueryError("content authority DDL prefix", err)
	}
	if err := rows.Close(); err != nil {
		return 0, schemaQueryError("content authority DDL prefix", err)
	}
	present := make(map[string]bool, len(tables))
	for _, table := range tables {
		present[table] = true
	}
	completed := 0
	for completed < len(contentAuthorityTableOrder) && present[contentAuthorityTableOrder[completed]] {
		completed++
	}
	for _, table := range contentAuthorityTableOrder[completed:] {
		if present[table] {
			return 0, &SchemaDriftError{Object: "content authority DDL prefix", Detail: "v8 tables are not a catalog statement prefix"}
		}
	}
	want := append(catalogPrefixTables(7, false), contentAuthorityTableOrder[:completed]...)
	sort.Strings(want)
	if err := compareInventory("content authority DDL prefix", tables, want); err != nil {
		return 0, err
	}
	views, err := queryStrings(ctx, query, `SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return 0, schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return 0, &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}

	// verifyMySQLCatalogPrefixWith cannot be used here because it deliberately
	// rejects the m4 tables that are already present in a partial DDL prefix.
	for table, columns := range catalogPrefixMySQLColumns(7) {
		if err := verifyMySQLColumns(ctx, query, table, columns); err != nil {
			return 0, err
		}
	}
	if err := verifyMySQLIndexSet(ctx, query, catalogPrefixMySQLIndexes(7), compatibility); err != nil {
		return 0, err
	}
	if compatibility.EnforcedCheckConstraint {
		for table := range catalogPrefixColumns(7) {
			if err := verifyMySQLTableChecks(ctx, query, table); err != nil {
				return 0, err
			}
		}
	}
	for _, table := range contentAuthorityTableOrder[:completed] {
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
		if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&tableRows); err != nil {
			return 0, schemaQueryError(table+" rows", err)
		}
		if tableRows != 0 {
			return 0, &SchemaDriftError{Object: table, Detail: "dirty v8 DDL prefix contains callback data"}
		}
	}
	foreignKeys := append([]foreignKeySpec(nil), catalogPrefixMySQLForeignKeys(7)...)
	foreignKeys = append(foreignKeys, requiredForeignKeys[16:16+contentAuthorityForeignKeyCount(completed)]...)
	if err := verifyMySQLForeignKeySet(ctx, query, foreignKeys); err != nil {
		return 0, err
	}
	if err := verifyMySQLForeignKeyPrefixRows(ctx, query, 7); err != nil {
		return 0, err
	}
	if err := verifyMySQLContentForeignKeyRows(ctx, query, completed); err != nil {
		return 0, err
	}
	if err := verifyMySQLCatalogPrefixDomains(ctx, query, 7); err != nil {
		return 0, err
	}
	return completed, nil
}

func verifyMySQLContentForeignKeyRows(ctx context.Context, query schemaQueryer, completed int) error {
	var checks []struct {
		object string
		query  string
	}
	if completed >= 1 {
		checks = append(checks, struct{ object, query string }{object: "m4_folders.owner_user_id", query: `SELECT 1 FROM m4_folders child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`}, struct{ object, query string }{object: "m4_folders.parent_folder_id", query: `SELECT 1 FROM m4_folders child LEFT JOIN m4_folders parent ON parent.id = child.parent_folder_id AND parent.owner_user_id = child.owner_user_id WHERE child.parent_folder_id IS NOT NULL AND parent.id IS NULL LIMIT 1`})
	}
	if completed >= 2 {
		checks = append(checks, struct{ object, query string }{object: "m4_blobs.source_intake_id", query: `SELECT 1 FROM m4_blobs child LEFT JOIN m1_upload_intakes parent ON parent.id = child.source_intake_id WHERE parent.id IS NULL LIMIT 1`}, struct{ object, query string }{object: "m4_blobs.owner_user_id", query: `SELECT 1 FROM m4_blobs child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`})
	}
	if completed >= 3 {
		checks = append(checks, struct{ object, query string }{object: "m4_resources.folder_id", query: `SELECT 1 FROM m4_resources child LEFT JOIN m4_folders parent ON parent.id = child.folder_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`}, struct{ object, query string }{object: "m4_resources.blob_id", query: `SELECT 1 FROM m4_resources child LEFT JOIN m4_blobs parent ON parent.id = child.blob_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`}, struct{ object, query string }{object: "m4_resources.legacy_m2_resource_id", query: `SELECT 1 FROM m4_resources child LEFT JOIN m2_resources parent ON parent.id = child.legacy_m2_resource_id WHERE parent.id IS NULL LIMIT 1`})
	}
	if completed >= 4 {
		checks = append(checks, struct{ object, query string }{object: "m4_tags.owner_user_id", query: `SELECT 1 FROM m4_tags child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`})
	}
	if completed >= 5 {
		checks = append(checks, struct{ object, query string }{object: "m4_resource_tags.resource_id", query: `SELECT 1 FROM m4_resource_tags child LEFT JOIN m4_resources parent ON parent.id = child.resource_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`}, struct{ object, query string }{object: "m4_resource_tags.tag_id", query: `SELECT 1 FROM m4_resource_tags child LEFT JOIN m4_tags parent ON parent.id = child.tag_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`})
	}
	if completed >= 6 {
		checks = append(checks, struct{ object, query string }{object: "m4_content_authority.cutover_event_id", query: `SELECT 1 FROM m4_content_authority child LEFT JOIN m1_audit_events parent ON parent.event_id = child.cutover_event_id WHERE parent.event_id IS NULL LIMIT 1`})
	}
	for _, check := range checks {
		var present int
		err := query.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row violates foreign key"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" rows", err)
		}
	}
	return nil
}

func verifySQLiteContentDDLPrefix(ctx context.Context, query schemaQueryer) (int, error) {
	allM4Tables := append([]string(nil), contentAuthorityTableOrder...)
	tables, err := queryStrings(ctx, query, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return 0, schemaQueryError("content authority DDL prefix", err)
	}
	present := make(map[string]bool, len(tables))
	for _, table := range tables {
		present[table] = true
	}
	completedTables := 0
	for completedTables < len(allM4Tables) && present[allM4Tables[completedTables]] {
		completedTables++
	}
	for _, table := range allM4Tables[completedTables:] {
		if present[table] {
			return 0, &SchemaDriftError{Object: "content authority DDL prefix", Detail: "v8 tables are not a catalog statement prefix"}
		}
	}
	views, err := queryStrings(ctx, query, `SELECT name FROM sqlite_master WHERE type = 'view' ORDER BY name`)
	if err != nil {
		return 0, schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return 0, &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}
	triggers, err := queryStrings(ctx, query, `SELECT name FROM sqlite_master WHERE type = 'trigger' ORDER BY name`)
	if err != nil {
		return 0, schemaQueryError("triggers", err)
	}
	if len(triggers) != 0 {
		return 0, &SchemaDriftError{Object: "triggers", Detail: "unexpected trigger present"}
	}

	statements, err := initialCatalog[7].Statements(SQLite)
	if err != nil {
		return 0, err
	}
	lastCandidate := len(statements)
	if completedTables < contentAuthorityTableCount {
		lastCandidate = completedTables
	}
	var lastErr error = &SchemaDriftError{Object: "content authority DDL prefix", Detail: "schema is not a catalog statement prefix"}
	for completed := completedTables; completed <= lastCandidate; completed++ {
		if err := verifySQLiteContentDDLPrefixAt(ctx, query, tables, completedTables, completed, statements); err == nil {
			return completed, nil
		} else {
			lastErr = err
		}
	}
	return 0, lastErr
}

func verifySQLiteContentDDLPrefixAt(ctx context.Context, query schemaQueryer, tables []string, completedTables, completed int, statements []string) error {
	wantTables := append([]string(nil), catalogPrefixTables(7, true)...)
	wantTables = append(wantTables, contentAuthorityTableOrder[:completedTables]...)
	sort.Strings(wantTables)
	if err := compareInventory("content authority DDL prefix", tables, wantTables); err != nil {
		return err
	}
	columns := catalogPrefixColumns(7)
	definitions, err := sqliteCatalogPrefixDefinitions(7)
	if err != nil {
		return err
	}
	allDefinitions, err := sqliteCatalogPrefixDefinitions(8)
	if err != nil {
		return err
	}
	for _, table := range contentAuthorityTableOrder[:completedTables] {
		columns[table] = append([]string(nil), schemaColumns[table]...)
		definitions[table] = allDefinitions[table]
	}
	for table, expected := range columns {
		actual, err := sqliteColumns(ctx, query, table)
		if err != nil {
			return err
		}
		if err := compareInventory(table+" columns", actual, expected); err != nil {
			return err
		}
		var ddl string
		if err := query.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
			return schemaQueryError(table+" definition", err)
		}
		if normalizeDDL(ddl) != normalizeDDL(definitions[table]) {
			return &SchemaDriftError{Object: table, Detail: "table definition differs from the catalog prefix"}
		}
	}
	indexes := catalogPrefixSQLiteIndexes(7)
	indexDefinitions := catalogPrefixSQLiteIndexDefinitions(7)
	for _, table := range contentAuthorityTableOrder[:completedTables] {
		indexes[table] = nil
		for _, expected := range expectedSQLiteIndexes[table] {
			if expected.name == "" {
				indexes[table] = append(indexes[table], expected)
				continue
			}
			for index, statement := range statements {
				if index >= completed || !strings.Contains(statement, " "+expected.name+" ") {
					continue
				}
				indexes[table] = append(indexes[table], expected)
				indexDefinitions[expected.name] = statement
				break
			}
		}
	}
	if err := verifySQLiteIndexSet(ctx, query, indexes, indexDefinitions); err != nil {
		return err
	}
	foreignKeys := append([]foreignKeySpec(nil), catalogPrefixForeignKeys(7)...)
	foreignKeys = append(foreignKeys, requiredForeignKeys[16:16+contentAuthorityForeignKeyCount(completedTables)]...)
	if err := verifySQLiteForeignKeySet(ctx, query, columns, foreignKeys); err != nil {
		return err
	}
	// A SQLite CREATE TABLE prefix may precede the separate unique indexes used
	// by a later composite parent key. Verify row bindings directly so an exact
	// statement prefix remains inspectable without weakening the final check.
	if err := verifyMySQLForeignKeyPrefixRows(ctx, query, 7); err != nil {
		return err
	}
	if err := verifyMySQLContentForeignKeyRows(ctx, query, completedTables); err != nil {
		return err
	}
	if err := verifySQLiteCatalogPrefixDomains(ctx, query, 7); err != nil {
		return err
	}
	var lockRows, lockMarker int
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN id = 1 THEN 1 ELSE 0 END), 0) FROM schema_migration_lock`).Scan(&lockRows, &lockMarker); err != nil {
		return schemaQueryError("schema migration lock row", err)
	}
	if lockRows != 1 || lockMarker != 1 {
		return &SchemaDriftError{Object: "schema migration lock row", Detail: "lock row inventory differs"}
	}
	for _, table := range contentAuthorityTableOrder[:completedTables] {
		var rows int64
		if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&rows); err != nil {
			return schemaQueryError(table+" rows", err)
		}
		if rows != 0 {
			return &SchemaDriftError{Object: table, Detail: "dirty v8 DDL prefix contains callback data"}
		}
	}
	return nil
}

func contentAuthorityForeignKeyCount(completed int) int {
	counts := []int{0, 3, 5, 10, 11, 15, 16}
	if completed < 0 || completed >= len(counts) {
		return 0
	}
	return counts[completed]
}

func verifyContentAuthorityPostconditions(ctx context.Context, query schemaQueryer, dialect Dialect, digest string) error {
	if !validContentInventoryDigest(digest) {
		return &SchemaDriftError{Object: "content inventory digest", Detail: "digest is not canonical"}
	}

	checks := []struct {
		object string
		query  string
		want   int64
		args   []interface{}
	}{
		{object: "m4_folders root cardinality", query: `SELECT COUNT(*) FROM m1_users u WHERE (SELECT COUNT(*) FROM m4_folders f WHERE f.owner_user_id = u.id AND f.parent_folder_id IS NULL AND f.root_owner_user_id = u.id AND f.name IS NULL AND f.active_name IS NULL AND f.status = 'active' AND f.recycled_at IS NULL) <> 1`, want: 0},
		{object: "m4_folders inventory", query: `SELECT (SELECT COUNT(*) FROM m4_folders) - (SELECT COUNT(*) FROM m1_users)`, want: 0},
		{object: "m4 content blob/resource cardinality", query: `SELECT (SELECT COUNT(*) FROM m4_blobs) - (SELECT COUNT(*) FROM m2_resources), (SELECT COUNT(*) FROM m4_resources) - (SELECT COUNT(*) FROM m2_resources)`, want: 0},
		{object: "m4 resource projection mapping", query: `SELECT COUNT(*) FROM m2_resources legacy LEFT JOIN m4_blobs b ON b.id = legacy.id AND b.owner_user_id = legacy.owner_id AND b.source_intake_id = legacy.id LEFT JOIN m4_resources r ON r.id = legacy.id AND r.legacy_m2_resource_id = legacy.id AND r.owner_user_id = legacy.owner_id AND r.blob_id = b.id AND ((legacy.status = 'active' AND r.state = 'active' AND r.recycled_at IS NULL) OR (legacy.status = 'deleted' AND r.state = 'recycled' AND r.recycled_at IS NOT NULL)) WHERE b.id IS NULL OR r.id IS NULL`, want: 0},
		{object: "m4_tags inventory", query: `SELECT COUNT(*) FROM m4_tags`, want: 0},
		{object: "m4_resource_tags inventory", query: `SELECT COUNT(*) FROM m4_resource_tags`, want: 0},
	}
	for _, check := range checks {
		if check.object == "m4 content blob/resource cardinality" {
			var blobs, resources int64
			if err := query.QueryRowContext(ctx, check.query).Scan(&blobs, &resources); err != nil {
				return schemaQueryError(check.object, err)
			}
			if blobs != 0 || resources != 0 {
				return &SchemaDriftError{Object: check.object, Detail: "v2 blob and resource counts do not equal the legacy Resource count"}
			}
			continue
		}
		var actual int64
		if err := query.QueryRowContext(ctx, check.query, check.args...).Scan(&actual); err != nil {
			return schemaQueryError(check.object, err)
		}
		if actual != check.want {
			return &SchemaDriftError{Object: check.object, Detail: "transition callback did not establish the required inventory"}
		}
	}

	var authorityRows, matchingAuthorityRows int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN id = 1 AND contract_version = 1 AND legacy_m2_state = 'projection_only' AND v2_state = 'enabled' AND legacy_inventory_digest = ? THEN 1 ELSE 0 END), 0) FROM m4_content_authority`, digest).Scan(&authorityRows, &matchingAuthorityRows); err != nil {
		return schemaQueryError("m4_content_authority cardinality", err)
	}
	if authorityRows != 1 || matchingAuthorityRows != 1 {
		return &SchemaDriftError{Object: "m4_content_authority", Detail: "authority singleton or digest differs from the inspected inventory"}
	}
	if err := verifyContentCutoverEvent(ctx, query); err != nil {
		return err
	}
	return verifyM4ContentDomains(ctx, query, dialect)
}

func verifyCompletedContentAuthority(ctx context.Context, query schemaQueryer, dialect Dialect) error {
	var installed int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_install_state WHERE installed_at IS NOT NULL`).Scan(&installed); err != nil {
		return schemaQueryError("content authority installation state", err)
	}
	if installed == 0 {
		return nil
	}
	// Content is mutable after cutover. Migration verifies its relational
	// structure; authn replays the authenticated business history.
	return verifyM4ContentDomains(ctx, query, dialect)
}

func verifyContentCutoverEvent(ctx context.Context, query schemaQueryer) error {
	var eventID, occurredAt, updatedAt int64
	var actor sql.NullInt64
	var authMethod, targetType, targetID, action, result, reason, source string
	var binding []byte
	if err := query.QueryRowContext(ctx, `SELECT e.event_id, e.occurred_at, e.actor_user_id, e.auth_method, e.target_type, e.target_id, e.action, e.result, e.reason, e.source_channel, a.projection_binding, a.updated_at FROM m4_content_authority a JOIN m1_audit_events e ON e.event_id = a.cutover_event_id WHERE a.id = 1`).Scan(&eventID, &occurredAt, &actor, &authMethod, &targetType, &targetID, &action, &result, &reason, &source, &binding, &updatedAt); err != nil {
		return schemaQueryError("content authority cutover event", err)
	}
	offlineTransition := !actor.Valid && authMethod == "system" && reason == "legacy_resource_projection_cutover" && source == "cli"
	freshBootstrap := actor.Valid && actor.Int64 > 0 && authMethod == "bootstrap" && reason == "fresh_content_authority_enabled" && (source == "cli" || source == "web")
	if eventID <= 0 || occurredAt != updatedAt || targetType != "content_authority" || targetID != "1" || action != "content_authority.transition" || result != "success" || (!offlineTransition && !freshBootstrap) || len(binding) != 32 {
		return &SchemaDriftError{Object: "content authority cutover event", Detail: "event metadata does not match the authority transition"}
	}
	var transitions int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'content_authority.transition'`).Scan(&transitions); err != nil {
		return schemaQueryError("content authority cutover event inventory", err)
	}
	if transitions != 1 {
		return &SchemaDriftError{Object: "content authority cutover event", Detail: "transition event inventory differs"}
	}
	return nil
}

func validContentInventoryDigest(digest string) bool {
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
