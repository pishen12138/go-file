package httpsecurity

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// OriginValidator enforces an exact configured HTTPS origin and a
// same-origin Sec-Fetch-Site signal for state-changing methods.
type OriginValidator struct {
	expected string
}

// NewOriginValidator validates and canonicalizes expectedOrigin.
func NewOriginValidator(expectedOrigin string) (*OriginValidator, error) {
	canonical, err := canonicalHTTPSOrigin(expectedOrigin)
	if err != nil {
		return nil, ErrInvalidExpectedOrigin
	}
	return &OriginValidator{expected: canonical}, nil
}

// ExpectedOrigin returns the canonical configured origin.
func (v *OriginValidator) ExpectedOrigin() string {
	return v.expected
}

// Validate permits safe methods without browser metadata. State-changing
// methods require one exact Origin and Sec-Fetch-Site: same-origin.
func (v *OriginValidator) Validate(r *http.Request) error {
	if !IsStateChangingMethod(r.Method) {
		return nil
	}

	origin, present, err := singleStrictHeader(r.Header, "Origin")
	if err != nil || !present {
		return ErrOrigin
	}
	canonical, err := canonicalHTTPSOrigin(origin)
	if err != nil || canonical != v.expected {
		return ErrOrigin
	}

	fetchSite, present, err := singleStrictHeader(r.Header, "Sec-Fetch-Site")
	if err != nil || !present || fetchSite != "same-origin" {
		return ErrFetchSite
	}
	return nil
}

// Middleware rejects invalid state-changing browser requests with 403.
func (v *OriginValidator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := v.Validate(r); err != nil {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// IsStateChangingMethod treats only RFC safe methods as non-state-changing.
func IsStateChangingMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

func canonicalHTTPSOrigin(raw string) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw || strings.Contains(raw, "\\") || containsControl(raw) {
		return "", ErrInvalidExpectedOrigin
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil || u.Opaque != "" {
		return "", ErrInvalidExpectedOrigin
	}
	if u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", ErrInvalidExpectedOrigin
	}
	hostname := strings.ToLower(u.Hostname())
	if hostname == "" || strings.HasSuffix(hostname, ".") || !isASCII(hostname) {
		return "", ErrInvalidExpectedOrigin
	}
	port := u.Port()
	if strings.HasSuffix(u.Host, ":") || (port != "" && port != "443" && !validPort(port)) {
		return "", ErrInvalidExpectedOrigin
	}
	if ip := net.ParseIP(hostname); ip != nil {
		hostname = ip.String()
	}
	host := hostname
	if strings.Contains(hostname, ":") {
		host = "[" + hostname + "]"
	}
	if port != "" && port != "443" {
		host = net.JoinHostPort(hostname, port)
	}
	return "https://" + host, nil
}

func validPort(port string) bool {
	var value int
	if _, err := fmt.Sscanf(port, "%d", &value); err != nil {
		return false
	}
	return value >= 1 && value <= 65535 && fmt.Sprintf("%d", value) == port
}

func isASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return false
		}
	}
	return true
}
