package secureapp

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"go-file/internal/authn"
)

func TestSQLiteSiteIndexingHTTP(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	session := loginSQLiteIntegration(t, stack)
	read := func() authn.SiteIndexingSetting {
		t.Helper()
		r := integrationRequest(http.MethodGet, "/api/v1/settings/indexing", nil)
		r.AddCookie(&session.cookie)
		response := serve(stack.handler, r)
		requireIntegrationStatus(t, "read indexing", response, http.StatusOK)
		var setting authn.SiteIndexingSetting
		decodeIntegrationResponse(t, response, &setting)
		return setting
	}
	if setting := read(); setting.Enabled || setting.Version != 1 {
		t.Fatalf("fresh setting: %+v", setting)
	}
	for _, path := range []string{"/", "/robots.txt"} {
		response := serve(stack.handler, integrationRequest(http.MethodGet, path, nil))
		requireIntegrationStatus(t, "default noindex "+path, response, http.StatusOK)
		if response.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
			t.Fatalf("%s missing noindex", path)
		}
	}
	if result := serve(stack.handler, integrationRequest(http.MethodGet, "/sitemap.xml", nil)); result.Code != http.StatusNotFound {
		t.Fatalf("disabled sitemap = %d", result.Code)
	}
	put := func(enabled bool, version int64, csrf bool) int {
		t.Helper()
		r := integrationJSONRequest(t, http.MethodPut, "/api/v1/settings/indexing", struct {
			Enabled         bool  `json:"enabled"`
			ExpectedVersion int64 `json:"expected_version"`
		}{enabled, version})
		addIntegrationBrowserHeaders(r)
		r.AddCookie(&session.cookie)
		if csrf {
			r.Header.Set("X-CSRF-Token", session.csrf)
			addIntegrationCSRFCookie(r, session.csrf)
		}
		response := serve(stack.handler, r)
		if response.Code == http.StatusInternalServerError {
			t.Logf("indexing error: %s", response.Body.String())
		}
		return response.Code
	}
	if code := put(true, 1, false); code != http.StatusForbidden {
		t.Fatalf("missing CSRF = %d", code)
	}
	if code := put(true, 1, true); code != http.StatusOK {
		t.Fatalf("enable = %d", code)
	}
	if code := put(false, 1, true); code != http.StatusConflict {
		t.Fatalf("stale version = %d", code)
	}
	if setting := read(); !setting.Enabled || setting.Version != 2 {
		t.Fatalf("enabled setting: %+v", setting)
	}
	lease, err := stack.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	payload := sqliteP7PNG(t)
	body, contentType := p7MultipartBody(t, "indexed.png", "image/png", payload)
	upload := integrationRequest(http.MethodPost, "/api/v1/uploads/images/session?publish=true", bytes.NewReader(body))
	upload.ContentLength = int64(len(body))
	upload.Header.Set("Content-Length", strconv.Itoa(len(body)))
	upload.Header.Set("Content-Type", contentType)
	upload.Header.Set("X-File-Size", strconv.Itoa(len(payload)))
	upload.AddCookie(&session.cookie)
	addIntegrationBrowserHeaders(upload)
	upload.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(upload, session.csrf)
	created := serve(stack.handler, upload)
	requireIntegrationStatus(t, "published image", created, http.StatusCreated)
	var publication struct {
		PublicID string `json:"public_id"`
	}
	decodeIntegrationResponse(t, created, &publication)
	if publication.PublicID == "" {
		t.Fatal("missing public ID")
	}
	robots := serve(stack.handler, integrationRequest(http.MethodGet, "/robots.txt", nil))
	if robots.Code != http.StatusOK || !strings.Contains(robots.Body.String(), "Sitemap: https://app.example/sitemap.xml") {
		t.Fatalf("robots: %d %q", robots.Code, robots.Body.String())
	}
	sitemap := serve(stack.handler, integrationRequest(http.MethodGet, "/sitemap.xml", nil))
	if sitemap.Code != http.StatusOK || !strings.Contains(sitemap.Body.String(), "https://app.example/</loc>") || !strings.Contains(sitemap.Body.String(), "https://app.example/r/"+publication.PublicID+"</loc>") || strings.Contains(sitemap.Body.String(), "/s/") {
		t.Fatalf("sitemap: %d %q", sitemap.Code, sitemap.Body.String())
	}
	page := serve(stack.handler, integrationRequest(http.MethodGet, "/r/"+publication.PublicID, nil))
	if page.Code != http.StatusOK || page.Header().Get("X-Robots-Tag") != "" {
		t.Fatalf("indexed page: %d robots=%q", page.Code, page.Header().Get("X-Robots-Tag"))
	}
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("audit: %v", err)
	}
	if code := put(false, 2, true); code != http.StatusOK {
		t.Fatalf("disable = %d", code)
	}
	if result := serve(stack.handler, integrationRequest(http.MethodGet, "/sitemap.xml", nil)); result.Code != http.StatusNotFound {
		t.Fatalf("disabled sitemap = %d", result.Code)
	}
	page = serve(stack.handler, integrationRequest(http.MethodGet, "/r/"+publication.PublicID, nil))
	if page.Code != http.StatusOK || page.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("disabled page: %d robots=%q", page.Code, page.Header().Get("X-Robots-Tag"))
	}
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("audit after disable: %v", err)
	}
}
