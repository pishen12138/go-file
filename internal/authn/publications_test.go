package authn

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"go-file/internal/intake"
)

type publicationTestFixture struct {
	environment  testEnvironment
	admin        User
	owner        User
	adminSession SessionCredentials
	ownerSession SessionCredentials
	resource     Resource
}

func newPublicationTestFixture(t *testing.T, filename string) publicationTestFixture {
	t.Helper()
	environment := newTestEnvironmentAtVersion(t, 6, 9)
	admin := bootstrapAdmin(t, environment)
	owner, ownerPassword := addUser(t, environment, "publication-owner", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, environment, owner.Username, ownerPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), ownerSession.Session.Actor, filename)
	return publicationTestFixture{
		environment: environment, admin: admin, owner: owner, adminSession: adminSession, ownerSession: ownerSession, resource: resource,
	}
}

func TestResourceListCreationDatesAndPublicationCursor(t *testing.T) {
	fixture := newPublicationTestFixture(t, "listed.txt")
	ctx := context.Background()
	m := fixture.environment.manager
	actor := fixture.ownerSession.Session.Actor
	service := newIntakeService(t, fixture.environment)
	second := uploadAuditedResource(t, fixture.environment, service, actor, "other.txt")
	third := uploadAuditedResource(t, fixture.environment, service, actor, "third.txt")
	for _, id := range []int64{fixture.resource.ID, second.ID} {
		if _, err := m.PublishResource(ctx, actor, PublishResourceRequest{ResourceID: id, Audit: requestAudit(SourceWeb)}); err != nil {
			t.Fatal(err)
		}
	}
	date := fixture.resource.CreatedAt.UTC().Format("2006-01-02")
	query := ResourceV2Query{Publication: "public", CreatedFrom: date, CreatedTo: date, Limit: 1}
	first, err := m.ListResourcesV2(ctx, actor, query)
	if err != nil || len(first.Resources) != 1 || !first.HasMore {
		t.Fatalf("public first page = %+v, %v", first, err)
	}
	query.Cursor = first.NextCursor
	secondPage, err := m.ListResourcesV2(ctx, actor, query)
	if err != nil || len(secondPage.Resources) != 1 || secondPage.HasMore || secondPage.Resources[0].ID == first.Resources[0].ID {
		t.Fatalf("public next page = %+v, %v", secondPage, err)
	}
	for _, changed := range []ResourceV2Query{
		{Publication: "private", CreatedFrom: date, CreatedTo: date, Cursor: query.Cursor, Limit: 1},
		{Publication: "public", CreatedFrom: date, Cursor: query.Cursor, Limit: 1},
		{Publication: "public", CreatedFrom: date, CreatedTo: "9998-12-31", Cursor: query.Cursor, Limit: 1},
	} {
		if _, err := m.ListResourcesV2(ctx, actor, changed); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("cursor filter mismatch = %v", err)
		}
	}
	private, err := m.ListResourcesV2(ctx, actor, ResourceV2Query{Publication: "private", CreatedFrom: date, CreatedTo: date})
	if err != nil || len(private.Resources) != 1 || private.Resources[0].ID != third.ID {
		t.Fatalf("private page = %+v, %v", private, err)
	}
	state, err := m.GetResourcePublication(ctx, actor, fixture.resource.ID)
	if err != nil || state.Publication == nil {
		t.Fatalf("publication state = %+v, %v", state, err)
	}
	if _, err := m.AdminHidePublication(ctx, fixture.adminSession.Session.Actor, AdminHidePublicationRequest{PublicationID: state.Publication.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	private, err = m.ListResourcesV2(ctx, actor, ResourceV2Query{Publication: "private", CreatedFrom: date, CreatedTo: date})
	if err != nil || len(private.Resources) != 2 {
		t.Fatalf("hidden belongs to private page = %+v, %v", private, err)
	}
	previous := fixture.resource.CreatedAt.UTC().AddDate(0, 0, -1).Format("2006-01-02")
	before, err := m.ListResourcesV2(ctx, actor, ResourceV2Query{CreatedTo: previous})
	if err != nil || len(before.Resources) != 0 {
		t.Fatalf("before creation date = %+v, %v", before, err)
	}
	for _, invalid := range []ResourceV2Query{{CreatedFrom: "2026-02-30"}, {CreatedFrom: "9999-01-01"}, {CreatedFrom: date, CreatedTo: previous}, {Publication: "hidden"}, {State: "recycled", Publication: "public"}} {
		if _, err := m.ListResourcesV2(ctx, actor, invalid); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid filters %+v = %v", invalid, err)
		}
	}
}

func TestPublicationAccessRequiresCleanV9BeforeEventLookup(t *testing.T) {
	for _, test := range []struct {
		name    string
		version int
		dirty   bool
	}{
		{name: "absent", version: 8},
		{name: "dirty", version: 9, dirty: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 1, test.version)
			if test.dirty {
				if _, err := environment.db.Exec(`UPDATE schema_migrations SET dirty = 1 WHERE version = 9`); err != nil {
					t.Fatal(err)
				}
				if _, err := environment.db.Exec(`DROP TABLE m5_publication_access_events`); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := environment.manager.GetPublicPublication(context.Background(), strings.Repeat("A", 43)); !errors.Is(err, ErrServiceUnavailable) {
				t.Fatalf("GetPublicPublication() error = %v, want ErrServiceUnavailable", err)
			}
		})
	}
}

func TestPublicationLifecycleAnonymousAccessAndGovernance(t *testing.T) {
	fixture := newPublicationTestFixture(t, "public report.txt")
	ctx := context.Background()
	manager := fixture.environment.manager

	resource, err := manager.GetResourceV2(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := manager.CreateTag(ctx, fixture.ownerSession.Session.Actor, CreateTagRequest{Name: "alpha", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	zeta, err := manager.CreateTag(ctx, fixture.ownerSession.Session.Actor, CreateTagRequest{Name: "zeta", Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	resource, err = manager.ReplaceResourceV2(ctx, fixture.ownerSession.Session.Actor, ReplaceResourceV2Request{
		ResourceID: resource.ID, FolderID: resource.FolderID, Name: resource.Name, Title: "Public report",
		Description: "Publication lifecycle fixture", TagIDs: []int64{alpha.ID, zeta.ID}, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}

	initial, err := manager.GetResourcePublication(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
	if err != nil || initial.ResourceID != fixture.resource.ID || initial.Publication != nil || initial.ActiveBlock != nil {
		t.Fatalf("GetResourcePublication(initial) = %+v, %v", initial, err)
	}
	if _, err := manager.GetResourcePublication(ctx, fixture.adminSession.Session.Actor, fixture.resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetResourcePublication(non-owner administrator) error = %v, want ErrNotFound", err)
	}
	var missingResourceID int64
	if err := fixture.environment.db.QueryRow(`SELECT COALESCE(MAX(id), 0) + 1 FROM m4_resources`).Scan(&missingResourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AdminClearPublicationBlock(ctx, fixture.adminSession.Session.Actor, AdminClearPublicationBlockRequest{ResourceID: missingResourceID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("AdminClearPublicationBlock(missing resource) error = %v, want ErrNotFound", err)
	}
	if _, err := manager.AdminClearPublicationBlock(ctx, fixture.adminSession.Session.Actor, AdminClearPublicationBlockRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("AdminClearPublicationBlock(unblocked resource) error = %v, want ErrConflict", err)
	}

	published, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || published.Publication == nil || published.Publication.State != PublicationStateActive || published.Publication.Publisher != fixture.owner.Username ||
		published.Publication.ViewCount != 0 || published.Publication.DownloadCount != 0 || !validPublicID(published.Publication.PublicID) {
		t.Fatalf("PublishResource() = %+v, %v", published, err)
	}
	first := *published.Publication

	page, err := manager.ListPublications(ctx, PublicPublicationQuery{Query: "Public report", Type: "file", Tag: "alpha", Publisher: fixture.owner.Username})
	if err != nil || page.HasMore || page.NextCursor != "" || len(page.Publications) != 1 {
		t.Fatalf("ListPublications() = %+v, %v", page, err)
	}
	listed := page.Publications[0]
	if listed.PublicID != first.PublicID || listed.Name != resource.Name || listed.Title != resource.Title || listed.Description != resource.Description ||
		listed.Publisher != fixture.owner.Username || listed.Type != "file" || listed.SizeBytes != fixture.resource.Size ||
		len(listed.Tags) != 2 || listed.Tags[0] != "alpha" || listed.Tags[1] != "zeta" ||
		listed.DetailPath != "/r/"+first.PublicID || listed.RawPath != "/u/"+first.PublicID+"/public%20report.txt" {
		t.Fatalf("public list item = %+v", listed)
	}

	descriptor, err := manager.ResolvePublicDownload(ctx, first.PublicID)
	if err != nil || descriptor.PublicID != first.PublicID || descriptor.Name != resource.Name || descriptor.SizeBytes != fixture.resource.Size || descriptor.SHA256 != fixture.resource.SHA256 ||
		descriptor.StorageKey == "" || descriptor.ArtifactID == "" || descriptor.ArtifactIdentity == "" {
		t.Fatalf("ResolvePublicDownload() = %+v, %v", descriptor, err)
	}
	state, err := manager.GetResourcePublication(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
	if err != nil || state.Publication == nil || state.Publication.ViewCount != 0 || state.Publication.DownloadCount != 0 {
		t.Fatalf("management state after resolve = %+v, %v", state, err)
	}
	detail, err := manager.GetPublicPublication(ctx, first.PublicID)
	if err != nil || detail.ViewCount != 1 || detail.DownloadCount != 0 {
		t.Fatalf("GetPublicPublication() = %+v, %v", detail, err)
	}
	if _, err := manager.ResolvePublicDownload(ctx, first.PublicID); err != nil {
		t.Fatal(err)
	}
	mismatched := descriptor
	mismatched.SizeBytes++
	if _, err := manager.CommitPublicDownload(ctx, first.PublicID, mismatched); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("CommitPublicDownload(mismatched descriptor) error = %v, want ErrAuditIntegrity", err)
	}
	var mismatchedEvents, mismatchedDownloads int64
	if err := fixture.environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m5_publication_access_events WHERE publication_id = ? AND kind = 'download'), download_count FROM m5_publication_counters WHERE publication_id = ?`, first.ID, first.ID).Scan(&mismatchedEvents, &mismatchedDownloads); err != nil || mismatchedEvents != 0 || mismatchedDownloads != 0 {
		t.Fatalf("mismatched commit events/counter = %d/%d, %v", mismatchedEvents, mismatchedDownloads, err)
	}
	committed, err := manager.CommitPublicDownload(ctx, first.PublicID, descriptor)
	if err != nil || committed.PublicID != descriptor.PublicID || committed.StorageKey != descriptor.StorageKey {
		t.Fatalf("CommitPublicDownload() = %+v, %v", committed, err)
	}
	state, err = manager.GetResourcePublication(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
	if err != nil || state.Publication == nil || state.Publication.ViewCount != 1 || state.Publication.DownloadCount != 1 {
		t.Fatalf("management state after access = %+v, %v", state, err)
	}
	var views, downloads int64
	if err := fixture.environment.db.QueryRow(`SELECT SUM(kind = 'view'), SUM(kind = 'download') FROM m5_publication_access_events WHERE publication_id = ?`, first.ID).Scan(&views, &downloads); err != nil || views != 1 || downloads != 1 {
		t.Fatalf("access event counts = %d/%d, %v", views, downloads, err)
	}

	unpublished, err := manager.UnpublishPublication(ctx, fixture.ownerSession.Session.Actor, UnpublishPublicationRequest{PublicationID: first.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || unpublished.Publication == nil || unpublished.Publication.State != PublicationStateUnpublished || unpublished.Publication.PublicID != first.PublicID {
		t.Fatalf("UnpublishPublication() = %+v, %v", unpublished, err)
	}
	if _, err := manager.GetPublicPublication(ctx, first.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetPublicPublication(unpublished) error = %v, want ErrNotFound", err)
	}
	republished, err := manager.RepublishPublication(ctx, fixture.ownerSession.Session.Actor, RepublishPublicationRequest{PublicationID: first.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || republished.Publication == nil || republished.Publication.State != PublicationStateActive || republished.Publication.PublicID != first.PublicID ||
		republished.Publication.ViewCount != 1 || republished.Publication.DownloadCount != 1 || !republished.Publication.PublishedAt.Equal(first.PublishedAt) {
		t.Fatalf("RepublishPublication() = %+v, %v", republished, err)
	}

	rotated, err := manager.RotatePublication(ctx, fixture.ownerSession.Session.Actor, RotatePublicationRequest{PublicationID: first.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || rotated.Publication == nil || rotated.Publication.ID != first.ID || rotated.Publication.PublicID == first.PublicID ||
		rotated.Publication.ViewCount != 1 || rotated.Publication.DownloadCount != 1 || !rotated.Publication.PublishedAt.Equal(first.PublishedAt) {
		t.Fatalf("RotatePublication() = %+v, %v", rotated, err)
	}
	currentID := rotated.Publication.PublicID
	if _, err := manager.ResolvePublicDownload(ctx, first.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolvePublicDownload(superseded ID) error = %v, want ErrNotFound", err)
	}

	hidden, err := manager.AdminHidePublication(ctx, fixture.adminSession.Session.Actor, AdminHidePublicationRequest{PublicationID: first.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || hidden.Publication == nil || hidden.Publication.State != PublicationStateHidden {
		t.Fatalf("AdminHidePublication() = %+v, %v", hidden, err)
	}
	if _, err := manager.UnpublishPublication(ctx, fixture.ownerSession.Session.Actor, UnpublishPublicationRequest{PublicationID: first.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("UnpublishPublication(hidden) error = %v, want ErrConflict", err)
	}
	if _, err := manager.GetPublicPublication(ctx, currentID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetPublicPublication(hidden) error = %v, want ErrNotFound", err)
	}
	unhidden, err := manager.AdminUnhidePublication(ctx, fixture.adminSession.Session.Actor, AdminUnhidePublicationRequest{PublicationID: first.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || unhidden.Publication == nil || unhidden.Publication.State != PublicationStateActive {
		t.Fatalf("AdminUnhidePublication() = %+v, %v", unhidden, err)
	}

	revoked, err := manager.AdminRevokePublication(ctx, fixture.adminSession.Session.Actor, AdminRevokePublicationRequest{PublicationID: first.ID, Reason: "governance block", Audit: requestAudit(SourceWeb)})
	if err != nil || revoked.Publication != nil || revoked.ActiveBlock == nil || revoked.ActiveBlock.Reason != "governance block" {
		t.Fatalf("AdminRevokePublication() = %+v, %v", revoked, err)
	}
	if _, err := manager.AdminRevokePublication(ctx, fixture.adminSession.Session.Actor, AdminRevokePublicationRequest{PublicationID: first.ID, Reason: "again", Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("AdminRevokePublication(terminal) error = %v, want ErrConflict", err)
	}
	if _, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("PublishResource(blocked) error = %v, want ErrConflict", err)
	}
	blockedPage, err := manager.ListPublications(ctx, PublicPublicationQuery{})
	if err != nil || len(blockedPage.Publications) != 0 {
		t.Fatalf("ListPublications(blocked) = %+v, %v", blockedPage, err)
	}

	cleared, err := manager.AdminClearPublicationBlock(ctx, fixture.adminSession.Session.Actor, AdminClearPublicationBlockRequest{ResourceID: fixture.resource.ID, Publish: false, Audit: requestAudit(SourceWeb)})
	if err != nil || cleared.Publication != nil || cleared.ActiveBlock != nil {
		t.Fatalf("AdminClearPublicationBlock(false) = %+v, %v", cleared, err)
	}
	secondState, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || secondState.Publication == nil || secondState.Publication.ID == first.ID || secondState.Publication.PublicID == currentID ||
		secondState.Publication.ViewCount != 0 || secondState.Publication.DownloadCount != 0 || secondState.Publication.Publisher != fixture.owner.Username {
		t.Fatalf("PublishResource(second generation) = %+v, %v", secondState, err)
	}
	second := *secondState.Publication
	if _, err := manager.AdminRevokePublication(ctx, fixture.adminSession.Session.Actor, AdminRevokePublicationRequest{PublicationID: second.ID, Reason: "replace generation", Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	thirdState, err := manager.AdminClearPublicationBlock(ctx, fixture.adminSession.Session.Actor, AdminClearPublicationBlockRequest{ResourceID: fixture.resource.ID, Publish: true, Audit: requestAudit(SourceWeb)})
	if err != nil || thirdState.Publication == nil || thirdState.ActiveBlock != nil || thirdState.Publication.ID == second.ID ||
		thirdState.Publication.Publisher != fixture.admin.Username || thirdState.Publication.ViewCount != 0 || thirdState.Publication.DownloadCount != 0 {
		t.Fatalf("AdminClearPublicationBlock(true) = %+v, %v", thirdState, err)
	}
	publicThird, err := manager.GetPublicPublication(ctx, thirdState.Publication.PublicID)
	if err != nil || publicThird.Publisher != fixture.admin.Username || publicThird.ViewCount != 1 {
		t.Fatalf("GetPublicPublication(admin generation) = %+v, %v", publicThird, err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestPublicationPaginationFiltersAndBoundCursor(t *testing.T) {
	fixture := newPublicationTestFixture(t, "first.txt")
	ctx := context.Background()
	manager := fixture.environment.manager
	service := newIntakeService(t, fixture.environment)
	resources := []Resource{fixture.resource}
	resources = append(resources,
		uploadAuditedResource(t, fixture.environment, service, fixture.ownerSession.Session.Actor, "second.txt"),
		uploadAuditedResource(t, fixture.environment, service, fixture.ownerSession.Session.Actor, "third.txt"),
	)
	publications := make([]PublicationManagement, 0, len(resources))
	for _, resource := range resources {
		state, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: resource.ID, Audit: requestAudit(SourceWeb)})
		if err != nil || state.Publication == nil {
			t.Fatalf("PublishResource(%d) = %+v, %v", resource.ID, state, err)
		}
		publications = append(publications, *state.Publication)
	}

	page, err := manager.ListPublications(ctx, PublicPublicationQuery{Limit: 1})
	if err != nil || len(page.Publications) != 1 || !page.HasMore || page.NextCursor == "" || page.Publications[0].PublicID != publications[2].PublicID {
		t.Fatalf("ListPublications(first page) = %+v, %v", page, err)
	}
	next, err := manager.ListPublications(ctx, PublicPublicationQuery{Cursor: page.NextCursor, Limit: 2})
	if err != nil || len(next.Publications) != 2 || next.HasMore || next.NextCursor != "" ||
		next.Publications[0].PublicID != publications[1].PublicID || next.Publications[1].PublicID != publications[0].PublicID {
		t.Fatalf("ListPublications(next page) = %+v, %v", next, err)
	}
	if _, err := manager.ListPublications(ctx, PublicPublicationQuery{Cursor: page.NextCursor, Query: "first", Limit: 1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ListPublications(rebound cursor) error = %v, want ErrInvalidInput", err)
	}
	replacement := byte('A')
	if page.NextCursor[len(page.NextCursor)-1] == replacement {
		replacement = 'B'
	}
	tampered := page.NextCursor[:len(page.NextCursor)-1] + string(replacement)
	if _, err := manager.ListPublications(ctx, PublicPublicationQuery{Cursor: tampered, Limit: 1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ListPublications(tampered cursor) error = %v, want ErrInvalidInput", err)
	}

	if _, err := manager.GetPublicPublication(ctx, publications[0].PublicID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.GetPublicPublication(ctx, publications[0].PublicID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.GetPublicPublication(ctx, publications[1].PublicID); err != nil {
		t.Fatal(err)
	}
	download, err := manager.ResolvePublicDownload(ctx, publications[1].PublicID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CommitPublicDownload(ctx, publications[1].PublicID, download); err != nil {
		t.Fatal(err)
	}
	views, err := manager.ListPublications(ctx, PublicPublicationQuery{Sort: PublicPublicationSortViews})
	if err != nil || len(views.Publications) != 3 || views.Publications[0].PublicID != publications[0].PublicID || views.Publications[0].ViewCount != 2 {
		t.Fatalf("ListPublications(views) = %+v, %v", views, err)
	}
	downloads, err := manager.ListPublications(ctx, PublicPublicationQuery{Sort: PublicPublicationSortDownloads})
	if err != nil || len(downloads.Publications) != 3 || downloads.Publications[0].PublicID != publications[1].PublicID || downloads.Publications[0].DownloadCount != 1 {
		t.Fatalf("ListPublications(downloads) = %+v, %v", downloads, err)
	}
	filtered, err := manager.ListPublications(ctx, PublicPublicationQuery{Query: "first", Type: "file", Publisher: fixture.owner.Username})
	if err != nil || len(filtered.Publications) != 1 || filtered.Publications[0].PublicID != publications[0].PublicID {
		t.Fatalf("ListPublications(filtered) = %+v, %v", filtered, err)
	}
	empty, err := manager.ListPublications(ctx, PublicPublicationQuery{Query: "FIRST"})
	if err != nil || len(empty.Publications) != 0 || empty.HasMore || empty.NextCursor != "" {
		t.Fatalf("ListPublications(binary filter) = %+v, %v", empty, err)
	}

	expiring, err := manager.ListPublications(ctx, PublicPublicationQuery{Limit: 1})
	if err != nil || !expiring.HasMore {
		t.Fatalf("ListPublications(expiring cursor) = %+v, %v", expiring, err)
	}
	fixture.environment.clock.Set(fixture.environment.clock.Now().Add(publicationCursorTTL + time.Microsecond))
	if _, err := manager.ListPublications(ctx, PublicPublicationQuery{Cursor: expiring.NextCursor, Limit: 1}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ListPublications(expired cursor) error = %v, want ErrInvalidInput", err)
	}
}

func TestPublicationSessionOnlyCapabilityAndAdminOverride(t *testing.T) {
	fixture := newPublicationTestFixture(t, "authority.txt")
	ctx := context.Background()
	manager := fixture.environment.manager

	token, err := manager.CreateTokenV2(ctx, fixture.ownerSession.Session.Actor, CreateTokenV2Request{
		Name: "publication-bearer", Scopes: []TokenScope{TokenScopePublishPublic}, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := manager.AuthenticateTokenV2(ctx, token.Secret, requestAudit(SourceAPI), TokenScopePublishPublic)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.GetResourcePublication(ctx, principal.Actor, fixture.resource.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("GetResourcePublication(Bearer) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := manager.PublishResource(ctx, principal.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceAPI)}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("PublishResource(Bearer) error = %v, want ErrUnauthenticated", err)
	}
	legacyActor := manager.newActor(actorToken, 999, fixture.owner.ID, bytes.Repeat([]byte{1}, lookupLength), bytes.Repeat([]byte{2}, 32), requestAudit(SourceAPI))
	if _, err := manager.PublishResource(ctx, legacyActor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceAPI)}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("PublishResource(legacy Bearer) error = %v, want ErrUnauthenticated", err)
	}

	canPublish := false
	if _, err := manager.ReplaceUserPolicyOverride(ctx, fixture.adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: fixture.owner.ID, ExpectedPolicyVersion: 1, Capabilities: NullablePolicyCapabilities{CanPublishPublic: &canPublish}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("PublishResource(capability denied) error = %v, want ErrPermissionDenied", err)
	}
	state, err := manager.AdminPublishResource(ctx, fixture.adminSession.Session.Actor, AdminPublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || state.Publication == nil || state.Publication.Publisher != fixture.admin.Username {
		t.Fatalf("AdminPublishResource() = %+v, %v", state, err)
	}
	publication := *state.Publication
	if _, err := manager.GetPublicPublication(ctx, publication.PublicID); err != nil {
		t.Fatalf("GetPublicPublication(after capability tightening) error = %v", err)
	}
	state, err = manager.UnpublishPublication(ctx, fixture.ownerSession.Session.Actor, UnpublishPublicationRequest{PublicationID: publication.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || state.Publication == nil || state.Publication.State != PublicationStateUnpublished {
		t.Fatalf("UnpublishPublication(capability denied) = %+v, %v", state, err)
	}
	if _, err := manager.RepublishPublication(ctx, fixture.ownerSession.Session.Actor, RepublishPublicationRequest{PublicationID: publication.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("RepublishPublication(capability denied) error = %v, want ErrPermissionDenied", err)
	}
	rotated, err := manager.AdminRotatePublication(ctx, fixture.adminSession.Session.Actor, AdminRotatePublicationRequest{PublicationID: publication.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || rotated.Publication == nil || rotated.Publication.PublicID == publication.PublicID || rotated.Publication.State != PublicationStateUnpublished {
		t.Fatalf("AdminRotatePublication() = %+v, %v", rotated, err)
	}
}

func TestPublicationSystemRevocationOnAccountDisableAndResourceRecycle(t *testing.T) {
	fixture := newPublicationTestFixture(t, "system-revoke.txt")
	ctx := context.Background()
	manager := fixture.environment.manager
	state, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || state.Publication == nil {
		t.Fatalf("PublishResource() = %+v, %v", state, err)
	}
	first := *state.Publication

	if _, err := manager.SetUserStatusP1(ctx, fixture.adminSession.Session.Actor, SetUserStatusRequest{UserID: fixture.owner.ID, Status: UserStatusDisabled, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("SetUserStatusP1(disabled) error = %v", err)
	}
	if _, err := manager.GetPublicPublication(ctx, first.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetPublicPublication(disabled owner) error = %v, want ErrNotFound", err)
	}
	var firstState string
	var heads, blocks int64
	if err := fixture.environment.db.QueryRow(`SELECT state FROM m5_publications WHERE id = ?`, first.ID).Scan(&firstState); err != nil {
		t.Fatal(err)
	}
	if err := fixture.environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m5_publication_heads WHERE resource_id = ?), (SELECT COUNT(*) FROM m5_publication_blocks WHERE resource_id = ?)`, fixture.resource.ID, fixture.resource.ID).Scan(&heads, &blocks); err != nil {
		t.Fatal(err)
	}
	if firstState != PublicationStateRevoked || heads != 0 || blocks != 0 {
		t.Fatalf("disabled projection state=%q heads=%d blocks=%d", firstState, heads, blocks)
	}

	if _, err := manager.SetUserStatusP1(ctx, fixture.adminSession.Session.Actor, SetUserStatusRequest{UserID: fixture.owner.ID, Status: UserStatusActive, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("SetUserStatusP1(active) error = %v", err)
	}
	ownerSession := beginAndLogin(t, fixture.environment, fixture.owner.Username, []byte(fixture.owner.Username+" secure password"), SourceWeb)
	state, err = manager.PublishResource(ctx, ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || state.Publication == nil || state.Publication.ID == first.ID || state.Publication.PublicID == first.PublicID {
		t.Fatalf("PublishResource(after enable) = %+v, %v", state, err)
	}
	second := *state.Publication
	if err := manager.DeleteResource(ctx, ownerSession.Session.Actor, fixture.resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource() error = %v", err)
	}
	if _, err := manager.ResolvePublicDownload(ctx, second.PublicID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolvePublicDownload(recycled resource) error = %v, want ErrNotFound", err)
	}
	if _, err := manager.PublishResource(ctx, ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("PublishResource(recycled resource) error = %v, want ErrConflict", err)
	}
	if _, err := manager.AdminPublishResource(ctx, fixture.adminSession.Session.Actor, AdminPublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrConflict) {
		t.Fatalf("AdminPublishResource(recycled resource) error = %v, want ErrConflict", err)
	}
	var secondState string
	if err := fixture.environment.db.QueryRow(`SELECT state FROM m5_publications WHERE id = ?`, second.ID).Scan(&secondState); err != nil {
		t.Fatal(err)
	}
	var systemRevokes int64
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'publication.system_revoke'`).Scan(&systemRevokes); err != nil {
		t.Fatal(err)
	}
	if secondState != PublicationStateRevoked || systemRevokes != 2 {
		t.Fatalf("recycled projection state=%q system revokes=%d", secondState, systemRevokes)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestPublicationIDCollisionRetriesAndRollsBack(t *testing.T) {
	fixture := newPublicationTestFixture(t, "collision.txt")
	ctx := context.Background()
	manager := fixture.environment.manager
	state, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || state.Publication == nil {
		t.Fatalf("PublishResource() = %+v, %v", state, err)
	}
	publication := *state.Publication
	raw, err := base64.RawURLEncoding.Strict().DecodeString(publication.PublicID)
	if err != nil || len(raw) != 32 {
		t.Fatalf("decode public ID = %x, %v", raw, err)
	}
	manager.random = bytes.NewReader(bytes.Repeat(raw, publicationIDAttempts))
	if _, err := manager.RotatePublication(ctx, fixture.ownerSession.Session.Actor, RotatePublicationRequest{PublicationID: publication.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrRandom) {
		t.Fatalf("RotatePublication(collisions) error = %v, want ErrRandom", err)
	}
	current, err := manager.GetResourcePublication(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
	if err != nil || current.Publication == nil || current.Publication.PublicID != publication.PublicID {
		t.Fatalf("state after collision rollback = %+v, %v", current, err)
	}
	unique := bytes.Repeat([]byte{0xa5}, 32)
	manager.random = bytes.NewReader(append(append([]byte(nil), raw...), unique...))
	rotated, err := manager.RotatePublication(ctx, fixture.ownerSession.Session.Actor, RotatePublicationRequest{PublicationID: publication.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || rotated.Publication == nil || rotated.Publication.PublicID == publication.PublicID {
		t.Fatalf("RotatePublication(retry succeeds) = %+v, %v", rotated, err)
	}
}

func TestPublicationProjectionTamperingFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name      string
		concealed bool
		mutate    func(*testing.T, publicationTestFixture, PublicationManagement)
	}{
		{name: "counter without event", mutate: func(t *testing.T, fixture publicationTestFixture, publication PublicationManagement) {
			if _, err := fixture.environment.db.Exec(`UPDATE m5_publication_counters SET view_count = view_count + 1 WHERE publication_id = ?`, publication.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "missing head", mutate: func(t *testing.T, fixture publicationTestFixture, publication PublicationManagement) {
			if _, err := fixture.environment.db.Exec(`DELETE FROM m5_publication_heads WHERE publication_id = ?`, publication.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "unaudited state", concealed: true, mutate: func(t *testing.T, fixture publicationTestFixture, publication PublicationManagement) {
			now := fixture.environment.clock.Now().UnixMicro()
			if _, err := fixture.environment.db.Exec(`UPDATE m5_publications SET state = 'unpublished', unpublished_at = ?, updated_at = ? WHERE id = ?`, now, now, publication.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.environment.db.Exec(`UPDATE m5_publication_heads SET updated_at = ? WHERE publication_id = ?`, now, publication.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "orphan access event", mutate: func(t *testing.T, fixture publicationTestFixture, publication PublicationManagement) {
			eventID := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x5c}, 32))
			if _, err := fixture.environment.db.Exec(`INSERT INTO m5_publication_access_events (event_id, publication_id, kind, occurred_at) VALUES (?, ?, 'download', ?)`, eventID, publication.ID, fixture.environment.clock.Now().UnixMicro()); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "unaudited active block", mutate: func(t *testing.T, fixture publicationTestFixture, _ PublicationManagement) {
			now := fixture.environment.clock.Now().UnixMicro()
			if _, err := fixture.environment.db.Exec(`INSERT INTO m5_publication_blocks (resource_id, blocked_by_user_id, reason, blocked_at, cleared_by_user_id, cleared_at, updated_at) VALUES (?, ?, 'unaudited block', ?, NULL, NULL, ?)`, fixture.resource.ID, fixture.admin.ID, now, now); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newPublicationTestFixture(t, "tamper.txt")
			state, err := fixture.environment.manager.PublishResource(context.Background(), fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
			if err != nil || state.Publication == nil {
				t.Fatalf("PublishResource() = %+v, %v", state, err)
			}
			test.mutate(t, fixture, *state.Publication)
			if _, err := fixture.environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain() error = %v, want ErrAuditIntegrity", err)
			}
			page, err := fixture.environment.manager.ListPublications(context.Background(), PublicPublicationQuery{})
			if test.concealed {
				if err != nil || len(page.Publications) != 0 {
					t.Fatalf("ListPublications() = %+v, %v; want fail-closed concealment", page, err)
				}
			} else if !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("ListPublications() error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestPublicationPublicPathsRejectResourceProjectionTampering(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*testing.T, publicationTestFixture, Tag)
	}{
		{name: "resource metadata", mutate: func(t *testing.T, fixture publicationTestFixture, _ Tag) {
			if _, err := fixture.environment.db.Exec(`UPDATE m4_resources SET title = 'tampered' WHERE id = ?`, fixture.resource.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "tag", mutate: func(t *testing.T, fixture publicationTestFixture, tag Tag) {
			if _, err := fixture.environment.db.Exec(`UPDATE m4_tags SET name = 'tampered' WHERE id = ?`, tag.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "resource tags", mutate: func(t *testing.T, fixture publicationTestFixture, tag Tag) {
			if _, err := fixture.environment.db.Exec(`DELETE FROM m4_resource_tags WHERE resource_id = ? AND tag_id = ?`, fixture.resource.ID, tag.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "blob size", mutate: func(t *testing.T, fixture publicationTestFixture, _ Tag) {
			if _, err := fixture.environment.db.Exec(`UPDATE m4_blobs SET size_bytes = size_bytes + 1 WHERE id = ?`, fixture.resource.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "blob storage key", mutate: func(t *testing.T, fixture publicationTestFixture, _ Tag) {
			if _, err := fixture.environment.db.Exec(`UPDATE m4_blobs SET storage_key = ? WHERE id = ?`, strings.Repeat("e", 64), fixture.resource.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "publisher", mutate: func(t *testing.T, fixture publicationTestFixture, _ Tag) {
			if _, err := fixture.environment.db.Exec(`UPDATE m1_users SET username = 'tampered-owner' WHERE id = ?`, fixture.owner.ID); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newPublicationTestFixture(t, "public-tamper.txt")
			ctx := context.Background()
			resource, err := fixture.environment.manager.GetResourceV2(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
			if err != nil {
				t.Fatal(err)
			}
			tag, err := fixture.environment.manager.CreateTag(ctx, fixture.ownerSession.Session.Actor, CreateTagRequest{Name: "bound", Audit: requestAudit(SourceWeb)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.environment.manager.ReplaceResourceV2(ctx, fixture.ownerSession.Session.Actor, ReplaceResourceV2Request{ResourceID: resource.ID, FolderID: resource.FolderID, Name: resource.Name, Title: "bound", TagIDs: []int64{tag.ID}, Audit: requestAudit(SourceWeb)}); err != nil {
				t.Fatal(err)
			}
			state, err := fixture.environment.manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
			if err != nil || state.Publication == nil {
				t.Fatalf("PublishResource() = %+v, %v", state, err)
			}
			descriptor, err := fixture.environment.manager.ResolvePublicDownload(ctx, state.Publication.PublicID)
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(t, fixture, tag)

			if _, err := fixture.environment.manager.ListPublications(ctx, PublicPublicationQuery{}); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("ListPublications() error = %v, want ErrAuditIntegrity", err)
			}
			if _, err := fixture.environment.manager.GetPublicPublication(ctx, state.Publication.PublicID); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("GetPublicPublication() error = %v, want ErrAuditIntegrity", err)
			}
			if _, err := fixture.environment.manager.ResolvePublicDownload(ctx, state.Publication.PublicID); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("ResolvePublicDownload() error = %v, want ErrAuditIntegrity", err)
			}
			if _, err := fixture.environment.manager.CommitPublicDownload(ctx, state.Publication.PublicID, descriptor); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("CommitPublicDownload() error = %v, want ErrAuditIntegrity", err)
			}
			var events, views, downloads int64
			if err := fixture.environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m5_publication_access_events WHERE publication_id = ?), view_count, download_count FROM m5_publication_counters WHERE publication_id = ?`, state.Publication.ID, state.Publication.ID).Scan(&events, &views, &downloads); err != nil || events != 0 || views != 0 || downloads != 0 {
				t.Fatalf("tampered access events/counters = %d/%d/%d, %v", events, views, downloads, err)
			}
		})
	}
}

func TestPublicationDetectedMIMERequiresReservationAudit(t *testing.T) {
	fixture := newPublicationTestFixture(t, "ordinary.txt")
	ctx := context.Background()
	manager := fixture.environment.manager
	state, err := manager.PublishResource(ctx, fixture.ownerSession.Session.Actor, PublishResourceRequest{ResourceID: fixture.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil || state.Publication == nil {
		t.Fatalf("PublishResource() = %+v, %v", state, err)
	}
	publicID := state.Publication.PublicID
	descriptor, err := manager.ResolvePublicDownload(ctx, publicID)
	if err != nil || descriptor.InlineMIME != "" {
		t.Fatalf("legacy file descriptor = %+v, %v", descriptor, err)
	}
	if _, err := fixture.environment.db.Exec(`UPDATE m4_blobs SET detected_mime = 'image/png' WHERE id = ?`, fixture.resource.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ListPublications(ctx, PublicPublicationQuery{}); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ListPublications(promoted file) error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := manager.ListPublications(ctx, PublicPublicationQuery{Type: "image"}); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ListPublications(promoted image filter) error = %v", err)
	}
	if _, err := manager.ResolvePublicDownload(ctx, publicID); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ResolvePublicDownload(promoted file) error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := manager.CommitPublicDownload(ctx, publicID, descriptor); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("CommitPublicDownload(promoted file) error = %v, want ErrAuditIntegrity", err)
	}
	var events int64
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m5_publication_access_events WHERE publication_id = ?`, state.Publication.ID).Scan(&events); err != nil || events != 0 {
		t.Fatalf("access events after rejected promotion = %d, %v", events, err)
	}
}

func TestPublicationImageDetectedMIMEMatchesReservation(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 14)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	lease, err := environment.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	var payload bytes.Buffer
	if err := png.Encode(&payload, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	size := int64(payload.Len())
	result, err := newIntakeService(t, environment).Upload(context.Background(), intake.Request{
		Principal: bound, OriginalFilename: "image.png", DeclaredMIME: "image/png", ExpectedSize: &size,
		Payload: bytes.NewReader(payload.Bytes()), Metadata: intake.Metadata{Image: &intake.ImageMetadata{DetectedMIME: "image/png"}},
		Validate: func(context.Context, []byte) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := environment.manager.AdminPublishResource(context.Background(), session.Session.Actor, AdminPublishResourceRequest{ResourceID: result.ResourceID, Audit: requestAudit(SourceWeb)})
	if err != nil || state.Publication == nil {
		t.Fatalf("AdminPublishResource(image) = %+v, %v", state, err)
	}
	descriptor, err := environment.manager.ResolvePublicDownload(context.Background(), state.Publication.PublicID)
	if err != nil || descriptor.InlineMIME != "image/png" {
		t.Fatalf("image descriptor = %+v, %v", descriptor, err)
	}
	service := newIntakeService(t, environment)
	second, err := service.Upload(context.Background(), intake.Request{
		Principal: bound, OriginalFilename: "second.png", DeclaredMIME: "image/png", ExpectedSize: &size,
		Payload: bytes.NewReader(payload.Bytes()), Metadata: intake.Metadata{Image: &intake.ImageMetadata{DetectedMIME: "image/png"}}, Validate: func(context.Context, []byte) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AdminPublishResource(context.Background(), session.Session.Actor, AdminPublishResourceRequest{ResourceID: second.ResourceID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	legacy, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "declared-only.png", DeclaredMIME: "image/png", ExpectedSize: &size, Payload: bytes.NewReader(payload.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	legacyPub, err := environment.manager.AdminPublishResource(context.Background(), session.Session.Actor, AdminPublishResourceRequest{ResourceID: legacy.ResourceID, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	page, err := environment.manager.ListPublications(context.Background(), PublicPublicationQuery{Type: "file"})
	if err != nil || len(page.Publications) != 1 || page.Publications[0].PublicID != legacyPub.Publication.PublicID {
		t.Fatalf("declared-only file: %+v %v", page, err)
	}
	if _, err := service.Upload(context.Background(), intake.Request{
		Principal: bound, OriginalFilename: "thumbnail.png", DeclaredMIME: "image/png", ExpectedSize: &size, Payload: bytes.NewReader(payload.Bytes()),
		Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: legacy.ResourceID, Kind: "thumbnail", GeneratorVersion: 1, Width: 1, Height: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	query := PublicPublicationQuery{Type: "image", Publisher: admin.Username, Limit: 1}
	first, err := environment.manager.ListPublications(context.Background(), query)
	if err != nil || len(first.Publications) != 1 || !first.HasMore || first.Publications[0].Type != "image" {
		t.Fatalf("image first: %+v %v", first, err)
	}
	query.Cursor, query.Limit = first.NextCursor, 2
	page, err = environment.manager.ListPublications(context.Background(), query)
	if err != nil || len(page.Publications) != 2 || page.HasMore {
		t.Fatalf("image next: %+v %v", page, err)
	}
	for _, typ := range []string{"", "file", "text"} {
		query.Type = typ
		if _, err := environment.manager.ListPublications(context.Background(), query); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("rebound image cursor type=%s: %v", typ, err)
		}
	}
	query.Type, query.Publisher = "image", "other"
	if _, err := environment.manager.ListPublications(context.Background(), query); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("rebound publisher: %v", err)
	}
	page, err = environment.manager.ListPublications(context.Background(), PublicPublicationQuery{Type: "file"})
	if err != nil || len(page.Publications) != 0 {
		t.Fatalf("image exclusion: %+v %v", page, err)
	}
	for _, id := range []string{state.Publication.PublicID, legacyPub.Publication.PublicID} {
		detail, err := environment.manager.GetPublicPublication(context.Background(), id)
		if err != nil || detail.Type != "image" {
			t.Fatalf("image detail: %+v %v", detail, err)
		}
	}
	if _, err := environment.db.Exec(`UPDATE m4_blobs SET detected_mime = 'image/jpeg' WHERE id = ?`, result.ResourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.ListResourcesV2(context.Background(), session.Session.Actor, ResourceV2Query{Kind: "image"}); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("private image filter accepted tampered MIME: %v", err)
	}
	if _, err := environment.manager.AdmitResourcePreview(context.Background(), session.Session.Actor, result.ResourceID); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("private preview accepted tampered MIME: %v", err)
	}
	if _, err := environment.manager.ResolvePublicDownload(context.Background(), state.Publication.PublicID); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ResolvePublicDownload(mismatched image) error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.db.Exec(`UPDATE m4_blobs SET detected_mime = NULL WHERE id = ?`, result.ResourceID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.ResolvePublicDownload(context.Background(), state.Publication.PublicID); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ResolvePublicDownload(missing image MIME) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestPublicationInputAndCursorValidation(t *testing.T) {
	withoutCursor, err := json.Marshal(PublicPublicationPage{Publications: []PublicPublication{}})
	if err != nil || !strings.Contains(string(withoutCursor), `"next_cursor":null`) {
		t.Fatalf("marshal page without cursor = %s, %v", withoutCursor, err)
	}
	withCursor, err := json.Marshal(PublicPublicationPage{Publications: []PublicPublication{}, HasMore: true, NextCursor: "cursor"})
	if err != nil || !strings.Contains(string(withCursor), `"next_cursor":"cursor"`) {
		t.Fatalf("marshal page with cursor = %s, %v", withCursor, err)
	}
	blockState := map[string]interface{}{
		"binding": strings.Repeat("a", 64), "blocked_at": int64(1), "blocked_by_user_id": int64(1),
		"cleared_at": int64(3), "cleared_by_user_id": int64(1), "reason": "reason", "resource_id": int64(1), "updated_at": int64(2),
	}
	if _, ok := readPublicationBlockAuditState(blockState); ok {
		t.Fatal("publication block audit state accepted cleared_at after updated_at")
	}
	for _, kind := range []actorKind{actorToken, actorTokenV2} {
		manager := &Manager{}
		if _, err := manager.validatePublicationActorTx(context.Background(), nil, Actor{kind: kind}, actorRequirements{sessionOnly: true}); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("validatePublicationActorTx(kind=%d) error = %v, want ErrUnauthenticated", kind, err)
		}
	}
	if !validPublicID(strings.Repeat("A", 43)) {
		t.Fatal("valid public ID was rejected")
	}
	for _, value := range []string{"", strings.Repeat("A", 42), strings.Repeat("A", 44), strings.Repeat("A", 42) + "="} {
		if validPublicID(value) {
			t.Fatalf("invalid public ID %q was accepted", value)
		}
	}
	for _, query := range []PublicPublicationQuery{
		{Limit: -1}, {Limit: maxPublicPublicationPage + 1}, {Sort: "popular"}, {Type: "video"}, {Query: " padded "}, {Tag: "bad\ntag"}, {Publisher: " bad"},
	} {
		if _, err := normalizePublicPublicationQuery(query); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("normalizePublicPublicationQuery(%+v) error = %v, want ErrInvalidInput", query, err)
		}
	}
	if err := validatePublicationReason("valid governance reason"); err != nil {
		t.Fatalf("validatePublicationReason(valid) error = %v", err)
	}
	for _, reason := range []string{"", " padded", "padded ", "bad\nreason", strings.Repeat("x", 1025)} {
		if err := validatePublicationReason(reason); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("validatePublicationReason(%q) error = %v, want ErrInvalidInput", reason, err)
		}
	}

	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	manager := &Manager{clock: func() time.Time { return now }, keys: KeySet{Audit: HMACKey{ID: "cursor-test", Material: bytes.Repeat([]byte{0x3a}, 32)}}}
	query, err := normalizePublicPublicationQuery(PublicPublicationQuery{Query: "bound", Sort: PublicPublicationSortViews})
	if err != nil {
		t.Fatal(err)
	}
	cursorValue := publicPublicationCursor{Query: query.Query, Sort: query.Sort, BeforeCount: 2, BeforePublished: now.UnixMicro(), BeforeID: 7, ExpiresAt: now.Add(publicationCursorTTL).UnixMicro()}
	encoded, err := manager.encodePublicPublicationCursor(cursorValue)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := manager.decodePublicPublicationCursor(encoded, query)
	if err != nil || decoded != cursorValue {
		t.Fatalf("cursor round trip = %+v, %v", decoded, err)
	}
	if _, err := manager.decodePublicPublicationCursor(encoded, PublicPublicationQuery{Query: "other", Sort: PublicPublicationSortViews, Limit: defaultPublicPublicationPage}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("decodePublicPublicationCursor(rebound) error = %v, want ErrInvalidInput", err)
	}
	tooFar, err := manager.encodePublicPublicationCursor(publicPublicationCursor{Sort: PublicPublicationSortLatest, BeforePublished: now.UnixMicro(), BeforeID: 7, ExpiresAt: now.Add(publicationCursorTTL + time.Microsecond).UnixMicro()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.decodePublicPublicationCursor(tooFar, PublicPublicationQuery{Sort: PublicPublicationSortLatest, Limit: defaultPublicPublicationPage}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("decodePublicPublicationCursor(overlong lifetime) error = %v, want ErrInvalidInput", err)
	}
}
