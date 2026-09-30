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

const p4Token = "gfs_v2_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func p4SessionAuth() *fakeAuth {
	return &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{UserID: 7, Username: "owner", Role: authn.RoleUser}, nil
	}}
}

func p4ManagementRequest(method, path, body string) *http.Request {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	r := request(method, path, reader)
	r.Header.Set("Cookie", authn.SessionCookieName+"=session")
	if method == http.MethodPost || method == http.MethodDelete {
		r.Header.Set("X-CSRF-Token", "csrf")
		browser(r)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func assertP4PrivateHeaders(t *testing.T, responseHeader http.Header) {
	t.Helper()
	want := map[string]string{
		"Cache-Control":          "no-store",
		"Referrer-Policy":        "no-referrer",
		"X-Content-Type-Options": "nosniff",
		"X-Robots-Tag":           "noindex, nofollow",
	}
	for name, value := range want {
		if got := responseHeader.Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
}

func TestP4RouteInventoryIsExact(t *testing.T) {
	want := []string{
		"DELETE /api/v1/shares/:shareID",
		"GET /api/v1/shares",
		"GET /s/:shareToken",
		"GET /s/:shareToken/download",
		"GET /s/:shareToken/entries",
		"GET /s/:shareToken/files/:resourceID/download",
		"GET /s/:shareToken/files/:resourceID/thumbnail",
		"GET /s/:shareToken/metadata",
		"GET /s/:shareToken/thumbnail",
		"HEAD /s/:shareToken/download",
		"HEAD /s/:shareToken/files/:resourceID/download",
		"POST /api/v1/shares",
	}
	got := make([]string, 0, len(want))
	for _, route := range routeInventory {
		if strings.HasPrefix(route.path, "/api/v1/shares") || strings.HasPrefix(route.path, "/s/") {
			got = append(got, route.method+" "+route.path)
		}
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("P4 implemented route inventory = %v, want %v", got, want)
	}
}

func TestP4AnonymousPageMetadataAndEntries(t *testing.T) {
	now := time.Date(2026, time.September, 6, 12, 0, 0, 0, time.UTC)
	pageCalls, metadataCalls, entriesCalls := 0, 0, 0
	authentication := &fakeAuth{
		resolveShareV2Page: func(_ context.Context, token string) error {
			pageCalls++
			if token != p4Token {
				t.Fatalf("page token = %q", token)
			}
			return nil
		},
		getShareV2Metadata: func(_ context.Context, token string) (authn.ShareV2Metadata, error) {
			metadataCalls++
			name, kind, download := "report.txt", "file", "/s/"+p4Token+"/download"
			size := int64(12)
			return authn.ShareV2Metadata{TargetType: authn.ShareV2TargetResource, TargetID: 8, Name: &name, SharerDisplayName: "owner", CreatedAt: now, ExpiresAt: now.Add(time.Hour), SizeBytes: &size, Type: &kind, DownloadURL: &download}, nil
		},
		listShareV2Entries: func(_ context.Context, token string, query authn.ShareV2EntriesQuery) (authn.ShareV2EntriesPage, error) {
			entriesCalls++
			if token != p4Token || !query.HasFolderID || query.FolderID != 9 || query.Cursor != "cursor.value" || query.Limit != 25 {
				t.Fatalf("entries token=%q query=%#v", token, query)
			}
			return authn.ShareV2EntriesPage{
				CurrentFolder: authn.ShareV2FolderEntry{FolderID: 9},
				Files:         []authn.ShareV2FileEntry{{ResourceID: 11, Name: "item.txt", Type: "file", DownloadURL: "/s/" + p4Token + "/files/11/download"}},
			}, nil
		},
	}
	handler := newHandler(t, authentication, &fakeIntake{})

	page := request(http.MethodGet, "/s/"+p4Token, nil)
	page.Header.Set("Authorization", "Bearer ignored")
	page.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "ignored"})
	pageResult := serve(handler, page)
	if pageResult.Code != http.StatusOK || pageCalls != 1 || authentication.sessionCalls != 0 || authentication.tokenCalls != 0 {
		t.Fatalf("page status=%d page_calls=%d session=%d token=%d body=%s", pageResult.Code, pageCalls, authentication.sessionCalls, authentication.tokenCalls, pageResult.Body.String())
	}
	assertP4PrivateHeaders(t, pageResult.Header())
	if got := pageResult.Header().Get("Content-Security-Policy"); got != p4PageCSP {
		t.Fatalf("page CSP = %q", got)
	}

	metadataResult := serve(handler, request(http.MethodGet, "/s/"+p4Token+"/metadata", nil))
	if metadataResult.Code != http.StatusOK || metadataCalls != 1 || pageCalls != 1 {
		t.Fatalf("metadata status=%d calls=%d page_calls=%d body=%s", metadataResult.Code, metadataCalls, pageCalls, metadataResult.Body.String())
	}
	var metadataResponse struct {
		Share authn.ShareV2Metadata `json:"share"`
	}
	if err := json.Unmarshal(metadataResult.Body.Bytes(), &metadataResponse); err != nil {
		t.Fatal(err)
	}
	if metadataResponse.Share.DownloadURL == nil || *metadataResponse.Share.DownloadURL != "https://app.example/s/"+p4Token+"/download" {
		t.Fatalf("metadata download URL = %#v", metadataResponse.Share.DownloadURL)
	}
	assertP4PrivateHeaders(t, metadataResult.Header())

	entriesResult := serve(handler, request(http.MethodGet, "/s/"+p4Token+"/entries?folder_id=9&cursor=cursor.value&limit=25", nil))
	if entriesResult.Code != http.StatusOK || entriesCalls != 1 || pageCalls != 1 {
		t.Fatalf("entries status=%d calls=%d page_calls=%d body=%s", entriesResult.Code, entriesCalls, pageCalls, entriesResult.Body.String())
	}
	var entriesResponse authn.ShareV2EntriesPage
	if err := json.Unmarshal(entriesResult.Body.Bytes(), &entriesResponse); err != nil {
		t.Fatal(err)
	}
	if len(entriesResponse.Files) != 1 || entriesResponse.Files[0].DownloadURL != "https://app.example/s/"+p4Token+"/files/11/download" {
		t.Fatalf("entries response = %#v", entriesResponse)
	}
	assertP4PrivateHeaders(t, entriesResult.Header())
}

func TestP4AnonymousValidationAndErrorHiding(t *testing.T) {
	calls := 0
	authentication := &fakeAuth{listShareV2Entries: func(context.Context, string, authn.ShareV2EntriesQuery) (authn.ShareV2EntriesPage, error) {
		calls++
		return authn.ShareV2EntriesPage{}, nil
	}}
	handler := newHandler(t, authentication, &fakeIntake{})

	for _, path := range []string{
		"/s/gfs_v2_short/metadata",
		"/s/gfs_v1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA/entries",
	} {
		result := serve(handler, request(http.MethodGet, path, nil))
		assertErrorEnvelope(t, result, http.StatusNotFound, "not_found", "resource was not found")
		assertP4PrivateHeaders(t, result.Header())
	}
	for _, query := range []string{"folder_id=01", "limit=101", "cursor=", "limit=1&limit=2", "unknown=1"} {
		result := serve(handler, request(http.MethodGet, "/s/"+p4Token+"/entries?"+query, nil))
		assertErrorEnvelope(t, result, http.StatusBadRequest, "invalid_request", "request is not valid")
		assertP4PrivateHeaders(t, result.Header())
	}
	if calls != 0 {
		t.Fatalf("invalid anonymous requests reached authn %d times", calls)
	}

	authentication.getShareV2Metadata = func(context.Context, string) (authn.ShareV2Metadata, error) {
		return authn.ShareV2Metadata{}, authn.ErrAuditIntegrity
	}
	integrity := serve(handler, request(http.MethodGet, "/s/"+p4Token+"/metadata", nil))
	assertErrorEnvelope(t, integrity, http.StatusInternalServerError, "internal_error", "request could not be completed")
	assertP4PrivateHeaders(t, integrity.Header())
}

func TestP4AnonymousRateLimitUsesV1ErrorContract(t *testing.T) {
	authentication := &fakeAuth{getShareV2Metadata: func(context.Context, string) (authn.ShareV2Metadata, error) {
		return authn.ShareV2Metadata{}, authn.ErrNotFound
	}}
	handler := newHandler(t, authentication, &fakeIntake{})
	for index := 0; index < requestRateLimit; index++ {
		result := serve(handler, request(http.MethodGet, "/s/"+p4Token+"/metadata", nil))
		if result.Code != http.StatusNotFound {
			t.Fatalf("anonymous request %d status = %d", index+1, result.Code)
		}
	}
	limited := serve(handler, request(http.MethodGet, "/s/"+p4Token+"/metadata", nil))
	assertErrorEnvelope(t, limited, http.StatusTooManyRequests, "rate_limited", "request rate limit exceeded")
	assertP4PrivateHeaders(t, limited.Header())
}

func TestP4ManagementRoutesDelegateAndConcealObjects(t *testing.T) {
	now := time.Date(2026, time.September, 6, 12, 0, 0, 0, time.UTC)
	authentication := p4SessionAuth()
	authentication.listSharesV2 = func(_ context.Context, _ authn.Actor, page authn.PageRequest) (authn.ShareV2Page, error) {
		if page.BeforeID != 20 || page.Limit != 5 {
			t.Fatalf("list page = %#v", page)
		}
		return authn.ShareV2Page{Shares: []authn.ShareV2Management{{ID: 12, TargetType: authn.ShareV2TargetResource, TargetID: 8, Status: authn.ShareV2StatusActive, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}}}, nil
	}
	authentication.createShareV2 = func(_ context.Context, _ authn.Actor, request authn.CreateShareV2Request) (authn.ShareV2Credentials, error) {
		if request.TargetType != authn.ShareV2TargetResource || request.TargetID != 8 || request.MaxDownloads == nil || *request.MaxDownloads != 10 || request.Audit.Source != authn.SourceWeb || request.Audit.RequestID == "" {
			t.Fatalf("create request = %#v", request)
		}
		return authn.ShareV2Credentials{Token: p4Token, Metadata: authn.ShareV2Management{ID: 12, TargetType: authn.ShareV2TargetResource, TargetID: 8, Status: authn.ShareV2StatusActive, CreatedAt: now, ExpiresAt: request.ExpiresAt}}, nil
	}
	authentication.revokeShareV2 = func(_ context.Context, _ authn.Actor, request authn.RevokeShareV2Request) (int64, error) {
		if request.ShareID != 12 || request.Audit.Source != authn.SourceWeb || request.Audit.RequestID == "" {
			t.Fatalf("revoke request = %#v", request)
		}
		return request.ShareID, nil
	}
	handler := newHandler(t, authentication, &fakeIntake{})

	list := serve(handler, p4ManagementRequest(http.MethodGet, "/api/v1/shares?before_id=20&limit=5", ""))
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"id":12`) || strings.Contains(list.Body.String(), p4Token) {
		t.Fatalf("list = %d %s", list.Code, list.Body.String())
	}

	createBody := `{"target_type":"resource","target_id":8,"expires_at":"2026-09-07T12:00:00Z","max_downloads":10}`
	created := serve(handler, p4ManagementRequest(http.MethodPost, "/api/v1/shares", createBody))
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"detail_url":"https://app.example/s/`+p4Token+`"`) || !strings.Contains(created.Body.String(), `"download_url":"https://app.example/s/`+p4Token+`/download"`) {
		t.Fatalf("create = %d %s", created.Code, created.Body.String())
	}

	revoked := serve(handler, p4ManagementRequest(http.MethodDelete, "/api/v1/shares/12", ""))
	if revoked.Code != http.StatusOK || revoked.Body.String() != "{\"revoked_share_id\":12}\n" {
		t.Fatalf("revoke = %d %s", revoked.Code, revoked.Body.String())
	}

	authentication.revokeShareV2 = func(context.Context, authn.Actor, authn.RevokeShareV2Request) (int64, error) {
		return 0, authn.ErrNotFound
	}
	concealed := serve(handler, p4ManagementRequest(http.MethodDelete, "/api/v1/shares/12", ""))
	assertErrorEnvelope(t, concealed, http.StatusNotFound, "not_found", "resource was not found")
}

func TestP4ManagementRejectsBearerAndInvalidCreation(t *testing.T) {
	handler := newHandler(t, p4SessionAuth(), &fakeIntake{})
	bearer := request(http.MethodGet, "/api/v1/shares", nil)
	bearer.Header.Set("Authorization", "Bearer gfp_v2_invalid")
	assertErrorEnvelope(t, serve(handler, bearer), http.StatusUnauthorized, "unauthenticated", "authentication failed")

	for _, body := range []string{
		`{"target_type":"resource","target_id":8,"expires_at":"2026-09-07T12:00:00+00:00","max_downloads":10}`,
		`{"target_type":"resource","target_id":8,"expires_at":"2026-09-07T12:00:00Z"}`,
		`{"target_type":"resource","target_id":8,"expires_at":"2026-09-07T12:00:00Z","max_downloads":0}`,
		`{"target_type":"resource","target_id":8,"expires_at":"2026-09-07T12:00:00Z","max_downloads":10,"extra":true}`,
	} {
		assertErrorEnvelope(t, serve(handler, p4ManagementRequest(http.MethodPost, "/api/v1/shares", body)), http.StatusBadRequest, "invalid_request", "request is not valid")
	}

	authentication := p4SessionAuth()
	authentication.createShareV2 = func(context.Context, authn.Actor, authn.CreateShareV2Request) (authn.ShareV2Credentials, error) {
		return authn.ShareV2Credentials{}, authn.ErrPermissionDenied
	}
	permissionHandler := newHandler(t, authentication, &fakeIntake{})
	valid := `{"target_type":"resource","target_id":8,"expires_at":"2026-09-07T12:00:00Z","max_downloads":10}`
	assertErrorEnvelope(t, serve(permissionHandler, p4ManagementRequest(http.MethodPost, "/api/v1/shares", valid)), http.StatusForbidden, "permission_denied", "permission was denied")
}

func TestP4AnonymousNotFoundDoesNotBecomeIntegrityFailure(t *testing.T) {
	authentication := &fakeAuth{getShareV2Metadata: func(context.Context, string) (authn.ShareV2Metadata, error) {
		return authn.ShareV2Metadata{}, errors.Join(authn.ErrNotFound, errors.New("hidden detail"))
	}}
	result := serve(newHandler(t, authentication, &fakeIntake{}), request(http.MethodGet, "/s/"+p4Token+"/metadata", nil))
	assertErrorEnvelope(t, result, http.StatusNotFound, "not_found", "resource was not found")
	if strings.Contains(result.Body.String(), "hidden detail") {
		t.Fatalf("anonymous error leaked detail: %s", result.Body.String())
	}
}

func TestP4ShareDownloadGETAndHEADSequences(t *testing.T) {
	payload := []byte("share payload")
	descriptor := p4DownloadDescriptor("report, final.txt", int64(len(payload)))

	t.Run("GET", func(t *testing.T) {
		calls := []string{}
		refreshed := descriptor
		refreshed.Name = "renamed current.txt"
		authentication := &fakeAuth{
			resolveShareV2Download: func(_ context.Context, token string, resourceID int64) (authn.ShareV2DownloadDescriptor, error) {
				calls = append(calls, "resolve")
				if token != p4Token || resourceID != 0 {
					t.Fatalf("resolve target = %q/%d", token, resourceID)
				}
				return descriptor, nil
			},
			admitShareV2Download: func(_ context.Context, token string, resourceID int64) (authn.ShareV2DownloadDescriptor, error) {
				calls = append(calls, "admit")
				return descriptor, nil
			},
			commitShareV2Download: func(_ context.Context, got authn.ShareV2DownloadDescriptor) (authn.ShareV2DownloadDescriptor, error) {
				calls = append(calls, "commit")
				if !reflect.DeepEqual(got, descriptor) {
					t.Fatalf("commit descriptor = %#v", got)
				}
				return refreshed, nil
			},
			settleShareV2Download: func(_ context.Context, attemptID, outcome string, actualBytes ...int64) error {
				calls = append(calls, "settle:"+outcome)
				if attemptID != descriptor.AttemptID || outcome != authn.ShareV2TransferCompleted || !reflect.DeepEqual(actualBytes, []int64{int64(len(payload))}) {
					t.Fatalf("settlement = %q/%q/%v", attemptID, outcome, actualBytes)
				}
				return nil
			},
			releaseShareV2Download: func(context.Context, string) error {
				t.Fatal("successful GET released reservation")
				return nil
			},
		}
		blob := newStaticBlob(payload)
		uploads := &fakeIntake{openBlob: func(_ context.Context, got intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			calls = append(calls, "open")
			if got != p4BlobDescriptor(descriptor) {
				t.Fatalf("blob descriptor = %#v", got)
			}
			return blob, nil
		}}
		r := request(http.MethodGet, "/s/"+p4Token+"/download", nil)
		r.Header.Set("Authorization", "Bearer ignored")
		r.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "ignored"})
		result := serve(newHandler(t, authentication, uploads), r)
		if result.Code != http.StatusOK || !bytes.Equal(result.Body.Bytes(), payload) || !reflect.DeepEqual(calls, []string{"resolve", "admit", "open", "commit", "settle:completed"}) || !blob.closed || authentication.sessionCalls != 0 || authentication.tokenCalls != 0 {
			t.Fatalf("GET=%d body=%q calls=%v closed=%v session=%d token=%d", result.Code, result.Body.String(), calls, blob.closed, authentication.sessionCalls, authentication.tokenCalls)
		}
		p4AssertDownloadHeaders(t, result, refreshed)
	})

	t.Run("HEAD file member", func(t *testing.T) {
		calls := []string{}
		authentication := &fakeAuth{resolveShareV2Download: func(_ context.Context, token string, resourceID int64) (authn.ShareV2DownloadDescriptor, error) {
			calls = append(calls, "resolve")
			if token != p4Token || resourceID != 17 {
				t.Fatalf("resolve target = %q/%d", token, resourceID)
			}
			return descriptor, nil
		}}
		blob := newStaticBlob(payload)
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			calls = append(calls, "open")
			return blob, nil
		}}
		result := serve(newHandler(t, authentication, uploads), request(http.MethodHead, "/s/"+p4Token+"/files/17/download", nil))
		if result.Code != http.StatusOK || result.Body.Len() != 0 || !reflect.DeepEqual(calls, []string{"resolve", "open", "resolve"}) || !blob.closed {
			t.Fatalf("HEAD=%d body=%q calls=%v closed=%v", result.Code, result.Body.String(), calls, blob.closed)
		}
		p4AssertDownloadHeaders(t, result, descriptor)
	})
}

func TestP4ShareDownloadRangeVisibilityOrdering(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method+" invisible", func(t *testing.T) {
			calls := 0
			authentication := &fakeAuth{resolveShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) {
				calls++
				return authn.ShareV2DownloadDescriptor{}, authn.ErrNotFound
			}}
			r := request(method, "/s/"+p4Token+"/download", nil)
			r.Header.Set("Range", "bytes=0-1")
			result := serve(newHandler(t, authentication, &fakeIntake{}), r)
			if result.Code != http.StatusNotFound || calls != 1 || method == http.MethodHead && result.Body.Len() != 0 {
				t.Fatalf("result=%d body=%q calls=%d", result.Code, result.Body.String(), calls)
			}
			assertP4PrivateHeaders(t, result.Header())
		})
		t.Run(method+" visible", func(t *testing.T) {
			calls := 0
			authentication := &fakeAuth{resolveShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) {
				calls++
				return p4DownloadDescriptor("range.bin", 1), nil
			}}
			r := request(method, "/s/"+p4Token+"/download", nil)
			r.Header.Set("Range", "")
			result := serve(newHandler(t, authentication, &fakeIntake{}), r)
			if result.Code != http.StatusBadRequest || calls != 1 || method == http.MethodHead && result.Body.Len() != 0 {
				t.Fatalf("result=%d body=%q calls=%d", result.Code, result.Body.String(), calls)
			}
			assertP4PrivateHeaders(t, result.Header())
		})
	}
}

func TestP4ShareDownloadHEADResponseMatrix(t *testing.T) {
	descriptor := p4DownloadDescriptor("head.bin", 4)
	tests := []struct {
		name       string
		prepare    func(*fakeAuth, *fakeIntake) *http.Request
		wantStatus int
	}{
		{
			name: "success",
			prepare: func(authentication *fakeAuth, uploads *fakeIntake) *http.Request {
				authentication.resolveShareV2Download = func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) { return descriptor, nil }
				uploads.openBlob = func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
					return newStaticBlob([]byte("data")), nil
				}
				return request(http.MethodHead, "/s/"+p4Token+"/download", nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "invalid range",
			prepare: func(authentication *fakeAuth, _ *fakeIntake) *http.Request {
				authentication.resolveShareV2Download = func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) { return descriptor, nil }
				r := request(http.MethodHead, "/s/"+p4Token+"/download", nil)
				r.Header.Set("Range", "bytes=0-1")
				return r
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "not found",
			prepare: func(authentication *fakeAuth, _ *fakeIntake) *http.Request {
				authentication.resolveShareV2Download = func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) {
					return authn.ShareV2DownloadDescriptor{}, authn.ErrNotFound
				}
				return request(http.MethodHead, "/s/"+p4Token+"/download", nil)
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name: "internal error",
			prepare: func(authentication *fakeAuth, uploads *fakeIntake) *http.Request {
				authentication.resolveShareV2Download = func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) { return descriptor, nil }
				uploads.openBlob = func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
					return nil, intake.ErrVerification
				}
				return request(http.MethodHead, "/s/"+p4Token+"/download", nil)
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "service unavailable",
			prepare: func(authentication *fakeAuth, _ *fakeIntake) *http.Request {
				authentication.resolveShareV2Download = func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) {
					return authn.ShareV2DownloadDescriptor{}, authn.ErrServiceUnavailable
				}
				return request(http.MethodHead, "/s/"+p4Token+"/download", nil)
			},
			wantStatus: http.StatusServiceUnavailable,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			admitCalls, releaseCalls, commitCalls, settleCalls := 0, 0, 0, 0
			authentication := &fakeAuth{
				admitShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) {
					admitCalls++
					return authn.ShareV2DownloadDescriptor{}, authn.ErrInternal
				},
				releaseShareV2Download: func(context.Context, string) error { releaseCalls++; return authn.ErrInternal },
				commitShareV2Download: func(context.Context, authn.ShareV2DownloadDescriptor) (authn.ShareV2DownloadDescriptor, error) {
					commitCalls++
					return authn.ShareV2DownloadDescriptor{}, authn.ErrInternal
				},
				settleShareV2Download: func(context.Context, string, string, ...int64) error { settleCalls++; return authn.ErrInternal },
			}
			uploads := &fakeIntake{}
			result := serve(newHandler(t, authentication, uploads), test.prepare(authentication, uploads))
			if result.Code != test.wantStatus || result.Body.Len() != 0 {
				t.Fatalf("HEAD status=%d body=%q, want status=%d and empty body", result.Code, result.Body.String(), test.wantStatus)
			}
			assertP4AnonymousSecurityHeaders(t, result.Header())
			if test.wantStatus == http.StatusOK {
				p4AssertDownloadHeaders(t, result, descriptor)
			}
			if admitCalls != 0 || releaseCalls != 0 || commitCalls != 0 || settleCalls != 0 {
				t.Fatalf("HEAD transfer calls = admit:%d release:%d commit:%d settle:%d", admitCalls, releaseCalls, commitCalls, settleCalls)
			}
		})
	}

	t.Run("rate limited", func(t *testing.T) {
		admitCalls, releaseCalls, commitCalls, settleCalls := 0, 0, 0, 0
		authentication := &fakeAuth{
			resolveShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) {
				return authn.ShareV2DownloadDescriptor{}, authn.ErrNotFound
			},
			admitShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) {
				admitCalls++
				return authn.ShareV2DownloadDescriptor{}, authn.ErrInternal
			},
			releaseShareV2Download: func(context.Context, string) error { releaseCalls++; return authn.ErrInternal },
			commitShareV2Download: func(context.Context, authn.ShareV2DownloadDescriptor) (authn.ShareV2DownloadDescriptor, error) {
				commitCalls++
				return authn.ShareV2DownloadDescriptor{}, authn.ErrInternal
			},
			settleShareV2Download: func(context.Context, string, string, ...int64) error { settleCalls++; return authn.ErrInternal },
		}
		handler := newHandler(t, authentication, &fakeIntake{})
		for index := 0; index < requestRateLimit; index++ {
			result := serve(handler, request(http.MethodHead, "/s/"+p4Token+"/download", nil))
			if result.Code != http.StatusNotFound || result.Body.Len() != 0 {
				t.Fatalf("warm-up HEAD %d status=%d body=%q", index+1, result.Code, result.Body.String())
			}
		}
		limited := serve(handler, request(http.MethodHead, "/s/"+p4Token+"/download", nil))
		if limited.Code != http.StatusTooManyRequests || limited.Body.Len() != 0 {
			t.Fatalf("limited HEAD status=%d body=%q", limited.Code, limited.Body.String())
		}
		assertP4AnonymousSecurityHeaders(t, limited.Header())
		if admitCalls != 0 || releaseCalls != 0 || commitCalls != 0 || settleCalls != 0 {
			t.Fatalf("HEAD transfer calls = admit:%d release:%d commit:%d settle:%d", admitCalls, releaseCalls, commitCalls, settleCalls)
		}
	})
}

func TestP4ShareDownloadPrewriteReleaseAndInterruptedSettlement(t *testing.T) {
	descriptor := p4DownloadDescriptor("data.bin", 4)
	t.Run("open failure releases", func(t *testing.T) {
		released := ""
		authentication := &fakeAuth{
			resolveShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) { return descriptor, nil },
			admitShareV2Download:   func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) { return descriptor, nil },
			releaseShareV2Download: func(_ context.Context, attemptID string) error { released = attemptID; return nil },
		}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			return nil, intake.ErrVerification
		}}
		result := serve(newHandler(t, authentication, uploads), request(http.MethodGet, "/s/"+p4Token+"/download", nil))
		assertErrorEnvelope(t, result, http.StatusInternalServerError, "internal_error", "request could not be completed")
		if released != descriptor.AttemptID || result.Header().Get("Content-Disposition") != "" {
			t.Fatalf("released=%q headers=%v", released, result.Header())
		}
	})

	t.Run("short read settles interrupted", func(t *testing.T) {
		outcome := ""
		authentication := &fakeAuth{
			resolveShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) { return descriptor, nil },
			admitShareV2Download:   func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) { return descriptor, nil },
			commitShareV2Download: func(context.Context, authn.ShareV2DownloadDescriptor) (authn.ShareV2DownloadDescriptor, error) {
				return descriptor, nil
			},
			settleShareV2Download: func(_ context.Context, _ string, got string, actualBytes ...int64) error {
				outcome = got
				if !reflect.DeepEqual(actualBytes, []int64{2}) {
					t.Fatalf("actual bytes = %v, want [2]", actualBytes)
				}
				return nil
			},
		}
		blob := &p3ShortBlob{Reader: bytes.NewReader([]byte("ab")), size: descriptor.SizeBytes}
		handler := newHandler(t, authentication, &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) { return blob, nil }})
		result := httptest.NewRecorder()
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			handler.ServeHTTP(result, request(http.MethodGet, "/s/"+p4Token+"/download", nil))
		}()
		if recovered != http.ErrAbortHandler || outcome != authn.ShareV2TransferInterrupted || result.Code != http.StatusOK || result.Body.String() != "ab" || !blob.closed {
			t.Fatalf("recovered=%#v outcome=%q status=%d body=%q closed=%v", recovered, outcome, result.Code, result.Body.String(), blob.closed)
		}
	})
}

func TestP4ShareDownloadTrafficQuotaExceeded(t *testing.T) {
	descriptor := p4DownloadDescriptor("data.bin", 4)
	authentication := &fakeAuth{
		resolveShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) { return descriptor, nil },
		admitShareV2Download: func(context.Context, string, int64) (authn.ShareV2DownloadDescriptor, error) {
			return authn.ShareV2DownloadDescriptor{}, authn.ErrTrafficQuotaExceeded
		},
	}
	result := serve(newHandler(t, authentication, &fakeIntake{}), request(http.MethodGet, "/s/"+p4Token+"/download", nil))
	assertErrorEnvelope(t, result, http.StatusForbidden, "traffic_quota_exceeded", "monthly traffic quota is exceeded")
	assertP4AnonymousSecurityHeaders(t, result.Header())
}

func TestP4ShareThumbnailValidatesTargetWithoutOriginalFallback(t *testing.T) {
	for _, path := range []string{"/s/" + p4Token + "/thumbnail", "/s/" + p4Token + "/files/17/thumbnail"} {
		resourceID := int64(0)
		if strings.Contains(path, "/files/") {
			resourceID = 17
		}
		calls := 0
		authentication := &fakeAuth{resolveShareV2Thumbnail: func(_ context.Context, token string, got int64) (authn.ShareV2ThumbnailDescriptor, error) {
			calls++
			if token != p4Token || got != resourceID {
				t.Fatalf("thumbnail target = %q/%d, want %d", token, got, resourceID)
			}
			return authn.ShareV2ThumbnailDescriptor{}, authn.ErrNotFound
		}}
		uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
			t.Fatal("thumbnail fell back to original blob")
			return nil, io.EOF
		}}
		result := serve(newHandler(t, authentication, uploads), request(http.MethodGet, path, nil))
		if result.Code != http.StatusNotFound || calls != 1 {
			t.Fatalf("thumbnail=%d calls=%d body=%s", result.Code, calls, result.Body.String())
		}
		assertP4PrivateHeaders(t, result.Header())
	}
}

func TestP4ShareThumbnailServesDerivativeAndSettlesTraffic(t *testing.T) {
	payload := []byte("png")
	descriptor := authn.ShareV2ThumbnailDescriptor{
		TrafficAttemptID: strings.Repeat("T", 43), ShareID: 3, ResourceID: 17, OwnerUserID: 7, BlobID: 18,
		StorageKey: strings.Repeat("b", 64), ArtifactID: strings.Repeat("c", 64), ArtifactIdentity: strings.Repeat("d", 48),
		SizeBytes: int64(len(payload)), SHA256: strings.Repeat("e", 64), Width: 2, Height: 1,
	}
	settled := false
	authentication := &fakeAuth{
		resolveShareV2Thumbnail: func(context.Context, string, int64) (authn.ShareV2ThumbnailDescriptor, error) { return descriptor, nil },
		admitShareV2Thumbnail:   func(context.Context, string, int64) (authn.ShareV2ThumbnailDescriptor, error) { return descriptor, nil },
		commitShareV2Thumbnail: func(_ context.Context, token string, got authn.ShareV2ThumbnailDescriptor) (authn.ShareV2ThumbnailDescriptor, error) {
			if token != p4Token || !p4SameShareThumbnail(got, descriptor) {
				t.Fatalf("commit thumbnail = %q %+v", token, got)
			}
			return descriptor, nil
		},
		settleTrafficDownload: func(_ context.Context, attemptID, outcome string, actual int64) error {
			settled = attemptID == descriptor.TrafficAttemptID && outcome == authn.ShareV2TransferCompleted && actual == int64(len(payload))
			return nil
		},
	}
	blob := newStaticBlob(payload)
	uploads := &fakeIntake{openBlob: func(_ context.Context, got intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		if got.StorageKey != descriptor.StorageKey || got.ArtifactID != descriptor.ArtifactID || got.ArtifactIdentity != descriptor.ArtifactIdentity || got.Size != descriptor.SizeBytes || got.SHA256 != descriptor.SHA256 {
			t.Fatalf("thumbnail blob = %+v", got)
		}
		return blob, nil
	}}
	result := serve(newHandler(t, authentication, uploads), request(http.MethodGet, "/s/"+p4Token+"/files/17/thumbnail", nil))
	if result.Code != http.StatusOK || result.Body.String() != string(payload) || result.Header().Get("Content-Type") != "image/png" || !settled || !blob.closed {
		t.Fatalf("thumbnail = %d %q settled=%v closed=%v headers=%v", result.Code, result.Body.String(), settled, blob.closed, result.Header())
	}
	assertP4PrivateHeaders(t, result.Header())
}

func TestP4ShareThumbnailRangeChecksCapabilityBeforeRejecting(t *testing.T) {
	for _, test := range []struct {
		name       string
		resolveErr error
		wantStatus int
		wantAdmit  int
	}{
		{name: "hidden target", resolveErr: authn.ErrNotFound, wantStatus: http.StatusNotFound},
		{name: "valid target", wantStatus: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			admitted := 0
			authentication := &fakeAuth{
				resolveShareV2Thumbnail: func(context.Context, string, int64) (authn.ShareV2ThumbnailDescriptor, error) {
					return authn.ShareV2ThumbnailDescriptor{ResourceID: 17}, test.resolveErr
				},
				admitShareV2Thumbnail: func(context.Context, string, int64) (authn.ShareV2ThumbnailDescriptor, error) {
					admitted++
					return authn.ShareV2ThumbnailDescriptor{}, nil
				},
			}
			request := request(http.MethodGet, "/s/"+p4Token+"/files/17/thumbnail", nil)
			request.Header.Set("Range", "bytes=0-1")
			result := serve(newHandler(t, authentication, &fakeIntake{}), request)
			if result.Code != test.wantStatus || admitted != test.wantAdmit {
				t.Fatalf("thumbnail range = %d admitted=%d body=%q", result.Code, admitted, result.Body.String())
			}
		})
	}
}

func TestP4ShareThumbnailConcealsBlobFailureAndReleasesTraffic(t *testing.T) {
	descriptor := authn.ShareV2ThumbnailDescriptor{
		TrafficAttemptID: strings.Repeat("T", 43), ShareID: 3, ResourceID: 17, OwnerUserID: 7, BlobID: 18,
		StorageKey: strings.Repeat("b", 64), ArtifactID: strings.Repeat("c", 64), ArtifactIdentity: strings.Repeat("d", 48),
		SizeBytes: 3, SHA256: strings.Repeat("e", 64), Width: 2, Height: 1,
	}
	released := ""
	authentication := &fakeAuth{
		resolveShareV2Thumbnail: func(context.Context, string, int64) (authn.ShareV2ThumbnailDescriptor, error) { return descriptor, nil },
		admitShareV2Thumbnail:   func(context.Context, string, int64) (authn.ShareV2ThumbnailDescriptor, error) { return descriptor, nil },
		releaseTrafficDownload: func(_ context.Context, attemptID string) error {
			released = attemptID
			return nil
		},
	}
	uploads := &fakeIntake{openBlob: func(context.Context, intake.BlobDescriptor) (intake.VerifiedBlob, error) {
		return nil, intake.ErrVerification
	}}
	result := serve(newHandler(t, authentication, uploads), request(http.MethodGet, "/s/"+p4Token+"/files/17/thumbnail", nil))
	if result.Code != http.StatusNotFound || released != descriptor.TrafficAttemptID {
		t.Fatalf("thumbnail failure = %d released=%q body=%q", result.Code, released, result.Body.String())
	}
	assertP4PrivateHeaders(t, result.Header())
}

func p4DownloadDescriptor(name string, size int64) authn.ShareV2DownloadDescriptor {
	return authn.ShareV2DownloadDescriptor{
		AttemptID: strings.Repeat("A", 43), ShareID: 3, ResourceID: 17, OwnerUserID: 7, BlobID: 17,
		Name: name, StorageKey: strings.Repeat("b", 64), ArtifactID: strings.Repeat("c", 64), ArtifactIdentity: strings.Repeat("d", 48), SizeBytes: size, SHA256: strings.Repeat("e", 64),
	}
}

func p4AssertDownloadHeaders(t *testing.T, result *httptest.ResponseRecorder, descriptor authn.ShareV2DownloadDescriptor) {
	t.Helper()
	assertP4PrivateHeaders(t, result.Header())
	want := map[string]string{"Content-Type": "application/octet-stream", "Content-Length": strconv.FormatInt(descriptor.SizeBytes, 10), "Content-Security-Policy": httpsecurity.ContentSecurityPolicy}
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
		t.Fatal("P4 download returned 206")
	}
}

func assertP4AnonymousSecurityHeaders(t *testing.T, header http.Header) {
	t.Helper()
	assertP4PrivateHeaders(t, header)
	if got := header.Get("Content-Security-Policy"); got != httpsecurity.ContentSecurityPolicy {
		t.Errorf("Content-Security-Policy = %q, want %q", got, httpsecurity.ContentSecurityPolicy)
	}
}
