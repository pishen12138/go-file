package authn

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"go-file/internal/intake"
	"go-file/internal/thumbnail"
)

func TestP7ImageScopeAndDerivativeParentBinding(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 14)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ctx := context.Background()
	service := newIntakeService(t, environment)
	file := uploadAuditedResource(t, environment, service, session.Session.Actor, "ordinary.txt")
	tokens := make([]Actor, 2)
	for index, scope := range []TokenScope{TokenScopeUploadFile, TokenScopeUploadImage} {
		credentials, err := environment.manager.CreateTokenV2(ctx, session.Session.Actor, CreateTokenV2Request{Name: string(scope), Scopes: []TokenScope{scope}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)})
		if err != nil {
			t.Fatal(err)
		}
		principal, err := environment.manager.AuthenticateTokenV2(ctx, credentials.Secret, requestAudit(SourceAPI), scope)
		if err != nil {
			t.Fatal(err)
		}
		tokens[index], err = environment.manager.BindActor(ctx, principal.Actor, requestAudit(SourceAPI))
		if err != nil {
			t.Fatal(err)
		}
	}
	store := environment.manager.IntakeStore()
	publishReservation := intake.Reservation{
		StorageKey: strings.Repeat("e", 64), ArtifactID: strings.Repeat("f", 64), OwnerID: tokens[1].OwnerID(), Principal: tokens[1],
		OriginalFilename: "publish.png", DeclaredMIME: "image/png", ExpectedSize: 1,
		Metadata: intake.Metadata{Image: &intake.ImageMetadata{DetectedMIME: "image/png", Publish: true}},
	}
	if err := store.Reserve(ctx, publishReservation, reservationAudit(publishReservation)); !errors.Is(err, ErrInsufficientScope) {
		t.Fatalf("image-only token publish reserve = %v; want ErrInsufficientScope", err)
	}
	derivative := func(key string, actor Actor, parent int64) intake.Reservation {
		return intake.Reservation{
			StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: actor.OwnerID(), Principal: actor,
			OriginalFilename: "thumbnail.png", DeclaredMIME: "image/png", ExpectedSize: 1,
			Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: parent, Kind: "thumbnail", GeneratorVersion: 1, Width: 1, Height: 1}},
		}
	}
	ordinary := derivative(strings.Repeat("a", 64), tokens[1], file.ID)
	if err := store.Reserve(ctx, ordinary, reservationAudit(ordinary)); !errors.Is(err, ErrInsufficientScope) {
		t.Fatalf("image token derivative of ordinary file = %v; want ErrInsufficientScope", err)
	}
	ordinary = derivative(strings.Repeat("d", 64), tokens[0], file.ID)
	if err := store.Reserve(ctx, ordinary, reservationAudit(ordinary)); err != nil {
		t.Fatalf("file token derivative of ordinary file = %v", err)
	}

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	size := int64(encoded.Len())
	imageResult, err := service.Upload(ctx, intake.Request{
		Principal: tokens[1], OriginalFilename: "image.png", DeclaredMIME: "image/png", ExpectedSize: &size,
		Payload: bytes.NewReader(encoded.Bytes()), Metadata: intake.Metadata{Image: &intake.ImageMetadata{DetectedMIME: "image/png"}},
		Validate: func(ctx context.Context, payload []byte) error {
			_, err := thumbnail.Generate(ctx, payload)
			return err
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var detected string
	if err := environment.db.QueryRow(`SELECT detected_mime FROM m4_blobs WHERE id = ?`, imageResult.ResourceID).Scan(&detected); err != nil || detected != "image/png" {
		t.Fatalf("detected MIME = %q, %v", detected, err)
	}
	if _, err := environment.manager.GetUploadedImageResourceV2(ctx, tokens[1], imageResult.ResourceID); err != nil {
		t.Fatalf("image token readback = %v", err)
	}
	for _, test := range []struct {
		name   string
		actor  Actor
		accept bool
		key    string
	}{
		{name: "file token", actor: tokens[0], key: strings.Repeat("b", 64)},
		{name: "image token", actor: tokens[1], accept: true, key: strings.Repeat("c", 64)},
	} {
		reservation := derivative(test.key, test.actor, imageResult.ResourceID)
		err := store.Reserve(ctx, reservation, reservationAudit(reservation))
		if test.accept && err != nil || !test.accept && !errors.Is(err, ErrInsufficientScope) {
			t.Fatalf("%s derivative reserve = %v", test.name, err)
		}
	}
}

func TestP7PublishedImageCommitsResourceAndPublicationAtomically(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 14)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	credentials, err := environment.manager.CreateTokenV2(context.Background(), session.Session.Actor, CreateTokenV2Request{
		Name: "published image", Scopes: []TokenScope{TokenScopeUploadImage, TokenScopePublishPublic}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := environment.manager.AuthenticateTokenV2(context.Background(), credentials.Secret, requestAudit(SourceAPI), TokenScopeUploadImage, TokenScopePublishPublic)
	if err != nil {
		t.Fatal(err)
	}
	canPublish := false
	if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), session.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: admin.ID, ExpectedPolicyVersion: 1, Capabilities: NullablePolicyCapabilities{CanPublishPublic: &canPublish}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	denied := intake.Reservation{
		StorageKey: strings.Repeat("a", 64), ArtifactID: strings.Repeat("b", 64), OwnerID: principal.Actor.OwnerID(), Principal: principal.Actor,
		OriginalFilename: "denied.png", DeclaredMIME: "image/png", ExpectedSize: 1,
		Metadata: intake.Metadata{Image: &intake.ImageMetadata{DetectedMIME: "image/png", Publish: true}},
	}
	if err := environment.manager.IntakeStore().Reserve(context.Background(), denied, reservationAudit(denied)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("publish reserve after policy denial = %v; want ErrPermissionDenied", err)
	}
	canPublish = true
	if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), session.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: admin.ID, ExpectedPolicyVersion: 2, Capabilities: NullablePolicyCapabilities{CanPublishPublic: &canPublish}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	payload := p7PNG(t)
	size := int64(len(payload))
	upload := func(name string) (intake.Result, error) {
		return service.Upload(context.Background(), intake.Request{
			Principal: principal.Actor, OriginalFilename: name, DeclaredMIME: "image/png", ExpectedSize: &size, Payload: bytes.NewReader(payload),
			Metadata: intake.Metadata{Image: &intake.ImageMetadata{DetectedMIME: "image/png", Publish: true}},
			Validate: func(context.Context, []byte) error { return nil },
		})
	}
	result, err := upload("published.png")
	if err != nil {
		t.Fatalf("published Upload() error = %v", err)
	}
	state, err := environment.manager.GetUploadedImagePublication(context.Background(), principal.Actor, result.ResourceID)
	if err != nil || state.Publication == nil || state.Publication.State != PublicationStateActive || !validPublicID(state.Publication.PublicID) {
		t.Fatalf("GetUploadedImagePublication() = %+v, %v", state, err)
	}
	if err := environment.manager.IntakeStore().ConfirmCommit(context.Background(), result); err != nil {
		t.Fatalf("ConfirmCommit() error = %v", err)
	}
	commitEvent := intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: principal.Actor.OwnerID(), Principal: principal.Actor, StorageKey: result.StorageKey, Size: result.Size, SHA256: result.SHA256}
	if resourceID, err := environment.manager.IntakeStore().CommitWithAudit(context.Background(), result, commitEvent); err != nil || resourceID != result.ResourceID {
		t.Fatalf("staged CommitWithAudit() = %d, %v", resourceID, err)
	}
	var resources, publications, heads, counters, audits int64
	if err := environment.db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM m4_resources WHERE id = ?),
		(SELECT COUNT(*) FROM m5_publications WHERE resource_id = ?),
		(SELECT COUNT(*) FROM m5_publication_heads WHERE resource_id = ?),
		(SELECT COUNT(*) FROM m5_publication_counters c JOIN m5_publications p ON p.id = c.publication_id WHERE p.resource_id = ?),
		(SELECT COUNT(*) FROM m1_audit_events WHERE action = 'publication.create' AND target_type = 'publication')`, result.ResourceID, result.ResourceID, result.ResourceID, result.ResourceID).
		Scan(&resources, &publications, &heads, &counters, &audits); err != nil || resources != 1 || publications != 1 || heads != 1 || counters != 1 || audits != 1 {
		t.Fatalf("atomic rows = resource:%d publication:%d head:%d counter:%d audit:%d, %v", resources, publications, heads, counters, audits, err)
	}

	if _, err := environment.db.Exec(`CREATE TRIGGER reject_p7_publication BEFORE INSERT ON m5_publications BEGIN SELECT RAISE(ABORT, 'reject publication'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := upload("rolled-back.png"); err == nil {
		t.Fatal("Upload() succeeded despite publication insert failure")
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m4_resources WHERE name = 'rolled-back.png'`).Scan(&resources); err != nil || resources != 0 {
		t.Fatalf("rolled-back resource count = %d, %v", resources, err)
	}
	if _, err := environment.db.Exec(`DELETE FROM m5_publication_heads WHERE resource_id = ?`, result.ResourceID); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.IntakeStore().ConfirmCommit(context.Background(), result); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ConfirmCommit(missing Publication) error = %v; want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.IntakeStore().CommitWithAudit(context.Background(), result, commitEvent); err == nil {
		t.Fatal("staged CommitWithAudit(missing Publication) succeeded")
	}
}

func p7PNG(t *testing.T) []byte {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}
