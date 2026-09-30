package authn

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"go-file/internal/intake"
)

func TestPrivateImageGalleryAndPreviewAuthority(t *testing.T) {
	env := newTestEnvironmentAtVersion(t, 6, 14)
	m, ctx := env.manager, context.Background()
	admin := bootstrapAdmin(t, env)
	owner, password := addUser(t, env, "gallery-owner", RoleUser)
	other, otherPassword := addUser(t, env, "gallery-other", RoleUser)
	adminSession := beginAndLogin(t, env, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, env, owner.Username, password, SourceWeb)
	otherSession := beginAndLogin(t, env, other.Username, otherPassword, SourceWeb)
	lease, err := m.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	bound, err := m.BindActor(ctx, ownerSession.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, env)
	payload := p7PNG(t)
	size := int64(len(payload))
	upload := func(name string, metadata intake.Metadata) intake.Result {
		t.Helper()
		result, err := service.Upload(ctx, intake.Request{Principal: bound, OriginalFilename: name, DeclaredMIME: "image/png", ExpectedSize: &size, Payload: bytes.NewReader(payload), Metadata: metadata, Validate: func(context.Context, []byte) error { return nil }})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	image := upload("verified.png", intake.Metadata{Image: &intake.ImageMetadata{DetectedMIME: "image/png"}})
	legacy := upload("legacy.png", intake.Metadata{})
	if _, err := m.AdmitResourcePreview(ctx, ownerSession.Session.Actor, legacy.ResourceID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("declared-only preview: %v", err)
	}
	upload("thumbnail.png", intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: legacy.ResourceID, Kind: "thumbnail", GeneratorVersion: 1, Width: 1, Height: 1}})
	query := ResourceV2Query{Kind: "image", Limit: 1}
	first, err := m.ListResourcesV2(ctx, ownerSession.Session.Actor, query)
	if err != nil || len(first.Resources) != 1 || !first.HasMore || first.Resources[0].Kind != "file" {
		t.Fatalf("gallery first: %+v %v", first, err)
	}
	query.Cursor = first.NextCursor
	next, err := m.ListResourcesV2(ctx, ownerSession.Session.Actor, query)
	if err != nil || len(next.Resources) != 1 || next.HasMore || next.Resources[0].ID == first.Resources[0].ID {
		t.Fatalf("gallery next: %+v %v", next, err)
	}
	query.Kind = "file"
	if _, err := m.ListResourcesV2(ctx, ownerSession.Session.Actor, query); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("rebound gallery cursor: %v", err)
	}
	if page, err := m.ListResourcesV2(ctx, adminSession.Session.Actor, ResourceV2Query{Kind: "image"}); err != nil || len(page.Resources) != 0 {
		t.Fatalf("admin gallery escaped owner scope: %+v %v", page, err)
	}
	for _, id := range []int64{image.ResourceID, legacy.ResourceID} {
		if _, err := m.AdmitResourcePreview(ctx, otherSession.Session.Actor, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("other preview: %v", err)
		}
		if _, err := m.AdmitResourcePreview(ctx, Actor{}, id); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("anonymous preview: %v", err)
		}
		for _, actor := range []Actor{ownerSession.Session.Actor, adminSession.Session.Actor} {
			descriptor, err := m.AdmitResourcePreview(ctx, actor, id)
			if err != nil || descriptor.InlineMIME != "image/png" || descriptor.OwnerID != owner.ID {
				t.Fatalf("preview: %+v %v", descriptor, err)
			}
			if err := m.CommitResourceDownload(ctx, actor, descriptor); err != nil {
				t.Fatal(err)
			}
			if err := m.SettleTrafficDownload(ctx, descriptor.TrafficAttemptID, ShareV2TransferCompleted, descriptor.Size); err != nil {
				t.Fatal(err)
			}
			assertTrafficAttempt(t, env.db, descriptor.TrafficAttemptID, trafficSourceAuthenticated, owner.ID, "completed", "settled", descriptor.Size, descriptor.Size)
		}
	}
	var publications, shares int64
	if err := env.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m5_publications), (SELECT COUNT(*) FROM m6_shares)`).Scan(&publications, &shares); err != nil || publications != 0 || shares != 0 {
		t.Fatalf("preview created capabilities: %d %d %v", publications, shares, err)
	}
	admitted, err := m.AdmitResourcePreview(ctx, ownerSession.Session.Actor, image.ResourceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteResource(ctx, ownerSession.Session.Actor, image.ResourceID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if err := m.CommitResourceDownload(ctx, ownerSession.Session.Actor, admitted); !errors.Is(err, ErrNotFound) {
		t.Fatalf("recycled prewrite: %v", err)
	}
	if err := m.ReleaseTrafficDownload(ctx, admitted.TrafficAttemptID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.AdmitResourcePreview(ctx, ownerSession.Session.Actor, image.ResourceID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("recycled preview: %v", err)
	}
	admitted, err = m.AdmitResourcePreview(ctx, ownerSession.Session.Actor, legacy.ResourceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Logout(ctx, ownerSession.Session.Actor, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if err := m.CommitResourceDownload(ctx, ownerSession.Session.Actor, admitted); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("old Session prewrite: %v", err)
	}
	if err := m.ReleaseTrafficDownload(ctx, admitted.TrafficAttemptID); err != nil {
		t.Fatal(err)
	}
}
