package secureapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
)

type fakeAuth struct {
	bootstrap      func(context.Context, authn.BootstrapNetworkRequest) (authn.User, error)
	begin          func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error)
	login          func(context.Context, authn.LoginRequest) (authn.SessionCredentials, error)
	recordDenial   func(context.Context, authn.AuthenticationDenialRequest) error
	authSession    func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error)
	verifyCSRF     func(context.Context, authn.Actor, string) error
	logout         func(context.Context, authn.Actor, authn.AuditMetadata) error
	authToken      func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error)
	createToken    func(context.Context, authn.Actor, authn.CreateTokenRequest) (authn.TokenCredentials, error)
	revokeToken    func(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	changePassword func(context.Context, authn.Actor, authn.ChangePasswordRequest) (authn.SessionCredentials, error)
	createUser     func(context.Context, authn.Actor, authn.CreateUserRequest) (authn.User, error)
	resetPassword  func(context.Context, authn.Actor, authn.ResetUserPasswordRequest) error
	revokeUser     func(context.Context, authn.Actor, authn.UserMutationRequest) error
	setRole        func(context.Context, authn.Actor, authn.SetUserRoleRequest) (authn.SessionCredentials, error)
	setStatus      func(context.Context, authn.Actor, authn.SetUserStatusRequest) (authn.SessionCredentials, error)
	requireReset   func(context.Context, authn.Actor, authn.UserMutationRequest) error
	invalidateAll  func(context.Context, authn.Actor, authn.AuditMetadata) (int64, error)
	listResources  func(context.Context, authn.Actor, int64, int) (authn.ResourcePage, error)
	getResource    func(context.Context, authn.Actor, int64) (authn.Resource, error)
	deleteResource func(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	listShares     func(context.Context, authn.Actor, int64) ([]authn.Share, error)
	createShare    func(context.Context, authn.Actor, int64, *time.Time, authn.AuditMetadata) (authn.ShareCredentials, error)
	revokeShare    func(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	resolveShare   func(context.Context, string) (authn.Resource, error)
	bootstrapCalls int
	beginCalls     int
	loginCalls     int
	sessionCalls   int
	tokenCalls     int
}

func (f *fakeAuth) BootstrapNetwork(ctx context.Context, request authn.BootstrapNetworkRequest) (authn.User, error) {
	f.bootstrapCalls++
	if f.bootstrap != nil {
		return f.bootstrap(ctx, request)
	}
	return authn.User{}, authn.ErrInternal
}

func (f *fakeAuth) BeginLogin(ctx context.Context, metadata authn.AuditMetadata) (authn.SessionCredentials, error) {
	f.beginCalls++
	if f.begin != nil {
		return f.begin(ctx, metadata)
	}
	return authn.SessionCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) Login(ctx context.Context, request authn.LoginRequest) (authn.SessionCredentials, error) {
	f.loginCalls++
	if f.login != nil {
		return f.login(ctx, request)
	}
	return authn.SessionCredentials{}, authn.ErrInvalidCredentials
}

func (f *fakeAuth) RecordAuthenticationDenial(ctx context.Context, request authn.AuthenticationDenialRequest) error {
	if f.recordDenial != nil {
		return f.recordDenial(ctx, request)
	}
	return nil
}

func (f *fakeAuth) AuthenticateSession(ctx context.Context, raw string, metadata authn.AuditMetadata) (authn.SessionPrincipal, error) {
	f.sessionCalls++
	if f.authSession != nil {
		return f.authSession(ctx, raw, metadata)
	}
	return authn.SessionPrincipal{}, authn.ErrUnauthenticated
}

func (f *fakeAuth) VerifyCSRF(ctx context.Context, actor authn.Actor, token string) error {
	if f.verifyCSRF != nil {
		return f.verifyCSRF(ctx, actor, token)
	}
	return nil
}

func (f *fakeAuth) Logout(ctx context.Context, actor authn.Actor, metadata authn.AuditMetadata) error {
	if f.logout != nil {
		return f.logout(ctx, actor, metadata)
	}
	return nil
}

func (f *fakeAuth) AuthenticateToken(ctx context.Context, raw string, metadata authn.AuditMetadata, scopes ...authn.Scope) (authn.TokenPrincipal, error) {
	f.tokenCalls++
	if f.authToken != nil {
		return f.authToken(ctx, raw, metadata, scopes...)
	}
	return authn.TokenPrincipal{}, authn.ErrUnauthenticated
}

func (f *fakeAuth) CreateToken(ctx context.Context, actor authn.Actor, request authn.CreateTokenRequest) (authn.TokenCredentials, error) {
	if f.createToken != nil {
		return f.createToken(ctx, actor, request)
	}
	return authn.TokenCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) RevokeToken(ctx context.Context, actor authn.Actor, tokenID int64, metadata authn.AuditMetadata) error {
	if f.revokeToken != nil {
		return f.revokeToken(ctx, actor, tokenID, metadata)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) ChangePassword(ctx context.Context, actor authn.Actor, request authn.ChangePasswordRequest) (authn.SessionCredentials, error) {
	if f.changePassword != nil {
		return f.changePassword(ctx, actor, request)
	}
	return authn.SessionCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) CreateUser(ctx context.Context, actor authn.Actor, request authn.CreateUserRequest) (authn.User, error) {
	if f.createUser != nil {
		return f.createUser(ctx, actor, request)
	}
	return authn.User{}, authn.ErrInternal
}

func (f *fakeAuth) ResetPassword(ctx context.Context, actor authn.Actor, request authn.ResetUserPasswordRequest) error {
	if f.resetPassword != nil {
		return f.resetPassword(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) RevokeUserCredentials(ctx context.Context, actor authn.Actor, request authn.UserMutationRequest) error {
	if f.revokeUser != nil {
		return f.revokeUser(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) SetUserRole(ctx context.Context, actor authn.Actor, request authn.SetUserRoleRequest) (authn.SessionCredentials, error) {
	if f.setRole != nil {
		return f.setRole(ctx, actor, request)
	}
	return authn.SessionCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) SetUserStatus(ctx context.Context, actor authn.Actor, request authn.SetUserStatusRequest) (authn.SessionCredentials, error) {
	if f.setStatus != nil {
		return f.setStatus(ctx, actor, request)
	}
	return authn.SessionCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) RequirePasswordReset(ctx context.Context, actor authn.Actor, request authn.UserMutationRequest) error {
	if f.requireReset != nil {
		return f.requireReset(ctx, actor, request)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) InvalidateAllSessions(ctx context.Context, actor authn.Actor, metadata authn.AuditMetadata) (int64, error) {
	if f.invalidateAll != nil {
		return f.invalidateAll(ctx, actor, metadata)
	}
	return 0, authn.ErrInternal
}

func (f *fakeAuth) ListResources(ctx context.Context, actor authn.Actor, beforeID int64, limit int) (authn.ResourcePage, error) {
	if f.listResources != nil {
		return f.listResources(ctx, actor, beforeID, limit)
	}
	return authn.ResourcePage{}, authn.ErrInternal
}

func (f *fakeAuth) GetResource(ctx context.Context, actor authn.Actor, resourceID int64) (authn.Resource, error) {
	if f.getResource != nil {
		return f.getResource(ctx, actor, resourceID)
	}
	return authn.Resource{}, authn.ErrInternal
}

func (f *fakeAuth) DeleteResource(ctx context.Context, actor authn.Actor, resourceID int64, metadata authn.AuditMetadata) error {
	if f.deleteResource != nil {
		return f.deleteResource(ctx, actor, resourceID, metadata)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) ListShares(ctx context.Context, actor authn.Actor, resourceID int64) ([]authn.Share, error) {
	if f.listShares != nil {
		return f.listShares(ctx, actor, resourceID)
	}
	return nil, authn.ErrInternal
}

func (f *fakeAuth) CreateShare(ctx context.Context, actor authn.Actor, resourceID int64, expiresAt *time.Time, metadata authn.AuditMetadata) (authn.ShareCredentials, error) {
	if f.createShare != nil {
		return f.createShare(ctx, actor, resourceID, expiresAt, metadata)
	}
	return authn.ShareCredentials{}, authn.ErrInternal
}

func (f *fakeAuth) RevokeShare(ctx context.Context, actor authn.Actor, shareID int64, metadata authn.AuditMetadata) error {
	if f.revokeShare != nil {
		return f.revokeShare(ctx, actor, shareID, metadata)
	}
	return authn.ErrInternal
}

func (f *fakeAuth) ResolveShare(ctx context.Context, token string) (authn.Resource, error) {
	if f.resolveShare != nil {
		return f.resolveShare(ctx, token)
	}
	return authn.Resource{}, authn.ErrNotFound
}

type fakeIntake struct {
	upload          func(context.Context, intake.Request) (intake.Result, error)
	recordRejection func(context.Context, intake.Principal, error) error
	openBlob        func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error)
	rejections      []error
}

func (f *fakeIntake) Upload(ctx context.Context, request intake.Request) (intake.Result, error) {
	if f.upload != nil {
		return f.upload(ctx, request)
	}
	return intake.Result{}, intake.ErrStore
}

func (f *fakeIntake) RecordRejection(ctx context.Context, principal intake.Principal, reason error) error {
	f.rejections = append(f.rejections, reason)
	if f.recordRejection != nil {
		return f.recordRejection(ctx, principal, reason)
	}
	return nil
}

func (f *fakeIntake) OpenVerifiedBlob(ctx context.Context, descriptor intake.BlobDescriptor) (intake.VerifiedBlob, error) {
	if f.openBlob != nil {
		return f.openBlob(ctx, descriptor)
	}
	return nil, intake.ErrVerification
}

func validOptions(t *testing.T, authentication *fakeAuth, uploads *fakeIntake) Options {
	t.Helper()
	origin, err := httpsecurity.NewOriginValidator("https://app.example")
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := httpsecurity.NewTrustedProxyEvaluator(nil)
	if err != nil {
		t.Fatal(err)
	}
	return Options{
		Auth: authentication, Intake: uploads, OriginValidator: origin,
		TrustedProxyEvaluator: proxy, RequestIDRandom: bytes.NewReader(bytes.Repeat([]byte{1}, 64<<10)),
		MaxUploadBytes: 1024, PublicOrigin: "https://app.example", Ready: func(context.Context) error { return nil },
	}
}

func newHandler(t *testing.T, authentication *fakeAuth, uploads *fakeIntake) http.Handler {
	t.Helper()
	handler, err := New(validOptions(t, authentication, uploads))
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func request(method, path string, body io.Reader) *http.Request {
	r := httptest.NewRequest(method, "https://app.example"+path, body)
	r.RemoteAddr = "192.0.2.10:1234"
	return r
}

func browser(r *http.Request) {
	r.Header.Set("Origin", "https://app.example")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if csrf := r.Header.Get("X-CSRF-Token"); csrf != "" {
		r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: csrf})
	}
}

func serve(handler http.Handler, r *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, r)
	return recorder
}

func waitForTestSignal(t *testing.T, signal <-chan struct{}, failure string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatal(failure)
	}
}

func assertSecurityHeaders(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	want := map[string]string{
		"Cache-Control":                "no-store",
		"Strict-Transport-Security":    httpsecurity.StrictTransportPolicy,
		"X-Content-Type-Options":       "nosniff",
		"Content-Security-Policy":      httpsecurity.ContentSecurityPolicy,
		"Cross-Origin-Resource-Policy": "same-origin",
		"Referrer-Policy":              "no-referrer",
	}
	for name, value := range want {
		if got := response.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	for name := range response.Header() {
		if strings.HasPrefix(strings.ToLower(name), "access-control-") {
			t.Errorf("unexpected CORS header %s", name)
		}
	}
}

func TestNewValidatesOptions(t *testing.T) {
	base := validOptions(t, &fakeAuth{}, &fakeIntake{})
	tests := []struct {
		name   string
		mutate func(*Options)
	}{
		{"auth", func(o *Options) { o.Auth = nil }},
		{"intake", func(o *Options) { o.Intake = nil }},
		{"origin", func(o *Options) { o.OriginValidator = nil }},
		{"proxy", func(o *Options) { o.TrustedProxyEvaluator = nil }},
		{"random", func(o *Options) { o.RequestIDRandom = nil }},
		{"public origin", func(o *Options) { o.PublicOrigin = "" }},
		{"public origin mismatch", func(o *Options) { o.PublicOrigin = "https://other.example" }},
		{"ready", func(o *Options) { o.Ready = nil }},
		{"zero clock", func(o *Options) { o.Clock = func() time.Time { return time.Time{} } }},
		{"negative max", func(o *Options) { o.MaxUploadBytes = -1 }},
		{"raised max", func(o *Options) { o.MaxUploadBytes = intake.HardMaxFileSize + 1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := base
			test.mutate(&options)
			if _, err := New(options); err == nil {
				t.Fatal("New() error = nil")
			}
		})
	}
	base.MaxUploadBytes = 0
	if _, err := New(base); err != nil {
		t.Fatalf("New() default max: %v", err)
	}
}

func TestRouteInventoryAndBoundary(t *testing.T) {
	handler := newHandler(t, &fakeAuth{}, &fakeIntake{})

	health := request(http.MethodGet, "/healthz", nil)
	health.Header.Set(httpsecurity.RequestIDHeader, "attacker-controlled")
	response := serve(handler, health)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("health = %d %q", response.Code, response.Body.String())
	}
	assertSecurityHeaders(t, response)
	if got := response.Header().Get(httpsecurity.RequestIDHeader); got == "" || got == "attacker-controlled" {
		t.Fatalf("replacement request ID = %q", got)
	}

	required := []struct{ method, path string }{
		{http.MethodGet, "/readyz"}, {http.MethodGet, "/auth/session"},
		{http.MethodPost, "/bootstrap"}, {http.MethodPost, "/auth/login/begin"},
		{http.MethodPost, "/auth/login"}, {http.MethodPost, "/auth/logout"},
		{http.MethodPut, "/auth/password"}, {http.MethodPost, "/auth/sessions/invalidate-all"},
		{http.MethodPost, "/auth/tokens"}, {http.MethodDelete, "/auth/tokens/1"},
		{http.MethodPost, "/users"}, {http.MethodPut, "/users/1/password"},
		{http.MethodPut, "/users/1/role"}, {http.MethodPut, "/users/1/status"},
		{http.MethodPut, "/users/1/reset-required"}, {http.MethodPost, "/users/1/credentials/revoke"},
		{http.MethodPost, "/intakes"}, {http.MethodGet, "/resources"},
		{http.MethodGet, "/resources/1"}, {http.MethodGet, "/resources/1/download"},
		{http.MethodDelete, "/resources/1"}, {http.MethodGet, "/resources/1/shares"},
		{http.MethodPost, "/resources/1/shares"}, {http.MethodDelete, "/shares/1"},
	}
	for _, route := range required {
		result := serve(handler, request(route.method, route.path, nil))
		if result.Code == http.StatusNotFound {
			t.Errorf("required route %s %s returned 404", route.method, route.path)
		}
		assertSecurityHeaders(t, result)
	}
	if methods := allowedMethods("/s/gfs_v1_token"); len(methods) != 1 || methods[0] != http.MethodGet {
		t.Fatalf("anonymous share route methods = %v", methods)
	}

	legacy := []string{"/status", "/login", "/logout", "/api/file", "/api/image", "/api/v1/file", "/upload", "/upload/x", "/image", "/image/x", "/explorer", "/video", "/healthz/", "/Healthz", "/auth//login"}
	for _, path := range legacy {
		result := serve(handler, request(http.MethodGet, path, nil))
		if result.Code != http.StatusNotFound || result.Header().Get("Location") != "" {
			t.Errorf("GET %s = %d Location %q", path, result.Code, result.Header().Get("Location"))
		}
	}

	for _, method := range []string{http.MethodHead, http.MethodOptions} {
		result := serve(handler, request(method, "/healthz", nil))
		if result.Code != http.StatusMethodNotAllowed || result.Header().Get("Location") != "" {
			t.Errorf("%s /healthz = %d Location %q", method, result.Code, result.Header().Get("Location"))
		}
		assertSecurityHeaders(t, result)
	}

	for name, r := range map[string]*http.Request{
		"query": request(http.MethodGet, "/healthz?x=1", nil),
		"range": request(http.MethodGet, "/healthz", nil),
	} {
		if name == "range" {
			r.Header.Set("Range", "bytes=0-1")
		}
		result := serve(handler, r)
		if result.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d", name, result.Code)
		}
	}

	insecure := httptest.NewRequest(http.MethodPost, "http://app.example/bootstrap", nil)
	insecure.RemoteAddr = "192.0.2.10:1234"
	if result := serve(handler, insecure); result.Code != http.StatusUpgradeRequired {
		t.Errorf("insecure status = %d", result.Code)
	}
	badRemote := request(http.MethodGet, "/healthz", nil)
	badRemote.RemoteAddr = "malformed"
	if result := serve(handler, badRemote); result.Code != http.StatusBadRequest {
		t.Errorf("malformed remote status = %d", result.Code)
	}

	proxy, err := httpsecurity.NewTrustedProxyEvaluator([]string{"192.0.2.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	options := validOptions(t, &fakeAuth{}, &fakeIntake{})
	options.TrustedProxyEvaluator = proxy
	proxied, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	malformed := request(http.MethodGet, "/healthz", nil)
	malformed.Header.Set("Forwarded", "for=bad, for=worse")
	if result := serve(proxied, malformed); result.Code != http.StatusBadRequest {
		t.Errorf("malformed forwarding status = %d", result.Code)
	}
}

func TestUIReadinessAndResourceQueryPolicy(t *testing.T) {
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		listResources: func(_ context.Context, _ authn.Actor, beforeID int64, limit int) (authn.ResourcePage, error) {
			if beforeID != 9 || limit != 3 {
				t.Fatalf("resource page = before %d limit %d", beforeID, limit)
			}
			return authn.ResourcePage{Resources: []authn.Resource{{ID: 8, OriginalFilename: "public.txt"}}}, nil
		},
	}
	options := validOptions(t, authentication, &fakeIntake{})
	readyErr := error(nil)
	options.Ready = func(context.Context) error { return readyErr }
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct{ path, contentType string }{
		{path: "/", contentType: "text/html; charset=utf-8"},
		{path: "/assets/app.css", contentType: "text/css; charset=utf-8"},
		{path: "/assets/app.js", contentType: "text/javascript; charset=utf-8"},
	} {
		result := serve(handler, request(http.MethodGet, test.path, nil))
		if result.Code != http.StatusOK || result.Header().Get("Content-Type") != test.contentType || result.Header().Get(httpsecurity.RequestIDHeader) == "" {
			t.Fatalf("GET %s = %d Content-Type %q Request-ID %q", test.path, result.Code, result.Header().Get("Content-Type"), result.Header().Get(httpsecurity.RequestIDHeader))
		}
		csp := result.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") || result.Header().Get("Strict-Transport-Security") != httpsecurity.StrictTransportPolicy {
			t.Fatalf("UI security headers for %s: CSP=%q HSTS=%q", test.path, csp, result.Header().Get("Strict-Transport-Security"))
		}
	}
	if result := serve(handler, request(http.MethodGet, "/?x=1", nil)); result.Code != http.StatusBadRequest {
		t.Fatalf("UI query status = %d", result.Code)
	}
	if result := serve(handler, request(http.MethodGet, "/readyz", nil)); result.Code != http.StatusNoContent {
		t.Fatalf("ready status = %d body=%s", result.Code, result.Body.String())
	}
	readyErr = errors.New("private database path")
	result := serve(handler, request(http.MethodGet, "/readyz", nil))
	assertErrorEnvelope(t, result, http.StatusServiceUnavailable, "service_unavailable", "service is not ready")
	if strings.Contains(result.Body.String(), "database") {
		t.Fatalf("readiness leaked internal error: %s", result.Body.String())
	}

	valid := request(http.MethodGet, "/resources?before_id=9&limit=3", nil)
	valid.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	if result := serve(handler, valid); result.Code != http.StatusOK || strings.Contains(result.Body.String(), "storage_key") {
		t.Fatalf("valid resource query = %d %s", result.Code, result.Body.String())
	}
	for _, query := range []string{
		"?", "?before_id=", "?before_id=0", "?before_id=01", "?before_id=1&before_id=2",
		"?limit=0", "?limit=101", "?limit=01", "?unknown=1", "?before_id=1%30",
	} {
		r := request(http.MethodGet, "/resources"+query, nil)
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
		if result := serve(handler, r); result.Code != http.StatusBadRequest {
			t.Errorf("resource query %q = %d body=%s", query, result.Code, result.Body.String())
		}
	}
}

func TestSessionRecoveryRequiresVerifiedCSRFCookie(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	verified := ""
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{
				UserID: 4, Username: "owner", Role: authn.RoleUser,
				IdleExpiresAt: now.Add(time.Minute), AbsoluteExpiresAt: now.Add(time.Hour),
			}, nil
		},
		verifyCSRF: func(_ context.Context, _ authn.Actor, token string) error {
			verified = token
			if token != "recovered-csrf" {
				return authn.ErrCSRF
			}
			return nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})
	r := request(http.MethodGet, "/auth/session", nil)
	r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	r.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "recovered-csrf"})
	result := serve(handler, r)
	if result.Code != http.StatusOK || verified != "recovered-csrf" || !strings.Contains(result.Body.String(), `"username":"owner"`) || !strings.Contains(result.Body.String(), "absolute_expires_at") {
		t.Fatalf("session recovery = %d verified=%q body=%s", result.Code, verified, result.Body.String())
	}

	for _, cookies := range [][]http.Cookie{
		{{Name: authn.SessionCookieName, Value: "session"}},
		{{Name: authn.SessionCookieName, Value: "session"}, {Name: csrfCookieName, Value: "wrong"}},
		{{Name: authn.SessionCookieName, Value: "session"}, {Name: csrfCookieName, Value: "recovered-csrf"}, {Name: csrfCookieName, Value: "duplicate"}},
	} {
		r := request(http.MethodGet, "/auth/session", nil)
		for index := range cookies {
			r.AddCookie(&cookies[index])
		}
		if result := serve(handler, r); result.Code != http.StatusUnauthorized {
			t.Errorf("invalid recovery cookies %#v = %d body=%s", cookies, result.Code, result.Body.String())
		}
	}
}

type gatedBlob struct {
	first       []byte
	second      []byte
	release     <-chan struct{}
	firstServed bool
	closed      bool
}

func (b *gatedBlob) Read(destination []byte) (int, error) {
	if !b.firstServed {
		b.firstServed = true
		return copy(destination, b.first), nil
	}
	if len(b.second) == 0 {
		return 0, io.EOF
	}
	<-b.release
	n := copy(destination, b.second)
	b.second = b.second[n:]
	return n, nil
}

func (b *gatedBlob) Close() error { b.closed = true; return nil }
func (b *gatedBlob) Size() int64  { return int64(len(b.first) + len(b.second)) }

type firstWriteRecorder struct {
	header     http.Header
	status     int
	body       bytes.Buffer
	firstWrite chan struct{}
	once       sync.Once
}

func (w *firstWriteRecorder) Header() http.Header { return w.header }
func (w *firstWriteRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *firstWriteRecorder) Write(value []byte) (int, error) {
	n, err := w.body.Write(value)
	w.once.Do(func() { close(w.firstWrite) })
	return n, err
}

func TestResourceDownloadStreamsWithSafeHeadersAndConcealsAccess(t *testing.T) {
	release := make(chan struct{})
	blob := &gatedBlob{first: []byte("abc"), second: []byte("def"), release: release}
	resource := authn.Resource{
		ID: 7, OwnerID: 4, OriginalFilename: "report, final.txt", ContentType: "text/plain", Size: 6,
		SHA256: strings.Repeat("a", 64), Status: authn.ResourceStatusActive,
		StorageKey: strings.Repeat("b", 64), ArtifactID: strings.Repeat("c", 64), ArtifactIdentity: strings.Repeat("d", 48),
	}
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		getResource: func(_ context.Context, _ authn.Actor, resourceID int64) (authn.Resource, error) {
			if resourceID != resource.ID {
				return authn.Resource{}, authn.ErrNotFound
			}
			return resource, nil
		},
	}
	uploads := &fakeIntake{openBlob: func(_ context.Context, descriptor intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		if descriptor.StorageKey != resource.StorageKey || descriptor.ArtifactID != resource.ArtifactID || descriptor.ArtifactIdentity != resource.ArtifactIdentity || descriptor.Size != resource.Size || descriptor.SHA256 != resource.SHA256 {
			t.Fatalf("blob descriptor = %#v", descriptor)
		}
		return blob, nil
	}}
	handler := newHandler(t, authentication, uploads)
	r := request(http.MethodGet, "/resources/7/download", nil)
	r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	recorder := &firstWriteRecorder{header: make(http.Header), firstWrite: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(recorder, r)
		close(done)
	}()
	waitForTestSignal(t, recorder.firstWrite, "download was buffered until the blob finished")
	if recorder.body.String() != "abc" {
		t.Fatalf("first streamed bytes = %q", recorder.body.String())
	}
	close(release)
	waitForTestSignal(t, done, "download did not finish")
	if recorder.status != http.StatusOK || recorder.body.String() != "abcdef" || !blob.closed {
		t.Fatalf("download = status %d body %q closed=%v", recorder.status, recorder.body.String(), blob.closed)
	}
	wantHeaders := map[string]string{
		"Content-Type": "application/octet-stream", "Content-Length": "6", "Cache-Control": "no-store",
		"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		"Content-Security-Policy": httpsecurity.ContentSecurityPolicy,
	}
	for name, want := range wantHeaders {
		if got := recorder.header.Get(name); got != want {
			t.Errorf("download %s = %q, want %q", name, got, want)
		}
	}
	disposition, params, err := mime.ParseMediaType(recorder.header.Get("Content-Disposition"))
	if err != nil || disposition != "attachment" || params["filename"] != resource.OriginalFilename {
		t.Fatalf("Content-Disposition = %q parsed=%q %#v err=%v", recorder.header.Get("Content-Disposition"), disposition, params, err)
	}

	authentication.getResource = func(context.Context, authn.Actor, int64) (authn.Resource, error) {
		return authn.Resource{}, authn.ErrPermissionDenied
	}
	concealed := request(http.MethodGet, "/resources/7", nil)
	concealed.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "session"})
	assertErrorEnvelope(t, serve(handler, concealed), http.StatusNotFound, "not_found", "resource was not found")
}

func TestDirectPanicRecoveryBeforeAndAfterCommit(t *testing.T) {
	for _, test := range []struct {
		name       string
		handler    http.Handler
		wantStatus int
		wantBody   string
		wantAbort  bool
	}{
		{
			name: "before commit", wantStatus: http.StatusInternalServerError,
			handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("private path") }),
		},
		{
			name: "after commit", wantStatus: http.StatusOK, wantBody: "abc", wantAbort: true,
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Length", "6")
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("abc"))
				panic("private path")
			}),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			random := bytes.NewReader(bytes.Repeat([]byte{2}, 32))
			handler := routeAwareRecovery(httpsecurity.RequestIDMiddleware(random)(test.handler))
			result := httptest.NewRecorder()
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				handler.ServeHTTP(result, request(http.MethodGet, "/s/gfs_v1_token", nil))
			}()
			if test.wantAbort && recovered != http.ErrAbortHandler || !test.wantAbort && recovered != nil {
				t.Fatalf("recovered panic = %#v, want abort=%v", recovered, test.wantAbort)
			}
			if result.Code != test.wantStatus || result.Header().Get(httpsecurity.RequestIDHeader) == "" || result.Header().Get("Strict-Transport-Security") != httpsecurity.StrictTransportPolicy || result.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("panic response = %d headers=%v", result.Code, result.Header())
			}
			if test.wantBody != "" {
				if result.Body.String() != test.wantBody || strings.Contains(result.Body.String(), "internal_error") {
					t.Fatalf("committed panic body = %q", result.Body.String())
				}
				return
			}
			assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
			if strings.Contains(result.Body.String(), "private") {
				t.Fatalf("panic leaked: %s", result.Body.String())
			}
		})
	}
}

func TestBootstrapStrictJSONAndSecret(t *testing.T) {
	secret := bytes.Repeat([]byte{7}, 32)
	encoded := base64.RawURLEncoding.EncodeToString(secret)
	var captured authn.BootstrapNetworkRequest
	authentication := &fakeAuth{bootstrap: func(_ context.Context, request authn.BootstrapNetworkRequest) (authn.User, error) {
		captured = request
		captured.Password = append([]byte(nil), request.Password...)
		captured.Secret = append([]byte(nil), request.Secret...)
		return authn.User{ID: 3, Username: request.Username, Role: "admin", Status: "active", CreatedAt: time.Unix(10, 0).UTC()}, nil
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	body := fmt.Sprintf(`{"username":"admin","password":"correct horse","bootstrap_secret":%q}`, encoded)
	r := request(http.MethodPost, "/bootstrap", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	result := serve(handler, r)
	if result.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d %s", result.Code, result.Body.String())
	}
	if captured.Username != "admin" || string(captured.Password) != "correct horse" || !bytes.Equal(captured.Secret, secret) {
		t.Fatalf("captured bootstrap = %#v", captured)
	}
	if captured.Audit.Source != authn.SourceAPI || captured.Audit.RequestID == "" {
		t.Fatalf("bootstrap audit = %#v", captured.Audit)
	}
	if strings.Contains(result.Body.String(), "correct horse") || strings.Contains(result.Body.String(), encoded) {
		t.Fatalf("response leaked secret: %s", result.Body.String())
	}

	for name, payload := range map[string]string{
		"unknown field": fmt.Sprintf(`{"username":"admin","password":"password","bootstrap_secret":%q,"extra":true}`, encoded),
		"padded secret": fmt.Sprintf(`{"username":"admin","password":"password","bootstrap_secret":%q}`, encoded+"="),
		"short secret":  fmt.Sprintf(`{"username":"admin","password":"password","bootstrap_secret":%q}`, base64.RawURLEncoding.EncodeToString(secret[:31])),
	} {
		r := request(http.MethodPost, "/bootstrap", strings.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		response := serve(handler, r)
		if response.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d body %s", name, response.Code, response.Body.String())
		}
	}
	if authentication.bootstrapCalls != 1 {
		t.Fatalf("BootstrapNetwork calls = %d", authentication.bootstrapCalls)
	}
}

func TestLoginCookieLifecycleAndCredentialExclusivity(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	coreCookie := func(value string) http.Cookie {
		return http.Cookie{Name: authn.SessionCookieName, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: now.Add(time.Hour), MaxAge: 3600}
	}
	var captured authn.LoginRequest
	authentication := &fakeAuth{
		begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
			return authn.SessionCredentials{Cookie: coreCookie("preauth"), CSRFToken: "begin-csrf", Session: authn.SessionPrincipal{AbsoluteExpiresAt: now.Add(time.Hour)}}, nil
		},
		login: func(_ context.Context, request authn.LoginRequest) (authn.SessionCredentials, error) {
			captured = request
			captured.Password = append([]byte(nil), request.Password...)
			return authn.SessionCredentials{Cookie: coreCookie("rotated"), CSRFToken: "session-csrf", Session: authn.SessionPrincipal{UserID: 4, Username: "admin", Role: "admin"}}, nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})

	begin := request(http.MethodPost, "/auth/login/begin", nil)
	browser(begin)
	result := serve(handler, begin)
	if result.Code != http.StatusCreated {
		t.Fatalf("begin login = %d %s", result.Code, result.Body.String())
	}
	assertSessionCookie(t, result, "preauth", false)

	login := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"password","redirect":"/files/../home?tab=1"}`))
	login.Header.Set("Content-Type", "application/json")
	login.Header.Set("Cookie", authn.SessionCookieName+"=preauth")
	login.Header.Set("X-CSRF-Token", "preauth-csrf")
	browser(login)
	result = serve(handler, login)
	if result.Code != http.StatusOK {
		t.Fatalf("login = %d %s", result.Code, result.Body.String())
	}
	assertSessionCookie(t, result, "rotated", false)
	if captured.PreAuthCookie != "preauth" || captured.PreAuthCSRF != "preauth-csrf" || string(captured.Password) != "password" {
		t.Fatalf("login request = %#v", captured)
	}
	if !strings.Contains(result.Body.String(), `"redirect":"/home?tab=1"`) {
		t.Fatalf("canonical redirect missing: %s", result.Body.String())
	}

	both := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"password"}`))
	both.Header.Set("Content-Type", "application/json")
	both.Header.Set("Cookie", authn.SessionCookieName+"=preauth")
	both.Header.Set("Authorization", "Bearer token")
	both.Header.Set("X-CSRF-Token", "csrf")
	browser(both)
	result = serve(handler, both)
	if result.Code != http.StatusUnauthorized || authentication.loginCalls != 1 {
		t.Fatalf("both mechanisms = %d, login calls %d", result.Code, authentication.loginCalls)
	}
	assertNoSessionCookie(t, result)

	authentication.login = func(_ context.Context, request authn.LoginRequest) (authn.SessionCredentials, error) {
		return authn.SessionCredentials{}, fmt.Errorf("database secret %s: %w", request.Password, authn.ErrInternal)
	}
	failure := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"do-not-echo"}`))
	failure.Header.Set("Content-Type", "application/json")
	failure.Header.Set("Cookie", authn.SessionCookieName+"=preauth")
	failure.Header.Set("X-CSRF-Token", "csrf")
	browser(failure)
	result = serve(handler, failure)
	if result.Code != http.StatusInternalServerError || strings.Contains(result.Body.String(), "do-not-echo") || strings.Contains(result.Body.String(), "database secret") {
		t.Fatalf("login failure = %d %s", result.Code, result.Body.String())
	}
	assertSessionCookie(t, result, "", true)
}

func TestBeginLoginReplacesOnlyOneStaleSessionCookie(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	newPreAuth := func(value string) authn.SessionCredentials {
		return authn.SessionCredentials{
			Cookie:    http.Cookie{Name: authn.SessionCookieName, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: now.Add(time.Hour), MaxAge: 3600},
			CSRFToken: "new-csrf", Session: authn.SessionPrincipal{AbsoluteExpiresAt: now.Add(time.Hour)},
		}
	}

	t.Run("single stale cookie is replaced", func(t *testing.T) {
		authentication := &fakeAuth{
			authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
				return authn.SessionPrincipal{}, authn.ErrUnauthenticated
			},
			begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
				return newPreAuth("replacement"), nil
			},
		}
		r := request(http.MethodPost, "/auth/login/begin", nil)
		r.Header.Set("Cookie", authn.SessionCookieName+"=stale")
		browser(r)
		result := serve(newHandler(t, authentication, &fakeIntake{}), r)
		if result.Code != http.StatusCreated || authentication.sessionCalls != 1 || authentication.beginCalls != 1 {
			t.Fatalf("stale begin = %d session calls=%d begin calls=%d body=%s", result.Code, authentication.sessionCalls, authentication.beginCalls, result.Body.String())
		}
		assertSessionCookie(t, result, "replacement", false)
	})

	t.Run("valid cookie is rejected", func(t *testing.T) {
		authentication := &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		}}
		r := request(http.MethodPost, "/auth/login/begin", nil)
		r.Header.Set("Cookie", authn.SessionCookieName+"=valid")
		browser(r)
		result := serve(newHandler(t, authentication, &fakeIntake{}), r)
		assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
		if authentication.sessionCalls != 1 || authentication.beginCalls != 0 {
			t.Fatalf("valid cookie calls: session=%d begin=%d", authentication.sessionCalls, authentication.beginCalls)
		}
		assertNoSessionCookie(t, result)
	})

	for _, test := range []struct {
		name    string
		prepare func(*http.Request)
	}{
		{name: "duplicate cookies", prepare: func(r *http.Request) {
			r.Header.Add("Cookie", authn.SessionCookieName+"=first")
			r.Header.Add("Cookie", authn.SessionCookieName+"=second")
		}},
		{name: "mixed credentials", prepare: func(r *http.Request) {
			r.Header.Set("Cookie", authn.SessionCookieName+"=stale")
			r.Header.Set("Authorization", "Bearer token")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			authentication := &fakeAuth{}
			r := request(http.MethodPost, "/auth/login/begin", nil)
			test.prepare(r)
			browser(r)
			result := serve(newHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
			if authentication.sessionCalls != 0 || authentication.beginCalls != 0 {
				t.Fatalf("ambiguous credentials reached core: session=%d begin=%d", authentication.sessionCalls, authentication.beginCalls)
			}
			assertNoSessionCookie(t, result)
		})
	}
}

func assertSessionCookie(t *testing.T, response *httptest.ResponseRecorder, value string, deleted bool) {
	t.Helper()
	cookies := response.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("Set-Cookie count = %d (%v)", len(cookies), response.Header().Values("Set-Cookie"))
	}
	session, csrf := cookies[0], cookies[1]
	if session.Name != authn.SessionCookieName || session.Value != value || session.Path != "/" || session.Domain != "" || !session.Secure || !session.HttpOnly || session.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie = %#v", session)
	}
	if csrf.Name != csrfCookieName || csrf.Path != "/" || csrf.Domain != "" || !csrf.Secure || csrf.HttpOnly || csrf.SameSite != http.SameSiteStrictMode {
		t.Fatalf("CSRF cookie = %#v", csrf)
	}
	if deleted && (session.MaxAge >= 0 || csrf.MaxAge >= 0) {
		t.Fatalf("deletion cookie MaxAge = %d/%d", session.MaxAge, csrf.MaxAge)
	}
	if !deleted && (csrf.Value == "" || csrf.Expires != session.Expires || csrf.MaxAge != session.MaxAge) {
		t.Fatalf("CSRF cookie lifetime/value = %#v, session = %#v", csrf, session)
	}
}

func assertNoSessionCookie(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	if values := response.Header().Values("Set-Cookie"); len(values) != 0 {
		t.Fatalf("unexpected Set-Cookie = %v", values)
	}
}

func TestTokenMutationsRequireBrowserSession(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	var createRequests []authn.CreateTokenRequest
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		createToken: func(_ context.Context, _ authn.Actor, request authn.CreateTokenRequest) (authn.TokenCredentials, error) {
			createRequests = append(createRequests, request)
			return authn.TokenCredentials{Token: "raw-token-once", Metadata: authn.APIToken{ID: 9, Name: request.Name, Scopes: request.Scopes, ExpiresAt: request.ExpiresAt, CreatedAt: now}}, nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})

	session := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"browser","scopes":["upload"],"expires_at":"2030-01-02T03:04:05Z"}`))
	session.Header.Set("Content-Type", "application/json")
	session.Header.Set("Cookie", authn.SessionCookieName+"=session")
	session.Header.Set("X-CSRF-Token", "csrf")
	browser(session)
	result := serve(handler, session)
	if result.Code != http.StatusCreated || authentication.sessionCalls != 1 || authentication.tokenCalls != 0 {
		t.Fatalf("session token create = %d, session calls %d token calls %d: %s", result.Code, authentication.sessionCalls, authentication.tokenCalls, result.Body.String())
	}
	if strings.Count(result.Body.String(), "raw-token-once") != 1 || createRequests[0].Audit.Source != authn.SourceWeb {
		t.Fatalf("session response/request = %s %#v", result.Body.String(), createRequests[0])
	}

	bearer := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"api","scopes":["upload"],"expires_at":"2030-01-02T03:04:05Z"}`))
	bearer.Header.Set("Content-Type", "application/json")
	bearer.Header.Set("Authorization", "Bearer strict-token")
	result = serve(handler, bearer)
	if result.Code != http.StatusUnauthorized || authentication.tokenCalls != 0 || len(createRequests) != 1 {
		t.Fatalf("bearer token create = %d token calls %d create calls %d: %s", result.Code, authentication.tokenCalls, len(createRequests), result.Body.String())
	}

	both := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"bad","scopes":["upload"]}`))
	both.Header.Set("Content-Type", "application/json")
	both.Header.Set("Cookie", authn.SessionCookieName+"=session")
	both.Header.Set("Authorization", "Bearer strict-token")
	result = serve(handler, both)
	if result.Code != http.StatusUnauthorized || result.Header().Get("WWW-Authenticate") != "" || len(createRequests) != 1 {
		t.Fatalf("both auth create = %d WWW %q calls %d", result.Code, result.Header().Get("WWW-Authenticate"), len(createRequests))
	}

	nullExpiry := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"bad","scopes":["upload"],"expires_at":null}`))
	nullExpiry.Header.Set("Content-Type", "application/json")
	nullExpiry.Header.Set("Cookie", authn.SessionCookieName+"=session")
	nullExpiry.Header.Set("X-CSRF-Token", "csrf")
	browser(nullExpiry)
	result = serve(handler, nullExpiry)
	if result.Code != http.StatusBadRequest || len(createRequests) != 1 {
		t.Fatalf("null expiry = %d calls %d", result.Code, len(createRequests))
	}
}

type observingReader struct {
	data []byte
	read bool
}

func (r *observingReader) Read(buffer []byte) (int, error) {
	r.read = true
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(buffer, r.data)
	r.data = r.data[n:]
	return n, nil
}

func (r *observingReader) Close() error { return nil }

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
}

func (recorder *deadlineRecorder) SetReadDeadline(deadline time.Time) error {
	recorder.deadlines = append(recorder.deadlines, deadline)
	return nil
}

func TestScopedReadDeadlinePersistsForUnreadBody(t *testing.T) {
	for _, test := range []struct {
		path    string
		timeout time.Duration
	}{
		{path: "/bootstrap", timeout: shortBodyReadTimeout},
		{path: "/intakes", timeout: uploadBodyReadTimeout},
	} {
		t.Run(test.path, func(t *testing.T) {
			handler := scopedReadDeadline(bufferedRecovery(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rejected"})
			})))
			r := request(http.MethodPost, test.path, strings.NewReader("unread"))
			recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
			started := time.Now()
			handler.ServeHTTP(recorder, r)

			if len(recorder.deadlines) != 2 {
				t.Fatalf("read deadlines = %v; want route and immediate deadlines", recorder.deadlines)
			}
			if delta := recorder.deadlines[0].Sub(started); delta < test.timeout-time.Second || delta > test.timeout+time.Second {
				t.Fatalf("route deadline delta = %v; want approximately %v", delta, test.timeout)
			}
			if recorder.deadlines[1].After(time.Now()) || recorder.deadlines[1].IsZero() {
				t.Fatalf("final read deadline = %v; want immediate non-zero deadline", recorder.deadlines[1])
			}
			if !r.Close || recorder.Header().Get("Connection") != "close" {
				t.Fatalf("unread request close state = %v, Connection=%q", r.Close, recorder.Header().Get("Connection"))
			}
		})
	}
}

func TestUnreadHTTP2BodyDoesNotCloseConnection(t *testing.T) {
	handler := scopedReadDeadline(bufferedRecovery(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rejected"})
	})))
	r := request(http.MethodPost, "/intakes", strings.NewReader("unread"))
	r.Proto = "HTTP/2.0"
	r.ProtoMajor = 2
	r.ProtoMinor = 0
	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(recorder, r)
	if r.Close || recorder.Header().Get("Connection") != "" {
		t.Fatalf("HTTP/2 unread body closed connection: Close=%v Connection=%q", r.Close, recorder.Header().Get("Connection"))
	}
	if len(recorder.deadlines) != 2 || recorder.deadlines[1].IsZero() || recorder.deadlines[1].After(time.Now()) {
		t.Fatalf("HTTP/2 read deadlines = %v; want route and immediate stream deadlines", recorder.deadlines)
	}
}

func TestScopedReadDeadlineClearsAfterConsumedBody(t *testing.T) {
	handler := scopedReadDeadline(bufferedRecovery(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		writeJSON(w, http.StatusOK, map[string]string{"status": "consumed"})
	})))
	r := request(http.MethodPost, "/bootstrap", strings.NewReader("consumed"))
	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(recorder, r)
	if len(recorder.deadlines) != 2 || !recorder.deadlines[1].IsZero() {
		t.Fatalf("read deadlines = %v; want route deadline followed by clear", recorder.deadlines)
	}
}

func TestConcurrentRequestLimitFailsFast(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	firstDone := make(chan struct{})
	handler := limitConcurrentRequests(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusNoContent)
	}), 1)
	go func() {
		handler.ServeHTTP(httptest.NewRecorder(), request(http.MethodGet, "/healthz", nil))
		close(firstDone)
	}()
	waitForTestSignal(t, started, "first request did not acquire the request slot")

	response := serve(handler, request(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Retry-After") != "1" {
		t.Fatalf("capacity response = %d Retry-After=%q", response.Code, response.Header().Get("Retry-After"))
	}
	var envelope errorEnvelope
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || envelope.Error.Code != "service_unavailable" {
		t.Fatalf("capacity response JSON = %#v, %v", envelope, err)
	}
	close(release)
	waitForTestSignal(t, firstDone, "first request did not release the request slot")
}

func TestIntakeAuthenticatesBeforeReadAndCommitUnknown(t *testing.T) {
	authentication := &fakeAuth{authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
		return authn.TokenPrincipal{}, authn.ErrUnauthenticated
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	payload := &observingReader{data: []byte("private payload")}
	r := request(http.MethodPost, "/intakes", payload)
	r.ContentLength = int64(len(payload.data))
	r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
	r.Header.Set("Content-Type", "text/plain")
	r.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	result := serve(handler, r)
	if result.Code != http.StatusUnauthorized || payload.read {
		t.Fatalf("unauthorized intake = %d read=%v body=%s", result.Code, payload.read, result.Body.String())
	}
	if result.Header().Get("Connection") != "close" || !r.Close {
		t.Fatalf("unread rejected body kept connection reusable: Connection=%q Close=%v", result.Header().Get("Connection"), r.Close)
	}
	if result.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("WWW-Authenticate = %q", result.Header().Get("WWW-Authenticate"))
	}

	storageKey := strings.Repeat("a", 64)
	authentication.authToken = func(_ context.Context, _ string, metadata authn.AuditMetadata, scopes ...authn.Scope) (authn.TokenPrincipal, error) {
		if metadata.Source != authn.SourceAPI || len(scopes) != 1 || scopes[0] != authn.ScopeUpload {
			t.Fatalf("token metadata/scopes = %#v %v", metadata, scopes)
		}
		return authn.TokenPrincipal{}, nil
	}
	uploads := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
		data, err := io.ReadAll(request.Payload)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "plain text" || request.ExpectedSize == nil || *request.ExpectedSize != 10 || request.OriginalFilename != "note.txt" || request.DeclaredMIME != "text/plain" {
			t.Fatalf("intake request = %#v data=%q", request, data)
		}
		result := intake.Result{ResourceID: 17, StorageKey: storageKey, OriginalFilename: request.OriginalFilename, MIME: request.DeclaredMIME, Size: 10}
		return result, &intake.CommitUnknownError{Result: result, Cause: errors.New("database password and C:/private/path")}
	}}
	handler = newHandler(t, authentication, uploads)
	r = request(http.MethodPost, "/intakes", strings.NewReader("plain text"))
	r.Header.Set("Content-Length", "10")
	r.Header.Set("Authorization", "Bearer gfp_v1_accepted")
	r.Header.Set("Content-Type", "text/plain")
	r.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	result = serve(handler, r)
	if result.Code != http.StatusServiceUnavailable || strings.Contains(result.Body.String(), storageKey) || !strings.Contains(result.Body.String(), `"resource_id":17`) {
		t.Fatalf("commit unknown = %d %s", result.Code, result.Body.String())
	}
	if strings.Contains(result.Body.String(), "password") || strings.Contains(result.Body.String(), "private/path") {
		t.Fatalf("commit unknown leaked error: %s", result.Body.String())
	}
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
		Reconciliation struct {
			ResourceID int64 `json:"resource_id"`
		} `json:"reconciliation"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || response.Error.Code != "commit_unknown" || response.Reconciliation.ResourceID != 17 {
		t.Fatalf("commit unknown JSON = %#v, %v", response, err)
	}
}

func TestLegacyBearerIsCutOffBeforeAuthenticationAndIntake(t *testing.T) {
	legacyToken := strings.Repeat("01234567", 4)
	var denials []authn.AuthenticationDenialRequest
	authentication := &fakeAuth{recordDenial: func(_ context.Context, request authn.AuthenticationDenialRequest) error {
		denials = append(denials, request)
		return nil
	}}
	uploadCalls := 0
	uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
		uploadCalls++
		return intake.Result{}, nil
	}}
	handler := newHandler(t, authentication, uploads)

	payload := &observingReader{data: []byte("token=" + legacyToken)}
	r := request(http.MethodPost, "/intakes", payload)
	r.ContentLength = int64(len(payload.data))
	r.Header.Set("Content-Length", strconv.FormatInt(r.ContentLength, 10))
	r.Header.Set("Authorization", "Bearer "+legacyToken)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	result := serve(handler, r)
	assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
	if got := result.Header().Values("WWW-Authenticate"); len(got) != 1 || got[0] != "Bearer" {
		t.Fatalf("WWW-Authenticate = %q, want exactly Bearer", got)
	}
	if payload.read || authentication.tokenCalls != 0 || authentication.sessionCalls != 0 || uploadCalls != 0 || len(uploads.rejections) != 0 {
		t.Fatalf("legacy cutoff read=%v token_calls=%d session_calls=%d upload_calls=%d rejections=%d", payload.read, authentication.tokenCalls, authentication.sessionCalls, uploadCalls, len(uploads.rejections))
	}
	if len(denials) != 1 || denials[0].Method != authn.AuthMethodAPIToken || denials[0].Reason != "authentication_method_rejected" {
		t.Fatalf("legacy cutoff denials = %#v", denials)
	}
	if strings.Contains(result.Body.String(), legacyToken) || strings.Contains(fmt.Sprint(result.Header()), legacyToken) || strings.Contains(fmt.Sprint(denials), legacyToken) {
		t.Fatal("legacy token crossed the generic rejection boundary")
	}
	assertNoSessionCookie(t, result)

	for _, test := range []struct {
		name       string
		path       string
		body       string
		prepare    func(*http.Request)
		wantStatus int
		wantCode   string
	}{
		{
			name: "cookie", path: "/intakes", wantStatus: http.StatusUnauthorized, wantCode: "authentication_failed",
			prepare: func(r *http.Request) { r.Header.Set("Cookie", "token="+legacyToken) },
		},
		{
			name: "query", path: "/intakes?token=" + legacyToken, wantStatus: http.StatusBadRequest, wantCode: "invalid_request",
		},
		{
			name: "form", path: "/intakes", body: "token=" + legacyToken, wantStatus: http.StatusUnauthorized, wantCode: "authentication_failed",
			prepare: func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") },
		},
	} {
		t.Run("no "+test.name+" fallback", func(t *testing.T) {
			body := &observingReader{data: []byte(test.body)}
			r := request(http.MethodPost, test.path, body)
			if test.body != "" {
				r.ContentLength = int64(len(test.body))
				r.Header.Set("Content-Length", strconv.Itoa(len(test.body)))
			}
			if test.prepare != nil {
				test.prepare(r)
			}
			response := serve(handler, r)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), test.wantStatus)
			}
			var envelope errorEnvelope
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || envelope.Error.Code != test.wantCode {
				t.Fatalf("response = %#v, %v; want code %q", envelope, err, test.wantCode)
			}
			if body.read || authentication.tokenCalls != 0 || authentication.sessionCalls != 0 || uploadCalls != 0 || len(uploads.rejections) != 0 {
				t.Fatalf("fallback read=%v token_calls=%d session_calls=%d upload_calls=%d rejections=%d", body.read, authentication.tokenCalls, authentication.sessionCalls, uploadCalls, len(uploads.rejections))
			}
			if strings.Contains(response.Body.String(), legacyToken) || strings.Contains(fmt.Sprint(response.Header()), legacyToken) {
				t.Fatal("fallback rejection exposed the legacy token")
			}
			assertNoSessionCookie(t, response)
		})
	}
}

func TestMultipartIntakeIsBoundedStrictAndStreaming(t *testing.T) {
	authentication := &fakeAuth{authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
		return authn.TokenPrincipal{}, nil
	}}
	payload := bytes.Repeat([]byte("p"), 768)
	body, contentType := multipartUploadBody(t, payload, false, false)
	observed := &countingReader{reader: bytes.NewReader(body), maximum: 64}
	uploads := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
		if observed.read >= int64(len(body)) {
			t.Fatal("multipart adapter consumed the complete request before invoking intake")
		}
		data, err := io.ReadAll(request.Payload)
		if err != nil {
			return intake.Result{}, err
		}
		if !bytes.Equal(data, payload) || request.ExpectedSize == nil || *request.ExpectedSize != int64(len(payload)) || request.OriginalFilename != "note.txt" || request.DeclaredMIME != "text/plain" {
			t.Fatalf("multipart intake request = %#v payload=%d", request, len(data))
		}
		return intake.Result{ResourceID: 1, StorageKey: strings.Repeat("b", 64), OriginalFilename: request.OriginalFilename, MIME: request.DeclaredMIME, Size: int64(len(data))}, nil
	}}
	r := multipartRequest(observed, int64(len(body)), contentType, int64(len(payload)))
	result := serve(newHandler(t, authentication, uploads), r)
	if result.Code != http.StatusCreated || observed.read != int64(len(body)) {
		t.Fatalf("multipart upload status/read = %d/%d of %d: %s", result.Code, observed.read, len(body), result.Body.String())
	}

	tests := []struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{
		{name: "declared file too large", body: body, contentType: contentType, fileSize: 1025, wantStatus: http.StatusRequestEntityTooLarge, wantReason: intake.ErrFileTooLarge},
		{name: "declared size mismatch", body: body, contentType: contentType, fileSize: int64(len(payload) + 1), streamError: true, wantStatus: http.StatusBadRequest, wantReason: intake.ErrSizeMismatch},
		{name: "chunked", body: body, contentType: contentType, fileSize: int64(len(payload)), chunked: true, wantStatus: http.StatusLengthRequired, wantReason: intake.ErrExpectedSize},
	}
	oversizedFile, oversizedFileType := multipartUploadBody(t, bytes.Repeat([]byte("x"), 1025), false, false)
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "actual file too large", body: oversizedFile, contentType: oversizedFileType, fileSize: 1024, streamError: true, wantStatus: http.StatusRequestEntityTooLarge, wantReason: intake.ErrFileTooLarge})
	duplicate, duplicateType := multipartUploadBody(t, payload, true, false)
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "duplicate file", body: duplicate, contentType: duplicateType, fileSize: int64(len(payload)), streamError: true, wantStatus: http.StatusBadRequest, wantReason: intake.ErrInvalidRequest})
	unexpected, unexpectedType := multipartUploadBody(t, payload, false, true)
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "unexpected field", body: unexpected, contentType: unexpectedType, fileSize: int64(len(payload)), streamError: true, wantStatus: http.StatusBadRequest, wantReason: intake.ErrInvalidRequest})
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "malformed boundary", body: body[:len(body)-8], contentType: contentType, fileSize: int64(len(payload)), streamError: true, wantStatus: http.StatusBadRequest, wantReason: intake.ErrInvalidRequest})
	tests = append(tests, struct {
		name        string
		body        []byte
		contentType string
		fileSize    int64
		chunked     bool
		streamError bool
		wantStatus  int
		wantReason  error
	}{name: "request metadata overflow", body: bytes.Repeat([]byte("x"), int(1024+intake.RequestMetadataAllowance+1)), contentType: contentType, fileSize: 1024, wantStatus: http.StatusRequestEntityTooLarge, wantReason: intake.ErrFileTooLarge})

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var streamedError error
			rejections := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
				data, err := io.ReadAll(request.Payload)
				if err != nil {
					streamedError = err
					return intake.Result{}, err
				}
				if int64(len(data)) > 1024 {
					streamedError = intake.ErrFileTooLarge
					return intake.Result{}, streamedError
				}
				if request.ExpectedSize == nil || int64(len(data)) != *request.ExpectedSize {
					streamedError = intake.ErrSizeMismatch
					return intake.Result{}, streamedError
				}
				return intake.Result{}, nil
			}}
			r := multipartRequest(bytes.NewReader(test.body), int64(len(test.body)), test.contentType, test.fileSize)
			if test.chunked {
				r.Header.Del("Content-Length")
				r.ContentLength = -1
				r.TransferEncoding = []string{"chunked"}
			}
			result := serve(newHandler(t, authentication, rejections), r)
			if test.streamError {
				if result.Code != test.wantStatus || !errors.Is(streamedError, test.wantReason) || len(rejections.rejections) != 0 {
					t.Fatalf("response/stream/rejections = %d/%v/%#v body=%s; want %d/%v", result.Code, streamedError, rejections.rejections, result.Body.String(), test.wantStatus, test.wantReason)
				}
				return
			}
			if result.Code != test.wantStatus || len(rejections.rejections) != 1 || !errors.Is(rejections.rejections[0], test.wantReason) {
				t.Fatalf("response/rejections = %d/%#v body=%s; want %d/%v", result.Code, rejections.rejections, result.Body.String(), test.wantStatus, test.wantReason)
			}
		})
	}
}

func TestMultipartRejectionsDoNotDrainUnreadParts(t *testing.T) {
	const boundary = "test-boundary"
	tests := []struct {
		name     string
		body     string
		readBody bool
	}{
		{
			name: "invalid first part",
			body: "--" + boundary + "\r\n" +
				"Content-Disposition: form-data; name=\"unexpected\"\r\n" +
				"Content-Type: text/plain\r\n\r\n",
		},
		{
			name: "extra second part",
			body: "--" + boundary + "\r\n" +
				"Content-Disposition: form-data; name=\"file\"; filename=\"note.txt\"\r\n" +
				"Content-Type: text/plain\r\n\r\n" +
				"x\r\n--" + boundary + "\r\n" +
				"Content-Disposition: form-data; name=\"file\"; filename=\"second.txt\"\r\n" +
				"Content-Type: text/plain\r\n\r\n",
			readBody: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := &failAfterFirstRead{data: []byte(test.body), err: errors.New("unread body was drained")}
			requestSize := int64(len(test.body) + 100)
			r := multipartRequest(body, requestSize, "multipart/form-data; boundary="+boundary, 1)
			_, _, _, payload, err := (&app{maxUpload: 1024}).uploadPayload(httptest.NewRecorder(), r, r.Header.Get("Content-Type"))
			if test.readBody && err == nil {
				_, err = io.ReadAll(payload)
			}
			if !errors.Is(err, intake.ErrInvalidRequest) {
				t.Fatalf("multipart rejection error = %v; want ErrInvalidRequest", err)
			}
			if body.reads != 1 {
				t.Fatalf("body reads = %d; rejected part was drained", body.reads)
			}
		})
	}
}

func TestMultipartInitialMetadataHasIndependentLimit(t *testing.T) {
	const boundary = "metadata-boundary"
	prefix := "--" + boundary + "\r\nX-Fill: "
	body := prefix + strings.Repeat("x", int(intake.RequestMetadataAllowance)+512-len(prefix))
	authentication := &fakeAuth{authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
		return authn.TokenPrincipal{}, nil
	}}
	uploads := &fakeIntake{}
	r := multipartRequest(strings.NewReader(body), int64(len(body)), "multipart/form-data; boundary="+boundary, 1024)
	result := serve(newHandler(t, authentication, uploads), r)
	if result.Code != http.StatusRequestEntityTooLarge || len(uploads.rejections) != 1 || !errors.Is(uploads.rejections[0], intake.ErrFileTooLarge) {
		t.Fatalf("response/rejections = %d/%#v body=%s; want metadata limit rejection", result.Code, uploads.rejections, result.Body.String())
	}
}

func TestMultipartExtraPartHeaderProbeIsBounded(t *testing.T) {
	const boundary = "probe-boundary"
	first := "--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"note.txt\"\r\n" +
		"Content-Type: text/plain\r\n\r\n" +
		"x\r\n--" + boundary + "\r\n"
	body := &segmentedReader{segments: [][]byte{[]byte(first), []byte("Content-Disposition: form-data; name=\"file\"\r\n\r\nblocked")}}
	requestSize := int64(len(first) + len(body.segments[1]))
	r := multipartRequest(body, requestSize, "multipart/form-data; boundary="+boundary, 1)
	_, _, _, payload, err := (&app{maxUpload: 1024}).uploadPayload(httptest.NewRecorder(), r, r.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("uploadPayload() error = %v", err)
	}
	if _, err := io.ReadAll(payload); !errors.Is(err, intake.ErrInvalidRequest) {
		t.Fatalf("extra part error = %v; want ErrInvalidRequest", err)
	}
	maximumProbe := len("\r\n--" + boundary + "--\r\n")
	if body.afterFirst > maximumProbe {
		t.Fatalf("extra part header bytes read = %d; want at most %d", body.afterFirst, maximumProbe)
	}
}

func multipartUploadBody(t *testing.T, payload []byte, duplicate, unexpected bool) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="note.txt"`},
		"Content-Type":        {"text/plain"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatal(err)
	}
	if duplicate {
		part, err = writer.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {`form-data; name="file"; filename="second.txt"`},
			"Content-Type":        {"text/plain"},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte("second"))
	}
	if unexpected {
		if err := writer.WriteField("description", "unexpected"); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func multipartRequest(body io.Reader, contentLength int64, contentType string, fileSize int64) *http.Request {
	r := request(http.MethodPost, "/intakes", body)
	r.ContentLength = contentLength
	r.Header.Set("Content-Length", strconv.FormatInt(contentLength, 10))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("X-File-Size", strconv.FormatInt(fileSize, 10))
	r.Header.Set("Authorization", "Bearer gfp_v1_accepted")
	return r
}

type countingReader struct {
	reader  io.Reader
	read    int64
	maximum int
}

type failAfterFirstRead struct {
	data  []byte
	err   error
	reads int
}

type segmentedReader struct {
	segments   [][]byte
	afterFirst int
}

func (r *segmentedReader) Read(buffer []byte) (int, error) {
	for len(r.segments) > 0 && len(r.segments[0]) == 0 {
		r.segments = r.segments[1:]
	}
	if len(r.segments) == 0 {
		return 0, io.EOF
	}
	n := copy(buffer, r.segments[0])
	if len(r.segments) == 1 {
		r.afterFirst += n
	}
	r.segments[0] = r.segments[0][n:]
	return n, nil
}

func (r *failAfterFirstRead) Read(buffer []byte) (int, error) {
	r.reads++
	if r.reads > 1 {
		return 0, r.err
	}
	return copy(buffer, r.data), nil
}

func (r *countingReader) Read(buffer []byte) (int, error) {
	if r.maximum > 0 && len(buffer) > r.maximum {
		buffer = buffer[:r.maximum]
	}
	n, err := r.reader.Read(buffer)
	r.read += int64(n)
	return n, err
}

func TestEveryIntakeUnauthorizedResponseChallengesBearer(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*http.Request)
		auth    *fakeAuth
	}{
		{name: "missing credentials", auth: &fakeAuth{}},
		{name: "malformed authorization", auth: &fakeAuth{}, prepare: func(r *http.Request) {
			r.Header.Set("Authorization", "not-bearer")
		}},
		{name: "rejected bearer", auth: &fakeAuth{authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
			return authn.TokenPrincipal{}, authn.ErrUnauthenticated
		}}, prepare: func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
		}},
		{name: "rejected session", auth: &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, authn.ErrUnauthenticated
		}}, prepare: func(r *http.Request) {
			r.Header.Set("Cookie", authn.SessionCookieName+"=rejected")
			browser(r)
		}},
		{name: "ambiguous credentials", auth: &fakeAuth{}, prepare: func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
			r.Header.Set("Cookie", authn.SessionCookieName+"=rejected")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := request(http.MethodPost, "/intakes", nil)
			if test.prepare != nil {
				test.prepare(r)
			}
			result := serve(newHandler(t, test.auth, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
			if got := result.Header().Values("WWW-Authenticate"); len(got) != 1 || got[0] != "Bearer" {
				t.Fatalf("WWW-Authenticate = %q, want exactly Bearer", got)
			}
		})
	}
}

func TestPanicReturnsGenericJSON(t *testing.T) {
	secret := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	authentication := &fakeAuth{bootstrap: func(context.Context, authn.BootstrapNetworkRequest) (authn.User, error) {
		panic("credential and database path")
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	r := request(http.MethodPost, "/bootstrap", strings.NewReader(fmt.Sprintf(`{"username":"admin","password":"panic-password","bootstrap_secret":%q}`, secret)))
	r.Header.Set("Content-Type", "application/json")
	result := serve(handler, r)
	if result.Code != http.StatusInternalServerError || strings.Contains(result.Body.String(), "credential") || strings.Contains(result.Body.String(), "panic-password") {
		t.Fatalf("panic response = %d %s", result.Code, result.Body.String())
	}
	assertSecurityHeaders(t, result)
	if result.Header().Get(httpsecurity.RequestIDHeader) == "" || !strings.Contains(result.Body.String(), result.Header().Get(httpsecurity.RequestIDHeader)) {
		t.Fatalf("panic request ID headers/body = %q %s", result.Header().Get(httpsecurity.RequestIDHeader), result.Body.String())
	}
}

func TestNilPanicReturnsGenericJSON(t *testing.T) {
	secret := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	authentication := &fakeAuth{bootstrap: func(context.Context, authn.BootstrapNetworkRequest) (authn.User, error) {
		panic(nil)
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	r := request(http.MethodPost, "/bootstrap", strings.NewReader(fmt.Sprintf(`{"username":"admin","password":"panic-password","bootstrap_secret":%q}`, secret)))
	r.Header.Set("Content-Type", "application/json")
	result := serve(handler, r)
	assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
	assertSecurityHeaders(t, result)
}

func TestLogoutAndRevoke(t *testing.T) {
	var logoutCalls int
	var revokedID int64
	authentication := &fakeAuth{
		authSession: func(_ context.Context, raw string, metadata authn.AuditMetadata) (authn.SessionPrincipal, error) {
			if raw != "session" || metadata.Source != authn.SourceWeb {
				t.Fatalf("session authentication = %q %#v", raw, metadata)
			}
			return authn.SessionPrincipal{}, nil
		},
		verifyCSRF: func(_ context.Context, _ authn.Actor, token string) error {
			if token != "csrf" {
				t.Fatalf("CSRF token = %q", token)
			}
			return nil
		},
		logout: func(_ context.Context, _ authn.Actor, metadata authn.AuditMetadata) error {
			logoutCalls++
			if metadata.Source != authn.SourceWeb {
				t.Fatalf("logout metadata = %#v", metadata)
			}
			return nil
		},
		revokeToken: func(_ context.Context, _ authn.Actor, tokenID int64, metadata authn.AuditMetadata) error {
			revokedID = tokenID
			if metadata.Source != authn.SourceWeb {
				t.Fatalf("revoke metadata = %#v", metadata)
			}
			return authn.ErrPermissionDenied
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})

	logout := request(http.MethodPost, "/auth/logout", nil)
	logout.Header.Set("Cookie", authn.SessionCookieName+"=session")
	logout.Header.Set("X-CSRF-Token", "csrf")
	browser(logout)
	result := serve(handler, logout)
	if result.Code != http.StatusNoContent || result.Body.Len() != 0 || logoutCalls != 1 {
		t.Fatalf("logout = %d %q calls=%d", result.Code, result.Body.String(), logoutCalls)
	}
	assertSessionCookie(t, result, "", true)

	revoke := request(http.MethodDelete, "/auth/tokens/17", nil)
	revoke.Header.Set("Authorization", "Bearer manager")
	result = serve(handler, revoke)
	if result.Code != http.StatusUnauthorized || revokedID != 0 || authentication.tokenCalls != 0 {
		t.Fatalf("bearer revoke = %d id=%d body=%s", result.Code, revokedID, result.Body.String())
	}

	revoke = request(http.MethodDelete, "/auth/tokens/17", nil)
	revoke.Header.Set("Cookie", authn.SessionCookieName+"=session")
	revoke.Header.Set("X-CSRF-Token", "csrf")
	browser(revoke)
	result = serve(handler, revoke)
	if result.Code != http.StatusNotFound || revokedID != 17 {
		t.Fatalf("concealed revoke = %d id=%d body=%s", result.Code, revokedID, result.Body.String())
	}

	for _, id := range []string{"0", "01", "+1", "-1", "1.0"} {
		revokedID = 0
		r := request(http.MethodDelete, "/auth/tokens/"+id, nil)
		r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		r.Header.Set("X-CSRF-Token", "csrf")
		browser(r)
		response := serve(handler, r)
		if response.Code != http.StatusBadRequest || revokedID != 0 {
			t.Errorf("revoke ID %q = %d, core ID %d", id, response.Code, revokedID)
		}
	}
}

func TestRequestIDRandomFailureIsJSON(t *testing.T) {
	options := validOptions(t, &fakeAuth{}, &fakeIntake{})
	options.RequestIDRandom = strings.NewReader("")
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	result := serve(handler, request(http.MethodGet, "/healthz", nil))
	if result.Code != http.StatusInternalServerError || result.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("random failure = %d %q %s", result.Code, result.Header().Get("Content-Type"), result.Body.String())
	}
	var response errorEnvelope
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || response.Error.Code != "internal_error" || response.Error.RequestID != "" {
		t.Fatalf("random failure JSON = %#v, %v", response, err)
	}
	assertSecurityHeaders(t, result)
}

func TestLoginRejectsOriginBeforeCookieInspection(t *testing.T) {
	authentication := &fakeAuth{}
	handler := newHandler(t, authentication, &fakeIntake{})
	tests := []struct {
		name   string
		origin string
		fetch  string
	}{
		{name: "cross origin", origin: "https://attacker.example", fetch: "same-origin"},
		{name: "missing fetch", origin: "https://app.example"},
		{name: "cross site fetch", origin: "https://app.example", fetch: "cross-site"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"password"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Add("Cookie", authn.SessionCookieName+"=first")
			r.Header.Add("Cookie", authn.SessionCookieName+"=second")
			r.Header.Set("Authorization", "Bearer ambiguous")
			if test.origin != "" {
				r.Header.Set("Origin", test.origin)
			}
			if test.fetch != "" {
				r.Header.Set("Sec-Fetch-Site", test.fetch)
			}
			result := serve(handler, r)
			assertErrorEnvelope(t, result, http.StatusForbidden, "origin_rejected", "browser request was rejected")
			assertNoSessionCookie(t, result)
		})
	}
	if authentication.loginCalls != 0 {
		t.Fatalf("Login calls = %d, want 0", authentication.loginCalls)
	}
}

func TestLoginErrorClassesAndCookieClearing(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		status  int
		code    string
		message string
	}{
		{name: "invalid credentials", err: fmt.Errorf("wrapped: %w", authn.ErrInvalidCredentials), status: http.StatusUnauthorized, code: "login_failed", message: "login failed"},
		{name: "password reset", err: authn.ErrPasswordResetRequired, status: http.StatusUnauthorized, code: "login_failed", message: "login failed"},
		{name: "authentication capacity", err: authn.ErrAuthenticationCapacity, status: http.StatusTooManyRequests, code: "too_many_requests", message: "too many requests"},
		{name: "csrf", err: authn.ErrCSRF, status: http.StatusForbidden, code: "csrf_rejected", message: "browser request was rejected"},
		{name: "unauthenticated is not a login credential result", err: authn.ErrUnauthenticated, status: http.StatusInternalServerError, code: "internal_error", message: "request could not be completed"},
		{name: "internal", err: authn.ErrInternal, status: http.StatusInternalServerError, code: "internal_error", message: "request could not be completed"},
		{name: "audit", err: authn.ErrAudit, status: http.StatusInternalServerError, code: "internal_error", message: "request could not be completed"},
		{name: "audit integrity", err: authn.ErrAuditIntegrity, status: http.StatusInternalServerError, code: "internal_error", message: "request could not be completed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			authentication := &fakeAuth{login: func(context.Context, authn.LoginRequest) (authn.SessionCredentials, error) {
				return authn.SessionCredentials{}, test.err
			}}
			handler := newHandler(t, authentication, &fakeIntake{})
			r := request(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"admin","password":"password"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Cookie", authn.SessionCookieName+"=unambiguous-preauth")
			r.Header.Set("X-CSRF-Token", "csrf")
			browser(r)
			result := serve(handler, r)
			assertErrorEnvelope(t, result, test.status, test.code, test.message)
			assertSessionCookie(t, result, "", true)
			if authentication.loginCalls != 1 {
				t.Fatalf("Login calls = %d, want 1", authentication.loginCalls)
			}
		})
	}
}

func TestRateLimitFloodStopsBeforeCoreCalls(t *testing.T) {
	authentication := &fakeAuth{
		begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
			return authn.SessionCredentials{}, authn.ErrInternal
		},
		authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
			return authn.TokenPrincipal{}, authn.ErrUnauthenticated
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})
	for i := 0; i < 6; i++ {
		r := request(http.MethodPost, "/auth/login/begin", nil)
		browser(r)
		result := serve(handler, r)
		if i < 5 {
			assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		} else {
			assertRateLimited(t, result)
		}
	}
	if authentication.beginCalls != 5 {
		t.Fatalf("BeginLogin calls = %d, want 5", authentication.beginCalls)
	}

	for i := 0; i < 6; i++ {
		r := request(http.MethodPost, "/intakes", nil)
		r.Header.Set("Authorization", "Bearer gfp_v1_rejected")
		result := serve(handler, r)
		if i < 5 {
			assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
		} else {
			assertRateLimited(t, result)
		}
	}
	if authentication.tokenCalls != 5 {
		t.Fatalf("AuthenticateToken calls = %d, want 5", authentication.tokenCalls)
	}
	malformed := request(http.MethodPost, "/intakes", nil)
	malformed.Header.Set("Authorization", "not-bearer")
	assertRateLimited(t, serve(handler, malformed))
	if authentication.tokenCalls != 5 {
		t.Fatalf("malformed Authorization reached durable authentication; calls = %d", authentication.tokenCalls)
	}
}

func TestSuccessfulSessionAuthenticationDoesNotConsumeTokenRateLimit(t *testing.T) {
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
			return authn.TokenPrincipal{}, authn.ErrUnauthenticated
		},
	}
	uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
		return intake.Result{ResourceID: 1}, nil
	}}
	handler := newHandler(t, authentication, uploads)

	for i := 0; i < 20; i++ {
		r := request(http.MethodPost, "/intakes", strings.NewReader(""))
		r.Header.Set("Content-Length", "0")
		r.Header.Set("Content-Type", "text/plain")
		r.Header.Set("Content-Disposition", `attachment; filename="empty.txt"`)
		r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		r.Header.Set("X-CSRF-Token", "csrf")
		browser(r)
		if result := serve(handler, r); result.Code != http.StatusCreated {
			t.Fatalf("session request %d = %d %s", i+1, result.Code, result.Body.String())
		}
	}
	if authentication.sessionCalls != 20 {
		t.Fatalf("AuthenticateSession calls = %d, want 20", authentication.sessionCalls)
	}

	token := request(http.MethodPost, "/intakes", nil)
	token.Header.Set("Authorization", "Bearer gfp_v1_rejected")
	result := serve(handler, token)
	assertErrorEnvelope(t, result, http.StatusUnauthorized, "authentication_failed", "authentication failed")
	if authentication.tokenCalls != 1 {
		t.Fatalf("AuthenticateToken calls = %d, want 1", authentication.tokenCalls)
	}
}

func TestGlobalRateLimitIncludesSuccessfulSessionAuthentication(t *testing.T) {
	authentication := &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{}, nil
		},
		createToken: func(context.Context, authn.Actor, authn.CreateTokenRequest) (authn.TokenCredentials, error) {
			return authn.TokenCredentials{}, authn.ErrInternal
		},
	}
	options := validOptions(t, authentication, &fakeIntake{})
	options.Clock = func() time.Time { return time.Unix(1_700_000_000, 0) }
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 501; i++ {
		r := request(http.MethodPost, "/auth/tokens", strings.NewReader(`{"name":"child","scopes":["upload"],"expires_at":"2030-01-02T03:04:05Z"}`))
		r.RemoteAddr = net.JoinHostPort(fmt.Sprintf("2001:db8:%x::1", i), "1234")
		r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.Header.Set("Content-Type", "application/json")
		browser(r)
		result := serve(handler, r)
		if i <= 500 {
			assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		} else {
			assertRateLimited(t, result)
		}
	}
	if authentication.sessionCalls != 500 {
		t.Fatalf("AuthenticateSession calls = %d, want 500", authentication.sessionCalls)
	}
}

func TestTrustedProxyClientsHaveDistinctRateLimits(t *testing.T) {
	proxy, err := httpsecurity.NewTrustedProxyEvaluator([]string{"192.0.2.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	authentication := &fakeAuth{begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
		return authn.SessionCredentials{}, authn.ErrInternal
	}}
	options := validOptions(t, authentication, &fakeIntake{})
	options.TrustedProxyEvaluator = proxy
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}

	begin := func(remote, forwarded string) *httptest.ResponseRecorder {
		r := request(http.MethodPost, "/auth/login/begin", nil)
		r.RemoteAddr = net.JoinHostPort(remote, "1234")
		r.Header.Set("X-Forwarded-For", forwarded)
		browser(r)
		return serve(handler, r)
	}
	for i := 1; i <= 5; i++ {
		client := fmt.Sprintf("2001:db8::%x", i)
		if result := begin("192.0.2.10", client); result.Code != http.StatusInternalServerError {
			t.Fatalf("trusted /64 client %s attempt %d = %d", client, i, result.Code)
		}
	}
	assertRateLimited(t, begin("192.0.2.10", "2001:0db8:0:0:ffff::1"))

	for i := 1; i <= 5; i++ {
		client := fmt.Sprintf("2001:db8:0:1::%x", i)
		if result := begin("192.0.2.10", client); result.Code != http.StatusInternalServerError {
			t.Fatalf("independent trusted /64 client %s attempt %d = %d", client, i, result.Code)
		}
	}
	assertRateLimited(t, begin("192.0.2.10", "2001:db8:0:1::ffff"))

	for i := 0; i < 5; i++ {
		if result := begin("198.51.100.10", fmt.Sprintf("203.0.113.%d", i+1)); result.Code != http.StatusInternalServerError {
			t.Fatalf("untrusted spoof attempt %d = %d", i+1, result.Code)
		}
	}
	assertRateLimited(t, begin("198.51.100.10", "203.0.113.250"))
	if authentication.beginCalls != 15 {
		t.Fatalf("BeginLogin calls = %d, want 15", authentication.beginCalls)
	}
}

func TestInjectedLimiterReceivesAuthenticationOperation(t *testing.T) {
	proxy, err := httpsecurity.NewTrustedProxyEvaluator([]string{"192.0.2.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		operation RateLimitOperation
		prepare   func(*http.Request)
	}{
		{name: "token", operation: RateLimitTokenAuthentication, prepare: func(r *http.Request) {
			r.Header.Set("Authorization", "malformed")
		}},
		{name: "session", operation: RateLimitSessionAuthentication, prepare: func(r *http.Request) {
			r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			limiter := &recordingRateLimiter{allowed: false, retryAfter: 7 * time.Second}
			authentication := &fakeAuth{}
			counting := &countingProxyEvaluator{TrustedProxyEvaluator: proxy}
			options := validOptions(t, authentication, &fakeIntake{})
			options.TrustedProxyEvaluator = counting
			options.RateLimiter = limiter
			handler, err := New(options)
			if err != nil {
				t.Fatal(err)
			}
			r := request(http.MethodPost, "/auth/tokens", nil)
			r.Header.Set("Forwarded", `for="[2001:db8::7]:443";proto=https`)
			test.prepare(r)
			result := serve(handler, r)
			assertRateLimited(t, result)
			if result.Header().Get("Retry-After") != "7" || authentication.tokenCalls != 0 || authentication.sessionCalls != 0 {
				t.Fatalf("limited auth: Retry-After=%q token calls=%d session calls=%d", result.Header().Get("Retry-After"), authentication.tokenCalls, authentication.sessionCalls)
			}
			if len(limiter.calls) != 1 || limiter.calls[0].operation != test.operation || !limiter.calls[0].ip.Equal(net.ParseIP("2001:db8::7")) {
				t.Fatalf("limiter calls = %#v", limiter.calls)
			}
			if counting.calls != 1 {
				t.Fatalf("proxy Evaluate calls = %d, want 1", counting.calls)
			}
		})
	}
}

func TestPreAuthCapacityAndUploadErrorMappings(t *testing.T) {
	authentication := &fakeAuth{begin: func(context.Context, authn.AuditMetadata) (authn.SessionCredentials, error) {
		return authn.SessionCredentials{}, authn.ErrPreAuthCapacity
	}, authToken: func(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error) {
		return authn.TokenPrincipal{}, nil
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	begin := request(http.MethodPost, "/auth/login/begin", nil)
	browser(begin)
	capacity := serve(handler, begin)
	assertRateLimited(t, capacity)
	if capacity.Header().Get("Retry-After") != "600" {
		t.Fatalf("pre-auth Retry-After = %q, want 600", capacity.Header().Get("Retry-After"))
	}

	missing := request(http.MethodPost, "/intakes", strings.NewReader("plain text"))
	uploads := &fakeIntake{}
	handler = newHandler(t, authentication, uploads)
	missing.Header.Set("Authorization", "Bearer gfp_v1_accepted")
	missing.Header.Set("Content-Type", "text/plain")
	missing.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
	assertErrorEnvelope(t, serve(handler, missing), http.StatusLengthRequired, "length_required", "content length is required")
	if len(uploads.rejections) != 1 || !errors.Is(uploads.rejections[0], intake.ErrExpectedSize) {
		t.Fatalf("missing-length rejection audit = %#v, want ErrExpectedSize", uploads.rejections)
	}

	for _, test := range []struct {
		name        string
		contentType string
		disposition string
		wantReason  error
	}{
		{name: "content type", contentType: "not a mime", disposition: `attachment; filename="note.txt"`, wantReason: intake.ErrTypeMismatch},
		{name: "filename", contentType: "text/plain", disposition: `inline; filename="note.txt"`, wantReason: intake.ErrInvalidRequest},
	} {
		t.Run("pre-intake audit/"+test.name, func(t *testing.T) {
			rejections := &fakeIntake{}
			r := request(http.MethodPost, "/intakes", strings.NewReader("plain text"))
			r.Header.Set("Content-Length", "10")
			r.Header.Set("Authorization", "Bearer gfp_v1_accepted")
			r.Header.Set("Content-Type", test.contentType)
			r.Header.Set("Content-Disposition", test.disposition)
			result := serve(newHandler(t, authentication, rejections), r)
			if result.Code < 400 || len(rejections.rejections) != 1 || !errors.Is(rejections.rejections[0], test.wantReason) {
				t.Fatalf("response/rejections = %d/%#v, want one %v", result.Code, rejections.rejections, test.wantReason)
			}
		})
	}

	for _, test := range []struct {
		name       string
		err        error
		status     int
		code       string
		retryAfter bool
	}{
		{name: "active content", err: intake.ErrActiveContent, status: http.StatusUnsupportedMediaType, code: "unsupported_media_type"},
		{name: "type mismatch", err: intake.ErrTypeMismatch, status: http.StatusUnsupportedMediaType, code: "unsupported_media_type"},
		{name: "too many", err: intake.ErrTooManyConcurrent, status: http.StatusTooManyRequests, code: "too_many_requests", retryAfter: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
				return intake.Result{}, test.err
			}}
			h := newHandler(t, authentication, uploads)
			r := request(http.MethodPost, "/intakes", strings.NewReader("plain text"))
			r.Header.Set("Content-Length", "10")
			r.Header.Set("Authorization", "Bearer gfp_v1_accepted")
			r.Header.Set("Content-Type", "text/plain")
			r.Header.Set("Content-Disposition", `attachment; filename="note.txt"`)
			result := serve(h, r)
			message := "content type is not supported"
			if test.retryAfter {
				message = "too many requests"
			}
			assertErrorEnvelope(t, result, test.status, test.code, message)
			if test.retryAfter && result.Header().Get("Retry-After") != "1" {
				t.Fatalf("Retry-After = %q, want 1", result.Header().Get("Retry-After"))
			}
		})
	}
}

func TestLocalRateLimiterPoliciesConcurrencyCapacityAndRefill(t *testing.T) {
	clock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	limiter, err := newLocalRateLimiter(clock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	ip := net.ParseIP("2001:db8::1")
	start := make(chan struct{})
	results := make(chan bool, 40)
	var wait sync.WaitGroup
	for i := 0; i < 40; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			allowed, _ := limiter.Allow(ip, RateLimitBeginLogin)
			results <- allowed
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	allowed := 0
	for result := range results {
		if result {
			allowed++
		}
	}
	if allowed != 5 {
		t.Fatalf("concurrent begin-login allowances = %d, want 5", allowed)
	}
	clock.Advance(12 * time.Second)
	if ok, retry := limiter.Allow(net.ParseIP("2001:0db8:0:0:0:0:0:1"), RateLimitBeginLogin); !ok || retry != 0 {
		t.Fatalf("refilled canonical IPv6 allowance = %v, retry %v", ok, retry)
	}

	prefixClock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	prefixes, err := newLocalRateLimiter(prefixClock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 5; i++ {
		if ok, _ := prefixes.Allow(net.ParseIP(fmt.Sprintf("2001:db8::%x", i)), RateLimitTokenAuthentication); !ok {
			t.Fatalf("same /64 token attempt %d denied", i)
		}
	}
	if ok, retry := prefixes.Allow(net.ParseIP("2001:db8::ffff"), RateLimitTokenAuthentication); ok || retry <= 0 {
		t.Fatalf("rotated same /64 allowance = %v, retry %v", ok, retry)
	}
	for i := 1; i <= 5; i++ {
		if ok, _ := prefixes.Allow(net.ParseIP(fmt.Sprintf("2001:db8:0:1::%x", i)), RateLimitTokenAuthentication); !ok {
			t.Fatalf("independent /64 token attempt %d denied", i)
		}
	}
	for i := 0; i < 5; i++ {
		if ok, _ := prefixes.Allow(net.ParseIP("192.0.2.1"), RateLimitTokenAuthentication); !ok {
			t.Fatalf("IPv4 token attempt %d denied", i+1)
		}
	}
	if ok, _ := prefixes.Allow(net.ParseIP("192.0.2.2"), RateLimitTokenAuthentication); !ok {
		t.Fatal("distinct IPv4 client shared a token bucket")
	}

	globalClock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	global, err := newLocalRateLimiter(globalClock.Now, defaultRateLimitEntries)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 500; i++ {
		if ok, _ := global.Allow(net.ParseIP(fmt.Sprintf("2001:db8:%x::1", i)), RateLimitTokenAuthentication); !ok {
			t.Fatalf("global token attempt %d denied", i)
		}
	}
	if ok, retry := global.Allow(net.ParseIP("2001:db8:ffff::1"), RateLimitTokenAuthentication); ok || retry <= 0 {
		t.Fatalf("global token overflow allowance = %v, retry %v", ok, retry)
	}
	globalClock.Advance(time.Minute)
	if ok, _ := global.Allow(net.ParseIP("2001:db8:ffff::1"), RateLimitTokenAuthentication); !ok {
		t.Fatal("global token limit did not refill after one minute")
	}

	capacityClock := &rateLimitTestClock{now: time.Unix(1_700_000_000, 0)}
	bounded, err := newLocalRateLimiter(capacityClock.Now, 2)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := bounded.Allow(net.ParseIP("192.0.2.1"), RateLimitBeginLogin); !ok {
		t.Fatal("first bounded key denied")
	}
	if ok, _ := bounded.Allow(net.ParseIP("192.0.2.1"), RateLimitTokenAuthentication); !ok {
		t.Fatal("second bounded key denied")
	}
	if ok, retry := bounded.Allow(net.ParseIP("192.0.2.2"), RateLimitBeginLogin); ok || retry <= 0 || len(bounded.clients) != 2 {
		t.Fatalf("capacity overflow = %v retry=%v entries=%d", ok, retry, len(bounded.clients))
	}
	capacityClock.Advance(time.Minute)
	if ok, _ := bounded.Allow(net.ParseIP("192.0.2.2"), RateLimitBeginLogin); !ok || len(bounded.clients) > 2 {
		t.Fatalf("capacity did not reclaim deterministically: allowed=%v entries=%d", ok, len(bounded.clients))
	}
	capacityClock.Set(time.Unix(1_699_999_999, 0))
	if ok, retry := bounded.Allow(net.ParseIP("192.0.2.2"), RateLimitBeginLogin); ok || retry != time.Minute {
		t.Fatalf("rewound clock allowance = %v retry=%v", ok, retry)
	}
}

type rateLimitCall struct {
	ip        net.IP
	operation RateLimitOperation
}

type recordingRateLimiter struct {
	allowed    bool
	retryAfter time.Duration
	calls      []rateLimitCall
}

func (l *recordingRateLimiter) Allow(ip net.IP, operation RateLimitOperation) (bool, time.Duration) {
	l.calls = append(l.calls, rateLimitCall{ip: append(net.IP(nil), ip...), operation: operation})
	return l.allowed, l.retryAfter
}

type countingProxyEvaluator struct {
	TrustedProxyEvaluator
	calls int
}

func (e *countingProxyEvaluator) Evaluate(r *http.Request) (httpsecurity.ClientInfo, error) {
	e.calls++
	return e.TrustedProxyEvaluator.Evaluate(r)
}

type rateLimitTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *rateLimitTestClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *rateLimitTestClock) Advance(duration time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(duration)
	c.mu.Unlock()
}

func (c *rateLimitTestClock) Set(now time.Time) {
	c.mu.Lock()
	c.now = now
	c.mu.Unlock()
}

func assertErrorEnvelope(t *testing.T, result *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()
	if result.Code != status {
		t.Fatalf("status = %d body=%s, want %d", result.Code, result.Body.String(), status)
	}
	var response errorEnvelope
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if response.Error.Code != code || response.Error.Message != message || response.Error.RequestID == "" || response.Error.RequestID != result.Header().Get(httpsecurity.RequestIDHeader) {
		t.Fatalf("error response = %#v request header=%q", response.Error, result.Header().Get(httpsecurity.RequestIDHeader))
	}
}

func assertRateLimited(t *testing.T, result *httptest.ResponseRecorder) {
	t.Helper()
	assertErrorEnvelope(t, result, http.StatusTooManyRequests, "too_many_requests", "too many requests")
	retry := result.Header().Get("Retry-After")
	if retry == "" || retry[0] == '0' {
		t.Fatalf("Retry-After = %q, want canonical positive decimal", retry)
	}
	for i := range retry {
		if retry[i] < '0' || retry[i] > '9' {
			t.Fatalf("Retry-After = %q, want canonical positive decimal", retry)
		}
	}
}
