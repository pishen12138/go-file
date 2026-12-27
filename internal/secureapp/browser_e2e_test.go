//go:build browser_e2e

package secureapp

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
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
	"go-file/internal/intake"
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
	// The 20/min session bucket needs a full window. The 120/min site bucket
	// shares its clock with cookie issuance, so advance it only half as far.
	requestClock := func() time.Time { return time.Now().Add(time.Duration(offset.Load()) / 2) }
	sessionClock := func() time.Time { return time.Now().Add(time.Duration(offset.Load())) }
	limiter, err := newLocalRateLimiter(sessionClock, defaultRateLimitEntries)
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
	var tagDeletes atomic.Int64
	var purgeRequests atomic.Int64
	var delayedArmed atomic.Bool
	delayedRelease := make(chan struct{})
	var delayedStatus atomic.Int64
	var delayedDelivered atomic.Bool
	var delayedRelogin atomic.Bool
	var delayedVueGroup atomic.Bool
	var concurrentArmed atomic.Bool
	var concurrentRequests atomic.Int64
	concurrentRelease := make(chan struct{})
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
		if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/v1/resources/") && strings.HasSuffix(r.URL.Path, "/purge") {
			purgeRequests.Add(1)
		}
		if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/api/v1/tags/") {
			tagDeletes.Add(1)
		}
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
			if r.URL.RawQuery == "purge-requests=1" {
				fmt.Fprint(w, purgeRequests.Load())
				return
			}
			if r.URL.RawQuery == "tag-deletes=1" {
				_, _ = fmt.Fprint(w, tagDeletes.Load())
				return
			}
			if r.URL.RawQuery == "release-delayed=1" {
				if delayedStatus.Load() != http.StatusOK || delayedRelogin.Swap(true) {
					http.Error(w, "old response not ready", http.StatusConflict)
					return
				}
				close(delayedRelease)
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if r.URL.RawQuery == "arm-concurrent=1" {
				concurrentArmed.Store(true)
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if r.URL.RawQuery == "wait-share-expiry=1" {
				var expires int64
				if err := stack.db.QueryRowContext(r.Context(), `SELECT s.expires_at FROM m6_shares s JOIN m4_folders f ON f.id = s.folder_id WHERE f.name = 'real-e2e-folder' AND s.revoked_at IS NULL ORDER BY s.id DESC LIMIT 1`).Scan(&expires); err != nil {
					http.Error(w, "expiry unavailable", http.StatusConflict)
					return
				}
				wait := time.Until(time.UnixMicro(expires).Add(100 * time.Millisecond))
				if wait > 8*time.Second {
					http.Error(w, "expiry too far away", http.StatusConflict)
					return
				}
				if wait > 0 {
					select {
					case <-time.After(wait):
					case <-r.Context().Done():
						return
					}
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if r.URL.RawQuery == "arm-delayed=1" {
				delayedArmed.Store(true)
				w.WriteHeader(http.StatusNoContent)
				return
			}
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
		if r.URL.Path == "/api/v1/groups" && r.Method == http.MethodGet && delayedArmed.Swap(false) {
			recorder := httptest.NewRecorder()
			stack.handler.ServeHTTP(recorder, r)
			delayedStatus.Store(int64(recorder.Code))
			delayedVueGroup.Store(strings.Contains(recorder.Body.String(), "real-e2e-renamed"))
			select {
			case <-delayedRelease:
			case <-r.Context().Done():
				return
			}
			for key, values := range recorder.Header() {
				for _, value := range values {
					w.Header().Add(key, value)
				}
			}
			w.WriteHeader(recorder.Code)
			_, _ = w.Write(recorder.Body.Bytes())
			delayedDelivered.Store(true)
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
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/s/gfs_v2_") && strings.HasSuffix(r.URL.Path, "/download") && concurrentArmed.Load() {
			switch concurrentRequests.Add(1) {
			case 1:
				select {
				case <-concurrentRelease:
				case <-time.After(3 * time.Second):
					http.Error(w, "second download did not arrive", http.StatusGatewayTimeout)
					return
				case <-r.Context().Done():
					return
				}
			case 2:
				concurrentArmed.Store(false)
				close(concurrentRelease)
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
		t.Fatalf("Chromium: %v (timeout=%v, delayed status=%d relogin=%t delivered=%t, marker=%q, output end=%q)", err, ctx.Err(), delayedStatus.Load(), delayedRelogin.Load(), delayedDelivered.Load(), browserMarker(output), string(output[max(0, len(output)-1500):]))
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
	if delayedStatus.Load() != http.StatusOK || delayedArmed.Load() || !delayedRelogin.Load() || !delayedDelivered.Load() || !delayedVueGroup.Load() {
		t.Fatalf("delayed old administrator response: status=%d armed=%t relogin=%t delivered=%t group=%t", delayedStatus.Load(), delayedArmed.Load(), delayedRelogin.Load(), delayedDelivered.Load(), delayedVueGroup.Load())
	}
	if concurrentArmed.Load() || concurrentRequests.Load() != 2 {
		t.Fatalf("concurrent folder Share barrier: armed=%t requests=%d", concurrentArmed.Load(), concurrentRequests.Load())
	}
	var folderCount, childCount, taggedCount, restoredCount, revokedCount, downloads, maxDownloads, reserved, attempts, expiredCount int
	var deletedTags, remainingLinks int
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_tags WHERE name = 'real-e2e-delete-tag'`).Scan(&deletedTags); err != nil || deletedTags != 0 || tagDeletes.Load() != 1 {
		t.Fatalf("deleted tag: remaining=%d requests=%d err=%v", deletedTags, tagDeletes.Load(), err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_resource_tags rt JOIN m4_resources r ON r.id = rt.resource_id WHERE r.name = 'real-e2e-note.txt'`).Scan(&remainingLinks); err != nil || remainingLinks != 1 {
		t.Fatalf("remaining resource tags: count=%d err=%v", remainingLinks, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_folders WHERE name = 'real-e2e-folder' AND status = 'active'`).Scan(&folderCount); err != nil || folderCount != 1 {
		t.Fatalf("persisted folder: count=%d err=%v", folderCount, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_resources r JOIN m4_folders child ON child.id = r.folder_id JOIN m4_folders parent ON parent.id = child.parent_folder_id WHERE r.name = 'real-e2e-child.txt' AND child.name = 'real-e2e-child' AND parent.parent_folder_id IS NULL`).Scan(&childCount); err != nil || childCount != 1 {
		t.Fatalf("persisted moved child resource: count=%d err=%v", childCount, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_resources r JOIN m4_resource_tags rt ON rt.resource_id = r.id JOIN m4_tags tag ON tag.id = rt.tag_id JOIN m4_folders folder ON folder.id = r.folder_id WHERE r.name = 'real-e2e-note.txt' AND tag.name = 'real-e2e-tag-renamed' AND folder.name = 'real-e2e-folder'`).Scan(&taggedCount); err != nil || taggedCount != 1 {
		t.Fatalf("persisted tagged resource: count=%d err=%v", taggedCount, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM m4_resources WHERE name = 'real-e2e-note.txt' AND state = 'active' AND recycled_at IS NULL`).Scan(&restoredCount); err != nil || restoredCount != 1 {
		t.Fatalf("restored resource: count=%d err=%v", restoredCount, err)
	}
	if err := stack.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(p.consumed_downloads), 0), COALESCE(MAX(p.max_downloads), 0), COALESCE(MAX(p.reserved_downloads), 0), (SELECT COUNT(*) FROM m6_transfer_attempts a JOIN m6_shares s2 ON s2.id = a.share_id JOIN m4_folders f2 ON f2.id = s2.folder_id WHERE f2.name = 'real-e2e-folder' AND s2.revoked_at IS NOT NULL) FROM m6_shares s JOIN m6_share_download_policies p ON p.share_id = s.id JOIN m4_folders folder ON folder.id = s.folder_id WHERE folder.name = 'real-e2e-folder' AND s.revoked_at IS NOT NULL`).Scan(&revokedCount, &downloads, &maxDownloads, &reserved, &attempts); err != nil || revokedCount != 1 || downloads != 1 || maxDownloads != 1 || reserved != 0 || attempts != 1 {
		t.Fatalf("revoked folder Share: count=%d downloads=%d max=%d reserved=%d attempts=%d err=%v", revokedCount, downloads, maxDownloads, reserved, attempts, err)
	}
	var expiredConsumed, expiredReserved, expiredAttempts int
	if err := stack.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(p.consumed_downloads), 0), COALESCE(MAX(p.reserved_downloads), 0), (SELECT COUNT(*) FROM m6_transfer_attempts a JOIN m6_shares s2 ON s2.id = a.share_id WHERE s2.folder_id = f.id AND s2.revoked_at IS NULL) FROM m6_shares s JOIN m4_folders f ON f.id = s.folder_id JOIN m6_share_download_policies p ON p.share_id = s.id WHERE f.name = 'real-e2e-folder' AND s.revoked_at IS NULL AND s.expires_at <= ? AND p.max_downloads = 1`, time.Now().UnixMicro()).Scan(&expiredCount, &expiredConsumed, &expiredReserved, &expiredAttempts); err != nil || expiredCount != 1 || expiredConsumed != 1 || expiredReserved != 0 || expiredAttempts != 1 {
		t.Fatalf("expired folder Share: count=%d consumed=%d reserved=%d attempts=%d err=%v", expiredCount, expiredConsumed, expiredReserved, expiredAttempts, err)
	}
	// The HTTP fixture has no scheduler: drive the real purge authority/storage
	// explicitly, keeping request acceptance distinct from physical completion.
	purgeCtx := context.Background()
	claim, err := stack.manager.ClaimPurgeJob(purgeCtx, time.Minute)
	if err != nil || purgeRequests.Load() != 1 {
		t.Fatalf("browser purge claim: %+v requests=%d err=%v", claim, purgeRequests.Load(), err)
	}
	var name, chargeState string
	var bytesBefore, countBefore, bytesAfter, countAfter int64
	if err := stack.db.QueryRow(`SELECT r.name, o.state, a.committed_bytes, a.committed_count FROM m4_resources r JOIN storage_quota_objects o ON o.target_type = 'resource' AND o.target_id = r.id JOIN storage_quota_accounts a ON a.user_id = r.owner_user_id WHERE r.id = ?`, claim.ResourceID).Scan(&name, &chargeState, &bytesBefore, &countBefore); err != nil || name != "real-e2e-child.txt" || chargeState != "accounted" {
		t.Fatalf("accepted purge retained charge: name=%q charge=%q err=%v", name, chargeState, err)
	}
	path := filepath.Join(stack.intakeRoot, intake.StagedDirectoryName, claim.StorageKey)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("accepted purge removed blob early: %v", err)
	}
	if err := stack.manager.BeginPurge(purgeCtx, claim); err != nil {
		t.Fatal(err)
	}
	outcome, err := stack.intakeService.PurgeVerifiedBlob(purgeCtx, intake.BlobDescriptor{StorageKey: claim.StorageKey, ArtifactID: claim.ArtifactID, ArtifactIdentity: claim.ArtifactIdentity, Size: claim.Size, SHA256: hex.EncodeToString(claim.SHA256)})
	if err != nil || outcome != intake.PurgeDurablyRemoved {
		t.Fatalf("physical purge: outcome=%v err=%v", outcome, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("purged blob remains: %v", err)
	}
	if err := stack.manager.CompletePurge(purgeCtx, claim); err != nil {
		t.Fatal(err)
	}
	if err := stack.db.QueryRow(`SELECT o.state, a.committed_bytes, a.committed_count FROM storage_quota_objects o JOIN storage_quota_accounts a ON a.user_id = o.user_id WHERE o.target_type = 'resource' AND o.target_id = ?`, claim.ResourceID).Scan(&chargeState, &bytesAfter, &countAfter); err != nil || chargeState != "released" || bytesAfter != bytesBefore-claim.Size || countAfter != countBefore-1 {
		t.Fatalf("purge quota release: state=%q bytes=%d/%d count=%d/%d err=%v", chargeState, bytesAfter, bytesBefore, countAfter, countBefore, err)
	}
	var terminal int
	if err := stack.db.QueryRow(`SELECT COUNT(*) FROM purge_jobs j JOIN recycle_entries e ON e.resource_id = j.resource_id WHERE j.resource_id = ? AND j.state = 'purged' AND e.state = 'purged'`, claim.ResourceID).Scan(&terminal); err != nil || terminal != 1 {
		t.Fatalf("purge terminal state: count=%d err=%v", terminal, err)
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
    const facts = Object.fromEntries([...document.querySelectorAll('.share-facts dt')].map(dt => [dt.textContent, dt.nextElementSibling.textContent]));
    if (facts['最大下载次数'] !== '1' || facts['类型'] !== '文件夹' || document.querySelector('.share-file span')?.textContent !== '纯文本') throw Error('Share limits or types not displayed');
    const download = document.querySelector('.share-page .share-file a[href*="/download"]');
    if (!download?.getAttribute('aria-label')?.includes('real-e2e-note.txt') || download.tabIndex < 0) throw Error('anonymous download link has no keyboard name');
    download.focus(); if (document.activeElement !== download) throw Error('anonymous download link cannot receive focus');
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
  const waitDOM = (check) => new Promise(resolve => {
    if (check()) { resolve(); return; }
    const observer = new MutationObserver(() => { if (check()) { observer.disconnect(); resolve(); } });
    observer.observe(document.documentElement, { attributes: true, childList: true, characterData: true, subtree: true });
  });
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
    if (document.querySelector('.admin-panel').getAttribute('aria-labelledby') !== 'admin-title' || !document.getElementById('admin-title')) throw Error('administrator region has no accessible heading');
    const navigate = async name => {
      const button = document.querySelector('[data-panel="' + name + '"]');
      if (!button.offsetWidth) { document.querySelector('.nav-more').click(); await waitDOM(() => button.offsetWidth); }
      button.click();
      await waitDOM(() => !document.getElementById(name + '-app').hidden);
      if (document.documentElement.scrollWidth > document.documentElement.clientWidth) throw Error(name + ' page overflow');
    };
    const adminTab = async name => {
      const button = document.querySelector('[data-tab="' + name + '"]');
      button.click(); await waitDOM(() => button.getAttribute('aria-pressed') === 'true');
    };
    await navigate('upload');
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
    await navigate('admin');
    stage = 'publication stats';
    await wait(() => document.querySelector('.publication-stats output, .publication-stats [role=alert]'));
    if (!document.querySelector('.publication-stats output')) throw Error('public access query failed');
    stage = 'public download ranking';
    await wait(() => document.querySelector('.publication-stats tbody')?.innerText.includes('real.png'));
    document.querySelector('.publication-stats header button:last-child').click();
    stage = '30 day publication stats';
    await wait(() => document.querySelector('.publication-stats input')?.max === '29');
    await adminTab('resources');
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
    await adminTab('groups'); forms[1].closest('details').open = true;
    fillAdmin(forms[1].querySelector('input'), 'real-e2e-group'); forms[1].requestSubmit();
    await wait(() => [...document.querySelectorAll('.admin-group-row strong')].some(x => x.textContent === 'real-e2e-group'));
    const group = [...document.querySelectorAll('.admin-group-row')].find(x => x.textContent.includes('real-e2e-group'));
    const groupID = group.querySelector('small').textContent.match(/#(\d+)/)?.[1]; if (!groupID) throw Error('missing created group ID');
    await adminTab('users'); forms[0].closest('details').open = true;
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
    await adminTab('groups');
    const groupRow = [...document.querySelectorAll('.admin-group-row')].find(x => x.querySelector('strong')?.textContent === 'real-e2e-group');
    const latest = await window.gfsAdminAPI.getGroup(Number(groupID));
    if (latest.group?.policy_version !== 1) throw Error('unexpected group version before conflict');
    const replaced = await window.gfsAdminAPI.replaceGroup(Number(groupID), { expected_policy_version: 1, name: 'real-e2e-renamed', status: latest.group.status, capabilities: latest.group.capabilities, numeric_limits: latest.group.numeric_limits });
    if (replaced.group?.policy_version !== 2 || replaced.group?.name !== 'real-e2e-renamed') throw Error('external group update not applied');
    groupRow.querySelector('details').open = true;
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
    await navigate('library');
    const library = document.querySelector('.library-panel');
    await wait(() => library.querySelector('.library-folders form input:not(:disabled)') && !document.getElementById('refresh-button').disabled);
    library.querySelector('.folder-toggle').click();
    fillAdmin(library.querySelector('.library-folders form input'), 'real-e2e-folder');
    library.querySelector('.library-folders form').requestSubmit();
    await wait(() => [...library.querySelectorAll('.folder-grid strong')].some(x => x.textContent === 'real-e2e-folder'));
    library.querySelector('.tag-toggle').click();
    fillAdmin(library.querySelector('.tag-manager form input'), 'real-e2e-tag');
    library.querySelector('.tag-manager form').requestSubmit();
    await wait(() => [...library.querySelectorAll('.tag-manager li span')].some(x => x.textContent === 'real-e2e-tag'));
    fillAdmin(library.querySelector('.tag-manager form input'), 'real-e2e-delete-tag');
    library.querySelector('.tag-manager form').requestSubmit();
    await wait(() => [...library.querySelectorAll('.tag-manager li span')].some(x => x.textContent === 'real-e2e-delete-tag'));
    stage = "upload into folder";
    [...library.querySelectorAll('.folder-grid button')].find(x => x.textContent.includes('real-e2e-folder')).click();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === 'real-e2e-folder' && !document.getElementById('refresh-button').disabled && [...upload.querySelectorAll('.upload-metadata select option')].some(x => x.textContent === '/real-e2e-folder'));
    await navigate('upload'); upload.querySelector('fieldset button').click(); upload.querySelector('.resource-views button:last-child').click();
    const destination = upload.querySelector('.upload-metadata select');
    destination.value = [...destination.options].find(x => x.textContent === '/real-e2e-folder').value;
    destination.dispatchEvent(new Event('change', { bubbles: true }));
    const tag = [...upload.querySelectorAll('.upload-tags label')].find(x => x.textContent.includes('real-e2e-tag'));
    if (!tag) throw Error('created tag missing from upload metadata');
    tag.querySelector('input').click();
    await new Promise(resolve => setTimeout(resolve, 0));
    const deleteTag = [...upload.querySelectorAll('.upload-tags label')].find(x => x.textContent.includes('real-e2e-delete-tag'));
    if (!deleteTag) throw Error('deletion fixture tag missing');
    deleteTag.querySelector('input').click();
    await new Promise(resolve => setTimeout(resolve, 0));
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
    await navigate('library'); library.querySelector('.folder-toggle').click();
    fillAdmin(library.querySelector('.library-folders form input'), 'real-e2e-child');
    library.querySelector('.library-folders form').requestSubmit();
    await wait(() => [...library.querySelectorAll('.folder-grid strong')].some(x => x.textContent === 'real-e2e-child'));
    [...library.querySelectorAll('.folder-grid button')].find(x => x.textContent.includes('real-e2e-child')).click();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === 'real-e2e-child' && !document.getElementById('refresh-button').disabled);
    await navigate('upload');
    const childForm = upload.querySelector('form.upload-metadata');
    fillAdmin(childForm.querySelector('input'), 'real-e2e-child.txt');
    fillAdmin(childForm.querySelector('textarea'), 'nested browser share');
    childForm.requestSubmit();
    await wait(() => [...upload.querySelectorAll('.upload-list > li[data-state="succeeded"] strong')].some(x => x.textContent === 'real-e2e-child.txt'));
    await wait(() => [...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-child.txt'));
    await navigate('library');
    library.querySelector('.library-trail button:nth-child(2)').click();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === 'real-e2e-folder' && [...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-note.txt') && !document.getElementById('refresh-button').disabled);
    stage = "folder share";
    await fetch('/assets/real-browser-driver.js?advance=1');
    library.querySelector('.library-current > button').click();
    const dialog = document.querySelector('.share-manager-dialog');
    await wait(() => dialog.open && dialog.querySelector('.share-manager-form button:not(:disabled)'));
    if (dialog.getAttribute('aria-labelledby') !== 'share-manager-title' || !dialog.querySelector('#share-manager-title') || !dialog.querySelector('[name="share-expiry"]')?.closest('label') || !dialog.querySelector('[name="share-max-downloads"]')?.closest('label')) throw Error('Share dialog has missing accessible names');
    const closeShare = dialog.querySelector('.share-manager-header .icon-button');
    closeShare.focus(); if (document.activeElement !== closeShare) throw Error('Share dialog close cannot receive keyboard focus');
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
    stage = 'create short-lived folder share';
    await wait(() => !dialog.querySelector('.share-manager-form button[type=submit]').disabled);
    const serverTime = await fetch('/assets/real-browser-driver.js?advance=1');
    const expiryInput = dialog.querySelector('[name="share-expiry"]');
    // Chromium virtual time can lag wall time during the nested anonymous browser run.
    const expiry = new Date(Math.max(Date.now(), Date.parse(serverTime.headers.get('Date'))) + 5000);
    expiryInput.value = new Date(expiry.getTime() - expiry.getTimezoneOffset() * 60000).toISOString().slice(0, 19);
    expiryInput.dispatchEvent(new Event('input', { bubbles: true }));
    fillAdmin(maxDownloads, '1');
    dialog.querySelector('.share-manager-form').requestSubmit();
    await wait(() => { const url = dialog.querySelector('.share-manager-capability output')?.textContent; return url?.startsWith(location.origin + '/s/gfs_v2_') && url !== detail; });
    const expiredDetail = dialog.querySelector('.share-manager-capability output').textContent;
    if (expiredDetail === detail) throw Error('expired Share reused revoked token');
    const freshMeta = await fetch(expiredDetail + '/metadata', { credentials: 'omit', cache: 'no-store' });
    if (freshMeta.status !== 200) throw Error('short-lived Share did not become active: ' + freshMeta.status);
    const freshEntries = await fetch(expiredDetail + '/entries?limit=50', { credentials: 'omit', cache: 'no-store' });
    const freshEntry = freshEntries.status === 200 && (await freshEntries.json()).files.find(x => x.name === 'real-e2e-note.txt');
    if (!freshEntry) throw Error('short-lived Share entry missing');
    stage = 'concurrent folder share downloads';
    if ((await fetch('/assets/real-browser-driver.js?arm-concurrent=1')).status !== 204) throw Error('could not arm concurrent downloads');
    const competing = await Promise.all([0, 1].map(() => fetch(new URL(freshEntry.download_url, location.origin).href, { credentials: 'omit', cache: 'no-store' }).then(async response => ({ status: response.status, body: await response.text() }))));
    if (competing.filter(x => x.status === 200 && x.body === 'real browser folder share').length !== 1 || competing.filter(x => x.status === 404).length !== 1) throw Error('concurrent Share limit: ' + competing.map(x => x.status).join(','));
    stage = 'expired folder share';
    if ((await fetch('/assets/real-browser-driver.js?wait-share-expiry=1')).status !== 204) throw Error('server did not reach Share expiry');
    for (const [route, path] of [['page', expiredDetail], ['metadata', expiredDetail + '/metadata'], ['entries', expiredDetail + '/entries?limit=50'], ['download', new URL(freshEntry.download_url, location.origin).href]]) {
      const response = await fetch(path, { credentials: 'omit', cache: 'no-store' });
      if (response.status !== 404) throw Error('expired Share ' + route + ' still available: ' + response.status);
    }
    dialog.querySelector('.share-manager-header .icon-button').click();
    stage = "recycle and restore";
    const currentNote = [...library.querySelectorAll('#resource-list > li')].find(x => x.querySelector('.resource-identity strong')?.textContent === 'real-e2e-note.txt');
    currentNote.querySelector('.row-more').click();
    currentNote.querySelector('.row-options .button-danger').click(); currentNote.querySelector('.row-options .button-danger').click();
    await wait(() => ![...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    await navigate('recycle');
    const recycle = document.querySelector('.recycle-panel');
    await wait(() => [...recycle.querySelectorAll('.recycle-list .recycle-name strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    const recycled = [...recycle.querySelectorAll('.recycle-list li')].find(x => x.querySelector('.recycle-name strong')?.textContent === 'real-e2e-note.txt');
    const restore = recycled.querySelector('.recycle-actions .button-secondary');
    if (!restore.getAttribute('aria-label')?.includes('real-e2e-note.txt') || restore.disabled) throw Error('recycle restore has no available keyboard name');
    restore.focus(); if (document.activeElement !== restore) throw Error('recycle restore cannot receive focus');
    restore.click();
    await wait(() => ![...recycle.querySelectorAll('.recycle-list .recycle-name strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    await wait(() => [...library.querySelectorAll('#resource-list .resource-identity strong')].some(x => x.textContent === 'real-e2e-note.txt'));
    stage = 'rename tag';
    await navigate('library');
    if (library.querySelector('.tag-manager').hidden) library.querySelector('.tag-toggle').click();
    await waitDOM(() => library.querySelector('.tag-manager').offsetWidth);
    const tagRow = [...library.querySelectorAll('.tag-manager li')].find(x => x.querySelector('span')?.textContent === 'real-e2e-tag');
    if (!tagRow) throw Error('tag disappeared after restore');
    const rename = tagRow.querySelector('.button-quiet');
    rename.focus(); if (document.activeElement !== rename) throw Error('tag rename cannot receive focus');
    rename.click();
    await waitDOM(() => tagRow.querySelector('input[aria-label]'));
    const tagName = tagRow.querySelector('input');
    if (!tagName?.getAttribute('aria-label')) throw Error('tag rename input has no accessible name');
    fillAdmin(tagName, 'real-e2e-tag-renamed');
    tagRow.querySelector('.button-secondary').click();
    await wait(() => tagRow.querySelector('span')?.textContent === 'real-e2e-tag-renamed' && [...library.querySelectorAll('#resource-list > li')].some(x => x.querySelector('.resource-identity strong')?.textContent === 'real-e2e-note.txt' && x.querySelector('.resource-facts')?.textContent.includes('real-e2e-tag-renamed')));
    stage = 'delete bound tag';
    const deletionRow = [...library.querySelectorAll('.tag-manager li')].find(x => x.querySelector('span')?.textContent === 'real-e2e-delete-tag');
    const noteRow = () => [...library.querySelectorAll('#resource-list > li')].find(x => x.querySelector('.resource-identity strong')?.textContent === 'real-e2e-note.txt');
    if (!deletionRow || !noteRow()?.querySelector('.resource-facts').textContent.includes('real-e2e-delete-tag')) throw Error('bound deletion fixture missing');
    const deletionButton = deletionRow.querySelector('.button-danger');
    deletionButton.click();
    await waitDOM(() => deletionButton.textContent === '确认删除');
    if ((await (await fetch('/assets/real-browser-driver.js?tag-deletes=1')).text()) !== '0') throw Error('first click sent tag DELETE');
    if (!deletionRow.isConnected || !noteRow()?.querySelector('.resource-facts').textContent.includes('real-e2e-delete-tag')) throw Error('confirmation removed tag early');
    deletionButton.click();
    await wait(() => !deletionRow.isConnected && noteRow() && !noteRow().querySelector('.resource-facts').textContent.includes('real-e2e-delete-tag'));
    if ((await (await fetch('/assets/real-browser-driver.js?tag-deletes=1')).text()) !== '1') throw Error('tag DELETE count differs');
    document.getElementById('refresh-button').click();
    await wait(() => !document.getElementById('refresh-button').disabled && noteRow() && ![...library.querySelectorAll('.tag-manager li span')].some(x => x.textContent === 'real-e2e-delete-tag'));
    if (!noteRow().querySelector('.resource-facts').textContent.includes('real-e2e-tag-renamed') || noteRow().querySelector('.resource-facts').textContent.includes('real-e2e-delete-tag')) throw Error('tag deletion refresh lost unrelated tag or retained deleted tag');
    stage = 'publish from private filter';
    await fetch('/assets/real-browser-driver.js?advance=1');
    library.querySelector('.filter-toggle').click();
    const filters = library.querySelector('.library-filters');
    const filterByPublication = async value => {
      const status = [...filters.querySelectorAll('select')].at(-1);
      status.value = value;
      status.dispatchEvent(new Event('change', { bubbles: true }));
      filters.requestSubmit();
      await waitDOM(() => filters.querySelector('button[type=submit]').disabled);
      stage = 'load ' + value + ' list';
      await wait(() => !filters.querySelector('button[type=submit]').disabled && noteRow());
      stage = 'load ' + value + ' publication';
      noteRow().querySelector('.resource-checkbox input').click();
      await waitDOM(() => library.querySelector('.resource-batch')?.offsetWidth && !noteRow().querySelector('.row-more').offsetWidth);
      noteRow().querySelector('.resource-checkbox input').click();
      await waitDOM(() => noteRow().querySelector('.row-more').offsetWidth);
      if (!noteRow().querySelector('.publish-entry').offsetWidth) noteRow().querySelector('.row-more').click();
      await waitDOM(() => noteRow().querySelector('.publish-entry').offsetWidth);
      noteRow().querySelector('.publish-entry').click();
    };
    await filterByPublication('private');
    await wait(() => library.querySelector('.publication-private button:not(:disabled)'));
    library.querySelector('.publication-private button').click();
    await wait(() => !noteRow() && !library.querySelector('.resource-batch'));
    stage = 'unpublish from public filter';
    await filterByPublication('public');
    await wait(() => library.querySelector('.publication-links a') && library.querySelector('.publication-actions button:not(:disabled)'));
    const noteURL = library.querySelector('.publication-links a:last-child').href;
    const notePath = library.querySelector('.publication-links a:first-child').pathname;
    const anonymousGet = path => fetch(path, { credentials: 'omit', cache: 'no-store' });
    const searchNotes = async () => {
      const response = await anonymousGet('/api/v1/publications?q=real-e2e-note.txt&tag=real-e2e-tag-renamed');
      if (response.status !== 200) throw Error('anonymous search: ' + response.status);
      return (await response.json()).publications;
    };
    const notes = await searchNotes();
    if (notes.length !== 1 || notes[0].detail_path !== notePath) throw Error('restored note missing from anonymous search');
    const noteAPI = '/api/v1/publications/' + notes[0].public_id;
    const detailResponse = await anonymousGet(noteAPI);
    if (detailResponse.status !== 200 || new URL((await detailResponse.json()).publication.raw_path, location.origin).href !== noteURL) throw Error('anonymous note detail mismatch');
    const noteResponse = await anonymousGet(noteURL);
    if (noteResponse.status !== 200 || await noteResponse.text() !== 'real browser folder share') throw Error('published note unavailable: ' + noteResponse.status + ' ' + noteResponse.headers.get('Content-Type'));
    library.querySelector('.publication-actions button').click();
    stage = 'unpublish note';
    await wait(() => !noteRow() && !library.querySelector('.resource-batch'));
    if ((await searchNotes()).length) throw Error('unpublished note remained searchable');
    for (const path of [noteAPI, noteURL]) {
      if (![404,410].includes((await anonymousGet(path)).status)) throw Error('unpublished note remained public');
    }
    filters.querySelector('button[type=button]').click();
    await wait(() => noteRow() && !document.getElementById('refresh-button').disabled);
    stage = 'move folder outside active Share';
    await fetch('/assets/real-browser-driver.js?advance=1');
    library.querySelector('.library-current > button').click();
    await wait(() => dialog.open && dialog.querySelector('.share-manager-form button:not(:disabled)'));
    dialog.querySelector('.share-manager-form').requestSubmit();
    await wait(() => dialog.querySelector('.share-manager-capability output')?.textContent.startsWith(location.origin + '/s/gfs_v2_'));
    const movingDetail = dialog.querySelector('.share-manager-capability output').textContent;
    const movingRoot = await fetch(movingDetail + '/entries?limit=50', { credentials: 'omit', cache: 'no-store' });
    if (movingRoot.status !== 200) throw Error('new folder Share unavailable');
    const movingChild = (await movingRoot.json()).folders.find(x => x.name === 'real-e2e-child');
    if (!movingChild) throw Error('child missing from active Share');
    const movingEntries = await fetch(movingDetail + '/entries?folder_id=' + movingChild.folder_id + '&limit=50', { credentials: 'omit', cache: 'no-store' });
    if (movingEntries.status !== 200) throw Error('shared child unavailable');
    const movingFile = (await movingEntries.json()).files.find(x => x.name === 'real-e2e-child.txt');
    if (!movingFile) throw Error('shared child file missing');
    dialog.querySelector('.share-manager-header .icon-button').click();
    await waitDOM(() => !dialog.open);
    const childButton = [...library.querySelectorAll('.folder-grid button')].find(x => x.querySelector('strong')?.textContent === 'real-e2e-child');
    childButton.focus(); if (document.activeElement !== childButton) throw Error('child folder keyboard focus unavailable');
    childButton.click();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === 'real-e2e-child' && !document.getElementById('refresh-button').disabled);
    library.querySelector('.folder-toggle').click();
    const folderEdit = library.querySelector('.folder-edit-form');
    const parentSelect = folderEdit.querySelector('select');
    const rootOption = [...parentSelect.options].find(x => x.textContent === '/');
    if (!rootOption || !parentSelect.closest('label')) throw Error('folder move selector missing label');
    parentSelect.value = rootOption.value; parentSelect.dispatchEvent(new Event('change', { bubbles: true }));
    folderEdit.requestSubmit();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === '根目录' && !document.getElementById('refresh-button').disabled);
    const movedRoot = await fetch(movingDetail + '/entries?limit=50', { credentials: 'omit', cache: 'no-store' });
    if (movedRoot.status !== 200 || (await movedRoot.json()).folders.some(x => x.folder_id === movingChild.folder_id)) throw Error('moved child still listed in Share');
    if ((await fetch(movingDetail + '/entries?folder_id=' + movingChild.folder_id + '&limit=50', { credentials: 'omit', cache: 'no-store' })).status !== 404) throw Error('moved child remains browsable');
    if ((await fetch(new URL(movingFile.download_url, location.origin).href, { credentials: 'omit', cache: 'no-store' })).status !== 404) throw Error('moved child remains downloadable');
    stage = 'permanent delete child';
    await fetch('/assets/real-browser-driver.js?advance=1');
    [...library.querySelectorAll('.folder-grid button')].find(x => x.textContent.includes('real-e2e-child')).click();
    await wait(() => library.querySelector('.library-trail button:last-child')?.textContent === 'real-e2e-child' && !document.getElementById('refresh-button').disabled);
    const purgeChild = [...library.querySelectorAll('#resource-list > li')].find(x => x.querySelector('.resource-identity strong')?.textContent === 'real-e2e-child.txt');
    stage = 'recycle child for purge';
    purgeChild.querySelector('.row-more').click();
    purgeChild.querySelector('.row-options .button-danger').click();
    await new Promise(resolve => setTimeout(resolve, 0));
    purgeChild.querySelector('.row-options .button-danger').click();
    await navigate('recycle');
    const recycledChild = () => [...recycle.querySelectorAll('.recycle-list li')].find(x => x.querySelector('.recycle-name strong')?.textContent === 'real-e2e-child.txt');
    await wait(() => recycledChild() && !recycledChild().querySelector('.button-danger').disabled);
    const purgeButton = recycledChild().querySelector('.button-danger');
    stage = 'confirm child purge';
    purgeButton.click();
    await wait(() => purgeButton.textContent.trim() === '确认永久删除');
    if ((await (await fetch('/assets/real-browser-driver.js?purge-requests=1')).text()) !== '0') throw Error('first click requested purge');
    stage = 'submit child purge';
    recycle.querySelector('dialog[open] .button-danger').click();
    await wait(() => !recycledChild() && recycle.querySelector('[role="status"]')?.textContent.includes('永久删除请求已提交，文件将由后台清理'));
    if ((await (await fetch('/assets/real-browser-driver.js?purge-requests=1')).text()) !== '1') throw Error('purge request count differs');
    recycle.querySelector('.recycle-heading button').click();
    await wait(() => !recycle.querySelector('.recycle-heading button').disabled);
    if (recycledChild()) throw Error('purge request returned after refresh');
    stage = 'logout';
    if ((await fetch('/assets/real-browser-driver.js?arm-delayed=1')).status !== 204) throw Error('could not arm delayed response');
    const originalFetch = window.fetch;
    let finishOldRead;
    const oldRead = new Promise(resolve => { finishOldRead = resolve; });
    window.fetch = function(...args) {
      const response = originalFetch.apply(this, args);
      if (args[0] === '/api/v1/groups?limit=20') response.then(value => {
        const read = value.text.bind(value);
        value.text = async () => { const body = await read(); finishOldRead({ status: value.status, body }); return body; };
      }, () => finishOldRead({ status: 0, body: '' }));
      return response;
    };
    await navigate('admin');
    document.querySelector('.admin-heading button').click();
    await waitDOM(() => document.querySelector('.admin-heading button')?.disabled === true);
    const logout = document.getElementById("logout-button");
    logout.focus(); if (document.activeElement !== logout) throw Error("logout keyboard focus unavailable");
    logout.click();
    await waitDOM(() => document.getElementById("login-view")?.hidden === false && document.getElementById("app-view")?.hidden === true);
    const session = await fetch("/auth/session"); if (session.status !== 401) throw Error("logged-out session still valid");
    stage = 'ordinary user session';
    fill('username', 'real-e2e-user'); fill('password', 'real-e2e-password'); document.getElementById('login-form').requestSubmit();
    await waitDOM(() => document.getElementById('app-view')?.hidden === false && document.getElementById('account-name')?.textContent === 'real-e2e-user');
    if (document.querySelector('.admin-panel')) throw Error('administrator controls leaked into ordinary session');
    stage = 'delayed old administrator response';
    if ((await fetch('/assets/real-browser-driver.js?release-delayed=1')).status !== 204) throw Error('old response release failed');
    const oldResponse = await oldRead;
    window.fetch = originalFetch;
    if (oldResponse.status !== 200 || !oldResponse.body.includes('real-e2e-renamed')) throw Error('Vue refresh did not read the old administrator list');
    await new Promise(resolve => setTimeout(resolve, 0));
    if (document.querySelector('.admin-panel') || document.getElementById('account-name')?.textContent !== 'real-e2e-user' || document.getElementById('app-view')?.hidden) throw Error('old administrator response rewrote ordinary session');
    if (document.getElementById('admin-app')?.textContent.includes('real-e2e-renamed') || document.getElementById('admin-app')?.textContent.includes('real-e2e-uncertain')) throw Error('old Vue administrator list rewrote ordinary session');
    await fetch('/assets/real-browser-driver.js?advance=1');
    const forbidden = await fetch('/api/v1/groups?limit=20');
    if (forbidden.status !== 403) throw Error('ordinary session accessed administrator groups: ' + forbidden.status);
    const deniedStats = await fetch('/api/v1/admin/publication-stats?days=7');
    if (deniedStats.status !== 403) throw Error('ordinary session publication stats: ' + deniedStats.status);
    document.documentElement.dataset.realBrowserE2e = "passed";
  } catch (error) { document.documentElement.dataset.realBrowserE2e = stage + ": " + error.message + ": " + (document.querySelector('.library-panel .status-line.error')?.textContent || '').slice(0, 40); }
})();`
