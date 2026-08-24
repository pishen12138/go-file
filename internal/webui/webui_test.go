package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestEmbeddedAssets(t *testing.T) {
	entries, err := fs.ReadDir(assetFiles, "assets")
	if err != nil {
		t.Fatalf("read embedded asset directory: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("embedded entry count = %d, want 3", len(entries))
	}

	want := map[string]bool{"app.css": true, "app.js": true, "index.html": true}
	for _, entry := range entries {
		if entry.IsDir() || !want[entry.Name()] {
			t.Fatalf("unexpected embedded entry %q", entry.Name())
		}
		contents, readErr := assetFiles.ReadFile("assets/" + entry.Name())
		if readErr != nil {
			t.Fatalf("read embedded %s: %v", entry.Name(), readErr)
		}
		if len(contents) == 0 {
			t.Fatalf("embedded %s is empty", entry.Name())
		}
	}
}

func TestHandlerServesExactAssets(t *testing.T) {
	tests := []struct {
		path        string
		contentType string
		cache       string
		body        []byte
	}{
		{path: "/", contentType: "text/html; charset=utf-8", cache: "no-store", body: indexHTML},
		{path: "/assets/app.css", contentType: "text/css; charset=utf-8", cache: "public, max-age=300, must-revalidate", body: appCSS},
		{path: "/assets/app.js", contentType: "text/javascript; charset=utf-8", cache: "public, max-age=300, must-revalidate", body: appJS},
	}

	securityHeaders := map[string]string{
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Permissions-Policy":           "camera=(), geolocation=(), microphone=()",
		"Referrer-Policy":              "no-referrer",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "https://example.test"+test.path, nil)
			response := httptest.NewRecorder()
			Handler().ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
			}
			if got := response.Header().Get("Content-Type"); got != test.contentType {
				t.Errorf("Content-Type = %q, want %q", got, test.contentType)
			}
			if got := response.Header().Get("Cache-Control"); got != test.cache {
				t.Errorf("Cache-Control = %q, want %q", got, test.cache)
			}
			if got := response.Header().Get("Content-Length"); got != strconv.Itoa(len(test.body)) {
				t.Errorf("Content-Length = %q, want %d", got, len(test.body))
			}
			if got := response.Body.Bytes(); string(got) != string(test.body) {
				t.Errorf("response body does not match embedded asset")
			}
			for name, want := range securityHeaders {
				if got := response.Header().Get(name); got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
			csp := response.Header().Get("Content-Security-Policy")
			if csp != contentSecurityPolicy || strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
				t.Errorf("Content-Security-Policy = %q", csp)
			}
			for name := range response.Header() {
				if strings.HasPrefix(strings.ToLower(name), "access-control-") {
					t.Errorf("unexpected CORS header %s", name)
				}
			}
		})
	}
}

func TestHandlerRejectsOtherRoutesAndMethods(t *testing.T) {
	tests := []struct {
		method string
		path   string
		status int
		allow  string
	}{
		{method: http.MethodGet, path: "/index.html", status: http.StatusNotFound},
		{method: http.MethodGet, path: "/assets/app.css/", status: http.StatusNotFound},
		{method: http.MethodGet, path: "/assets/app.jsx", status: http.StatusNotFound},
		{method: http.MethodPost, path: "/", status: http.StatusMethodNotAllowed, allow: http.MethodGet},
		{method: http.MethodHead, path: "/assets/app.js", status: http.StatusMethodNotAllowed, allow: http.MethodGet},
		{method: http.MethodPost, path: "/not-found", status: http.StatusNotFound},
	}

	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "https://example.test"+test.path, nil)
			response := httptest.NewRecorder()
			Handler().ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if got := response.Header().Get("Allow"); got != test.allow {
				t.Errorf("Allow = %q, want %q", got, test.allow)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" && test.status == http.StatusNotFound {
				t.Errorf("not-found Cache-Control = %q, want no-store", got)
			}
			if response.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Error("security headers missing on error response")
			}
		})
	}
}

func TestAssetsAreSelfContainedAndAvoidInlineCode(t *testing.T) {
	html := string(indexHTML)
	css := string(appCSS)
	javascript := string(appJS)
	lowerHTML := strings.ToLower(html)

	if regexp.MustCompile(`(?i)<style\b|\sstyle\s*=`).MatchString(html) {
		t.Error("HTML contains inline CSS")
	}
	if regexp.MustCompile(`(?i)\son[a-z]+\s*=`).MatchString(html) {
		t.Error("HTML contains an inline event handler")
	}
	scripts := regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`).FindAllStringSubmatch(html, -1)
	if len(scripts) != 1 || !strings.Contains(scripts[0][1], `src="/assets/app.js"`) || strings.TrimSpace(scripts[0][2]) != "" {
		t.Fatalf("script elements are not one empty, same-origin external script: %#v", scripts)
	}

	resourceAttributes := regexp.MustCompile(`(?i)\b(?:src|href)\s*=\s*["']([^"']+)["']`).FindAllStringSubmatch(html, -1)
	for _, match := range resourceAttributes {
		if !strings.HasPrefix(match[1], "/") && !strings.HasPrefix(match[1], "#") {
			t.Errorf("external resource reference %q", match[1])
		}
	}
	for name, contents := range map[string]string{"index.html": lowerHTML, "app.css": strings.ToLower(css), "app.js": strings.ToLower(javascript)} {
		if strings.Contains(contents, "http://") || strings.Contains(contents, "https://") || strings.Contains(contents, "@import") {
			t.Errorf("%s contains an external resource reference", name)
		}
	}
	if strings.Contains(javascript, "innerHTML") {
		t.Error("JavaScript uses innerHTML")
	}
	for _, forbidden := range []string{"localStorage", "sessionStorage", "console.", "/bootstrap?", "location.search", "location.hash"} {
		if strings.Contains(javascript, forbidden) {
			t.Errorf("JavaScript contains forbidden setup-token sink %q", forbidden)
		}
	}

	for _, required := range []string{
		"/setup/status", "/bootstrap", "bootstrap_secret", "/auth/session", "/auth/login/begin", "/auth/login", "/auth/logout", "/intakes",
		"/resources?", "/resources/", "/shares/", "/admin/listeners/http", "__Host-gfs_csrf", "gfs_insecure_http_csrf", "location.protocol", "FormData",
		"ENABLE_CLEARTEXT_HTTP_EXPOSURE_V1", "DISABLE_HTTP_AND_CONTINUE_VIA_HTTPS_V1", "contract_version", "desired_state", "expected_version", "current_password", "risk_confirmation",
	} {
		if !strings.Contains(javascript, required) {
			t.Errorf("JavaScript does not contain required API integration %q", required)
		}
	}

	for _, id := range []string{
		"setup-loading", "setup-view", "setup-form", "setup-username", "setup-password",
		"setup-password-confirm", "setup-token", "setup-button", "setup-status", "login-view",
	} {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("HTML is missing setup DOM element %q", id)
		}
	}
	setupToken := regexp.MustCompile(`(?i)<input\b[^>]*\bid="setup-token"[^>]*>`).FindString(html)
	if setupToken == "" || !regexp.MustCompile(`(?i)\btype="password"`).MatchString(setupToken) {
		t.Fatalf("setup token is not a password input: %q", setupToken)
	}
	if regexp.MustCompile(`(?i)\b(?:href|action)="[^"]*(?:setup-token|bootstrap_secret)`).MatchString(html) {
		t.Error("HTML places setup token material in a URL")
	}

	for _, id := range []string{
		"http-listener-panel", "http-listener-form", "http-listener-desired", "http-listener-effective",
		"http-listener-version", "http-listener-updated", "http-listener-password", "http-listener-confirmation",
		"http-listener-phrase", "http-listener-button", "http-listener-status",
	} {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("HTML is missing HTTP listener DOM element %q", id)
		}
	}
	listenerPanel := regexp.MustCompile(`(?i)<section\b[^>]*\bid="http-listener-panel"[^>]*>`).FindString(html)
	if listenerPanel == "" || !regexp.MustCompile(`(?i)\bhidden\b`).MatchString(listenerPanel) {
		t.Fatalf("HTTP listener panel is not hidden by default: %q", listenerPanel)
	}
	listenerPassword := regexp.MustCompile(`(?i)<input\b[^>]*\bid="http-listener-password"[^>]*>`).FindString(html)
	if listenerPassword == "" || !regexp.MustCompile(`(?i)\btype="password"`).MatchString(listenerPassword) || !regexp.MustCompile(`(?i)\bautocomplete="current-password"`).MatchString(listenerPassword) {
		t.Fatalf("listener reauthentication is not a current-password input: %q", listenerPassword)
	}
}

func TestHTTPListenerUIIsHTTPSAdminGatedAndDoesNotPersistSecrets(t *testing.T) {
	javascript := string(appJS)
	for _, required := range []string{
		`state.accountRole !== "admin"`, `location.protocol !== "https:"`,
		`method: "PUT"`, `current_password: elements.httpListenerPassword.value`,
		`clearHTTPListenerFields()`, `state.httpListener = null`, `elements.httpListenerForm.hidden = true`,
		`error.code === "authentication_failed"`, `responseErrorCode(payload)`,
		`updated.desiredState === updated.effectiveState`,
	} {
		if !strings.Contains(javascript, required) {
			t.Errorf("listener UI is missing security contract %q", required)
		}
	}
	if count := strings.Count(javascript, `api("/admin/listeners/http"`); count != 2 {
		t.Errorf("listener API call sites = %d, want one GET and one PUT", count)
	}
	for _, forbidden := range []string{
		`URLSearchParams(elements.httpListenerPassword`,
		`document.cookie =`,
		`localStorage`,
		`sessionStorage`,
	} {
		if strings.Contains(javascript, forbidden) {
			t.Errorf("listener UI contains forbidden secret sink %q", forbidden)
		}
	}
}
