package secureapp

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
)

const p1JSONBodyLimit = int64(32 << 10)

type p1RequiredString struct {
	present bool
	value   string
}

func (value *p1RequiredString) UnmarshalJSON(data []byte) error {
	value.present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errInvalidRequest
	}
	if err := json.Unmarshal(data, &value.value); err != nil {
		return errInvalidRequest
	}
	return nil
}

type p1RequiredInt64 struct {
	present bool
	value   int64
}

func (value *p1RequiredInt64) UnmarshalJSON(data []byte) error {
	value.present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errInvalidRequest
	}
	if err := json.Unmarshal(data, &value.value); err != nil {
		return errInvalidRequest
	}
	return nil
}

type p1RequiredBool struct {
	present bool
	value   bool
}

func (value *p1RequiredBool) UnmarshalJSON(data []byte) error {
	value.present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errInvalidRequest
	}
	if err := json.Unmarshal(data, &value.value); err != nil {
		return errInvalidRequest
	}
	return nil
}

type p1RequiredSecret struct {
	present bool
	value   secretBytes
}

func (value *p1RequiredSecret) UnmarshalJSON(data []byte) error {
	value.present = true
	return value.value.UnmarshalJSON(data)
}

type p1RequiredTime struct {
	present bool
	value   time.Time
}

func (value *p1RequiredTime) UnmarshalJSON(data []byte) error {
	value.present = true
	var text string
	if err := json.Unmarshal(data, &text); err != nil || text == "" {
		return errInvalidRequest
	}
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return errInvalidRequest
	}
	_, offset := parsed.Zone()
	if offset != 0 {
		return errInvalidRequest
	}
	value.value = parsed.UTC()
	return nil
}

type p1NullableBool struct {
	present bool
	value   *bool
}

func (value *p1NullableBool) UnmarshalJSON(data []byte) error {
	value.present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		value.value = nil
		return nil
	}
	var decoded bool
	if err := json.Unmarshal(data, &decoded); err != nil {
		return errInvalidRequest
	}
	value.value = &decoded
	return nil
}

type p1NullableInt64 struct {
	present bool
	value   *int64
}

func (value *p1NullableInt64) UnmarshalJSON(data []byte) error {
	value.present = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		value.value = nil
		return nil
	}
	var decoded int64
	if err := json.Unmarshal(data, &decoded); err != nil {
		return errInvalidRequest
	}
	value.value = &decoded
	return nil
}

type p1CapabilitiesInput struct {
	CanLogin              p1RequiredBool `json:"can_login"`
	CanUploadWeb          p1RequiredBool `json:"can_upload_web"`
	CanUploadAPI          p1RequiredBool `json:"can_upload_api"`
	CanPublishPublic      p1RequiredBool `json:"can_publish_public"`
	CanCreatePrivateShare p1RequiredBool `json:"can_create_private_share"`
	CanShareFolder        p1RequiredBool `json:"can_share_folder"`
	CanCreateAPIToken     p1RequiredBool `json:"can_create_api_token"`
}

func (input p1CapabilitiesInput) value() (authn.PolicyCapabilities, bool) {
	if !input.CanLogin.present || !input.CanUploadWeb.present || !input.CanUploadAPI.present ||
		!input.CanPublishPublic.present || !input.CanCreatePrivateShare.present ||
		!input.CanShareFolder.present || !input.CanCreateAPIToken.present {
		return authn.PolicyCapabilities{}, false
	}
	return authn.PolicyCapabilities{
		CanLogin: input.CanLogin.value, CanUploadWeb: input.CanUploadWeb.value,
		CanUploadAPI: input.CanUploadAPI.value, CanPublishPublic: input.CanPublishPublic.value,
		CanCreatePrivateShare: input.CanCreatePrivateShare.value, CanShareFolder: input.CanShareFolder.value,
		CanCreateAPIToken: input.CanCreateAPIToken.value,
	}, true
}

type p1LimitsInput struct {
	StorageQuotaBytes       p1RequiredInt64 `json:"storage_quota_bytes"`
	MaxFileSizeBytes        p1RequiredInt64 `json:"max_file_size_bytes"`
	MaxFileCount            p1RequiredInt64 `json:"max_file_count"`
	MonthlyEgressBytes      p1RequiredInt64 `json:"monthly_egress_bytes"`
	DownloadBandwidthBPS    p1RequiredInt64 `json:"download_bandwidth_bps"`
	MaxShareLifetimeSeconds p1RequiredInt64 `json:"max_share_lifetime_seconds"`
	MaxShareDownloads       p1RequiredInt64 `json:"max_share_downloads"`
}

func (input p1LimitsInput) value() (authn.PolicyLimits, bool) {
	if !input.StorageQuotaBytes.present || !input.MaxFileSizeBytes.present || !input.MaxFileCount.present ||
		!input.MonthlyEgressBytes.present || !input.DownloadBandwidthBPS.present ||
		!input.MaxShareLifetimeSeconds.present || !input.MaxShareDownloads.present {
		return authn.PolicyLimits{}, false
	}
	return authn.PolicyLimits{
		StorageQuotaBytes: input.StorageQuotaBytes.value, MaxFileSizeBytes: input.MaxFileSizeBytes.value,
		MaxFileCount: input.MaxFileCount.value, MonthlyEgressBytes: input.MonthlyEgressBytes.value,
		DownloadBandwidthBPS:    input.DownloadBandwidthBPS.value,
		MaxShareLifetimeSeconds: input.MaxShareLifetimeSeconds.value, MaxShareDownloads: input.MaxShareDownloads.value,
	}, true
}

type p1NullableCapabilitiesInput struct {
	CanLogin              p1NullableBool `json:"can_login"`
	CanUploadWeb          p1NullableBool `json:"can_upload_web"`
	CanUploadAPI          p1NullableBool `json:"can_upload_api"`
	CanPublishPublic      p1NullableBool `json:"can_publish_public"`
	CanCreatePrivateShare p1NullableBool `json:"can_create_private_share"`
	CanShareFolder        p1NullableBool `json:"can_share_folder"`
	CanCreateAPIToken     p1NullableBool `json:"can_create_api_token"`
}

func (input p1NullableCapabilitiesInput) value() (authn.NullablePolicyCapabilities, bool) {
	if !input.CanLogin.present || !input.CanUploadWeb.present || !input.CanUploadAPI.present ||
		!input.CanPublishPublic.present || !input.CanCreatePrivateShare.present ||
		!input.CanShareFolder.present || !input.CanCreateAPIToken.present {
		return authn.NullablePolicyCapabilities{}, false
	}
	return authn.NullablePolicyCapabilities{
		CanLogin: input.CanLogin.value, CanUploadWeb: input.CanUploadWeb.value,
		CanUploadAPI: input.CanUploadAPI.value, CanPublishPublic: input.CanPublishPublic.value,
		CanCreatePrivateShare: input.CanCreatePrivateShare.value, CanShareFolder: input.CanShareFolder.value,
		CanCreateAPIToken: input.CanCreateAPIToken.value,
	}, true
}

type p1NullableLimitsInput struct {
	StorageQuotaBytes       p1NullableInt64 `json:"storage_quota_bytes"`
	MaxFileSizeBytes        p1NullableInt64 `json:"max_file_size_bytes"`
	MaxFileCount            p1NullableInt64 `json:"max_file_count"`
	MonthlyEgressBytes      p1NullableInt64 `json:"monthly_egress_bytes"`
	DownloadBandwidthBPS    p1NullableInt64 `json:"download_bandwidth_bps"`
	MaxShareLifetimeSeconds p1NullableInt64 `json:"max_share_lifetime_seconds"`
	MaxShareDownloads       p1NullableInt64 `json:"max_share_downloads"`
}

func (input p1NullableLimitsInput) value() (authn.NullablePolicyLimits, bool) {
	if !input.StorageQuotaBytes.present || !input.MaxFileSizeBytes.present || !input.MaxFileCount.present ||
		!input.MonthlyEgressBytes.present || !input.DownloadBandwidthBPS.present ||
		!input.MaxShareLifetimeSeconds.present || !input.MaxShareDownloads.present {
		return authn.NullablePolicyLimits{}, false
	}
	return authn.NullablePolicyLimits{
		StorageQuotaBytes: input.StorageQuotaBytes.value, MaxFileSizeBytes: input.MaxFileSizeBytes.value,
		MaxFileCount: input.MaxFileCount.value, MonthlyEgressBytes: input.MonthlyEgressBytes.value,
		DownloadBandwidthBPS:    input.DownloadBandwidthBPS.value,
		MaxShareLifetimeSeconds: input.MaxShareLifetimeSeconds.value, MaxShareDownloads: input.MaxShareDownloads.value,
	}, true
}

type p1GroupInput struct {
	Name          p1RequiredString     `json:"name"`
	Status        p1RequiredString     `json:"status"`
	Capabilities  *p1CapabilitiesInput `json:"capabilities"`
	NumericLimits *p1LimitsInput       `json:"numeric_limits"`
}

func (input p1GroupInput) value() (string, string, authn.PolicyCapabilities, authn.PolicyLimits, bool) {
	if !input.Name.present || !input.Status.present || input.Capabilities == nil || input.NumericLimits == nil {
		return "", "", authn.PolicyCapabilities{}, authn.PolicyLimits{}, false
	}
	capabilities, capabilitiesOK := input.Capabilities.value()
	limits, limitsOK := input.NumericLimits.value()
	return input.Name.value, input.Status.value, capabilities, limits, capabilitiesOK && limitsOK
}

type p1GroupReplaceInput struct {
	ExpectedPolicyVersion p1RequiredInt64      `json:"expected_policy_version"`
	Name                  p1RequiredString     `json:"name"`
	Status                p1RequiredString     `json:"status"`
	Capabilities          *p1CapabilitiesInput `json:"capabilities"`
	NumericLimits         *p1LimitsInput       `json:"numeric_limits"`
}

type p1UserCreateInput struct {
	Username p1RequiredString `json:"username"`
	Password p1RequiredSecret `json:"password"`
	GroupID  p1RequiredInt64  `json:"group_id"`
}

type p1UserStatusInput struct {
	Status p1RequiredString `json:"status"`
}

type p1UserGroupInput struct {
	GroupID p1RequiredInt64 `json:"group_id"`
}

type p1PolicyOverrideInput struct {
	ExpectedPolicyVersion p1RequiredInt64              `json:"expected_policy_version"`
	Capabilities          *p1NullableCapabilitiesInput `json:"capabilities"`
	NumericLimits         *p1NullableLimitsInput       `json:"numeric_limits"`
}

type p1TokenCreateInput struct {
	Name      p1RequiredString    `json:"name"`
	Scopes    *[]authn.TokenScope `json:"scopes"`
	ExpiresAt p1RequiredTime      `json:"expires_at"`
}

type p1CountingBody struct {
	io.ReadCloser
	read int64
	raw  []byte
}

func (body *p1CountingBody) Read(destination []byte) (int, error) {
	read, err := body.ReadCloser.Read(destination)
	body.read += int64(read)
	body.raw = append(body.raw, destination[:read]...)
	return read, err
}

func p1DecodeJSON(r *http.Request, destination interface{}) error {
	if len(r.TransferEncoding) != 0 {
		return errInvalidRequest
	}
	if _, present := headerValues(r.Header, "Transfer-Encoding"); present {
		return errInvalidRequest
	}
	if r.ContentLength < 1 {
		return errInvalidRequest
	}
	if r.ContentLength > p1JSONBodyLimit {
		return httpsecurity.ErrJSONBodyTooLarge
	}
	if r.Body == nil {
		return errInvalidRequest
	}
	if values, present := headerValues(r.Header, "Content-Length"); present {
		if len(values) != 1 || values[0] != strconv.FormatInt(r.ContentLength, 10) {
			return errInvalidRequest
		}
	}
	originalBody := r.Body
	body := &p1CountingBody{ReadCloser: originalBody}
	defer func() {
		r.Body = originalBody
		erase(body.raw)
	}()
	r.Body = body
	if err := decodeJSON(r, destination, p1JSONBodyLimit); err != nil {
		return err
	}
	if body.read != r.ContentLength || !utf8.Valid(body.raw) {
		return errInvalidRequest
	}
	return nil
}

func (a *app) p1Authenticate(c *gin.Context, mutation bool) (authenticated, bool) {
	principal, err := a.authenticate(c.Request, nil, true, mutation)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return authenticated{}, false
	}
	return principal, true
}

func p1PageRequest(r *http.Request) (authn.PageRequest, error) {
	beforeID, limit, err := resourcePageQuery(r)
	if err != nil {
		return authn.PageRequest{}, err
	}
	return authn.PageRequest{BeforeID: beforeID, Limit: limit}, nil
}

func p1PathID(c *gin.Context, name string) (int64, bool) {
	id, err := canonicalPositiveDecimal(c.Param(name))
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return 0, false
	}
	return id, true
}

func (a *app) p1ListGroups(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	pageRequest, err := p1PageRequest(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListGroups(c.Request.Context(), principal.actor, pageRequest)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if page.Groups == nil {
		page.Groups = []authn.Group{}
	}
	writeJSON(c.Writer, http.StatusOK, page)
}

func (a *app) p1CreateGroup(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	var input p1GroupInput
	if err := p1DecodeJSON(c.Request, &input); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	name, status, capabilities, limits, valid := input.value()
	if !valid {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	group, err := a.auth.CreateGroup(c.Request.Context(), principal.actor, authn.CreateGroupRequest{
		Name: name, Status: status, Capabilities: capabilities, NumericLimits: limits,
		Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		Group authn.Group `json:"group"`
	}{Group: group})
}

func (a *app) p1GetGroup(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	groupID, ok := p1PathID(c, "groupID")
	if !ok {
		return
	}
	group, err := a.auth.GetGroup(c.Request.Context(), principal.actor, groupID)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Group authn.Group `json:"group"`
	}{Group: group})
}

func (a *app) p1ReplaceGroup(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	groupID, ok := p1PathID(c, "groupID")
	if !ok {
		return
	}
	var input p1GroupReplaceInput
	if err := p1DecodeJSON(c.Request, &input); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	groupInput := p1GroupInput{Name: input.Name, Status: input.Status, Capabilities: input.Capabilities, NumericLimits: input.NumericLimits}
	name, status, capabilities, limits, valid := groupInput.value()
	if !input.ExpectedPolicyVersion.present || input.ExpectedPolicyVersion.value <= 0 || !valid {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	group, err := a.auth.ReplaceGroup(c.Request.Context(), principal.actor, authn.ReplaceGroupRequest{
		GroupID: groupID, ExpectedPolicyVersion: input.ExpectedPolicyVersion.value,
		Name: name, Status: status, Capabilities: capabilities, NumericLimits: limits,
		Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Group authn.Group `json:"group"`
	}{Group: group})
}

func (a *app) p1DeleteGroup(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	groupID, ok := p1PathID(c, "groupID")
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := a.auth.DeleteGroup(c.Request.Context(), principal.actor, authn.GroupMutationRequest{
		GroupID: groupID, Audit: auditMetadata(c.Request, authn.SourceWeb),
	}); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		DeletedGroupID int64 `json:"deleted_group_id"`
	}{DeletedGroupID: groupID})
}

func (a *app) p1ListUsers(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	pageRequest, err := p1PageRequest(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListUsers(c.Request.Context(), principal.actor, pageRequest)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if page.Users == nil {
		page.Users = []authn.UserSummary{}
	}
	writeJSON(c.Writer, http.StatusOK, page)
}

func (a *app) p1CreateUser(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	var input p1UserCreateInput
	if err := p1DecodeJSON(c.Request, &input); err != nil {
		erase(input.Password.value)
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	defer erase(input.Password.value)
	if !input.Username.present || !input.Password.present || !input.GroupID.present || input.GroupID.value <= 0 {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	user, err := a.auth.CreateUserInGroup(c.Request.Context(), principal.actor, authn.CreateUserRequest{
		Username: input.Username.value, Password: []byte(input.Password.value), GroupID: input.GroupID.value,
		Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		User authn.UserSummary `json:"user"`
	}{User: user})
}

func (a *app) p1SetUserStatus(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	userID, ok := p1PathID(c, "userID")
	if !ok {
		return
	}
	var input p1UserStatusInput
	if err := p1DecodeJSON(c.Request, &input); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !input.Status.present || input.Status.value != authn.UserStatusActive && input.Status.value != authn.UserStatusDisabled {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	user, err := a.auth.SetUserStatusP1(c.Request.Context(), principal.actor, authn.SetUserStatusRequest{
		UserID: userID, Status: input.Status.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		User authn.UserSummary `json:"user"`
	}{User: user})
}

func (a *app) p1SetUserGroup(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	userID, ok := p1PathID(c, "userID")
	if !ok {
		return
	}
	var input p1UserGroupInput
	if err := p1DecodeJSON(c.Request, &input); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !input.GroupID.present || input.GroupID.value <= 0 {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	user, err := a.auth.SetUserGroup(c.Request.Context(), principal.actor, authn.SetUserGroupRequest{
		UserID: userID, GroupID: input.GroupID.value, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		User authn.UserSummary `json:"user"`
	}{User: user})
}

func (a *app) p1GetUserPolicyOverride(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	userID, ok := p1PathID(c, "userID")
	if !ok {
		return
	}
	override, err := a.auth.GetUserPolicyOverride(c.Request.Context(), principal.actor, userID)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		PolicyOverride authn.UserPolicyOverride `json:"policy_override"`
	}{PolicyOverride: override})
}

func (a *app) p1ReplaceUserPolicyOverride(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	userID, ok := p1PathID(c, "userID")
	if !ok {
		return
	}
	var input p1PolicyOverrideInput
	if err := p1DecodeJSON(c.Request, &input); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !input.ExpectedPolicyVersion.present || input.ExpectedPolicyVersion.value <= 0 || input.Capabilities == nil || input.NumericLimits == nil {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	capabilities, capabilitiesOK := input.Capabilities.value()
	limits, limitsOK := input.NumericLimits.value()
	if !capabilitiesOK || !limitsOK {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	override, err := a.auth.ReplaceUserPolicyOverride(c.Request.Context(), principal.actor, authn.ReplaceUserPolicyOverrideRequest{
		UserID: userID, ExpectedPolicyVersion: input.ExpectedPolicyVersion.value,
		Capabilities: capabilities, NumericLimits: limits, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		PolicyOverride authn.UserPolicyOverride `json:"policy_override"`
	}{PolicyOverride: override})
}

func (a *app) p1ClearUserPolicyOverride(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	userID, ok := p1PathID(c, "userID")
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	override, err := a.auth.ClearUserPolicyOverride(c.Request.Context(), principal.actor, authn.ClearUserPolicyOverrideRequest{
		UserID: userID, Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		PolicyOverride authn.UserPolicyOverride `json:"policy_override"`
	}{PolicyOverride: override})
}

func (a *app) p1GetEffectivePolicy(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	policy, err := a.auth.ResolveEffectivePolicy(c.Request.Context(), principal.actor)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		Policy authn.EffectivePolicy `json:"policy"`
	}{Policy: policy})
}

func (a *app) p1ListTokens(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, false)
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	pageRequest, err := p1PageRequest(c.Request)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	page, err := a.auth.ListTokensV2(c.Request.Context(), principal.actor, pageRequest)
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if page.Tokens == nil {
		page.Tokens = []authn.APITokenV2{}
	}
	writeJSON(c.Writer, http.StatusOK, page)
}

func (a *app) p1CreateToken(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	var input p1TokenCreateInput
	if err := p1DecodeJSON(c.Request, &input); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if !input.Name.present || input.Scopes == nil || !input.ExpiresAt.present {
		writeMappedError(c.Writer, c.Request, errInvalidRequest, false)
		return
	}
	credentials, err := a.auth.CreateTokenV2(c.Request.Context(), principal.actor, authn.CreateTokenV2Request{
		Name: input.Name.value, Scopes: *input.Scopes, ExpiresAt: input.ExpiresAt.value,
		Audit: auditMetadata(c.Request, authn.SourceWeb),
	})
	if err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusCreated, struct {
		Token  authn.APITokenV2 `json:"token"`
		Secret string           `json:"secret"`
	}{Token: credentials.Metadata, Secret: credentials.Secret})
}

func (a *app) p1RevokeToken(c *gin.Context) {
	principal, ok := a.p1Authenticate(c, true)
	if !ok {
		return
	}
	tokenID, ok := p1PathID(c, "tokenID")
	if !ok {
		return
	}
	if err := requireEmptyBody(c.Request); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	if err := a.auth.RevokeTokenV2(c.Request.Context(), principal.actor, authn.RevokeTokenV2Request{
		TokenID: tokenID, Audit: auditMetadata(c.Request, authn.SourceWeb),
	}); err != nil {
		writeMappedError(c.Writer, c.Request, err, false)
		return
	}
	writeJSON(c.Writer, http.StatusOK, struct {
		RevokedTokenID int64 `json:"revoked_token_id"`
	}{RevokedTokenID: tokenID})
}
