package secureapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
)

func TestP2ResourceDateAndPublicationQuery(t *testing.T) {
	request := func(raw string) *http.Request {
		return httptest.NewRequest(http.MethodGet, "/api/v1/resources"+raw, nil)
	}
	got, err := p2ResourceQuery(request("?created_from=2026-09-01&created_to=2026-09-30&publication=private"))
	if err != nil || got.CreatedFrom != "2026-09-01" || got.CreatedTo != "2026-09-30" || got.Publication != "private" {
		t.Fatalf("resource query = %+v, %v", got, err)
	}
	for _, raw := range []string{"?created_from=2026-02-30", "?created_to=9999-01-01", "?created_from=2026-10-02&created_to=2026-10-01", "?publication=hidden", "?state=recycled&publication=public", "?created_from=2026-09-01&created_from=2026-09-02"} {
		if _, err := p2ResourceQuery(request(raw)); err == nil {
			t.Fatalf("accepted invalid query %s", raw)
		}
	}
}

func p2SessionAuth() *fakeAuth {
	return &fakeAuth{
		authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
			return authn.SessionPrincipal{UserID: 7, Username: "owner", Role: authn.RoleAdmin}, nil
		},
		authorizeCapability: func(_ context.Context, _ authn.Actor, capability authn.Capability) (authn.EffectivePolicy, error) {
			if capability != authn.CapabilityUploadWeb {
				return authn.EffectivePolicy{}, authn.ErrPermissionDenied
			}
			return authn.EffectivePolicy{}, nil
		},
	}
}

func p2Request(method, path, body string) *http.Request {
	r := request(method, path, strings.NewReader(body))
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete {
		r.Header.Set("X-CSRF-Token", "csrf")
		browser(r)
	}
	if body != "" && (method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch) {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func p2FolderFixture() authn.Folder {
	now := time.Date(2026, time.August, 31, 1, 2, 3, 0, time.UTC)
	parent := int64(11)
	return authn.Folder{ID: 12, OwnerUserID: 7, ParentFolderID: &parent, Name: "docs", Status: "active", CreatedAt: now, UpdatedAt: now}
}

func p2ResourceFixture() authn.ResourceV2 {
	now := time.Date(2026, time.August, 31, 1, 2, 3, 0, time.UTC)
	return authn.ResourceV2{ID: 21, OwnerUserID: 7, FolderID: 12, BlobID: 21, Name: "report.txt", Title: "Report", Description: "Description", Kind: "file", State: "active", SizeBytes: 4, Tags: []authn.Tag{{ID: 8}, {ID: 3}}, CreatedAt: now, UpdatedAt: now}
}

func TestP2RoutesDelegateExactRequestsAndProjection(t *testing.T) {
	authentication := p2SessionAuth()
	root := authn.Folder{ID: 11, OwnerUserID: 7, CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC()}
	folder := p2FolderFixture()
	resource := p2ResourceFixture()
	tag := authn.Tag{ID: 3, OwnerUserID: 7, Name: "important", CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC()}
	calls := make(map[string]int)
	authentication.getRootFolder = func(context.Context, authn.Actor) (authn.Folder, error) { calls["root"]++; return root, nil }
	authentication.listFolders = func(_ context.Context, _ authn.Actor, id int64) (authn.FolderPage, error) {
		calls["listFolders"]++
		if id != root.ID {
			t.Fatalf("ListFolders parent = %d", id)
		}
		return authn.FolderPage{Folders: []authn.Folder{folder}}, nil
	}
	authentication.createFolder = func(_ context.Context, _ authn.Actor, value authn.CreateFolderRequest) (authn.Folder, error) {
		calls["createFolder"]++
		if value.ParentFolderID != root.ID || value.Name != "new" || value.Audit.Source != authn.SourceWeb || value.Audit.RequestID == "" {
			t.Fatalf("CreateFolder request = %#v", value)
		}
		return folder, nil
	}
	authentication.getFolder = func(_ context.Context, _ authn.Actor, id int64) (authn.Folder, error) {
		calls["getFolder"]++
		if id != folder.ID {
			t.Fatal(id)
		}
		return folder, nil
	}
	authentication.replaceFolder = func(_ context.Context, _ authn.Actor, value authn.ReplaceFolderRequest) (authn.Folder, error) {
		calls["replaceFolder"]++
		if value.FolderID != folder.ID || value.ParentFolderID != root.ID || value.Name != "renamed" {
			t.Fatalf("ReplaceFolder request = %#v", value)
		}
		return folder, nil
	}
	authentication.listResourcesV2 = func(_ context.Context, _ authn.Actor, value authn.ResourceV2Query) (authn.ResourceV2Page, error) {
		calls["listResources"]++
		if value.Cursor != "cursor" || value.Limit != 4 || value.FolderID != folder.ID || value.TagID != tag.ID || value.Kind != "file" || value.State != "recycled" || value.Query != "report" {
			t.Fatalf("ListResourcesV2 query = %#v", value)
		}
		return authn.ResourceV2Page{Resources: []authn.ResourceV2{resource}}, nil
	}
	authentication.getResourceV2 = func(_ context.Context, _ authn.Actor, id int64) (authn.ResourceV2, error) {
		calls["getResource"]++
		if id != resource.ID {
			t.Fatal(id)
		}
		return resource, nil
	}
	authentication.replaceResourceV2 = func(_ context.Context, _ authn.Actor, value authn.ReplaceResourceV2Request) (authn.ResourceV2, error) {
		calls["replaceResource"]++
		if value.ResourceID != resource.ID || value.FolderID != folder.ID || value.Name != "new.txt" || value.Title != "new title" || value.Description != "new description" || !equalInt64s(value.TagIDs, []int64{3, 8}) {
			t.Fatalf("ReplaceResourceV2 request = %#v", value)
		}
		return resource, nil
	}
	authentication.listTags = func(context.Context, authn.Actor) (authn.TagPage, error) {
		calls["listTags"]++
		return authn.TagPage{Tags: []authn.Tag{tag}}, nil
	}
	authentication.createTag = func(_ context.Context, _ authn.Actor, value authn.CreateTagRequest) (authn.Tag, error) {
		calls["createTag"]++
		if value.Name != "new" {
			t.Fatal(value.Name)
		}
		return tag, nil
	}
	authentication.getTag = func(_ context.Context, _ authn.Actor, id int64) (authn.Tag, error) {
		calls["getTag"]++
		if id != tag.ID {
			t.Fatal(id)
		}
		return tag, nil
	}
	authentication.replaceTag = func(_ context.Context, _ authn.Actor, value authn.ReplaceTagRequest) (authn.Tag, error) {
		calls["replaceTag"]++
		if value.TagID != tag.ID || value.Name != "renamed" {
			t.Fatalf("ReplaceTag request = %#v", value)
		}
		return tag, nil
	}
	authentication.deleteTag = func(_ context.Context, _ authn.Actor, value authn.DeleteTagRequest) error {
		calls["deleteTag"]++
		if value.TagID != tag.ID {
			t.Fatal(value.TagID)
		}
		return nil
	}
	handler := newHandler(t, authentication, &fakeIntake{})
	tests := []struct {
		name, method, path, body, field string
		status                          int
	}{
		{"root", http.MethodGet, "/api/v1/folders/root", "", "folder", http.StatusOK},
		{"list folders", http.MethodGet, "/api/v1/folders", "", "folders", http.StatusOK},
		{"create folder", http.MethodPost, "/api/v1/folders", `{"name":"new"}`, "folder", http.StatusCreated},
		{"get folder", http.MethodGet, "/api/v1/folders/12", "", "folder", http.StatusOK},
		{"replace folder", http.MethodPut, "/api/v1/folders/12", `{"name":"renamed","parent_id":11}`, "folder", http.StatusOK},
		{"list resources", http.MethodGet, "/api/v1/resources?cursor=cursor&limit=4&folder_id=12&q=report&tag_id=3&type=file&state=recycled", "", "resources", http.StatusOK},
		{"get resource", http.MethodGet, "/api/v1/resources/21", "", "resource", http.StatusOK},
		{"replace resource", http.MethodPut, "/api/v1/resources/21", `{"folder_id":12,"name":"new.txt","title":"new title","description":"new description","tag_ids":[3,8]}`, "resource", http.StatusOK},
		{"list tags", http.MethodGet, "/api/v1/tags", "", "tags", http.StatusOK},
		{"create tag", http.MethodPost, "/api/v1/tags", `{"name":"new"}`, "tag", http.StatusCreated},
		{"get tag", http.MethodGet, "/api/v1/tags/3", "", "tag", http.StatusOK},
		{"replace tag", http.MethodPut, "/api/v1/tags/3", `{"name":"renamed"}`, "tag", http.StatusOK},
		{"delete tag", http.MethodDelete, "/api/v1/tags/3", "", "deleted_tag_id", http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := serve(handler, p2Request(test.method, test.path, test.body))
			if response.Code != test.status {
				t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
			}
			var value map[string]json.RawMessage
			if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
				t.Fatal(err)
			}
			if _, ok := value[test.field]; !ok {
				t.Fatalf("missing %q: %s", test.field, response.Body.String())
			}
		})
	}
	if calls["root"] != 3 || calls["listFolders"] != 1 || calls["createFolder"] != 1 || calls["getFolder"] != 1 || calls["replaceFolder"] != 1 || calls["listResources"] != 1 || calls["getResource"] != 1 || calls["replaceResource"] != 1 || calls["listTags"] != 1 || calls["createTag"] != 1 || calls["getTag"] != 1 || calls["replaceTag"] != 1 || calls["deleteTag"] != 1 {
		t.Fatalf("P2 calls = %#v", calls)
	}
}

func TestP2AuthCSRFAndBearerIsolation(t *testing.T) {
	for _, test := range []struct {
		name, method, path string
		body               bool
	}{
		{"folder get", http.MethodGet, "/api/v1/folders/root", false},
		{"folder post", http.MethodPost, "/api/v1/folders", true},
		{"resource get", http.MethodGet, "/api/v1/resources/1", false},
		{"resource put", http.MethodPut, "/api/v1/resources/1", true},
		{"tag delete", http.MethodDelete, "/api/v1/tags/1", false},
	} {
		t.Run(test.name+" bearer", func(t *testing.T) {
			authentication := p2SessionAuth()
			body := ""
			if test.body {
				body = `{ "private": "must not read" }`
			}
			r := request(test.method, test.path, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer gfp_v2_token")
			response := serve(newHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, response, http.StatusUnauthorized, "unauthenticated", "authentication failed")
			if authentication.sessionCalls != 0 || authentication.tokenCalls != 0 {
				t.Fatalf("Bearer reached auth: session=%d token=%d", authentication.sessionCalls, authentication.tokenCalls)
			}
		})
	}

	for _, test := range []struct {
		name    string
		prepare func(*http.Request)
	}{
		{"origin", func(r *http.Request) { r.Header.Del("Origin") }},
		{"csrf", func(r *http.Request) { r.Header.Set("X-CSRF-Token", "wrong") }},
	} {
		t.Run("mutation "+test.name, func(t *testing.T) {
			authentication := p2SessionAuth()
			body := &observingReader{data: []byte(`{"name":"must not read"}`)}
			r := p2Request(http.MethodPost, "/api/v1/tags", "")
			r.Body = io.NopCloser(body)
			r.ContentLength = int64(len(body.data))
			r.Header.Set("Content-Type", "application/json")
			test.prepare(r)
			response := serve(newHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, response, http.StatusForbidden, "permission_denied", "permission was denied")
			if test.name == "origin" && authentication.sessionCalls != 0 || body.read {
				t.Fatalf("rejection inspected request: auth=%d body=%v", authentication.sessionCalls, body.read)
			}
		})
	}
}

func TestP2MalformedQueriesAndJSONDoNotDelegate(t *testing.T) {
	for _, query := range []string{"?", "?parent_id=01", "?parent_id=1&parent_id=2", "?unknown=1"} {
		authentication := p2SessionAuth()
		calls := 0
		authentication.listFolders = func(context.Context, authn.Actor, int64) (authn.FolderPage, error) {
			calls++
			return authn.FolderPage{}, nil
		}
		response := serve(newHandler(t, authentication, &fakeIntake{}), p2Request(http.MethodGet, "/api/v1/folders"+query, ""))
		assertErrorEnvelope(t, response, http.StatusBadRequest, "invalid_request", "request is not valid")
		if calls != 0 {
			t.Fatal("malformed query delegated")
		}
	}

	for _, body := range []string{
		`{"name":"one","name":"two"}`,
		`{"name":"one","unknown":true}`,
		`{"name":"one"} {}`,
		`{"name":"one","parent_id":null}`,
	} {
		authentication := p2SessionAuth()
		calls := 0
		authentication.createFolder = func(context.Context, authn.Actor, authn.CreateFolderRequest) (authn.Folder, error) {
			calls++
			return authn.Folder{}, nil
		}
		response := serve(newHandler(t, authentication, &fakeIntake{}), p2Request(http.MethodPost, "/api/v1/folders", body))
		assertErrorEnvelope(t, response, http.StatusBadRequest, "invalid_request", "request is not valid")
		if calls != 0 {
			t.Fatal("malformed JSON delegated")
		}
	}
}

func TestP2UploadMetadataAndBearerV2(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="file"; filename="note.txt"`}, "Content-Type": {"text/plain"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("data")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	authentication := &fakeAuth{authTokenV2: func(_ context.Context, raw string, metadata authn.AuditMetadata, scopes ...authn.TokenScope) (authn.TokenV2Principal, error) {
		if raw != "gfp_v2_secret" || metadata.Source != authn.SourceAPI || len(scopes) != 1 || scopes[0] != authn.TokenScopeUploadFile {
			t.Fatalf("AuthenticateTokenV2 = %q %#v %v", raw, metadata, scopes)
		}
		return authn.TokenV2Principal{}, nil
	}}
	authentication.authorizeCapability = func(_ context.Context, _ authn.Actor, capability authn.Capability) (authn.EffectivePolicy, error) {
		if capability != authn.CapabilityUploadAPI {
			t.Fatalf("AuthorizeCapability = %q", capability)
		}
		return authn.EffectivePolicy{}, nil
	}
	authentication.getUploadedV2 = func(_ context.Context, _ authn.Actor, id int64) (authn.ResourceV2, error) {
		return authn.ResourceV2{ID: id, FolderID: 12, Name: "note.txt", Title: "title, one", Description: "description, two", Kind: "file", State: "active", SizeBytes: 4, CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC()}, nil
	}
	uploads := &fakeIntake{upload: func(_ context.Context, value intake.Request) (intake.Result, error) {
		payload, err := io.ReadAll(value.Payload)
		if err != nil {
			return intake.Result{}, err
		}
		if string(payload) != "data" || value.OriginalFilename != "note.txt" || value.DeclaredMIME != "text/plain" || value.Metadata.FolderID != 12 || value.Metadata.Title != "title, one" || value.Metadata.Description != "description, two" || !equalInt64s(value.Metadata.TagIDs, []int64{3, 8}) {
			t.Fatalf("upload request = %#v payload=%q", value, payload)
		}
		return intake.Result{ResourceID: 17}, nil
	}}
	r := request(http.MethodPost, "/api/v1/uploads/files", bytes.NewReader(body.Bytes()))
	r.ContentLength = int64(body.Len())
	r.Header.Set("Content-Length", strconv.FormatInt(r.ContentLength, 10))
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("Authorization", "Bearer gfp_v2_secret")
	r.Header.Set("X-File-Size", "4")
	r.Header.Set("X-Folder-ID", "12")
	r.Header.Set("X-Resource-Title", "title, one")
	r.Header.Set("X-Resource-Description", "description, two")
	r.Header.Set("X-Tag-IDs", "3,8")
	options := validOptions(t, authentication, uploads)
	options.MaxUploadBytes = 1 << 20
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	response := serve(handler, r)
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), `"id":17`) {
		t.Fatalf("upload = %d %s", response.Code, response.Body.String())
	}
	if authentication.tokenCalls != 1 {
		t.Fatalf("v2 token calls = %d", authentication.tokenCalls)
	}
}

func TestP2PNGUploadCreatesBestEffortThumbnail(t *testing.T) {
	var pngPayload bytes.Buffer
	imageValue := image.NewNRGBA(image.Rect(0, 0, 512, 256))
	if err := png.Encode(&pngPayload, imageValue); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="file"; filename="image.png"`}, "Content-Type": {"image/png"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(pngPayload.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	authentication := p2SessionAuth()
	authentication.getUploadedV2 = func(_ context.Context, _ authn.Actor, id int64) (authn.ResourceV2, error) {
		return authn.ResourceV2{ID: id, FolderID: 1, Name: "image.png", Kind: "file", State: "active", SizeBytes: int64(pngPayload.Len()), CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC()}, nil
	}
	calls := 0
	uploads := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
		payload, err := io.ReadAll(request.Payload)
		if err != nil {
			return intake.Result{}, err
		}
		calls++
		if calls == 1 {
			if !bytes.Equal(payload, pngPayload.Bytes()) || request.Metadata.Derivative != nil {
				t.Fatalf("source upload = %#v", request)
			}
			return intake.Result{ResourceID: 17}, nil
		}
		if request.Metadata.Derivative == nil || request.Metadata.Derivative.ResourceID != 17 || request.Metadata.Derivative.Kind != "thumbnail" || request.Metadata.Derivative.GeneratorVersion != 1 || request.Metadata.Derivative.Width != 256 || request.Metadata.Derivative.Height != 128 || request.DeclaredMIME != "image/png" {
			t.Fatalf("derivative upload = %#v", request)
		}
		decoded, err := png.Decode(bytes.NewReader(payload))
		if err != nil || decoded.Bounds().Dx() != 256 || decoded.Bounds().Dy() != 128 {
			t.Fatalf("thumbnail = %v, %v", decoded.Bounds(), err)
		}
		return intake.Result{ResourceID: 17}, nil
	}}
	r := request(http.MethodPost, "/api/v1/uploads/files", bytes.NewReader(body.Bytes()))
	r.ContentLength = int64(body.Len())
	r.Header.Set("Content-Length", strconv.FormatInt(r.ContentLength, 10))
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	r.Header.Set("X-CSRF-Token", "csrf")
	browser(r)
	r.Header.Set("X-File-Size", strconv.Itoa(pngPayload.Len()))
	options := validOptions(t, authentication, uploads)
	options.MaxUploadBytes = 1 << 20
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	response := serve(handler, r)
	if response.Code != http.StatusCreated || calls != 2 {
		t.Fatalf("upload = %d %s calls=%d", response.Code, response.Body.String(), calls)
	}
}

func TestP2UploadRejectsMetadataBeforePayload(t *testing.T) {
	authentication := &fakeAuth{authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
		return authn.TokenV2Principal{}, nil
	}}
	for _, header := range []string{"X-File-Size", "X-Folder-ID", "X-Resource-Title", "X-Resource-Description", "X-Tag-IDs", "Publish"} {
		t.Run(header, func(t *testing.T) {
			body := &observingReader{data: []byte("payload")}
			r := request(http.MethodPost, "/api/v1/uploads/files", body)
			r.Header.Set("Authorization", "Bearer gfp_v2_secret")
			r.Header.Set("Content-Type", "multipart/form-data; boundary=bad")
			r.Header.Set("X-File-Size", "1")
			r.Header[header] = []string{"bad", "duplicate"}
			if header == "Publish" {
				r.Header.Set(header, "true")
			}
			response := serve(newHandler(t, authentication, &fakeIntake{}), r)
			assertErrorEnvelope(t, response, http.StatusBadRequest, "invalid_request", "request is not valid")
			if body.read {
				t.Fatal("metadata rejection read payload")
			}
		})
	}
}

func TestP2UploadEffectiveLimitRejectsBeforePayload(t *testing.T) {
	authentication := &fakeAuth{
		authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
			return authn.TokenV2Principal{}, nil
		},
		authorizeCapability: func(_ context.Context, _ authn.Actor, capability authn.Capability) (authn.EffectivePolicy, error) {
			if capability != authn.CapabilityUploadAPI {
				t.Fatalf("AuthorizeCapability = %q", capability)
			}
			return authn.EffectivePolicy{NumericLimits: authn.PolicyLimits{MaxFileSizeBytes: 3}}, nil
		},
	}
	body := &observingReader{data: []byte("must not be read")}
	r := request(http.MethodPost, "/api/v1/uploads/files", body)
	r.Header.Set("Authorization", "Bearer gfp_v2_secret")
	r.Header.Set("Content-Type", "multipart/form-data; boundary=unused")
	r.Header.Set("X-File-Size", "4")
	result := serve(newHandler(t, authentication, &fakeIntake{}), r)
	assertErrorEnvelope(t, result, http.StatusRequestEntityTooLarge, "invalid_request", "request is not valid")
	if body.read {
		t.Fatal("effective-size rejection read payload")
	}
}

func TestP2UploadMapsContractErrors(t *testing.T) {
	body, contentType := p2MultipartBody(t, []byte("data"))
	tests := []struct {
		name, code, message string
		err                 error
		status              int
		retryAfter          bool
	}{
		{name: "active content", err: intake.ErrActiveContent, status: http.StatusBadRequest, code: "invalid_request", message: "request is not valid"},
		{name: "type mismatch", err: intake.ErrTypeMismatch, status: http.StatusBadRequest, code: "invalid_request", message: "request is not valid"},
		{name: "parser limit", err: intake.ErrParserLimit, status: http.StatusBadRequest, code: "invalid_request", message: "request is not valid"},
		{name: "file too large", err: intake.ErrFileTooLarge, status: http.StatusRequestEntityTooLarge, code: "invalid_request", message: "request is not valid"},
		{name: "capacity", err: intake.ErrCapacity, status: http.StatusInsufficientStorage, code: "insufficient_storage", message: "storage capacity is insufficient"},
		{name: "concurrency", err: intake.ErrTooManyConcurrent, status: http.StatusTooManyRequests, code: "rate_limited", message: "request rate limit exceeded", retryAfter: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			authentication := &fakeAuth{
				authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
					return authn.TokenV2Principal{}, nil
				},
				authorizeCapability: func(context.Context, authn.Actor, authn.Capability) (authn.EffectivePolicy, error) {
					return authn.EffectivePolicy{}, nil
				},
			}
			uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
				return intake.Result{}, test.err
			}}
			r := request(http.MethodPost, "/api/v1/uploads/files", bytes.NewReader(body))
			r.ContentLength = int64(len(body))
			r.Header.Set("Content-Length", strconv.FormatInt(r.ContentLength, 10))
			r.Header.Set("Content-Type", contentType)
			r.Header.Set("Authorization", "Bearer gfp_v2_secret")
			r.Header.Set("X-File-Size", "4")
			result := serve(newHandler(t, authentication, uploads), r)
			assertErrorEnvelope(t, result, test.status, test.code, test.message)
			if test.retryAfter && result.Header().Get("Retry-After") != "1" {
				t.Fatalf("Retry-After = %q, want 1", result.Header().Get("Retry-After"))
			}
		})
	}
}

func TestCapacityErrorMappingsPreserveOtherContracts(t *testing.T) {
	for _, test := range []struct {
		name, path, code, message string
		status                    int
	}{
		{name: "P1", path: "/api/v1/resources", status: http.StatusForbidden, code: "quota_exceeded", message: "storage quota is exceeded"},
		{name: "legacy", path: "/intakes", status: http.StatusInsufficientStorage, code: "insufficient_storage", message: "storage capacity is insufficient"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := httptest.NewRecorder()
			writeMappedError(result, request(http.MethodPost, test.path, nil), intake.ErrCapacity, false)
			var response errorEnvelope
			if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if result.Code != test.status || response.Error.Code != test.code || response.Error.Message != test.message {
				t.Fatalf("capacity mapping = %d %#v, want %d %q %q", result.Code, response.Error, test.status, test.code, test.message)
			}
		})
	}
}

func TestP2UploadAuthenticationAndCommitUnknown(t *testing.T) {
	body, contentType := p2MultipartBody(t, []byte("data"))
	t.Run("authentication", func(t *testing.T) {
		authentication := &fakeAuth{authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
			return authn.TokenV2Principal{}, authn.ErrUnauthenticated
		}}
		r := request(http.MethodPost, "/api/v1/uploads/files", bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer gfp_v2_invalid")
		result := serve(newHandler(t, authentication, &fakeIntake{}), r)
		assertErrorEnvelope(t, result, http.StatusUnauthorized, "unauthenticated", "authentication failed")
		if values := result.Header().Values("WWW-Authenticate"); len(values) != 1 || values[0] != "Bearer" {
			t.Fatalf("WWW-Authenticate = %q", values)
		}
	})

	t.Run("commit unknown", func(t *testing.T) {
		authentication := &fakeAuth{
			authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
				return authn.TokenV2Principal{}, nil
			},
			authorizeCapability: func(context.Context, authn.Actor, authn.Capability) (authn.EffectivePolicy, error) {
				return authn.EffectivePolicy{}, nil
			},
		}
		unknown := &intake.CommitUnknownError{Result: intake.Result{ResourceID: 19}, Cause: errors.New("uncertain commit")}
		uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
			return intake.Result{ResourceID: 17}, unknown
		}}
		r := request(http.MethodPost, "/api/v1/uploads/files", bytes.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Length", strconv.FormatInt(r.ContentLength, 10))
		r.Header.Set("Content-Type", contentType)
		r.Header.Set("Authorization", "Bearer gfp_v2_secret")
		r.Header.Set("X-File-Size", "4")
		result := serve(newHandler(t, authentication, uploads), r)
		if result.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d body=%s", result.Code, result.Body.String())
		}
		var response struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
			ResourceID int64 `json:"resource_id"`
		}
		if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || response.Error.Code != "commit_unknown" || response.ResourceID != 19 {
			t.Fatalf("commit unknown = %#v, %v", response, err)
		}
	})

	for _, test := range []struct {
		name          string
		projection    authn.ResourceV2
		projectionErr error
	}{
		{name: "projection unauthenticated", projectionErr: authn.ErrUnauthenticated},
		{name: "projection not found", projectionErr: authn.ErrNotFound},
		{name: "projection internal", projectionErr: authn.ErrInternal},
		{name: "output conversion", projection: authn.ResourceV2{Tags: []authn.Tag{{ID: 3}, {ID: 3}}}},
	} {
		t.Run(test.name+" after commit", func(t *testing.T) {
			const resourceID = int64(23)
			authentication := &fakeAuth{
				authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
					return authn.TokenV2Principal{}, nil
				},
				authorizeCapability: func(context.Context, authn.Actor, authn.Capability) (authn.EffectivePolicy, error) {
					return authn.EffectivePolicy{}, nil
				},
				getUploadedV2: func(_ context.Context, _ authn.Actor, id int64) (authn.ResourceV2, error) {
					if id != resourceID {
						t.Fatalf("GetUploadedResourceV2 id = %d, want %d", id, resourceID)
					}
					return test.projection, test.projectionErr
				},
			}
			uploads := &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
				return intake.Result{ResourceID: resourceID}, nil
			}}
			r := request(http.MethodPost, "/api/v1/uploads/files", bytes.NewReader(body))
			r.ContentLength = int64(len(body))
			r.Header.Set("Content-Length", strconv.FormatInt(r.ContentLength, 10))
			r.Header.Set("Content-Type", contentType)
			r.Header.Set("Authorization", "Bearer gfp_v2_secret")
			r.Header.Set("X-File-Size", "4")
			result := serve(newHandler(t, authentication, uploads), r)
			assertP2CommitUnknown(t, result, resourceID)
		})
	}
}

func assertP2CommitUnknown(t *testing.T, result *httptest.ResponseRecorder, resourceID int64) {
	t.Helper()
	if result.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d body=%s", result.Code, result.Body.String())
	}
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
		ResourceID int64 `json:"resource_id"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || response.Error.Code != "commit_unknown" || response.ResourceID != resourceID {
		t.Fatalf("commit unknown = %#v, %v", response, err)
	}
}

func TestP2RequestLengthFraming(t *testing.T) {
	for _, test := range []struct {
		name             string
		contentLength    int64
		contentHeaders   []string
		transferEncoding []string
		transferHeaders  []string
		want             int64
		wantErr          error
	}{
		{name: "known without raw header", contentLength: 4, want: 4},
		{name: "known canonical", contentLength: 4, contentHeaders: []string{"4"}, want: 4},
		{name: "unknown HTTP2", contentLength: -1, want: -1},
		{name: "chunked", contentLength: -1, transferEncoding: []string{"chunked"}, want: -1},
		{name: "chunked header", contentLength: -1, transferEncoding: []string{"chunked"}, transferHeaders: []string{"chunked"}, want: -1},
		{name: "chunked with length", contentLength: 4, contentHeaders: []string{"4"}, transferEncoding: []string{"chunked"}, wantErr: errInvalidRequest},
		{name: "header without parsed transfer", contentLength: -1, transferHeaders: []string{"chunked"}, wantErr: errInvalidRequest},
		{name: "duplicate length", contentLength: 4, contentHeaders: []string{"4", "4"}, wantErr: errInvalidRequest},
		{name: "noncanonical length", contentLength: 4, contentHeaders: []string{"04"}, wantErr: errInvalidRequest},
		{name: "oversized", contentLength: 5, wantErr: intake.ErrFileTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := &http.Request{Header: make(http.Header), ContentLength: test.contentLength, TransferEncoding: test.transferEncoding}
			if test.contentHeaders != nil {
				r.Header["Content-Length"] = test.contentHeaders
			}
			if test.transferHeaders != nil {
				r.Header["Transfer-Encoding"] = test.transferHeaders
			}
			got, err := p2RequestLength(r, 4)
			if !errors.Is(err, test.wantErr) || test.wantErr == nil && got != test.want {
				t.Fatalf("p2RequestLength() = %d, %v; want %d, %v", got, err, test.want, test.wantErr)
			}
		})
	}
}

func p2MultipartBody(t *testing.T, payload []byte) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="file"; filename="note.txt"`},
		"Content-Type":        {"text/plain"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), writer.FormDataContentType()
}

func equalInt64s(left, right []int64) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
