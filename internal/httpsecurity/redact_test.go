package httpsecurity

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestRedactFieldsUsesStrictAllowlist(t *testing.T) {
	input := map[string]interface{}{
		"actor":         "user-1",
		"Authorization": "Bearer secret",
		"Cookie":        "session=secret",
		"api_token":     "token-secret",
		"Password":      "password-secret",
		"bootstrap-key": "bootstrap-secret",
		"arbitrary":     "apparently harmless",
		"nested": map[string]interface{}{
			"result": "must not survive an unknown parent",
		},
		"details": map[string]interface{}{
			"result":       "denied",
			"accessToken":  "nested-secret",
			"new_password": "nested-password",
			"unreviewed":   "unknown nested value",
		},
		"metadata": map[string]string{
			"target":        "resource-1",
			"refresh_token": "nested-token",
			"unknown":       "not emitted",
		},
		"items": []interface{}{
			map[string]interface{}{"reason": "invalid", "bootstrapSecret": "secret", "unknown": "drop"},
		},
		"headers": http.Header{
			"X-Request-Id": []string{"30313233343536373839616263646566"},
			"Set-Cookie":   []string{"session=secret"},
			"X-Arbitrary":  []string{"not allowlisted"},
		},
	}

	got := RedactFields(input)
	want := map[string]interface{}{
		"actor":   "user-1",
		"details": map[string]interface{}{"result": "denied"},
		"metadata": map[string]string{
			"target": "resource-1",
		},
		"items": []interface{}{
			map[string]interface{}{"reason": RedactedValue},
		},
		"headers": http.Header{"X-Request-Id": []string{"30313233343536373839616263646566"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("redacted fields:\n got: %#v\nwant: %#v", got, want)
	}
	if _, exists := input["Authorization"]; !exists {
		t.Fatal("input map was modified")
	}
}

func TestRedactFieldsClassifiesSensitiveValuesUnderSafeNames(t *testing.T) {
	input := map[string]interface{}{
		"url":     "https://files.example/share/capability-secret?download=1",
		"path":    "/share/capability-secret",
		"reason":  "authorization: Bearer abcdefghijklmnopqrstuvwxyz",
		"error":   errors.New("session abcDEF0123456789_- leaked"),
		"message": "token abcDEF0123456789_- rejected",
		"summary": "token-secret-value",
		"note":    "abcdefghijklmnopqrstuvwx",
		"details": map[string]interface{}{
			"note":   "gfp_v1_lookup_abcdefghijklmnopqrstuvwxyz012345",
			"reason": "eyJhbGciOiJIUzI1NiJ9." + "eyJzdWIiOiIxMjM0NTY3ODkwIn0.signatureSECRET",
			"error":  "harmless validation error",
			"url":    "//files.example/share/opaque-capability",
		},
		"items": []interface{}{
			"abcdefghijklMNOPQRSTUV0123456789_-",
			map[string]interface{}{"reason": "password=hunter2"},
		},
	}

	got := RedactFields(input)
	for _, key := range []string{"url", "path", "reason", "error", "message", "summary", "note"} {
		if got[key] != RedactedValue {
			t.Errorf("%s = %#v, want %q", key, got[key], RedactedValue)
		}
	}
	details := got["details"].(map[string]interface{})
	if details["note"] != RedactedValue || details["reason"] != RedactedValue || details["url"] != RedactedValue {
		t.Errorf("nested capability values were retained: %#v", details)
	}
	if details["error"] != RedactedValue {
		t.Errorf("free-text error was retained: %#v", details["error"])
	}
	items := got["items"].([]interface{})
	if items[0] != RedactedValue || items[1].(map[string]interface{})["reason"] != RedactedValue {
		t.Errorf("slice secrets were retained: %#v", items)
	}
	if serialized := strings.ToLower(renderValues(got)); strings.Contains(serialized, "capability-secret") ||
		strings.Contains(serialized, "hunter2") || strings.Contains(serialized, "signaturesecret") {
		t.Fatalf("secret material survived redaction: %s", serialized)
	}
}

func TestRedactHeadersDropsRefererAndSanitizesOrigin(t *testing.T) {
	input := http.Header{
		"Authorization": []string{"Bearer secret"},
		"Cookie":        []string{"session=secret"},
		"Referer":       []string{"https://files.example/share/capability-secret?token=secret"},
		"X-Request-Id":  []string{"30313233343536373839616263646566"},
		"Origin":        []string{"https://App.Example:8443"},
		"User-Agent":    []string{"safe-agent/1.0"},
		"X-Unknown":     []string{"must not survive"},
	}
	got := RedactHeaders(input)
	if got.Get("Authorization") != "" || got.Get("Cookie") != "" || got.Get("Referer") != "" || got.Get("X-Unknown") != "" {
		t.Fatalf("sensitive or unknown headers emitted: %#v", got)
	}
	if got.Get("Origin") != "https://app.example:8443" {
		t.Fatalf("Origin = %q", got.Get("Origin"))
	}
	if got.Get("X-Request-Id") != "30313233343536373839616263646566" {
		t.Fatalf("safe headers missing: %#v", got)
	}
	if got.Get("User-Agent") != "" {
		t.Fatalf("User-Agent was retained: %#v", got)
	}
	got["X-Request-Id"][0] = "changed"
	if input.Get("X-Request-Id") != "30313233343536373839616263646566" {
		t.Fatal("safe header values were not copied")
	}
}

func TestRedactHeadersRedactsUnsafeAllowedValues(t *testing.T) {
	input := http.Header{
		"Origin":       []string{"https://files.example/share/capability?token=secret"},
		"User-Agent":   []string{"client token abcDEF0123456789_-"},
		"X-Request-Id": []string{"../../capability-secret"},
	}
	got := RedactHeaders(input)
	for _, key := range []string{"Origin", "X-Request-Id"} {
		if got.Get(key) != RedactedValue {
			t.Errorf("%s = %q, want redacted", key, got.Get(key))
		}
	}
	if got.Get("User-Agent") != "" {
		t.Errorf("User-Agent = %q, want removed", got.Get("User-Agent"))
	}
}

func TestRedactFieldsFailsClosedForFreeTextIPAndCredentialPatterns(t *testing.T) {
	input := map[string]interface{}{
		"message":     "ordinary operational message",
		"reason":      "stable_reason_code",
		"note":        "apparently harmless note",
		"error":       errors.New("ordinary error"),
		"description": "public-looking description",
		"details":     "public-looking details",
		"summary":     "public-looking summary",
		"client_ip":   "203.0.113.42",
		"metadata": map[string]interface{}{
			"result": "api_" + "key" + "=" + "abcd1234efgh5678",
			"status": "csrf_token=abcdefghijklmnop",
			"source": "private_key signing-material-value",
			"scheme": "signing_key=abcdefghijklmnopqrstuvwxyz",
			"type":   "key_material: abcdefghijklmnopqrstuvwxyz",
		},
	}

	got := RedactFields(input)
	for _, key := range []string{"message", "reason", "note", "error", "description", "details", "summary", "client_ip"} {
		if got[key] != RedactedValue {
			t.Errorf("%s = %#v, want %q", key, got[key], RedactedValue)
		}
	}
	metadata := got["metadata"].(map[string]interface{})
	for key, value := range metadata {
		if value != RedactedValue {
			t.Errorf("metadata.%s = %#v, want %q", key, value, RedactedValue)
		}
	}
	serialized := strings.ToLower(renderValues(got))
	for _, forbidden := range []string{"203.0.113.42", "abcd1234efgh5678", "abcdefghijklmnop", "signing-material-value", "abcdefghijklmnopqrstuvwxyz"} {
		if strings.Contains(serialized, forbidden) {
			t.Fatalf("sensitive value %q survived redaction: %s", forbidden, serialized)
		}
	}
}

func TestRedactHeadersNeverRetainsUserAgent(t *testing.T) {
	for _, userAgent := range []string{
		"ordinary-client/1.0",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
		"client api_key=abcdefghijklmnopqrstuvwxyz",
	} {
		got := RedactHeaders(http.Header{"User-Agent": []string{userAgent}})
		if _, present := got["User-Agent"]; present || got.Get("User-Agent") != "" {
			t.Fatalf("User-Agent %q was retained: %#v", userAgent, got)
		}
	}
}

func TestRedactFieldsRedactsEmbeddedAndEncodedPaths(t *testing.T) {
	got := RedactFields(map[string]interface{}{
		"reason":     "download failed for /share/private-value",
		"error":      "redirect target %2F%2Fevil.example",
		"request":    "unknown field",
		"request_id": "short",
	})
	if got["reason"] != RedactedValue || got["error"] != RedactedValue || got["request_id"] != RedactedValue {
		t.Fatalf("path or invalid request ID survived: %#v", got)
	}
	if _, exists := got["request"]; exists {
		t.Fatalf("unknown field survived: %#v", got)
	}
}

func TestRedactFieldsHandlesCyclesAndPanickingErrors(t *testing.T) {
	details := map[string]interface{}{"result": "denied", "error": panickingError{}}
	details["details"] = details
	got := RedactFields(map[string]interface{}{"details": details})
	redactedDetails, ok := got["details"].(map[string]interface{})
	if !ok || redactedDetails["result"] != "denied" {
		t.Fatalf("safe data missing after cycle handling: %#v", got)
	}
	if redactedDetails["error"] != RedactedValue {
		t.Fatalf("panicking error was not safely redacted: %#v", redactedDetails)
	}
}

func TestSensitiveFieldNegativeOracles(t *testing.T) {
	for _, field := range []string{
		"authorization", "proxy-authorization", "Cookie", "Set-Cookie", "session_id",
		"TOKEN", "access_token_hash", "Password", "passwordHash", "passwd", "Referer",
		"pwd", "bootstrap", "bootstrap_secret", "clientSecret", "credential", "capabilityURL",
		"api_key", "API-Key", "csrf_token", "private_key", "signing-key", "key.material",
	} {
		t.Run(field, func(t *testing.T) {
			if !SensitiveField(field) {
				t.Fatalf("%q was not treated as sensitive", field)
			}
		})
	}
	for _, field := range []string{"actor", "action", "request_id", "target", "result", "reason"} {
		if SensitiveField(field) {
			t.Fatalf("safe field %q was treated as sensitive", field)
		}
	}
}

func renderValues(value interface{}) string {
	switch current := value.(type) {
	case string:
		return current
	case error:
		return current.Error()
	case map[string]interface{}:
		var result strings.Builder
		for key, item := range current {
			result.WriteString(key)
			result.WriteString(renderValues(item))
		}
		return result.String()
	case []interface{}:
		var result strings.Builder
		for _, item := range current {
			result.WriteString(renderValues(item))
		}
		return result.String()
	default:
		return ""
	}
}

type panickingError struct{}

func (panickingError) Error() string { panic("unsafe Error method") }
