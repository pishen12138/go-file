//go:build browser_e2e

package secureapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
)

func TestSQLiteChromiumKeyboard(t *testing.T) {
	if os.Getenv("BROWSER_BIN") == "" {
		t.Fatal("BROWSER_BIN is required")
	}
	for _, transport := range []string{"http", "https"} {
		for _, size := range []string{"1280,900", "390,844"} {
			t.Run(transport+"/"+size, func(t *testing.T) {
				listener, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				defer listener.Close()
				stack := newSQLiteIntegrationStackForHost(t, transport == "http", false, listener.Addr().String(), time.Now)
				var rateOffset atomic.Int64
				requestClock := func() time.Time { return time.Now().Add(time.Duration(rateOffset.Load())) }
				limiter, err := newLocalRateLimiter(requestClock, defaultRateLimitEntries)
				if err != nil {
					t.Fatal(err)
				}
				policy, err := httpsecurity.NewHostPolicy(httpsecurity.HostPolicyAllowlist, []string{listener.Addr().String()})
				if err != nil {
					t.Fatal(err)
				}
				proxy, err := httpsecurity.NewTrustedProxyEvaluator(nil)
				if err != nil {
					t.Fatal(err)
				}
				stack.handler, err = New(Options{Auth: stack.manager, Intake: stack.intakeService, HostPolicy: policy, TrustedProxyEvaluator: proxy,
					RateLimiter: limiter, Clock: requestClock, RequestIDRandom: rand.Reader, MaxUploadBytes: sqliteIntegrationMaxFile, HTTPAccessFull: transport == "http", Ready: stack.intakeService.CheckReady})
				if err != nil {
					t.Fatal(err)
				}
				var posts atomic.Int64
				release := make(chan struct{})
				var releaseOnce sync.Once
				defer releaseOnce.Do(func() { close(release) })
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/assets/keyboard-gate" {
						if r.URL.RawQuery == "release" {
							releaseOnce.Do(func() { close(release) })
						}
						_ = json.NewEncoder(w).Encode(posts.Load())
						return
					}
					if r.URL.Path == "/assets/keyboard-history" {
						cookieName := authn.SessionCookieName
						if transport == "http" {
							cookieName = authn.InsecureHTTPSessionCookieName
						}
						cookie, err := r.Cookie(cookieName)
						if err != nil {
							http.Error(w, "session required", 401)
							return
						}
						audit := authn.AuditMetadata{RequestID: "keyboard-history", Source: authn.SourceWeb}
						session, err := stack.manager.AuthenticateSession(r.Context(), cookie.Value, audit, authn.BrowserBinding{Origin: transport + "://" + r.Host})
						if err != nil {
							http.Error(w, "session invalid", 401)
							return
						}
						folder, err := stack.manager.GetRootFolder(r.Context(), session.Actor)
						if err != nil {
							http.Error(w, "root missing", 500)
							return
						}
						for i := 0; i < 21; i++ {
							if _, err := stack.manager.CreateShareV2(r.Context(), session.Actor, authn.CreateShareV2Request{TargetType: authn.ShareV2TargetFolder, TargetID: folder.ID, ExpiresAt: time.Now().Add(time.Hour), Audit: audit}); err != nil {
								http.Error(w, "history failed", 500)
								return
							}
						}
						w.WriteHeader(http.StatusNoContent)
						// Refill only the HTTP limiter after history navigation; the
						// authentication/database clocks remain real time.
						rateOffset.Add(int64(time.Minute))
						return
					}
					if r.Method == http.MethodPost && r.URL.Path == "/api/v1/shares" {
						posts.Add(1)
						rateOffset.Add(int64(time.Minute))
						select {
						case <-release:
						case <-r.Context().Done():
							return
						}
						response := httptest.NewRecorder()
						stack.handler.ServeHTTP(response, r)
						t.Logf("keyboard Share create HTTP status=%d", response.Code)
						for key, values := range response.Header() {
							w.Header()[key] = values
						}
						w.WriteHeader(response.Code)
						_, _ = w.Write(response.Body.Bytes())
						return
					}
					stack.handler.ServeHTTP(w, r)
				})
				server := httptest.NewUnstartedServer(handler)
				server.Listener.Close()
				server.Listener = listener
				pin := ""
				if transport == "https" {
					server.StartTLS()
					sum := sha256.Sum256(server.Certificate().RawSubjectPublicKeyInfo)
					pin = base64.StdEncoding.EncodeToString(sum[:])
				} else {
					server.Start()
				}
				defer func() { releaseOnce.Do(func() { close(release) }); server.Close() }()
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--experimental-websocket", "testdata/keyboard-e2e.mjs", server.URL, size, t.TempDir())
				cmd.Env = append(os.Environ(), "GFP_SETUP_TOKEN="+base64.RawURLEncoding.EncodeToString(stack.bootstrapSecret), "GFP_TEST_TLS_SPKI="+pin)
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("keyboard browser: %v: %s", err, output)
				} else {
					t.Log(string(output))
				}
				if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
					t.Fatal(err)
				}
				if posts.Load() != 1 {
					t.Fatalf("Share creation POST count: %d", posts.Load())
				}
			})
		}
	}
}
