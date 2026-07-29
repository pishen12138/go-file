package httpsecurity

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"sync"
)

type requestIDContextKey struct{}

// RequestIDMiddleware generates a fresh 128-bit request ID from random for
// every request. Any inbound X-Request-ID value is replaced and never trusted.
// Access to random is serialized so deterministic test readers need not be
// concurrency-safe.
func RequestIDMiddleware(random io.Reader) func(http.Handler) http.Handler {
	var mu sync.Mutex
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if random == nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}
			var raw [16]byte
			mu.Lock()
			_, err := io.ReadFull(random, raw[:])
			mu.Unlock()
			if err != nil {
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				return
			}

			id := hex.EncodeToString(raw[:])
			ctx := context.WithValue(r.Context(), requestIDContextKey{}, id)
			r = r.Clone(ctx)
			setHeaderFold(r.Header, RequestIDHeader, id)

			ew, wrapped := newEnforcingResponseWriter(w, map[string]string{RequestIDHeader: id}, false)
			ew.enforce()
			next.ServeHTTP(wrapped, r)
			if !ew.wroteHeader {
				ew.enforce()
			}
		})
	}
}

// RequestIDFromContext returns the server-generated request ID, if present.
func RequestIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(requestIDContextKey{}).(string)
	return id, ok && id != ""
}

// Middleware combines fixed response headers and server-generated request IDs.
func Middleware(random io.Reader) func(http.Handler) http.Handler {
	requestIDs := RequestIDMiddleware(random)
	return func(next http.Handler) http.Handler {
		return SecureHeaders(requestIDs(next))
	}
}
