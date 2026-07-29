package httpsecurity

import (
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	RedactedValue     = "[REDACTED]"
	maxRedactionDepth = 8
)

var (
	safeAuditFields = map[string]struct{}{
		"action": {}, "actor": {}, "after": {}, "aftersummary": {},
		"authmethod": {}, "before": {}, "beforesummary": {}, "clientip": {},
		"context": {}, "description": {}, "details": {}, "error": {},
		"errors": {}, "fields": {}, "headers": {}, "id": {}, "item": {},
		"items": {}, "message": {}, "metadata": {}, "method": {}, "name": {},
		"note": {}, "origin": {}, "path": {}, "reason": {}, "requestid": {},
		"result": {}, "scheme": {}, "source": {}, "sourcechannel": {},
		"status": {}, "statuscode": {}, "summary": {}, "target": {}, "time": {},
		"timestamp": {}, "type": {}, "url": {}, "utctime": {},
	}
	safeAuditHeaders = map[string]struct{}{
		"accept": {}, "contentlength": {}, "contenttype": {}, "origin": {},
		"secfetchsite": {}, "xrequestid": {},
	}
	freeTextFields = map[string]struct{}{
		"aftersummary": {}, "beforesummary": {}, "context": {},
		"description": {}, "details": {}, "error": {}, "errors": {},
		"message": {}, "note": {}, "reason": {}, "summary": {},
	}
	credentialAssignment = regexp.MustCompile(`(?i)(?:authorization|cookie|session(?:id)?|token|password|passwd|pwd|bootstrap|credential|secret|api[\s_.-]*key|csrf(?:[\s_.-]*token)?|private[\s_.-]*key|signing[\s_.-]*key|key[\s_.-]*material)\s*[:=]\s*[^\s,;]+`)
	credentialScheme     = regexp.MustCompile(`(?i)(?:^|\s)(?:bearer|basic|digest)\s+\S+`)
	credentialFollowing  = regexp.MustCompile(`(?i)(?:session(?:id)?|token|bootstrap|secret|api[\s_.-]*key|csrf(?:[\s_.-]*token)?|private[\s_.-]*key|signing[\s_.-]*key|key[\s_.-]*material)\s+["']?[A-Za-z0-9._~+/=-]{8,}`)
	credentialLabel      = regexp.MustCompile(`(?i)(?:session(?:id)?|token|bootstrap|secret|api[\s_.-]*key|csrf(?:[\s_.-]*token)?|private[\s_.-]*key|signing[\s_.-]*key|key[\s_.-]*material)[-_.:]+[A-Za-z0-9._~+/=-]{4,}`)
	jwtValue             = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}(?:$|[^A-Za-z0-9_-])`)
	knownTokenValue      = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])gfp_v[0-9]+_[A-Za-z0-9_-]+_[A-Za-z0-9_-]+`)
	encodedURLDelimiter  = regexp.MustCompile(`(?i)%(?:2f|3f|23|5c)`)
	uuidValue            = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

// RedactFields returns a strict-allowlist copy suitable for audit logging.
// Unknown names and unsupported types are omitted. Allowed fields are still
// value-classified so secrets are not retained merely because their key is safe.
func RedactFields(fields map[string]interface{}) map[string]interface{} {
	if fields == nil {
		return nil
	}
	return redactNestedFields(fields, 0)
}

func redactNestedFields(fields map[string]interface{}, depth int) map[string]interface{} {
	redacted := make(map[string]interface{}, len(fields))
	for key, value := range fields {
		normalized := normalizeFieldName(key)
		if SensitiveField(key) || !allowedName(safeAuditFields, normalized) {
			continue
		}
		if safe, ok := redactValue(normalized, value, depth); ok {
			redacted[key] = safe
		}
	}
	return redacted
}

// RedactHeaders returns a strict-allowlist copy of non-credential request
// metadata. Referer is always dropped rather than retaining a capability path.
func RedactHeaders(headers http.Header) http.Header {
	if headers == nil {
		return nil
	}
	redacted := make(http.Header, len(headers))
	for key, values := range headers {
		normalized := normalizeFieldName(key)
		if SensitiveField(key) || !allowedName(safeAuditHeaders, normalized) {
			continue
		}
		safeValues := make([]string, 0, len(values))
		for _, value := range values {
			safe, ok := sanitizeString(normalized, value)
			if !ok {
				continue
			}
			safeValues = append(safeValues, safe)
		}
		if len(safeValues) != 0 {
			redacted[key] = safeValues
		}
	}
	return redacted
}

// SensitiveField recognizes credential and capability fields independent of
// case and separators. Referer is sensitive because it can contain a complete
// capability URL.
func SensitiveField(name string) bool {
	value := normalizeFieldName(name)
	for _, term := range []string{
		"authorization", "cookie", "session", "token", "password", "passwd",
		"bootstrap", "credential", "secret", "capability", "referer", "referrer",
		"apikey", "csrf", "privatekey", "signingkey", "keymaterial",
	} {
		if strings.Contains(value, term) {
			return true
		}
	}
	return value == "pwd"
}

func normalizeFieldName(name string) string {
	var normalized strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			normalized.WriteRune(r)
		}
	}
	return normalized.String()
}

func allowedName(allowlist map[string]struct{}, name string) bool {
	_, ok := allowlist[name]
	return ok
}

func redactValue(field string, value interface{}, depth int) (interface{}, bool) {
	if depth > maxRedactionDepth {
		return nil, false
	}
	if field == "clientip" {
		if value == nil {
			return nil, true
		}
		return RedactedValue, true
	}
	switch current := value.(type) {
	case nil:
		return nil, true
	case string:
		return sanitizeString(field, current)
	case error:
		return RedactedValue, true
	case bool:
		return current, true
	case int:
		return current, true
	case int8:
		return current, true
	case int16:
		return current, true
	case int32:
		return current, true
	case int64:
		return current, true
	case uint:
		return current, true
	case uint8:
		return current, true
	case uint16:
		return current, true
	case uint32:
		return current, true
	case uint64:
		return current, true
	case float32:
		if math.IsNaN(float64(current)) || math.IsInf(float64(current), 0) {
			return nil, false
		}
		return current, true
	case float64:
		if math.IsNaN(current) || math.IsInf(current, 0) {
			return nil, false
		}
		return current, true
	case json.Number:
		if _, err := current.Int64(); err == nil {
			return current, true
		}
		if parsed, err := current.Float64(); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
			return current, true
		}
		return nil, false
	case time.Time:
		return current.UTC(), true
	case net.IP:
		if current == nil {
			return nil, false
		}
		return RedactedValue, true
	case map[string]interface{}:
		return redactNestedFields(current, depth+1), true
	case map[string]string:
		return redactStringFields(current, depth+1), true
	case http.Header:
		return RedactHeaders(current), true
	case []interface{}:
		return redactSlice(field, current, depth+1), true
	case []string:
		return redactStringSlice(field, current), true
	default:
		return nil, false
	}
}

func redactStringFields(fields map[string]string, depth int) map[string]string {
	redacted := make(map[string]string, len(fields))
	for key, value := range fields {
		normalized := normalizeFieldName(key)
		if SensitiveField(key) || !allowedName(safeAuditFields, normalized) {
			continue
		}
		if depth <= maxRedactionDepth {
			safe, ok := sanitizeString(normalized, value)
			if !ok {
				continue
			}
			redacted[key] = safe
		}
	}
	return redacted
}

func redactSlice(field string, values []interface{}, depth int) []interface{} {
	redacted := make([]interface{}, 0, len(values))
	for _, value := range values {
		if safe, ok := redactValue(field, value, depth); ok {
			redacted = append(redacted, safe)
		}
	}
	return redacted
}

func redactStringSlice(field string, values []string) []string {
	redacted := make([]string, 0, len(values))
	for _, value := range values {
		if safe, ok := sanitizeString(field, value); ok {
			redacted = append(redacted, safe)
		}
	}
	return redacted
}

func sanitizeString(field, value string) (string, bool) {
	if allowedName(freeTextFields, field) || field == "clientip" {
		return RedactedValue, true
	}
	if field == "requestid" || field == "xrequestid" {
		if safeRequestID(value) {
			return value, true
		}
		return RedactedValue, true
	}
	if field == "url" || field == "path" {
		return RedactedValue, true
	}
	if field == "origin" {
		if origin, ok := sanitizeOrigin(value); ok {
			return origin, true
		}
		return RedactedValue, true
	}
	if unsafeString(value) {
		return RedactedValue, true
	}
	return value, true
}

func unsafeString(value string) bool {
	if containsControl(value) || credentialAssignment.MatchString(value) ||
		credentialScheme.MatchString(value) || credentialFollowing.MatchString(value) ||
		credentialLabel.MatchString(value) || jwtValue.MatchString(value) ||
		knownTokenValue.MatchString(value) || encodedURLDelimiter.MatchString(value) {
		return true
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	if strings.Contains(trimmed, "://") || strings.HasPrefix(trimmed, "//") ||
		strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") ||
		strings.ContainsAny(trimmed, "?#") {
		return true
	}
	for _, word := range strings.FieldsFunc(trimmed, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("\"'(),;:[]{}", r)
	}) {
		if strings.HasPrefix(word, "/") || strings.HasPrefix(word, "\\") {
			return true
		}
		if opaqueCredential(word) {
			return true
		}
	}
	return false
}

func safeRequestID(value string) bool {
	if len(value) != 32 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'a' && c <= 'f') || (c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

func sanitizeOrigin(value string) (string, bool) {
	if value == "" || strings.TrimSpace(value) != value || containsControl(value) || strings.Contains(value, "\\") {
		return "", false
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.Opaque != "" || (u.Path != "" && u.Path != "/") ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", false
	}
	hostname := strings.ToLower(u.Hostname())
	if hostname == "" || strings.HasSuffix(hostname, ".") || !isASCII(hostname) {
		return "", false
	}
	for _, label := range strings.Split(hostname, ".") {
		if opaqueCredential(label) {
			return "", false
		}
	}
	host := hostname
	if strings.Contains(hostname, ":") {
		host = "[" + hostname + "]"
	}
	if port := u.Port(); port != "" {
		if !validPort(port) {
			return "", false
		}
		host = net.JoinHostPort(hostname, port)
	}
	return strings.ToLower(u.Scheme) + "://" + host, true
}

func opaqueCredential(value string) bool {
	value = strings.Trim(value, ".")
	if len(value) < 20 || uuidValue.MatchString(value) {
		return false
	}
	frequencies := make(map[byte]int)
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c >= 'a' && c <= 'z':
		case c >= 'A' && c <= 'Z':
		case c >= '0' && c <= '9':
		case strings.ContainsRune("-_~+/=.", rune(c)):
		default:
			return false
		}
		frequencies[c]++
	}
	if len(value) >= 32 || len(frequencies) < 8 {
		return len(value) >= 32
	}
	entropy := 0.0
	for _, count := range frequencies {
		p := float64(count) / float64(len(value))
		entropy -= p * math.Log2(p)
	}
	return entropy >= 3.25
}
