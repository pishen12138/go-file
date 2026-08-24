package startup

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go-file/internal/migrate"
)

type noDoctorLease struct{}

func (noDoctorLease) Close() error { return nil }

func acquireDoctorDatabaseLease(ctx context.Context, config Config) (io.Closer, error) {
	if config.DatabaseDialect == migrate.SQLite {
		return acquireExistingSQLiteDatabaseLease(config.DatabaseSource)
	}
	if config.DatabaseDialect == migrate.MySQL {
		return noDoctorLease{}, nil
	}
	return nil, ErrInvalidStartupConfig
}

func openDoctorDatabase(ctx context.Context, config Config) (*sql.DB, error) {
	switch config.DatabaseDialect {
	case migrate.SQLite:
		if !canonicalAbsolutePath(config.DatabaseSource) || validateSQLitePath(config.DatabaseSource, false) != nil {
			return nil, ErrInvalidDatabaseConfig
		}
		for _, suffix := range []string{"-wal", "-shm"} {
			if _, err := os.Lstat(config.DatabaseSource + suffix); err == nil || !errors.Is(err, os.ErrNotExist) {
				return nil, errors.New("SQLite sidecar state requires normal recovery")
			}
		}
		path := filepath.ToSlash(config.DatabaseSource)
		if filepath.VolumeName(config.DatabaseSource) != "" && !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		values := url.Values{
			"mode":          {"ro"},
			"immutable":     {"1"},
			"_busy_timeout": {"30000"},
			"_foreign_keys": {"on"},
			"_query_only":   {"on"},
			"_synchronous":  {"FULL"},
		}
		db, err := sql.Open("sqlite3", (&url.URL{Scheme: "file", Path: path, RawQuery: values.Encode()}).String())
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return nil, err
		}
		connection, err := db.Conn(ctx)
		if err != nil {
			_ = db.Close()
			return nil, err
		}
		settingsErr := verifyDoctorSQLiteSettings(ctx, connection)
		closeErr := connection.Close()
		if settingsErr != nil || closeErr != nil {
			_ = db.Close()
			return nil, errors.New("SQLite query-only mode unavailable")
		}
		return db, nil
	case migrate.MySQL:
		return openReadOnlyMySQLDatabase(ctx, config.DatabaseSource, config.MySQLCAFile)
	default:
		return nil, ErrInvalidStartupConfig
	}
}

func verifyDoctorSQLiteSettings(ctx context.Context, connection *sql.Conn) error {
	var foreignKeys, busyTimeout, synchronous, queryOnly int
	for _, setting := range []struct {
		query       string
		destination *int
	}{
		{`PRAGMA foreign_keys`, &foreignKeys},
		{`PRAGMA busy_timeout`, &busyTimeout},
		{`PRAGMA synchronous`, &synchronous},
		{`PRAGMA query_only`, &queryOnly},
	} {
		if err := connection.QueryRowContext(ctx, setting.query).Scan(setting.destination); err != nil {
			return err
		}
	}
	if foreignKeys != 1 || busyTimeout != sqliteBusyTimeout || synchronous != sqliteSynchronousFull || queryOnly != 1 {
		return errors.New("SQLite read-only settings unavailable")
	}
	return nil
}
