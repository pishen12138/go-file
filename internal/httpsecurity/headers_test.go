package httpsecurity

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSecureHeadersEnforcedAndCORSDisabled(t *testing.T) {
	handler := SecureHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Content-Type-Options", "wrong")
		w.Header().Set("Content-Security-Policy", "wrong")
		w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
		w.Header().Set("Referrer-Policy", "unsafe-url")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header()["access-control-allow-credentials"] = []string{"true"}
		w.WriteHeader(http.StatusNoContent)
	}))

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	want := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"Content-Security-Policy":      "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Referrer-Policy":              "no-referrer",
	}
	for name, value := range want {
		if got := recorder.Header().Values(name); len(got) != 1 || got[0] != value {
			t.Errorf("%s = %q, want exactly %q", name, got, value)
		}
	}
	for name := range recorder.Header() {
		if len(name) >= len("Access-Control-") && name[:len("Access-Control-")] == "Access-Control-" {
			t.Errorf("CORS response header was emitted: %s", name)
		}
	}
}

func TestSecureHeadersAppliedWithoutBody(t *testing.T) {
	recorder := httptest.NewRecorder()
	SecureHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(
		recorder,
		httptest.NewRequest(http.MethodGet, "/", nil),
	)
	if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
}

func TestSecureHeadersAppliesHSTSOnlyToDirectTLS(t *testing.T) {
	handler := SecureHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, test := range []struct {
		name, target, want string
	}{
		{name: "TLS", target: "https://app.example/", want: StrictTransportPolicy},
		{name: "plaintext", target: "http://app.example/"},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.target, nil))
			if got := recorder.Header().Get("Strict-Transport-Security"); got != test.want {
				t.Fatalf("Strict-Transport-Security = %q, want %q", got, test.want)
			}
		})
	}
}

func TestRequestIDReplacesAttackerValues(t *testing.T) {
	random := bytes.NewReader([]byte("0123456789abcdef"))
	handler := RequestIDMiddleware(random)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := RequestIDFromContext(r.Context())
		if !ok {
			t.Fatal("request ID missing from context")
		}
		if got := r.Header.Values(RequestIDHeader); len(got) != 1 || got[0] != id {
			t.Errorf("request header = %q, context ID = %q", got, id)
		}
		w.Header().Set(RequestIDHeader, "handler-injected")
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header[RequestIDHeader] = []string{"attacker", "attacker-two"}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	const want = "30313233343536373839616263646566"
	if got := recorder.Header().Values(RequestIDHeader); len(got) != 1 || got[0] != want {
		t.Fatalf("response request ID = %q, want exactly %q", got, want)
	}
}

func TestRequestIDReaderFailureFailsClosed(t *testing.T) {
	for name, reader := range map[string]interface {
		Read([]byte) (int, error)
	}{
		"nil":   nil,
		"error": errorReader{},
	} {
		t.Run(name, func(t *testing.T) {
			var called bool
			handler := RequestIDMiddleware(reader)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				called = true
			}))
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
			if called {
				t.Fatal("downstream handler was called")
			}
			if recorder.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d", recorder.Code)
			}
			if got := recorder.Header().Get(RequestIDHeader); got != "" {
				t.Fatalf("untrusted request ID emitted: %q", got)
			}
		})
	}
}

func TestRequestIDReaderUseIsSerialized(t *testing.T) {
	reader := &concurrencyDetectingReader{}
	handler := RequestIDMiddleware(reader)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	const requests = 32
	var wg sync.WaitGroup
	wg.Add(requests)
	for i := 0; i < requests; i++ {
		go func() {
			defer wg.Done()
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		}()
	}
	wg.Wait()
	if atomic.LoadInt32(&reader.concurrent) != 0 {
		t.Fatal("injected reader was used concurrently")
	}
}

func TestMiddlewarePreservesOptionalResponseWriterCapabilities(t *testing.T) {
	tests := []struct {
		name   string
		invoke func(t *testing.T, w http.ResponseWriter)
		check  func(t *testing.T, w *capabilityResponseWriter)
	}{
		{
			name: "flusher",
			invoke: func(t *testing.T, w http.ResponseWriter) {
				flusher, ok := w.(http.Flusher)
				if !ok {
					t.Fatal("http.Flusher was not preserved")
				}
				flusher.Flush()
			},
			check: func(t *testing.T, w *capabilityResponseWriter) {
				if !w.flushed {
					t.Fatal("Flush did not reach the underlying writer")
				}
			},
		},
		{
			name: "hijacker",
			invoke: func(t *testing.T, w http.ResponseWriter) {
				hijacker, ok := w.(http.Hijacker)
				if !ok {
					t.Fatal("http.Hijacker was not preserved")
				}
				conn, rw, err := hijacker.Hijack()
				if err != nil || conn == nil || rw == nil {
					t.Fatalf("Hijack returned conn=%v rw=%v err=%v", conn, rw, err)
				}
				_ = conn.Close()
			},
			check: func(t *testing.T, w *capabilityResponseWriter) {
				if !w.hijacked {
					t.Fatal("Hijack did not reach the underlying writer")
				}
			},
		},
		{
			name: "reader from",
			invoke: func(t *testing.T, w http.ResponseWriter) {
				readerFrom, ok := w.(io.ReaderFrom)
				if !ok {
					t.Fatal("io.ReaderFrom was not preserved")
				}
				if n, err := readerFrom.ReadFrom(&plainReader{data: []byte("streamed")}); err != nil || n != 8 {
					t.Fatalf("ReadFrom = %d, %v", n, err)
				}
			},
			check: func(t *testing.T, w *capabilityResponseWriter) {
				if !w.readFrom || w.body.String() != "streamed" {
					t.Fatalf("ReadFrom did not reach underlying writer: called=%v body=%q", w.readFrom, w.body.String())
				}
			},
		},
		{
			name: "pusher",
			invoke: func(t *testing.T, w http.ResponseWriter) {
				pusher, ok := w.(http.Pusher)
				if !ok {
					t.Fatal("http.Pusher was not preserved")
				}
				if err := pusher.Push("/asset", nil); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, w *capabilityResponseWriter) {
				if w.pushed != "/asset" {
					t.Fatalf("pushed target = %q", w.pushed)
				}
			},
		},
		{
			name: "close notifier",
			invoke: func(t *testing.T, w http.ResponseWriter) {
				notifier, ok := w.(http.CloseNotifier)
				if !ok || notifier.CloseNotify() == nil {
					t.Fatal("http.CloseNotifier was not preserved")
				}
			},
			check: func(t *testing.T, w *capabilityResponseWriter) {},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			underlying := newCapabilityResponseWriter()
			handler := Middleware(bytes.NewReader([]byte("0123456789abcdef")))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				test.invoke(t, w)
			}))
			handler.ServeHTTP(underlying, httptest.NewRequest(http.MethodGet, "/", nil))
			test.check(t, underlying)
			assertMiddlewareHeaders(t, underlying.Header())
			if underlying.peer != nil {
				_ = underlying.peer.Close()
			}
		})
	}
}

func TestMiddlewareDoesNotClaimUnsupportedCapabilities(t *testing.T) {
	underlying := &minimalResponseWriter{header: make(http.Header)}
	handler := Middleware(bytes.NewReader([]byte("0123456789abcdef")))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, ok := w.(http.Flusher); ok {
			t.Error("claimed unsupported http.Flusher")
		}
		if _, ok := w.(http.Hijacker); ok {
			t.Error("claimed unsupported http.Hijacker")
		}
		if _, ok := w.(http.Pusher); ok {
			t.Error("claimed unsupported http.Pusher")
		}
		if _, ok := w.(io.ReaderFrom); ok {
			t.Error("claimed unsupported io.ReaderFrom")
		}
		if _, ok := w.(http.CloseNotifier); ok {
			t.Error("claimed unsupported http.CloseNotifier")
		}
	}))
	handler.ServeHTTP(underlying, httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestMiddlewarePreservesOnlySupportedCapability(t *testing.T) {
	underlying := &flusherOnlyResponseWriter{
		minimalResponseWriter: minimalResponseWriter{header: make(http.Header)},
	}
	handler := Middleware(bytes.NewReader([]byte("0123456789abcdef")))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("http.Flusher was not preserved")
		}
		flusher.Flush()
		if _, ok := w.(http.Hijacker); ok {
			t.Error("claimed unsupported http.Hijacker")
		}
		if _, ok := w.(http.Pusher); ok {
			t.Error("claimed unsupported http.Pusher")
		}
		if _, ok := w.(io.ReaderFrom); ok {
			t.Error("claimed unsupported io.ReaderFrom")
		}
		if _, ok := w.(http.CloseNotifier); ok {
			t.Error("claimed unsupported http.CloseNotifier")
		}
	}))
	handler.ServeHTTP(underlying, httptest.NewRequest(http.MethodGet, "/", nil))
	if !underlying.flushed {
		t.Fatal("Flush did not reach the underlying writer")
	}
	assertMiddlewareHeaders(t, underlying.Header())
}

func assertMiddlewareHeaders(t *testing.T, header http.Header) {
	t.Helper()
	want := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"Content-Security-Policy":      ContentSecurityPolicy,
		"Cross-Origin-Resource-Policy": "same-origin",
		"Referrer-Policy":              "no-referrer",
		"X-Request-Id":                 "30313233343536373839616263646566",
	}
	for key, value := range want {
		if got := header.Get(key); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) {
	return 0, errors.New("random unavailable")
}

type concurrencyDetectingReader struct {
	active     int32
	concurrent int32
}

type minimalResponseWriter struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (w *minimalResponseWriter) Header() http.Header { return w.header }

func (w *minimalResponseWriter) WriteHeader(status int) { w.status = status }

func (w *minimalResponseWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.body.Write(p)
}

type capabilityResponseWriter struct {
	minimalResponseWriter
	flushed  bool
	hijacked bool
	readFrom bool
	pushed   string
	notify   chan bool
	peer     net.Conn
}

type flusherOnlyResponseWriter struct {
	minimalResponseWriter
	flushed bool
}

func (w *flusherOnlyResponseWriter) Flush() { w.flushed = true }

func newCapabilityResponseWriter() *capabilityResponseWriter {
	return &capabilityResponseWriter{
		minimalResponseWriter: minimalResponseWriter{header: make(http.Header)},
		notify:                make(chan bool),
	}
}

func (w *capabilityResponseWriter) Flush() { w.flushed = true }

func (w *capabilityResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	server, client := net.Pipe()
	w.peer = client
	w.hijacked = true
	return server, bufio.NewReadWriter(bufio.NewReader(server), bufio.NewWriter(server)), nil
}

func (w *capabilityResponseWriter) Push(target string, _ *http.PushOptions) error {
	w.pushed = target
	return nil
}

func (w *capabilityResponseWriter) ReadFrom(r io.Reader) (int64, error) {
	w.readFrom = true
	return io.Copy(&w.body, r)
}

func (w *capabilityResponseWriter) CloseNotify() <-chan bool { return w.notify }

type plainReader struct {
	data []byte
}

func (r *plainReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func (r *concurrencyDetectingReader) Read(p []byte) (int, error) {
	if atomic.AddInt32(&r.active, 1) != 1 {
		atomic.StoreInt32(&r.concurrent, 1)
	}
	for i := range p {
		p[i] = byte(i)
	}
	atomic.AddInt32(&r.active, -1)
	return len(p), nil
}
