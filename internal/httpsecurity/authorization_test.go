package httpsecurity

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseBearerAuthorization(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   string
	}{
		{name: "valid", values: []string{"Bearer gfp_v1_lookup_secret"}, want: "gfp_v1_lookup_secret"},
		{name: "valid RFC token characters", values: []string{"Bearer abc-._~+/=="}, want: "abc-._~+/=="},
		{name: "missing"},
		{name: "empty", values: []string{""}},
		{name: "empty bearer", values: []string{"Bearer "}},
		{name: "raw token", values: []string{"gfp_v1_lookup_secret"}},
		{name: "wrong scheme", values: []string{"Basic abc"}},
		{name: "lowercase scheme", values: []string{"bearer abc"}},
		{name: "uppercase scheme", values: []string{"BEARER abc"}},
		{name: "leading whitespace", values: []string{" Bearer abc"}},
		{name: "double space", values: []string{"Bearer  abc"}},
		{name: "tab separator", values: []string{"Bearer\tabc"}},
		{name: "trailing whitespace", values: []string{"Bearer abc "}},
		{name: "comma joined", values: []string{"Bearer abc, Bearer def"}},
		{name: "duplicate", values: []string{"Bearer abc", "Bearer def"}},
		{name: "embedded equals", values: []string{"Bearer ab=c"}},
		{name: "padding only", values: []string{"Bearer ==="}},
		{name: "quote", values: []string{"Bearer \"abc\""}},
		{name: "control", values: []string{"Bearer abc\x7f"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if test.values != nil {
				req.Header["Authorization"] = test.values
			}
			got, err := ParseBearerAuthorization(req)
			if test.want != "" {
				if err != nil || got != test.want {
					t.Fatalf("token = %q, error = %v", got, err)
				}
				return
			}
			if !errors.Is(err, ErrAuthorization) {
				t.Fatalf("token = %q, error = %v", got, err)
			}
		})
	}
}

func TestParseBearerAuthorizationDoesNotInspectOtherCredentialLocations(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/?token=query-secret", nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: "cookie-secret"})
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if token, err := ParseBearerAuthorization(req); !errors.Is(err, ErrAuthorization) || token != "" {
		t.Fatalf("token = %q, error = %v", token, err)
	}
}
