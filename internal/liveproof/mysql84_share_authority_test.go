//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"go-file/internal/authn"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/startup"
)

var mysqlShareV10Tables = []string{
	"m6_shares",
	"m6_share_download_policies",
	"m6_share_counters",
	"m6_runtime_instances",
	"m6_transfer_attempts",
	"m6_share_access_events",
	"m6_share_authority",
}

type mysqlShareAuthorityProofFixture struct {
	content *mysqlContentProofFixture
	share   authn.ShareCredentials
}

func verifyMySQLShareAuthorityTransitionMatrix(ctx context.Context, db, lockDB *sql.DB) error {
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLCleanShareAuthorityTransition(ctx, db, lockDB); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	for completed := 0; completed <= len(mysqlShareV10Tables); completed++ {
		if err := verifyMySQLDirtyShareAuthorityTransition(ctx, db, lockDB, completed); err != nil {
			return err
		}
		if err := resetMySQLProofDatabase(ctx, db); err != nil {
			return err
		}
	}
	if err := verifyMySQLOutOfOrderShareAuthorityTransition(ctx, db, lockDB); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLFreshV10ShareAuthority(ctx, db); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	return verifyEmptyMySQLDatabase(ctx, db)
}

func verifyMySQLCleanShareAuthorityTransition(ctx context.Context, db, lockDB *sql.DB) error {
	fixture, err := createMySQLShareAuthorityProofFixture(ctx, db)
	if err != nil {
		return err
	}
	defer fixture.close()
	if err := verifyMySQLV9ShareFixture(ctx, db, fixture); err != nil {
		return err
	}

	beforeStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) {
		return errors.New("ordinary MySQL startup did not require the installed-v9 Share authority transition")
	}
	afterStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeStartup, afterStartup) {
		return errors.New("rejected ordinary MySQL startup changed the installed-v9 Share fixture")
	}

	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}
	inspection := fixture.content.maintenance.ShareAuthorityTransitionOperation("")
	inspectCalls, sealCalls := 0, 0
	countedInspection := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			sealCalls++
		} else {
			inspectCalls++
		}
		return inspection(ctx, tx, seal)
	}
	firstDigest, err := migrate.InspectShareAuthorityTransition(ctx, db, migrate.MySQL, countedInspection)
	if err != nil || firstDigest == "" {
		return errors.New("the first authenticated MySQL Share inspection failed")
	}
	secondDigest, err := migrate.InspectShareAuthorityTransition(ctx, db, migrate.MySQL, countedInspection)
	if err != nil || firstDigest != secondDigest || inspectCalls != 2 || sealCalls != 0 {
		return errors.New("the authenticated MySQL Share inspection was not deterministic and read-only")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}

	wrongKeys := fixture.content.keys
	wrongKeys.Audit.Material = bytes.Repeat([]byte{0x7f}, sha256.Size)
	wrongMaintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: migrate.MySQL, Clock: fixture.content.clock.Now, Keys: wrongKeys, ShareHMACKey: fixture.content.shareKey,
		SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return errors.New("constructing wrong-key MySQL Share maintenance failed")
	}
	_, wrongKeyErr := migrate.InspectShareAuthorityTransition(ctx, db, migrate.MySQL, wrongMaintenance.ShareAuthorityTransitionOperation(""))
	_ = wrongMaintenance.Close()
	if !errors.Is(wrongKeyErr, authn.ErrAuditIntegrity) {
		return errors.New("wrong-audit-key MySQL Share inspection did not fail audit integrity")
	}

	wrongDigest := differentMySQLShareDigest(firstDigest)
	wrongInspection, wrongSeal := 0, 0
	wrongOperation := fixture.content.maintenance.ShareAuthorityTransitionOperation(wrongDigest)
	countedWrong := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			wrongSeal++
		} else {
			wrongInspection++
		}
		return wrongOperation(ctx, tx, seal)
	}
	beforeWrong, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if err := migrate.ApplyShareAuthorityTransition(ctx, db, migrate.MySQL, countedWrong); !errors.Is(err, authn.ErrInvalidInput) || wrongInspection != 1 || wrongSeal != 0 {
		return errors.New("a wrong confirmed MySQL Share inventory digest was not rejected before sealing")
	}
	afterWrong, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeWrong, afterWrong) {
		return errors.New("wrong confirmed MySQL Share digest changed the fixture")
	}

	inspectCalls, sealCalls = 0, 0
	confirmed := fixture.content.maintenance.ShareAuthorityTransitionOperation(firstDigest)
	countedTransition := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			sealCalls++
		} else {
			inspectCalls++
		}
		return confirmed(ctx, tx, seal)
	}
	if err := migrate.ApplyShareAuthorityTransition(ctx, db, migrate.MySQL, countedTransition); err != nil {
		return safeMySQLProofError("applying the authenticated MySQL Share transition failed", err)
	}
	if inspectCalls != 1 || sealCalls != 1 {
		return errors.New("the MySQL Share transition did not inspect and seal exactly once")
	}
	if err := verifyMySQLSchemaLockReentry(ctx, db, lockDB); err != nil {
		return err
	}
	if err := verifyMySQLShareAuthorityPostconditions(ctx, db, fixture, firstDigest); err != nil {
		return err
	}
	if err := verifyMySQLLegacyShareCutoff(ctx, db, fixture); err != nil {
		return err
	}
	if err := verifyMySQLShareV2RuntimeAuthority(ctx, db, fixture); err != nil {
		return err
	}

	repeatCalled := false
	repeat := func(context.Context, *sql.Tx, bool) (string, error) {
		repeatCalled = true
		return firstDigest, nil
	}
	if _, err := migrate.InspectShareAuthorityTransition(ctx, db, migrate.MySQL, repeat); !errors.Is(err, migrate.ErrShareAuthorityTransitionComplete) || repeatCalled {
		return fmt.Errorf("completed MySQL Share inspection was not callback-free: err=%v callback=%t", err, repeatCalled)
	}
	if err := migrate.ApplyShareAuthorityTransition(ctx, db, migrate.MySQL, repeat); !errors.Is(err, migrate.ErrShareAuthorityTransitionComplete) || repeatCalled {
		return fmt.Errorf("completed MySQL Share transition was not callback-free: err=%v callback=%t", err, repeatCalled)
	}

	var binding []byte
	if err := db.QueryRowContext(ctx, `SELECT projection_binding FROM m6_share_authority WHERE id = 1`).Scan(&binding); err != nil || len(binding) != sha256.Size {
		return errors.New("reading the completed MySQL Share authority binding failed")
	}
	if _, err := db.ExecContext(ctx, `UPDATE m6_share_authority SET projection_binding = UNHEX(REPEAT('7f', 32)) WHERE id = 1`); err != nil {
		return err
	}
	if _, err := fixture.content.manager.VerifyAuditChain(ctx); !errors.Is(err, authn.ErrAuditIntegrity) {
		return errors.New("tampered MySQL Share authority binding was accepted")
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf(`UPDATE m6_share_authority SET projection_binding = UNHEX('%x') WHERE id = 1`, binding)); err != nil {
		return err
	}
	if _, err := fixture.content.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("restored MySQL Share authority binding failed authenticated replay")
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		return safeMySQLProofError("restored MySQL Share authority binding failed startup reentry", err)
	}
	return nil
}

func verifyMySQLDirtyShareAuthorityTransition(ctx context.Context, db, lockDB *sql.DB, completed int) error {
	fixture, err := createMySQLShareAuthorityProofFixture(ctx, db)
	if err != nil {
		return err
	}
	defer fixture.close()
	digest, err := migrate.InspectShareAuthorityTransition(ctx, db, migrate.MySQL, fixture.content.maintenance.ShareAuthorityTransitionOperation(""))
	if err != nil || digest == "" {
		return errors.New("preconfirming the dirty MySQL Share inventory failed")
	}
	if err := seedMySQLDirtyShareAuthorityTransition(ctx, db, completed); err != nil {
		return err
	}
	if err := verifyMySQLDirtyShareLedger(ctx, db, completed); err != nil {
		return err
	}
	before, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrDirtyMigration) {
		return errors.New("ordinary MySQL startup did not fail closed on dirty v10")
	}
	after, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(before, after) {
		return errors.New("rejected ordinary MySQL startup changed dirty v10")
	}
	if err := migrate.ApplyShareAuthorityTransition(ctx, db, migrate.MySQL, fixture.content.maintenance.ShareAuthorityTransitionOperation(digest)); err != nil {
		return safeMySQLProofError("resuming the dirty MySQL Share transition failed", err)
	}
	if err := verifyMySQLShareAuthorityPostconditions(ctx, db, fixture, digest); err != nil {
		return err
	}
	return verifyMySQLSchemaLockReentry(ctx, db, lockDB)
}

func verifyMySQLOutOfOrderShareAuthorityTransition(ctx context.Context, db, lockDB *sql.DB) error {
	fixture, err := createMySQLShareAuthorityProofFixture(ctx, db)
	if err != nil {
		return err
	}
	defer fixture.close()
	digest, err := migrate.InspectShareAuthorityTransition(ctx, db, migrate.MySQL, fixture.content.maintenance.ShareAuthorityTransitionOperation(""))
	if err != nil {
		return errors.New("inspecting the out-of-order MySQL Share inventory failed")
	}
	if err := seedMySQLDirtyShareAuthorityTransition(ctx, db, 0); err != nil {
		return err
	}
	statements, err := migrate.Catalog()[9].Statements(migrate.MySQL)
	if err != nil || len(statements) != len(mysqlShareV10Tables) {
		return errors.New("reading the out-of-order MySQL Share statements failed")
	}
	if _, err := db.ExecContext(ctx, statements[len(statements)-1]); err != nil {
		return errors.New("seeding the out-of-order MySQL Share table failed")
	}
	before, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	called := false
	transitionErr := migrate.ApplyShareAuthorityTransition(ctx, db, migrate.MySQL, func(context.Context, *sql.Tx, bool) (string, error) {
		called = true
		return digest, nil
	})
	if !errors.Is(transitionErr, migrate.ErrSchemaDrift) || called {
		return errors.New("out-of-order dirty MySQL Share DDL was accepted")
	}
	after, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(before, after) {
		return errors.New("rejecting out-of-order dirty MySQL Share DDL changed the fixture")
	}
	return verifyMySQLSchemaLockReentry(ctx, db, lockDB)
}

func createMySQLShareAuthorityProofFixture(ctx context.Context, db *sql.DB) (*mysqlShareAuthorityProofFixture, error) {
	content, err := createMySQLContentProofFixture(ctx, db, true)
	if err != nil {
		return nil, err
	}
	fixture := &mysqlShareAuthorityProofFixture{content: content}
	fail := func(message string) (*mysqlShareAuthorityProofFixture, error) {
		fixture.close()
		return nil, errors.New(message)
	}
	digest, err := migrate.InspectContentAuthorityTransition(ctx, db, migrate.MySQL, content.maintenance.ContentAuthorityTransitionOperation(""))
	if err != nil {
		return fail("inspecting the MySQL Share fixture content inventory failed")
	}
	if err := migrate.ApplyContentAuthorityTransition(ctx, db, migrate.MySQL, content.maintenance.ContentAuthorityTransitionOperation(digest)); err != nil {
		return fail("applying the MySQL Share fixture content transition failed")
	}
	content.clock.advance()
	expires := content.clock.Now().Add(time.Hour)
	share, err := content.manager.CreateShare(ctx, content.adminActor, content.active.ResourceID, &expires, authn.AuditMetadata{RequestID: "mysql84-share-legacy-create", Source: authn.SourceWeb})
	if err != nil || share.Metadata.ID <= 0 || !strings.HasPrefix(share.Token, "gfs_v1_") {
		return fail("creating the legacy MySQL Share fixture failed")
	}
	fixture.share = share
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) {
		return fail("upgrading the MySQL Share fixture to the v9 transition boundary failed")
	}
	return fixture, nil
}

func (fixture *mysqlShareAuthorityProofFixture) close() {
	if fixture != nil && fixture.content != nil {
		fixture.content.close()
		fixture.content = nil
	}
}

func verifyMySQLV9ShareFixture(ctx context.Context, db *sql.DB, fixture *mysqlShareAuthorityProofFixture) error {
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 9); err != nil {
		return safeMySQLProofError("the installed MySQL v9 Share fixture failed schema verification", err)
	}
	if _, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 9); err != nil {
		return err
	}
	if _, err := fixture.content.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the installed MySQL v9 Share fixture failed authenticated audit verification")
	}
	var shares int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m2_resource_shares`).Scan(&shares); err != nil || shares != 1 {
		return errors.New("the installed MySQL v9 Share fixture does not contain exactly one legacy Share")
	}
	return nil
}

func verifyMySQLShareAuthorityPostconditions(ctx context.Context, db *sql.DB, fixture *mysqlShareAuthorityProofFixture, digest string) error {
	if _, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 10); err != nil {
		return err
	}
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 10); err != nil {
		return safeMySQLProofError("the transitioned MySQL v10 Share schema failed live verification", err)
	}
	var legacyShares, authorityRows int64
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM m2_resource_shares), (SELECT COUNT(*) FROM m6_share_authority)`).Scan(&legacyShares, &authorityRows); err != nil {
		return errors.New("reading transitioned MySQL Share cardinalities failed")
	}
	if legacyShares != 1 || authorityRows != 1 {
		return errors.New("the transitioned MySQL Share cardinalities differ")
	}
	for _, table := range mysqlShareV10Tables[:len(mysqlShareV10Tables)-1] {
		var rows int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&rows); err != nil || rows != 0 {
			return errors.New("the offline MySQL Share transition populated " + table)
		}
	}
	var storedDigest, legacyState, v2State, authMethod, action, reason, requestID, source string
	var actor sql.NullInt64
	var cutoff, cutover, updated int64
	if err := db.QueryRowContext(ctx, `SELECT a.legacy_inventory_digest, a.legacy_m2_state, a.v2_state, a.legacy_share_id_cutoff, a.cutover_event_id, a.updated_at, e.actor_user_id, e.auth_method, e.action, e.reason, e.request_id, e.source_channel FROM m6_share_authority a JOIN m1_audit_events e ON e.event_id = a.cutover_event_id WHERE a.id = 1`).Scan(&storedDigest, &legacyState, &v2State, &cutoff, &cutover, &updated, &actor, &authMethod, &action, &reason, &requestID, &source); err != nil {
		return errors.New("reading transitioned MySQL Share authority failed")
	}
	var transitions int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'share_authority.transition'`).Scan(&transitions); err != nil {
		return errors.New("counting transitioned MySQL Share authority events failed")
	}
	if storedDigest != digest || legacyState != "disabled" || v2State != "enabled" || cutoff != fixture.share.Metadata.ID || cutover <= 0 || updated <= 0 || actor.Valid || authMethod != "system" || action != "share_authority.transition" || reason != "legacy_share_authority_disabled" || requestID != "legacy-share-authority-transition" || source != "cli" || transitions != 1 {
		return errors.New("the transitioned MySQL Share authority event or digest differs")
	}
	if _, err := fixture.content.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the transitioned MySQL Share audit chain failed authenticated verification")
	}
	return nil
}

func verifyMySQLLegacyShareCutoff(ctx context.Context, db *sql.DB, fixture *mysqlShareAuthorityProofFixture) error {
	if _, err := fixture.content.manager.ResolveShare(ctx, fixture.share.Token); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("the legacy MySQL Share bearer remained usable after cutoff")
	}
	if _, err := fixture.content.manager.ListShares(ctx, fixture.content.adminActor, fixture.content.active.ResourceID, 0, 20); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("the legacy MySQL Share list remained usable after cutoff")
	}
	if _, err := fixture.content.manager.CreateShare(ctx, fixture.content.adminActor, fixture.content.active.ResourceID, nil, authn.AuditMetadata{RequestID: "mysql84-share-post-cutoff-create", Source: authn.SourceWeb}); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("legacy MySQL Share creation remained usable after cutoff")
	}
	if err := fixture.content.manager.RevokeShare(ctx, fixture.content.adminActor, fixture.share.Metadata.ID, authn.AuditMetadata{RequestID: "mysql84-share-post-cutoff-revoke", Source: authn.SourceWeb}); !errors.Is(err, authn.ErrNotFound) {
		return errors.New("legacy MySQL Share revocation remained usable after cutoff")
	}
	var revokedAt sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, fixture.share.Metadata.ID).Scan(&revokedAt); err != nil || revokedAt.Valid {
		return errors.New("the legacy MySQL Share inventory was rewritten during cutoff")
	}
	return nil
}

func seedMySQLDirtyShareAuthorityTransition(ctx context.Context, db *sql.DB, completed int) error {
	if completed < 0 || completed > len(mysqlShareV10Tables) {
		return errors.New("the requested dirty MySQL Share prefix is invalid")
	}
	migration := migrate.Catalog()[9]
	statements, err := migration.Statements(migrate.MySQL)
	if err != nil || len(statements) != len(mysqlShareV10Tables) {
		return errors.New("reading the MySQL Share authority statements failed")
	}
	checksum, err := migration.Checksum(migrate.MySQL)
	if err != nil {
		return errors.New("computing the MySQL Share authority checksum failed")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
		return errors.New("seeding the dirty MySQL Share transition marker failed")
	}
	for _, statement := range statements[:completed] {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return errors.New("seeding the dirty MySQL Share DDL prefix failed")
		}
	}
	return nil
}

func verifyMySQLDirtyShareLedger(ctx context.Context, db *sql.DB, completed int) error {
	ledger, err := readMigrationLedger(ctx, db)
	if err != nil {
		return err
	}
	if len(ledger) != 10 || ledger[9].dirty != 1 {
		return errors.New("dirty MySQL Share recovery does not have an exact dirty v10 ledger")
	}
	if err := verifyMigrationLedgerRows(ledger[:9], migrate.Catalog()[:9]); err != nil {
		return err
	}
	for _, table := range mysqlShareV10Tables[:completed] {
		var rows int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&rows); err != nil || rows != 0 {
			return errors.New("dirty MySQL Share DDL prefix contains callback data")
		}
	}
	var transitions int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'share_authority.transition'`).Scan(&transitions); err != nil || transitions != 0 {
		return errors.New("dirty MySQL Share fixture contains a callback audit event")
	}
	return nil
}

func verifyMySQLFreshV10ShareAuthority(ctx context.Context, db *sql.DB) error {
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		return errors.New("applying the pristine MySQL v10 catalog failed")
	}
	keys, shareKey := mysqlContentProofKeys()
	hasher, err := password.New(password.Options{Rand: mysqlLegacyTokenProofRandom(0xb1)})
	if err != nil {
		return errors.New("creating the fresh MySQL v10 password hasher failed")
	}
	clock := &mysqlContentProofClock{now: time.Unix(1792000000, 123456000).UTC()}
	manager, err := authn.New(authn.Options{DB: db, Dialect: migrate.MySQL, Clock: clock.Now, Random: mysqlLegacyTokenProofRandom(0xc2), PasswordHasher: hasher, Keys: keys, ShareHMACKey: shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime})
	if err != nil {
		return errors.New("creating the fresh MySQL v10 manager failed")
	}
	defer manager.Close()
	if _, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{Username: "mysql84-fresh-admin", Password: []byte("mysql84 fresh v10 administrator password"), Audit: authn.AuditMetadata{RequestID: "mysql84-fresh-v10-bootstrap", Source: authn.SourceCLI}}); err != nil {
		return errors.New("bootstrapping the fresh MySQL v10 fixture failed")
	}
	if err := migrate.VerifyLiveSchema(ctx, db, migrate.MySQL); err != nil {
		return safeMySQLProofError("the fresh MySQL v10 schema failed live verification", err)
	}
	var m6Rows, authorityRows, transitions int64
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM m6_shares) + (SELECT COUNT(*) FROM m6_share_download_policies) +
		(SELECT COUNT(*) FROM m6_share_counters) + (SELECT COUNT(*) FROM m6_runtime_instances) +
		(SELECT COUNT(*) FROM m6_transfer_attempts) + (SELECT COUNT(*) FROM m6_share_access_events),
		(SELECT COUNT(*) FROM m6_share_authority),
		(SELECT COUNT(*) FROM m1_audit_events WHERE action = 'share_authority.transition')`).Scan(&m6Rows, &authorityRows, &transitions); err != nil {
		return errors.New("reading the fresh MySQL v10 Share inventory failed")
	}
	if m6Rows != 0 || authorityRows != 1 || transitions != 1 {
		return errors.New("fresh MySQL v10 bootstrap did not create only the Share authority singleton")
	}
	var reason, source, method string
	var actor sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT e.reason, e.source_channel, e.auth_method, e.actor_user_id FROM m6_share_authority a JOIN m1_audit_events e ON e.event_id = a.cutover_event_id WHERE a.id = 1`).Scan(&reason, &source, &method, &actor); err != nil {
		return errors.New("reading the fresh MySQL v10 Share bootstrap event failed")
	}
	if reason != "fresh_share_authority_enabled" || source != "cli" || method != "bootstrap" || !actor.Valid || actor.Int64 <= 0 {
		return errors.New("fresh MySQL v10 Share bootstrap event grammar differs")
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("fresh MySQL v10 Share audit replay failed")
	}
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil || lease.InstanceID() == "" || lease.FencingToken() <= 0 || !lease.Healthy() {
		return errors.New("fresh MySQL v10 runtime registration failed")
	}
	if err := lease.Close(); err != nil {
		return errors.New("fresh MySQL v10 runtime release failed")
	}
	var runtimeState string
	var currentMarker sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT state, current_marker FROM m6_runtime_instances WHERE fencing_token = ?`, lease.FencingToken()).Scan(&runtimeState, &currentMarker); err != nil || runtimeState != "released" || currentMarker.Valid {
		return errors.New("fresh MySQL v10 runtime did not durably release its fence")
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("fresh MySQL v10 post-runtime audit replay failed")
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		return errors.New("fresh MySQL v10 migration reentry failed")
	}
	return nil
}

func differentMySQLShareDigest(digest string) string {
	if digest == "" {
		return strings.Repeat("0", sha256.Size*2)
	}
	prefix := "0"
	if digest[0] == '0' {
		prefix = "1"
	}
	return prefix + digest[1:]
}
