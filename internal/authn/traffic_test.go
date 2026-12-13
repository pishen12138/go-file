package authn

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestPublicationTrafficLifecycleKeepsEventAtomic(t *testing.T) {
	fixture := newShareV2TrafficTestFixture(t)
	ctx := context.Background()
	lease, err := fixture.environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	published, err := fixture.environment.manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || published.Publication == nil {
		t.Fatalf("PublishResource() = %+v, %v", published, err)
	}
	descriptor, err := fixture.environment.manager.ResolvePublicDownload(ctx, published.Publication.PublicID)
	if err != nil {
		t.Fatal(err)
	}

	// Only one full response fits; hold the winning reservation until both return.
	type admission struct {
		download PublicDownloadDescriptor
		err      error
	}
	start := make(chan struct{})
	results := make(chan admission, 2)
	for range 2 {
		go func() {
			<-start
			d, err := fixture.environment.manager.AdmitPublicDownload(ctx, descriptor.PublicID, descriptor)
			results <- admission{d, err}
		}()
	}
	close(start)
	winner, denied := <-results, <-results
	if winner.err != nil {
		winner, denied = denied, winner
	}
	if winner.err != nil || !errors.Is(denied.err, ErrTrafficQuotaExceeded) {
		t.Fatalf("last monthly allowance: %v, %v", winner.err, denied.err)
	}
	released := winner.download
	assertTrafficAttempt(t, fixture.environment.db, released.TrafficAttemptID, trafficSourcePublication, fixture.owner.ID, "admitted", "active", fixture.resource.Size, 0)
	assertPublicationDownloads(t, fixture.environment.db, published.Publication.ID, 0)
	if err := fixture.environment.manager.ReleaseTrafficDownload(ctx, released.TrafficAttemptID); err != nil {
		t.Fatal(err)
	}
	assertTrafficAttempt(t, fixture.environment.db, released.TrafficAttemptID, trafficSourcePublication, fixture.owner.ID, "released_prewrite", "settled", fixture.resource.Size, 0)
	assertPublicationDownloads(t, fixture.environment.db, published.Publication.ID, 0)

	admitted, err := fixture.environment.manager.AdmitPublicDownload(ctx, descriptor.PublicID, descriptor)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := fixture.environment.manager.CommitPublicDownload(ctx, descriptor.PublicID, admitted)
	if err != nil {
		t.Fatal(err)
	}
	if committed.TrafficAttemptID != admitted.TrafficAttemptID {
		t.Fatalf("committed attempt = %q, want %q", committed.TrafficAttemptID, admitted.TrafficAttemptID)
	}
	assertTrafficAttempt(t, fixture.environment.db, admitted.TrafficAttemptID, trafficSourcePublication, fixture.owner.ID, "write_intent", "active", fixture.resource.Size, 0)
	var eventID string
	if err := fixture.environment.db.QueryRow(`SELECT event_id FROM m5_publication_access_events WHERE publication_id = ? AND kind = 'download'`, published.Publication.ID).Scan(&eventID); err != nil || eventID != admitted.TrafficAttemptID {
		t.Fatalf("publication event = %q, %v; want attempt %q", eventID, err, admitted.TrafficAttemptID)
	}
	if err := fixture.environment.manager.SettleTrafficDownload(ctx, admitted.TrafficAttemptID, ShareV2TransferInterrupted, 1); err != nil {
		t.Fatal(err)
	}
	assertTrafficAttempt(t, fixture.environment.db, admitted.TrafficAttemptID, trafficSourcePublication, fixture.owner.ID, "interrupted", "settled", fixture.resource.Size, 1)
	if _, err := fixture.environment.manager.AdmitPublicDownload(ctx, descriptor.PublicID, descriptor); !errors.Is(err, ErrTrafficQuotaExceeded) {
		t.Fatalf("AdmitPublicDownload(after partial transfer) error = %v, want ErrTrafficQuotaExceeded", err)
	}
	assertPublicationDownloads(t, fixture.environment.db, published.Publication.ID, 1)
}

func TestAuthenticatedAdminDownloadChargesResourceOwner(t *testing.T) {
	fixture := newShareV2TrafficTestFixture(t)
	ctx := context.Background()
	lease, err := fixture.environment.manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })

	resource, err := fixture.environment.manager.AdmitResourceDownload(ctx, fixture.adminSession.Session.Actor, fixture.resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resource.OwnerID != fixture.owner.ID || resource.BlobID <= 0 {
		t.Fatalf("admitted resource owner/blob = %d/%d, want %d/positive", resource.OwnerID, resource.BlobID, fixture.owner.ID)
	}
	assertTrafficAttempt(t, fixture.environment.db, resource.TrafficAttemptID, trafficSourceAuthenticated, fixture.owner.ID, "admitted", "active", fixture.resource.Size, 0)
	if err := fixture.environment.manager.CommitResourceDownload(ctx, fixture.adminSession.Session.Actor, resource); err != nil {
		t.Fatal(err)
	}
	if err := fixture.environment.manager.SettleTrafficDownload(ctx, resource.TrafficAttemptID, ShareV2TransferCompleted, resource.Size); err != nil {
		t.Fatal(err)
	}
	assertTrafficAttempt(t, fixture.environment.db, resource.TrafficAttemptID, trafficSourceAuthenticated, fixture.owner.ID, "completed", "settled", fixture.resource.Size, fixture.resource.Size)
}

func TestTrafficDownloadCompatibilityBeforeV12(t *testing.T) {
	for _, test := range []struct {
		name    string
		version int
	}{{"v10", 10}, {"v11", 11}} {
		t.Run(test.name, func(t *testing.T) {
			version := test.version
			environment := newTestEnvironmentAtVersion(t, 4, version)
			admin := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
			resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "compatibility.txt")
			admitted, err := environment.manager.AdmitResourceDownload(context.Background(), session.Session.Actor, resource.ID)
			if err != nil || admitted.TrafficAttemptID != "" {
				t.Fatalf("AdmitResourceDownload(v%d) = %+v, %v", version, admitted, err)
			}
			if err := environment.manager.CommitResourceDownload(context.Background(), session.Session.Actor, admitted); err != nil {
				t.Fatalf("CommitResourceDownload(v%d) error = %v", version, err)
			}
			if err := environment.manager.SettleTrafficDownload(context.Background(), "", ShareV2TransferCompleted, resource.Size); err != nil {
				t.Fatalf("SettleTrafficDownload(v%d) error = %v", version, err)
			}
		})
	}
}

func TestReconcileTrafficClosesPredecessorAttempts(t *testing.T) {
	for _, test := range []struct {
		name           string
		writeIntent    bool
		wantState      string
		wantSettlement string
	}{
		{name: "admitted", wantState: "released_prewrite", wantSettlement: "settled"},
		{name: "write intent", writeIntent: true, wantState: "unknown", wantSettlement: "unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newShareV2TrafficTestFixture(t)
			ctx := context.Background()
			predecessor, err := fixture.environment.manager.RegisterRuntime(ctx)
			if err != nil {
				t.Fatal(err)
			}
			resource, err := fixture.environment.manager.AdmitResourceDownload(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
			if err != nil {
				t.Fatal(err)
			}
			if test.writeIntent {
				if err := fixture.environment.manager.CommitResourceDownload(ctx, fixture.ownerSession.Session.Actor, resource); err != nil {
					t.Fatal(err)
				}
			}
			if err := predecessor.Close(); err != nil {
				t.Fatal(err)
			}
			successor, err := fixture.environment.manager.RegisterRuntime(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = successor.Close() })
			if err := fixture.environment.manager.ReconcileTraffic(ctx); err != nil {
				t.Fatal(err)
			}
			assertTrafficAttempt(t, fixture.environment.db, resource.TrafficAttemptID, trafficSourceAuthenticated, fixture.owner.ID, test.wantState, test.wantSettlement, fixture.resource.Size, 0)
			wantReserved := int64(0)
			if test.writeIntent {
				wantReserved = fixture.resource.Size
			}
			var reserved int64
			if err := fixture.environment.db.QueryRow(`SELECT reserved_bytes FROM transfer_buckets WHERE owner_user_id = ?`, fixture.owner.ID).Scan(&reserved); err != nil || reserved != wantReserved {
				t.Fatalf("bucket reserved = %d, %v; want %d", reserved, err, wantReserved)
			}
		})
	}
}

func assertTrafficAttempt(t *testing.T, db *sql.DB, attemptID, source string, ownerID int64, state, settlement string, reserved, actual int64) {
	t.Helper()
	var gotSource, gotState, gotSettlement string
	var gotOwner, gotReserved, gotActual int64
	var shareAttempt sql.NullString
	err := db.QueryRow(`SELECT a.share_transfer_attempt_id, a.source_type, a.owner_user_id, a.state, r.settlement_state, r.reserved_bytes, r.actual_bytes FROM traffic_attempts a JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id WHERE a.id = ?`, attemptID).Scan(&shareAttempt, &gotSource, &gotOwner, &gotState, &gotSettlement, &gotReserved, &gotActual)
	if err != nil || shareAttempt.Valid || gotSource != source || gotOwner != ownerID || gotState != state || gotSettlement != settlement || gotReserved != reserved || gotActual != actual {
		t.Fatalf("traffic attempt = share:%v source:%q owner:%d state:%q/%q bytes:%d/%d err:%v", shareAttempt, gotSource, gotOwner, gotState, gotSettlement, gotReserved, gotActual, err)
	}
}

func assertPublicationDownloads(t *testing.T, db *sql.DB, publicationID, want int64) {
	t.Helper()
	var events, counter int64
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM m5_publication_access_events WHERE publication_id = ? AND kind = 'download'), download_count FROM m5_publication_counters WHERE publication_id = ?`, publicationID, publicationID).Scan(&events, &counter); err != nil || events != want || counter != want {
		t.Fatalf("publication downloads = events:%d counter:%d err:%v, want %d", events, counter, err, want)
	}
}
