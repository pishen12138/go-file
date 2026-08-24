// Package secureapp exposes the M1 HTTP surface without depending on the
// legacy application routers or controllers.
package secureapp

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
	"go-file/internal/webui"
)

// AuthService is the complete authentication boundary used by the adapter.
type AuthService interface {
	InstallationStatus(context.Context) (authn.InstallationStatus, error)
	BootstrapNetwork(context.Context, authn.BootstrapNetworkRequest) (authn.User, error)
	BeginLogin(context.Context, authn.AuditMetadata, ...authn.BrowserBinding) (authn.SessionCredentials, error)
	Login(context.Context, authn.LoginRequest) (authn.SessionCredentials, error)
	RecordAuthenticationDenial(context.Context, authn.AuthenticationDenialRequest) error
	AuthenticateSession(context.Context, string, authn.AuditMetadata, ...authn.BrowserBinding) (authn.SessionPrincipal, error)
	VerifyCSRF(context.Context, authn.Actor, string, ...authn.BrowserBinding) error
	Logout(context.Context, authn.Actor, authn.AuditMetadata) error
	ChangePassword(context.Context, authn.Actor, authn.ChangePasswordRequest) (authn.SessionCredentials, error)
	CreateUser(context.Context, authn.Actor, authn.CreateUserRequest) (authn.User, error)
	ResetPassword(context.Context, authn.Actor, authn.ResetUserPasswordRequest) error
	RevokeUserCredentials(context.Context, authn.Actor, authn.UserMutationRequest) error
	SetUserRole(context.Context, authn.Actor, authn.SetUserRoleRequest) (authn.SessionCredentials, error)
	SetUserStatus(context.Context, authn.Actor, authn.SetUserStatusRequest) (authn.SessionCredentials, error)
	RequirePasswordReset(context.Context, authn.Actor, authn.UserMutationRequest) error
	InvalidateAllSessions(context.Context, authn.Actor, authn.AuditMetadata) (int64, error)
	HTTPListenerControlState(context.Context, authn.Actor) (authn.HTTPListenerState, error)
	SetHTTPListenerControl(context.Context, authn.Actor, authn.HTTPListenerControlRequest) (authn.HTTPListenerControlResult, error)
	AuthenticateToken(context.Context, string, authn.AuditMetadata, ...authn.Scope) (authn.TokenPrincipal, error)
	CreateToken(context.Context, authn.Actor, authn.CreateTokenRequest) (authn.TokenCredentials, error)
	RevokeToken(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	ListResources(context.Context, authn.Actor, int64, int) (authn.ResourcePage, error)
	GetResource(context.Context, authn.Actor, int64) (authn.Resource, error)
	DeleteResource(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	ListShares(context.Context, authn.Actor, int64, int64, int) (authn.SharePage, error)
	CreateShare(context.Context, authn.Actor, int64, *time.Time, authn.AuditMetadata) (authn.ShareCredentials, error)
	RevokeShare(context.Context, authn.Actor, int64, authn.AuditMetadata) error
	ResolveShare(context.Context, string) (authn.Resource, error)
}

// HTTPListenerRuntimeControl applies durable listener intent to the live process.
type HTTPListenerRuntimeControl interface {
	EffectiveState() authn.HTTPListenerDesiredState
	Prepare(context.Context, authn.HTTPListenerDesiredState) (HTTPListenerRuntimeTransition, error)
}

// HTTPListenerRuntimeTransition coordinates a prepared live listener change.
type HTTPListenerRuntimeTransition interface {
	Commit() error
	Abort()
}

// IntakeService is the complete private upload boundary used by the adapter.
type IntakeService interface {
	Upload(context.Context, intake.Request) (intake.Result, error)
	RecordRejection(context.Context, intake.Principal, error) error
	OpenVerifiedBlob(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error)
}

type TrustedProxyEvaluator interface {
	Evaluate(*http.Request) (httpsecurity.ClientInfo, error)
}

type Options struct {
	Auth                  AuthService
	Intake                IntakeService
	HostPolicy            *httpsecurity.HostPolicy
	TrustedProxyEvaluator TrustedProxyEvaluator
	RequireTrustedProxy   bool
	RateLimiter           RateLimiter
	Clock                 func() time.Time
	RequestIDRandom       io.Reader
	MaxUploadBytes        int64
	HTTPAccessFull        bool
	HSTSEnabled           bool
	Ready                 func(context.Context) error
	HTTPListenerControl   HTTPListenerRuntimeControl
}

type app struct {
	auth           AuthService
	intake         IntakeService
	hostPolicy     *httpsecurity.HostPolicy
	proxy          TrustedProxyEvaluator
	requireProxy   bool
	limiter        RateLimiter
	requests       *requestRateLimiter
	capabilityKey  []byte
	downloads      *downloadAdmission
	hashSlots      chan struct{}
	bandwidth      *aggregateBandwidthLimiter
	maxUpload      int64
	clock          func() time.Time
	httpAccessFull bool
	hstsEnabled    bool
	ready          func(context.Context) error
	httpListener   HTTPListenerRuntimeControl
	webUI          http.Handler
	ginHandler     http.Handler
	requestGuard   http.Handler
	probeGuard     http.Handler
}

var ginReleaseMode sync.Once

const (
	shortBodyReadTimeout          = 10 * time.Second
	uploadBodyReadTimeout         = 30 * time.Minute
	defaultConcurrentRequestLimit = 128
	defaultConcurrentProbeLimit   = 8
	capabilityPseudonymKeyLength  = 32
)

type routeSpec struct {
	method  string
	path    string
	handler func(*app, *gin.Context)
}

var routeInventory = []routeSpec{
	{method: http.MethodGet, path: "/", handler: (*app).ui},
	{method: http.MethodGet, path: "/assets/app.css", handler: (*app).ui},
	{method: http.MethodGet, path: "/assets/app.js", handler: (*app).ui},
	{method: http.MethodGet, path: "/healthz", handler: (*app).health},
	{method: http.MethodGet, path: "/readyz", handler: (*app).readiness},
	{method: http.MethodGet, path: "/setup/status", handler: (*app).setupStatus},
	{method: http.MethodGet, path: "/auth/session", handler: (*app).session},
	{method: http.MethodPost, path: "/bootstrap", handler: (*app).bootstrap},
	{method: http.MethodPost, path: "/auth/login/begin", handler: (*app).beginLogin},
	{method: http.MethodPost, path: "/auth/login", handler: (*app).login},
	{method: http.MethodPost, path: "/auth/logout", handler: (*app).logout},
	{method: http.MethodPut, path: "/auth/password", handler: (*app).changePassword},
	{method: http.MethodPost, path: "/auth/sessions/invalidate-all", handler: (*app).invalidateAllSessions},
	{method: http.MethodGet, path: "/admin/listeners/http", handler: (*app).getHTTPListenerControl},
	{method: http.MethodPut, path: "/admin/listeners/http", handler: (*app).putHTTPListenerControl},
	{method: http.MethodPost, path: "/auth/tokens", handler: (*app).createToken},
	{method: http.MethodDelete, path: "/auth/tokens/:tokenID", handler: (*app).revokeToken},
	{method: http.MethodPost, path: "/users", handler: (*app).createUser},
	{method: http.MethodPut, path: "/users/:userID/password", handler: (*app).resetUserPassword},
	{method: http.MethodPut, path: "/users/:userID/role", handler: (*app).setUserRole},
	{method: http.MethodPut, path: "/users/:userID/status", handler: (*app).setUserStatus},
	{method: http.MethodPut, path: "/users/:userID/reset-required", handler: (*app).requireUserPasswordReset},
	{method: http.MethodPost, path: "/users/:userID/credentials/revoke", handler: (*app).revokeUserCredentials},
	{method: http.MethodPost, path: "/intakes", handler: (*app).upload},
	{method: http.MethodGet, path: "/resources", handler: (*app).listResources},
	{method: http.MethodGet, path: "/resources/:resourceID", handler: (*app).getResource},
	{method: http.MethodGet, path: "/resources/:resourceID/download", handler: (*app).downloadResource},
	{method: http.MethodDelete, path: "/resources/:resourceID", handler: (*app).deleteResource},
	{method: http.MethodGet, path: "/resources/:resourceID/shares", handler: (*app).listShares},
	{method: http.MethodPost, path: "/resources/:resourceID/shares", handler: (*app).createShare},
	{method: http.MethodDelete, path: "/shares/:shareID", handler: (*app).revokeShare},
	{method: http.MethodGet, path: "/s/:shareToken", handler: (*app).resolveShare},
}

// New constructs the exact M1 route inventory and returns it as net/http.
func New(options Options) (http.Handler, error) {
	if nilInterface(options.Auth) || nilInterface(options.Intake) || options.HostPolicy == nil ||
		nilInterface(options.TrustedProxyEvaluator) || nilInterface(options.RequestIDRandom) || options.Ready == nil {
		return nil, fmt.Errorf("secureapp: auth, intake, host policy, proxy evaluator, request ID random, and readiness callback are required")
	}
	if options.RateLimiter != nil && nilInterface(options.RateLimiter) {
		return nil, fmt.Errorf("secureapp: rate limiter must not be a typed nil")
	}
	if options.HTTPListenerControl != nil && nilInterface(options.HTTPListenerControl) {
		return nil, fmt.Errorf("secureapp: HTTP listener control must not be a typed nil")
	}
	if options.Clock == nil {
		options.Clock = time.Now
	}
	if options.Clock().IsZero() {
		return nil, fmt.Errorf("secureapp: clock must return a non-zero time")
	}
	if options.RateLimiter == nil {
		limiter, err := newLocalRateLimiter(options.Clock, defaultRateLimitEntries)
		if err != nil {
			return nil, fmt.Errorf("secureapp: construct rate limiter: %w", err)
		}
		options.RateLimiter = limiter
	}
	if options.MaxUploadBytes == 0 {
		options.MaxUploadBytes = intake.HardMaxFileSize
	}
	if options.MaxUploadBytes < 1 || options.MaxUploadBytes > intake.HardMaxFileSize {
		return nil, fmt.Errorf("secureapp: max upload bytes must be between 1 and %d", intake.HardMaxFileSize)
	}
	requests, err := newRequestRateLimiter(options.Clock, defaultRateLimitEntries)
	if err != nil {
		return nil, fmt.Errorf("secureapp: construct request rate limiter: %w", err)
	}
	capabilityKey := make([]byte, capabilityPseudonymKeyLength)
	if _, err := io.ReadFull(rand.Reader, capabilityKey); err != nil {
		return nil, fmt.Errorf("secureapp: construct capability pseudonym key: %w", err)
	}

	a := &app{
		auth: options.Auth, intake: options.Intake, hostPolicy: options.HostPolicy,
		proxy: options.TrustedProxyEvaluator, requireProxy: options.RequireTrustedProxy,
		limiter: options.RateLimiter, requests: requests, capabilityKey: capabilityKey,
		downloads: newDownloadAdmission(), hashSlots: make(chan struct{}, maxConcurrentBlobHashes),
		bandwidth: newAggregateBandwidthLimiter(), maxUpload: options.MaxUploadBytes, clock: options.Clock,
		httpAccessFull: options.HTTPAccessFull, hstsEnabled: options.HSTSEnabled,
		ready: options.Ready, httpListener: options.HTTPListenerControl, webUI: webui.Handler(),
	}
	router, err := newRouter(a)
	if err != nil {
		return nil, err
	}
	a.ginHandler = router
	a.requestGuard = limitConcurrentRequests(http.HandlerFunc(a.serveEvaluatedHTTP), defaultConcurrentRequestLimit)
	a.probeGuard = limitConcurrentRequests(http.HandlerFunc(a.serveEvaluatedHTTP), defaultConcurrentProbeLimit)

	requestIDs := httpsecurity.RequestIDMiddleware(options.RequestIDRandom)(http.HandlerFunc(a.serveHTTP))
	return scopedReadDeadline(routeAwareRecovery(requestIDs, options.HSTSEnabled)), nil
}

func limitConcurrentRequests(next http.Handler, maximum int) http.Handler {
	slots := make(chan struct{}, maximum)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			next.ServeHTTP(w, r)
		default:
			w.Header().Set("Retry-After", "1")
			writeError(w, r, http.StatusServiceUnavailable, "service_unavailable", "service is at request capacity", false)
		}
	})
}

func scopedReadDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		timeout := shortBodyReadTimeout
		if r.Method == http.MethodPost && r.URL.Path == "/intakes" {
			timeout = uploadBodyReadTimeout
		}
		controller := http.NewResponseController(w)
		_ = controller.SetReadDeadline(time.Now().Add(timeout))
		defer func() {
			if !requestBodyUnread(r) {
				_ = controller.SetReadDeadline(time.Time{})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func newRouter(a *app) (*gin.Engine, error) {
	if err := validateRouteInventory(); err != nil {
		return nil, err
	}
	ginReleaseMode.Do(func() { gin.SetMode(gin.ReleaseMode) })
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.RedirectFixedPath = false
	router.HandleMethodNotAllowed = true
	router.RemoveExtraSlash = false
	router.ForwardedByClientIP = false
	if err := router.SetTrustedProxies(nil); err != nil {
		return nil, fmt.Errorf("secureapp: disable trusted proxies: %w", err)
	}
	for _, route := range routeInventory {
		route := route
		router.Handle(route.method, route.path, func(c *gin.Context) {
			route.handler(a, c)
		})
	}
	router.NoRoute(a.notFound)
	router.NoMethod(a.methodNotAllowed)
	if err := validateRegisteredRoutes(router.Routes()); err != nil {
		return nil, err
	}
	return router, nil
}

func validateRouteInventory() error {
	seen := make(map[string]struct{}, len(routeInventory))
	for _, route := range routeInventory {
		key := route.method + " " + route.path
		if route.method == "" || route.path == "" || route.path[0] != '/' || route.handler == nil {
			return fmt.Errorf("secureapp: invalid route inventory entry %q", key)
		}
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("secureapp: duplicate route inventory entry %q", key)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateRegisteredRoutes(routes gin.RoutesInfo) error {
	if len(routes) != len(routeInventory) {
		return fmt.Errorf("secureapp: registered route count %d does not match inventory %d", len(routes), len(routeInventory))
	}
	expected := make(map[string]struct{}, len(routeInventory))
	for _, route := range routeInventory {
		expected[route.method+" "+route.path] = struct{}{}
	}
	actual := make(map[string]struct{}, len(routes))
	for _, route := range routes {
		key := route.Method + " " + route.Path
		if _, duplicate := actual[key]; duplicate {
			return fmt.Errorf("secureapp: duplicate registered route %q", key)
		}
		actual[key] = struct{}{}
		if _, present := expected[key]; !present {
			return fmt.Errorf("secureapp: registered route %q is not in inventory", key)
		}
	}
	for key := range expected {
		if _, present := actual[key]; !present {
			return fmt.Errorf("secureapp: inventory route %q was not registered", key)
		}
	}
	return nil
}

func nilInterface(value interface{}) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

func (a *app) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Del("Strict-Transport-Security")
	client, err := a.proxy.Evaluate(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "request metadata is not valid", false)
		return
	}
	if a.requireProxy && !client.ViaTrustedProxy {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "request metadata is not valid", false)
		return
	}
	if client.Scheme == "http" && a.httpAccessFull {
		w.Header().Set("X-GFP-Insecure-Transport", "true")
	}
	authority, err := a.hostPolicy.Evaluate(r, client)
	if errors.Is(err, httpsecurity.ErrHostNotAllowed) {
		writeError(w, r, http.StatusMisdirectedRequest, "misdirected_request", "request host is not served here", false)
		return
	}
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "request authority is not valid", false)
		return
	}
	if client.Scheme == "https" && a.hstsEnabled {
		w.Header().Set("Strict-Transport-Security", httpsecurity.StrictTransportPolicy)
	} else {
		w.Header().Del("Strict-Transport-Security")
	}
	ctx := context.WithValue(r.Context(), clientInfoContextKey{}, client)
	ctx = context.WithValue(ctx, requestAuthorityContextKey{}, authority)
	r = r.WithContext(ctx)
	var capability *[32]byte
	if token, share := anonymousShareToken(r); share {
		pseudonym := capabilityPseudonym(a.capabilityKey, token)
		capability = &pseudonym
	}
	if allowed, retryAfter := a.requests.Allow(client.ClientIP, capability); !allowed {
		if retryAfter <= 0 {
			retryAfter = time.Second
		}
		writeMappedError(w, r, rateLimitError{retryAfter: retryAfter}, false)
		return
	}
	if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
		// Probes are rate-limited but do not compete with request or download
		// slots, so a public Share flood cannot hide process health.
		a.probeGuard.ServeHTTP(w, r)
		return
	}
	if isStreamingRoute(r) {
		releaseDownload, allowed := a.downloads.TryAcquire(client.ClientIP, capability)
		if !allowed {
			writeCapacityError(w, r)
			return
		}
		defer releaseDownload()
		releaseHash, allowed := tryAcquire(a.hashSlots)
		if !allowed {
			writeCapacityError(w, r)
			return
		}
		permit := &hashPermit{release: releaseHash}
		defer permit.Release()
		r = r.WithContext(context.WithValue(r.Context(), hashPermitContextKey{}, permit))
	}
	a.requestGuard.ServeHTTP(w, r)
}

func anonymousShareToken(r *http.Request) (string, bool) {
	if r.Method != http.MethodGet {
		return "", false
	}
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) != 3 || parts[0] != "" || parts[1] != "s" || parts[2] == "" {
		return "", false
	}
	return parts[2], true
}

func tryAcquire(slots chan struct{}) (func(), bool) {
	select {
	case slots <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-slots }) }, true
	default:
		return nil, false
	}
}

func writeCapacityError(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Retry-After", "1")
	writeError(w, r, http.StatusServiceUnavailable, "service_unavailable", "service is at request capacity", false)
}

type hashPermitContextKey struct{}

type hashPermit struct {
	once    sync.Once
	release func()
}

func (p *hashPermit) Release() {
	if p != nil {
		p.once.Do(p.release)
	}
}

func requestHashPermit(r *http.Request) (*hashPermit, bool) {
	permit, ok := r.Context().Value(hashPermitContextKey{}).(*hashPermit)
	return permit, ok && permit != nil
}

func (a *app) serveEvaluatedHTTP(w http.ResponseWriter, r *http.Request) {
	client, ok := trustedClientInfo(r)
	if !ok {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "request could not be completed", false)
		return
	}
	httpListenerControl := (r.Method == http.MethodGet || r.Method == http.MethodPut) && r.URL.Path == "/admin/listeners/http"
	if !httpListenerControl && r.URL.Path != "/healthz" && r.URL.Path != "/readyz" && client.Scheme != "https" && !a.httpAccessFull {
		writeError(w, r, http.StatusUpgradeRequired, "https_required", "HTTPS is required", false)
		return
	}
	if !httpListenerControl && (r.URL.RawPath != "" || (r.URL.RawQuery != "" || r.URL.ForceQuery) && !allowsPageQuery(r)) {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "request is not valid", false)
		return
	}
	if _, present := headerValues(r.Header, "Range"); present && !httpListenerControl {
		writeError(w, r, http.StatusBadRequest, "invalid_request", "request is not valid", false)
		return
	}
	if isUIPath(r.URL.Path) {
		if r.Method == http.MethodGet {
			if err := requireEmptyBody(r); err != nil {
				writeMappedError(w, r, err, false)
				return
			}
		}
		a.webUI.ServeHTTP(w, r)
		return
	}
	a.ginHandler.ServeHTTP(w, r)
}

func allowsPageQuery(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if r.URL.Path == "/resources" {
		return true
	}
	parts := strings.Split(r.URL.Path, "/")
	return len(parts) == 4 && parts[0] == "" && parts[1] == "resources" && parts[2] != "" && parts[3] == "shares"
}

func isUIPath(path string) bool {
	return path == "/" || path == "/assets/app.css" || path == "/assets/app.js"
}

func isStreamingRoute(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	parts := strings.Split(r.URL.Path, "/")
	return len(parts) == 4 && parts[1] == "resources" && parts[2] != "" && parts[3] == "download" ||
		len(parts) == 3 && parts[1] == "s" && parts[2] != ""
}

type clientInfoContextKey struct{}

type requestAuthorityContextKey struct{}

func trustedClientInfo(r *http.Request) (httpsecurity.ClientInfo, bool) {
	client, ok := r.Context().Value(clientInfoContextKey{}).(httpsecurity.ClientInfo)
	return client, ok && client.ClientIP != nil
}

func requestAuthority(r *http.Request) (httpsecurity.RequestAuthority, bool) {
	authority, ok := r.Context().Value(requestAuthorityContextKey{}).(httpsecurity.RequestAuthority)
	return authority, ok && authority.ClientIP != nil && authority.Origin != ""
}

type bufferedWriter struct {
	header      http.Header
	body        bytes.Buffer
	status      int
	wroteHeader bool
}

type trackedRequestBody struct {
	io.ReadCloser
	read int64
	eof  bool
}

func (body *trackedRequestBody) Read(destination []byte) (int, error) {
	read, err := body.ReadCloser.Read(destination)
	body.read += int64(read)
	if errors.Is(err, io.EOF) {
		body.eof = true
	}
	return read, err
}

func (body *trackedRequestBody) unread(contentLength int64) bool {
	if body == nil || body.ReadCloser == http.NoBody {
		return false
	}
	if contentLength >= 0 {
		return body.read < contentLength
	}
	return !body.eof
}

func newBufferedWriter() *bufferedWriter {
	return &bufferedWriter{header: make(http.Header), status: http.StatusOK}
}

func (w *bufferedWriter) Header() http.Header { return w.header }

func (w *bufferedWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
}

func (w *bufferedWriter) Write(value []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.body.Write(value)
}

func (w *bufferedWriter) resetPanic() {
	requestID := w.header.Get(httpsecurity.RequestIDHeader)
	strictTransport := w.header.Get("Strict-Transport-Security")
	insecureTransport := w.header.Get("X-GFP-Insecure-Transport")
	w.header = make(http.Header)
	w.header.Set("Cache-Control", "no-store")
	w.header.Set("Content-Type", "application/json; charset=utf-8")
	w.header.Set("X-Content-Type-Options", "nosniff")
	w.header.Set("Content-Security-Policy", httpsecurity.ContentSecurityPolicy)
	w.header.Set("Cross-Origin-Resource-Policy", "same-origin")
	w.header.Set("Referrer-Policy", "no-referrer")
	if requestID != "" {
		w.header.Set(httpsecurity.RequestIDHeader, requestID)
	}
	if strictTransport != "" {
		w.header.Set("Strict-Transport-Security", strictTransport)
	}
	if insecureTransport != "" {
		w.header.Set("X-GFP-Insecure-Transport", insecureTransport)
	}
	w.status = http.StatusInternalServerError
	w.wroteHeader = true
	w.body.Reset()
	writeErrorPayload(&w.body, "internal_error", "request could not be completed", requestID)
}

func setJSONSecurityHeaders(header http.Header) {
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", httpsecurity.ContentSecurityPolicy)
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
	header.Set("Referrer-Policy", "no-referrer")
}

func (w *bufferedWriter) normalize() {
	if w.status == http.StatusNoContent {
		w.body.Reset()
		w.header.Del("Content-Type")
		w.header.Del("Content-Length")
		return
	}
	if w.header.Get("Content-Type") != "application/json; charset=utf-8" {
		w.resetPanic()
	}
}

func (w *bufferedWriter) commit(destination http.ResponseWriter) {
	stripCORS(destination.Header())
	destination.Header().Del("Strict-Transport-Security")
	for key, values := range w.header {
		destination.Header()[key] = append([]string(nil), values...)
	}
	destination.WriteHeader(w.status)
	if w.status != http.StatusNoContent {
		_, _ = destination.Write(w.body.Bytes())
	}
}

func bufferedRecovery(next http.Handler, hstsPolicy ...bool) http.Handler {
	hstsEnabled := configuredHSTS(hstsPolicy)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buffer := newBufferedWriter()
		setJSONSecurityHeaders(buffer.Header())
		if hstsEnabled && r.TLS != nil {
			buffer.Header().Set("Strict-Transport-Security", httpsecurity.StrictTransportPolicy)
		}
		var body *trackedRequestBody
		if r.Body != nil && r.Body != http.NoBody {
			body = &trackedRequestBody{ReadCloser: r.Body}
			r.Body = body
		}
		completed := false
		func() {
			defer func() {
				_ = recover()
				if !completed {
					buffer.resetPanic()
				}
			}()
			next.ServeHTTP(buffer, r)
			completed = true
		}()
		if body.unread(r.ContentLength) {
			if r.ProtoMajor < 2 {
				r.Close = true
				buffer.Header().Set("Connection", "close")
			}
			_ = http.NewResponseController(w).SetReadDeadline(time.Now())
		}
		setJSONSecurityHeaders(buffer.Header())
		if !hstsEnabled {
			buffer.Header().Del("Strict-Transport-Security")
		}
		stripCORS(buffer.Header())
		buffer.normalize()
		buffer.commit(w)
	})
}

type directWriter struct {
	http.ResponseWriter
	request     *http.Request
	body        *trackedRequestBody
	hstsEnabled bool
	wroteHeader bool
}

func (w *directWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	if w.body.unread(w.request.ContentLength) && w.request.ProtoMajor < 2 {
		w.request.Close = true
		w.Header().Set("Connection", "close")
	}
	if !w.hstsEnabled {
		w.Header().Del("Strict-Transport-Security")
	}
	stripCORS(w.Header())
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *directWriter) Write(value []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(value)
}

func (w *directWriter) resetPanic(r *http.Request) {
	requestID, _ := httpsecurity.RequestIDFromContext(r.Context())
	if requestID == "" {
		requestID = w.Header().Get(httpsecurity.RequestIDHeader)
	}
	strictTransport := w.Header().Get("Strict-Transport-Security")
	insecureTransport := w.Header().Get("X-GFP-Insecure-Transport")
	for key := range w.Header() {
		delete(w.Header(), key)
	}
	setJSONSecurityHeaders(w.Header())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if requestID != "" {
		w.Header().Set(httpsecurity.RequestIDHeader, requestID)
	}
	if w.hstsEnabled && strictTransport != "" {
		w.Header().Set("Strict-Transport-Security", strictTransport)
	}
	if insecureTransport != "" {
		w.Header().Set("X-GFP-Insecure-Transport", insecureTransport)
	}
	w.WriteHeader(http.StatusInternalServerError)
	writeErrorPayload(w.ResponseWriter, "internal_error", "request could not be completed", requestID)
}

func directRecovery(next http.Handler, apiSecurity bool, hstsPolicy ...bool) http.Handler {
	hstsEnabled := configuredHSTS(hstsPolicy)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body *trackedRequestBody
		if r.Body != nil && r.Body != http.NoBody {
			body = &trackedRequestBody{ReadCloser: r.Body}
			r.Body = body
		}
		writer := &directWriter{ResponseWriter: w, request: r, body: body, hstsEnabled: hstsEnabled}
		if apiSecurity {
			setJSONSecurityHeaders(writer.Header())
		}
		completed := false
		func() {
			defer func() {
				_ = recover()
				if !completed && !writer.wroteHeader {
					writer.resetPanic(r)
				}
			}()
			next.ServeHTTP(writer, r)
			completed = true
		}()
		stripCORS(writer.Header())
		if !hstsEnabled {
			writer.Header().Del("Strict-Transport-Security")
		}
		if body.unread(r.ContentLength) {
			_ = http.NewResponseController(w).SetReadDeadline(time.Now())
		}
	})
}

type streamWriter struct {
	destination http.ResponseWriter
	buffer      *bufferedWriter
	request     *http.Request
	body        *trackedRequestBody
	hstsEnabled bool
	streaming   bool
}

func (w *streamWriter) Header() http.Header { return w.buffer.Header() }

func (w *streamWriter) WriteHeader(status int) {
	if w.buffer.wroteHeader {
		return
	}
	if status != http.StatusOK || w.buffer.Header().Get("Content-Type") != "application/octet-stream" {
		w.buffer.WriteHeader(status)
		return
	}
	if w.body.unread(w.request.ContentLength) && w.request.ProtoMajor < 2 {
		w.request.Close = true
		w.buffer.Header().Set("Connection", "close")
	}
	setJSONSecurityHeaders(w.buffer.Header())
	if !w.hstsEnabled {
		w.buffer.Header().Del("Strict-Transport-Security")
	}
	stripCORS(w.buffer.Header())
	stripCORS(w.destination.Header())
	w.destination.Header().Del("Strict-Transport-Security")
	for key, values := range w.buffer.Header() {
		w.destination.Header()[key] = append([]string(nil), values...)
	}
	w.buffer.status = status
	w.buffer.wroteHeader = true
	w.streaming = true
	w.destination.WriteHeader(status)
}

func (w *streamWriter) Write(value []byte) (int, error) {
	if !w.buffer.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.streaming {
		return w.destination.Write(value)
	}
	return w.buffer.body.Write(value)
}

func streamRecovery(next http.Handler, hstsPolicy ...bool) http.Handler {
	hstsEnabled := configuredHSTS(hstsPolicy)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buffer := newBufferedWriter()
		setJSONSecurityHeaders(buffer.Header())
		if hstsEnabled && r.TLS != nil {
			buffer.Header().Set("Strict-Transport-Security", httpsecurity.StrictTransportPolicy)
		}
		var body *trackedRequestBody
		if r.Body != nil && r.Body != http.NoBody {
			body = &trackedRequestBody{ReadCloser: r.Body}
			r.Body = body
		}
		writer := &streamWriter{destination: w, buffer: buffer, request: r, body: body, hstsEnabled: hstsEnabled}
		completed := false
		abortStream := false
		func() {
			defer func() {
				_ = recover()
				if !completed {
					if writer.streaming {
						abortStream = true
					} else {
						buffer.resetPanic()
					}
				}
			}()
			next.ServeHTTP(writer, r)
			completed = true
		}()
		if abortStream {
			panic(http.ErrAbortHandler)
		}
		if body.unread(r.ContentLength) {
			if r.ProtoMajor < 2 && !writer.streaming {
				r.Close = true
				buffer.Header().Set("Connection", "close")
			}
			_ = http.NewResponseController(w).SetReadDeadline(time.Now())
		}
		if writer.streaming {
			return
		}
		setJSONSecurityHeaders(buffer.Header())
		if !hstsEnabled {
			buffer.Header().Del("Strict-Transport-Security")
		}
		stripCORS(buffer.Header())
		buffer.normalize()
		buffer.commit(w)
	})
}

func routeAwareRecovery(next http.Handler, hstsPolicy ...bool) http.Handler {
	hstsEnabled := configuredHSTS(hstsPolicy)
	jsonHandler := bufferedRecovery(next, hstsEnabled)
	uiHandler := directRecovery(next, true, hstsEnabled)
	streamHandler := streamRecovery(next, hstsEnabled)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hstsEnabled && r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", httpsecurity.StrictTransportPolicy)
		} else {
			w.Header().Del("Strict-Transport-Security")
		}
		switch {
		case isUIPath(r.URL.Path):
			uiHandler.ServeHTTP(w, r)
		case isStreamingRoute(r):
			streamHandler.ServeHTTP(w, r)
		default:
			jsonHandler.ServeHTTP(w, r)
		}
	})
}

func configuredHSTS(policy []bool) bool {
	return len(policy) == 0 || policy[0]
}

func requestBodyUnread(r *http.Request) bool {
	body, ok := r.Body.(*trackedRequestBody)
	return ok && body.unread(r.ContentLength)
}

func stripCORS(header http.Header) {
	for key := range header {
		if strings.HasPrefix(strings.ToLower(key), "access-control-") {
			delete(header, key)
		}
	}
}

func (a *app) health(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	c.Status(http.StatusNoContent)
}

func (a *app) ui(c *gin.Context) {
	a.webUI.ServeHTTP(c.Writer, c.Request)
}

func (a *app) readiness(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := a.ready(c.Request.Context()); err != nil {
		writeError(c.Writer, c.Request, http.StatusServiceUnavailable, "service_unavailable", "service is not ready", false)
		return
	}
	c.Status(http.StatusNoContent)
}

func (a *app) notFound(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeError(c.Writer, c.Request, http.StatusNotFound, "not_found", "resource was not found", false)
}

func (a *app) methodNotAllowed(c *gin.Context) {
	methods := allowedMethods(c.Request.URL.Path)
	if len(methods) == 0 {
		writeError(c.Writer, c.Request, http.StatusInternalServerError, "internal_error", "request could not be completed", false)
		return
	}
	c.Header("Allow", strings.Join(methods, ", "))
	writeError(c.Writer, c.Request, http.StatusMethodNotAllowed, "method_not_allowed", "method is not allowed", false)
}

func allowedMethods(path string) []string {
	seen := make(map[string]struct{})
	for _, route := range routeInventory {
		if routePathMatches(route.path, path) {
			seen[route.method] = struct{}{}
		}
	}
	methods := make([]string, 0, len(seen))
	for method := range seen {
		methods = append(methods, method)
	}
	sort.Strings(methods)
	return methods
}

func routePathMatches(pattern, path string) bool {
	if pattern == path {
		return true
	}
	patternParts := strings.Split(pattern, "/")
	pathParts := strings.Split(path, "/")
	if len(patternParts) != len(pathParts) {
		return false
	}
	for i := range patternParts {
		if strings.HasPrefix(patternParts[i], ":") && len(patternParts[i]) > 1 {
			if pathParts[i] == "" {
				return false
			}
			continue
		}
		if patternParts[i] != pathParts[i] {
			return false
		}
	}
	return true
}

var (
	errInvalidRequest = errors.New("secureapp: invalid request")
	errInvalidOptions = errors.New("secureapp: invalid options")
	errLengthRequired = errors.New("secureapp: content length is required")
)

func requireEmptyBody(r *http.Request) error {
	if _, present := headerValues(r.Header, "Transfer-Encoding"); len(r.TransferEncoding) != 0 || present || r.ContentLength != 0 {
		return errInvalidRequest
	}
	if r.Body == nil {
		return nil
	}
	var one [1]byte
	n, err := r.Body.Read(one[:])
	if n != 0 || (err != nil && !errors.Is(err, io.EOF)) {
		return errInvalidRequest
	}
	return nil
}

func headerValues(header http.Header, name string) ([]string, bool) {
	var result []string
	found := false
	for key, values := range header {
		if strings.EqualFold(key, name) {
			found = true
			result = append(result, values...)
		}
	}
	return result, found
}

func strictHeader(r *http.Request, name string) (string, bool, error) {
	values, found := headerValues(r.Header, name)
	if !found {
		return "", false, nil
	}
	if len(values) != 1 || values[0] == "" || strings.TrimSpace(values[0]) != values[0] || strings.Contains(values[0], ",") {
		return "", true, errInvalidRequest
	}
	return values[0], true, nil
}

func singleSyntaxHeader(r *http.Request, name string) (string, bool, error) {
	values, found := headerValues(r.Header, name)
	if !found {
		return "", false, nil
	}
	if len(values) != 1 || values[0] == "" || strings.TrimSpace(values[0]) != values[0] {
		return "", true, errInvalidRequest
	}
	return values[0], true, nil
}

func canonicalPositiveDecimal(value string) (int64, error) {
	if value == "" || value[0] == '0' || value[0] == '+' || value[0] == '-' {
		return 0, errInvalidRequest
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return 0, errInvalidRequest
		}
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 || strconv.FormatInt(parsed, 10) != value {
		return 0, errInvalidRequest
	}
	return parsed, nil
}
