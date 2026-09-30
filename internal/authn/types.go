// Package authn provides installation bootstrap, password authentication,
// server-side sessions, scoped API tokens, and tamper-evident audit records.
package authn

import (
	"errors"
	"net/http"
	"strconv"
	"time"
)

var ErrTrafficQuotaExceeded = errors.New("authn: monthly traffic quota exceeded")

const (
	ClockSkew       = 60 * time.Second
	PreAuthLifetime = 10 * time.Minute
	// MaxOutstandingPreAuthSessions is the global limit on live anonymous
	// pre-authentication sessions. Per-client admission control belongs at the
	// HTTP boundary, where client identity is available.
	MaxOutstandingPreAuthSessions             = 1024
	MaxPendingPasswordVerifications           = 4
	SessionIdleLifetime                       = 30 * time.Minute
	SessionAbsoluteLifetime                   = 24 * time.Hour
	LastUseWriteInterval                      = time.Minute
	TokenMaxLifetime                          = 90 * 24 * time.Hour
	MaxShareLifetimeSeconds             int64 = 31536000
	SessionCookieName                         = "__Host-gfs_session"
	InsecureHTTPSessionCookieName             = "gfs_insecure_http_session"
	RoleAdmin                                 = "admin"
	RoleUser                                  = "user"
	UserStatusActive                          = "active"
	UserStatusDisabled                        = "disabled"
	GroupStatusActive                         = "active"
	GroupStatusDisabled                       = "disabled"
	SystemGroupDefaultAdmin                   = "default_admin"
	SystemGroupDefaultUser                    = "default_user"
	ResourceStatusActive                      = "active"
	ResourceStatusDeleted                     = "deleted"
	HTTPListenerContractVersion               = int64(1)
	HTTPListenerEnableRiskConfirmation        = "ENABLE_CLEARTEXT_HTTP_EXPOSURE_V1"
	HTTPListenerDisableRiskConfirmation       = "DISABLE_HTTP_AND_CONTINUE_VIA_HTTPS_V1"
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
	actorTokenV2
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
	if actor.kind == actorToken || actor.kind == actorTokenV2 {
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

// PolicyCapabilities is the complete boolean policy surface. Group values are
// concrete; UserPolicyOverride uses pointers to represent inheritance.
type PolicyCapabilities struct {
	CanLogin              bool `json:"can_login"`
	CanUploadWeb          bool `json:"can_upload_web"`
	CanUploadAPI          bool `json:"can_upload_api"`
	CanPublishPublic      bool `json:"can_publish_public"`
	CanCreatePrivateShare bool `json:"can_create_private_share"`
	CanShareFolder        bool `json:"can_share_folder"`
	CanCreateAPIToken     bool `json:"can_create_api_token"`
}

// PolicyLimits uses zero to mean that the policy layer imposes no limit.
type PolicyLimits struct {
	StorageQuotaBytes       int64 `json:"storage_quota_bytes"`
	MaxFileSizeBytes        int64 `json:"max_file_size_bytes"`
	MaxFileCount            int64 `json:"max_file_count"`
	MonthlyEgressBytes      int64 `json:"monthly_egress_bytes"`
	DownloadBandwidthBPS    int64 `json:"download_bandwidth_bps"`
	MaxShareLifetimeSeconds int64 `json:"max_share_lifetime_seconds"`
	MaxShareDownloads       int64 `json:"max_share_downloads"`
}

type NullablePolicyCapabilities struct {
	CanLogin              *bool `json:"can_login"`
	CanUploadWeb          *bool `json:"can_upload_web"`
	CanUploadAPI          *bool `json:"can_upload_api"`
	CanPublishPublic      *bool `json:"can_publish_public"`
	CanCreatePrivateShare *bool `json:"can_create_private_share"`
	CanShareFolder        *bool `json:"can_share_folder"`
	CanCreateAPIToken     *bool `json:"can_create_api_token"`
}

type NullablePolicyLimits struct {
	StorageQuotaBytes       *int64 `json:"storage_quota_bytes"`
	MaxFileSizeBytes        *int64 `json:"max_file_size_bytes"`
	MaxFileCount            *int64 `json:"max_file_count"`
	MonthlyEgressBytes      *int64 `json:"monthly_egress_bytes"`
	DownloadBandwidthBPS    *int64 `json:"download_bandwidth_bps"`
	MaxShareLifetimeSeconds *int64 `json:"max_share_lifetime_seconds"`
	MaxShareDownloads       *int64 `json:"max_share_downloads"`
}

type SystemPolicyLimits = PolicyLimits

type DownloadBandwidthPolicy struct {
	GlobalBPS int64 `json:"-"`
	GroupID   int64 `json:"-"`
	GroupBPS  int64 `json:"-"`
	UserID    int64 `json:"-"`
	UserBPS   int64 `json:"-"`
}

type Group struct {
	ID            int64              `json:"id"`
	Name          string             `json:"name"`
	SystemKey     *string            `json:"system_key"`
	Status        string             `json:"status"`
	PolicyVersion int64              `json:"policy_version"`
	Capabilities  PolicyCapabilities `json:"capabilities"`
	NumericLimits PolicyLimits       `json:"numeric_limits"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

type GroupReference struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	SystemKey     *string `json:"system_key"`
	Status        string  `json:"status"`
	PolicyVersion int64   `json:"policy_version"`
}

type GroupPage struct {
	Groups       []Group `json:"groups"`
	HasMore      bool    `json:"has_more"`
	NextBeforeID *int64  `json:"next_before_id"`
}

type UserPolicyOverride struct {
	UserID        int64                      `json:"user_id"`
	PolicyVersion int64                      `json:"policy_version"`
	Capabilities  NullablePolicyCapabilities `json:"capabilities"`
	NumericLimits NullablePolicyLimits       `json:"numeric_limits"`
	CreatedAt     time.Time                  `json:"created_at"`
	UpdatedAt     time.Time                  `json:"updated_at"`
}

type EffectivePolicy struct {
	UserID                int64              `json:"user_id"`
	Group                 GroupReference     `json:"group"`
	OverridePolicyVersion int64              `json:"override_policy_version"`
	Capabilities          PolicyCapabilities `json:"capabilities"`
	NumericLimits         PolicyLimits       `json:"numeric_limits"`
	SystemHardLimits      SystemPolicyLimits `json:"system_hard_limits"`
}

type UserSummary struct {
	ID        int64          `json:"id"`
	Username  string         `json:"username"`
	Role      string         `json:"role"`
	Status    string         `json:"status"`
	Group     GroupReference `json:"group"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type UserPage struct {
	Users        []UserSummary `json:"users"`
	HasMore      bool          `json:"has_more"`
	NextBeforeID *int64        `json:"next_before_id"`
}

type PageRequest struct {
	BeforeID int64
	Limit    int
}

type CreateGroupRequest struct {
	Name          string
	Status        string
	Capabilities  PolicyCapabilities
	NumericLimits PolicyLimits
	Audit         AuditMetadata
}

type ReplaceGroupRequest struct {
	GroupID               int64
	ExpectedPolicyVersion int64
	Name                  string
	Status                string
	Capabilities          PolicyCapabilities
	NumericLimits         PolicyLimits
	Audit                 AuditMetadata
}

type GroupMutationRequest struct {
	GroupID int64
	Audit   AuditMetadata
}

type SetUserGroupRequest struct {
	UserID  int64
	GroupID int64
	Audit   AuditMetadata
}

type ReplaceUserPolicyOverrideRequest struct {
	UserID                int64
	ExpectedPolicyVersion int64
	Capabilities          NullablePolicyCapabilities
	NumericLimits         NullablePolicyLimits
	Audit                 AuditMetadata
}

type ClearUserPolicyOverrideRequest struct {
	UserID int64
	Audit  AuditMetadata
}

type Capability string

const (
	CapabilityLogin              Capability = "can_login"
	CapabilityUploadWeb          Capability = "can_upload_web"
	CapabilityUploadAPI          Capability = "can_upload_api"
	CapabilityPublishPublic      Capability = "can_publish_public"
	CapabilityCreatePrivateShare Capability = "can_create_private_share"
	CapabilityShareFolder        Capability = "can_share_folder"
	CapabilityCreateAPIToken     Capability = "can_create_api_token"
)

type TokenScope string

const (
	TokenScopeUploadFile    TokenScope = "upload:file"
	TokenScopeUploadImage   TokenScope = "upload:image"
	TokenScopePublishPublic TokenScope = "publish:public"
)

type APITokenV2 struct {
	ID         int64        `json:"id"`
	UserID     int64        `json:"-"`
	Name       string       `json:"name"`
	Scopes     []TokenScope `json:"scopes"`
	ExpiresAt  time.Time    `json:"expires_at"`
	LastUsedAt *time.Time   `json:"last_used_at"`
	RevokedAt  *time.Time   `json:"revoked_at"`
	CreatedAt  time.Time    `json:"created_at"`
}

type TokenV2Page struct {
	Tokens       []APITokenV2 `json:"tokens"`
	HasMore      bool         `json:"has_more"`
	NextBeforeID *int64       `json:"next_before_id"`
}

// TokenV2Credentials contains the one-time gfp_v2_ plaintext value.
type TokenV2Credentials struct {
	Secret   string     `json:"secret"`
	Metadata APITokenV2 `json:"token"`
}

type TokenV2Principal struct {
	TokenID     int64
	UserID      int64
	Username    string
	Role        string
	AuthVersion int64
	Scopes      []TokenScope
	Actor       Actor
}

type CreateTokenV2Request struct {
	Name      string
	Scopes    []TokenScope
	ExpiresAt time.Time
	Audit     AuditMetadata
}

type RevokeTokenV2Request struct {
	TokenID int64
	Audit   AuditMetadata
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

type ResourceDownloadDescriptor struct {
	Resource
	InlineMIME       string                  `json:"-"`
	TrafficAttemptID string                  `json:"-"`
	BlobID           int64                   `json:"-"`
	Bandwidth        DownloadBandwidthPolicy `json:"-"`
}

type ResourcePage struct {
	Resources    []Resource `json:"resources"`
	NextBeforeID int64      `json:"next_before_id,omitempty"`
	HasMore      bool       `json:"has_more"`
}

// Folder is an owner-scoped logical directory. The root has a nil parent and
// an empty public name; all other folders are active named children.
type Folder struct {
	ID             int64     `json:"id"`
	OwnerUserID    int64     `json:"owner_user_id"`
	ParentFolderID *int64    `json:"parent_folder_id"`
	Name           string    `json:"name"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type FolderPage struct {
	Folders []Folder `json:"folders"`
}

type CreateFolderRequest struct {
	ParentFolderID int64
	Name           string
	Audit          AuditMetadata
}

type ReplaceFolderRequest struct {
	FolderID       int64
	ParentFolderID int64
	Name           string
	Audit          AuditMetadata
}

type Tag struct {
	ID          int64     `json:"id"`
	OwnerUserID int64     `json:"owner_user_id"`
	Name        string    `json:"name"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type TagPage struct {
	Tags []Tag `json:"tags"`
}

type CreateTagRequest struct {
	Name  string
	Audit AuditMetadata
}

type ReplaceTagRequest struct {
	TagID int64
	Name  string
	Audit AuditMetadata
}

type DeleteTagRequest struct {
	TagID int64
	Audit AuditMetadata
}

// ResourceV2 is mutable workbench metadata backed by an immutable Blob. Blob
// storage descriptors remain private; only content metadata is exposed.
type ResourceV2 struct {
	ID          int64      `json:"id"`
	OwnerUserID int64      `json:"owner_user_id"`
	FolderID    int64      `json:"folder_id"`
	BlobID      int64      `json:"blob_id"`
	Name        string     `json:"name"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Kind        string     `json:"kind"`
	State       string     `json:"state"`
	SizeBytes   int64      `json:"size_bytes"`
	SHA256      string     `json:"sha256"`
	Tags        []Tag      `json:"tags"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	RecycledAt  *time.Time `json:"recycled_at,omitempty"`
}

// ResourceV2Query is normalized and cryptographically bound into NextCursor.
// Empty State means active resources.
type ResourceV2Query struct {
	Cursor      string
	Limit       int
	FolderID    int64
	TagID       int64
	Kind        string
	State       string
	Query       string
	CreatedFrom string
	CreatedTo   string
	Publication string
}

type ListResourcesV2Query = ResourceV2Query

type ResourceV2Page struct {
	Resources  []ResourceV2 `json:"resources"`
	NextCursor string       `json:"next_cursor,omitempty"`
	HasMore    bool         `json:"has_more"`
}

type ReplaceResourceV2Request struct {
	ResourceID  int64
	FolderID    int64
	Name        string
	Title       string
	Description string
	TagIDs      []int64
	Audit       AuditMetadata
}

type PatchResourceV2Request struct {
	ResourceID int64
	Action     string // move, add_tags, remove_tags
	FolderID   int64
	TagIDs     []int64
	Audit      AuditMetadata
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

const (
	ShareV2TargetResource = "resource"
	ShareV2TargetFolder   = "folder"
	ShareV2StatusActive   = "active"
	ShareV2StatusExpired  = "expired"
	ShareV2StatusRevoked  = "revoked"
)

// ShareV2Management is owner-visible metadata. Capability material and
// database-only revocation details are deliberately excluded.
type ShareV2Management struct {
	ID                 int64      `json:"id"`
	TargetType         string     `json:"target_type"`
	TargetID           int64      `json:"target_id"`
	SharerDisplayName  string     `json:"sharer_display_name"`
	Status             string     `json:"status"`
	ExpiresAt          time.Time  `json:"expires_at"`
	RevokedAt          *time.Time `json:"revoked_at"`
	MaxDownloads       *int64     `json:"max_downloads"`
	ConsumedDownloads  int64      `json:"consumed_downloads"`
	RemainingDownloads *int64     `json:"remaining_downloads"`
	PageViews          int64      `json:"page_views"`
	CreatedAt          time.Time  `json:"created_at"`
}

type ShareV2Page struct {
	Shares       []ShareV2Management `json:"shares"`
	HasMore      bool                `json:"has_more"`
	NextBeforeID *int64              `json:"next_before_id"`
}

// ShareV2Credentials contains the only returned copy of a newly generated
// gfs_v2_ capability. List and revoke operations return metadata only.
type ShareV2Credentials struct {
	Token    string            `json:"token"`
	Metadata ShareV2Management `json:"metadata"`
}

type CreateShareV2Request struct {
	TargetType   string
	TargetID     int64
	ExpiresAt    time.Time
	MaxDownloads *int64
	Audit        AuditMetadata
}

type RevokeShareV2Request struct {
	ShareID int64
	Audit   AuditMetadata
}

type ShareV2Metadata struct {
	TargetType         string    `json:"target_type"`
	TargetID           int64     `json:"target_id"`
	Name               *string   `json:"name"`
	SharerDisplayName  string    `json:"sharer_display_name"`
	CreatedAt          time.Time `json:"created_at"`
	ExpiresAt          time.Time `json:"expires_at"`
	PageViews          int64     `json:"page_views"`
	ConsumedDownloads  int64     `json:"consumed_downloads"`
	MaxDownloads       *int64    `json:"max_downloads"`
	RemainingDownloads *int64    `json:"remaining_downloads"`
	SizeBytes          *int64    `json:"size_bytes"`
	Type               *string   `json:"type"`
	ThumbnailURL       *string   `json:"thumbnail_url"`
	DownloadURL        *string   `json:"download_url"`
}

type ShareV2EntriesQuery struct {
	FolderID    int64
	HasFolderID bool
	Cursor      string
	Limit       int
}

type ShareV2FolderEntry struct {
	FolderID int64   `json:"folder_id"`
	Name     *string `json:"name"`
}

type ShareV2ChildFolderEntry struct {
	FolderID int64  `json:"folder_id"`
	Name     string `json:"name"`
}

type ShareV2FileEntry struct {
	ResourceID   int64   `json:"resource_id"`
	Name         string  `json:"name"`
	SizeBytes    int64   `json:"size_bytes"`
	Type         string  `json:"type"`
	ThumbnailURL *string `json:"thumbnail_url"`
	DownloadURL  string  `json:"download_url"`
}

type ShareV2EntriesPage struct {
	CurrentFolder ShareV2FolderEntry        `json:"current_folder"`
	ParentFolder  *ShareV2FolderEntry       `json:"parent_folder"`
	Folders       []ShareV2ChildFolderEntry `json:"folders"`
	Files         []ShareV2FileEntry        `json:"files"`
	HasMore       bool                      `json:"has_more"`
	NextCursor    *string                   `json:"next_cursor"`
}

const (
	ShareV2TransferCompleted   = "completed"
	ShareV2TransferInterrupted = "interrupted"
)

// ShareV2DownloadDescriptor is trusted server-side state for one original
// Blob transfer. Storage authority is never serialized by HTTP JSON handlers.
type ShareV2DownloadDescriptor struct {
	AttemptID        string                  `json:"-"`
	ShareID          int64                   `json:"-"`
	ResourceID       int64                   `json:"-"`
	OwnerUserID      int64                   `json:"-"`
	BlobID           int64                   `json:"-"`
	Name             string                  `json:"-"`
	StorageKey       string                  `json:"-"`
	ArtifactID       string                  `json:"-"`
	ArtifactIdentity string                  `json:"-"`
	SizeBytes        int64                   `json:"-"`
	SHA256           string                  `json:"-"`
	Bandwidth        DownloadBandwidthPolicy `json:"-"`
}

// ShareV2ThumbnailDescriptor is trusted server-side state for one generated
// thumbnail transfer. Storage authority is never serialized by HTTP handlers.
type ShareV2ThumbnailDescriptor struct {
	TrafficAttemptID string                  `json:"-"`
	ShareID          int64                   `json:"-"`
	ResourceID       int64                   `json:"-"`
	OwnerUserID      int64                   `json:"-"`
	BlobID           int64                   `json:"-"`
	StorageKey       string                  `json:"-"`
	ArtifactID       string                  `json:"-"`
	ArtifactIdentity string                  `json:"-"`
	SizeBytes        int64                   `json:"-"`
	SHA256           string                  `json:"-"`
	Width            int64                   `json:"-"`
	Height           int64                   `json:"-"`
	Bandwidth        DownloadBandwidthPolicy `json:"-"`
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
	// GroupID is mandatory for P1 callers. CreateUser retains GroupID==0 only
	// for the unprefixed legacy UI adapter; CreateUserInGroup rejects zero.
	GroupID int64
	Audit   AuditMetadata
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
