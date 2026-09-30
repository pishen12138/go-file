package authn

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestAdminResourceGovernanceRead(t *testing.T) {
	f := newPublicationTestFixture(t, "admin-read.txt")
	m, ctx := f.environment.manager, context.Background()
	admin, owner := f.adminSession.Session.Actor, f.ownerSession.Session.Actor
	if _, err := m.ListAdminResources(ctx, owner, PageRequest{}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("ordinary user: %v", err)
	}
	if _, err := m.GetAdminResource(ctx, owner, f.resource.ID); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("ordinary user detail: %v", err)
	}
	if _, err := m.GetAdminResource(ctx, Actor{}, f.resource.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("untrusted detail: %v", err)
	}
	tokenActor := admin
	tokenActor.kind = actorTokenV2
	if _, err := m.GetAdminResource(ctx, tokenActor, f.resource.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("Bearer actor detail: %v", err)
	}
	if _, err := m.GetAdminResource(ctx, admin, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid target: %v", err)
	}
	if _, err := m.GetAdminResource(ctx, admin, f.resource.ID+1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing target: %v", err)
	}
	check := func(state string, blocked bool) {
		t.Helper()
		page, err := m.ListAdminResources(ctx, admin, PageRequest{Limit: 1})
		if err != nil || len(page.Resources) != 1 {
			t.Fatalf("list: %+v %v", page, err)
		}
		item := page.Resources[0]
		detail, err := m.GetAdminResource(ctx, admin, f.resource.ID)
		if err != nil || !reflect.DeepEqual(item, detail) || detail.Publication.ResourceID != f.resource.ID {
			t.Fatalf("detail differs: %+v %v", detail, err)
		}
		if item.Resource.OwnerUserID != f.owner.ID || item.Resource.ID != f.resource.ID || (item.Publication.ActiveBlock != nil) != blocked {
			t.Fatalf("binding: %+v", item)
		}
		if state == "" {
			if item.Publication.Publication != nil {
				t.Fatal("unexpected head")
			}
		} else if item.Publication.Publication == nil || item.Publication.Publication.State != state {
			t.Fatalf("state: %+v", item.Publication)
		}
	}
	check("", false)
	pub, err := m.PublishResource(ctx, owner, PublishResourceRequest{ResourceID: f.resource.ID, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatal(err)
	}
	check(PublicationStateActive, false)
	if _, err = m.UnpublishPublication(ctx, owner, UnpublishPublicationRequest{PublicationID: pub.Publication.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	check(PublicationStateUnpublished, false)
	if _, err = m.RepublishPublication(ctx, owner, RepublishPublicationRequest{PublicationID: pub.Publication.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if _, err = m.AdminHidePublication(ctx, admin, AdminHidePublicationRequest{PublicationID: pub.Publication.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	check(PublicationStateHidden, false)
	if _, err = m.AdminRevokePublication(ctx, admin, AdminRevokePublicationRequest{PublicationID: pub.Publication.ID, Reason: "read proof", Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	check("", true)
	if _, err := m.AdminClearPublicationBlock(ctx, admin, AdminClearPublicationBlockRequest{ResourceID: f.resource.ID, Publish: true, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	check(PublicationStateActive, false)
	if err := m.DeleteResource(ctx, owner, f.resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	check("", false)
	if _, err := m.SetUserStatusP1(ctx, admin, SetUserStatusRequest{UserID: f.owner.ID, Status: UserStatusDisabled, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	check("", false)
	page, err := m.ListAdminResources(ctx, admin, PageRequest{BeforeID: f.resource.ID})
	if err != nil || len(page.Resources) != 0 || page.HasMore || page.NextBeforeID != 0 {
		t.Fatalf("boundary: %+v %v", page, err)
	}
	if _, err = m.ListAdminResources(ctx, admin, PageRequest{Limit: 101}); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}
