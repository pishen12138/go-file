package secureapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
)

func TestP7RouteInventoryIsExact(t *testing.T) {
	for _, route := range routeInventory {
		if route.path == "/api/v1/uploads/images" {
			if route.method != http.MethodPost {
				t.Fatalf("image upload method = %s, want POST", route.method)
			}
			return
		}
	}
	t.Fatal("image upload route is missing")
}

func TestP7ImageUploadIsValidatedPrivateAndImageScoped(t *testing.T) {
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewNRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	body, contentType := p7MultipartBody(t, "image.png", "image/png", source.Bytes())
	authentication := &fakeAuth{
		authTokenV2: func(_ context.Context, raw string, _ authn.AuditMetadata, scopes ...authn.TokenScope) (authn.TokenV2Principal, error) {
			if raw != "gfp_v2_image" || len(scopes) != 1 || scopes[0] != authn.TokenScopeUploadImage {
				t.Fatalf("AuthenticateTokenV2 = %q %v", raw, scopes)
			}
			return authn.TokenV2Principal{}, nil
		},
		authorizeCapability: func(_ context.Context, _ authn.Actor, capability authn.Capability) (authn.EffectivePolicy, error) {
			if capability != authn.CapabilityUploadAPI {
				t.Fatalf("AuthorizeCapability = %q", capability)
			}
			return authn.EffectivePolicy{}, nil
		},
		getUploadedImageV2: func(_ context.Context, _ authn.Actor, id int64) (authn.ResourceV2, error) {
			return authn.ResourceV2{ID: id, FolderID: 1, Name: "image.png", Kind: "file", State: "active", SizeBytes: int64(source.Len()), CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC()}, nil
		},
	}
	calls := 0
	uploads := &fakeIntake{upload: func(ctx context.Context, request intake.Request) (intake.Result, error) {
		payload, err := io.ReadAll(request.Payload)
		if err != nil {
			return intake.Result{}, err
		}
		calls++
		if calls == 1 {
			if request.Metadata.Image == nil || request.Metadata.Image.DetectedMIME != "image/png" || request.Metadata.Image.Publish || request.Validate == nil || !bytes.Equal(payload, source.Bytes()) {
				t.Fatalf("source upload = %#v payload=%d", request, len(payload))
			}
			if err := request.Validate(ctx, payload); err != nil {
				return intake.Result{}, err
			}
			return intake.Result{ResourceID: 17}, nil
		}
		if request.Metadata.Derivative == nil || request.Metadata.Derivative.ResourceID != 17 || request.DeclaredMIME != "image/png" {
			t.Fatalf("derivative upload = %#v", request)
		}
		return intake.Result{ResourceID: 17}, nil
	}}
	r := request(http.MethodPost, "/api/v1/uploads/images", bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	r.Header.Set("Content-Length", strconv.Itoa(len(body)))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("Authorization", "Bearer gfp_v2_image")
	r.Header.Set("X-File-Size", strconv.Itoa(source.Len()))
	response := serve(newHandler(t, authentication, uploads), r)
	if response.Code != http.StatusCreated || calls != 2 || !strings.Contains(response.Body.String(), `"id":17`) || !strings.Contains(response.Body.String(), `"public_id":null`) || !strings.Contains(response.Body.String(), `"url":null`) || strings.Contains(response.Body.String(), "publication") {
		t.Fatalf("image upload = %d calls=%d body=%s", response.Code, calls, response.Body.String())
	}
}

func TestP7SessionImageUploadRequiresBrowserBoundary(t *testing.T) {
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	body, contentType := p7MultipartBody(t, "image.png", "image/png", source.Bytes())
	authentication := p2SessionAuth()
	authentication.getUploadedImageV2 = func(_ context.Context, _ authn.Actor, id int64) (authn.ResourceV2, error) {
		return authn.ResourceV2{ID: id, FolderID: 1, Name: "image.png", Kind: "file", State: "active", SizeBytes: int64(source.Len()), CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC()}, nil
	}
	uploads := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
		return intake.Result{ResourceID: 29}, nil
	}}
	r := request(http.MethodPost, "/api/v1/uploads/images/session", bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	r.Header.Set("Content-Length", strconv.Itoa(len(body)))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	r.Header.Set("X-CSRF-Token", "csrf")
	r.Header.Set("X-File-Size", strconv.Itoa(source.Len()))
	r.Header.Set("X-Folder-ID", "1")
	browser(r)
	response := serve(newHandler(t, authentication, uploads), r)
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), `"id":29`) || !strings.Contains(response.Body.String(), `"public_id":null`) {
		t.Fatalf("session image upload = %d %s", response.Code, response.Body.String())
	}

	bearer := p7Request(body, contentType, int64(source.Len()))
	bearer.URL.Path = "/api/v1/uploads/images/session"
	response = serve(newHandler(t, authentication, uploads), bearer)
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), `"code":"unauthenticated"`) {
		t.Fatalf("session bearer rejection = %d %s", response.Code, response.Body.String())
	}
}

func TestP7ImageUploadRejectsSpoofAndPreservesCommitUnknown(t *testing.T) {
	invalidImage := []byte{0, 1, 2, 3}
	pngBody, contentType := p7MultipartBody(t, "image.png", "image/png", invalidImage)
	authentication := &fakeAuth{
		authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
			return authn.TokenV2Principal{}, nil
		},
		authorizeCapability: func(context.Context, authn.Actor, authn.Capability) (authn.EffectivePolicy, error) {
			return authn.EffectivePolicy{}, nil
		},
	}
	uploads := &fakeIntake{upload: func(ctx context.Context, request intake.Request) (intake.Result, error) {
		return intake.Result{}, errors.New("invalid test state")
	}}
	r := p7Request(pngBody, contentType, int64(len(invalidImage)))
	response := serve(newHandler(t, authentication, uploads), r)
	assertErrorEnvelope(t, response, http.StatusUnsupportedMediaType, "unsupported_media_type", "content type is not supported")

	var valid bytes.Buffer
	if err := png.Encode(&valid, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	body, validType := p7MultipartBody(t, "image.png", "image/png", valid.Bytes())
	uploads.upload = func(ctx context.Context, request intake.Request) (intake.Result, error) {
		result := intake.Result{ResourceID: 19}
		return result, &intake.CommitUnknownError{Result: result, Cause: errors.New("uncertain")}
	}
	response = serve(newHandler(t, authentication, uploads), p7Request(body, validType, int64(valid.Len())))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), `"code":"commit_unknown"`) || !strings.Contains(response.Body.String(), `"resource_id":19`) {
		t.Fatalf("commit unknown = %d %s", response.Code, response.Body.String())
	}
}

func TestP7UploadErrorMappings(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, code, message string
		err                 error
		status              int
	}{
		{name: "file too large", err: intake.ErrFileTooLarge, status: http.StatusRequestEntityTooLarge, code: "invalid_request", message: "request is not valid"},
		{name: "capacity", err: intake.ErrCapacity, status: http.StatusInsufficientStorage, code: "insufficient_storage", message: "storage capacity is insufficient"},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, contentType := p7MultipartBody(t, "image.png", "image/png", encoded.Bytes())
			result := serve(newHandler(t, &fakeAuth{
				authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
					return authn.TokenV2Principal{}, nil
				},
				authorizeCapability: func(context.Context, authn.Actor, authn.Capability) (authn.EffectivePolicy, error) {
					return authn.EffectivePolicy{}, nil
				},
			}, &fakeIntake{upload: func(context.Context, intake.Request) (intake.Result, error) {
				return intake.Result{}, test.err
			}}), p7Request(body, contentType, int64(encoded.Len())))
			assertErrorEnvelope(t, result, test.status, test.code, test.message)
		})
	}
}

func TestP7RejectsMismatchedMIMEAndInvalidPublishQuery(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, filename, mime, query string
		status                      int
	}{
		{name: "filename disagrees", filename: "image.jpg", mime: "image/png", status: http.StatusUnsupportedMediaType},
		{name: "part disagrees", filename: "image.jpg", mime: "image/jpeg", status: http.StatusUnsupportedMediaType},
		{name: "publish false", filename: "image.png", mime: "image/png", query: "?publish=false", status: http.StatusBadRequest},
		{name: "unknown query", filename: "image.png", mime: "image/png", query: "?other=true", status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, contentType := p7MultipartBody(t, test.filename, test.mime, encoded.Bytes())
			calls := 0
			result := serve(newHandler(t, &fakeAuth{
				authTokenV2: func(context.Context, string, authn.AuditMetadata, ...authn.TokenScope) (authn.TokenV2Principal, error) {
					calls++
					return authn.TokenV2Principal{}, nil
				},
				authorizeCapability: func(context.Context, authn.Actor, authn.Capability) (authn.EffectivePolicy, error) {
					return authn.EffectivePolicy{}, nil
				},
			}, &fakeIntake{upload: func(ctx context.Context, request intake.Request) (intake.Result, error) {
				calls++
				payload, err := io.ReadAll(request.Payload)
				if err != nil {
					return intake.Result{}, err
				}
				return intake.Result{}, request.Validate(ctx, payload)
			}}), func() *http.Request {
				r := p7Request(body, contentType, int64(encoded.Len()))
				r.URL.RawQuery = strings.TrimPrefix(test.query, "?")
				return r
			}())
			if result.Code != test.status || test.query != "" && calls != 0 {
				t.Fatalf("status/calls = %d/%d body=%s", result.Code, calls, result.Body.String())
			}
		})
	}
}

func TestP7PublishUsesAtomicIntentAndVerifiedAuthority(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	body, contentType := p7MultipartBody(t, "image name.png", "application/octet-stream", encoded.Bytes())
	const publicID = "abcdefghijklmnopqrstuvwxyz0123456789_-ABCDE"
	authentication := &fakeAuth{
		authTokenV2: func(_ context.Context, _ string, _ authn.AuditMetadata, scopes ...authn.TokenScope) (authn.TokenV2Principal, error) {
			if len(scopes) != 2 || scopes[0] != authn.TokenScopeUploadImage || scopes[1] != authn.TokenScopePublishPublic {
				t.Fatalf("AuthenticateTokenV2 scopes = %v", scopes)
			}
			return authn.TokenV2Principal{}, nil
		},
		authorizeCapability: func(context.Context, authn.Actor, authn.Capability) (authn.EffectivePolicy, error) {
			return authn.EffectivePolicy{}, nil
		},
		getUploadedImageV2: func(_ context.Context, _ authn.Actor, id int64) (authn.ResourceV2, error) {
			return authn.ResourceV2{ID: id, FolderID: 1, Name: "image name.png", Kind: "file", State: "active", SizeBytes: int64(encoded.Len()), CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC()}, nil
		},
		getUploadedImagePublish: func(_ context.Context, _ authn.Actor, id int64) (authn.ResourcePublication, error) {
			return authn.ResourcePublication{ResourceID: id, Publication: &authn.PublicationManagement{PublicID: publicID, State: authn.PublicationStateActive}}, nil
		},
	}
	uploads := &fakeIntake{upload: func(_ context.Context, request intake.Request) (intake.Result, error) {
		if request.Metadata.Derivative != nil {
			return intake.Result{ResourceID: request.Metadata.Derivative.ResourceID}, nil
		}
		if request.Metadata.Image == nil || !request.Metadata.Image.Publish || request.Metadata.Image.DetectedMIME != "image/png" || request.DeclaredMIME != "image/png" || *request.ExpectedSize != int64(encoded.Len()) {
			t.Fatalf("publish upload = %#v", request)
		}
		return intake.Result{ResourceID: 23}, nil
	}}
	r := p7Request(body, contentType, -1)
	r.URL.RawQuery = "publish=true"
	r.Header.Del("X-File-Size")
	r.Header.Set("Forwarded", "host=evil.example;proto=http")
	response := serve(newHandler(t, authentication, uploads), r)
	if response.Code != http.StatusCreated || !strings.Contains(response.Body.String(), `"public_id":"`+publicID+`"`) || !strings.Contains(response.Body.String(), `"url":"https://app.example/u/`+publicID+`/image%20name.png"`) || strings.Contains(response.Body.String(), "evil.example") {
		t.Fatalf("published image = %d %s", response.Code, response.Body.String())
	}
}

func p7MultipartBody(t *testing.T, filename, contentType string, payload []byte) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := textproto.MIMEHeader{"Content-Disposition": {`form-data; name="file"; filename="` + filename + `"`}}
	if contentType != "" {
		header["Content-Type"] = []string{contentType}
	}
	part, err := writer.CreatePart(header)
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

func p7Request(body []byte, contentType string, size int64) *http.Request {
	r := request(http.MethodPost, "/api/v1/uploads/images", bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	r.Header.Set("Content-Length", strconv.Itoa(len(body)))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("Authorization", "Bearer gfp_v2_image")
	r.Header.Set("X-File-Size", strconv.FormatInt(size, 10))
	return r
}
