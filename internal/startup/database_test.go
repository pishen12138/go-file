package startup

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"database/sql/driver"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go-file/internal/migrate"

	"github.com/go-sql-driver/mysql"
)

func TestOpenDatabaseSQLiteSettingsAndFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database #1.db")
	db, err := OpenDatabase(context.Background(), migrate.SQLite, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if stats := db.Stats(); stats.MaxOpenConnections != sqlitePoolSize {
		t.Fatalf("max open connections = %d, want %d", stats.MaxOpenConnections, sqlitePoolSize)
	}
	connections := make([]*sql.Conn, 0, sqlitePoolSize)
	defer func() {
		for _, conn := range connections {
			_ = conn.Close()
		}
	}()
	for i := 0; i < sqlitePoolSize; i++ {
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		connections = append(connections, conn)
	}
	for i, conn := range connections {
		if err := verifySQLiteConnectionSettings(context.Background(), conn); err != nil {
			t.Fatalf("connection %d: %v", i, err)
		}
	}

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("SQLite mode = %v, want regular", info.Mode())
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("SQLite permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestSQLiteDSNUsesURLPathAndRequiredOptions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a # percent %.db")
	dsn := sqliteDSN(path)
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Scheme != "file" || !strings.Contains(parsed.EscapedPath(), "%23") {
		t.Fatalf("SQLite DSN path was not URL encoded: %q", dsn)
	}
	values := parsed.Query()
	want := map[string]string{
		"mode": "rwc", "_busy_timeout": "30000", "_foreign_keys": "on",
		"_journal_mode": "WAL", "_synchronous": "FULL",
	}
	for key, value := range want {
		if values.Get(key) != value {
			t.Errorf("DSN %s = %q, want %q", key, values.Get(key), value)
		}
	}
}

func TestOpenDatabaseSQLiteRejectsNonPathsAndUnsafeFiles(t *testing.T) {
	for _, source := range []string{"", ":memory:", "file:test.db?mode=memory"} {
		if _, err := OpenDatabase(context.Background(), migrate.SQLite, source); !errors.Is(err, ErrInvalidDatabaseConfig) {
			t.Errorf("OpenDatabase(%q) error = %v, want ErrInvalidDatabaseConfig", source, err)
		}
	}

	missingParent := filepath.Join(t.TempDir(), "missing", "database.db")
	if _, err := OpenDatabase(context.Background(), migrate.SQLite, missingParent); err == nil {
		t.Fatal("missing parent was accepted")
	}

	directory := filepath.Join(t.TempDir(), "database.db")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDatabase(context.Background(), migrate.SQLite, directory); !errors.Is(err, ErrInvalidDatabaseConfig) {
		t.Fatalf("directory error = %v, want ErrInvalidDatabaseConfig", err)
	}
}

func TestOpenDatabaseSQLiteRejectsSymlinkComponents(t *testing.T) {
	target := t.TempDir()
	root := t.TempDir()
	link := filepath.Join(root, "linked")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	if _, err := OpenDatabase(context.Background(), migrate.SQLite, filepath.Join(link, "database.db")); !errors.Is(err, ErrInvalidDatabaseConfig) {
		t.Fatalf("symlink parent error = %v, want ErrInvalidDatabaseConfig", err)
	}

	targetFile := filepath.Join(target, "target.db")
	if err := os.WriteFile(targetFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	fileLink := filepath.Join(root, "database.db")
	if err := os.Symlink(targetFile, fileLink); err != nil {
		t.Skipf("cannot create file symlink: %v", err)
	}
	if _, err := OpenDatabase(context.Background(), migrate.SQLite, fileLink); !errors.Is(err, ErrInvalidDatabaseConfig) {
		t.Fatalf("symlink file error = %v, want ErrInvalidDatabaseConfig", err)
	}
}

func TestOpenDatabaseSQLiteCleansOnlyNewEmptyFailureFile(t *testing.T) {
	dir := t.TempDir()
	newPath := filepath.Join(dir, "new.db")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := OpenDatabase(ctx, migrate.SQLite, newPath); err == nil {
		t.Fatal("canceled open succeeded")
	}
	if _, err := os.Lstat(newPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new empty failure file remains: %v", err)
	}

	existingPath := filepath.Join(dir, "existing.db")
	if err := os.WriteFile(existingPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDatabase(ctx, migrate.SQLite, existingPath); err == nil {
		t.Fatal("canceled existing-file open succeeded")
	}
	if _, err := os.Lstat(existingPath); err != nil {
		t.Fatalf("existing empty file was removed: %v", err)
	}
}

func TestCanonicalMySQLConfig(t *testing.T) {
	raw := "app:secret@tcp(db.example:3307)/files?tls=true&parseTime=false&timeout=1s&readTimeout=1s&writeTimeout=1s"
	cfg, err := canonicalMySQLConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "app" || cfg.Passwd != "secret" || cfg.Net != "tcp" || cfg.Addr != "db.example:3307" || cfg.DBName != "files" {
		t.Fatalf("canonical identity/address changed: %#v", cfg)
	}
	if cfg.TLSConfig != "true" || !cfg.ParseTime || cfg.Loc != time.UTC {
		t.Fatalf("canonical TLS/time settings = tls %q parse %v loc %v", cfg.TLSConfig, cfg.ParseTime, cfg.Loc)
	}
	if cfg.Timeout != 5*time.Second || cfg.ReadTimeout != 30*time.Second || cfg.WriteTimeout != 30*time.Second {
		t.Fatalf("canonical timeouts = %v/%v/%v", cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout)
	}
	if cfg.MultiStatements || cfg.AllowAllFiles || cfg.InterpolateParams || !cfg.RejectReadOnly {
		t.Fatalf("unsafe canonical flags: %#v", cfg)
	}
	if !cfg.CheckConnLiveness {
		t.Fatal("canonical config disabled connection liveness checks")
	}
	wantParams := map[string]string{
		"autocommit": "1", "foreign_key_checks": "1",
		"sql_mode": "'STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION'", "time_zone": "'+00:00'",
	}
	for key, value := range wantParams {
		if cfg.Params[key] != value {
			t.Errorf("canonical param %s = %q, want %q", key, cfg.Params[key], value)
		}

	}
	reparsed, err := mysql.ParseDSN(cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	if reparsed.Passwd != "secret" || reparsed.TLSConfig != "true" || !reparsed.ParseTime || reparsed.Params["sql_mode"] != wantParams["sql_mode"] {
		t.Fatalf("canonical DSN did not round trip safely: %#v", reparsed)
	}
}

func TestCanonicalMySQLConfigCannotDisableConnectionLivenessChecks(t *testing.T) {
	cfg, err := canonicalMySQLConfig("app:secret@tcp(db.example:3306)/files?tls=true&checkConnLiveness=false")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.CheckConnLiveness {
		t.Fatal("DSN disabled canonical connection liveness checks")
	}
}

func TestCanonicalMySQLConfigRejectsUnsafeDSNsWithoutLeakingSecrets(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
	}{
		{name: "missing tls", dsn: "app:top-secret@tcp(db.example:3306)/files"},
		{name: "tls false", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=false"},
		{name: "tls skip", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=skip-verify"},
		{name: "tls preferred", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=preferred"},
		{name: "unix", dsn: "app:top-secret@unix(/tmp/mysql.sock)/files?tls=true"},
		{name: "implicit port", dsn: "app:top-secret@tcp(db.example)/files?tls=true"},
		{name: "empty host", dsn: "app:top-secret@tcp(:3306)/files?tls=true"},
		{name: "missing database", dsn: "app:top-secret@tcp(db.example:3306)/?tls=true"},
		{name: "missing user", dsn: ":top-secret@tcp(db.example:3306)/files?tls=true"},
		{name: "missing password", dsn: "app@tcp(db.example:3306)/files?tls=true"},
		{name: "multi statements", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=true&multiStatements=true"},
		{name: "all files", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=true&allowAllFiles=true"},
		{name: "interpolation", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=true&interpolateParams=true"},
		{name: "plaintext fallback", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=true&allowFallbackToPlaintext=true"},
		{name: "session param", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=true&sql_mode=ANSI"},
		{name: "strict panic param", dsn: "app:top-secret@tcp(db.example:3306)/files?tls=true&strict=true"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := canonicalMySQLConfig(test.dsn)
			if !errors.Is(err, ErrInvalidDatabaseConfig) {
				t.Fatalf("error = %v, want ErrInvalidDatabaseConfig", err)
			}
			if strings.Contains(err.Error(), "top-secret") || strings.Contains(err.Error(), test.dsn) {
				t.Fatalf("error leaked DSN or password: %q", err)
			}
		})
	}
}

func TestOpenDatabaseMySQLErrorDoesNotLeakDSN(t *testing.T) {
	dsn := "app:top-secret@tcp(127.0.0.1:1)/files?tls=true"
	caFile, _, _ := writeTestCA(t, "operator-ca")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := OpenDatabase(ctx, migrate.MySQL, dsn, caFile)
	if err == nil {
		t.Fatal("unreachable MySQL endpoint succeeded")
	}
	if strings.Contains(err.Error(), "top-secret") || strings.Contains(err.Error(), dsn) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("error leaked DSN, password, or driver cause: %q", err)
	}
}

func TestDedicatedMySQLTLSConfigUsesOnlyOperatorCA(t *testing.T) {
	caFile, ca, caKey := writeTestCA(t, "operator-ca")
	config, err := dedicatedMySQLTLSConfig(caFile, "db.example:3306")
	if err != nil {
		t.Fatalf("dedicatedMySQLTLSConfig() error = %v", err)
	}
	if config.MinVersion != tls.VersionTLS12 || config.ServerName != "db.example" || config.RootCAs == nil || config.InsecureSkipVerify {
		t.Fatalf("TLS config = %#v", config)
	}
	server := issueTestServerCertificate(t, ca, caKey, "db.example")
	if _, err := server.Verify(x509.VerifyOptions{Roots: config.RootCAs, DNSName: config.ServerName}); err != nil {
		t.Fatalf("operator-signed server certificate was rejected: %v", err)
	}

	_, otherCA, otherKey := writeTestCA(t, "public-or-system-ca")
	otherServer := issueTestServerCertificate(t, otherCA, otherKey, "db.example")
	if _, err := otherServer.Verify(x509.VerifyOptions{Roots: config.RootCAs, DNSName: config.ServerName}); err == nil {
		t.Fatal("certificate signed by an unconfigured root was accepted")
	}
	if _, err := server.Verify(x509.VerifyOptions{Roots: config.RootCAs, DNSName: "other.example"}); err == nil {
		t.Fatal("certificate with a mismatched hostname was accepted")
	}
}

func TestDedicatedMySQLTLSConfigRejectsInvalidCAFilesWithoutLeakingPaths(t *testing.T) {
	root := t.TempDir()
	_, ca, caKey := writeTestCA(t, "test-ca")
	leaf := issueTestServerCertificate(t, ca, caKey, "db.example")
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		contents []byte
	}{
		{name: "empty"},
		{name: "malformed", contents: []byte("not PEM")},
		{name: "private key", contents: pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)})},
		{name: "leaf certificate", contents: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(root, strings.ReplaceAll(test.name, " ", "-")+"-MYSQL_CA_PATH_SECRET.pem")
			if err := os.WriteFile(path, test.contents, 0600); err != nil {
				t.Fatal(err)
			}
			_, err := dedicatedMySQLTLSConfig(path, "db.example:3306")
			if !errors.Is(err, ErrInvalidDatabaseConfig) {
				t.Fatalf("error = %v, want ErrInvalidDatabaseConfig", err)
			}
			if strings.Contains(err.Error(), path) || strings.Contains(err.Error(), "MYSQL_CA_PATH_SECRET") {
				t.Fatalf("error leaked CA path: %q", err)
			}
		})
	}
	if _, err := dedicatedMySQLTLSConfig("relative.pem", "db.example:3306"); !errors.Is(err, ErrInvalidDatabaseConfig) {
		t.Fatalf("relative path error = %v", err)
	}
}

func TestOpenDatabaseRequiresMySQLCAOnlyForMySQL(t *testing.T) {
	if _, err := OpenDatabase(context.Background(), migrate.MySQL, "app:secret@tcp(db.example:3306)/files?tls=true"); !errors.Is(err, ErrInvalidDatabaseConfig) {
		t.Fatalf("MySQL without CA error = %v", err)
	}
	path := filepath.Join(t.TempDir(), "database.db")
	if _, err := OpenDatabase(context.Background(), migrate.SQLite, path, filepath.Join(t.TempDir(), "ca.pem")); !errors.Is(err, ErrInvalidDatabaseConfig) {
		t.Fatalf("SQLite with CA error = %v", err)
	}
}

func writeTestCA(t *testing.T, commonName string) (string, *x509.Certificate, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: commonName},
		NotBefore:             time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:              time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC),
		BasicConstraintsValid: true, IsCA: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), commonName+".pem")
	contents := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(path, contents, 0400); err != nil {
		t.Fatal(err)
	}
	return path, certificate, key
}

func issueTestServerCertificate(t *testing.T, ca *x509.Certificate, caKey *rsa.PrivateKey, hostname string) *x509.Certificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: hostname},
		DNSNames: []string{hostname}, NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}

func TestLeasedMySQLConnectorRequiresRuntimeLock(t *testing.T) {
	for _, test := range []struct {
		name, version, comment string
		value                  driver.Value
		wantError              bool
	}{
		{name: "legacy acquired", version: "5.7.44", comment: "MySQL Community Server (GPL)", value: int64(1)},
		{name: "recommended acquired", version: "8.4.11", comment: "MySQL Community Server (GPL)", value: []byte("1")},
		{name: "held elsewhere", version: "8.4.11", comment: "MySQL Community Server (GPL)", value: int64(0), wantError: true},
		{name: "null result", version: "5.7.44", comment: "MySQL Community Server (GPL)", value: nil, wantError: true},
		{name: "unsupported fork", version: "8.0.36-28", comment: "Percona Server (GPL)", value: int64(1), wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			base := &fakeLeaseConnector{version: test.version, comment: test.comment, value: test.value}
			connector := &leasedMySQLConnector{Connector: base}
			connection, err := connector.Connect(context.Background())
			if (err != nil) != test.wantError {
				t.Fatalf("Connect() connection/error = %v/%v, wantError %v", connection, err, test.wantError)
			}
			if test.comment != "Percona Server (GPL)" && !containsString(base.queries, mysqlRuntimeLockSQL) {
				t.Fatalf("queries = %q, want fixed runtime lock query", base.queries)
			}
			if test.comment != "Percona Server (GPL)" && !containsString(base.execs, mysqlSetNamesSQL) {
				t.Fatalf("execs = %q, want fixed SET NAMES", base.execs)
			}
			if test.wantError && !base.closed {
				t.Fatal("failed lease connection was not closed")
			}
			if connection != nil {
				_ = connection.Close()
			}
		})
	}
}

func TestLeasedMySQLConnectorInitializesReadOnlySession(t *testing.T) {
	base := &fakeLeaseConnector{version: "8.4.11", comment: "MySQL Community Server (GPL)"}
	connector := &leasedMySQLConnector{Connector: base, readOnly: true}
	connection, err := connector.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if !containsString(base.execs, mysqlReadOnlySQL) {
		t.Fatalf("execs = %q, want read-only session initialization", base.execs)
	}
	readOnlyIndex := stringIndex(base.events, "exec:"+mysqlReadOnlySQL)
	lockIndex := stringIndex(base.events, "query:"+mysqlRuntimeOwnerSQL)
	if readOnlyIndex < 0 || lockIndex < 0 || readOnlyIndex >= lockIndex {
		t.Fatalf("events = %q, want read-only initialization before runtime lease inspection", base.events)
	}
	if containsString(base.queries, mysqlRuntimeLockSQL) {
		t.Fatalf("queries = %q, doctor acquired a runtime lock", base.queries)
	}
}

func TestLeasedMySQLConnectorReadOnlyRejectsHeldRuntimeLock(t *testing.T) {
	base := &fakeLeaseConnector{version: "8.4.11", comment: "MySQL Community Server (GPL)", value: int64(42)}
	connector := &leasedMySQLConnector{Connector: base, readOnly: true}
	connection, err := connector.Connect(context.Background())
	if !errors.Is(err, errDatabaseLeaseHeld) || connection != nil || !base.closed {
		t.Fatalf("Connect(held runtime lock) connection/error/closed = %v/%v/%v", connection, err, base.closed)
	}
}

func TestMySQLDriverIntegerRejectsUint64Overflow(t *testing.T) {
	if value, ok := mysqlDriverInteger(uint64(1 << 63)); ok || value != 0 {
		t.Fatalf("mysqlDriverInteger(uint64 overflow) = %d, %v; want 0, false", value, ok)
	}
}

func TestMySQLReadOnlyDDLRecognizesLeadingComments(t *testing.T) {
	for _, query := range []string{
		"ALTER TABLE m1_users ADD COLUMN probe BIGINT",
		"/* comment */ CREATE TABLE probe (id BIGINT)",
		"-- comment\nDROP TABLE probe",
		"# comment\nTRUNCATE TABLE probe",
	} {
		if !mysqlReadOnlyDDL(query) {
			t.Errorf("mysqlReadOnlyDDL(%q) = false, want true", query)
		}
	}
	for _, query := range []string{
		"SELECT 1",
		"INSERT INTO m1_users (username) VALUES ('probe')",
		"UPDATE m1_users SET username = 'probe'",
		"DELETE FROM m1_users",
	} {
		if mysqlReadOnlyDDL(query) {
			t.Errorf("mysqlReadOnlyDDL(%q) = true, want false", query)
		}
	}
}

func TestValidMySQLDriverSessionAcceptsNullFlushMethodOnlyOn84OrNewer(t *testing.T) {
	values := []driver.Value{[]byte("STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION"), int64(1), int64(1), []byte("+00:00"), []byte("utf8mb4"), []byte("utf8mb4"), []byte("utf8mb4"), []byte("utf8mb4_bin"), int64(1), int64(1), int64(1), int64(1), nil, []byte("Linux")}
	if !validMySQLDriverSession(values, migrate.MySQLCompatibility{Major: 8, Minor: 4}) {
		t.Fatal("MySQL 8.4 documented NULL flush-method default was rejected")
	}
	if validMySQLDriverSession(values, migrate.MySQLCompatibility{Major: 8, Minor: 0}) {
		t.Fatal("MySQL 8.0 NULL flush method was accepted")
	}
}

type fakeLeaseConnector struct {
	version, comment string
	value            driver.Value
	queries, execs   []string
	events           []string
	closed           bool
}

func (connector *fakeLeaseConnector) Connect(context.Context) (driver.Conn, error) {
	return &fakeLeaseConn{connector: connector}, nil
}

func (*fakeLeaseConnector) Driver() driver.Driver { return fakeLeaseDriver{} }

type fakeLeaseDriver struct{}

func (fakeLeaseDriver) Open(string) (driver.Conn, error) { return nil, errors.New("not used") }

type fakeLeaseConn struct{ connector *fakeLeaseConnector }

func (*fakeLeaseConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not used") }
func (connection *fakeLeaseConn) Close() error {
	connection.connector.closed = true
	return nil
}
func (*fakeLeaseConn) Begin() (driver.Tx, error) { return nil, errors.New("not used") }
func (connection *fakeLeaseConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	connection.connector.queries = append(connection.connector.queries, query)
	connection.connector.events = append(connection.connector.events, "query:"+query)
	var values []driver.Value
	switch query {
	case mysqlVersionSQL:
		values = []driver.Value{[]byte(connection.connector.version), []byte(connection.connector.comment)}
	case mysqlSessionSQL:
		values = []driver.Value{[]byte("STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION"), int64(1), int64(1), []byte("+00:00"), []byte("utf8mb4"), []byte("utf8mb4"), []byte("utf8mb4"), []byte("utf8mb4_bin"), uint64(1), int64(1), uint64(1), int64(1), []byte("fsync"), []byte("Linux")}
	case mysqlRuntimeLockSQL:
		values = []driver.Value{connection.connector.value}
	case mysqlRuntimeOwnerSQL:
		values = []driver.Value{connection.connector.value}
	default:
		return nil, errors.New("unexpected query")
	}
	return &fakeLeaseRows{values: values}, nil
}

func (connection *fakeLeaseConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	connection.connector.execs = append(connection.connector.execs, query)
	connection.connector.events = append(connection.connector.events, "exec:"+query)
	return driver.RowsAffected(0), nil
}

type fakeLeaseRows struct {
	values []driver.Value
	read   bool
}

func (rows *fakeLeaseRows) Columns() []string {
	columns := make([]string, len(rows.values))
	for index := range columns {
		columns[index] = fmt.Sprintf("column_%d", index)
	}
	return columns
}
func (*fakeLeaseRows) Close() error { return nil }
func (rows *fakeLeaseRows) Next(values []driver.Value) error {
	if rows.read {
		return io.EOF
	}
	rows.read = true
	copy(values, rows.values)
	return nil
}

func containsString(values []string, expected string) bool {
	return stringIndex(values, expected) >= 0
}

func stringIndex(values []string, expected string) int {
	for index, value := range values {
		if value == expected {
			return index
		}
	}
	return -1
}

var _ driver.Connector = (*fakeLeaseConnector)(nil)
var _ driver.QueryerContext = (*fakeLeaseConn)(nil)
var _ driver.ExecerContext = (*fakeLeaseConn)(nil)

func TestOpenDatabaseRejectsUnsupportedDialect(t *testing.T) {
	_, err := OpenDatabase(context.Background(), migrate.Dialect("postgres"), "unused")
	if !errors.Is(err, migrate.ErrUnsupportedDialect) {
		t.Fatalf("error = %v, want ErrUnsupportedDialect", err)
	}
}
