package secureapp

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"go-file/internal/authn"
)

func TestResourcePatchContract(t *testing.T) {
	authentication := p2SessionAuth()
	calls := 0
	authentication.patchResourceV2 = func(_ context.Context, _ authn.Actor, input authn.PatchResourceV2Request) (authn.ResourceV2, error) {
		calls++
		if input.ResourceID != 21 || input.Audit.Source != authn.SourceWeb || input.Audit.RequestID == "" {
			t.Fatal(input)
		}
		if input.Action == "move" && (input.FolderID != 12 || input.TagIDs != nil) || input.Action != "move" && !equalInt64s(input.TagIDs, []int64{3, 8}) {
			t.Fatal(input)
		}
		return p2ResourceFixture(), nil
	}
	handler := newHandler(t, authentication, &fakeIntake{})
	for _, body := range []string{`{"action":"move","folder_id":12}`, `{"action":"add_tags","tag_ids":[3,8]}`, `{"action":"remove_tags","tag_ids":[3,8]}`} {
		response := serve(handler, p2Request(http.MethodPatch, "/api/v1/resources/21", body))
		if response.Code != 200 || !strings.Contains(response.Body.String(), `"resource"`) {
			t.Fatalf("patch: %d %s", response.Code, response.Body.String())
		}
	}
	for _, body := range []string{`{}`, `{"action":"replace"}`, `{"action":"move","folder_id":12,"tag_ids":[]}`, `{"action":"move","folder_id":null}`, `{"action":"add_tags","tag_ids":[]}`, `{"action":"add_tags","tag_ids":[8,3]}`, `{"action":"add_tags","tag_ids":[3,3]}`, `{"action":"add_tags","tag_ids":null}`, `{"action":"move","folder_id":12,"title":"old"}`, `{"action":"move","action":"add_tags","folder_id":12}`} {
		response := serve(handler, p2Request(http.MethodPatch, "/api/v1/resources/21", body))
		if response.Code != 400 {
			t.Fatalf("invalid patch %s: %d %s", body, response.Code, response.Body.String())
		}
	}
	for _, test := range []struct {
		path    string
		prepare func(*http.Request)
		status  int
	}{
		{path: "/api/v1/resources/021", status: 400},
		{path: "/api/v1/resources/21?x=1", status: 400},
		{path: "/api/v1/resources/21", prepare: func(r *http.Request) { r.Header.Del("Cookie") }, status: 401},
		{path: "/api/v1/resources/21", prepare: func(r *http.Request) { r.Header.Set("Authorization", "Bearer token") }, status: 401},
		{path: "/api/v1/resources/21", prepare: func(r *http.Request) { r.Header.Set("X-CSRF-Token", "wrong") }, status: 403},
		{path: "/api/v1/resources/21", prepare: func(r *http.Request) { r.Header.Del("Origin") }, status: 403},
	} {
		r := p2Request(http.MethodPatch, test.path, `{"action":"move","folder_id":12}`)
		if test.prepare != nil {
			test.prepare(r)
		}
		response := serve(handler, r)
		if response.Code != test.status {
			t.Fatalf("boundary: %d %s", response.Code, response.Body.String())
		}
	}
	if calls != 3 {
		t.Fatalf("patch calls: %d", calls)
	}
}
