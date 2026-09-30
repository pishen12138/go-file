package migrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// ShareAuthorityOperation inventories legacy Share authority when seal is
// false and writes the v10 authority singleton and audit event when seal is
// true. The coordinator owns the transaction and schema lock.
type ShareAuthorityOperation func(context.Context, *sql.Tx, bool) (string, error)

// InspectShareAuthorityTransition returns the callback's canonical legacy
// Share inventory digest without persisting schema, ledger, or authority
// changes.
func InspectShareAuthorityTransition(ctx context.Context, db *sql.DB, dialect Dialect, operation ShareAuthorityOperation) (string, error) {
	if err := validateShareAuthorityOperation(ctx, db, dialect, operation); err != nil {
		return "", err
	}
	switch dialect {
	case SQLite:
		return inspectSQLiteShareAuthority(ctx, db, operation)
	case MySQL:
		return inspectMySQLShareAuthority(ctx, db, operation)
	default:
		return "", &DialectError{Dialect: dialect}
	}
}

// ApplyShareAuthorityTransition is the operator-controlled v9-to-v10 path for
// an installed database. SQLite seals DDL and callback DML atomically. MySQL
// durably records dirty v10 before resumable implicit-commit DDL and clears it
// only in the transaction that seals Share authority.
func ApplyShareAuthorityTransition(ctx context.Context, db *sql.DB, dialect Dialect, operation ShareAuthorityOperation) error {
	if err := validateShareAuthorityOperation(ctx, db, dialect, operation); err != nil {
		return err
	}
	switch dialect {
	case SQLite:
		return applySQLiteShareAuthority(ctx, db, operation)
	case MySQL:
		return applyMySQLShareAuthority(ctx, db, operation)
	default:
		return &DialectError{Dialect: dialect}
	}
}

func validateShareAuthorityOperation(ctx context.Context, db *sql.DB, dialect Dialect, operation ShareAuthorityOperation) error {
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
		return &SchemaDriftError{Object: "Share authority transition", Detail: "authority operation is required"}
	}
	return VerifyDatabaseSettings(ctx, db, dialect)
}

type shareAuthorityTransitionState int

const (
	shareAuthorityTransitionV9 shareAuthorityTransitionState = iota + 1
	shareAuthorityTransitionDirtyV10
	shareAuthorityTransitionCleanV10
)

var shareAuthorityTableOrder = []string{
	"m6_shares",
	"m6_share_download_policies",
	"m6_share_counters",
	"m6_runtime_instances",
	"m6_transfer_attempts",
	"m6_share_access_events",
	"m6_share_authority",
}

var shareAuthorityForeignKeyColumnCounts = []int{0, 6, 7, 8, 8, 16, 19, 20}

func inspectSQLiteShareAuthority(ctx context.Context, db *sql.DB, operation ShareAuthorityOperation) (digest string, resultErr error) {
	// sql.TxOptions.ReadOnly is not consistently enforced by SQLite drivers.
	// query_only makes the callback and all inspection helpers truly read-only.
	conn, err := db.Conn(ctx)
	if err != nil {
		return "", fmt.Errorf("migrate: reserve Share authority inspection connection: %w", err)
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
			resetErr = fmt.Errorf("migrate: restore SQLite query_only after Share authority inspection: %w", resetErr)
			if resultErr == nil {
				resultErr = resetErr
			} else {
				resultErr = &combinedError{primary: resultErr, secondary: resetErr}
			}
		}()
	}

	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", fmt.Errorf("migrate: begin Share authority inspection: %w", err)
	}
	defer tx.Rollback()
	state, _, err := classifySQLiteShareAuthorityState(ctx, tx)
	if err != nil {
		return "", err
	}
	if state == shareAuthorityTransitionCleanV10 {
		return "", ErrShareAuthorityTransitionComplete
	}

	digest, err = operation(ctx, tx, false)
	if err != nil {
		return "", err
	}
	if !validShareInventoryDigest(digest) {
		return "", &SchemaDriftError{Object: "Share inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	return digest, nil
}

func applySQLiteShareAuthority(ctx context.Context, db *sql.DB, operation ShareAuthorityOperation) error {
	tx, err := beginSQLiteResourceAuthorityTx(ctx, db, "Share authority transition")
	if err != nil {
		return err
	}
	defer tx.Rollback()

	state, _, err := classifySQLiteShareAuthorityState(ctx, tx)
	if err != nil {
		return err
	}
	if state == shareAuthorityTransitionCleanV10 {
		return ErrShareAuthorityTransitionComplete
	}
	if state != shareAuthorityTransitionV9 {
		return &CatalogMismatchError{Version: 10, Detail: "SQLite Share authority transition requires an exact clean v9 catalog prefix"}
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT share_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: begin Share authority inspection savepoint: %w", err)
	}
	digest, err := operation(ctx, tx, false)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT share_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: roll back Share authority inspection: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `RELEASE SAVEPOINT share_authority_inspection`); err != nil {
		return fmt.Errorf("migrate: release Share authority inspection savepoint: %w", err)
	}
	if !validShareInventoryDigest(digest) {
		return &SchemaDriftError{Object: "Share inventory digest", Detail: "callback returned a non-canonical digest"}
	}

	migration := initialCatalog[9]
	checksum, err := migration.Checksum(SQLite)
	if err != nil {
		return err
	}
	appliedAt := time.Now().UTC().UnixMicro()
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.version, migration.name, checksum, appliedAt); err != nil {
		return fmt.Errorf("migrate: mark Share authority transition dirty: %w", err)
	}
	statements, err := migration.Statements(SQLite)
	if err != nil {
		return err
	}
	for index, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return &MigrationError{Version: migration.version, Name: migration.name, Statement: index + 1, Cause: err}
		}
	}

	dirtyLedger, err := readLedger(ctx, tx)
	if err != nil {
		return err
	}
	if err := validateShareAuthorityLedgerRows(SQLite, dirtyLedger, 1); err != nil {
		return err
	}
	sealedDigest, err := operation(ctx, tx, true)
	if err != nil {
		return err
	}
	if !validShareInventoryDigest(sealedDigest) || sealedDigest != digest {
		return &SchemaDriftError{Object: "Share inventory digest", Detail: "inspection and seal digests differ"}
	}
	if err := verifyShareAuthorityLedgerUnchanged(ctx, tx, SQLite, dirtyLedger); err != nil {
		return err
	}
	if err := verifyShareAuthorityPostconditions(ctx, tx, SQLite, digest); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = 10 AND dirty = 1`, appliedAt)
	if err != nil {
		return fmt.Errorf("migrate: clear Share authority transition dirty state: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &SchemaDriftError{Object: "Share authority transition ledger", Detail: "dirty v10 row was changed by the callback"}
	}
	if err := verifyShareAuthorityLedger(ctx, tx, SQLite, 0); err != nil {
		return err
	}
	if err := verifySQLiteCatalogPrefixWith(ctx, tx, 10); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit Share authority transition: %w", err)
	}
	return nil
}

func classifySQLiteShareAuthorityState(ctx context.Context, query schemaQueryer) (shareAuthorityTransitionState, int, error) {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return 0, 0, err
	}
	switch len(rows) {
	case 9:
		if err := validateLedger(SQLite, rows); err != nil {
			return 0, 0, err
		}
		if err := verifySQLiteCatalogPrefixWith(ctx, query, 9); err != nil {
			return 0, 0, err
		}
		return shareAuthorityTransitionV9, 0, nil
	case 10:
		switch rows[9].dirty {
		case 0:
			if err := validateShareAuthorityLedgerRows(SQLite, rows, 0); err != nil {
				return 0, 0, err
			}
			if err := verifySQLiteCatalogPrefixWith(ctx, query, 10); err != nil {
				return 0, 0, err
			}
			if err := verifyCompletedShareAuthority(ctx, query, SQLite); err != nil {
				return 0, 0, err
			}
			return shareAuthorityTransitionCleanV10, len(initialCatalog[9].sqlite), nil
		case 1:
			if err := validateShareAuthorityLedgerRows(SQLite, rows, 1); err != nil {
				return 0, 0, err
			}
			// Proper SQLite execution keeps the marker and every v10 DDL
			// statement in one transaction, so persisted dirty v10 is external
			// residue and must never be resumed.
			return 0, 0, newDirtyShareAuthorityMigrationError(SQLite)
		default:
			return 0, 0, &CatalogMismatchError{Version: 10, Detail: "Share authority transition ledger dirty bit differs from the v10 catalog"}
		}
	case 11, 12, 13, 14, 15:
		if err := validateLedger(SQLite, rows); err != nil {
			return 0, 0, err
		}
		if err := verifySQLiteCatalogPrefixWith(ctx, query, len(rows)); err != nil {
			return 0, 0, err
		}
		if err := verifyCompletedShareAuthority(ctx, query, SQLite); err != nil {
			return 0, 0, err
		}
		return shareAuthorityTransitionCleanV10, len(initialCatalog[9].sqlite), nil
	default:
		if len(rows) > len(initialCatalog) {
			if err := validateLedger(SQLite, rows); err != nil {
				return 0, 0, err
			}
		}
		return 0, 0, &CatalogMismatchError{Version: 10, Detail: "Share authority transition requires an exact clean v9 catalog prefix or exact clean v10 state"}
	}
}

func inspectMySQLShareAuthority(ctx context.Context, db *sql.DB, operation ShareAuthorityOperation) (digest string, resultErr error) {
	conn, release, err := acquireMySQLResourceAuthorityLock(ctx, db)
	if err != nil {
		return "", err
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
	state, _, err := classifyMySQLShareAuthorityState(ctx, tx, compatibility)
	if err != nil {
		return "", err
	}
	if state == shareAuthorityTransitionCleanV10 {
		return "", ErrShareAuthorityTransitionComplete
	}
	digest, err = operation(ctx, tx, false)
	if err != nil {
		return "", err
	}
	if !validShareInventoryDigest(digest) {
		return "", &SchemaDriftError{Object: "Share inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	return digest, nil
}

func applyMySQLShareAuthority(ctx context.Context, db *sql.DB, operation ShareAuthorityOperation) (resultErr error) {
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
	state, completed, err := classifyMySQLShareAuthorityState(ctx, tx, compatibility)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if state == shareAuthorityTransitionCleanV10 {
		_ = tx.Rollback()
		return ErrShareAuthorityTransitionComplete
	}
	digest, err := operation(ctx, tx, false)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if !validShareInventoryDigest(digest) {
		_ = tx.Rollback()
		return &SchemaDriftError{Object: "Share inventory digest", Detail: "callback returned a non-canonical digest"}
	}
	if err := tx.Rollback(); err != nil {
		return fmt.Errorf("migrate: roll back Share authority inspection: %w", err)
	}

	migration := initialCatalog[9]
	checksum, err := migration.Checksum(MySQL)
	if err != nil {
		return err
	}
	if state == shareAuthorityTransitionV9 {
		if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.version, migration.name, checksum, time.Now().UTC().UnixMicro()); err != nil {
			return fmt.Errorf("migrate: mark MySQL Share authority transition dirty: %w", err)
		}
		if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
			return fmt.Errorf("migrate: commit MySQL Share authority dirty marker: %w", err)
		}
		completed = 0
	}
	statements, err := migration.Statements(MySQL)
	if err != nil {
		return err
	}
	if len(statements) != len(shareAuthorityTableOrder) {
		return &SchemaDriftError{Object: "Share authority migration catalog", Detail: "MySQL v10 statement inventory differs"}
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
	dirtyLedger, err := readLedger(ctx, tx)
	if err != nil {
		return err
	}
	if err := validateShareAuthorityLedgerRows(MySQL, dirtyLedger, 1); err != nil {
		return err
	}
	completed, err = verifyMySQLShareAuthorityDDLPrefix(ctx, tx, compatibility)
	if err != nil {
		return err
	}
	if completed != len(shareAuthorityTableOrder) {
		return &SchemaDriftError{Object: "Share authority DDL prefix", Detail: "v10 DDL did not reach the complete catalog prefix"}
	}

	sealedDigest, err := operation(ctx, tx, true)
	if err != nil {
		return err
	}
	if !validShareInventoryDigest(sealedDigest) || sealedDigest != digest {
		return &SchemaDriftError{Object: "Share inventory digest", Detail: "inspection and seal digests differ"}
	}
	if err := verifyShareAuthorityLedgerUnchanged(ctx, tx, MySQL, dirtyLedger); err != nil {
		return err
	}
	if err := verifyShareAuthorityPostconditions(ctx, tx, MySQL, digest); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `UPDATE schema_migrations SET dirty = 0, applied_at = ? WHERE version = 10 AND dirty = 1`, time.Now().UTC().UnixMicro())
	if err != nil {
		return fmt.Errorf("migrate: clear MySQL Share authority dirty state: %w", err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return &SchemaDriftError{Object: "Share authority transition ledger", Detail: "dirty v10 row was changed by the callback"}
	}
	if err := verifyShareAuthorityLedger(ctx, tx, MySQL, 0); err != nil {
		return err
	}
	if err := verifyMySQLCatalogPrefixWith(ctx, tx, 10, compatibility); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("migrate: commit MySQL Share authority seal: %w", err)
	}
	return nil
}

func classifyMySQLShareAuthorityState(ctx context.Context, query schemaQueryer, compatibility MySQLCompatibility) (shareAuthorityTransitionState, int, error) {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return 0, 0, err
	}
	switch len(rows) {
	case 9:
		if err := validateLedger(MySQL, rows); err != nil {
			return 0, 0, err
		}
		completed, err := verifyMySQLShareAuthorityDDLPrefix(ctx, query, compatibility)
		if err != nil {
			return 0, 0, err
		}
		if completed != 0 {
			return 0, 0, &SchemaDriftError{Object: "Share authority DDL prefix", Detail: "clean v9 ledger has v10 tables"}
		}
		return shareAuthorityTransitionV9, 0, nil
	case 10:
		switch rows[9].dirty {
		case 0:
			if err := validateShareAuthorityLedgerRows(MySQL, rows, 0); err != nil {
				return 0, 0, err
			}
			if err := verifyMySQLCatalogPrefixWith(ctx, query, 10, compatibility); err != nil {
				return 0, 0, err
			}
			if err := verifyCompletedShareAuthority(ctx, query, MySQL); err != nil {
				return 0, 0, err
			}
			return shareAuthorityTransitionCleanV10, len(shareAuthorityTableOrder), nil
		case 1:
			if err := validateShareAuthorityLedgerRows(MySQL, rows, 1); err != nil {
				return 0, 0, err
			}
			completed, err := verifyMySQLShareAuthorityDDLPrefix(ctx, query, compatibility)
			if err != nil {
				return 0, 0, err
			}
			return shareAuthorityTransitionDirtyV10, completed, nil
		default:
			return 0, 0, &CatalogMismatchError{Version: 10, Detail: "Share authority transition ledger dirty bit differs from the v10 catalog"}
		}
	case 11, 12, 13, 14, 15:
		if err := validateLedger(MySQL, rows); err != nil {
			return 0, 0, err
		}
		if err := verifyMySQLCatalogPrefixWith(ctx, query, len(rows), compatibility); err != nil {
			return 0, 0, err
		}
		if err := verifyCompletedShareAuthority(ctx, query, MySQL); err != nil {
			return 0, 0, err
		}
		return shareAuthorityTransitionCleanV10, len(shareAuthorityTableOrder), nil
	default:
		if len(rows) > len(initialCatalog) {
			if err := validateLedger(MySQL, rows); err != nil {
				return 0, 0, err
			}
		}
		return 0, 0, &CatalogMismatchError{Version: 10, Detail: "Share authority transition requires exact clean v9, its own dirty v10 prefix, or exact clean v10"}
	}
}

func verifyMySQLShareAuthorityDDLPrefix(ctx context.Context, query schemaQueryer, compatibility MySQLCompatibility) (int, error) {
	rows, err := query.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return 0, schemaQueryError("Share authority DDL prefix", err)
	}
	var tables []string
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			_ = rows.Close()
			return 0, schemaQueryError("Share authority DDL prefix", err)
		}
		tables = append(tables, table)
		if !strings.EqualFold(engine, "InnoDB") || !strings.EqualFold(rowFormat, "Dynamic") || !strings.EqualFold(collation, "utf8mb4_bin") {
			_ = rows.Close()
			return 0, &SchemaDriftError{Object: table, Detail: "table storage semantics differ from the catalog"}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, schemaQueryError("Share authority DDL prefix", err)
	}
	if err := rows.Close(); err != nil {
		return 0, schemaQueryError("Share authority DDL prefix", err)
	}

	present := make(map[string]bool, len(tables))
	for _, table := range tables {
		present[table] = true
	}
	completed := 0
	for completed < len(shareAuthorityTableOrder) && present[shareAuthorityTableOrder[completed]] {
		completed++
	}
	for _, table := range shareAuthorityTableOrder[completed:] {
		if present[table] {
			return 0, &SchemaDriftError{Object: "Share authority DDL prefix", Detail: "v10 tables are not a catalog statement prefix"}
		}
	}
	wantTables := append(catalogPrefixTables(9, false), shareAuthorityTableOrder[:completed]...)
	sort.Strings(wantTables)
	if err := compareInventory("Share authority DDL prefix", tables, wantTables); err != nil {
		return 0, err
	}
	views, err := queryStrings(ctx, query, `SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return 0, schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return 0, &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}

	for table, columns := range catalogPrefixMySQLColumns(9) {
		if err := verifyMySQLColumns(ctx, query, table, columns); err != nil {
			return 0, err
		}
	}
	if err := verifyMySQLIndexSet(ctx, query, catalogPrefixMySQLIndexes(9), compatibility); err != nil {
		return 0, err
	}
	if compatibility.EnforcedCheckConstraint {
		if err := verifyMySQLChecksForVersion(ctx, query, 9); err != nil {
			return 0, err
		}
	}
	if err := verifyMySQLForeignKeyPrefixRows(ctx, query, 9); err != nil {
		return 0, err
	}
	if err := verifyMySQLCatalogPrefixDomains(ctx, query, 9); err != nil {
		return 0, err
	}

	for _, table := range shareAuthorityTableOrder[:completed] {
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
			return 0, &SchemaDriftError{Object: table, Detail: "dirty v10 DDL prefix contains callback data"}
		}
	}

	foreignKeys := catalogPrefixMySQLForeignKeys(9)
	foreignKeyColumns := shareAuthorityForeignKeyColumnCounts[completed]
	foreignKeys = append(foreignKeys, requiredForeignKeys[45:45+foreignKeyColumns]...)
	if err := verifyMySQLForeignKeySet(ctx, query, foreignKeys); err != nil {
		return 0, err
	}
	return completed, nil
}

func validateShareAuthorityLedgerRows(dialect Dialect, rows []ledgerRow, dirty int64) error {
	if len(rows) != 10 {
		return &CatalogMismatchError{Version: 10, Detail: "Share authority transition ledger cardinality differs"}
	}
	if err := validateLedger(dialect, rows[:9]); err != nil {
		return err
	}
	migration := initialCatalog[9]
	checksum, err := migration.Checksum(dialect)
	if err != nil {
		return err
	}
	row := rows[9]
	if row.version != migration.version || row.name != migration.name || row.checksum != checksum || row.dirty != dirty {
		return &CatalogMismatchError{Version: 10, Detail: "transition ledger row does not match the v10 catalog and required dirty state"}
	}
	return nil
}

func verifyShareAuthorityLedger(ctx context.Context, query queryer, dialect Dialect, dirty int64) error {
	rows, err := readLedger(ctx, query)
	if err != nil {
		return err
	}
	return validateShareAuthorityLedgerRows(dialect, rows, dirty)
}

func verifyShareAuthorityLedgerUnchanged(ctx context.Context, query queryer, dialect Dialect, before []ledgerRow) error {
	after, err := readLedger(ctx, query)
	if err != nil {
		return err
	}
	if err := validateShareAuthorityLedgerRows(dialect, after, 1); err != nil {
		return err
	}
	if len(after) != len(before) {
		return &SchemaDriftError{Object: "Share authority transition ledger", Detail: "callback changed the dirty v10 ledger"}
	}
	for index := range before {
		if before[index] != after[index] {
			return &SchemaDriftError{Object: "Share authority transition ledger", Detail: "callback changed the dirty v10 ledger"}
		}
	}
	return nil
}

func newDirtyShareAuthorityMigrationError(dialect Dialect) error {
	migration := initialCatalog[9]
	checksum, _ := migration.Checksum(dialect)
	return &DirtyMigrationError{
		Version: migration.version,
		Name:    migration.name,
		Repair: RepairPlan{
			Dialect:          dialect,
			Version:          migration.version,
			Name:             migration.name,
			ExpectedChecksum: checksum,
			ManualForwardFix: "persisted dirty SQLite v10 is not resumable; restore the exact clean v9 database and rerun the offline Share authority transition",
		},
	}
}

type shareAuthoritySingleton struct {
	contractVersion   int64
	legacyState       string
	v2State           string
	cutoverEventID    int64
	legacyShareCutoff int64
	inventoryDigest   string
	projectionBinding []byte
	updatedAt         int64
}

func verifyShareAuthorityPostconditions(ctx context.Context, query schemaQueryer, dialect Dialect, digest string) error {
	if !validShareInventoryDigest(digest) {
		return &SchemaDriftError{Object: "Share inventory digest", Detail: "digest is not canonical"}
	}
	for _, table := range shareAuthorityTableOrder[:len(shareAuthorityTableOrder)-1] {
		var rows int64
		if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&rows); err != nil {
			return schemaQueryError(table+" transition inventory", err)
		}
		if rows != 0 {
			return &SchemaDriftError{Object: table, Detail: "offline Share authority transition must leave the v2 data table empty"}
		}
	}
	authority, err := readShareAuthoritySingleton(ctx, query)
	if err != nil {
		return err
	}
	if authority.inventoryDigest != digest {
		return &SchemaDriftError{Object: "m6_share_authority", Detail: "authority digest differs from the inspected Share inventory"}
	}
	if err := verifyShareAuthorityCutoverEvent(ctx, query, authority, false); err != nil {
		return err
	}
	return verifyM6ShareTransferDomains(ctx, query, dialect)
}

func verifyCompletedShareAuthority(ctx context.Context, query schemaQueryer, dialect Dialect) error {
	authority, err := readShareAuthoritySingleton(ctx, query)
	if err != nil {
		return err
	}
	if err := verifyShareAuthorityCutoverEvent(ctx, query, authority, true); err != nil {
		return err
	}
	return verifyM6ShareTransferDomains(ctx, query, dialect)
}

func readShareAuthoritySingleton(ctx context.Context, query schemaQueryer) (shareAuthoritySingleton, error) {
	var rows int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_share_authority`).Scan(&rows); err != nil {
		return shareAuthoritySingleton{}, schemaQueryError("m6_share_authority cardinality", err)
	}
	if rows != 1 {
		return shareAuthoritySingleton{}, &SchemaDriftError{Object: "m6_share_authority cardinality", Detail: "completed v10 requires exactly one authority singleton"}
	}
	var id int64
	var authority shareAuthoritySingleton
	if err := query.QueryRowContext(ctx, `SELECT id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_share_id_cutoff, legacy_inventory_digest, projection_binding, updated_at FROM m6_share_authority`).
		Scan(&id, &authority.contractVersion, &authority.legacyState, &authority.v2State, &authority.cutoverEventID, &authority.legacyShareCutoff, &authority.inventoryDigest, &authority.projectionBinding, &authority.updatedAt); err != nil {
		return shareAuthoritySingleton{}, schemaQueryError("m6_share_authority singleton", err)
	}
	if id != 1 || authority.contractVersion != 1 || authority.legacyState != "disabled" || authority.v2State != "enabled" ||
		authority.cutoverEventID <= 0 || authority.legacyShareCutoff < 0 || !validShareInventoryDigest(authority.inventoryDigest) ||
		len(authority.projectionBinding) != 32 || authority.updatedAt <= 0 {
		return shareAuthoritySingleton{}, &SchemaDriftError{Object: "m6_share_authority", Detail: "authority singleton differs from the completed-state contract"}
	}
	return authority, nil
}

func verifyShareAuthorityCutoverEvent(ctx context.Context, query schemaQueryer, authority shareAuthoritySingleton, allowFreshBootstrap bool) error {
	var eventID, occurredAt int64
	var actor sql.NullInt64
	var targetID, reason, beforeJSON, afterJSON sql.NullString
	var authMethod, targetType, action, result, requestID, source string
	if err := query.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json FROM m1_audit_events WHERE event_id = ?`, authority.cutoverEventID).
		Scan(&eventID, &occurredAt, &actor, &authMethod, &targetType, &targetID, &action, &result, &reason, &requestID, &source, &beforeJSON, &afterJSON); err != nil {
		return schemaQueryError("Share authority cutover event", err)
	}
	if eventID != authority.cutoverEventID || occurredAt != authority.updatedAt ||
		targetType != "share_authority" || !targetID.Valid || targetID.String != "1" || action != "share_authority.transition" || result != "success" ||
		!validShareAuthorityEventGrammar(actor, authMethod, reason, requestID, source, allowFreshBootstrap) ||
		!beforeJSON.Valid || !afterJSON.Valid {
		return &SchemaDriftError{Object: "Share authority cutover event", Detail: "event metadata does not match the authority transition grammar"}
	}

	before, err := decodeShareAuthorityJSONObject(beforeJSON.String)
	if err != nil || len(before) != 0 {
		return &SchemaDriftError{Object: "Share authority cutover event", Detail: "before metadata is not an exact empty object"}
	}
	after, err := decodeShareAuthorityJSONObject(afterJSON.String)
	if err != nil || len(after) != 7 {
		return &SchemaDriftError{Object: "Share authority cutover event", Detail: "after metadata structure differs"}
	}
	expectedFields := map[string]bool{
		"binding":                true,
		"contract_version":       true,
		"inventory_digest":       true,
		"legacy_share_id_cutoff": true,
		"legacy_state":           true,
		"updated_at":             true,
		"v2_state":               true,
	}
	for field := range after {
		if !expectedFields[field] {
			return &SchemaDriftError{Object: "Share authority cutover event", Detail: "after metadata structure differs"}
		}
	}
	var binding, inventoryDigest, legacyState, v2State string
	var contractVersion, legacyShareCutoff, updatedAt int64
	fields := []struct {
		name  string
		value interface{}
	}{
		{name: "binding", value: &binding},
		{name: "contract_version", value: &contractVersion},
		{name: "inventory_digest", value: &inventoryDigest},
		{name: "legacy_share_id_cutoff", value: &legacyShareCutoff},
		{name: "legacy_state", value: &legacyState},
		{name: "updated_at", value: &updatedAt},
		{name: "v2_state", value: &v2State},
	}
	for _, field := range fields {
		raw, ok := after[field.name]
		if !ok || json.Unmarshal(raw, field.value) != nil {
			return &SchemaDriftError{Object: "Share authority cutover event", Detail: "after metadata structure differs"}
		}
	}
	decodedBinding, err := hex.DecodeString(binding)
	if err != nil || len(decodedBinding) != 32 || binding != hex.EncodeToString(authority.projectionBinding) ||
		contractVersion != authority.contractVersion || inventoryDigest != authority.inventoryDigest ||
		legacyShareCutoff != authority.legacyShareCutoff || legacyState != authority.legacyState ||
		updatedAt != authority.updatedAt || v2State != authority.v2State {
		return &SchemaDriftError{Object: "Share authority cutover event", Detail: "after metadata does not match the authority singleton"}
	}

	var transitions int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'share_authority.transition'`).Scan(&transitions); err != nil {
		return schemaQueryError("Share authority cutover event inventory", err)
	}
	if transitions != 1 {
		return &SchemaDriftError{Object: "Share authority cutover event", Detail: "transition event inventory differs"}
	}
	return nil
}

func validShareAuthorityEventGrammar(actor sql.NullInt64, authMethod string, reason sql.NullString, requestID, source string, allowFreshBootstrap bool) bool {
	offlineTransition := !actor.Valid && authMethod == "system" && reason.Valid && reason.String == "legacy_share_authority_disabled" && requestID == "legacy-share-authority-transition" && source == "cli"
	freshBootstrap := allowFreshBootstrap && actor.Valid && actor.Int64 > 0 && authMethod == "bootstrap" && reason.Valid && reason.String == "fresh_share_authority_enabled" &&
		validShareAuthorityRequestID(requestID) && (source == "cli" || source == "web")
	return offlineTransition || freshBootstrap
}

func validShareAuthorityRequestID(value string) bool {
	if value == "" || len(value) > 191 || strings.TrimSpace(value) != value {
		return false
	}
	for index := range value {
		if value[index] < 0x21 || value[index] > 0x7e {
			return false
		}
	}
	return true
}

func decodeShareAuthorityJSONObject(value string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(strings.NewReader(value))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("not a JSON object")
	}
	result := make(map[string]json.RawMessage)
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, fmt.Errorf("JSON object key is not a string")
		}
		if _, duplicate := result[key]; duplicate {
			return nil, fmt.Errorf("duplicate JSON object key")
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, err
		}
		result[key] = raw
	}
	closing, err := decoder.Token()
	if err != nil || closing != json.Delim('}') {
		return nil, fmt.Errorf("unterminated JSON object")
	}
	var trailing interface{}
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("trailing JSON value")
		}
		return nil, err
	}
	return result, nil
}

func validShareInventoryDigest(digest string) bool {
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
