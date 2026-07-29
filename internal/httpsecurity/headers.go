package httpsecurity

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strings"
)

const (
	ContentSecurityPolicy = "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
	RequestIDHeader       = "X-Request-ID"
	StrictTransportPolicy = "max-age=31536000"
)

var fixedResponseHeaders = map[string]string{
	"X-Content-Type-Options":       "nosniff",
	"Content-Security-Policy":      ContentSecurityPolicy,
	"Cross-Origin-Resource-Policy": "same-origin",
	"Referrer-Policy":              "no-referrer",
}

// SecureHeaders enforces the package's fixed response headers and removes all
// Access-Control-* response headers. CORS is therefore disabled unless a
// deliberately configured middleware is placed outside SecureHeaders.
func SecureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fixed := fixedResponseHeaders
		if r.TLS != nil {
			fixed = make(map[string]string, len(fixedResponseHeaders)+1)
			for name, value := range fixedResponseHeaders {
				fixed[name] = value
			}
			fixed["Strict-Transport-Security"] = StrictTransportPolicy
		}
		ew, wrapped := newEnforcingResponseWriter(w, fixed, true)
		ew.enforce()
		next.ServeHTTP(wrapped, r)
		if !ew.wroteHeader {
			ew.enforce()
		}
	})
}

type enforcingResponseWriter struct {
	http.ResponseWriter
	fixed       map[string]string
	stripCORS   bool
	wroteHeader bool
}

const (
	capFlush = 1 << iota
	capHijack
	capPush
	capReadFrom
	capCloseNotify
)

type flushAdapter struct{ w *enforcingResponseWriter }
type hijackAdapter struct{ w *enforcingResponseWriter }
type pushAdapter struct{ w *enforcingResponseWriter }
type readFromAdapter struct{ w *enforcingResponseWriter }
type closeNotifyAdapter struct{ w *enforcingResponseWriter }

func (a flushAdapter) Flush() {
	a.w.WriteHeader(http.StatusOK)
	a.w.ResponseWriter.(http.Flusher).Flush()
}

func (a hijackAdapter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	a.w.enforce()
	conn, rw, err := a.w.ResponseWriter.(http.Hijacker).Hijack()
	if err == nil {
		a.w.wroteHeader = true
	}
	return conn, rw, err
}

func (a pushAdapter) Push(target string, options *http.PushOptions) error {
	return a.w.ResponseWriter.(http.Pusher).Push(target, options)
}

func (a readFromAdapter) ReadFrom(r io.Reader) (int64, error) {
	a.w.WriteHeader(http.StatusOK)
	return a.w.ResponseWriter.(io.ReaderFrom).ReadFrom(r)
}

func (a closeNotifyAdapter) CloseNotify() <-chan bool {
	return a.w.ResponseWriter.(http.CloseNotifier).CloseNotify()
}

func newEnforcingResponseWriter(w http.ResponseWriter, fixed map[string]string, stripCORS bool) (*enforcingResponseWriter, http.ResponseWriter) {
	base := &enforcingResponseWriter{
		ResponseWriter: w,
		fixed:          fixed,
		stripCORS:      stripCORS,
	}
	mask := 0
	if _, ok := w.(http.Flusher); ok {
		mask |= capFlush
	}
	if _, ok := w.(http.Hijacker); ok {
		mask |= capHijack
	}
	if _, ok := w.(http.Pusher); ok {
		mask |= capPush
	}
	if _, ok := w.(io.ReaderFrom); ok {
		mask |= capReadFrom
	}
	if _, ok := w.(http.CloseNotifier); ok {
		mask |= capCloseNotify
	}
	return base, responseWriterForCapabilities(base, mask)
}

// Each case exposes exactly the optional interfaces implemented by the
// underlying writer. A single catch-all wrapper would make type assertions
// succeed for capabilities that cannot actually be forwarded.
func responseWriterForCapabilities(w *enforcingResponseWriter, mask int) http.ResponseWriter {
	f := flushAdapter{w}
	h := hijackAdapter{w}
	p := pushAdapter{w}
	r := readFromAdapter{w}
	c := closeNotifyAdapter{w}
	switch mask {
	case 0:
		return w
	case capFlush:
		return struct {
			*enforcingResponseWriter
			flushAdapter
		}{w, f}
	case capHijack:
		return struct {
			*enforcingResponseWriter
			hijackAdapter
		}{w, h}
	case capPush:
		return struct {
			*enforcingResponseWriter
			pushAdapter
		}{w, p}
	case capReadFrom:
		return struct {
			*enforcingResponseWriter
			readFromAdapter
		}{w, r}
	case capCloseNotify:
		return struct {
			*enforcingResponseWriter
			closeNotifyAdapter
		}{w, c}
	case capFlush | capHijack:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			hijackAdapter
		}{w, f, h}
	case capFlush | capPush:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			pushAdapter
		}{w, f, p}
	case capFlush | capReadFrom:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			readFromAdapter
		}{w, f, r}
	case capFlush | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			closeNotifyAdapter
		}{w, f, c}
	case capHijack | capPush:
		return struct {
			*enforcingResponseWriter
			hijackAdapter
			pushAdapter
		}{w, h, p}
	case capHijack | capReadFrom:
		return struct {
			*enforcingResponseWriter
			hijackAdapter
			readFromAdapter
		}{w, h, r}
	case capHijack | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			hijackAdapter
			closeNotifyAdapter
		}{w, h, c}
	case capPush | capReadFrom:
		return struct {
			*enforcingResponseWriter
			pushAdapter
			readFromAdapter
		}{w, p, r}
	case capPush | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			pushAdapter
			closeNotifyAdapter
		}{w, p, c}
	case capReadFrom | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			readFromAdapter
			closeNotifyAdapter
		}{w, r, c}
	case capFlush | capHijack | capPush:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			hijackAdapter
			pushAdapter
		}{w, f, h, p}
	case capFlush | capHijack | capReadFrom:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			hijackAdapter
			readFromAdapter
		}{w, f, h, r}
	case capFlush | capHijack | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			hijackAdapter
			closeNotifyAdapter
		}{w, f, h, c}
	case capFlush | capPush | capReadFrom:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			pushAdapter
			readFromAdapter
		}{w, f, p, r}
	case capFlush | capPush | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			pushAdapter
			closeNotifyAdapter
		}{w, f, p, c}
	case capFlush | capReadFrom | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			readFromAdapter
			closeNotifyAdapter
		}{w, f, r, c}
	case capHijack | capPush | capReadFrom:
		return struct {
			*enforcingResponseWriter
			hijackAdapter
			pushAdapter
			readFromAdapter
		}{w, h, p, r}
	case capHijack | capPush | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			hijackAdapter
			pushAdapter
			closeNotifyAdapter
		}{w, h, p, c}
	case capHijack | capReadFrom | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			hijackAdapter
			readFromAdapter
			closeNotifyAdapter
		}{w, h, r, c}
	case capPush | capReadFrom | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			pushAdapter
			readFromAdapter
			closeNotifyAdapter
		}{w, p, r, c}
	case capFlush | capHijack | capPush | capReadFrom:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			hijackAdapter
			pushAdapter
			readFromAdapter
		}{w, f, h, p, r}
	case capFlush | capHijack | capPush | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			hijackAdapter
			pushAdapter
			closeNotifyAdapter
		}{w, f, h, p, c}
	case capFlush | capHijack | capReadFrom | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			hijackAdapter
			readFromAdapter
			closeNotifyAdapter
		}{w, f, h, r, c}
	case capFlush | capPush | capReadFrom | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			pushAdapter
			readFromAdapter
			closeNotifyAdapter
		}{w, f, p, r, c}
	case capHijack | capPush | capReadFrom | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			hijackAdapter
			pushAdapter
			readFromAdapter
			closeNotifyAdapter
		}{w, h, p, r, c}
	case capFlush | capHijack | capPush | capReadFrom | capCloseNotify:
		return struct {
			*enforcingResponseWriter
			flushAdapter
			hijackAdapter
			pushAdapter
			readFromAdapter
			closeNotifyAdapter
		}{w, f, h, p, r, c}
	default:
		panic("unreachable response writer capability mask")
	}
}

func (w *enforcingResponseWriter) Header() http.Header {
	w.enforce()
	return w.ResponseWriter.Header()
}

func (w *enforcingResponseWriter) WriteHeader(statusCode int) {
	if w.wroteHeader {
		return
	}
	w.enforce()
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *enforcingResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (w *enforcingResponseWriter) enforce() {
	h := w.ResponseWriter.Header()
	if w.stripCORS {
		for key := range h {
			if strings.HasPrefix(strings.ToLower(key), "access-control-") {
				delete(h, key)
			}
		}
	}
	for key, value := range w.fixed {
		setHeaderFold(h, key, value)
	}
}

func headerValuesFold(h http.Header, name string) ([]string, bool) {
	var values []string
	found := false
	for key, current := range h {
		if strings.EqualFold(key, name) {
			found = true
			values = append(values, current...)
		}
	}
	return values, found
}

func setHeaderFold(h http.Header, name, value string) {
	for key := range h {
		if strings.EqualFold(key, name) {
			delete(h, key)
		}
	}
	h[http.CanonicalHeaderKey(name)] = []string{value}
}

func singleStrictHeader(h http.Header, name string) (string, bool, error) {
	values, found := headerValuesFold(h, name)
	if !found {
		return "", false, nil
	}
	if len(values) != 1 || values[0] == "" || strings.TrimSpace(values[0]) != values[0] || strings.Contains(values[0], ",") {
		return "", true, ErrAmbiguousHeader
	}
	return values[0], true, nil
}
