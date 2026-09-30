//go:build linux && cgo

package startup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
)

func TestLinuxDuePurgeWorkerDeletesRealIntakeBlob(t *testing.T) {
	config := validStartupConfig(t, ProxyMode)
	dependencies := testDependencies()
	var clockMu sync.Mutex
	now := dependencies.Clock()
	dependencies.Clock = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	db := createInstalledCurrentDatabase(t, config, dependencies)
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: dependencies.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: config.Keys, ShareHMACKey: config.ShareHMACKey, SessionIdle: config.SessionIdle, SessionAbsolute: config.SessionAbsolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	audit := authn.AuditMetadata{RequestID: "0123456789abcdef0123456789abcdef", Source: authn.SourceWeb}
	preauth, err := manager.BeginLogin(context.Background(), audit)
	if err != nil {
		t.Fatal(err)
	}
	session, err := manager.Login(context.Background(), authn.LoginRequest{
		Username: "admin", Password: []byte("correct horse battery staple"),
		PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: audit,
	})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := manager.BindActor(context.Background(), session.Session.Actor, audit)
	if err != nil {
		t.Fatal(err)
	}
	service, err := intake.New(config.IntakeRoot, manager.IntakeStore(), sufficientTestCapacity(), manager.IntakeAudit(), rand.Reader, intake.Options{MaxFileSize: config.MaxUploadBytes})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("due purge integration")
	size := int64(len(payload))
	resource, err := service.Upload(context.Background(), intake.Request{
		Principal: actor, OriginalFilename: "due.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.DeleteResource(context.Background(), session.Session.Actor, resource.ResourceID, audit); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	clockMu.Lock()
	now = now.Add(31 * 24 * time.Hour)
	clockMu.Unlock()
	config.BootstrapSecret = nil
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	polls := make(chan time.Time)
	runtime.purgeWorker.poll = polls
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer runtime.Close()
	serveDone := make(chan error, 1)
	go func() { serveDone <- runtime.Serve(ctx) }()
	path := filepath.Join(config.IntakeRoot, intake.StagedDirectoryName, resource.StorageKey)
	deadline := time.After(5 * time.Second)
	for {
		var state string
		err := runtime.db.QueryRow(`SELECT state FROM purge_jobs WHERE resource_id = ?`, resource.ResourceID).Scan(&state)
		if err == nil && state == "purged" {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("due purge state = %q, error = %v, worker = %v", state, err, runtime.purgeWorker.Err())
		case polls <- time.Now():
		case <-time.After(10 * time.Millisecond):
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staged blob still present: %v", err)
	}
	cancel()
	if err := <-serveDone; err != nil {
		t.Fatal(err)
	}
}
