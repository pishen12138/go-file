package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// MySQLSupportTier describes the server release policy independently from the
// common SQL feature set used by the application.
type MySQLSupportTier string

const (
	MySQLTierLegacy      MySQLSupportTier = "legacy"
	MySQLTierSupported   MySQLSupportTier = "supported"
	MySQLTierRecommended MySQLSupportTier = "recommended"
	MySQLTierInnovation  MySQLSupportTier = "innovation"
)

// MySQLCompatibility records the capabilities that can be safely selected
// from VERSION() without changing server or session state.
type MySQLCompatibility struct {
	Major, Minor, Patch     int
	Tier                    MySQLSupportTier
	EnforcedCheckConstraint bool
}

// VerifyDatabaseSettings checks the semantics required by the migration
// catalog without changing database or session settings. SQLite callers must
// enforce foreign keys in the DSN so every pooled connection has the setting;
// setting PRAGMA foreign_keys on one connection is insufficient.
func VerifyDatabaseSettings(ctx context.Context, db *sql.DB, dialect Dialect) error {
	if db == nil {
		return ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}
	if dialect == SQLite {
		deadline := time.Now().Add(sqliteLockWait)
		conn, err := reserveSQLiteConnection(ctx, db, deadline)
		if err != nil {
			return err
		}
		defer conn.Close()
		return verifySQLiteSettingsWithLockRetry(ctx, conn, deadline)
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("migrate: reserve connection for settings verification: %w", err)
	}
	defer conn.Close()
	return verifyDatabaseSettingsConn(ctx, conn, dialect)
}

func verifyDatabaseSettingsConn(ctx context.Context, conn *sql.Conn, dialect Dialect) error {
	switch dialect {
	case SQLite:
		var foreignKeys int
		if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
			return &DatabaseSettingsError{
				Dialect: SQLite, Setting: "PRAGMA foreign_keys", Expected: "1", Actual: "unavailable", Cause: err,
			}
		}
		if foreignKeys != 1 {
			return &DatabaseSettingsError{
				Dialect: SQLite, Setting: "PRAGMA foreign_keys", Expected: "1", Actual: strconv.Itoa(foreignKeys),
			}
		}
		return nil

	case MySQL:
		var version, versionComment, sqlMode, timeZone, doublewrite, compileOS, eventScheduler string
		var flushMethod sql.NullString
		var charsetClient, charsetConnection, charsetResults, collationConnection string
		var foreignKeyChecks, autocommit, flushLog, logBin, syncBinlog, secureTransport int
		if err := conn.QueryRowContext(ctx,
			`SELECT VERSION(), @@version_comment, @@SESSION.sql_mode, @@SESSION.foreign_key_checks, @@SESSION.autocommit, @@SESSION.time_zone, @@character_set_client, @@character_set_connection, @@character_set_results, @@collation_connection, @@GLOBAL.innodb_flush_log_at_trx_commit, @@GLOBAL.log_bin, @@GLOBAL.sync_binlog, @@GLOBAL.innodb_doublewrite, @@GLOBAL.innodb_flush_method, @@version_compile_os, @@GLOBAL.event_scheduler, @@GLOBAL.require_secure_transport`,
		).Scan(&version, &versionComment, &sqlMode, &foreignKeyChecks, &autocommit, &timeZone, &charsetClient, &charsetConnection, &charsetResults, &collationConnection, &flushLog, &logBin, &syncBinlog, &doublewrite, &flushMethod, &compileOS, &eventScheduler, &secureTransport); err != nil {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "session semantics", Expected: "MySQL 5.7.x, 8.x, or 9.x; strict SQL mode; foreign_key_checks=1; autocommit=1", Actual: "unavailable", Cause: err,
			}
		}
		compatibility, err := ClassifyMySQLVersion(version, versionComment)
		if err != nil {
			return err
		}
		if !hasStrictSQLMode(sqlMode) {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@SESSION.sql_mode", Expected: "STRICT_TRANS_TABLES or STRICT_ALL_TABLES", Actual: sqlMode,
			}
		}
		if foreignKeyChecks != 1 {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@SESSION.foreign_key_checks", Expected: "1", Actual: strconv.Itoa(foreignKeyChecks),
			}
		}
		if autocommit != 1 {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@SESSION.autocommit", Expected: "1", Actual: strconv.Itoa(autocommit),
			}
		}
		if timeZone != "+00:00" {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@SESSION.time_zone", Expected: "+00:00", Actual: timeZone,
			}
		}
		if !strings.EqualFold(charsetClient, "utf8mb4") || !strings.EqualFold(charsetConnection, "utf8mb4") || !strings.EqualFold(charsetResults, "utf8mb4") {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "connection character sets", Expected: "utf8mb4", Actual: "incompatible",
			}
		}
		if !strings.EqualFold(collationConnection, "utf8mb4_bin") {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@collation_connection", Expected: "utf8mb4_bin", Actual: collationConnection,
			}
		}
		if flushLog != 1 {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@GLOBAL.innodb_flush_log_at_trx_commit", Expected: "1", Actual: strconv.Itoa(flushLog),
			}
		}
		if logBin == 1 && syncBinlog != 1 {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@GLOBAL.sync_binlog", Expected: "1 when binary logging is enabled", Actual: strconv.Itoa(syncBinlog),
			}
		}
		if !RecoverableMySQLDoublewrite(doublewrite) {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@GLOBAL.innodb_doublewrite", Expected: "ON or DETECT_AND_RECOVER", Actual: doublewrite,
			}
		}
		if !strings.EqualFold(eventScheduler, "DISABLED") {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@GLOBAL.event_scheduler", Expected: "DISABLED", Actual: eventScheduler,
			}
		}
		if secureTransport != 1 {
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@GLOBAL.require_secure_transport", Expected: "1", Actual: strconv.Itoa(secureTransport),
			}
		}
		if flushMethod.Valid && !RecoverableMySQLFlushMethod(flushMethod.String, compileOS) || !flushMethod.Valid && !RecoverableMySQLDefaultFlushMethod(compatibility) {
			actual := flushMethod.String
			if !flushMethod.Valid {
				actual = "NULL (server default)"
			}
			return &DatabaseSettingsError{
				Dialect: MySQL, Setting: "@@GLOBAL.innodb_flush_method", Expected: "fsync-capable method", Actual: actual,
			}
		}
		return nil

	default:
		return &DialectError{Dialect: dialect}
	}
}

// RecoverableMySQLDoublewrite reports whether InnoDB protects page writes
// against torn-page corruption during crash recovery.
func RecoverableMySQLDoublewrite(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "1", "ON", "DETECT_AND_RECOVER":
		return true
	default:
		return false
	}
}

// RecoverableMySQLFlushMethod rejects modes that intentionally omit fsync or
// exist only for internal performance testing.
func RecoverableMySQLFlushMethod(value, compileOS string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "FSYNC", "O_DSYNC", "O_DIRECT", "UNBUFFERED", "ASYNC_UNBUFFERED":
		return true
	case "NORMAL":
		return strings.HasPrefix(strings.ToUpper(strings.TrimSpace(compileOS)), "WIN")
	default:
		return false
	}
}

// RecoverableMySQLDefaultFlushMethod reports whether SQL NULL denotes the
// platform-selected fsync-capable default introduced by Oracle MySQL 8.4.
func RecoverableMySQLDefaultFlushMethod(compatibility MySQLCompatibility) bool {
	return compatibility.Major > 8 || compatibility.Major == 8 && compatibility.Minor >= 4
}

func verifyMySQLVersion(version string) error {
	_, err := parseMySQLCompatibility(version)
	return err
}

// InspectMySQLCompatibility classifies a live Oracle MySQL server. The
// application uses a 5.7-compatible core schema and may gate newer optional
// features on the returned capabilities.
func InspectMySQLCompatibility(ctx context.Context, db *sql.DB) (MySQLCompatibility, error) {
	if db == nil {
		return MySQLCompatibility{}, ErrNilDatabase
	}
	var version, versionComment string
	if err := db.QueryRowContext(ctx, `SELECT VERSION(), @@version_comment`).Scan(&version, &versionComment); err != nil {
		return MySQLCompatibility{}, &DatabaseSettingsError{
			Dialect: MySQL, Setting: "VERSION()", Expected: "MySQL 5.7.x, 8.x, or 9.x", Actual: "unavailable", Cause: err,
		}
	}
	return ClassifyMySQLVersion(version, versionComment)
}

// ClassifyMySQLVersion accepts only verified Oracle MySQL version families.
// Protocol-compatible forks require their own live compatibility evidence.
func ClassifyMySQLVersion(version, versionComment string) (MySQLCompatibility, error) {
	combined := strings.ToLower(strings.TrimSpace(version + " " + versionComment))
	for _, fork := range []string{"mariadb", "percona", "tidb", "aurora", "oceanbase", "polardb", "greatsql"} {
		if strings.Contains(combined, fork) {
			return unsupportedMySQLVersion(version)
		}
	}
	comment := strings.ToLower(strings.TrimSpace(versionComment))
	if !strings.HasPrefix(comment, "mysql ") {
		return unsupportedMySQLVersion(version)
	}
	return parseMySQLCompatibility(version)
}

// Notice returns a stable operator-facing warning for compatibility modes
// that lack native safeguards available on the recommended release line.
func (compatibility MySQLCompatibility) Notice() string {
	switch {
	case compatibility.Tier == MySQLTierLegacy:
		return "startup: warning: MySQL 5.7 legacy compatibility mode; core features remain enabled, native CHECK enforcement is unavailable, and MySQL 8.4 LTS or newer is recommended"
	case !compatibility.EnforcedCheckConstraint:
		return "startup: warning: this MySQL release predates native CHECK enforcement; core features remain enabled with compatibility safeguards, and MySQL 8.4 LTS or newer is recommended"
	default:
		return ""
	}
}

func parseMySQLCompatibility(version string) (MySQLCompatibility, error) {
	lower := strings.ToLower(strings.TrimSpace(version))
	if strings.Contains(lower, "mariadb") {
		return unsupportedMySQLVersion(version)
	}
	core := lower
	if separator := strings.IndexAny(core, "-+"); separator >= 0 {
		core = core[:separator]
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return unsupportedMySQLVersion(version)
	}
	var compatibility MySQLCompatibility
	numbers := []*int{&compatibility.Major, &compatibility.Minor, &compatibility.Patch}
	for index, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return unsupportedMySQLVersion(version)
		}
		*numbers[index] = value
	}
	switch {
	case compatibility.Major == 5 && compatibility.Minor == 7 && compatibility.Patch >= 9:
		compatibility.Tier = MySQLTierLegacy
	case compatibility.Major == 8:
		compatibility.EnforcedCheckConstraint = compatibility.Minor > 0 || compatibility.Patch >= 16
		if compatibility.Minor >= 4 {
			compatibility.Tier = MySQLTierRecommended
		} else {
			compatibility.Tier = MySQLTierSupported
		}
	case compatibility.Major == 9:
		compatibility.Tier = MySQLTierInnovation
		compatibility.EnforcedCheckConstraint = true
	default:
		return unsupportedMySQLVersion(version)
	}
	return compatibility, nil
}

func unsupportedMySQLVersion(version string) (MySQLCompatibility, error) {
	return MySQLCompatibility{}, &DatabaseSettingsError{
		Dialect: MySQL, Setting: "VERSION()", Expected: "Oracle MySQL 5.7.9+, 8.x, or 9.x", Actual: version,
	}
}

func hasStrictSQLMode(sqlMode string) bool {
	for _, mode := range strings.Split(sqlMode, ",") {
		switch strings.ToUpper(strings.TrimSpace(mode)) {
		case "STRICT_TRANS_TABLES", "STRICT_ALL_TABLES":
			return true
		}
	}
	return false
}
