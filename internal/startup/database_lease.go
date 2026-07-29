package startup

import (
	"context"
	"database/sql"
	"errors"
	"io"

	"go-file/internal/migrate"
)

var errDatabaseLeaseHeld = errors.New("startup: database lease is already held")

func acquireDatabaseLease(ctx context.Context, db *sql.DB, dialect migrate.Dialect, source string) (io.Closer, error) {
	switch dialect {
	case migrate.SQLite:
		return acquireSQLiteDatabaseLease(source)
	case migrate.MySQL:
		return verifyMySQLDatabaseLease(ctx, db, source)
	default:
		return nil, &migrate.DialectError{Dialect: dialect}
	}
}

type mysqlDatabaseLease struct{}

func verifyMySQLDatabaseLease(ctx context.Context, db *sql.DB, _ string) (*mysqlDatabaseLease, error) {
	var owner, current sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT IS_USED_LOCK(CONCAT('gfp-m1-', LEFT(SHA2(DATABASE(), 256), 56))), CONNECTION_ID()`).Scan(&owner, &current); err != nil {
		return nil, err
	}
	if !owner.Valid || !current.Valid || owner.Int64 != current.Int64 {
		return nil, errDatabaseLeaseHeld
	}
	return &mysqlDatabaseLease{}, nil
}

func (lease *mysqlDatabaseLease) Close() error { return nil }
