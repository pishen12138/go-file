//go:build browser_e2e

package secureapp

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/httpsecurity"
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
	stack := newSQLiteIntegrationStackForHost(t, true, false, listener.Addr().String(), time.Now)
	requestClock := func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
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
	stack.handler, err = New(Options{Auth: stack.manager, Intake: stack.intakeService, HostPolicy: policy, TrustedProxyEvaluator: proxy, RateLimiter: limiter, Clock: requestClock, RequestIDRandom: rand.Reader, MaxUploadBytes: sqliteIntegrationMaxFile, HTTPAccessFull: true, Ready: stack.intakeService.CheckReady})
	if err != nil {
		t.Fatal(err)
	}
	secret := base64.RawURLEncoding.EncodeToString(stack.bootstrapSecret)
	image := base64.StdEncoding.EncodeToString(sqliteP7PNG(t))
	var uncertainTracking, uncertainArmed atomic.Bool
	var uncertainPosts atomic.Int64
	var shareMu sync.RWMutex
	var sharePath string
	shareProfile := filepath.Join(t.TempDir(), "share-chromium")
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
		if r.URL.Path == "/assets/share-browser-start" {
			shareMu.RLock()
			path := sharePath
			shareMu.RUnlock()
			if path == "" {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, path, http.StatusFound)
			return
		}
		if r.URL.Path == "/assets/share-browser-driver.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = io.WriteString(w, shareBrowserDriver)
			return
		}
		if r.URL.Path == driverPath {
			if r.URL.RawQuery == "arm-uncertain=1" {
				uncertainTracking.Store(true)
				uncertainArmed.Store(true)
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if r.URL.RawQuery == "probe=1" && r.Method == http.MethodPost {
				body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512))
				if err != nil {
					http.Error(w, "invalid probe URL", http.StatusBadRequest)
					return
				}
				detail, err := url.Parse(string(body))
				if err != nil || detail.Scheme != "http" || detail.Host != listener.Addr().String() || detail.RawQuery != "" || detail.Fragment != "" || len(strings.Split(detail.Path, "/")) != 3 || !strings.HasPrefix(detail.Path, "/s/gfs_v2_") {
					http.Error(w, "invalid probe URL", http.StatusBadRequest)
					return
				}
				shareMu.Lock()
				sharePath = detail.Path
				shareMu.Unlock()
				probeCtx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
				defer cancel()
				cmd := exec.CommandContext(probeCtx, browser, "--headless=new", "--disable-gpu", "--disable-extensions", "--no-first-run", "--no-default-browser-check", "--virtual-time-budget=20000", "--window-size="+size, "--user-data-dir="+shareProfile, "--dump-dom", origin+"/assets/share-browser-start")
				output, err := cmd.CombinedOutput()
				if err != nil || !strings.Contains(string(output), `data-share-browser-e2e="passed"`) {
					http.Error(w, "anonymous Share browser: "+browserShareMarker(output), http.StatusInternalServerError)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if r.URL.RawQuery == "advance=1" {
				offset.Add(int64(time.Minute))
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write([]byte(fmt.Sprintf(realBrowserDriver, secret, image)))
			return
		}
		if r.URL.Path == "/" || isShareV2PageRoute(r) {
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
			page := string(recorder.Body.Bytes())
			if recorder.Code == http.StatusOK {
				script := driverPath
				if r.URL.Path != "/" {
					script = "/assets/share-browser-driver.js"
				}
				page = strings.Replace(page, "</body>", `<script src="`+script+`"></script></body>`, 1)
			}
			_, _ = w.Write([]byte(page))
			return
		}
		if r.URL.Path == "/api/v1/groups" && r.Method == http.MethodPost && uncertainTracking.Load() {
			uncertainPosts.Add(1)
			if uncertainArmed.Swap(false) {
				recorder := httptest.NewRecorder()
				stack.handler.ServeHTTP(recorder, r)
				if recorder.Code != http.StatusCreated {
					t.Errorf("uncertain group creation returned %d: %s", recorder.Code, recorder.Body.String())
				}
				w.Header().Set("Content-Type", "text/plain")
				w.WriteHeader(recorder.Code)
				_, _ = io.WriteString(w, "response unavailable after commit")
				return
			}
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
	if err := stack.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(p.policy_version), 0) FROM m1_users u JOIN m3_user_group_memberships m ON m.user_id = u.id JOIN m3_groups g ON g.id = m.group_id JOIN m3_user_policy_overrides p ON p.user_id = u.id WHERE u.username = 'real-e2e-user' AND g.name = 'real-e2e-renamed' AND g.policy_version = 2`).Scan(&memberCount, &overrideVersion); err != nil || memberCount != 1 || overrideVersion != 2 {
		t.Fatalf("persisted admin policy: members=%d version=%d err=%v", memberCount, overrideVersion, err)
	}
	var uncertainGroups int
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m3_groups WHERE name = 'real-e2e-uncertain'`).Scan(&uncertainGroups); err != nil || uncertainGroups != 1 || uncertainPosts.Load() != 1 || uncertainArmed.Load() {
		t.Fatalf("uncertain group creation: groups=%d posts=%d armed=%t err=%v", uncertainGroups, uncertainPosts.Load(), uncertainArmed.Load(), err)
	}
	var folderCount, childCount, taggedCount, restoredCount, revokedCount, downloads, maxDownloads, reserved, attempts int
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_folders WHERE name = 'real-e2e-folder' AND status = 'active'`).Scan(&folderCount); err != nil || folderCount != 1 {
		t.Fatalf("persisted folder: count=%d err=%v", folderCount, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_resources r JOIN m4_folders child ON child.id = r.folder_id JOIN m4_folders parent ON parent.id = child.parent_folder_id WHERE r.name = 'real-e2e-child.txt' AND child.name = 'real-e2e-child' AND parent.name = 'real-e2e-folder'`).Scan(&childCount); err != nil || childCount != 1 {
		t.Fatalf("persisted nested resource: count=%d err=%v", childCount, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_resources r JOIN m4_resource_tags rt ON rt.resource_id = r.id JOIN m4_tags tag ON tag.id = rt.tag_id JOIN m4_folders folder ON folder.id = r.folder_id WHERE r.name = 'real-e2e-note.txt' AND tag.name = 'real-e2e-tag' AND folder.name = 'real-e2e-folder'`).Scan(&taggedCount); err != nil || taggedCount != 1 {
		t.Fatalf("persisted tagged resource: count=%d err=%v", taggedCount, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_resources WHERE name = 'real-e2e-note.txt' AND state = 'active' AND recycled_at IS NULL`).Scan(&restoredCount); err != nil || restoredCount != 1 {
		t.Fatalf("restored resource: count=%d err=%v", restoredCount, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(p.consumed_downloads), 0), COALESCE(MAX(p.max_downloads), 0), COALESCE(MAX(p.reserved_downloads), 0), (SELECT COUNT(*) FROM m6_transfer_attempts a JOIN m6_shares s2 ON s2.id = a.share_id JOIN m4_folders f2 ON f2.id = s2.folder_id WHERE f2.name = 'real-e2e-folder') FROM m6_shares s JOIN m6_share_download_policies p ON p.share_id = s.id JOIN m4_folders folder ON folder.id = s.folder_id WHERE folder.name = 'real-e2e-folder' AND s.revoked_at IS NOT NULL`).Scan(&revokedCount, &downloads, &maxDownloads, &reserved, &attempts); err != nil || revokedCount != 1 || downloads != 1 || maxDownloads != 1 || reserved != 0 || attempts != 1 {
		t.Fatalf("revoked folder Share: count=%d downloads=%d max=%d reserved=%d attempts=%d err=%v", revokedCount, downloads, maxDownloads, reserved, attempts, err)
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

func browserShareMarker(output []byte) string {
	_, value, found := strings.Cut(string(output), `data-share-browser-e2e="`)
	if !found {
		return "no marker"
	}
	value, _, _ = strings.Cut(value, `"`)
	if len(value) > 150 {
		value = value[:150]
	}
	return value
}

const shareBrowserDriver = `(async () => {
  const wait = async (check) => { for (let i = 0; i < 400; i++) { if (check()) return; await new Promise(resolve => setTimeout(resolve, 50)); } throw Error('browser timeout'); };
  let stage = 'root';
  try {
    if (document.cookie || document.getElementById('app-view')?.hidden !== true) throw Error('anonymous browser leaked a session');
    await wait(() => document.querySelector('.share-page .share-file strong')?.textContent === 'real-e2e-note.txt');
    if (document.querySelector('#share-title')?.textContent !== 'real-e2e-folder' || document.querySelector('.share-page [aria-label="分享内容"]') === null) throw Error('folder Share page did not render');
    stage = 'child';
    const child = [...document.querySelectorAll('.share-page .share-folder')].find(x => x.querySelector('strong')?.textContent === 'real-e2e-child');
    if (!child) throw Error('child folder missing');
    child.focus(); if (document.activeElement !== child) throw Error('child folder cannot receive keyboard focus');
    child.click();
    await wait(() => document.querySelector('.share-page .share-file strong')?.textContent === 'real-e2e-child.txt');
    stage = 'parent';
    document.querySelector('.share-page .share-parent').click();
    await wait(() => document.querySelector('.share-page .share-file strong')?.textContent === 'real-e2e-note.txt');
    document.documentElement.dataset.shareBrowserE2e = 'passed';
  } catch (error) { document.documentElement.dataset.shareBrowserE2e = stage + ': ' + error.message; }
})();`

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
    const policy = document.querySelectorAll('.admin-override select')[1]; policy.value = 'false'; policy.dispatchEvent(new Event('change', { bubbles: true }));
    document.querySelector('.admin-override').closest('.admin-card').querySelector('.button-primary').click();
    await wait(() => document.querySelector('.admin-override')?.closest('.admin-card')?.textContent.includes('v2'));
    stage = 'stale group conflict';
    const groupRow = [...document.querySelectorAll('.admin-group-row')].find(x => x.querySelector('strong')?.textContent === 'real-e2e-group');
    const latest = await window.gfsAdminAPI.getGroup(Number(groupID));
    if (latest.group?.policy_version !== 1) throw Error('unexpected group version before conflict');
    const replaced = await window.gfsAdminAPI.replaceGroup(Number(groupID), { expected_policy_version: 1, name: 'real-e2e-renamed', status: latest.group.status, capabilities: latest.group.capabilities, numeric_limits: latest.group.numeric_limits });
    if (replaced.group?.policy_version !== 2 || replaced.group?.name !== 'real-e2e-renamed') throw Error('external group update not applied');
    fillAdmin(groupRow.querySelector('.admin-inline input'), 'stale-browser-write'); groupRow.requestSubmit();
    await wait(() => document.querySelector('.admin-heading + [role="status"]')?.textContent.includes('数据已变化'));
    if (groupRow.querySelector('strong')?.textContent !== 'real-e2e-group') throw Error('stale group write applied');
    document.querySelector('.admin-heading button').click();
    await wait(() => [...document.querySelectorAll('.admin-group-row')].some(x => x.querySelector('strong')?.textContent === 'real-e2e-renamed' && x.querySelector('.admin-inline input')?.value === 'real-e2e-renamed'));
    stage = 'uncertain group creation';
    await fetch('/assets/real-browser-driver.js?advance=1');
    if ((await fetch('/assets/real-browser-driver.js?arm-uncertain=1')).status !== 204) throw Error('could not arm uncertain response');
    fillAdmin(forms[1].querySelector('input'), 'real-e2e-uncertain'); forms[1].requestSubmit();
    await wait(() => document.querySelector('.admin-heading + [role="status"]')?.textContent.includes('操作结果不确定'));
    if (!document.querySelector('.admin-controls').disabled) throw Error('uncertain creation did not block writes');
    forms[1].requestSubmit();
    document.querySelector('.admin-heading button').click();
    await wait(() => [...document.querySelectorAll('.admin-group-row strong')].some(x => x.textContent === 'real-e2e-uncertain'));
    if (!document.querySelector('.admin-controls').disabled || !document.querySelector('.admin-heading + [role="status"]')?.textContent.includes('操作结果不确定')) throw Error('read-only refresh cleared uncertain write lock');
    forms[1].requestSubmit();
    stage = "folder and tag";
    await fetch('/assets/real-browser-driver.js?advance=1');
    const library = document.querySelector('.library-panel');
    await wait(() => library.querySelector('.library-folders form input:not(:disabled)') && !document.getElementById('refresh-button').disabled);
    fillAdmin(library.querySelector('.library-folders form input'), 'real-e2e-folder');
    library.querySelector('.library-folders form').requestSubmit();
    await wait(() => [...library.querySelectorAll('.folder-grid strong')].some(x => x.textContent === 'real-e2e-folder'));
    fillAdmin(library.querySelector('.tag-manager form input'), 'real-e2e-tag');
    library.querySelector('.tag-manager form').requestSubmit();
    await wait(() => [...library.querySelectorAll('.tag-manager li span')].some(x => x.textContent === 'real-e2e-tag'));
    stage = "upload into folder";
    [...library.querySelectorAll('.folder-grid button')].find(x => x.textContent.includes('real-e2e-folder')).click();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === 'real-e2e-folder' && !document.getElementById('refresh-button').disabled && [...upload.querySelectorAll('.upload-metadata select option')].some(x => x.textContent === 'real-e2e-folder'));
    const destination = upload.querySelector('.upload-metadata select');
    destination.value = [...destination.options].find(x => x.textContent === 'real-e2e-folder').value;
    destination.dispatchEvent(new Event('change', { bubbles: true }));
    const tag = [...upload.querySelectorAll('.upload-tags label')].find(x => x.textContent.includes('real-e2e-tag'));
    if (!tag) throw Error('created tag missing from upload metadata');
    tag.querySelector('input').click();
    const textForm = upload.querySelector('form.upload-metadata');
    fillAdmin(textForm.querySelector('input'), 'real-e2e-note.txt');
    fillAdmin(textForm.querySelector('textarea'), 'real browser folder share');
    textForm.requestSubmit();
    await wait(() => [...upload.querySelectorAll('.upload-list > li[data-state="succeeded"] strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    await wait(() => [...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    const note = [...library.querySelectorAll('#resource-list > li')].find(x => x.querySelector('.resource-identity strong')?.textContent === 'real-e2e-note.txt');
    if (!note.querySelector('.resource-facts').textContent.includes('real-e2e-tag')) throw Error('uploaded tag missing from library');
    stage = 'child folder';
    await fetch('/assets/real-browser-driver.js?advance=1');
    fillAdmin(library.querySelector('.library-folders form input'), 'real-e2e-child');
    library.querySelector('.library-folders form').requestSubmit();
    await wait(() => [...library.querySelectorAll('.folder-grid strong')].some(x => x.textContent === 'real-e2e-child'));
    [...library.querySelectorAll('.folder-grid button')].find(x => x.textContent.includes('real-e2e-child')).click();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === 'real-e2e-child' && !document.getElementById('refresh-button').disabled);
    const childForm = upload.querySelector('form.upload-metadata');
    fillAdmin(childForm.querySelector('input'), 'real-e2e-child.txt');
    fillAdmin(childForm.querySelector('textarea'), 'nested browser share');
    childForm.requestSubmit();
    await wait(() => [...upload.querySelectorAll('.upload-list > li[data-state="succeeded"] strong')].some(x => x.textContent === 'real-e2e-child.txt'));
    await wait(() => [...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-child.txt'));
    library.querySelector('.library-trail button:nth-child(2)').click();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === 'real-e2e-folder' && [...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-note.txt') && !document.getElementById('refresh-button').disabled);
    stage = "folder share";
    await fetch('/assets/real-browser-driver.js?advance=1');
    library.querySelector('.library-current > button').click();
    const dialog = document.querySelector('.share-manager-dialog');
    await wait(() => dialog.open && !dialog.querySelector('.share-manager-form button').disabled);
    const maxDownloads = dialog.querySelector('[name="share-max-downloads"]');
    fillAdmin(maxDownloads, '1');
    dialog.querySelector('.share-manager-form').requestSubmit();
    await wait(() => dialog.querySelector('.share-manager-capability output'));
    const detail = dialog.querySelector('.share-manager-capability output').textContent;
    const shareID = dialog.querySelector('.share-manager-list li.current strong')?.textContent.match(/#(\d+)/)?.[1];
    if (!shareID || !detail.startsWith(location.origin + '/s/gfs_v2_')) throw Error('folder Share capability missing');
    stage = "anonymous folder share";
    const sharePage = await fetch(detail, { credentials: 'omit' });
    if (sharePage.status !== 200 || !(await sharePage.text()).includes('id="public-app"')) throw Error('anonymous Share page unavailable');
    const metadata = await fetch(detail + '/metadata', { credentials: 'omit' });
    if (metadata.status !== 200 || (await metadata.json()).share?.target_type !== 'folder') throw Error('anonymous folder metadata unavailable: ' + metadata.status);
    const entries = await fetch(detail + '/entries?limit=50', { credentials: 'omit' });
    const entry = entries.status === 200 && (await entries.json()).files.find(x => x.name === 'real-e2e-note.txt');
    if (!entry) throw Error('anonymous folder entry unavailable');
    const direct = new URL(entry.download_url, location.origin).href;
    const head = await fetch(direct, { method: 'HEAD', credentials: 'omit' });
    if (head.status !== 200 || (await head.text()).length !== 0) throw Error('anonymous folder HEAD unavailable: ' + head.status);
    const downloaded = await fetch(direct, { credentials: 'omit' });
    if (downloaded.status !== 200 || await downloaded.text() !== 'real browser folder share') throw Error('anonymous folder direct download failed: ' + downloaded.status);
    const exhausted = await fetch(direct, { credentials: 'omit', cache: 'no-store' });
    if (exhausted.status !== 404) throw Error('folder Share limit exceeded: ' + exhausted.status);
    stage = 'top-level anonymous browser';
    const probe = await fetch('/assets/real-browser-driver.js?probe=1', { method: 'POST', body: detail });
    if (probe.status !== 204) throw Error('top-level anonymous Share page failed: ' + (await probe.text()).slice(0, 180));
    stage = "revoke folder share";
    const issued = dialog.querySelector('.share-manager-list li.current');
    issued.querySelector('.button-danger').click(); issued.querySelector('.button-danger').click();
    await wait(() => dialog.querySelector('.share-manager-list li.current .share-manager-state')?.dataset.state === 'revoked');
    if ((await fetch(detail, { credentials: 'omit', cache: 'no-store' })).status !== 404) throw Error('revoked folder Share page remains available');
    if ((await fetch(detail + '/metadata', { credentials: 'omit', cache: 'no-store' })).status !== 404) throw Error('revoked folder Share remains available');
    dialog.querySelector('.share-manager-header .icon-button').click();
    stage = "recycle and restore";
    const currentNote = [...library.querySelectorAll('#resource-list > li')].find(x => x.querySelector('.resource-identity strong')?.textContent === 'real-e2e-note.txt');
    currentNote.querySelector('.resource-actions .button-danger').click(); currentNote.querySelector('.resource-actions .button-danger').click();
    await wait(() => ![...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    const recycle = document.querySelector('.recycle-panel');
    await wait(() => [...recycle.querySelectorAll('.recycle-list .recycle-name strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    const recycled = [...recycle.querySelectorAll('.recycle-list li')].find(x => x.querySelector('.recycle-name strong')?.textContent === 'real-e2e-note.txt');
    recycled.querySelector('.recycle-actions .button-secondary').click();
    await wait(() => ![...recycle.querySelectorAll('.recycle-list .recycle-name strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    await wait(() => [...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    stage = "logout";
    const logout = document.getElementById("logout-button");
    logout.focus(); if (document.activeElement !== logout) throw Error("logout keyboard focus unavailable");
    logout.click();
    await wait(() => document.getElementById("login-view")?.hidden === false && document.getElementById("app-view")?.hidden === true);
    const session = await fetch("/auth/session"); if (session.status !== 401) throw Error("logged-out session still valid");
    stage = 'ordinary user session';
    fill('username', 'real-e2e-user'); fill('password', 'real-e2e-password'); document.getElementById('login-form').requestSubmit();
    await wait(() => document.getElementById('app-view')?.hidden === false && document.getElementById('account-name')?.textContent === 'real-e2e-user');
    if (document.querySelector('.admin-panel')) throw Error('administrator controls leaked into ordinary session');
    await fetch('/assets/real-browser-driver.js?advance=1');
    const forbidden = await fetch('/api/v1/groups?limit=20');
    if (forbidden.status !== 403) throw Error('ordinary session accessed administrator groups: ' + forbidden.status);
    document.documentElement.dataset.realBrowserE2e = "passed";
  } catch (error) { document.documentElement.dataset.realBrowserE2e = stage + ": " + error.message + ": " + (document.querySelector('.admin-panel')?.querySelector('[role="status"]')?.textContent || '').slice(0, 80); }
})();`
