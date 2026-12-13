package migrate

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func TestCatalogIsDetachedAndChecksumsAreDialectSpecific(t *testing.T) {
	catalog := Catalog()
	if len(catalog) != 15 {
		t.Fatalf("catalog length = %d, want 15", len(catalog))
	}
	if catalog[0].Version() != 1 || catalog[0].Name() == "" || catalog[1].Version() != 2 || catalog[1].Name() == "" || catalog[2].Version() != 3 || catalog[2].Name() != "m1_upload_intake_artifact_expected" || catalog[3].Version() != 4 || catalog[3].Name() != "m2_resources_and_shares" || catalog[4].Version() != 5 || catalog[4].Name() != "m2_resource_projection_binding_versions" || catalog[5].Version() != 6 || catalog[5].Name() != "m1_http_listener_control" || catalog[6].Version() != 7 || catalog[6].Name() != "m3_group_policy_and_token_v2_authority" || catalog[7].Version() != 8 || catalog[7].Name() != "m4_content_authority" || catalog[8].Version() != 9 || catalog[8].Name() != "m5_publication_authority" || catalog[9].Version() != 10 || catalog[9].Name() != "m6_share_v2_and_transfer_authority" || catalog[10].Version() != 11 || catalog[10].Name() != "p5_storage_quota_ledger" || catalog[11].Version() != 12 || catalog[11].Name() != "p5_monthly_traffic_ledger" || catalog[12].Version() != 13 || catalog[12].Name() != "p6_recycle_and_purge_jobs" || catalog[13].Version() != 14 || catalog[13].Name() != "p7_resource_derivatives" {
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
	v7Statements, err := catalog[6].Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	v7Statements[0] = "SELECT v7 mutation"
	v7Fresh, err := Catalog()[6].Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(v7Fresh[0], "SELECT v7 mutation") {
		t.Fatal("mutating returned v7 statements changed the package catalog")
	}
	v8Statements, err := catalog[7].Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	v8Statements[0] = "SELECT v8 mutation"
	v8Fresh, err := Catalog()[7].Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(v8Fresh[0], "SELECT v8 mutation") {
		t.Fatal("mutating returned v8 statements changed the package catalog")
	}
	v9Statements, err := catalog[8].Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	v9Statements[0] = "SELECT v9 mutation"
	v9Fresh, err := Catalog()[8].Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(v9Fresh[0], "SELECT v9 mutation") {
		t.Fatal("mutating returned v9 statements changed the package catalog")
	}
	v10Statements, err := catalog[9].Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	v10Statements[0] = "SELECT v10 mutation"
	v10Fresh, err := Catalog()[9].Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(v10Fresh[0], "SELECT v10 mutation") {
		t.Fatal("mutating returned v10 statements changed the package catalog")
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

func TestSiteIndexingV15SQLiteDefaultAndDrift(t *testing.T) {
	db := openSQLite(t)
	ctx := context.Background()
	if err := Apply(ctx, db, SQLite); err != nil {
		t.Fatal(err)
	}
	var enabled, version int64
	if err := db.QueryRow(`SELECT enabled, version FROM site_indexing_setting WHERE id = 1`).Scan(&enabled, &version); err != nil || enabled != 0 || version != 1 {
		t.Fatalf("fresh setting = %d/%d: %v", enabled, version, err)
	}
	if err := VerifyLiveSchema(ctx, db, SQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM site_indexing_setting`); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(ctx, db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("missing singleton accepted: %v", err)
	}
}

func TestMigrationV14SchemaInventory(t *testing.T) {
	want := []string{"id", "resource_id", "blob_id", "kind", "generator_version", "width", "height", "created_at"}
	if got := schemaColumns["resource_derivatives"]; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("resource_derivatives columns = %v, want %v", got, want)
	}
	if _, present := catalogPrefixColumns(13)["resource_derivatives"]; present {
		t.Fatal("v13 table inventory contains resource_derivatives")
	}
	if got := len(catalogPrefixForeignKeys(13)); got != 81 {
		t.Fatalf("v13 foreign key inventory = %d, want frozen 81", got)
	}
	if got := len(catalogPrefixForeignKeys(14)); got != 83 {
		t.Fatalf("v14 foreign key inventory = %d, want 83", got)
	}
	for _, dialect := range []Dialect{SQLite, MySQL} {
		statements, err := Catalog()[13].Statements(dialect)
		if err != nil {
			t.Fatal(err)
		}
		wantStatements := 1
		if dialect == SQLite {
			wantStatements = 2
		}
		if len(statements) != wantStatements || !strings.HasPrefix(statements[0], "CREATE TABLE resource_derivatives ") {
			t.Fatalf("v14 %s statements = %v", dialect, statements)
		}
	}
}

func TestMigrationV14ChecksumsRemainImmutable(t *testing.T) {
	for dialect, expected := range map[Dialect]string{
		SQLite: "70fa08f4e114fe5d4e796f3a816e5d0a4a5814d368eab206375a079872a3bb46",
		MySQL:  "3ce73cd3d3d97ec99ff3868246b6a061ef34bf648023fb31743de3be709153b1",
	} {
		checksum, err := Catalog()[13].Checksum(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if checksum != expected {
			t.Fatalf("migration v14 %s checksum = %s, want %s", dialect, checksum, expected)
		}
	}
}

func TestV14SQLiteFreshAndUpgrade(t *testing.T) {
	for _, applied := range []int{0, 13} {
		t.Run(fmt.Sprint(applied), func(t *testing.T) {
			db := openSQLite(t)
			if applied == 13 {
				applySQLiteCatalogPrefix(t, db, 13)
				if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 13); err != nil {
					t.Fatal(err)
				}
			}
			if err := Apply(context.Background(), db, SQLite); err != nil {
				t.Fatal(err)
			}
			if err := VerifyLiveSchema(context.Background(), db, SQLite); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestV14SQLiteRejectsDerivativeOwnerMismatch(t *testing.T) {
	db := openSQLite(t)
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	seedV14DerivativeOwnerMismatch(t, db)
	err := verifyResourceDerivativeDomains(context.Background(), db, SQLite)
	var drift *SchemaDriftError
	if !errors.As(err, &drift) || drift.Object != "resource_derivatives" {
		t.Fatalf("verifyResourceDerivativeDomains error = %v, want resource_derivatives schema drift", err)
	}
}

func seedV14DerivativeOwnerMismatch(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('derivative-owner', X'01', 0, 'user', 'active', 1, 1, 1), ('other-owner', X'02', 0, 'user', 'active', 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	var ownerID, otherOwnerID int64
	if err := db.QueryRow(`SELECT id FROM m1_users WHERE username = 'derivative-owner'`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT id FROM m1_users WHERE username = 'other-owner'`).Scan(&otherOwnerID); err != nil {
		t.Fatal(err)
	}
	root, err := db.Exec(`INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (?, NULL, ?, NULL, NULL, 'active', 1, 1, NULL)`, ownerID, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	rootID, err := root.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	insertIntake := func(owner int64, marker byte) int64 {
		result, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, created_at, updated_at, artifact_expected, artifact_identity) VALUES (?, ?, 'image.png', ?, ?, 'image/png', 1, 1, ?, 'staged', 1, 1, 1, ?)`, bytes.Repeat([]byte{marker}, 16), owner, strings.Repeat(string(marker), 64), strings.Repeat(string(marker+1), 64), bytes.Repeat([]byte{marker}, 32), strings.Repeat(fmt.Sprintf("%x", marker), 24))
		if err != nil {
			t.Fatal(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	resourceID := insertIntake(ownerID, 'a')
	derivativeID := insertIntake(otherOwnerID, 'c')
	if _, err := db.Exec(`INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, 1, 1)`, resourceID, ownerID); err != nil {
		t.Fatal(err)
	}
	for _, blob := range []struct {
		id, owner int64
		marker    byte
	}{{resourceID, ownerID, 'a'}, {derivativeID, otherOwnerID, 'c'}} {
		if _, err := db.Exec(`INSERT INTO m4_blobs (id, owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, declared_mime, detected_mime, state, created_at) VALUES (?, ?, ?, ?, ?, ?, 1, ?, 'image/png', 'image/png', 'accounted', 1)`, blob.id, blob.owner, blob.id, strings.Repeat(string(blob.marker), 64), strings.Repeat(string(blob.marker+1), 64), strings.Repeat(fmt.Sprintf("%x", blob.marker), 24), bytes.Repeat([]byte{blob.marker}, 32)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO m4_resources (id, legacy_m2_resource_id, owner_user_id, folder_id, blob_id, name, title, description, kind, state, created_at, updated_at, recycled_at) VALUES (?, ?, ?, ?, ?, 'image.png', '', '', 'file', 'active', 1, 1, NULL)`, resourceID, resourceID, ownerID, rootID, resourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO resource_derivatives (resource_id, blob_id, kind, generator_version, width, height, created_at) VALUES (?, ?, 'thumbnail', 1, 1, 1, 1)`, resourceID, derivativeID); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationV13SchemaInventory(t *testing.T) {
	wantColumns := map[string][]string{
		"recycle_entries": {"resource_id", "owner_user_id", "recycled_at", "purge_after", "state"},
		"purge_jobs":      {"id", "resource_id", "blob_id", "state", "claim_id", "claim_expires_at", "expected_storage_key", "expected_artifact_id", "expected_artifact_identity", "expected_size", "expected_sha256", "updated_at"},
	}
	for table, want := range wantColumns {
		if got := schemaColumns[table]; strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s columns = %v, want %v", table, got, want)
		}
		if len(expectedMySQLColumns[table]) != len(want) || len(expectedMySQLChecks[table]) == 0 || len(requiredCheckFragments[table]) == 0 {
			t.Fatalf("incomplete v13 inventory for %s", table)
		}
	}
	if got := len(catalogPrefixForeignKeys(13)); got != 81 {
		t.Fatalf("v13 foreign key inventory = %d, want 81", got)
	}
	for _, table := range catalogPrefixTables(12, false) {
		if table == "recycle_entries" || table == "purge_jobs" {
			t.Fatal("v12 table inventory contains v13 tables")
		}
	}
	gotTables := catalogPrefixTables(13, false)
	for _, table := range []string{"recycle_entries", "purge_jobs"} {
		found := false
		for _, got := range gotTables {
			if got == table {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("v13 table inventory is missing %s", table)
		}
	}
	for _, dialect := range []Dialect{SQLite, MySQL} {
		statements, err := Catalog()[12].Statements(dialect)
		if err != nil {
			t.Fatal(err)
		}
		wantStatements := 6
		if dialect == MySQL {
			wantStatements = 4
		}
		if len(statements) != wantStatements {
			t.Fatalf("v13 %s statement count = %d, want %d", dialect, len(statements), wantStatements)
		}
		for index, table := range []string{"recycle_entries", "purge_jobs"} {
			if !strings.HasPrefix(statements[index], "CREATE TABLE "+table+" ") {
				t.Fatalf("v13 %s table order does not append %s", dialect, table)
			}
		}
		ddl := strings.Join(statements, "\n")
		required := []string{"recycle_entries_state_purge_after_idx", "purge_jobs_state_claim_expires_idx", "expected_storage_key", "expected_artifact_id", "expected_artifact_identity", "expected_sha256"}
		if dialect == MySQL {
			required = append(required, "purge_jobs_blob_id_uq")
		}
		for _, required := range required {
			if !strings.Contains(ddl, required) {
				t.Errorf("v13 %s DDL does not contain %q", dialect, required)
			}
		}
	}
}

func TestV13SQLiteFreshAndUpgrade(t *testing.T) {
	for _, applied := range []int{0, 12} {
		t.Run(fmt.Sprint(applied), func(t *testing.T) {
			db := openSQLite(t)
			if applied == 12 {
				applySQLiteCatalogPrefix(t, db, 12)
				if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 12); err != nil {
					t.Fatal(err)
				}
			}
			if err := Apply(context.Background(), db, SQLite); err != nil {
				t.Fatal(err)
			}
			if err := VerifyLiveSchema(context.Background(), db, SQLite); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestV12CatalogInventoriesAndHistoricalPrefix(t *testing.T) {
	if got := len(catalogPrefixForeignKeys(11)); got != 68 {
		t.Fatalf("v11 foreign key inventory = %d, want frozen 68", got)
	}
	if got := len(catalogPrefixForeignKeys(12)); got != 77 {
		t.Fatalf("v12 foreign key inventory = %d, want 77", got)
	}
	wantColumns := map[string][]string{
		"transfer_buckets":             {"owner_user_id", "period_start_utc", "period_end_utc", "policy_version", "limit_bytes", "committed_bytes", "reserved_bytes", "version"},
		"traffic_attempts":             {"id", "share_transfer_attempt_id", "source_type", "resource_id", "owner_user_id", "content_blob_id", "runtime_instance_id", "runtime_fencing_token", "state", "created_at", "write_intent_at", "finalized_at"},
		"traffic_attempt_reservations": {"traffic_attempt_id", "period_start_utc", "reserved_bytes", "actual_bytes", "settlement_state", "updated_at"},
	}
	for table, want := range wantColumns {
		if _, present := catalogPrefixColumns(11)[table]; present {
			t.Fatalf("v11 contains v12 table %s", table)
		}
		if got := schemaColumns[table]; strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s columns = %v, want %v", table, got, want)
		}
		if len(expectedMySQLColumns[table]) != len(want) || len(expectedSQLiteIndexes[table]) == 0 || len(expectedMySQLIndexes[table]) == 0 || len(expectedMySQLChecks[table]) == 0 {
			t.Fatalf("incomplete v12 inventory for %s", table)
		}
	}
	wantForeignKeys := []string{
		"transfer_buckets_owner_fk:owner_user_id:m1_users.id",
		"traffic_attempts_share_fk:share_transfer_attempt_id:m6_transfer_attempts.id",
		"traffic_attempts_resource_fk:resource_id:m4_resources.id",
		"traffic_attempts_resource_fk:owner_user_id:m4_resources.owner_user_id",
		"traffic_attempts_blob_fk:content_blob_id:m4_blobs.id",
		"traffic_attempts_blob_fk:owner_user_id:m4_blobs.owner_user_id",
		"traffic_attempts_runtime_fk:runtime_instance_id:m6_runtime_instances.instance_id",
		"traffic_attempts_runtime_fk:runtime_fencing_token:m6_runtime_instances.fencing_token",
		"traffic_attempt_reservations_attempt_fk:traffic_attempt_id:traffic_attempts.id",
	}
	var gotForeignKeys []string
	for _, foreignKey := range catalogPrefixForeignKeys(12)[68:] {
		gotForeignKeys = append(gotForeignKeys, foreignKey.name+":"+foreignKey.column+":"+foreignKey.referencedTable+"."+foreignKey.referencedColumn)
		if foreignKey.onUpdate != "NO ACTION" || foreignKey.onDelete != "RESTRICT" {
			t.Fatalf("v12 foreign key action differs: %+v", foreignKey)
		}
	}
	if strings.Join(gotForeignKeys, "|") != strings.Join(wantForeignKeys, "|") {
		t.Fatalf("v12 foreign keys = %v, want %v", gotForeignKeys, wantForeignKeys)
	}
	for _, dialect := range []Dialect{SQLite, MySQL} {
		statements, err := Catalog()[11].Statements(dialect)
		if err != nil {
			t.Fatal(err)
		}
		for position, table := range []string{"transfer_buckets", "traffic_attempts", "traffic_attempt_reservations"} {
			if !strings.HasPrefix(statements[position], "CREATE TABLE "+table+" (") {
				t.Fatalf("v12 %s table order does not append %s", dialect, table)
			}
		}
		if dialect == MySQL && len(statements) != 3 {
			t.Fatalf("v12 MySQL statement count = %d, want 3", len(statements))
		}
		if dialect == SQLite && len(statements) != 9 {
			t.Fatalf("v12 SQLite statement count = %d, want 9", len(statements))
		}
	}
}

func TestV12SQLiteFreshAndUpgrade(t *testing.T) {
	for _, applied := range []int{0, 11} {
		t.Run(fmt.Sprint(applied), func(t *testing.T) {
			db := openSQLite(t)
			if applied == 11 {
				applySQLiteCatalogPrefix(t, db, 11)
				if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 11); err != nil {
					t.Fatal(err)
				}
			}
			if err := Apply(context.Background(), db, SQLite); err != nil {
				t.Fatal(err)
			}
			if err := VerifyLiveSchema(context.Background(), db, SQLite); err != nil {
				t.Fatal(err)
			}
			if err := Apply(context.Background(), db, SQLite); err != nil {
				t.Fatalf("reentry: %v", err)
			}
		})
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

func TestMigrationV5V6ChecksumsRemainImmutable(t *testing.T) {
	want := map[int]map[Dialect]string{
		4: {SQLite: "92b93f814246dbb7b9473225a04ee987df9aed1c4fa7b8a32632ffa1c66abb33", MySQL: "eb01d2b1f2956649fcc04dc34481c6657fca4264479e300d09e3ebb78c7ebb28"},
		5: {SQLite: "f72b90140850b05021a9737dfe59558559df4e7b71d3ebd8f01bf52f6f01e9ea", MySQL: "9d3926b40543f008a18bb24e6aba5168d64691556de46a19acde9cbbf7914239"},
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

func TestMigrationV7ChecksumsRemainImmutable(t *testing.T) {
	for dialect, expected := range map[Dialect]string{
		SQLite: "2bfe030047a5cc0e58faf55c295e19ea43f4f281cd2fcc7314318bdb5d3a15c0",
		MySQL:  "49f5ac7c731cd0b7fd7f4de9b827801fa7fe62c248ccadc432e669e6c7d8a740",
	} {
		checksum, err := Catalog()[6].Checksum(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if checksum != expected {
			t.Fatalf("migration v7 %s checksum = %s, want %s", dialect, checksum, expected)
		}
	}
}

func TestMigrationV8ChecksumsRemainImmutable(t *testing.T) {
	for dialect, expected := range map[Dialect]string{
		SQLite: "5d9b9c0ac7e4583a3fbfec29771729f475c506a351459ba7ce420a06b45e41bb",
		MySQL:  "6d1999421958b57ca8f18ca35205b1c9380cb48e708f0864334c5ccbc90de787",
	} {
		checksum, err := Catalog()[7].Checksum(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if checksum != expected {
			t.Fatalf("migration v8 %s checksum = %s, want %s", dialect, checksum, expected)
		}
	}
}

func TestMigrationV9ChecksumsRemainImmutable(t *testing.T) {
	for dialect, expected := range map[Dialect]string{
		SQLite: "afbdf3ecd727c29facf04938b1e0d61c05f011cb571890e888df92bf32438f77",
		MySQL:  "2258b3b71247c3ae3559b9c21ab0bd9b4b2808348f1d9d2eced392e619ef94e2",
	} {
		checksum, err := Catalog()[8].Checksum(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if checksum != expected {
			t.Fatalf("migration v9 %s checksum = %s, want %s", dialect, checksum, expected)
		}
	}
}

func TestMigrationV10ChecksumsRemainImmutable(t *testing.T) {
	for dialect, expected := range map[Dialect]string{
		SQLite: "f57e617fd6b4986ae902a953aa2113c378025726e857115170a4c89a31bf0967",
		MySQL:  "9707409b1dd1d1d5bd205501a12321403402a62289f875b9e4606f2cac9963f1",
	} {
		checksum, err := Catalog()[9].Checksum(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if checksum != expected {
			t.Fatalf("migration v10 %s checksum = %s, want %s", dialect, checksum, expected)
		}
	}
}

func TestMigrationV12ChecksumsRemainImmutable(t *testing.T) {
	for dialect, expected := range map[Dialect]string{
		SQLite: "f66570bd2a2b07bfdf25f1d386a6cf1fff0db0a16102961a62cd1afff0bf3195",
		MySQL:  "22424d148e9cb98ce8ace7d6d75432d14aeb211dd27d1933467c4f991aac496a",
	} {
		checksum, err := Catalog()[11].Checksum(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if checksum != expected {
			t.Fatalf("migration v12 %s checksum = %s, want %s", dialect, checksum, expected)
		}
	}
}

func TestLegacyTokenInventoryDigestIsCanonical(t *testing.T) {
	if !validLegacyInventoryDigest(strings.Repeat("0a", 32)) {
		t.Fatal("canonical lowercase hex64 digest was rejected")
	}
	for _, digest := range []string{strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("A", 64), strings.Repeat("g", 64)} {
		if validLegacyInventoryDigest(digest) {
			t.Fatalf("non-canonical digest %q was accepted", digest)
		}
	}
}

func TestContentInventoryDigestIsCanonical(t *testing.T) {
	if !validContentInventoryDigest(strings.Repeat("0a", 32)) {
		t.Fatal("canonical lowercase hex64 digest was rejected")
	}
	for _, digest := range []string{strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("A", 64), strings.Repeat("g", 64)} {
		if validContentInventoryDigest(digest) {
			t.Fatalf("non-canonical digest %q was accepted", digest)
		}
	}
}

func TestContentAuthorityTransitionErrorClassification(t *testing.T) {
	err := &ContentAuthorityTransitionError{}
	if !errors.Is(err, ErrContentAuthorityTransitionRequired) || !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("ContentAuthorityTransitionError classification = %v", err)
	}
	var typed *ContentAuthorityTransitionError
	if !errors.As(err, &typed) {
		t.Fatalf("ContentAuthorityTransitionError type = %T", err)
	}
}

func TestShareAuthorityTransitionErrorClassification(t *testing.T) {
	err := &ShareAuthorityTransitionError{}
	if !errors.Is(err, ErrShareAuthorityTransitionRequired) || !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("ShareAuthorityTransitionError classification = %v", err)
	}
	var typed *ShareAuthorityTransitionError
	if !errors.As(err, &typed) {
		t.Fatalf("ShareAuthorityTransitionError type = %T", err)
	}
}

func TestShareAuthorityCompletedEventGrammar(t *testing.T) {
	offlineActor := sql.NullInt64{}
	freshActor := sql.NullInt64{Int64: 1, Valid: true}
	freshReason := sql.NullString{String: "fresh_share_authority_enabled", Valid: true}
	requestID := "0123456789abcdef0123456789abcdef"
	tests := []struct {
		name       string
		actor      sql.NullInt64
		authMethod string
		reason     sql.NullString
		requestID  string
		source     string
		allowFresh bool
		want       bool
	}{
		{name: "offline operator", actor: offlineActor, authMethod: "system", reason: sql.NullString{String: "legacy_share_authority_disabled", Valid: true}, requestID: "legacy-share-authority-transition", source: "cli", want: true},
		{name: "fresh cli completed", actor: freshActor, authMethod: "bootstrap", reason: freshReason, requestID: requestID, source: "cli", allowFresh: true, want: true},
		{name: "fresh web completed", actor: freshActor, authMethod: "bootstrap", reason: freshReason, requestID: requestID, source: "web", allowFresh: true, want: true},
		{name: "fresh operator postcondition", actor: freshActor, authMethod: "bootstrap", reason: freshReason, requestID: requestID, source: "web"},
		{name: "fresh invalid source", actor: freshActor, authMethod: "bootstrap", reason: freshReason, requestID: requestID, source: "api", allowFresh: true},
		{name: "fresh invalid reason", actor: freshActor, authMethod: "bootstrap", reason: sql.NullString{String: "legacy_share_authority_disabled", Valid: true}, requestID: requestID, source: "web", allowFresh: true},
		{name: "fresh invalid actor", actor: sql.NullInt64{Valid: true}, authMethod: "bootstrap", reason: freshReason, requestID: requestID, source: "web", allowFresh: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := validShareAuthorityEventGrammar(test.actor, test.authMethod, test.reason, test.requestID, test.source, test.allowFresh); got != test.want {
				t.Fatalf("validShareAuthorityEventGrammar() = %t, want %t", got, test.want)
			}
		})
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

func TestSQLiteSettingsWaitForConcurrentSchemaLock(t *testing.T) {
	db := openSQLiteWithConnections(t, 2)
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), `BEGIN EXCLUSIVE; CREATE TABLE settings_lock_probe (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	defer conn.ExecContext(context.Background(), `ROLLBACK`)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- VerifyDatabaseSettings(ctx, db, SQLite) }()
	select {
	case err := <-done:
		t.Fatalf("settings returned before schema lock released: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("settings after schema lock released: %v", err)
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

func TestMigrationV7ContainsFrozenPolicyAndTokenContract(t *testing.T) {
	migration := Catalog()[6]
	for _, dialect := range []Dialect{SQLite, MySQL} {
		statements, err := migration.Statements(dialect)
		if err != nil {
			t.Fatal(err)
		}
		ddl := strings.Join(statements, "\n")
		for _, table := range []string{"m3_groups", "m3_user_group_memberships", "m3_user_policy_overrides", "m3_api_tokens", "m3_api_token_scopes", "m3_api_token_authority"} {
			if !strings.Contains(ddl, "CREATE TABLE "+table+" ") {
				t.Errorf("v7 %s DDL does not create %s", dialect, table)
			}
		}
		for _, required := range []string{"default_admin", "default_user", "can_create_api_token", "storage_quota_bytes", "max_share_downloads", "legacy_inventory_digest", "projection_binding", "REFERENCES m1_audit_events"} {
			if !strings.Contains(ddl, required) {
				t.Errorf("v7 %s DDL does not contain %q", dialect, required)
			}
		}
		groupDDL := createTableStatement(t, statements, "m3_groups")
		nameContract := "length(name) <= 255"
		if dialect == MySQL {
			nameContract = "name VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL"
		}
		if !strings.Contains(groupDDL, nameContract) {
			t.Errorf("v7 %s Group name DDL does not contain %q:\n%s", dialect, nameContract, groupDDL)
		}
	}
	mysql, err := migration.Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	if len(mysql) != 6 {
		t.Fatalf("v7 MySQL statement count = %d, want exact six-table DDL prefix", len(mysql))
	}
	for index, table := range mysqlLegacyTokenTableOrder {
		if !strings.HasPrefix(mysql[index], "CREATE TABLE "+table+" ") {
			t.Fatalf("v7 MySQL statement %d does not create %s", index+1, table)
		}
		if strings.Contains(mysql[index], "BIGINT UNSIGNED") {
			t.Fatalf("v7 MySQL statement %d uses cross-dialect-incompatible unsigned BIGINT", index+1)
		}
	}
	authorityDDL := createTableStatement(t, mysql, "m3_api_token_authority")
	if strings.Contains(authorityDDL, "REFERENCES m1_audit_events(event_id) ON DELETE RESTRICT") {
		t.Fatal("v7 MySQL authority FK combines an explicit delete action with its cutover CHECK")
	}
	for _, version := range []int{5, 6} {
		if got := len(catalogPrefixForeignKeys(version)); got != 10 {
			t.Fatalf("v%d foreign key inventory = %d, want frozen 10", version, got)
		}
	}
	if got := len(catalogPrefixForeignKeys(7)); got != 16 {
		t.Fatalf("v7 foreign key inventory = %d, want 16", got)
	}
	if got := catalogPrefixMySQLForeignKeys(7)[15].onDelete; got != "NO ACTION" {
		t.Fatalf("v7 MySQL authority FK delete rule = %q, want introspected NO ACTION", got)
	}
	for _, dialect := range []Dialect{SQLite, MySQL} {
		statements, err := migration.Statements(dialect)
		if err != nil {
			t.Fatal(err)
		}
		tokenDDL := createTableStatement(t, statements, "m3_api_tokens")
		if strings.Contains(strings.ToLower(tokenDDL), "scopes") {
			t.Fatalf("v7 %s token table retains a scopes column:\n%s", dialect, tokenDDL)
		}
		scopeDDL := createTableStatement(t, statements, "m3_api_token_scopes")
		for _, required := range []string{"token_id", "scope", "PRIMARY KEY (token_id, scope)", "REFERENCES m3_api_tokens(id) ON DELETE CASCADE", "upload:file", "upload:image", "publish:public"} {
			if !strings.Contains(scopeDDL, required) {
				t.Errorf("v7 %s scope DDL does not contain %q:\n%s", dialect, required, scopeDDL)
			}
		}
		if dialect == SQLite {
			for _, required := range []string{"typeof(token_id) = 'integer'", "typeof(scope) = 'text'", "COLLATE BINARY"} {
				if !strings.Contains(scopeDDL, required) {
					t.Errorf("v7 SQLite scope DDL does not contain %q:\n%s", required, scopeDDL)
				}
			}
		} else if !strings.Contains(scopeDDL, "ENUM('upload:file', 'upload:image', 'publish:public') CHARACTER SET ascii COLLATE ascii_bin") {
			t.Errorf("v7 MySQL scope DDL does not use the strict ascii_bin ENUM domain:\n%s", scopeDDL)
		}
	}
}

func TestMigrationV8ContainsFrozenContentContract(t *testing.T) {
	migration := Catalog()[7]
	wantOrder := []string{"m4_folders", "m4_blobs", "m4_resources", "m4_tags", "m4_resource_tags", "m4_content_authority"}
	for _, dialect := range []Dialect{SQLite, MySQL} {
		statements, err := migration.Statements(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if len(statements) < len(wantOrder) {
			t.Fatalf("v8 %s statement count = %d, want at least six table statements", dialect, len(statements))
		}
		for index, table := range wantOrder {
			if !strings.HasPrefix(statements[index], "CREATE TABLE "+table+" ") {
				t.Fatalf("v8 %s statement %d does not create %s", dialect, index+1, table)
			}
		}
		ddl := strings.Join(statements, "\n")
		for _, required := range []string{
			"m4_folders_id_owner_uq", "m4_folders_owner_parent_active_name_uq", "m4_folders_parent_owner_fk", "m4_folders_contract_ck",
			"m4_blobs_source_intake_uq", "m4_blobs_artifact_identity_uq", "m4_blobs_id_owner_uq", "m4_blobs_identity_ck",
			"m4_resources_legacy_m2_uq", "m4_resources_blob_uq", "m4_resources_id_owner_uq", "m4_resources_state_ck",
			"m4_tags_id_owner_uq", "m4_tags_owner_name_uq", "m4_resource_tags_resource_owner_fk", "m4_resource_tags_tag_owner_fk",
			"m4_content_authority_cutover_event_uq", "m4_content_authority_legacy_digest_ck", "m4_content_authority_cutover_event_fk",
		} {
			if !strings.Contains(ddl, required) {
				t.Errorf("v8 %s DDL does not contain %q", dialect, required)
			}
		}
		for _, statement := range statements {
			if strings.HasPrefix(statement, "CREATE INDEX ") || strings.HasPrefix(statement, "CREATE UNIQUE INDEX ") {
				if strings.Contains(strings.ToUpper(statement), " WHERE ") {
					t.Fatalf("v8 %s DDL contains a partial index predicate: %s", dialect, statement)
				}
			}
		}
		if dialect == MySQL {
			if len(statements) != 6 {
				t.Fatalf("v8 MySQL statement count = %d, want exact six-table DDL prefix", len(statements))
			}
			for _, statement := range statements {
				if !strings.Contains(statement, "ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin") {
					t.Errorf("v8 MySQL table does not pin physical layout:\n%s", statement)
				}
			}
			for _, required := range []string{"CHAR(64) CHARACTER SET ascii COLLATE ascii_bin", "CHAR(48) CHARACTER SET ascii COLLATE ascii_bin", "BINARY(32)", "VARCHAR(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"} {
				if !strings.Contains(ddl, required) {
					t.Errorf("v8 MySQL DDL does not contain %q", required)
				}
			}
		}
	}
	if got := len(catalogPrefixForeignKeys(7)); got != 16 {
		t.Fatalf("historical v7 foreign key inventory = %d, want frozen 16", got)
	}
	if got := len(catalogPrefixForeignKeys(8)); got != 32 {
		t.Fatalf("v8 foreign key column inventory = %d, want 32", got)
	}
	if got := catalogPrefixMySQLForeignKeys(7)[15].onDelete; got != "NO ACTION" {
		t.Fatalf("historical v7 MySQL authority FK delete rule = %q, want introspected NO ACTION", got)
	}
	if got := catalogPrefixMySQLForeignKeys(8)[31].onDelete; got != "RESTRICT" {
		t.Fatalf("v8 MySQL authority FK delete rule = %q, want RESTRICT", got)
	}
	for _, table := range catalogPrefixTables(7, false) {
		if strings.HasPrefix(table, "m4_") {
			t.Fatalf("historical v7 table prefix contains %s", table)
		}
	}
}

func TestMigrationV9ContainsPublicationAuthorityContract(t *testing.T) {
	migration := Catalog()[8]
	wantOrder := []string{"m5_publications", "m5_publication_public_ids", "m5_publication_heads", "m5_publication_blocks", "m5_publication_counters", "m5_publication_access_events"}
	for _, dialect := range []Dialect{SQLite, MySQL} {
		statements, err := migration.Statements(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if len(statements) < len(wantOrder) {
			t.Fatalf("v9 %s statement count = %d, want at least six", dialect, len(statements))
		}
		for index, table := range wantOrder {
			if !strings.HasPrefix(statements[index], "CREATE TABLE "+table+" ") {
				t.Fatalf("v9 %s statement %d does not create %s", dialect, index+1, table)
			}
		}
		ddl := strings.Join(statements, "\n")
		for _, required := range []string{
			"m5_publications_id_resource_uq", "m5_publications_state_published_id_idx", "m5_publications_resource_owner_fk",
			"m5_publication_public_ids_publication_fk", "m5_publication_heads_publication_resource_fk", "m5_publication_heads_resource_fk",
			"m5_publication_blocks_clear_contract_ck", "m5_publication_blocks_cleared_sequence_ck", "m5_publication_counters_view_count_idx",
			"m5_publication_counters_download_count_idx", "m5_publication_access_events_publication_kind_event_idx", "ON DELETE RESTRICT",
		} {
			if !strings.Contains(ddl, required) {
				t.Errorf("v9 %s DDL does not contain %q", dialect, required)
			}
		}
		if dialect == SQLite {
			for _, required := range []string{"COLLATE BINARY", "typeof(public_id) = 'text'", "length(CAST(public_id AS BLOB)) = 43", "public_id NOT GLOB '*[^A-Za-z0-9_-]*'", "length(CAST(event_id AS BLOB)) = 43", "event_id NOT GLOB '*[^A-Za-z0-9_-]*'"} {
				if !strings.Contains(ddl, required) {
					t.Errorf("v9 SQLite DDL does not contain %q", required)
				}
			}
			continue
		}
		if len(statements) != 6 {
			t.Fatalf("v9 MySQL statement count = %d, want exact six-table DDL", len(statements))
		}
		for _, statement := range statements {
			if !strings.Contains(statement, "ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin") {
				t.Errorf("v9 MySQL table does not pin physical layout:\n%s", statement)
			}
		}
		for _, required := range []string{"CHAR(43) CHARACTER SET ascii COLLATE ascii_bin", "REGEXP '^[A-Za-z0-9_-]{43}$'", "ENUM('active', 'unpublished', 'hidden', 'revoked') CHARACTER SET ascii COLLATE ascii_bin", "ENUM('view', 'download') CHARACTER SET ascii COLLATE ascii_bin", "VARCHAR(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"} {
			if !strings.Contains(ddl, required) {
				t.Errorf("v9 MySQL DDL does not contain %q", required)
			}
		}
	}
	if got := len(catalogPrefixForeignKeys(8)); got != 32 {
		t.Fatalf("historical v8 foreign key inventory = %d, want frozen 32", got)
	}
	if got := len(catalogPrefixForeignKeys(9)); got != 45 {
		t.Fatalf("v9 foreign key column inventory = %d, want 45", got)
	}
	for _, table := range catalogPrefixTables(8, false) {
		if strings.HasPrefix(table, "m5_") {
			t.Fatalf("historical v8 table prefix contains %s", table)
		}
	}
}

func TestMigrationV9SchemaInventoriesAreExact(t *testing.T) {
	wantColumns := map[string][]string{
		"m5_publications":              {"id", "resource_id", "owner_user_id", "publisher_user_id", "public_id", "state", "published_at", "unpublished_at", "hidden_at", "revoked_at", "updated_at"},
		"m5_publication_public_ids":    {"public_id", "publication_id", "issued_at", "superseded_at"},
		"m5_publication_heads":         {"resource_id", "publication_id", "updated_at"},
		"m5_publication_blocks":        {"resource_id", "blocked_by_user_id", "reason", "blocked_at", "cleared_by_user_id", "cleared_at", "updated_at"},
		"m5_publication_counters":      {"publication_id", "view_count", "download_count", "updated_at"},
		"m5_publication_access_events": {"event_id", "publication_id", "kind", "occurred_at"},
	}
	for table, want := range wantColumns {
		if got := schemaColumns[table]; strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s columns = %v, want %v", table, got, want)
		}
		if len(expectedMySQLColumns[table]) != len(want) {
			t.Errorf("%s MySQL column count = %d, want %d", table, len(expectedMySQLColumns[table]), len(want))
		}
	}
	wantUniqueColumns := map[string][][]string{
		"m5_publications":              {{"public_id"}, {"id", "resource_id"}},
		"m5_publication_public_ids":    {{"public_id"}},
		"m5_publication_heads":         {{"publication_id"}},
		"m5_publication_access_events": {{"event_id"}},
	}
	for table, want := range wantUniqueColumns {
		got := requiredUniqueColumns[table]
		var gotValues, wantValues []string
		for _, columns := range got {
			gotValues = append(gotValues, strings.Join(columns, ","))
		}
		for _, columns := range want {
			wantValues = append(wantValues, strings.Join(columns, ","))
		}
		if strings.Join(gotValues, "|") != strings.Join(wantValues, "|") {
			t.Errorf("%s required unique columns = %v, want %v", table, got, want)
		}
	}
	wantMySQLIndexes := map[string][]string{
		"m5_publications":              {"PRIMARY:id", "m5_publications_public_id_uq:public_id", "m5_publications_id_resource_uq:id,resource_id", "m5_publications_state_published_id_idx:state,published_at,id", "m5_publications_resource_owner_idx:resource_id,owner_user_id", "m5_publications_owner_user_id_idx:owner_user_id", "m5_publications_publisher_user_id_idx:publisher_user_id"},
		"m5_publication_public_ids":    {"PRIMARY:public_id", "m5_publication_public_ids_publication_id_idx:publication_id"},
		"m5_publication_heads":         {"PRIMARY:resource_id", "m5_publication_heads_publication_id_uq:publication_id", "m5_publication_heads_publication_resource_idx:publication_id,resource_id"},
		"m5_publication_blocks":        {"PRIMARY:resource_id", "m5_publication_blocks_blocked_by_user_id_idx:blocked_by_user_id", "m5_publication_blocks_cleared_by_user_id_idx:cleared_by_user_id"},
		"m5_publication_counters":      {"PRIMARY:publication_id", "m5_publication_counters_view_count_idx:view_count,publication_id", "m5_publication_counters_download_count_idx:download_count,publication_id"},
		"m5_publication_access_events": {"PRIMARY:event_id", "m5_publication_access_events_publication_kind_event_idx:publication_id,kind,event_id"},
	}
	for table, want := range wantMySQLIndexes {
		var got []string
		for _, index := range expectedMySQLIndexes[table] {
			got = append(got, index.name+":"+strings.Join(index.columns, ","))
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s MySQL indexes = %v, want %v", table, got, want)
		}
	}
	wantSQLiteNamedIndexes := map[string][]string{
		"m5_publications":              {"", "m5_publications_id_resource_uq", "m5_publications_state_published_id_idx", "m5_publications_resource_owner_idx", "m5_publications_owner_user_id_idx", "m5_publications_publisher_user_id_idx"},
		"m5_publication_public_ids":    {"", "m5_publication_public_ids_publication_id_idx"},
		"m5_publication_heads":         {"", "m5_publication_heads_publication_resource_idx"},
		"m5_publication_blocks":        {"m5_publication_blocks_blocked_by_user_id_idx", "m5_publication_blocks_cleared_by_user_id_idx"},
		"m5_publication_counters":      {"m5_publication_counters_view_count_idx", "m5_publication_counters_download_count_idx"},
		"m5_publication_access_events": {"", "m5_publication_access_events_publication_kind_event_idx"},
	}
	for table, want := range wantSQLiteNamedIndexes {
		var got []string
		for _, index := range expectedSQLiteIndexes[table] {
			got = append(got, index.name)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s SQLite indexes = %v, want %v", table, got, want)
		}
	}
	wantCheckNames := map[string][]string{
		"m5_publications":              {"m5_publications_hidden_at_ck", "m5_publications_owner_user_id_ck", "m5_publications_public_id_ck", "m5_publications_published_at_ck", "m5_publications_publisher_user_id_ck", "m5_publications_resource_id_ck", "m5_publications_revoked_at_ck", "m5_publications_state_ck", "m5_publications_unpublished_at_ck", "m5_publications_updated_at_ck"},
		"m5_publication_public_ids":    {"m5_publication_public_ids_issued_at_ck", "m5_publication_public_ids_public_id_ck", "m5_publication_public_ids_publication_id_ck", "m5_publication_public_ids_superseded_at_ck"},
		"m5_publication_heads":         {"m5_publication_heads_publication_id_ck", "m5_publication_heads_resource_id_ck", "m5_publication_heads_updated_at_ck"},
		"m5_publication_blocks":        {"m5_publication_blocks_blocked_at_ck", "m5_publication_blocks_blocked_by_user_id_ck", "m5_publication_blocks_clear_contract_ck", "m5_publication_blocks_cleared_at_ck", "m5_publication_blocks_cleared_by_user_id_ck", "m5_publication_blocks_cleared_sequence_ck", "m5_publication_blocks_reason_ck", "m5_publication_blocks_resource_id_ck", "m5_publication_blocks_updated_at_ck", "m5_publication_blocks_updated_sequence_ck"},
		"m5_publication_counters":      {"m5_publication_counters_download_count_ck", "m5_publication_counters_publication_id_ck", "m5_publication_counters_updated_at_ck", "m5_publication_counters_view_count_ck"},
		"m5_publication_access_events": {"m5_publication_access_events_event_id_ck", "m5_publication_access_events_occurred_at_ck", "m5_publication_access_events_publication_id_ck"},
	}
	for table, want := range wantCheckNames {
		var got []string
		for name := range expectedMySQLChecks[table] {
			got = append(got, name)
		}
		sort.Strings(got)
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s MySQL checks = %v, want %v", table, got, want)
		}
		if len(requiredCheckFragments[table]) == 0 {
			t.Errorf("%s SQLite check fragments are absent", table)
		}
	}
	wantForeignKeys := []string{
		"m5_publications_resource_owner_fk:resource_id:m4_resources.id:RESTRICT", "m5_publications_resource_owner_fk:owner_user_id:m4_resources.owner_user_id:RESTRICT",
		"m5_publications_owner_fk:owner_user_id:m1_users.id:RESTRICT", "m5_publications_publisher_fk:publisher_user_id:m1_users.id:RESTRICT",
		"m5_publication_public_ids_publication_fk:publication_id:m5_publications.id:RESTRICT",
		"m5_publication_heads_publication_resource_fk:publication_id:m5_publications.id:RESTRICT", "m5_publication_heads_publication_resource_fk:resource_id:m5_publications.resource_id:RESTRICT",
		"m5_publication_heads_resource_fk:resource_id:m4_resources.id:RESTRICT", "m5_publication_blocks_resource_fk:resource_id:m4_resources.id:RESTRICT",
		"m5_publication_blocks_blocked_by_user_fk:blocked_by_user_id:m1_users.id:RESTRICT", "m5_publication_blocks_cleared_by_user_fk:cleared_by_user_id:m1_users.id:RESTRICT",
		"m5_publication_counters_publication_fk:publication_id:m5_publications.id:RESTRICT", "m5_publication_access_events_publication_fk:publication_id:m5_publications.id:RESTRICT",
	}
	var gotForeignKeys []string
	for _, foreignKey := range catalogPrefixForeignKeys(9)[32:] {
		gotForeignKeys = append(gotForeignKeys, foreignKey.name+":"+foreignKey.column+":"+foreignKey.referencedTable+"."+foreignKey.referencedColumn+":"+foreignKey.onDelete)
	}
	if strings.Join(gotForeignKeys, "|") != strings.Join(wantForeignKeys, "|") {
		t.Errorf("v9 foreign keys = %v, want %v", gotForeignKeys, wantForeignKeys)
	}
}

func TestMigrationV10ContainsShareTransferAuthorityContract(t *testing.T) {
	migration := Catalog()[9]
	wantOrder := []string{"m6_shares", "m6_share_download_policies", "m6_share_counters", "m6_runtime_instances", "m6_transfer_attempts", "m6_share_access_events", "m6_share_authority"}
	for _, dialect := range []Dialect{SQLite, MySQL} {
		statements, err := migration.Statements(dialect)
		if err != nil {
			t.Fatal(err)
		}
		if len(statements) < len(wantOrder) {
			t.Fatalf("v10 %s statement count = %d, want at least seven", dialect, len(statements))
		}
		for index, table := range wantOrder {
			if !strings.HasPrefix(statements[index], "CREATE TABLE "+table+" ") {
				t.Fatalf("v10 %s statement %d does not create %s", dialect, index+1, table)
			}
		}
		ddl := strings.Join(statements, "\n")
		for _, required := range []string{
			"m6_shares_id_owner_uq", "m6_shares_resource_owner_fk", "m6_shares_folder_owner_fk", "m6_shares_lifecycle_ck",
			"m6_share_download_policies_limit_ck", "reserved_downloads <= max_downloads - consumed_downloads",
			"m6_runtime_instances_instance_fence_uq", "m6_runtime_instances_state_ck",
			"m6_transfer_attempts_id_share_uq", "m6_transfer_attempts_state_fence_expiry_idx", "m6_transfer_attempts_runtime_fk", "m6_transfer_attempts_state_ck",
			"m6_share_access_events_attempt_uq", "m6_share_access_events_attempt_share_fk", "m6_share_authority_cutover_event_fk", "legacy_share_id_cutoff",
			"ON UPDATE NO ACTION ON DELETE RESTRICT",
		} {
			if !strings.Contains(ddl, required) {
				t.Errorf("v10 %s DDL does not contain %q", dialect, required)
			}
		}
		if dialect == SQLite {
			for _, required := range []string{"typeof(response_size_bytes) = 'integer'", "INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT", "length(CAST(instance_id AS BLOB)) = 43", "length(CAST(artifact_identity AS BLOB)) = 48", "artifact_identity NOT GLOB '*[^0-9a-f]*'"} {
				if !strings.Contains(ddl, required) {
					t.Errorf("v10 SQLite DDL does not contain %q", required)
				}
			}
			continue
		}
		if len(statements) != len(wantOrder) {
			t.Fatalf("v10 MySQL statement count = %d, want exact seven-table DDL prefix", len(statements))
		}
		for index, statement := range statements {
			if !strings.Contains(statement, "ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin") {
				t.Errorf("v10 MySQL statement %d does not pin physical layout:\n%s", index+1, statement)
			}
			if strings.Contains(statement, "BIGINT UNSIGNED") {
				t.Errorf("v10 MySQL statement %d uses unsigned BIGINT", index+1)
			}
		}
		for _, required := range []string{"BINARY(32)", "CHAR(43) CHARACTER SET ascii COLLATE ascii_bin", "CHAR(48) CHARACTER SET ascii COLLATE ascii_bin", "artifact_identity REGEXP '^[0-9a-f]{48}$'", "VARCHAR(191) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"} {
			if !strings.Contains(ddl, required) {
				t.Errorf("v10 MySQL DDL does not contain %q", required)
			}
		}
	}
	if got := len(catalogPrefixForeignKeys(9)); got != 45 {
		t.Fatalf("historical v9 foreign key inventory = %d, want frozen 45", got)
	}
	if got := len(catalogPrefixForeignKeys(10)); got != 65 {
		t.Fatalf("v10 foreign key column inventory = %d, want 65", got)
	}
	for _, table := range catalogPrefixTables(9, false) {
		if strings.HasPrefix(table, "m6_") {
			t.Fatalf("historical v9 table prefix contains %s", table)
		}
	}
}

func TestSQLiteV10TransferAttemptArtifactIdentityConstraint(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 10)
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO m6_transfer_attempts (id, share_id, resource_id, owner_user_id, blob_id, response_size_bytes, blob_sha256, artifact_identity, admitted_share_version, runtime_instance_id, runtime_fencing_token, state, state_version, admission_expires_at, write_intent_at, created_at, finalized_at, updated_at) VALUES (?, 1, 1, 1, 1, 0, ?, ?, 1, ?, 1, 'admitted', 1, 20, NULL, 10, NULL, 10)`
	if _, err := db.Exec(insert, strings.Repeat("I", 43), bytes.Repeat([]byte{0x11}, 32), strings.Repeat("a", 48), strings.Repeat("R", 43)); err != nil {
		t.Fatalf("lowercase hex artifact identity was rejected: %v", err)
	}
	for _, test := range []struct {
		name     string
		identity string
	}{
		{name: "uppercase hex", identity: strings.Repeat("A", 48)},
		{name: "printable non-hex", identity: strings.Repeat("g", 48)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := db.Exec(insert, strings.Repeat(test.name[:1], 43), bytes.Repeat([]byte{0x22}, 32), test.identity, strings.Repeat("S", 43)); err == nil {
				t.Fatal("v10 SQLite schema accepted a non-lowercase-hex artifact identity")
			}
		})
	}
}

func TestSQLiteV10TransferAttemptDomainVerifierRejectsUppercaseArtifactIdentity(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 10)
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA ignore_check_constraints = ON`); err != nil {
		t.Fatal(err)
	}
	_, err := db.Exec(`INSERT INTO m6_transfer_attempts (id, share_id, resource_id, owner_user_id, blob_id, response_size_bytes, blob_sha256, artifact_identity, admitted_share_version, runtime_instance_id, runtime_fencing_token, state, state_version, admission_expires_at, write_intent_at, created_at, finalized_at, updated_at) VALUES (?, 1, 1, 1, 1, 0, ?, ?, 1, ?, 1, 'admitted', 1, 20, NULL, 10, NULL, 10)`, strings.Repeat("I", 43), bytes.Repeat([]byte{0x11}, 32), strings.Repeat("A", 48), strings.Repeat("R", 43))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA ignore_check_constraints = OFF`); err != nil {
		t.Fatal(err)
	}
	err = verifyM6ShareTransferDomains(context.Background(), db, SQLite)
	var drift *SchemaDriftError
	if !errors.As(err, &drift) || drift.Object != "m6_transfer_attempts" {
		t.Fatalf("verifyM6ShareTransferDomains() error = %v, want m6_transfer_attempts SchemaDriftError", err)
	}
}

func TestMigrationV10SchemaInventoriesAreExact(t *testing.T) {
	wantColumns := map[string][]string{
		"m6_shares":                  {"id", "owner_user_id", "creator_user_id", "target_type", "resource_id", "folder_id", "token_hmac", "key_id", "sharer_display_name_snapshot", "expires_at", "revoked_at", "revocation_cause", "version", "created_at", "updated_at"},
		"m6_share_download_policies": {"share_id", "max_downloads", "consumed_downloads", "reserved_downloads", "version", "updated_at"},
		"m6_share_counters":          {"share_id", "page_view_count", "download_count", "updated_at"},
		"m6_runtime_instances":       {"fencing_token", "instance_id", "current_marker", "state", "started_at", "heartbeat_at", "lease_expires_at", "stopped_at", "updated_at"},
		"m6_transfer_attempts":       {"id", "share_id", "resource_id", "owner_user_id", "blob_id", "response_size_bytes", "blob_sha256", "artifact_identity", "admitted_share_version", "runtime_instance_id", "runtime_fencing_token", "state", "state_version", "admission_expires_at", "write_intent_at", "created_at", "finalized_at", "updated_at"},
		"m6_share_access_events":     {"event_id", "share_id", "transfer_attempt_id", "kind", "occurred_at"},
		"m6_share_authority":         {"id", "contract_version", "legacy_m2_state", "v2_state", "cutover_event_id", "legacy_share_id_cutoff", "legacy_inventory_digest", "projection_binding", "updated_at"},
	}
	for table, want := range wantColumns {
		if got := schemaColumns[table]; strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s columns = %v, want %v", table, got, want)
		}
		if got := len(expectedMySQLColumns[table]); got != len(want) {
			t.Errorf("%s MySQL column count = %d, want %d", table, got, len(want))
		}
		if _, ok := expectedMySQLIndexes[table]; !ok {
			t.Errorf("%s MySQL index inventory is absent", table)
		}
		if _, ok := expectedSQLiteIndexes[table]; !ok {
			t.Errorf("%s SQLite index inventory is absent", table)
		}
		if len(requiredCheckFragments[table]) == 0 || len(expectedMySQLChecks[table]) == 0 {
			t.Errorf("%s CHECK inventory is absent", table)
		}
	}
	if got := len(expectedMySQLIndexes["m6_shares"]); got != 10 {
		t.Errorf("m6_shares MySQL indexes = %d, want 10", got)
	}
	if got := len(expectedMySQLIndexes["m6_transfer_attempts"]); got != 9 {
		t.Errorf("m6_transfer_attempts MySQL indexes = %d, want 9", got)
	}
	if got := len(expectedMySQLIndexes["m6_share_access_events"]); got != 4 {
		t.Errorf("m6_share_access_events MySQL indexes = %d, want 4", got)
	}
	for _, required := range [][]string{{"token_hmac"}, {"id", "owner_user_id"}} {
		found := false
		for _, actual := range requiredUniqueColumns["m6_shares"] {
			if strings.Join(actual, ",") == strings.Join(required, ",") {
				found = true
			}
		}
		if !found {
			t.Errorf("m6_shares required unique inventory lacks %v", required)
		}
	}
}

func TestSQLiteShareAuthorityFreshCompletedStateGrammar(t *testing.T) {
	db := openSQLite(t)
	digest := insertSQLiteFreshShareAuthorityCompletedFixture(t, db, int64(1), "fresh_share_authority_enabled", "web")

	state, completed, err := classifySQLiteShareAuthorityState(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if state != shareAuthorityTransitionCleanV10 || completed != len(initialCatalog[9].sqlite) {
		t.Fatalf("classifySQLiteShareAuthorityState() = %d/%d, want clean v10/%d", state, completed, len(initialCatalog[9].sqlite))
	}
	if err := verifyShareAuthorityPostconditions(context.Background(), db, SQLite, digest); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("verifyShareAuthorityPostconditions(fresh bootstrap) error = %v, want ErrSchemaDrift", err)
	}
}

func TestSQLiteShareAuthorityCompletedCurrentCatalogIsCallbackFree(t *testing.T) {
	db := openSQLite(t)
	insertSQLiteFreshShareAuthorityCompletedFixture(t, db, int64(1), "fresh_share_authority_enabled", "web")
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	called := false
	operation := func(context.Context, *sql.Tx, bool) (string, error) {
		called = true
		return "", nil
	}
	if _, err := InspectShareAuthorityTransition(context.Background(), db, SQLite, operation); !errors.Is(err, ErrShareAuthorityTransitionComplete) || called {
		t.Fatalf("completed v12 inspection = %v, callback=%t", err, called)
	}
	if err := ApplyShareAuthorityTransition(context.Background(), db, SQLite, operation); !errors.Is(err, ErrShareAuthorityTransitionComplete) || called {
		t.Fatalf("completed v12 transition = %v, callback=%t", err, called)
	}
}

func TestSQLiteShareAuthorityFreshCompletedStateRejectsInvalidGrammar(t *testing.T) {
	for _, test := range []struct {
		name   string
		actor  interface{}
		reason string
		source string
	}{
		{name: "source", actor: int64(1), reason: "fresh_share_authority_enabled", source: "api"},
		{name: "reason", actor: int64(1), reason: "legacy_share_authority_disabled", source: "web"},
		{name: "actor", actor: int64(0), reason: "fresh_share_authority_enabled", source: "web"},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			insertSQLiteFreshShareAuthorityCompletedFixture(t, db, test.actor, test.reason, test.source)

			state, _, err := classifySQLiteShareAuthorityState(context.Background(), db)
			if !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("classifySQLiteShareAuthorityState() state/error = %d/%v, want ErrSchemaDrift", state, err)
			}
		})
	}
}

func insertSQLiteFreshShareAuthorityCompletedFixture(t *testing.T, db *sql.DB, actor interface{}, reason, source string) string {
	t.Helper()
	applySQLiteCatalogPrefix(t, db, 10)
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, 10, 0, 10, 10)`); err != nil {
		t.Fatal(err)
	}
	contentEvent, err := db.Exec(`INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (9, NULL, 'system', 'content_authority', '1', 'content_authority.transition', 'success', 'legacy_resource_projection_cutover', 'content-authority-transition', 'cli', '{}', '{}', ?, ?)`, bytes.Repeat([]byte{0x81}, 32), bytes.Repeat([]byte{0x82}, 32))
	if err != nil {
		t.Fatal(err)
	}
	contentEventID, err := contentEvent.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m4_content_authority (id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at) VALUES (1, 1, 'projection_only', 'enabled', ?, ?, ?, 9)`, contentEventID, strings.Repeat("c", 64), bytes.Repeat([]byte{0x83}, 32)); err != nil {
		t.Fatal(err)
	}

	digest := strings.Repeat("d", 64)
	binding := bytes.Repeat([]byte{0x84}, 32)
	afterJSON := fmt.Sprintf(`{"binding":"%x","contract_version":1,"inventory_digest":"%s","legacy_share_id_cutoff":0,"legacy_state":"disabled","updated_at":10,"v2_state":"enabled"}`, binding, digest)
	shareEvent, err := db.Exec(`INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (10, ?, 'bootstrap', 'share_authority', '1', 'share_authority.transition', 'success', ?, '0123456789abcdef0123456789abcdef', ?, '{}', ?, ?, ?)`, actor, reason, source, afterJSON, bytes.Repeat([]byte{0x85}, 32), bytes.Repeat([]byte{0x86}, 32))
	if err != nil {
		t.Fatal(err)
	}
	shareEventID, err := shareEvent.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m6_share_authority (id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_share_id_cutoff, legacy_inventory_digest, projection_binding, updated_at) VALUES (1, 1, 'disabled', 'enabled', ?, 0, ?, ?, 10)`, shareEventID, digest, binding); err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestSQLiteMigrationV9IsAdditiveAndReentrant(t *testing.T) {
	db := openSQLite(t)
	insertSQLiteContentTransitionFixture(t, db)
	digest := strings.Repeat("c", 64)
	if err := ApplyContentAuthorityTransition(context.Background(), db, SQLite, sqliteContentTransitionTestOperation(digest, digest, false)); err != nil {
		t.Fatal(err)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 8); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v8) error = %v", err)
	}
	for _, table := range []string{"m5_publications", "m5_publication_public_ids", "m5_publication_heads", "m5_publication_blocks", "m5_publication_counters", "m5_publication_access_events"} {
		if tableExists(t, db, table) {
			t.Fatalf("%s exists before v9", table)
		}
	}
	plan, err := Plan(context.Background(), db, SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 7 || plan[0].Version != 9 || plan[0].Name != "m5_publication_authority" || plan[1].Version != 10 || plan[1].Name != "m6_share_v2_and_transfer_authority" || plan[2].Version != 11 || plan[3].Version != 12 || plan[4].Version != 13 || plan[4].Name != "p6_recycle_and_purge_jobs" || plan[5].Version != 14 || plan[5].Name != "p7_resource_derivatives" || plan[6].Version != 15 {
		t.Fatalf("v8 upgrade plan = %+v, want v9 through v15", plan)
	}
	var resources int
	if err := db.QueryRow(`SELECT COUNT(*) FROM m4_resources`).Scan(&resources); err != nil || resources != 1 {
		t.Fatalf("v8 Resource count = %d, %v; want 1", resources, err)
	}
	if err := Apply(context.Background(), db, SQLite); !errors.Is(err, ErrShareAuthorityTransitionRequired) {
		t.Fatalf("Apply(installed v8) error = %v, want clean-v9 Share transition boundary", err)
	}
	var publications, v9AppliedAt int64
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM m5_publications), (SELECT applied_at FROM schema_migrations WHERE version = 9)`).Scan(&publications, &v9AppliedAt); err != nil {
		t.Fatal(err)
	}
	if publications != 0 {
		t.Fatalf("v9 created %d Publication rows for existing Resources", publications)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 9); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v9) error = %v", err)
	}
	called := false
	if _, err := InspectContentAuthorityTransition(context.Background(), db, SQLite, func(context.Context, *sql.Tx, bool) (string, error) {
		called = true
		return digest, nil
	}); !errors.Is(err, ErrContentAuthorityTransitionComplete) {
		t.Fatalf("InspectContentAuthorityTransition(v9) error = %v, want ErrContentAuthorityTransitionComplete", err)
	}
	if called {
		t.Fatal("completed v9 content authority inspection invoked callback")
	}
	if err := Apply(context.Background(), db, SQLite); !errors.Is(err, ErrShareAuthorityTransitionRequired) {
		t.Fatalf("repeat Apply(v9) error = %v, want Share transition required", err)
	}
	var ledgerRows, secondAppliedAt int64
	if err := db.QueryRow(`SELECT COUNT(*), MAX(CASE WHEN version = 9 THEN applied_at ELSE 0 END) FROM schema_migrations`).Scan(&ledgerRows, &secondAppliedAt); err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 9 || secondAppliedAt != v9AppliedAt {
		t.Fatalf("repeat v9 Apply changed ledger: rows=%d applied_at=%d, want 9/%d", ledgerRows, secondAppliedAt, v9AppliedAt)
	}
}

func TestSQLiteV9PublicationConstraints(t *testing.T) {
	db := openSQLite(t)
	resourceID, userID, publicationID := insertSQLitePublicationFixture(t, db)
	for _, test := range []struct {
		name  string
		query string
		args  []interface{}
	}{
		{name: "public ID length", query: `UPDATE m5_publications SET public_id = ? WHERE id = ?`, args: []interface{}{strings.Repeat("A", 42), publicationID}},
		{name: "public ID alphabet", query: `UPDATE m5_publications SET public_id = ? WHERE id = ?`, args: []interface{}{strings.Repeat("A", 42) + ".", publicationID}},
		{name: "public ID byte length", query: `UPDATE m5_publications SET public_id = ? WHERE id = ?`, args: []interface{}{strings.Repeat("A", 42) + "\u00e9", publicationID}},
		{name: "active timestamp contract", query: `UPDATE m5_publications SET unpublished_at = 11 WHERE id = ?`, args: []interface{}{publicationID}},
		{name: "terminal timestamp sequence", query: `UPDATE m5_publications SET state = 'hidden', hidden_at = 9 WHERE id = ?`, args: []interface{}{publicationID}},
		{name: "counter nonnegative", query: `UPDATE m5_publication_counters SET view_count = -1 WHERE publication_id = ?`, args: []interface{}{publicationID}},
		{name: "event ID alphabet", query: `INSERT INTO m5_publication_access_events (event_id, publication_id, kind, occurred_at) VALUES (?, ?, 'view', 11)`, args: []interface{}{strings.Repeat("E", 42) + ".", publicationID}},
		{name: "event kind", query: `INSERT INTO m5_publication_access_events (event_id, publication_id, kind, occurred_at) VALUES (?, ?, 'preview', 11)`, args: []interface{}{strings.Repeat("E", 43), publicationID}},
		{name: "block clear pair", query: `INSERT INTO m5_publication_blocks (resource_id, blocked_by_user_id, reason, blocked_at, cleared_by_user_id, cleared_at, updated_at) VALUES (?, ?, 'reason', 11, ?, NULL, 11)`, args: []interface{}{resourceID, userID, userID}},
		{name: "block clear sequence", query: `INSERT INTO m5_publication_blocks (resource_id, blocked_by_user_id, reason, blocked_at, cleared_by_user_id, cleared_at, updated_at) VALUES (?, ?, 'reason', 11, ?, 10, 11)`, args: []interface{}{resourceID, userID, userID}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := db.Exec(test.query, test.args...); err == nil {
				t.Fatal("v9 SQLite schema accepted a value outside the physical contract")
			}
		})
	}
	if _, err := db.Exec(`INSERT INTO m5_publication_blocks (resource_id, blocked_by_user_id, reason, blocked_at, cleared_by_user_id, cleared_at, updated_at) VALUES (?, ?, ?, 11, ?, 11, 11)`, resourceID, userID, strings.Repeat("\u754c", 1024), userID); err != nil {
		t.Fatalf("1024-character Unicode block reason was rejected: %v", err)
	}
	if _, err := db.Exec(`UPDATE m5_publication_blocks SET reason = ? WHERE resource_id = ?`, strings.Repeat("\u754c", 1025), resourceID); err == nil {
		t.Fatal("1025-character Unicode block reason was accepted")
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 9); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(valid v9 rows) error = %v", err)
	}
	if _, err := db.Exec(`DELETE FROM m5_publications WHERE id = ?`, publicationID); err == nil {
		t.Fatal("permanent public-ID registry did not restrict Publication deletion")
	}
}

func TestSQLiteV9PublicationDomainDrift(t *testing.T) {
	for _, test := range []struct {
		name       string
		wantObject string
		mutate     func(*testing.T, *sql.DB, int64, int64, int64)
	}{
		{name: "current registry mismatch", wantObject: "m5 publication current registry match", mutate: func(t *testing.T, db *sql.DB, _, _, publicationID int64) {
			if _, err := db.Exec(`DELETE FROM m5_publication_heads WHERE publication_id = ?`, publicationID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE m5_publication_public_ids SET public_id = ? WHERE publication_id = ?`, strings.Repeat("B", 43), publicationID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "head to nonmatching current ID", wantObject: "m5 publication head contract", mutate: func(t *testing.T, db *sql.DB, _, _, publicationID int64) {
			if _, err := db.Exec(`UPDATE m5_publication_public_ids SET public_id = ? WHERE publication_id = ?`, strings.Repeat("B", 43), publicationID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "duplicate current registry", wantObject: "m5 publication current registry cardinality", mutate: func(t *testing.T, db *sql.DB, _, _, publicationID int64) {
			if _, err := db.Exec(`INSERT INTO m5_publication_public_ids (public_id, publication_id, issued_at, superseded_at) VALUES (?, ?, 11, NULL)`, strings.Repeat("B", 43), publicationID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "missing current registry", wantObject: "m5 publication current registry cardinality", mutate: func(t *testing.T, db *sql.DB, _, _, publicationID int64) {
			if _, err := db.Exec(`DELETE FROM m5_publication_public_ids WHERE publication_id = ?`, publicationID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "head to revoked publication", wantObject: "m5 publication head contract", mutate: func(t *testing.T, db *sql.DB, _, _, publicationID int64) {
			if _, err := db.Exec(`UPDATE m5_publications SET state = 'revoked', revoked_at = 11, updated_at = 11 WHERE id = ?`, publicationID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "active block with head", wantObject: "m5 active publication block", mutate: func(t *testing.T, db *sql.DB, resourceID, userID, _ int64) {
			if _, err := db.Exec(`INSERT INTO m5_publication_blocks (resource_id, blocked_by_user_id, reason, blocked_at, cleared_by_user_id, cleared_at, updated_at) VALUES (?, ?, 'active block', 11, NULL, NULL, 11)`, resourceID, userID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "missing counter", wantObject: "m5 publication counter cardinality", mutate: func(t *testing.T, db *sql.DB, _, _, publicationID int64) {
			if _, err := db.Exec(`DELETE FROM m5_publication_counters WHERE publication_id = ?`, publicationID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "counter differs from events", wantObject: "m5 publication counter totals", mutate: func(t *testing.T, db *sql.DB, _, _, publicationID int64) {
			if _, err := db.Exec(`INSERT INTO m5_publication_access_events (event_id, publication_id, kind, occurred_at) VALUES (?, ?, 'download', 11)`, strings.Repeat("E", 43), publicationID); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			resourceID, userID, publicationID := insertSQLitePublicationFixture(t, db)
			test.mutate(t, db, resourceID, userID, publicationID)
			err := verifyM5PublicationDomains(context.Background(), db, SQLite)
			var drift *SchemaDriftError
			if !errors.As(err, &drift) || drift.Object != test.wantObject {
				t.Fatalf("verifyM5PublicationDomains() error = %v, want %s SchemaDriftError", err, test.wantObject)
			}
			if err := VerifyLiveSchema(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("VerifyLiveSchema() error = %v, want ErrSchemaDrift", err)
			}
		})
	}
}

func TestSQLiteV9StructuralDriftFailsClosed(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 9)
	if _, err := db.Exec(`DROP INDEX m5_publication_counters_view_count_idx`); err != nil {
		t.Fatal(err)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 9); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("VerifyCatalogPrefixSchema(v9 index drift) error = %v, want ErrSchemaDrift", err)
	}
}

func TestSQLiteV8ContentDomains(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 8)
	ctx := context.Background()
	if err := verifyM4ContentDomains(ctx, db, SQLite); err != nil {
		t.Fatalf("uninstalled empty m4 domains: %v", err)
	}
	userResult, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('m4-owner', X'01', 0, 'user', 'active', 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := userResult.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, 1, 0, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if err := verifyM4ContentDomains(ctx, db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("installed m4 without authority/root error = %v, want ErrSchemaDrift", err)
	}
	rootResult, err := db.Exec(`INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (?, NULL, ?, NULL, NULL, 'active', 1, 1, NULL)`, userID, userID)
	if err != nil {
		t.Fatal(err)
	}
	rootID, err := rootResult.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	auditResult, err := db.Exec(`INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (1, NULL, 'system', 'content_authority', '1', 'content_authority.transition', 'success', NULL, 'm4-test', 'cli', NULL, NULL, ?, ?)`, bytes.Repeat([]byte{0x31}, 32), bytes.Repeat([]byte{0x32}, 32))
	if err != nil {
		t.Fatal(err)
	}
	auditID, err := auditResult.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m4_content_authority (id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at) VALUES (1, 1, 'projection_only', 'enabled', ?, ?, ?, 1)`, auditID, strings.Repeat("a", 64), bytes.Repeat([]byte{0x33}, 32)); err != nil {
		t.Fatal(err)
	}
	if err := verifyM4ContentDomains(ctx, db, SQLite); err != nil {
		t.Fatalf("valid installed m4 domains: %v", err)
	}
	if err := Apply(ctx, db, SQLite); !errors.Is(err, ErrShareAuthorityTransitionRequired) {
		t.Fatalf("Apply(v9 after valid installed v8) error = %v, want Share transition required", err)
	}

	firstResult, err := db.Exec(`INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (?, ?, NULL, 'first', 'first', 'active', 1, 1, NULL)`, userID, rootID)
	if err != nil {
		t.Fatal(err)
	}
	firstID, err := firstResult.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	secondResult, err := db.Exec(`INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (?, ?, NULL, 'second', 'second', 'active', 1, 1, NULL)`, userID, firstID)
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := secondResult.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE m4_folders SET parent_folder_id = ? WHERE id = ?`, secondID, firstID); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(ctx, db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("VerifyLiveSchema(m4 folder cycle) error = %v, want ErrSchemaDrift", err)
	}
	err = verifyM4ContentDomains(ctx, db, SQLite)
	var drift *SchemaDriftError
	if !errors.As(err, &drift) || drift.Object != "m4_folders cycles" {
		t.Fatalf("m4 folder cycle error = %v, want m4_folders cycles SchemaDriftError", err)
	}
}

func TestSQLiteV8MutableContentIsStructurallyValid(t *testing.T) {
	db := openSQLite(t)
	insertSQLiteContentTransitionFixture(t, db)
	digest := strings.Repeat("c", 64)
	if err := ApplyContentAuthorityTransition(context.Background(), db, SQLite, sqliteContentTransitionTestOperation(digest, digest, false)); err != nil {
		t.Fatal(err)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 8); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v8) error = %v", err)
	}

	var ownerID, rootID, resourceID int64
	if err := db.QueryRow(`SELECT owner_user_id, folder_id, id FROM m4_resources`).Scan(&ownerID, &rootID, &resourceID); err != nil {
		t.Fatal(err)
	}
	folder, err := db.Exec(`INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (?, ?, NULL, 'documents', 'documents', 'active', 11, 11, NULL)`, ownerID, rootID)
	if err != nil {
		t.Fatal(err)
	}
	folderID, err := folder.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	tag, err := db.Exec(`INSERT INTO m4_tags (owner_user_id, name, created_at, updated_at) VALUES (?, 'reviewed', 11, 11)`, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	tagID, err := tag.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m4_resource_tags (resource_id, tag_id, owner_user_id, created_at) VALUES (?, ?, ?, 11)`, resourceID, tagID, ownerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE m4_resources SET folder_id = ?, name = 'renamed.txt', title = 'Renamed', description = 'Moved to documents', kind = 'text', updated_at = 11 WHERE id = ?`, folderID, resourceID); err != nil {
		t.Fatal(err)
	}

	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 8); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v8 mutable m4 content) error = %v", err)
	}
	called := false
	_, err = InspectContentAuthorityTransition(context.Background(), db, SQLite, func(context.Context, *sql.Tx, bool) (string, error) {
		called = true
		return digest, nil
	})
	if !errors.Is(err, ErrContentAuthorityTransitionComplete) {
		t.Fatalf("InspectContentAuthorityTransition(mutable m4 content) error = %v, want ErrContentAuthorityTransitionComplete", err)
	}
	if called {
		t.Fatal("completed content transition invoked callback after business mutations")
	}
}

func TestSQLiteV8ContentDomainsRejectInvalidFolderOwnership(t *testing.T) {
	for _, test := range []struct {
		name       string
		wantObject string
		mutate     func(*testing.T, *sql.DB, int64, int64)
	}{
		{
			name:       "cross-owner parent",
			wantObject: "m4_folders parent owner",
			mutate: func(t *testing.T, db *sql.DB, ownerID, rootID int64) {
				secondUser, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('second-m4-owner', X'02', 0, 'user', 'active', 1, 11, 11)`)
				if err != nil {
					t.Fatal(err)
				}
				secondOwnerID, err := secondUser.LastInsertId()
				if err != nil {
					t.Fatal(err)
				}
				secondRoot, err := db.Exec(`INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (?, NULL, ?, NULL, NULL, 'active', 11, 11, NULL)`, secondOwnerID, secondOwnerID)
				if err != nil {
					t.Fatal(err)
				}
				secondRootID, err := secondRoot.LastInsertId()
				if err != nil {
					t.Fatal(err)
				}
				child, err := db.Exec(`INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (?, ?, NULL, 'child', 'child', 'active', 11, 11, NULL)`, ownerID, rootID)
				if err != nil {
					t.Fatal(err)
				}
				childID, err := child.LastInsertId()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`UPDATE m4_folders SET parent_folder_id = ? WHERE id = ?`, secondRootID, childID); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name:       "root for absent user",
			wantObject: "m4_folders root owner",
			mutate: func(t *testing.T, db *sql.DB, _, _ int64) {
				if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) VALUES (999, NULL, 999, NULL, NULL, 'active', 11, 11, NULL)`); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			insertSQLiteContentTransitionFixture(t, db)
			digest := strings.Repeat("c", 64)
			if err := ApplyContentAuthorityTransition(context.Background(), db, SQLite, sqliteContentTransitionTestOperation(digest, digest, false)); err != nil {
				t.Fatal(err)
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 8); err != nil {
				t.Fatalf("VerifyCatalogPrefixSchema(v8) error = %v", err)
			}
			var ownerID, rootID int64
			if err := db.QueryRow(`SELECT owner_user_id, folder_id FROM m4_resources`).Scan(&ownerID, &rootID); err != nil {
				t.Fatal(err)
			}
			test.mutate(t, db, ownerID, rootID)
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 8); !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("VerifyCatalogPrefixSchema(v8) error = %v, want ErrSchemaDrift", err)
			}
			err := verifyM4ContentDomains(context.Background(), db, SQLite)
			var drift *SchemaDriftError
			if !errors.As(err, &drift) || drift.Object != test.wantObject {
				t.Fatalf("verifyM4ContentDomains() error = %v, want %s SchemaDriftError", err, test.wantObject)
			}
		})
	}
}

func TestMigrationV8SchemaInventoriesAreExact(t *testing.T) {
	wantColumns := map[string][]string{
		"m4_folders":           {"id", "owner_user_id", "parent_folder_id", "root_owner_user_id", "name", "active_name", "status", "created_at", "updated_at", "recycled_at"},
		"m4_blobs":             {"id", "owner_user_id", "source_intake_id", "storage_key", "artifact_id", "artifact_identity", "size_bytes", "sha256", "declared_mime", "detected_mime", "state", "created_at"},
		"m4_resources":         {"id", "legacy_m2_resource_id", "owner_user_id", "folder_id", "blob_id", "name", "title", "description", "kind", "state", "created_at", "updated_at", "recycled_at"},
		"m4_tags":              {"id", "owner_user_id", "name", "created_at", "updated_at"},
		"m4_resource_tags":     {"resource_id", "tag_id", "owner_user_id", "created_at"},
		"m4_content_authority": {"id", "contract_version", "legacy_m2_state", "v2_state", "cutover_event_id", "legacy_inventory_digest", "projection_binding", "updated_at"},
	}
	for table, want := range wantColumns {
		if got := schemaColumns[table]; strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s columns = %v, want %v", table, got, want)
		}
	}

	wantMySQLIndexes := map[string][]string{
		"m4_folders":           {"PRIMARY:id", "m4_folders_root_owner_uq:root_owner_user_id", "m4_folders_id_owner_uq:id,owner_user_id", "m4_folders_owner_parent_active_name_uq:owner_user_id,parent_folder_id,active_name", "m4_folders_parent_owner_idx:parent_folder_id,owner_user_id"},
		"m4_blobs":             {"PRIMARY:id", "m4_blobs_source_intake_uq:source_intake_id", "m4_blobs_storage_key_uq:storage_key", "m4_blobs_artifact_id_uq:artifact_id", "m4_blobs_artifact_identity_uq:artifact_identity", "m4_blobs_id_owner_uq:id,owner_user_id", "m4_blobs_owner_user_id_idx:owner_user_id"},
		"m4_resources":         {"PRIMARY:id", "m4_resources_legacy_m2_uq:legacy_m2_resource_id", "m4_resources_blob_uq:blob_id", "m4_resources_id_owner_uq:id,owner_user_id", "m4_resources_folder_owner_idx:folder_id,owner_user_id", "m4_resources_blob_owner_idx:blob_id,owner_user_id"},
		"m4_tags":              {"PRIMARY:id", "m4_tags_id_owner_uq:id,owner_user_id", "m4_tags_owner_name_uq:owner_user_id,name"},
		"m4_resource_tags":     {"PRIMARY:resource_id,tag_id", "m4_resource_tags_resource_owner_idx:resource_id,owner_user_id", "m4_resource_tags_tag_owner_idx:tag_id,owner_user_id"},
		"m4_content_authority": {"PRIMARY:id", "m4_content_authority_cutover_event_uq:cutover_event_id"},
	}
	for table, want := range wantMySQLIndexes {
		got := make([]string, 0, len(expectedMySQLIndexes[table]))
		for _, index := range expectedMySQLIndexes[table] {
			got = append(got, index.name+":"+strings.Join(index.columns, ","))
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s MySQL indexes = %v, want %v", table, got, want)
		}
	}

	wantSQLiteNamedIndexes := map[string][]string{
		"m4_folders":           {"m4_folders_root_owner_uq", "m4_folders_id_owner_uq", "m4_folders_owner_parent_active_name_uq", "m4_folders_parent_owner_idx"},
		"m4_blobs":             {"m4_blobs_source_intake_uq", "m4_blobs_storage_key_uq", "m4_blobs_artifact_id_uq", "m4_blobs_artifact_identity_uq", "m4_blobs_id_owner_uq", "m4_blobs_owner_user_id_idx"},
		"m4_resources":         {"m4_resources_legacy_m2_uq", "m4_resources_blob_uq", "m4_resources_id_owner_uq", "m4_resources_folder_owner_idx", "m4_resources_blob_owner_idx"},
		"m4_tags":              {"m4_tags_id_owner_uq", "m4_tags_owner_name_uq"},
		"m4_resource_tags":     {"", "m4_resource_tags_resource_owner_idx", "m4_resource_tags_tag_owner_idx"},
		"m4_content_authority": {"m4_content_authority_cutover_event_uq"},
	}
	for table, want := range wantSQLiteNamedIndexes {
		got := make([]string, 0, len(expectedSQLiteIndexes[table]))
		for _, index := range expectedSQLiteIndexes[table] {
			got = append(got, index.name)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s SQLite indexes = %v, want %v", table, got, want)
		}
	}

	wantCheckNames := map[string][]string{
		"m4_folders":           {"m4_folders_active_name_ck", "m4_folders_contract_ck", "m4_folders_created_at_ck", "m4_folders_name_ck", "m4_folders_owner_user_id_ck", "m4_folders_parent_folder_id_ck", "m4_folders_recycled_at_ck", "m4_folders_root_owner_user_id_ck", "m4_folders_updated_at_ck"},
		"m4_blobs":             {"m4_blobs_artifact_id_ck", "m4_blobs_artifact_identity_ck", "m4_blobs_created_at_ck", "m4_blobs_declared_mime_ck", "m4_blobs_detected_mime_ck", "m4_blobs_id_ck", "m4_blobs_identity_ck", "m4_blobs_owner_user_id_ck", "m4_blobs_sha256_ck", "m4_blobs_size_bytes_ck", "m4_blobs_source_intake_id_ck", "m4_blobs_storage_key_ck"},
		"m4_resources":         {"m4_resources_blob_id_ck", "m4_resources_created_at_ck", "m4_resources_description_ck", "m4_resources_folder_id_ck", "m4_resources_id_ck", "m4_resources_identity_ck", "m4_resources_legacy_m2_resource_id_ck", "m4_resources_name_ck", "m4_resources_owner_user_id_ck", "m4_resources_recycled_at_ck", "m4_resources_state_ck", "m4_resources_title_ck", "m4_resources_updated_at_ck"},
		"m4_tags":              {"m4_tags_created_at_ck", "m4_tags_name_ck", "m4_tags_owner_user_id_ck", "m4_tags_updated_at_ck"},
		"m4_resource_tags":     {"m4_resource_tags_created_at_ck", "m4_resource_tags_owner_user_id_ck", "m4_resource_tags_resource_id_ck", "m4_resource_tags_tag_id_ck"},
		"m4_content_authority": {"m4_content_authority_cutover_event_id_ck", "m4_content_authority_legacy_digest_ck", "m4_content_authority_projection_binding_ck", "m4_content_authority_updated_at_ck"},
	}
	for table, want := range wantCheckNames {
		got := make([]string, 0, len(expectedMySQLChecks[table]))
		for name := range expectedMySQLChecks[table] {
			got = append(got, name)
		}
		sort.Strings(got)
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("%s MySQL checks = %v, want %v", table, got, want)
		}
	}

	wantForeignKeys := []string{
		"m4_folders_owner_fk:owner_user_id:m1_users.id:RESTRICT",
		"m4_folders_parent_owner_fk:parent_folder_id:m4_folders.id:RESTRICT",
		"m4_folders_parent_owner_fk:owner_user_id:m4_folders.owner_user_id:RESTRICT",
		"m4_blobs_source_intake_fk:source_intake_id:m1_upload_intakes.id:RESTRICT",
		"m4_blobs_owner_fk:owner_user_id:m1_users.id:RESTRICT",
		"m4_resources_folder_owner_fk:folder_id:m4_folders.id:RESTRICT",
		"m4_resources_folder_owner_fk:owner_user_id:m4_folders.owner_user_id:RESTRICT",
		"m4_resources_blob_owner_fk:blob_id:m4_blobs.id:RESTRICT",
		"m4_resources_blob_owner_fk:owner_user_id:m4_blobs.owner_user_id:RESTRICT",
		"m4_resources_legacy_m2_fk:legacy_m2_resource_id:m2_resources.id:RESTRICT",
		"m4_tags_owner_fk:owner_user_id:m1_users.id:RESTRICT",
		"m4_resource_tags_resource_owner_fk:resource_id:m4_resources.id:CASCADE",
		"m4_resource_tags_resource_owner_fk:owner_user_id:m4_resources.owner_user_id:CASCADE",
		"m4_resource_tags_tag_owner_fk:tag_id:m4_tags.id:CASCADE",
		"m4_resource_tags_tag_owner_fk:owner_user_id:m4_tags.owner_user_id:CASCADE",
		"m4_content_authority_cutover_event_fk:cutover_event_id:m1_audit_events.event_id:RESTRICT",
	}
	gotForeignKeys := make([]string, 0, len(wantForeignKeys))
	for _, foreignKey := range requiredForeignKeys[16:32] {
		gotForeignKeys = append(gotForeignKeys, foreignKey.name+":"+foreignKey.column+":"+foreignKey.referencedTable+"."+foreignKey.referencedColumn+":"+foreignKey.onDelete)
	}
	if strings.Join(gotForeignKeys, "|") != strings.Join(wantForeignKeys, "|") {
		t.Errorf("v8 foreign keys = %v, want %v", gotForeignKeys, wantForeignKeys)
	}
}

func TestContentAuthorityDDLPrefixInventoryIsFrozen(t *testing.T) {
	wantTables := []string{"m4_folders", "m4_blobs", "m4_resources", "m4_tags", "m4_resource_tags", "m4_content_authority"}
	if strings.Join(contentAuthorityTableOrder, ",") != strings.Join(wantTables, ",") {
		t.Fatalf("content authority table order = %v, want %v", contentAuthorityTableOrder, wantTables)
	}
	wantForeignKeys := []int{0, 3, 5, 10, 11, 15, 16}
	for completed, want := range wantForeignKeys {
		if got := contentAuthorityForeignKeyCount(completed); got != want {
			t.Errorf("contentAuthorityForeignKeyCount(%d) = %d, want %d", completed, got, want)
		}
	}
	if got := contentAuthorityForeignKeyCount(-1); got != 0 {
		t.Errorf("contentAuthorityForeignKeyCount(-1) = %d, want 0", got)
	}
	if got := contentAuthorityForeignKeyCount(len(wantForeignKeys)); got != 0 {
		t.Errorf("contentAuthorityForeignKeyCount(out of range) = %d, want 0", got)
	}
	statements, err := Catalog()[7].Statements(MySQL)
	if err != nil {
		t.Fatal(err)
	}
	if len(statements) != len(contentAuthorityTableOrder) {
		t.Fatalf("MySQL v8 DDL statements = %d, want %d", len(statements), len(contentAuthorityTableOrder))
	}
	for index, table := range contentAuthorityTableOrder {
		if !strings.HasPrefix(statements[index], "CREATE TABLE "+table+" ") {
			t.Fatalf("MySQL v8 statement %d does not create %s", index+1, table)
		}
	}
}

func TestMigrationV7RejectsInstalledV6WithoutMutation(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 6)
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, 10, 0, 1, 10)`); err != nil {
		t.Fatal(err)
	}

	err := Apply(context.Background(), db, SQLite)
	if !errors.Is(err, ErrLegacyTokenAuthorityTransitionRequired) {
		t.Fatalf("Apply(installed v6) error = %v, want ErrLegacyTokenAuthorityTransitionRequired", err)
	}
	var transitionErr *LegacyTokenAuthorityTransitionError
	if !errors.As(err, &transitionErr) {
		t.Fatalf("Apply(installed v6) error type = %T, want *LegacyTokenAuthorityTransitionError", err)
	}
	var ledgerRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&ledgerRows); err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 6 {
		t.Fatalf("rejected v7 changed ledger row count to %d", ledgerRows)
	}
	for _, table := range mysqlLegacyTokenTableOrder {
		if tableExists(t, db, table) {
			t.Errorf("rejected v7 created %s", table)
		}
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 6); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v6 after rejection) error = %v", err)
	}
}

func TestMigrationV8RejectsInstalledV7WithoutResourcesOrMutation(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 7)
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, 10, 0, 1, 10)`); err != nil {
		t.Fatal(err)
	}

	err := Apply(context.Background(), db, SQLite)
	if !errors.Is(err, ErrContentAuthorityTransitionRequired) {
		t.Fatalf("Apply(installed v7 with zero Resources) error = %v, want ErrContentAuthorityTransitionRequired", err)
	}
	var transitionErr *ContentAuthorityTransitionError
	if !errors.As(err, &transitionErr) {
		t.Fatalf("Apply(installed v7) error type = %T, want *ContentAuthorityTransitionError", err)
	}
	var ledgerRows, resources int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM schema_migrations), (SELECT COUNT(*) FROM m2_resources)`).Scan(&ledgerRows, &resources); err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 7 || resources != 0 {
		t.Fatalf("rejected v8 ledger/resources = %d/%d, want 7/0", ledgerRows, resources)
	}
	for _, table := range contentAuthorityTableOrder {
		if tableExists(t, db, table) {
			t.Errorf("rejected v8 created %s", table)
		}
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 7); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v7 after rejection) error = %v", err)
	}
}

func TestMigrationV8AllowsUninstalledV7DDL(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 7)
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, NULL, 0, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatalf("Apply(uninstalled v7) error = %v", err)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, len(Catalog())); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(uninstalled latest schema) error = %v", err)
	}
}

func TestSQLiteInstalledHistoricalPrefixesStopAtVerifiedV6(t *testing.T) {
	for applied := 1; applied <= 5; applied++ {
		t.Run(fmt.Sprintf("v%d", applied), func(t *testing.T) {
			db := openSQLite(t)
			applySQLiteCatalogPrefix(t, db, applied)
			insertSQLiteLegacyTokenTransitionFixture(t, db)

			err := Apply(context.Background(), db, SQLite)
			if !errors.Is(err, ErrLegacyTokenAuthorityTransitionRequired) {
				t.Fatalf("Apply(installed v%d) error = %v, want ErrLegacyTokenAuthorityTransitionRequired", applied, err)
			}
			var ledgerRows, maximum int
			if err := db.QueryRow(`SELECT COUNT(*), MAX(version) FROM schema_migrations`).Scan(&ledgerRows, &maximum); err != nil {
				t.Fatal(err)
			}
			if ledgerRows != 6 || maximum != 6 {
				t.Fatalf("installed v%d boundary ledger = count %d max %d, want clean v6", applied, ledgerRows, maximum)
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 6); err != nil {
				t.Fatalf("VerifyCatalogPrefixSchema(installed v%d boundary) error = %v", applied, err)
			}
			digest := strings.Repeat("a", 64)
			if err := ApplyLegacyTokenAuthorityTransition(context.Background(), db, SQLite, sqliteLegacyTokenTransitionTestOperation(digest, digest)); err != nil {
				t.Fatalf("ApplyLegacyTokenAuthorityTransition(installed v%d) error = %v", applied, err)
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 7); err != nil {
				t.Fatalf("VerifyCatalogPrefixSchema(installed v%d exact v7 transition) error = %v", applied, err)
			}
		})
	}
}

func TestSQLiteLegacyTokenAuthorityTransition(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 6)
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, 10, 0, 1, 10)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('transition-admin', X'01', 0, 'admin', 'active', 1, 1, 1), ('transition-user', X'02', 0, 'user', 'active', 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("a", 64)
	operation := sqliteLegacyTokenTransitionTestOperation(digest, digest)
	inspected, err := InspectLegacyTokenAuthorityTransition(context.Background(), db, SQLite, operation)
	if err != nil {
		t.Fatal(err)
	}
	if inspected != digest || tableExists(t, db, "m3_groups") {
		t.Fatalf("inspection result/schema = %q/%t, want digest and no v7 schema", inspected, tableExists(t, db, "m3_groups"))
	}
	if err := ApplyLegacyTokenAuthorityTransition(context.Background(), db, SQLite, operation); err != nil {
		t.Fatal(err)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 7); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(exact v7 transition) error = %v", err)
	}
	if err := verifyLegacyTokenAuthorityPostconditions(context.Background(), db, SQLite, digest); err != nil {
		t.Fatalf("transition postconditions: %v", err)
	}

	called := false
	err = ApplyLegacyTokenAuthorityTransition(context.Background(), db, SQLite, func(context.Context, *sql.Tx, bool) (string, error) {
		called = true
		return digest, nil
	})
	if !errors.Is(err, ErrLegacyTokenAuthorityTransitionComplete) {
		t.Fatalf("repeat transition error = %v, want ErrLegacyTokenAuthorityTransitionComplete", err)
	}
	if called {
		t.Fatal("repeat transition invoked callback")
	}
}

func TestSQLiteContentAuthorityTransition(t *testing.T) {
	db := openSQLite(t)
	insertSQLiteContentTransitionFixture(t, db)
	digest := strings.Repeat("c", 64)
	inspection := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			return "", errors.New("inspection unexpectedly requested a seal")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (9, NULL, 'system', 'content_authority', '1', 'content_authority.inspect_probe', 'success', NULL, 'content-authority-inspection', 'cli', NULL, NULL, ?, ?)`, bytes.Repeat([]byte{0x71}, 32), bytes.Repeat([]byte{0x72}, 32)); err == nil {
			return "", errors.New("read-only inspection accepted callback DML")
		}
		return digest, nil
	}

	inspected, err := InspectContentAuthorityTransition(context.Background(), db, SQLite, inspection)
	if err != nil {
		t.Fatal(err)
	}
	if inspected != digest {
		t.Fatalf("inspection digest = %q, want %q", inspected, digest)
	}
	var inspectionRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'content_authority.inspect_probe'`).Scan(&inspectionRows); err != nil {
		t.Fatal(err)
	}
	if inspectionRows != 0 || tableExists(t, db, "m4_folders") {
		t.Fatalf("inspection persisted rows/schema = %d/%t", inspectionRows, tableExists(t, db, "m4_folders"))
	}

	operation := sqliteContentTransitionTestOperation(digest, digest, true)
	if err := ApplyContentAuthorityTransition(context.Background(), db, SQLite, operation); err != nil {
		t.Fatal(err)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 8); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(exact v8 transition) error = %v", err)
	}
	if err := verifyContentAuthorityPostconditions(context.Background(), db, SQLite, digest); err != nil {
		t.Fatalf("content transition postconditions: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'content_authority.inspect_probe'`).Scan(&inspectionRows); err != nil {
		t.Fatal(err)
	}
	if inspectionRows != 0 {
		t.Fatalf("apply inspection savepoint persisted %d probe rows", inspectionRows)
	}

	called := false
	completedOperation := func(context.Context, *sql.Tx, bool) (string, error) {
		called = true
		return digest, nil
	}
	if _, err := InspectContentAuthorityTransition(context.Background(), db, SQLite, completedOperation); !errors.Is(err, ErrContentAuthorityTransitionComplete) {
		t.Fatalf("repeat inspection error = %v, want ErrContentAuthorityTransitionComplete", err)
	}
	if called {
		t.Fatal("repeat content transition inspection invoked callback")
	}
	err = ApplyContentAuthorityTransition(context.Background(), db, SQLite, completedOperation)
	if !errors.Is(err, ErrContentAuthorityTransitionComplete) {
		t.Fatalf("repeat transition error = %v, want ErrContentAuthorityTransitionComplete", err)
	}
	if called {
		t.Fatal("repeat content transition invoked callback")
	}
}

func TestSQLiteContentAuthorityTransitionFailuresAreAtomic(t *testing.T) {
	tests := []struct {
		name          string
		inspectDigest string
		sealDigest    string
		mutate        func(context.Context, *sql.Tx) error
		want          error
	}{
		{name: "digest mismatch", inspectDigest: strings.Repeat("c", 64), sealDigest: strings.Repeat("d", 64), want: ErrSchemaDrift},
		{
			name:          "cutover reason differs",
			inspectDigest: strings.Repeat("c", 64),
			sealDigest:    strings.Repeat("c", 64),
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE m1_audit_events SET reason = 'wrong' WHERE action = 'content_authority.transition'`)
				return err
			},
			want: ErrSchemaDrift,
		},
		{
			name:          "ledger cardinality changed",
			inspectDigest: strings.Repeat("c", 64),
			sealDigest:    strings.Repeat("c", 64),
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (9, 'callback-row', 'callback-row', 0, 1)`)
				return err
			},
			want: ErrCatalogMismatch,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			insertSQLiteContentTransitionFixture(t, db)
			operation := sqliteContentTransitionTestOperation(test.inspectDigest, test.sealDigest, false, test.mutate)
			err := ApplyContentAuthorityTransition(context.Background(), db, SQLite, operation)
			if !errors.Is(err, test.want) {
				t.Fatalf("ApplyContentAuthorityTransition() error = %v, want %v", err, test.want)
			}
			var ledgerRows, maximum int
			if err := db.QueryRow(`SELECT COUNT(*), MAX(version) FROM schema_migrations`).Scan(&ledgerRows, &maximum); err != nil {
				t.Fatal(err)
			}
			if ledgerRows != 7 || maximum != 7 || tableExists(t, db, "m4_folders") {
				t.Fatalf("failed transition was not atomic: ledger=%d max=%d folders=%t", ledgerRows, maximum, tableExists(t, db, "m4_folders"))
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 7); err != nil {
				t.Fatalf("VerifyCatalogPrefixSchema(after rollback) error = %v", err)
			}
		})
	}
}

func TestSQLiteContentAuthorityTransitionResumesOwnDirtyV8Prefix(t *testing.T) {
	statements, err := Catalog()[7].Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	for _, completed := range []int{0, 1, contentAuthorityTableCount, contentAuthorityTableCount + 1, len(statements)} {
		t.Run(fmt.Sprintf("statement-%d", completed), func(t *testing.T) {
			db := openSQLite(t)
			insertSQLiteContentTransitionFixture(t, db)
			migration := Catalog()[7]
			checksum, err := migration.Checksum(SQLite)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (8, ?, ?, 1, 1)`, migration.Name(), checksum); err != nil {
				t.Fatal(err)
			}
			for _, statement := range statements[:completed] {
				if _, err := db.Exec(statement); err != nil {
					t.Fatal(err)
				}
			}
			digest := strings.Repeat("c", 64)
			if err := ApplyContentAuthorityTransition(context.Background(), db, SQLite, sqliteContentTransitionTestOperation(digest, digest, false)); err != nil {
				t.Fatalf("ApplyContentAuthorityTransition(dirty prefix %d) error = %v", completed, err)
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 8); err != nil {
				t.Fatalf("VerifyCatalogPrefixSchema(recovered v8) error = %v", err)
			}
		})
	}
}

func TestSQLiteContentAuthorityTransitionRejectsNonPrefixState(t *testing.T) {
	db := openSQLite(t)
	insertSQLiteContentTransitionFixture(t, db)
	migration := Catalog()[7]
	checksum, err := migration.Checksum(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (8, ?, ?, 1, 1)`, migration.Name(), checksum); err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Statements(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(statements[1]); err != nil {
		t.Fatal(err)
	}
	called := false
	err = ApplyContentAuthorityTransition(context.Background(), db, SQLite, func(context.Context, *sql.Tx, bool) (string, error) {
		called = true
		return strings.Repeat("c", 64), nil
	})
	if !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("ApplyContentAuthorityTransition(non-prefix) error = %v, want ErrSchemaDrift", err)
	}
	if called {
		t.Fatal("non-prefix transition invoked callback")
	}
}

func TestSQLiteLegacyTokenAuthorityTransitionDigestMismatchIsAtomic(t *testing.T) {
	db := openSQLite(t)
	applySQLiteCatalogPrefix(t, db, 6)
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, 10, 0, 1, 10)`); err != nil {
		t.Fatal(err)
	}
	err := ApplyLegacyTokenAuthorityTransition(context.Background(), db, SQLite, sqliteLegacyTokenTransitionTestOperation(strings.Repeat("a", 64), strings.Repeat("b", 64)))
	if !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("digest mismatch error = %v, want ErrSchemaDrift", err)
	}
	var ledgerRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&ledgerRows); err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 6 || tableExists(t, db, "m3_groups") {
		t.Fatalf("digest mismatch was not atomic: ledger=%d groups=%t", ledgerRows, tableExists(t, db, "m3_groups"))
	}
}

func TestSQLiteLegacyTokenAuthorityTransitionPostconditionsFailClosed(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(context.Context, *sql.Tx) error
	}{
		{
			name: "missing exact user override",
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `DELETE FROM m3_user_policy_overrides WHERE user_id = (SELECT id FROM m1_users WHERE role = 'admin' ORDER BY id LIMIT 1)`)
				return err
			},
		},
		{
			name: "role assigned to wrong default group",
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE m3_user_group_memberships SET group_id = (SELECT id FROM m3_groups WHERE system_key = 'default_user') WHERE user_id = (SELECT id FROM m1_users WHERE role = 'admin' ORDER BY id LIMIT 1)`)
				return err
			},
		},
		{
			name: "default policy differs",
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE m3_groups SET can_upload_api = 0 WHERE system_key = 'default_user'`)
				return err
			},
		},
		{
			name: "v2 token and scope inventories are not empty",
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				result, err := tx.ExecContext(ctx, `INSERT INTO m3_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, created_at) SELECT ?, ?, 'test-key', id, 1, 'unexpected', 2, 1 FROM m1_users ORDER BY id LIMIT 1`, bytes.Repeat([]byte{0x51}, 16), bytes.Repeat([]byte{0x52}, 32))
				if err != nil {
					return err
				}
				tokenID, err := result.LastInsertId()
				if err != nil {
					return err
				}
				_, err = tx.ExecContext(ctx, `INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, 'upload:file')`, tokenID)
				return err
			},
		},
		{
			name: "cutover action differs",
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE m1_audit_events SET action = 'api_token_authority.changed' WHERE action = 'api_token_authority.transition'`)
				return err
			},
		},
		{
			name: "cutover metadata differs",
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE m1_audit_events SET request_id = 'wrong-transition' WHERE action = 'api_token_authority.transition'`)
				return err
			},
		},
		{
			name: "authority binding differs from event",
			mutate: func(ctx context.Context, tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, `UPDATE m3_api_token_authority SET projection_binding = ?`, bytes.Repeat([]byte{0x54}, 32))
				return err
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := openSQLite(t)
			applySQLiteCatalogPrefix(t, db, 6)
			insertSQLiteLegacyTokenTransitionFixture(t, db)
			digest := strings.Repeat("a", 64)
			err := ApplyLegacyTokenAuthorityTransition(context.Background(), db, SQLite, sqliteLegacyTokenTransitionTestOperation(digest, digest, test.mutate))
			if !errors.Is(err, ErrSchemaDrift) {
				t.Fatalf("ApplyLegacyTokenAuthorityTransition() error = %v, want ErrSchemaDrift", err)
			}
			var ledgerRows int
			if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&ledgerRows); err != nil {
				t.Fatal(err)
			}
			if ledgerRows != 6 || tableExists(t, db, "m3_groups") {
				t.Fatalf("failed postcondition was not atomic: ledger=%d groups=%t", ledgerRows, tableExists(t, db, "m3_groups"))
			}
			if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 6); err != nil {
				t.Fatalf("VerifyCatalogPrefixSchema(after rollback) error = %v", err)
			}
		})
	}
}

func TestSQLiteV7ConstraintsAndDrift(t *testing.T) {
	db := openSQLite(t)
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	user, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('v7-constraints', X'01', 0, 'user', 'active', 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := user.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	group, err := db.Exec(`INSERT INTO m3_groups (system_key, name, status, policy_version, can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token, storage_quota_bytes, max_file_size_bytes, max_file_count, monthly_egress_bytes, download_bandwidth_bps, max_share_lifetime_seconds, max_share_downloads, created_at, updated_at) VALUES ('default_user', 'Users', 'active', 1, 1, 1, 1, 0, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	groupID, err := group.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m3_user_group_memberships (user_id, group_id, created_at, updated_at) VALUES (?, ?, 1, 1)`, userID, groupID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m3_user_policy_overrides (user_id, policy_version, can_login, max_file_count, created_at, updated_at) VALUES (?, 1, NULL, 0, 1, 1)`, userID); err != nil {
		t.Fatal(err)
	}
	token, err := db.Exec(`INSERT INTO m3_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, created_at) VALUES (?, ?, 'key-1', ?, 1, 'token', 2, 1)`, bytes.Repeat([]byte{0x11}, 16), bytes.Repeat([]byte{0x12}, 32), userID)
	if err != nil {
		t.Fatal(err)
	}
	tokenID, err := token.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, 'upload:file')`, tokenID); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		query string
		args  []interface{}
	}{
		{name: "group boolean", query: `UPDATE m3_groups SET can_login = 2 WHERE id = ?`, args: []interface{}{groupID}},
		{name: "group quota", query: `UPDATE m3_groups SET storage_quota_bytes = -1 WHERE id = ?`, args: []interface{}{groupID}},
		{name: "group timestamp", query: `UPDATE m3_groups SET updated_at = 0 WHERE id = ?`, args: []interface{}{groupID}},
		{name: "override boolean", query: `UPDATE m3_user_policy_overrides SET can_login = 2 WHERE user_id = ?`, args: []interface{}{userID}},
		{name: "override numeric type", query: `UPDATE m3_user_policy_overrides SET max_file_count = 'text' WHERE user_id = ?`, args: []interface{}{userID}},
		{name: "token lookup length", query: `INSERT INTO m3_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, created_at) VALUES (X'01', ?, 'key', ?, 1, 'bad', 2, 1)`, args: []interface{}{bytes.Repeat([]byte{0x21}, 32), userID}},
		{name: "token secret type", query: `INSERT INTO m3_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, created_at) VALUES (?, ?, 'key', ?, 1, 'bad', 2, 1)`, args: []interface{}{bytes.Repeat([]byte{0x22}, 16), strings.Repeat("x", 32), userID}},
		{name: "token ASCII key", query: `INSERT INTO m3_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, created_at) VALUES (?, ?, ?, ?, 1, 'bad', 2, 1)`, args: []interface{}{bytes.Repeat([]byte{0x23}, 16), bytes.Repeat([]byte{0x24}, 32), "key-\u00e9", userID}},
		{name: "token expiry", query: `INSERT INTO m3_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, created_at) VALUES (?, ?, 'key', ?, 1, 'bad', 1, 1)`, args: []interface{}{bytes.Repeat([]byte{0x27}, 16), bytes.Repeat([]byte{0x28}, 32), userID}},
		{name: "scope domain", query: `INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, 'upload')`, args: []interface{}{tokenID}},
		{name: "scope type", query: `INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, ?)`, args: []interface{}{tokenID, []byte("upload:image")}},
		{name: "scope duplicate", query: `INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, 'upload:file')`, args: []interface{}{tokenID}},
		{name: "scope orphan", query: `INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, 'upload:image')`, args: []interface{}{tokenID + 1000}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := db.Exec(test.query, test.args...); err == nil {
				t.Fatal("v7 schema accepted a value outside the physical contract")
			}
		})
	}
	if _, err := db.Exec(`DELETE FROM m3_api_token_scopes WHERE token_id = ?`, tokenID); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("VerifyLiveSchema(missing token scopes) error = %v, want ErrSchemaDrift", err)
	}
	if _, err := db.Exec(`INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, 'upload:file')`, tokenID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM m3_api_tokens WHERE id = ?`, tokenID); err != nil {
		t.Fatal(err)
	}
	var scopeRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM m3_api_token_scopes WHERE token_id = ?`, tokenID).Scan(&scopeRows); err != nil || scopeRows != 0 {
		t.Fatalf("scope cascade rows/error = %d/%v, want 0/nil", scopeRows, err)
	}
	if _, err := db.Exec(`DROP INDEX m3_api_tokens_expiry_revoked_idx`); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLiveSchema(context.Background(), db, SQLite); !errors.Is(err, ErrSchemaDrift) {
		t.Fatalf("VerifyLiveSchema(v7 index drift) error = %v, want ErrSchemaDrift", err)
	}
}

func TestSQLiteV7StringLengthBoundaries(t *testing.T) {
	db := openSQLite(t)
	if err := Apply(context.Background(), db, SQLite); err != nil {
		t.Fatal(err)
	}
	type boundary struct {
		name  string
		value string
		valid bool
	}
	result, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('v7-length-owner', X'01', 0, 'user', 'active', 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}

	nameBoundaries := []boundary{
		{name: "ASCII 255", value: strings.Repeat("g", 255), valid: true},
		{name: "ASCII 256", value: strings.Repeat("g", 256)},
		{name: "multibyte 255", value: strings.Repeat("\u754c", 255), valid: true},
		{name: "multibyte 256", value: strings.Repeat("\u754c", 256)},
	}
	for _, test := range nameBoundaries {
		_, err := db.Exec(`INSERT INTO m3_groups (system_key, name, status, policy_version, can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token, storage_quota_bytes, max_file_size_bytes, max_file_count, monthly_egress_bytes, download_bandwidth_bps, max_share_lifetime_seconds, max_share_downloads, created_at, updated_at) VALUES (NULL, ?, 'active', 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 1)`, test.value)
		if test.valid && err != nil {
			t.Fatalf("Group name %s was rejected: %v", test.name, err)
		}
		if !test.valid && err == nil {
			t.Fatalf("Group name %s was accepted", test.name)
		}
	}
	for index, test := range nameBoundaries {
		result, err := db.Exec(`INSERT INTO m3_api_tokens (lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, created_at) VALUES (?, ?, 'key', ?, 1, ?, 2, 1)`, bytes.Repeat([]byte{byte(0x31 + index)}, 16), bytes.Repeat([]byte{byte(0x41 + index)}, 32), userID, test.value)
		if test.valid && err != nil {
			t.Fatalf("Token name %s was rejected: %v", test.name, err)
		}
		if !test.valid && err == nil {
			t.Fatalf("Token name %s was accepted", test.name)
		}
		if test.valid {
			tokenID, idErr := result.LastInsertId()
			if idErr != nil {
				t.Fatal(idErr)
			}
			if _, err := db.Exec(`INSERT INTO m3_api_token_scopes (token_id, scope) VALUES (?, 'upload:file')`, tokenID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := VerifyLiveSchema(context.Background(), db, SQLite); err != nil {
		t.Fatalf("VerifyLiveSchema() rejected maximum-length rows: %v", err)
	}
}

func insertSQLiteLegacyTokenTransitionFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, 10, 0, 1, 10)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('transition-admin', X'01', 0, 'admin', 'active', 1, 1, 1), ('transition-user', X'02', 0, 'user', 'active', 1, 1, 1)`); err != nil {
		t.Fatal(err)
	}
}

func sqliteLegacyTokenTransitionTestOperation(inspectDigest, sealDigest string, mutations ...func(context.Context, *sql.Tx) error) LegacyTokenAuthorityOperation {
	return func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if !seal {
			return inspectDigest, nil
		}
		for _, group := range []struct{ key, name string }{{"default_admin", "Default administrators"}, {"default_user", "Default users"}} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO m3_groups (system_key, name, status, policy_version, can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token, storage_quota_bytes, max_file_size_bytes, max_file_count, monthly_egress_bytes, download_bandwidth_bps, max_share_lifetime_seconds, max_share_downloads, created_at, updated_at) VALUES (?, ?, 'active', 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 1, 1)`, group.key, group.name); err != nil {
				return "", err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m3_user_group_memberships (user_id, group_id, created_at, updated_at) SELECT u.id, g.id, 1, 1 FROM m1_users u JOIN m3_groups g ON g.system_key = CASE u.role WHEN 'admin' THEN 'default_admin' ELSE 'default_user' END`); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m3_user_policy_overrides (user_id, policy_version, created_at, updated_at) SELECT id, 1, 1, 1 FROM m1_users`); err != nil {
			return "", err
		}
		binding := bytes.Repeat([]byte{0x43}, 32)
		afterJSON := fmt.Sprintf(`{"binding":"%x","contract_version":1,"inventory_digest":"%s","legacy_state":"disabled","updated_at":1,"v2_state":"enabled"}`, binding, sealDigest)
		result, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (1, NULL, 'system', 'api_token_authority', '1', 'api_token_authority.transition', 'success', 'legacy_api_token_authority_disabled', 'legacy-token-authority-transition', 'cli', '{}', ?, ?, ?)`, afterJSON, bytes.Repeat([]byte{0x41}, 32), bytes.Repeat([]byte{0x42}, 32))
		if err != nil {
			return "", err
		}
		eventID, err := result.LastInsertId()
		if err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m3_api_token_authority (id, contract_version, legacy_v1_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at) VALUES (1, 1, 'disabled', 'enabled', ?, ?, ?, 1)`, eventID, sealDigest, binding); err != nil {
			return "", err
		}
		for _, mutate := range mutations {
			if err := mutate(ctx, tx); err != nil {
				return "", err
			}
		}
		return sealDigest, nil
	}
}

func insertSQLiteContentTransitionFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	applySQLiteCatalogPrefix(t, db, 7)
	if _, err := db.Exec(`INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, 10, 0, 1, 10)`); err != nil {
		t.Fatal(err)
	}
	user, err := db.Exec(`INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('content-owner', X'01', 0, 'user', 'active', 1, 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := user.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	intake, err := db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, created_at, updated_at, artifact_expected, artifact_identity) VALUES (?, ?, 'legacy.bin', ?, ?, 'application/octet-stream', 3, 3, ?, 'staged', 2, 2, 1, ?)`,
		bytes.Repeat([]byte{0x61}, 16), userID, strings.Repeat("a", 64), strings.Repeat("b", 64), bytes.Repeat([]byte{0x62}, 32), strings.Repeat("c", 48))
	if err != nil {
		t.Fatal(err)
	}
	resourceID, err := intake.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, 2, 2)`, resourceID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m2_resource_projection_versions (resource_id, binding_version) VALUES (?, 1)`, resourceID); err != nil {
		t.Fatal(err)
	}
}

func insertSQLitePublicationFixture(t *testing.T, db *sql.DB) (resourceID, userID, publicationID int64) {
	t.Helper()
	insertSQLiteContentTransitionFixture(t, db)
	digest := strings.Repeat("c", 64)
	if err := ApplyContentAuthorityTransition(context.Background(), db, SQLite, sqliteContentTransitionTestOperation(digest, digest, false)); err != nil {
		t.Fatal(err)
	}
	applySQLiteCatalogMigration(t, db, 9)
	if err := db.QueryRow(`SELECT id, owner_user_id FROM m4_resources`).Scan(&resourceID, &userID); err != nil {
		t.Fatal(err)
	}
	publicID := strings.Repeat("A", 43)
	publication, err := db.Exec(`INSERT INTO m5_publications (resource_id, owner_user_id, publisher_user_id, public_id, state, published_at, unpublished_at, hidden_at, revoked_at, updated_at) VALUES (?, ?, ?, ?, 'active', 10, NULL, NULL, NULL, 10)`, resourceID, userID, userID, publicID)
	if err != nil {
		t.Fatal(err)
	}
	publicationID, err = publication.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m5_publication_public_ids (public_id, publication_id, issued_at, superseded_at) VALUES (?, ?, 10, NULL)`, publicID, publicationID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m5_publication_counters (publication_id, view_count, download_count, updated_at) VALUES (?, 0, 0, 10)`, publicationID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO m5_publication_heads (resource_id, publication_id, updated_at) VALUES (?, ?, 10)`, resourceID, publicationID); err != nil {
		t.Fatal(err)
	}
	if err := VerifyCatalogPrefixSchema(context.Background(), db, SQLite, 9); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v9 publication fixture) error = %v", err)
	}
	return resourceID, userID, publicationID
}

func sqliteContentTransitionTestOperation(inspectDigest, sealDigest string, inspectionProbe bool, mutations ...func(context.Context, *sql.Tx) error) ContentAuthorityOperation {
	return func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if !seal {
			if inspectionProbe {
				if _, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (9, NULL, 'system', 'content_authority', '1', 'content_authority.inspect_probe', 'success', NULL, 'content-authority-inspection', 'cli', NULL, NULL, ?, ?)`, bytes.Repeat([]byte{0x71}, 32), bytes.Repeat([]byte{0x72}, 32)); err != nil {
					return "", err
				}
			}
			return inspectDigest, nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m4_folders (owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at) SELECT id, NULL, id, NULL, NULL, 'active', 10, 10, NULL FROM m1_users`); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m4_blobs (id, owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, declared_mime, detected_mime, state, created_at) SELECT legacy.id, legacy.owner_id, intake.id, intake.storage_key, intake.artifact_id, intake.artifact_identity, intake.received_size, intake.content_sha256, intake.content_type, NULL, 'accounted', legacy.created_at FROM m2_resources legacy JOIN m1_upload_intakes intake ON intake.id = legacy.id`); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m4_resources (id, legacy_m2_resource_id, owner_user_id, folder_id, blob_id, name, title, description, kind, state, created_at, updated_at, recycled_at) SELECT legacy.id, legacy.id, legacy.owner_id, root.id, legacy.id, intake.original_filename, '', '', 'file', CASE legacy.status WHEN 'active' THEN 'active' ELSE 'recycled' END, legacy.created_at, legacy.updated_at, legacy.deleted_at FROM m2_resources legacy JOIN m1_upload_intakes intake ON intake.id = legacy.id JOIN m4_folders root ON root.root_owner_user_id = legacy.owner_id`); err != nil {
			return "", err
		}
		binding := bytes.Repeat([]byte{0x73}, 32)
		event, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events (occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (10, NULL, 'system', 'content_authority', '1', 'content_authority.transition', 'success', 'legacy_resource_projection_cutover', 'content-authority-transition', 'cli', NULL, NULL, ?, ?)`, bytes.Repeat([]byte{0x74}, 32), bytes.Repeat([]byte{0x75}, 32))
		if err != nil {
			return "", err
		}
		eventID, err := event.LastInsertId()
		if err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m4_content_authority (id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at) VALUES (1, 1, 'projection_only', 'enabled', ?, ?, ?, 10)`, eventID, sealDigest, binding); err != nil {
			return "", err
		}
		for _, mutate := range mutations {
			if mutate != nil {
				if err := mutate(ctx, tx); err != nil {
					return "", err
				}
			}
		}
		return sealDigest, nil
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

func applySQLiteCatalogMigration(t *testing.T, db *sql.DB, applied int) {
	t.Helper()
	if applied < 1 || applied > len(Catalog()) {
		t.Fatalf("invalid migration version %d", applied)
	}
	migration := Catalog()[applied-1]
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
	if len(plan) != 12 || plan[0].Version != 4 || plan[0].Name != "m2_resources_and_shares" || plan[1].Version != 5 || plan[2].Version != 6 || plan[3].Version != 7 || plan[4].Version != 8 || plan[5].Version != 9 || plan[6].Version != 10 || plan[7].Version != 11 || plan[8].Version != 12 || plan[9].Version != 13 || plan[10].Version != 14 || plan[11].Version != 15 {
		t.Fatalf("upgrade plan = %+v, want versions 4 through 15", plan)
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
	if len(plan) != 14 || plan[0].Version != 2 || plan[1].Version != 3 || plan[2].Version != 4 || plan[3].Version != 5 || plan[4].Version != 6 || plan[5].Version != 7 || plan[6].Version != 8 || plan[7].Version != 9 || plan[8].Version != 10 || plan[9].Version != 11 || plan[10].Version != 12 || plan[11].Version != 13 || plan[12].Version != 14 || plan[13].Version != 15 {
		t.Fatalf("upgrade plan = %+v, want versions 2 through 15", plan)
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
	if len(plan) != 13 || plan[0].Version != 3 || plan[1].Version != 4 || plan[2].Version != 5 || plan[3].Version != 6 || plan[4].Version != 7 || plan[5].Version != 8 || plan[6].Version != 9 || plan[7].Version != 10 || plan[8].Version != 11 || plan[9].Version != 12 || plan[10].Version != 13 || plan[11].Version != 14 || plan[12].Version != 15 {
		t.Fatalf("upgrade plan = %+v, want versions 3 through 15", plan)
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
	if err := rows.Err(); err != nil {
		t.Fatal(err)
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
	actualP1Checks := map[string]string{
		"m3_api_tokens_last_used_at_ck":                 "((`last_used_at` is null) or (`last_used_at` >= `created_at`))",
		"m3_user_policy_overrides_max_file_count_ck":    "((`max_file_count` is null) or (`max_file_count` >= 0))",
		"m3_api_token_authority_legacy_digest_ck":       "((char_length(`legacy_inventory_digest`) = 64) and regexp_like(`legacy_inventory_digest`,_utf8mb4\\'^[0-9a-f]{64}$\\'))",
		"m5_publications_public_id_ck":                  "regexp_like(`public_id`,_utf8mb4\\'^[A-Za-z0-9_-]{43}$\\')",
		"m6_share_access_events_transfer_attempt_id_ck": "((`transfer_attempt_id` is null) or regexp_like(`transfer_attempt_id`,_utf8mb4\\'^[A-Za-z0-9_-]{43}$\\'))",
		"traffic_attempts_runtime_ck":                   "(regexp_like(`runtime_instance_id`,_utf8mb4\\'^[A-Za-z0-9_-]{43}$\\') and (`runtime_fencing_token` > 0))",
	}
	for name, actual := range actualP1Checks {
		var accepted []string
		for _, checks := range expectedMySQLChecks {
			if candidate, ok := checks[name]; ok {
				accepted = candidate
				break
			}
		}
		matched := false
		for _, candidate := range accepted {
			if normalizeCheck(actual) == normalizeCheck(candidate) {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("MySQL 8.4 P1 CHECK %s has no accepted canonical form: %q", name, normalizeCheck(actual))
		}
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
		"m3_groups",
		"m3_user_group_memberships",
		"m3_user_policy_overrides",
		"m3_api_tokens",
		"m3_api_token_scopes",
		"m3_api_token_authority",
		"m4_folders",
		"m4_blobs",
		"m4_resources",
		"m4_tags",
		"m4_resource_tags",
		"m4_content_authority",
		"m5_publications",
		"m5_publication_public_ids",
		"m5_publication_heads",
		"m5_publication_blocks",
		"m5_publication_counters",
		"m5_publication_access_events",
		"recycle_entries",
		"purge_jobs",
		"resource_derivatives",
	} {
		if !tableExists(t, db, table) {
			t.Errorf("table %s does not exist", table)
		}
	}
}
