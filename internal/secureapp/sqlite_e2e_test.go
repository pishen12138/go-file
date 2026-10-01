package secureapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math/rand"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"

	_ "github.com/mattn/go-sqlite3"
)

const (
	sqliteIntegrationOrigin   = "https://app.example"
	sqliteIntegrationUser     = "admin"
	sqliteIntegrationPassword = "correct horse battery staple"
	sqliteIntegrationMaxFile  = int64(1 << 20)
)

type sqliteIntegrationStack struct {
	db              *sql.DB
	manager         *authn.Manager
	foreignManager  *authn.Manager
	handler         http.Handler
	intakeRoot      string
	intakeService   *intake.Service
	bootstrapSecret []byte
}

type integrationBrowserSession struct {
	preAuthCookie http.Cookie
	preAuthCSRF   string
	cookie        http.Cookie
	csrf          string
}

type integrationToken struct {
	raw string
	id  int64
}

type integrationUpload struct {
	ResourceID       int64  `json:"resource_id"`
	StorageKey       string `json:"-"`
	OriginalFilename string `json:"original_filename"`
	ContentType      string `json:"content_type"`
	Size             int64  `json:"size"`
	SHA256           string `json:"sha256"`
}

func TestSQLiteConcurrentWebBootstrapHasOneWinner(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	encodedSecret := base64.RawURLEncoding.EncodeToString(stack.bootstrapSecret)
	const callers = 4
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, callers)
	var wait sync.WaitGroup
	for index := 0; index < callers; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			<-start
			request := integrationJSONRequest(t, http.MethodPost, "/bootstrap", struct {
				Username        string `json:"username"`
				Password        string `json:"password"`
				BootstrapSecret string `json:"bootstrap_secret"`
			}{Username: fmt.Sprintf("admin-%d", index), Password: sqliteIntegrationPassword, BootstrapSecret: encodedSecret})
			addIntegrationBrowserHeaders(request)
			results <- serve(stack.handler, request)
		}(index)
	}
	close(start)
	wait.Wait()
	close(results)
	winners := 0
	for result := range results {
		switch result.Code {
		case http.StatusCreated:
			winners++
		case http.StatusConflict:
		default:
			t.Fatalf("concurrent bootstrap status = %d body=%s", result.Code, result.Body.String())
		}
	}
	if winners != 1 {
		t.Fatalf("concurrent bootstrap winners = %d, want 1", winners)
	}
	status := serve(stack.handler, integrationRequest(http.MethodGet, "/setup/status", nil))
	if status.Code != http.StatusOK || status.Body.String() != "{\"installed\":true,\"setup_available\":false}\n" {
		t.Fatalf("post-concurrency setup status = %d %q", status.Code, status.Body.String())
	}
}

func TestSQLiteP7PublishedImageIsAtomic(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	lease, err := stack.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	session := loginSQLiteIntegration(t, stack)
	create := integrationJSONRequest(t, http.MethodPost, "/api/v1/tokens", struct {
		Name      string             `json:"name"`
		Scopes    []authn.TokenScope `json:"scopes"`
		ExpiresAt time.Time          `json:"expires_at"`
	}{Name: "published images", Scopes: []authn.TokenScope{authn.TokenScopeUploadImage, authn.TokenScopePublishPublic}, ExpiresAt: sqliteIntegrationTokenExpiry()})
	addIntegrationBrowserHeaders(create)
	create.AddCookie(&session.cookie)
	create.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(create, session.csrf)
	created := serve(stack.handler, create)
	requireIntegrationStatus(t, "create image publication token", created, http.StatusCreated)
	var token struct {
		Secret string `json:"secret"`
	}
	decodeIntegrationResponse(t, created, &token)

	payload := sqliteP7PNG(t)
	upload := func(filename string) *httptest.ResponseRecorder {
		body, contentType := p7MultipartBody(t, filename, "", payload)
		request := integrationRequest(http.MethodPost, "/api/v1/uploads/images?publish=true", bytes.NewReader(body))
		request.ContentLength = int64(len(body))
		request.Header.Set("Content-Length", strconv.Itoa(len(body)))
		request.Header.Set("Content-Type", contentType)
		request.Header.Set("Authorization", "Bearer "+token.Secret)
		return serve(stack.handler, request)
	}
	result := upload("atomic image.png")
	requireIntegrationStatus(t, "atomic published image", result, http.StatusCreated)
	var response struct {
		Resource struct {
			ID int64 `json:"id"`
		} `json:"resource"`
		PublicID *string `json:"public_id"`
		URL      *string `json:"url"`
	}
	decodeIntegrationResponse(t, result, &response)
	if response.Resource.ID <= 0 || response.PublicID == nil || response.URL == nil || *response.URL != sqliteIntegrationOrigin+"/u/"+*response.PublicID+"/atomic%20image.png" {
		t.Fatalf("published image response = %+v", response)
	}
	previewPath := fmt.Sprintf("/api/v1/resources/%d/preview", response.Resource.ID)
	preview := integrationRequest(http.MethodGet, previewPath, nil)
	preview.AddCookie(&session.cookie)
	previewResult := serve(stack.handler, preview)
	requireIntegrationStatus(t, "Session image preview", previewResult, http.StatusOK)
	if !bytes.Equal(previewResult.Body.Bytes(), payload) || previewResult.Header().Get("Content-Type") != "image/png" || previewResult.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("real private image preview: %v %x", previewResult.Header(), previewResult.Body.Bytes())
	}
	gallery := integrationRequest(http.MethodGet, "/api/v1/resources?type=image", nil)
	gallery.AddCookie(&session.cookie)
	galleryResult := serve(stack.handler, gallery)
	requireIntegrationStatus(t, "Session image gallery", galleryResult, http.StatusOK)
	var page struct {
		Resources []p2ResourceOutput `json:"resources"`
	}
	decodeIntegrationResponse(t, galleryResult, &page)
	if len(page.Resources) != 1 || page.Resources[0].ID != response.Resource.ID || page.Resources[0].Type != "file" {
		t.Fatalf("real gallery metadata: %+v", page)
	}
	for _, withCookie := range []bool{false, true} {
		bearer := integrationRequest(http.MethodGet, previewPath, nil)
		bearer.Header.Set("Authorization", "Bearer "+token.Secret)
		if withCookie {
			bearer.AddCookie(&session.cookie)
		}
		requireIntegrationStatus(t, "Bearer preview rejected", serve(stack.handler, bearer), http.StatusUnauthorized)
	}
	var traffic, downloads int64
	if err := stack.db.QueryRow(`SELECT (SELECT SUM(actual_bytes) FROM traffic_attempt_reservations), (SELECT download_count FROM m5_publication_counters WHERE publication_id = (SELECT id FROM m5_publications WHERE resource_id = ?))`, response.Resource.ID).Scan(&traffic, &downloads); err != nil || traffic != int64(len(payload)) || downloads != 0 {
		t.Fatalf("private preview traffic/counter: %d %d %v", traffic, downloads, err)
	}
	var resources, publications, heads, counters, audits int64
	if err := stack.db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM m4_resources WHERE id = ?),
		(SELECT COUNT(*) FROM m5_publications WHERE resource_id = ?),
		(SELECT COUNT(*) FROM m5_publication_heads WHERE resource_id = ?),
		(SELECT COUNT(*) FROM m5_publication_counters c JOIN m5_publications p ON p.id = c.publication_id WHERE p.resource_id = ?),
		(SELECT COUNT(*) FROM m1_audit_events WHERE action = 'publication.create' AND target_type = 'publication')`, response.Resource.ID, response.Resource.ID, response.Resource.ID, response.Resource.ID).
		Scan(&resources, &publications, &heads, &counters, &audits); err != nil || resources != 1 || publications != 1 || heads != 1 || counters != 1 || audits != 1 {
		t.Fatalf("atomic rows = resource:%d publication:%d head:%d counter:%d audit:%d, %v", resources, publications, heads, counters, audits, err)
	}

	if _, err := stack.db.Exec(`CREATE TRIGGER reject_p7_http_publication BEFORE INSERT ON m5_publications BEGIN SELECT RAISE(ABORT, 'reject publication'); END`); err != nil {
		t.Fatal(err)
	}
	rejected := upload("rollback.png")
	requireIntegrationStatus(t, "rolled-back published image", rejected, http.StatusInternalServerError)
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_resources WHERE name = 'rollback.png'`).Scan(&resources); err != nil || resources != 0 {
		t.Fatalf("rolled-back HTTP resource count = %d, %v", resources, err)
	}
}

func TestSQLiteP7SessionImagePublishAndRaw(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	lease, err := stack.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	session := loginSQLiteIntegration(t, stack)
	payload := sqliteP7PNG(t)
	upload := func(path string, validSession, csrf bool, authorization string, data []byte) *httptest.ResponseRecorder {
		body, contentType := p7MultipartBody(t, "browser.png", "image/png", data)
		r := integrationRequest(http.MethodPost, path, bytes.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Length", strconv.Itoa(len(body)))
		r.Header.Set("Content-Type", contentType)
		r.Header.Set("X-File-Size", strconv.Itoa(len(data)))
		if validSession {
			r.AddCookie(&session.cookie)
		}
		if csrf {
			addIntegrationBrowserHeaders(r)
			r.Header.Set("X-CSRF-Token", session.csrf)
			addIntegrationCSRFCookie(r, session.csrf)
		}
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return serve(stack.handler, r)
	}
	path := "/api/v1/uploads/images/session"
	requireIntegrationStatus(t, "session image requires CSRF", upload(path, true, false, "", payload), http.StatusForbidden)
	requireIntegrationStatus(t, "session image rejects bearer", upload(path, false, false, "Bearer gfp_v2_invalid", payload), http.StatusUnauthorized)
	requireIntegrationStatus(t, "session image rejects mixed credentials", upload(path, true, true, "Bearer gfp_v2_invalid", payload), http.StatusUnauthorized)
	requireIntegrationStatus(t, "session image rejects invalid query", upload(path+"?publish=false", true, true, "", payload), http.StatusBadRequest)
	requireIntegrationStatus(t, "session image rejects forged bytes", upload(path+"?publish=true", true, true, "", []byte("<script>alert(1)</script>")), http.StatusUnsupportedMediaType)

	private := upload(path, true, true, "", payload)
	requireIntegrationStatus(t, "private session image", private, http.StatusCreated)
	var privateResult struct {
		Resource p2ResourceOutput `json:"resource"`
		PublicID *string          `json:"public_id"`
		URL      *string          `json:"url"`
	}
	decodeIntegrationResponse(t, private, &privateResult)
	if privateResult.Resource.ID <= 0 || privateResult.Resource.Name != "browser.png" || privateResult.Resource.SizeBytes != int64(len(payload)) || privateResult.PublicID != nil || privateResult.URL != nil {
		t.Fatalf("private image response = %+v", privateResult)
	}
	var privatePublications int
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m5_publications WHERE resource_id = ?`, privateResult.Resource.ID).Scan(&privatePublications); err != nil || privatePublications != 0 {
		t.Fatalf("private image publication count = %d, %v", privatePublications, err)
	}

	published := upload(path+"?publish=true", true, true, "", payload)
	requireIntegrationStatus(t, "published session image", published, http.StatusCreated)
	var result struct {
		Resource p2ResourceOutput `json:"resource"`
		PublicID *string          `json:"public_id"`
		URL      *string          `json:"url"`
	}
	decodeIntegrationResponse(t, published, &result)
	if result.Resource.ID <= 0 || result.PublicID == nil || result.URL == nil || *result.URL != sqliteIntegrationOrigin+"/u/"+*result.PublicID+"/browser.png" {
		t.Fatalf("published session image response = %+v", result)
	}
	raw := serve(stack.handler, integrationRequest(http.MethodGet, strings.TrimPrefix(*result.URL, sqliteIntegrationOrigin), nil))
	requireIntegrationStatus(t, "published raw image", raw, http.StatusOK)
	if !bytes.Equal(raw.Body.Bytes(), payload) || raw.Header().Get("Content-Type") != "image/png" || raw.Header().Get("Content-Disposition") == "" || raw.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("published raw image headers/body = %v %x", raw.Header(), raw.Body.Bytes())
	}
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("session image audit chain: %v", err)
	}
}

func sqliteP7PNG(t *testing.T) []byte {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

func TestSQLiteTextResourceCreationAndAttachment(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	lease, err := stack.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	session := loginSQLiteIntegration(t, stack)
	payload := []byte("<script>alert('x')</script>\n中文")
	upload := func(path, name, mime string, data []byte, csrf bool, bearer bool) *httptest.ResponseRecorder {
		t.Helper()
		body, contentType := p7MultipartBody(t, name, mime, data)
		r := integrationRequest(http.MethodPost, path, bytes.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Length", strconv.Itoa(len(body)))
		r.Header.Set("Content-Type", contentType)
		r.Header.Set("X-File-Size", strconv.Itoa(len(data)))
		r.AddCookie(&session.cookie)
		if csrf {
			addIntegrationBrowserHeaders(r)
			r.Header.Set("X-CSRF-Token", session.csrf)
			addIntegrationCSRFCookie(r, session.csrf)
		}
		if bearer {
			r.Header.Set("Authorization", "Bearer gfp_v2_invalid")
		}
		return serve(stack.handler, r)
	}
	path := "/api/v1/uploads/text"
	requireIntegrationStatus(t, "text CSRF required", upload(path, "note.txt", "text/plain", payload, false, false), http.StatusForbidden)
	requireIntegrationStatus(t, "text bearer rejected", upload(path, "note.txt", "text/plain", payload, true, true), http.StatusUnauthorized)
	requireIntegrationStatus(t, "text query rejected", upload(path+"?publish=true", "note.txt", "text/plain", payload, true, false), http.StatusBadRequest)
	for _, bad := range []struct {
		name, mime string
		data       []byte
	}{
		{"page.html", "text/plain", payload}, {"note.txt", "text/html", payload}, {"note.txt", "text/plain", []byte{0xff}}, {"note.txt", "text/plain", []byte("a\x00b")},
	} {
		response := upload(path, bad.name, bad.mime, bad.data, true, false)
		if response.Code == http.StatusCreated {
			t.Fatalf("invalid text accepted: %+v", bad)
		}
	}
	created := upload(path, "note.txt", "text/plain", payload, true, false)
	requireIntegrationStatus(t, "UTF-8 text created", created, http.StatusCreated)
	var result struct {
		Resource p2ResourceOutput `json:"resource"`
	}
	decodeIntegrationResponse(t, created, &result)
	if result.Resource.ID <= 0 || result.Resource.Type != "text" || result.Resource.SizeBytes != int64(len(payload)) {
		t.Fatalf("text response: %+v", result)
	}
	var kind, declared string
	if err := stack.db.QueryRow(`SELECT r.kind, b.declared_mime FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id WHERE r.id = ?`, result.Resource.ID).Scan(&kind, &declared); err != nil || kind != "text" || declared != "text/plain" {
		t.Fatalf("text authority: %q %q %v", kind, declared, err)
	}
	read := integrationRequest(http.MethodGet, fmt.Sprintf("/api/v1/resources/%d", result.Resource.ID), nil)
	read.AddCookie(&session.cookie)
	requireIntegrationStatus(t, "read text metadata", serve(stack.handler, read), http.StatusOK)
	publish := integrationRequest(http.MethodPost, fmt.Sprintf("/api/v1/resources/%d/publication", result.Resource.ID), nil)
	addIntegrationBrowserHeaders(publish)
	publish.AddCookie(&session.cookie)
	publish.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(publish, session.csrf)
	publication := serve(stack.handler, publish)
	requireIntegrationStatus(t, "publish text", publication, http.StatusCreated)
	var state authn.ResourcePublication
	decodeIntegrationResponse(t, publication, &state)
	if state.Publication == nil {
		t.Fatal("text publication missing")
	}
	raw := serve(stack.handler, integrationRequest(http.MethodGet, "/u/"+state.Publication.PublicID+"/note.txt", nil))
	requireIntegrationStatus(t, "text public attachment", raw, http.StatusOK)
	assertIntegrationDownload(t, raw, "note.txt", payload)
	share := integrationJSONRequest(t, http.MethodPost, "/api/v1/shares", map[string]any{"target_type": "resource", "target_id": result.Resource.ID, "expires_at": result.Resource.CreatedAt.Add(time.Hour).Format(time.RFC3339Nano), "max_downloads": nil})
	addIntegrationBrowserHeaders(share)
	share.AddCookie(&session.cookie)
	share.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(share, session.csrf)
	shared := serve(stack.handler, share)
	requireIntegrationStatus(t, "share text", shared, http.StatusCreated)
	var sharedResult struct {
		DownloadURL string `json:"download_url"`
	}
	decodeIntegrationResponse(t, shared, &sharedResult)
	if !strings.HasPrefix(sharedResult.DownloadURL, sqliteIntegrationOrigin+"/s/") {
		t.Fatalf("text Share direct URL: %q", sharedResult.DownloadURL)
	}
	private := serve(stack.handler, integrationRequest(http.MethodGet, strings.TrimPrefix(sharedResult.DownloadURL, sqliteIntegrationOrigin), nil))
	requireIntegrationStatus(t, "text private Share attachment", private, http.StatusOK)
	assertIntegrationDownload(t, private, "note.txt", payload)
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("text audit chain: %v", err)
	}
	if _, err := stack.db.Exec(`UPDATE m4_resources SET kind = 'file' WHERE id = ?`, result.Resource.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := stack.manager.VerifyAuditChain(context.Background()); !errors.Is(err, authn.ErrAuditIntegrity) {
		t.Fatalf("text kind tampering not detected: %v", err)
	}
}

func TestSQLiteEndToEndSecureApplication(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	runtimeLease, err := stack.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatalf("RegisterRuntime() error = %v", err)
	}
	t.Cleanup(func() {
		if err := runtimeLease.Close(); err != nil {
			t.Errorf("RuntimeLease.Close() error = %v", err)
		}
	})
	firstSession := loginSQLiteIntegration(t, stack)
	verifySessionRotation(t, stack.db, firstSession)
	verifyCrossManagerActorRejection(t, stack, firstSession)

	token := createSQLiteIntegrationToken(t, stack, firstSession)
	verifyBearerCannotManageSQLiteTokens(t, stack, token.raw, token.id)
	verifyRejectedSQLiteTokenUpload(t, stack, token.raw, "v2 bearer on legacy intake")

	sessionPayload := []byte{0x00, 0xff, 0x10, 0x80, 'b', 'i', 'n', 'a', 'r', 'y', 0x00}
	sessionUpload := uploadSQLiteIntegrationWithSession(t, stack, firstSession, sessionPayload)
	verifyCommittedSQLiteUpload(t, stack, sessionUpload, sessionPayload, authn.AuthMethodSession, authn.SourceWeb)
	verifySQLiteShareV2HTTPLifecycle(t, stack, firstSession, sessionUpload, sessionPayload)
	verifySQLiteResourceShareLifecycle(t, stack, firstSession, sessionUpload, sessionPayload)

	firstPayload := []byte("A quiet private note.\n")
	firstUpload := uploadSQLiteIntegrationWithSession(t, stack, firstSession, firstPayload)
	verifyCommittedSQLiteUpload(t, stack, firstUpload, firstPayload, authn.AuthMethodSession, authn.SourceWeb)

	logout := integrationRequest(http.MethodPost, "/auth/logout", nil)
	addIntegrationBrowserHeaders(logout)
	logout.AddCookie(&firstSession.cookie)
	logout.Header.Set("X-CSRF-Token", firstSession.csrf)
	addIntegrationCSRFCookie(logout, firstSession.csrf)
	logoutResult := serve(stack.handler, logout)
	requireIntegrationStatus(t, "logout", logoutResult, http.StatusNoContent)
	assertDeletedIntegrationCookie(t, logoutResult)

	reuse := integrationRequest(http.MethodPost, "/auth/logout", nil)
	addIntegrationBrowserHeaders(reuse)
	reuse.AddCookie(&firstSession.cookie)
	reuse.Header.Set("X-CSRF-Token", firstSession.csrf)
	addIntegrationCSRFCookie(reuse, firstSession.csrf)
	requireIntegrationStatus(t, "logged-out session", serve(stack.handler, reuse), http.StatusUnauthorized)

	if _, err := stack.manager.AuthenticateTokenV2(context.Background(), token.raw, authn.AuditMetadata{RequestID: "secureapp-v2-after-session-logout", Source: authn.SourceAPI}, authn.TokenScopeUploadFile); err != nil {
		t.Fatalf("AuthenticateTokenV2(after parent Session logout) error = %v", err)
	}

	secondSession := loginSQLiteIntegration(t, stack)
	secondPayload := []byte("The replacement browser Session remains independent.\n")
	secondUpload := uploadSQLiteIntegrationWithSession(t, stack, secondSession, secondPayload)
	verifyCommittedSQLiteUpload(t, stack, secondUpload, secondPayload, authn.AuthMethodSession, authn.SourceWeb)
	revoke := integrationRequest(http.MethodDelete, fmt.Sprintf("/api/v1/tokens/%d", token.id), nil)
	addIntegrationBrowserHeaders(revoke)
	revoke.AddCookie(&secondSession.cookie)
	revoke.Header.Set("X-CSRF-Token", secondSession.csrf)
	addIntegrationCSRFCookie(revoke, secondSession.csrf)
	requireIntegrationStatus(t, "token revoke", serve(stack.handler, revoke), http.StatusOK)

	if _, err := stack.manager.AuthenticateTokenV2(context.Background(), token.raw, authn.AuditMetadata{RequestID: "secureapp-v2-after-revoke", Source: authn.SourceAPI}, authn.TokenScopeUploadFile); !errors.Is(err, authn.ErrUnauthenticated) {
		t.Fatalf("AuthenticateTokenV2(after revoke) error = %v, want ErrUnauthenticated", err)
	}

	verifyAbsentSQLiteIntegrationRoutes(t, stack.handler)
	verifyCriticalSQLiteAuditHead(t, stack)
}

func TestSQLiteResourceBatchPartialUpdateAndRecycle(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	lease, err := stack.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	owner := loginSQLiteIntegration(t, stack)
	first := uploadSQLiteIntegrationWithSession(t, stack, owner, []byte("first"))
	second := uploadSQLiteIntegrationWithSession(t, stack, owner, []byte("second"))
	other := createAndLoginSQLiteIntegrationUser(t, stack, owner)
	foreign := uploadSQLiteIntegrationWithSession(t, stack, other, []byte("foreign"))
	jsonMutation := func(method, path string, input any, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := integrationJSONRequest(t, method, path, input)
		addIntegrationBrowserHeaders(r)
		r.AddCookie(&owner.cookie)
		r.Header.Set("X-CSRF-Token", owner.csrf)
		addIntegrationCSRFCookie(r, owner.csrf)
		result := serve(stack.handler, r)
		requireIntegrationStatus(t, method+" "+path, result, want)
		return result
	}
	var root struct {
		Folder p2FolderOutput `json:"folder"`
	}
	r := integrationRequest(http.MethodGet, "/api/v1/folders/root", nil)
	r.AddCookie(&owner.cookie)
	decodeIntegrationResponse(t, serve(stack.handler, r), &root)
	var destination struct {
		Folder p2FolderOutput `json:"folder"`
	}
	decodeIntegrationResponse(t, jsonMutation(http.MethodPost, "/api/v1/folders", map[string]any{"name": "batch-destination", "parent_id": root.Folder.ID}, 201), &destination)
	var tag struct {
		Tag p2TagOutput `json:"tag"`
	}
	decodeIntegrationResponse(t, jsonMutation(http.MethodPost, "/api/v1/tags", map[string]any{"name": "batch-tag"}, 201), &tag)
	path := func(id int64) string { return fmt.Sprintf("/api/v1/resources/%d", id) }
	jsonMutation(http.MethodPut, path(first.ResourceID), map[string]any{"folder_id": root.Folder.ID, "name": "current.txt", "title": "current title", "description": "current description", "tag_ids": []int64{}}, 200)
	for _, id := range []int64{first.ResourceID, foreign.ResourceID, second.ResourceID} {
		want := 200
		if id == foreign.ResourceID {
			want = 404
		}
		jsonMutation(http.MethodPatch, path(id), map[string]any{"action": "move", "folder_id": destination.Folder.ID}, want)
	}
	var updated struct {
		Resource p2ResourceOutput `json:"resource"`
	}
	decodeIntegrationResponse(t, jsonMutation(http.MethodPatch, path(first.ResourceID), map[string]any{"action": "add_tags", "tag_ids": []int64{tag.Tag.ID}}, 200), &updated)
	if updated.Resource.Name != "current.txt" || updated.Resource.Title != "current title" || updated.Resource.Description != "current description" || updated.Resource.FolderID != destination.Folder.ID || !equalInt64s(updated.Resource.TagIDs, []int64{tag.Tag.ID}) {
		t.Fatalf("partial overwrite: %+v", updated)
	}
	jsonMutation(http.MethodPatch, path(first.ResourceID), map[string]any{"action": "remove_tags", "tag_ids": []int64{tag.Tag.ID}}, 200)
	publicationRequest := integrationRequest(http.MethodPost, path(first.ResourceID)+"/publication", nil)
	addIntegrationBrowserHeaders(publicationRequest)
	publicationRequest.AddCookie(&owner.cookie)
	publicationRequest.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(publicationRequest, owner.csrf)
	var publication authn.ResourcePublication
	publicationResult := serve(stack.handler, publicationRequest)
	requireIntegrationStatus(t, "batch fixture publication", publicationResult, 201)
	decodeIntegrationResponse(t, publicationResult, &publication)
	if publication.Publication == nil {
		t.Fatal("missing batch fixture publication")
	}
	var share struct {
		Share authn.ShareV2Management `json:"share"`
	}
	decodeIntegrationResponse(t, jsonMutation(http.MethodPost, "/api/v1/shares", map[string]any{"target_type": "resource", "target_id": first.ResourceID, "expires_at": updated.Resource.CreatedAt.Add(time.Hour).Format(time.RFC3339Nano), "max_downloads": nil}, 201), &share)
	for _, id := range []int64{first.ResourceID, second.ResourceID} {
		r := integrationRequest(http.MethodDelete, path(id), nil)
		addIntegrationBrowserHeaders(r)
		r.AddCookie(&owner.cookie)
		r.Header.Set("X-CSRF-Token", owner.csrf)
		addIntegrationCSRFCookie(r, owner.csrf)
		requireIntegrationStatus(t, "batch recycle", serve(stack.handler, r), 204)
	}
	jsonMutation(http.MethodPatch, path(first.ResourceID), map[string]any{"action": "move", "folder_id": root.Folder.ID}, 409)
	if _, err := stack.manager.GetPublicPublication(context.Background(), publication.Publication.PublicID); !errors.Is(err, authn.ErrNotFound) {
		t.Fatalf("batch recycle publication remained live: %v", err)
	}
	var revoked int
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m6_shares WHERE id = ? AND revoked_at IS NOT NULL`, share.Share.ID).Scan(&revoked); err != nil || revoked != 1 {
		t.Fatalf("batch recycle share: %d %v", revoked, err)
	}
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("batch audit chain: %v", err)
	}
	for action, want := range map[string]int{"resource_v2.replace": 5, "resource.delete": 2} {
		var count int
		if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = ? AND result = 'success'`, action).Scan(&count); err != nil || count != want {
			t.Fatalf("batch audit %s: %d %v, want %d", action, count, err, want)
		}
	}
}

func TestSQLiteP6ResourceRecycleRestore(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	lease, err := stack.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	owner := loginSQLiteIntegration(t, stack)
	upload := uploadSQLiteIntegrationWithSession(t, stack, owner, []byte("owner resource"))
	nonowner := createAndLoginSQLiteIntegrationUser(t, stack, owner)
	foreign := uploadSQLiteIntegrationWithSession(t, stack, nonowner, []byte("foreign resource"))
	mutate := func(method, path string, session integrationBrowserSession, want int) {
		t.Helper()
		r := integrationRequest(method, path, nil)
		addIntegrationBrowserHeaders(r)
		r.AddCookie(&session.cookie)
		r.Header.Set("X-CSRF-Token", session.csrf)
		addIntegrationCSRFCookie(r, session.csrf)
		requireIntegrationStatus(t, method+" "+path, serve(stack.handler, r), want)
	}
	foreignPath := fmt.Sprintf("/api/v1/resources/%d", foreign.ResourceID)
	ownerPath := fmt.Sprintf("/api/v1/resources/%d", upload.ResourceID)
	mutate(http.MethodDelete, foreignPath, owner, http.StatusNotFound)
	var foreignState string
	if err := stack.db.QueryRow(`SELECT state FROM m4_resources WHERE id = ?`, foreign.ResourceID).Scan(&foreignState); err != nil || foreignState != "active" {
		t.Fatalf("foreign resource after admin request = %q, %v", foreignState, err)
	}
	mutate(http.MethodDelete, ownerPath, nonowner, http.StatusNotFound)
	mutate(http.MethodDelete, ownerPath, owner, http.StatusNoContent)
	mutate(http.MethodDelete, ownerPath, owner, http.StatusConflict)
	mutate(http.MethodDelete, fmt.Sprintf("/resources/%d", upload.ResourceID), owner, http.StatusMethodNotAllowed)
	listRecycled := func(want int) {
		t.Helper()
		r := integrationRequest(http.MethodGet, "/api/v1/resources?state=recycled", nil)
		r.AddCookie(&owner.cookie)
		listed := serve(stack.handler, r)
		requireIntegrationStatus(t, "recycle bin list", listed, http.StatusOK)
		var page struct {
			Resources []struct {
				ID    int64  `json:"id"`
				State string `json:"state"`
			} `json:"resources"`
		}
		decodeIntegrationResponse(t, listed, &page)
		if len(page.Resources) != want || want == 1 && (page.Resources[0].ID != upload.ResourceID || page.Resources[0].State != "recycled") {
			t.Fatalf("recycle bin list = %+v, want count %d", page, want)
		}
	}
	listRecycled(1)
	mutate(http.MethodPost, ownerPath+"/restore", nonowner, http.StatusNotFound)
	mutate(http.MethodPost, ownerPath+"/restore", owner, http.StatusNoContent)
	mutate(http.MethodPost, ownerPath+"/restore", owner, http.StatusConflict)
	active := integrationRequest(http.MethodGet, ownerPath, nil)
	active.AddCookie(&owner.cookie)
	requireIntegrationStatus(t, "restored resource", serve(stack.handler, active), http.StatusOK)
	listRecycled(0)
	mutate(http.MethodDelete, ownerPath, owner, http.StatusNoContent)
	listRecycled(1)
	mutate(http.MethodPost, ownerPath+"/purge", nonowner, http.StatusNotFound)
	mutate(http.MethodPost, ownerPath+"/purge", owner, http.StatusAccepted)
	listRecycled(0)
	mutate(http.MethodPost, ownerPath+"/restore", owner, http.StatusNotFound)
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("recycle/restore audit chain: %v", err)
	}
}

func TestSQLitePreIntakeRejectionIsAudited(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	session := loginSQLiteIntegration(t, stack)
	verifyPreIntakeRejectionAudit(t, stack, session)
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() after pre-intake rejection = %v", err)
	}
}

func TestSQLiteHTTPLegacyBearerCutoffDoesNotReachTokenOrIntakeSQL(t *testing.T) {
	legacyToken := strings.Repeat("01234567", 4)
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)

	payload := &observingReader{data: []byte("token=" + legacyToken)}
	rejected := integrationRequest(http.MethodPost, "/intakes", payload)
	rejected.ContentLength = int64(len(payload.data))
	rejected.Header.Set("Content-Length", strconv.FormatInt(rejected.ContentLength, 10))
	rejected.Header.Set("Authorization", "Bearer "+legacyToken)
	rejected.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	result := serve(stack.handler, rejected)
	requireIntegrationStatus(t, "legacy bearer cutoff", result, http.StatusUnauthorized)
	if payload.read {
		t.Fatal("legacy bearer cutoff read the request body")
	}
	if got := result.Header().Values("WWW-Authenticate"); len(got) != 1 || got[0] != "Bearer" {
		t.Fatalf("WWW-Authenticate = %q, want exactly Bearer", got)
	}
	if strings.Contains(result.Body.String(), legacyToken) || strings.Contains(fmt.Sprint(result.Header()), legacyToken) {
		t.Fatal("legacy bearer cutoff exposed the token over HTTP")
	}

	for table, query := range map[string]string{
		"API tokens":         `SELECT COUNT(*) FROM m1_api_tokens`,
		"upload intakes":     `SELECT COUNT(*) FROM m1_upload_intakes`,
		"quota reservations": `SELECT COUNT(*) FROM m1_quota_reservations`,
	} {
		var count int64
		if err := stack.db.QueryRow(query).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if count != 0 {
			t.Fatalf("legacy bearer cutoff created %d %s", count, table)
		}
	}
	var denialCount int64
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'auth.denied' AND result = 'denied' AND auth_method = ? AND target_type = 'api_token' AND reason = 'authentication_method_rejected'`, string(authn.AuthMethodAPIToken)).Scan(&denialCount); err != nil {
		t.Fatalf("count legacy bearer denials: %v", err)
	}
	if denialCount != 0 {
		t.Fatalf("legacy bearer denial count = %d, want 0", denialCount)
	}
	var tokenOccurrences int64
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE instr(COALESCE(auth_method, '') || COALESCE(target_type, '') || COALESCE(target_id, '') || COALESCE(action, '') || COALESCE(result, '') || COALESCE(reason, '') || COALESCE(request_id, '') || COALESCE(source_channel, '') || COALESCE(before_json, '') || COALESCE(after_json, ''), ?) > 0`, legacyToken).Scan(&tokenOccurrences); err != nil {
		t.Fatalf("inspect audit text for legacy token: %v", err)
	}
	if tokenOccurrences != 0 {
		t.Fatal("legacy bearer was persisted in audit text")
	}
	assertSQLiteIntakeDirectoryEmpty(t, filepath.Join(stack.intakeRoot, intake.TempDirectoryName))
	assertSQLiteIntakeDirectoryEmpty(t, filepath.Join(stack.intakeRoot, intake.StagedDirectoryName))
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() after legacy bearer cutoff = %v", err)
	}
}

func TestSQLiteHTTPArbitraryContentCreatesResource(t *testing.T) {
	afterSniff := append(bytes.Repeat([]byte("a"), 600), []byte("<script>alert(1)</script>")...)
	splitPrefix := bytes.Repeat([]byte("b"), 700)
	splitFirst := append(append([]byte(nil), splitPrefix...), []byte("java")...)
	splitSecond := []byte("script:alert(1)")
	splitMarker := append(append([]byte(nil), splitFirst...), splitSecond...)
	safePrefix := append([]byte("ordinary passive text header\n"), bytes.Repeat([]byte("c"), 2048)...)
	safeThenActive := append(safePrefix, []byte("console.log('active')")...)

	tests := []struct {
		name     string
		filename string
		payload  []byte
		body     func() io.Reader
	}{
		{
			name: "marker after sniff window", filename: "after-sniff.txt", payload: afterSniff,
			body: func() io.Reader { return bytes.NewReader(afterSniff) },
		},
		{
			name: "marker across chunks", filename: "across-chunks.txt", payload: splitMarker,
			body: func() io.Reader {
				return &segmentedReader{segments: [][]byte{append([]byte(nil), splitFirst...), append([]byte(nil), splitSecond...)}}
			},
		},
		{
			name: "active marker after safe prefix", filename: "safe-prefix.txt", payload: safeThenActive,
			body: func() io.Reader { return bytes.NewReader(safeThenActive) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stack := newSQLiteIntegrationStack(t)
			bootstrapSQLiteIntegration(t, stack)
			session := loginSQLiteIntegration(t, stack)

			upload := integrationRequest(http.MethodPost, "/intakes", test.body())
			upload.ContentLength = int64(len(test.payload))
			upload.Header.Set("Content-Length", strconv.Itoa(len(test.payload)))
			upload.Header.Set("Content-Type", "text/plain")
			upload.Header.Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, test.filename))
			addIntegrationBrowserHeaders(upload)
			upload.AddCookie(&session.cookie)
			upload.Header.Set("X-CSRF-Token", session.csrf)
			addIntegrationCSRFCookie(upload, session.csrf)
			result := serve(stack.handler, upload)
			requireIntegrationStatus(t, test.name, result, http.StatusCreated)
			var response integrationUpload
			decodeIntegrationResponse(t, result, &response)
			if response.ResourceID <= 0 || response.OriginalFilename != test.filename || response.Size != int64(len(test.payload)) || strings.Contains(result.Body.String(), "storage_key") {
				t.Fatalf("arbitrary upload response = %#v body=%s", response, result.Body.String())
			}

			var resourceCount int64
			if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m2_resources WHERE id = ? AND status = 'active'`, response.ResourceID).Scan(&resourceCount); err != nil || resourceCount != 1 {
				t.Fatalf("resource count = %d, %v", resourceCount, err)
			}
			if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain() after arbitrary upload = %v", err)
			}
		})
	}
}

func assertSQLiteIntakeDirectoryEmpty(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatalf("read intake directory %s: %v", filepath.Base(path), err)
	}
	if len(entries) != 0 {
		names := make([]string, len(entries))
		for index := range entries {
			names[index] = entries[index].Name()
		}
		t.Fatalf("intake directory %s is not empty: %v", filepath.Base(path), names)
	}
}

func verifyPreIntakeRejectionAudit(t *testing.T, stack sqliteIntegrationStack, session integrationBrowserSession) {
	t.Helper()
	rejected := integrationRequest(http.MethodPost, "/intakes", strings.NewReader("plain text"))
	rejected.ContentLength = -1
	rejected.Header.Set("Content-Type", "text/plain")
	rejected.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	addIntegrationBrowserHeaders(rejected)
	rejected.AddCookie(&session.cookie)
	rejected.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(rejected, session.csrf)
	requireIntegrationStatus(t, "pre-intake rejection", serve(stack.handler, rejected), http.StatusLengthRequired)

	var count int64
	var method, source string
	if err := stack.db.QueryRow(`SELECT COUNT(*), MIN(auth_method), MIN(source_channel) FROM m1_audit_events WHERE action = 'upload.rejected' AND result = 'denied' AND reason = 'expected_size_required'`).Scan(&count, &method, &source); err != nil {
		t.Fatalf("read pre-intake rejection audit: %v", err)
	}
	if count != 1 || method != string(authn.AuthMethodSession) || source != string(authn.SourceWeb) {
		t.Fatalf("pre-intake rejection audit count=%d method=%q source=%q", count, method, source)
	}
}

func TestSQLiteHTTPAuditAppendFailureRollsBack(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	session := loginSQLiteIntegration(t, stack)

	var headBefore, eventsBefore int64
	if err := stack.db.QueryRow(`SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&headBefore); err != nil {
		t.Fatalf("read audit head before forced failure: %v", err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&eventsBefore); err != nil {
		t.Fatalf("count audit events before forced failure: %v", err)
	}
	if _, err := stack.db.Exec(`CREATE TRIGGER reject_http_token_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'credential_v2.create' BEGIN SELECT RAISE(ABORT, 'forced audit rejection'); END`); err != nil {
		t.Fatalf("create audit rejection trigger: %v", err)
	}
	triggerPresent := true
	t.Cleanup(func() {
		if triggerPresent {
			_, _ = stack.db.Exec(`DROP TRIGGER reject_http_token_audit`)
		}
	})

	create := integrationJSONRequest(t, http.MethodPost, "/api/v1/tokens", struct {
		Name      string             `json:"name"`
		Scopes    []authn.TokenScope `json:"scopes"`
		ExpiresAt time.Time          `json:"expires_at"`
	}{Name: "must-roll-back", Scopes: []authn.TokenScope{authn.TokenScopeUploadFile}, ExpiresAt: sqliteIntegrationTokenExpiry()})
	addIntegrationBrowserHeaders(create)
	create.AddCookie(&session.cookie)
	create.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(create, session.csrf)
	failure := serve(stack.handler, create)
	requireIntegrationStatus(t, "forced audit failure", failure, http.StatusInternalServerError)
	var failureBody errorEnvelope
	decodeIntegrationResponse(t, failure, &failureBody)
	if failureBody.Error.Code != "internal_error" {
		t.Fatalf("forced audit failure code = %q, want internal_error", failureBody.Error.Code)
	}

	var tokenCount, tokenAuditCount, headAfter, eventsAfter int64
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m3_api_tokens`).Scan(&tokenCount); err != nil {
		t.Fatalf("count API tokens after rollback: %v", err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'credential_v2.create'`).Scan(&tokenAuditCount); err != nil {
		t.Fatalf("count token audits after rollback: %v", err)
	}
	if err := stack.db.QueryRow(`SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&headAfter); err != nil {
		t.Fatalf("read audit head after rollback: %v", err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&eventsAfter); err != nil {
		t.Fatalf("count audit events after rollback: %v", err)
	}
	if tokenCount != 0 || tokenAuditCount != 0 || headAfter != headBefore || eventsAfter != eventsBefore {
		t.Fatalf("audit failure rollback state: tokens=%d token_audits=%d head_delta=%d event_delta=%d", tokenCount, tokenAuditCount, headAfter-headBefore, eventsAfter-eventsBefore)
	}
	if verifiedHead, err := stack.manager.VerifyAuditChain(context.Background()); err != nil || verifiedHead != headBefore {
		t.Fatalf("VerifyAuditChain() after rollback = %d, %v", verifiedHead, err)
	}

	if _, err := stack.db.Exec(`DROP TRIGGER reject_http_token_audit`); err != nil {
		t.Fatalf("drop audit rejection trigger: %v", err)
	}
	triggerPresent = false
	createSQLiteIntegrationToken(t, stack, session)
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m3_api_tokens`).Scan(&tokenCount); err != nil || tokenCount != 1 {
		t.Fatalf("API token count after removing failure trigger = %d, %v", tokenCount, err)
	}
}

func TestSQLiteDirectDualCookiesAndSessionsAreSchemeBound(t *testing.T) {
	const httpOrigin = "http://app.example"
	stack := newSQLiteIntegrationStackWithTransport(t, true, false)
	bootstrapSQLiteIntegration(t, stack)

	httpBegin := integrationRequestForOrigin(http.MethodPost, "/auth/login/begin", nil, httpOrigin)
	httpBegin.Header.Set("Origin", httpOrigin)
	httpBeginResult := serve(stack.handler, httpBegin)
	requireIntegrationStatus(t, "HTTP begin login", httpBeginResult, http.StatusCreated)
	if httpBeginResult.Header().Get("X-GFP-Insecure-Transport") != "true" || httpBeginResult.Header().Get("Strict-Transport-Security") != "" {
		t.Fatalf("HTTP begin transport headers = %v", httpBeginResult.Header())
	}
	httpPreAuth, httpPreAuthCSRF, httpPreAuthToken := integrationCookiesForScheme(t, httpBeginResult, false)

	crossSchemeLogin := integrationJSONRequestForOrigin(t, http.MethodPost, "/auth/login", struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{Username: sqliteIntegrationUser, Password: sqliteIntegrationPassword}, sqliteIntegrationOrigin)
	addIntegrationBrowserHeadersForOrigin(crossSchemeLogin, sqliteIntegrationOrigin)
	crossSchemeLogin.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: httpPreAuth.Value})
	crossSchemeLogin.AddCookie(&http.Cookie{Name: csrfCookieName, Value: httpPreAuthCSRF.Value})
	crossSchemeLogin.Header.Set("X-CSRF-Token", httpPreAuthToken)
	requireIntegrationStatus(t, "HTTP preauth rebound to HTTPS names", serve(stack.handler, crossSchemeLogin), http.StatusForbidden)

	httpLogin := integrationJSONRequestForOrigin(t, http.MethodPost, "/auth/login", struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{Username: sqliteIntegrationUser, Password: sqliteIntegrationPassword}, httpOrigin)
	httpLogin.Header.Set("Origin", httpOrigin)
	httpLogin.AddCookie(&httpPreAuth)
	httpLogin.AddCookie(&httpPreAuthCSRF)
	httpLogin.Header.Set("X-CSRF-Token", httpPreAuthToken)
	httpLoginResult := serve(stack.handler, httpLogin)
	requireIntegrationStatus(t, "HTTP password login", httpLoginResult, http.StatusOK)
	httpSession, httpSessionCSRF, _ := integrationCookiesForScheme(t, httpLoginResult, false)

	ignoredOnHTTPS := integrationRequest(http.MethodGet, "/auth/session", nil)
	ignoredOnHTTPS.AddCookie(&httpSession)
	ignoredOnHTTPS.AddCookie(&httpSessionCSRF)
	requireIntegrationStatus(t, "HTTP cookie name on HTTPS", serve(stack.handler, ignoredOnHTTPS), http.StatusUnauthorized)
	httpStatus := integrationRequestForOrigin(http.MethodGet, "/auth/session", nil, httpOrigin)
	httpStatus.AddCookie(&httpSession)
	httpStatus.AddCookie(&httpSessionCSRF)
	requireIntegrationStatus(t, "HTTP session works on HTTP", serve(stack.handler, httpStatus), http.StatusOK)
	reboundOnHTTPS := integrationRequest(http.MethodGet, "/auth/session", nil)
	reboundOnHTTPS.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: httpSession.Value})
	reboundOnHTTPS.AddCookie(&http.Cookie{Name: csrfCookieName, Value: httpSessionCSRF.Value})
	requireIntegrationStatus(t, "HTTP session rebound to HTTPS name", serve(stack.handler, reboundOnHTTPS), http.StatusUnauthorized)

	httpsSession := loginSQLiteIntegration(t, stack)
	ignoredOnHTTP := integrationRequestForOrigin(http.MethodGet, "/auth/session", nil, httpOrigin)
	ignoredOnHTTP.AddCookie(&httpsSession.cookie)
	ignoredOnHTTP.AddCookie(&http.Cookie{Name: csrfCookieName, Value: httpsSession.csrf})
	requireIntegrationStatus(t, "HTTPS cookie name on HTTP", serve(stack.handler, ignoredOnHTTP), http.StatusUnauthorized)
	httpsStatus := integrationRequest(http.MethodGet, "/auth/session", nil)
	httpsStatus.AddCookie(&httpsSession.cookie)
	httpsStatus.AddCookie(&http.Cookie{Name: csrfCookieName, Value: httpsSession.csrf})
	requireIntegrationStatus(t, "HTTPS session works on HTTPS", serve(stack.handler, httpsStatus), http.StatusOK)
	reboundOnHTTP := integrationRequestForOrigin(http.MethodGet, "/auth/session", nil, httpOrigin)
	reboundOnHTTP.AddCookie(&http.Cookie{Name: authn.InsecureHTTPSessionCookieName, Value: httpsSession.cookie.Value})
	reboundOnHTTP.AddCookie(&http.Cookie{Name: insecureCSRFCookieName, Value: httpsSession.csrf})
	requireIntegrationStatus(t, "HTTPS session rebound to HTTP name", serve(stack.handler, reboundOnHTTP), http.StatusUnauthorized)
}

func newSQLiteIntegrationStack(t *testing.T) sqliteIntegrationStack {
	return newSQLiteIntegrationStackWithTransport(t, false, true)
}

func newSQLiteIntegrationStackWithTransport(t *testing.T, httpAccessFull, hstsEnabled bool) sqliteIntegrationStack {
	return newSQLiteIntegrationStackForHost(t, httpAccessFull, hstsEnabled, "app.example", func() time.Time {
		return time.Date(2026, 7, 26, 12, 0, 0, 123456000, time.UTC)
	})
}

func newSQLiteIntegrationStackForHost(t *testing.T, httpAccessFull, hstsEnabled bool, host string, clock func() time.Time) sqliteIntegrationStack {
	t.Helper()
	name := strings.NewReplacer("/", "-", " ", "-").Replace(t.Name())
	dsn := fmt.Sprintf("file:secureapp-%s?mode=memory&cache=shared&_foreign_keys=on&_busy_timeout=10000", name)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	t.Cleanup(func() { _ = db.Close() })
	if err := migrate.Apply(context.Background(), db, migrate.SQLite); err != nil {
		t.Fatalf("migrate.Apply() error = %v", err)
	}
	if _, err := db.Exec(`UPDATE schema_migrations SET applied_at = ? WHERE version = 12`, clock().UnixMicro()); err != nil {
		t.Fatalf("align v12 migration cutover with test clock: %v", err)
	}

	hasher, err := password.New(password.Options{})
	if err != nil {
		t.Fatalf("password.New() error = %v", err)
	}
	keys := authn.KeySet{
		Sessions: authn.HMACKey{ID: "secureapp-session-test", Material: bytes.Repeat([]byte{0x11}, 32)},
		Tokens:   authn.HMACKey{ID: "secureapp-token-test", Material: bytes.Repeat([]byte{0x22}, 32)},
		Audit:    authn.HMACKey{ID: "secureapp-audit-test", Material: bytes.Repeat([]byte{0x33}, 32)},
		CSRF:     authn.HMACKey{ID: "secureapp-csrf-test", Material: bytes.Repeat([]byte{0x44}, 32)},
	}
	bootstrapSecret := bytes.Repeat([]byte{0x55}, 32)
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: clock,
		Random: rand.New(rand.NewSource(101)), PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: bytes.Repeat([]byte{0x66}, 32), BootstrapSecret: bootstrapSecret,
	})
	if err != nil {
		t.Fatalf("authn.New() error = %v", err)
	}
	foreignManager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: clock,
		Random: rand.New(rand.NewSource(102)), PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: bytes.Repeat([]byte{0x66}, 32), BootstrapSecret: bootstrapSecret,
	})
	if err != nil {
		t.Fatalf("second authn.New() error = %v", err)
	}

	root := filepath.Join(t.TempDir(), "intake")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatalf("Mkdir(private root): %v", err)
	}
	capacity := sqliteIntegrationCapacity(t, root)
	intakeService, err := intake.New(
		root,
		manager.IntakeStore(),
		capacity,
		manager.IntakeAudit(),
		rand.New(rand.NewSource(202)),
		intake.Options{MaxFileSize: sqliteIntegrationMaxFile},
	)
	if err != nil {
		t.Fatalf("intake.New() error = %v", err)
	}
	t.Cleanup(func() { _ = intakeService.Close() })
	policy, err := httpsecurity.NewHostPolicy(httpsecurity.HostPolicyAllowlist, []string{host})
	if err != nil {
		t.Fatalf("NewHostPolicy() error = %v", err)
	}
	proxy, err := httpsecurity.NewTrustedProxyEvaluator(nil)
	if err != nil {
		t.Fatalf("NewTrustedProxyEvaluator() error = %v", err)
	}
	handler, err := New(Options{
		Auth: manager, Intake: intakeService, HostPolicy: policy,
		TrustedProxyEvaluator: proxy, RequestIDRandom: rand.New(rand.NewSource(303)),
		MaxUploadBytes: sqliteIntegrationMaxFile, Clock: clock, HTTPAccessFull: httpAccessFull, HSTSEnabled: hstsEnabled,
		Ready: intakeService.CheckReady,
	})
	if err != nil {
		t.Fatalf("secureapp.New() error = %v", err)
	}
	return sqliteIntegrationStack{
		db: db, manager: manager, foreignManager: foreignManager, handler: handler, intakeRoot: root, intakeService: intakeService,
		bootstrapSecret: append([]byte(nil), bootstrapSecret...),
	}
}

func sqliteIntegrationCapacity(t *testing.T, root string) intake.CapacityChecker {
	t.Helper()
	probeDir := filepath.Join(filepath.Dir(root), filepath.Base(root)+"-capacity-probe")
	if err := os.Mkdir(probeDir, 0700); err != nil {
		t.Fatalf("create sibling capacity probe: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(probeDir) })
	realChecker := intake.FilesystemCapacityChecker{}
	snapshot, err := realChecker.Capacity(context.Background(), root, probeDir)
	// Leave enough byte and inode headroom that normal test-environment
	// activity cannot move a barely passing real snapshot below a watermark.
	if err == nil && sqliteIntegrationCapacityAllows(snapshot, uint64(sqliteIntegrationMaxFile)+(64<<20), 128) {
		return realChecker
	}
	return intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30}, nil
	})
}

func sqliteIntegrationCapacityAllows(capacity intake.Capacity, projectedBytes, projectedFiles uint64) bool {
	if capacity.TotalBytes == 0 || capacity.AvailableBytes > capacity.TotalBytes || projectedBytes > capacity.AvailableBytes {
		return false
	}
	minimumFree := sqliteIntegrationCeilFraction(capacity.TotalBytes, 10)
	if minimumFree < intake.MinimumFreeBytes {
		minimumFree = intake.MinimumFreeBytes
	}
	if capacity.AvailableBytes-projectedBytes < minimumFree {
		return false
	}
	tempLimit := sqliteIntegrationCeilFraction(capacity.TotalBytes, 10)
	if capacity.TempBytes >= tempLimit || projectedBytes >= tempLimit-capacity.TempBytes {
		return false
	}
	if capacity.InodesAvailable {
		if capacity.TotalInodes == 0 || capacity.AvailableInodes > capacity.TotalInodes || projectedFiles > capacity.AvailableInodes {
			return false
		}
		if capacity.AvailableInodes-projectedFiles < sqliteIntegrationCeilFraction(capacity.TotalInodes, 20) {
			return false
		}
	}
	return true
}

func sqliteIntegrationCeilFraction(value, divisor uint64) uint64 {
	result := value / divisor
	if value%divisor != 0 {
		result++
	}
	return result
}

func bootstrapSQLiteIntegration(t *testing.T, stack sqliteIntegrationStack) {
	t.Helper()
	status := serve(stack.handler, integrationRequest(http.MethodGet, "/setup/status", nil))
	requireIntegrationStatus(t, "preinstall setup status", status, http.StatusOK)
	if status.Body.String() != "{\"installed\":false,\"setup_available\":true}\n" {
		t.Fatalf("preinstall setup status = %q", status.Body.String())
	}
	encodedSecret := base64.RawURLEncoding.EncodeToString(stack.bootstrapSecret)
	if len(encodedSecret) != 43 || strings.Contains(encodedSecret, "=") {
		t.Fatal("bootstrap fixture did not produce canonical unpadded base64url")
	}
	wrong := integrationJSONRequest(t, http.MethodPost, "/bootstrap", struct {
		Username        string `json:"username"`
		Password        string `json:"password"`
		BootstrapSecret string `json:"bootstrap_secret"`
	}{Username: sqliteIntegrationUser, Password: sqliteIntegrationPassword, BootstrapSecret: base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x56}, 32))})
	addIntegrationBrowserHeaders(wrong)
	requireIntegrationStatus(t, "wrong network bootstrap token", serve(stack.handler, wrong), http.StatusForbidden)
	bootstrap := integrationJSONRequest(t, http.MethodPost, "/bootstrap", struct {
		Username        string `json:"username"`
		Password        string `json:"password"`
		BootstrapSecret string `json:"bootstrap_secret"`
	}{Username: sqliteIntegrationUser, Password: sqliteIntegrationPassword, BootstrapSecret: encodedSecret})
	addIntegrationBrowserHeaders(bootstrap)
	result := serve(stack.handler, bootstrap)
	requireIntegrationStatus(t, "network bootstrap", result, http.StatusCreated)
	var response struct {
		User struct {
			Username string `json:"username"`
			Role     string `json:"role"`
		} `json:"user"`
	}
	decodeIntegrationResponse(t, result, &response)
	if response.User.Username != sqliteIntegrationUser || response.User.Role != "admin" {
		t.Fatalf("network bootstrap user = %q role = %q", response.User.Username, response.User.Role)
	}
	status = serve(stack.handler, integrationRequest(http.MethodGet, "/setup/status", nil))
	requireIntegrationStatus(t, "installed setup status", status, http.StatusOK)
	if status.Body.String() != "{\"installed\":true,\"setup_available\":false}\n" {
		t.Fatalf("installed setup status = %q", status.Body.String())
	}
	repeated := integrationJSONRequest(t, http.MethodPost, "/bootstrap", struct {
		Username        string `json:"username"`
		Password        string `json:"password"`
		BootstrapSecret string `json:"bootstrap_secret"`
	}{Username: "second-admin", Password: sqliteIntegrationPassword, BootstrapSecret: encodedSecret})
	addIntegrationBrowserHeaders(repeated)
	requireIntegrationStatus(t, "repeated network bootstrap token", serve(stack.handler, repeated), http.StatusConflict)
}

func loginSQLiteIntegration(t *testing.T, stack sqliteIntegrationStack) integrationBrowserSession {
	return loginSQLiteIntegrationAs(t, stack, sqliteIntegrationUser, sqliteIntegrationPassword, authn.RoleAdmin)
}

func loginSQLiteIntegrationAs(t *testing.T, stack sqliteIntegrationStack, username, password, role string) integrationBrowserSession {
	t.Helper()
	begin := integrationRequest(http.MethodPost, "/auth/login/begin", nil)
	addIntegrationBrowserHeaders(begin)
	beginResult := serve(stack.handler, begin)
	requireIntegrationStatus(t, "begin login", beginResult, http.StatusCreated)
	preAuthCookie := integrationSessionCookie(t, beginResult)
	var beginResponse struct {
		CSRFToken string    `json:"csrf_token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	decodeIntegrationResponse(t, beginResult, &beginResponse)
	assertIntegrationCSRF(t, beginResponse.CSRFToken)
	if beginResponse.ExpiresAt.IsZero() {
		t.Fatal("begin login omitted expiration")
	}

	login := integrationJSONRequest(t, http.MethodPost, "/auth/login", struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{Username: username, Password: password})
	addIntegrationBrowserHeaders(login)
	login.AddCookie(&preAuthCookie)
	login.Header.Set("X-CSRF-Token", beginResponse.CSRFToken)
	addIntegrationCSRFCookie(login, beginResponse.CSRFToken)
	loginResult := serve(stack.handler, login)
	requireIntegrationStatus(t, "password login", loginResult, http.StatusOK)
	sessionCookie := integrationSessionCookie(t, loginResult)
	var loginResponse struct {
		User struct {
			Username string `json:"username"`
			Role     string `json:"role"`
		} `json:"user"`
		CSRFToken string `json:"csrf_token"`
	}
	decodeIntegrationResponse(t, loginResult, &loginResponse)
	assertIntegrationCSRF(t, loginResponse.CSRFToken)
	if loginResponse.User.Username != username || loginResponse.User.Role != role {
		t.Fatalf("login user = %q role = %q", loginResponse.User.Username, loginResponse.User.Role)
	}
	if sessionCookie.Value == preAuthCookie.Value || loginResponse.CSRFToken == beginResponse.CSRFToken {
		t.Fatal("login did not rotate both the session cookie and CSRF token")
	}
	return integrationBrowserSession{
		preAuthCookie: preAuthCookie, preAuthCSRF: beginResponse.CSRFToken,
		cookie: sessionCookie, csrf: loginResponse.CSRFToken,
	}
}

func verifySQLiteResourceShareLifecycle(t *testing.T, stack sqliteIntegrationStack, owner integrationBrowserSession, upload integrationUpload, payload []byte) {
	t.Helper()
	list := integrationRequest(http.MethodGet, "/resources?limit=20", nil)
	list.AddCookie(&owner.cookie)
	listResult := serve(stack.handler, list)
	requireIntegrationStatus(t, "resource list", listResult, http.StatusOK)
	listBody := listResult.Body.String()
	if strings.Contains(listBody, "storage_key") || strings.Contains(listBody, "artifact_id") || strings.Contains(listBody, "artifact_identity") {
		t.Fatal("resource list exposed an internal storage descriptor")
	}
	var page struct {
		Resources []authn.Resource `json:"resources"`
		HasMore   bool             `json:"has_more"`
	}
	if err := json.Unmarshal([]byte(listBody), &page); err != nil || len(page.Resources) != 1 || page.Resources[0].ID != upload.ResourceID || page.HasMore {
		t.Fatalf("resource page = %#v, %v", page, err)
	}

	nonowner := createAndLoginSQLiteIntegrationUser(t, stack, owner)
	concealed := integrationRequest(http.MethodGet, fmt.Sprintf("/resources/%d", upload.ResourceID), nil)
	concealed.AddCookie(&nonowner.cookie)
	concealedResult := serve(stack.handler, concealed)
	requireIntegrationStatus(t, "nonowner resource concealment", concealedResult, http.StatusNotFound)

	download := integrationRequest(http.MethodGet, fmt.Sprintf("/resources/%d/download", upload.ResourceID), nil)
	download.AddCookie(&owner.cookie)
	downloadResult := serve(stack.handler, download)
	requireIntegrationStatus(t, "owner resource download", downloadResult, http.StatusOK)
	assertIntegrationDownload(t, downloadResult, upload.OriginalFilename, payload)

	legacyToken := "gfs_v1_" + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x77}, 32))
	legacyList := integrationRequest(http.MethodGet, fmt.Sprintf("/resources/%d/shares?limit=20", upload.ResourceID), nil)
	legacyList.AddCookie(&owner.cookie)
	requireIntegrationStatus(t, "legacy Share list cutoff", serve(stack.handler, legacyList), http.StatusNotFound)

	create := integrationJSONRequest(t, http.MethodPost, fmt.Sprintf("/resources/%d/shares", upload.ResourceID), struct{}{})
	addIntegrationBrowserHeaders(create)
	create.AddCookie(&owner.cookie)
	create.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(create, owner.csrf)
	requireIntegrationStatus(t, "legacy Share creation cutoff", serve(stack.handler, create), http.StatusNotFound)

	revoke := integrationRequest(http.MethodDelete, "/shares/1", nil)
	addIntegrationBrowserHeaders(revoke)
	revoke.AddCookie(&owner.cookie)
	revoke.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(revoke, owner.csrf)
	requireIntegrationStatus(t, "legacy Share revoke cutoff", serve(stack.handler, revoke), http.StatusNotFound)

	legacy := integrationRequest(http.MethodGet, "/s/"+legacyToken, nil)
	requireIntegrationStatus(t, "legacy Share bearer cutoff", serve(stack.handler, legacy), http.StatusNotFound)

	remove := integrationRequest(http.MethodDelete, fmt.Sprintf("/api/v1/resources/%d", upload.ResourceID), nil)
	addIntegrationBrowserHeaders(remove)
	remove.AddCookie(&owner.cookie)
	remove.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(remove, owner.csrf)
	requireIntegrationStatus(t, "resource delete", serve(stack.handler, remove), http.StatusNoContent)
	deleted := integrationRequest(http.MethodGet, fmt.Sprintf("/resources/%d", upload.ResourceID), nil)
	deleted.AddCookie(&owner.cookie)
	requireIntegrationStatus(t, "deleted resource", serve(stack.handler, deleted), http.StatusNotFound)
}

func verifySQLiteShareV2HTTPLifecycle(t *testing.T, stack sqliteIntegrationStack, owner integrationBrowserSession, upload integrationUpload, payload []byte) {
	t.Helper()
	maximum := int64(1)
	create := integrationJSONRequest(t, http.MethodPost, "/api/v1/shares", struct {
		TargetType   string    `json:"target_type"`
		TargetID     int64     `json:"target_id"`
		ExpiresAt    time.Time `json:"expires_at"`
		MaxDownloads *int64    `json:"max_downloads"`
	}{TargetType: authn.ShareV2TargetResource, TargetID: upload.ResourceID, ExpiresAt: time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC), MaxDownloads: &maximum})
	addIntegrationBrowserHeaders(create)
	create.AddCookie(&owner.cookie)
	create.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(create, owner.csrf)
	created := serve(stack.handler, create)
	requireIntegrationStatus(t, "Share v2 create", created, http.StatusCreated)
	var createdResponse struct {
		Share       authn.ShareV2Management `json:"share"`
		DetailURL   string                  `json:"detail_url"`
		DownloadURL *string                 `json:"download_url"`
	}
	decodeIntegrationResponse(t, created, &createdResponse)
	if createdResponse.Share.ID <= 0 || createdResponse.Share.TargetID != upload.ResourceID || createdResponse.Share.MaxDownloads == nil || *createdResponse.Share.MaxDownloads != maximum ||
		!strings.HasPrefix(createdResponse.DetailURL, sqliteIntegrationOrigin+"/s/gfs_v2_") || createdResponse.DownloadURL == nil || *createdResponse.DownloadURL != createdResponse.DetailURL+"/download" {
		t.Fatalf("Share v2 create response = %#v", createdResponse)
	}
	token := strings.TrimPrefix(createdResponse.DetailURL, sqliteIntegrationOrigin+"/s/")
	if !p4ValidShareToken(token) {
		t.Fatal("Share v2 create response did not contain a canonical token")
	}

	list := integrationRequest(http.MethodGet, "/api/v1/shares?limit=20", nil)
	list.AddCookie(&owner.cookie)
	listed := serve(stack.handler, list)
	requireIntegrationStatus(t, "Share v2 list", listed, http.StatusOK)
	if !strings.Contains(listed.Body.String(), `"id":`+strconv.FormatInt(createdResponse.Share.ID, 10)) || strings.Contains(listed.Body.String(), token) || strings.Contains(listed.Body.String(), "detail_url") {
		t.Fatalf("Share v2 list response = %s", listed.Body.String())
	}

	metadataBefore := serve(stack.handler, integrationRequest(http.MethodGet, "/s/"+token+"/metadata", nil))
	requireIntegrationStatus(t, "Share v2 metadata before page", metadataBefore, http.StatusOK)
	var metadataResponse struct {
		Share authn.ShareV2Metadata `json:"share"`
	}
	decodeIntegrationResponse(t, metadataBefore, &metadataResponse)
	if metadataResponse.Share.PageViews != 0 || metadataResponse.Share.DownloadURL == nil || *metadataResponse.Share.DownloadURL != createdResponse.DetailURL+"/download" {
		t.Fatalf("Share v2 metadata before page = %#v", metadataResponse.Share)
	}
	assertP4PrivateHeaders(t, metadataBefore.Header())

	head := serve(stack.handler, integrationRequest(http.MethodHead, "/s/"+token+"/download", nil))
	requireIntegrationStatus(t, "Share v2 HEAD", head, http.StatusOK)
	if head.Body.Len() != 0 {
		t.Fatalf("Share v2 HEAD body = %q", head.Body.String())
	}
	assertIntegrationDownloadHeaders(t, head, upload.OriginalFilename, len(payload))
	var attempts, reserved, consumed, downloads int64
	if err := stack.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m6_transfer_attempts WHERE share_id = ?), p.reserved_downloads, p.consumed_downloads, c.download_count FROM m6_share_download_policies p JOIN m6_share_counters c ON c.share_id = p.share_id WHERE p.share_id = ?`, createdResponse.Share.ID, createdResponse.Share.ID).Scan(&attempts, &reserved, &consumed, &downloads); err != nil || attempts != 0 || reserved != 0 || consumed != 0 || downloads != 0 {
		t.Fatalf("Share v2 ledger after HEAD = attempts:%d reserved:%d consumed:%d downloads:%d err=%v", attempts, reserved, consumed, downloads, err)
	}

	thumbnail := serve(stack.handler, integrationRequest(http.MethodGet, "/s/"+token+"/thumbnail", nil))
	requireIntegrationStatus(t, "Share v2 thumbnail without derivative", thumbnail, http.StatusNotFound)
	assertP4PrivateHeaders(t, thumbnail.Header())

	download := serve(stack.handler, integrationRequest(http.MethodGet, "/s/"+token+"/download", nil))
	requireIntegrationStatus(t, "Share v2 download", download, http.StatusOK)
	assertIntegrationDownload(t, download, upload.OriginalFilename, payload)
	var attemptState string
	if err := stack.db.QueryRow(`SELECT p.reserved_downloads, p.consumed_downloads, c.download_count, a.state FROM m6_share_download_policies p JOIN m6_share_counters c ON c.share_id = p.share_id JOIN m6_transfer_attempts a ON a.share_id = p.share_id WHERE p.share_id = ?`, createdResponse.Share.ID).Scan(&reserved, &consumed, &downloads, &attemptState); err != nil || reserved != 0 || consumed != 1 || downloads != 1 || attemptState != authn.ShareV2TransferCompleted {
		t.Fatalf("Share v2 ledger after GET = reserved:%d consumed:%d downloads:%d state:%q err=%v", reserved, consumed, downloads, attemptState, err)
	}
	exhausted := serve(stack.handler, integrationRequest(http.MethodGet, "/s/"+token+"/download", nil))
	requireIntegrationStatus(t, "Share v2 exhausted download", exhausted, http.StatusNotFound)
	assertP4PrivateHeaders(t, exhausted.Header())

	page := integrationRequest(http.MethodGet, "/s/"+token, nil)
	page.Header.Set("Authorization", "Bearer ignored")
	page.AddCookie(&owner.cookie)
	pageResult := serve(stack.handler, page)
	requireIntegrationStatus(t, "Share v2 page", pageResult, http.StatusOK)
	assertP4PrivateHeaders(t, pageResult.Header())
	if pageResult.Header().Get("Content-Security-Policy") != p4PageCSP {
		t.Fatalf("Share v2 page CSP = %q", pageResult.Header().Get("Content-Security-Policy"))
	}

	metadataAfter := serve(stack.handler, integrationRequest(http.MethodGet, "/s/"+token+"/metadata", nil))
	requireIntegrationStatus(t, "Share v2 metadata after page", metadataAfter, http.StatusOK)
	decodeIntegrationResponse(t, metadataAfter, &metadataResponse)
	if metadataResponse.Share.PageViews != 1 || metadataResponse.Share.ConsumedDownloads != 1 || metadataResponse.Share.RemainingDownloads == nil || *metadataResponse.Share.RemainingDownloads != 0 {
		t.Fatalf("Share v2 metadata after download = %#v", metadataResponse.Share)
	}
	var events, views int64
	if err := stack.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m6_share_access_events WHERE share_id = ? AND kind = 'page_view'), page_view_count FROM m6_share_counters WHERE share_id = ?`, createdResponse.Share.ID, createdResponse.Share.ID).Scan(&events, &views); err != nil || events != 1 || views != 1 {
		t.Fatalf("Share v2 durable page views events=%d views=%d err=%v", events, views, err)
	}

	invalid := serve(stack.handler, integrationRequest(http.MethodGet, "/s/gfs_v2_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA/metadata", nil))
	requireIntegrationStatus(t, "unknown Share v2 token", invalid, http.StatusNotFound)
	assertP4PrivateHeaders(t, invalid.Header())

	revoke := integrationRequest(http.MethodDelete, "/api/v1/shares/"+strconv.FormatInt(createdResponse.Share.ID, 10), nil)
	addIntegrationBrowserHeaders(revoke)
	revoke.AddCookie(&owner.cookie)
	revoke.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(revoke, owner.csrf)
	revoked := serve(stack.handler, revoke)
	requireIntegrationStatus(t, "Share v2 revoke", revoked, http.StatusOK)
	if revoked.Body.String() != `{"revoked_share_id":`+strconv.FormatInt(createdResponse.Share.ID, 10)+"}\n" {
		t.Fatalf("Share v2 revoke response = %s", revoked.Body.String())
	}
	for _, path := range []string{"/s/" + token, "/s/" + token + "/metadata"} {
		result := serve(stack.handler, integrationRequest(http.MethodGet, path, nil))
		requireIntegrationStatus(t, "revoked Share v2 route", result, http.StatusNotFound)
		assertP4PrivateHeaders(t, result.Header())
	}
	if err := stack.db.QueryRow(`SELECT page_view_count FROM m6_share_counters WHERE share_id = ?`, createdResponse.Share.ID).Scan(&views); err != nil || views != 1 {
		t.Fatalf("Share v2 revoked page-view count = %d, %v", views, err)
	}
}

func createAndLoginSQLiteIntegrationUser(t *testing.T, stack sqliteIntegrationStack, admin integrationBrowserSession) integrationBrowserSession {
	t.Helper()
	const username = "resource-reader"
	const passwordValue = "correct resource reader password"
	create := integrationJSONRequest(t, http.MethodPost, "/users", struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{Username: username, Password: passwordValue})
	addIntegrationBrowserHeaders(create)
	create.AddCookie(&admin.cookie)
	create.Header.Set("X-CSRF-Token", admin.csrf)
	addIntegrationCSRFCookie(create, admin.csrf)
	requireIntegrationStatus(t, "create nonowner user", serve(stack.handler, create), http.StatusCreated)
	return loginSQLiteIntegrationAs(t, stack, username, passwordValue, authn.RoleUser)
}

func assertIntegrationDownload(t *testing.T, result *httptest.ResponseRecorder, filename string, payload []byte) {
	t.Helper()
	assertIntegrationDownloadHeaders(t, result, filename, len(payload))
	if !bytes.Equal(result.Body.Bytes(), payload) {
		t.Fatalf("download body/headers invalid: body_match=%v headers=%v", bytes.Equal(result.Body.Bytes(), payload), result.Header())
	}
}

func assertIntegrationDownloadHeaders(t *testing.T, result *httptest.ResponseRecorder, filename string, size int) {
	t.Helper()
	if result.Header().Get("Content-Type") != "application/octet-stream" || result.Header().Get("Content-Length") != strconv.Itoa(size) || result.Header().Get("Cache-Control") != "no-store" || result.Header().Get("X-Content-Type-Options") != "nosniff" || result.Header().Get("Referrer-Policy") != "no-referrer" || result.Header().Get("Content-Security-Policy") != httpsecurity.ContentSecurityPolicy {
		t.Fatalf("download headers invalid: %v", result.Header())
	}
	disposition, parameters, err := mime.ParseMediaType(result.Header().Get("Content-Disposition"))
	if err != nil || disposition != "attachment" || parameters["filename"] != filename {
		t.Fatalf("download Content-Disposition = %q, %v", result.Header().Get("Content-Disposition"), err)
	}
}

func verifySessionRotation(t *testing.T, db *sql.DB, session integrationBrowserSession) {
	t.Helper()
	preAuthLookup := integrationCredentialLookup(t, session.preAuthCookie.Value, "gfs_v1_")
	sessionLookup := integrationCredentialLookup(t, session.cookie.Value, "gfs_v1_")
	var preAuthRows int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_sessions WHERE lookup_id = ?`, preAuthLookup).Scan(&preAuthRows); err != nil || preAuthRows != 0 {
		t.Fatalf("consumed pre-authentication row count = %d, %v; want 0", preAuthRows, err)
	}
	var sessionRevoked sql.NullInt64
	var sessionUser int64
	if err := db.QueryRow(`SELECT user_id, revoked_at FROM m1_sessions WHERE lookup_id = ?`, sessionLookup).Scan(&sessionUser, &sessionRevoked); err != nil {
		t.Fatalf("read rotated authenticated session: %v", err)
	}
	if sessionUser <= 0 || sessionRevoked.Valid {
		t.Fatalf("session rotation SQL state: session_user_valid=%v session_revoked=%v", sessionUser > 0, sessionRevoked.Valid)
	}
}

func createSQLiteIntegrationToken(t *testing.T, stack sqliteIntegrationStack, session integrationBrowserSession) integrationToken {
	t.Helper()
	create := integrationJSONRequest(t, http.MethodPost, "/api/v1/tokens", struct {
		Name      string             `json:"name"`
		Scopes    []authn.TokenScope `json:"scopes"`
		ExpiresAt time.Time          `json:"expires_at"`
	}{Name: "secureapp-e2e", Scopes: []authn.TokenScope{authn.TokenScopeUploadFile}, ExpiresAt: sqliteIntegrationTokenExpiry()})
	addIntegrationBrowserHeaders(create)
	create.AddCookie(&session.cookie)
	create.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(create, session.csrf)
	result := serve(stack.handler, create)
	requireIntegrationStatus(t, "browser token creation", result, http.StatusCreated)
	var response struct {
		Secret string `json:"secret"`
		Token  struct {
			ID     int64              `json:"id"`
			Scopes []authn.TokenScope `json:"scopes"`
		} `json:"token"`
	}
	decodeIntegrationResponse(t, result, &response)
	if response.Token.ID <= 0 || len(response.Secret) != len("gfp_v2_")+22+1+43 || !strings.HasPrefix(response.Secret, "gfp_v2_") {
		t.Fatal("token creation did not return a canonical raw gfp credential and positive ID")
	}
	scopes := make(map[authn.TokenScope]bool, len(response.Token.Scopes))
	for _, scope := range response.Token.Scopes {
		scopes[scope] = true
	}
	if len(scopes) != 1 || !scopes[authn.TokenScopeUploadFile] {
		t.Fatalf("token creation scopes = %v", response.Token.Scopes)
	}
	return integrationToken{raw: response.Secret, id: response.Token.ID}
}

func verifyBearerCannotManageSQLiteTokens(t *testing.T, stack sqliteIntegrationStack, rawToken string, tokenID int64) {
	t.Helper()
	create := integrationJSONRequest(t, http.MethodPost, "/api/v1/tokens", struct {
		Name      string             `json:"name"`
		Scopes    []authn.TokenScope `json:"scopes"`
		ExpiresAt time.Time          `json:"expires_at"`
	}{Name: "secureapp-bearer-child", Scopes: []authn.TokenScope{authn.TokenScopeUploadFile}, ExpiresAt: sqliteIntegrationTokenExpiry()})
	create.Header.Set("Authorization", "Bearer "+rawToken)
	result := serve(stack.handler, create)
	requireIntegrationStatus(t, "bearer token creation", result, http.StatusUnauthorized)
	revoke := integrationRequest(http.MethodDelete, fmt.Sprintf("/api/v1/tokens/%d", tokenID), nil)
	revoke.Header.Set("Authorization", "Bearer "+rawToken)
	requireIntegrationStatus(t, "bearer token revoke", serve(stack.handler, revoke), http.StatusUnauthorized)
}

func uploadSQLiteIntegration(t *testing.T, stack sqliteIntegrationStack, rawToken string, payload []byte) integrationUpload {
	t.Helper()
	upload := integrationRequest(http.MethodPost, "/intakes", bytes.NewReader(payload))
	upload.ContentLength = int64(len(payload))
	upload.Header.Set("Content-Length", strconv.Itoa(len(payload)))
	upload.Header.Set("Authorization", "Bearer "+rawToken)
	upload.Header.Set("Content-Type", "text/plain")
	upload.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	result := serve(stack.handler, upload)
	requireIntegrationStatus(t, "bearer upload", result, http.StatusCreated)
	rawResponse := result.Body.String()
	var response integrationUpload
	decodeIntegrationResponse(t, result, &response)
	if strings.Contains(rawResponse, "storage_key") || response.ResourceID <= 0 {
		t.Fatal("upload response exposed storage state or omitted resource ID")
	}
	if err := stack.db.QueryRow(`SELECT storage_key FROM m1_upload_intakes WHERE id = ?`, response.ResourceID).Scan(&response.StorageKey); err != nil {
		t.Fatalf("resolve uploaded storage key for test verification: %v", err)
	}
	decodedKey, keyErr := hex.DecodeString(response.StorageKey)
	if keyErr != nil || len(decodedKey) != sha256.Size || strings.ToLower(response.StorageKey) != response.StorageKey {
		t.Fatal("upload returned a non-canonical generated storage key")
	}
	wantSHA := sha256.Sum256(payload)
	if response.OriginalFilename != "note.txt" || response.ContentType != "text/plain" || response.Size != int64(len(payload)) || response.SHA256 != hex.EncodeToString(wantSHA[:]) {
		t.Fatalf("upload metadata mismatch: filename=%q content_type=%q size=%d checksum_valid=%v", response.OriginalFilename, response.ContentType, response.Size, response.SHA256 == hex.EncodeToString(wantSHA[:]))
	}
	return response
}

func uploadSQLiteIntegrationWithSession(t *testing.T, stack sqliteIntegrationStack, session integrationBrowserSession, payload []byte) integrationUpload {
	t.Helper()
	upload := integrationRequest(http.MethodPost, "/intakes", bytes.NewReader(payload))
	upload.ContentLength = int64(len(payload))
	upload.Header.Set("Content-Length", strconv.Itoa(len(payload)))
	upload.Header.Set("Content-Type", "application/octet-stream")
	upload.Header.Set("Content-Disposition", `attachment; filename="browser-data.bin"`)
	addIntegrationBrowserHeaders(upload)
	upload.AddCookie(&session.cookie)
	upload.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(upload, session.csrf)
	result := serve(stack.handler, upload)
	requireIntegrationStatus(t, "session upload", result, http.StatusCreated)
	rawResponse := result.Body.String()
	var response integrationUpload
	decodeIntegrationResponse(t, result, &response)
	if strings.Contains(rawResponse, "storage_key") || response.ResourceID <= 0 {
		t.Fatal("session upload response exposed storage state or omitted resource ID")
	}
	if err := stack.db.QueryRow(`SELECT storage_key FROM m1_upload_intakes WHERE id = ?`, response.ResourceID).Scan(&response.StorageKey); err != nil {
		t.Fatalf("resolve session upload storage key for test verification: %v", err)
	}
	if response.OriginalFilename != "browser-data.bin" || response.ContentType != "application/octet-stream" {
		t.Fatalf("session upload filename = %q", response.OriginalFilename)
	}
	return response
}

func verifyCommittedSQLiteUpload(t *testing.T, stack sqliteIntegrationStack, upload integrationUpload, payload []byte, method authn.AuthMethod, expectedSource authn.Source) {
	t.Helper()
	stagedPath := filepath.Join(stack.intakeRoot, intake.StagedDirectoryName, upload.StorageKey)
	info, err := os.Lstat(stagedPath)
	if err != nil {
		t.Fatalf("inspect generated staged file: %v", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() != int64(len(payload)) {
		t.Fatalf("generated staged path mode/size invalid: regular=%v symlink=%v size=%d", info.Mode().IsRegular(), info.Mode()&os.ModeSymlink != 0, info.Size())
	}
	staged, err := os.ReadFile(stagedPath)
	if err != nil {
		t.Fatalf("read generated staged file: %v", err)
	}
	if !bytes.Equal(staged, payload) {
		t.Fatal("generated staged file content does not match uploaded payload")
	}

	var filename, contentType, status string
	var expectedSize, receivedSize, reservedBytes, artifactExpected int64
	var storedSHA []byte
	var releasedAt sql.NullInt64
	err = stack.db.QueryRow(`SELECT i.original_filename, i.content_type, i.expected_size, i.received_size, i.content_sha256, i.status, i.artifact_expected, q.reserved_bytes, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, upload.StorageKey).
		Scan(&filename, &contentType, &expectedSize, &receivedSize, &storedSHA, &status, &artifactExpected, &reservedBytes, &releasedAt)
	if err != nil {
		t.Fatalf("read staged intake and quota state: %v", err)
	}
	wantSHA := sha256.Sum256(payload)
	if filename != upload.OriginalFilename || contentType != upload.ContentType || status != "staged" || artifactExpected != 1 || expectedSize != int64(len(payload)) || receivedSize != int64(len(payload)) || reservedBytes != int64(len(payload)) || !releasedAt.Valid || !bytes.Equal(storedSHA, wantSHA[:]) {
		t.Fatalf("staged SQL state mismatch: filename=%q content_type=%q status=%q artifact_expected=%d expected=%d received=%d reserved=%d released=%v checksum_valid=%v", filename, contentType, status, artifactExpected, expectedSize, receivedSize, reservedBytes, releasedAt.Valid, bytes.Equal(storedSHA, wantSHA[:]))
	}
	var committedAudits int64
	var auditResult, authMethod, auditSource string
	err = stack.db.QueryRow(`SELECT COUNT(*), MIN(result), MIN(auth_method), MIN(source_channel) FROM m1_audit_events WHERE target_type = 'upload' AND target_id = ? AND action = 'upload.committed'`, upload.StorageKey).
		Scan(&committedAudits, &auditResult, &authMethod, &auditSource)
	if err != nil {
		t.Fatalf("read committed upload audit: %v", err)
	}
	if committedAudits != 1 || auditResult != "success" || authMethod != string(method) || auditSource != string(expectedSource) {
		t.Fatalf("committed upload audit state: count=%d result=%q method=%q source=%q", committedAudits, auditResult, authMethod, auditSource)
	}
}

func verifyRejectedSQLiteTokenUpload(t *testing.T, stack sqliteIntegrationStack, rawToken, operation string) {
	t.Helper()
	payload := &observingReader{data: []byte("This body must remain unread.\n")}
	rejected := integrationRequest(http.MethodPost, "/intakes", payload)
	rejected.ContentLength = int64(len(payload.data))
	rejected.Header.Set("Content-Length", strconv.FormatInt(rejected.ContentLength, 10))
	rejected.Header.Set("Authorization", "Bearer "+rawToken)
	rejected.Header.Set("Content-Type", "text/plain")
	rejected.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	result := serve(stack.handler, rejected)
	requireIntegrationStatus(t, operation, result, http.StatusUnauthorized)
	if payload.read {
		t.Fatalf("%s read the request body before rejecting authentication", operation)
	}
	if result.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("%s WWW-Authenticate = %q, want Bearer", operation, result.Header().Get("WWW-Authenticate"))
	}
}

func verifyCrossManagerActorRejection(t *testing.T, stack sqliteIntegrationStack, session integrationBrowserSession) {
	t.Helper()
	principal, err := stack.manager.AuthenticateSession(context.Background(), session.cookie.Value, authn.AuditMetadata{RequestID: "secureapp-cross-manager", Source: authn.SourceWeb}, authn.BrowserBinding{Origin: sqliteIntegrationOrigin})
	if err != nil {
		t.Fatalf("authenticate actor for cross-manager test: %v", err)
	}
	_, err = stack.foreignManager.CreateTokenV2(context.Background(), principal.Actor, authn.CreateTokenV2Request{
		Name: "foreign-actor-must-fail", Scopes: []authn.TokenScope{authn.TokenScopeUploadFile}, ExpiresAt: sqliteIntegrationTokenExpiry(),
		Audit: authn.AuditMetadata{RequestID: "secureapp-cross-manager", Source: authn.SourceWeb},
	})
	if !errors.Is(err, authn.ErrUnauthenticated) {
		t.Fatalf("cross-manager CreateTokenV2() error = %v, want ErrUnauthenticated", err)
	}
}

func sqliteIntegrationTokenExpiry() time.Time {
	return time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
}

func verifyAbsentSQLiteIntegrationRoutes(t *testing.T, handler http.Handler, storageKeys ...string) {
	t.Helper()
	paths := []string{"/api/file", "/upload/key"}
	for _, storageKey := range storageKeys {
		paths = append(paths, "/intakes/"+storageKey)
	}
	for _, path := range paths {
		result := serve(handler, integrationRequest(http.MethodGet, path, nil))
		requireIntegrationStatus(t, "absent legacy route "+path, result, http.StatusNotFound)
		if result.Header().Get("Location") != "" {
			t.Fatalf("absent legacy route %s redirected", path)
		}
		head := serve(handler, integrationRequest(http.MethodHead, path, nil))
		requireIntegrationStatus(t, "absent legacy HEAD "+path, head, http.StatusNotFound)
		rangeRequest := integrationRequest(http.MethodGet, path, nil)
		rangeRequest.Header.Set("Range", "bytes=0-1")
		rangeResult := serve(handler, rangeRequest)
		requireIntegrationStatus(t, "absent Range serving "+path, rangeResult, http.StatusBadRequest)
		if rangeResult.Header().Get("Accept-Ranges") != "" || rangeResult.Header().Get("Content-Range") != "" {
			t.Fatalf("Range rejection for %s exposed serving headers: Accept-Ranges=%q Content-Range=%q", path, rangeResult.Header().Get("Accept-Ranges"), rangeResult.Header().Get("Content-Range"))
		}
	}
	headHealth := serve(handler, integrationRequest(http.MethodHead, "/healthz", nil))
	requireIntegrationStatus(t, "absent implicit HEAD", headHealth, http.StatusMethodNotAllowed)
}

func verifyCriticalSQLiteAuditHead(t *testing.T, stack sqliteIntegrationStack) {
	t.Helper()
	verifiedHead, err := stack.manager.VerifyAuditChain(context.Background())
	if err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
	var durableHead, eventCount int64
	var headHash, anchor []byte
	if err := stack.db.QueryRow(`SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).Scan(&durableHead, &headHash, &anchor); err != nil {
		t.Fatalf("read critical audit head: %v", err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&eventCount); err != nil {
		t.Fatalf("count critical audit events: %v", err)
	}
	if verifiedHead <= 0 || verifiedHead != durableHead || durableHead != eventCount || len(headHash) != sha256.Size || len(anchor) != sha256.Size {
		t.Fatalf("critical audit head mismatch: verified=%d durable=%d events=%d hash_bytes=%d anchor_bytes=%d", verifiedHead, durableHead, eventCount, len(headHash), len(anchor))
	}
	wantActions := map[string]int64{
		"install.bootstrap":    1,
		"session.login":        3,
		"session.logout":       1,
		"credential_v2.create": 1,
		"credential_v2.revoke": 1,
		"upload.committed":     3,
	}
	for action, want := range wantActions {
		var count int64
		if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = ? AND result = 'success'`, action).Scan(&count); err != nil {
			t.Fatalf("count critical audit action %q: %v", action, err)
		}
		if count != want {
			t.Fatalf("critical audit action %q count = %d, want %d", action, count, want)
		}
	}
}

func integrationJSONRequest(t *testing.T, method, path string, payload interface{}) *http.Request {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal integration request: %v", err)
	}
	r := integrationRequest(method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func integrationJSONRequestForOrigin(t *testing.T, method, path string, payload interface{}, origin string) *http.Request {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal integration request: %v", err)
	}
	r := integrationRequestForOrigin(method, path, bytes.NewReader(body), origin)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func integrationRequest(method, path string, body io.Reader) *http.Request {
	if body == nil {
		return request(method, path, nil)
	}
	return request(method, path, body)
}

func integrationRequestForOrigin(method, path string, body io.Reader, origin string) *http.Request {
	r := httptest.NewRequest(method, origin+path, body)
	r.RemoteAddr = "192.0.2.10:1234"
	return r
}

func addIntegrationBrowserHeaders(r *http.Request) {
	addIntegrationBrowserHeadersForOrigin(r, sqliteIntegrationOrigin)
}

func addIntegrationBrowserHeadersForOrigin(r *http.Request, origin string) {
	r.Header.Set("Origin", origin)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
}

func requireIntegrationStatus(t *testing.T, operation string, result *httptest.ResponseRecorder, want int) {
	t.Helper()
	if result.Code == want {
		return
	}
	var response errorEnvelope
	_ = json.Unmarshal(result.Body.Bytes(), &response)
	t.Fatalf("%s status = %d error_code = %q, want %d", operation, result.Code, response.Error.Code, want)
}

func decodeIntegrationResponse(t *testing.T, result *httptest.ResponseRecorder, destination interface{}) {
	t.Helper()
	decoder := json.NewDecoder(result.Body)
	if err := decoder.Decode(destination); err != nil {
		t.Fatalf("decode integration response: %v", err)
	}
}

func integrationSessionCookie(t *testing.T, result *httptest.ResponseRecorder) http.Cookie {
	t.Helper()
	cookies := result.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("session response Set-Cookie count = %d, want 2", len(cookies))
	}
	cookie := *cookies[0]
	if cookie.Name != authn.SessionCookieName || !strings.HasPrefix(cookie.Name, "__Host-") || cookie.Value == "" || cookie.Path != "/" || cookie.Domain != "" || !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge <= 0 {
		t.Fatalf("session cookie attributes invalid: host_prefix=%v value_present=%v path_root=%v host_only=%v secure=%v http_only=%v same_site_strict=%v positive_max_age=%v", strings.HasPrefix(cookie.Name, "__Host-"), cookie.Value != "", cookie.Path == "/", cookie.Domain == "", cookie.Secure, cookie.HttpOnly, cookie.SameSite == http.SameSiteStrictMode, cookie.MaxAge > 0)
	}
	csrf := cookies[1]
	if csrf.Name != csrfCookieName || csrf.Value == "" || csrf.Path != "/" || csrf.Domain != "" || !csrf.Secure || csrf.HttpOnly || csrf.SameSite != http.SameSiteStrictMode || csrf.Expires != cookie.Expires || csrf.MaxAge != cookie.MaxAge {
		t.Fatalf("CSRF cookie attributes invalid: %#v", csrf)
	}
	return cookie
}

func integrationCookiesForScheme(t *testing.T, result *httptest.ResponseRecorder, secure bool) (http.Cookie, http.Cookie, string) {
	t.Helper()
	cookies := result.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("session response Set-Cookie count = %d, want 2", len(cookies))
	}
	sessionName, csrfName := authn.InsecureHTTPSessionCookieName, insecureCSRFCookieName
	if secure {
		sessionName, csrfName = authn.SessionCookieName, csrfCookieName
	}
	session, csrf := *cookies[0], *cookies[1]
	if session.Name != sessionName || csrf.Name != csrfName || session.Value == "" || csrf.Value == "" || session.Secure != secure || csrf.Secure != secure || !session.HttpOnly || csrf.HttpOnly || session.Path != "/" || csrf.Path != "/" || session.Domain != "" || csrf.Domain != "" || session.SameSite != http.SameSiteStrictMode || csrf.SameSite != http.SameSiteStrictMode {
		t.Fatalf("scheme session cookies invalid: %#v %#v", session, csrf)
	}
	var response struct {
		CSRFToken string `json:"csrf_token"`
	}
	decodeIntegrationResponse(t, result, &response)
	if response.CSRFToken == "" || response.CSRFToken != csrf.Value {
		t.Fatalf("response CSRF token does not match cookie")
	}
	return session, csrf, response.CSRFToken
}

func assertDeletedIntegrationCookie(t *testing.T, result *httptest.ResponseRecorder) {
	t.Helper()
	cookies := result.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("logout Set-Cookie count = %d, want 2", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != authn.SessionCookieName || cookie.Value != "" || cookie.Path != "/" || cookie.Domain != "" || !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge >= 0 {
		t.Fatalf("logout cookie deletion attributes invalid: empty=%v path_root=%v host_only=%v secure=%v http_only=%v same_site_strict=%v negative_max_age=%v", cookie.Value == "", cookie.Path == "/", cookie.Domain == "", cookie.Secure, cookie.HttpOnly, cookie.SameSite == http.SameSiteStrictMode, cookie.MaxAge < 0)
	}
	csrf := cookies[1]
	if csrf.Name != csrfCookieName || csrf.Value != "" || csrf.Path != "/" || csrf.Domain != "" || !csrf.Secure || csrf.HttpOnly || csrf.SameSite != http.SameSiteStrictMode || csrf.MaxAge >= 0 {
		t.Fatalf("logout CSRF cookie deletion attributes invalid: %#v", csrf)
	}
}

func addIntegrationCSRFCookie(r *http.Request, token string) {
	r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: token})
}

func assertIntegrationCSRF(t *testing.T, encoded string) {
	t.Helper()
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != encoded {
		t.Fatal("response did not contain a canonical 32-byte base64url CSRF token")
	}
}

func integrationCredentialLookup(t *testing.T, raw, prefix string) []byte {
	t.Helper()
	if len(raw) != len(prefix)+22+1+43 || !strings.HasPrefix(raw, prefix) || raw[len(prefix)+22] != '_' {
		t.Fatal("session credential fixture was not canonical")
	}
	lookup, err := base64.RawURLEncoding.Strict().DecodeString(raw[len(prefix) : len(prefix)+22])
	if err != nil || len(lookup) != 16 {
		t.Fatal("session credential lookup fixture was not canonical")
	}
	return lookup
}
