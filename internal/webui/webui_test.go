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
	if len(entries) != 5 {
		t.Fatalf("embedded entry count = %d, want 5", len(entries))
	}

	want := map[string]bool{"app.css": true, "app.js": true, "index.html": true, "vue.css": true, "vue.js": true}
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
		{path: "/assets/vue.css", contentType: "text/css; charset=utf-8", cache: "public, max-age=300, must-revalidate", body: vueCSS},
		{path: "/assets/vue.js", contentType: "text/javascript; charset=utf-8", cache: "public, max-age=300, must-revalidate", body: vueJS},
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
	vueStyles := string(vueCSS)
	vueJavaScript := string(vueJS)
	lowerHTML := strings.ToLower(html)

	if regexp.MustCompile(`(?i)<style\b|\sstyle\s*=`).MatchString(html) {
		t.Error("HTML contains inline CSS")
	}
	if regexp.MustCompile(`(?i)\son[a-z]+\s*=`).MatchString(html) {
		t.Error("HTML contains an inline event handler")
	}
	scripts := regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`).FindAllStringSubmatch(html, -1)
	if len(scripts) != 2 || !strings.Contains(scripts[0][1], `src="/assets/app.js"`) || !strings.Contains(scripts[1][1], `src="/assets/vue.js"`) || strings.TrimSpace(scripts[0][2]) != "" || strings.TrimSpace(scripts[1][2]) != "" {
		t.Fatalf("script elements are not empty same-origin external scripts: %#v", scripts)
	}

	resourceAttributes := regexp.MustCompile(`(?i)\b(?:src|href)\s*=\s*["']([^"']+)["']`).FindAllStringSubmatch(html, -1)
	for _, match := range resourceAttributes {
		if !strings.HasPrefix(match[1], "/") && !strings.HasPrefix(match[1], "#") {
			t.Errorf("external resource reference %q", match[1])
		}
	}
	for name, contents := range map[string]string{"index.html": lowerHTML, "app.css": strings.ToLower(css), "app.js": strings.ToLower(javascript), "vue.css": strings.ToLower(vueStyles)} {
		if strings.Contains(contents, "http://") || strings.Contains(contents, "https://") || strings.Contains(contents, "@import") {
			t.Errorf("%s contains an external resource reference", name)
		}
	}
	if regexp.MustCompile(`(?i)(?:fetch|import)\s*\(\s*["']https?://`).MatchString(vueJavaScript) {
		t.Error("Vue bundle contains an external network import")
	}
	if strings.Contains(javascript, "innerHTML") {
		t.Error("JavaScript uses innerHTML")
	}
	for _, required := range []string{"/api/v1/me/stats", "/api/v1/publications", "/metadata", "/entries?", "/thumbnail", "/download", "gfsTokenAPI", "gfsRecycleAPI", "gfsLibraryAPI", "gfsShareAPI", "gfsAdminAPI", "gfp_v2_", "gfs:session", "gfs:locale", "gfs:share-open", "gfs:resources-changed", "gfs:recycle-changed", "gfs:library-context", "gfs:admin-busy"} {
		if !strings.Contains(vueJavaScript, required) {
			t.Errorf("Vue bundle is missing integration contract %q", required)
		}
	}
	for _, forbidden := range []string{"localStorage", "sessionStorage", "document.cookie", "location.search", "location.hash"} {
		if strings.Contains(vueJavaScript, forbidden) {
			t.Errorf("Vue bundle contains forbidden browser sink %q", forbidden)
		}
	}
	for _, forbidden := range []string{"localStorage", "sessionStorage", "console.", "/bootstrap?", "location.search", "location.hash"} {
		if strings.Contains(javascript, forbidden) {
			t.Errorf("JavaScript contains forbidden setup-token sink %q", forbidden)
		}
	}

	for _, required := range []string{
		"/setup/status", "/bootstrap", "bootstrap_secret", "/auth/session", "/auth/login/begin", "/auth/login", "/auth/logout", "/api/v1/uploads/files",
		"/resources/", "/api/v1/folders", "/api/v1/resources", "/api/v1/tags", "/api/v1/shares", "/admin/listeners/http", "__Host-gfs_csrf", "gfs_insecure_http_csrf", "location.protocol", "multipart/form-data; boundary=", "XMLHttpRequest",
		"ENABLE_CLEARTEXT_HTTP_EXPOSURE_V1", "DISABLE_HTTP_AND_CONTINUE_VIA_HTTPS_V1", "contract_version", "desired_state", "expected_version", "current_password", "risk_confirmation",
	} {
		if !strings.Contains(javascript, required) {
			t.Errorf("JavaScript does not contain required API integration %q", required)
		}
	}
	if !strings.Contains(html, `id="usage-app"`) {
		t.Error("HTML is missing the Vue usage mount")
	}
	if !strings.Contains(html, `id="token-app"`) {
		t.Error("HTML is missing the Vue token mount")
	}
	if !strings.Contains(html, `id="upload-app"`) {
		t.Error("HTML is missing the Vue upload mount")
	}
	if !strings.Contains(html, `id="library-app"`) {
		t.Error("HTML is missing the Vue private-library mount")
	}
	if !strings.Contains(html, `id="recycle-app"`) {
		t.Error("HTML is missing the Vue recycle mount")
	}
	if !strings.Contains(html, `id="public-app"`) {
		t.Error("HTML is missing the Vue public catalog mount")
	}
	if !strings.Contains(javascript, `^\/r\/[A-Za-z0-9_-]{43}$`) {
		t.Error("legacy UI does not yield public detail routes to Vue")
	}
	if !strings.Contains(javascript, `^\/s\/gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$`) {
		t.Error("legacy UI does not yield canonical Share routes to Vue")
	}
	for _, required := range []string{`gfs:session`, `gfs:locale`, `gfs:share-open`, `gfs:locale-request`, `gfs:resources-changed`, `gfs:recycle-busy`, `gfs:library-busy`, `gfs:token-busy`, `gfs:upload-busy`, `gfs:admin-busy`, `gfsTokenAPI`, `gfsUploadAPI`, `gfsRecycleAPI`, `gfsLibraryAPI`, `gfsShareAPI`, `gfsAdminAPI`, `/api/v1/tokens`, `/api/v1/uploads/files`, `/api/v1/me/policy`, `/api/v1/shares`, `/api/v1/admin/stats`, `/api/v1/groups`, `/api/v1/users`, `X-Folder-ID`, `X-Resource-Title`, `state: "recycled", limit: "20"`} {
		if !strings.Contains(javascript, required) {
			t.Errorf("legacy UI is missing Vue integration event %q", required)
		}
	}

	for _, id := range []string{
		"setup-loading", "setup-view", "setup-form", "setup-username", "setup-password",
		"setup-password-confirm", "setup-token", "setup-button", "setup-status", "login-view",
	} {
		if !strings.Contains(html, `id="`+id+`"`) && !strings.Contains(vueJavaScript, `id: "`+id+`"`) {
			t.Errorf("assets are missing setup DOM element %q", id)
		}
	}
	if strings.Contains(html, `id="public-share-view"`) || strings.Contains(javascript, "publicShareToken") || strings.Contains(javascript, "initializePublicShare") {
		t.Error("legacy anonymous Share renderer was not removed")
	}
	if !strings.Contains(html, `id="share-app"`) {
		t.Error("HTML is missing the Vue Share management mount")
	}
	if !strings.Contains(html, `id="admin-app"`) {
		t.Error("HTML is missing the Vue admin management mount")
	}
	for _, forbidden := range []string{`id="share-dialog"`, `id="share-max-downloads"`} {
		if strings.Contains(html, forbidden) {
			t.Errorf("legacy authenticated Share DOM remains %q", forbidden)
		}
	}
	for _, id := range []string{"recycle-title", "recycle-list", "recycle-status", "refresh-recycle-button"} {
		if strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("legacy recycle bin DOM element remains %q", id)
		}
	}
	for _, id := range []string{"resources-title", "resource-status", "resource-list", "refresh-button", "load-more-button"} {
		if strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("legacy active Resource DOM element remains %q", id)
		}
	}
	for _, forbidden := range []string{"function renderResources", "function loadResources", "normalizeActiveResource", `api("/resources?`} {
		if strings.Contains(javascript, forbidden) {
			t.Errorf("legacy active Resource implementation remains %q", forbidden)
		}
	}
	for _, required := range []string{`root: function ()`, `listFolders: function (parentID)`, `listResources: function (query)`, `replaceResource: function (resourceID, input)`, `getPublication: function (resourceID)`, `publish: function (resourceID)`, `unpublish: function (publicationID)`, `republish: function (publicationID)`, `rotatePublication: function (publicationID)`, `listTags: function ()`, `deleteTag: function (tagID)`} {
		if !strings.Contains(javascript, required) {
			t.Errorf("private-library API bridge is missing contract %q", required)
		}
	}
	for _, required := range []string{`recycleMutation(resourceID, "restore")`, `recycleMutation(resourceID, "purge")`, `state: "recycled", limit: "20"`} {
		if !strings.Contains(javascript, required) {
			t.Errorf("legacy recycle API bridge is missing contract %q", required)
		}
	}
	if strings.Contains(javascript, `resources.deleteConfirm": "Permanently delete`) || strings.Contains(javascript, `resources.deleteConfirm": "确定要永久删除`) {
		t.Error("active Resource recycle action is mislabeled as permanent deletion")
	}
	for _, required := range []string{`policy: function ()`, `list: function (beforeID)`, `create: function (input)`, `revoke: function (shareID)`, `openFolderShares: function (folder)`, `expectedStatus: 200`, `libraryMutation("/api/v1/shares", "POST", input, 201`} {
		if !strings.Contains(javascript, required) {
			t.Errorf("authenticated Share API bridge is missing contract %q", required)
		}
	}
	for _, required := range []string{`stats: function ()`, `listGroups: function (beforeID)`, `createGroup: function (input)`, `replaceGroup: function (groupID, input)`, `deleteGroup: function (groupID)`, `listUsers: function (beforeID)`, `createUser: function (input)`, `setUserStatus: function (userID, status)`, `setUserGroup: function (userID, groupID)`, `getOverride: function (userID)`, `replaceOverride: function (userID, input)`, `clearOverride: function (userID)`} {
		if !strings.Contains(javascript, required) {
			t.Errorf("administrator API bridge is missing contract %q", required)
		}
	}
	for _, forbidden := range []string{"function renderShares", "function loadShares", "shareCollection", "normalizeShare", "oneTimeURL", "openShareDialog"} {
		if strings.Contains(javascript, forbidden) {
			t.Errorf("legacy authenticated Share implementation remains %q", forbidden)
		}
	}
	initialize := regexp.MustCompile(`(?s)async function initialize\(\) \{(.*?)\n  \}`).FindStringSubmatch(javascript)
	if len(initialize) != 2 {
		t.Fatal("initialize function was not found")
	}
	shareBranch := strings.Index(initialize[1], `^\/s\/gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$`)
	sessionBranch := strings.Index(initialize[1], `api("/setup/status")`)
	if shareBranch < 0 || sessionBranch < 0 || shareBranch > sessionBranch {
		t.Error("Vue Share capability routing does not run before setup and Session APIs")
	}
	for _, forbidden := range []string{`api("/resources/" + encodeURIComponent(resource.id) + "/shares`, `api("/shares/"`} {
		if strings.Contains(javascript, forbidden) {
			t.Errorf("JavaScript still calls removed legacy Share API %q", forbidden)
		}
	}
	if !strings.Contains(html, `id="auth-app"`) || !regexp.MustCompile(`(?s)id: "setup-token",.{0,120}type: "password"`).MatchString(vueJavaScript) || !strings.Contains(javascript, `gfs:auth-ready`) {
		t.Fatal("Vue authentication mount, readiness or password token input is missing")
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

func TestLocalizationAssetsAreCompleteAndChineseByDefault(t *testing.T) {
	html := string(indexHTML)
	javascript := string(appJS)
	vueJavaScript := string(vueJS)
	if !strings.Contains(html, `<html lang="zh-CN">`) || !strings.Contains(html, `<title>GFS 文件中转台</title>`) {
		t.Fatal("HTML is not Simplified Chinese by default")
	}
	for _, required := range []string{
		`id="language-switcher"`, `data-locale="zh-CN"`, `data-locale="en"`,
		`language-switcher language-switcher-inline`, `data-language-switcher`,
		`login.button`, `id="upload-app"`, `id="share-app"`,
		`data-i18n-aria-label="language.label"`, `applyLocale("zh-CN")`,
	} {
		if !strings.Contains(html+javascript+vueJavaScript, required) {
			t.Errorf("localization assets are missing %q", required)
		}
	}

	zhStart := strings.Index(javascript, `"zh-CN": {`)
	enStart := strings.Index(javascript, `"en": {`)
	tablesEnd := strings.Index(javascript, "\n  };\n  let locale")
	if zhStart < 0 || enStart <= zhStart || tablesEnd <= enStart {
		t.Fatal("translation tables do not have the expected closed structure")
	}
	keyPattern := regexp.MustCompile(`(?m)^\s{6}"([A-Za-z][A-Za-z0-9_.-]+)":`)
	collect := func(name, table string) map[string]bool {
		t.Helper()
		keys := make(map[string]bool)
		for _, match := range keyPattern.FindAllStringSubmatch(table, -1) {
			if keys[match[1]] {
				t.Errorf("%s translation table contains duplicate key %q", name, match[1])
			}
			keys[match[1]] = true
		}
		if len(keys) < 100 {
			t.Errorf("%s translation table has only %d keys", name, len(keys))
		}
		return keys
	}
	zhKeys := collect("zh-CN", javascript[zhStart:enStart])
	enKeys := collect("en", javascript[enStart:tablesEnd])
	for key := range zhKeys {
		if !enKeys[key] {
			t.Errorf("English translation table is missing %q", key)
		}
	}
	for key := range enKeys {
		if !zhKeys[key] {
			t.Errorf("Simplified Chinese translation table is missing %q", key)
		}
	}

	attributePattern := regexp.MustCompile(`\bdata-i18n(?:-aria-label|-runtime)?="([A-Za-z][A-Za-z0-9_.-]+)"`)
	for _, match := range attributePattern.FindAllStringSubmatch(html, -1) {
		if !zhKeys[match[1]] || !enKeys[match[1]] {
			t.Errorf("HTML localization key %q is not present in both tables", match[1])
		}
	}
	for _, required := range []string{
		"login.sessionEnded", "upload.completeWithID", "resources.deleteConfirm", "listener.enableRisk",
		"error.login_failed", "error.origin_rejected", "error.csrf_rejected", "error.commit_unknownWithID",
	} {
		if !zhKeys[required] || !enKeys[required] {
			t.Errorf("runtime localization key %q is not present in both tables", required)
		}
	}

	for _, forbidden := range []string{"localStorage", "sessionStorage", "document.cookie =", "location.search", "location.hash"} {
		if strings.Contains(javascript, forbidden) {
			t.Errorf("localization persists state through forbidden sink %q", forbidden)
		}
	}
	applyLocale := regexp.MustCompile(`(?s)function applyLocale\(nextLocale\) \{(.*?)\n  \}`).FindStringSubmatch(javascript)
	if len(applyLocale) != 2 {
		t.Fatal("applyLocale function was not found")
	}
	for _, forbidden := range []string{"renderResources()", "renderShares()", "renderHTTPListenerControl("} {
		if strings.Contains(applyLocale[1], forbidden) {
			t.Errorf("language switching rebuilds business controls through %q", forbidden)
		}
	}
	css := string(appCSS)
	if strings.Contains(css, ".system-note span {") || !strings.Contains(css, `.system-note > span[aria-hidden="true"]`) {
		t.Error("system-note indicator styling is not limited to the decorative span")
	}
	if !strings.Contains(vueJavaScript, "share-manager-dialog") || !strings.Contains(vueJavaScript, "gfs:locale-request") {
		t.Error("Vue Share controls do not contain an operable language switcher")
	}
	if strings.Contains(css, "flex-direction: column-reverse") {
		t.Error("mobile visual order disagrees with DOM focus order")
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
	if count := strings.Count(javascript, `authenticatedAPIRequest("/admin/listeners/http"`); count != 2 {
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
