// Package authn provides installation bootstrap, password authentication,
// server-side sessions, scoped API tokens, and tamper-evident audit records.
package authn

import (
	"net/http"
	"strconv"
	"time"
)

const (
	ClockSkew       = 60 * time.Second
	PreAuthLifetime = 10 * time.Minute
	// MaxOutstandingPreAuthSessions is the global limit on live anonymous
	// pre-authentication sessions. Per-client admission control belongs at the
	// HTTP boundary, where client identity is available.
	MaxOutstandingPreAuthSessions       = 1024
	MaxPendingPasswordVerifications     = 4
	SessionIdleLifetime                 = 30 * time.Minute
	SessionAbsoluteLifetime             = 24 * time.Hour
	LastUseWriteInterval                = time.Minute
	SessionCookieName                   = "__Host-gfs_session"
	InsecureHTTPSessionCookieName       = "gfs_insecure_http_session"
	RoleAdmin                           = "admin"
	RoleUser                            = "user"
	UserStatusActive                    = "active"
	UserStatusDisabled                  = "disabled"
	ResourceStatusActive                = "active"
	ResourceStatusDeleted               = "deleted"
	HTTPListenerContractVersion         = int64(1)
	HTTPListenerEnableRiskConfirmation  = "ENABLE_CLEARTEXT_HTTP_EXPOSURE_V1"
	HTTPListenerDisableRiskConfirmation = "DISABLE_HTTP_AND_CONTINUE_VIA_HTTPS_V1"
)

type HTTPListenerDesiredState string

const (
	HTTPListenerEnabled                            HTTPListenerDesiredState = "enabled"
	HTTPListenerDisabled                           HTTPListenerDesiredState = "disabled"
	HTTPListenerStateEnabled                                                = HTTPListenerEnabled
	HTTPListenerStateDisabled                                               = HTTPListenerDisabled
	HTTPListenerDesiredStateEnabled                                         = HTTPListenerEnabled
	HTTPListenerDesiredStateDisabled                                        = HTTPListenerDisabled
	EnableCleartextHTTPExposureRiskConfirmation                             = HTTPListenerEnableRiskConfirmation
	DisableHTTPAndContinueViaHTTPSRiskConfirmation                          = HTTPListenerDisableRiskConfirmation
)

func validRole(role string) bool { return role == RoleAdmin || role == RoleUser }

type HMACKey struct {
	ID       string
	Material []byte
}

type KeySet struct {
	Sessions HMACKey
	Tokens   HMACKey
	Audit    HMACKey
	CSRF     HMACKey
}

type Source string

const (
	SourceWeb    Source = "web"
	SourceAPI    Source = "api"
	SourceCLI    Source = "cli"
	SourceSystem Source = "system"
)

type AuthMethod string

const (
	AuthMethodBootstrap AuthMethod = "bootstrap"
	AuthMethodPassword  AuthMethod = "password"
	AuthMethodSession   AuthMethod = "session"
	AuthMethodAPIToken  AuthMethod = "api_token"
	AuthMethodSystem    AuthMethod = "system"
)

// AuditMetadata contains request provenance only. It never identifies or
// authorizes an actor; authenticated Manager methods require an opaque Actor.
type AuditMetadata struct {
	RequestID string
	Source    Source
}

type actorKind uint8

const (
	actorSession actorKind = iota + 1
	actorToken
)

// Actor is an opaque, Manager-bound proof of a previously authenticated
// session or API token. Every sensitive operation revalidates its backing row
// and user state in the operation's database transaction.
type Actor struct {
	manager       *Manager
	kind          actorKind
	credentialID  int64
	userID        int64
	lookup        []byte
	credentialMAC []byte
	source        Source
	requestID     string
	browserOrigin string
	proof         []byte
}

func (actor Actor) UserID() int64 { return actor.userID }

func (actor Actor) OwnerID() string { return strconv.FormatInt(actor.userID, 10) }

func (actor Actor) AuthMethod() string {
	if actor.kind == actorSession {
		return string(AuthMethodSession)
	}
	if actor.kind == actorToken {
		return string(AuthMethodAPIToken)
	}
	return ""
}

func (actor Actor) RequestSource() string { return string(actor.source) }

type InstallState struct {
	InstalledAt *time.Time
	GlobalEpoch int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// InstallationStatus is the public, read-only installation state. Setup is
// available only while installation is incomplete and this process still owns
// a configured one-time network bootstrap secret.
type InstallationStatus struct {
	Installed      bool
	SetupAvailable bool
}

// HTTPListenerOperatorConfig identifies the operator-configured cleartext
// listener without causing authn to bind or otherwise access the network.
type HTTPListenerOperatorConfig struct {
	Network string
	Address string
}

type OperatorHTTPListenerConfig = HTTPListenerOperatorConfig
type OperatorHTTPListener = HTTPListenerOperatorConfig

// HTTPListenerState is the authenticated durable authority controlling whether
// the operator-configured cleartext listener may be exposed.
type HTTPListenerState struct {
	ContractVersion int64                    `json:"contract_version"`
	OperatorBinding string                   `json:"operator_binding"`
	DesiredState    HTTPListenerDesiredState `json:"desired_state"`
	StateVersion    int64                    `json:"state_version"`
	UpdatedAt       time.Time                `json:"updated_at"`
}

type User struct {
	ID            int64
	Username      string
	Role          string
	Status        string
	ResetRequired bool
	AuthVersion   int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Resource is the access-controlled metadata and private blob descriptor for
// a committed upload. StorageKey, ArtifactID, and ArtifactIdentity are for
// trusted server-side storage access and must not be exposed by public APIs.
type Resource struct {
	ID               int64      `json:"id"`
	OwnerID          int64      `json:"owner_id"`
	OriginalFilename string     `json:"original_filename"`
	ContentType      string     `json:"content_type"`
	Size             int64      `json:"size"`
	SHA256           string     `json:"sha256"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	DeletedAt        *time.Time `json:"deleted_at,omitempty"`
	StorageKey       string     `json:"-"`
	ArtifactID       string     `json:"-"`
	ArtifactIdentity string     `json:"-"`
}

type ResourcePage struct {
	Resources    []Resource `json:"resources"`
	NextBeforeID int64      `json:"next_before_id,omitempty"`
	HasMore      bool       `json:"has_more"`
}

// Share is non-secret metadata for a resource share. The credential HMAC and
// key identifier are deliberately not exposed.
type Share struct {
	ID            int64      `json:"id"`
	ResourceID    int64      `json:"resource_id"`
	CreatorUserID int64      `json:"creator_user_id"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type SharePage struct {
	Shares       []Share `json:"shares"`
	NextBeforeID int64   `json:"next_before_id,omitempty"`
	HasMore      bool    `json:"has_more"`
}

// ShareCredentials contains the only copy of a newly generated share token.
// Token has the exact form gfs_v1_<43-char-base64url-secret>.
type ShareCredentials struct {
	Token    string `json:"token"`
	Metadata Share  `json:"metadata"`
}

type BootstrapRequest struct {
	Username string
	Password []byte
	Audit    AuditMetadata
}

type BootstrapNetworkRequest struct {
	BootstrapRequest
	Secret []byte
}

type LoginRequest struct {
	Username      string
	Password      []byte
	PreAuthCookie string
	PreAuthCSRF   string
	Binding       BrowserBinding
	Audit         AuditMetadata
}

// BrowserBinding is the verified canonical origin associated with browser
// credentials. HTTP adapters derive it from RequestAuthority, never raw Host.
type BrowserBinding struct {
	Origin string
}

type SessionPrincipal struct {
	SessionID         int64
	UserID            int64
	Username          string
	Role              string
	AuthVersion       int64
	GlobalEpoch       int64
	LastSeenAt        time.Time
	IdleExpiresAt     time.Time
	AbsoluteExpiresAt time.Time
	CreatedAt         time.Time
	Actor             Actor
}

// SessionCredentials contains the only copy of newly generated browser
// credentials. Cookie.Value has the exact form
// gfs_v1_<22-char-base64url-lookup>_<43-char-base64url-secret>. CSRFToken is
// unpadded base64url for 32 random bytes. Neither value is persisted in
// plaintext.
type SessionCredentials struct {
	Credential string
	ExpiresAt  time.Time
	// Cookie remains for transport-neutral callers migrating to Credential.
	// HTTP adapters must choose cookie names and attributes from request scheme.
	Cookie    http.Cookie
	CSRFToken string
	Session   SessionPrincipal
}

type Scope string

const (
	ScopeUpload Scope = "upload"
)

type APIToken struct {
	ID          int64
	UserID      int64
	Name        string
	Scopes      []Scope
	AuthVersion int64
	ExpiresAt   time.Time
	RevokedAt   *time.Time
	LastUsedAt  *time.Time
	CreatedAt   time.Time
	KeyID       string
}

// Token has the exact form
// gfp_v1_<22-char-base64url-lookup>_<43-char-base64url-secret> and is returned
// only when created. Only its keyed HMAC is persisted.
type TokenCredentials struct {
	Token    string
	Metadata APIToken
}

type TokenPrincipal struct {
	TokenID     int64
	UserID      int64
	Username    string
	Role        string
	AuthVersion int64
	Scopes      []Scope
	Actor       Actor
}

type CreateTokenRequest struct {
	Name      string
	Scopes    []Scope
	ExpiresAt time.Time
	Audit     AuditMetadata
}

type ChangePasswordRequest struct {
	NewPassword []byte
	Audit       AuditMetadata
}

type CreateUserRequest struct {
	Username string
	Password []byte
	Audit    AuditMetadata
}

type ResetUserPasswordRequest struct {
	UserID      int64
	NewPassword []byte
	Audit       AuditMetadata
}

type UserMutationRequest struct {
	UserID int64
	Audit  AuditMetadata
}

type SetUserRoleRequest struct {
	UserID int64
	Role   string
	Audit  AuditMetadata
}

type SetUserStatusRequest struct {
	UserID int64
	Status string
	Audit  AuditMetadata
}

type SetHTTPListenerControlRequest struct {
	DesiredState     HTTPListenerDesiredState
	ExpectedVersion  int64
	CurrentPassword  []byte
	RiskConfirmation string
	Audit            AuditMetadata
}

type SetHTTPListenerControlResult struct {
	State              HTTPListenerState
	SessionCredentials SessionCredentials
}

// Concise aliases keep the authority contract readable at non-HTTP call sites.
type HTTPListenerControlRequest = SetHTTPListenerControlRequest
type HTTPListenerControlResult = SetHTTPListenerControlResult

type AuthenticationDenialRequest struct {
	Method AuthMethod
	Reason string
	Audit  AuditMetadata
}

type auditEvent struct {
	TargetType string
	TargetID   string
	Action     string
	Result     string
	Reason     string
	Before     map[string]interface{}
	After      map[string]interface{}
}

type auditRecord struct {
	ActorUserID *int64
	AuthMethod  AuthMethod
	Metadata    AuditMetadata
	Event       auditEvent
}
