package authn

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type shareV2TestFixture struct {
	environment                              testEnvironment
	admin, owner, other                      User
	adminSession, ownerSession, otherSession SessionCredentials
	resource                                 Resource
}

func newShareV2TestFixture(t *testing.T) shareV2TestFixture {
	t.Helper()
	environment := newTestEnvironmentAtVersion(t, 6, 10)
	admin := bootstrapAdmin(t, environment)
	owner, ownerPassword := addUser(t, environment, "share-v2-owner", RoleUser)
	other, otherPassword := addUser(t, environment, "share-v2-other", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, environment, owner.Username, ownerPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), ownerSession.Session.Actor, "share-v2.txt")
	return shareV2TestFixture{
		environment: environment, admin: admin, owner: owner, other: other,
		adminSession: adminSession, ownerSession: ownerSession, otherSession: otherSession, resource: resource,
	}
}

func TestShareV2OwnerLifecyclePaginationAndRedaction(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	maximum := int64(3)
	request := CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID,
		ExpiresAt: fixture.environment.clock.Now().Add(5 * time.Minute), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	}
	first, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, request)
	if err != nil {
		t.Fatalf("CreateShareV2() error = %v", err)
	}
	if !strings.HasPrefix(first.Token, shareV2Prefix) || first.Metadata.ID <= 0 || first.Metadata.TargetID != fixture.resource.ID ||
		first.Metadata.Status != ShareV2StatusActive || first.Metadata.SharerDisplayName != fixture.owner.Username || first.Metadata.MaxDownloads == nil ||
		*first.Metadata.MaxDownloads != maximum || first.Metadata.RemainingDownloads == nil || *first.Metadata.RemainingDownloads != maximum {
		t.Fatalf("CreateShareV2() = %+v", first)
	}
	encoded, err := json.Marshal(first.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"token", "hmac", "key_id", "reserved_downloads", "revocation_cause", "detail_url", "download_url"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("management JSON leaks %q: %s", secret, encoded)
		}
	}

	second, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, request)
	if err != nil {
		t.Fatalf("CreateShareV2(second) error = %v", err)
	}
	page, err := manager.ListSharesV2(ctx, fixture.ownerSession.Session.Actor, PageRequest{Limit: 1})
	if err != nil || len(page.Shares) != 1 || page.Shares[0].ID != second.Metadata.ID || !page.HasMore || page.NextBeforeID == nil {
		t.Fatalf("ListSharesV2(first page) = %+v, %v", page, err)
	}
	next, err := manager.ListSharesV2(ctx, fixture.ownerSession.Session.Actor, PageRequest{BeforeID: *page.NextBeforeID, Limit: 1})
	if err != nil || len(next.Shares) != 1 || next.Shares[0].ID != first.Metadata.ID || next.HasMore || next.NextBeforeID != nil {
		t.Fatalf("ListSharesV2(next page) = %+v, %v", next, err)
	}

	fixture.environment.clock.Set(request.ExpiresAt.Add(time.Second))
	expired, err := manager.ListSharesV2(ctx, fixture.ownerSession.Session.Actor, PageRequest{})
	if err != nil || expired.Shares[0].Status != ShareV2StatusExpired || expired.Shares[0].RemainingDownloads == nil || *expired.Shares[0].RemainingDownloads != 0 {
		t.Fatalf("ListSharesV2(expired) = %+v, %v", expired, err)
	}
	revokedID, err := manager.RevokeShareV2(ctx, fixture.ownerSession.Session.Actor, RevokeShareV2Request{ShareID: first.Metadata.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || revokedID != first.Metadata.ID {
		t.Fatalf("RevokeShareV2(expired) = %d, %v", revokedID, err)
	}
	if _, err := manager.RevokeShareV2(ctx, fixture.ownerSession.Session.Actor, RevokeShareV2Request{ShareID: first.Metadata.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeShareV2(repeated) error = %v, want ErrNotFound", err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestShareV2ManagementIsSessionOnlyAndOwnerOnly(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	maximum := int64(2)
	request := CreateShareV2Request{TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb)}
	created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateShareV2(ctx, fixture.adminSession.Session.Actor, request); !errors.Is(err, ErrNotFound) {
		t.Fatalf("admin CreateShareV2(owner target) error = %v, want ErrNotFound", err)
	}
	if page, err := manager.ListSharesV2(ctx, fixture.adminSession.Session.Actor, PageRequest{}); err != nil || len(page.Shares) != 0 {
		t.Fatalf("admin ListSharesV2() = %+v, %v", page, err)
	}
	for name, actor := range map[string]Actor{"admin": fixture.adminSession.Session.Actor, "other": fixture.otherSession.Session.Actor} {
		if _, err := manager.RevokeShareV2(ctx, actor, RevokeShareV2Request{ShareID: created.Metadata.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s RevokeShareV2(owner Share) error = %v, want ErrNotFound", name, err)
		}
	}
	token, err := manager.CreateTokenV2(ctx, fixture.ownerSession.Session.Actor, CreateTokenV2Request{
		Name: "share-v2-bearer", Scopes: []TokenScope{TokenScopeUploadFile}, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := manager.AuthenticateTokenV2(ctx, token.Secret, requestAudit(SourceAPI), TokenScopeUploadFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ListSharesV2(ctx, principal.Actor, PageRequest{}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Bearer ListSharesV2() error = %v, want ErrUnauthenticated", err)
	}
	if _, err := manager.CreateShareV2(ctx, principal.Actor, request); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Bearer CreateShareV2() error = %v, want ErrUnauthenticated", err)
	}
	if _, err := manager.RevokeShareV2(ctx, principal.Actor, RevokeShareV2Request{ShareID: created.Metadata.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Bearer RevokeShareV2() error = %v, want ErrUnauthenticated", err)
	}
}

func TestShareV2PolicyAndLifecycleAuditFailClosed(t *testing.T) {
	for _, test := range []struct {
		name   string
		tamper func(testEnvironment, int64) error
	}{
		{name: "policy", tamper: func(environment testEnvironment, shareID int64) error {
			_, err := environment.db.Exec(`UPDATE m6_share_download_policies SET max_downloads = 4 WHERE share_id = ?`, shareID)
			return err
		}},
		{name: "lifecycle row", tamper: func(environment testEnvironment, shareID int64) error {
			_, err := environment.db.Exec(`UPDATE m6_shares SET sharer_display_name_snapshot = 'tampered' WHERE id = ?`, shareID)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newShareV2TestFixture(t)
			ctx := context.Background()
			maximum := int64(5)
			created, err := fixture.environment.manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
				TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID,
				ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := test.tamper(fixture.environment, created.Metadata.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.environment.manager.VerifyAuditChain(ctx); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(tamper) error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestShareV2EffectivePolicyControlsCreation(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	override, err := manager.GetUserPolicyOverride(ctx, fixture.adminSession.Session.Actor, fixture.owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	maxLifetime, maxDownloads := int64(600), int64(2)
	override, err = manager.ReplaceUserPolicyOverride(ctx, fixture.adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: fixture.owner.ID, ExpectedPolicyVersion: override.PolicyVersion,
		NumericLimits: NullablePolicyLimits{MaxShareLifetimeSeconds: &maxLifetime, MaxShareDownloads: &maxDownloads}, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	three := int64(3)
	base := CreateShareV2Request{TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(5 * time.Minute), MaxDownloads: &maxDownloads, Audit: requestAudit(SourceWeb)}
	for name, request := range map[string]CreateShareV2Request{
		"unlimited":        {TargetType: base.TargetType, TargetID: base.TargetID, ExpiresAt: base.ExpiresAt, Audit: base.Audit},
		"downloads exceed": {TargetType: base.TargetType, TargetID: base.TargetID, ExpiresAt: base.ExpiresAt, MaxDownloads: &three, Audit: base.Audit},
		"lifetime exceeds": {TargetType: base.TargetType, TargetID: base.TargetID, ExpiresAt: fixture.environment.clock.Now().Add(601 * time.Second), MaxDownloads: base.MaxDownloads, Audit: base.Audit},
	} {
		if _, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, request); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("CreateShareV2(%s) error = %v, want ErrInvalidInput", name, err)
		}
	}
	if _, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, base); err != nil {
		t.Fatalf("CreateShareV2(within limits) error = %v", err)
	}
	canShareFolder := false
	override, err = manager.ReplaceUserPolicyOverride(ctx, fixture.adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: fixture.owner.ID, ExpectedPolicyVersion: override.PolicyVersion,
		Capabilities:  NullablePolicyCapabilities{CanShareFolder: &canShareFolder},
		NumericLimits: NullablePolicyLimits{MaxShareLifetimeSeconds: &maxLifetime, MaxShareDownloads: &maxDownloads}, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := manager.GetRootFolder(ctx, fixture.ownerSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetFolder, TargetID: root.ID, ExpiresAt: base.ExpiresAt, MaxDownloads: base.MaxDownloads, Audit: base.Audit,
	}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("CreateShareV2(folder denied) error = %v, want ErrPermissionDenied", err)
	}
	canCreate := false
	if _, err := manager.ReplaceUserPolicyOverride(ctx, fixture.adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: fixture.owner.ID, ExpectedPolicyVersion: override.PolicyVersion,
		Capabilities:  NullablePolicyCapabilities{CanCreatePrivateShare: &canCreate},
		NumericLimits: NullablePolicyLimits{MaxShareLifetimeSeconds: &maxLifetime, MaxShareDownloads: &maxDownloads}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, base); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("CreateShareV2(capability denied) error = %v, want ErrPermissionDenied", err)
	}
}

func TestShareV2InputPolicyValidation(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name      string
		expires   time.Time
		limit     int64
		wantError bool
	}{
		{name: "future", expires: now.Add(time.Hour), limit: 3600},
		{name: "past", expires: now, limit: 3600, wantError: true},
		{name: "policy exceeded", expires: now.Add(3601 * time.Second), limit: 3600, wantError: true},
		{name: "hard cap", expires: now.Add(time.Duration(MaxShareLifetimeSeconds+1) * time.Second), wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := canonicalShareV2Expiry(now, test.expires, test.limit)
			if (err != nil) != test.wantError {
				t.Fatalf("canonicalShareV2Expiry() error = %v", err)
			}
		})
	}
	finite := int64(5)
	tooLarge := int64(6)
	zero := int64(0)
	for _, test := range []struct {
		value     *int64
		limit     int64
		wantError bool
	}{
		{value: nil, limit: 0},
		{value: &finite, limit: 0},
		{value: &finite, limit: 5},
		{value: nil, limit: 5, wantError: true},
		{value: &tooLarge, limit: 5, wantError: true},
		{value: &zero, limit: 0, wantError: true},
	} {
		err := validateShareV2DownloadLimit(test.value, test.limit)
		if (err != nil) != test.wantError {
			t.Fatalf("validateShareV2DownloadLimit(%v, %d) error = %v", test.value, test.limit, err)
		}
	}
}

func TestShareV2AnonymousResourceMetadataAndPageViews(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	maximum := int64(2)
	created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(10 * time.Minute),
		MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := manager.GetShareV2Metadata(ctx, created.Token)
	if err != nil || metadata.TargetType != ShareV2TargetResource || metadata.TargetID != fixture.resource.ID || metadata.Name == nil || *metadata.Name != fixture.resource.OriginalFilename ||
		metadata.Type == nil || *metadata.Type != "file" || metadata.SizeBytes == nil || *metadata.SizeBytes != fixture.resource.Size || metadata.DownloadURL == nil ||
		*metadata.DownloadURL != "/s/"+created.Token+"/download" || metadata.ThumbnailURL != nil || metadata.PageViews != 0 || metadata.ConsumedDownloads != 0 ||
		metadata.MaxDownloads == nil || *metadata.MaxDownloads != maximum || metadata.RemainingDownloads == nil || *metadata.RemainingDownloads != maximum {
		t.Fatalf("GetShareV2Metadata() = %+v, %v", metadata, err)
	}
	for _, invalid := range []string{"", "gfs_v1_" + strings.Repeat("A", 43), shareV2Prefix + strings.Repeat("A", 43)} {
		if _, err := manager.GetShareV2Metadata(ctx, invalid); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetShareV2Metadata(%q) error = %v, want ErrNotFound", invalid, err)
		}
	}
	if err := manager.ResolveShareV2Page(ctx, created.Token); err != nil {
		t.Fatalf("ResolveShareV2Page() error = %v", err)
	}
	if err := manager.ResolveShareV2Page(ctx, created.Token); err != nil {
		t.Fatalf("ResolveShareV2Page(second) error = %v", err)
	}
	metadata, err = manager.GetShareV2Metadata(ctx, created.Token)
	if err != nil || metadata.PageViews != 2 {
		t.Fatalf("GetShareV2Metadata(after views) = %+v, %v", metadata, err)
	}
	var events, views, downloads int64
	if err := fixture.environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m6_share_access_events WHERE share_id = ? AND kind = 'page_view'), page_view_count, download_count FROM m6_share_counters WHERE share_id = ?`, created.Metadata.ID, created.Metadata.ID).Scan(&events, &views, &downloads); err != nil || events != 2 || views != 2 || downloads != 0 {
		t.Fatalf("page-view ledger = events:%d views:%d downloads:%d error:%v", events, views, downloads, err)
	}
	if _, err := manager.RevokeShareV2(ctx, fixture.ownerSession.Session.Actor, RevokeShareV2Request{ShareID: created.Metadata.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.GetShareV2Metadata(ctx, created.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetShareV2Metadata(revoked) error = %v, want ErrNotFound", err)
	}
	if err := manager.ResolveShareV2Page(ctx, created.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShareV2Page(revoked) error = %v, want ErrNotFound", err)
	}
	if err := fixture.environment.db.QueryRow(`SELECT page_view_count FROM m6_share_counters WHERE share_id = ?`, created.Metadata.ID).Scan(&views); err != nil || views != 2 {
		t.Fatalf("revoked page-view count = %d, %v", views, err)
	}
}

func TestShareV2AnonymousFolderEntriesAreDynamicAndBound(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	root, err := manager.GetRootFolder(ctx, fixture.ownerSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := manager.CreateFolder(ctx, fixture.ownerSession.Session.Actor, CreateFolderRequest{ParentFolderID: root.ID, Name: "Alpha", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	beta, err := manager.CreateFolder(ctx, fixture.ownerSession.Session.Actor, CreateFolderRequest{ParentFolderID: root.ID, Name: "Beta", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	resource, err := manager.GetResourceV2(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	resource, err = manager.ReplaceResourceV2(ctx, fixture.ownerSession.Session.Actor, ReplaceResourceV2Request{
		ResourceID: resource.ID, FolderID: alpha.ID, Name: resource.Name, Title: resource.Title, Description: resource.Description, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	rootResource := uploadAuditedResource(t, fixture.environment, newIntakeService(t, fixture.environment), fixture.ownerSession.Session.Actor, "root-file.txt")
	created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetFolder, TargetID: root.ID, ExpiresAt: fixture.environment.clock.Now().Add(10 * time.Minute), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := manager.GetShareV2Metadata(ctx, created.Token)
	if err != nil || metadata.TargetType != ShareV2TargetFolder || metadata.TargetID != root.ID || metadata.Name != nil || metadata.SizeBytes != nil || metadata.Type != nil || metadata.DownloadURL != nil || metadata.PageViews != 0 {
		t.Fatalf("GetShareV2Metadata(folder root) = %+v, %v", metadata, err)
	}
	first, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{Limit: 1})
	if err != nil || first.CurrentFolder.FolderID != root.ID || first.CurrentFolder.Name != nil || first.ParentFolder != nil || len(first.Folders) != 1 || first.Folders[0].FolderID != alpha.ID || len(first.Files) != 0 || !first.HasMore || first.NextCursor == nil {
		t.Fatalf("ListShareV2Entries(first) = %+v, %v", first, err)
	}
	second, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{Cursor: *first.NextCursor, Limit: 1})
	if err != nil || len(second.Folders) != 1 || second.Folders[0].FolderID != beta.ID || len(second.Files) != 0 || !second.HasMore || second.NextCursor == nil {
		t.Fatalf("ListShareV2Entries(second) = %+v, %v", second, err)
	}
	third, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{Cursor: *second.NextCursor, Limit: 1})
	if err != nil || len(third.Folders) != 0 || len(third.Files) != 1 || third.Files[0].ResourceID != rootResource.ID || third.Files[0].DownloadURL != shareV2FileURL(created.Token, rootResource.ID) || third.HasMore || third.NextCursor != nil {
		t.Fatalf("ListShareV2Entries(third) = %+v, %v", third, err)
	}
	child, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{HasFolderID: true, FolderID: alpha.ID})
	if err != nil || child.CurrentFolder.FolderID != alpha.ID || child.ParentFolder == nil || child.ParentFolder.FolderID != root.ID || len(child.Files) != 1 || child.Files[0].ResourceID != resource.ID {
		t.Fatalf("ListShareV2Entries(child) = %+v, %v", child, err)
	}
	if _, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{Cursor: *first.NextCursor, HasFolderID: true, FolderID: alpha.ID}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ListShareV2Entries(cursor folder mismatch) error = %v, want ErrInvalidInput", err)
	}
	tampered := *first.NextCursor
	if tampered[len(tampered)-1] == 'A' {
		tampered = tampered[:len(tampered)-1] + "B"
	} else {
		tampered = tampered[:len(tampered)-1] + "A"
	}
	if _, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{Cursor: tampered}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ListShareV2Entries(tampered cursor) error = %v, want ErrInvalidInput", err)
	}
	otherRoot, err := manager.GetRootFolder(ctx, fixture.otherSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{HasFolderID: true, FolderID: otherRoot.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListShareV2Entries(foreign folder) error = %v, want ErrNotFound", err)
	}
	resource, err = manager.ReplaceResourceV2(ctx, fixture.ownerSession.Session.Actor, ReplaceResourceV2Request{
		ResourceID: resource.ID, FolderID: beta.ID, Name: resource.Name, Title: resource.Title, Description: resource.Description, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	oldFolder, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{HasFolderID: true, FolderID: alpha.ID})
	if err != nil || len(oldFolder.Files) != 0 {
		t.Fatalf("ListShareV2Entries(after move, old) = %+v, %v", oldFolder, err)
	}
	newFolder, err := manager.ListShareV2Entries(ctx, created.Token, ShareV2EntriesQuery{HasFolderID: true, FolderID: beta.ID})
	if err != nil || len(newFolder.Files) != 1 || newFolder.Files[0].ResourceID != resource.ID {
		t.Fatalf("ListShareV2Entries(after move, new) = %+v, %v", newFolder, err)
	}
	var views int64
	if err := fixture.environment.db.QueryRow(`SELECT page_view_count FROM m6_share_counters WHERE share_id = ?`, created.Metadata.ID).Scan(&views); err != nil || views != 0 {
		t.Fatalf("metadata/entries page views = %d, %v", views, err)
	}
}

func TestShareV2AccountDisableRevokesAllUnrevokedShares(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	root, err := manager.GetRootFolder(ctx, fixture.ownerSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	active, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	expired, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetFolder, TargetID: root.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Minute), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture.environment.clock.Set(fixture.environment.clock.Now().Add(2 * time.Minute))
	if _, err := manager.SetUserStatusP1(ctx, fixture.adminSession.Session.Actor, SetUserStatusRequest{UserID: fixture.owner.ID, Status: UserStatusDisabled, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("SetUserStatusP1(disabled) error = %v", err)
	}
	for _, share := range []ShareV2Credentials{active, expired} {
		var cause string
		var version int64
		if err := fixture.environment.db.QueryRow(`SELECT revocation_cause, version FROM m6_shares WHERE id = ?`, share.Metadata.ID).Scan(&cause, &version); err != nil || cause != "account_disable" || version != 2 {
			t.Fatalf("disabled Share %d = cause:%q version:%d error:%v", share.Metadata.ID, cause, version, err)
		}
		if _, err := manager.GetShareV2Metadata(ctx, share.Token); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetShareV2Metadata(disabled Share %d) error = %v, want ErrNotFound", share.Metadata.ID, err)
		}
	}
	if _, err := manager.SetUserStatusP1(ctx, fixture.adminSession.Session.Actor, SetUserStatusRequest{UserID: fixture.owner.ID, Status: UserStatusActive, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("SetUserStatusP1(active) error = %v", err)
	}
	if _, err := manager.GetShareV2Metadata(ctx, active.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetShareV2Metadata(re-enabled owner) error = %v, want ErrNotFound", err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestShareV2ResourceRecycleRevokesOnlyDirectShare(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	root, err := manager.GetRootFolder(ctx, fixture.ownerSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	folder, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetFolder, TargetID: root.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.DeleteResource(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource() error = %v", err)
	}
	var directCause string
	var directVersion, folderVersion int64
	var folderCause *string
	if err := fixture.environment.db.QueryRow(`SELECT revocation_cause, version FROM m6_shares WHERE id = ?`, direct.Metadata.ID).Scan(&directCause, &directVersion); err != nil || directCause != "resource_recycle" || directVersion != 2 {
		t.Fatalf("direct Share = cause:%q version:%d error:%v", directCause, directVersion, err)
	}
	if err := fixture.environment.db.QueryRow(`SELECT revocation_cause, version FROM m6_shares WHERE id = ?`, folder.Metadata.ID).Scan(&folderCause, &folderVersion); err != nil || folderCause != nil || folderVersion != 1 {
		t.Fatalf("folder Share = cause:%v version:%d error:%v", folderCause, folderVersion, err)
	}
	if _, err := manager.GetShareV2Metadata(ctx, direct.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetShareV2Metadata(recycled direct Share) error = %v, want ErrNotFound", err)
	}
	entries, err := manager.ListShareV2Entries(ctx, folder.Token, ShareV2EntriesQuery{})
	if err != nil || len(entries.Files) != 0 {
		t.Fatalf("ListShareV2Entries(recycled member) = %+v, %v", entries, err)
	}
	newResource := uploadAuditedResource(t, fixture.environment, newIntakeService(t, fixture.environment), fixture.ownerSession.Session.Actor, "new-folder-member.txt")
	entries, err = manager.ListShareV2Entries(ctx, folder.Token, ShareV2EntriesQuery{})
	if err != nil || len(entries.Files) != 1 || entries.Files[0].ResourceID != newResource.ID {
		t.Fatalf("ListShareV2Entries(new active member) = %+v, %v", entries, err)
	}
	if descriptor, err := manager.ResolveShareV2Download(ctx, folder.Token, newResource.ID); err != nil || descriptor.ResourceID != newResource.ID {
		t.Fatalf("ResolveShareV2Download(new active member) = %+v, %v", descriptor, err)
	}
	if _, err := manager.ResolveShareV2Download(ctx, folder.Token, fixture.resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShareV2Download(recycled member) error = %v, want ErrNotFound", err)
	}
	if _, err := manager.GetShareV2Metadata(ctx, direct.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetShareV2Metadata(recycled direct Share after new member) error = %v, want ErrNotFound", err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestRestoreFinalizationRevokesShareV2AndPublicationAuthority(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	active, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	expired, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Minute), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	ownerRevoked, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.RevokeShareV2(ctx, fixture.ownerSession.Session.Actor, RevokeShareV2Request{ShareID: ownerRevoked.Metadata.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	published, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || published.Publication == nil {
		t.Fatalf("PublishResource() = %+v, %v", published, err)
	}
	publicID := published.Publication.PublicID
	fixture.environment.clock.Set(fixture.environment.clock.Now().Add(2 * time.Minute))
	maintenance, err := NewMaintenance(maintenanceOptions(fixture.environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain(before restore) error = %v", err)
	}
	if err := maintenance.BeginRestore(ctx); err != nil {
		t.Fatal(err)
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := store.LookupRestoreArtifact(ctx, fixture.resource.StorageKey)
	if err != nil || !found {
		t.Fatalf("LookupRestoreArtifact() = %+v, %v, found=%v", record, err, found)
	}
	prepareAndCommitRestoreArtifact(t, store, record, record.PriorIdentity)
	if err := maintenance.FinalizeRestore(ctx, "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatalf("FinalizeRestore() error = %v", err)
	}
	if err := maintenance.VerifyRestoreComplete(ctx); err != nil {
		t.Fatalf("VerifyRestoreComplete() error = %v", err)
	}
	for _, share := range []ShareV2Credentials{active, expired} {
		var cause string
		var version int64
		if err := fixture.environment.db.QueryRow(`SELECT revocation_cause, version FROM m6_shares WHERE id = ?`, share.Metadata.ID).Scan(&cause, &version); err != nil || cause != "restore" || version != 2 {
			t.Fatalf("restored Share %d = cause:%q version:%d error:%v", share.Metadata.ID, cause, version, err)
		}
		if _, err := manager.GetShareV2Metadata(ctx, share.Token); !errors.Is(err, ErrNotFound) {
			t.Fatalf("GetShareV2Metadata(restored Share %d) error = %v, want ErrNotFound", share.Metadata.ID, err)
		}
	}
	var ownerCause string
	if err := fixture.environment.db.QueryRow(`SELECT revocation_cause FROM m6_shares WHERE id = ?`, ownerRevoked.Metadata.ID).Scan(&ownerCause); err != nil || ownerCause != "owner" {
		t.Fatalf("owner-revoked Share cause = %q, %v", ownerCause, err)
	}
	var publicationState string
	var heads int64
	if err := fixture.environment.db.QueryRow(`SELECT state FROM m5_publications WHERE public_id = ?`, publicID).Scan(&publicationState); err != nil || publicationState != PublicationStateRevoked {
		t.Fatalf("restored Publication state = %q, %v", publicationState, err)
	}
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m5_publication_heads`).Scan(&heads); err != nil || heads != 0 {
		t.Fatalf("restored Publication heads = %d, %v", heads, err)
	}
	if _, err := manager.GetPublicPublication(ctx, publicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetPublicPublication(restored) error = %v, want ErrNotFound", err)
	}
	var shareRows int64
	if err := fixture.environment.db.QueryRow(`SELECT json_extract(after_json, '$.share_rows_revoked') FROM m1_audit_events WHERE action = 'operator.restore_finalize' ORDER BY event_id DESC LIMIT 1`).Scan(&shareRows); err != nil || shareRows != 2 {
		t.Fatalf("restore share_rows_revoked = %d, %v", shareRows, err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}
