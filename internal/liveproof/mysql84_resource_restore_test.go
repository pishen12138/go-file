//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"strconv"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/startup"
)

func verifyMySQL84ResourceRestore(t *testing.T, ctx context.Context, db, competitorDB *sql.DB) {
	t.Helper()
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		t.Fatalf("applying the clean P6 MySQL catalog: %v", err)
	}
	if catalog := migrate.Catalog(); len(catalog) != 15 || catalog[13].Version() != 14 || catalog[14].Version() != 15 {
		t.Fatal("P6 lifecycle proof requires the exact full-v15 MySQL catalog")
	}
	if _, err := readAndVerifyMigrationLedger(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 15); err != nil {
		t.Fatalf("verifying the full-v15 MySQL schema: %v", err)
	}

	clock := &mysqlContentProofClock{now: time.Unix(1791000000, 123456000).UTC()}
	keys, shareKey := mysqlContentProofKeys()
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.MySQL, Clock: clock.Now, Random: rand.Reader, PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	competitor, err := authn.New(authn.Options{
		DB: competitorDB, Dialect: migrate.MySQL, Clock: clock.Now, Random: rand.Reader, PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer competitor.Close()
	passwordValue := []byte("mysql84 P6 restore administrator password")
	admin, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{
		Username: "mysql84-p6-admin", Password: passwordValue,
		Audit: authn.AuditMetadata{RequestID: "mysql84-p6-bootstrap", Source: authn.SourceCLI},
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := loginMySQLLegacyTokenProofUser(ctx, manager, admin.Username, passwordValue, "mysql84-p6-login")
	if err != nil {
		t.Fatal(err)
	}
	actor := session.Session.Actor
	service, err := intake.New(t.TempDir(), manager.IntakeStore(), mysqlContentProofCapacity(), manager.IntakeAudit(), rand.Reader, intake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	resource, err := uploadMySQLContentProofResource(ctx, manager, service, actor, "mysql84-p6-restore.bin", "oracle mysql 8.4 P6 restore lifecycle")
	if err != nil || resource.ResourceID <= 0 {
		t.Fatalf("uploading the audited P6 Resource: %v", err)
	}
	check := func(status string) {
		t.Helper()
		if err := verifyMySQLContentFixtureResource(ctx, db, resource, status); err != nil {
			t.Fatal(err)
		}
		var m2Updated, m4Updated int64
		if err := db.QueryRowContext(ctx, `SELECT m2.updated_at, m4.updated_at FROM m2_resources m2 JOIN m4_resources m4 ON m4.id = m2.id WHERE m2.id = ?`, resource.ResourceID).Scan(&m2Updated, &m4Updated); err != nil || m2Updated != m4Updated {
			t.Fatalf("P6 m2/m4 update timestamps disagree: m2=%d m4=%d err=%v", m2Updated, m4Updated, err)
		}
		if err := manager.VerifyCommittedResourceProjection(ctx); err != nil {
			t.Fatalf("P6 Resource projection after %s: %v", status, err)
		}
		if _, err := manager.VerifyAuditChain(ctx); err != nil {
			t.Fatalf("P6 full audit chain after %s: %v", status, err)
		}
	}
	check(authn.ResourceStatusActive)
	share, err := manager.CreateShareV2(ctx, actor, authn.CreateShareV2Request{
		TargetType: authn.ShareV2TargetResource, TargetID: resource.ResourceID,
		ExpiresAt: clock.Now().Add(time.Hour), Audit: mysqlShareV2Audit("mysql84-p6-share-create"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.GetShareV2Metadata(ctx, share.Token); err != nil {
		t.Fatalf("P6 direct Share was not usable before delete: %v", err)
	}

	clock.advance()
	if err := manager.DeleteResource(ctx, actor, resource.ResourceID, mysqlShareV2Audit("mysql84-p6-delete-first")); err != nil {
		t.Fatalf("first P6 delete: %v", err)
	}
	check(authn.ResourceStatusDeleted)
	if _, err := db.ExecContext(ctx, `DROP TABLE site_indexing_setting`); err != nil {
		t.Fatalf("removing the v15 indexing table for upgrade proof: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE resource_derivatives`); err != nil {
		t.Fatalf("removing the v14 derivative table for upgrade proof: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE purge_jobs`); err != nil {
		t.Fatalf("removing the v13 purge table for upgrade proof: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE recycle_entries`); err != nil {
		t.Fatalf("removing the v13 recycle table for upgrade proof: %v", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version >= 13`); err != nil {
		t.Fatalf("restoring the exact v12 migration prefix: %v", err)
	}
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 12); err != nil {
		t.Fatalf("verifying the recycled v12 MySQL prefix: %v", err)
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		t.Fatalf("upgrading the recycled MySQL Resource to v13: %v", err)
	}
	var backfilledEntry, backfilledJob string
	var recycledAt, purgeAfter int64
	if err := db.QueryRowContext(ctx, `SELECT e.state, e.recycled_at, e.purge_after, j.state
		FROM recycle_entries e JOIN purge_jobs j ON j.resource_id = e.resource_id AND j.blob_id = e.resource_id
		WHERE e.resource_id = ?`, resource.ResourceID).Scan(&backfilledEntry, &recycledAt, &purgeAfter, &backfilledJob); err != nil {
		t.Fatalf("reading the v13 MySQL recycle backfill: %v", err)
	}
	if backfilledEntry != "recycled" || backfilledJob != "pending" || purgeAfter != recycledAt+(30*24*time.Hour).Microseconds() {
		t.Fatalf("v13 MySQL backfill entry=%q job=%q recycled_at=%d purge_after=%d", backfilledEntry, backfilledJob, recycledAt, purgeAfter)
	}
	clock.advance()
	if err := manager.RestoreResource(ctx, actor, resource.ResourceID, mysqlShareV2Audit("mysql84-p6-restore")); err != nil {
		t.Fatalf("P6 RestoreResource: %v", err)
	}
	check(authn.ResourceStatusActive)
	var cause string
	var revoked sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT revocation_cause, revoked_at FROM m6_shares WHERE id = ?`, share.Metadata.ID).Scan(&cause, &revoked); err != nil || cause != "resource_recycle" || !revoked.Valid {
		t.Fatalf("P6 direct Share was revived: cause=%q revoked=%v err=%v", cause, revoked, err)
	}
	if _, err := manager.GetShareV2Metadata(ctx, share.Token); !errors.Is(err, authn.ErrNotFound) {
		t.Fatalf("P6 direct Share bearer remained valid after restore: %v", err)
	}
	published, err := manager.PublishResource(ctx, actor, authn.PublishResourceRequest{ResourceID: resource.ResourceID, Audit: mysqlShareV2Audit("mysql84-p6-publish-restored")})
	if err != nil || published.Publication == nil {
		t.Fatalf("publishing restored MySQL resource: %v", err)
	}
	if descriptor, err := manager.ResolvePublicDownload(ctx, published.Publication.PublicID); err != nil || descriptor.ResourceID != resource.ResourceID {
		t.Fatalf("public download after MySQL restore: %v", err)
	}
	clock.advance()
	if err := manager.DeleteResource(ctx, actor, resource.ResourceID, mysqlShareV2Audit("mysql84-p6-delete-second")); err != nil {
		t.Fatalf("second P6 delete: %v", err)
	}
	if _, err := manager.ResolvePublicDownload(ctx, published.Publication.PublicID); !errors.Is(err, authn.ErrNotFound) {
		t.Fatalf("public download after second MySQL recycle: %v", err)
	}
	check(authn.ResourceStatusDeleted)
	if err := db.QueryRowContext(ctx, `SELECT purge_after FROM recycle_entries WHERE resource_id = ?`, resource.ResourceID).Scan(&purgeAfter); err != nil {
		t.Fatal(err)
	}
	if err := manager.RequestPermanentDelete(ctx, actor, resource.ResourceID, mysqlShareV2Audit("mysql84-p6-purge-request")); err != nil {
		t.Fatalf("requesting immediate P6 purge: %v", err)
	}
	if clock.Now().UnixMicro() >= purgeAfter {
		t.Fatal("permanent delete proof accidentally reached retention expiry")
	}
	purgeSession, err := loginMySQLLegacyTokenProofUser(ctx, manager, admin.Username, passwordValue, "mysql84-p6-purge-login")
	if err != nil {
		t.Fatal(err)
	}
	holder, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var installID int64
	if err := holder.QueryRowContext(ctx, `SELECT id FROM m1_install_state WHERE id = 1 FOR UPDATE`).Scan(&installID); err != nil || installID != 1 {
		_ = holder.Rollback()
		t.Fatalf("holding the P6 global first lock: id=%d err=%v", installID, err)
	}
	type claimResult struct {
		claim authn.PurgeClaim
		err   error
	}
	started := make(chan struct{})
	result := make(chan claimResult, 1)
	go func() {
		close(started)
		claim, err := competitor.ClaimPurgeJob(ctx, time.Minute)
		result <- claimResult{claim: claim, err: err}
	}()
	<-started
	select {
	case early := <-result:
		_ = holder.Rollback()
		t.Fatalf("P6 competitor crossed the held first lock: %+v", early)
	case <-time.After(250 * time.Millisecond):
	}
	if err := holder.Commit(); err != nil {
		t.Fatalf("releasing the P6 global first lock: %v", err)
	}
	claimed := <-result
	if claimed.err != nil {
		t.Fatalf("claiming after the P6 first lock release: %v", claimed.err)
	}
	firstClaim := claimed.claim
	if _, err := manager.ClaimPurgeJob(ctx, time.Minute); !errors.Is(err, authn.ErrNotFound) {
		t.Fatalf("second P6 claimant after committed claim: %v", err)
	}
	if err := manager.RestoreResource(ctx, purgeSession.Session.Actor, resource.ResourceID, mysqlShareV2Audit("mysql84-p6-restore-claimed")); !errors.Is(err, authn.ErrConflict) {
		t.Fatalf("restoring claimed P6 Resource: %v", err)
	}
	clock.now = firstClaim.ClaimExpiresAt
	secondClaim, err := manager.ClaimPurgeJob(ctx, time.Minute)
	if err != nil || secondClaim.JobID != firstClaim.JobID || secondClaim.ClaimID == firstClaim.ClaimID {
		t.Fatalf("taking over expired P6 purge claim: first=%+v second=%+v err=%v", firstClaim, secondClaim, err)
	}
	if err := manager.BeginPurge(ctx, firstClaim); !errors.Is(err, authn.ErrConflict) {
		t.Fatalf("beginning P6 purge with stale claim: %v", err)
	}
	if err := manager.BeginPurge(ctx, secondClaim); err != nil {
		t.Fatalf("beginning P6 purge: %v", err)
	}
	if err := manager.MarkPurgeReconcileRequired(ctx, secondClaim); err != nil {
		t.Fatalf("reconciling unknown P6 purge outcome: %v", err)
	}
	var recycleState, purgeState, blobState, chargeState string
	if err := db.QueryRowContext(ctx, `SELECT e.state, j.state, b.state, q.state
		FROM recycle_entries e JOIN purge_jobs j ON j.resource_id = e.resource_id
		JOIN m4_blobs b ON b.id = j.blob_id
		JOIN storage_quota_objects q ON q.target_type = 'resource' AND q.target_id = e.resource_id
		WHERE e.resource_id = ?`, resource.ResourceID).Scan(&recycleState, &purgeState, &blobState, &chargeState); err != nil {
		t.Fatal(err)
	}
	if recycleState != "purge_pending" || purgeState != "reconcile_required" || blobState != "accounted" || chargeState != "accounted" {
		t.Fatalf("P6 purge boundary recycle=%q job=%q blob=%q charge=%q", recycleState, purgeState, blobState, chargeState)
	}
	var beforeBytes, beforeCount, beforeVersion int64
	if err := db.QueryRowContext(ctx, `SELECT committed_bytes, committed_count, version FROM storage_quota_accounts WHERE user_id = ?`, admin.ID).Scan(&beforeBytes, &beforeCount, &beforeVersion); err != nil {
		t.Fatal(err)
	}
	candidate, err := manager.NextPurgeReconciliation(ctx)
	if err != nil || candidate.JobID != secondClaim.JobID || candidate.ClaimID != secondClaim.ClaimID {
		t.Fatalf("reading authenticated P6 reconciliation candidate: claim=%+v err=%v", candidate, err)
	}
	if outcome, err := service.PurgeVerifiedBlob(ctx, intake.BlobDescriptor{
		StorageKey: candidate.StorageKey, ArtifactID: candidate.ArtifactID, ArtifactIdentity: candidate.ArtifactIdentity,
		Size: candidate.Size, SHA256: hex.EncodeToString(candidate.SHA256),
	}); err != nil || outcome != intake.PurgeDurablyRemoved {
		t.Fatalf("durably removing the P6 MySQL fixture: outcome=%v err=%v", outcome, err)
	}
	if err := manager.CompletePurge(ctx, candidate); err != nil {
		t.Fatalf("completing reconciled P6 purge: %v", err)
	}
	if err := manager.CompletePurge(ctx, candidate); err != nil {
		t.Fatalf("repeating completed P6 purge: %v", err)
	}
	var committedBytes, committedCount, accountVersion, completionEvents int64
	if err := db.QueryRowContext(ctx, `SELECT committed_bytes, committed_count, version FROM storage_quota_accounts WHERE user_id = ?`, admin.ID).Scan(&committedBytes, &committedCount, &accountVersion); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT e.state, j.state, b.state, q.state
		FROM recycle_entries e JOIN purge_jobs j ON j.resource_id = e.resource_id
		JOIN m4_blobs b ON b.id = j.blob_id
		JOIN storage_quota_objects q ON q.target_type = 'resource' AND q.target_id = e.resource_id
		WHERE e.resource_id = ?`, resource.ResourceID).Scan(&recycleState, &purgeState, &blobState, &chargeState); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'purge_job' AND target_id = ? AND action = 'purge_job.complete'`, strconv.FormatInt(candidate.JobID, 10)).Scan(&completionEvents); err != nil {
		t.Fatal(err)
	}
	if recycleState != "purged" || purgeState != "purged" || blobState != "purged" || chargeState != "released" ||
		committedBytes != beforeBytes-candidate.Size || committedCount != beforeCount-1 || accountVersion != beforeVersion+1 || completionEvents != 1 {
		t.Fatalf("P6 terminal recycle/job/blob/charge=%q/%q/%q/%q quota=%d/%d/%d before=%d/%d/%d events=%d",
			recycleState, purgeState, blobState, chargeState, committedBytes, committedCount, accountVersion, beforeBytes, beforeCount, beforeVersion, completionEvents)
	}
	if _, err := manager.NextPurgeReconciliation(ctx); !errors.Is(err, authn.ErrNotFound) {
		t.Fatalf("completed P6 purge remained reconcilable: %v", err)
	}
	if err := manager.VerifyStorageQuota(ctx); err != nil {
		t.Fatalf("P6 terminal storage quota: %v", err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("P6 purge audit chain: %v", err)
	}
	verifyMySQL84DerivativePurge(t, ctx, db, manager, service, actor, admin.ID, clock)

	rows, err := db.QueryContext(ctx, `SELECT action, reason, request_id, actor_user_id, auth_method, source_channel,
		JSON_UNQUOTE(JSON_EXTRACT(before_json, '$.status')), JSON_UNQUOTE(JSON_EXTRACT(after_json, '$.status'))
		FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action IN ('resource.delete', 'resource.restore') ORDER BY event_id`, strconv.FormatInt(resource.ResourceID, 10))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	want := []struct{ action, reason, request, before, after string }{
		{"resource.delete", "resource_deleted", "mysql84-p6-delete-first", "active", "deleted"},
		{"resource.restore", "resource_restored", "mysql84-p6-restore", "deleted", "active"},
		{"resource.delete", "resource_deleted", "mysql84-p6-delete-second", "active", "deleted"},
	}
	index := 0
	for rows.Next() {
		var action, reason, request, method, source, before, after string
		var actorID int64
		if err := rows.Scan(&action, &reason, &request, &actorID, &method, &source, &before, &after); err != nil {
			t.Fatal(err)
		}
		if index >= len(want) || (struct{ action, reason, request, before, after string }{action, reason, request, before, after}) != want[index] || actorID != admin.ID || method != string(authn.AuthMethodSession) || source != string(authn.SourceWeb) {
			t.Fatalf("P6 lifecycle audit event %d differs", index)
		}
		index++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if index != len(want) {
		t.Fatalf("P6 lifecycle audit event count = %d, want %d", index, len(want))
	}
	verifyMySQLPublicHistory(t, ctx, competitorDB, competitor, manager, service, actor, clock)
}

func verifyMySQLPublicHistory(t *testing.T, ctx context.Context, db *sql.DB, reader, writer *authn.Manager, service *intake.Service, actor authn.Actor, clock *mysqlContentProofClock) {
	// The competitor pool has one connection; session counters exclude fixture writes.
	selects := func() int {
		var name string
		var count int
		if err := db.QueryRowContext(ctx, `SHOW SESSION STATUS LIKE 'Com_select'`).Scan(&name, &count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	resource, err := uploadMySQLContentProofResource(ctx, writer, service, actor, "history.txt", "public read history")
	if err != nil {
		t.Fatal(err)
	}
	root, err := writer.GetRootFolder(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := reader.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	for round := 0; round <= 4; round++ {
		if round > 0 {
			clock.advance()
			if _, err := writer.ReplaceResourceV2(ctx, actor, authn.ReplaceResourceV2Request{ResourceID: resource.ResourceID, FolderID: root.ID, Name: "history.txt", Title: strconv.Itoa(round), Audit: mysqlShareV2Audit("history-edit")}); err != nil {
				t.Fatal(err)
			}
			if err := writer.DeleteResource(ctx, actor, resource.ResourceID, mysqlShareV2Audit("history-delete")); err != nil {
				t.Fatal(err)
			}
			if err := writer.RestoreResource(ctx, actor, resource.ResourceID, mysqlShareV2Audit("history-restore")); err != nil {
				t.Fatal(err)
			}
		}
		if round == 2 || round == 3 {
			continue
		}
		published, err := writer.PublishResource(ctx, actor, authn.PublishResourceRequest{ResourceID: resource.ResourceID, Audit: mysqlShareV2Audit("history-publish")})
		if err != nil || published.Publication == nil {
			t.Fatalf("history publish: %v", err)
		}
		id := published.Publication.PublicID
		before, start := selects(), time.Now()
		measure := func(op string) {
			elapsed := time.Since(start)
			after := selects()
			t.Logf("cycles=%d %s selects=%d elapsed=%v", round, op, after-before, elapsed)
			before, start = after, time.Now()
		}
		if page, err := reader.ListPublications(ctx, authn.PublicPublicationQuery{Limit: 1}); err != nil || len(page.Publications) != 1 || page.Publications[0].PublicID != id {
			t.Fatalf("history list: %v", err)
		}
		measure("list")
		if _, err := reader.GetPublicPublication(ctx, id); err != nil {
			t.Fatal(err)
		}
		measure("detail")
		d, err := reader.ResolvePublicDownload(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		d, err = reader.AdmitPublicDownload(ctx, id, d)
		if err != nil {
			t.Fatal(err)
		}
		measure("resolve+admit")
		if err := reader.ReleaseTrafficDownload(ctx, d.TrafficAttemptID); err != nil {
			t.Fatal(err)
		}
	}
}

func verifyMySQL84DerivativePurge(t *testing.T, ctx context.Context, db *sql.DB, manager *authn.Manager, service *intake.Service, actor authn.Actor, ownerID int64, clock *mysqlContentProofClock) {
	t.Helper()
	resource, err := uploadMySQLContentProofResource(ctx, manager, service, actor, "mysql84-p7-source.bin", "oracle mysql 8.4 P7 derivative purge")
	if err != nil {
		t.Fatalf("P7 source upload: %v", err)
	}
	bound, err := manager.BindActor(ctx, actor, authn.AuditMetadata{RequestID: "mysql84-p7-thumbnail-upload", Source: authn.SourceWeb})
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	size := int64(encoded.Len())
	if _, err := service.Upload(ctx, intake.Request{
		Principal: bound, OriginalFilename: "thumbnail.png", DeclaredMIME: "image/png", ExpectedSize: &size, Payload: bytes.NewReader(encoded.Bytes()),
		Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: resource.ResourceID, Kind: "thumbnail", GeneratorVersion: 1, Width: 2, Height: 1}},
	}); err != nil {
		t.Fatalf("P7 derivative upload: %v", err)
	}
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	share, err := manager.CreateShareV2(ctx, actor, authn.CreateShareV2Request{
		TargetType: authn.ShareV2TargetResource, TargetID: resource.ResourceID, ExpiresAt: clock.Now().Add(time.Hour), Audit: mysqlShareV2Audit("mysql84-p7-share-create"),
	})
	if err != nil {
		t.Fatal(err)
	}
	thumbnail, err := manager.ResolveShareV2Thumbnail(ctx, share.Token, 0)
	if err != nil || thumbnail.ResourceID != resource.ResourceID || thumbnail.SizeBytes != size {
		t.Fatalf("P7 thumbnail probe = %+v, %v", thumbnail, err)
	}
	thumbnail, err = manager.AdmitShareV2Thumbnail(ctx, share.Token, 0)
	if err != nil || thumbnail.TrafficAttemptID == "" {
		t.Fatalf("P7 thumbnail admission = %+v, %v", thumbnail, err)
	}
	thumbnail, err = manager.CommitShareV2Thumbnail(ctx, share.Token, thumbnail)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.SettleTrafficDownload(ctx, thumbnail.TrafficAttemptID, authn.ShareV2TransferCompleted, size); err != nil {
		t.Fatal(err)
	}
	var trafficSource, trafficState, settlementState string
	var trafficBlob, actualBytes, consumedDownloads, reservedDownloads, downloadCount int64
	if err := db.QueryRowContext(ctx, `SELECT a.source_type, a.content_blob_id, a.state, r.settlement_state, r.actual_bytes,
		p.consumed_downloads, p.reserved_downloads, c.download_count
		FROM traffic_attempts a JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id
		JOIN m6_share_download_policies p ON p.share_id = ? JOIN m6_share_counters c ON c.share_id = p.share_id
		WHERE a.id = ?`, share.Metadata.ID, thumbnail.TrafficAttemptID).
		Scan(&trafficSource, &trafficBlob, &trafficState, &settlementState, &actualBytes, &consumedDownloads, &reservedDownloads, &downloadCount); err != nil {
		t.Fatal(err)
	}
	if trafficSource != "share_thumbnail" || trafficBlob != thumbnail.BlobID || trafficState != "completed" || settlementState != "settled" || actualBytes != size || consumedDownloads != 0 || reservedDownloads != 0 || downloadCount != 0 {
		t.Fatalf("P7 thumbnail traffic = %q/%d/%q/%q/%d share=%d/%d/%d", trafficSource, trafficBlob, trafficState, settlementState, actualBytes, consumedDownloads, reservedDownloads, downloadCount)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	clock.advance()
	if err := manager.DeleteResource(ctx, actor, resource.ResourceID, mysqlShareV2Audit("mysql84-p7-delete")); err != nil {
		t.Fatal(err)
	}
	if err := manager.RequestPermanentDelete(ctx, actor, resource.ResourceID, mysqlShareV2Audit("mysql84-p7-purge-request")); err != nil {
		t.Fatal(err)
	}
	var jobs, derivativeCharges int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM purge_jobs WHERE resource_id = ?`, resource.ResourceID).Scan(&jobs); err != nil || jobs != 2 {
		t.Fatalf("P7 purge job inventory = %d, %v", jobs, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects o JOIN resource_derivatives d ON d.id = o.target_id WHERE d.resource_id = ? AND o.target_type = 'derivative' AND o.charged_count = 0 AND o.state = 'accounted'`, resource.ResourceID).Scan(&derivativeCharges); err != nil || derivativeCharges != 1 {
		t.Fatalf("P7 derivative charge inventory = %d, %v", derivativeCharges, err)
	}
	for index := 0; index < 2; index++ {
		claim, err := manager.ClaimPurgeJob(ctx, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if err := manager.BeginPurge(ctx, claim); err != nil {
			t.Fatal(err)
		}
		if outcome, err := service.PurgeVerifiedBlob(ctx, intake.BlobDescriptor{StorageKey: claim.StorageKey, ArtifactID: claim.ArtifactID, ArtifactIdentity: claim.ArtifactIdentity, Size: claim.Size, SHA256: hex.EncodeToString(claim.SHA256)}); err != nil || outcome != intake.PurgeDurablyRemoved {
			t.Fatalf("P7 physical purge %d: outcome=%v err=%v", index, outcome, err)
		}
		if err := manager.CompletePurge(ctx, claim); err != nil {
			t.Fatal(err)
		}
		var entryState string
		if err := db.QueryRowContext(ctx, `SELECT state FROM recycle_entries WHERE resource_id = ?`, resource.ResourceID).Scan(&entryState); err != nil {
			t.Fatal(err)
		}
		want := "purge_pending"
		if index == 1 {
			want = "purged"
		}
		if entryState != want {
			t.Fatalf("P7 purge step %d entry state = %q, want %q", index, entryState, want)
		}
		if _, err := manager.VerifyAuditChain(ctx); err != nil {
			t.Fatalf("P7 purge step %d audit chain: %v", index, err)
		}
		if err := manager.VerifyStorageQuota(ctx); err != nil {
			t.Fatalf("P7 purge step %d quota: %v", index, err)
		}
	}
	var committedBytes, committedCount, purgedJobs, releasedCharges int64
	if err := db.QueryRowContext(ctx, `SELECT committed_bytes, committed_count FROM storage_quota_accounts WHERE user_id = ?`, ownerID).Scan(&committedBytes, &committedCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM purge_jobs WHERE resource_id = ? AND state = 'purged'`, resource.ResourceID).Scan(&purgedJobs); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects o WHERE o.state = 'released' AND (o.target_type = 'resource' AND o.target_id = ? OR o.target_type = 'derivative' AND o.target_id IN (SELECT id FROM resource_derivatives WHERE resource_id = ?))`, resource.ResourceID, resource.ResourceID).Scan(&releasedCharges); err != nil {
		t.Fatal(err)
	}
	if committedBytes != 0 || committedCount != 0 || purgedJobs != 2 || releasedCharges != 2 {
		t.Fatalf("P7 terminal quota/jobs/charges = %d/%d/%d/%d", committedBytes, committedCount, purgedJobs, releasedCharges)
	}
}
