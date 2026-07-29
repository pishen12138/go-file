package httpsecurity

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireJSONContentType(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		valid  bool
	}{
		{name: "exact", values: []string{"application/json"}, valid: true},
		{name: "utf8", values: []string{"application/json; charset=utf-8"}, valid: true},
		{name: "case insensitive charset", values: []string{"application/json; charset=UTF-8"}, valid: true},
		{name: "missing"},
		{name: "empty", values: []string{""}},
		{name: "wrong", values: []string{"text/plain"}},
		{name: "suffix", values: []string{"application/problem+json"}},
		{name: "extra parameter", values: []string{"application/json; profile=x"}},
		{name: "wrong charset", values: []string{"application/json; charset=iso-8859-1"}},
		{name: "comma joined", values: []string{"application/json, text/plain"}},
		{name: "duplicate", values: []string{"application/json", "application/json"}},
		{name: "malformed", values: []string{"application/json; charset"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			if test.values != nil {
				req.Header["Content-Type"] = test.values
			}
			err := RequireJSONContentType(req)
			if test.valid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !test.valid && !errors.Is(err, ErrJSONContentType) {
				t.Fatalf("error = %v, want ErrJSONContentType", err)
			}
		})
	}
}

func TestDecodeJSONBody(t *testing.T) {
	type payload struct {
		Name string                 `json:"name"`
		Meta map[string]interface{} `json:"meta"`
	}
	tests := []struct {
		name    string
		body    string
		limit   int64
		want    string
		wantErr error
	}{
		{name: "valid", body: `{"name":"safe"}`, limit: 64, want: "safe"},
		{name: "empty", body: "", limit: 64, wantErr: ErrJSONBodyEmpty},
		{name: "whitespace", body: " \r\n\t", limit: 64, wantErr: ErrJSONBodyEmpty},
		{name: "unknown field", body: `{"name":"safe","admin":true}`, limit: 64, wantErr: errors.New("unknown")},
		{name: "duplicate field", body: `{"name":"first","name":"second"}`, limit: 64, wantErr: ErrJSONDuplicateField},
		{name: "case variant field", body: `{"name":"first","Name":"second"}`, limit: 64, wantErr: ErrJSONDuplicateField},
		{name: "case variant only", body: `{"Name":"second"}`, limit: 64, wantErr: errors.New("unknown")},
		{name: "nested duplicate field", body: `{"name":"safe","meta":{"x":1,"X":2}}`, limit: 64, wantErr: ErrJSONDuplicateField},
		{name: "multiple values", body: `{"name":"one"} {"name":"two"}`, limit: 64, wantErr: ErrJSONMultipleValues},
		{name: "trailing invalid", body: `{"name":"one"} x`, limit: 64, wantErr: errors.New("invalid")},
		{name: "too large", body: `{"name":"safe"}`, limit: 8, wantErr: ErrJSONBodyTooLarge},
		{name: "invalid limit zero", body: `{}`, limit: 0, wantErr: ErrInvalidJSONLimit},
		{name: "invalid limit negative", body: `{}`, limit: -1, wantErr: ErrInvalidJSONLimit},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			var got payload
			err := DecodeJSONBody(req, &got, test.limit)
			if test.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got.Name != test.want {
					t.Fatalf("name = %q, want %q", got.Name, test.want)
				}
				return
			}
			if errors.Is(test.wantErr, ErrJSONBodyEmpty) || errors.Is(test.wantErr, ErrJSONMultipleValues) || errors.Is(test.wantErr, ErrJSONDuplicateField) || errors.Is(test.wantErr, ErrJSONBodyTooLarge) || errors.Is(test.wantErr, ErrInvalidJSONLimit) {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("error = %v, want %v", err, test.wantErr)
				}
			} else if err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestDecodeJSONBodyRejectsWrongContentTypeBeforeReading(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"safe"}`))
	req.Header.Set("Content-Type", "text/plain")
	var dst map[string]interface{}
	if err := DecodeJSONBody(req, &dst, 64); !errors.Is(err, ErrJSONContentType) {
		t.Fatalf("error = %v", err)
	}
}
