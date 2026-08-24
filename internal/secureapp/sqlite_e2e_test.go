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
	"io"
	"math/rand"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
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

type blockingIntegrationRecorder struct {
	header  http.Header
	status  int
	body    bytes.Buffer
	started chan struct{}
	release <-chan struct{}
	once    sync.Once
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

func (w *blockingIntegrationRecorder) Header() http.Header { return w.header }

func (w *blockingIntegrationRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}

func (w *blockingIntegrationRecorder) Write(value []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	<-w.release
	return w.body.Write(value)
}

func TestSQLiteEndToEndSecureApplication(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	firstSession := loginSQLiteIntegration(t, stack)
	verifySessionRotation(t, stack.db, firstSession)
	verifyCrossManagerActorRejection(t, stack, firstSession)

	token := createSQLiteIntegrationToken(t, stack, firstSession)
	verifyBearerCannotManageSQLiteTokens(t, stack, token.raw, token.id)

	sessionPayload := []byte{0x00, 0xff, 0x10, 0x80, 'b', 'i', 'n', 'a', 'r', 'y', 0x00}
	sessionUpload := uploadSQLiteIntegrationWithSession(t, stack, firstSession, sessionPayload)
	verifyCommittedSQLiteUpload(t, stack, sessionUpload, sessionPayload, authn.AuthMethodSession, authn.SourceWeb)
	verifySQLiteResourceShareLifecycle(t, stack, firstSession, sessionUpload, sessionPayload)

	firstPayload := []byte("A quiet private note.\n")
	firstUpload := uploadSQLiteIntegration(t, stack, token.raw, firstPayload)
	verifyCommittedSQLiteUpload(t, stack, firstUpload, firstPayload, authn.AuthMethodAPIToken, authn.SourceAPI)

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

	secondPayload := []byte("The API credential remains independent.\n")
	secondUpload := uploadSQLiteIntegration(t, stack, token.raw, secondPayload)
	verifyCommittedSQLiteUpload(t, stack, secondUpload, secondPayload, authn.AuthMethodAPIToken, authn.SourceAPI)

	secondSession := loginSQLiteIntegration(t, stack)
	revoke := integrationRequest(http.MethodDelete, fmt.Sprintf("/auth/tokens/%d", token.id), nil)
	addIntegrationBrowserHeaders(revoke)
	revoke.AddCookie(&secondSession.cookie)
	revoke.Header.Set("X-CSRF-Token", secondSession.csrf)
	addIntegrationCSRFCookie(revoke, secondSession.csrf)
	requireIntegrationStatus(t, "token revoke", serve(stack.handler, revoke), http.StatusNoContent)

	verifyRejectedSQLiteTokenUpload(t, stack, token.raw, "session-revoked parent token")

	verifyAbsentSQLiteIntegrationRoutes(t, stack.handler)
	verifyCriticalSQLiteAuditHead(t, stack)
}

func TestSQLitePreIntakeRejectionIsAudited(t *testing.T) {
	stack := newSQLiteIntegrationStack(t)
	bootstrapSQLiteIntegration(t, stack)
	session := loginSQLiteIntegration(t, stack)
	token := createSQLiteIntegrationToken(t, stack, session)
	verifyPreIntakeRejectionAudit(t, stack, token.raw)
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
			token := createSQLiteIntegrationToken(t, stack, session)

			upload := integrationRequest(http.MethodPost, "/intakes", test.body())
			upload.ContentLength = int64(len(test.payload))
			upload.Header.Set("Content-Length", strconv.Itoa(len(test.payload)))
			upload.Header.Set("Authorization", "Bearer "+token.raw)
			upload.Header.Set("Content-Type", "text/plain")
			upload.Header.Set("Content-Disposition", fmt.Sprintf(`attachment; filename=%q`, test.filename))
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

func verifyPreIntakeRejectionAudit(t *testing.T, stack sqliteIntegrationStack, rawToken string) {
	t.Helper()
	rejected := integrationRequest(http.MethodPost, "/intakes", strings.NewReader("plain text"))
	rejected.ContentLength = -1
	rejected.Header.Set("Authorization", "Bearer "+rawToken)
	rejected.Header.Set("Content-Type", "text/plain")
	rejected.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	requireIntegrationStatus(t, "pre-intake rejection", serve(stack.handler, rejected), http.StatusLengthRequired)

	var count int64
	var method, source string
	if err := stack.db.QueryRow(`SELECT COUNT(*), MIN(auth_method), MIN(source_channel) FROM m1_audit_events WHERE action = 'upload.rejected' AND result = 'denied' AND reason = 'expected_size_required'`).Scan(&count, &method, &source); err != nil {
		t.Fatalf("read pre-intake rejection audit: %v", err)
	}
	if count != 1 || method != string(authn.AuthMethodAPIToken) || source != string(authn.SourceAPI) {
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
	if _, err := stack.db.Exec(`CREATE TRIGGER reject_http_token_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'token.create' BEGIN SELECT RAISE(ABORT, 'forced audit rejection'); END`); err != nil {
		t.Fatalf("create audit rejection trigger: %v", err)
	}
	triggerPresent := true
	t.Cleanup(func() {
		if triggerPresent {
			_, _ = stack.db.Exec(`DROP TRIGGER reject_http_token_audit`)
		}
	})

	create := integrationJSONRequest(t, http.MethodPost, "/auth/tokens", struct {
		Name      string        `json:"name"`
		Scopes    []authn.Scope `json:"scopes"`
		ExpiresAt time.Time     `json:"expires_at"`
	}{Name: "must-roll-back", Scopes: []authn.Scope{authn.ScopeUpload}, ExpiresAt: sqliteIntegrationTokenExpiry()})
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
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_api_tokens`).Scan(&tokenCount); err != nil {
		t.Fatalf("count API tokens after rollback: %v", err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'token.create'`).Scan(&tokenAuditCount); err != nil {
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
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m1_api_tokens`).Scan(&tokenCount); err != nil || tokenCount != 1 {
		t.Fatalf("API token count after removing failure trigger = %d, %v", tokenCount, err)
	}
}

func TestSQLiteDirectDualCookiesAndSessionsAreSchemeBound(t *testing.T) {
	const httpOrigin = "http://app.example"
	stack := newSQLiteIntegrationStackWithTransport(t, true, false)
	bootstrapSQLiteIntegration(t, stack)

	httpBegin := integrationRequestForOrigin(http.MethodPost, "/auth/login/begin", nil, httpOrigin)
	addIntegrationBrowserHeadersForOrigin(httpBegin, httpOrigin)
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
	addIntegrationBrowserHeadersForOrigin(httpLogin, httpOrigin)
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
	clock := func() time.Time {
		return time.Date(2026, 7, 26, 12, 0, 0, 123456000, time.UTC)
	}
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
	policy, err := httpsecurity.NewHostPolicy(httpsecurity.HostPolicyAllowlist, []string{"app.example"})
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
		db: db, manager: manager, foreignManager: foreignManager, handler: handler, intakeRoot: root,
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

	create := integrationJSONRequest(t, http.MethodPost, fmt.Sprintf("/resources/%d/shares", upload.ResourceID), struct{}{})
	addIntegrationBrowserHeaders(create)
	create.AddCookie(&owner.cookie)
	create.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(create, owner.csrf)
	createResult := serve(stack.handler, create)
	requireIntegrationStatus(t, "share creation", createResult, http.StatusCreated)
	var created struct {
		Share struct {
			ID int64 `json:"id"`
		} `json:"share"`
		ShareURL string `json:"share_url"`
	}
	decodeIntegrationResponse(t, createResult, &created)
	parsedShareURL, err := url.Parse(created.ShareURL)
	shareToken := strings.TrimPrefix(parsedShareURL.EscapedPath(), "/s/")
	shareToken, unescapeErr := url.PathUnescape(shareToken)
	if created.Share.ID <= 0 || err != nil || unescapeErr != nil || parsedShareURL.Scheme+"://"+parsedShareURL.Host != sqliteIntegrationOrigin || shareToken == "" || created.ShareURL != sqliteIntegrationOrigin+"/s/"+url.PathEscape(shareToken) {
		t.Fatalf("created share = %#v", created)
	}

	shares := integrationRequest(http.MethodGet, fmt.Sprintf("/resources/%d/shares?limit=20", upload.ResourceID), nil)
	shares.AddCookie(&owner.cookie)
	sharesResult := serve(stack.handler, shares)
	requireIntegrationStatus(t, "share list", sharesResult, http.StatusOK)
	if strings.Contains(sharesResult.Body.String(), shareToken) || strings.Contains(sharesResult.Body.String(), "\"token\"") {
		t.Fatal("share list exposed a raw share token")
	}
	var sharePage authn.SharePage
	decodeIntegrationResponse(t, sharesResult, &sharePage)
	if len(sharePage.Shares) != 1 || sharePage.Shares[0].ID != created.Share.ID || sharePage.HasMore || sharePage.NextBeforeID != 0 {
		t.Fatalf("share page = %+v", sharePage)
	}

	shared := integrationRequest(http.MethodGet, "/s/"+url.PathEscape(shareToken), nil)
	shared.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "ignored-invalid-cookie"})
	releaseDownload := make(chan struct{})
	sharedResult := &blockingIntegrationRecorder{header: make(http.Header), started: make(chan struct{}), release: releaseDownload}
	sharedDone := make(chan struct{})
	go func() {
		stack.handler.ServeHTTP(sharedResult, shared)
		close(sharedDone)
	}()
	waitForTestSignal(t, sharedResult.started, "anonymous shared download did not begin streaming")

	revoke := integrationRequest(http.MethodDelete, fmt.Sprintf("/shares/%d", created.Share.ID), nil)
	addIntegrationBrowserHeaders(revoke)
	revoke.AddCookie(&owner.cookie)
	revoke.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(revoke, owner.csrf)
	requireIntegrationStatus(t, "share revoke", serve(stack.handler, revoke), http.StatusNoContent)
	requireIntegrationStatus(t, "revoked anonymous share", serve(stack.handler, integrationRequest(http.MethodGet, "/s/"+url.PathEscape(shareToken), nil)), http.StatusNotFound)
	close(releaseDownload)
	waitForTestSignal(t, sharedDone, "authorized Share download did not finish after revocation")
	if sharedResult.status != http.StatusOK || !bytes.Equal(sharedResult.body.Bytes(), payload) || sharedResult.header.Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("in-flight revoked Share download = %d body_match=%v headers=%v", sharedResult.status, bytes.Equal(sharedResult.body.Bytes(), payload), sharedResult.header)
	}

	remove := integrationRequest(http.MethodDelete, fmt.Sprintf("/resources/%d", upload.ResourceID), nil)
	addIntegrationBrowserHeaders(remove)
	remove.AddCookie(&owner.cookie)
	remove.Header.Set("X-CSRF-Token", owner.csrf)
	addIntegrationCSRFCookie(remove, owner.csrf)
	requireIntegrationStatus(t, "resource delete", serve(stack.handler, remove), http.StatusNoContent)
	deleted := integrationRequest(http.MethodGet, fmt.Sprintf("/resources/%d", upload.ResourceID), nil)
	deleted.AddCookie(&owner.cookie)
	requireIntegrationStatus(t, "deleted resource", serve(stack.handler, deleted), http.StatusNotFound)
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
	if !bytes.Equal(result.Body.Bytes(), payload) || result.Header().Get("Content-Type") != "application/octet-stream" || result.Header().Get("Content-Length") != strconv.Itoa(len(payload)) || result.Header().Get("Cache-Control") != "no-store" || result.Header().Get("X-Content-Type-Options") != "nosniff" || result.Header().Get("Referrer-Policy") != "no-referrer" || result.Header().Get("Content-Security-Policy") != httpsecurity.ContentSecurityPolicy {
		t.Fatalf("download body/headers invalid: body_match=%v headers=%v", bytes.Equal(result.Body.Bytes(), payload), result.Header())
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
	create := integrationJSONRequest(t, http.MethodPost, "/auth/tokens", struct {
		Name      string        `json:"name"`
		Scopes    []authn.Scope `json:"scopes"`
		ExpiresAt time.Time     `json:"expires_at"`
	}{Name: "secureapp-e2e", Scopes: []authn.Scope{authn.ScopeUpload}, ExpiresAt: sqliteIntegrationTokenExpiry()})
	addIntegrationBrowserHeaders(create)
	create.AddCookie(&session.cookie)
	create.Header.Set("X-CSRF-Token", session.csrf)
	addIntegrationCSRFCookie(create, session.csrf)
	result := serve(stack.handler, create)
	requireIntegrationStatus(t, "browser token creation", result, http.StatusCreated)
	var response struct {
		Token    string `json:"token"`
		Metadata struct {
			ID     int64         `json:"id"`
			Scopes []authn.Scope `json:"scopes"`
		} `json:"metadata"`
	}
	decodeIntegrationResponse(t, result, &response)
	if response.Metadata.ID <= 0 || len(response.Token) != len("gfp_v1_")+22+1+43 || !strings.HasPrefix(response.Token, "gfp_v1_") {
		t.Fatal("token creation did not return a canonical raw gfp credential and positive ID")
	}
	scopes := make(map[authn.Scope]bool, len(response.Metadata.Scopes))
	for _, scope := range response.Metadata.Scopes {
		scopes[scope] = true
	}
	if len(scopes) != 1 || !scopes[authn.ScopeUpload] {
		t.Fatalf("token creation scopes = %v", response.Metadata.Scopes)
	}
	return integrationToken{raw: response.Token, id: response.Metadata.ID}
}

func verifyBearerCannotManageSQLiteTokens(t *testing.T, stack sqliteIntegrationStack, rawToken string, tokenID int64) {
	t.Helper()
	create := integrationJSONRequest(t, http.MethodPost, "/auth/tokens", struct {
		Name      string        `json:"name"`
		Scopes    []authn.Scope `json:"scopes"`
		ExpiresAt time.Time     `json:"expires_at"`
	}{Name: "secureapp-bearer-child", Scopes: []authn.Scope{authn.ScopeUpload}, ExpiresAt: sqliteIntegrationTokenExpiry()})
	create.Header.Set("Authorization", "Bearer "+rawToken)
	result := serve(stack.handler, create)
	requireIntegrationStatus(t, "bearer token creation", result, http.StatusUnauthorized)
	revoke := integrationRequest(http.MethodDelete, fmt.Sprintf("/auth/tokens/%d", tokenID), nil)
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
	_, err = stack.foreignManager.CreateToken(context.Background(), principal.Actor, authn.CreateTokenRequest{
		Name: "foreign-actor-must-fail", Scopes: []authn.Scope{authn.ScopeUpload}, ExpiresAt: sqliteIntegrationTokenExpiry(),
		Audit: authn.AuditMetadata{RequestID: "secureapp-cross-manager", Source: authn.SourceWeb},
	})
	if !errors.Is(err, authn.ErrUnauthenticated) {
		t.Fatalf("cross-manager CreateToken() error = %v, want ErrUnauthenticated", err)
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
		"install.bootstrap": 1,
		"session.login":     3,
		"session.logout":    1,
		"token.create":      1,
		"token.revoke":      1,
		"upload.committed":  3,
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
