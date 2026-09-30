package startup

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"go-file/internal/migrate"

	"github.com/go-sql-driver/mysql"
	_ "github.com/mattn/go-sqlite3"
)

const (
	sqlitePoolSize        = 4
	mysqlMaxOpenConns     = 1
	mysqlMaxIdleConns     = 1
	mysqlConnectTimeout   = 5 * time.Second
	mysqlReadTimeout      = 30 * time.Second
	mysqlWriteTimeout     = 30 * time.Second
	mysqlMaximumCABytes   = 1 << 20
	windowsReparsePoint   = uint64(0x00000400)
	sqliteBusyTimeout     = 30000
	sqliteSynchronousFull = 2
	mysqlRuntimeLockSQL   = `SELECT GET_LOCK(CONCAT('gfp-m1-', LEFT(SHA2(DATABASE(), 256), 56)), 0)`
	mysqlRuntimeOwnerSQL  = `SELECT IS_USED_LOCK(CONCAT('gfp-m1-', LEFT(SHA2(DATABASE(), 256), 56)))`
	mysqlVersionSQL       = `SELECT VERSION(), @@version_comment`
	mysqlSetNamesSQL      = `SET NAMES utf8mb4 COLLATE utf8mb4_bin`
	mysqlReadOnlySQL      = `SET SESSION TRANSACTION READ ONLY`
	mysqlSessionSQL       = `SELECT @@SESSION.sql_mode, @@SESSION.foreign_key_checks, @@SESSION.autocommit, @@SESSION.time_zone, @@character_set_client, @@character_set_connection, @@character_set_results, @@collation_connection, @@GLOBAL.innodb_flush_log_at_trx_commit, @@GLOBAL.log_bin, @@GLOBAL.sync_binlog, @@GLOBAL.innodb_doublewrite, @@GLOBAL.innodb_flush_method, @@version_compile_os`
)

var ErrInvalidDatabaseConfig = errors.New("startup: invalid database configuration")

// DatabaseConfigError reports a non-secret configuration field and a stable
// requirement. It deliberately does not retain the supplied DSN or path.
type DatabaseConfigError struct {
	Field       string
	Requirement string
}

func (e *DatabaseConfigError) Error() string {
	return fmt.Sprintf("%v: %s must %s", ErrInvalidDatabaseConfig, e.Field, e.Requirement)
}

func (e *DatabaseConfigError) Unwrap() error { return ErrInvalidDatabaseConfig }

// OpenDatabase opens and preflights a database from an ordinary SQLite path or
// a MySQL driver DSN. Call ApplyMigrations separately after opening.
func OpenDatabase(ctx context.Context, dialect migrate.Dialect, source string, mysqlCAFile ...string) (*sql.DB, error) {
	switch dialect {
	case migrate.SQLite:
		if len(mysqlCAFile) > 1 || (len(mysqlCAFile) == 1 && mysqlCAFile[0] != "") {
			return nil, invalidDatabaseConfig("MySQL CA file", "not be configured for SQLite")
		}
		return openSQLiteDatabase(ctx, source)
	case migrate.MySQL:
		if len(mysqlCAFile) != 1 || mysqlCAFile[0] == "" {
			return nil, invalidDatabaseConfig("MySQL CA file", "be configured")
		}
		return openMySQLDatabase(ctx, source, mysqlCAFile[0])
	default:
		return nil, &migrate.DialectError{Dialect: dialect}
	}
}

func openSQLiteDatabase(ctx context.Context, source string) (_ *sql.DB, err error) {
	path, created, err := prepareSQLiteFile(source)
	if err != nil {
		return nil, err
	}
	succeeded := false
	defer func() {
		if created && !succeeded {
			removeEmptyRegularFile(path)
		}
	}()

	dsn := sqliteDSN(path)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, &StartupDatabaseError{Operation: "open SQLite database", Cause: err}
	}
	db.SetMaxOpenConns(sqlitePoolSize)
	db.SetMaxIdleConns(sqlitePoolSize)
	closeOnFailure := true
	defer func() {
		if closeOnFailure {
			_ = db.Close()
		}
	}()

	if err := db.PingContext(ctx); err != nil {
		return nil, &StartupDatabaseError{Operation: "ping SQLite database", Cause: err}
	}
	if err := verifySQLitePoolSettings(ctx, db); err != nil {
		return nil, err
	}
	if err := validateSQLitePath(path, false); err != nil {
		return nil, err
	}
	if created {
		if err := os.Chmod(path, 0600); err != nil {
			return nil, &StartupDatabaseError{Operation: "set SQLite file mode", Cause: err}
		}
		if err := validateSQLitePath(path, false); err != nil {
			return nil, err
		}
	}

	closeOnFailure = false
	succeeded = true
	return db, nil
}

func prepareSQLiteFile(source string) (path string, created bool, err error) {
	if source == "" || strings.EqualFold(source, ":memory:") || strings.HasPrefix(strings.ToLower(source), "file:") || strings.IndexByte(source, 0) >= 0 {
		return "", false, invalidDatabaseConfig("SQLite source", "be a filesystem path")
	}
	path, err = filepath.Abs(filepath.Clean(source))
	if err != nil {
		return "", false, &StartupDatabaseError{Operation: "resolve SQLite path", Cause: err}
	}
	if err := validateSQLitePath(path, true); err != nil {
		return "", false, err
	}

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		if err := validateSQLitePath(path, false); err != nil {
			return "", false, err
		}
		return path, false, nil
	}
	if err != nil {
		return "", false, &StartupDatabaseError{Operation: "create SQLite database", Cause: err}
	}
	created = true
	if err := file.Close(); err != nil {
		removeEmptyRegularFile(path)
		return "", false, &StartupDatabaseError{Operation: "create SQLite database", Cause: err}
	}
	if err := os.Chmod(path, 0600); err != nil {
		removeEmptyRegularFile(path)
		return "", false, &StartupDatabaseError{Operation: "set SQLite file mode", Cause: err}
	}
	if err := validateSQLitePath(path, false); err != nil {
		removeEmptyRegularFile(path)
		return "", false, err
	}
	return path, true, nil
}

func validateSQLitePath(path string, allowMissingFile bool) error {
	parent := filepath.Dir(path)
	ancestors := make([]string, 0, 8)
	for current := parent; ; current = filepath.Dir(current) {
		ancestors = append(ancestors, current)
		next := filepath.Dir(current)
		if next == current {
			break
		}
	}
	for i := len(ancestors) - 1; i >= 0; i-- {
		info, err := os.Lstat(ancestors[i])
		if err != nil {
			return &StartupDatabaseError{Operation: "inspect SQLite path", Cause: err}
		}
		if isLinkOrReparsePoint(info) {
			return invalidDatabaseConfig("SQLite path", "not contain symbolic links or reparse points")
		}
		if !info.IsDir() {
			return invalidDatabaseConfig("SQLite parent", "be an existing directory")
		}
		if err := validateSQLiteAncestorPlatformSecurity(ancestors[i]); err != nil {
			return err
		}
	}

	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) && allowMissingFile {
		return validateSQLitePlatformSecurity(path, true)
	}
	if err != nil {
		return &StartupDatabaseError{Operation: "inspect SQLite file", Cause: err}
	}
	if isLinkOrReparsePoint(info) {
		return invalidDatabaseConfig("SQLite path", "not contain symbolic links or reparse points")
	}
	if !info.Mode().IsRegular() {
		return invalidDatabaseConfig("SQLite file", "be a regular file")
	}
	return validateSQLitePlatformSecurity(path, false)
}

func isLinkOrReparsePoint(info os.FileInfo) bool {
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	value := reflect.ValueOf(info.Sys())
	if !value.IsValid() {
		return false
	}
	if value.Kind() == reflect.Ptr {
		if value.IsNil() {
			return false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return false
	}
	attributes := value.FieldByName("FileAttributes")
	if !attributes.IsValid() {
		return false
	}
	switch attributes.Kind() {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return attributes.Uint()&windowsReparsePoint != 0
	default:
		return false
	}
}

func removeEmptyRegularFile(path string) {
	info, err := os.Lstat(path)
	if err != nil || isLinkOrReparsePoint(info) || !info.Mode().IsRegular() || info.Size() != 0 {
		return
	}
	_ = os.Remove(path)
}

func sqliteDSN(path string) string {
	urlPath := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(urlPath, "/") {
		urlPath = "/" + urlPath
	}
	values := url.Values{
		"mode":          {"rwc"},
		"_busy_timeout": {strconv.Itoa(sqliteBusyTimeout)},
		"_foreign_keys": {"on"},
		"_journal_mode": {"WAL"},
		"_synchronous":  {"FULL"},
	}
	return (&url.URL{Scheme: "file", Path: urlPath, RawQuery: values.Encode()}).String()
}

func verifySQLitePoolSettings(ctx context.Context, db *sql.DB) error {
	connections := make([]*sql.Conn, 0, sqlitePoolSize)
	defer func() {
		for _, conn := range connections {
			_ = conn.Close()
		}
	}()
	for i := 0; i < sqlitePoolSize; i++ {
		conn, err := db.Conn(ctx)
		if err != nil {
			return &StartupDatabaseError{Operation: "reserve SQLite connection", Cause: err}
		}
		connections = append(connections, conn)
	}
	for _, conn := range connections {
		if err := verifySQLiteConnectionSettings(ctx, conn); err != nil {
			return err
		}
	}
	return nil
}

func verifySQLiteConnectionSettings(ctx context.Context, conn *sql.Conn) error {
	var foreignKeys, busyTimeout, synchronous int
	var journalMode string
	if err := conn.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		return &StartupDatabaseError{Operation: "verify SQLite settings", Cause: err}
	}
	if err := conn.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		return &StartupDatabaseError{Operation: "verify SQLite settings", Cause: err}
	}
	if err := conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		return &StartupDatabaseError{Operation: "verify SQLite settings", Cause: err}
	}
	if err := conn.QueryRowContext(ctx, `PRAGMA synchronous`).Scan(&synchronous); err != nil {
		return &StartupDatabaseError{Operation: "verify SQLite settings", Cause: err}
	}
	if foreignKeys != 1 || busyTimeout != sqliteBusyTimeout || !strings.EqualFold(journalMode, "wal") || synchronous != sqliteSynchronousFull {
		return invalidDatabaseConfig("SQLite connection", "enable foreign keys, a 30000ms busy timeout, WAL, and FULL synchronous mode")
	}
	return nil
}

func openMySQLDatabase(ctx context.Context, source, caFile string) (*sql.DB, error) {
	return openMySQLDatabaseWithMode(ctx, source, caFile, false)
}

func openReadOnlyMySQLDatabase(ctx context.Context, source, caFile string) (*sql.DB, error) {
	return openMySQLDatabaseWithMode(ctx, source, caFile, true)
}

func openMySQLDatabaseWithMode(ctx context.Context, source, caFile string, readOnly bool) (*sql.DB, error) {
	cfg, err := canonicalMySQLConfig(source)
	if err != nil {
		return nil, err
	}
	tlsConfig, err := dedicatedMySQLTLSConfig(caFile, cfg.Addr)
	if err != nil {
		return nil, err
	}
	cfg.TLS = tlsConfig
	// Preserve MySQL's read-only transaction error for doctor verification;
	// the driver's failover handling otherwise converts error 1792 to BadConn.
	cfg.RejectReadOnly = !readOnly
	base, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, &StartupDatabaseError{Operation: "open MySQL database", Cause: err}
	}
	db := sql.OpenDB(&leasedMySQLConnector{Connector: base, readOnly: readOnly})
	db.SetMaxOpenConns(mysqlMaxOpenConns)
	db.SetMaxIdleConns(mysqlMaxIdleConns)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, &StartupDatabaseError{Operation: "ping MySQL database", Cause: err}
	}
	return db, nil
}

func dedicatedMySQLTLSConfig(caFile, address string) (*tls.Config, error) {
	if !filepath.IsAbs(caFile) {
		return nil, invalidDatabaseConfig("MySQL CA file", "be an absolute regular file containing only CA certificates")
	}
	contents, err := readMySQLCAFile(caFile, mysqlMaximumCABytes)
	if err != nil || len(contents) < 1 || len(contents) > mysqlMaximumCABytes {
		return nil, invalidDatabaseConfig("MySQL CA file", "be a stable read-only regular file containing only CA certificates")
	}
	pool := x509.NewCertPool()
	remaining := bytes.TrimSpace(contents)
	certificates := 0
	for len(remaining) > 0 {
		if !bytes.HasPrefix(remaining, []byte("-----BEGIN CERTIFICATE-----")) {
			return nil, invalidDatabaseConfig("MySQL CA file", "contain only PEM CA certificates")
		}
		block, rest := pem.Decode(remaining)
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 {
			return nil, invalidDatabaseConfig("MySQL CA file", "contain only PEM CA certificates")
		}
		certificate, parseErr := x509.ParseCertificate(block.Bytes)
		if parseErr != nil || !certificate.BasicConstraintsValid || !certificate.IsCA {
			return nil, invalidDatabaseConfig("MySQL CA file", "contain only valid CA certificates")
		}
		pool.AddCert(certificate)
		certificates++
		remaining = bytes.TrimSpace(rest)
	}
	if certificates == 0 {
		return nil, invalidDatabaseConfig("MySQL CA file", "contain at least one CA certificate")
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return nil, invalidDatabaseConfig("MySQL address", "include a TCP host and port")
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    pool,
		ServerName: host,
	}, nil
}

type leasedMySQLConnector struct {
	driver.Connector
	readOnly bool
}

type guardedMySQLConn struct {
	driver.Conn
	readOnly           *bool
	connectionReadOnly bool
}

type guardedMySQLTx struct {
	driver.Tx
	readOnly           *bool
	connectionReadOnly bool
}

type guardedMySQLStmt struct {
	driver.Stmt
	query    string
	readOnly *bool
}

func (connector *leasedMySQLConnector) Connect(ctx context.Context) (driver.Conn, error) {
	connection, err := connector.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	queryer, ok := connection.(driver.QueryerContext)
	if !ok {
		_ = connection.Close()
		return nil, errors.New("startup: MySQL driver cannot acquire runtime lease")
	}
	execer, ok := connection.(driver.ExecerContext)
	if !ok {
		_ = connection.Close()
		return nil, errors.New("startup: MySQL driver cannot initialize session")
	}
	versionValues, err := queryMySQLDriverRow(ctx, queryer, mysqlVersionSQL, 2)
	if err != nil {
		_ = connection.Close()
		return nil, err
	}
	version, versionOK := mysqlDriverString(versionValues[0])
	versionComment, commentOK := mysqlDriverString(versionValues[1])
	compatibility, compatibilityErr := migrate.ClassifyMySQLVersion(version, versionComment)
	if !versionOK || !commentOK || compatibilityErr != nil {
		_ = connection.Close()
		return nil, errors.New("startup: unsupported MySQL server")
	}
	if _, err := execer.ExecContext(ctx, mysqlSetNamesSQL, nil); err != nil {
		_ = connection.Close()
		return nil, errors.New("startup: initialize MySQL character set")
	}
	if connector.readOnly {
		if _, err := execer.ExecContext(ctx, mysqlReadOnlySQL, nil); err != nil {
			_ = connection.Close()
			return nil, errors.New("startup: initialize read-only MySQL session")
		}
	}
	sessionValues, err := queryMySQLDriverRow(ctx, queryer, mysqlSessionSQL, 14)
	if err != nil || !validMySQLDriverSession(sessionValues, compatibility) {
		_ = connection.Close()
		return nil, errors.New("startup: verify MySQL session")
	}
	lockQuery := mysqlRuntimeLockSQL
	if connector.readOnly {
		lockQuery = mysqlRuntimeOwnerSQL
	}
	values, err := queryMySQLDriverRow(ctx, queryer, lockQuery, 1)
	if err != nil {
		_ = connection.Close()
		return nil, err
	}
	leaseAvailable := mysqlLockAcquired(values[0])
	if connector.readOnly {
		leaseAvailable = values[0] == nil
	}
	if !leaseAvailable {
		_ = connection.Close()
		return nil, errDatabaseLeaseHeld
	}
	readOnly := connector.readOnly
	return &guardedMySQLConn{Conn: connection, readOnly: &readOnly, connectionReadOnly: connector.readOnly}, nil
}

func (connection *guardedMySQLConn) Begin() (driver.Tx, error) {
	tx, err := connection.Conn.Begin()
	if err != nil {
		return nil, err
	}
	return &guardedMySQLTx{Tx: tx, readOnly: connection.readOnly, connectionReadOnly: connection.connectionReadOnly}, nil
}

func (connection *guardedMySQLConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	beginner, ok := connection.Conn.(driver.ConnBeginTx)
	if !ok {
		return nil, errors.New("startup: MySQL driver cannot begin contextual transactions")
	}
	tx, err := beginner.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	if opts.ReadOnly || connection.connectionReadOnly {
		*connection.readOnly = true
		return &guardedMySQLTx{Tx: tx, readOnly: connection.readOnly, connectionReadOnly: connection.connectionReadOnly}, nil
	}
	return tx, nil
}

func (connection *guardedMySQLConn) Prepare(query string) (driver.Stmt, error) {
	statement, err := connection.Conn.Prepare(query)
	if err != nil {
		return nil, err
	}
	return &guardedMySQLStmt{Stmt: statement, query: query, readOnly: connection.readOnly}, nil
}

func (connection *guardedMySQLConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if preparer, ok := connection.Conn.(driver.ConnPrepareContext); ok {
		statement, err := preparer.PrepareContext(ctx, query)
		if err != nil {
			return nil, err
		}
		return &guardedMySQLStmt{Stmt: statement, query: query, readOnly: connection.readOnly}, nil
	}
	return connection.Prepare(query)
}

func (connection *guardedMySQLConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if *connection.readOnly && mysqlReadOnlyDDL(query) {
		return nil, migrate.ErrReadOnlyDDL
	}
	if execer, ok := connection.Conn.(driver.ExecerContext); ok {
		return execer.ExecContext(ctx, query, args)
	}
	if execer, ok := connection.Conn.(driver.Execer); ok {
		values, err := mysqlDriverNamedValues(args)
		if err != nil {
			return nil, err
		}
		return execer.Exec(query, values)
	}
	return nil, driver.ErrSkip
}

func (connection *guardedMySQLConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if *connection.readOnly && mysqlReadOnlyDDL(query) {
		return nil, migrate.ErrReadOnlyDDL
	}
	if queryer, ok := connection.Conn.(driver.QueryerContext); ok {
		return queryer.QueryContext(ctx, query, args)
	}
	if queryer, ok := connection.Conn.(driver.Queryer); ok {
		values, err := mysqlDriverNamedValues(args)
		if err != nil {
			return nil, err
		}
		return queryer.Query(query, values)
	}
	return nil, driver.ErrSkip
}

func (tx *guardedMySQLTx) Commit() error {
	err := tx.Tx.Commit()
	*tx.readOnly = tx.connectionReadOnly
	return err
}

func (tx *guardedMySQLTx) Rollback() error {
	err := tx.Tx.Rollback()
	*tx.readOnly = tx.connectionReadOnly
	return err
}

func (statement *guardedMySQLStmt) Exec(args []driver.Value) (driver.Result, error) {
	if *statement.readOnly && mysqlReadOnlyDDL(statement.query) {
		return nil, migrate.ErrReadOnlyDDL
	}
	return statement.Stmt.Exec(args)
}

func (statement *guardedMySQLStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	if *statement.readOnly && mysqlReadOnlyDDL(statement.query) {
		return nil, migrate.ErrReadOnlyDDL
	}
	if execer, ok := statement.Stmt.(driver.StmtExecContext); ok {
		return execer.ExecContext(ctx, args)
	}
	values, err := mysqlDriverNamedValues(args)
	if err != nil {
		return nil, err
	}
	return statement.Stmt.Exec(values)
}

func (statement *guardedMySQLStmt) Query(args []driver.Value) (driver.Rows, error) {
	if *statement.readOnly && mysqlReadOnlyDDL(statement.query) {
		return nil, migrate.ErrReadOnlyDDL
	}
	return statement.Stmt.Query(args)
}

func (statement *guardedMySQLStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if *statement.readOnly && mysqlReadOnlyDDL(statement.query) {
		return nil, migrate.ErrReadOnlyDDL
	}
	if queryer, ok := statement.Stmt.(driver.StmtQueryContext); ok {
		return queryer.QueryContext(ctx, args)
	}
	values, err := mysqlDriverNamedValues(args)
	if err != nil {
		return nil, err
	}
	return statement.Stmt.Query(values)
}

func (statement *guardedMySQLStmt) NumInput() int { return statement.Stmt.NumInput() }

func mysqlDriverNamedValues(args []driver.NamedValue) ([]driver.Value, error) {
	values := make([]driver.Value, len(args))
	for index, arg := range args {
		if arg.Name != "" {
			return nil, errors.New("startup: named MySQL parameters are unsupported")
		}
		value, err := driver.DefaultParameterConverter.ConvertValue(arg.Value)
		if err != nil {
			return nil, err
		}
		values[index] = value
	}
	return values, nil
}

func mysqlReadOnlyDDL(query string) bool {
	query = strings.TrimSpace(query)
	for {
		switch {
		case strings.HasPrefix(query, "--"):
			if newline := strings.IndexByte(query, '\n'); newline >= 0 {
				query = strings.TrimSpace(query[newline+1:])
				continue
			}
			return false
		case strings.HasPrefix(query, "/*"):
			if end := strings.Index(query[2:], "*/"); end >= 0 {
				query = strings.TrimSpace(query[end+4:])
				continue
			}
			return false
		case strings.HasPrefix(query, "#"):
			if newline := strings.IndexByte(query, '\n'); newline >= 0 {
				query = strings.TrimSpace(query[newline+1:])
				continue
			}
			return false
		}
		break
	}
	keywordEnd := 0
	for keywordEnd < len(query) && ((query[keywordEnd] >= 'A' && query[keywordEnd] <= 'Z') || (query[keywordEnd] >= 'a' && query[keywordEnd] <= 'z')) {
		keywordEnd++
	}
	keyword := strings.ToUpper(query[:keywordEnd])
	switch keyword {
	case "ALTER", "CREATE", "DROP", "RENAME", "TRUNCATE":
		return true
	default:
		return false
	}
}

func queryMySQLDriverRow(ctx context.Context, queryer driver.QueryerContext, query string, columns int) ([]driver.Value, error) {
	rows, err := queryer.QueryContext(ctx, query, nil)
	if err != nil {
		return nil, err
	}
	values := make([]driver.Value, columns)
	if len(rows.Columns()) != columns {
		_ = rows.Close()
		return nil, errors.New("startup: unexpected MySQL result shape")
	}
	nextErr := rows.Next(values)
	closeErr := rows.Close()
	if nextErr != nil || closeErr != nil {
		return nil, errors.New("startup: incomplete MySQL result")
	}
	return values, nil
}

func mysqlDriverString(value driver.Value) (string, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case []byte:
		return string(typed), true
	default:
		return "", false
	}
}

func validMySQLDriverSession(values []driver.Value, compatibility migrate.MySQLCompatibility) bool {
	if len(values) != 14 || !mysqlDriverOne(values[1]) || !mysqlDriverOne(values[2]) || !mysqlDriverOne(values[8]) {
		return false
	}
	sqlMode, sqlModeOK := mysqlDriverString(values[0])
	timeZone, timeZoneOK := mysqlDriverString(values[3])
	client, clientOK := mysqlDriverString(values[4])
	connection, connectionOK := mysqlDriverString(values[5])
	results, resultsOK := mysqlDriverString(values[6])
	collation, collationOK := mysqlDriverString(values[7])
	logBin, logBinOK := mysqlDriverInteger(values[9])
	syncBinlog, syncBinlogOK := mysqlDriverInteger(values[10])
	doublewrite, doublewriteOK := mysqlDriverSetting(values[11])
	flushMethod, flushMethodOK := mysqlDriverString(values[12])
	if values[12] == nil {
		flushMethodOK = migrate.RecoverableMySQLDefaultFlushMethod(compatibility)
	}
	compileOS, compileOSOK := mysqlDriverString(values[13])
	return sqlModeOK && exactMySQLModes(sqlMode, "STRICT_TRANS_TABLES", "NO_ENGINE_SUBSTITUTION") &&
		timeZoneOK && timeZone == "+00:00" &&
		clientOK && strings.EqualFold(client, "utf8mb4") &&
		connectionOK && strings.EqualFold(connection, "utf8mb4") &&
		resultsOK && strings.EqualFold(results, "utf8mb4") &&
		collationOK && strings.EqualFold(collation, "utf8mb4_bin") &&
		logBinOK && syncBinlogOK && (logBin == 0 || syncBinlog == 1) &&
		doublewriteOK && migrate.RecoverableMySQLDoublewrite(doublewrite) &&
		flushMethodOK && compileOSOK && (values[12] == nil || migrate.RecoverableMySQLFlushMethod(flushMethod, compileOS))
}

func exactMySQLModes(value string, expected ...string) bool {
	parts := strings.Split(value, ",")
	if len(parts) != len(expected) {
		return false
	}
	present := make(map[string]bool, len(parts))
	for _, part := range parts {
		part = strings.ToUpper(strings.TrimSpace(part))
		if part == "" || present[part] {
			return false
		}
		present[part] = true
	}
	for _, mode := range expected {
		if !present[mode] {
			return false
		}
	}
	return true
}

func mysqlDriverOne(value driver.Value) bool {
	integer, ok := mysqlDriverInteger(value)
	return ok && integer == 1
}

func mysqlDriverInteger(value driver.Value) (int64, bool) {
	switch typed := value.(type) {
	case int64:
		return typed, true
	case uint64:
		if typed > uint64(1<<63-1) {
			return 0, false
		}
		return int64(typed), true
	case []byte:
		value, err := strconv.ParseInt(string(typed), 10, 64)
		return value, err == nil
	case string:
		value, err := strconv.ParseInt(typed, 10, 64)
		return value, err == nil
	default:
		return 0, false
	}
}

func mysqlDriverSetting(value driver.Value) (string, bool) {
	if text, ok := mysqlDriverString(value); ok {
		return text, true
	}
	integer, ok := mysqlDriverInteger(value)
	if !ok {
		return "", false
	}
	return strconv.FormatInt(integer, 10), true
}

func mysqlLockAcquired(value driver.Value) bool {
	return mysqlDriverOne(value)
}

func canonicalMySQLConfig(source string) (_ *mysql.Config, err error) {
	params, err := mysqlQueryValues(source)
	if err != nil {
		return nil, invalidDatabaseConfig("MySQL DSN", "use valid driver syntax")
	}
	if values := params["tls"]; len(values) != 1 || values[0] != "true" {
		return nil, invalidDatabaseConfig("MySQL TLS", "be exactly true")
	}
	for key := range params {
		if strings.EqualFold(key, "strict") {
			return nil, invalidDatabaseConfig("MySQL parameters", "not override session safety")
		}
	}

	defer func() {
		if recover() != nil {
			err = invalidDatabaseConfig("MySQL DSN", "use valid driver syntax")
		}
	}()
	cfg, err := mysql.ParseDSN(source)
	if err != nil {
		return nil, invalidDatabaseConfig("MySQL DSN", "use valid driver syntax")
	}
	if cfg.Net != "tcp" {
		return nil, invalidDatabaseConfig("MySQL network", "be TCP")
	}
	rawAddress, err := mysqlTCPAddress(source)
	if err != nil || rawAddress != cfg.Addr {
		return nil, invalidDatabaseConfig("MySQL address", "include a TCP host and port")
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return nil, invalidDatabaseConfig("MySQL address", "include a TCP host and port")
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return nil, invalidDatabaseConfig("MySQL port", "be between 1 and 65535")
	}
	if cfg.User == "" || cfg.Passwd == "" || cfg.DBName == "" {
		return nil, invalidDatabaseConfig("MySQL credentials", "include database, user, and password")
	}
	if cfg.TLSConfig != "true" {
		return nil, invalidDatabaseConfig("MySQL TLS", "be exactly true")
	}
	if cfg.MultiStatements || cfg.AllowAllFiles || cfg.InterpolateParams || cfg.AllowFallbackToPlaintext {
		return nil, invalidDatabaseConfig("MySQL parameters", "disable multi-statements, all-files loading, and interpolation")
	}
	if cfg.AllowCleartextPasswords || cfg.AllowOldPasswords || !cfg.AllowNativePasswords {
		return nil, invalidDatabaseConfig("MySQL authentication", "use native password authentication without legacy or cleartext modes")
	}
	if cfg.ClientFoundRows || cfg.ColumnsWithAlias || cfg.ServerPubKey != "" || len(cfg.Params) != 0 {
		return nil, invalidDatabaseConfig("MySQL parameters", "not alter statement or session semantics")
	}

	defaults := mysql.NewConfig()
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Timeout = mysqlConnectTimeout
	cfg.ReadTimeout = mysqlReadTimeout
	cfg.WriteTimeout = mysqlWriteTimeout
	cfg.Collation = "utf8mb4_bin"
	cfg.MaxAllowedPacket = defaults.MaxAllowedPacket
	cfg.CheckConnLiveness = defaults.CheckConnLiveness
	cfg.AllowAllFiles = false
	cfg.AllowFallbackToPlaintext = false
	cfg.AllowCleartextPasswords = false
	cfg.AllowNativePasswords = true
	cfg.AllowOldPasswords = false
	cfg.ClientFoundRows = false
	cfg.ColumnsWithAlias = false
	cfg.InterpolateParams = false
	cfg.MultiStatements = false
	cfg.RejectReadOnly = true
	cfg.Params = map[string]string{
		"autocommit":         "1",
		"foreign_key_checks": "1",
		"sql_mode":           "'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION'",
		"time_zone":          "'+00:00'",
	}
	return cfg, nil
}

func mysqlQueryValues(source string) (url.Values, error) {
	slash := strings.LastIndexByte(source, '/')
	if slash < 0 {
		return nil, errors.New("missing database separator")
	}
	query := strings.IndexByte(source[slash+1:], '?')
	if query < 0 {
		return url.Values{}, nil
	}
	return url.ParseQuery(source[slash+1+query+1:])
}

func mysqlTCPAddress(source string) (string, error) {
	slash := strings.LastIndexByte(source, '/')
	if slash < 0 {
		return "", errors.New("missing database separator")
	}
	prefix := source[:slash]
	at := strings.LastIndexByte(prefix, '@')
	if at < 0 {
		return "", errors.New("missing credentials")
	}
	network := prefix[at+1:]
	if !strings.HasPrefix(network, "tcp(") || !strings.HasSuffix(network, ")") {
		return "", errors.New("not explicit TCP")
	}
	address := network[len("tcp(") : len(network)-1]
	if _, _, err := net.SplitHostPort(address); err != nil {
		return "", err
	}
	return address, nil
}

func invalidDatabaseConfig(field, requirement string) error {
	return &DatabaseConfigError{Field: field, Requirement: requirement}
}
