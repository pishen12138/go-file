package secureapp

import (
	"context"
	"net/http"
	"testing"

	"go-file/internal/authn"
)

func TestP6ResourceMutationContract(t *testing.T) {
	for _, test := range []struct {
		name, method, path, state string
		actionErr                 error
		status                    int
		code                      string
		calls                     int
	}{
		{name: "recycle", method: http.MethodDelete, path: "/api/v1/resources/21", state: "active", status: http.StatusNoContent, calls: 1},
		{name: "restore", method: http.MethodPost, path: "/api/v1/resources/21/restore", state: "recycled", status: http.StatusNoContent, calls: 1},
		{name: "purge", method: http.MethodPost, path: "/api/v1/resources/21/purge", state: "recycled", status: http.StatusAccepted, calls: 1},
		{name: "purge active", method: http.MethodPost, path: "/api/v1/resources/21/purge", state: "active", status: http.StatusConflict, code: "conflict"},
		{name: "repeat recycle", method: http.MethodDelete, path: "/api/v1/resources/21", state: "recycled", status: http.StatusConflict, code: "conflict"},
		{name: "repeat restore", method: http.MethodPost, path: "/api/v1/resources/21/restore", state: "active", status: http.StatusConflict, code: "conflict"},
		{name: "restore loses claim", method: http.MethodPost, path: "/api/v1/resources/21/restore", state: "recycled", actionErr: authn.ErrConflict, status: http.StatusConflict, code: "conflict", calls: 1},
		{name: "unknown recycle", method: http.MethodDelete, path: "/api/v1/resources/21", state: "active", actionErr: authn.ErrDeleteResourceUnknown, status: http.StatusServiceUnavailable, code: "service_unavailable", calls: 1},
		{name: "unknown restore", method: http.MethodPost, path: "/api/v1/resources/21/restore", state: "recycled", actionErr: authn.ErrRestoreResourceUnknown, status: http.StatusServiceUnavailable, code: "service_unavailable", calls: 1},
		{name: "unknown purge", method: http.MethodPost, path: "/api/v1/resources/21/purge", state: "recycled", actionErr: authn.ErrPurgeRequestUnknown, status: http.StatusServiceUnavailable, code: "service_unavailable", calls: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			authentication := p2SessionAuth()
			calls := 0
			authentication.getResourceV2 = func(_ context.Context, _ authn.Actor, id int64) (authn.ResourceV2, error) {
				if id != 21 {
					t.Fatalf("GetResourceV2 ID = %d", id)
				}
				return authn.ResourceV2{ID: 21, OwnerUserID: 7, State: test.state}, nil
			}
			change := func(_ context.Context, _ authn.Actor, id int64, audit authn.AuditMetadata) error {
				calls++
				if id != 21 || audit.RequestID == "" || audit.Source != authn.SourceWeb {
					t.Fatalf("change ID/audit = %d/%+v", id, audit)
				}
				return test.actionErr
			}
			authentication.deleteResource = change
			authentication.restoreResource = change
			authentication.purgeResource = change
			response := serve(newHandler(t, authentication, &fakeIntake{}), p2Request(test.method, test.path, ""))
			if response.Code != test.status || calls != test.calls {
				t.Fatalf("status/body/calls = %d/%s/%d", response.Code, response.Body.String(), calls)
			}
			if test.code == "" {
				if response.Body.Len() != 0 {
					t.Fatalf("success response body = %q", response.Body.String())
				}
			} else {
				assertErrorEnvelope(t, response, test.status, test.code, map[string]string{"conflict": "request conflicts with current state", "service_unavailable": "service is unavailable"}[test.code])
			}
		})
	}
}

func TestP6ResourceMutationRejectsUnsafeRequests(t *testing.T) {
	for _, test := range []struct {
		name, method, path, body string
		prepare                  func(*http.Request)
		status                   int
		code                     string
	}{
		{name: "foreign", method: http.MethodDelete, path: "/api/v1/resources/21", status: http.StatusNotFound, code: "not_found"},
		{name: "missing session", method: http.MethodPost, path: "/api/v1/resources/21/restore", prepare: func(r *http.Request) { r.Header.Del("Cookie") }, status: http.StatusUnauthorized, code: "unauthenticated"},
		{name: "bearer", method: http.MethodDelete, path: "/api/v1/resources/21", prepare: func(r *http.Request) { r.Header.Set("Authorization", "Bearer gfp_v2_token") }, status: http.StatusUnauthorized, code: "unauthenticated"},
		{name: "no origin", method: http.MethodDelete, path: "/api/v1/resources/21", prepare: func(r *http.Request) { r.Header.Del("Origin") }, status: http.StatusForbidden, code: "permission_denied"},
		{name: "bad csrf", method: http.MethodPost, path: "/api/v1/resources/21/restore", prepare: func(r *http.Request) { r.Header.Set("X-CSRF-Token", "wrong") }, status: http.StatusForbidden, code: "permission_denied"},
		{name: "invalid ID", method: http.MethodDelete, path: "/api/v1/resources/021", status: http.StatusBadRequest, code: "invalid_request"},
		{name: "query", method: http.MethodPost, path: "/api/v1/resources/21/restore?x=1", status: http.StatusBadRequest, code: "invalid_request"},
		{name: "empty query", method: http.MethodDelete, path: "/api/v1/resources/21?", status: http.StatusBadRequest, code: "invalid_request"},
		{name: "body", method: http.MethodDelete, path: "/api/v1/resources/21", body: "{}", status: http.StatusBadRequest, code: "invalid_request"},
		{name: "purge body", method: http.MethodPost, path: "/api/v1/resources/21/purge", body: "{}", status: http.StatusBadRequest, code: "invalid_request"},
	} {
		t.Run(test.name, func(t *testing.T) {
			authentication := p2SessionAuth()
			calls := 0
			authentication.getResourceV2 = func(context.Context, authn.Actor, int64) (authn.ResourceV2, error) {
				calls++
				return authn.ResourceV2{}, authn.ErrNotFound
			}
			r := p2Request(test.method, test.path, test.body)
			if test.prepare != nil {
				test.prepare(r)
			}
			response := serve(newHandler(t, authentication, &fakeIntake{}), r)
			if response.Code != test.status {
				t.Fatalf("status/body = %d/%q", response.Code, response.Body.String())
			}
			var message string
			switch test.code {
			case "not_found":
				message = "resource was not found"
			case "unauthenticated":
				message = "authentication failed"
			case "permission_denied":
				message = "permission was denied"
			case "invalid_request":
				message = "request is not valid"
			}
			assertErrorEnvelope(t, response, test.status, test.code, message)
			if test.name == "foreign" && calls != 1 || test.name != "foreign" && calls != 0 {
				t.Fatalf("resource lookup calls = %d", calls)
			}
		})
	}
	if got := serve(newHandler(t, p2SessionAuth(), &fakeIntake{}), p2Request(http.MethodDelete, "/resources/21", "")); got.Code != http.StatusMethodNotAllowed {
		t.Fatalf("retired legacy DELETE status = %d", got.Code)
	}
}
