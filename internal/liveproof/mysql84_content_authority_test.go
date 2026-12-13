//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/startup"

	"github.com/go-sql-driver/mysql"
)

var mysqlContentV8Tables = []string{
	"m4_folders",
	"m4_blobs",
	"m4_resources",
	"m4_tags",
	"m4_resource_tags",
	"m4_content_authority",
}

type mysqlContentProofClock struct {
	now time.Time
}

func (clock *mysqlContentProofClock) Now() time.Time { return clock.now }

func (clock *mysqlContentProofClock) advance() { clock.now = clock.now.Add(time.Second) }

type mysqlContentProofFixture struct {
	manager     *authn.Manager
	maintenance *authn.Maintenance
	clock       *mysqlContentProofClock
	keys        authn.KeySet
	shareKey    []byte
	adminActor  authn.Actor
	userActor   authn.Actor
	service     *intake.Service
	intakeRoot  string
	active      intake.Result
	deleted     intake.Result
}

func verifyMySQLContentAuthorityTransitionMatrix(ctx context.Context, db, lockDB *sql.DB) error {
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLCleanContentAuthorityTransition(ctx, db, lockDB); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLUsersOnlyContentAuthorityTransition(ctx, db, lockDB); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	for completed := 0; completed <= len(mysqlContentV8Tables); completed++ {
		if err := verifyMySQLDirtyContentAuthorityTransition(ctx, db, lockDB, completed); err != nil {
			return err
		}
		if err := resetMySQLProofDatabase(ctx, db); err != nil {
			return err
		}
	}
	if err := verifyMySQLOutOfOrderContentAuthorityTransitionRejected(ctx, db, lockDB); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	return verifyEmptyMySQLDatabase(ctx, db)
}

func verifyMySQLCleanContentAuthorityTransition(ctx context.Context, db, lockDB *sql.DB) error {
	fixture, err := createMySQLContentProofFixture(ctx, db, true)
	if err != nil {
		return err
	}
	defer fixture.close()
	if err := verifyInstalledMySQLV7Fixture(ctx, db, fixture); err != nil {
		return err
	}

	beforeStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrContentAuthorityTransitionRequired) {
		return errors.New("ordinary MySQL startup did not require the installed-v7 content authority transition")
	}
	afterStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeStartup, afterStartup) {
		return errors.New("rejected ordinary MySQL startup changed the installed-v7 content fixture")
	}

	if err := verifyMySQLContentInspectionWriteRejection(ctx, db, lockDB); err != nil {
		return err
	}
	inspectCalls, sealCalls := 0, 0
	inspectionOperation := fixture.maintenance.ContentAuthorityTransitionOperation("")
	countedInspection := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			sealCalls++
		} else {
			inspectCalls++
		}
		return inspectionOperation(ctx, tx, seal)
	}
	beforeInspection, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	firstDigest, err := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, countedInspection)
	if err != nil {
		return errors.New("the first authenticated MySQL content inspection failed")
	}
	afterFirstInspection, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	secondDigest, err := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, countedInspection)
	if err != nil {
		return errors.New("the second authenticated MySQL content inspection failed")
	}
	afterSecondInspection, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if firstDigest == "" || firstDigest != secondDigest || inspectCalls != 2 || sealCalls != 0 ||
		!reflect.DeepEqual(beforeInspection, afterFirstInspection) || !reflect.DeepEqual(beforeInspection, afterSecondInspection) {
		return errors.New("the authenticated MySQL content inspection was not deterministic and read-only")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}

	wrongKeys := fixture.keys
	wrongKeys.Audit.Material = bytes.Repeat([]byte{0x7f}, sha256.Size)
	wrongMaintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: migrate.MySQL, Clock: fixture.clock.Now, Keys: wrongKeys, ShareHMACKey: fixture.shareKey,
		SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return errors.New("constructing wrong-key MySQL content maintenance failed")
	}
	beforeWrongKey, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		_ = wrongMaintenance.Close()
		return err
	}
	_, wrongKeyErr := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, wrongMaintenance.ContentAuthorityTransitionOperation(""))
	_ = wrongMaintenance.Close()
	if !errors.Is(wrongKeyErr, authn.ErrAuditIntegrity) {
		return errors.New("wrong-audit-key MySQL content inspection did not fail audit integrity")
	}
	afterWrongKey, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeWrongKey, afterWrongKey) {
		return errors.New("wrong-audit-key MySQL content inspection changed the fixture")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}

	wrongDigest := differentMySQLContentDigest(firstDigest)
	beforeWrongDigest, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	wrongInspectCalls, wrongSealCalls := 0, 0
	wrongOperation := fixture.maintenance.ContentAuthorityTransitionOperation(wrongDigest)
	wrongCounted := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			wrongSealCalls++
		} else {
			wrongInspectCalls++
		}
		return wrongOperation(ctx, tx, seal)
	}
	if err := migrate.ApplyContentAuthorityTransition(ctx, db, migrate.MySQL, wrongCounted); !errors.Is(err, authn.ErrInvalidInput) || wrongInspectCalls != 1 || wrongSealCalls != 0 {
		return errors.New("a wrong confirmed MySQL content inventory digest was not rejected before DDL or sealing")
	}
	afterWrongDigest, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeWrongDigest, afterWrongDigest) {
		return errors.New("a wrong confirmed MySQL content inventory digest changed the fixture")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}

	inspectCalls, sealCalls = 0, 0
	confirmedOperation := fixture.maintenance.ContentAuthorityTransitionOperation(firstDigest)
	countedTransition := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			sealCalls++
		} else {
			inspectCalls++
		}
		return confirmedOperation(ctx, tx, seal)
	}
	if err := migrate.ApplyContentAuthorityTransition(ctx, db, migrate.MySQL, countedTransition); err != nil {
		return safeMySQLProofError("applying the authenticated MySQL content transition failed", err)
	}
	if inspectCalls != 1 || sealCalls != 1 {
		return errors.New("the MySQL content transition did not inspect and seal exactly once")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}
	if err := verifyMySQLContentAuthorityPostconditions(ctx, db, fixture, firstDigest, 2); err != nil {
		return err
	}

	repeatCalled := false
	repeatOperation := func(context.Context, *sql.Tx, bool) (string, error) {
		repeatCalled = true
		return firstDigest, nil
	}
	if _, err := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, repeatOperation); !errors.Is(err, migrate.ErrContentAuthorityTransitionComplete) || repeatCalled {
		return errors.New("completed MySQL content inspection was not callback-free and single-use")
	}
	if err := migrate.ApplyContentAuthorityTransition(ctx, db, migrate.MySQL, repeatOperation); !errors.Is(err, migrate.ErrContentAuthorityTransitionComplete) || repeatCalled {
		return errors.New("completed MySQL content transition was not callback-free and single-use")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}

	beforeReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 8)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) {
		return errors.New("the first clean-v8 MySQL startup did not stop at the v10 Share transition boundary")
	}
	firstReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 9)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) {
		return errors.New("the second clean-v9 MySQL startup did not repeat the v10 Share transition boundary")
	}
	secondReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 9)
	if err != nil {
		return err
	}
	if len(firstReentry) != 9 || !reflect.DeepEqual(beforeReentry, firstReentry[:8]) || !reflect.DeepEqual(firstReentry, secondReentry) {
		return errors.New("clean-v8 MySQL startup did not apply v9 exactly once before the v10 fail-stop boundary")
	}
	return verifyMySQLV8IdentityContinuity(ctx, db, fixture)
}

func verifyMySQLUsersOnlyContentAuthorityTransition(ctx context.Context, db, lockDB *sql.DB) error {
	fixture, err := createMySQLContentProofFixture(ctx, db, false)
	if err != nil {
		return err
	}
	defer fixture.close()
	if err := verifyInstalledMySQLV7Fixture(ctx, db, fixture); err != nil {
		return err
	}
	digest, err := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, fixture.maintenance.ContentAuthorityTransitionOperation(""))
	if err != nil || digest == "" {
		return errors.New("inspecting the users-only MySQL content inventory failed")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}
	if err := migrate.ApplyContentAuthorityTransition(ctx, db, migrate.MySQL, fixture.maintenance.ContentAuthorityTransitionOperation(digest)); err != nil {
		return safeMySQLProofError("applying the users-only MySQL content transition failed", err)
	}
	if err := verifyMySQLContentAuthorityPostconditions(ctx, db, fixture, digest, 0); err != nil {
		return err
	}
	return verifyMySQLSchemaLockReentry(ctx, db, lockDB)
}

func verifyMySQLDirtyContentAuthorityTransition(ctx context.Context, db, lockDB *sql.DB, completed int) error {
	fixture, err := createMySQLContentProofFixture(ctx, db, false)
	if err != nil {
		return err
	}
	defer fixture.close()
	if err := verifyInstalledMySQLV7Fixture(ctx, db, fixture); err != nil {
		return err
	}
	digest, err := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, fixture.maintenance.ContentAuthorityTransitionOperation(""))
	if err != nil || digest == "" {
		return errors.New("preconfirming the dirty-recovery MySQL content inventory failed")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}
	baseTables, err := readMySQLTableNames(ctx, db)
	if err != nil {
		return err
	}
	if err := seedMySQLDirtyContentAuthorityTransition(ctx, db, completed); err != nil {
		return err
	}
	if err := verifyMySQLDirtyContentLedger(ctx, db); err != nil {
		return err
	}
	expectedTables := append(append([]string(nil), baseTables...), mysqlContentV8Tables[:completed]...)
	sort.Strings(expectedTables)
	actualTables, err := readMySQLTableNames(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expectedTables, actualTables) {
		return errors.New("the seeded dirty MySQL v8 schema is not an exact DDL statement prefix")
	}
	if err := verifyMySQLDirtyContentCallbackRows(ctx, db, completed); err != nil {
		return err
	}

	beforeStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrDirtyMigration) {
		return errors.New("ordinary MySQL startup did not fail closed on dirty v8")
	}
	afterStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeStartup, afterStartup) {
		return errors.New("rejected ordinary MySQL startup changed dirty v8")
	}

	inspectCalls, sealCalls := 0, 0
	operation := fixture.maintenance.ContentAuthorityTransitionOperation(digest)
	counted := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			sealCalls++
		} else {
			inspectCalls++
		}
		return operation(ctx, tx, seal)
	}
	if err := migrate.ApplyContentAuthorityTransition(ctx, db, migrate.MySQL, counted); err != nil {
		return safeMySQLProofError("resuming the dirty MySQL content transition failed", err)
	}
	if inspectCalls != 1 || sealCalls != 1 {
		return errors.New("dirty MySQL content recovery did not inspect and seal exactly once")
	}
	if err := verifyMySQLContentAuthorityPostconditions(ctx, db, fixture, digest, 0); err != nil {
		return err
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}
	beforeReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 8)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) {
		return errors.New("recovered dirty-v8 MySQL startup did not stop at the v10 Share transition boundary")
	}
	afterReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 9)
	if err != nil {
		return err
	}
	if len(afterReentry) != 9 || !reflect.DeepEqual(beforeReentry, afterReentry[:8]) {
		return errors.New("recovered dirty-v8 MySQL startup did not preserve the v8 ledger while applying v9")
	}
	return nil
}

func verifyMySQLOutOfOrderContentAuthorityTransitionRejected(ctx context.Context, db, lockDB *sql.DB) error {
	fixture, err := createMySQLContentProofFixture(ctx, db, false)
	if err != nil {
		return err
	}
	defer fixture.close()
	digest, err := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, fixture.maintenance.ContentAuthorityTransitionOperation(""))
	if err != nil || digest == "" {
		return errors.New("inspecting the out-of-order MySQL content inventory failed")
	}
	if err := seedMySQLOutOfOrderContentAuthorityTransition(ctx, db); err != nil {
		return err
	}
	beforeStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrDirtyMigration) {
		return errors.New("ordinary MySQL startup did not fail closed on out-of-order dirty v8")
	}
	afterStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeStartup, afterStartup) {
		return errors.New("rejected ordinary MySQL startup changed out-of-order dirty v8")
	}
	callbackCalled := false
	beforeTransition := afterStartup
	err = migrate.ApplyContentAuthorityTransition(ctx, db, migrate.MySQL, func(context.Context, *sql.Tx, bool) (string, error) {
		callbackCalled = true
		return digest, nil
	})
	if !errors.Is(err, migrate.ErrSchemaDrift) || callbackCalled {
		return errors.New("the MySQL content transition accepted an out-of-order dirty v8 table")
	}
	afterTransition, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeTransition, afterTransition) {
		return errors.New("rejecting an out-of-order dirty MySQL content transition changed the fixture")
	}
	return verifyMySQLSchemaLockReentry(ctx, db, lockDB)
}

func createMySQLContentProofFixture(ctx context.Context, db *sql.DB, resources bool) (*mysqlContentProofFixture, error) {
	if err := createMySQLCatalogPrefix(ctx, db, 7); err != nil {
		return nil, err
	}
	keys, shareKey := mysqlContentProofKeys()
	clock := &mysqlContentProofClock{now: time.Unix(1788000000, 123456000).UTC()}
	hasher, err := password.New(password.Options{Rand: mysqlLegacyTokenProofRandom(0x17)})
	if err != nil {
		return nil, errors.New("creating the MySQL content proof password hasher failed")
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.MySQL, Clock: clock.Now, Random: mysqlLegacyTokenProofRandom(0x29), PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return nil, errors.New("creating the installed-v7 MySQL content manager failed")
	}
	fixture := &mysqlContentProofFixture{manager: manager, clock: clock, keys: keys, shareKey: shareKey}
	fail := func(message string) (*mysqlContentProofFixture, error) {
		fixture.close()
		return nil, errors.New(message)
	}
	adminPassword := []byte("mysql84 content administrator password")
	admin, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{
		Username: "mysql84-content-admin", Password: adminPassword,
		Audit: authn.AuditMetadata{RequestID: "mysql84-content-bootstrap", Source: authn.SourceCLI},
	})
	if err != nil || admin.ID <= 0 {
		return fail("bootstrapping the installed-v7 MySQL content fixture failed")
	}
	adminSession, err := loginMySQLLegacyTokenProofUser(ctx, manager, admin.Username, adminPassword, "mysql84-content-admin-login")
	if err != nil {
		return fail("authenticating the MySQL content administrator failed")
	}
	fixture.adminActor = adminSession.Session.Actor
	userPassword := []byte("mysql84 content ordinary user password")
	user, err := manager.CreateUser(ctx, fixture.adminActor, authn.CreateUserRequest{
		Username: "mysql84-content-user", Password: userPassword,
		Audit: authn.AuditMetadata{RequestID: "mysql84-content-user-create", Source: authn.SourceWeb},
	})
	if err != nil || user.ID <= 0 {
		return fail("creating the ordinary MySQL content user failed")
	}
	userSession, err := loginMySQLLegacyTokenProofUser(ctx, manager, user.Username, userPassword, "mysql84-content-user-login")
	if err != nil {
		return fail("authenticating the ordinary MySQL content user failed")
	}
	fixture.userActor = userSession.Session.Actor
	if resources {
		root, err := os.MkdirTemp("", "gfp-mysql84-content-")
		if err != nil {
			return fail("creating the MySQL content proof intake root failed")
		}
		fixture.intakeRoot = root
		capacity := intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
			return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30}, nil
		})
		service, err := intake.New(root, manager.IntakeStore(), capacity, manager.IntakeAudit(), rand.Reader, intake.Options{})
		if err != nil {
			return fail("constructing the MySQL content proof intake failed")
		}
		fixture.service = service
		fixture.active, err = uploadMySQLContentProofResource(ctx, manager, service, fixture.adminActor, "mysql84-active.bin", "mysql84 active content")
		if err != nil {
			return fail("uploading the active MySQL content fixture failed")
		}
		fixture.deleted, err = uploadMySQLContentProofResource(ctx, manager, service, fixture.userActor, "mysql84-deleted.bin", "mysql84 deleted content")
		if err != nil {
			return fail("uploading the deleted MySQL content fixture failed")
		}
		clock.advance()
		if err := manager.DeleteResource(ctx, fixture.userActor, fixture.deleted.ResourceID, authn.AuditMetadata{RequestID: "mysql84-content-delete", Source: authn.SourceWeb}); err != nil {
			return fail("deleting the MySQL content fixture failed")
		}
	}
	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: migrate.MySQL, Clock: clock.Now, Keys: keys, ShareHMACKey: shareKey,
		Random: rand.Reader, PasswordHasher: hasher, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return fail("constructing installed-v7 MySQL content maintenance failed")
	}
	fixture.maintenance = maintenance
	return fixture, nil
}

func (fixture *mysqlContentProofFixture) close() {
	if fixture == nil {
		return
	}
	if fixture.service != nil {
		_ = fixture.service.Close()
		fixture.service = nil
	}
	if fixture.maintenance != nil {
		_ = fixture.maintenance.Close()
		fixture.maintenance = nil
	}
	if fixture.manager != nil {
		_ = fixture.manager.Close()
		fixture.manager = nil
	}
	if fixture.intakeRoot != "" {
		removeMySQLContentProofRoot(fixture.intakeRoot)
		fixture.intakeRoot = ""
	}
}

func removeMySQLContentProofRoot(root string) {
	// The intake contract has a fixed private layout. Remove its entries in
	// order so cleanup does not recurse through a directory with retained FDs.
	for _, name := range []string{
		filepath.Join(intake.StagedDirectoryName, "*"),
		filepath.Join(intake.TempDirectoryName, "*"),
		intake.StagedDirectoryName,
		intake.TempDirectoryName,
		".gfp-intake-v1",
		".gfp-intake.lock",
	} {
		if strings.HasSuffix(name, "*") {
			matches, err := filepath.Glob(filepath.Join(root, name))
			if err != nil {
				continue
			}
			for _, match := range matches {
				_ = os.Remove(match)
			}
			continue
		}
		_ = os.Remove(filepath.Join(root, name))
	}
	_ = os.Remove(root)
}

func mysqlContentProofKeys() (authn.KeySet, []byte) {
	return authn.KeySet{
		Sessions: authn.HMACKey{ID: "mysql84-content-session", Material: bytes.Repeat([]byte{0x16}, sha256.Size)},
		Tokens:   authn.HMACKey{ID: "mysql84-content-token", Material: bytes.Repeat([]byte{0x27}, sha256.Size)},
		Audit:    authn.HMACKey{ID: "mysql84-content-audit", Material: bytes.Repeat([]byte{0x38}, sha256.Size)},
		CSRF:     authn.HMACKey{ID: "mysql84-content-csrf", Material: bytes.Repeat([]byte{0x49}, sha256.Size)},
	}, bytes.Repeat([]byte{0x5a}, sha256.Size)
}

func uploadMySQLContentProofResource(ctx context.Context, manager *authn.Manager, service *intake.Service, actor authn.Actor, filename, payloadText string) (intake.Result, error) {
	return uploadMySQLContentProofResourceWithMetadata(ctx, manager, service, actor, authn.SourceWeb, "mysql84-content-upload-"+filename, intake.Metadata{}, filename, payloadText)
}

func uploadMySQLContentProofResourceWithMetadata(ctx context.Context, manager *authn.Manager, service *intake.Service, actor authn.Actor, source authn.Source, requestID string, metadata intake.Metadata, filename, payloadText string) (intake.Result, error) {
	bound, err := manager.BindActor(ctx, actor, authn.AuditMetadata{RequestID: requestID, Source: source})
	if err != nil {
		return intake.Result{}, err
	}
	payload := []byte(payloadText)
	size := int64(len(payload))
	return service.Upload(ctx, intake.Request{
		Principal: bound, OriginalFilename: filename, DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload),
		Metadata: metadata,
	})
}

func verifyInstalledMySQLV7Fixture(ctx context.Context, db *sql.DB, fixture *mysqlContentProofFixture) error {
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 7); err != nil {
		return safeMySQLProofError("the installed MySQL v7 content fixture failed schema verification", err)
	}
	if _, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 7); err != nil {
		return err
	}
	if _, err := fixture.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the installed MySQL v7 content fixture failed authenticated audit verification")
	}
	if err := fixture.manager.VerifyCommittedResourceProjection(ctx); err != nil {
		return errors.New("the installed MySQL v7 content fixture failed Resource projection verification")
	}
	return nil
}

func verifyMySQLContentInspectionWriteRejection(ctx context.Context, db, lockDB *sql.DB) error {
	probes := []struct {
		name      string
		statement string
	}{
		{name: "INSERT", statement: `INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES ('mysql84-readonly-insert', X'01', '0', 'user', 'active', 1, 1, 1)`},
		{name: "CREATE TABLE", statement: `CREATE TABLE mysql84_readonly_create_probe (id BIGINT NOT NULL PRIMARY KEY) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`},
		{name: "ALTER TABLE", statement: `ALTER TABLE m1_users ADD COLUMN mysql84_readonly_alter_probe BIGINT NULL`},
		{name: "DROP TABLE", statement: `DROP TABLE m3_api_token_scopes`},
	}
	for _, probe := range probes {
		before, err := readMySQLLegacyTransitionState(ctx, db)
		if err != nil {
			return err
		}
		callbackCalled, rejectedReadOnly := false, false
		_, inspectionErr := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
			callbackCalled = true
			if seal {
				return "", errors.New("read-only inspection unexpectedly requested sealing")
			}
			if _, err := tx.ExecContext(ctx, probe.statement); err == nil {
				return "", errors.New("read-only inspection accepted a permanent write")
			} else if !isMySQLReadOnlyTransactionError(err) {
				return "", errors.New("inspection statement failed for a reason other than MySQL transaction read-only enforcement")
			} else {
				rejectedReadOnly = true
				return "", err
			}
		})
		if inspectionErr == nil || !callbackCalled || !rejectedReadOnly {
			return errors.New("MySQL read-only content inspection did not reject callback " + probe.name)
		}
		after, err := readMySQLLegacyTransitionState(ctx, db)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(before, after) {
			return errors.New("rejected MySQL read-only callback " + probe.name + " changed permanent state")
		}
		if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
			return err
		}
	}
	return nil
}

func isMySQLReadOnlyTransactionError(err error) bool {
	var serverError *mysql.MySQLError
	// go-sql-driver/mysql deliberately maps MySQL 1792 to ErrBadConn when
	// RejectReadOnly is enabled, after closing the connection. DDL needs an
	// application-side guard because MySQL permits implicit-commit DDL inside a
	// READ ONLY transaction.
	return errors.As(err, &serverError) && serverError.Number == 1792 || errors.Is(err, driver.ErrBadConn) || errors.Is(err, migrate.ErrReadOnlyDDL)
}

func verifyMySQLContentAuthorityPostconditions(ctx context.Context, db *sql.DB, fixture *mysqlContentProofFixture, digest string, expectedResources int64) error {
	if _, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 8); err != nil {
		return err
	}
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 8); err != nil {
		return safeMySQLProofError("the transitioned MySQL v8 schema failed prefix verification", err)
	}
	var users, roots, legacyResources, blobs, resources, tags, resourceTags, authorityRows int64
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM m1_users), (SELECT COUNT(*) FROM m4_folders), (SELECT COUNT(*) FROM m2_resources),
		(SELECT COUNT(*) FROM m4_blobs), (SELECT COUNT(*) FROM m4_resources), (SELECT COUNT(*) FROM m4_tags),
		(SELECT COUNT(*) FROM m4_resource_tags), (SELECT COUNT(*) FROM m4_content_authority)`).Scan(
		&users, &roots, &legacyResources, &blobs, &resources, &tags, &resourceTags, &authorityRows); err != nil {
		return errors.New("reading transitioned MySQL content cardinalities failed")
	}
	if users != 2 || roots != users || legacyResources != expectedResources || blobs != expectedResources || resources != expectedResources || tags != 0 || resourceTags != 0 || authorityRows != 1 {
		return errors.New("the transitioned MySQL content cardinalities differ")
	}
	var invalidRoots, invalidMappings int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users u WHERE (SELECT COUNT(*) FROM m4_folders f WHERE f.owner_user_id = u.id AND f.parent_folder_id IS NULL AND f.root_owner_user_id = u.id AND f.name IS NULL AND f.active_name IS NULL AND f.status = 'active' AND f.recycled_at IS NULL) <> 1`).Scan(&invalidRoots); err != nil {
		return errors.New("verifying transitioned MySQL root folders failed")
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m2_resources legacy
		LEFT JOIN m1_upload_intakes intake ON intake.id = legacy.id
		LEFT JOIN m4_folders root ON root.owner_user_id = legacy.owner_id AND root.parent_folder_id IS NULL
		LEFT JOIN m4_blobs content_blob ON content_blob.id = legacy.id AND content_blob.owner_user_id = legacy.owner_id AND content_blob.source_intake_id = legacy.id AND content_blob.storage_key = intake.storage_key AND content_blob.artifact_id = intake.artifact_id AND content_blob.artifact_identity = intake.artifact_identity AND content_blob.size_bytes = intake.expected_size AND content_blob.sha256 = intake.content_sha256 AND content_blob.declared_mime = intake.content_type AND content_blob.detected_mime IS NULL AND content_blob.state = 'accounted'
		LEFT JOIN m4_resources resource ON resource.id = legacy.id AND resource.legacy_m2_resource_id = legacy.id AND resource.owner_user_id = legacy.owner_id AND resource.folder_id = root.id AND resource.blob_id = legacy.id AND resource.name = intake.original_filename AND resource.title = '' AND resource.description = '' AND resource.kind = 'file' AND resource.created_at = legacy.created_at AND resource.updated_at = legacy.updated_at AND ((legacy.status = 'active' AND resource.state = 'active' AND resource.recycled_at IS NULL) OR (legacy.status = 'deleted' AND resource.state = 'recycled' AND resource.recycled_at = legacy.deleted_at))
		WHERE intake.id IS NULL OR root.id IS NULL OR content_blob.id IS NULL OR resource.id IS NULL`).Scan(&invalidMappings); err != nil {
		return errors.New("verifying transitioned MySQL content mappings failed")
	}
	if invalidRoots != 0 || invalidMappings != 0 {
		return errors.New("the transitioned MySQL root or content mapping differs")
	}
	if expectedResources == 2 {
		if err := verifyMySQLContentFixtureResource(ctx, db, fixture.active, authn.ResourceStatusActive); err != nil {
			return err
		}
		if err := verifyMySQLContentFixtureResource(ctx, db, fixture.deleted, authn.ResourceStatusDeleted); err != nil {
			return err
		}
	}
	var storedDigest, legacyState, v2State, authMethod, action, reason, requestID, source string
	var contract, cutoverEvent, updatedAt int64
	var actor sql.NullInt64
	var binding []byte
	if err := db.QueryRowContext(ctx, `SELECT a.contract_version, a.legacy_m2_state, a.v2_state, a.cutover_event_id, a.legacy_inventory_digest, a.projection_binding, a.updated_at,
		e.actor_user_id, e.auth_method, e.action, e.reason, e.request_id, e.source_channel
		FROM m4_content_authority a JOIN m1_audit_events e ON e.event_id = a.cutover_event_id WHERE a.id = 1`).Scan(
		&contract, &legacyState, &v2State, &cutoverEvent, &storedDigest, &binding, &updatedAt,
		&actor, &authMethod, &action, &reason, &requestID, &source); err != nil {
		return errors.New("reading the transitioned MySQL content authority event failed")
	}
	var transitionEvents, rootEvents int64
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM m1_audit_events WHERE action = 'content_authority.transition'),
		(SELECT COUNT(*) FROM m1_audit_events WHERE action = 'folder.root.create')`).Scan(&transitionEvents, &rootEvents); err != nil {
		return errors.New("counting the transitioned MySQL content authority events failed")
	}
	if contract != 1 || legacyState != "projection_only" || v2State != "enabled" || cutoverEvent <= 0 || storedDigest != digest || len(binding) != sha256.Size || updatedAt != fixture.clock.Now().UnixMicro() ||
		actor.Valid || authMethod != "system" || action != "content_authority.transition" || reason != "legacy_resource_projection_cutover" || requestID != "content-authority-transition" || source != "cli" ||
		transitionEvents != 1 || rootEvents != users {
		return errors.New("the transitioned MySQL content authority ledger or event differs")
	}
	if _, err := fixture.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the transitioned MySQL content audit chain failed authenticated verification")
	}
	if err := fixture.manager.VerifyCommittedResourceProjection(ctx); err != nil {
		return errors.New("the transitioned MySQL content Resource projection failed verification")
	}
	return nil
}

func verifyMySQLContentFixtureResource(ctx context.Context, db *sql.DB, result intake.Result, expectedStatus string) error {
	ownerID, err := mysqlContentOwnerID(result)
	if err != nil {
		return err
	}
	var legacyStatus, contentState, legacyIdentity, contentIdentity, name string
	var deletedAt, recycledAt sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT legacy.status, legacy.deleted_at, resource.state, resource.recycled_at,
		intake.artifact_identity, content_blob.artifact_identity, resource.name
		FROM m2_resources legacy JOIN m1_upload_intakes intake ON intake.id = legacy.id
		JOIN m4_blobs content_blob ON content_blob.id = legacy.id JOIN m4_resources resource ON resource.id = legacy.id
		WHERE legacy.id = ? AND legacy.owner_id = ?`, result.ResourceID, ownerID).Scan(
		&legacyStatus, &deletedAt, &contentState, &recycledAt, &legacyIdentity, &contentIdentity, &name); err != nil {
		return errors.New("reading an exact transitioned MySQL content fixture resource failed")
	}
	wantContentState := "active"
	validLifecycle := !deletedAt.Valid && !recycledAt.Valid
	if expectedStatus == authn.ResourceStatusDeleted {
		wantContentState = "recycled"
		validLifecycle = deletedAt.Valid && recycledAt.Valid && deletedAt.Int64 == recycledAt.Int64
	}
	if legacyStatus != expectedStatus || contentState != wantContentState || !validLifecycle ||
		legacyIdentity != result.ArtifactIdentity || contentIdentity != result.ArtifactIdentity || name != result.OriginalFilename {
		return errors.New("an exact transitioned MySQL content fixture resource differs")
	}
	return nil
}

func verifyMySQLV8IdentityContinuity(ctx context.Context, db *sql.DB, fixture *mysqlContentProofFixture) error {
	post, err := verifyMySQLV8MutableContent(ctx, db, fixture)
	if err != nil {
		return err
	}
	var artifactID, legacyIdentity, contentIdentity, contentState string
	if err := db.QueryRowContext(ctx, `SELECT i.artifact_id, i.artifact_identity, b.artifact_identity, r.state
		FROM m1_upload_intakes i JOIN m4_blobs b ON b.id = i.id JOIN m4_resources r ON r.id = i.id WHERE i.id = ?`, post.ResourceID).
		Scan(&artifactID, &legacyIdentity, &contentIdentity, &contentState); err != nil {
		return errors.New("reading the clean-v8 MySQL upload identity failed")
	}
	if artifactID == "" || legacyIdentity != post.ArtifactIdentity || contentIdentity != post.ArtifactIdentity || contentState != "active" {
		return errors.New("the clean-v8 MySQL upload did not preserve identity across projections")
	}
	fixture.clock.advance()
	if err := fixture.manager.DeleteResource(ctx, fixture.adminActor, post.ResourceID, authn.AuditMetadata{RequestID: "mysql84-v8-continuity-delete", Source: authn.SourceWeb}); err != nil {
		return errors.New("deleting through clean MySQL v8 failed")
	}
	var m2Deleted, m4Recycled sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT legacy.deleted_at, resource.recycled_at, intake.artifact_identity, content_blob.artifact_identity, resource.state
		FROM m2_resources legacy JOIN m1_upload_intakes intake ON intake.id = legacy.id JOIN m4_resources resource ON resource.id = legacy.id JOIN m4_blobs content_blob ON content_blob.id = legacy.id WHERE legacy.id = ?`, post.ResourceID).
		Scan(&m2Deleted, &m4Recycled, &legacyIdentity, &contentIdentity, &contentState); err != nil {
		return errors.New("reading the clean-v8 MySQL deleted identity failed")
	}
	if !m2Deleted.Valid || !m4Recycled.Valid || m2Deleted.Int64 != m4Recycled.Int64 || legacyIdentity != post.ArtifactIdentity || contentIdentity != post.ArtifactIdentity || contentState != "recycled" {
		return errors.New("the clean-v8 MySQL delete broke state or identity continuity")
	}

	if err := fixture.service.Close(); err != nil {
		return errors.New("closing the MySQL v8 intake before offline restore failed")
	}
	fixture.service = nil
	results := []intake.Result{fixture.active, fixture.deleted, post}
	priorIdentities := make(map[string]string, len(results))
	for _, result := range results {
		priorIdentities[result.StorageKey] = result.ArtifactIdentity
	}
	if err := replaceMySQLContentProofArtifacts(fixture.intakeRoot, results); err != nil {
		return err
	}
	if _, err := fixture.maintenance.VerifyAuditChain(ctx); err != nil {
		return errors.New("verifying MySQL v8 before restore failed")
	}
	recoveryStore, err := fixture.maintenance.RecoveryStore()
	if err != nil {
		return errors.New("constructing the MySQL v8 restore recovery store failed")
	}
	restoreService, err := intake.New(fixture.intakeRoot, recoveryStore, mysqlContentProofCapacity(), fixture.manager.IntakeAudit(), rand.Reader, intake.Options{})
	if err != nil {
		return errors.New("constructing the MySQL v8 offline restore intake failed")
	}
	fixture.service = restoreService
	if err := restoreService.ReconcileRestoreRecovery(ctx); err != nil {
		return errors.New("reconciling the MySQL v8 restored intake failed")
	}
	if _, err := fixture.maintenance.VerifyAuditChain(ctx); err != nil {
		return errors.New("verifying MySQL v8 after restore recovery failed")
	}
	fixture.clock.advance()
	if err := fixture.maintenance.BeginRestore(ctx); err != nil {
		return errors.New("beginning the MySQL v8 identity restore failed")
	}
	restoreStore, err := fixture.maintenance.RestoreStore()
	if err != nil {
		return errors.New("constructing the MySQL v8 restore store failed")
	}
	records, err := restoreStore.ListRestoreArtifacts(ctx, "")
	if err != nil || len(records) != 3 {
		return errors.New("reading the exact MySQL v8 restore inventory failed")
	}
	for _, record := range records {
		if priorIdentities[record.StorageKey] == "" || record.PriorIdentity != priorIdentities[record.StorageKey] {
			return errors.New("the MySQL v8 restore inventory lost its pre-copy identity")
		}
	}
	if err := restoreService.RebindRestoredArtifacts(ctx, restoreStore); err != nil {
		return errors.New("rebinding the MySQL v8 restored files through the production intake path failed: " + mysqlRestoreRebindErrorClass(err))
	}
	rebound, err := restoreStore.ListRestoreArtifacts(ctx, "")
	if err != nil || len(rebound) != len(records) {
		return errors.New("reading the rebound MySQL v8 restore inventory failed")
	}
	for _, record := range rebound {
		if record.PriorIdentity == priorIdentities[record.StorageKey] {
			return errors.New("a copied MySQL v8 restored file retained its old native identity")
		}
		var m2Status string
		if err := db.QueryRowContext(ctx, `SELECT intake.artifact_identity, content_blob.artifact_identity, legacy.status, resource.state
			FROM m1_upload_intakes intake JOIN m4_blobs content_blob ON content_blob.id = intake.id JOIN m2_resources legacy ON legacy.id = intake.id JOIN m4_resources resource ON resource.id = intake.id WHERE intake.id = ?`, record.ResourceID).
			Scan(&legacyIdentity, &contentIdentity, &m2Status, &contentState); err != nil {
			return errors.New("reading a rebound MySQL v8 identity failed")
		}
		wantState := "active"
		if m2Status == authn.ResourceStatusDeleted {
			wantState = "recycled"
		}
		if legacyIdentity != record.PriorIdentity || contentIdentity != record.PriorIdentity || contentState != wantState {
			return errors.New("a MySQL v8 restore did not preserve identity and lifecycle continuity")
		}
		var restoreEvents, markerRestored int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN action = 'upload.restore_rebind' AND JSON_UNQUOTE(JSON_EXTRACT(after_json, '$.marker_restored')) = 'true' THEN 1 ELSE 0 END), 0)
			FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action IN ('upload.restore_rebind.prepare', 'upload.restore_rebind')`, record.StorageKey).
			Scan(&restoreEvents, &markerRestored); err != nil || restoreEvents != 2 || markerRestored != 1 {
			return errors.New("a MySQL v8 restored file did not durably recreate its marker through one prepare/commit pair")
		}
		blob, err := restoreService.OpenVerifiedBlob(ctx, intake.BlobDescriptor{
			StorageKey: record.StorageKey, ArtifactID: record.ArtifactID, ArtifactIdentity: record.PriorIdentity, Size: record.Size, SHA256: record.SHA256,
		})
		if err != nil {
			return errors.New("opening a rebound MySQL v8 restored file failed")
		}
		read, readErr := io.Copy(io.Discard, blob)
		closeErr := blob.Close()
		if readErr != nil || closeErr != nil || read != record.Size {
			return errors.New("reading a rebound MySQL v8 restored file failed")
		}
	}
	fixture.clock.advance()
	if err := fixture.maintenance.FinalizeRestore(ctx, "mysql84-content-admin", []byte("new mysql84 content recovery password")); err != nil {
		return errors.New("finalizing the MySQL v8 identity restore failed")
	}
	if err := fixture.maintenance.VerifyRestoreComplete(ctx); err != nil {
		return errors.New("the finalized MySQL v8 identity restore failed verification")
	}
	var resetCount int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users WHERE username = 'mysql84-content-user' AND reset_required = '1' AND auth_version > 1`).Scan(&resetCount); err != nil || resetCount != 1 {
		return errors.New("the MySQL ordinary restored account was not marked for password reset")
	}
	for _, entry := range []struct{ username, oldPassword string }{
		{"mysql84-content-admin", "mysql84 content administrator password"},
		{"mysql84-content-user", "mysql84 content ordinary user password"},
	} {
		preauth, err := fixture.manager.BeginLogin(ctx, authn.AuditMetadata{RequestID: "mysql84-old-restore-password", Source: authn.SourceCLI})
		if err != nil {
			return errors.New("starting the old-password MySQL v8 restore check failed")
		}
		if _, err := fixture.manager.Login(ctx, authn.LoginRequest{Username: entry.username, Password: []byte(entry.oldPassword), PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: authn.AuditMetadata{RequestID: "mysql84-old-restore-password", Source: authn.SourceCLI}}); !errors.Is(err, authn.ErrInvalidCredentials) {
			return errors.New("a restored MySQL v8 snapshot password still authenticates")
		}
	}
	if _, err := fixture.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the restored MySQL v8 audit chain failed normal verification")
	}
	return nil
}

func verifyMySQLV8MutableContent(ctx context.Context, db *sql.DB, fixture *mysqlContentProofFixture) (intake.Result, error) {
	const (
		filename                 = "mysql84-v8-continuity.bin"
		payload                  = "mysql84 v8 continuity"
		uploadTitle              = "MySQL 8.4 intake title"
		uploadDescription        = "MySQL 8.4 intake description"
		replacementName          = "mysql84-v8-replaced.bin"
		replacementTitle         = "MySQL 8.4 replacement title"
		replacementDescription   = "MySQL 8.4 replacement description"
		tokenRequestID           = "mysql84-v8-token-create"
		tokenAuthenticateID      = "mysql84-v8-token-authenticate"
		uploadRequestID          = "mysql84-v8-token-upload"
		tagReplaceRequestID      = "mysql84-v8-tag-replace"
		folderReplaceRequestID   = "mysql84-v8-folder-replace"
		resourceReplaceRequestID = "mysql84-v8-resource-replace"
		tagDeleteRequestID       = "mysql84-v8-tag-delete"
	)
	root, err := fixture.manager.GetRootFolder(ctx, fixture.adminActor)
	if err != nil || root.ID <= 0 || root.OwnerUserID != fixture.adminActor.UserID() || root.ParentFolderID != nil || root.Name != "" {
		return intake.Result{}, errors.New("reading the clean-v8 MySQL root Folder failed")
	}

	fixture.clock.advance()
	parent, err := fixture.manager.CreateFolder(ctx, fixture.adminActor, authn.CreateFolderRequest{
		ParentFolderID: root.ID, Name: "mysql84-v8-parent", Audit: authn.AuditMetadata{RequestID: "mysql84-v8-parent-create", Source: authn.SourceWeb},
	})
	if err != nil || parent.ID <= 0 || parent.ParentFolderID == nil || *parent.ParentFolderID != root.ID {
		return intake.Result{}, errors.New("creating the clean-v8 MySQL parent Folder failed")
	}
	fixture.clock.advance()
	target, err := fixture.manager.CreateFolder(ctx, fixture.adminActor, authn.CreateFolderRequest{
		ParentFolderID: parent.ID, Name: "mysql84-v8-target", Audit: authn.AuditMetadata{RequestID: "mysql84-v8-target-create", Source: authn.SourceWeb},
	})
	if err != nil || target.ID <= 0 || target.ParentFolderID == nil || *target.ParentFolderID != parent.ID {
		return intake.Result{}, errors.New("creating the clean-v8 MySQL target Folder failed")
	}

	fixture.clock.advance()
	upperTag, err := fixture.manager.CreateTag(ctx, fixture.adminActor, authn.CreateTagRequest{
		Name: "MySQL84", Audit: authn.AuditMetadata{RequestID: "mysql84-v8-upper-tag-create", Source: authn.SourceWeb},
	})
	if err != nil || upperTag.ID <= 0 {
		return intake.Result{}, errors.New("creating the clean-v8 MySQL uppercase Tag failed")
	}
	fixture.clock.advance()
	lowerTag, err := fixture.manager.CreateTag(ctx, fixture.adminActor, authn.CreateTagRequest{
		Name: "mysql84", Audit: authn.AuditMetadata{RequestID: "mysql84-v8-lower-tag-create", Source: authn.SourceWeb},
	})
	if err != nil || lowerTag.ID <= 0 || lowerTag.ID == upperTag.ID {
		return intake.Result{}, errors.New("creating the case-distinct clean-v8 MySQL Tag failed")
	}
	fixture.clock.advance()
	tagReplaceAt := fixture.clock.Now().UnixMicro()
	lowerTag, err = fixture.manager.ReplaceTag(ctx, fixture.adminActor, authn.ReplaceTagRequest{
		TagID: lowerTag.ID, Name: "mysql84-renamed", Audit: authn.AuditMetadata{RequestID: tagReplaceRequestID, Source: authn.SourceWeb},
	})
	if err != nil || lowerTag.Name != "mysql84-renamed" {
		return intake.Result{}, errors.New("renaming the case-distinct clean-v8 MySQL Tag failed")
	}

	fixture.clock.advance()
	credentials, err := fixture.manager.CreateTokenV2(ctx, fixture.adminActor, authn.CreateTokenV2Request{
		Name: "mysql84-v8-uploader", Scopes: []authn.TokenScope{authn.TokenScopeUploadFile}, ExpiresAt: fixture.clock.Now().Add(time.Hour),
		Audit: authn.AuditMetadata{RequestID: tokenRequestID, Source: authn.SourceWeb},
	})
	if err != nil || !strings.HasPrefix(credentials.Secret, "gfp_v2_") || credentials.Metadata.ID <= 0 || credentials.Metadata.UserID != fixture.adminActor.UserID() ||
		len(credentials.Metadata.Scopes) != 1 || credentials.Metadata.Scopes[0] != authn.TokenScopeUploadFile {
		return intake.Result{}, errors.New("creating the clean-v8 MySQL gfp_v2 upload credential failed")
	}
	fixture.clock.advance()
	principal, err := fixture.manager.AuthenticateTokenV2(ctx, credentials.Secret, authn.AuditMetadata{RequestID: tokenAuthenticateID, Source: authn.SourceAPI}, authn.TokenScopeUploadFile)
	if err != nil || principal.TokenID != credentials.Metadata.ID || principal.UserID != fixture.adminActor.UserID() || len(principal.Scopes) != 1 || principal.Scopes[0] != authn.TokenScopeUploadFile {
		return intake.Result{}, errors.New("authenticating the clean-v8 MySQL gfp_v2 upload credential failed")
	}

	uploadTagIDs := []int64{upperTag.ID}
	sort.Slice(uploadTagIDs, func(left, right int) bool { return uploadTagIDs[left] < uploadTagIDs[right] })
	uploadMetadata := intake.Metadata{FolderID: target.ID, Title: uploadTitle, Description: uploadDescription, TagIDs: uploadTagIDs}
	fixture.clock.advance()
	uploadAt := fixture.clock.Now().UnixMicro()
	result, err := uploadMySQLContentProofResourceWithMetadata(ctx, fixture.manager, fixture.service, principal.Actor, authn.SourceAPI, uploadRequestID, uploadMetadata, filename, payload)
	if err != nil || result.ResourceID <= 0 || !reflect.DeepEqual(result.Metadata, uploadMetadata) {
		return intake.Result{}, errors.New("uploading mutable content through the clean-v8 MySQL intake failed")
	}
	uploaded, err := fixture.manager.GetUploadedResourceV2(ctx, principal.Actor, result.ResourceID)
	if err != nil || uploaded.ID != result.ResourceID || uploaded.OwnerUserID != fixture.adminActor.UserID() || uploaded.FolderID != target.ID ||
		uploaded.BlobID != result.ResourceID || uploaded.Name != filename || uploaded.Title != uploadTitle || uploaded.Description != uploadDescription ||
		uploaded.Kind != "file" || uploaded.State != "active" || uploaded.SizeBytes != result.Size || uploaded.SHA256 != result.SHA256 ||
		len(uploaded.Tags) != 1 || uploaded.Tags[0].ID != upperTag.ID {
		return intake.Result{}, errors.New("reading exact clean-v8 MySQL uploaded Resource metadata failed")
	}

	fixture.clock.advance()
	folderReplaceAt := fixture.clock.Now().UnixMicro()
	target, err = fixture.manager.ReplaceFolder(ctx, fixture.adminActor, authn.ReplaceFolderRequest{
		FolderID: target.ID, ParentFolderID: root.ID, Name: "mysql84-v8-moved", Audit: authn.AuditMetadata{RequestID: folderReplaceRequestID, Source: authn.SourceWeb},
	})
	if err != nil || target.ParentFolderID == nil || *target.ParentFolderID != root.ID || target.Name != "mysql84-v8-moved" {
		return intake.Result{}, errors.New("moving and renaming the clean-v8 MySQL target Folder failed")
	}
	replacementTagIDs := []int64{lowerTag.ID, upperTag.ID}
	sort.Slice(replacementTagIDs, func(left, right int) bool { return replacementTagIDs[left] < replacementTagIDs[right] })
	fixture.clock.advance()
	resourceReplaceAt := fixture.clock.Now().UnixMicro()
	replaced, err := fixture.manager.ReplaceResourceV2(ctx, fixture.adminActor, authn.ReplaceResourceV2Request{
		ResourceID: result.ResourceID, FolderID: parent.ID, Name: replacementName, Title: replacementTitle, Description: replacementDescription,
		TagIDs: replacementTagIDs, Audit: authn.AuditMetadata{RequestID: resourceReplaceRequestID, Source: authn.SourceWeb},
	})
	if err != nil || replaced.FolderID != parent.ID || replaced.Name != replacementName || replaced.Title != replacementTitle || replaced.Description != replacementDescription ||
		len(replaced.Tags) != 2 || replaced.Tags[0].ID != replacementTagIDs[0] || replaced.Tags[1].ID != replacementTagIDs[1] {
		return intake.Result{}, errors.New("replacing exact clean-v8 MySQL Resource metadata failed")
	}

	fixture.clock.advance()
	tagDeleteAt := fixture.clock.Now().UnixMicro()
	if err := fixture.manager.DeleteTag(ctx, fixture.adminActor, authn.DeleteTagRequest{
		TagID: upperTag.ID, Audit: authn.AuditMetadata{RequestID: tagDeleteRequestID, Source: authn.SourceWeb},
	}); err != nil {
		return intake.Result{}, errors.New("deleting an associated clean-v8 MySQL Tag failed")
	}
	remaining, err := fixture.manager.GetResourceV2(ctx, fixture.adminActor, result.ResourceID)
	if err != nil || remaining.ID != result.ResourceID || remaining.State != "active" || remaining.FolderID != parent.ID || remaining.Name != replacementName ||
		remaining.Title != replacementTitle || remaining.Description != replacementDescription || len(remaining.Tags) != 1 || remaining.Tags[0].ID != lowerTag.ID {
		return intake.Result{}, errors.New("the clean-v8 MySQL Resource or its remaining Tag association was lost")
	}
	if tag, err := fixture.manager.GetTag(ctx, fixture.adminActor, lowerTag.ID); err != nil || tag.ID != lowerTag.ID || tag.Name != lowerTag.Name {
		return intake.Result{}, errors.New("the other clean-v8 MySQL Tag did not remain after associated Tag deletion")
	}
	if _, err := fixture.manager.GetTag(ctx, fixture.adminActor, upperTag.ID); !errors.Is(err, authn.ErrNotFound) {
		return intake.Result{}, errors.New("the deleted clean-v8 MySQL Tag remained addressable")
	}

	type auditProvenance struct {
		actorID   int64
		occurred  int64
		method    string
		target    string
		action    string
		result    string
		reason    string
		requestID string
		source    string
	}
	uploadRows, err := db.QueryContext(ctx, `SELECT actor_user_id, occurred_at, auth_method, target_id, action, result, reason, request_id, source_channel
		FROM m1_audit_events WHERE (target_type = 'upload' AND target_id = ? AND action = 'upload.committed')
		OR (target_type = 'resource_v2' AND target_id = ? AND action = 'resource_v2.initialize') ORDER BY event_id`, result.StorageKey, strconv.FormatInt(result.ResourceID, 10))
	if err != nil {
		return intake.Result{}, errors.New("reading clean-v8 MySQL upload provenance failed")
	}
	uploadEvents := make([]auditProvenance, 0, 2)
	for uploadRows.Next() {
		var event auditProvenance
		if err := uploadRows.Scan(&event.actorID, &event.occurred, &event.method, &event.target, &event.action, &event.result, &event.reason, &event.requestID, &event.source); err != nil {
			_ = uploadRows.Close()
			return intake.Result{}, errors.New("scanning clean-v8 MySQL upload provenance failed")
		}
		uploadEvents = append(uploadEvents, event)
	}
	if err := uploadRows.Err(); err != nil {
		_ = uploadRows.Close()
		return intake.Result{}, errors.New("iterating clean-v8 MySQL upload provenance failed")
	}
	if err := uploadRows.Close(); err != nil {
		return intake.Result{}, errors.New("closing clean-v8 MySQL upload provenance rows failed")
	}
	resourceID := strconv.FormatInt(result.ResourceID, 10)
	if len(uploadEvents) != 2 || uploadEvents[0] != (auditProvenance{
		actorID: fixture.adminActor.UserID(), occurred: uploadAt, method: string(authn.AuthMethodAPIToken), target: result.StorageKey,
		action: "upload.committed", result: "success", reason: "upload_committed", requestID: uploadRequestID, source: string(authn.SourceAPI),
	}) || uploadEvents[1] != (auditProvenance{
		actorID: fixture.adminActor.UserID(), occurred: uploadAt, method: string(authn.AuthMethodAPIToken), target: resourceID,
		action: "resource_v2.initialize", result: "success", reason: "resource_v2_initialized", requestID: uploadRequestID, source: string(authn.SourceAPI),
	}) {
		return intake.Result{}, errors.New("the clean-v8 MySQL upload did not retain exact API-token provenance")
	}

	replaceRows, err := db.QueryContext(ctx, `SELECT actor_user_id, occurred_at, auth_method, target_id, action, result, reason, request_id, source_channel FROM m1_audit_events
		WHERE (target_type = 'tag' AND target_id = ? AND action = 'tag.replace')
		OR (target_type = 'folder' AND target_id = ? AND action = 'folder.replace')
		OR (target_type = 'resource_v2' AND target_id = ? AND action = 'resource_v2.replace') ORDER BY event_id`,
		strconv.FormatInt(lowerTag.ID, 10), strconv.FormatInt(target.ID, 10), resourceID)
	if err != nil {
		return intake.Result{}, errors.New("reading clean-v8 MySQL replace provenance failed")
	}
	replaceEvents := make([]auditProvenance, 0, 4)
	for replaceRows.Next() {
		var event auditProvenance
		if err := replaceRows.Scan(&event.actorID, &event.occurred, &event.method, &event.target, &event.action, &event.result, &event.reason, &event.requestID, &event.source); err != nil {
			_ = replaceRows.Close()
			return intake.Result{}, errors.New("scanning clean-v8 MySQL replace provenance failed")
		}
		replaceEvents = append(replaceEvents, event)
	}
	if err := replaceRows.Err(); err != nil {
		_ = replaceRows.Close()
		return intake.Result{}, errors.New("iterating clean-v8 MySQL replace provenance failed")
	}
	if err := replaceRows.Close(); err != nil {
		return intake.Result{}, errors.New("closing clean-v8 MySQL replace provenance rows failed")
	}
	sessionEvent := func(occurred int64, target, action, reason, requestID string) auditProvenance {
		return auditProvenance{actorID: fixture.adminActor.UserID(), occurred: occurred, method: string(authn.AuthMethodSession), target: target,
			action: action, result: "success", reason: reason, requestID: requestID, source: string(authn.SourceWeb)}
	}
	wantReplaceEvents := []auditProvenance{
		sessionEvent(tagReplaceAt, strconv.FormatInt(lowerTag.ID, 10), "tag.replace", "tag_replaced", tagReplaceRequestID),
		sessionEvent(folderReplaceAt, strconv.FormatInt(target.ID, 10), "folder.replace", "folder_replaced", folderReplaceRequestID),
		sessionEvent(resourceReplaceAt, resourceID, "resource_v2.replace", "resource_v2_replaced", resourceReplaceRequestID),
		sessionEvent(tagDeleteAt, resourceID, "resource_v2.replace", "resource_v2_replaced", tagDeleteRequestID),
	}
	if !reflect.DeepEqual(replaceEvents, wantReplaceEvents) {
		return intake.Result{}, errors.New("the clean-v8 MySQL mutable-content replace events differ")
	}

	if _, err := fixture.manager.VerifyAuditChain(ctx); err != nil {
		return intake.Result{}, errors.New("the mutable clean-v8 MySQL audit chain failed authenticated verification")
	}
	if err := fixture.manager.VerifyCommittedResourceProjection(ctx); err != nil {
		return intake.Result{}, errors.New("the mutable clean-v8 MySQL Resource projection failed verification")
	}
	beforeStartup, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 9)
	if err != nil {
		return intake.Result{}, err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) {
		return intake.Result{}, errors.New("mutable clean-v9 MySQL startup did not stop at the v10 Share transition boundary")
	}
	afterStartup, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 9)
	if err != nil {
		return intake.Result{}, err
	}
	if !reflect.DeepEqual(beforeStartup, afterStartup) {
		return intake.Result{}, errors.New("clean-v9 MySQL startup reentry changed the ledger after mutable content operations")
	}
	return result, nil
}

func mysqlRestoreRebindErrorClass(err error) string {
	for _, candidate := range []struct {
		name   string
		target error
	}{
		{name: "unsafe_storage", target: intake.ErrUnsafeStorage},
		{name: "verification", target: intake.ErrVerification},
		{name: "audit", target: authn.ErrAuditIntegrity},
		{name: "store", target: intake.ErrStore},
		{name: "unknown", target: intake.ErrRestoreRebindUnknown},
	} {
		if errors.Is(err, candidate.target) {
			return candidate.name
		}
	}
	if errors.Is(err, intake.ErrInvalidRequest) {
		return "invalid_request"
	}
	return "other"
}

func mysqlContentProofCapacity() intake.CapacityChecker {
	return intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30}, nil
	})
}

func replaceMySQLContentProofArtifacts(root string, results []intake.Result) error {
	staged := filepath.Join(root, intake.StagedDirectoryName)
	temporaryPaths := make([]string, 0, len(results))
	cleanup := func() {
		for _, path := range temporaryPaths {
			_ = os.Remove(path)
		}
	}
	for _, result := range results {
		path := filepath.Join(staged, result.StorageKey)
		temporary := path + ".restored-copy"
		temporaryPaths = append(temporaryPaths, temporary)
		source, err := os.Open(path)
		if err != nil {
			cleanup()
			return errors.New("opening a MySQL v8 artifact for restore copy failed")
		}
		target, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			_ = source.Close()
			cleanup()
			return errors.New("creating a MySQL v8 restored artifact copy failed")
		}
		_, copyErr := io.Copy(target, source)
		syncErr := target.Sync()
		closeTargetErr := target.Close()
		closeSourceErr := source.Close()
		if copyErr != nil || syncErr != nil || closeTargetErr != nil || closeSourceErr != nil {
			cleanup()
			return errors.New("copying a MySQL v8 restored artifact failed")
		}
	}
	for _, result := range results {
		path := filepath.Join(staged, result.StorageKey)
		temporary := path + ".restored-copy"
		if err := os.Rename(temporary, path); err != nil {
			cleanup()
			return errors.New("replacing a MySQL v8 artifact with its restore copy failed")
		}
	}
	directory, err := os.Open(staged)
	if err != nil {
		return errors.New("opening the MySQL v8 restored staged directory failed")
	}
	syncErr := directory.Sync()
	closeErr := directory.Close()
	if syncErr != nil || closeErr != nil {
		return errors.New("syncing the MySQL v8 restored staged directory failed")
	}
	return nil
}

func verifyMySQLSchemaLockReentry(ctx context.Context, db, competitorDB *sql.DB) error {
	holder, err := db.Conn(ctx)
	if err != nil {
		return errors.New("reserving the MySQL schema-lock holder connection failed")
	}
	defer holder.Close()
	competitor, err := competitorDB.Conn(ctx)
	if err != nil {
		return errors.New("reserving the MySQL schema-lock competitor connection failed")
	}
	defer competitor.Close()
	const lock = `CONCAT('gfp-schema-', LEFT(SHA2(DATABASE(), 256), 53))`
	var holderID, competitorID int64
	if err := holder.QueryRowContext(ctx, `SELECT CONNECTION_ID()`).Scan(&holderID); err != nil || holderID <= 0 {
		return errors.New("reading the MySQL schema-lock holder identity failed")
	}
	if err := competitor.QueryRowContext(ctx, `SELECT CONNECTION_ID()`).Scan(&competitorID); err != nil || competitorID <= 0 || competitorID == holderID {
		return errors.New("the MySQL schema-lock proof did not reserve two independent connections")
	}
	var free, acquired, blocked, released, transferred, blockedAfterTransfer, releasedAfterTransfer sql.NullInt64
	if err := holder.QueryRowContext(ctx, `SELECT IS_FREE_LOCK(`+lock+`)`).Scan(&free); err != nil || !free.Valid || free.Int64 != 1 {
		return errors.New("the MySQL schema advisory lock was not released")
	}
	if err := holder.QueryRowContext(ctx, `SELECT GET_LOCK(`+lock+`, 0)`).Scan(&acquired); err != nil || !acquired.Valid || acquired.Int64 != 1 {
		return errors.New("the released MySQL schema advisory lock could not be reentered")
	}
	if err := competitor.QueryRowContext(ctx, `SELECT GET_LOCK(`+lock+`, 0)`).Scan(&blocked); err != nil || !blocked.Valid || blocked.Int64 != 0 {
		return errors.New("a competing MySQL connection acquired the held schema advisory lock")
	}
	if err := holder.QueryRowContext(ctx, `SELECT RELEASE_LOCK(`+lock+`)`).Scan(&released); err != nil || !released.Valid || released.Int64 != 1 {
		return errors.New("the reentered MySQL schema advisory lock could not be released")
	}
	if err := competitor.QueryRowContext(ctx, `SELECT GET_LOCK(`+lock+`, 0)`).Scan(&transferred); err != nil || !transferred.Valid || transferred.Int64 != 1 {
		return errors.New("the MySQL schema advisory lock could not transfer after release")
	}
	if err := holder.QueryRowContext(ctx, `SELECT GET_LOCK(`+lock+`, 0)`).Scan(&blockedAfterTransfer); err != nil || !blockedAfterTransfer.Valid || blockedAfterTransfer.Int64 != 0 {
		return errors.New("the former MySQL schema-lock holder reacquired a transferred lock")
	}
	if err := competitor.QueryRowContext(ctx, `SELECT RELEASE_LOCK(`+lock+`)`).Scan(&releasedAfterTransfer); err != nil || !releasedAfterTransfer.Valid || releasedAfterTransfer.Int64 != 1 {
		return errors.New("the transferred MySQL schema advisory lock could not be released")
	}
	return nil
}

func differentMySQLContentDigest(digest string) string {
	if digest == "" {
		return strings.Repeat("0", sha256.Size*2)
	}
	prefix := "0"
	if digest[0] == '0' {
		prefix = "1"
	}
	return prefix + digest[1:]
}

func seedMySQLDirtyContentAuthorityTransition(ctx context.Context, db *sql.DB, completed int) error {
	if completed < 0 || completed > len(mysqlContentV8Tables) {
		return errors.New("the requested dirty MySQL content prefix is invalid")
	}
	catalog := migrate.Catalog()
	if len(catalog) < 8 {
		return errors.New("the MySQL catalog has no content authority transition")
	}
	migration := catalog[7]
	statements, err := migration.Statements(migrate.MySQL)
	if err != nil || len(statements) != len(mysqlContentV8Tables) {
		return errors.New("reading the MySQL content authority statements failed")
	}
	checksum, err := migration.Checksum(migrate.MySQL)
	if err != nil {
		return errors.New("computing the MySQL content authority checksum failed")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
		return errors.New("seeding the dirty MySQL content transition marker failed")
	}
	for _, statement := range statements[:completed] {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return errors.New("seeding the dirty MySQL content DDL prefix failed")
		}
	}
	return nil
}

func seedMySQLOutOfOrderContentAuthorityTransition(ctx context.Context, db *sql.DB) error {
	if err := seedMySQLDirtyContentAuthorityTransition(ctx, db, 0); err != nil {
		return err
	}
	statements, err := migrate.Catalog()[7].Statements(migrate.MySQL)
	if err != nil || len(statements) != len(mysqlContentV8Tables) {
		return errors.New("reading the out-of-order MySQL content statement failed")
	}
	if _, err := db.ExecContext(ctx, statements[len(statements)-1]); err != nil {
		return errors.New("seeding the out-of-order MySQL content table failed")
	}
	return nil
}

func verifyMySQLDirtyContentLedger(ctx context.Context, db *sql.DB) error {
	ledger, err := readMigrationLedger(ctx, db)
	if err != nil {
		return err
	}
	catalog := migrate.Catalog()
	if len(ledger) != 8 || len(catalog) < 8 {
		return errors.New("dirty MySQL content recovery does not have an exact v8 ledger")
	}
	if err := verifyMigrationLedgerRows(ledger[:7], catalog[:7]); err != nil {
		return err
	}
	checksum, err := catalog[7].Checksum(migrate.MySQL)
	if err != nil {
		return errors.New("computing the dirty MySQL content checksum failed")
	}
	row := ledger[7]
	if row.version != catalog[7].Version() || row.name != catalog[7].Name() || row.checksum != checksum || row.dirty != 1 || row.appliedAt <= 0 {
		return errors.New("the dirty MySQL content ledger row is not the exact catalog row")
	}
	return nil
}

func verifyMySQLDirtyContentCallbackRows(ctx context.Context, db *sql.DB, completed int) error {
	for _, table := range mysqlContentV8Tables[:completed] {
		var rows int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&rows); err != nil || rows != 0 {
			return errors.New("the dirty MySQL content DDL prefix contains callback rows")
		}
	}
	var transitionEvents, rootEvents int64
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM m1_audit_events WHERE action = 'content_authority.transition'),
		(SELECT COUNT(*) FROM m1_audit_events WHERE action = 'folder.root.create')`).Scan(&transitionEvents, &rootEvents); err != nil || transitionEvents != 0 || rootEvents != 0 {
		return errors.New("the dirty MySQL content fixture contains callback audit events")
	}
	return nil
}

func mysqlContentOwnerID(result intake.Result) (int64, error) {
	ownerID, err := strconv.ParseInt(result.OwnerID, 10, 64)
	if err != nil || ownerID <= 0 {
		return 0, errors.New("the MySQL content fixture owner ID is invalid")
	}
	return ownerID, nil
}
