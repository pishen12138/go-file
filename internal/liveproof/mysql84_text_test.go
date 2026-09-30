//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/startup"
)

func verifyMySQL84TextResource(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		t.Fatal(err)
	}
	clock := &mysqlContentProofClock{now: time.Unix(1792000000, 123456000).UTC()}
	keys, shareKey := mysqlContentProofKeys()
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{DB: db, Dialect: migrate.MySQL, Clock: clock.Now, Random: rand.Reader, PasswordHasher: hasher, Keys: keys, ShareHMACKey: shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	passwordValue := []byte("mysql84 UTF-8 text proof password")
	admin, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{Username: "mysql84-text-admin", Password: passwordValue, Audit: authn.AuditMetadata{RequestID: "mysql84-text-bootstrap", Source: authn.SourceCLI}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := loginMySQLLegacyTokenProofUser(ctx, manager, admin.Username, passwordValue, "mysql84-text-login")
	if err != nil {
		t.Fatal(err)
	}
	setting, err := manager.AdminSiteIndexing(ctx, session.Session.Actor)
	if err != nil || setting.Enabled || setting.Version != 1 {
		t.Fatalf("fresh site indexing: %+v %v", setting, err)
	}
	set, err := manager.SetSiteIndexing(ctx, session.Session.Actor, authn.SetSiteIndexingRequest{Enabled: true, ExpectedVersion: 1, Audit: authn.AuditMetadata{RequestID: "mysql84-index-enable", Source: authn.SourceWeb}})
	if err != nil || !set.Enabled || set.Version != 2 {
		t.Fatalf("enable site indexing: %+v %v", set, err)
	}
	if _, err := manager.SetSiteIndexing(ctx, session.Session.Actor, authn.SetSiteIndexingRequest{Enabled: false, ExpectedVersion: 1, Audit: authn.AuditMetadata{RequestID: "mysql84-index-stale", Source: authn.SourceWeb}}); err != authn.ErrConflict {
		t.Fatalf("stale site indexing: %v", err)
	}
	ids, err := manager.IndexablePublicIDs(ctx)
	if err != nil || len(ids) != 0 {
		t.Fatalf("empty public sitemap: %v %v", ids, err)
	}
	if _, err := manager.SetSiteIndexing(ctx, session.Session.Actor, authn.SetSiteIndexingRequest{Enabled: false, ExpectedVersion: 2, Audit: authn.AuditMetadata{RequestID: "mysql84-index-disable", Source: authn.SourceWeb}}); err != nil {
		t.Fatalf("disable indexing: %v", err)
	}
	if _, err := manager.IndexablePublicIDs(ctx); err != authn.ErrNotFound {
		t.Fatalf("disabled sitemap: %v", err)
	}
	service, err := intake.New(t.TempDir(), manager.IntakeStore(), mysqlContentProofCapacity(), manager.IntakeAudit(), rand.Reader, intake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	payload := []byte("<script>alert('x')</script>\n中文")
	size := int64(len(payload))
	result, err := service.Upload(ctx, intake.Request{Principal: session.Session.Actor, OriginalFilename: "note.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload), Metadata: intake.Metadata{Text: true}})
	if err != nil {
		t.Fatal(err)
	}
	resource, err := manager.GetResourceV2(ctx, session.Session.Actor, result.ResourceID)
	if err != nil || resource.Kind != "text" {
		t.Fatalf("text Resource: %+v %v", resource, err)
	}
	var kind, declared string
	if err := db.QueryRowContext(ctx, `SELECT r.kind, b.declared_mime FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id WHERE r.id = ?`, result.ResourceID).Scan(&kind, &declared); err != nil || kind != "text" || declared != "text/plain" {
		t.Fatalf("text projection: %s %s %v", kind, declared, err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("text audit replay: %v", err)
	}
	t.Log("P8_TEXT_MYSQL84_PASS")
}
