package authn

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestGetMyStatsUsesCurrentPolicyAndCurrentMonthBucket(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 12)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	storageLimit, countLimit, egressLimit, bandwidth := int64(50), int64(5), int64(100), int64(25)
	if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), session.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: admin.ID, ExpectedPolicyVersion: 1,
		NumericLimits: NullablePolicyLimits{StorageQuotaBytes: &storageLimit, MaxFileCount: &countLimit, MonthlyEgressBytes: &egressLimit, DownloadBandwidthBPS: &bandwidth},
		Audit:         requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "stats-me.txt")
	lease, err := environment.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	settled, err := environment.manager.AdmitResourceDownload(context.Background(), session.Session.Actor, resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.CommitResourceDownload(context.Background(), session.Session.Actor, settled); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.SettleTrafficDownload(context.Background(), settled.TrafficAttemptID, ShareV2TransferInterrupted, 7); err != nil {
		t.Fatal(err)
	}
	reserved, err := environment.manager.AdmitResourceDownload(context.Background(), session.Session.Actor, resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	periodStart, periodEnd := trafficMonth(environment.clock.Now())

	stats, err := environment.manager.GetMyStats(context.Background(), session.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Storage != (StorageStats{CommittedBytes: resource.Size, LimitBytes: 50, CommittedCount: 1, LimitCount: 5}) {
		t.Fatalf("storage = %+v", stats.Storage)
	}
	if stats.MonthlyEgress.PeriodStartUTC.UnixMicro() != periodStart || stats.MonthlyEgress.PeriodEndUTC.UnixMicro() != periodEnd ||
		stats.MonthlyEgress.CommittedBytes != 7 || stats.MonthlyEgress.ReservedBytes != resource.Size || stats.MonthlyEgress.LimitBytes != 100 {
		t.Fatalf("monthly egress = %+v", stats.MonthlyEgress)
	}
	if stats.EffectiveDownloadBandwidthBPS != 25 {
		t.Fatalf("bandwidth = %d", stats.EffectiveDownloadBandwidthBPS)
	}
	if err := environment.manager.ReleaseTrafficDownload(context.Background(), reserved.TrafficAttemptID); err != nil {
		t.Fatal(err)
	}
}

func TestAdminStatsAggregatesCurrentMonthAndRequiresAdmin(t *testing.T) {
	t.Run("aggregate", func(t *testing.T) {
		environment := newTestEnvironmentAtVersion(t, 4, 12)
		admin := bootstrapAdmin(t, environment)
		user, userPassword := addUser(t, environment, "stats-user", RoleUser)
		adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
		userSession := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
		service := newIntakeService(t, environment)
		adminResource := uploadAuditedResource(t, environment, service, adminSession.Session.Actor, "admin-stats.txt")
		userResource := uploadAuditedResource(t, environment, service, userSession.Session.Actor, "user-stats.txt")
		lease, err := environment.manager.RegisterRuntime(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = lease.Close() })
		for _, download := range []struct {
			actor  Actor
			id     int64
			actual int64
		}{{adminSession.Session.Actor, adminResource.ID, 5}, {userSession.Session.Actor, userResource.ID, 7}} {
			descriptor, err := environment.manager.AdmitResourceDownload(context.Background(), download.actor, download.id)
			if err != nil {
				t.Fatal(err)
			}
			if err := environment.manager.CommitResourceDownload(context.Background(), download.actor, descriptor); err != nil {
				t.Fatal(err)
			}
			if err := environment.manager.SettleTrafficDownload(context.Background(), descriptor.TrafficAttemptID, ShareV2TransferInterrupted, download.actual); err != nil {
				t.Fatal(err)
			}
		}
		reserved, err := environment.manager.AdmitResourceDownload(context.Background(), userSession.Session.Actor, userResource.ID)
		if err != nil {
			t.Fatal(err)
		}
		periodStart, periodEnd := trafficMonth(environment.clock.Now())

		stats, err := environment.manager.GetAdminStats(context.Background(), adminSession.Session.Actor)
		if err != nil {
			t.Fatal(err)
		}
		if stats.Storage != (AdminStorageStats{CommittedBytes: adminResource.Size + userResource.Size, CommittedCount: 2}) {
			t.Fatalf("storage = %+v", stats.Storage)
		}
		if stats.MonthlyEgress.PeriodStartUTC.UnixMicro() != periodStart || stats.MonthlyEgress.PeriodEndUTC.UnixMicro() != periodEnd || stats.MonthlyEgress.CommittedBytes != 12 || stats.MonthlyEgress.ReservedBytes != userResource.Size {
			t.Fatalf("monthly egress = %+v", stats.MonthlyEgress)
		}

		if _, err := environment.manager.GetAdminStats(context.Background(), userSession.Session.Actor); !errors.Is(err, ErrPermissionDenied) {
			t.Fatalf("non-admin GetAdminStats() error = %v", err)
		}
		if _, err := environment.manager.GetPublicationStats(context.Background(), userSession.Session.Actor, 7); !errors.Is(err, ErrPermissionDenied) {
			t.Fatalf("non-admin publication stats error = %v", err)
		}
		if err := environment.manager.ReleaseTrafficDownload(context.Background(), reserved.TrafficAttemptID); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("zero current month", func(t *testing.T) {
		environment := newTestEnvironmentAtVersion(t, 2, 12)
		admin := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
		stats, err := environment.manager.GetAdminStats(context.Background(), session.Session.Actor)
		if err != nil {
			t.Fatal(err)
		}
		periodStart, periodEnd := trafficMonth(environment.clock.Now())
		if stats.MonthlyEgress.PeriodStartUTC.UnixMicro() != periodStart || stats.MonthlyEgress.PeriodEndUTC.UnixMicro() != periodEnd || stats.MonthlyEgress.CommittedBytes != 0 || stats.MonthlyEgress.ReservedBytes != 0 {
			t.Fatalf("monthly egress = %+v", stats.MonthlyEgress)
		}
	})
}

func TestPublicationStatsBoundariesAndWithdrawal(t *testing.T) {
	env := newTestEnvironmentAtVersion(t, 2, 12)
	admin := bootstrapAdmin(t, env)
	actor := beginAndLogin(t, env, admin.Username, testPassword, SourceWeb).Session.Actor
	ctx := context.Background()
	read := func(days int) PublicationStats {
		t.Helper()
		stats, err := env.manager.GetPublicationStats(ctx, actor, days)
		if err != nil || len(stats.Daily) != days {
			t.Fatalf("stats: %+v %v", stats, err)
		}
		return stats
	}
	if read(7).HasHistory {
		t.Fatal("unexpected event history")
	}
	r := uploadAuditedResource(t, env, newIntakeService(t, env), actor, "daily.txt")
	p, err := env.manager.PublishResource(ctx, actor, PublishResourceRequest{ResourceID: r.ID, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	now := env.clock.Now().UTC()
	start := now.Truncate(24*time.Hour).AddDate(0, 0, -6).UnixMicro()
	// Synthetic timestamps belong only to the aggregation test, never to the audited fixture.
	tx, err := env.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	window := func(days int) PublicationStats {
		t.Helper()
		s, err := publicationStatsTx(ctx, tx, now, days)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for i, at := range []int64{start - 1, start, now.UnixMicro(), now.UnixMicro() + 1} {
		_, err := tx.Exec(`INSERT INTO m5_publication_access_events(event_id,publication_id,kind,occurred_at) VALUES (?,?,?,?)`, fmt.Sprintf("%043d", i), p.Publication.ID, []string{"view", "view", "download", "download"}[i], at)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			s := window(7)
			if !s.HasHistory || len(s.Top) != 0 {
				t.Fatalf("older history: %+v", s)
			}
		}
	}
	s := window(7)
	if s.Daily[0].Views != 1 || s.Daily[6].Downloads != 1 || len(s.Top) != 1 || s.Top[0].Views != 1 || s.Top[0].Downloads != 1 || s.Top[0].Name != "daily.txt" || window(30).Daily[22].Views != 1 {
		t.Fatalf("boundary: %+v", s)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := env.manager.GetPublicPublication(ctx, p.Publication.PublicID); err != nil {
		t.Fatal(err)
	}
	if s := read(7); len(s.Top) != 1 || s.Top[0].Views != 1 {
		t.Fatalf("active: %+v", s)
	}
	if _, err := env.manager.UnpublishPublication(ctx, actor, UnpublishPublicationRequest{PublicationID: p.Publication.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if s := read(7); len(s.Top) != 0 || s.Daily[6].Views != 1 {
		t.Fatalf("withdrawn: %+v", s)
	}
}

func TestTrafficStatsRequireV12(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 2, 11)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	if _, err := environment.manager.GetMyStats(context.Background(), session.Session.Actor); !errors.Is(err, ErrServiceUnavailable) {
		t.Fatalf("GetMyStats() error = %v", err)
	}
	if _, err := environment.manager.GetAdminStats(context.Background(), session.Session.Actor); !errors.Is(err, ErrServiceUnavailable) {
		t.Fatalf("GetAdminStats() error = %v", err)
	}
}

func TestDownloadBandwidthUsesStrictestGlobalGroupAndUserLimit(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 12)
	environment.manager.systemPolicyLimits.DownloadBandwidthBPS = 120
	admin := bootstrapAdmin(t, environment)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	group, err := environment.manager.CreateGroup(context.Background(), adminSession.Session.Actor, CreateGroupRequest{
		Name: "limited-bandwidth", Status: GroupStatusActive, Capabilities: allPolicyCapabilities(),
		NumericLimits: PolicyLimits{DownloadBandwidthBPS: 40}, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	user, err := environment.manager.CreateUserInGroup(context.Background(), adminSession.Session.Actor, CreateUserRequest{
		Username: "limited-bandwidth-user", Password: []byte("limited bandwidth user password"), GroupID: group.ID, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	userSession := beginAndLogin(t, environment, user.Username, []byte("limited bandwidth user password"), SourceWeb)
	for index, test := range []struct {
		userLimit int64
		want      int64
	}{{0, 40}, {20, 20}, {200, 40}} {
		value := test.userLimit
		if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
			UserID: user.ID, ExpectedPolicyVersion: int64(index + 1), NumericLimits: NullablePolicyLimits{DownloadBandwidthBPS: &value}, Audit: requestAudit(SourceWeb),
		}); err != nil {
			t.Fatal(err)
		}
		stats, err := environment.manager.GetMyStats(context.Background(), userSession.Session.Actor)
		if err != nil || stats.EffectiveDownloadBandwidthBPS != test.want {
			t.Fatalf("user limit %d -> effective %d, err %v; want %d", value, stats.EffectiveDownloadBandwidthBPS, err, test.want)
		}
	}
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), userSession.Session.Actor, "bandwidth.txt")
	lease, err := environment.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	descriptor, err := environment.manager.AdmitResourceDownload(context.Background(), adminSession.Session.Actor, resource.ID)
	if err != nil || descriptor.Bandwidth != (DownloadBandwidthPolicy{GlobalBPS: 120, GroupID: group.ID, GroupBPS: 40, UserID: user.ID, UserBPS: 200}) {
		t.Fatalf("admin download bandwidth owner policy = %+v, %v", descriptor.Bandwidth, err)
	}
	if err := environment.manager.ReleaseTrafficDownload(context.Background(), descriptor.TrafficAttemptID); err != nil {
		t.Fatal(err)
	}
}
