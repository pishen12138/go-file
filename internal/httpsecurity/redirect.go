package httpsecurity

import (
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode"
)

// CanonicalLocalRedirect validates an origin-relative redirect and returns a
// cleaned, canonically escaped path. Scheme-relative targets, authority data,
// backslashes, controls, and encoded variants of those ambiguities are rejected.
func CanonicalLocalRedirect(target string) (string, error) {
	if target == "" || !strings.HasPrefix(target, "/") {
		return "", ErrInvalidRedirect
	}

	decoded := target
	for i := 0; i <= len(target); i++ {
		if strings.HasPrefix(decoded, "//") || strings.Contains(decoded, "\\") || containsControl(decoded) {
			return "", ErrInvalidRedirect
		}
		next, err := url.PathUnescape(decoded)
		if err != nil {
			return "", ErrInvalidRedirect
		}
		if next == decoded {
			break
		}
		decoded = next
		if i == len(target) {
			return "", ErrInvalidRedirect
		}
	}

	u, err := url.Parse(target)
	if err != nil || u.IsAbs() || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
		return "", ErrInvalidRedirect
	}
	if u.Path == "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return "", ErrInvalidRedirect
	}

	cleaned := path.Clean(u.Path)
	if !strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "//") {
		return "", ErrInvalidRedirect
	}
	u.Path = cleaned
	u.RawPath = ""
	canonical := u.String()
	if canonical == "" || !strings.HasPrefix(canonical, "/") || strings.HasPrefix(canonical, "//") {
		return "", fmt.Errorf("%w: canonicalization failed", ErrInvalidRedirect)
	}
	return canonical, nil
}

func containsControl(value string) bool {
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
