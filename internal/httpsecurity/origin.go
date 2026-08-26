package httpsecurity

import (
	"net/http"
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

// ValidateRequestOrigin binds every state-changing browser request to the
// already verified authority for that request.
func ValidateRequestOrigin(r *http.Request, authority RequestAuthority) error {
	if !IsStateChangingMethod(r.Method) {
		return nil
	}
	origin, present, err := singleStrictHeader(r.Header, "Origin")
	if err != nil || !present || origin != authority.Origin {
		return ErrOrigin
	}
	canonical, err := CanonicalOrigin(origin)
	if err != nil || canonical != origin {
		return ErrOrigin
	}
	fetchSite, present, err := singleStrictHeader(r.Header, "Sec-Fetch-Site")
	if err != nil || present && fetchSite != "same-origin" {
		return ErrFetchSite
	}
	// Browsers omit Fetch Metadata for untrustworthy HTTP origins. Exact Origin
	// and CSRF validation remain mandatory for those requests.
	if !present && authority.Scheme != "http" {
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
	canonical, err := CanonicalOrigin(raw)
	if err != nil || !strings.HasPrefix(canonical, "https://") {
		return "", ErrInvalidExpectedOrigin
	}
	return canonical, nil
}

func isASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return false
		}
	}
	return true
}
