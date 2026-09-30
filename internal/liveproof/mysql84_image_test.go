//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/startup"
	"go-file/internal/thumbnail"
)

func verifyMySQL84ImagePublish(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		t.Fatalf("applying the full MySQL image catalog: %v", err)
	}
	clock := &mysqlContentProofClock{now: time.Unix(1792000000, 123456000).UTC()}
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
	passwordValue := []byte("mysql84 P7 image administrator password")
	admin, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{
		Username: "mysql84-p7-image-admin", Password: passwordValue,
		Audit: authn.AuditMetadata{RequestID: "mysql84-p7-image-bootstrap", Source: authn.SourceCLI},
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := loginMySQLLegacyTokenProofUser(ctx, manager, admin.Username, passwordValue, "mysql84-p7-image-login")
	if err != nil {
		t.Fatal(err)
	}
	credentials, err := manager.CreateTokenV2(ctx, session.Session.Actor, authn.CreateTokenV2Request{
		Name: "mysql84-p7-image", Scopes: []authn.TokenScope{authn.TokenScopeUploadImage, authn.TokenScopePublishPublic},
		ExpiresAt: clock.Now().Add(time.Hour), Audit: authn.AuditMetadata{RequestID: "mysql84-p7-image-token", Source: authn.SourceWeb},
	})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := manager.AuthenticateTokenV2(ctx, credentials.Secret, authn.AuditMetadata{RequestID: "mysql84-p7-image-auth", Source: authn.SourceAPI}, authn.TokenScopeUploadImage, authn.TokenScopePublishPublic)
	if err != nil {
		t.Fatal(err)
	}
	service, err := intake.New(t.TempDir(), manager.IntakeStore(), mysqlContentProofCapacity(), manager.IntakeAudit(), rand.Reader, intake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewNRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	size := int64(source.Len())
	result, err := service.Upload(ctx, intake.Request{
		Principal: principal.Actor, OriginalFilename: "mysql84-image.png", DeclaredMIME: "image/png", ExpectedSize: &size,
		Payload: bytes.NewReader(source.Bytes()), Metadata: intake.Metadata{Image: &intake.ImageMetadata{DetectedMIME: "image/png", Publish: true}},
		Validate: func(ctx context.Context, value []byte) error {
			generated, err := thumbnail.Generate(ctx, value)
			if err != nil || generated.SourceMIME != "image/png" {
				return intake.ErrTypeMismatch
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("atomically uploading and publishing the MySQL image: %v", err)
	}
	state, err := manager.GetUploadedImagePublication(ctx, principal.Actor, result.ResourceID)
	if err != nil || state.Publication == nil || state.Publication.State != authn.PublicationStateActive {
		t.Fatalf("reading the atomically published MySQL image: %+v, %v", state, err)
	}
	descriptor, err := manager.ResolvePublicDownload(ctx, state.Publication.PublicID)
	if err != nil || descriptor.ResourceID != result.ResourceID || descriptor.InlineMIME != "image/png" || descriptor.SHA256 != result.SHA256 {
		t.Fatalf("resolving the MySQL inline image descriptor: %+v, %v", descriptor, err)
	}
	if err := manager.IntakeStore().ConfirmCommit(ctx, result); err != nil {
		t.Fatalf("confirming the atomic MySQL image commit: %v", err)
	}
	var resources, publications, heads, counters, audits int64
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM m4_resources WHERE id = ?),
		(SELECT COUNT(*) FROM m5_publications WHERE resource_id = ? AND state = 'active'),
		(SELECT COUNT(*) FROM m5_publication_heads WHERE resource_id = ?),
		(SELECT COUNT(*) FROM m5_publication_counters c JOIN m5_publications p ON p.id = c.publication_id WHERE p.resource_id = ?),
		(SELECT COUNT(*) FROM m1_audit_events a JOIN m5_publications p ON a.target_type = 'publication' AND a.target_id = CAST(p.id AS CHAR) WHERE p.resource_id = ? AND a.action = 'publication.create')`, result.ResourceID, result.ResourceID, result.ResourceID, result.ResourceID, result.ResourceID).
		Scan(&resources, &publications, &heads, &counters, &audits); err != nil || resources != 1 || publications != 1 || heads != 1 || counters != 1 || audits != 1 {
		t.Fatalf("MySQL image atomic rows = resource:%d publication:%d head:%d counter:%d audit:%d, %v", resources, publications, heads, counters, audits, err)
	}
	t.Log("P7B2_IMAGE_ATOMIC_PUBLISH_PASS")
	bound, err := manager.BindActor(ctx, session.Session.Actor, mysqlPublicationAudit("mysql84-image-filter"))
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := service.Upload(ctx, intake.Request{Principal: bound, OriginalFilename: "declared-only.png", DeclaredMIME: "image/png", ExpectedSize: &size, Payload: bytes.NewReader(source.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	ordinaryPub, err := manager.AdminPublishResource(ctx, session.Session.Actor, authn.AdminPublishResourceRequest{ResourceID: ordinary.ResourceID, Audit: mysqlPublicationAudit("mysql84-file-filter-publish")})
	if err != nil {
		t.Fatal(err)
	}
	files, err := manager.ListPublications(ctx, authn.PublicPublicationQuery{Type: "file"})
	if err != nil || len(files.Publications) != 1 || files.Publications[0].PublicID != ordinaryPub.Publication.PublicID {
		t.Fatalf("declared-only file filter: %+v %v", files, err)
	}
	if _, err := service.Upload(ctx, intake.Request{Principal: bound, OriginalFilename: "thumbnail.png", DeclaredMIME: "image/png", ExpectedSize: &size, Payload: bytes.NewReader(source.Bytes()), Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: ordinary.ResourceID, Kind: "thumbnail", GeneratorVersion: 1, Width: 2, Height: 1}}}); err != nil {
		t.Fatal(err)
	}
	query := authn.PublicPublicationQuery{Type: "image", Publisher: admin.Username, Limit: 1}
	first, err := manager.ListPublications(ctx, query)
	if err != nil || len(first.Publications) != 1 || first.Publications[0].Type != "image" || !first.HasMore {
		t.Fatalf("MySQL image first: %+v %v", first, err)
	}
	query.Cursor = first.NextCursor
	next, err := manager.ListPublications(ctx, query)
	if err != nil || len(next.Publications) != 1 || next.Publications[0].Type != "image" || next.HasMore || next.Publications[0].PublicID == first.Publications[0].PublicID {
		t.Fatalf("MySQL image next: %+v %v", next, err)
	}
	for _, typ := range []string{"", "file", "text"} {
		query.Type = typ
		if _, err := manager.ListPublications(ctx, query); !errors.Is(err, authn.ErrInvalidInput) {
			t.Fatalf("MySQL rebound type %s: %v", typ, err)
		}
	}
	query.Type, query.Publisher = "image", "other"
	if _, err := manager.ListPublications(ctx, query); !errors.Is(err, authn.ErrInvalidInput) {
		t.Fatalf("MySQL rebound publisher: %v", err)
	}
	files, err = manager.ListPublications(ctx, authn.PublicPublicationQuery{Type: "file"})
	if err != nil || len(files.Publications) != 0 {
		t.Fatalf("MySQL image exclusion: %+v %v", files, err)
	}
	for _, id := range []string{state.Publication.PublicID, ordinaryPub.Publication.PublicID} {
		detail, err := manager.GetPublicPublication(ctx, id)
		if err != nil || detail.Type != "image" {
			t.Fatalf("MySQL image detail: %+v %v", detail, err)
		}
	}
	t.Log("P8_PUBLIC_IMAGE_FILTER_PASS")
	unpublished, err := service.Upload(ctx, intake.Request{Principal: bound, OriginalFilename: "private-filter.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(source.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	created := clock.Now().Format("2006-01-02")
	filtered := authn.ResourceV2Query{CreatedFrom: created, CreatedTo: created, Publication: "public", Limit: 1}
	publicFirst, err := manager.ListResourcesV2(ctx, session.Session.Actor, filtered)
	if err != nil || len(publicFirst.Resources) != 1 || !publicFirst.HasMore {
		t.Fatalf("MySQL public Resource filter first page: %+v %v", publicFirst, err)
	}
	filtered.Cursor = publicFirst.NextCursor
	publicNext, err := manager.ListResourcesV2(ctx, session.Session.Actor, filtered)
	if err != nil || len(publicNext.Resources) != 1 || publicNext.HasMore || publicNext.Resources[0].ID == publicFirst.Resources[0].ID {
		t.Fatalf("MySQL public Resource filter next page: %+v %v", publicNext, err)
	}
	for _, mismatch := range []authn.ResourceV2Query{
		{CreatedFrom: created, CreatedTo: created, Publication: "private", Cursor: filtered.Cursor},
		{CreatedFrom: created, Publication: "public", Cursor: filtered.Cursor},
	} {
		if _, err := manager.ListResourcesV2(ctx, session.Session.Actor, mismatch); !errors.Is(err, authn.ErrInvalidInput) {
			t.Fatalf("MySQL Resource cursor rebound: %v", err)
		}
	}
	private, err := manager.ListResourcesV2(ctx, session.Session.Actor, authn.ResourceV2Query{CreatedFrom: created, CreatedTo: created, Publication: "private"})
	if err != nil || len(private.Resources) != 1 || private.Resources[0].ID != unpublished.ResourceID {
		t.Fatalf("MySQL private Resource filter: %+v %v", private, err)
	}
	previous := clock.Now().AddDate(0, 0, -1).Format("2006-01-02")
	older, err := manager.ListResourcesV2(ctx, session.Session.Actor, authn.ResourceV2Query{CreatedTo: previous})
	if err != nil || len(older.Resources) != 0 {
		t.Fatalf("MySQL UTC creation bound: %+v %v", older, err)
	}
	t.Log("P8_RESOURCE_DATE_PUBLICATION_MYSQL84_PASS")
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	privateQuery := authn.ResourceV2Query{Kind: "image", Limit: 1}
	privateFirst, err := manager.ListResourcesV2(ctx, session.Session.Actor, privateQuery)
	if err != nil || len(privateFirst.Resources) != 1 || !privateFirst.HasMore || privateFirst.Resources[0].Kind != "file" {
		t.Fatalf("MySQL gallery first: %+v %v", privateFirst, err)
	}
	privateQuery.Cursor = privateFirst.NextCursor
	privateNext, err := manager.ListResourcesV2(ctx, session.Session.Actor, privateQuery)
	if err != nil || len(privateNext.Resources) != 1 || privateNext.HasMore || privateNext.Resources[0].ID == privateFirst.Resources[0].ID {
		t.Fatalf("MySQL gallery next: %+v %v", privateNext, err)
	}
	privateQuery.Kind = "file"
	if _, err := manager.ListResourcesV2(ctx, session.Session.Actor, privateQuery); !errors.Is(err, authn.ErrInvalidInput) {
		t.Fatalf("MySQL gallery cursor rebound: %v", err)
	}
	if _, err := manager.AdmitResourcePreview(ctx, principal.Actor, result.ResourceID); !errors.Is(err, authn.ErrUnauthenticated) {
		t.Fatalf("MySQL Bearer preview: %v", err)
	}
	for _, resourceID := range []int64{result.ResourceID, ordinary.ResourceID} {
		preview, err := manager.AdmitResourcePreview(ctx, session.Session.Actor, resourceID)
		if err != nil || preview.InlineMIME != "image/png" {
			t.Fatalf("MySQL private preview: %+v %v", preview, err)
		}
		if err := manager.CommitResourceDownload(ctx, session.Session.Actor, preview); err != nil {
			t.Fatal(err)
		}
		if err := manager.SettleTrafficDownload(ctx, preview.TrafficAttemptID, authn.ShareV2TransferCompleted, preview.Size); err != nil {
			t.Fatal(err)
		}
	}
	preview, err := manager.AdmitResourcePreview(ctx, session.Session.Actor, result.ResourceID)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.DeleteResource(ctx, session.Session.Actor, result.ResourceID, mysqlPublicationAudit("mysql84-preview-recycle")); err != nil {
		t.Fatal(err)
	}
	if err := manager.CommitResourceDownload(ctx, session.Session.Actor, preview); !errors.Is(err, authn.ErrNotFound) {
		t.Fatalf("MySQL recycled prewrite: %v", err)
	}
	if err := manager.ReleaseTrafficDownload(ctx, preview.TrafficAttemptID); err != nil {
		t.Fatal(err)
	}
	t.Log("P8_PRIVATE_GALLERY_PREVIEW_PASS")
	root, err := manager.GetRootFolder(ctx, session.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	destination, err := manager.CreateFolder(ctx, session.Session.Actor, authn.CreateFolderRequest{ParentFolderID: root.ID, Name: "batch-destination", Audit: mysqlPublicationAudit("mysql84-batch-folder")})
	if err != nil {
		t.Fatal(err)
	}
	firstTag, err := manager.CreateTag(ctx, session.Session.Actor, authn.CreateTagRequest{Name: "batch-first", Audit: mysqlPublicationAudit("mysql84-batch-tag-first")})
	if err != nil {
		t.Fatal(err)
	}
	secondTag, err := manager.CreateTag(ctx, session.Session.Actor, authn.CreateTagRequest{Name: "batch-second", Audit: mysqlPublicationAudit("mysql84-batch-tag-second")})
	if err != nil {
		t.Fatal(err)
	}
	resource, err := manager.GetResourceV2(ctx, session.Session.Actor, ordinary.ResourceID)
	if err != nil {
		t.Fatal(err)
	}
	resource, err = manager.ReplaceResourceV2(ctx, session.Session.Actor, authn.ReplaceResourceV2Request{ResourceID: resource.ID, FolderID: root.ID, Name: "current-name.png", Title: "current title", Description: "current description", TagIDs: []int64{firstTag.ID}, Audit: mysqlPublicationAudit("mysql84-batch-current")})
	if err != nil {
		t.Fatal(err)
	}
	for _, patch := range []authn.PatchResourceV2Request{
		{ResourceID: resource.ID, Action: "move", FolderID: destination.ID},
		{ResourceID: resource.ID, Action: "add_tags", TagIDs: []int64{secondTag.ID}},
		{ResourceID: resource.ID, Action: "add_tags", TagIDs: []int64{secondTag.ID}},
		{ResourceID: resource.ID, Action: "remove_tags", TagIDs: []int64{firstTag.ID}},
	} {
		patch.Audit = mysqlPublicationAudit("mysql84-batch-" + patch.Action)
		resource, err = manager.PatchResourceV2(ctx, session.Session.Actor, patch)
		if err != nil || resource.FolderID != destination.ID || resource.Name != "current-name.png" || resource.Title != "current title" || resource.Description != "current description" {
			t.Fatalf("MySQL partial update: %+v %v", resource, err)
		}
	}
	if len(resource.Tags) != 1 || resource.Tags[0].ID != secondTag.ID {
		t.Fatal("MySQL patch lost unrelated tags")
	}
	if _, err := manager.PatchResourceV2(ctx, principal.Actor, authn.PatchResourceV2Request{ResourceID: resource.ID, Action: "move", FolderID: root.ID, Audit: mysqlPublicationAudit("mysql84-batch-bearer")}); !errors.Is(err, authn.ErrUnauthenticated) {
		t.Fatalf("MySQL patch Bearer: %v", err)
	}
	if _, err := manager.PatchResourceV2(ctx, session.Session.Actor, authn.PatchResourceV2Request{ResourceID: result.ResourceID, Action: "move", FolderID: root.ID, Audit: mysqlPublicationAudit("mysql84-batch-recycled")}); !errors.Is(err, authn.ErrConflict) {
		t.Fatalf("MySQL recycled patch: %v", err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatal(err)
	}
	t.Log("P8_RESOURCE_BATCH_PATCH_PASS")
}
