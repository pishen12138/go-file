package httpsecurity

import (
	"net/http"
)

// ParseBearerAuthorization parses exactly one Authorization header in the
// form "Bearer <token>". Scheme case, whitespace, and token grammar are strict.
// Query, cookie, and form credentials are intentionally outside this helper.
func ParseBearerAuthorization(r *http.Request) (string, error) {
	values, found := headerValuesFold(r.Header, "Authorization")
	if !found || len(values) != 1 {
		return "", ErrAuthorization
	}
	value := values[0]
	const prefix = "Bearer "
	if len(value) <= len(prefix) || value[:len(prefix)] != prefix {
		return "", ErrAuthorization
	}
	token := value[len(prefix):]
	if !validBearerToken(token) {
		return "", ErrAuthorization
	}
	return token, nil
}

func validBearerToken(token string) bool {
	padding := false
	data := false
	for i := 0; i < len(token); i++ {
		c := token[i]
		if c == '=' {
			if !data {
				return false
			}
			padding = true
			continue
		}
		if padding {
			return false
		}
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			data = true
			continue
		}
		switch c {
		case '-', '.', '_', '~', '+', '/':
			data = true
			continue
		default:
			return false
		}
	}
	return data
}
