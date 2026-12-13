//go:build linux && cgo

package startup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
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

func TestLinuxRunningPurgeWorkerDeletesHTTPImageAndDerivative(t *testing.T) {
	config := validStartupConfig(t, DirectHTTPMode)
	dependencies := testDependencies()
	dependencies.Clock, dependencies.Random = time.Now, rand.Reader
	db := createInstalledCurrentDatabase(t, config, dependencies)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	config.AllowedHosts = []string{listener.Addr().String()}
	config.BootstrapSecret = nil
	dependencies.Listen = func(string, string) (net.Listener, error) { return listener, nil }
	runtime, err := build(context.Background(), config, dependencies, "linux")
	if err != nil {
		t.Fatal(err)
	}
	polls := make(chan time.Time)
	runtime.purgeWorker.poll = polls
	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() { serveDone <- runtime.Serve(ctx) }()
	defer func() {
		cancel()
		if err := <-serveDone; err != nil {
			t.Error(err)
		}
		if err := runtime.Close(); err != nil {
			t.Error(err)
		}
	}()
	// Wait until the already-running worker has found no work and is polling.
	select {
	case polls <- time.Now():
	case <-time.After(5 * time.Second):
		t.Fatal("worker never reached idle poll")
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	origin := "http://" + listener.Addr().String()
	csrf := ""
	request := func(method, path string, payload []byte, mediaType string, want int, output any) {
		t.Helper()
		r, err := http.NewRequest(method, origin+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		if mediaType != "" {
			r.Header.Set("Content-Type", mediaType)
		}
		if method != http.MethodGet {
			r.Header.Set("Origin", origin)
			if csrf != "" {
				r.Header.Set("X-CSRF-Token", csrf)
			}
		}
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != want {
			body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, response.StatusCode, want, body)
		}
		if output != nil {
			if err := json.NewDecoder(response.Body).Decode(output); err != nil {
				t.Fatal(err)
			}
		}
	}
	request(http.MethodGet, "/readyz", nil, "", http.StatusNoContent, nil)
	var credentials struct {
		CSRF string `json:"csrf_token"`
	}
	request(http.MethodPost, "/auth/login/begin", nil, "", http.StatusCreated, &credentials)
	csrf = credentials.CSRF
	request(http.MethodPost, "/auth/login", []byte(`{"username":"admin","password":"correct horse battery staple"}`), "application/json", http.StatusOK, &credentials)
	csrf = credentials.CSRF
	if csrf == "" {
		t.Fatal("missing authenticated CSRF")
	}
	var encoded, body bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 512, 256))); err != nil {
		t.Fatal(err)
	}
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "worker.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(encoded.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	var uploaded struct {
		Resource struct {
			ID int64 `json:"id"`
		} `json:"resource"`
	}
	request(http.MethodPost, "/api/v1/uploads/images/session", body.Bytes(), form.FormDataContentType(), http.StatusCreated, &uploaded)
	resourceID := uploaded.Resource.ID
	rows, err := runtime.db.Query(`SELECT storage_key, size_bytes, sha256 FROM m4_blobs WHERE id = (SELECT blob_id FROM m4_resources WHERE id = ?) OR id IN (SELECT blob_id FROM resource_derivatives WHERE resource_id = ?)`, resourceID, resourceID)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	var total int64
	for rows.Next() {
		var key string
		var size int64
		var checksum []byte
		if err := rows.Scan(&key, &size, &checksum); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(config.IntakeRoot, intake.StagedDirectoryName, key)
		content, err := os.ReadFile(path)
		hash := sha256.Sum256(content)
		if err != nil || int64(len(content)) != size || !bytes.Equal(hash[:], checksum) {
			t.Fatalf("image blob integrity: %v", err)
		}
		paths = append(paths, path)
		total += size
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if len(paths) != 2 {
		t.Fatalf("original/thumbnail inventory: %d", len(paths))
	}
	resourcePath := fmt.Sprintf("/api/v1/resources/%d", resourceID)
	request(http.MethodDelete, resourcePath, nil, "", http.StatusNoContent, nil)
	request(http.MethodPost, resourcePath+"/purge", nil, "", http.StatusAccepted, nil)
	var bytesBefore, countBefore, purgeAfter int64
	if err := runtime.db.QueryRow(`SELECT a.committed_bytes, a.committed_count, e.purge_after FROM storage_quota_accounts a JOIN recycle_entries e ON e.owner_user_id = a.user_id WHERE e.resource_id = ?`, resourceID).Scan(&bytesBefore, &countBefore, &purgeAfter); err != nil || bytesBefore != total || countBefore != 1 || purgeAfter <= time.Now().UnixMicro() {
		t.Fatalf("accepted request quota/deadline: %d/%d/%d err=%v", bytesBefore, countBefore, purgeAfter, err)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("request deleted blob before worker poll: %v", err)
		}
	}
	deadline := time.After(5 * time.Second)
	for {
		var completed int
		if err := runtime.db.QueryRow(`SELECT COUNT(*) FROM purge_jobs WHERE resource_id = ? AND state = 'purged'`, resourceID).Scan(&completed); err != nil {
			t.Fatal(err)
		}
		if completed == 2 {
			break
		}
		select {
		case polls <- time.Now():
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatalf("image purge incomplete: %d worker=%v", completed, runtime.purgeWorker.Err())
		}
	}
	for _, path := range paths {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("purged image blob remains: %v", err)
		}
	}
	var released int
	if err := runtime.db.QueryRow(`SELECT COUNT(*) FROM storage_quota_objects WHERE state = 'released'`).Scan(&released); err != nil || released != 2 {
		t.Fatalf("released original/derivative charges: %d err=%v", released, err)
	}
	var remainingBytes, remainingCount int64
	var state string
	if err := runtime.db.QueryRow(`SELECT a.committed_bytes, a.committed_count, e.state FROM storage_quota_accounts a JOIN recycle_entries e ON e.owner_user_id = a.user_id WHERE e.resource_id = ?`, resourceID).Scan(&remainingBytes, &remainingCount, &state); err != nil || remainingBytes != bytesBefore-total || remainingCount != countBefore-1 || state != "purged" {
		t.Fatalf("final quota/state: %d/%d/%s err=%v", remainingBytes, remainingCount, state, err)
	}
	manager := runtime.authority.(*authn.Manager)
	if err := manager.VerifyStorageQuota(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, "/readyz", nil, "", http.StatusNoContent, nil)
	t.Log("RUNNING_HTTP_IMAGE_DERIVATIVE_WORKER_PURGE_PASS")
}

func TestLinuxDuePurgeWorkerDeletesRealIntakeBlob(t *testing.T) {
	for _, immediate := range []bool{false, true} {
		name := "retention_expired"
		if immediate {
			name = "permanent_delete_requested"
		}
		t.Run(name, func(t *testing.T) { testLinuxPurgeWorkerDeletesRealIntakeBlob(t, immediate) })
	}
}

func testLinuxPurgeWorkerDeletesRealIntakeBlob(t *testing.T, immediate bool) {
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
	path := filepath.Join(config.IntakeRoot, intake.StagedDirectoryName, resource.StorageKey)
	if immediate {
		var purgeAfter int64
		if err := db.QueryRow(`SELECT purge_after FROM recycle_entries WHERE resource_id = ?`, resource.ResourceID).Scan(&purgeAfter); err != nil || purgeAfter <= now.UnixMicro() {
			t.Fatalf("retention deadline: %d err=%v", purgeAfter, err)
		}
		if err := manager.RequestPermanentDelete(context.Background(), session.Session.Actor, resource.ResourceID, audit); err != nil {
			t.Fatal(err)
		}
	}
	var bytesBefore, countBefore int64
	if err := db.QueryRow(`SELECT a.committed_bytes, a.committed_count FROM storage_quota_accounts a JOIN m4_resources r ON r.owner_user_id = a.user_id WHERE r.id = ?`, resource.ResourceID).Scan(&bytesBefore, &countBefore); err != nil || bytesBefore != size || countBefore != 1 {
		t.Fatalf("pre-worker quota: bytes=%d count=%d err=%v", bytesBefore, countBefore, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("pre-worker blob missing: %v", err)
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
	if !immediate {
		clockMu.Lock()
		now = now.Add(31 * 24 * time.Hour)
		clockMu.Unlock()
	}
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
	var chargeState, entryState string
	var bytesAfter, countAfter int64
	if err := runtime.db.QueryRow(`SELECT o.state, e.state, a.committed_bytes, a.committed_count FROM storage_quota_objects o JOIN storage_quota_accounts a ON a.user_id = o.user_id JOIN recycle_entries e ON e.resource_id = o.target_id WHERE o.target_type = 'resource' AND o.target_id = ?`, resource.ResourceID).Scan(&chargeState, &entryState, &bytesAfter, &countAfter); err != nil || chargeState != "released" || entryState != "purged" || bytesAfter != bytesBefore-size || countAfter != countBefore-1 {
		t.Fatalf("worker terminal quota: charge=%q entry=%q bytes=%d count=%d err=%v", chargeState, entryState, bytesAfter, countAfter, err)
	}
	if _, err := runtime.authority.(*authn.Manager).VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("worker audit chain: %v", err)
	}
	cancel()
	if err := <-serveDone; err != nil {
		t.Fatal(err)
	}
}
