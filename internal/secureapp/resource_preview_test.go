package secureapp

import (
	"context"
	"mime"
	"net/http"
	"strings"
	"testing"

	"go-file/internal/authn"
	"go-file/internal/intake"
)

func TestPrivatePreviewHTTPContract(t *testing.T) {
	descriptor := authn.ResourceDownloadDescriptor{Resource: authn.Resource{ID: 7, OwnerID: 4, OriginalFilename: "image.png", Size: 4}, InlineMIME: "image/png", BlobID: 7, TrafficAttemptID: strings.Repeat("T", 43)}
	authentication := p2SessionAuth()
	authentication.getResource = func(context.Context, authn.Actor, int64) (authn.Resource, error) { return descriptor.Resource, nil }
	authentication.admitResourceDownload = func(context.Context, authn.Actor, int64) (authn.ResourceDownloadDescriptor, error) {
		return descriptor, nil
	}
	commits, releases, opens := 0, 0, 0
	authentication.commitResourceDownload = func(context.Context, authn.Actor, authn.ResourceDownloadDescriptor) error { commits++; return nil }
	authentication.releaseTrafficDownload = func(context.Context, string) error { releases++; return nil }
	authentication.settleTrafficDownload = func(_ context.Context, _ string, outcome string, count int64) error {
		if outcome != authn.ShareV2TransferCompleted || count != 4 {
			t.Fatalf("settlement: %s %d", outcome, count)
		}
		return nil
	}
	service := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		opens++
		return newStaticBlob([]byte("data")), nil
	}}
	handler := newHandler(t, authentication, service)
	result := serve(handler, p2Request(http.MethodGet, "/api/v1/resources/7/preview", ""))
	kind, params, err := mime.ParseMediaType(result.Header().Get("Content-Disposition"))
	if result.Code != 200 || result.Body.String() != "data" || result.Header().Get("Content-Type") != "image/png" || result.Header().Get("Cache-Control") != "no-store" || kind != "inline" || params["filename"] != "image.png" || err != nil || commits != 1 {
		t.Fatalf("preview response: %d %v %s", result.Code, result.Header(), result.Body.String())
	}
	for _, name := range []string{"ETag", "Accept-Ranges", "Access-Control-Allow-Origin"} {
		if result.Header().Get(name) != "" {
			t.Fatal(name)
		}
	}
	for _, contentType := range []string{"image/jpeg", "image/gif", "image/webp"} {
		descriptor.InlineMIME = contentType
		got := serve(handler, p2Request(http.MethodGet, "/api/v1/resources/7/preview", ""))
		if got.Code != http.StatusOK || got.Header().Get("Content-Type") != contentType || got.Body.String() != "data" {
			t.Fatalf("%s streaming response: %d %v %s", contentType, got.Code, got.Header(), got.Body.String())
		}
	}
	for _, test := range []struct {
		path, body, bearer, cookie, rangeValue string
		status                                 int
	}{
		{path: "/api/v1/resources/7/preview", status: 401},
		{path: "/api/v1/resources/7/preview", bearer: "Bearer token", status: 401},
		{path: "/api/v1/resources/7/preview", bearer: "Bearer token", cookie: "session", status: 401},
		{path: "/api/v1/resources/07/preview", cookie: "session", status: 400},
		{path: "/api/v1/resources/7/preview?x=1", cookie: "session", status: 400},
		{path: "/api/v1/resources/7/preview", cookie: "session", body: "x", status: 400},
		{path: "/api/v1/resources/7/preview", cookie: "session", rangeValue: "bytes=0-1", status: 400},
	} {
		r := request(http.MethodGet, test.path, strings.NewReader(test.body))
		if test.cookie != "" {
			r.Header.Set("Cookie", authn.SessionCookieName+"="+test.cookie)
		}
		if test.bearer != "" {
			r.Header.Set("Authorization", test.bearer)
		}
		if test.rangeValue != "" {
			r.Header.Set("Range", test.rangeValue)
		}
		if got := serve(handler, r); got.Code != test.status {
			t.Fatalf("%+v: %d %s", test, got.Code, got.Body.String())
		}
	}
	descriptor.InlineMIME = "image/svg+xml"
	if got := serve(handler, p2Request(http.MethodGet, "/api/v1/resources/7/preview", "")); got.Code != 404 || releases != 1 || opens != 4 {
		t.Fatalf("unsupported preview: %d release=%d open=%d", got.Code, releases, opens)
	}
}
