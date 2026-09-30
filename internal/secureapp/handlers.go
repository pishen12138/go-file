package secureapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
)

type secretBytes []byte

func (value *secretBytes) UnmarshalJSON(data []byte) error {
	var decoded string
	if len(data) == 0 || bytes.Equal(data, []byte("null")) || json.Unmarshal(data, &decoded) != nil {
		return errInvalidRequest
	}
	*value = append((*value)[:0], decoded...)
	return nil
}

func erase(value []byte) {
	for i := range value {
		value[i] = 0
	}
}

type bootstrapInput struct {
	Username        string      `json:"username"`
	Password        secretBytes `json:"password"`
	BootstrapSecret secretBytes `json:"bootstrap_secret"`
}

type loginInput struct {
	Username string      `json:"username"`
	Password secretBytes `json:"password"`
	Redirect *string     `json:"redirect,omitempty"`
}

type passwordInput struct {
	NewPassword secretBytes `json:"new_password"`
}

type createUserInput struct {
	Username string      `json:"username"`
	Password secretBytes `json:"password"`
}

type roleInput struct {
	Role string `json:"role"`
}

type statusInput struct {
	Status string `json:"status"`
}

type resetRequiredInput struct {
	ResetRequired bool `json:"reset_required"`
}

type httpListenerControlInput struct {
	ContractVersion  int64       `json:"contract_version"`
	DesiredState     string      `json:"desired_state"`
	ExpectedVersion  string      `json:"expected_version"`
	CurrentPassword  secretBytes `json:"current_password"`
	RiskConfirmation string      `json:"risk_confirmation"`
}

type httpListenerControlOutput struct {
	ContractVersion int64                          `json:"contract_version"`
	DesiredState    authn.HTTPListenerDesiredState `json:"desired_state"`
	EffectiveState  authn.HTTPListenerDesiredState `json:"effective_state"`
	StateVersion    string                         `json:"state_version"`
	UpdatedAt       string                         `json:"updated_at"`
	Controllable    bool                           `json:"controllable"`
	CSRFToken       string                         `json:"csrf_token,omitempty"`
}

type optionalRFC3339 struct {
	present bool
	value   time.Time
}

func (value *optionalRFC3339) UnmarshalJSON(data []byte) error {
	value.present = true
	var text string
	if bytes.Equal(data, []byte("null")) || json.Unmarshal(data, &text) != nil || text == "" {
		return errInvalidRequest
	}
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return errInvalidRequest
	}
	value.value = parsed
	return nil
}

type createTokenInput struct {
	Name      string          `json:"name"`
	Scopes    []authn.Scope   `json:"scopes"`
	ExpiresAt optionalRFC3339 `json:"expires_at"`
}

type userOutput struct {
	ID            int64      `json:"id"`
	Username      string     `json:"username"`
	Role          string     `json:"role"`
	Status        string     `json:"status,omitempty"`
	ResetRequired bool       `json:"reset_required,omitempty"`
	CreatedAt     *time.Time `json:"created_at,omitempty"`
}

type tokenMetadataOutput struct {
	ID         int64         `json:"id"`
	Name       string        `json:"name"`
	Scopes     []authn.Scope `json:"scopes"`
	ExpiresAt  time.Time     `json:"expires_at"`
	RevokedAt  *time.Time    `json:"revoked_at,omitempty"`
	LastUsedAt *time.Time    `json:"last_used_at,omitempty"`
	CreatedAt  time.Time     `json:"created_at"`
}

type resourceOutput struct {
	ID               int64     `json:"id"`
	OwnerID          int64     `json:"owner_id"`
	OriginalFilename string    `json:"original_filename"`
	ContentType      string    `json:"content_type"`
	Size             int64     `json:"size"`
	SHA256           string    `json:"sha256"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func publicResource(resource authn.Resource) resourceOutput {
	return resourceOutput{
		ID: resource.ID, OwnerID: resource.OwnerID, OriginalFilename: resource.OriginalFilename,
		ContentType: resource.ContentType, Size: resource.Size, SHA256: resource.SHA256,
		Status: resource.Status, CreatedAt: resource.CreatedAt, UpdatedAt: resource.UpdatedAt,
	}
}

type authenticated struct {
	actor   authn.Actor
	session bool
	bearer  bool
}

func auditMetadata(r *http.Request, source authn.Source) authn.AuditMetadata {
	requestID, _ := httpsecurity.RequestIDFromContext(r.Context())
	return authn.AuditMetadata{RequestID: requestID, Source: source}
}

func browserBinding(r *http.Request) authn.BrowserBinding {
	authority, _ := requestAuthority(r)
	return authn.BrowserBinding{Origin: authority.Origin}
}

func validateBrowserOrigin(r *http.Request) error {
	authority, ok := requestAuthority(r)
	if !ok {
		return httpsecurity.ErrOrigin
	}
	return httpsecurity.ValidateRequestOrigin(r, authority)
}

func (a *app) requireHTTPSListenerControl(c *gin.Context) bool {
	if a.httpListener == nil {
		writeError(c.Writer, c.Request, http.StatusNotFound, "not_found", "resource was not found", false)
		return false
	}
	authority, ok := requestAuthority(c.Request)
	if !ok || authority.Scheme != "https" {
		writeError(c.Writer, c.Request, http.StatusUpgradeRequired, "https_required", "HTTPS is required", false)
		return false
	}
	return true
}

func (a *app) getHTTPListenerControl(c *gin.Context) {
	if !a.requireHTTPSListenerControl(c) {
		return
	}
	if err := validateHTTPListenerControlMetadata(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	authenticated, err := a.authenticate(c.Request, nil, true, false)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	state, err := a.auth.HTTPListenerControlState(c.Request.Context(), authenticated.actor)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, httpListenerOutput(state, a.httpListener.EffectiveState(), ""))
}

func (a *app) putHTTPListenerControl(c *gin.Context) {
	if !a.requireHTTPSListenerControl(c) {
		return
	}
	authenticated, err := a.authenticate(c.Request, nil, true, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := a.allow(c.Request, RateLimitPasswordReauthentication); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := validateHTTPListenerControlMetadata(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	var input httpListenerControlInput
	if err := decodeJSON(c.Request, &input, 8<<10); err != nil {
		erase(input.CurrentPassword)
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	defer erase(input.CurrentPassword)
	expectedVersion, err := canonicalPositiveDecimal(input.ExpectedVersion)
	desiredState := authn.HTTPListenerDesiredState(input.DesiredState)
	if err != nil || input.ContractVersion != authn.HTTPListenerContractVersion || len(input.CurrentPassword) == 0 ||
		!validHTTPListenerRiskConfirmation(desiredState, input.RiskConfirmation) {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	transition, err := a.httpListener.Prepare(c.Request.Context(), desiredState)
	if err != nil {
		if !nilInterface(transition) {
			transition.Abort()
		}
		writeError(c.Writer, c.Request, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable", false)
		return
	}
	if nilInterface(transition) {
		writeError(c.Writer, c.Request, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable", false)
		return
	}
	transitionComplete := false
	defer func() {
		if !transitionComplete {
			transition.Abort()
		}
	}()
	result, err := a.auth.SetHTTPListenerControl(c.Request.Context(), authenticated.actor, authn.HTTPListenerControlRequest{
		DesiredState: desiredState, ExpectedVersion: expectedVersion, CurrentPassword: []byte(input.CurrentPassword),
		RiskConfirmation: input.RiskConfirmation, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	commitErr := transition.Commit()
	transitionComplete = true
	if !setSessionCookies(c.Writer, c.Request, result.SessionCredentials, a.clock()) {
		writeError(c.Writer, c.Request, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable", false)
		return
	}
	if commitErr != nil {
		writeError(c.Writer, c.Request, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable", false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, httpListenerOutput(result.State, a.httpListener.EffectiveState(), result.SessionCredentials.CSRFToken))
}

func validateHTTPListenerControlMetadata(r *http.Request) error {
	if r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
		return errInvalidRequest
	}
	if _, present := headerValues(r.Header, "Range"); present {
		return errInvalidRequest
	}
	return nil
}

func validHTTPListenerRiskConfirmation(desired authn.HTTPListenerDesiredState, confirmation string) bool {
	switch desired {
	case authn.HTTPListenerEnabled:
		return confirmation == authn.HTTPListenerEnableRiskConfirmation
	case authn.HTTPListenerDisabled:
		return confirmation == authn.HTTPListenerDisableRiskConfirmation
	default:
		return false
	}
}

func httpListenerOutput(state authn.HTTPListenerState, effective authn.HTTPListenerDesiredState, csrf string) httpListenerControlOutput {
	return httpListenerControlOutput{
		ContractVersion: state.ContractVersion, DesiredState: state.DesiredState, EffectiveState: effective,
		StateVersion: strconv.FormatInt(state.StateVersion, 10), UpdatedAt: state.UpdatedAt.Format(time.RFC3339Nano),
		Controllable: true, CSRFToken: csrf,
	}
}

func (a *app) setupStatus(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	status, err := a.auth.InstallationStatus(c.Request.Context())
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Installed      bool `json:"installed"`
		SetupAvailable bool `json:"setup_available"`
	}{Installed: status.Installed, SetupAvailable: status.SetupAvailable})
}

func (a *app) bootstrap(c *gin.Context) {
	if err := validateBrowserOrigin(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := a.allow(c.Request, RateLimitBootstrap); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := requireNoCredentials(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodBootstrap, "bootstrap_request_rejected", err), false)
		return
	}
	var input bootstrapInput
	if err := decodeJSON(c.Request, &input, 4<<10); err != nil {
		erase(input.Password)
		erase(input.BootstrapSecret)
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodBootstrap, "bootstrap_request_rejected", err), false)
		return
	}
	defer erase(input.Password)
	defer erase(input.BootstrapSecret)
	secret := make([]byte, base64.RawURLEncoding.DecodedLen(len(input.BootstrapSecret)))
	n, err := base64.RawURLEncoding.Strict().Decode(secret, input.BootstrapSecret)
	if err != nil || n != 32 {
		erase(secret)
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodBootstrap, "bootstrap_request_rejected", errInvalidRequest), false)
		return
	}
	secret = secret[:n]
	defer erase(secret)
	canonical := make([]byte, base64.RawURLEncoding.EncodedLen(len(secret)))
	base64.RawURLEncoding.Encode(canonical, secret)
	if !bytes.Equal(canonical, input.BootstrapSecret) {
		erase(canonical)
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodBootstrap, "bootstrap_request_rejected", errInvalidRequest), false)
		return
	}
	erase(canonical)
	user, err := a.auth.BootstrapNetwork(c.Request.Context(), authn.BootstrapNetworkRequest{
		BootstrapRequest: authn.BootstrapRequest{
			Username: input.Username, Password: []byte(input.Password),
			Audit: auditMetadata(c.Request, authn.SourceWeb),
		},
		Secret: secret,
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if a.activateRuntime != nil {
		if err := a.activateRuntime(c.Request.Context()); err != nil {
			writeError(c.Writer, c.Request, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable", false)
			return
		}
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		User userOutput `json:"user"`
	}{User: userOutput{ID: user.ID, Username: user.Username, Role: user.Role, Status: user.Status, ResetRequired: user.ResetRequired, CreatedAt: &user.CreatedAt}})
}

func (a *app) beginLogin(c *gin.Context) {
	if err := validateBrowserOrigin(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodPassword, "origin_rejected", err), false)
		return
	}
	if err := a.allow(c.Request, RateLimitBeginLogin); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	state, inspectErr := inspectCredentials(c.Request)
	if inspectErr != nil || state.authorization || state.sessionCount > 1 {
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodPassword, "ambiguous_credentials", authn.ErrUnauthenticated), false)
		return
	}
	replaceStaleCookie := false
	if state.sessionCount == 1 {
		if _, err := a.auth.AuthenticateSession(c.Request.Context(), state.sessionValue, auditMetadata(c.Request, authn.SourceWeb), browserBinding(c.Request)); err == nil {
			writeMappedError(c.Writer, c.Request, authn.ErrUnauthenticated, false)
			return
		} else if !errors.Is(err, authn.ErrUnauthenticated) {
			writeMappedError(c.Writer, c.Request, err, false)
			return
		}
		replaceStaleCookie = true
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	credentials, err := a.auth.BeginLogin(c.Request.Context(), auditMetadata(c.Request, authn.SourceWeb), browserBinding(c.Request))
	if err != nil {
		if replaceStaleCookie {
			clearSessionCookie(c.Writer, c.Request)
		}
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !setSessionCookies(c.Writer, c.Request, credentials, a.clock()) {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		CSRFToken string    `json:"csrf_token"`
		ExpiresAt time.Time `json:"expires_at"`
	}{CSRFToken: credentials.CSRFToken, ExpiresAt: credentials.Session.AbsoluteExpiresAt})
}

func (a *app) login(c *gin.Context) {
	if err := validateBrowserOrigin(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodPassword, "origin_rejected", err), false)
		return
	}
	if err := a.allow(c.Request, RateLimitPasswordLogin); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	state, inspectErr := inspectCredentials(c.Request)
	clearable := inspectErr == nil && !state.authorization && state.sessionCount == 1 && state.sessionValue != ""
	cookie, err := requiredSessionCookieState(state, inspectErr, true)
	if err != nil {
		if clearable {
			clearSessionCookie(c.Writer, c.Request)
		}
		reason := "credentials_missing"
		if inspectErr != nil {
			reason = "ambiguous_credentials"
		}
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodPassword, reason, err), false)
		return
	}
	csrf, present, err := strictHeader(c.Request, "X-CSRF-Token")
	if err != nil || !present || state.csrfCount != 1 || state.csrfValue == "" || state.csrfValue != csrf {
		if clearable {
			clearSessionCookie(c.Writer, c.Request)
		}
		writeMappedError(c.Writer, c.Request, a.boundaryDenial(c.Request, authn.AuthMethodPassword, "csrf_rejected", authn.ErrCSRF), false)
		return
	}
	var input loginInput
	if err := decodeJSON(c.Request, &input, 8<<10); err != nil {
		erase(input.Password)
		if clearable {
			clearSessionCookie(c.Writer, c.Request)
		}
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	defer erase(input.Password)
	redirect := ""
	if input.Redirect != nil && *input.Redirect != "" {
		redirect, err = httpsecurity.CanonicalLocalRedirect(*input.Redirect)
		if err != nil {
			if clearable {
				clearSessionCookie(c.Writer, c.Request)
			}
			writeMappedError(c.Writer, c.Request, err, false)
			return
		}
	}
	credentials, err := a.auth.Login(c.Request.Context(), authn.LoginRequest{
		Username: input.Username, Password: []byte(input.Password), PreAuthCookie: cookie,
		PreAuthCSRF: csrf, Audit: auditMetadata(c.Request, authn.SourceWeb),
		Binding: browserBinding(c.Request),
	})
	if err != nil {
		if clearable {
			clearSessionCookie(c.Writer, c.Request)
		}
		writeLoginError(c.Writer, c.Request, err)
		return
	}
	if !setSessionCookies(c.Writer, c.Request, credentials, a.clock()) {
		clearSessionCookie(c.Writer, c.Request)
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		User      userOutput `json:"user"`
		CSRFToken string     `json:"csrf_token"`
		Redirect  string     `json:"redirect"`
	}{
		User:      userOutput{ID: credentials.Session.UserID, Username: credentials.Session.Username, Role: credentials.Session.Role},
		CSRFToken: credentials.CSRFToken, Redirect: redirect,
	})
}

func (a *app) session(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	state, inspectErr := inspectCredentials(c.Request)
	cookie, err := requiredSessionCookieState(state, inspectErr, true)
	if err != nil || state.csrfCount != 1 || state.csrfValue == "" {
		writeMappedError(c.Writer, c.Request, authn.ErrUnauthenticated, false)
		return
	}
	if err := a.allow(c.Request, RateLimitSessionAuthentication); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	principal, err := a.auth.AuthenticateSession(c.Request.Context(), cookie, auditMetadata(c.Request, authn.SourceWeb), browserBinding(c.Request))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := a.auth.VerifyCSRF(c.Request.Context(), principal.Actor, state.csrfValue, browserBinding(c.Request)); err != nil {
		writeMappedError(c.Writer, c.Request, authn.ErrUnauthenticated, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		User              userOutput `json:"user"`
		IdleExpiresAt     time.Time  `json:"idle_expires_at"`
		AbsoluteExpiresAt time.Time  `json:"absolute_expires_at"`
	}{
		User:          userOutput{ID: principal.UserID, Username: principal.Username, Role: principal.Role},
		IdleExpiresAt: principal.IdleExpiresAt, AbsoluteExpiresAt: principal.AbsoluteExpiresAt,
	})
}

func (a *app) logout(c *gin.Context) {
	authenticated, err := a.authenticate(c.Request, nil, true, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := a.auth.Logout(c.Request.Context(), authenticated.actor, auditMetadata(c.Request, authn.SourceWeb)); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	clearSessionCookie(c.Writer, c.Request)
	c.Status(http.StatusNoContent)
}

func (a *app) changePassword(c *gin.Context) {
	authenticated, err := a.authenticate(c.Request, nil, true, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	var input passwordInput
	if err := decodeJSON(c.Request, &input, 8<<10); err != nil {
		erase(input.NewPassword)
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	defer erase(input.NewPassword)
	credentials, err := a.auth.ChangePassword(c.Request.Context(), authenticated.actor, authn.ChangePasswordRequest{NewPassword: []byte(input.NewPassword), Audit: auditMetadata(c.Request, authn.SourceWeb)})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !setSessionCookies(c.Writer, c.Request, credentials, a.clock()) {
		clearSessionCookie(c.Writer, c.Request)
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		User      userOutput `json:"user"`
		CSRFToken string     `json:"csrf_token"`
	}{User: userOutput{ID: credentials.Session.UserID, Username: credentials.Session.Username, Role: credentials.Session.Role, Status: authn.UserStatusActive}, CSRFToken: credentials.CSRFToken})
}

func (a *app) createUser(c *gin.Context) {
	authenticated, err := a.authenticate(c.Request, nil, true, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	var input createUserInput
	if err := decodeJSON(c.Request, &input, 8<<10); err != nil {
		erase(input.Password)
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	defer erase(input.Password)
	user, err := a.auth.CreateUser(c.Request.Context(), authenticated.actor, authn.CreateUserRequest{Username: input.Username, Password: []byte(input.Password), Audit: auditMetadata(c.Request, authn.SourceWeb)})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		User userOutput `json:"user"`
	}{User: userOutput{ID: user.ID, Username: user.Username, Role: user.Role, Status: user.Status, ResetRequired: user.ResetRequired, CreatedAt: &user.CreatedAt}})
}

func (a *app) resetUserPassword(c *gin.Context) {
	authenticated, userID, ok := a.authenticateUserMutation(c)
	if !ok {
		return
	}
	var input passwordInput
	if err := decodeJSON(c.Request, &input, 8<<10); err != nil {
		erase(input.NewPassword)
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	defer erase(input.NewPassword)
	if err := a.auth.ResetPassword(c.Request.Context(), authenticated.actor, authn.ResetUserPasswordRequest{UserID: userID, NewPassword: []byte(input.NewPassword), Audit: auditMetadata(c.Request, authn.SourceWeb)}); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if userID == authenticated.actor.UserID() {
		clearSessionCookie(c.Writer, c.Request)
	}
	c.Status(http.StatusNoContent)
}

func (a *app) setUserRole(c *gin.Context) {
	authenticated, userID, ok := a.authenticateUserMutation(c)
	if !ok {
		return
	}
	var input roleInput
	if err := decodeJSON(c.Request, &input, 2<<10); err != nil || input.Role != authn.RoleAdmin && input.Role != authn.RoleUser {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	credentials, err := a.auth.SetUserRole(c.Request.Context(), authenticated.actor, authn.SetUserRoleRequest{UserID: userID, Role: input.Role, Audit: auditMetadata(c.Request, authn.SourceWeb)})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if userID != authenticated.actor.UserID() {
		c.Status(http.StatusNoContent)
		return
	}
	if !setSessionCookies(c.Writer, c.Request, credentials, a.clock()) {
		clearSessionCookie(c.Writer, c.Request)
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		User      userOutput `json:"user"`
		CSRFToken string     `json:"csrf_token"`
	}{User: userOutput{ID: credentials.Session.UserID, Username: credentials.Session.Username, Role: credentials.Session.Role, Status: authn.UserStatusActive}, CSRFToken: credentials.CSRFToken})
}

func (a *app) setUserStatus(c *gin.Context) {
	authenticated, userID, ok := a.authenticateUserMutation(c)
	if !ok {
		return
	}
	var input statusInput
	if err := decodeJSON(c.Request, &input, 2<<10); err != nil || input.Status != authn.UserStatusActive && input.Status != authn.UserStatusDisabled {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	if _, err := a.auth.SetUserStatus(c.Request.Context(), authenticated.actor, authn.SetUserStatusRequest{UserID: userID, Status: input.Status, Audit: auditMetadata(c.Request, authn.SourceWeb)}); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if userID == authenticated.actor.UserID() {
		clearSessionCookie(c.Writer, c.Request)
	}
	c.Status(http.StatusNoContent)
}

func (a *app) requireUserPasswordReset(c *gin.Context) {
	authenticated, userID, ok := a.authenticateUserMutation(c)
	if !ok {
		return
	}
	var input resetRequiredInput
	if err := decodeJSON(c.Request, &input, 2<<10); err != nil || !input.ResetRequired {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	if err := a.auth.RequirePasswordReset(c.Request.Context(), authenticated.actor, authn.UserMutationRequest{UserID: userID, Audit: auditMetadata(c.Request, authn.SourceWeb)}); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if userID == authenticated.actor.UserID() {
		clearSessionCookie(c.Writer, c.Request)
	}
	c.Status(http.StatusNoContent)
}

func (a *app) revokeUserCredentials(c *gin.Context) {
	authenticated, userID, ok := a.authenticateUserMutation(c)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := a.auth.RevokeUserCredentials(c.Request.Context(), authenticated.actor, authn.UserMutationRequest{UserID: userID, Audit: auditMetadata(c.Request, authn.SourceWeb)}); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if userID == authenticated.actor.UserID() {
		clearSessionCookie(c.Writer, c.Request)
	}
	c.Status(http.StatusNoContent)
}

func (a *app) invalidateAllSessions(c *gin.Context) {
	authenticated, err := a.authenticate(c.Request, nil, true, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if _, err := a.auth.InvalidateAllSessions(c.Request.Context(), authenticated.actor, auditMetadata(c.Request, authn.SourceWeb)); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	clearSessionCookie(c.Writer, c.Request)
	c.Status(http.StatusNoContent)
}

func (a *app) authenticateUserMutation(c *gin.Context) (authenticated, int64, bool) {
	authenticated, err := a.authenticate(c.Request, nil, true, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return authenticated, 0, false
	}
	userID, err := canonicalPositiveDecimal(c.Param("userID"))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return authenticated, 0, false
	}
	return authenticated, userID, true
}

func (a *app) createToken(c *gin.Context) {
	authenticated, err := a.authenticate(c.Request, nil, true, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, bearerAttempt(c.Request))
		return
	}
	var input createTokenInput
	if err := decodeJSON(c.Request, &input, 8<<10); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := validateScopes(input.Scopes); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !input.ExpiresAt.present {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	credentials, err := a.auth.CreateToken(c.Request.Context(), authenticated.actor, authn.CreateTokenRequest{
		Name: input.Name, Scopes: input.Scopes, ExpiresAt: input.ExpiresAt.value,
		Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, authenticated.bearer)
		return
	}
	metadata := credentials.Metadata
	writeJSON(c.Writer, http.StatusCreated, struct {
		Token    string              `json:"token"`
		Metadata tokenMetadataOutput `json:"metadata"`
	}{Token: credentials.Token, Metadata: tokenMetadataOutput{
		ID: metadata.ID, Name: metadata.Name, Scopes: metadata.Scopes, ExpiresAt: metadata.ExpiresAt,
		RevokedAt: metadata.RevokedAt, LastUsedAt: metadata.LastUsedAt, CreatedAt: metadata.CreatedAt,
	}})
}

func (a *app) revokeToken(c *gin.Context) {
	authenticated, err := a.authenticate(c.Request, nil, true, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, bearerAttempt(c.Request))
		return
	}
	tokenID, err := canonicalPositiveDecimal(c.Param("tokenID"))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	err = a.auth.RevokeToken(c.Request.Context(), authenticated.actor, tokenID, auditMetadata(c.Request, authn.SourceWeb))
	if errors.Is(err, authn.ErrPermissionDenied) {
		writeError(c.Writer, c.Request, http.StatusNotFound, "not_found", "resource was not found", false)
		return
	}
	if errors.Is(err, authn.ErrRevoked) {
		writeError(c.Writer, c.Request, http.StatusConflict, "conflict", "request conflicts with current state", false)
		return
	}
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, authenticated.bearer)
		return
	}
	c.Status(http.StatusNoContent)
}

func (a *app) listResources(c *gin.Context) {
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	beforeID, limit, err := resourcePageQuery(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	authenticated, err := a.authenticate(c.Request, nil, true, false)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListResources(c.Request.Context(), authenticated.actor, beforeID, limit)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	resources := make([]resourceOutput, len(page.Resources))
	for index := range page.Resources {
		resources[index] = publicResource(page.Resources[index])
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Resources    []resourceOutput `json:"resources"`
		NextBeforeID int64            `json:"next_before_id,omitempty"`
		HasMore      bool             `json:"has_more"`
	}{Resources: resources, NextBeforeID: page.NextBeforeID, HasMore: page.HasMore})
}

func resourcePageQuery(r *http.Request) (int64, int, error) {
	beforeID := int64(0)
	limit := 20
	if r.URL.RawQuery == "" {
		if r.URL.ForceQuery {
			return 0, 0, errInvalidRequest
		}
		return beforeID, limit, nil
	}
	seen := make(map[string]bool, 2)
	for _, field := range strings.Split(r.URL.RawQuery, "&") {
		name, value, found := strings.Cut(field, "=")
		if !found || value == "" || seen[name] || name != "before_id" && name != "limit" {
			return 0, 0, errInvalidRequest
		}
		seen[name] = true
		parsed, err := canonicalPositiveDecimal(value)
		if err != nil {
			return 0, 0, errInvalidRequest
		}
		if name == "before_id" {
			beforeID = parsed
			continue
		}
		if parsed > 100 {
			return 0, 0, errInvalidRequest
		}
		limit = int(parsed)
	}
	return beforeID, limit, nil
}

func (a *app) getResource(c *gin.Context) {
	authenticated, resourceID, ok := a.authenticateResource(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	resource, err := a.auth.GetResource(c.Request.Context(), authenticated.actor, resourceID)
	if err != nil {
		writeConcealedResourceError(c.Writer, c.Request, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Resource resourceOutput `json:"resource"`
	}{Resource: publicResource(resource)})
}

func (a *app) downloadResource(c *gin.Context) {
	authenticated, resourceID, ok := a.authenticateResource(c, false)
	if !ok {
		return
	}
	if _, err := a.auth.GetResource(c.Request.Context(), authenticated.actor, resourceID); err != nil {
		writeConcealedResourceError(c.Writer, c.Request, err)
		return
	}
	if _, present := headerValues(c.Request.Header, "Range"); present {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	preview := isResourcePreviewRoute(c.Request)
	var resource authn.ResourceDownloadDescriptor
	var err error
	if preview {
		resource, err = a.auth.AdmitResourcePreview(c.Request.Context(), authenticated.actor, resourceID)
	} else {
		resource, err = a.auth.AdmitResourceDownload(c.Request.Context(), authenticated.actor, resourceID)
	}
	if err != nil {
		writeConcealedResourceError(c.Writer, c.Request, err)
		return
	}
	admitted := resource.TrafficAttemptID != ""
	defer func() {
		if admitted {
			_ = a.releaseTrafficAttempt(c.Request.Context(), resource.TrafficAttemptID)
		}
	}()
	if preview && p3ApprovedInlineMIME(resource.InlineMIME) == "" {
		writeConcealedResourceError(c.Writer, c.Request, authn.ErrNotFound)
		return
	}
	if a.streamResource(c.Writer, c.Request, authenticated.actor, resource, &admitted) {
		return
	}
}

func (a *app) authenticateResource(c *gin.Context, csrf bool) (authenticated, int64, bool) {
	authenticated, err := a.authenticate(c.Request, nil, true, csrf)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return authenticated, 0, false
	}
	resourceID, err := canonicalPositiveDecimal(c.Param("resourceID"))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return authenticated, 0, false
	}
	return authenticated, resourceID, true
}

func writeConcealedResourceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, authn.ErrNotFound) || errors.Is(err, authn.ErrPermissionDenied) {
		writeError(w, r, http.StatusNotFound, "not_found", "resource was not found", false)
		return
	}
	writeMappedError(w, r, err, false)
}

func (a *app) streamResource(w http.ResponseWriter, r *http.Request, actor authn.Actor, resource authn.ResourceDownloadDescriptor, admitted *bool) bool {
	permit, ok := requestHashPermit(r)
	if !ok {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "request could not be completed", false)
		return false
	}
	blob, err := a.intake.OpenVerifiedBlob(r.Context(), intake.BlobDescriptor{
		StorageKey: resource.StorageKey, ArtifactID: resource.ArtifactID,
		ArtifactIdentity: resource.ArtifactIdentity, Size: resource.Size, SHA256: resource.SHA256,
	})
	// OpenVerifiedBlob completes the full artifact hash. Release that scarce
	// permit immediately; the download permit remains held by serveHTTP.
	permit.Release()
	if err != nil {
		if blob != nil {
			_ = blob.Close()
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "request could not be completed", false)
		return false
	}
	defer blob.Close()
	if blob.Size() != resource.Size || resource.Size < 0 {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "request could not be completed", false)
		return false
	}
	dispositionType, contentType := "attachment", "application/octet-stream"
	if isResourcePreviewRoute(r) {
		dispositionType, contentType = "inline", resource.InlineMIME
	}
	disposition := mime.FormatMediaType(dispositionType, map[string]string{"filename": resource.OriginalFilename})
	if disposition == "" {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "request could not be completed", false)
		return false
	}
	if err := a.auth.CommitResourceDownload(r.Context(), actor, resource); err != nil {
		writeMappedError(w, r, err, false)
		return false
	}
	*admitted = false
	intent := resource.TrafficAttemptID != ""
	outcome := authn.ShareV2TransferInterrupted
	writer := &countingWriter{Writer: &bandwidthWriter{ctx: r.Context(), writer: w, limiter: a.bandwidth, policy: resource.Bandwidth}}
	defer func() {
		if intent {
			_ = a.settleTrafficAttempt(r.Context(), resource.TrafficAttemptID, outcome, writer.written)
		}
	}()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Content-Length", strconv.FormatInt(resource.Size, 10))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", httpsecurity.ContentSecurityPolicy)
	w.WriteHeader(http.StatusOK)
	written, err := io.CopyBuffer(writer, io.LimitReader(blob, resource.Size), make([]byte, downloadCopyBufferSize))
	if err == nil && written == resource.Size {
		outcome = authn.ShareV2TransferCompleted
	}
	settleErr := a.settleTrafficAttempt(r.Context(), resource.TrafficAttemptID, outcome, written)
	if settleErr == nil {
		intent = false
	}
	if err != nil || written != resource.Size || settleErr != nil {
		panic(http.ErrAbortHandler)
	}
	return true
}

type countingWriter struct {
	io.Writer
	written int64
}

func (w *countingWriter) Write(value []byte) (int, error) {
	n, err := w.Writer.Write(value)
	w.written += int64(n)
	return n, err
}

func (a *app) releaseTrafficAttempt(requestContext context.Context, attemptID string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(requestContext), 5*time.Second)
	defer cancel()
	return a.auth.ReleaseTrafficDownload(ctx, attemptID)
}

func (a *app) settleTrafficAttempt(requestContext context.Context, attemptID, outcome string, actualBytes int64) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(requestContext), 5*time.Second)
	defer cancel()
	return a.auth.SettleTrafficDownload(ctx, attemptID, outcome, actualBytes)
}

func (a *app) upload(c *gin.Context) {
	authenticated, err := a.authenticate(c.Request, []authn.Scope{authn.ScopeUpload}, false, true)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, bearerAttempt(c.Request))
		return
	}
	contentType, present, err := singleSyntaxHeader(c.Request, "Content-Type")
	if err != nil || !present {
		writeMappedError(c.Writer, c.Request, a.recordUploadRejection(c.Request.Context(), authenticated.actor, intake.ErrTypeMismatch, intake.ErrInvalidRequest), false)
		return
	}
	expected, filename, declaredMIME, payload, err := a.uploadPayload(c.Writer, c.Request, contentType)
	if err != nil {
		auditReason := err
		if errors.Is(err, errLengthRequired) {
			auditReason = intake.ErrExpectedSize
		}
		rejection := a.recordUploadRejection(c.Request.Context(), authenticated.actor, err, auditReason)
		if errors.Is(rejection, intake.ErrTypeMismatch) {
			writeError(c.Writer, c.Request, http.StatusUnsupportedMediaType, "unsupported_media_type", "content type is not supported", false)
		} else {
			writeMappedError(c.Writer, c.Request, rejection, false)
		}
		return
	}
	result, err := a.intake.Upload(c.Request.Context(), intake.Request{
		Principal: authenticated.actor, OriginalFilename: filename, DeclaredMIME: declaredMIME,
		ExpectedSize: &expected, Payload: payload,
	})
	if err != nil {
		if errors.Is(err, intake.ErrCommitUnknown) {
			resourceID := result.ResourceID
			var unknown *intake.CommitUnknownError
			if errors.As(err, &unknown) && unknown.Result.ResourceID > 0 {
				resourceID = unknown.Result.ResourceID
			}
			writeCommitUnknown(c.Writer, c.Request, resourceID)
			return
		}
		writeMappedError(c.Writer, c.Request, err, authenticated.bearer)
		return
	}
	if result.ResourceID <= 0 {
		writeMappedError(c.Writer, c.Request, authn.ErrInternal, authenticated.bearer)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		ResourceID       int64  `json:"resource_id"`
		OriginalFilename string `json:"original_filename"`
		ContentType      string `json:"content_type"`
		Size             int64  `json:"size"`
		SHA256           string `json:"sha256"`
	}{
		ResourceID: result.ResourceID, OriginalFilename: result.OriginalFilename, ContentType: result.MIME,
		Size: result.Size, SHA256: result.SHA256,
	})
}

func (a *app) uploadPayload(w http.ResponseWriter, r *http.Request, contentType string) (int64, string, string, io.Reader, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType == "" {
		return 0, "", "", nil, intake.ErrTypeMismatch
	}
	if mediaType != "multipart/form-data" {
		expected, err := exactContentLength(r, a.maxUpload)
		if err != nil {
			return 0, "", "", nil, err
		}
		filename, err := attachmentFilename(r)
		if err != nil {
			return 0, "", "", nil, intake.ErrInvalidRequest
		}
		return expected, filename, mediaType, http.MaxBytesReader(w, r.Body, a.maxUpload+1), nil
	}

	if len(params) != 1 || params["boundary"] == "" {
		return 0, "", "", nil, intake.ErrTypeMismatch
	}
	requestSize, err := exactContentLength(r, a.maxUpload+intake.RequestMetadataAllowance)
	if err != nil {
		return 0, "", "", nil, err
	}
	expected, err := canonicalFileSizeHeader(r, a.maxUpload)
	if err != nil {
		return 0, "", "", nil, err
	}
	if requestSize < expected || requestSize-expected > intake.RequestMetadataAllowance {
		return 0, "", "", nil, intake.ErrFileTooLarge
	}
	if _, present, err := singleSyntaxHeader(r, "Content-Disposition"); err != nil || present {
		return 0, "", "", nil, intake.ErrInvalidRequest
	}

	tracker := newMultipartTailReader(http.MaxBytesReader(w, r.Body, a.maxUpload+intake.RequestMetadataAllowance+1), len(params["boundary"])+8)
	metadata := &multipartMetadataReader{reader: tracker, remaining: intake.RequestMetadataAllowance}
	reader := multipart.NewReader(metadata, params["boundary"])
	part, err := reader.NextRawPart()
	if err != nil {
		if errors.Is(err, errMultipartMetadataTooLarge) {
			return 0, "", "", nil, intake.ErrFileTooLarge
		}
		return 0, "", "", nil, intake.ErrInvalidRequest
	}
	filename, declaredMIME, err := strictMultipartFilePart(part)
	if err != nil {
		return 0, "", "", nil, err
	}
	metadata.unlimited = true
	payload := &multipartPayload{
		part: part, reader: reader, tracker: tracker, metadata: metadata, requestSize: requestSize,
		finalBoundary: []byte("\r\n--" + params["boundary"] + "--\r\n"),
	}
	return expected, filename, declaredMIME, payload, nil
}

func canonicalFileSizeHeader(r *http.Request, maximum int64) (int64, error) {
	value, present, err := strictHeader(r, "X-File-Size")
	if err != nil || !present || value == "" || len(value) > 1 && value[0] == '0' {
		return 0, intake.ErrExpectedSize
	}
	size, err := strconv.ParseInt(value, 10, 64)
	if err != nil || size < 0 || strconv.FormatInt(size, 10) != value {
		return 0, intake.ErrExpectedSize
	}
	if size > maximum {
		return 0, intake.ErrFileTooLarge
	}
	return size, nil
}

func strictMultipartFilePart(part *multipart.Part) (string, string, error) {
	if len(part.Header) < 1 || len(part.Header) > 2 || len(part.Header.Values("Content-Disposition")) != 1 {
		return "", "", intake.ErrInvalidRequest
	}
	declaredMIME := "application/octet-stream"
	if values := part.Header.Values("Content-Type"); len(values) > 1 {
		return "", "", intake.ErrInvalidRequest
	} else if len(values) == 1 {
		mediaType, _, err := mime.ParseMediaType(values[0])
		if err != nil || mediaType == "" {
			return "", "", intake.ErrInvalidRequest
		}
		declaredMIME = mediaType
	}
	for name := range part.Header {
		if !strings.EqualFold(name, "Content-Disposition") && !strings.EqualFold(name, "Content-Type") {
			return "", "", intake.ErrInvalidRequest
		}
	}
	disposition := part.Header.Get("Content-Disposition")
	if strings.Contains(strings.ToLower(disposition), "filename*") {
		return "", "", intake.ErrInvalidRequest
	}
	mediaType, params, err := mime.ParseMediaType(disposition)
	if err != nil || mediaType != "form-data" || len(params) != 2 || params["name"] != "file" {
		return "", "", intake.ErrInvalidRequest
	}
	filename := params["filename"]
	if validateUploadFilename(filename) != nil {
		return "", "", intake.ErrInvalidRequest
	}
	return filename, declaredMIME, nil
}

func validateUploadFilename(filename string) error {
	if filename == "" || len(filename) > 1024 || strings.TrimSpace(filename) != filename || !utf8.ValidString(filename) || strings.ContainsAny(filename, "/\\\x00") {
		return errInvalidRequest
	}
	for _, character := range filename {
		if unicode.IsControl(character) {
			return errInvalidRequest
		}
	}
	return nil
}

type multipartPayload struct {
	part          *multipart.Part
	reader        *multipart.Reader
	tracker       *multipartTailReader
	metadata      *multipartMetadataReader
	requestSize   int64
	finalBoundary []byte
	complete      bool
}

func (p *multipartPayload) Read(buffer []byte) (int, error) {
	if p.complete {
		return 0, io.EOF
	}
	n, err := p.part.Read(buffer)
	if err == nil || n > 0 {
		return n, nil
	}
	if !errors.Is(err, io.EOF) {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return 0, intake.ErrFileTooLarge
		}
		return 0, fmt.Errorf("%w: malformed multipart file", intake.ErrInvalidRequest)
	}
	if err := p.part.Close(); err != nil {
		return 0, fmt.Errorf("%w: close multipart file", intake.ErrInvalidRequest)
	}
	p.metadata.unlimited = false
	p.metadata.remaining = int64(len(p.finalBoundary))
	next, err := p.reader.NextRawPart()
	if next != nil {
		return 0, fmt.Errorf("%w: multipart request has extra parts", intake.ErrInvalidRequest)
	}
	if !errors.Is(err, io.EOF) || p.requestSize >= 0 && p.tracker.read != p.requestSize || !bytes.HasSuffix(p.tracker.tail, p.finalBoundary) {
		return 0, fmt.Errorf("%w: malformed multipart trailer", intake.ErrInvalidRequest)
	}
	p.complete = true
	return 0, io.EOF
}

type multipartTailReader struct {
	reader io.Reader
	tail   []byte
	limit  int
	read   int64
}

var errMultipartMetadataTooLarge = errors.New("multipart metadata too large")

type multipartMetadataReader struct {
	reader    io.Reader
	remaining int64
	unlimited bool
}

func (r *multipartMetadataReader) Read(buffer []byte) (int, error) {
	if r.unlimited {
		return r.reader.Read(buffer)
	}
	if r.remaining == 0 {
		return 0, errMultipartMetadataTooLarge
	}
	if int64(len(buffer)) > r.remaining {
		buffer = buffer[:r.remaining]
	}
	n, err := r.reader.Read(buffer)
	r.remaining -= int64(n)
	return n, err
}

func newMultipartTailReader(reader io.Reader, limit int) *multipartTailReader {
	return &multipartTailReader{reader: reader, limit: limit}
}

func (r *multipartTailReader) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	if n > 0 {
		r.read += int64(n)
		r.tail = append(r.tail, buffer[:n]...)
		if len(r.tail) > r.limit {
			r.tail = append(r.tail[:0], r.tail[len(r.tail)-r.limit:]...)
		}
	}
	return n, err
}

func (a *app) recordUploadRejection(ctx context.Context, principal intake.Principal, responseErr, auditReason error) error {
	if err := a.intake.RecordRejection(ctx, principal, auditReason); err != nil {
		return err
	}
	return responseErr
}

func requireNoCredentials(r *http.Request) error {
	state, err := inspectCredentials(r)
	if err != nil || state.authorization || state.sessionCount != 0 {
		return authn.ErrUnauthenticated
	}
	return nil
}

type credentialState struct {
	authorization bool
	cookieHeader  bool
	sessionCount  int
	sessionValue  string
	csrfCount     int
	csrfValue     string
}

const csrfCookieName = "__Host-gfs_csrf"

const insecureCSRFCookieName = "gfs_insecure_http_csrf"

func browserCookieNames(r *http.Request) (string, string, bool) {
	authority, ok := requestAuthority(r)
	if !ok {
		return "", "", false
	}
	if authority.Scheme == "http" {
		return authn.InsecureHTTPSessionCookieName, insecureCSRFCookieName, false
	}
	return authn.SessionCookieName, csrfCookieName, true
}

func inspectCredentials(r *http.Request) (credentialState, error) {
	var state credentialState
	sessionName, csrfName, _ := browserCookieNames(r)
	_, state.authorization = headerValues(r.Header, "Authorization")
	_, state.cookieHeader = headerValues(r.Header, "Cookie")
	for _, cookie := range r.Cookies() {
		switch cookie.Name {
		case sessionName:
			state.sessionCount++
			state.sessionValue = cookie.Value
		case csrfName:
			state.csrfCount++
			state.csrfValue = cookie.Value
		}
	}
	if state.sessionCount > 1 || state.csrfCount > 1 || (state.authorization && state.cookieHeader) {
		return state, authn.ErrUnauthenticated
	}
	return state, nil
}

func requiredSessionCookie(r *http.Request, rejectAuthorization bool) (string, error) {
	state, err := inspectCredentials(r)
	return requiredSessionCookieState(state, err, rejectAuthorization)
}

func requiredSessionCookieState(state credentialState, inspectErr error, rejectAuthorization bool) (string, error) {
	if inspectErr != nil || state.sessionCount != 1 || state.sessionValue == "" || (rejectAuthorization && state.authorization) {
		return "", authn.ErrUnauthenticated
	}
	return state.sessionValue, nil
}

func bearerAttempt(r *http.Request) bool {
	_, present := headerValues(r.Header, "Authorization")
	return present
}

func (a *app) authenticate(r *http.Request, scopes []authn.Scope, sessionOnly, csrf bool) (authenticated, error) {
	state, err := inspectCredentials(r)
	operation := RateLimitSessionAuthentication
	if state.authorization {
		operation = RateLimitTokenAuthentication
	}
	if limitErr := a.allow(r, operation); limitErr != nil {
		return authenticated{}, limitErr
	}
	if err != nil {
		return authenticated{}, a.boundaryDenial(r, authn.AuthMethodSession, "ambiguous_credentials", err)
	}
	if state.authorization {
		if sessionOnly {
			return authenticated{}, a.boundaryDenial(r, authn.AuthMethodAPIToken, "authentication_method_rejected", authn.ErrUnauthenticated)
		}
		raw, err := httpsecurity.ParseBearerAuthorization(r)
		if err != nil {
			return authenticated{}, a.boundaryDenial(r, authn.AuthMethodAPIToken, "authentication_method_rejected", authn.ErrUnauthenticated)
		}
		if !strings.HasPrefix(raw, "gfp_v1_") {
			return authenticated{}, a.boundaryDenial(r, authn.AuthMethodAPIToken, "authentication_method_rejected", authn.ErrUnauthenticated)
		}
		principal, err := a.auth.AuthenticateToken(r.Context(), raw, auditMetadata(r, authn.SourceAPI), scopes...)
		if err != nil {
			return authenticated{}, err
		}
		return authenticated{actor: principal.Actor, bearer: true}, nil
	}
	if state.sessionCount != 1 || state.sessionValue == "" {
		return authenticated{}, a.boundaryDenial(r, authn.AuthMethodSession, "credentials_missing", authn.ErrUnauthenticated)
	}
	if csrf {
		if err := validateBrowserOrigin(r); err != nil {
			return authenticated{}, a.boundaryDenial(r, authn.AuthMethodSession, "origin_rejected", err)
		}
	}
	principal, err := a.auth.AuthenticateSession(r.Context(), state.sessionValue, auditMetadata(r, authn.SourceWeb), browserBinding(r))
	if err != nil {
		return authenticated{}, err
	}
	if csrf {
		token, present, err := strictHeader(r, "X-CSRF-Token")
		if err != nil || !present || state.csrfCount != 1 || state.csrfValue == "" || state.csrfValue != token {
			return authenticated{}, a.boundaryDenial(r, authn.AuthMethodSession, "csrf_rejected", authn.ErrCSRF)
		}
		if err := a.auth.VerifyCSRF(r.Context(), principal.Actor, token, browserBinding(r)); err != nil {
			return authenticated{}, a.boundaryDenial(r, authn.AuthMethodSession, "csrf_rejected", err)
		}
	}
	return authenticated{actor: principal.Actor, session: true}, nil
}

func (a *app) boundaryDenial(r *http.Request, method authn.AuthMethod, reason string, responseErr error) error {
	source := authn.SourceWeb
	if method == authn.AuthMethodAPIToken || method == authn.AuthMethodBootstrap {
		source = authn.SourceAPI
	}
	if err := a.auth.RecordAuthenticationDenial(r.Context(), authn.AuthenticationDenialRequest{Method: method, Reason: reason, Audit: auditMetadata(r, source)}); err != nil {
		return err
	}
	return responseErr
}

func (a *app) allow(r *http.Request, operation RateLimitOperation) error {
	client, ok := trustedClientInfo(r)
	if !ok {
		return rateLimitError{retryAfter: rateLimitPeriod}
	}
	allowed, retryAfter := a.limiter.Allow(client.ClientIP, operation)
	if allowed {
		return nil
	}
	if retryAfter <= 0 {
		retryAfter = time.Second
	}
	return rateLimitError{retryAfter: retryAfter}
}

func setSessionCookies(w http.ResponseWriter, r *http.Request, credentials authn.SessionCredentials, now time.Time) bool {
	sessionName, csrfName, secure := browserCookieNames(r)
	raw := credentials.Credential
	expires := credentials.ExpiresAt
	if raw == "" {
		raw = credentials.Cookie.Value
	}
	if expires.IsZero() {
		expires = credentials.Cookie.Expires
	}
	if sessionName == "" || csrfName == "" || raw == "" || expires.IsZero() || now.IsZero() || !expires.After(now) || credentials.CSRFToken == "" {
		return false
	}
	maxAge := int(expires.Sub(now) / time.Second)
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionName, Value: raw, Path: "/", Expires: expires, MaxAge: maxAge,
		Secure: secure, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name: csrfName, Value: credentials.CSRFToken, Path: "/", Expires: expires, MaxAge: maxAge,
		Secure: secure, HttpOnly: false, SameSite: http.SameSiteStrictMode,
	})
	return true
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	sessionName, csrfName, secure := browserCookieNames(r)
	for _, cookie := range []http.Cookie{
		{Name: sessionName, HttpOnly: true},
		{Name: csrfName, HttpOnly: false},
	} {
		cookie.Value = ""
		cookie.Path = "/"
		cookie.Expires = time.Unix(1, 0).UTC()
		cookie.MaxAge = -1
		cookie.Secure = secure
		cookie.SameSite = http.SameSiteStrictMode
		http.SetCookie(w, &cookie)
	}
}

func validateScopes(scopes []authn.Scope) error {
	if len(scopes) == 0 {
		return errInvalidRequest
	}
	seen := make(map[authn.Scope]bool, len(scopes))
	for _, scope := range scopes {
		if scope != authn.ScopeUpload || seen[scope] {
			return errInvalidRequest
		}
		seen[scope] = true
	}
	return nil
}

func decodeJSON(r *http.Request, destination interface{}, maximum int64) error {
	err := httpsecurity.DecodeJSONBody(r, destination, maximum)
	if err == nil || errors.Is(err, httpsecurity.ErrJSONContentType) || errors.Is(err, httpsecurity.ErrJSONBodyTooLarge) {
		return err
	}
	return errInvalidRequest
}

func exactContentLength(r *http.Request, maximum int64) (int64, error) {
	_, transferHeader := headerValues(r.Header, "Transfer-Encoding")
	values, found := headerValues(r.Header, "Content-Length")
	if len(r.TransferEncoding) != 0 || transferHeader {
		if found {
			return 0, intake.ErrExpectedSize
		}
		return 0, errLengthRequired
	}
	if !found {
		return 0, errLengthRequired
	}
	if r.ContentLength < 0 || r.ContentLength > maximum {
		if r.ContentLength > maximum {
			return 0, intake.ErrFileTooLarge
		}
		return 0, intake.ErrExpectedSize
	}
	if len(values) != 1 || values[0] == "" || (len(values[0]) > 1 && values[0][0] == '0') {
		return 0, intake.ErrExpectedSize
	}
	value, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || value < 0 || value != r.ContentLength || strconv.FormatInt(value, 10) != values[0] {
		return 0, intake.ErrExpectedSize
	}
	return r.ContentLength, nil
}

func attachmentFilename(r *http.Request) (string, error) {
	value, present, err := singleSyntaxHeader(r, "Content-Disposition")
	if err != nil || !present || strings.Contains(strings.ToLower(value), "filename*") {
		return "", errInvalidRequest
	}
	disposition, params, err := mime.ParseMediaType(value)
	if err != nil || disposition != "attachment" || len(params) != 1 {
		return "", errInvalidRequest
	}
	filename, ok := params["filename"]
	if !ok || validateUploadFilename(filename) != nil {
		return "", errInvalidRequest
	}
	return filename, nil
}

type errorEnvelope struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
	} `json:"error"`
}

func writeErrorPayload(w io.Writer, code, message, requestID string) {
	var response errorEnvelope
	response.Error.Code = code
	response.Error.Message = message
	response.Error.RequestID = requestID
	_ = json.NewEncoder(w).Encode(response)
}

func writeJSON(w http.ResponseWriter, status int, response interface{}) {
	payload, err := json.Marshal(response)
	if err != nil {
		panic(err)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(payload, '\n'))
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string, bearer bool) {
	if status == http.StatusUnauthorized && (r.URL.Path == "/intakes" || r.URL.Path == "/api/v1/uploads/files") {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	requestID, _ := httpsecurity.RequestIDFromContext(r.Context())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	writeErrorPayload(w, code, message, requestID)
}

func writeLoginError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, authn.ErrInvalidCredentials), errors.Is(err, authn.ErrPasswordResetRequired):
		writeError(w, r, http.StatusUnauthorized, "login_failed", "login failed", false)
	case errors.Is(err, authn.ErrAuthenticationCapacity), errors.Is(err, authn.ErrCSRF), errors.Is(err, authn.ErrInternal), errors.Is(err, authn.ErrAudit), errors.Is(err, authn.ErrAuditIntegrity):
		writeMappedError(w, r, err, false)
	default:
		writeError(w, r, http.StatusInternalServerError, "internal_error", "request could not be completed", false)
	}
}

func writeCommitUnknown(w http.ResponseWriter, r *http.Request, resourceID int64) {
	requestID, _ := httpsecurity.RequestIDFromContext(r.Context())
	if r.URL.Path == "/api/v1/uploads/files" || r.URL.Path == "/api/v1/uploads/text" {
		type response struct {
			Error      errorEnvelopeDetail `json:"error"`
			ResourceID int64               `json:"resource_id,omitempty"`
		}
		writeJSON(w, http.StatusInternalServerError, response{
			Error:      errorEnvelopeDetail{Code: "commit_unknown", Message: "upload outcome requires reconciliation", RequestID: requestID},
			ResourceID: resourceID,
		})
		return
	}
	type reconciliation struct {
		ResourceID int64 `json:"resource_id,omitempty"`
	}
	writeJSON(w, http.StatusServiceUnavailable, struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		} `json:"error"`
		Reconciliation reconciliation `json:"reconciliation"`
	}{
		Error: struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		}{Code: "commit_unknown", Message: "upload outcome requires reconciliation", RequestID: requestID},
		Reconciliation: reconciliation{ResourceID: resourceID},
	})
}

type errorEnvelopeDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

func writeMappedError(w http.ResponseWriter, r *http.Request, err error, bearer bool) {
	var limited rateLimitError
	p1 := strings.HasPrefix(r.URL.Path, "/api/v1/") || isAnonymousSharePath(r.URL.Path)
	p2Upload := r.URL.Path == "/api/v1/uploads/files" || r.URL.Path == "/api/v1/uploads/text"
	imageUpload := r.URL.Path == "/api/v1/uploads/images" || r.URL.Path == "/api/v1/uploads/images/session"
	switch {
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", canonicalRetryAfter(limited.retryAfter))
		if p1 {
			writeError(w, r, http.StatusTooManyRequests, "rate_limited", "request rate limit exceeded", false)
			return
		}
		writeError(w, r, http.StatusTooManyRequests, "too_many_requests", "too many requests", false)
	case errors.Is(err, authn.ErrPreAuthCapacity), errors.Is(err, authn.ErrAuthenticationCapacity):
		w.Header().Set("Retry-After", canonicalRetryAfter(authn.PreAuthLifetime))
		if p1 {
			writeError(w, r, http.StatusTooManyRequests, "rate_limited", "request rate limit exceeded", false)
			return
		}
		writeError(w, r, http.StatusTooManyRequests, "too_many_requests", "too many requests", false)
	case errors.Is(err, httpsecurity.ErrJSONContentType):
		if p1 {
			writeError(w, r, http.StatusBadRequest, "invalid_request", "request is not valid", false)
			return
		}
		writeError(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "content type is not supported", false)
	case errors.Is(err, httpsecurity.ErrJSONBodyTooLarge):
		if p1 {
			writeError(w, r, http.StatusBadRequest, "invalid_request", "request is not valid", false)
			return
		}
		writeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "request payload is too large", false)
	case errors.Is(err, intake.ErrFileTooLarge):
		if p2Upload || imageUpload {
			writeError(w, r, http.StatusRequestEntityTooLarge, "invalid_request", "request is not valid", false)
			return
		}
		if p1 {
			writeError(w, r, http.StatusBadRequest, "invalid_request", "request is not valid", false)
			return
		}
		writeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "request payload is too large", false)
	case errors.Is(err, httpsecurity.ErrOrigin), errors.Is(err, httpsecurity.ErrFetchSite):
		if p1 {
			writeError(w, r, http.StatusForbidden, "permission_denied", "permission was denied", false)
			return
		}
		writeError(w, r, http.StatusForbidden, "origin_rejected", "browser request was rejected", false)
	case errors.Is(err, authn.ErrCSRF):
		if p1 {
			writeError(w, r, http.StatusForbidden, "permission_denied", "permission was denied", false)
			return
		}
		writeError(w, r, http.StatusForbidden, "csrf_rejected", "browser request was rejected", false)
	case errors.Is(err, authn.ErrReauthenticationFailed):
		writeError(w, r, http.StatusUnauthorized, "reauthentication_failed", "reauthentication failed", false)
	case errors.Is(err, authn.ErrUnauthenticated), errors.Is(err, intake.ErrUnauthenticated), errors.Is(err, authn.ErrInvalidCredentials), errors.Is(err, authn.ErrRevoked):
		if p1 {
			writeError(w, r, http.StatusUnauthorized, "unauthenticated", "authentication failed", false)
			return
		}
		writeError(w, r, http.StatusUnauthorized, "authentication_failed", "authentication failed", bearer)
	case errors.Is(err, authn.ErrInsufficientScope), errors.Is(err, authn.ErrPermissionDenied):
		writeError(w, r, http.StatusForbidden, "permission_denied", "permission was denied", bearer)
	case errors.Is(err, authn.ErrTrafficQuotaExceeded):
		writeError(w, r, http.StatusForbidden, "traffic_quota_exceeded", "monthly traffic quota is exceeded", false)
	case errors.Is(err, authn.ErrBootstrapDenied):
		writeError(w, r, http.StatusForbidden, "bootstrap_denied", "bootstrap was denied", false)
	case errors.Is(err, authn.ErrConflict) && p1:
		writeError(w, r, http.StatusConflict, "conflict", "request conflicts with current state", false)
	case errors.Is(err, authn.ErrAlreadyInstalled), errors.Is(err, authn.ErrNoChange), errors.Is(err, authn.ErrShareCapacity):
		writeError(w, r, http.StatusConflict, "conflict", "request conflicts with current state", false)
	case errors.Is(err, authn.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", "resource was not found", false)
	case errors.Is(err, intake.ErrTooManyConcurrent):
		w.Header().Set("Retry-After", "1")
		if p1 {
			writeError(w, r, http.StatusTooManyRequests, "rate_limited", "request rate limit exceeded", false)
			return
		}
		writeError(w, r, http.StatusTooManyRequests, "too_many_requests", "too many requests", false)
	case errors.Is(err, errLengthRequired):
		writeError(w, r, http.StatusLengthRequired, "length_required", "content length is required", false)
	case errors.Is(err, intake.ErrActiveContent), errors.Is(err, intake.ErrTypeMismatch):
		if p2Upload {
			writeError(w, r, http.StatusBadRequest, "invalid_request", "request is not valid", false)
			return
		}
		writeError(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "content type is not supported", false)
	case errors.Is(err, intake.ErrCapacity):
		if p2Upload || imageUpload {
			writeError(w, r, http.StatusInsufficientStorage, "insufficient_storage", "storage capacity is insufficient", false)
			return
		}
		if p1 {
			writeError(w, r, http.StatusForbidden, "quota_exceeded", "storage quota is exceeded", false)
			return
		}
		writeError(w, r, http.StatusInsufficientStorage, "insufficient_storage", "storage capacity is insufficient", false)
	case errors.Is(err, intake.ErrQuotaExceeded):
		writeError(w, r, http.StatusForbidden, "quota_exceeded", "storage quota is exceeded", false)
	case errors.Is(err, intake.ErrCommitUnknown):
		writeCommitUnknown(w, r, 0)
	case errors.Is(err, authn.ErrDeleteResourceUnknown), errors.Is(err, authn.ErrRestoreResourceUnknown), errors.Is(err, authn.ErrPurgeRequestUnknown):
		writeError(w, r, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable", false)
	case errors.Is(err, authn.ErrServiceUnavailable):
		writeError(w, r, http.StatusServiceUnavailable, "service_unavailable", "service is unavailable", false)
	case errors.Is(err, intake.ErrParserLimit) && p2Upload:
		writeError(w, r, http.StatusBadRequest, "invalid_request", "request is not valid", false)
	case errors.Is(err, errInvalidRequest), errors.Is(err, authn.ErrInvalidInput),
		errors.Is(err, httpsecurity.ErrJSONBodyEmpty), errors.Is(err, httpsecurity.ErrJSONMultipleValues),
		errors.Is(err, httpsecurity.ErrInvalidRedirect), errors.Is(err, intake.ErrExpectedSize),
		errors.Is(err, intake.ErrInvalidRequest), errors.Is(err, intake.ErrSizeMismatch):
		writeError(w, r, http.StatusBadRequest, "invalid_request", "request is not valid", false)
	default:
		writeError(w, r, http.StatusInternalServerError, "internal_error", "request could not be completed", false)
	}
}

func canonicalRetryAfter(retryAfter time.Duration) string {
	seconds := int64(math.Ceil(retryAfter.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	return strconv.FormatInt(seconds, 10)
}
