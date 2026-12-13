package authn

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

func TestResourceRecycleRestoreRecycleKeepsRevokedShares(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 6, 12)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "recycle.bin")
	root, err := environment.manager.GetRootFolder(context.Background(), session.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.ReplaceResourceV2(context.Background(), session.Session.Actor, ReplaceResourceV2Request{
		ResourceID: resource.ID, FolderID: root.ID, Name: "recycle.bin", Title: "Before recycle", Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	folder, err := environment.manager.CreateShareV2(context.Background(), session.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetFolder, TargetID: root.ID, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	share, err := environment.manager.CreateShareV2(context.Background(), session.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: resource.ID, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource(first) error = %v", err)
	}
	if entries, err := environment.manager.ListShareV2Entries(context.Background(), folder.Token, ShareV2EntriesQuery{}); err != nil || len(entries.Files) != 0 {
		t.Fatalf("recycled folder entries = %+v, error %v", entries, err)
	}
	other, password := addUser(t, environment, "restore-outsider", RoleUser)
	otherSession := beginAndLogin(t, environment, other.Username, password, SourceWeb)
	if err := environment.manager.RestoreResource(context.Background(), otherSession.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RestoreResource(other owner) error = %v, want ErrNotFound", err)
	}
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.RestoreResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("RestoreResource() error = %v", err)
	}
	if err := environment.manager.RestoreResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RestoreResource(active) error = %v, want ErrNotFound", err)
	}
	var state string
	var revoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT state FROM m4_resources WHERE id = ?`, resource.ID).Scan(&state); err != nil || state != "active" {
		t.Fatalf("restored state=%q error=%v", state, err)
	}
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m6_shares WHERE id = ?`, share.Metadata.ID).Scan(&revoked); err != nil || !revoked.Valid {
		t.Fatalf("original share revived: revoked=%v error=%v", revoked, err)
	}
	if _, err := environment.manager.GetShareV2Metadata(context.Background(), share.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old direct share error = %v, want ErrNotFound", err)
	}
	if entries, err := environment.manager.ListShareV2Entries(context.Background(), folder.Token, ShareV2EntriesQuery{}); err != nil || len(entries.Files) != 1 || entries.Files[0].ResourceID != resource.ID {
		t.Fatalf("restored folder entries = %+v, error %v", entries, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(restored) error = %v", err)
	}
	published, err := environment.manager.PublishResource(context.Background(), session.Session.Actor, PublishResourceRequest{ResourceID: resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || published.Publication == nil {
		t.Fatalf("publish restored resource: %v", err)
	}
	if page, err := environment.manager.ListPublications(context.Background(), PublicPublicationQuery{}); err != nil || len(page.Publications) != 1 || page.Publications[0].Title != "Before recycle" {
		t.Fatalf("public list after restore: %+v, %v", page, err)
	}
	if descriptor, err := environment.manager.ResolvePublicDownload(context.Background(), published.Publication.PublicID); err != nil || descriptor.ResourceID != resource.ID {
		t.Fatalf("public download after restore: %v", err)
	}
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource(second) error = %v", err)
	}
	if _, err := environment.manager.ResolvePublicDownload(context.Background(), published.Publication.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("public download after second recycle: %v", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatalf("VerifyCommittedResourceProjection(second delete) error = %v", err)
	}
}

func TestResourceRecyclePersistsPurgeLedger(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 6, 13)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "ledger.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	var entryState, jobState, storageKey, artifactID, artifactIdentity string
	var entryResourceID, entryOwner, recycledAt, purgeAfter, expectedSize int64
	var checksum []byte
	if err := environment.db.QueryRow(`SELECT resource_id, owner_user_id, recycled_at, purge_after, state FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&entryResourceID, &entryOwner, &recycledAt, &purgeAfter, &entryState); err != nil {
		t.Fatal(err)
	}
	if entryResourceID != resource.ID || entryOwner != owner.ID || entryState != "recycled" || purgeAfter < recycledAt {
		t.Fatalf("recycle entry id=%d owner=%d state=%q recycled_at=%d purge_after=%d", entryResourceID, entryOwner, entryState, recycledAt, purgeAfter)
	}
	if err := environment.db.QueryRow(`SELECT state, expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256 FROM purge_jobs WHERE resource_id = ? AND blob_id = ?`, resource.ID, resource.ID).Scan(&jobState, &storageKey, &artifactID, &artifactIdentity, &expectedSize, &checksum); err != nil {
		t.Fatal(err)
	}
	if jobState != "pending" || storageKey != resource.StorageKey || artifactID != resource.ArtifactID || artifactIdentity != resource.ArtifactIdentity || expectedSize != resource.Size || len(checksum) != sha256.Size {
		t.Fatalf("purge job does not preserve blob identity: state=%q key=%q artifact=%q identity=%q size=%d sha=%d", jobState, storageKey, artifactID, artifactIdentity, expectedSize, len(checksum))
	}
	if err := environment.manager.RestoreResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT state FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&entryState); err != nil || entryState != "restored" {
		t.Fatalf("restored recycle entry state=%q error=%v", entryState, err)
	}
}

func TestRecoverableResourceReadsExcludeClaimedAndPurgedTombstones(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 6, 13)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	ctx := context.Background()
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "recycle-list.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(ctx, session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	page, err := environment.manager.ListResourcesV2(ctx, session.Session.Actor, ResourceV2Query{State: "recycled"})
	if err != nil || len(page.Resources) != 1 || page.Resources[0].ID != resource.ID {
		t.Fatalf("recyclable list = %+v, %v", page, err)
	}
	if got, err := environment.manager.GetResourceV2(ctx, session.Session.Actor, resource.ID); err != nil || got.State != "recycled" {
		t.Fatalf("recyclable get = %+v, %v", got, err)
	}
	var purgeAfter int64
	if err := environment.db.QueryRow(`SELECT purge_after FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&purgeAfter); err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(time.UnixMicro(purgeAfter))
	session = beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	claim, err := environment.manager.ClaimPurgeJob(ctx, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	page, err = environment.manager.ListResourcesV2(ctx, session.Session.Actor, ResourceV2Query{State: "recycled"})
	if err != nil || len(page.Resources) != 0 {
		t.Fatalf("claimed list = %+v, %v", page, err)
	}
	if _, err := environment.manager.GetResourceV2(ctx, session.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("claimed get = %v, want ErrNotFound", err)
	}
	if err := environment.manager.BeginPurge(ctx, claim); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.CompletePurge(ctx, claim); err != nil {
		t.Fatal(err)
	}
	page, err = environment.manager.ListResourcesV2(ctx, session.Session.Actor, ResourceV2Query{State: "recycled"})
	if err != nil || len(page.Resources) != 0 {
		t.Fatalf("purged list = %+v, %v", page, err)
	}
	if _, err := environment.manager.GetResourceV2(ctx, session.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("purged get = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.VerifyAuditChain(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestPermanentDeleteRequestMakesRecycledResourceImmediatelyPurgeable(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 6, 13)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "purge-now.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ClaimPurgeJob(before request) = %v, want ErrNotFound", err)
	}
	other, password := addUser(t, environment, "purge-outsider", RoleUser)
	otherSession := beginAndLogin(t, environment, other.Username, password, SourceWeb)
	if err := environment.manager.RequestPermanentDelete(context.Background(), otherSession.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RequestPermanentDelete(other) = %v, want ErrNotFound", err)
	}
	if err := environment.manager.RequestPermanentDelete(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.RequestPermanentDelete(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrConflict) {
		t.Fatalf("RequestPermanentDelete(repeat) = %v, want ErrConflict", err)
	}
	if err := environment.manager.RestoreResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrConflict) {
		t.Fatalf("RestoreResource(after request) = %v, want ErrConflict", err)
	}
	page, err := environment.manager.ListResourcesV2(context.Background(), session.Session.Actor, ResourceV2Query{State: "recycled"})
	if err != nil || len(page.Resources) != 0 {
		t.Fatalf("recycle list after request = %+v, %v", page, err)
	}
	claim, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
	if err != nil || claim.ResourceID != resource.ID {
		t.Fatalf("ClaimPurgeJob(after request) = %+v, %v", claim, err)
	}
	var actorID int64
	if err := environment.db.QueryRow(`SELECT actor_user_id FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action = 'resource.purge_request'`, strconv.FormatInt(resource.ID, 10)).Scan(&actorID); err != nil || actorID != owner.ID {
		t.Fatalf("purge request actor = %d, %v", actorID, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestPermanentDeleteRequestRequiresAuthenticatedRequestAudit(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 13)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "forged-purge-now.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE recycle_entries SET state = 'purge_pending' WHERE resource_id = ?`, resource.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ClaimPurgeJob(forged request) = %v, want ErrAuditIntegrity", err)
	}
}

func TestPermanentDeleteRequestRejectsIdentityMismatch(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 13)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "purge-request-mismatch.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE purge_jobs SET expected_storage_key = ? WHERE resource_id = ?`, strings.Repeat("a", 64), resource.ID); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.RequestPermanentDelete(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("RequestPermanentDelete(identity mismatch) = %v, want ErrAuditIntegrity", err)
	}
	var state string
	if err := environment.db.QueryRow(`SELECT state FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&state); err != nil || state != "recycled" {
		t.Fatalf("recycle entry state = %q, %v", state, err)
	}
}

func TestPermanentDeleteRequestClassifiesCommitOutcomes(t *testing.T) {
	for _, test := range []struct {
		name      string
		mode      deleteCommitFaultMode
		want      error
		committed bool
	}{
		{"committed response lost", deleteCommitAppliedError, nil, true},
		{"rolled back", deleteCommitRolledBackError, ErrInternal, false},
		{"confirmation unavailable", deleteCommitAppliedConfirmationUnavailable, ErrPurgeRequestUnknown, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 4, 13)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "purge-request-commit.bin")
			environment.clock.Set(environment.clock.Now().Add(time.Second))
			if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
			faultDB, err := sql.Open(deleteCommitFaultDriverName, environment.dsn)
			if err != nil {
				t.Fatal(err)
			}
			faultDB.SetMaxOpenConns(4)
			t.Cleanup(func() { _ = faultDB.Close() })
			faultManager, err := New(Options{DB: faultDB, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader,
				PasswordHasher: environment.manager.password, Keys: environment.keys, ShareHMACKey: environment.shareKey})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = faultManager.Close() })
			principal, err := faultManager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}
			environment.clock.Set(environment.clock.Now().Add(time.Second))
			deleteCommitFaults.arm(test.mode)
			err = faultManager.RequestPermanentDelete(context.Background(), principal.Actor, resource.ID, requestAudit(SourceWeb))
			if !errors.Is(err, test.want) || test.want == nil && err != nil {
				t.Fatalf("RequestPermanentDelete() = %v, want %v", err, test.want)
			}
			var state string
			if err := environment.db.QueryRow(`SELECT state FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&state); err != nil {
				t.Fatal(err)
			}
			if test.committed && state != "purge_pending" || !test.committed && state != "recycled" {
				t.Fatalf("state = %q, committed=%v", state, test.committed)
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPurgeClaimIntentAndReconciliation(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 8, 13)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "purge.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ClaimPurgeJob(before retention) error = %v, want ErrNotFound", err)
	}
	var purgeAfter int64
	if err := environment.db.QueryRow(`SELECT purge_after FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&purgeAfter); err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(time.UnixMicro(purgeAfter))
	restoredSession := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)

	type result struct {
		claim PurgeClaim
		err   error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	var workers sync.WaitGroup
	for range 2 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			claim, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
			results <- result{claim: claim, err: err}
		}()
	}
	close(start)
	workers.Wait()
	close(results)
	var first PurgeClaim
	successes, unavailable := 0, 0
	for result := range results {
		switch {
		case result.err == nil:
			successes++
			first = result.claim
		case errors.Is(result.err, ErrNotFound):
			unavailable++
		default:
			t.Fatalf("concurrent ClaimPurgeJob error = %v", result.err)
		}
	}
	if successes != 1 || unavailable != 1 || !validPurgeClaim(first) {
		t.Fatalf("concurrent claims successes=%d unavailable=%d claim=%+v", successes, unavailable, first)
	}
	if err := environment.manager.RestoreResource(context.Background(), restoredSession.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrConflict) {
		t.Fatalf("RestoreResource(claimed) error = %v, want ErrConflict", err)
	}
	if _, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ClaimPurgeJob(active claim) error = %v, want ErrNotFound", err)
	}

	environment.clock.Set(first.ClaimExpiresAt)
	second, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
	if err != nil {
		t.Fatalf("ClaimPurgeJob(expired takeover) error = %v", err)
	}
	if second.JobID != first.JobID || second.ClaimID == first.ClaimID || !second.ClaimExpiresAt.After(first.ClaimExpiresAt) {
		t.Fatalf("takeover claim = %+v, first = %+v", second, first)
	}
	if err := environment.manager.BeginPurge(context.Background(), first); !errors.Is(err, ErrConflict) {
		t.Fatalf("BeginPurge(stale claim) error = %v, want ErrConflict", err)
	}
	if err := environment.manager.BeginPurge(context.Background(), second); err != nil {
		t.Fatalf("BeginPurge(current claim) error = %v", err)
	}
	if err := environment.manager.MarkPurgeReconcileRequired(context.Background(), second); err != nil {
		t.Fatalf("MarkPurgeReconcileRequired() error = %v", err)
	}
	var entryState, jobState string
	if err := environment.db.QueryRow(`SELECT state FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&entryState); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT state FROM purge_jobs WHERE resource_id = ?`, resource.ID).Scan(&jobState); err != nil {
		t.Fatal(err)
	}
	if entryState != "purge_pending" || jobState != "reconcile_required" {
		t.Fatalf("purge states entry=%q job=%q", entryState, jobState)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestBeginPurgeQuarantinesIdentityMismatch(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 13)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "purge-mismatch.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	var purgeAfter int64
	if err := environment.db.QueryRow(`SELECT purge_after FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&purgeAfter); err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(time.UnixMicro(purgeAfter))
	claim, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE purge_jobs SET expected_storage_key = ? WHERE id = ?`, strings.Repeat("a", 64), claim.JobID); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.BeginPurge(context.Background(), claim); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("BeginPurge(identity mismatch) error = %v, want ErrAuditIntegrity", err)
	}
	var state string
	if err := environment.db.QueryRow(`SELECT state FROM purge_jobs WHERE id = ?`, claim.JobID).Scan(&state); err != nil || state != "reconcile_required" {
		t.Fatalf("mismatched job state=%q error=%v", state, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestPurgeRejectsCrossResourceJobAndShortenedRetention(t *testing.T) {
	for _, test := range []struct {
		name   string
		tamper func(*testing.T, testEnvironment, Resource, Resource)
	}{
		{
			name: "cross resource blob",
			tamper: func(t *testing.T, environment testEnvironment, recycled, active Resource) {
				if _, err := environment.db.Exec(`INSERT INTO purge_jobs (resource_id, blob_id, state, expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256, updated_at)
					SELECT ?, id, 'pending', storage_key, artifact_id, artifact_identity, size_bytes, sha256, ? FROM m4_blobs WHERE id = ?`,
					recycled.ID, environment.clock.Now().UnixMicro(), active.ID); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "shortened retention",
			tamper: func(t *testing.T, environment testEnvironment, recycled, _ Resource) {
				if _, err := environment.db.Exec(`UPDATE recycle_entries SET purge_after = recycled_at WHERE resource_id = ?`, recycled.ID); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "missing ledger",
			tamper: func(t *testing.T, environment testEnvironment, recycled, _ Resource) {
				if _, err := environment.db.Exec(`DELETE FROM purge_jobs WHERE resource_id = ?`, recycled.ID); err != nil {
					t.Fatal(err)
				}
				if _, err := environment.db.Exec(`DELETE FROM recycle_entries WHERE resource_id = ?`, recycled.ID); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 4, 13)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			service := newIntakeService(t, environment)
			recycled := uploadAuditedResource(t, environment, service, session.Session.Actor, "recycled.bin")
			active := uploadAuditedResource(t, environment, service, session.Session.Actor, "active.bin")
			environment.clock.Set(environment.clock.Now().Add(time.Second))
			if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, recycled.ID, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
			test.tamper(t, environment, recycled, active)
			environment.clock.Set(environment.clock.Now().Add(recycleRetention))
			if _, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("ClaimPurgeJob(tampered ledger) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestMigrationV13BackfillsRecycledResource(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 12)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "upgrade-recycle.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if err := migrate.Apply(context.Background(), environment.db, migrate.SQLite); err != nil {
		t.Fatal(err)
	}
	var recycledAt, purgeAfter int64
	var entryState, jobState string
	if err := environment.db.QueryRow(`SELECT recycled_at, purge_after, state FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&recycledAt, &purgeAfter, &entryState); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT state FROM purge_jobs WHERE resource_id = ? AND blob_id = ?`, resource.ID, resource.ID).Scan(&jobState); err != nil {
		t.Fatal(err)
	}
	if entryState != "recycled" || jobState != "pending" || purgeAfter != recycledAt+recycleRetention.Microseconds() {
		t.Fatalf("backfill entry=%q job=%q recycled_at=%d purge_after=%d", entryState, jobState, recycledAt, purgeAfter)
	}
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.RestoreResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("RestoreResource(backfilled) error = %v", err)
	}
}

func TestPurgeClassifiesCommitOutcomes(t *testing.T) {
	for _, test := range []struct {
		name        string
		mode        deleteCommitFaultMode
		claimWant   error
		intentWant  error
		claimState  string
		intentState string
	}{
		{"response lost", deleteCommitAppliedError, nil, ErrPurgeTransitionUnknown, "claimed", "reconcile_required"},
		{"rolled back", deleteCommitRolledBackError, ErrInternal, ErrInternal, "pending", "claimed"},
		{"confirmation unavailable", deleteCommitAppliedConfirmationUnavailable, ErrPurgeClaimUnknown, ErrPurgeTransitionUnknown, "claimed", "reconcile_required"},
	} {
		t.Run(test.name, func(t *testing.T) {
			newFixture := func(t *testing.T) (testEnvironment, *Manager, PurgeClaim) {
				environment := newTestEnvironmentAtVersion(t, 4, 13)
				owner := bootstrapAdmin(t, environment)
				session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
				resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "purge-commit.bin")
				environment.clock.Set(environment.clock.Now().Add(time.Second))
				if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
					t.Fatal(err)
				}
				var purgeAfter int64
				if err := environment.db.QueryRow(`SELECT purge_after FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&purgeAfter); err != nil {
					t.Fatal(err)
				}
				environment.clock.Set(time.UnixMicro(purgeAfter))
				faultDB, err := sql.Open(deleteCommitFaultDriverName, environment.dsn)
				if err != nil {
					t.Fatal(err)
				}
				faultDB.SetMaxOpenConns(4)
				t.Cleanup(func() { _ = faultDB.Close() })
				faultManager, err := New(Options{DB: faultDB, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader,
					PasswordHasher: environment.manager.password, Keys: environment.keys, ShareHMACKey: environment.shareKey})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = faultManager.Close() })
				return environment, faultManager, PurgeClaim{ResourceID: resource.ID}
			}

			environment, faultManager, fixture := newFixture(t)
			deleteCommitFaults.arm(test.mode)
			claim, err := faultManager.ClaimPurgeJob(context.Background(), time.Minute)
			if !errors.Is(err, test.claimWant) || test.claimWant == nil && err != nil {
				t.Fatalf("ClaimPurgeJob() error = %v, want %v", err, test.claimWant)
			}
			var state string
			if err := environment.db.QueryRow(`SELECT state FROM purge_jobs WHERE resource_id = ?`, fixture.ResourceID).Scan(&state); err != nil || state != test.claimState {
				t.Fatalf("claim state=%q error=%v, want %q", state, err, test.claimState)
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain(claim) error = %v", err)
			}
			if test.claimState == "pending" {
				claim, err = faultManager.ClaimPurgeJob(context.Background(), time.Minute)
				if err != nil {
					t.Fatal(err)
				}
			} else if err != nil {
				claim, err = environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
				if !errors.Is(err, ErrNotFound) {
					t.Fatalf("reading committed claim state: %v", err)
				}
				if scanErr := environment.db.QueryRow(`SELECT id, resource_id, blob_id, claim_id, claim_expires_at, expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256 FROM purge_jobs WHERE resource_id = ?`, fixture.ResourceID).
					Scan(&claim.JobID, &claim.ResourceID, &claim.BlobID, &claim.ClaimID, new(int64), &claim.StorageKey, &claim.ArtifactID, &claim.ArtifactIdentity, &claim.Size, &claim.SHA256); scanErr != nil {
					t.Fatal(scanErr)
				}
				var expires int64
				if scanErr := environment.db.QueryRow(`SELECT claim_expires_at FROM purge_jobs WHERE id = ?`, claim.JobID).Scan(&expires); scanErr != nil {
					t.Fatal(scanErr)
				}
				claim.ClaimExpiresAt = time.UnixMicro(expires)
			}

			deleteCommitFaults.arm(test.mode)
			err = faultManager.BeginPurge(context.Background(), claim)
			if !errors.Is(err, test.intentWant) {
				t.Fatalf("BeginPurge() error = %v, want %v", err, test.intentWant)
			}
			if err := environment.db.QueryRow(`SELECT state FROM purge_jobs WHERE resource_id = ?`, fixture.ResourceID).Scan(&state); err != nil || state != test.intentState {
				t.Fatalf("intent state=%q error=%v, want %q", state, err, test.intentState)
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain(intent) error = %v", err)
			}
		})
	}
}

func TestRestoreResourceClassifiesCommitOutcomes(t *testing.T) {
	for _, test := range []struct {
		name      string
		mode      deleteCommitFaultMode
		want      error
		committed bool
	}{
		{"committed response lost", deleteCommitAppliedError, nil, true},
		{"rolled back commit error", deleteCommitRolledBackError, ErrInternal, false},
		{"confirmation unavailable", deleteCommitAppliedConfirmationUnavailable, ErrRestoreResourceUnknown, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 4, 8)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "restore-commit.bin")
			environment.clock.Set(environment.clock.Now().Add(time.Second))
			if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
				t.Fatal(err)
			}
			faultDB, err := sql.Open(deleteCommitFaultDriverName, environment.dsn)
			if err != nil {
				t.Fatal(err)
			}
			faultDB.SetMaxOpenConns(4)
			t.Cleanup(func() { _ = faultDB.Close() })
			faultManager, err := New(Options{
				DB: faultDB, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader,
				PasswordHasher: environment.manager.password, Keys: environment.keys, ShareHMACKey: environment.shareKey,
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = faultManager.Close() })
			principal, err := faultManager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}
			environment.clock.Set(environment.clock.Now().Add(time.Second))
			deleteCommitFaults.arm(test.mode)
			err = faultManager.RestoreResource(context.Background(), principal.Actor, resource.ID, requestAudit(SourceWeb))
			if !errors.Is(err, test.want) || test.want == nil && err != nil {
				t.Fatalf("RestoreResource() error = %v, want %v", err, test.want)
			}
			var state string
			if err := environment.db.QueryRow(`SELECT state FROM m4_resources WHERE id = ?`, resource.ID).Scan(&state); err != nil {
				t.Fatal(err)
			}
			if test.committed && state != "active" || !test.committed && state != "recycled" {
				t.Fatalf("post-commit Resource state = %q, committed=%v", state, test.committed)
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain() error = %v", err)
			}
		})
	}
}

func purgeIntentFixture(t *testing.T) (testEnvironment, PurgeClaim, int64) {
	t.Helper()
	environment := newTestEnvironmentAtVersion(t, 4, 13)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "complete-purge.bin")
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	var purgeAfter int64
	if err := environment.db.QueryRow(`SELECT purge_after FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&purgeAfter); err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(time.UnixMicro(purgeAfter))
	claim, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.BeginPurge(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	return environment, claim, owner.ID
}

func TestCompletePurgeTerminalAndRetry(t *testing.T) {
	environment, claim, owner := purgeIntentFixture(t)
	var beforeBytes, beforeCount, beforeVersion int64
	if err := environment.db.QueryRow(`SELECT committed_bytes, committed_count, version FROM storage_quota_accounts WHERE user_id = ?`, owner).Scan(&beforeBytes, &beforeCount, &beforeVersion); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.CompletePurge(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.CompletePurge(context.Background(), claim); err != nil {
		t.Fatalf("duplicate completion: %v", err)
	}
	stale := claim
	stale.ClaimID = encodeOpaqueID(make([]byte, shareV2TokenSize))
	if err := environment.manager.CompletePurge(context.Background(), stale); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched terminal claim: %v", err)
	}
	var bytes, count, version, events int64
	if err := environment.db.QueryRow(`SELECT committed_bytes, committed_count, version FROM storage_quota_accounts WHERE user_id = ?`, owner).Scan(&bytes, &count, &version); err != nil {
		t.Fatal(err)
	}
	if bytes != beforeBytes-claim.Size || count != beforeCount-1 || version != beforeVersion+1 {
		t.Fatalf("quota bytes/count/version: %d/%d/%d before %d/%d/%d", bytes, count, version, beforeBytes, beforeCount, beforeVersion)
	}
	var entry, job, blob, charge string
	var released sql.NullInt64
	if err := environment.db.QueryRow(`SELECT state FROM recycle_entries WHERE resource_id = ?`, claim.ResourceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT state FROM purge_jobs WHERE id = ?`, claim.JobID).Scan(&job); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT state FROM m4_blobs WHERE id = ?`, claim.BlobID).Scan(&blob); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT state, released_at FROM storage_quota_objects WHERE target_type = 'resource' AND target_id = ?`, claim.ResourceID).Scan(&charge, &released); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'purge_job.complete' AND target_id = ?`, strconv.FormatInt(claim.JobID, 10)).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if entry != "purged" || job != "purged" || blob != "purged" || charge != "released" || !released.Valid || events != 1 {
		t.Fatalf("terminal entry/job/blob/charge/released/events: %s/%s/%s/%s/%v/%d", entry, job, blob, charge, released, events)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.VerifyStorageQuota(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStartupPurgeReconciliationCandidates(t *testing.T) {
	t.Run("intent and outcome unknown", func(t *testing.T) {
		environment, claim, _ := purgeIntentFixture(t)
		candidate, err := environment.manager.NextPurgeReconciliation(context.Background())
		if err != nil || candidate.JobID != claim.JobID || !bytes.Equal(candidate.SHA256, claim.SHA256) {
			t.Fatalf("NextPurgeReconciliation(intent) = %+v, %v", candidate, err)
		}
		if err := environment.manager.MarkPurgeReconcileRequired(context.Background(), claim); err != nil {
			t.Fatal(err)
		}
		candidate, err = environment.manager.NextPurgeReconciliation(context.Background())
		if err != nil || candidate.JobID != claim.JobID {
			t.Fatalf("NextPurgeReconciliation(outcome unknown) = %+v, %v", candidate, err)
		}
		if err := environment.manager.CompletePurge(context.Background(), candidate); err != nil {
			t.Fatalf("CompletePurge(outcome unknown) error = %v", err)
		}
		if _, err := environment.manager.NextPurgeReconciliation(context.Background()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("NextPurgeReconciliation(terminal) error = %v, want ErrNotFound", err)
		}
		if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("identity mismatch excluded", func(t *testing.T) {
		environment := newTestEnvironmentAtVersion(t, 4, 13)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "mismatch-candidate.bin")
		environment.clock.Set(environment.clock.Now().Add(time.Second))
		if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
			t.Fatal(err)
		}
		var purgeAfter int64
		if err := environment.db.QueryRow(`SELECT purge_after FROM recycle_entries WHERE resource_id = ?`, resource.ID).Scan(&purgeAfter); err != nil {
			t.Fatal(err)
		}
		environment.clock.Set(time.UnixMicro(purgeAfter))
		claim, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`UPDATE purge_jobs SET expected_storage_key = ? WHERE id = ?`, strings.Repeat("a", 64), claim.JobID); err != nil {
			t.Fatal(err)
		}
		if err := environment.manager.BeginPurge(context.Background(), claim); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("BeginPurge(identity mismatch) error = %v, want ErrAuditIntegrity", err)
		}
		if _, err := environment.manager.NextPurgeReconciliation(context.Background()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("NextPurgeReconciliation(identity mismatch) error = %v, want ErrNotFound", err)
		}
	})
}

func TestOrdinaryRecoveryExcludesOnlyTerminalPurge(t *testing.T) {
	environment, claim, _ := purgeIntentFixture(t)
	store := environment.manager.IntakeStore()
	records, err := store.ListRecovery(context.Background(), intake.RecoveryQuery{IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, record := range records {
		found = found || record.StorageKey == claim.StorageKey
	}
	if !found {
		t.Fatal("purge_intent staged artifact was hidden from recovery")
	}
	if err := environment.manager.CompletePurge(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	records, err = store.ListRecovery(context.Background(), intake.RecoveryQuery{IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		if record.StorageKey == claim.StorageKey {
			t.Fatal("terminal purged staged artifact remained in recovery list")
		}
	}
	if _, present, err := store.LookupRecovery(context.Background(), claim.StorageKey); err != nil || present {
		t.Fatalf("LookupRecovery(terminal purge) present=%v error=%v", present, err)
	}
}

func TestCompletePurgeRejectsInvalidAuthority(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*testing.T, testEnvironment, *PurgeClaim)
		want   error
	}{
		{"stale claim", func(t *testing.T, e testEnvironment, c *PurgeClaim) {
			c.ClaimID = encodeOpaqueID(make([]byte, shareV2TokenSize))
		}, ErrConflict},
		{"mismatched descriptor", func(t *testing.T, e testEnvironment, c *PurgeClaim) { c.Size++ }, ErrAuditIntegrity},
		{"tampered charge", func(t *testing.T, e testEnvironment, c *PurgeClaim) {
			if _, err := e.db.Exec(`UPDATE storage_quota_objects SET charged_bytes = charged_bytes + 1 WHERE target_type = 'resource' AND target_id = ?`, c.ResourceID); err != nil {
				t.Fatal(err)
			}
		}, ErrAuditIntegrity},
	} {
		t.Run(test.name, func(t *testing.T) {
			e, claim, _ := purgeIntentFixture(t)
			test.mutate(t, e, &claim)
			if err := e.manager.CompletePurge(context.Background(), claim); !errors.Is(err, test.want) {
				t.Fatalf("CompletePurge error = %v, want %v", err, test.want)
			}
			var state string
			if err := e.db.QueryRow(`SELECT state FROM purge_jobs WHERE id = ?`, claim.JobID).Scan(&state); err != nil || state != "purge_intent" {
				t.Fatalf("job state %q: %v", state, err)
			}
		})
	}
}

func TestCompletePurgeCommitResponses(t *testing.T) {
	for _, test := range []struct {
		name  string
		mode  deleteCommitFaultMode
		want  error
		state string
	}{
		{"applied", deleteCommitAppliedError, nil, "purged"},
		{"rolled back", deleteCommitRolledBackError, ErrInternal, "purge_intent"},
		{"unknown", deleteCommitAppliedConfirmationUnavailable, ErrPurgeTransitionUnknown, "purged"},
	} {
		t.Run(test.name, func(t *testing.T) {
			e, claim, _ := purgeIntentFixture(t)
			faultDB, err := sql.Open(deleteCommitFaultDriverName, e.dsn)
			if err != nil {
				t.Fatal(err)
			}
			faultDB.SetMaxOpenConns(4)
			t.Cleanup(func() { _ = faultDB.Close() })
			manager, err := New(Options{DB: faultDB, Dialect: migrate.SQLite, Clock: e.clock.Now, Random: rand.Reader, PasswordHasher: e.manager.password, Keys: e.keys, ShareHMACKey: e.shareKey})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = manager.Close() })
			deleteCommitFaults.arm(test.mode)
			err = manager.CompletePurge(context.Background(), claim)
			if !errors.Is(err, test.want) || test.want == nil && err != nil {
				t.Fatalf("CompletePurge error = %v, want %v", err, test.want)
			}
			var state string
			if err := e.db.QueryRow(`SELECT state FROM purge_jobs WHERE id = ?`, claim.JobID).Scan(&state); err != nil || state != test.state {
				t.Fatalf("job state=%q error=%v", state, err)
			}
			if _, err := e.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCompletePurgeRejectsTamperedTerminalCharge(t *testing.T) {
	environment, claim, _ := purgeIntentFixture(t)
	if err := environment.manager.CompletePurge(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE storage_quota_objects SET charged_bytes = charged_bytes + 1 WHERE target_type = 'resource' AND target_id = ?`, claim.ResourceID); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.CompletePurge(context.Background(), claim); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("retry with tampered charge: %v", err)
	}
	if err := environment.manager.VerifyStorageQuota(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("quota verifier with tampered released charge: %v", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("recycle verifier with tampered released charge: %v", err)
	}
}
