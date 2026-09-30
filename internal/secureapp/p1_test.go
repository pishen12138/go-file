package secureapp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/authn"
)

const (
	p1CapabilitiesJSON  = `{"can_login":true,"can_upload_web":true,"can_upload_api":false,"can_publish_public":false,"can_create_private_share":true,"can_share_folder":false,"can_create_api_token":true}`
	p1LimitsJSON        = `{"storage_quota_bytes":1,"max_file_size_bytes":2,"max_file_count":3,"monthly_egress_bytes":4,"download_bandwidth_bps":5,"max_share_lifetime_seconds":6,"max_share_downloads":7}`
	p1NullableCapsJSON  = `{"can_login":null,"can_upload_web":false,"can_upload_api":null,"can_publish_public":null,"can_create_private_share":null,"can_share_folder":null,"can_create_api_token":true}`
	p1NullableLimitJSON = `{"storage_quota_bytes":null,"max_file_size_bytes":0,"max_file_count":null,"monthly_egress_bytes":null,"download_bandwidth_bps":null,"max_share_lifetime_seconds":null,"max_share_downloads":8}`
)

type p1FakeAuth struct {
	*fakeAuth
	setUserStatusP1 func(context.Context, authn.Actor, authn.SetUserStatusRequest) (authn.UserSummary, error)
}

func (f *fakeAuth) GetUser(context.Context, authn.Actor, int64) (authn.UserSummary, error) {
	return authn.UserSummary{}, authn.ErrInternal
}

func (f *fakeAuth) SetUserStatusP1(context.Context, authn.Actor, authn.SetUserStatusRequest) (authn.UserSummary, error) {
	return authn.UserSummary{}, authn.ErrInternal
}

func (f *p1FakeAuth) SetUserStatusP1(ctx context.Context, actor authn.Actor, request authn.SetUserStatusRequest) (authn.UserSummary, error) {
	if f.setUserStatusP1 != nil {
		return f.setUserStatusP1(ctx, actor, request)
	}
	return authn.UserSummary{}, authn.ErrInternal
}

func p1SessionAuth() *p1FakeAuth {
	return &p1FakeAuth{fakeAuth: &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{UserID: 1, Username: "admin", Role: authn.RoleAdmin}, nil
	}}}
}

func p1Options(t *testing.T, authentication *p1FakeAuth, uploads *fakeIntake) Options {
	t.Helper()
	options := validOptions(t, authentication.fakeAuth, uploads)
	options.Auth = authentication
	return options
}

func p1NewHandler(t *testing.T, authentication *p1FakeAuth, uploads *fakeIntake) http.Handler {
	t.Helper()
	handler, err := New(p1Options(t, authentication, uploads))
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func p1Request(method, path string, body io.Reader) *http.Request {
	r := request(method, path, body)
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete {
		r.Header.Set("X-CSRF-Token", "csrf")
		browser(r)
	}
	if body != nil && (method == http.MethodPost || method == http.MethodPut) {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func p1GroupJSON(replace bool) string {
	prefix := ""
	if replace {
		prefix = `"expected_policy_version":2,`
	}
	return `{` + prefix + `"name":"editors","status":"active","capabilities":` + p1CapabilitiesJSON + `,"numeric_limits":` + p1LimitsJSON + `}`
}

func p1OverrideJSON() string {
	return `{"expected_policy_version":3,"capabilities":` + p1NullableCapsJSON + `,"numeric_limits":` + p1NullableLimitJSON + `}`
}

func TestP1RouteInventoryIsExact(t *testing.T) {
	want := []string{
		"DELETE /api/v1/groups/:groupID",
		"DELETE /api/v1/tokens/:tokenID",
		"DELETE /api/v1/users/:userID/policy-override",
		"GET /api/v1/groups",
		"GET /api/v1/groups/:groupID",
		"GET /api/v1/me/policy",
		"GET /api/v1/tokens",
		"GET /api/v1/users",
		"GET /api/v1/users/:userID/policy-override",
		"POST /api/v1/groups",
		"POST /api/v1/tokens",
		"POST /api/v1/users",
		"PUT /api/v1/groups/:groupID",
		"PUT /api/v1/users/:userID/group",
		"PUT /api/v1/users/:userID/policy-override",
		"PUT /api/v1/users/:userID/status",
	}
	got := make([]string, 0, len(want))
	for _, route := range routeInventory {
		if strings.HasPrefix(route.path, "/api/v1/") &&
			route.path != "/api/v1/me/stats" &&
			(strings.HasPrefix(route.path, "/api/v1/groups") || strings.HasPrefix(route.path, "/api/v1/users") || strings.HasPrefix(route.path, "/api/v1/me/") || strings.HasPrefix(route.path, "/api/v1/tokens")) {
			got = append(got, route.method+" "+route.path)
		}
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("P1 route inventory = %v, want %v", got, want)
	}
}

func TestP2RouteInventoryIsExact(t *testing.T) {
	want := []string{
		"DELETE /api/v1/tags/:tagID",
		"GET /api/v1/folders",
		"GET /api/v1/folders/:folderID",
		"GET /api/v1/folders/root",
		"GET /api/v1/resources",
		"GET /api/v1/resources/:resourceID",
		"GET /api/v1/resources/:resourceID/preview",
		"GET /api/v1/tags",
		"GET /api/v1/tags/:tagID",
		"PATCH /api/v1/resources/:resourceID",
		"POST /api/v1/folders",
		"POST /api/v1/tags",
		"POST /api/v1/uploads/files",
		"POST /api/v1/uploads/images/session",
		"POST /api/v1/uploads/text",
		"PUT /api/v1/folders/:folderID",
		"PUT /api/v1/resources/:resourceID",
		"PUT /api/v1/tags/:tagID",
	}
	got := make([]string, 0, len(want))
	for _, route := range routeInventory {
		if strings.HasPrefix(route.path, "/api/v1/") && !strings.HasPrefix(route.path, "/api/v1/settings/") && route.path != "/api/v1/admin/stats" && route.path != "/api/v1/uploads/images" && route.path != "/api/v1/resources/:resourceID/restore" && route.path != "/api/v1/resources/:resourceID/purge" && !(route.method == http.MethodDelete && route.path == "/api/v1/resources/:resourceID") && !strings.HasPrefix(route.path, "/api/v1/groups") && !strings.HasPrefix(route.path, "/api/v1/users") && !strings.HasPrefix(route.path, "/api/v1/me/") && !strings.HasPrefix(route.path, "/api/v1/tokens") && !strings.HasPrefix(route.path, "/api/v1/shares") &&
			!strings.Contains(route.path, "publication") && !strings.HasPrefix(route.path, "/api/v1/admin/resources") {
			got = append(got, route.method+" "+route.path)
		}
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("P2 route inventory = %v, want %v", got, want)
	}
}

func TestP1RoutesDelegateAndReturnOpenAPIResponses(t *testing.T) {
	now := time.Date(2026, time.August, 28, 12, 0, 0, 0, time.UTC)
	group := authn.Group{
		ID: 5, Name: "editors", Status: authn.GroupStatusActive, PolicyVersion: 2,
		Capabilities:  authn.PolicyCapabilities{CanLogin: true, CanUploadWeb: true, CanCreatePrivateShare: true, CanCreateAPIToken: true},
		NumericLimits: authn.PolicyLimits{StorageQuotaBytes: 1, MaxFileSizeBytes: 2, MaxFileCount: 3, MonthlyEgressBytes: 4, DownloadBandwidthBPS: 5, MaxShareLifetimeSeconds: 6, MaxShareDownloads: 7},
		CreatedAt:     now, UpdatedAt: now,
	}
	user := authn.UserSummary{
		ID: 7, Username: "reader", Role: authn.RoleUser, Status: authn.UserStatusActive,
		Group:     authn.GroupReference{ID: group.ID, Name: group.Name, Status: group.Status, PolicyVersion: group.PolicyVersion},
		CreatedAt: now, UpdatedAt: now,
	}
	override := authn.UserPolicyOverride{UserID: user.ID, PolicyVersion: 4, CreatedAt: now, UpdatedAt: now}
	policy := authn.EffectivePolicy{
		UserID: user.ID, Group: user.Group, OverridePolicyVersion: override.PolicyVersion,
		Capabilities: group.Capabilities, NumericLimits: group.NumericLimits,
		SystemHardLimits: authn.PolicyLimits{MaxFileSizeBytes: 2 << 30, MaxShareLifetimeSeconds: authn.MaxShareLifetimeSeconds},
	}
	token := authn.APITokenV2{
		ID: 11, Name: "browser", Scopes: []authn.TokenScope{authn.TokenScopeUploadFile},
		ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}
	calls := make(map[string]int)
	authentication := p1SessionAuth()
	authentication.listGroups = func(_ context.Context, _ authn.Actor, page authn.PageRequest) (authn.GroupPage, error) {
		calls["listGroups"]++
		if page.BeforeID != 9 || page.Limit != 3 {
			t.Fatalf("ListGroups page = %#v", page)
		}
		next := int64(5)
		return authn.GroupPage{Groups: []authn.Group{group}, HasMore: true, NextBeforeID: &next}, nil
	}
	authentication.getGroup = func(_ context.Context, _ authn.Actor, id int64) (authn.Group, error) {
		calls["getGroup"]++
		if id != group.ID {
			t.Fatalf("GetGroup ID = %d", id)
		}
		return group, nil
	}
	authentication.createGroup = func(_ context.Context, _ authn.Actor, request authn.CreateGroupRequest) (authn.Group, error) {
		calls["createGroup"]++
		if request.Name != group.Name || request.Status != authn.GroupStatusActive || !request.Capabilities.CanLogin || request.NumericLimits.MaxShareDownloads != 7 || request.Audit.Source != authn.SourceWeb || request.Audit.RequestID == "" {
			t.Fatalf("CreateGroup request = %#v", request)
		}
		return group, nil
	}
	authentication.replaceGroup = func(_ context.Context, _ authn.Actor, request authn.ReplaceGroupRequest) (authn.Group, error) {
		calls["replaceGroup"]++
		if request.GroupID != group.ID || request.ExpectedPolicyVersion != 2 || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("ReplaceGroup request = %#v", request)
		}
		return group, nil
	}
	authentication.deleteGroup = func(_ context.Context, _ authn.Actor, request authn.GroupMutationRequest) error {
		calls["deleteGroup"]++
		if request.GroupID != group.ID || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("DeleteGroup request = %#v", request)
		}
		return nil
	}
	authentication.listUsers = func(_ context.Context, _ authn.Actor, page authn.PageRequest) (authn.UserPage, error) {
		calls["listUsers"]++
		if page.BeforeID == 9 && page.Limit == 3 {
			return authn.UserPage{Users: []authn.UserSummary{user}}, nil
		}
		t.Fatalf("ListUsers page = %#v", page)
		return authn.UserPage{}, nil
	}
	authentication.createUserInGroup = func(_ context.Context, _ authn.Actor, request authn.CreateUserRequest) (authn.UserSummary, error) {
		calls["createUser"]++
		if request.Username != user.Username || string(request.Password) != "correct horse battery staple" || request.GroupID != group.ID || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("CreateUserInGroup request = %#v", request)
		}
		return user, nil
	}
	authentication.setUserStatusP1 = func(_ context.Context, _ authn.Actor, request authn.SetUserStatusRequest) (authn.UserSummary, error) {
		calls["setUserStatusP1"]++
		if request.UserID != user.ID || request.Status != authn.UserStatusDisabled || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("SetUserStatusP1 request = %#v", request)
		}
		value := user
		value.Status = request.Status
		value.UpdatedAt = now.Add(time.Second)
		return value, nil
	}
	authentication.setUserGroup = func(_ context.Context, _ authn.Actor, request authn.SetUserGroupRequest) (authn.UserSummary, error) {
		calls["setUserGroup"]++
		if request.UserID != user.ID || request.GroupID != group.ID || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("SetUserGroup request = %#v", request)
		}
		return user, nil
	}
	authentication.getOverride = func(_ context.Context, _ authn.Actor, id int64) (authn.UserPolicyOverride, error) {
		calls["getOverride"]++
		if id != user.ID {
			t.Fatalf("GetUserPolicyOverride ID = %d", id)
		}
		return override, nil
	}
	authentication.replaceOverride = func(_ context.Context, _ authn.Actor, request authn.ReplaceUserPolicyOverrideRequest) (authn.UserPolicyOverride, error) {
		calls["replaceOverride"]++
		if request.UserID != user.ID || request.ExpectedPolicyVersion != 3 || request.Capabilities.CanLogin != nil || request.Capabilities.CanUploadWeb == nil || *request.Capabilities.CanUploadWeb || request.NumericLimits.MaxFileSizeBytes == nil || *request.NumericLimits.MaxFileSizeBytes != 0 || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("ReplaceUserPolicyOverride request = %#v", request)
		}
		return override, nil
	}
	authentication.clearOverride = func(_ context.Context, _ authn.Actor, request authn.ClearUserPolicyOverrideRequest) (authn.UserPolicyOverride, error) {
		calls["clearOverride"]++
		if request.UserID != user.ID || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("ClearUserPolicyOverride request = %#v", request)
		}
		return override, nil
	}
	authentication.resolvePolicy = func(context.Context, authn.Actor) (authn.EffectivePolicy, error) {
		calls["resolvePolicy"]++
		return policy, nil
	}
	authentication.listTokensV2 = func(_ context.Context, _ authn.Actor, page authn.PageRequest) (authn.TokenV2Page, error) {
		calls["listTokens"]++
		if page.BeforeID != 9 || page.Limit != 3 {
			t.Fatalf("ListTokensV2 page = %#v", page)
		}
		return authn.TokenV2Page{Tokens: []authn.APITokenV2{token}}, nil
	}
	authentication.createTokenV2 = func(_ context.Context, _ authn.Actor, request authn.CreateTokenV2Request) (authn.TokenV2Credentials, error) {
		calls["createToken"]++
		if request.Name != token.Name || len(request.Scopes) != 1 || request.Scopes[0] != authn.TokenScopeUploadFile || !request.ExpiresAt.Equal(token.ExpiresAt) || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("CreateTokenV2 request = %#v", request)
		}
		return authn.TokenV2Credentials{Secret: "gfp_v2_one_time_secret", Metadata: token}, nil
	}
	authentication.revokeTokenV2 = func(_ context.Context, _ authn.Actor, request authn.RevokeTokenV2Request) error {
		calls["revokeToken"]++
		if request.TokenID != token.ID || request.Audit.Source != authn.SourceWeb {
			t.Fatalf("RevokeTokenV2 request = %#v", request)
		}
		return nil
	}
	handler := p1NewHandler(t, authentication, &fakeIntake{})

	tests := []struct {
		name, method, path, body, responseField string
		status                                  int
	}{
		{"list groups", http.MethodGet, "/api/v1/groups?before_id=9&limit=3", "", "groups", http.StatusOK},
		{"create group", http.MethodPost, "/api/v1/groups", p1GroupJSON(false), "group", http.StatusCreated},
		{"get group", http.MethodGet, "/api/v1/groups/5", "", "group", http.StatusOK},
		{"replace group", http.MethodPut, "/api/v1/groups/5", p1GroupJSON(true), "group", http.StatusOK},
		{"delete group", http.MethodDelete, "/api/v1/groups/5", "", "deleted_group_id", http.StatusOK},
		{"list users", http.MethodGet, "/api/v1/users?before_id=9&limit=3", "", "users", http.StatusOK},
		{"create user", http.MethodPost, "/api/v1/users", `{"username":"reader","password":"correct horse battery staple","group_id":5}`, "user", http.StatusCreated},
		{"set status", http.MethodPut, "/api/v1/users/7/status", `{"status":"disabled"}`, "user", http.StatusOK},
		{"set group", http.MethodPut, "/api/v1/users/7/group", `{"group_id":5}`, "user", http.StatusOK},
		{"get override", http.MethodGet, "/api/v1/users/7/policy-override", "", "policy_override", http.StatusOK},
		{"replace override", http.MethodPut, "/api/v1/users/7/policy-override", p1OverrideJSON(), "policy_override", http.StatusOK},
		{"clear override", http.MethodDelete, "/api/v1/users/7/policy-override", "", "policy_override", http.StatusOK},
		{"effective policy", http.MethodGet, "/api/v1/me/policy", "", "policy", http.StatusOK},
		{"list tokens", http.MethodGet, "/api/v1/tokens?before_id=9&limit=3", "", "tokens", http.StatusOK},
		{"create token", http.MethodPost, "/api/v1/tokens", fmt.Sprintf(`{"name":"browser","scopes":["upload:file"],"expires_at":%q}`, token.ExpiresAt.Format(time.RFC3339)), "secret", http.StatusCreated},
		{"revoke token", http.MethodDelete, "/api/v1/tokens/11", "", "revoked_token_id", http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var body io.Reader
			if test.body != "" {
				body = strings.NewReader(test.body)
			}
			result := serve(handler, p1Request(test.method, test.path, body))
			if result.Code != test.status {
				t.Fatalf("%s %s = %d body=%s", test.method, test.path, result.Code, result.Body.String())
			}
			assertSecurityHeaders(t, result)
			var response map[string]interface{}
			if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if _, present := response[test.responseField]; !present {
				t.Fatalf("response missing %q: %s", test.responseField, result.Body.String())
			}
		})
	}

	wantCalls := map[string]int{
		"listGroups": 1, "getGroup": 1, "createGroup": 1, "replaceGroup": 1, "deleteGroup": 1,
		"listUsers": 1, "createUser": 1, "setUserStatusP1": 1, "setUserGroup": 1,
		"getOverride": 1, "replaceOverride": 1, "clearOverride": 1, "resolvePolicy": 1,
		"listTokens": 1, "createToken": 1, "revokeToken": 1,
	}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("P1 service calls = %v, want %v", calls, wantCalls)
	}
}

func TestP1SetUserStatusUsesTransactionalSummaryForSelfDisable(t *testing.T) {
	systemKey := authn.SystemGroupDefaultAdmin
	created := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
	updated := time.Date(2026, time.August, 28, 12, 34, 56, 789000000, time.UTC)
	want := authn.UserSummary{
		ID: 1, Username: "admin", Role: authn.RoleAdmin, Status: authn.UserStatusDisabled,
		Group:     authn.GroupReference{ID: 9, Name: "Default administrators", SystemKey: &systemKey, Status: authn.GroupStatusActive, PolicyVersion: 4},
		CreatedAt: created, UpdatedAt: updated,
	}
	authentication := p1SessionAuth()
	authentication.listUsers = func(context.Context, authn.Actor, authn.PageRequest) (authn.UserPage, error) {
		t.Fatal("status response used ListUsers")
		return authn.UserPage{}, nil
	}
	authentication.setStatus = func(context.Context, authn.Actor, authn.SetUserStatusRequest) (authn.SessionCredentials, error) {
		t.Fatal("status response used legacy SetUserStatus")
		return authn.SessionCredentials{}, nil
	}
	authentication.setUserStatusP1 = func(_ context.Context, _ authn.Actor, request authn.SetUserStatusRequest) (authn.UserSummary, error) {
		if request.UserID != want.ID || request.Status != want.Status {
			t.Fatalf("SetUserStatusP1 request = %#v", request)
		}
		return want, nil
	}
	result := serve(p1NewHandler(t, authentication, &fakeIntake{}), p1Request(http.MethodPut, "/api/v1/users/1/status", strings.NewReader(`{"status":"disabled"}`)))
	if result.Code != http.StatusOK {
		t.Fatalf("self-disable = %d body=%s", result.Code, result.Body.String())
	}
	var response struct {
		User authn.UserSummary `json:"user"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(response.User, want) {
		t.Fatalf("self-disable response = %#v, want %#v", response.User, want)
	}
}

func TestP1SetUserStatusSupportsMaxInt64WithoutPagination(t *testing.T) {
	authentication := p1SessionAuth()
	authentication.listUsers = func(context.Context, authn.Actor, authn.PageRequest) (authn.UserPage, error) {
		t.Fatal("MaxInt64 status response used pagination")
		return authn.UserPage{}, nil
	}
	authentication.setUserStatusP1 = func(_ context.Context, _ authn.Actor, request authn.SetUserStatusRequest) (authn.UserSummary, error) {
		if request.UserID != math.MaxInt64 {
			t.Fatalf("SetUserStatusP1 user ID = %d", request.UserID)
		}
		return authn.UserSummary{ID: request.UserID, Status: request.Status}, nil
	}
	path := "/api/v1/users/" + strconv.FormatInt(math.MaxInt64, 10) + "/status"
	result := serve(p1NewHandler(t, authentication, &fakeIntake{}), p1Request(http.MethodPut, path, strings.NewReader(`{"status":"disabled"}`)))
	if result.Code != http.StatusOK {
		t.Fatalf("MaxInt64 status = %d body=%s", result.Code, result.Body.String())
	}
	var response struct {
		User authn.UserSummary `json:"user"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.User.ID != math.MaxInt64 || response.User.Status != authn.UserStatusDisabled {
		t.Fatalf("MaxInt64 response = %#v", response.User)
	}
}

func TestP1EveryRouteRejectsAuthorizationBeforeBodyOrService(t *testing.T) {
	routes := []struct {
		method, path string
		body         bool
	}{
		{http.MethodGet, "/api/v1/groups", false},
		{http.MethodPost, "/api/v1/groups", true},
		{http.MethodGet, "/api/v1/groups/1", false},
		{http.MethodPut, "/api/v1/groups/1", true},
		{http.MethodDelete, "/api/v1/groups/1", false},
		{http.MethodGet, "/api/v1/users", false},
		{http.MethodPost, "/api/v1/users", true},
		{http.MethodPut, "/api/v1/users/1/status", true},
		{http.MethodPut, "/api/v1/users/1/group", true},
		{http.MethodGet, "/api/v1/users/1/policy-override", false},
		{http.MethodPut, "/api/v1/users/1/policy-override", true},
		{http.MethodDelete, "/api/v1/users/1/policy-override", false},
		{http.MethodGet, "/api/v1/me/policy", false},
		{http.MethodGet, "/api/v1/tokens", false},
		{http.MethodPost, "/api/v1/tokens", true},
		{http.MethodDelete, "/api/v1/tokens/1", false},
	}
	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			authentication := p1SessionAuth()
			var body *observingReader
			var reader io.Reader
			if route.body {
				body = &observingReader{data: []byte(`{"private":"must not be read"}`)}
				reader = body
			}
			r := request(route.method, route.path, reader)
			r.Header.Set("Authorization", "Bearer gfp_v2_must_not_be_used")
			result := serve(p1NewHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusUnauthorized, "unauthenticated", "authentication failed")
			assertSecurityHeaders(t, result)
			if body != nil && body.read {
				t.Fatal("Bearer rejection read request body")
			}
			if authentication.sessionCalls != 0 || authentication.tokenCalls != 0 {
				t.Fatalf("Bearer reached authentication services: session=%d token=%d", authentication.sessionCalls, authentication.tokenCalls)
			}
		})
	}
	for _, authorization := range []string{"Basic rejected", "Digest rejected", ""} {
		r := request(http.MethodGet, "/api/v1/me/policy", nil)
		r.Header["Authorization"] = []string{authorization}
		result := serve(p1NewHandler(t, p1SessionAuth(), &fakeIntake{}), r)
		assertErrorEnvelope(t, result, http.StatusUnauthorized, "unauthenticated", "authentication failed")
	}
}

func TestP1SessionPolicyDenialMapsToForbidden(t *testing.T) {
	authentication := p1SessionAuth()
	authentication.authSession = func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{}, authn.ErrPermissionDenied
	}
	authentication.resolvePolicy = func(context.Context, authn.Actor) (authn.EffectivePolicy, error) {
		t.Fatal("policy-denied Session reached the P1 service")
		return authn.EffectivePolicy{}, nil
	}
	result := serve(p1NewHandler(t, authentication, &fakeIntake{}), p1Request(http.MethodGet, "/api/v1/me/policy", nil))
	assertErrorEnvelope(t, result, http.StatusForbidden, "permission_denied", "permission was denied")
	if authentication.denialCalls != 0 {
		t.Fatalf("policy-denied Session recorded %d credential denials", authentication.denialCalls)
	}
}

func TestP1EveryMutationRequiresOriginAndCSRFBeforeBody(t *testing.T) {
	mutations := []struct {
		method, path string
		body         string
	}{
		{http.MethodPost, "/api/v1/groups", p1GroupJSON(false)},
		{http.MethodPut, "/api/v1/groups/1", p1GroupJSON(true)},
		{http.MethodDelete, "/api/v1/groups/1", ""},
		{http.MethodPost, "/api/v1/users", `{"username":"reader","password":"password","group_id":1}`},
		{http.MethodPut, "/api/v1/users/1/status", `{"status":"disabled"}`},
		{http.MethodPut, "/api/v1/users/1/group", `{"group_id":2}`},
		{http.MethodPut, "/api/v1/users/1/policy-override", p1OverrideJSON()},
		{http.MethodDelete, "/api/v1/users/1/policy-override", ""},
		{http.MethodPost, "/api/v1/tokens", `{"name":"cli","scopes":["upload:file"],"expires_at":"2026-09-01T00:00:00Z"}`},
		{http.MethodDelete, "/api/v1/tokens/1", ""},
	}
	for _, mutation := range mutations {
		name := mutation.method + " " + mutation.path
		t.Run(name+"/origin", func(t *testing.T) {
			authentication := p1SessionAuth()
			body := &observingReader{data: []byte(mutation.body)}
			r := p1Request(mutation.method, mutation.path, body)
			r.Header.Del("Origin")
			result := serve(p1NewHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusForbidden, "permission_denied", "permission was denied")
			if body.read || authentication.sessionCalls != 0 {
				t.Fatalf("origin rejection read/authenticated: body=%v session=%d", body.read, authentication.sessionCalls)
			}
		})
		t.Run(name+"/csrf", func(t *testing.T) {
			authentication := p1SessionAuth()
			body := &observingReader{data: []byte(mutation.body)}
			r := p1Request(mutation.method, mutation.path, body)
			r.Header.Set("X-CSRF-Token", "different")
			result := serve(p1NewHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusForbidden, "permission_denied", "permission was denied")
			if body.read || authentication.sessionCalls != 1 {
				t.Fatalf("CSRF rejection read/authenticated: body=%v session=%d", body.read, authentication.sessionCalls)
			}
		})
	}
}

func TestP1StrictJSONRejectsMissingUnknownDuplicateAndTrailing(t *testing.T) {
	tests := []struct {
		name, method, path, body string
	}{
		{"missing top-level", http.MethodPost, "/api/v1/groups", `{"name":"editors","status":"active","capabilities":` + p1CapabilitiesJSON + `}`},
		{"missing nested required", http.MethodPost, "/api/v1/groups", `{"name":"editors","status":"active","capabilities":{"can_login":true},"numeric_limits":` + p1LimitsJSON + `}`},
		{"unknown", http.MethodPost, "/api/v1/users", `{"username":"reader","password":"password","group_id":1,"role":"admin"}`},
		{"duplicate", http.MethodPut, "/api/v1/users/1/status", `{"status":"active","status":"disabled"}`},
		{"trailing", http.MethodPut, "/api/v1/users/1/group", `{"group_id":2} {}`},
		{"missing nullable capability", http.MethodPut, "/api/v1/users/1/policy-override", `{"expected_policy_version":3,"capabilities":{"can_login":null},"numeric_limits":` + p1NullableLimitJSON + `}`},
		{"missing nullable limit", http.MethodPut, "/api/v1/users/1/policy-override", `{"expected_policy_version":3,"capabilities":` + p1NullableCapsJSON + `,"numeric_limits":{"storage_quota_bytes":null}}`},
		{"null required", http.MethodPost, "/api/v1/tokens", `{"name":null,"scopes":["upload:file"],"expires_at":"2026-09-01T00:00:00Z"}`},
		{"invalid UTF-8", http.MethodPost, "/api/v1/users", string([]byte{'{', '"', 'u', 's', 'e', 'r', 'n', 'a', 'm', 'e', '"', ':', '"', 0xff, '"', ',', '"', 'p', 'a', 's', 's', 'w', 'o', 'r', 'd', '"', ':', '"', 'p', 'a', 's', 's', 'w', 'o', 'r', 'd', '"', ',', '"', 'g', 'r', 'o', 'u', 'p', '_', 'i', 'd', '"', ':', '1', '}'})},
		{"wrong content type", http.MethodPut, "/api/v1/users/1/group", `{"group_id":2}`},
		{"declared length mismatch", http.MethodPut, "/api/v1/users/1/group", `{"group_id":2}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			authentication := p1SessionAuth()
			r := p1Request(test.method, test.path, strings.NewReader(test.body))
			if test.name == "wrong content type" {
				r.Header.Set("Content-Type", "text/plain")
			}
			if test.name == "declared length mismatch" {
				r.ContentLength++
			}
			result := serve(p1NewHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
		})
	}

	missingLengthBody := &observingReader{data: []byte(`{"group_id":2}`)}
	missingLength := p1Request(http.MethodPut, "/api/v1/users/1/group", missingLengthBody)
	result := serve(p1NewHandler(t, p1SessionAuth(), &fakeIntake{}), missingLength)
	assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
	if missingLengthBody.read {
		t.Fatal("missing JSON length request read its body")
	}

	chunked := p1Request(http.MethodPut, "/api/v1/users/1/group", strings.NewReader(`{"group_id":2}`))
	chunked.TransferEncoding = []string{"chunked"}
	chunked.ContentLength = -1
	result = serve(p1NewHandler(t, p1SessionAuth(), &fakeIntake{}), chunked)
	assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
}

func TestP1PaginationCanonicalPathsAndGETBodies(t *testing.T) {
	authentication := p1SessionAuth()
	authentication.listGroups = func(_ context.Context, _ authn.Actor, page authn.PageRequest) (authn.GroupPage, error) {
		if page.BeforeID != 0 || page.Limit != 20 {
			t.Fatalf("default Group page = %#v", page)
		}
		return authn.GroupPage{}, nil
	}
	authentication.listUsers = func(_ context.Context, _ authn.Actor, page authn.PageRequest) (authn.UserPage, error) {
		if page.BeforeID != 9 || page.Limit != 100 {
			t.Fatalf("User page = %#v", page)
		}
		return authn.UserPage{}, nil
	}
	authentication.listTokensV2 = func(_ context.Context, _ authn.Actor, page authn.PageRequest) (authn.TokenV2Page, error) {
		if page.BeforeID != 9 || page.Limit != 3 {
			t.Fatalf("Token page = %#v", page)
		}
		return authn.TokenV2Page{}, nil
	}
	handler := p1NewHandler(t, authentication, &fakeIntake{})
	for _, path := range []string{"/api/v1/groups", "/api/v1/users?before_id=9&limit=100", "/api/v1/tokens?limit=3&before_id=9"} {
		result := serve(handler, p1Request(http.MethodGet, path, nil))
		if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"next_before_id":null`) {
			t.Fatalf("GET %s = %d body=%s", path, result.Code, result.Body.String())
		}
	}
	invalidQueries := []string{"?", "?before_id=", "?before_id=0", "?before_id=01", "?before_id=1&before_id=2", "?limit=0", "?limit=101", "?limit=01", "?unknown=1", "?before_id=1%30"}
	for _, base := range []string{"/api/v1/groups", "/api/v1/users", "/api/v1/tokens"} {
		for _, query := range invalidQueries {
			authentication := p1SessionAuth()
			result := serve(p1NewHandler(t, authentication, &fakeIntake{}), p1Request(http.MethodGet, base+query, nil))
			assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
		}
	}

	paths := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/groups/01"},
		{http.MethodPut, "/api/v1/groups/0"},
		{http.MethodDelete, "/api/v1/groups/+1"},
		{http.MethodPut, "/api/v1/users/-1/status"},
		{http.MethodPut, "/api/v1/users/01/group"},
		{http.MethodGet, "/api/v1/users/0/policy-override"},
		{http.MethodPut, "/api/v1/users/+1/policy-override"},
		{http.MethodDelete, "/api/v1/users/01/policy-override"},
		{http.MethodDelete, "/api/v1/tokens/0"},
	}
	for _, test := range paths {
		authentication := p1SessionAuth()
		result := serve(p1NewHandler(t, authentication, &fakeIntake{}), p1Request(test.method, test.path, strings.NewReader(`{}`)))
		assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
	}

	for _, path := range []string{
		"/api/v1/groups", "/api/v1/groups/1", "/api/v1/users",
		"/api/v1/users/1/policy-override", "/api/v1/me/policy", "/api/v1/tokens",
	} {
		withBody := p1Request(http.MethodGet, path, strings.NewReader(`{}`))
		result := serve(p1NewHandler(t, p1SessionAuth(), &fakeIntake{}), withBody)
		assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
	}
	for _, path := range []string{
		"/api/v1/groups/1", "/api/v1/users/1/policy-override", "/api/v1/tokens/1",
	} {
		withBody := p1Request(http.MethodDelete, path, strings.NewReader(`{}`))
		result := serve(p1NewHandler(t, p1SessionAuth(), &fakeIntake{}), withBody)
		assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
	}
}

func TestP1TokenListNeverReturnsSecretMaterial(t *testing.T) {
	const secret = "gfp_v2_secret_must_not_appear"
	authentication := p1SessionAuth()
	authentication.listTokensV2 = func(context.Context, authn.Actor, authn.PageRequest) (authn.TokenV2Page, error) {
		return authn.TokenV2Page{Tokens: []authn.APITokenV2{{
			ID: 9, UserID: 44, Name: "safe metadata", Scopes: []authn.TokenScope{authn.TokenScopeUploadImage},
			ExpiresAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), CreatedAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
		}}}, nil
	}
	result := serve(p1NewHandler(t, authentication, &fakeIntake{}), p1Request(http.MethodGet, "/api/v1/tokens", nil))
	if result.Code != http.StatusOK {
		t.Fatalf("token list = %d body=%s", result.Code, result.Body.String())
	}
	body := result.Body.String()
	if strings.Contains(body, secret) || strings.Contains(body, `"secret"`) || strings.Contains(body, `"user_id"`) || strings.Contains(body, `gfp_v2_`) {
		t.Fatalf("token list exposed secret/internal material: %s", body)
	}
	if !strings.Contains(body, `"last_used_at":null`) || !strings.Contains(body, `"revoked_at":null`) || !strings.Contains(body, `"next_before_id":null`) {
		t.Fatalf("token list omitted required nullable fields: %s", body)
	}
}

func TestP1HTTPMutationUsesOnlyInsecureSchemeCookies(t *testing.T) {
	calls := 0
	authentication := p1SessionAuth()
	authentication.setUserGroup = func(context.Context, authn.Actor, authn.SetUserGroupRequest) (authn.UserSummary, error) {
		calls++
		return authn.UserSummary{ID: 7}, nil
	}
	options := p1Options(t, authentication, &fakeIntake{})
	options.HTTPAccessFull = true
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	r := httptestRequestForP1HTTP(http.MethodPut, "/api/v1/users/7/group", `{"group_id":5}`)
	r.Header.Set("Cookie", authn.InsecureHTTPSessionCookieName+"=session")
	r.Header.Set("X-CSRF-Token", "http-csrf")
	r.AddCookie(&http.Cookie{Name: insecureCSRFCookieName, Value: "http-csrf"})
	result := serve(handler, r)
	if result.Code != http.StatusOK || calls != 1 {
		t.Fatalf("HTTP P1 mutation = %d calls=%d body=%s", result.Code, calls, result.Body.String())
	}

	secureNames := httptestRequestForP1HTTP(http.MethodPut, "/api/v1/users/7/group", `{"group_id":5}`)
	secureNames.Header.Set("Cookie", authn.SessionCookieName+"=session")
	secureNames.Header.Set("X-CSRF-Token", "https-csrf")
	secureNames.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "https-csrf"})
	assertErrorEnvelope(t, serve(handler, secureNames), http.StatusUnauthorized, "unauthenticated", "authentication failed")
	if calls != 1 {
		t.Fatalf("cross-scheme cookies reached service %d times", calls)
	}
}

func httptestRequestForP1HTTP(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "http://app.example"+path, strings.NewReader(body))
	r.RemoteAddr = "192.0.2.10:1234"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://app.example")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	return r
}
