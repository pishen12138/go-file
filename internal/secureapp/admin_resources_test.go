package secureapp

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"go-file/internal/authn"
	"gopkg.in/yaml.v3"
)

type adminReadAuth struct {
	*p1FakeAuth
	calls       int
	detailCalls int
}

func (f *adminReadAuth) GetAdminResource(_ context.Context, _ authn.Actor, id int64) (authn.AdminResource, error) {
	f.detailCalls++
	if id != 7 {
		return authn.AdminResource{}, authn.ErrNotFound
	}
	now := time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)
	return authn.AdminResource{Resource: authn.ResourceV2{ID: 7, OwnerUserID: 9, FolderID: 2, Name: "read.txt", Kind: "file", State: "active", CreatedAt: now, UpdatedAt: now}, Publication: authn.ResourcePublication{ResourceID: 7}}, nil
}

func (f *adminReadAuth) ListAdminResources(_ context.Context, _ authn.Actor, page authn.PageRequest) (authn.AdminResourcePage, error) {
	f.calls++
	now := time.Date(2026, 9, 27, 0, 0, 0, 0, time.UTC)
	return authn.AdminResourcePage{Resources: []authn.AdminResource{{Resource: authn.ResourceV2{ID: 7, OwnerUserID: 9, FolderID: 2, Name: "read.txt", Kind: "file", State: "active", CreatedAt: now, UpdatedAt: now}, Publication: authn.ResourcePublication{ResourceID: 7}}}}, nil
}
func TestAdminResourcesHTTPContract(t *testing.T) {
	authentication := &adminReadAuth{p1FakeAuth: p1SessionAuth()}
	options := p1Options(t, authentication.p1FakeAuth, &fakeIntake{})
	options.Auth = authentication
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	response := serve(handler, p1Request(http.MethodGet, "/api/v1/admin/resources?limit=1&before_id=8", nil))
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), `"owner_user_id":9`) || !strings.Contains(response.Body.String(), `"next_before_id":null`) {
		t.Fatalf("response: %d %s", response.Code, response.Body.String())
	}
	for _, query := range []string{"?limit=101", "?limit=1&limit=2", "?owner_user_id=9", "?cursor=owner.cursor"} {
		if response := serve(handler, p1Request(http.MethodGet, "/api/v1/admin/resources"+query, nil)); response.Code != 400 {
			t.Fatalf("query %s: %d", query, response.Code)
		}
	}
	if authentication.calls != 1 {
		t.Fatalf("invalid query reached authority: %d", authentication.calls)
	}
}

func TestAdminResourceDetailHTTPContract(t *testing.T) {
	authentication := &adminReadAuth{p1FakeAuth: p1SessionAuth()}
	options := p1Options(t, authentication.p1FakeAuth, &fakeIntake{})
	options.Auth = authentication
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	response := serve(handler, p1Request(http.MethodGet, "/api/v1/admin/resources/7", nil))
	var output struct {
		Owner    int64                     `json:"owner_user_id"`
		Resource map[string]interface{}    `json:"resource"`
		State    authn.ResourcePublication `json:"publication_state"`
	}
	if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(response.Body.Bytes(), &output) != nil || output.Owner != 9 || output.Resource["id"] != float64(7) || output.State.ResourceID != 7 || len(output.Resource) != 11 {
		t.Fatalf("detail: %d %s", response.Code, response.Body.String())
	}
	for _, path := range []string{"/7?limit=1", "/7?unknown=1", "/07", "/0"} {
		if response := serve(handler, p1Request(http.MethodGet, "/api/v1/admin/resources"+path, nil)); response.Code != 400 {
			t.Fatalf("path %s: %d", path, response.Code)
		}
	}
	if response := serve(handler, p1Request(http.MethodGet, "/api/v1/admin/resources/7", strings.NewReader("{}"))); response.Code != 400 {
		t.Fatalf("body: %d", response.Code)
	}
	for _, cookie := range []bool{false, true} {
		r := request(http.MethodGet, "/api/v1/admin/resources/7", nil)
		r.Header.Set("Authorization", "Bearer rejected")
		if cookie {
			r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		}
		if response := serve(handler, r); response.Code != 401 {
			t.Fatalf("Bearer: %d", response.Code)
		}
	}
	if response := serve(handler, request(http.MethodGet, "/api/v1/admin/resources/7", nil)); response.Code != 401 {
		t.Fatalf("anonymous: %d", response.Code)
	}
	if authentication.detailCalls != 1 {
		t.Fatalf("invalid requests reached authority: %d", authentication.detailCalls)
	}
	if response := serve(handler, p1Request(http.MethodGet, "/api/v1/admin/resources/8", nil)); response.Code != 404 {
		t.Fatalf("missing: %d", response.Code)
	}
	ordinary := p1SessionAuth()
	ordinary.authSession = func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{UserID: 9, Username: "owner", Role: authn.RoleUser}, nil
	}
	if response := serve(p1NewHandler(t, ordinary, &fakeIntake{}), p1Request(http.MethodGet, "/api/v1/admin/resources/7", nil)); response.Code != 403 {
		t.Fatalf("ordinary user: %d", response.Code)
	}
}

func TestAdminResourceOpenAPIContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/openapi-v1.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]interface{}
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	paths := document["paths"].(map[string]interface{})
	get := paths["/api/v1/admin/resources/{resourceID}"].(map[string]interface{})["get"].(map[string]interface{})
	if get["operationId"] != "getAdminResource" {
		t.Fatal("missing single target GET contract")
	}
	schemas := document["components"].(map[string]interface{})["schemas"].(map[string]interface{})
	if schemas["AdminResource"] == nil {
		t.Fatal("missing admin item schema")
	}
	var check func(interface{})
	check = func(value interface{}) {
		switch value := value.(type) {
		case map[string]interface{}:
			if ref, ok := value["$ref"].(string); ok && strings.HasPrefix(ref, "#/") {
				var target interface{} = document
				for _, key := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
					mapping, ok := target.(map[string]interface{})
					if !ok {
						t.Fatalf("unresolved reference %s", ref)
					}
					target = mapping[key]
				}
				if target == nil {
					t.Fatalf("unresolved reference %s", ref)
				}
			}
			for _, child := range value {
				check(child)
			}
		case []interface{}:
			for _, child := range value {
				check(child)
			}
		}
	}
	check(document)
}
