package authn

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/intake"
)

func TestResourceAccessPaginationAndSessionOnlyListing(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	owner, ownerPassword := addUser(t, environment, "resource-owner", RoleUser)
	other, otherPassword := addUser(t, environment, "other-owner", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, environment, owner.Username, ownerPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)

	oldest := insertStagedResource(t, environment, owner.ID, 1)
	otherResource := insertStagedResource(t, environment, other.ID, 2)
	newest := insertStagedResource(t, environment, owner.ID, 3)

	page, err := environment.manager.ListResources(context.Background(), ownerSession.Session.Actor, 0, 1)
	if err != nil {
		t.Fatalf("ListResources(owner first page) error = %v", err)
	}
	if len(page.Resources) != 1 || page.Resources[0].ID != newest.ID || !page.HasMore || page.NextBeforeID != newest.ID {
		t.Fatalf("owner first page = %+v", page)
	}
	page, err = environment.manager.ListResources(context.Background(), ownerSession.Session.Actor, page.NextBeforeID, 1)
	if err != nil {
		t.Fatalf("ListResources(owner second page) error = %v", err)
	}
	if len(page.Resources) != 1 || page.Resources[0].ID != oldest.ID || page.HasMore || page.NextBeforeID != 0 {
		t.Fatalf("owner second page = %+v", page)
	}

	adminPage, err := environment.manager.ListResources(context.Background(), adminSession.Session.Actor, 0, 10)
	if err != nil {
		t.Fatalf("ListResources(admin) error = %v", err)
	}
	if got := resourceIDs(adminPage.Resources); fmt.Sprint(got) != fmt.Sprint([]int64{newest.ID, otherResource.ID, oldest.ID}) {
		t.Fatalf("admin resource IDs = %v", got)
	}

	resource, err := environment.manager.GetResource(context.Background(), ownerSession.Session.Actor, oldest.ID)
	if err != nil {
		t.Fatalf("GetResource(owner) error = %v", err)
	}
	if resource != oldest {
		t.Fatalf("GetResource(owner) = %+v, want %+v", resource, oldest)
	}
	encoded, err := json.Marshal(resource)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range []string{resource.StorageKey, resource.ArtifactID, resource.ArtifactIdentity} {
		if bytes.Contains(encoded, []byte(descriptor)) {
			t.Fatalf("serialized resource exposes blob descriptor: %s", encoded)
		}
	}
	if _, err := environment.manager.GetResource(context.Background(), otherSession.Session.Actor, oldest.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetResource(non-owner) error = %v, want ErrNotFound", err)
	}
	if err := environment.manager.DeleteResource(context.Background(), otherSession.Session.Actor, oldest.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteResource(non-owner) error = %v, want ErrNotFound", err)
	}
	if resource, err := environment.manager.GetResource(context.Background(), adminSession.Session.Actor, otherResource.ID); err != nil || resource.ID != otherResource.ID {
		t.Fatalf("GetResource(admin) = %+v, %v", resource, err)
	}

	token := createToken(t, environment, ownerSession.Session.Actor, "resource-list", []Scope{ScopeUpload}, nil)
	tokenActor := authenticateToken(t, environment, token.Token, ScopeUpload).Actor
	if _, err := environment.manager.ListResources(context.Background(), tokenActor, 0, 10); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("ListResources(API token) error = %v, want ErrPermissionDenied", err)
	}
}

func TestDeleteResourceAuditFailureRollsBackResourceAndShares(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertStagedResource(t, environment, owner.ID, 20)
	credentials, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare() error = %v", err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER fail_resource_delete_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'resource.delete' BEGIN SELECT RAISE(ABORT, 'injected audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrAudit) {
		t.Fatalf("DeleteResource() error = %v, want ErrAudit", err)
	}
	var status string
	var revoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT status FROM m2_resources WHERE id = ?`, resource.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, credentials.Metadata.ID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if status != ResourceStatusActive || revoked.Valid {
		t.Fatalf("failed audited delete persisted resource/share state = %q/%v", status, revoked)
	}
}

func TestShareLifecycleExpirationDeletionAndAuditRedaction(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	owner, ownerPassword := addUser(t, environment, "share-owner", RoleUser)
	other, otherPassword := addUser(t, environment, "share-other", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, environment, owner.Username, ownerPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)
	resource := insertStagedResource(t, environment, owner.ID, 10)

	if _, err := environment.manager.CreateShare(context.Background(), otherSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("CreateShare(non-owner) error = %v, want ErrNotFound", err)
	}
	expires := environment.clock.Now().Add(time.Hour)
	credentials, err := environment.manager.CreateShare(context.Background(), ownerSession.Session.Actor, resource.ID, &expires, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare(owner) error = %v", err)
	}
	if len(credentials.Token) != len(sharePrefix)+43 || !strings.HasPrefix(credentials.Token, sharePrefix) || credentials.Metadata.ResourceID != resource.ID || credentials.Metadata.ExpiresAt == nil || !credentials.Metadata.ExpiresAt.Equal(expires) {
		t.Fatalf("CreateShare() = %+v", credentials)
	}
	secret, err := parseShareToken(credentials.Token)
	if err != nil {
		t.Fatalf("parseShareToken(created token) error = %v", err)
	}
	var storedMAC []byte
	var keyID string
	if err := environment.db.QueryRow(`SELECT token_hmac, key_id FROM m2_resource_shares WHERE id = ?`, credentials.Metadata.ID).Scan(&storedMAC, &keyID); err != nil {
		t.Fatal(err)
	}
	if len(storedMAC) != 32 || keyID != shareHMACKeyID || !bytes.Equal(storedMAC, environment.manager.shareTokenHMAC(secret)) || bytes.Contains(storedMAC, []byte(credentials.Token)) {
		t.Fatalf("stored share credential = %x/%q", storedMAC, keyID)
	}

	shares, err := environment.manager.ListShares(context.Background(), ownerSession.Session.Actor, resource.ID)
	if err != nil || len(shares) != 1 || shares[0].ID != credentials.Metadata.ID || shares[0].RevokedAt != nil {
		t.Fatalf("ListShares(owner) = %+v, %v", shares, err)
	}
	if _, err := environment.manager.ListShares(context.Background(), otherSession.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListShares(non-owner) error = %v, want ErrNotFound", err)
	}
	if resolved, err := environment.manager.ResolveShare(context.Background(), credentials.Token); err != nil || resolved != resource {
		t.Fatalf("ResolveShare(valid) = %+v, %v", resolved, err)
	}
	environment.clock.Set(credentials.Metadata.CreatedAt.Add(-time.Microsecond))
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ResolveShare(clock rollback) error = %v, want ErrAuditIntegrity", err)
	}
	environment.clock.Set(credentials.Metadata.CreatedAt)

	beforeGuesses := auditEventCount(t, environment.db)
	invalidTokens := []string{"", credentials.Token + "=", "GFS_v1_" + credentials.Token[len(sharePrefix):], credentials.Token[:len(credentials.Token)-1] + differentBase64URL(credentials.Token[len(credentials.Token)-1])}
	for _, token := range invalidTokens {
		if _, err := environment.manager.ResolveShare(context.Background(), token); !errors.Is(err, ErrNotFound) {
			t.Errorf("ResolveShare(%q) error = %v, want ErrNotFound", token, err)
		}
	}
	if afterGuesses := auditEventCount(t, environment.db); afterGuesses != beforeGuesses {
		t.Fatalf("invalid guesses appended %d audit events", afterGuesses-beforeGuesses)
	}

	environment.clock.Set(expires.Add(-time.Microsecond))
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); err != nil {
		t.Fatalf("ResolveShare(one microsecond before expiry) error = %v", err)
	}
	environment.clock.Set(expires)
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(at exact expiry) error = %v, want ErrNotFound", err)
	}
	environment.clock.Set(expires.Add(time.Microsecond))
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(after expiry) error = %v, want ErrNotFound", err)
	}
	environment.clock.Set(expires.Add(-time.Hour))
	if err := environment.manager.RevokeShare(context.Background(), otherSession.Session.Actor, credentials.Metadata.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeShare(non-owner) error = %v, want ErrNotFound", err)
	}
	if err := environment.manager.RevokeShare(context.Background(), adminSession.Session.Actor, credentials.Metadata.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeShare(expired) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(expired after clock rollback) error = %v, want ErrNotFound", err)
	}

	revokeCredentials, err := environment.manager.CreateShare(context.Background(), ownerSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare(for revocation) error = %v", err)
	}
	if err := environment.manager.RevokeShare(context.Background(), adminSession.Session.Actor, revokeCredentials.Metadata.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("RevokeShare(admin) error = %v", err)
	}
	if err := environment.manager.RevokeShare(context.Background(), adminSession.Session.Actor, revokeCredentials.Metadata.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeShare(already revoked) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), revokeCredentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(revoked) error = %v, want ErrNotFound", err)
	}

	deleteCredentials, err := environment.manager.CreateShare(context.Background(), ownerSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare(no expiry) error = %v", err)
	}
	deleteAt := environment.clock.Now()
	if err := environment.manager.DeleteResource(context.Background(), ownerSession.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource(owner) error = %v", err)
	}
	var status string
	var deletedAt sql.NullInt64
	var outstanding int64
	if err := environment.db.QueryRow(`SELECT status, deleted_at FROM m2_resources WHERE id = ?`, resource.ID).Scan(&status, &deletedAt); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m2_resource_shares WHERE resource_id = ? AND revoked_at IS NULL`, resource.ID).Scan(&outstanding); err != nil {
		t.Fatal(err)
	}
	if status != ResourceStatusDeleted || !deletedAt.Valid || deletedAt.Int64 != deleteAt.UnixMicro() || outstanding != 0 {
		t.Fatalf("deleted state = %q/%v, outstanding shares = %d", status, deletedAt, outstanding)
	}
	if _, err := environment.manager.GetResource(context.Background(), ownerSession.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetResource(deleted) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), deleteCredentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(resource deleted) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ListShares(context.Background(), ownerSession.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListShares(resource deleted) error = %v, want ErrNotFound", err)
	}

	assertResourceAuditRedaction(t, environment, resource, storedMAC, credentials.Token, revokeCredentials.Token, deleteCredentials.Token)
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestShareHMACKeyValidationCloningAndResourceCreateSchema(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	original := append([]byte(nil), environment.shareKey...)
	environment.shareKey[0] ^= 0xff
	if !bytes.Equal(environment.manager.shareHMACKey, original) {
		t.Fatal("Manager did not clone ShareHMACKey")
	}

	if err := validateShareHMACKey(nil, environment.keys); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("nil share key error = %v", err)
	}
	if err := validateShareHMACKey(make([]byte, 32), environment.keys); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("zero share key error = %v", err)
	}
	for name, key := range map[string]HMACKey{
		"sessions": environment.keys.Sessions,
		"tokens":   environment.keys.Tokens,
		"audit":    environment.keys.Audit,
		"csrf":     environment.keys.CSRF,
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateShareHMACKey(key.Material, environment.keys); !errors.Is(err, ErrInvalidKey) {
				t.Fatalf("duplicate share key error = %v", err)
			}
		})
	}

	ownerID := int64(7)
	record := auditRecord{ActorUserID: &ownerID, AuthMethod: AuthMethodAPIToken, Metadata: requestAudit(SourceAPI), Event: auditEvent{
		TargetType: "resource", TargetID: "11", Action: "resource.create", Result: "success", Reason: "resource_created",
		After: map[string]interface{}{"binding": strings.Repeat("b", 64), "owner_id": ownerID, "size": int64(123), "sha256": strings.Repeat("a", 64)},
	}}
	if _, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), record); err != nil {
		t.Fatalf("canonicalAuditEvent(resource.create) error = %v", err)
	}
	record.Event.After["storage_key"] = strings.Repeat("b", 64)
	if _, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), record); !errors.Is(err, ErrInvalidAuditEvent) {
		t.Fatalf("resource.create with storage descriptor error = %v", err)
	}
}

func TestShareProjectionTamperingFailsClosed(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*testing.T, testEnvironment, Share, Resource, User)
	}{
		{name: "share ID", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET id = ? WHERE id = ?`, share.ID+100, share.ID)
			mustExec(t, err)
		}},
		{name: "resource ID", mutate: func(t *testing.T, environment testEnvironment, share Share, other Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET resource_id = ? WHERE id = ?`, other.ID, share.ID)
			mustExec(t, err)
		}},
		{name: "creator", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, other User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET creator_user_id = ? WHERE id = ?`, other.ID, share.ID)
			mustExec(t, err)
		}},
		{name: "token HMAC", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET token_hmac = ? WHERE id = ?`, bytes.Repeat([]byte{0xa4}, 32), share.ID)
			mustExec(t, err)
		}},
		{name: "key ID", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET key_id = 'share-hmac-v2' WHERE id = ?`, share.ID)
			mustExec(t, err)
		}},
		{name: "expiry", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET expires_at = NULL WHERE id = ?`, share.ID)
			mustExec(t, err)
		}},
		{name: "revocation", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			revokedAt := environment.clock.Now().Add(time.Minute).UnixMicro()
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ?`, revokedAt, revokedAt, share.ID)
			mustExec(t, err)
		}},
		{name: "created time", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			createdAt := share.CreatedAt.Add(-time.Microsecond).UnixMicro()
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET created_at = ?, updated_at = ? WHERE id = ?`, createdAt, createdAt, share.ID)
			mustExec(t, err)
		}},
		{name: "updated time", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET updated_at = updated_at + 1 WHERE id = ?`, share.ID)
			mustExec(t, err)
		}},
		{name: "unrevoke", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET revoked_at = NULL, updated_at = created_at WHERE id = ?`, share.ID)
			mustExec(t, err)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			otherUser, _ := addUser(t, environment, "share-projection-other", RoleUser)
			service := newIntakeService(t, environment)
			resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "share-projection.bin")
			otherResource := uploadAuditedResource(t, environment, service, session.Session.Actor, "share-projection-other.bin")
			expiresAt := environment.clock.Now().Add(time.Hour)
			credentials, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, &expiresAt, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "unrevoke" {
				if err := environment.manager.RevokeShare(context.Background(), session.Session.Actor, credentials.Metadata.ID, requestAudit(SourceWeb)); err != nil {
					t.Fatal(err)
				}
			}
			test.mutate(t, environment, credentials.Metadata, otherResource, otherUser)

			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("audit chain changed with SQL projection tamper: %v", err)
			}
			if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); err == nil {
				t.Fatal("tampered Share remained anonymously resolvable")
			}
			if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("ReconcileResources() error = %v, want ErrAuditIntegrity", err)
			}
			if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyCommittedResourceProjection() error = %v, want ErrAuditIntegrity", err)
			}
			maintenance, err := NewMaintenance(maintenanceOptions(environment))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
				t.Fatal(err)
			}
			if err := maintenance.BeginRestore(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("BeginRestore() error = %v, want ErrAuditIntegrity", err)
			}
			if _, err := maintenance.RestoreStore(); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("RestoreStore() error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestReconcileResourcesDisablesAndSealsLegacyShares(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "legacy-share.bin")
	expiresAt := environment.clock.Now().Add(time.Hour)
	credentials, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, &expiresAt, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	rewriteShareCreateAsLegacyTail(t, environment, credentials.Metadata.ID, resource.ID, session.Session.UserID, expiresAt)
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(legacy share) error = %v", err)
	}

	before := auditEventCount(t, environment.db)
	if err := environment.manager.ReconcileResources(context.Background()); err != nil {
		t.Fatalf("ReconcileResources(legacy share) error = %v", err)
	}
	var revoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, credentials.Metadata.ID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if !revoked.Valid {
		t.Fatal("legacy Share was not conservatively revoked")
	}
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(legacy disabled) error = %v, want ErrNotFound", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatalf("VerifyCommittedResourceProjection() error = %v", err)
	}
	if err := environment.manager.ReconcileResources(context.Background()); err != nil {
		t.Fatalf("second ReconcileResources() error = %v", err)
	}
	var disableEvents int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'share' AND target_id = ? AND action = 'share.legacy_disable'`, strconv.FormatInt(credentials.Metadata.ID, 10)).Scan(&disableEvents); err != nil {
		t.Fatal(err)
	}
	if disableEvents != 1 || auditEventCount(t, environment.db) != before+1 {
		t.Fatalf("legacy disable events/count = %d/%d", disableEvents, auditEventCount(t, environment.db))
	}
}

func TestReconcileResourcesAdoptsLegacyCommittedIntakesIdempotently(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertLegacyStagedIntake(t, environment, owner.ID, 30)
	appendLegacyCommitAudit(t, environment, session.Session.Actor, resource)

	before := auditEventCount(t, environment.db)
	if err := environment.manager.ReconcileResources(context.Background()); err != nil {
		t.Fatalf("ReconcileResources() error = %v", err)
	}
	var adoptedOwner, created, updated int64
	var status, authMethod, source, requestID, after string
	if err := environment.db.QueryRow(`SELECT owner_id, status, created_at, updated_at FROM m2_resources WHERE id = ?`, resource.ID).Scan(&adoptedOwner, &status, &created, &updated); err != nil {
		t.Fatal(err)
	}
	if adoptedOwner != owner.ID || status != ResourceStatusActive || created != resource.CreatedAt.UnixMicro() || updated != environment.clock.Now().UnixMicro() {
		t.Fatalf("adopted resource = owner %d status %q times %d/%d", adoptedOwner, status, created, updated)
	}
	if err := environment.db.QueryRow(`SELECT auth_method, source_channel, request_id, after_json FROM m1_audit_events WHERE action = 'resource.adopt' AND target_id = ?`, strconv.FormatInt(resource.ID, 10)).Scan(&authMethod, &source, &requestID, &after); err != nil {
		t.Fatal(err)
	}
	wantAfter := fmt.Sprintf(`{"owner_id":%d,"sha256":"%s","size":%d}`, owner.ID, resource.SHA256, resource.Size)
	if authMethod != string(AuthMethodSystem) || source != string(SourceSystem) || requestID != "system-resource-reconciler" || after != wantAfter {
		t.Fatalf("adoption audit = method %q source %q request %q after %s", authMethod, source, requestID, after)
	}
	if count, err := environment.manager.VerifyAuditChain(context.Background()); err != nil || count != before+2 {
		t.Fatalf("VerifyAuditChain() = %d, %v; want %d events", count, err, before+2)
	}

	if err := environment.manager.ReconcileResources(context.Background()); err != nil {
		t.Fatalf("second ReconcileResources() error = %v", err)
	}
	var resources, adoptionAudits int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m2_resources WHERE id = ?`, resource.ID).Scan(&resources); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'resource.adopt' AND target_id = ?`, strconv.FormatInt(resource.ID, 10)).Scan(&adoptionAudits); err != nil {
		t.Fatal(err)
	}
	if resources != 1 || adoptionAudits != 1 || auditEventCount(t, environment.db) != before+2 {
		t.Fatalf("idempotent adoption left resources=%d audits=%d events=%d", resources, adoptionAudits, auditEventCount(t, environment.db))
	}
}

func TestResourceArtifactIDTamperingFailsClosed(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertStagedResource(t, environment, owner.ID, 42)
	mutated := strings.Repeat("f", 64)
	if mutated == resource.StorageKey || mutated == resource.ArtifactID {
		t.Fatal("test artifact mutation is not distinct")
	}
	if _, err := environment.db.Exec(`UPDATE m1_upload_intakes SET artifact_id = ? WHERE id = ?`, mutated, resource.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.GetResource(context.Background(), session.Session.Actor, resource.ID); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("GetResource(tampered artifact ID) error = %v, want ErrAuditIntegrity", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyCommittedResourceProjection(tampered artifact ID) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestReconcileResourcesFailsClosedAndRollsBack(t *testing.T) {
	t.Run("missing commit audit", func(t *testing.T) {
		environment := newTestEnvironment(t, 2)
		owner := bootstrapAdmin(t, environment)
		resource := insertLegacyStagedIntake(t, environment, owner.ID, 31)
		if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("ReconcileResources() error = %v, want ErrAuditIntegrity", err)
		}
		assertResourceWasNotAdopted(t, environment.db, resource.ID)
	})

	t.Run("adoption audit failure", func(t *testing.T) {
		environment := newTestEnvironment(t, 2)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		resource := insertLegacyStagedIntake(t, environment, owner.ID, 32)
		appendLegacyCommitAudit(t, environment, session.Session.Actor, resource)
		if _, err := environment.db.Exec(`CREATE TRIGGER fail_resource_adopt_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'resource.adopt' BEGIN SELECT RAISE(ABORT, 'injected audit failure'); END`); err != nil {
			t.Fatal(err)
		}
		if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAudit) {
			t.Fatalf("ReconcileResources() error = %v, want ErrAudit", err)
		}
		assertResourceWasNotAdopted(t, environment.db, resource.ID)
	})

	t.Run("deleted resource row cannot be revived by adoption", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		service := newIntakeService(t, environment)
		payload := []byte("deleted resource must stay deleted")
		size := int64(len(payload))
		result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "deleted.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
		if err != nil {
			t.Fatal(err)
		}
		if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, result.ResourceID, requestAudit(SourceWeb)); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`DELETE FROM m2_resources WHERE id = ?`, result.ResourceID); err != nil {
			t.Fatal(err)
		}
		if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("ReconcileResources(deleted row removed) error = %v, want ErrAuditIntegrity", err)
		}
		assertResourceWasNotAdopted(t, environment.db, result.ResourceID)
	})
}

func TestBeginRestoreRollsBackLegacyReconciliationWhenMarkerFails(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertLegacyStagedIntake(t, environment, owner.ID, 33)
	appendLegacyCommitAudit(t, environment, session.Session.Actor, resource)

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER fail_restore_begin_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'operator.restore_begin' BEGIN SELECT RAISE(ABORT, 'injected audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); !errors.Is(err, ErrAudit) {
		t.Fatalf("BeginRestore() error = %v, want ErrAudit", err)
	}
	assertResourceWasNotAdopted(t, environment.db, resource.ID)
	var restoreBegins int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_begin'`).Scan(&restoreBegins); err != nil {
		t.Fatal(err)
	}
	if restoreBegins != 0 {
		t.Fatalf("failed BeginRestore persisted %d restore markers", restoreBegins)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatalf("VerifyRestoreComplete() after rollback error = %v", err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("AuthenticateSession() after rollback error = %v", err)
	}
}

func TestBeginRestoreAtomicallyReconcilesLegacyResourceAndMarksPending(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertLegacyStagedIntake(t, environment, owner.ID, 34)
	appendLegacyCommitAudit(t, environment, session.Session.Actor, resource)

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatalf("BeginRestore() error = %v", err)
	}
	var resources, adoptionID, beginID, headID int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m2_resources WHERE id = ?`, resource.ID).Scan(&resources); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT event_id FROM m1_audit_events WHERE action = 'resource.adopt' AND target_id = ?`, strconv.FormatInt(resource.ID, 10)).Scan(&adoptionID); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT event_id FROM m1_audit_events WHERE action = 'operator.restore_begin'`).Scan(&beginID); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&headID); err != nil {
		t.Fatal(err)
	}
	if resources != 1 || adoptionID <= 0 || beginID != adoptionID+1 || headID != beginID {
		t.Fatalf("atomic restore state = resources %d events %d/%d head %d", resources, adoptionID, beginID, headID)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyRestoreComplete() error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain() error = %v, want ErrAuditIntegrity", err)
	}
}

func insertStagedResource(t *testing.T, environment testEnvironment, ownerID int64, seed byte) Resource {
	t.Helper()
	lookup := bytes.Repeat([]byte{seed + 0x10}, 16)
	storageKey := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x20}, 32))
	artifactID := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x40}, 32))
	identity := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x60}, 24))
	checksum := bytes.Repeat([]byte{seed}, 32)
	size := int64(seed) + 100
	now := environment.clock.Now()
	result, err := environment.db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, expires_at, created_at, updated_at, artifact_expected, artifact_identity) VALUES (?, ?, ?, ?, ?, 'text/plain', ?, ?, ?, 'staged', NULL, ?, ?, 1, ?)`,
		lookup, ownerID, fmt.Sprintf("resource-%d.txt", seed), storageKey, artifactID, size, size, checksum, now.UnixMicro(), now.UnixMicro(), identity)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		t.Fatalf("intake LastInsertId() = %d, %v", id, err)
	}
	if _, err := environment.db.Exec(`INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, ?, ?)`, id, ownerID, now.UnixMicro(), now.UnixMicro()); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`INSERT INTO m1_quota_reservations (intake_id, user_id, reserved_bytes, expires_at, released_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`, id, ownerID, size, now.Add(time.Hour).UnixMicro(), now.UnixMicro(), now.UnixMicro()); err != nil {
		t.Fatal(err)
	}
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	actorID := ownerID
	resourceRecord := intake.RestoreArtifactRecord{ResourceID: id, OwnerID: ownerID, StorageKey: storageKey, ArtifactID: artifactID, PriorIdentity: identity, Size: size, SHA256: hex.EncodeToString(checksum)}
	for _, record := range []auditRecord{
		{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{TargetType: "upload", TargetID: storageKey, Action: "upload.reserved", Result: "success", Reason: "upload_reservation_created", After: map[string]interface{}{"owner_id": ownerID, "storage_key": storageKey, "size": size}}},
		{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{TargetType: "upload", TargetID: storageKey, Action: "upload.committed", Result: "success", Reason: "upload_committed", After: map[string]interface{}{"owner_id": ownerID, "size": size, "sha256": hex.EncodeToString(checksum), "durability": "file_and_directory_synced"}}},
		{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{TargetType: "resource", TargetID: strconv.FormatInt(id, 10), Action: "resource.create", Result: "success", Reason: "resource_created", After: map[string]interface{}{"binding": hex.EncodeToString(environment.manager.resourceArtifactBinding(resourceRecord)), "owner_id": ownerID, "size": size, "sha256": hex.EncodeToString(checksum)}}},
	} {
		if err := environment.manager.appendAuditTx(context.Background(), tx, now, record); err != nil {
			t.Fatal(err)
		}
	}
	if err := commit(tx); err != nil {
		t.Fatal(err)
	}
	return Resource{
		ID: id, OwnerID: ownerID, OriginalFilename: fmt.Sprintf("resource-%d.txt", seed), ContentType: "text/plain", Size: size,
		SHA256: hex.EncodeToString(checksum), Status: ResourceStatusActive, CreatedAt: now, UpdatedAt: now,
		StorageKey: storageKey, ArtifactID: artifactID, ArtifactIdentity: identity,
	}
}

func insertLegacyStagedIntake(t *testing.T, environment testEnvironment, ownerID int64, seed byte) Resource {
	t.Helper()
	lookup := bytes.Repeat([]byte{seed + 0x10}, 16)
	storageKey := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x20}, 32))
	artifactID := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x40}, 32))
	identity := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x60}, 24))
	checksum := bytes.Repeat([]byte{seed}, 32)
	size := int64(seed) + 100
	now := environment.clock.Now()
	result, err := environment.db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, expires_at, created_at, updated_at, artifact_expected, artifact_identity) VALUES (?, ?, ?, ?, ?, 'application/octet-stream', ?, ?, ?, 'staged', NULL, ?, ?, 1, ?)`,
		lookup, ownerID, fmt.Sprintf("legacy-%d.bin", seed), storageKey, artifactID, size, size, checksum, now.UnixMicro(), now.UnixMicro(), identity)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		t.Fatalf("legacy intake LastInsertId() = %d, %v", id, err)
	}
	return Resource{
		ID: id, OwnerID: ownerID, OriginalFilename: fmt.Sprintf("legacy-%d.bin", seed), ContentType: "application/octet-stream", Size: size,
		SHA256: hex.EncodeToString(checksum), Status: ResourceStatusActive, CreatedAt: now, UpdatedAt: now,
		StorageKey: storageKey, ArtifactID: artifactID, ArtifactIdentity: identity,
	}
}

func appendLegacyCommitAudit(t *testing.T, environment testEnvironment, actor Actor, resource Resource) {
	t.Helper()
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	ownerID := resource.OwnerID
	record := auditRecord{ActorUserID: &ownerID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
		TargetType: "upload", TargetID: resource.StorageKey, Action: "upload.committed", Result: "success", Reason: "upload_committed",
		After: map[string]interface{}{"owner_id": ownerID, "size": resource.Size, "sha256": resource.SHA256, "durability": "file_and_directory_synced"},
	}}
	if actor.OwnerID() != strconv.FormatInt(ownerID, 10) {
		t.Fatalf("legacy commit actor owner = %q, want %d", actor.OwnerID(), ownerID)
	}
	if err := environment.manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), record); err != nil {
		t.Fatal(err)
	}
	if err := commit(tx); err != nil {
		t.Fatal(err)
	}
}

func assertResourceWasNotAdopted(t *testing.T, db *sql.DB, resourceID int64) {
	t.Helper()
	var resources, audits int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m2_resources WHERE id = ?`, resourceID).Scan(&resources); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'resource.adopt' AND target_id = ?`, strconv.FormatInt(resourceID, 10)).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if resources != 0 || audits != 0 {
		t.Fatalf("failed reconciliation persisted resources=%d audits=%d", resources, audits)
	}
}

func uploadAuditedResource(t *testing.T, environment testEnvironment, service *intake.Service, actor Actor, filename string) Resource {
	t.Helper()
	bound, err := environment.manager.BindActor(context.Background(), actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("audited resource for " + filename)
	size := int64(len(payload))
	result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: filename, DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatal(err)
	}
	resource, err := environment.manager.GetResource(context.Background(), actor, result.ResourceID)
	if err != nil {
		t.Fatal(err)
	}
	return resource
}

func rewriteShareCreateAsLegacyTail(t *testing.T, environment testEnvironment, shareID, resourceID, actorID int64, expiresAt time.Time) {
	t.Helper()
	var eventID, occurred int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT event_id, occurred_at, previous_hash FROM m1_audit_events WHERE target_type = 'share' AND target_id = ? AND action = 'share.create'`, strconv.FormatInt(shareID, 10)).Scan(&eventID, &occurred, &previousHash); err != nil {
		t.Fatal(err)
	}
	record := auditRecord{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(shareID, 10), Action: "share.create", Result: "success", Reason: "share_created",
		After: map[string]interface{}{"expires_at": expiresAt.UnixMicro(), "resource_id": resourceID},
	}}
	_, beforeJSON, afterJSON, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil {
		t.Fatal(err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	anchor := environment.manager.auditAnchor(eventID, eventHash)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET before_json = ?, after_json = ?, event_hash = ? WHERE event_id = ?`, beforeJSON, afterJSON, eventHash, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1 AND last_event_id = ?`, eventHash, anchor, eventID); err != nil {
		t.Fatal(err)
	}
}

func mustExec(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func resourceIDs(resources []Resource) []int64 {
	ids := make([]int64, len(resources))
	for index := range resources {
		ids[index] = resources[index].ID
	}
	return ids
}

func auditEventCount(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var count int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func differentBase64URL(value byte) string {
	if value != 'A' {
		return "A"
	}
	return "B"
}

func assertResourceAuditRedaction(t *testing.T, environment testEnvironment, resource Resource, storedMAC []byte, tokens ...string) {
	t.Helper()
	rows, err := environment.db.Query(`SELECT before_json, after_json FROM m1_audit_events WHERE action IN ('resource.delete', 'share.create', 'share.expire', 'share.revoke')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var before, after string
		if err := rows.Scan(&before, &after); err != nil {
			t.Fatal(err)
		}
		payload := before + after
		forbiddenValues := append(append([]string(nil), tokens...), hex.EncodeToString(storedMAC), resource.StorageKey, resource.ArtifactID, resource.ArtifactIdentity)
		for _, forbidden := range forbiddenValues {
			if forbidden != "" && strings.Contains(payload, forbidden) {
				t.Fatalf("mutation audit contains forbidden value %q: %s", forbidden, payload)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
