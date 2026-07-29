package httpsecurity

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewOriginValidatorRejectsInvalidConfiguration(t *testing.T) {
	invalid := []string{
		"", "http://app.example", "https://", "https://user@app.example",
		"https://app.example/", "https://app.example/path", "https://app.example?x=1", "https://app.example/#x",
		"https://app.example.", "https://app.example:0", "https://app.example:65536",
		" https://app.example", "https://app.example\\@evil.example",
	}
	for _, origin := range invalid {
		t.Run(origin, func(t *testing.T) {
			if _, err := NewOriginValidator(origin); !errors.Is(err, ErrInvalidExpectedOrigin) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestOriginValidatorStateChanges(t *testing.T) {
	validator, err := NewOriginValidator("https://app.example")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		method    string
		origins   []string
		fetchSite []string
		wantErr   error
	}{
		{name: "valid post", method: http.MethodPost, origins: []string{"https://app.example"}, fetchSite: []string{"same-origin"}},
		{name: "safe metadata absent", method: http.MethodGet},
		{name: "origin missing", method: http.MethodPost, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "origin empty", method: http.MethodPost, origins: []string{""}, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "origin duplicate", method: http.MethodPost, origins: []string{"https://app.example", "https://app.example"}, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "origin comma list", method: http.MethodPost, origins: []string{"https://app.example, https://evil.example"}, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "cross origin", method: http.MethodPost, origins: []string{"https://evil.example"}, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "downgrade", method: http.MethodPost, origins: []string{"http://app.example"}, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "lookalike host", method: http.MethodPost, origins: []string{"https://app.example.evil"}, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "origin trailing slash", method: http.MethodPost, origins: []string{"https://app.example/"}, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "null origin", method: http.MethodPost, origins: []string{"null"}, fetchSite: []string{"same-origin"}, wantErr: ErrOrigin},
		{name: "fetch missing", method: http.MethodPost, origins: []string{"https://app.example"}, wantErr: ErrFetchSite},
		{name: "fetch cross site", method: http.MethodPost, origins: []string{"https://app.example"}, fetchSite: []string{"cross-site"}, wantErr: ErrFetchSite},
		{name: "fetch same site", method: http.MethodPost, origins: []string{"https://app.example"}, fetchSite: []string{"same-site"}, wantErr: ErrFetchSite},
		{name: "fetch case changed", method: http.MethodPost, origins: []string{"https://app.example"}, fetchSite: []string{"Same-Origin"}, wantErr: ErrFetchSite},
		{name: "fetch duplicate", method: http.MethodPost, origins: []string{"https://app.example"}, fetchSite: []string{"same-origin", "same-origin"}, wantErr: ErrFetchSite},
		{name: "unknown method changes", method: "CUSTOM", origins: []string{"https://app.example"}, fetchSite: []string{"same-origin"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(test.method, "https://app.example/action", nil)
			if test.origins != nil {
				req.Header["Origin"] = test.origins
			}
			if test.fetchSite != nil {
				req.Header["Sec-Fetch-Site"] = test.fetchSite
			}
			err := validator.Validate(req)
			if test.wantErr == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestOriginValidatorMiddlewareRejectsBeforeHandler(t *testing.T) {
	validator, err := NewOriginValidator("https://app.example")
	if err != nil {
		t.Fatal(err)
	}
	called := false
	handler := validator.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "https://app.example/item", nil))
	if called || recorder.Code != http.StatusForbidden {
		t.Fatalf("called = %v, status = %d", called, recorder.Code)
	}
}
