package migrate

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func TestCatalogIsDetachedAndChecksumsAreDialectSpecific(t *testing.T) {
	catalog := Catalog()
	if len(catalog) != 6 {
		t.Fatalf("catalog length = %d, want 6", len(catalog))
	}
	if catalog[0].Version() != 1 || catalog[0].Name() == "" || catalog[1].Version() != 2 || catalog[1].Name() == "" || catalog[2].Version() != 3 || catalog[2].Name() != "m1_upload_intake_artifact_expected" || catalog[3].Version() != 4 || catalog[3].Name() != "m2_resources_and_shares" || catalog[4].Version() != 5 || catalog[4].Name() != "m2_resource_projection_binding_versions" || catalog[5].Version() != 6 || catalog[5].Name() != "m1_http_listener_control" {
		t.Fatalf("unexpected migration descriptors: %+v", catalog)
	}

	sqliteStatements, err := catalog[0].Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	original := sqliteStatements[0]
	sqliteStatements[0] = "SELECT mutation"
	fresh, err := Catalog()[0].Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if fresh[0] != original {
		t.Fatal("mutating returned statements changed the package catalog")
	}

	sqliteChecksum, err := catalog[0].Checksum(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	mysqlChecksum, err := catalog[0].Checksum(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	if len(sqliteChecksum) != 64 || len(mysqlChecksum) != 64 {
		t.Fatalf("checksums are not SHA-256 hex: sqlite=%q mysql=%q", sqliteChecksum, mysqlChecksum)
	}
	if sqliteChecksum == mysqlChecksum {
		t.Fatal("dialect-specific statements produced identical checksums")
	}
	if again, _ := catalog[0].Checksum(SQLite); again != sqliteChecksum {
		t.Fatalf("checksum is not deterministic: %q != %q", again, sqliteChecksum)
	}

	changedName := catalog[0]
	changedName.name += "_changed"
	changedChecksum, err := changedName.Checksum(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if changedChecksum == sqliteChecksum {
		t.Fatal("migration name was not included in checksum")
	}
}

func TestMigrationV1ChecksumsRemainImmutable(t *testing.T) {
	want := map[Dialect]string{
		SQLite: "bac85ea874755dc21bcd5cbfed239d7600fcc18ccb8c0b62139ec260f3c3ae8b",
		MySQL:  "fd86bcc96ab014d1b421402024a00e0907b0e1490e720f54a46afa9774eb0dad",
	}
	for dialect, expected := range want {
		checksum, err := Catalog()[0].Checksum(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if checksum != expected {
			t.Fatalf("migration v1 %s checksum = %s, want %s", dialect, checksum, expected)
		}
	}
}

func TestLaterMigrationChecksumsRemainImmutable(t *testing.T) {
	want := map[int]map[Dialect]string{
		1: {SQLite: "5b103d3db1785ad67156c67e3bc67f43f7a24d85caa98ceaac9789a3d1a607db", MySQL: "4971ad8f623266ae3daaa76cc67df7052dc9b79c2af8d23c452ff3d5ccd873a0"},
		2: {SQLite: "14a3de4c3ff310845b1c3485b1b1923dc336cd873da3e3850b0abf2872c3ab07", MySQL: "f2e998a5240f1c38c06010341cdef9c1c0c3d40cfe4ec2072927791f63241d96"},
	}
	for index, dialects := range want {
		for dialect, expected := range dialects {
			checksum, err := Catalog()[index].Checksum(dialect)
			if err != nil {
				t.Fatal(err)
			}
			if checksum != expected {
				t.Fatalf("migration v%d %s checksum = %s, want %s", index+1, dialect, checksum, expected)
			}
		}
	}
}

func TestMigrationV4ChecksumsRemainImmutable(t *testing.T) {
	for dialect, expected := range map[Dialect]string{
		SQLite: "3cd4462689e8485987091261d6e17cb2445f3615f16670fd7a570adb101e5b21",
		MySQL:  "56b27a8c1d9e3f2f0d434c868bcf38133a8aa9b2c47382ed5f2f5747197374d6",
	} {
		checksum, err := Catalog()[3].Checksum(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if checksum != expected {
			t.Fatalf("migration v4 %s checksum = %s, want %s", dialect, checksum, expected)
		}
	}
}

func TestMigrationV5RejectsExistingResourcesWithoutMutation(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 4)
	user, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('legacy-resource-owner', X'01', 0, 'user', 'active', 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, _ := user.LastInsertId()
	intakeRow, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, created_at, updated_at, artifact_expected, artifact_identity) VALUES (X'01', ?, 'legacy.bin', ?, ?, 'application/octet-stream', 1, 1, ?, 'staged', 1, 1, 1, ?)`, userID, strings.Repeat("a", 64), strings.Repeat("b", 64), bytes.Repeat([]byte{0x11}, 32), strings.Repeat("c", 48))
	if err != nil {
		t.Fatal(err)
	}
	resourceID, _ := intakeRow.LastInsertId()
	if _, err := db.Exec(`INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, 1, 1)`, resourceID, userID); err != nil {
		t.Fatal(err)
	}

	if err := Apply(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("Apply(v5 with existing Resource) error = %v, want ErrSchemaDrift", err)
	}
	var migrations int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if migrations != 4 || tableExists(t, db, "m2_resource_projection_versions") {
		t.Fatalf("rejected v5 changed schema: migrations=%d marker_table=%t", migrations, tableExists(t, db, "m2_resource_projection_versions"))
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 4); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v4) error = %v", err)
	}
}

func TestSQLiteResourceAuthorityPostconditionsRollbackIncompleteCallback(t *testing.T) {
	for _, test := range []struct {
		name        string
		writeMarker bool
		writeAudit  bool
	}{
		{name: "missing audit", writeMarker: true},
		{name: "missing marker", writeAudit: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			resourceID := insertSQLiteResourceTransitionFixture(t, db)
			digest := strings.Repeat("a", 64)
			incomplete := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
				if seal && test.writeMarker {
					if _, err := tx.ExecContext(ctx, `INSERT INTO m2_resource_projection_versions (resource_id, binding_version) VALUES (?, 1)`, resourceID); err != nil {
						return "", err
					}
				}
				if seal && test.writeAudit {
					if _, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (1, NULL, 'system', 'resource', ?, 'resource.authority_transition', 'success', 'test', 'test', 'cli', '{}', '{}', ?, ?)`,
						fmt.Sprint(resourceID), bytes.Repeat([]byte{0x22}, 32), bytes.Repeat([]byte{0x33}, 32)); err != nil {
						return "", err
					}
				}
				return digest, nil
			}
			if err := ApplyResourceAuthorityTransition(context.Background(), db, SQLite, incomplete); !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("ApplyResourceAuthorityTransition(incomplete callback) error = %v, want ErrSchemaDrift", err)
			}
			var migrations int64
			if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
				t.Fatal(err)
			}
			if migrations != 4 || tableExists(t, db, "m2_resource_projection_versions") {
				t.Fatalf("failed postcondition changed ledger/schema = %d/%t", migrations, tableExists(t, db, "m2_resource_projection_versions"))
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 4); err != nil {
				t.Fatalf("VerifyCatalogPrefixSchema(after callback rollback) error = %v", err)
			}
		})
	}
}

func TestSQLiteResourceAuthorityTransitionSerializesConcurrentCalls(t *testing.T) {
	db := openSQLiteWithConnections(t, 4)
	resourceID := insertSQLiteResourceTransitionFixture(t, db)
	operation := sqliteResourceTransitionTestOperation(resourceID)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for index := 0; index < 2; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			results <- ApplyResourceAuthorityTransition(context.Background(), db, SQLite, operation)
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	successes, complete := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrResourceAuthorityTransitionComplete):
			complete++
		default:
			t.Fatalf("concurrent ApplyResourceAuthorityTransition() error = %v", err)
		}
	}
	if successes != 1 || complete != 1 {
		t.Fatalf("concurrent transition results success=%d complete=%d", successes, complete)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 5); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v5) error = %v", err)
	}
	if err := verifyResourceAuthorityPostconditions(context.Background(), db, SQLite); err != nil {
		t.Fatalf("verifyResourceAuthorityPostconditions() error = %v", err)
	}
}

func insertSQLiteResourceTransitionFixture(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	applySQLiteCatalogPrefix(t, db, 4)
	user, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('transition-owner', X'01', 0, 'admin', 'active', 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := user.LastInsertId()
	if err != nil || userID <= 0 {
		t.Fatalf("transition owner ID = %d, %v", userID, err)
	}
	intakeRow, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, created_at, updated_at, artifact_expected, artifact_identity) VALUES (?, ?, 'transition.bin', ?, ?, 'application/octet-stream', 1, 1, ?, 'staged', 1, 1, 1, ?)`,
		bytes.Repeat([]byte{0x10}, 16), userID, strings.Repeat("a", 64), strings.Repeat("b", 64), bytes.Repeat([]byte{0x11}, 32), strings.Repeat("c", 48))
	if err != nil {
		t.Fatal(err)
	}
	resourceID, err := intakeRow.LastInsertId()
	if err != nil || resourceID <= 0 {
		t.Fatalf("transition Resource ID = %d, %v", resourceID, err)
	}
	if _, err := db.Exec(`INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, 1, 1)`, resourceID, userID); err != nil {
		t.Fatal(err)
	}
	return resourceID
}

func sqliteResourceTransitionTestOperation(resourceID int64) ResourceAuthorityOperation {
	return func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		digest := strings.Repeat("a", 64)
		if !seal {
			return digest, nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m2_resource_projection_versions (resource_id, binding_version) VALUES (?, 1)`, resourceID); err != nil {
			return "", err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (1, NULL, 'system', 'resource', ?, 'resource.authority_transition', 'success', 'test', 'test', 'cli', '{}', '{}', ?, ?)`,
			fmt.Sprint(resourceID), bytes.Repeat([]byte{0x22}, 32), bytes.Repeat([]byte{0x33}, 32))
		return digest, err
	}
}

func TestMigrationV5ContainsSeparateDialectDDL(t *testing.T) {
	migration := Catalog()[4]
	for _, test := range []struct {
		name     string
		dialect  Dialect
		resource string
		version  string
	}{
		{name: "sqlite", dialect: SQLite, resource: "resource_id INTEGER NOT NULL PRIMARY KEY", version: "binding_version INTEGER NOT NULL CHECK (binding_version = 1)"},
		{name: "mysql", dialect: MySQL, resource: "resource_id BIGINT NOT NULL PRIMARY KEY", version: "binding_version BIGINT NOT NULL"},
	} {
		t.Run(test.name, func(t *testing.T) {
			statements, err := migration.Statements(test.dialect)
			if err != nil {
				t.Fatal(err)
			}
			ddl := createTableStatement(t, statements, "m2_resource_projection_versions")
			for _, required := range []string{test.resource, test.version, "REFERENCES m2_resources(id) ON DELETE CASCADE"} {
				if !strings.Contains(ddl, required) {
					t.Errorf("v5 %s DDL does not contain %q:\n%s", test.dialect, required, ddl)
				}
			}
		})
	}
}

func TestMigrationV6ContainsHTTPListenerControlContract(t *testing.T) {
	migration := Catalog()[5]
	for _, test := range []struct {
		name     string
		dialect  Dialect
		required []string
	}{
		{
			name:    "sqlite",
			dialect: SQLite,
			required: []string{
				"id INTEGER NOT NULL PRIMARY KEY CHECK (typeof(id) = 'integer' AND id = 1)",
				"contract_version INTEGER NOT NULL CHECK (typeof(contract_version) = 'integer' AND contract_version = 1)",
				"operator_binding BLOB NOT NULL CHECK (typeof(operator_binding) = 'blob' AND length(operator_binding) = 32)",
				"desired_state TEXT NOT NULL COLLATE BINARY CHECK (typeof(desired_state) = 'text' AND desired_state IN ('enabled', 'disabled'))",
				"state_version INTEGER NOT NULL CHECK (typeof(state_version) = 'integer' AND state_version > 0)",
				"projection_binding BLOB NOT NULL CHECK (typeof(projection_binding) = 'blob' AND length(projection_binding) = 32)",
				"updated_at INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer' AND updated_at > 0)",
			},
		},
		{
			name:    "mysql",
			dialect: MySQL,
			required: []string{
				"id ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY DEFAULT '1'",
				"contract_version ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '1'",
				"operator_binding VARBINARY(32) NOT NULL",
				"desired_state ENUM('enabled', 'disabled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL",
				"state_version BIGINT NOT NULL",
				"projection_binding VARBINARY(32) NOT NULL",
				"updated_at BIGINT NOT NULL",
				"CONSTRAINT m1_http_listener_control_operator_binding_ck CHECK (OCTET_LENGTH(operator_binding) = 32)",
				"CONSTRAINT m1_http_listener_control_state_version_ck CHECK (state_version > 0)",
				"CONSTRAINT m1_http_listener_control_projection_binding_ck CHECK (OCTET_LENGTH(projection_binding) = 32)",
				"CONSTRAINT m1_http_listener_control_updated_at_ck CHECK (updated_at > 0)",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			statements, err := migration.Statements(test.dialect)
			if err != nil {
				t.Fatal(err)
			}
			ddl := createTableStatement(t, statements, "m1_http_listener_control")
			for _, required := range test.required {
				if !strings.Contains(ddl, required) {
					t.Errorf("v6 %s DDL does not contain %q:\n%s", test.dialect, required, ddl)
				}
			}
			if strings.Contains(strings.ToUpper(ddl), "FOREIGN KEY") {
				t.Fatalf("v6 %s DDL contains a foreign key:\n%s", test.dialect, ddl)
			}
		})
	}
}

func TestMigrationV6PreservesCompletedResourceAuthorityTransition(t *testing.T) {
	db := openSQLite(t)
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	called := false
	err := ApplyResourceAuthorityTransition(context.Background(), db, SQLite, func(context.Context, *sql.Tx, bool) (string, error) {
		called = true
		return "", nil
	})
	if !errors.Is(err, ErrResourceAuthorityTransitionComplete) {
		t.Fatalf("ApplyResourceAuthorityTransition(v6) error = %v; want ErrResourceAuthorityTransitionComplete", err)
	}
	if called {
		t.Fatal("completed v6 transition invoked the authority operation")
	}
}

func TestSQLiteHTTPListenerControlChecksRejectInvalidRows(t *testing.T) {
	valid := []interface{}{int64(1), int64(1), bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}
	for _, test := range []struct {
		name  string
		index int
		value interface{}
	}{
		{name: "id", index: 0, value: int64(2)},
		{name: "contract version", index: 1, value: int64(2)},
		{name: "operator binding type", index: 2, value: strings.Repeat("a", 32)},
		{name: "operator binding length", index: 2, value: bytes.Repeat([]byte{0x11}, 31)},
		{name: "desired state", index: 3, value: "pending"},
		{name: "state version", index: 4, value: int64(0)},
		{name: "projection binding type", index: 5, value: strings.Repeat("b", 32)},
		{name: "projection binding length", index: 5, value: bytes.Repeat([]byte{0x22}, 31)},
		{name: "updated at", index: 6, value: int64(0)},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			applySQLiteCatalogPrefix(t, db, 6)
			values := append([]interface{}(nil), valid...)
			values[test.index] = test.value
			if _, err := db.Exec(`INSERT INTO m1_http_listener_control (id, contract_version, operator_binding, desired_state, state_version, projection_binding, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, values...); err == nil {
				t.Fatal("v6 SQLite DDL accepted a row outside the listener control contract")
			}
		})
	}
}

func TestSQLiteHTTPListenerControlDDLAndDomainTamperFailClosed(t *testing.T) {
	t.Run("DDL", func(t *testing.T) {
		db := openSQLite(t)
		applySQLiteCatalogPrefix(t, db, 6)
		rebuildSQLiteTable(t, db, "m1_http_listener_control", `CREATE TABLE m1_http_listener_control (
    id INTEGER NOT NULL PRIMARY KEY,
    contract_version INTEGER NOT NULL,
    operator_binding BLOB NOT NULL,
    desired_state TEXT NOT NULL COLLATE BINARY,
    state_version INTEGER NOT NULL,
    projection_binding BLOB NOT NULL,
    updated_at INTEGER NOT NULL
)`)
		if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 6); !errors.Is(err, ErrSchemaDrift) {
			t.Fatalf("VerifyCatalogPrefixSchema(weakened v6 DDL) error = %v; want ErrSchemaDrift", err)
		}
	})

	for _, test := range []struct {
		name   string
		values []interface{}
	}{
		{name: "fixed id", values: []interface{}{int64(2), int64(1), bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "fixed contract version", values: []interface{}{int64(1), int64(2), bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "operator binding", values: []interface{}{int64(1), int64(1), bytes.Repeat([]byte{0x11}, 31), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "desired state", values: []interface{}{int64(1), int64(1), bytes.Repeat([]byte{0x11}, 32), "pending", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "state version", values: []interface{}{int64(1), int64(1), bytes.Repeat([]byte{0x11}, 32), "disabled", int64(0), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "projection binding", values: []interface{}{int64(1), int64(1), bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 31), int64(1)}},
		{name: "updated at", values: []interface{}{int64(1), int64(1), bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(0)}},
	} {
		t.Run("domain "+test.name, func(t *testing.T) {
			db := openSQLite(t)
			applySQLiteCatalogPrefix(t, db, 6)
			if _, err := db.Exec(`PRAGMA ignore_check_constraints = ON`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO m1_http_listener_control (id, contract_version, operator_binding, desired_state, state_version, projection_binding, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, test.values...); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`PRAGMA ignore_check_constraints = OFF`); err != nil {
				t.Fatal(err)
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 6); !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("VerifyCatalogPrefixSchema(v6 domain tamper) error = %v; want ErrSchemaDrift", err)
			}
		})
	}
}

func TestMySQL57HTTPListenerControlDomainRejectsTamperWithoutChecks(t *testing.T) {
	for _, test := range []struct {
		name   string
		values []interface{}
	}{
		{name: "valid", values: []interface{}{"1", "1", bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "fixed id", values: []interface{}{"2", "1", bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "fixed contract version", values: []interface{}{"1", "2", bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "operator binding", values: []interface{}{"1", "1", bytes.Repeat([]byte{0x11}, 31), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "desired state", values: []interface{}{"1", "1", bytes.Repeat([]byte{0x11}, 32), "pending", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "state version", values: []interface{}{"1", "1", bytes.Repeat([]byte{0x11}, 32), "disabled", int64(0), bytes.Repeat([]byte{0x22}, 32), int64(1)}},
		{name: "projection binding", values: []interface{}{"1", "1", bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 31), int64(1)}},
		{name: "updated at", values: []interface{}{"1", "1", bytes.Repeat([]byte{0x11}, 32), "enabled", int64(1), bytes.Repeat([]byte{0x22}, 32), int64(0)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			if _, err := db.Exec(`CREATE TABLE m1_http_listener_control (id TEXT, contract_version TEXT, operator_binding BLOB, desired_state TEXT, state_version INTEGER, projection_binding BLOB, updated_at INTEGER)`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO m1_http_listener_control VALUES (?, ?, ?, ?, ?, ?, ?)`, test.values...); err != nil {
				t.Fatal(err)
			}
			err := verifyHTTPListenerControlDomain(context.Background(), db, MySQL)
			if test.name == "valid" && err != nil {
				t.Fatalf("MySQL 5.7 domain query rejected valid row: %v", err)
			}
			if test.name != "valid" && !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("MySQL 5.7 domain query error = %v; want ErrSchemaDrift", err)
			}
		})
	}
}

func TestVerifySQLiteCatalogPrefixes(t *testing.T) {
	for applied := 1; applied <= len(Catalog()); applied++ {
		t.Run(fmt.Sprintf("v%d", applied), func(t *testing.T) {
			db := openSQLite(t)
			applySQLiteCatalogPrefix(t, db, applied)
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, applied); err != nil {
				t.Fatalf("VerifyCatalogPrefixSchema(v%d) error = %v", applied, err)
			}
		})
	}
}

func TestVerifySQLiteCatalogPrefixRejectsStructuralDrift(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate []string
	}{
		{name: "missing index", mutate: []string{`DROP INDEX m1_sessions_expiry_idx`}},
		{name: "renamed index", mutate: []string{`DROP INDEX m1_sessions_expiry_idx`, `CREATE INDEX renamed_expiry_idx ON m1_sessions(idle_expires_at, absolute_expires_at)`}},
		{name: "descending index", mutate: []string{`DROP INDEX m1_sessions_expiry_idx`, `CREATE INDEX m1_sessions_expiry_idx ON m1_sessions(idle_expires_at DESC, absolute_expires_at)`}},
		{name: "unexpected trigger", mutate: []string{`CREATE TRIGGER drift_trigger AFTER INSERT ON m1_users BEGIN UPDATE m1_install_state SET updated_at = updated_at; END`}},
		{name: "unexpected table", mutate: []string{`CREATE TABLE drift_state (id INTEGER PRIMARY KEY)`}},
		{name: "unexpected view", mutate: []string{`CREATE VIEW drift_users AS SELECT id FROM m1_users`}},
		{name: "missing lock row", mutate: []string{`DELETE FROM schema_migration_lock`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			applySQLiteCatalogPrefix(t, db, 1)
			for _, statement := range test.mutate {
				if _, err := db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 1); !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("VerifyCatalogPrefixSchema() error = %v; want ErrSchemaDrift", err)
			}
		})
	}
}

func TestSQLiteV3DomainDriftDoesNotAdvanceMigration(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 3)
	if _, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, status, created_at, updated_at, artifact_expected) VALUES (X'01', 'drift.bin', 'drift-storage', 'drift-artifact', 'application/octet-stream', 1, 1, 'staged', 1, 1, 0)`); err != nil {
		t.Fatal(err)
	}

	if err := Apply(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("Apply(v3 data drift) error = %v; want ErrSchemaDrift", err)
	}
	var migrations int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if migrations != 3 || tableExists(t, db, "m2_resources") || tableExists(t, db, "m2_resource_shares") {
		t.Fatalf("v3 drift advanced migration: rows=%d resources=%t shares=%t", migrations, tableExists(t, db, "m2_resources"), tableExists(t, db, "m2_resource_shares"))
	}
	var artifactExpected int
	if err := db.QueryRow(`SELECT artifact_expected FROM m1_upload_intakes WHERE storage_key = 'drift-storage'`).Scan(&artifactExpected); err != nil {
		t.Fatal(err)
	}
	if artifactExpected != 0 {
		t.Fatalf("artifact_expected = %d, want unchanged 0", artifactExpected)
	}
}

func applySQLiteCatalogPrefix(t *testing.T, db *sql.DB, applied int) {
	t.Helper()
	if _, err := db.Exec(sqliteLedgerSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(sqliteLockSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migration_lock (id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	for _, migration := range Catalog()[:applied] {
		statements, err := migration.Statements(SQLite)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatal(err)
			}
		}
		checksum, err := migration.Checksum(SQLite)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 0, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSQLiteResourceMigrationAndConstraints(t *testing.T) {
	db := openSQLite(t)
	ctx := context.Background()
	if _, err := db.Exec(sqliteLockSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migration_lock (id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(sqliteLedgerSQL); err != nil {
		t.Fatal(err)
	}
	for _, migration := range Catalog()[:3] {
		statements, err := migration.Statements(SQLite)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatal(err)
			}
		}
		checksum, err := migration.Checksum(SQLite)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 0, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
			t.Fatal(err)
		}
	}
	if tableExists(t, db, "m2_resources") || tableExists(t, db, "m2_resource_shares") {
		t.Fatal("M2 tables exist before migration v4")
	}
	plan, err := Plan(ctx, db, SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 3 || plan[0].Version != 4 || plan[0].Name != "m2_resources_and_shares" || plan[1].Version != 5 || plan[2].Version != 6 {
		t.Fatalf("upgrade plan = %+v, want versions 4 through 6", plan)
	}
	if err := Apply(ctx, db, SQLite); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(ctx, db, SQLite); err != nil {
		t.Fatalf("VerifyLiveSchema() error = %v", err)
	}

	userResult, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('resource-owner', X'01', 0, 'user', 'active', 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := userResult.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	intakeResult, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, status, created_at, updated_at, artifact_expected) VALUES (X'01', ?, 'resource.txt', 'resource-storage', 'resource-artifact', 'text/plain', 1, 1, 'staged', 1, 1, 1)`, userID)
	if err != nil {
		t.Fatal(err)
	}
	intakeID, err := intakeResult.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, 2, 2)`, intakeID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m2_resource_projection_versions (resource_id, binding_version) VALUES (?, 1)`, intakeID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE m2_resource_projection_versions SET binding_version = 2 WHERE resource_id = ?`, intakeID); err == nil {
		t.Fatal("schema accepted unsupported Resource projection binding version")
	}
	if _, err := db.Exec(`UPDATE m2_resources SET status = 'deleted' WHERE id = ?`, intakeID); err == nil {
		t.Fatal("schema accepted deleted resource without deleted_at")
	}
	if _, err := db.Exec(`UPDATE m2_resources SET status = 'deleted', deleted_at = 3, updated_at = 3 WHERE id = ?`, intakeID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE m2_resources SET status = 'active' WHERE id = ?`, intakeID); err == nil {
		t.Fatal("schema accepted active resource with deleted_at")
	}
	if _, err := db.Exec(`UPDATE m2_resources SET status = 'active', deleted_at = NULL, updated_at = 4 WHERE id = ?`, intakeID); err != nil {
		t.Fatal(err)
	}

	tokenHMAC := make([]byte, 32)
	for index := range tokenHMAC {
		tokenHMAC[index] = byte(index + 1)
	}
	if _, err := db.Exec(`INSERT INTO m2_resource_shares (resource_id, creator_user_id, token_hmac, key_id, expires_at, revoked_at, created_at, updated_at) VALUES (?, ?, ?, 'share-key_1', NULL, NULL, 5, 5)`, intakeID, userID, tokenHMAC); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		hmac  interface{}
		keyID string
	}{
		{name: "short HMAC", hmac: make([]byte, 31), keyID: "key"},
		{name: "text HMAC", hmac: strings.Repeat("a", 32), keyID: "key"},
		{name: "empty key ID", hmac: append([]byte{1}, make([]byte, 31)...), keyID: ""},
		{name: "long key ID", hmac: append([]byte{2}, make([]byte, 31)...), keyID: strings.Repeat("a", 65)},
		{name: "non-ASCII key ID", hmac: append([]byte{3}, make([]byte, 31)...), keyID: "key-\u00e9"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := db.Exec(`INSERT INTO m2_resource_shares (resource_id, creator_user_id, token_hmac, key_id, created_at, updated_at) VALUES (?, ?, ?, ?, 6, 6)`, intakeID, userID, test.hmac, test.keyID); err == nil {
				t.Fatal("schema accepted invalid share credential metadata")
			}
		})
	}
	if _, err := db.Exec(`INSERT INTO m2_resource_shares (resource_id, creator_user_id, token_hmac, key_id, created_at, updated_at) VALUES (?, ?, ?, 'different-key', 6, 6)`, intakeID, userID, tokenHMAC); err == nil {
		t.Fatal("schema accepted duplicate token_hmac")
	}
	if _, err := db.Exec(`DELETE FROM m1_upload_intakes WHERE id = ?`, intakeID); err == nil {
		t.Fatal("resource intake foreign key did not restrict deletion")
	}
	if _, err := db.Exec(`DELETE FROM m1_users WHERE id = ?`, userID); err == nil {
		t.Fatal("resource owner/creator foreign keys did not restrict deletion")
	}
	if _, err := db.Exec(`DELETE FROM m2_resources WHERE id = ?`, intakeID); err != nil {
		t.Fatal(err)
	}
	var shares int
	if err := db.QueryRow(`SELECT COUNT(*) FROM m2_resource_shares WHERE resource_id = ?`, intakeID).Scan(&shares); err != nil || shares != 0 {
		t.Fatalf("shares after resource deletion = %d, %v; want 0", shares, err)
	}
}

func TestMigrationV4ContainsSeparateDialectDDL(t *testing.T) {
	migration := Catalog()[3]
	sqliteStatements, err := migration.Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	mysqlStatements, err := migration.Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name       string
		statements []string
		resourceID string
		tokenHMAC  string
		keyID      string
	}{
		{name: "sqlite", statements: sqliteStatements, resourceID: "id INTEGER NOT NULL PRIMARY KEY", tokenHMAC: "token_hmac BLOB NOT NULL UNIQUE CHECK", keyID: "key_id TEXT NOT NULL COLLATE BINARY CHECK"},
		{name: "mysql", statements: mysqlStatements, resourceID: "id BIGINT NOT NULL PRIMARY KEY", tokenHMAC: "token_hmac BINARY(32) NOT NULL", keyID: "key_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL"},
	} {
		t.Run(test.name, func(t *testing.T) {
			resources := createTableStatement(t, test.statements, "m2_resources")
			shares := createTableStatement(t, test.statements, "m2_resource_shares")
			for _, required := range []string{test.resourceID, "owner_id", "status", "deleted_at", "created_at", "updated_at"} {
				if !strings.Contains(resources, required) {
					t.Errorf("m2_resources does not contain %q:\n%s", required, resources)
				}
			}
			for _, required := range []string{test.tokenHMAC, test.keyID, "resource_id", "creator_user_id", "expires_at", "revoked_at", "created_at", "updated_at"} {
				if !strings.Contains(shares, required) {
					t.Errorf("m2_resource_shares does not contain %q:\n%s", required, shares)
				}
			}
		})
	}
}

func TestSQLiteTokenExpiryMigrationRevokesIndefiniteTokens(t *testing.T) {
	db := openSQLite(t)
	ctx := context.Background()
	if _, err := db.Exec(sqliteLockSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migration_lock (id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(sqliteLedgerSQL); err != nil {
		t.Fatal(err)
	}
	v1 := Catalog()[0]
	statements, err := v1.Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	checksum, err := v1.Checksum(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (1, ?, ?, 0, 1)`, v1.Name(), checksum); err != nil {
		t.Fatal(err)
	}
	result, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('migration-user', X'01', 0, 'user', 'active', 1, 10, 10)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m1_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, created_at) VALUES (X'01', X'02', 'key', ?, 1, 'finite', 'upload', 100, 10), (X'03', X'04', 'key', ?, 1, 'indefinite', 'upload', NULL, 20)`, userID, userID); err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(ctx, db, SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 5 || plan[0].Version != 2 || plan[1].Version != 3 || plan[2].Version != 4 || plan[3].Version != 5 || plan[4].Version != 6 {
		t.Fatalf("upgrade plan = %+v, want versions 2 through 6", plan)
	}
	if err := Apply(ctx, db, SQLite); err != nil {
		t.Fatal(err)
	}
	var finiteExpiry int64
	var finiteRevoked sql.NullInt64
	if err := db.QueryRow(`SELECT expires_at, revoked_at FROM m1_api_tokens WHERE name = 'finite'`).Scan(&finiteExpiry, &finiteRevoked); err != nil {
		t.Fatal(err)
	}
	if finiteExpiry != 100 || finiteRevoked.Valid {
		t.Fatalf("finite token changed: expiry=%d revoked=%v", finiteExpiry, finiteRevoked.Valid)
	}
	var indefiniteExpiry, indefiniteRevoked int64
	if err := db.QueryRow(`SELECT expires_at, revoked_at FROM m1_api_tokens WHERE name = 'indefinite'`).Scan(&indefiniteExpiry, &indefiniteRevoked); err != nil {
		t.Fatal(err)
	}
	if indefiniteExpiry != 20 || indefiniteRevoked != 20 {
		t.Fatalf("indefinite token expiry/revocation = %d/%d, want 20/20", indefiniteExpiry, indefiniteRevoked)
	}
	rows, err := db.Query(`PRAGMA table_info(m1_api_tokens)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	foundNotNull := false
	for rows.Next() {
		var cid, notNull, primary int
		var name, dataType string
		var defaultValue interface{}
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primary); err != nil {
			t.Fatal(err)
		}
		if name == "expires_at" {
			foundNotNull = notNull == 1
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !foundNotNull {
		t.Fatal("m1_api_tokens.expires_at remained nullable")
	}
}

func TestSQLiteArtifactExpectationMigrationBackfillsActiveRows(t *testing.T) {
	db := openSQLite(t)
	ctx := context.Background()
	if _, err := db.Exec(sqliteLockSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migration_lock (id) VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(sqliteLedgerSQL); err != nil {
		t.Fatal(err)
	}
	for _, migration := range Catalog()[:2] {
		statements, err := migration.Statements(SQLite)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range statements {
			if _, err := db.Exec(statement); err != nil {
				t.Fatal(err)
			}
		}
		checksum, err := migration.Checksum(SQLite)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 0, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
			t.Fatal(err)
		}
	}
	for index, status := range []string{"reserved", "staged", "failed"} {
		key := fmt.Sprintf("%064x", index+1)
		artifact := fmt.Sprintf("%064x", index+11)
		if _, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, status, created_at, updated_at) VALUES (?, 'migration.txt', ?, ?, 'text/plain', 1, 0, ?, 1, 1)`, []byte{byte(index + 1)}, key, artifact, status); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := Plan(ctx, db, SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 4 || plan[0].Version != 3 || plan[1].Version != 4 || plan[2].Version != 5 || plan[3].Version != 6 {
		t.Fatalf("upgrade plan = %+v, want versions 3 through 6", plan)
	}
	if err := Apply(ctx, db, SQLite); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		status string
		want   int64
	}{{"reserved", 1}, {"staged", 1}, {"failed", 0}} {
		var actual int64
		if err := db.QueryRow(`SELECT artifact_expected FROM m1_upload_intakes WHERE status = ?`, test.status).Scan(&actual); err != nil {
			t.Fatal(err)
		}
		if actual != test.want {
			t.Fatalf("%s artifact_expected = %d, want %d", test.status, actual, test.want)
		}
	}
	var identities int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL`).Scan(&identities); err != nil || identities != 0 {
		t.Fatalf("backfilled artifact identities = %d, %v; want 0", identities, err)
	}
	if _, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, status, created_at, updated_at) VALUES (X'09', 'default.txt', ?, ?, 'text/plain', 1, 0, 'failed', 1, 1)`, strings.Repeat("9", 64), strings.Repeat("8", 64)); err != nil {
		t.Fatal(err)
	}
	var defaultValue int64
	if err := db.QueryRow(`SELECT artifact_expected FROM m1_upload_intakes WHERE original_filename = 'default.txt'`).Scan(&defaultValue); err != nil || defaultValue != 0 {
		t.Fatalf("default artifact_expected = %d, %v; want 0", defaultValue, err)
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET artifact_expected = 2 WHERE original_filename = 'default.txt'`); err == nil {
		t.Fatal("schema accepted artifact_expected outside 0/1")
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET artifact_expected = NULL WHERE original_filename = 'default.txt'`); err == nil {
		t.Fatal("schema accepted NULL artifact_expected")
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET artifact_identity = ? WHERE original_filename = 'default.txt'`, strings.Repeat("a", 48)); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(ctx, db, SQLite); err != nil {
		t.Fatalf("VerifyLiveSchema(terminal retained identity) error = %v", err)
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET artifact_expected = 0, artifact_identity = NULL WHERE original_filename = 'default.txt'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET artifact_expected = 0, artifact_identity = ? WHERE status = 'reserved'`, strings.Repeat("a", 48)); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(ctx, db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("VerifyLiveSchema(identity without expectation) error = %v; want ErrSchemaDrift", err)
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET artifact_expected = 1, artifact_identity = NULL WHERE status = 'reserved'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET artifact_identity = 'ABC' WHERE status = 'reserved'`); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(ctx, db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("VerifyLiveSchema(malformed identity) error = %v; want ErrSchemaDrift", err)
	}
	if _, err := db.Exec(`UPDATE m1_upload_intakes SET artifact_identity = NULL WHERE status = 'reserved'`); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(ctx, db, SQLite); err != nil {
		t.Fatalf("VerifyLiveSchema() error = %v", err)
	}
}

func TestCatalogContainsSeparateDialectDDL(t *testing.T) {
	requiredTables := []string{
		"m1_install_state",
		"m1_users",
		"m1_sessions",
		"m1_api_tokens",
		"m1_audit_head",
		"m1_audit_events",
		"m1_upload_intakes",
		"m1_quota_reservations",
	}

	migration := Catalog()[0]
	sqliteStatements, err := migration.Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	mysqlStatements, err := migration.Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	sqliteDDL := strings.Join(sqliteStatements, "\n")
	mysqlDDL := strings.Join(mysqlStatements, "\n")
	for _, table := range requiredTables {
		if !strings.Contains(sqliteDDL, "CREATE TABLE "+table) {
			t.Errorf("SQLite catalog does not create %s", table)
		}
		if !strings.Contains(mysqlDDL, "CREATE TABLE "+table) {
			t.Errorf("MySQL catalog does not create %s", table)
		}
	}
	if !strings.Contains(sqliteDDL, "AUTOINCREMENT") {
		t.Error("SQLite catalog does not use SQLite identity syntax")
	}
	if !strings.Contains(mysqlDDL, "AUTO_INCREMENT") || !strings.Contains(mysqlDDL, "ENGINE=InnoDB") {
		t.Error("MySQL catalog does not use MySQL identity and engine syntax")
	}
	if strings.Contains(sqliteDDL, "ENGINE=InnoDB") || strings.Contains(mysqlDDL, "AUTOINCREMENT") {
		t.Error("dialect-specific syntax leaked into the other catalog")
	}
	for _, statement := range append([]string{mysqlLedgerSQL}, mysqlStatements...) {
		if strings.HasPrefix(statement, "CREATE TABLE ") || strings.HasPrefix(statement, "CREATE TABLE IF NOT EXISTS ") {
			if !strings.Contains(statement, "ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin") {
				t.Errorf("MySQL table does not pin its physical layout:\n%s", statement)
			}
		}
	}
}

func TestCatalogSecurityInvariants(t *testing.T) {
	migration := Catalog()[0]
	sqliteStatements, err := migration.Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	mysqlStatements, err := migration.Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		statements []string
		tokenAuth  string
		anchorHMAC string
	}{
		{name: "sqlite", statements: sqliteStatements, tokenAuth: "auth_version INTEGER NOT NULL", anchorHMAC: "anchor_hmac BLOB NOT NULL"},
		{name: "mysql", statements: mysqlStatements, tokenAuth: "auth_version BIGINT NOT NULL", anchorHMAC: "anchor_hmac VARBINARY(64) NOT NULL"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tokenDDL := createTableStatement(t, test.statements, "m1_api_tokens")
			if !strings.Contains(tokenDDL, test.tokenAuth) {
				t.Fatalf("m1_api_tokens does not contain %q:\n%s", test.tokenAuth, tokenDDL)
			}
			headDDL := createTableStatement(t, test.statements, "m1_audit_head")
			if !strings.Contains(headDDL, test.anchorHMAC) {
				t.Fatalf("m1_audit_head does not contain %q:\n%s", test.anchorHMAC, headDDL)
			}
			eventDDL := createTableStatement(t, test.statements, "m1_audit_events")
			if !strings.Contains(eventDDL, "actor_user_id") {
				t.Fatalf("m1_audit_events lacks actor_user_id:\n%s", eventDDL)
			}
			if strings.Contains(strings.ToUpper(eventDDL), "FOREIGN KEY (ACTOR_USER_ID)") ||
				strings.Contains(strings.ToUpper(eventDDL), "ON DELETE") {
				t.Fatalf("audit actor is not an immutable historical scalar:\n%s", eventDDL)
			}
		})
	}
}

func TestUnsupportedDialect(t *testing.T) {
	db := openSQLite(t)
	if _, err := Catalog()[0].Statements(Dialect("postgres")); !errors.Is(err, ErrUnsupportedDialect) {
		t.Fatalf("Statements error = %v, want ErrUnsupportedDialect", err)
	}
	if _, err := Plan(context.Background(), db, Dialect("postgres")); !errors.Is(err, ErrUnsupportedDialect) {
		t.Fatalf("Plan error = %v, want ErrUnsupportedDialect", err)
	}
	if err := Apply(context.Background(), db, Dialect("postgres")); !errors.Is(err, ErrUnsupportedDialect) {
		t.Fatalf("Apply error = %v, want ErrUnsupportedDialect", err)
	}
}

func TestDryRunDoesNotMutate(t *testing.T) {
	db := openSQLite(t)

	plan, err := DryRun(context.Background(), db, SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != len(Catalog()) {
		t.Fatalf("plan length = %d, want %d", len(plan), len(Catalog()))
	}
	if got := tableCount(t, db); got != 0 {
		t.Fatalf("dry run created %d tables, want 0", got)
	}

	plan[0].Statements[0] = "SELECT mutation"
	fresh, err := Plan(context.Background(), db, SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(fresh[0].Statements[0], "SELECT mutation") {
		t.Fatal("mutating a plan changed a later plan")
	}
}

func TestVerifyDatabaseSettingsSQLite(t *testing.T) {
	t.Run("foreign keys absent", func(t *testing.T) {
		db := openSQLiteWithDSN(t, 1, false)
		err := VerifyDatabaseSettings(context.Background(), db, SQLite)
		if !errors.Is(err, ErrDatabaseSettings) {
			t.Fatalf("VerifyDatabaseSettings error = %v, want ErrDatabaseSettings", err)
		}
		var settingsErr *DatabaseSettingsError
		if !errors.As(err, &settingsErr) {
			t.Fatalf("error type = %T, want *DatabaseSettingsError", err)
		}
		if settingsErr.Setting != "PRAGMA foreign_keys" || settingsErr.Expected != "1" || settingsErr.Actual != "0" {
			t.Fatalf("unexpected settings error: %+v", settingsErr)
		}

		if err := Apply(context.Background(), db, SQLite); !errors.Is(err, ErrDatabaseSettings) {
			t.Fatalf("Apply error = %v, want ErrDatabaseSettings", err)
		}
		if got := tableCount(t, db); got != 0 {
			t.Fatalf("failed preflight created %d tables, want 0", got)
		}
	})

	t.Run("foreign keys present", func(t *testing.T) {
		db := openSQLiteWithConnections(t, 1)
		if err := VerifyDatabaseSettings(context.Background(), db, SQLite); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("every reserved connection", func(t *testing.T) {
		db := openSQLiteWithConnections(t, 4)
		ctx := context.Background()
		connections := make([]*sql.Conn, 0, 4)
		for i := 0; i < 4; i++ {
			conn, err := db.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			connections = append(connections, conn)
		}
		defer func() {
			for _, conn := range connections {
				_ = conn.Close()
			}
		}()
		for i, conn := range connections {
			if err := verifyDatabaseSettingsConn(ctx, conn, SQLite); err != nil {
				t.Fatalf("connection %d: %v", i, err)
			}
		}
	})
}

func TestApplyAndReentry(t *testing.T) {
	db := openSQLite(t)
	ctx := context.Background()

	if err := Apply(ctx, db, SQLite); err != nil {
		t.Fatal(err)
	}
	assertCatalogTables(t, db)

	var name, checksum string
	var dirty, appliedAt int64
	if err := db.QueryRow(`SELECT name, checksum, dirty, applied_at FROM schema_migrations WHERE version = 1`).Scan(&name, &checksum, &dirty, &appliedAt); err != nil {
		t.Fatal(err)
	}
	expectedChecksum, _ := Catalog()[0].Checksum(SQLite)
	if name != Catalog()[0].Name() || checksum != expectedChecksum || dirty != 0 || appliedAt <= 0 {
		t.Fatalf("bad ledger row: name=%q checksum=%q dirty=%d applied_at=%d", name, checksum, dirty, appliedAt)
	}

	if err := Apply(ctx, db, SQLite); err != nil {
		t.Fatalf("repeat Apply: %v", err)
	}
	var count, secondAppliedAt int64
	if err := db.QueryRow(`SELECT COUNT(*), MAX(applied_at) FROM schema_migrations`).Scan(&count, &secondAppliedAt); err != nil {
		t.Fatal(err)
	}
	if count != int64(len(Catalog())) || secondAppliedAt < appliedAt {
		t.Fatalf("repeat Apply mutated ledger: count=%d applied_at=%d, want count=%d and applied_at >= %d", count, secondAppliedAt, len(Catalog()), appliedAt)
	}
	plan, err := Plan(ctx, db, SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 0 {
		t.Fatalf("plan after Apply has %d migrations, want 0", len(plan))
	}
}

func TestDeletingUserDoesNotAlterAuditActor(t *testing.T) {
	db := openSQLite(t)
	ctx := context.Background()
	if err := Apply(ctx, db, SQLite); err != nil {
		t.Fatal(err)
	}

	result, err := db.Exec(`INSERT INTO m1_users
        (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at)
        VALUES ('historical-actor', X'01', 0, 'admin', 'active', 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m1_audit_events
        (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason,
         request_id, source_channel, before_json, after_json, previous_hash, event_hash)
        VALUES (1, ?, 'session', 'user', 'subject', 'delete', 'success', NULL,
                'request-1', 'browser', NULL, NULL, X'00', X'01')`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM m1_users WHERE id = ?`, userID); err != nil {
		t.Fatal(err)
	}

	var actorUserID int64
	if err := db.QueryRow(`SELECT actor_user_id FROM m1_audit_events WHERE event_id = 1`).Scan(&actorUserID); err != nil {
		t.Fatal(err)
	}
	if actorUserID != userID {
		t.Fatalf("audit actor_user_id = %d after user deletion, want immutable historical value %d", actorUserID, userID)
	}
	var actorForeignKeys int
	rows, err := db.Query(`PRAGMA foreign_key_list(m1_audit_events)`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		actorForeignKeys++
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if actorForeignKeys != 0 {
		t.Fatalf("m1_audit_events foreign keys = %d, want 0", actorForeignKeys)
	}
}

func TestConcurrentApplyIsSerialized(t *testing.T) {
	db := openSQLiteWithConnections(t, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	const callers = 4
	start := make(chan struct{})
	errs := make(chan error, callers)
	var ready sync.WaitGroup
	ready.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			ready.Done()
			<-start
			errs <- Apply(ctx, db, SQLite)
		}()
	}
	ready.Wait()
	close(start)
	for i := 0; i < callers; i++ {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent Apply: %v", err)
		}
	}

	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != len(Catalog()) {
		t.Fatalf("ledger rows = %d, want %d", rows, len(Catalog()))
	}
}

func TestCompareForeignKeysRejectsUpdateRuleDrift(t *testing.T) {
	matching := append([]foreignKeySpec(nil), requiredForeignKeys...)
	if err := compareForeignKeys(matching); err != nil {
		t.Fatalf("compareForeignKeys() matching error = %v", err)
	}
	matching[0].onUpdate = "CASCADE"
	if err := compareForeignKeys(matching); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("compareForeignKeys() drift error = %v, want ErrSchemaDrift", err)
	}
	duplicate := append([]foreignKeySpec(nil), requiredForeignKeys...)
	duplicate[1] = duplicate[0]
	if err := compareForeignKeys(duplicate); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("compareForeignKeys() duplicate error = %v, want ErrSchemaDrift", err)
	}
}

func TestChecksumMismatchFailsClosed(t *testing.T) {
	db := openSQLite(t)
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE schema_migrations SET checksum = 'changed' WHERE version = 1`); err != nil {
		t.Fatal(err)
	}

	if _, err := Plan(context.Background(), db, SQLite); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("Plan error = %v, want ErrChecksumMismatch", err)
	}
	if err := Apply(context.Background(), db, SQLite); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("Apply error = %v, want ErrChecksumMismatch", err)
	}
}

func TestDirtyMigrationFailsClosed(t *testing.T) {
	db := openSQLite(t)
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE schema_migrations SET dirty = 1 WHERE version = 1`); err != nil {
		t.Fatal(err)
	}

	if _, err := DryRun(context.Background(), db, SQLite); !errors.Is(err, ErrDirtyMigration) {
		t.Fatalf("DryRun error = %v, want ErrDirtyMigration", err)
	}
	if err := Apply(context.Background(), db, SQLite); !errors.Is(err, ErrDirtyMigration) {
		t.Fatalf("Apply error = %v, want ErrDirtyMigration", err)
	}
	var dirtyErr *DirtyMigrationError
	_, err := Plan(context.Background(), db, SQLite)
	if !errors.As(err, &dirtyErr) {
		t.Fatalf("Plan error type = %T, want *DirtyMigrationError", err)
	}
	if dirtyErr.Repair.Dialect != SQLite || dirtyErr.Repair.Version != 1 || dirtyErr.Repair.ExpectedChecksum == "" || dirtyErr.Repair.ManualForwardFix == "" {
		t.Fatalf("incomplete manual repair plan: %+v", dirtyErr.Repair)
	}
}

func TestMySQLDirtyRecoveryPlanIsFailClosed(t *testing.T) {
	migration := Catalog()[0]
	checksum, err := migration.Checksum(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	rows := []ledgerRow{{
		version: migration.Version(), name: migration.Name(), checksum: checksum, dirty: 1, appliedAt: 1,
	}}

	plan, err := pendingPlan(MySQL, rows)
	if plan != nil {
		t.Fatalf("dirty MySQL plan = %+v, want nil", plan)
	}
	if !errors.Is(err, ErrDirtyMigration) {
		t.Fatalf("error = %v, want ErrDirtyMigration", err)
	}
	var dirtyErr *DirtyMigrationError
	if !errors.As(err, &dirtyErr) {
		t.Fatalf("error type = %T, want *DirtyMigrationError", err)
	}
	want := RepairPlan{
		Dialect: MySQL, Version: migration.Version(), Name: migration.Name(), ExpectedChecksum: checksum,
	}
	if dirtyErr.Repair.Dialect != want.Dialect || dirtyErr.Repair.Version != want.Version ||
		dirtyErr.Repair.Name != want.Name || dirtyErr.Repair.ExpectedChecksum != want.ExpectedChecksum ||
		dirtyErr.Repair.ManualForwardFix == "" {
		t.Fatalf("repair plan = %+v, want identifiers/checksum from %+v and manual guidance", dirtyErr.Repair, want)
	}
}

func TestMySQLSettingsValidation(t *testing.T) {
	for _, test := range []struct {
		version string
		wantErr bool
	}{
		{version: "8.0.15", wantErr: false},
		{version: "8.0.0", wantErr: false},
		{version: "8.0.16", wantErr: false},
		{version: "8.0.16-commercial", wantErr: false},
		{version: "8.0.36", wantErr: false},
		{version: "8.1.0", wantErr: false},
		{version: "8.4.11", wantErr: false},
		{version: "9.1.0-commercial", wantErr: false},
		{version: "5.7.0", wantErr: true},
		{version: "5.7.8", wantErr: true},
		{version: "5.7.9", wantErr: false},
		{version: "5.7.44", wantErr: false},
		{version: "5.6.51", wantErr: true},
		{version: "10.0.0", wantErr: true},
		{version: "10.11.7-MariaDB", wantErr: true},
		{version: "8.0", wantErr: true},
		{version: "unknown", wantErr: true},
	} {
		err := verifyMySQLVersion(test.version)
		if (err != nil) != test.wantErr {
			t.Errorf("verifyMySQLVersion(%q) error = %v, wantErr %v", test.version, err, test.wantErr)
		}
	}
	profiles := []struct {
		version    string
		tier       MySQLSupportTier
		checks     bool
		wantNotice bool
	}{
		{version: "5.7.44", tier: MySQLTierLegacy, wantNotice: true},
		{version: "8.0.15", tier: MySQLTierSupported, wantNotice: true},
		{version: "8.0.16", tier: MySQLTierSupported, checks: true},
		{version: "8.4.11", tier: MySQLTierRecommended, checks: true},
		{version: "9.7.0", tier: MySQLTierInnovation, checks: true},
	}
	for _, test := range profiles {
		profile, err := parseMySQLCompatibility(test.version)
		if err != nil {
			t.Fatalf("parseMySQLCompatibility(%q): %v", test.version, err)
		}
		if profile.Tier != test.tier || profile.EnforcedCheckConstraint != test.checks || (profile.Notice() != "") != test.wantNotice {
			t.Errorf("parseMySQLCompatibility(%q) = %+v notice=%q", test.version, profile, profile.Notice())
		}
	}
	for _, test := range []struct {
		version, comment string
		wantErr          bool
	}{
		{version: "5.7.44", comment: "MySQL Community Server (GPL)"},
		{version: "8.4.11-commercial", comment: "MySQL Enterprise Server - Commercial"},
		{version: "8.0.36-28", comment: "Percona Server (GPL)", wantErr: true},
		{version: "5.7.25-TiDB-v7.5.0", comment: "TiDB Server", wantErr: true},
		{version: "5.7.mysql_aurora.2.12.0", comment: "MySQL Community Server (GPL)", wantErr: true},
		{version: "8.0.36", comment: "unknown compatible server", wantErr: true},
	} {
		_, err := ClassifyMySQLVersion(test.version, test.comment)
		if (err != nil) != test.wantErr {
			t.Errorf("ClassifyMySQLVersion(%q, %q) error = %v, wantErr %v", test.version, test.comment, err, test.wantErr)
		}
	}
	if !hasStrictSQLMode("ONLY_FULL_GROUP_BY,STRICT_TRANS_TABLES,NO_ZERO_DATE") {
		t.Fatal("STRICT_TRANS_TABLES was not recognized")
	}
	if !hasStrictSQLMode("STRICT_ALL_TABLES") {
		t.Fatal("STRICT_ALL_TABLES was not recognized")
	}
	if hasStrictSQLMode("ONLY_FULL_GROUP_BY,NO_ENGINE_SUBSTITUTION") {
		t.Fatal("non-strict SQL mode was accepted")
	}
}

func TestMySQLIntegerDisplayWidthNormalizationPreservesSemanticDrift(t *testing.T) {
	for _, test := range []struct {
		value string
		want  string
	}{
		{value: "INT(11)", want: "int"},
		{value: "bigint(20) unsigned", want: "bigint unsigned"},
		{value: "tinyint(1) zerofill", want: "tinyint zerofill"},
		{value: "decimal(11,2)", want: "decimal(11,2)"},
		{value: "varchar(11)", want: "varchar(11)"},
	} {
		if got := normalizeMySQLColumnType(test.value); got != test.want {
			t.Errorf("normalizeMySQLColumnType(%q) = %q, want %q", test.value, got, test.want)
		}
	}
	if normalizeMySQLColumnType("int(11) unsigned") == normalizeMySQLColumnType("int(11)") {
		t.Fatal("unsigned drift was hidden by display-width normalization")
	}
	if normalizeMySQLColumnType("int(11)") == normalizeMySQLColumnType("bigint(20)") {
		t.Fatal("integer base-type drift was hidden by display-width normalization")
	}
}

func TestMySQLSafetyValueClassification(t *testing.T) {
	for _, value := range []string{"ON", "1", "DETECT_AND_RECOVER"} {
		if !RecoverableMySQLDoublewrite(value) {
			t.Errorf("RecoverableMySQLDoublewrite(%q) = false", value)
		}
	}
	for _, value := range []string{"OFF", "0", "DETECT_ONLY", ""} {
		if RecoverableMySQLDoublewrite(value) {
			t.Errorf("RecoverableMySQLDoublewrite(%q) = true", value)
		}
	}
	for _, value := range []string{"fsync", "O_DSYNC", "O_DIRECT", "unbuffered", "async_unbuffered"} {
		if !RecoverableMySQLFlushMethod(value, "Linux") {
			t.Errorf("RecoverableMySQLFlushMethod(%q) = false", value)
		}
	}
	for _, value := range []string{"O_DIRECT_NO_FSYNC", "littlesync", "nosync", "", "unknown"} {
		if RecoverableMySQLFlushMethod(value, "Linux") {
			t.Errorf("RecoverableMySQLFlushMethod(%q) = true", value)
		}
	}
	if !RecoverableMySQLFlushMethod("normal", "Win64") || RecoverableMySQLFlushMethod("normal", "Linux") {
		t.Fatal("normal flush mode was not limited to Windows MySQL")
	}
	if !RecoverableMySQLDefaultFlushMethod(MySQLCompatibility{Major: 8, Minor: 4}) || !RecoverableMySQLDefaultFlushMethod(MySQLCompatibility{Major: 9}) {
		t.Fatal("Oracle MySQL 8.4+ default flush method was rejected")
	}
	if RecoverableMySQLDefaultFlushMethod(MySQLCompatibility{Major: 8, Minor: 0}) || RecoverableMySQLDefaultFlushMethod(MySQLCompatibility{Major: 5, Minor: 7}) {
		t.Fatal("pre-8.4 NULL flush method was accepted")
	}
	for _, test := range []struct {
		currentUser string
		want        string
		ok          bool
	}{
		{currentUser: "app@localhost", want: "'app'@'localhost'", ok: true},
		{currentUser: "app@tenant@10.%", want: "'app@tenant'@'10.%'", ok: true},
		{currentUser: "o'hare@localhost", ok: false},
		{currentUser: `back\\slash@localhost`, ok: false},
		{currentUser: "anonymous@", ok: false},
		{currentUser: "missing-host", ok: false},
	} {
		got, ok := mysqlCurrentGrantee(test.currentUser)
		if got != test.want || ok != test.ok {
			t.Errorf("mysqlCurrentGrantee(%q) = %q, %v; want %q, %v", test.currentUser, got, ok, test.want, test.ok)
		}
	}
}

func TestMySQLSchemaGrantMatches(t *testing.T) {
	tests := []struct {
		name, pattern, database string
		partialRevokes          bool
		want                    bool
	}{
		{name: "plain name", pattern: "gfpevidence", database: "gfpevidence", want: true},
		{name: "escaped underscore", pattern: `gfp\_evidence`, database: "gfp_evidence", want: true},
		{name: "multiple escaped underscores", pattern: `gfp\_tenant\_evidence`, database: "gfp_tenant_evidence", want: true},
		{name: "escaped percent", pattern: `gfp\%evidence`, database: "gfp%evidence", want: true},
		{name: "escaped backslash", pattern: `gfp\\evidence`, database: `gfp\evidence`, want: true},
		{name: "valid UTF-8", pattern: `gfp\_租户`, database: "gfp_租户", want: true},
		{name: "distinct valid UTF-8", pattern: "café", database: "cafe\u0301"},
		{name: "unescaped underscore wildcard", pattern: "gfp_evidence", database: "gfp1evidence"},
		{name: "unescaped underscore matching byte", pattern: "gfp_evidence", database: "gfp_evidence"},
		{name: "unescaped percent wildcard", pattern: "gfp%evidence", database: "gfptenantevidence"},
		{name: "unescaped literal percent", pattern: "gfp%evidence", database: "gfp%evidence"},
		{name: "trailing backslash absent from database", pattern: `gfpevidence\`, database: "gfpevidence"},
		{name: "trailing literal backslash", pattern: `gfpevidence\`, database: `gfpevidence\`, want: true},
		{name: "escaped ordinary character", pattern: `gfp\xevidence`, database: "gfpxevidence", want: true},
		{name: "wrong database", pattern: `gfp\_evidence`, database: "gfp_other"},
		{name: "partial revokes literal underscore", pattern: "gfp_evidence", database: "gfp_evidence", partialRevokes: true, want: true},
		{name: "partial revokes escaped underscore is backslash", pattern: `gfp\_evidence`, database: "gfp_evidence", partialRevokes: true},
		{name: "partial revokes literal percent", pattern: "gfp%evidence", database: "gfp%evidence", partialRevokes: true, want: true},
		{name: "partial revokes literal backslash", pattern: `gfp\evidence`, database: `gfp\evidence`, partialRevokes: true, want: true},
		{name: "partial revokes trailing backslash", pattern: `gfpevidence\`, database: `gfpevidence\`, partialRevokes: true, want: true},
		{name: "partial revokes valid UTF-8", pattern: "gfp_租户", database: "gfp_租户", partialRevokes: true, want: true},
		{name: "empty pattern", database: "gfpevidence"},
		{name: "empty database", pattern: "gfpevidence"},
		{name: "invalid pattern UTF-8", pattern: string([]byte{'g', 'f', 'p', 0xff}), database: "gfp"},
		{name: "invalid database UTF-8", pattern: "gfp", database: string([]byte{'g', 'f', 'p', 0xff})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mysqlSchemaGrantMatches(test.pattern, test.database, test.partialRevokes); got != test.want {
				t.Fatalf("mysqlSchemaGrantMatches(%q, %q, %t) = %t, want %t", test.pattern, test.database, test.partialRevokes, got, test.want)
			}
		})
	}
}

func TestMySQLHasExactSchemaPrivileges(t *testing.T) {
	complete := func(appPattern, guardPattern string) []mysqlSchemaPrivilege {
		privileges := make([]mysqlSchemaPrivilege, 0, len(requiredMySQLSchemaPrivileges)+1)
		for privilege := range requiredMySQLSchemaPrivileges {
			privileges = append(privileges, mysqlSchemaPrivilege{pattern: appPattern, privilege: privilege})
		}
		return append(privileges, mysqlSchemaPrivilege{pattern: guardPattern, privilege: "EXECUTE"})
	}
	tests := []struct {
		name           string
		privileges     []mysqlSchemaPrivilege
		partialRevokes bool
		want           bool
	}{
		{name: "complete exact grants", privileges: complete(`gfp\_evidence`, `gfp\_guard`), want: true},
		{name: "missing app privilege", privileges: complete(`gfp\_evidence`, `gfp\_guard`)[:len(requiredMySQLSchemaPrivileges)]},
		{name: "extra app privilege", privileges: append(complete(`gfp\_evidence`, `gfp\_guard`), mysqlSchemaPrivilege{pattern: `gfp\_evidence`, privilege: "TRIGGER"})},
		{name: "extra guard privilege", privileges: append(complete(`gfp\_evidence`, `gfp\_guard`), mysqlSchemaPrivilege{pattern: `gfp\_guard`, privilege: "SELECT"})},
		{name: "wrong app pattern", privileges: complete(`other\_schema`, `gfp\_guard`)},
		{name: "range grant rejected", privileges: complete(`gfp%`, `gfp\_guard`)},
		{name: "equivalent app pattern is ambiguous", privileges: append(complete(`gfp\_evidence`, `gfp\_guard`), mysqlSchemaPrivilege{pattern: `\gfp\_evidence`, privilege: "SELECT"})},
		{name: "partial revokes literal grants", privileges: complete("gfp_evidence", "gfp_guard"), partialRevokes: true, want: true},
		{name: "partial revokes escaped patterns rejected", privileges: complete(`gfp\_evidence`, `gfp\_guard`), partialRevokes: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := mysqlHasExactSchemaPrivileges(test.privileges, "gfp_evidence", test.partialRevokes); got != test.want {
				t.Fatalf("mysqlHasExactSchemaPrivileges() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestVerifyMySQLExecutableObjectRows(t *testing.T) {
	for _, test := range []struct {
		name      string
		query     string
		wantDrift bool
	}{
		{
			name:  "one authenticated sentinel",
			query: `SELECT 'gfp_evidence' AS guarded_schema, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type`,
		},
		{
			name:      "missing sentinel",
			query:     `SELECT 'gfp_evidence' AS guarded_schema, 'event_name' AS object_name, 'event' AS object_type WHERE 0`,
			wantDrift: true,
		},
		{
			name:      "duplicate sentinel",
			query:     `SELECT 'gfp_evidence' AS guarded_schema, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type UNION ALL SELECT 'gfp_evidence', 'gfp-executable-guard-v1', 'guard'`,
			wantDrift: true,
		},
		{
			name:      "wrong sentinel schema",
			query:     `SELECT 'other' AS guarded_schema, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type`,
			wantDrift: true,
		},
		{
			name:      "wrong result columns",
			query:     `SELECT 'gfp_evidence' AS schema_name, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type`,
			wantDrift: true,
		},
		{
			name:      "trigger rejected",
			query:     `SELECT 'gfp_evidence' AS guarded_schema, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type UNION ALL SELECT 'gfp_evidence', 'drift_trigger', 'trigger'`,
			wantDrift: true,
		},
		{
			name:      "event rejected",
			query:     `SELECT 'gfp_evidence' AS guarded_schema, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type UNION ALL SELECT 'gfp_evidence', 'drift_event', 'event'`,
			wantDrift: true,
		},
		{
			name:      "procedure rejected",
			query:     `SELECT 'gfp_evidence' AS guarded_schema, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type UNION ALL SELECT 'gfp_evidence', 'drift_procedure', 'procedure'`,
			wantDrift: true,
		},
		{
			name:      "function rejected",
			query:     `SELECT 'gfp_evidence' AS guarded_schema, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type UNION ALL SELECT 'gfp_evidence', 'drift_function', 'function'`,
			wantDrift: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			rows, err := db.Query(test.query)
			if err != nil {
				t.Fatal(err)
			}
			err = verifyMySQLExecutableObjectRows(rows, "gfp_evidence")
			if closeErr := rows.Close(); err == nil {
				err = closeErr
			}
			if test.wantDrift && !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("verifyMySQLExecutableObjectRows() error = %v; want ErrSchemaDrift", err)
			}
			if !test.wantDrift && err != nil {
				t.Fatalf("verifyMySQLExecutableObjectRows() error = %v", err)
			}
		})
	}
}

func TestSafeMySQLGuardDatabase(t *testing.T) {
	for _, test := range []struct {
		value string
		want  bool
	}{
		{value: "gfp", want: true},
		{value: "gfp_evidence", want: true},
		{value: "tenant9", want: true},
		{value: ""},
		{value: "GFP"},
		{value: "gfp-evidence"},
		{value: "gfp`evidence"},
		{value: strings.Repeat("a", 65)},
	} {
		if got := safeMySQLGuardDatabase(test.value); got != test.want {
			t.Errorf("safeMySQLGuardDatabase(%q) = %t, want %t", test.value, got, test.want)
		}
	}
}

func TestMySQLHasExactGrantStatements(t *testing.T) {
	off := []string{
		"GRANT USAGE ON *.* TO `gfp_app`@`%`",
		"GRANT SHOW_ROUTINE ON *.* TO `gfp_app`@`%`",
		"GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, DROP, REFERENCES, INDEX, ALTER ON `gfp\\_evidence`.* TO `gfp_app`@`%`",
		"GRANT EXECUTE ON `gfp\\_guard`.* TO `gfp_app`@`%`",
	}
	on := []string{
		off[0],
		off[1],
		"GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, DROP, REFERENCES, INDEX, ALTER ON `gfp_evidence`.* TO `gfp_app`@`%`",
		"GRANT EXECUTE ON `gfp_guard`.* TO `gfp_app`@`%`",
	}
	for _, test := range []struct {
		name       string
		statements []string
		partial    bool
		want       bool
	}{
		{name: "off exact escaped inventory", statements: off, want: true},
		{name: "off display escaped inventory rejected", statements: []string{off[0], off[1], strings.ReplaceAll(off[2], `\_`, `\\_`), strings.ReplaceAll(off[3], `\_`, `\\_`)}},
		{name: "off literal inventory rejected", statements: on},
		{name: "on exact literal inventory", statements: on, partial: true, want: true},
		{name: "on escaped inventory rejected", statements: off, partial: true},
		{name: "order independent", statements: []string{off[3], off[1], off[0], off[2]}, want: true},
		{name: "missing guard execute", statements: off[:3]},
		{name: "direct routine grant", statements: append(append([]string(nil), off...), "GRANT EXECUTE ON PROCEDURE `gfp_evidence`.`drift` TO `gfp_app`@`%`")},
		{name: "proxy grant", statements: append(append([]string(nil), off...), "GRANT PROXY ON ``@`` TO `gfp_app`@`%`")},
		{name: "role grant", statements: append(append([]string(nil), off...), "GRANT `app_role`@`%` TO `gfp_app`@`%`")},
		{name: "grant option", statements: []string{off[0], off[1], off[3], off[2] + " WITH GRANT OPTION"}},
		{name: "wrong database", statements: []string{off[0], off[1], off[3], strings.Replace(off[2], `gfp\_evidence`, "other", 1)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := mysqlHasExactGrantStatements(test.statements, "gfp_evidence", test.partial); got != test.want {
				t.Fatalf("mysqlHasExactGrantStatements() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestMySQLGuardRoutineBodyMatchesMySQL84Metadata(t *testing.T) {
	metadata := "SELECT 'gfp_evidence' AS guarded_schema, 'gfp-executable-guard-v1' AS object_name, 'guard' AS object_type UNION ALL SELECT 'gfp_evidence', trigger_name, 'trigger' FROM information_schema.triggers WHERE BINARY trigger_schema = BINARY 'gfp_evidence' UNION ALL SELECT 'gfp_evidence', event_name, 'event' FROM information_schema.events WHERE BINARY event_schema = BINARY 'gfp_evidence' UNION ALL SELECT 'gfp_evidence', routine_name, LOWER(routine_type) FROM information_schema.routines WHERE BINARY routine_schema = BINARY 'gfp_evidence'"
	for _, value := range []string{metadata, metadata + ";"} {
		if !mysqlGuardRoutineDefinitionMatches(value, "gfp_evidence") {
			t.Fatalf("guard body rejected MySQL 8.4 metadata %q", value)
		}
	}
	for _, value := range []string{metadata + ";;", strings.Replace(metadata, "event_name", "event_definition", 1)} {
		if mysqlGuardRoutineDefinitionMatches(value, "gfp_evidence") {
			t.Fatalf("guard body accepted altered metadata %q", value)
		}
	}
}

func TestDDLNormalizationPreservesLiteralAndQuoteSemantics(t *testing.T) {
	for _, test := range []struct {
		left  string
		right string
	}{
		{left: "CHECK (value = 'a b')", right: "CHECK (value = 'ab')"},
		{left: "CHECK (value = 'Admin')", right: "CHECK (value = 'admin')"},
		{left: "CHECK (value = 'quoted')", right: `CHECK (value = "quoted")`},
		{left: "CHECK (value = 'a'' b')", right: "CHECK (value = 'a''b')"},
		{left: "CHECK (value = 'if not exists')", right: "CHECK (value = '')"},
	} {
		if normalizeDDL(test.left) == normalizeDDL(test.right) {
			t.Fatalf("semantic collision: %q and %q normalized identically", test.left, test.right)
		}
	}
	if got, want := normalizeDDL("CREATE TABLE IF NOT EXISTS `Users` (`Role` TEXT CHECK (`Role` = _utf8mb4'admin user'))"), normalizeDDL("CREATE TABLE users (role TEXT CHECK (role = 'admin user'))"); got != want {
		t.Fatalf("equivalent DDL normalized differently:\n got %q\nwant %q", got, want)
	}
	if got := normalizeCheck("(('a ) b' = 'a ) b'))"); got != "'a ) b'='a ) b'" {
		t.Fatalf("normalizeCheck() = %q; quote-contained parenthesis changed balancing", got)
	}
	actualMySQL84 := "(((`status` = _utf8mb4\\'active\\') and (`deleted_at` is null)) or ((`status` = _utf8mb4\\'deleted\\') and (`deleted_at` is not null)))"
	if got, want := normalizeCheck(actualMySQL84), normalizeCheck(expectedMySQLChecks["m2_resources"]["m2_resources_state_ck"][1]); got != want {
		t.Fatalf("MySQL 8.4 CHECK normalized differently:\n got %q\nwant %q", got, want)
	}
	if normalizeCheck(`value = _utf8mb4\'admin user\'`) == normalizeCheck(`value = 'admin user'`) {
		t.Fatal("unsafe metadata literal was normalized")
	}
}

func TestVerifyLiveSQLiteSchemaRejectsDrift(t *testing.T) {
	t.Run("fresh catalog", func(t *testing.T) {
		db := openSQLite(t)
		if err := Apply(context.Background(), db, SQLite); err != nil {
			t.Fatal(err)
		}
		if err := VerifyLiveSchema(context.Background(), db, SQLite); err != nil {
			t.Fatalf("VerifyLiveSchema() error = %v", err)
		}
	})

	t.Run("unknown trigger", func(t *testing.T) {
		db := openSQLite(t)
		if err := Apply(context.Background(), db, SQLite); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TRIGGER drift_trigger AFTER INSERT ON m1_users BEGIN UPDATE m1_install_state SET updated_at = updated_at; END`); err != nil {
			t.Fatal(err)
		}
		if err := VerifyLiveSchema(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
			t.Fatalf("VerifyLiveSchema() error = %v; want ErrSchemaDrift", err)
		}
	})

	t.Run("missing unique artifact identity", func(t *testing.T) {
		db := openSQLite(t)
		if err := Apply(context.Background(), db, SQLite); err != nil {
			t.Fatal(err)
		}
		rebuildSQLiteTable(t, db, "m1_upload_intakes", `CREATE TABLE m1_upload_intakes (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT, lookup_id BLOB NOT NULL UNIQUE, user_id INTEGER,
    original_filename TEXT NOT NULL, storage_key TEXT NOT NULL UNIQUE, artifact_id TEXT NOT NULL,
    content_type TEXT NOT NULL, expected_size INTEGER NOT NULL CHECK (expected_size >= 0),
    received_size INTEGER NOT NULL DEFAULT 0 CHECK (received_size >= 0), content_sha256 BLOB,
    status TEXT NOT NULL CHECK (status IN ('reserved', 'staged', 'failed')), expires_at INTEGER,
	    created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
	    artifact_expected INTEGER NOT NULL DEFAULT 0 CHECK (artifact_expected IN (0, 1)),
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE SET NULL
)`)
		if err := VerifyLiveSchema(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
			t.Fatalf("VerifyLiveSchema() error = %v; want ErrSchemaDrift", err)
		}
	})

	t.Run("missing role check", func(t *testing.T) {
		db := openSQLite(t)
		if err := Apply(context.Background(), db, SQLite); err != nil {
			t.Fatal(err)
		}
		rebuildSQLiteTable(t, db, "m1_users", `CREATE TABLE m1_users (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL COLLATE BINARY UNIQUE,
    password_hash BLOB NOT NULL, reset_required INTEGER NOT NULL DEFAULT 0 CHECK (reset_required IN (0, 1)),
    role TEXT NOT NULL, status TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
    auth_version INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
)`)
		if err := VerifyLiveSchema(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
			t.Fatalf("VerifyLiveSchema() error = %v; want ErrSchemaDrift", err)
		}
	})

	t.Run("extra table", func(t *testing.T) {
		db := openSQLite(t)
		if err := Apply(context.Background(), db, SQLite); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE unexplained_state (id INTEGER PRIMARY KEY)`); err != nil {
			t.Fatal(err)
		}
		if err := VerifyLiveSchema(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
			t.Fatalf("VerifyLiveSchema() error = %v; want ErrSchemaDrift", err)
		}
	})

	t.Run("missing resource index", func(t *testing.T) {
		db := openSQLite(t)
		if err := Apply(context.Background(), db, SQLite); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`DROP INDEX m2_resources_status_id_idx`); err != nil {
			t.Fatal(err)
		}
		if err := VerifyLiveSchema(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
			t.Fatalf("VerifyLiveSchema() error = %v; want ErrSchemaDrift", err)
		}
	})
}

func TestSQLiteRoleStatusAndIntakeStatusConstraints(t *testing.T) {
	db := openSQLite(t)
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		username, role, status string
		wantErr                bool
	}{
		{username: "admin", role: "admin", status: "active"},
		{username: "disabled-user", role: "user", status: "disabled"},
		{username: "unknown-role", role: "operator", status: "active", wantErr: true},
		{username: "unknown-status", role: "user", status: "pending", wantErr: true},
	} {
		_, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES (?, X'01', 0, ?, ?, 1, 1, 1)`, test.username, test.role, test.status)
		if (err != nil) != test.wantErr {
			t.Errorf("insert role=%q status=%q error = %v, wantErr %v", test.role, test.status, err, test.wantErr)
		}
	}
	if _, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, status, created_at, updated_at) VALUES (X'01', 'x.txt', 'storage', 'artifact', 'text/plain', 1, 0, 'unknown', 1, 1)`); err == nil {
		t.Fatal("schema accepted unknown intake status")
	}
}

func TestMySQLCheckNormalizationAcceptsCharsetIntroducers(t *testing.T) {
	ddl := "CONSTRAINT user_role CHECK ((`role` in (_utf8mb4'admin',_utf8mb4'user')))"
	if err := requireDDLFragments("m1_users", ddl, []string{"role IN ('admin', 'user')"}); err != nil {
		t.Fatalf("requireDDLFragments() error = %v", err)
	}
}

func TestNewerVersionFailsClosed(t *testing.T) {
	db := openSQLite(t)
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	futureVersion := Catalog()[len(Catalog())-1].Version() + 1
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, 'future', 'future', 0, 1)`, futureVersion); err != nil {
		t.Fatal(err)
	}
	if err := Apply(context.Background(), db, SQLite); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("Apply error = %v, want ErrNewerVersion", err)
	}
}

func TestNoLedgerSchemaDriftDoesNotMutate(t *testing.T) {
	db := openSQLite(t)
	if _, err := db.Exec(`CREATE TABLE m1_install_state (unexpected INTEGER)`); err != nil {
		t.Fatal(err)
	}

	err := Apply(context.Background(), db, SQLite)
	if !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("Apply error = %v, want ErrSchemaDrift", err)
	}
	if tableExists(t, db, "schema_migrations") || tableExists(t, db, "schema_migration_lock") || tableExists(t, db, "m1_users") {
		t.Fatal("no-ledger schema drift was mutated")
	}
}

func openSQLite(t *testing.T) *sql.DB {
	return openSQLiteWithConnections(t, 1)
}

func rebuildSQLiteTable(t *testing.T, db *sql.DB, table, ddl string) {
	t.Helper()
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA legacy_alter_table = ON`); err != nil {
		t.Fatal(err)
	}
	drift := "drift_" + table
	if _, err := db.Exec(`ALTER TABLE ` + table + ` RENAME TO ` + drift); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ddl); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE ` + drift); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA legacy_alter_table = OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
}

func openSQLiteWithConnections(t *testing.T, connections int) *sql.DB {
	return openSQLiteWithDSN(t, connections, true)
}

func openSQLiteWithDSN(t *testing.T, connections int, foreignKeys bool) *sql.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:migrate-%s?mode=memory&cache=shared&_busy_timeout=5000", strings.ReplaceAll(t.Name(), "/", "-"))
	if foreignKeys {
		dsn += "&_foreign_keys=on"
	}
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(connections)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func createTableStatement(t *testing.T, statements []string, table string) string {
	t.Helper()
	prefix := "CREATE TABLE " + table + " "
	for _, statement := range statements {
		if strings.HasPrefix(statement, prefix) {
			return statement
		}
	}
	t.Fatalf("CREATE TABLE statement for %s not found", table)
	return ""
}

func tableCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func tableExists(t *testing.T, db *sql.DB, table string) bool {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count == 1
}

func assertCatalogTables(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, table := range []string{
		"m1_install_state",
		"m1_http_listener_control",
		"m1_users",
		"m1_sessions",
		"m1_api_tokens",
		"m1_audit_head",
		"m1_audit_events",
		"m1_upload_intakes",
		"m1_quota_reservations",
		"m2_resources",
		"m2_resource_projection_versions",
		"m2_resource_shares",
	} {
		if !tableExists(t, db, table) {
			t.Errorf("table %s does not exist", table)
		}
	}
}
