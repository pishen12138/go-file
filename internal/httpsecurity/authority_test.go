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

func TestValidateRequestOriginUsesCurrentAuthority(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "https://second.example/action", nil)
	r.Header.Set("Origin", "https://first.example")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	authority := RequestAuthority{Scheme: "https", Authority: "second.example", Origin: "https://second.example"}
	if err := ValidateRequestOrigin(r, authority); !errors.Is(err, ErrOrigin) {
		t.Fatalf("mismatched Origin error = %v", err)
	}
	r.Header.Set("Origin", authority.Origin)
	if err := ValidateRequestOrigin(r, authority); err != nil {
		t.Fatalf("matched Origin error = %v", err)
	}
}
