package authn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

func TestRestoreProjectionAcceptsOriginalAndDerivativeIndependently(t *testing.T) {
	for _, version := range []int{13, 14} {
		t.Run(strconv.Itoa(version), func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 4, version)
			admin := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
			service := newIntakeService(t, environment)
			resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "original.bin")
			ctx := context.Background()
			if err := verifyRestoreProjection(ctx, environment.db); err != nil {
				t.Fatalf("original restore projection = %v", err)
			}
			if version == 13 {
				return
			}
			bound, err := environment.manager.BindActor(ctx, session.Session.Actor, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}
			var payload bytes.Buffer
			if err := png.Encode(&payload, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
				t.Fatal(err)
			}
			size := int64(payload.Len())
			if _, err := service.Upload(ctx, intake.Request{
				Principal: bound, OriginalFilename: "thumbnail.png", DeclaredMIME: "image/png", ExpectedSize: &size,
				Payload: bytes.NewReader(payload.Bytes()), Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: resource.ID, Kind: "thumbnail", GeneratorVersion: 1, Width: 1, Height: 1}},
			}); err != nil {
				t.Fatal(err)
			}
			if err := verifyRestoreProjection(ctx, environment.db); err != nil {
				t.Fatalf("original plus derivative restore projection = %v", err)
			}
			if _, err := environment.db.Exec(`DELETE FROM resource_derivatives`); err != nil {
				t.Fatal(err)
			}
			if err := verifyRestoreProjection(ctx, environment.db); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("orphaned derivative restore projection = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestRestoreRebindIncludesDerivative(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 14)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "original.bin")
	ctx := context.Background()
	bound, err := environment.manager.BindActor(ctx, session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	var payload bytes.Buffer
	if err := png.Encode(&payload, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	size := int64(payload.Len())
	if _, err := service.Upload(ctx, intake.Request{Principal: bound, OriginalFilename: "thumbnail.png", DeclaredMIME: "image/png", ExpectedSize: &size,
		Payload: bytes.NewReader(payload.Bytes()), Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: resource.ID, Kind: "thumbnail", GeneratorVersion: 1, Width: 1, Height: 1}}}); err != nil {
		t.Fatal(err)
	}
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(ctx); err != nil {
		t.Fatal(err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	records, err := store.ListRestoreArtifacts(ctx, "")
	if err != nil || len(records) != 2 {
		t.Fatalf("restore inventory = %+v, %v", records, err)
	}
	var derivative bool
	for _, record := range records {
		if !record.Derivative {
			prepareAndCommitRestoreArtifact(t, store, record, strings.Repeat("1", 48))
		}
	}
	tx, err := environment.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.verifyCurrentRestoreArtifactsTx(ctx, tx); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("restore coverage without derivative = %v, want ErrAuditIntegrity", err)
	}
	_ = tx.Rollback()
	for index, record := range records {
		derivative = derivative || record.Derivative
		if record.Derivative {
			prepareAndCommitRestoreArtifact(t, store, record, strings.Repeat(strconv.Itoa(index+2), 48))
		}
	}
	if !derivative {
		t.Fatal("derivative absent from restore inventory")
	}
	if err := maintenance.FinalizeRestore(ctx, "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatalf("FinalizeRestore() = %v", err)
	}
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() = %v", err)
	}
}

func TestContentAuthorityAuditSchemaIsCanonical(t *testing.T) {
	record := auditRecord{
		AuthMethod: AuthMethodSystem,
		Metadata:   AuditMetadata{RequestID: contentAuthorityRequestID, Source: SourceCLI},
		Event: auditEvent{
			TargetType: contentAuthorityTarget,
			TargetID:   "1",
			Action:     contentAuthorityAction,
			Result:     "success",
			Reason:     contentAuthorityReason,
			Before:     map[string]interface{}{},
			After: map[string]interface{}{
				"binding":          strings.Repeat("a", sha256.Size*2),
				"contract_version": contentAuthorityContractVersion,
				"inventory_digest": strings.Repeat("b", sha256.Size*2),
				"legacy_state":     "projection_only",
				"updated_at":       int64(1),
				"v2_state":         "enabled",
			},
		},
	}
	if _, _, _, _, err := canonicalAuditEvent(1, time.UnixMicro(1), record); err != nil {
		t.Fatalf("canonicalAuditEvent(content authority) error = %v", err)
	}

	malformed := record
	malformed.Event.After = cloneAuditState(record.Event.After)
	malformed.Event.After["note"] = "not part of the authority contract"
	if _, _, _, _, err := canonicalAuditEvent(1, time.UnixMicro(1), malformed); !errors.Is(err, ErrInvalidAuditEvent) {
		t.Fatalf("canonicalAuditEvent(content authority extra field) error = %v, want ErrInvalidAuditEvent", err)
	}
}

func TestContentAuthorityTransitionInspectMismatchAndApply(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	user, passwordValue := addUser(t, environment, "content-owner", RoleUser)
	active := insertStagedResource(t, environment, admin.ID, 71)
	deleted := insertStagedResource(t, environment, user.ID, 72)
	userSession := beginAndLogin(t, environment, user.Username, passwordValue, SourceWeb)
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), userSession.Session.Actor, deleted.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource() error = %v", err)
	}
	deletedAt := environment.clock.Now()
	deleted.Status = ResourceStatusDeleted
	deleted.UpdatedAt = deletedAt
	deleted.DeletedAt = &deletedAt

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	auditsBefore := auditEventCount(t, environment.db)
	inspect := maintenance.ContentAuthorityTransitionOperation("")
	digest, err := migrate.InspectContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, inspect)
	if err != nil {
		t.Fatalf("InspectContentAuthorityTransition() error = %v", err)
	}
	second, err := migrate.InspectContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, inspect)
	if err != nil || second != digest || !validLowerHex(digest, sha256.Size*2) {
		t.Fatalf("second content inspection = %q, %v; want deterministic %q", second, err, digest)
	}
	assertContentTransitionV7Unchanged(t, environment, auditsBefore)

	wrongDigest := strings.Repeat("0", sha256.Size*2)
	if err := migrate.ApplyContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(wrongDigest)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ApplyContentAuthorityTransition(mismatch) error = %v, want ErrInvalidInput", err)
	}
	assertContentTransitionV7Unchanged(t, environment, auditsBefore)

	if err := migrate.ApplyContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(digest)); err != nil {
		t.Fatalf("ApplyContentAuthorityTransition() error = %v", err)
	}
	assertContentAuthorityMapping(t, environment, active, "active", false)
	assertContentAuthorityMapping(t, environment, deleted, "recycled", true)

	var users, roots, blobs, resources int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_folders`).Scan(&roots); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_blobs`).Scan(&blobs); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_resources`).Scan(&resources); err != nil {
		t.Fatal(err)
	}
	if roots != users || blobs != 2 || resources != 2 {
		t.Fatalf("content inventory users=%d roots=%d blobs=%d resources=%d", users, roots, blobs, resources)
	}

	var contract, cutoverEventID, updatedAt int64
	var legacyState, v2State, storedDigest string
	var binding []byte
	if err := environment.db.QueryRow(`SELECT contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at FROM m4_content_authority WHERE id = 1`).
		Scan(&contract, &legacyState, &v2State, &cutoverEventID, &storedDigest, &binding, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if contract != contentAuthorityContractVersion || legacyState != "projection_only" || v2State != "enabled" || cutoverEventID <= 0 || storedDigest != digest || len(binding) != sha256.Size || updatedAt != environment.clock.Now().UnixMicro() {
		t.Fatalf("content authority contract=%d legacy=%q v2=%q event=%d digest=%q binding=%d updated=%d", contract, legacyState, v2State, cutoverEventID, storedDigest, len(binding), updatedAt)
	}
	var requestID, source, action, reason string
	if err := environment.db.QueryRow(`SELECT request_id, source_channel, action, reason FROM m1_audit_events WHERE event_id = ?`, cutoverEventID).Scan(&requestID, &source, &action, &reason); err != nil {
		t.Fatal(err)
	}
	if requestID != contentAuthorityRequestID || source != string(SourceCLI) || action != contentAuthorityAction || reason != contentAuthorityReason {
		t.Fatalf("content transition event request=%q source=%q action=%q reason=%q", requestID, source, action, reason)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(transitioned) error = %v", err)
	}
	if err := migrate.ApplyContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(digest)); !errors.Is(err, migrate.ErrContentAuthorityTransitionComplete) {
		t.Fatalf("second ApplyContentAuthorityTransition() error = %v, want complete", err)
	}
}

func TestContentAuthorityTransitionAllowsUsersWithoutResources(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	addUser(t, environment, "empty-content-owner", RoleUser)
	applyContentAuthorityTransitionForTest(t, environment)

	var users, roots, blobs, resources int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_folders`).Scan(&roots); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_blobs`).Scan(&blobs); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_resources`).Scan(&resources); err != nil {
		t.Fatal(err)
	}
	if users != 2 || roots != users || blobs != 0 || resources != 0 {
		t.Fatalf("empty content inventory users=%d roots=%d blobs=%d resources=%d", users, roots, blobs, resources)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(empty content) error = %v", err)
	}
}

func TestContentAuthorityHistoricalInventorySurvivesPostCutoverDelete(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	resource := insertStagedResource(t, environment, admin.ID, 74)
	alreadyDeleted := insertStagedResource(t, environment, admin.ID, 75)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, alreadyDeleted.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource(pre-cutover) error = %v", err)
	}
	applyContentAuthorityTransitionForTest(t, environment)
	tx, err := environment.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	var snapshotHead int64
	if err := tx.QueryRow(`SELECT MIN(event_id) - 1 FROM m1_audit_events WHERE action = 'folder.root.create'`).Scan(&snapshotHead); err != nil {
		t.Fatal(err)
	}
	before, err := environment.manager.readResourceProjectionTx(context.Background(), tx, alreadyDeleted.ID)
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, err := environment.manager.singleResourceAuthorityEventTx(context.Background(), tx, "resource", strconv.FormatInt(alreadyDeleted.ID, 10), "'resource.create', 'resource.adopt'")
	if err != nil {
		t.Fatal(err)
	}
	current := before
	current.Status = ResourceStatusActive
	current.DeletedAt = sql.NullInt64{}
	current.UpdatedAt = current.CreatedAt
	historical, err := historicalResourceStatusTx(context.Background(), tx, current, lifecycle, snapshotHead)
	if err != nil || !sameResourceProjection(historical, before) {
		t.Fatalf("historical deleted Resource from current active projection = %v, error %v; want %v", historical, err, before)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var digest string
	if err := environment.db.QueryRow(`SELECT legacy_inventory_digest FROM m4_content_authority WHERE id = 1`).Scan(&digest); err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource(post-cutover) error = %v", err)
	}
	tx, err = environment.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	current, err = environment.manager.readResourceProjectionTx(context.Background(), tx, resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, err = environment.manager.singleResourceAuthorityEventTx(context.Background(), tx, "resource", strconv.FormatInt(resource.ID, 10), "'resource.create', 'resource.adopt'")
	if err != nil {
		t.Fatal(err)
	}
	historical, err = historicalResourceStatusTx(context.Background(), tx, current, lifecycle, snapshotHead)
	if err != nil || historical.Status != ResourceStatusActive || historical.DeletedAt.Valid || historical.UpdatedAt != historical.CreatedAt {
		t.Fatalf("historical active Resource from current deleted projection = %v, error %v", historical, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var after string
	if err := environment.db.QueryRow(`SELECT legacy_inventory_digest FROM m4_content_authority WHERE id = 1`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != digest {
		t.Fatal("historical content inventory changed after post-cutover deletion")
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(post-cutover delete) error = %v", err)
	}
}

func TestFreshV8BootstrapEstablishesContentAuthority(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	admin := bootstrapAdmin(t, environment)

	wantRows := map[string]int64{"m4_folders": 1, "m4_content_authority": 1}
	for _, table := range []string{"m4_folders", "m4_blobs", "m4_resources", "m4_tags", "m4_resource_tags", "m4_content_authority"} {
		var rows int64
		if err := environment.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if rows != wantRows[table] {
			t.Fatalf("fresh v8 %s rows = %d, want %d", table, rows, wantRows[table])
		}
	}
	var rootOwner, rootMarker int64
	if err := environment.db.QueryRow(`SELECT owner_user_id, root_owner_user_id FROM m4_folders WHERE parent_folder_id IS NULL`).Scan(&rootOwner, &rootMarker); err != nil {
		t.Fatal(err)
	}
	if rootOwner != admin.ID || rootMarker != admin.ID {
		t.Fatalf("fresh root owner=%d marker=%d want admin=%d", rootOwner, rootMarker, admin.ID)
	}
	var authorityReason string
	if err := environment.db.QueryRow(`SELECT reason FROM m1_audit_events WHERE action = ?`, contentAuthorityAction).Scan(&authorityReason); err != nil {
		t.Fatal(err)
	}
	if authorityReason != contentAuthorityFreshReason {
		t.Fatalf("fresh authority reason = %q, want %q", authorityReason, contentAuthorityFreshReason)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(fresh v8) error = %v", err)
	}
}

func TestFreshV8NetworkBootstrapEstablishesContentAuthority(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	request := BootstrapNetworkRequest{
		BootstrapRequest: BootstrapRequest{Username: "network-admin", Password: testPassword, Audit: requestAudit(SourceAPI)},
		Secret:           environment.secret,
	}
	admin, err := environment.manager.BootstrapNetwork(context.Background(), request)
	if err != nil {
		t.Fatalf("BootstrapNetwork() error = %v", err)
	}
	var rootOwner int64
	if err := environment.db.QueryRow(`SELECT owner_user_id FROM m4_folders WHERE parent_folder_id IS NULL`).Scan(&rootOwner); err != nil {
		t.Fatal(err)
	}
	var transitionSource string
	if err := environment.db.QueryRow(`SELECT source_channel FROM m1_audit_events WHERE action = ?`, contentAuthorityAction).Scan(&transitionSource); err != nil {
		t.Fatal(err)
	}
	if rootOwner != admin.ID || transitionSource != string(SourceAPI) {
		t.Fatalf("network content authority root/source = %d/%q, want %d/%q", rootOwner, transitionSource, admin.ID, SourceAPI)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(network bootstrap) error = %v", err)
	}
}

func TestContentAuthorityNewUserRootPreservesCutoverSnapshot(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	applyContentAuthorityTransitionForTest(t, environment)
	var digestBefore string
	if err := environment.db.QueryRow(`SELECT legacy_inventory_digest FROM m4_content_authority WHERE id = 1`).Scan(&digestBefore); err != nil {
		t.Fatal(err)
	}

	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	user, err := environment.manager.CreateUser(context.Background(), session.Session.Actor, CreateUserRequest{
		Username: "post-cutover-user", Password: []byte("post cutover user secure password"), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatalf("CreateUser(post cutover) error = %v", err)
	}
	var roots int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_folders WHERE owner_user_id = ? AND parent_folder_id IS NULL AND root_owner_user_id = ?`, user.ID, user.ID).Scan(&roots); err != nil {
		t.Fatal(err)
	}
	var digestAfter string
	if err := environment.db.QueryRow(`SELECT legacy_inventory_digest FROM m4_content_authority WHERE id = 1`).Scan(&digestAfter); err != nil {
		t.Fatal(err)
	}
	if roots != 1 || digestAfter != digestBefore {
		t.Fatalf("post-cutover roots=%d digest changed=%v", roots, digestAfter != digestBefore)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(post-cutover user) error = %v", err)
	}
}

func TestContentAuthorityTransitionApplyCorruptionRollsBack(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	insertStagedResource(t, environment, admin.ID, 73)
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	digest, err := migrate.InspectContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(""))
	if err != nil {
		t.Fatal(err)
	}
	auditsBefore := auditEventCount(t, environment.db)
	base := maintenance.ContentAuthorityTransitionOperation(digest)
	corrupt := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			if _, err := tx.ExecContext(ctx, `UPDATE m2_resources SET updated_at = updated_at + 1 WHERE owner_id = ?`, admin.ID); err != nil {
				return "", err
			}
		}
		return base(ctx, tx, seal)
	}
	if err := migrate.ApplyContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, corrupt); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ApplyContentAuthorityTransition(corrupt seal) error = %v, want ErrAuditIntegrity", err)
	}
	assertContentTransitionV7Unchanged(t, environment, auditsBefore)
}

func TestContentAuthorityTransitionClockRollbackIsAtomic(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	digest, err := migrate.InspectContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(""))
	if err != nil {
		t.Fatal(err)
	}
	auditsBefore := auditEventCount(t, environment.db)
	environment.clock.Set(environment.clock.Now().Add(-time.Microsecond))
	if err := migrate.ApplyContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(digest)); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ApplyContentAuthorityTransition(clock rollback) error = %v, want ErrAuditIntegrity", err)
	}
	assertContentTransitionV7Unchanged(t, environment, auditsBefore)
}

func TestContentAuthorityReplayRejectsTampering(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*testing.T, testEnvironment)
	}{
		{
			name: "m4 root timestamp",
			mutate: func(t *testing.T, environment testEnvironment) {
				if _, err := environment.db.Exec(`UPDATE m4_folders SET created_at = created_at - 1, updated_at = updated_at - 1 WHERE id = (SELECT MIN(id) FROM m4_folders)`); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "m4 root identity",
			mutate: func(t *testing.T, environment testEnvironment) {
				if _, err := environment.db.Exec(`UPDATE m4_folders SET id = id + 100 WHERE id = (SELECT MIN(id) FROM m4_folders)`); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "transition audit event",
			mutate: func(t *testing.T, environment testEnvironment) {
				if _, err := environment.db.Exec(`UPDATE m1_audit_events SET request_id = 'tampered-request' WHERE action = ?`, contentAuthorityAction); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "authority binding",
			mutate: func(t *testing.T, environment testEnvironment) {
				if _, err := environment.db.Exec(`UPDATE m4_content_authority SET projection_binding = ? WHERE id = 1`, bytes.Repeat([]byte{0x7f}, sha256.Size)); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "transition ledger",
			mutate: func(t *testing.T, environment testEnvironment) {
				if _, err := environment.db.Exec(`UPDATE schema_migrations SET dirty = 1 WHERE version = 8`); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newP1TestEnvironment(t, 4)
			bootstrapAdmin(t, environment)
			applyContentAuthorityTransitionForTest(t, environment)
			test.mutate(t, environment)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(%s tamper) error = %v, want ErrAuditIntegrity", test.name, err)
			}
		})
	}
}

func TestContentAuthorityReplayRejectsRechainedSemanticTampering(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*testing.T, testEnvironment) func(*auditRecord)
	}{
		{
			name: "resigned cutover event id",
			setup: func(t *testing.T, environment testEnvironment) func(*auditRecord) {
				bootstrapAdmin(t, environment)
				applyContentAuthorityTransitionForTest(t, environment)
				var authority contentAuthorityProjection
				if err := environment.db.QueryRow(`SELECT contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_inventory_digest, updated_at FROM m4_content_authority WHERE id = 1`).
					Scan(&authority.ContractVersion, &authority.LegacyState, &authority.V2State, &authority.CutoverEventID, &authority.InventoryDigest, &authority.UpdatedAt); err != nil {
					t.Fatal(err)
				}
				authority.CutoverEventID--
				authority.Binding = environment.manager.contentAuthorityBinding(authority)
				if _, err := environment.db.Exec(`UPDATE m4_content_authority SET cutover_event_id = ?, projection_binding = ? WHERE id = 1`, authority.CutoverEventID, authority.Binding); err != nil {
					t.Fatal(err)
				}
				return func(record *auditRecord) {
					if record.Event.Action == contentAuthorityAction {
						record.Event.After["binding"] = hex.EncodeToString(authority.Binding)
					}
				}
			},
		},
		{
			name: "historical inventory head",
			setup: func(t *testing.T, environment testEnvironment) func(*auditRecord) {
				admin := bootstrapAdmin(t, environment)
				beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
				applyContentAuthorityTransitionForTest(t, environment)
				return func(record *auditRecord) {
					if record.Event.Action == "session.login" {
						record.Metadata.RequestID = "rechained-historical-request"
					}
				}
			},
		},
		{
			name: "initial root block",
			setup: func(t *testing.T, environment testEnvironment) func(*auditRecord) {
				bootstrapAdmin(t, environment)
				addUser(t, environment, "root-block-owner", RoleUser)
				tx, err := environment.db.BeginTx(context.Background(), nil)
				if err != nil {
					t.Fatal(err)
				}
				if err := environment.manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), deniedAuditFixture(strings.Repeat("d", sha256.Size*2))); err != nil {
					_ = tx.Rollback()
					t.Fatal(err)
				}
				if err := tx.Commit(); err != nil {
					t.Fatal(err)
				}
				applyContentAuthorityTransitionForTest(t, environment)
				var denial, firstRoot *auditRecord
				return func(record *auditRecord) {
					if denial == nil && record.Event.Action == "auth.denied" && record.Event.TargetID == strings.Repeat("d", sha256.Size*2) {
						denial = record
					}
					if firstRoot == nil && record.Event.Action == "folder.root.create" {
						firstRoot = record
					}
					if denial != nil && firstRoot != nil {
						*denial, *firstRoot = *firstRoot, *denial
						denial, firstRoot = nil, nil
					}
				}
			},
		},
		{
			name: "initial root actor",
			setup: func(t *testing.T, environment testEnvironment) func(*auditRecord) {
				admin := bootstrapAdmin(t, environment)
				applyContentAuthorityTransitionForTest(t, environment)
				return func(record *auditRecord) {
					if record.Event.Action == "folder.root.create" {
						actorID := admin.ID
						record.ActorUserID = &actorID
						record.AuthMethod = AuthMethodSession
					}
				}
			},
		},
		{
			name: "post cutover root pairing",
			setup: func(t *testing.T, environment testEnvironment) func(*auditRecord) {
				admin := bootstrapAdmin(t, environment)
				session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
				applyContentAuthorityTransitionForTest(t, environment)
				user, err := environment.manager.CreateUser(context.Background(), session.Session.Actor, CreateUserRequest{
					Username: "rechained-root-owner", Password: []byte("rechained root owner secure password"), Audit: requestAudit(SourceWeb),
				})
				if err != nil {
					t.Fatal(err)
				}
				return func(record *auditRecord) {
					targetID, ok := auditPositiveDecimal(record.Event.TargetID)
					if record.Event.Action == "membership.assign" && ok && targetID == user.ID {
						record.Metadata.RequestID = "rechained-root-request"
					}
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newP1TestEnvironment(t, 4)
			mutate := test.setup(t, environment)
			tx, err := environment.db.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			rewriteAuditHistoryTx(t, environment, tx, mutate)
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			assertAuditEventsOnlyValid(t, environment)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(%s) error = %v, want ErrAuditIntegrity", test.name, err)
			}
		})
	}
}

func TestContentAuthorityRejectsRechainedResourceDeleteTimestamp(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	resource := insertStagedResource(t, environment, admin.ID, 79)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	applyContentAuthorityTransitionForTest(t, environment)
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	rewriteAuditHistoryAtTx(t, environment, tx, func(occurred *int64, record *auditRecord) {
		if record.Event.Action == "resource.delete" {
			*occurred++
		}
	})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	assertAuditEventsOnlyValid(t, environment)
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(rechained delete timestamp) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestContentAuthorityRejectsRechainedPostP1APITokenResourceCreate(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	resource := insertStagedResource(t, environment, admin.ID, 80)
	applyContentAuthorityTransitionForTest(t, environment)
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	rewriteAuditHistoryTx(t, environment, tx, func(record *auditRecord) {
		resourceCreate := record.Event.TargetID == strconv.FormatInt(resource.ID, 10) && record.Event.Action == "resource.create"
		uploadCommit := record.Event.TargetID == resource.StorageKey && record.Event.Action == "upload.committed"
		if resourceCreate || uploadCommit {
			record.AuthMethod = AuthMethodAPIToken
		}
	})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	assertAuditEventsOnlyValid(t, environment)
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(rechained API-token Resource create) error = %v, want ErrAuditIntegrity", err)
	}
}

func assertAuditEventsOnlyValid(t *testing.T, environment testEnvironment) {
	t.Helper()
	tx, err := environment.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	var headID int64
	var headHash []byte
	if err := tx.QueryRow(`SELECT last_event_id, last_event_hash FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.verifyAuditEventsTx(context.Background(), tx, headID, headHash, false, false); err != nil {
		t.Fatalf("rewritten audit events are not structurally valid: %v", err)
	}
}

func TestContentAuthorityRejectsUnauditedChildFolder(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 8)
	owner := bootstrapAdmin(t, environment)
	var rootID int64
	if err := environment.db.QueryRow(`SELECT id FROM m4_folders WHERE owner_user_id = ? AND parent_folder_id IS NULL`, owner.ID).Scan(&rootID); err != nil {
		t.Fatal(err)
	}
	now := environment.clock.Now().UnixMicro()
	if _, err := environment.db.Exec(`INSERT INTO m4_folders
		(owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at)
		VALUES (?, ?, NULL, 'unaudited', 'unaudited', 'active', ?, ?, NULL)`, owner.ID, rootID, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(unaudited child) error = %v, want ErrAuditIntegrity", err)
	}
	// The migration verifier owns structural integrity; authenticated lifecycle
	// replay belongs to authn and rejects this otherwise valid child Folder.
	if err := migrate.VerifyCatalogPrefixSchema(context.Background(), environment.db, migrate.SQLite, 8); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v8 structurally valid child) error = %v", err)
	}
}

func TestContentAuthorityVerificationRejectsIncompleteV8States(t *testing.T) {
	t.Run("dirty transition", func(t *testing.T) {
		environment := newP1TestEnvironment(t, 4)
		bootstrapAdmin(t, environment)
		migration := migrate.Catalog()[7]
		checksum, err := migration.Checksum(migrate.SQLite)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (8, ?, ?, 1, 1)`, migration.Name(), checksum); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(dirty v8) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("clean unsealed transition", func(t *testing.T) {
		environment := newP1TestEnvironment(t, 4)
		bootstrapAdmin(t, environment)
		migration := migrate.Catalog()[7]
		statements, err := migration.Statements(migrate.SQLite)
		if err != nil {
			t.Fatal(err)
		}
		for _, statement := range statements {
			if _, err := environment.db.Exec(statement); err != nil {
				t.Fatal(err)
			}
		}
		checksum, err := migration.Checksum(migrate.SQLite)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (8, ?, ?, 0, 1)`, migration.Name(), checksum); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyAuditChain(clean unsealed v8) error = %v, want ErrAuditIntegrity", err)
		}
	})
}

func applyContentAuthorityTransitionForTest(t *testing.T, environment testEnvironment) string {
	t.Helper()
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = maintenance.Close() })
	digest, err := migrate.InspectContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(""))
	if err != nil {
		t.Fatalf("InspectContentAuthorityTransition() error = %v", err)
	}
	if err := migrate.ApplyContentAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(digest)); err != nil {
		t.Fatalf("ApplyContentAuthorityTransition() error = %v", err)
	}
	return digest
}

func assertContentTransitionV7Unchanged(t *testing.T, environment testEnvironment, auditsBefore int64) {
	t.Helper()
	var latest, m4Tables int64
	if err := environment.db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&latest); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name LIKE 'm4_%'`).Scan(&m4Tables); err != nil {
		t.Fatal(err)
	}
	if latest != 7 || m4Tables != 0 || auditEventCount(t, environment.db) != auditsBefore {
		t.Fatalf("failed content transition changed latest=%d m4_tables=%d audits=%d want_audits=%d", latest, m4Tables, auditEventCount(t, environment.db), auditsBefore)
	}
}

func assertContentAuthorityMapping(t *testing.T, environment testEnvironment, resource Resource, wantState string, wantRecycled bool) {
	t.Helper()
	var legacyID, ownerID, folderOwner, blobID int64
	var state string
	var recycled sql.NullInt64
	if err := environment.db.QueryRow(`SELECT r.legacy_m2_resource_id, r.owner_user_id, f.owner_user_id, r.blob_id, r.state, r.recycled_at FROM m4_resources r JOIN m4_folders f ON f.id = r.folder_id WHERE r.id = ?`, resource.ID).
		Scan(&legacyID, &ownerID, &folderOwner, &blobID, &state, &recycled); err != nil {
		t.Fatal(err)
	}
	if legacyID != resource.ID || ownerID != resource.OwnerID || folderOwner != resource.OwnerID || blobID != resource.ID || state != wantState || recycled.Valid != wantRecycled {
		t.Fatalf("m4 Resource %d legacy=%d owner=%d folder_owner=%d blob=%d state=%q recycled=%v", resource.ID, legacyID, ownerID, folderOwner, blobID, state, recycled)
	}
	if wantRecycled && (resource.DeletedAt == nil || recycled.Int64 != resource.DeletedAt.UnixMicro()) {
		t.Fatalf("m4 Resource %d recycled_at=%v want %v", resource.ID, recycled, resource.DeletedAt)
	}
	var blobOwner, sourceIntake, size int64
	var storageKey, artifactID, identity string
	var checksum []byte
	if err := environment.db.QueryRow(`SELECT owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256 FROM m4_blobs WHERE id = ?`, resource.ID).
		Scan(&blobOwner, &sourceIntake, &storageKey, &artifactID, &identity, &size, &checksum); err != nil {
		t.Fatal(err)
	}
	if blobOwner != resource.OwnerID || sourceIntake != resource.ID || storageKey != resource.StorageKey || artifactID != resource.ArtifactID || identity != resource.ArtifactIdentity || size != resource.Size || len(checksum) != sha256.Size {
		t.Fatalf("m4 Blob %d owner=%d source=%d storage=%q artifact=%q identity=%q size=%d checksum=%d", resource.ID, blobOwner, sourceIntake, storageKey, artifactID, identity, size, len(checksum))
	}
}
