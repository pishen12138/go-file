package secureapp

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"go-file/internal/authn"
)

type fakeTrafficStats struct {
	*fakeAuth
	myStats    func(context.Context, authn.Actor) (authn.MyStats, error)
	adminStats func(context.Context, authn.Actor) (authn.AdminStats, error)
}

func (f *fakeTrafficStats) GetMyStats(ctx context.Context, actor authn.Actor) (authn.MyStats, error) {
	return f.myStats(ctx, actor)
}

func (f *fakeTrafficStats) GetAdminStats(ctx context.Context, actor authn.Actor) (authn.AdminStats, error) {
	return f.adminStats(ctx, actor)
}

func (f *fakeTrafficStats) GetPublicationStats(_ context.Context, _ authn.Actor, days int) (authn.PublicationStats, error) {
	return authn.PublicationStats{Daily: make([]authn.PublicationDay, days), Top: []authn.PublicationRank{}}, nil
}

func newP5Handler(t *testing.T, service *fakeTrafficStats) http.Handler {
	t.Helper()
	options := validOptions(t, service.fakeAuth, &fakeIntake{})
	options.Auth = service
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func TestP5StatsRoutesAreSessionOnlyAndValidateQueries(t *testing.T) {
	service := &fakeTrafficStats{fakeAuth: &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{Role: authn.RoleAdmin}, nil
	}}}
	service.myStats = func(context.Context, authn.Actor) (authn.MyStats, error) {
		return authn.MyStats{EffectiveDownloadBandwidthBPS: 9}, nil
	}
	service.adminStats = func(context.Context, authn.Actor) (authn.AdminStats, error) {
		return authn.AdminStats{Storage: authn.AdminStorageStats{CommittedBytes: 12}, MonthlyEgress: authn.AdminMonthlyEgressStats{ReservedBytes: 4}}, nil
	}
	handler := newP5Handler(t, service)

	my := request(http.MethodGet, "/api/v1/me/stats", nil)
	my.Header.Set("Cookie", authn.SessionCookieName+"=session")
	result := serve(handler, my)
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"effective_download_bandwidth_bps":9`) {
		t.Fatalf("me stats = %d %s", result.Code, result.Body.String())
	}
	admin := request(http.MethodGet, "/api/v1/admin/stats", nil)
	admin.Header.Set("Cookie", authn.SessionCookieName+"=session")
	result = serve(handler, admin)
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"committed_bytes":12`) || !strings.Contains(result.Body.String(), `"reserved_bytes":4`) || strings.Contains(result.Body.String(), `"users"`) {
		t.Fatalf("admin stats = %d %s", result.Code, result.Body.String())
	}

	for query, want := range map[string]int{"": 400, "?days=1": 400, "?days=07": 400, "?days=7&days=30": 400, "?days=7&extra=1": 400, "?days=7": 200, "?days=30": 200} {
		r := request(http.MethodGet, "/api/v1/admin/publication-stats"+query, nil)
		r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		if got := serve(handler, r); got.Code != want {
			t.Fatalf("publication stats %s: %d", query, got.Code)
		}
	}
	for _, path := range []string{"/api/v1/me/stats", "/api/v1/admin/stats", "/api/v1/admin/publication-stats?days=7"} {
		bearer := request(http.MethodGet, path, nil)
		bearer.Header.Set("Authorization", "Bearer gfp_v2_rejected")
		if result = serve(handler, bearer); result.Code != http.StatusUnauthorized || !strings.Contains(result.Body.String(), `"code":"unauthenticated"`) {
			t.Fatalf("Bearer GET %s = %d %s", path, result.Code, result.Body.String())
		}
	}
	invalid := request(http.MethodGet, "/api/v1/admin/stats?limit=1", nil)
	invalid.Header.Set("Cookie", authn.SessionCookieName+"=session")
	if result = serve(handler, invalid); result.Code != http.StatusBadRequest || !strings.Contains(result.Body.String(), `"code":"invalid_request"`) {
		t.Fatalf("invalid query = %d %s", result.Code, result.Body.String())
	}
	body := request(http.MethodGet, "/api/v1/admin/stats", strings.NewReader("x"))
	body.Header.Set("Cookie", authn.SessionCookieName+"=session")
	if result = serve(handler, body); result.Code != http.StatusBadRequest || !strings.Contains(result.Body.String(), `"code":"invalid_request"`) {
		t.Fatalf("invalid body = %d %s", result.Code, result.Body.String())
	}
}

func TestP5StatsMapsUnavailableAndPermissionDenied(t *testing.T) {
	service := &fakeTrafficStats{fakeAuth: &fakeAuth{authSession: func(context.Context, string, authn.AuditMetadata) (authn.SessionPrincipal, error) {
		return authn.SessionPrincipal{Role: authn.RoleUser}, nil
	}}}
	service.myStats = func(context.Context, authn.Actor) (authn.MyStats, error) {
		return authn.MyStats{}, authn.ErrServiceUnavailable
	}
	service.adminStats = func(context.Context, authn.Actor) (authn.AdminStats, error) {
		return authn.AdminStats{}, authn.ErrPermissionDenied
	}
	handler := newP5Handler(t, service)
	for path, want := range map[string]int{"/api/v1/me/stats": http.StatusServiceUnavailable, "/api/v1/admin/stats": http.StatusForbidden} {
		r := request(http.MethodGet, path, nil)
		r.Header.Set("Cookie", authn.SessionCookieName+"=session")
		if result := serve(handler, r); result.Code != want {
			t.Fatalf("GET %s = %d %s", path, result.Code, result.Body.String())
		}
	}
}
