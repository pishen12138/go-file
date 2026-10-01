//go:build browser_e2e

package secureapp

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-file/internal/authn"
)

// Run with BROWSER_BIN=/usr/bin/chromium go test -tags=browser_e2e ./internal/secureapp -run TestSQLiteChromiumRealServer.
func TestSQLiteChromiumRealServer(t *testing.T) {
	for _, size := range []string{"1280,900", "390,844"} {
		t.Run(size, func(t *testing.T) { testSQLiteChromiumRealServer(t, size) })
	}
}

func testSQLiteChromiumRealServer(t *testing.T, size string) {
	browser := os.Getenv("BROWSER_BIN")
	if browser == "" {
		t.Fatal("BROWSER_BIN is required")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	origin := "http://" + listener.Addr().String()
	var offset atomic.Int64
	stack := newSQLiteIntegrationStackForHost(t, true, false, listener.Addr().String(), func() time.Time { return time.Now().Add(time.Duration(offset.Load())) })
	secret := base64.RawURLEncoding.EncodeToString(stack.bootstrapSecret)
	image := base64.StdEncoding.EncodeToString(sqliteP7PNG(t))
	var runtimeOnce sync.Once
	runtime := make(chan struct {
		lease *authn.RuntimeLease
		err   error
	}, 1)
	t.Cleanup(func() {
		select {
		case result := <-runtime:
			if result.lease != nil {
				_ = result.lease.Close()
			}
		default:
		}
	})
	const driverPath = "/assets/real-browser-driver.js"
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == driverPath {
			if r.URL.RawQuery == "advance=1" {
				offset.Add(int64(time.Minute))
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write([]byte(fmt.Sprintf(realBrowserDriver, secret, image)))
			return
		}
		if r.URL.Path == "/" {
			recorder := httptest.NewRecorder()
			stack.handler.ServeHTTP(recorder, r)
			for key, values := range recorder.Header() {
				if key == "Content-Length" {
					continue
				}
				for _, value := range values {
					w.Header().Add(key, value)
				}
			}
			w.WriteHeader(recorder.Code)
			page := strings.Replace(string(recorder.Body.Bytes()), "</body>", `<script src="`+driverPath+`"></script></body>`, 1)
			_, _ = w.Write([]byte(page))
			return
		}
		stack.handler.ServeHTTP(w, r)
		if r.URL.Path == "/bootstrap" && r.Method == http.MethodPost {
			runtimeOnce.Do(func() {
				lease, err := stack.manager.RegisterRuntime(context.Background())
				runtime <- struct {
					lease *authn.RuntimeLease
					err   error
				}{lease, err}
				if err != nil {
					t.Errorf("runtime registration: %v", err)
				}
			})
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	profile := filepath.Join(t.TempDir(), "chromium")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, browser, "--headless=new", "--disable-gpu", "--disable-extensions", "--no-first-run", "--no-default-browser-check", "--virtual-time-budget=30000", "--window-size="+size, "--user-data-dir="+profile, "--dump-dom", origin)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Chromium: %v (timeout=%v, marker=%q, output end=%q)", err, ctx.Err(), browserMarker(output), string(output[max(0, len(output)-1500):]))
	}
	if !strings.Contains(string(output), `data-real-browser-e2e="passed"`) {
		t.Fatalf("real browser E2E marker: %q", browserMarker(output))
	}
	var memberCount, overrideVersion int
	if err := stack.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(p.policy_version), 0) FROM m1_users u JOIN m3_user_group_memberships m ON m.user_id = u.id JOIN m3_groups g ON g.id = m.group_id JOIN m3_user_policy_overrides p ON p.user_id = u.id WHERE u.username = 'real-e2e-user' AND g.name = 'real-e2e-group'`).Scan(&memberCount, &overrideVersion); err != nil || memberCount != 1 || overrideVersion != 2 {
		t.Fatalf("persisted admin policy: members=%d version=%d err=%v", memberCount, overrideVersion, err)
	}
	if _, err := stack.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("real browser audit chain: %v", err)
	}
}

func browserMarker(output []byte) string {
	_, value, found := strings.Cut(string(output), `data-real-browser-e2e="`)
	if !found {
		return "no marker (browser did not finish driver)"
	}
	value, _, _ = strings.Cut(value, `"`)
	if len(value) > 150 {
		value = value[:150]
	}
	return value
}

const realBrowserDriver = `(async () => {
  const wait = async (check) => { for (let i = 0; i < 400; i++) { if (check()) return; await new Promise(resolve => setTimeout(resolve, 50)); } throw Error("browser timeout"); };
  const fill = (id, value) => { const field = document.getElementById(id); field.value = value; field.dispatchEvent(new Event("input", { bubbles: true })); };
  const fillAdmin = (field, value) => { field.value = value; field.dispatchEvent(new Event('input', { bubbles: true })); };
  let stage = "setup";
  try {
    await wait(() => document.getElementById("setup-view")?.hidden === false);
    document.getElementById("setup-username").focus(); if (document.activeElement.id !== "setup-username") throw Error("setup keyboard focus unavailable");
    fill("setup-username", "admin"); fill("setup-password", "correct horse battery staple"); fill("setup-password-confirm", "correct horse battery staple"); fill("setup-token", "%s");
    document.getElementById("setup-form").requestSubmit();
    stage = "login";
    await wait(() => document.getElementById("login-view")?.hidden === false);
    document.getElementById("username").focus(); if (document.activeElement.id !== "username") throw Error("login keyboard focus unavailable");
    fill("username", "admin"); fill("password", "correct horse battery staple"); document.getElementById("login-form").requestSubmit();
    stage = "workspace";
    await wait(() => document.getElementById("app-view")?.hidden === false && document.querySelector(".admin-panel"));
    if (document.getElementById("password").value || document.getElementById("setup-token").value) throw Error("credentials retained");
    const resources = document.querySelector(".admin-resources");
    await wait(() => resources && !resources.textContent.includes("正在读取"));
    stage = "publish image";
    const upload = document.querySelector(".upload-panel");
    await wait(() => upload?.querySelector('input[type="file"]:not(:disabled)'));
    upload.querySelector('input[type="checkbox"]').click();
    const file = new File([Uint8Array.from(atob("%s"), c => c.charCodeAt(0))], "real.png", { type: "image/png" });
    const files = new DataTransfer(); files.items.add(file);
    const chooser = upload.querySelector('input[type="file"]'); chooser.files = files.files; chooser.dispatchEvent(new Event("change", { bubbles: true }));
    await wait(() => upload.querySelector('.upload-list > li[data-state="succeeded"] .public-qr'));
    const raw = upload.querySelector('.upload-list .public-qr a').href;
    const image = await fetch(raw); if (image.status !== 200 || image.headers.get('Content-Type') !== 'image/png') throw Error("anonymous image unavailable: " + image.status);
    stage = "governance";
    await fetch('/assets/real-browser-driver.js?advance=1');
    await wait(() => !document.querySelector('.admin-heading button').disabled);
    document.querySelector('.admin-heading button').click();
    await wait(() => resources?.querySelector('[data-resource-id]')?.textContent.includes("real.png"));
    stage = "hide";
    const row = resources.querySelector('[data-resource-id]');
    row.querySelector('[data-govern="hide"]').click();
    await wait(() => row.querySelector('[data-govern="unhide"]'));
    stage = "hidden raw";
    const hidden = await fetch(raw, { cache: 'no-store' }); if (hidden.status !== 404 && hidden.status !== 410) throw Error("hidden image remained public: " + hidden.status);
    stage = "group and user";
    await fetch('/assets/real-browser-driver.js?advance=1');
    const forms = document.querySelectorAll('.admin-grid form');
    fillAdmin(forms[1].querySelector('input'), 'real-e2e-group'); forms[1].requestSubmit();
    await wait(() => [...document.querySelectorAll('.admin-group-row strong')].some(x => x.textContent === 'real-e2e-group'));
    const group = [...document.querySelectorAll('.admin-group-row')].find(x => x.textContent.includes('real-e2e-group'));
    const groupID = group.querySelector('small').textContent.match(/#(\d+)/)?.[1]; if (!groupID) throw Error('missing created group ID');
    fillAdmin(forms[0].querySelector('input'), 'real-e2e-user'); fillAdmin(forms[0].querySelector('input[type="password"]'), 'real-e2e-password');
    const groupSelect = forms[0].querySelector('select'); groupSelect.value = groupID; groupSelect.dispatchEvent(new Event('change', { bubbles: true }));
    forms[0].requestSubmit();
    await wait(() => [...document.querySelectorAll('.admin-user-row')].some(x => x.textContent.includes('real-e2e-user')));
    if (forms[0].querySelector('input[type="password"]').value) throw Error('new user password retained');
    const user = [...document.querySelectorAll('.admin-user-row')].find(x => x.textContent.includes('real-e2e-user'));
    user.querySelector('.button-secondary').click();
    await wait(() => document.querySelector('.admin-override'));
    stage = "policy override";
    const policy = document.querySelector('.admin-override select'); policy.value = 'false'; policy.dispatchEvent(new Event('change', { bubbles: true }));
    document.querySelector('.admin-override').closest('.admin-card').querySelector('.button-primary').click();
    await wait(() => document.querySelector('.admin-override')?.closest('.admin-card')?.textContent.includes('v2'));
    stage = "logout";
    const logout = document.getElementById("logout-button");
    logout.focus(); if (document.activeElement !== logout) throw Error("logout keyboard focus unavailable");
    logout.click();
    await wait(() => document.getElementById("login-view")?.hidden === false && document.getElementById("app-view")?.hidden === true);
    const session = await fetch("/auth/session"); if (session.status !== 401) throw Error("logged-out session still valid");
    document.documentElement.dataset.realBrowserE2e = "passed";
  } catch (error) { document.documentElement.dataset.realBrowserE2e = stage + ": " + error.message + ": " + (document.querySelector('.admin-panel')?.querySelector('[role="status"]')?.textContent || '').slice(0, 80); }
})();`
