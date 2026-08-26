package httpsecurity

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostPolicyCanonicalAuthorities(t *testing.T) {
	allowed := []string{"files.example", "files.example:8443", "192.0.2.10", "[2001:db8::1]", "[2001:db8::1]:8443"}
	policy, err := NewHostPolicy(HostPolicyAllowlist, allowed)
	if err != nil {
		t.Fatal(err)
	}
	for _, authority := range allowed {
		t.Run(authority, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "https://files.example/", nil)
			r.Host = authority
			got, err := policy.Evaluate(r, ClientInfo{ClientIP: net.ParseIP("192.0.2.20"), Scheme: "https"})
			if err != nil || got.Authority != authority || got.Origin != "https://"+authority || got.ClientIP.String() != "192.0.2.20" {
				t.Fatalf("Evaluate() = %+v, %v", got, err)
			}
		})
	}
}

func TestHostPolicyRejectsNonCanonicalAuthorities(t *testing.T) {
	invalid := []string{
		"", "FILES.example", "files.example.", "user@files.example", "files.example:", "files.example:0",
		"files.example:0443", "files.example:443", "192.168.001.1", "2001:db8::1", "[2001:0db8::1]",
		"[2001:db8::1]:443", "[2001:db8::1", "files.example/path", "f\u00edles.example", "files example",
	}
	policy, err := NewHostPolicy(HostPolicyAny, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, authority := range invalid {
		t.Run(authority, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "https://files.example/", nil)
			r.Host = authority
			if _, err := policy.Evaluate(r, ClientInfo{ClientIP: net.ParseIP("192.0.2.20"), Scheme: "https"}); !errors.Is(err, ErrInvalidAuthority) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestHostPolicyAnyStillParsesStrictlyAndAllowlistMisdirects(t *testing.T) {
	anyPolicy, _ := NewHostPolicy(HostPolicyAny, nil)
	r := httptest.NewRequest(http.MethodGet, "http://other.example/", nil)
	got, err := anyPolicy.Evaluate(r, ClientInfo{ClientIP: net.ParseIP("192.0.2.20"), Scheme: "http", ViaTrustedProxy: true})
	if err != nil || got.Origin != "http://other.example" || !got.ViaTrustedProxy {
		t.Fatalf("any Evaluate() = %+v, %v", got, err)
	}
	allowlist, _ := NewHostPolicy(HostPolicyAllowlist, []string{"files.example"})
	if _, err := allowlist.Evaluate(r, ClientInfo{ClientIP: net.ParseIP("192.0.2.20"), Scheme: "http"}); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("allowlist error = %v", err)
	}
}

func TestValidateRequestOriginUsesCurrentAuthorityAndTransport(t *testing.T) {
	tests := []struct {
		name      string
		scheme    string
		origin    string
		fetchSite []string
		wantErr   error
	}{
		{name: "HTTPS complete", scheme: "https", origin: "https://second.example", fetchSite: []string{"same-origin"}},
		{name: "HTTPS missing fetch", scheme: "https", origin: "https://second.example", wantErr: ErrFetchSite},
		{name: "HTTP complete", scheme: "http", origin: "http://second.example", fetchSite: []string{"same-origin"}},
		{name: "HTTP browser omits fetch", scheme: "http", origin: "http://second.example"},
		{name: "HTTP wrong origin", scheme: "http", origin: "http://first.example", wantErr: ErrOrigin},
		{name: "HTTP missing origin", scheme: "http", wantErr: ErrOrigin},
		{name: "HTTP empty fetch", scheme: "http", origin: "http://second.example", fetchSite: []string{""}, wantErr: ErrFetchSite},
		{name: "HTTP cross site", scheme: "http", origin: "http://second.example", fetchSite: []string{"cross-site"}, wantErr: ErrFetchSite},
		{name: "HTTP same site", scheme: "http", origin: "http://second.example", fetchSite: []string{"same-site"}, wantErr: ErrFetchSite},
		{name: "HTTP none", scheme: "http", origin: "http://second.example", fetchSite: []string{"none"}, wantErr: ErrFetchSite},
		{name: "HTTP duplicate fetch", scheme: "http", origin: "http://second.example", fetchSite: []string{"same-origin", "same-origin"}, wantErr: ErrFetchSite},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			authority := RequestAuthority{Scheme: test.scheme, Authority: "second.example", Origin: test.scheme + "://second.example"}
			r := httptest.NewRequest(http.MethodPost, authority.Origin+"/action", nil)
			if test.origin != "" {
				r.Header.Set("Origin", test.origin)
			}
			for _, value := range test.fetchSite {
				r.Header.Add("Sec-Fetch-Site", value)
			}
			err := ValidateRequestOrigin(r, authority)
			if test.wantErr == nil && err != nil {
				t.Fatalf("ValidateRequestOrigin() error = %v", err)
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("ValidateRequestOrigin() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}
