package httpsecurity

import (
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTrustedProxyConfiguration(t *testing.T) {
	for _, cidr := range []string{"", "127.0.0.1", "bad", " 127.0.0.0/8"} {
		t.Run(cidr, func(t *testing.T) {
			if _, err := NewTrustedProxyEvaluator([]string{cidr}); !errors.Is(err, ErrInvalidProxyCIDR) {
				t.Fatalf("error = %v", err)
			}
		})
	}
	if _, err := NewTrustedProxyEvaluator([]string{"127.0.0.0/8", "2001:db8::/32"}); err != nil {
		t.Fatalf("valid CIDRs rejected: %v", err)
	}
}

func TestUntrustedProxyHeadersAreIgnored(t *testing.T) {
	evaluator, err := NewTrustedProxyEvaluator([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "https://app.example/", nil)
	req.RemoteAddr = "198.51.100.20:4321"
	req.TLS = &tls.ConnectionState{}
	req.Header["Forwarded"] = []string{"for=not-an-ip, for=203.0.113.9;proto=http"}
	req.Header["X-Forwarded-For"] = []string{"203.0.113.9"}
	req.Header["X-Forwarded-Proto"] = []string{"http"}

	info, err := evaluator.Evaluate(req)
	if err != nil {
		t.Fatalf("untrusted headers should be ignored, got %v", err)
	}
	if got := info.ClientIP.String(); got != "198.51.100.20" {
		t.Fatalf("client IP = %s", got)
	}
	if info.Scheme != "https" || info.ViaTrustedProxy {
		t.Fatalf("info = %+v", info)
	}
}

func TestTrustedProxyXForwardedValues(t *testing.T) {
	evaluator, err := NewTrustedProxyEvaluator([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://app.example/", nil)
	req.RemoteAddr = "10.1.2.3:443"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "evil.example")
	info, err := evaluator.Evaluate(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.ClientIP.String(); got != "203.0.113.7" {
		t.Fatalf("client IP = %s", got)
	}
	if info.Scheme != "https" || !info.ViaTrustedProxy {
		t.Fatalf("info = %+v", info)
	}
}

func TestRequestAuthorityNeverUsesForwardedHost(t *testing.T) {
	evaluator, err := NewTrustedProxyEvaluator([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := NewHostPolicy(HostPolicyAllowlist, []string{"app.example"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://app.example/", nil)
	req.RemoteAddr = "10.1.2.3:443"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Host", "evil.example")
	client, err := evaluator.Evaluate(req)
	if err != nil {
		t.Fatal(err)
	}
	authority, err := policy.Evaluate(req, client)
	if err != nil || authority.Origin != "https://app.example" || !authority.ViaTrustedProxy {
		t.Fatalf("authority = %+v, %v", authority, err)
	}
}

func TestTrustedProxyForwardedValue(t *testing.T) {
	evaluator, err := NewTrustedProxyEvaluator([]string{"2001:db8::/32"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://app.example/", nil)
	req.RemoteAddr = "[2001:db8::1]:8080"
	req.Header.Set("Forwarded", `for="[2001:db8:1::9]:1234";proto=https`)
	info, err := evaluator.Evaluate(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.ClientIP.String(); got != "2001:db8:1::9" {
		t.Fatalf("client IP = %s", got)
	}
	if info.Scheme != "https" || !info.ViaTrustedProxy {
		t.Fatalf("info = %+v", info)
	}
}

func TestTrustedProxyRejectsAmbiguousHeaders(t *testing.T) {
	evaluator, err := NewTrustedProxyEvaluator([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		forwarded []string
		xff       []string
		xfp       []string
	}{
		{name: "Forwarded chain", forwarded: []string{"for=203.0.113.7, for=203.0.113.8"}},
		{name: "Forwarded duplicate lines", forwarded: []string{"for=203.0.113.7", "for=203.0.113.8"}},
		{name: "mixed formats", forwarded: []string{"for=203.0.113.7"}, xff: []string{"203.0.113.7"}},
		{name: "Forwarded duplicate parameter", forwarded: []string{"for=203.0.113.7;for=203.0.113.8"}},
		{name: "Forwarded invalid IP", forwarded: []string{"for=unknown;proto=https"}},
		{name: "Forwarded obfuscated", forwarded: []string{"for=_hidden;proto=https"}},
		{name: "Forwarded unquoted port", forwarded: []string{"for=203.0.113.7:1234;proto=https"}},
		{name: "Forwarded bad scheme", forwarded: []string{"for=203.0.113.7;proto=javascript"}},
		{name: "Forwarded escaped value", forwarded: []string{`for="203.0.113.\7";proto=https`}},
		{name: "Forwarded quoted chain", forwarded: []string{`for="203.0.113.7, 203.0.113.8";proto=https`}},
		{name: "XFF chain", xff: []string{"203.0.113.7, 203.0.113.8"}},
		{name: "XFF duplicate", xff: []string{"203.0.113.7", "203.0.113.8"}},
		{name: "XFF with port", xff: []string{"203.0.113.7:1234"}},
		{name: "XFF hostname", xff: []string{"client.example"}},
		{name: "XFP chain", xfp: []string{"https,http"}},
		{name: "XFP duplicate", xfp: []string{"https", "http"}},
		{name: "XFP wrong case", xfp: []string{"HTTPS"}},
		{name: "XFP whitespace", xfp: []string{" https"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://app.example/", nil)
			req.RemoteAddr = "10.1.2.3:8080"
			if test.forwarded != nil {
				req.Header["Forwarded"] = test.forwarded
			}
			if test.xff != nil {
				req.Header["X-Forwarded-For"] = test.xff
			}
			if test.xfp != nil {
				req.Header["X-Forwarded-Proto"] = test.xfp
			}
			if _, err := evaluator.Evaluate(req); !errors.Is(err, ErrForwardedHeader) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestTrustedProxyRejectsMalformedRemoteAddress(t *testing.T) {
	evaluator, err := NewTrustedProxyEvaluator(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, remote := range []string{"", "host:1234", "192.0.2.1:0", "192.0.2.1:notaport"} {
		t.Run(remote, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = remote
			if _, err := evaluator.Evaluate(req); !errors.Is(err, ErrRemoteAddress) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}
