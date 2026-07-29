package httpsecurity

import (
	"errors"
	"testing"
)

func TestCanonicalLocalRedirectAcceptsCanonicalSameSitePaths(t *testing.T) {
	tests := map[string]string{
		"/":                       "/",
		"/account":                "/account",
		"/a/../account?tab=2#top": "/account?tab=2#top",
		"/hello%20world":          "/hello%20world",
		"/caf%C3%A9":              "/caf%C3%A9",
	}
	for target, want := range tests {
		t.Run(target, func(t *testing.T) {
			got, err := CanonicalLocalRedirect(target)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != want {
				t.Fatalf("redirect = %q, want %q", got, want)
			}
		})
	}
}

func TestCanonicalLocalRedirectNegativeOracles(t *testing.T) {
	tests := []string{
		"",
		"account",
		"https://example.com/account",
		"http://example.com/account",
		"//evil.example/account",
		"///evil.example/account",
		"/\\evil.example/account",
		"\\\\evil.example/account",
		"/%5cevil.example",
		"/%5Cevil.example",
		"/%255cevil.example",
		"/%25255cevil.example",
		"/%2f%2fevil.example",
		"/%2F%2Fevil.example",
		"/%252f%252fevil.example",
		"/%25252f%25252fevil.example",
		"/%2f%5cevil.example",
		"/%00evil",
		"/%0devil",
		"/%250aevil",
		"/safe\\path",
		"/safe?next=%5cevil",
		"/safe#%0aevil",
		"/%",
		"/safe\x7fpath",
	}
	for _, target := range tests {
		t.Run(target, func(t *testing.T) {
			if got, err := CanonicalLocalRedirect(target); !errors.Is(err, ErrInvalidRedirect) {
				t.Fatalf("redirect %q accepted as %q (error %v)", target, got, err)
			}
		})
	}
}
