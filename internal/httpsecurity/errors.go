package httpsecurity

import "errors"

var (
	ErrAmbiguousHeader       = errors.New("ambiguous HTTP header")
	ErrJSONContentType       = errors.New("content type must be application/json")
	ErrJSONBodyEmpty         = errors.New("JSON body is empty")
	ErrJSONBodyTooLarge      = errors.New("JSON body exceeds limit")
	ErrJSONMultipleValues    = errors.New("JSON body must contain exactly one value")
	ErrJSONDuplicateField    = errors.New("JSON body contains a duplicate field")
	ErrInvalidJSONLimit      = errors.New("JSON body limit must be positive")
	ErrInvalidRedirect       = errors.New("invalid local redirect")
	ErrInvalidExpectedOrigin = errors.New("expected origin must be an HTTPS origin")
	ErrOrigin                = errors.New("request origin is not allowed")
	ErrFetchSite             = errors.New("Sec-Fetch-Site must be same-origin")
	ErrAuthorization         = errors.New("invalid bearer authorization")
	ErrInvalidProxyCIDR      = errors.New("invalid trusted proxy CIDR")
	ErrRemoteAddress         = errors.New("invalid remote address")
	ErrForwardedHeader       = errors.New("invalid forwarded header")
	ErrInvalidAuthority      = errors.New("invalid request authority")
	ErrHostNotAllowed        = errors.New("request host is not allowed")
	ErrInvalidHostPolicy     = errors.New("invalid host policy")
)
