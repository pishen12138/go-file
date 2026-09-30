package authn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/migrate"
)

func TestShareAuthorityAuditSchemaIsCanonical(t *testing.T) {
	actor := int64(1)
	after := map[string]interface{}{
		"binding":                strings.Repeat("a", sha256.Size*2),
		"contract_version":       shareAuthorityContractVersion,
		"inventory_digest":       strings.Repeat("b", sha256.Size*2),
		"legacy_share_id_cutoff": int64(0),
		"legacy_state":           "disabled",
		"updated_at":             int64(1),
		"v2_state":               "enabled",
	}
	tests := []struct {
		name   string
		record auditRecord
		want   error
	}{
		{
			name: "offline",
			record: auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: shareAuthorityRequestID, Source: SourceCLI}, Event: auditEvent{
				TargetType: shareAuthorityTarget, TargetID: "1", Action: shareAuthorityAction, Result: "success", Reason: shareAuthorityReason,
				Before: map[string]interface{}{}, After: after,
			}},
		},
		{
			name: "fresh cli",
			record: auditRecord{ActorUserID: &actor, AuthMethod: AuthMethodBootstrap, Metadata: AuditMetadata{RequestID: "fresh-cli-request", Source: SourceCLI}, Event: auditEvent{
				TargetType: shareAuthorityTarget, TargetID: "1", Action: shareAuthorityAction, Result: "success", Reason: shareAuthorityFreshReason,
				Before: map[string]interface{}{}, After: after,
			}},
		},
		{
			name: "fresh web",
			record: auditRecord{ActorUserID: &actor, AuthMethod: AuthMethodBootstrap, Metadata: AuditMetadata{RequestID: "fresh-web-request", Source: SourceWeb}, Event: auditEvent{
				TargetType: shareAuthorityTarget, TargetID: "1", Action: shareAuthorityAction, Result: "success", Reason: shareAuthorityFreshReason,
				Before: map[string]interface{}{}, After: after,
			}},
		},
		{
			name: "fresh illegal source",
			record: auditRecord{ActorUserID: &actor, AuthMethod: AuthMethodBootstrap, Metadata: AuditMetadata{RequestID: "fresh-api-request", Source: SourceAPI}, Event: auditEvent{
				TargetType: shareAuthorityTarget, TargetID: "1", Action: shareAuthorityAction, Result: "success", Reason: shareAuthorityFreshReason,
				Before: map[string]interface{}{}, After: after,
			}},
			want: ErrInvalidAuditEvent,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, _, _, err := canonicalAuditEvent(1, time.UnixMicro(1), test.record)
			if !errors.Is(err, test.want) {
				t.Fatalf("canonicalAuditEvent() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestShareAuthorityDigestAndBindingVectors(t *testing.T) {
	manager := &Manager{keys: KeySet{Audit: HMACKey{ID: "audit-vector", Material: bytes.Repeat([]byte{0x5a}, 32)}}}
	inventory := shareAuthorityInventory{
		cutoff: 9,
		shares: []shareProjection{{
			ID: 9, ResourceID: 7, CreatorUserID: 5, TokenHMAC: bytes.Repeat([]byte{0x3c}, 32), KeyID: shareHMACKeyID,
			ExpiresAt: sql.NullInt64{Int64: 23, Valid: true}, CreatedAt: 11, UpdatedAt: 17, RevokedAt: sql.NullInt64{Int64: 17, Valid: true},
		}},
	}
	digest := manager.shareAuthorityInventoryDigest(inventory, 13, bytes.Repeat([]byte{0xa5}, 32))
	if digest != "b17292f97d9b1ad09b3a141e62bf22e090af450bc9e1b4d63c1b08fe119ad117" {
		t.Fatalf("Share inventory digest = %q", digest)
	}
	authority := shareAuthorityProjection{
		ContractVersion: shareAuthorityContractVersion, LegacyState: "disabled", V2State: "enabled", CutoverEventID: 14,
		LegacyCutoff: 9, InventoryDigest: digest, UpdatedAt: 29,
	}
	if binding := hex.EncodeToString(manager.shareAuthorityBinding(authority)); binding != "3d733eb98839996c845d9a55e4b4529acf049c33603356f0b9fe8811ae6e2e34" {
		t.Fatalf("Share authority binding = %q", binding)
	}
}

func TestFreshV10BootstrapEstablishesShareAuthority(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 10)
	admin := bootstrapAdmin(t, environment)

	wantRows := map[string]int64{"m6_share_authority": 1}
	for _, table := range []string{
		"m6_shares", "m6_share_download_policies", "m6_share_counters", "m6_runtime_instances",
		"m6_transfer_attempts", "m6_share_access_events", "m6_share_authority",
	} {
		var rows int64
		if err := environment.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if rows != wantRows[table] {
			t.Fatalf("fresh v10 %s rows = %d, want %d", table, rows, wantRows[table])
		}
	}
	var actor, cutoff, transitions int64
	var method, reason, source string
	if err := environment.db.QueryRow(`SELECT actor_user_id, auth_method, reason, source_channel FROM m1_audit_events WHERE action = ?`, shareAuthorityAction).
		Scan(&actor, &method, &reason, &source); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT legacy_share_id_cutoff FROM m6_share_authority WHERE id = 1`).Scan(&cutoff); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = ?`, shareAuthorityAction).Scan(&transitions); err != nil {
		t.Fatal(err)
	}
	if actor != admin.ID || method != string(AuthMethodBootstrap) || reason != shareAuthorityFreshReason || source != string(SourceCLI) || cutoff != 0 || transitions != 1 {
		t.Fatalf("fresh authority actor=%d method=%q reason=%q source=%q cutoff=%d events=%d", actor, method, reason, source, cutoff, transitions)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(fresh v10) error = %v", err)
	}
}

func TestShareAuthorityTransitionInspectMismatchApplyAndTamper(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 9)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "share authority.txt")
	share, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare() error = %v", err)
	}

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	auditsBefore := auditEventCount(t, environment.db)
	operation := maintenance.ShareAuthorityTransitionOperation("")
	digest, err := migrate.InspectShareAuthorityTransition(context.Background(), environment.db, migrate.SQLite, operation)
	if err != nil {
		t.Fatalf("InspectShareAuthorityTransition() error = %v", err)
	}
	second, err := migrate.InspectShareAuthorityTransition(context.Background(), environment.db, migrate.SQLite, operation)
	if err != nil || second != digest || !validLowerHex(digest, sha256.Size*2) {
		t.Fatalf("second Share inspection = %q, %v; want deterministic %q", second, err, digest)
	}
	assertShareTransitionV9Unchanged(t, environment, auditsBefore)

	wrong := strings.Repeat("0", sha256.Size*2)
	if wrong == digest {
		wrong = strings.Repeat("1", sha256.Size*2)
	}
	if err := migrate.ApplyShareAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ShareAuthorityTransitionOperation(wrong)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ApplyShareAuthorityTransition(mismatch) error = %v, want ErrInvalidInput", err)
	}
	assertShareTransitionV9Unchanged(t, environment, auditsBefore)

	if err := migrate.ApplyShareAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ShareAuthorityTransitionOperation(digest)); err != nil {
		t.Fatalf("ApplyShareAuthorityTransition() error = %v", err)
	}
	var cutoff, authorityRows, transitions int64
	var storedDigest string
	if err := environment.db.QueryRow(`SELECT legacy_share_id_cutoff, legacy_inventory_digest FROM m6_share_authority WHERE id = 1`).Scan(&cutoff, &storedDigest); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m6_share_authority`).Scan(&authorityRows); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = ?`, shareAuthorityAction).Scan(&transitions); err != nil {
		t.Fatal(err)
	}
	if cutoff != share.Metadata.ID || storedDigest != digest || authorityRows != 1 || transitions != 1 {
		t.Fatalf("sealed authority cutoff=%d digest=%q rows=%d events=%d", cutoff, storedDigest, authorityRows, transitions)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(transitioned) error = %v", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), share.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(legacy after cutoff) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ListShares(context.Background(), session.Session.Actor, resource.ID, 0, 20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListShares(legacy after cutoff) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("CreateShare(legacy after cutoff) error = %v, want ErrNotFound", err)
	}
	if err := environment.manager.RevokeShare(context.Background(), session.Session.Actor, share.Metadata.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeShare(legacy after cutoff) error = %v, want ErrNotFound", err)
	}
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource(after cutoff) error = %v", err)
	}
	var legacyRevoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, share.Metadata.ID).Scan(&legacyRevoked); err != nil {
		t.Fatal(err)
	}
	if legacyRevoked.Valid {
		t.Fatalf("legacy Share was rewritten after cutoff: revoked_at=%d", legacyRevoked.Int64)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(resource delete after cutoff) error = %v", err)
	}
	if err := migrate.ApplyShareAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.ShareAuthorityTransitionOperation(digest)); !errors.Is(err, migrate.ErrShareAuthorityTransitionComplete) {
		t.Fatalf("second ApplyShareAuthorityTransition() error = %v, want complete", err)
	}

	tampered := strings.Repeat("f", sha256.Size*2)
	if tampered == digest {
		tampered = strings.Repeat("e", sha256.Size*2)
	}
	if _, err := environment.db.Exec(`UPDATE m6_share_authority SET legacy_inventory_digest = ? WHERE id = 1`, tampered); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(tampered digest) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestShareV2ResolvesResourceMigratedFromV7(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 7)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	resource := insertStagedResource(t, environment, admin.ID, 73)
	ctx := context.Background()
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	if err := migrate.Apply(ctx, environment.db, migrate.SQLite); !errors.Is(err, migrate.ErrContentAuthorityTransitionRequired) {
		t.Fatalf("v7 startup error = %v, want content transition", err)
	}
	contentDigest, err := migrate.InspectContentAuthorityTransition(ctx, environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.ApplyContentAuthorityTransition(ctx, environment.db, migrate.SQLite, maintenance.ContentAuthorityTransitionOperation(contentDigest)); err != nil {
		t.Fatal(err)
	}
	if err := migrate.Apply(ctx, environment.db, migrate.SQLite); !errors.Is(err, migrate.ErrShareAuthorityTransitionRequired) {
		t.Fatalf("v8 startup error = %v, want Share transition", err)
	}
	shareDigest, err := migrate.InspectShareAuthorityTransition(ctx, environment.db, migrate.SQLite, maintenance.ShareAuthorityTransitionOperation(""))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.ApplyShareAuthorityTransition(ctx, environment.db, migrate.SQLite, maintenance.ShareAuthorityTransitionOperation(shareDigest)); err != nil {
		t.Fatal(err)
	}
	var modernEvents int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'resource_v2' AND target_id = ?`, strconv.FormatInt(resource.ID, 10)).Scan(&modernEvents); err != nil || modernEvents != 0 {
		t.Fatalf("migrated Resource v2 events = %d, %v; want zero", modernEvents, err)
	}
	created, err := environment.manager.CreateShareV2(ctx, session.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: resource.ID, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := environment.manager.GetShareV2Metadata(ctx, created.Token)
	if err != nil || metadata.Name == nil || *metadata.Name != resource.OriginalFilename || metadata.TargetID != resource.ID {
		t.Fatalf("migrated Resource Share metadata = %+v, %v", metadata, err)
	}
	descriptor, err := environment.manager.ResolveShareV2Download(ctx, created.Token, 0)
	if err != nil || descriptor.ResourceID != resource.ID || descriptor.ArtifactIdentity != resource.ArtifactIdentity {
		t.Fatalf("migrated Resource Share download probe = %+v, %v", descriptor, err)
	}
	root, err := environment.manager.GetRootFolder(ctx, session.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	folderShare, err := environment.manager.CreateShareV2(ctx, session.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetFolder, TargetID: root.ID, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := environment.manager.ListShareV2Entries(ctx, folderShare.Token, ShareV2EntriesQuery{})
	if err != nil || len(entries.Files) != 1 || entries.Files[0].ResourceID != resource.ID {
		t.Fatalf("migrated Resource Folder Share entries = %+v, %v", entries, err)
	}
	if _, err := environment.manager.ResolveShareV2Download(ctx, folderShare.Token, resource.ID); err != nil {
		t.Fatalf("migrated Resource Folder Share download probe error = %v", err)
	}
}

func assertShareTransitionV9Unchanged(t *testing.T, environment testEnvironment, auditsBefore int64) {
	t.Helper()
	var latest, m6Tables int64
	if err := environment.db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&latest); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name LIKE 'm6_%'`).Scan(&m6Tables); err != nil {
		t.Fatal(err)
	}
	if latest != 9 || m6Tables != 0 || auditEventCount(t, environment.db) != auditsBefore {
		t.Fatalf("failed Share transition changed latest=%d m6_tables=%d audits=%d want_audits=%d", latest, m6Tables, auditEventCount(t, environment.db), auditsBefore)
	}
}
