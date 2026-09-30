package secureapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The SQLite fixture clock is fixed in July 2026; the standard jar would
// discard its cookies when tests run after that date.
type fixtureCookieJar map[string]*http.Cookie

func (jar fixtureCookieJar) SetCookies(_ *url.URL, cookies []*http.Cookie) {
	for _, cookie := range cookies {
		if cookie.MaxAge < 0 {
			delete(jar, cookie.Name)
		} else {
			jar[cookie.Name] = cookie
		}
	}
}

func (jar fixtureCookieJar) Cookies(_ *url.URL) []*http.Cookie {
	result := make([]*http.Cookie, 0, len(jar))
	for _, cookie := range jar {
		result = append(result, cookie)
	}
	return result
}

// TestSQLiteRealServerProductPath exercises cookies and the HTTP transport, not just ServeHTTP.
func TestSQLiteRealServerProductPath(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	server := httptest.NewTLSServer(stack.handler)
	t.Cleanup(server.Close)
	jar := fixtureCookieJar{}
	client := server.Client()
	client.Jar = jar
	request := func(method, path string, body io.Reader, csrf, mediaType string) *http.Response {
		t.Helper()
		r, err := http.NewRequest(method, server.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		r.Host = "app.example"
		if mediaType != "" {
			r.Header.Set("Content-Type", mediaType)
		}
		if method == http.MethodPost {
			r.Header.Set("Origin", sqliteIntegrationOrigin)
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			if csrf != "" {
				r.Header.Set("X-CSRF-Token", csrf)
			}
		}
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = response.Body.Close() })
		return response
	}
	check := func(response *http.Response, status int, destination any) {
		t.Helper()
		if response.StatusCode != status {
			body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
			t.Fatalf("%s: status %d, want %d: %s", response.Request.URL.Path, response.StatusCode, status, body)
		}
		if destination != nil {
			if err := json.NewDecoder(response.Body).Decode(destination); err != nil {
				t.Fatal(err)
			}
		}
	}
	jsonPost := func(path string, payload any, csrf string) *http.Response {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		response := request(http.MethodPost, path, bytes.NewReader(body), csrf, "application/json")
		return response
	}
	csrfCookie := func() string {
		t.Helper()
		u, _ := url.Parse(server.URL)
		for _, cookie := range jar.Cookies(u) {
			if cookie.Name == csrfCookieName {
				return cookie.Value
			}
		}
		t.Fatal("missing browser CSRF cookie")
		return ""
	}
	check(request(http.MethodGet, "/", nil, "", ""), http.StatusOK, nil)
	var setup struct {
		Installed      bool `json:"installed"`
		SetupAvailable bool `json:"setup_available"`
	}
	check(request(http.MethodGet, "/setup/status", nil, "", ""), http.StatusOK, &setup)
	if setup.Installed || !setup.SetupAvailable {
		t.Fatal("fresh server did not expose setup")
	}
	var created struct {
		User struct {
			Role string `json:"role"`
		} `json:"user"`
	}
	check(jsonPost("/bootstrap", map[string]string{"username": sqliteIntegrationUser, "password": sqliteIntegrationPassword, "bootstrap_secret": base64.RawURLEncoding.EncodeToString(stack.bootstrapSecret)}, ""), http.StatusCreated, &created)
	if created.User.Role != "admin" {
		t.Fatalf("bootstrap role: %q", created.User.Role)
	}
	lease, err := stack.manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	var begin struct {
		CSRFToken string `json:"csrf_token"`
	}
	beginResponse := request(http.MethodPost, "/auth/login/begin", nil, "", "")
	check(beginResponse, http.StatusCreated, &begin)
	if begin.CSRFToken == "" || begin.CSRFToken != csrfCookie() {
		t.Fatal("pre-auth CSRF response does not match cookie")
	}
	var login struct {
		User struct {
			Role string `json:"role"`
		} `json:"user"`
	}
	check(jsonPost("/auth/login", map[string]string{"username": sqliteIntegrationUser, "password": sqliteIntegrationPassword}, begin.CSRFToken), http.StatusOK, &login)
	if login.User.Role != "admin" || csrfCookie() == begin.CSRFToken {
		t.Fatal("login did not rotate cookies or grant admin role")
	}
	check(request(http.MethodGet, "/auth/session", nil, "", ""), http.StatusOK, nil)
	payload := sqliteP7PNG(t)
	body, mediaType := p7MultipartBody(t, "real.png", "", payload)
	var published struct {
		Resource struct {
			ID int64 `json:"id"`
		} `json:"resource"`
		URL *string `json:"url"`
	}
	check(request(http.MethodPost, "/api/v1/uploads/images/session?publish=true", bytes.NewReader(body), csrfCookie(), mediaType), http.StatusCreated, &published)
	if published.Resource.ID <= 0 || published.URL == nil || !strings.HasPrefix(*published.URL, sqliteIntegrationOrigin+"/u/") {
		t.Fatalf("published image: %+v", published)
	}
	var private struct {
		Resources []struct {
			ID int64 `json:"id"`
		} `json:"resources"`
	}
	check(request(http.MethodGet, "/api/v1/resources?state=active&publication=public", nil, "", ""), http.StatusOK, &private)
	if len(private.Resources) != 1 || private.Resources[0].ID != published.Resource.ID {
		t.Fatalf("private library public filter: %+v", private)
	}
	var admin struct {
		Resources []json.RawMessage `json:"resources"`
	}
	check(request(http.MethodGet, "/api/v1/admin/resources", nil, "", ""), http.StatusOK, &admin)
	if len(admin.Resources) != 1 {
		t.Fatalf("administrator resource list: %+v", admin)
	}
	anonymous := server.Client()
	rawPath := strings.TrimPrefix(*published.URL, sqliteIntegrationOrigin)
	raw, err := http.NewRequest(http.MethodGet, server.URL+rawPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw.Host = "app.example"
	result, err := anonymous.Do(raw)
	if err != nil {
		t.Fatal(err)
	}
	defer result.Body.Close()
	if result.StatusCode != http.StatusOK || result.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("anonymous raw: %d %s", result.StatusCode, result.Header.Get("Content-Type"))
	}
	actual, err := io.ReadAll(result.Body)
	if err != nil || !bytes.Equal(actual, payload) {
		t.Fatalf("anonymous bytes: %v", err)
	}
	check(request(http.MethodPost, "/auth/logout", nil, csrfCookie(), ""), http.StatusNoContent, nil)
	check(request(http.MethodGet, "/auth/session", nil, "", ""), http.StatusUnauthorized, nil)
	check(request(http.MethodGet, "/api/v1/admin/resources", nil, "", ""), http.StatusUnauthorized, nil)
}
