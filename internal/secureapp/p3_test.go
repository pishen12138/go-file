package secureapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
	"go-file/internal/intake"
)

const p3PublicID = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func p3SessionAuth() *fakeAuth {
	return &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{UserID: 1, Username: "operator", Role: authn.RoleAdmin}, nil
	}}
}

func p3ManagementRequest(method, path string, body io.Reader) *http.Request {
	r := request(method, path, body)
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	if method == http.MethodPost {
		r.Header.Set("X-CSRF-Token", "csrf")
		browser(r)
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func p3Descriptor(name string, size int64) authn.PublicDownloadDescriptor {
	return authn.PublicDownloadDescriptor{
		PublicID: p3PublicID, ResourceID: 7, OwnerUserID: 4, BlobID: 7, Name: name, SizeBytes: size, SHA256: strings.Repeat("a", 64),
		StorageKey: strings.Repeat("b", 64), ArtifactID: strings.Repeat("c", 64), ArtifactIdentity: strings.Repeat("d", 48),
	}
}

func p3ManagementState() authn.ResourcePublication {
	now := time.Date(2026, time.August, 31, 12, 0, 0, 0, time.UTC)
	return authn.ResourcePublication{
		ResourceID: 7,
		Publication: &authn.PublicationManagement{
			ID: 9, PublicID: p3PublicID, State: authn.PublicationStateActive, Publisher: "operator",
			ViewCount: 2, DownloadCount: 3, PublishedAt: now,
		},
		ActiveBlock: &authn.ActivePublicationBlock{Reason: "reviewed", BlockedAt: now},
	}
}

func TestP3RouteInventoryIsExact(t *testing.T) {
	want := []string{
		"GET /",
		"GET /api/v1/admin/publication-stats",
		"GET /api/v1/publications",
		"GET /api/v1/publications/:publicID",
		"GET /api/v1/resources/:resourceID/publication",
		"GET /r/:publicID",
		"GET /u/:publicID/:safeFilename",
		"HEAD /u/:publicID/:safeFilename",
		"POST /api/v1/admin/publications/:publicationID/hide",
		"POST /api/v1/admin/publications/:publicationID/revoke",
		"POST /api/v1/admin/publications/:publicationID/rotate",
		"POST /api/v1/admin/publications/:publicationID/unhide",
		"POST /api/v1/admin/resources/:resourceID/publication",
		"POST /api/v1/admin/resources/:resourceID/publication-block/clear",
		"POST /api/v1/publications/:publicationID/republish",
		"POST /api/v1/publications/:publicationID/rotate",
		"POST /api/v1/publications/:publicationID/unpublish",
		"POST /api/v1/resources/:resourceID/publication",
	}
	got := make([]string, 0, len(want))
	for _, route := range routeInventory {
		if route.path == "/" || strings.HasPrefix(route.path, "/r/") || strings.HasPrefix(route.path, "/u/") || strings.Contains(route.path, "publication") {
			got = append(got, route.method+" "+route.path)
		}
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("P3 route inventory = %v, want %v", got, want)
	}
	if methods := allowedMethods("/u/" + p3PublicID + "/ignored.txt"); !reflect.DeepEqual(methods, []string{http.MethodGet, http.MethodHead}) {
		t.Fatalf("public attachment methods = %v", methods)
	}
}

func TestP3AnonymousListAndDetailIgnoreAmbientCredentials(t *testing.T) {
	now := time.Date(2026, time.August, 31, 12, 0, 0, 123000000, time.UTC)
	publication := authn.PublicPublication{
		PublicID: p3PublicID, Name: "report.txt", Title: "Report", Description: "Public", Tags: nil,
		Type: "image", Publisher: "alice", SizeBytes: 4, ViewCount: 5, DownloadCount: 6, PublishedAt: now,
		DetailPath: "/r/" + p3PublicID, RawPath: "/u/" + p3PublicID + "/report.txt",
	}
	listCalls, detailCalls := 0, 0
	authentication := &fakeAuth{
		listPublications: func(_ context.Context, query authn.PublicPublicationQuery) (authn.PublicPublicationPage, error) {
			listCalls++
			want := authn.PublicPublicationQuery{Query: "hello world", Type: "image", Tag: "blue+green", Publisher: "alice", Sort: "views", SortPresent: true, Cursor: "opaque.cursor", Limit: 37}
			if query != want {
				t.Fatalf("publication query = %#v, want %#v", query, want)
			}
			return authn.PublicPublicationPage{Publications: []authn.PublicPublication{publication}}, nil
		},
		getPublication: func(_ context.Context, publicID string) (authn.PublicPublication, error) {
			detailCalls++
			if publicID != p3PublicID {
				t.Fatalf("public ID = %q", publicID)
			}
			return publication, nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})
	list := request(http.MethodGet, "/api/v1/publications?q=hello%20world&type=image&tag=blue%2Bgreen&publisher=alice&sort=views&cursor=opaque.cursor&limit=37", nil)
	list.Header.Add("Authorization", "Bearer deliberately.invalid")
	list.Header.Add("Cookie", authn.SessionCookieName+"=invalid; other=ambient")
	listResult := serve(handler, list)
	if listResult.Code != http.StatusOK || listCalls != 1 || authentication.sessionCalls != 0 || authentication.tokenCalls != 0 {
		t.Fatalf("list = %d calls=%d session=%d token=%d body=%s", listResult.Code, listCalls, authentication.sessionCalls, authentication.tokenCalls, listResult.Body.String())
	}
	var listJSON map[string]json.RawMessage
	if err := json.Unmarshal(listResult.Body.Bytes(), &listJSON); err != nil || len(listJSON) != 3 || string(listJSON["has_more"]) != "false" || string(listJSON["next_cursor"]) != "null" {
		t.Fatalf("list response = %s err=%v", listResult.Body.String(), err)
	}
	var publications []map[string]json.RawMessage
	if err := json.Unmarshal(listJSON["publications"], &publications); err != nil || len(publications) != 1 || len(publications[0]) != 13 || string(publications[0]["tags"]) != "[]" {
		t.Fatalf("publication response = %s err=%v", listJSON["publications"], err)
	}

	detail := request(http.MethodGet, "/api/v1/publications/"+p3PublicID, nil)
	detail.Header.Set("Authorization", "not even bearer syntax")
	detail.Header.Set("Cookie", authn.SessionCookieName+"=invalid")
	detailResult := serve(handler, detail)
	if detailResult.Code != http.StatusOK || detailCalls != 1 || authentication.sessionCalls != 0 || authentication.tokenCalls != 0 {
		t.Fatalf("detail = %d calls=%d session=%d token=%d body=%s", detailResult.Code, detailCalls, authentication.sessionCalls, authentication.tokenCalls, detailResult.Body.String())
	}
	var detailJSON map[string]json.RawMessage
	if err := json.Unmarshal(detailResult.Body.Bytes(), &detailJSON); err != nil || len(detailJSON) != 1 || detailJSON["publication"] == nil {
		t.Fatalf("detail response = %s err=%v", detailResult.Body.String(), err)
	}
}

func TestP3PublicQueryAndTargetParsingIsStrict(t *testing.T) {
	validCalls := 0
	authentication := &fakeAuth{listPublications: func(context.Context, authn.PublicPublicationQuery) (authn.PublicPublicationPage, error) {
		validCalls++
		return authn.PublicPublicationPage{}, nil
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	queries := []string{
		"?", "?unknown=x", "?q=x&q=y", "?q=", "?q=%", "?q=a+b", "?q=%20x", "?q=x%0A", "?type=%66ile",
		"?type=video", "?sort=oldest", "?cursor=a%2Eb", "?limit=01", "?limit=101", "?publisher=" + strings.Repeat("a", 192),
	}
	for _, query := range queries {
		result := serve(handler, request(http.MethodGet, "/api/v1/publications"+query, nil))
		assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
	}
	invalidUTF8 := request(http.MethodGet, "/api/v1/publications", nil)
	invalidUTF8.URL.RawQuery = "q=%FF"
	assertErrorEnvelope(t, serve(handler, invalidUTF8), http.StatusBadRequest, "invalid_request", "request is not valid")
	if validCalls != 0 {
		t.Fatalf("invalid public queries reached authn %d times", validCalls)
	}

	for _, path := range []string{
		"/api/v1/publications/short",
		"/api/v1/publications/" + strings.Repeat("A", 42) + "%41",
		"/r/" + strings.Repeat("A", 42) + ".",
		"/u/" + strings.Repeat("A", 44) + "/name",
	} {
		result := serve(handler, request(http.MethodGet, path, nil))
		assertErrorEnvelope(t, result, http.StatusNotFound, "not_found", "resource was not found")
	}
}

func TestP3PublicPageChecksVisibilityThenServesCanonicalShell(t *testing.T) {
	resolveCalls := 0
	authentication := &fakeAuth{resolvePublic: func(_ context.Context, publicID string) (authn.PublicDownloadDescriptor, error) {
		resolveCalls++
		if publicID != p3PublicID {
			t.Fatalf("page public ID = %q", publicID)
		}
		return p3Descriptor("page.txt", 1), nil
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	root := serve(handler, request(http.MethodGet, "/", nil))
	page := request(http.MethodGet, "/r/"+p3PublicID, nil)
	page.Header.Set("Authorization", "Bearer ignored")
	page.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "ignored"})
	result := serve(handler, page)
	if result.Code != http.StatusOK || result.Body.String() != root.Body.String() || resolveCalls != 1 || authentication.sessionCalls != 0 || authentication.tokenCalls != 0 {
		t.Fatalf("page = %d resolve=%d session=%d token=%d same_shell=%v body=%s", result.Code, resolveCalls, authentication.sessionCalls, authentication.tokenCalls, result.Body.String() == root.Body.String(), result.Body.String())
	}
	if result.Header().Get("Content-Type") != "text/html; charset=utf-8" || result.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("page headers = %v", result.Header())
	}

	authentication.resolvePublic = func(context.Context, string) (authn.PublicDownloadDescriptor, error) {
		return authn.PublicDownloadDescriptor{}, authn.ErrNotFound
	}
	notFound := serve(handler, request(http.MethodGet, "/r/"+p3PublicID, nil))
	assertErrorEnvelope(t, notFound, http.StatusNotFound, "not_found", "resource was not found")
	if notFound.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("page 404 Cache-Control = %q", notFound.Header().Get("Cache-Control"))
	}
}

func TestP3ManagementRoutesDelegateWithExactResponses(t *testing.T) {
	state := p3ManagementState()
	calls := make(map[string]int)
	authentication := p3SessionAuth()
	authentication.getPublicationState = func(_ context.Context, _ authn.Actor, id int64) (authn.ResourcePublication, error) {
		calls["get"]++
		if id != 7 {
			t.Fatalf("GET resource ID = %d", id)
		}
		return state, nil
	}
	authentication.publishResource = func(_ context.Context, _ authn.Actor, request authn.PublishResourceRequest) (authn.ResourcePublication, error) {
		calls["publish"]++
		if request.ResourceID != 7 || request.Audit.Source != authn.SourceWeb || request.Audit.RequestID == "" {
			t.Fatalf("publish request = %#v", request)
		}
		return state, nil
	}
	authentication.unpublish = func(_ context.Context, _ authn.Actor, request authn.UnpublishPublicationRequest) (authn.ResourcePublication, error) {
		calls["unpublish"]++
		if request.PublicationID != 9 {
			t.Fatalf("unpublish request = %#v", request)
		}
		return state, nil
	}
	authentication.republish = func(context.Context, authn.Actor, authn.RepublishPublicationRequest) (authn.ResourcePublication, error) {
		calls["republish"]++
		return state, nil
	}
	authentication.rotatePublication = func(context.Context, authn.Actor, authn.RotatePublicationRequest) (authn.ResourcePublication, error) {
		calls["rotate"]++
		return state, nil
	}
	authentication.adminPublish = func(context.Context, authn.Actor, authn.AdminPublishResourceRequest) (authn.ResourcePublication, error) {
		calls["admin-publish"]++
		return state, nil
	}
	authentication.adminHide = func(context.Context, authn.Actor, authn.AdminHidePublicationRequest) (authn.ResourcePublication, error) {
		calls["hide"]++
		return state, nil
	}
	authentication.adminUnhide = func(context.Context, authn.Actor, authn.AdminUnhidePublicationRequest) (authn.ResourcePublication, error) {
		calls["unhide"]++
		return state, nil
	}
	authentication.adminRotate = func(context.Context, authn.Actor, authn.AdminRotatePublicationRequest) (authn.ResourcePublication, error) {
		calls["admin-rotate"]++
		return state, nil
	}
	authentication.adminRevoke = func(_ context.Context, _ authn.Actor, request authn.AdminRevokePublicationRequest) (authn.ResourcePublication, error) {
		calls["revoke"]++
		if request.PublicationID != 9 || request.Reason != "policy violation" {
			t.Fatalf("revoke request = %#v", request)
		}
		return state, nil
	}
	authentication.adminClearBlock = func(_ context.Context, _ authn.Actor, request authn.AdminClearPublicationBlockRequest) (authn.ResourcePublication, error) {
		calls["clear"]++
		if request.ResourceID != 7 || !request.Publish {
			t.Fatalf("clear request = %#v", request)
		}
		return state, nil
	}
	handler := newHandler(t, authentication, &fakeIntake{})
	tests := []struct {
		method, path, body string
		status             int
	}{
		{http.MethodGet, "/api/v1/resources/7/publication", "", http.StatusOK},
		{http.MethodPost, "/api/v1/resources/7/publication", "", http.StatusCreated},
		{http.MethodPost, "/api/v1/publications/9/unpublish", "", http.StatusOK},
		{http.MethodPost, "/api/v1/publications/9/republish", "", http.StatusOK},
		{http.MethodPost, "/api/v1/publications/9/rotate", "", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/resources/7/publication", "", http.StatusCreated},
		{http.MethodPost, "/api/v1/admin/publications/9/hide", "", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/publications/9/unhide", "", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/publications/9/revoke", `{"reason":"policy violation"}`, http.StatusOK},
		{http.MethodPost, "/api/v1/admin/publications/9/rotate", "", http.StatusOK},
		{http.MethodPost, "/api/v1/admin/resources/7/publication-block/clear", `{"publish":true}`, http.StatusOK},
	}
	for _, test := range tests {
		var body io.Reader
		if test.body != "" {
			body = strings.NewReader(test.body)
		}
		result := serve(handler, p3ManagementRequest(test.method, test.path, body))
		if result.Code != test.status {
			t.Fatalf("%s %s = %d body=%s", test.method, test.path, result.Code, result.Body.String())
		}
		var response authn.ResourcePublication
		if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || !reflect.DeepEqual(response, state) {
			t.Fatalf("%s response = %#v err=%v body=%s", test.path, response, err, result.Body.String())
		}
	}
	for _, name := range []string{"get", "publish", "unpublish", "republish", "rotate", "admin-publish", "hide", "unhide", "revoke", "admin-rotate", "clear"} {
		if calls[name] != 1 {
			t.Errorf("%s calls = %d", name, calls[name])
		}
	}
}

func TestP3ManagementBoundaryAndStrictBodies(t *testing.T) {
	t.Run("boundary before body", func(t *testing.T) {
		for _, test := range []struct {
			name   string
			mutate func(*http.Request)
			status int
		}{
			{"missing session", func(r *http.Request) { r.Header.Del("Cookie") }, http.StatusUnauthorized},
			{"bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer gfp_v2_rejected") }, http.StatusUnauthorized},
			{"origin", func(r *http.Request) { r.Header.Del("Origin") }, http.StatusForbidden},
			{"csrf", func(r *http.Request) { r.Header.Set("X-CSRF-Token", "wrong") }, http.StatusForbidden},
		} {
			t.Run(test.name, func(t *testing.T) {
				authentication := p3SessionAuth()
				calls := 0
				authentication.unpublish = func(context.Context, authn.Actor, authn.UnpublishPublicationRequest) (authn.ResourcePublication, error) {
					calls++
					return p3ManagementState(), nil
				}
				body := &observingReader{data: []byte("must not be parsed")}
				r := p3ManagementRequest(http.MethodPost, "/api/v1/publications/9/unpublish", body)
				test.mutate(r)
				result := serve(newHandler(t, authentication, &fakeIntake{}), r)
				if result.Code != test.status || body.read || calls != 0 {
					t.Fatalf("result=%d body_read=%v calls=%d response=%s", result.Code, body.read, calls, result.Body.String())
				}
			})
		}
	})

	t.Run("empty body and canonical ID", func(t *testing.T) {
		authentication := p3SessionAuth()
		calls := 0
		authentication.unpublish = func(context.Context, authn.Actor, authn.UnpublishPublicationRequest) (authn.ResourcePublication, error) {
			calls++
			return p3ManagementState(), nil
		}
		handler := newHandler(t, authentication, &fakeIntake{})
		for _, path := range []string{"/api/v1/publications/0/unpublish", "/api/v1/publications/01/unpublish", "/api/v1/publications/+1/unpublish"} {
			assertErrorEnvelope(t, serve(handler, p3ManagementRequest(http.MethodPost, path, nil)), http.StatusBadRequest, "invalid_request", "request is not valid")
		}
		for _, body := range []string{"{}", "null", " ", "x"} {
			assertErrorEnvelope(t, serve(handler, p3ManagementRequest(http.MethodPost, "/api/v1/publications/9/unpublish", strings.NewReader(body))), http.StatusBadRequest, "invalid_request", "request is not valid")
		}
		if calls != 0 {
			t.Fatalf("strict failures reached mutation %d times", calls)
		}
	})

	t.Run("strict revoke and clear JSON", func(t *testing.T) {
		authentication := p3SessionAuth()
		revokeCalls, clearCalls := 0, 0
		authentication.adminRevoke = func(context.Context, authn.Actor, authn.AdminRevokePublicationRequest) (authn.ResourcePublication, error) {
			revokeCalls++
			return p3ManagementState(), nil
		}
		authentication.adminClearBlock = func(context.Context, authn.Actor, authn.AdminClearPublicationBlockRequest) (authn.ResourcePublication, error) {
			clearCalls++
			return p3ManagementState(), nil
		}
		handler := newHandler(t, authentication, &fakeIntake{})
		for _, body := range []string{`{}`, `{"reason":null}`, `{"reason":""}`, `{"reason":" trim"}`, `{"reason":"line\nfeed"}`, `{"reason":"\ud800"}`, `{"reason":"\udc00"}`, `{"reason":"ok","extra":1}`, `{"reason":"a","reason":"b"}`} {
			assertErrorEnvelope(t, serve(handler, p3ManagementRequest(http.MethodPost, "/api/v1/admin/publications/9/revoke", strings.NewReader(body))), http.StatusBadRequest, "invalid_request", "request is not valid")
		}
		for _, body := range []string{`{}`, `{"publish":null}`, `{"publish":"true"}`, `{"publish":true,"extra":1}`, `{"publish":true,"publish":false}`} {
			assertErrorEnvelope(t, serve(handler, p3ManagementRequest(http.MethodPost, "/api/v1/admin/resources/7/publication-block/clear", strings.NewReader(body))), http.StatusBadRequest, "invalid_request", "request is not valid")
		}
		if revokeCalls != 0 || clearCalls != 0 {
			t.Fatalf("invalid JSON reached authn: revoke=%d clear=%d", revokeCalls, clearCalls)
		}
	})

	t.Run("concealment and admin denial", func(t *testing.T) {
		authentication := p3SessionAuth()
		authentication.unpublish = func(context.Context, authn.Actor, authn.UnpublishPublicationRequest) (authn.ResourcePublication, error) {
			return authn.ResourcePublication{}, authn.ErrNotFound
		}
		authentication.adminHide = func(context.Context, authn.Actor, authn.AdminHidePublicationRequest) (authn.ResourcePublication, error) {
			return authn.ResourcePublication{}, authn.ErrPermissionDenied
		}
		handler := newHandler(t, authentication, &fakeIntake{})
		assertErrorEnvelope(t, serve(handler, p3ManagementRequest(http.MethodPost, "/api/v1/publications/9/unpublish", nil)), http.StatusNotFound, "not_found", "resource was not found")
		assertErrorEnvelope(t, serve(handler, p3ManagementRequest(http.MethodPost, "/api/v1/admin/publications/9/hide", nil)), http.StatusForbidden, "permission_denied", "permission was denied")
	})

	t.Run("owner capability denial remains forbidden", func(t *testing.T) {
		authentication := p3SessionAuth()
		authentication.republish = func(context.Context, authn.Actor, authn.RepublishPublicationRequest) (authn.ResourcePublication, error) {
			return authn.ResourcePublication{}, authn.ErrPermissionDenied
		}
		handler := newHandler(t, authentication, &fakeIntake{})
		assertErrorEnvelope(t, serve(handler, p3ManagementRequest(http.MethodPost, "/api/v1/publications/9/republish", nil)), http.StatusForbidden, "permission_denied", "permission was denied")
	})
}

func TestP3PublicAttachmentRangeOrderingAndHEADNoBody(t *testing.T) {
	descriptor := p3Descriptor("range.txt", 1)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method+" invisible", func(t *testing.T) {
			resolveCalls, openCalls := 0, 0
			authentication := &fakeAuth{resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) {
				resolveCalls++
				return authn.PublicDownloadDescriptor{}, authn.ErrNotFound
			}}
			uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
				openCalls++
				return nil, errors.New("unexpected")
			}}
			r := request(method, "/u/"+p3PublicID+"/ignored", nil)
			r.Header.Set("Range", "anything")
			result := serve(newHandler(t, authentication, uploads), r)
			if result.Code != http.StatusNotFound || resolveCalls != 1 || openCalls != 0 || method == http.MethodHead && result.Body.Len() != 0 {
				t.Fatalf("response=%d body=%q resolve=%d open=%d", result.Code, result.Body.String(), resolveCalls, openCalls)
			}
		})
		t.Run(method+" visible", func(t *testing.T) {
			resolveCalls, openCalls := 0, 0
			authentication := &fakeAuth{resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) {
				resolveCalls++
				return descriptor, nil
			}}
			uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
				openCalls++
				return nil, errors.New("unexpected")
			}}
			r := request(method, "/u/"+p3PublicID+"/ignored", nil)
			r.Header.Set("Range", "")
			result := serve(newHandler(t, authentication, uploads), r)
			if result.Code != http.StatusBadRequest || resolveCalls != 1 || openCalls != 0 || method == http.MethodHead && result.Body.Len() != 0 {
				t.Fatalf("response=%d body=%q resolve=%d open=%d", result.Code, result.Body.String(), resolveCalls, openCalls)
			}
		})
	}
}

func TestP3PublicAttachmentGETAndHEADSequences(t *testing.T) {
	payload := []byte("verified attachment")
	initial := p3Descriptor("old.txt", int64(len(payload)))
	refreshed := initial
	refreshed.Name = "renamed, current.txt"

	t.Run("GET", func(t *testing.T) {
		resolveCalls, commitCalls, openCalls := 0, 0, 0
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) {
				resolveCalls++
				return initial, nil
			},
			commitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				commitCalls++
				return refreshed, nil
			},
		}
		blob := newStaticBlob(payload)
		uploads := &fakeIntake{openBlob: func(_ context.Context, descriptor intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			openCalls++
			if descriptor != p3BlobDescriptor(initial) {
				t.Fatalf("blob descriptor = %#v", descriptor)
			}
			return blob, nil
		}}
		r := request(http.MethodGet, "/u/"+p3PublicID+"/stale-name.bin", nil)
		r.Header.Set("Authorization", "ignored")
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "ignored"})
		result := serve(newHandler(t, authentication, uploads), r)
		if result.Code != http.StatusOK || !bytes.Equal(result.Body.Bytes(), payload) || resolveCalls != 1 || openCalls != 1 || commitCalls != 1 || !blob.closed || authentication.sessionCalls != 0 || authentication.tokenCalls != 0 {
			t.Fatalf("GET=%d body=%q resolve=%d open=%d commit=%d closed=%v session=%d token=%d", result.Code, result.Body.String(), resolveCalls, openCalls, commitCalls, blob.closed, authentication.sessionCalls, authentication.tokenCalls)
		}
		p3AssertAttachmentHeaders(t, result, refreshed)
	})

	t.Run("HEAD", func(t *testing.T) {
		resolveCalls, admitCalls, commitCalls, openCalls := 0, 0, 0, 0
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) {
				resolveCalls++
				if resolveCalls == 1 {
					return initial, nil
				}
				return refreshed, nil
			},
			commitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				commitCalls++
				return refreshed, nil
			},
			admitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				admitCalls++
				return initial, nil
			},
		}
		blob := newStaticBlob(payload)
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			openCalls++
			return blob, nil
		}}
		result := serve(newHandler(t, authentication, uploads), request(http.MethodHead, "/u/"+p3PublicID+"/ignored", nil))
		if result.Code != http.StatusOK || result.Body.Len() != 0 || resolveCalls != 2 || admitCalls != 0 || openCalls != 1 || commitCalls != 0 || !blob.closed {
			t.Fatalf("HEAD=%d body=%q resolve=%d admit=%d open=%d commit=%d closed=%v", result.Code, result.Body.String(), resolveCalls, admitCalls, openCalls, commitCalls, blob.closed)
		}
		p3AssertAttachmentHeaders(t, result, refreshed)
	})
}

func TestP3PublicInlineImagesUseAuthoritativeMIME(t *testing.T) {
	payloads := map[string][]byte{
		"image/jpeg": {0xff, 0xd8, 0xff, 0xe0},
		"image/png":  []byte("\x89PNG\r\n\x1a\n"),
		"image/gif":  []byte("GIF89a"),
		"image/webp": []byte("RIFF\x00\x00\x00\x00WEBPVP"),
	}
	for imageMIME, payload := range payloads {
		t.Run(imageMIME, func(t *testing.T) {
			descriptor := p3Descriptor("untrusted.svg", int64(len(payload)))
			descriptor.InlineMIME = imageMIME
			admitCalls, commitCalls, openCalls := 0, 0, 0
			authentication := &fakeAuth{
				resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
				admitPublic: func(_ context.Context, _ string, expected authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
					admitCalls++
					return expected, nil
				},
				commitPublic: func(_ context.Context, _ string, expected authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
					commitCalls++
					return expected, nil
				},
			}
			uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
				openCalls++
				return newStaticBlob(payload), nil
			}}
			result := serve(newHandler(t, authentication, uploads), request(http.MethodGet, "/u/"+p3PublicID+"/declared.png", nil))
			if result.Code != http.StatusOK || result.Body.String() != string(payload) || admitCalls != 1 || commitCalls != 1 || openCalls != 1 {
				t.Fatalf("response=%d body=%q calls=%d/%d/%d", result.Code, result.Body.String(), admitCalls, commitCalls, openCalls)
			}
			p3AssertInlineHeaders(t, result, descriptor)
		})
	}
}

func TestP3PublicInlineConditionalOrderingAndNoAccounting(t *testing.T) {
	payload := []byte("\x89PNG\r\n\x1a\n")
	descriptor := p3Descriptor("image.png", int64(len(payload)))
	descriptor.InlineMIME = "image/png"
	etag := `"` + descriptor.SHA256 + `"`

	t.Run("visible exact match", func(t *testing.T) {
		resolveCalls, admitCalls, commitCalls, openCalls := 0, 0, 0, 0
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) {
				resolveCalls++
				return descriptor, nil
			},
			admitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				admitCalls++
				return descriptor, nil
			},
			commitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				commitCalls++
				return descriptor, nil
			},
		}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			openCalls++
			return newStaticBlob(payload), nil
		}}
		r := request(http.MethodGet, "/u/"+p3PublicID+"/image.png", nil)
		r.Header.Set("If-None-Match", etag)
		result := serve(newHandler(t, authentication, uploads), r)
		if result.Code != http.StatusNotModified || result.Body.Len() != 0 || resolveCalls != 2 || admitCalls != 0 || commitCalls != 0 || openCalls != 1 {
			t.Fatalf("response=%d body=%q calls=%d/%d/%d/%d", result.Code, result.Body.String(), resolveCalls, admitCalls, commitCalls, openCalls)
		}
		if result.Header().Get("ETag") != etag || result.Header().Get("Cache-Control") != "public, max-age=60, must-revalidate" || result.Header().Get("Access-Control-Allow-Origin") != "*" || result.Header().Get("Content-Type") != "" || result.Header().Get("Content-Disposition") != "" || result.Header().Get("Content-Length") != "" {
			t.Fatalf("304 headers = %v", result.Header())
		}
	})

	t.Run("Range precedes condition", func(t *testing.T) {
		admitCalls, openCalls := 0, 0
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
			admitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				admitCalls++
				return descriptor, nil
			},
		}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			openCalls++
			return nil, errors.New("unexpected")
		}}
		r := request(http.MethodGet, "/u/"+p3PublicID+"/image.png", nil)
		r.Header.Set("Range", "bytes=0-1")
		r.Header.Set("If-None-Match", etag)
		result := serve(newHandler(t, authentication, uploads), r)
		assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
		if admitCalls != 0 || openCalls != 0 || result.Header().Get("ETag") != "" || result.Header().Get("Access-Control-Allow-Origin") != "" || result.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Range response calls=%d/%d headers=%v", admitCalls, openCalls, result.Header())
		}
	})

	t.Run("revocation precedes condition", func(t *testing.T) {
		authentication := &fakeAuth{resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) {
			return authn.PublicDownloadDescriptor{}, authn.ErrNotFound
		}}
		r := request(http.MethodGet, "/u/"+p3PublicID+"/image.png", nil)
		r.Header.Set("If-None-Match", etag)
		result := serve(newHandler(t, authentication, &fakeIntake{}), r)
		assertErrorEnvelope(t, result, http.StatusNotFound, "not_found", "resource was not found")
		if result.Header().Get("ETag") != "" || result.Header().Get("Access-Control-Allow-Origin") != "" || result.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("revoked headers = %v", result.Header())
		}
	})

	t.Run("revocation during verification", func(t *testing.T) {
		resolveCalls, admitCalls, openCalls := 0, 0, 0
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) {
				resolveCalls++
				if resolveCalls == 1 {
					return descriptor, nil
				}
				return authn.PublicDownloadDescriptor{}, authn.ErrNotFound
			},
			admitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				admitCalls++
				return descriptor, nil
			},
		}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			openCalls++
			return newStaticBlob(payload), nil
		}}
		r := request(http.MethodGet, "/u/"+p3PublicID+"/image.png", nil)
		r.Header.Set("If-None-Match", etag)
		result := serve(newHandler(t, authentication, uploads), r)
		assertErrorEnvelope(t, result, http.StatusNotFound, "not_found", "resource was not found")
		if resolveCalls != 2 || admitCalls != 0 || openCalls != 1 || result.Header().Get("ETag") != "" || result.Header().Get("Access-Control-Allow-Origin") != "" || result.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("response calls=%d/%d/%d headers=%v", resolveCalls, admitCalls, openCalls, result.Header())
		}
	})

	t.Run("nonmatching condition reserves before blob", func(t *testing.T) {
		admitCalls, openCalls := 0, 0
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
			admitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				admitCalls++
				return authn.PublicDownloadDescriptor{}, authn.ErrTrafficQuotaExceeded
			},
		}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			openCalls++
			return nil, errors.New("unexpected")
		}}
		r := request(http.MethodGet, "/u/"+p3PublicID+"/image.png", nil)
		r.Header.Set("If-None-Match", `"`+strings.Repeat("b", 64)+`"`)
		result := serve(newHandler(t, authentication, uploads), r)
		assertErrorEnvelope(t, result, http.StatusForbidden, "traffic_quota_exceeded", "monthly traffic quota is exceeded")
		if admitCalls != 1 || openCalls != 0 || result.Header().Get("Access-Control-Allow-Origin") != "" || result.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("quota response calls=%d/%d headers=%v", admitCalls, openCalls, result.Header())
		}
	})
}

func TestP3PublicAttachmentDoesNotTrustNameOrConditionalHeader(t *testing.T) {
	payload := []byte("data")
	descriptor := p3Descriptor("looks-like.png", int64(len(payload)))
	descriptor.InlineMIME = "image/png"
	admitCalls := 0
	authentication := &fakeAuth{
		resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
		admitPublic: func(_ context.Context, _ string, expected authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
			admitCalls++
			return expected, nil
		},
		commitPublic: func(_ context.Context, _ string, expected authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
			return expected, nil
		},
	}
	r := request(http.MethodGet, "/u/"+p3PublicID+"/looks-like.png", nil)
	r.Header.Set("If-None-Match", `"`+descriptor.SHA256+`"`)
	result := serve(newHandler(t, authentication, &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		return newStaticBlob(payload), nil
	}}), r)
	if result.Code != http.StatusOK || admitCalls != 1 {
		t.Fatalf("response=%d admit=%d body=%q", result.Code, admitCalls, result.Body.String())
	}
	p3AssertAttachmentHeaders(t, result, descriptor)
}

func TestP3InlineHeadersAreContainedByRecoveryWrapper(t *testing.T) {
	for _, test := range []struct {
		name   string
		path   string
		status int
		panic  bool
	}{
		{name: "wrong route", path: "/resources/1/download", status: http.StatusOK},
		{name: "direct route", path: "/", status: http.StatusOK},
		{name: "error", path: "/u/" + p3PublicID + "/image.png", status: http.StatusNotFound},
		{name: "panic", path: "/u/" + p3PublicID + "/image.png", status: http.StatusInternalServerError, panic: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := routeAwareRecovery(httpsecurity.RequestIDMiddleware(bytes.NewReader(bytes.Repeat([]byte{3}, 32)))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				p3SetPublicInlineHeaders(w.Header(), "image/png", `"`+strings.Repeat("a", 64)+`"`)
				if test.panic {
					panic("private")
				}
				if test.status != http.StatusOK {
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
				}
				w.WriteHeader(test.status)
				if test.status == http.StatusOK {
					_, _ = w.Write([]byte("data"))
				}
			})))
			result := serve(handler, request(http.MethodGet, test.path, nil))
			if result.Code != test.status || result.Header().Get("Access-Control-Allow-Origin") != "" || result.Header().Get("ETag") != "" || result.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("response=%d headers=%v body=%q", result.Code, result.Header(), result.Body.String())
			}
		})
	}
}

func p3AssertInlineHeaders(t *testing.T, result *httptest.ResponseRecorder, descriptor authn.PublicDownloadDescriptor) {
	t.Helper()
	want := map[string]string{
		"Content-Type": descriptor.InlineMIME, "Content-Length": stringInt(descriptor.SizeBytes),
		"Cache-Control": "public, max-age=60, must-revalidate", "ETag": `"` + descriptor.SHA256 + `"`,
		"Access-Control-Allow-Origin": "*", "Cross-Origin-Resource-Policy": "cross-origin",
		"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "Content-Security-Policy": httpsecurity.ContentSecurityPolicy,
	}
	for name, value := range want {
		if got := result.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	disposition, parameters, err := mime.ParseMediaType(result.Header().Get("Content-Disposition"))
	if err != nil || disposition != "inline" || parameters["filename"] != descriptor.Name {
		t.Fatalf("Content-Disposition = %q parsed=%q %#v err=%v", result.Header().Get("Content-Disposition"), disposition, parameters, err)
	}
}

func p3AssertAttachmentHeaders(t *testing.T, result *httptest.ResponseRecorder, descriptor authn.PublicDownloadDescriptor) {
	t.Helper()
	want := map[string]string{
		"Content-Type": "application/octet-stream", "Content-Length": stringInt(descriptor.SizeBytes),
		"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		"Content-Security-Policy": httpsecurity.ContentSecurityPolicy,
	}
	for name, value := range want {
		if got := result.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	disposition, parameters, err := mime.ParseMediaType(result.Header().Get("Content-Disposition"))
	if err != nil || disposition != "attachment" || parameters["filename"] != descriptor.Name {
		t.Fatalf("Content-Disposition = %q parsed=%q %#v err=%v", result.Header().Get("Content-Disposition"), disposition, parameters, err)
	}
	for _, name := range []string{"ETag", "Access-Control-Allow-Origin", "Accept-Ranges", "Content-Range"} {
		if value := result.Header().Get(name); value != "" {
			t.Errorf("unexpected %s = %q", name, value)
		}
	}
	if result.Code == http.StatusPartialContent {
		t.Fatal("P3 attachment returned 206")
	}
}

func stringInt(value int64) string {
	return strconv.FormatInt(value, 10)
}

func TestP3PublicAttachmentPrewriteFailuresDoNotStream(t *testing.T) {
	payload := []byte("data")
	descriptor := p3Descriptor("data.bin", int64(len(payload)))
	t.Run("open failure has no commit", func(t *testing.T) {
		commitCalls, releaseCalls := 0, 0
		admitted := descriptor
		admitted.TrafficAttemptID = strings.Repeat("T", 43)
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
			admitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				return admitted, nil
			},
			commitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				commitCalls++
				return descriptor, nil
			},
			releaseTrafficDownload: func(_ context.Context, attemptID string) error {
				releaseCalls++
				if attemptID != admitted.TrafficAttemptID {
					t.Fatalf("released attempt = %q", attemptID)
				}
				return nil
			},
		}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			return nil, intake.ErrVerification
		}}
		result := serve(newHandler(t, authentication, uploads), request(http.MethodGet, "/u/"+p3PublicID+"/x", nil))
		assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		if commitCalls != 0 || releaseCalls != 1 || result.Header().Get("Content-Disposition") != "" {
			t.Fatalf("commit=%d release=%d headers=%v", commitCalls, releaseCalls, result.Header())
		}
	})

	t.Run("final visibility failure has no attachment headers", func(t *testing.T) {
		commitCalls := 0
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
			commitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				commitCalls++
				return authn.PublicDownloadDescriptor{}, authn.ErrNotFound
			},
		}
		result := serve(newHandler(t, authentication, &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			return newStaticBlob(payload), nil
		}}), request(http.MethodGet, "/u/"+p3PublicID+"/x", nil))
		assertErrorEnvelope(t, result, http.StatusNotFound, "not_found", "resource was not found")
		if commitCalls != 1 || result.Header().Get("Content-Disposition") != "" || result.Header().Get("Content-Length") != "" {
			t.Fatalf("commit=%d headers=%v", commitCalls, result.Header())
		}
	})

	t.Run("descriptor mismatch has no stream", func(t *testing.T) {
		changed := descriptor
		changed.StorageKey = strings.Repeat("e", 64)
		authentication := &fakeAuth{
			resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
			commitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
				return changed, nil
			},
		}
		result := serve(newHandler(t, authentication, &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			return newStaticBlob(payload), nil
		}}), request(http.MethodGet, "/u/"+p3PublicID+"/x", nil))
		assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		if result.Header().Get("Content-Disposition") != "" {
			t.Fatalf("mismatch exposed attachment headers: %v", result.Header())
		}
	})
}

type p3ShortBlob struct {
	*bytes.Reader
	size   int64
	closed bool
}

func (blob *p3ShortBlob) Size() int64  { return blob.size }
func (blob *p3ShortBlob) Close() error { blob.closed = true; return nil }

func TestP3PublicAttachmentShortReadAbortsCommittedResponse(t *testing.T) {
	descriptor := p3Descriptor("short.bin", 6)
	descriptor.TrafficAttemptID = strings.Repeat("T", 43)
	blob := &p3ShortBlob{Reader: bytes.NewReader([]byte("abc")), size: 6}
	settledOutcome := ""
	settledBytes := int64(-1)
	authentication := &fakeAuth{
		resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
		admitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
			return descriptor, nil
		},
		commitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
			return descriptor, nil
		},
		settleTrafficDownload: func(_ context.Context, _ string, outcome string, actualBytes int64) error {
			settledOutcome, settledBytes = outcome, actualBytes
			return nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) { return blob, nil }})
	result := httptest.NewRecorder()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		handler.ServeHTTP(result, request(http.MethodGet, "/u/"+p3PublicID+"/x", nil))
	}()
	if recovered != http.ErrAbortHandler || result.Code != http.StatusOK || result.Body.String() != "abc" || !blob.closed || settledOutcome != authn.ShareV2TransferInterrupted || settledBytes != 3 {
		t.Fatalf("recovered=%#v status=%d body=%q closed=%v settlement=%s/%d", recovered, result.Code, result.Body.String(), blob.closed, settledOutcome, settledBytes)
	}
}

func TestP3PublicAttachmentQuotaStopsBeforeBlobAndEvent(t *testing.T) {
	descriptor := p3Descriptor("quota.bin", 4)
	openCalls, commitCalls := 0, 0
	authentication := &fakeAuth{
		resolvePublic: func(context.Context, string) (authn.PublicDownloadDescriptor, error) { return descriptor, nil },
		admitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
			return authn.PublicDownloadDescriptor{}, authn.ErrTrafficQuotaExceeded
		},
		commitPublic: func(context.Context, string, authn.PublicDownloadDescriptor) (authn.PublicDownloadDescriptor, error) {
			commitCalls++
			return descriptor, nil
		},
	}
	uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		openCalls++
		return nil, errors.New("unexpected")
	}}
	result := serve(newHandler(t, authentication, uploads), request(http.MethodGet, "/u/"+p3PublicID+"/x", nil))
	assertErrorEnvelope(t, result, http.StatusForbidden, "traffic_quota_exceeded", "monthly traffic quota is exceeded")
	if openCalls != 0 || commitCalls != 0 {
		t.Fatalf("quota denial calls = open:%d commit:%d", openCalls, commitCalls)
	}
}

func TestP3MethodsNotAllowedAndNoImplicitSurface(t *testing.T) {
	handler := newHandler(t, &fakeAuth{}, &fakeIntake{})
	for _, test := range []struct {
		method, path, allow string
	}{
		{http.MethodPost, "/api/v1/publications", http.MethodGet},
		{http.MethodDelete, "/r/" + p3PublicID, http.MethodGet},
		{http.MethodPost, "/u/" + p3PublicID + "/x", "GET, HEAD"},
	} {
		result := serve(handler, request(test.method, test.path, nil))
		assertErrorEnvelope(t, result, http.StatusMethodNotAllowed, "method_not_allowed", "method is not allowed")
		if result.Header().Get("Allow") != test.allow {
			t.Errorf("%s %s Allow = %q, want %q", test.method, test.path, result.Header().Get("Allow"), test.allow)
		}
	}
}
