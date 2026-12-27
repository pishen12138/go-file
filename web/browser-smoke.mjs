import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { access, mkdtemp, readFile, rm } from "node:fs/promises";
import http from "node:http";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

if (process.platform === "win32") throw new Error("browser smoke is Linux-only; use Debian Chromium");

const projectRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const assetsRoot = path.join(projectRoot, "internal", "webui", "assets");
const stats = {
  storage: { committed_bytes: 2048, reserved_bytes: 512, limit_bytes: 8192, committed_count: 3, reserved_count: 1, limit_count: 12 },
  monthly_egress: { period_start_utc: "2026-09-01T00:00:00Z", period_end_utc: "2026-10-01T00:00:00Z", committed_bytes: 4096, reserved_bytes: 0, limit_bytes: 16384 },
  effective_download_bandwidth_bps: 1024
};
const adminStats = {
  storage: { committed_bytes: 4096, reserved_bytes: 512, committed_count: 6, reserved_count: 1 },
  monthly_egress: { period_start_utc: "2026-09-01T00:00:00Z", period_end_utc: "2026-10-01T00:00:00Z", committed_bytes: 8192, reserved_bytes: 256 }
};
const adminCapabilities = { can_login: true, can_upload_web: true, can_upload_api: true, can_publish_public: true, can_create_private_share: true, can_share_folder: true, can_create_api_token: true };
const adminLimits = { storage_quota_bytes: 0, max_file_size_bytes: 0, max_file_count: 0, monthly_egress_bytes: 0, download_bandwidth_bps: 0, max_share_lifetime_seconds: 0, max_share_downloads: 0 };
const adminGroup = { id: 2, name: "Administrators", system_key: "default_admin", status: "active", policy_version: 1, capabilities: adminCapabilities, numeric_limits: adminLimits, created_at: "2026-09-01T00:00:00Z", updated_at: "2026-09-01T00:00:00Z" };
const adminUser = { id: 1, username: "browser-smoke", role: "admin", status: "active", group: { id: 2, name: "Administrators", system_key: "default_admin", status: "active", policy_version: 1 }, created_at: "2026-09-01T00:00:00Z", updated_at: "2026-09-01T00:00:00Z" };
let adminGroups = [adminGroup, { ...adminGroup, id: 1, name: "Users", system_key: "default_user" }];
let adminUsers = [{ ...adminUser, id: 3 }, { ...adminUser, role: "user", username: "older-user" }];
const adminResources = [{ owner_user_id: 9, resource: { id: 9, folder_id: 2, name: "hidden.txt", title: "Hidden resource", description: "", tag_ids: [], type: "file", state: "active", size_bytes: 42, created_at: "2026-09-01T00:00:00Z", updated_at: "2026-09-01T00:00:00Z" }, publication_state: { resource_id: 9, publication: { id: 19, public_id: "H".repeat(43), state: "hidden", publisher: "owner", view_count: 1, download_count: 0, published_at: "2026-09-01T00:00:00Z" }, active_block: null } }, { owner_user_id: 10, resource: { id: 8, folder_id: 2, name: "blocked.txt", title: "Blocked resource", description: "", tag_ids: [], type: "text", state: "recycled", size_bytes: 12, created_at: "2026-09-01T00:00:00Z", updated_at: "2026-09-01T00:00:00Z" }, publication_state: { resource_id: 8, publication: null, active_block: { reason: "policy", blocked_at: "2026-09-01T00:00:00Z" } } }];
const adminPages = [];
adminResources.push({ ...structuredClone(adminResources[0]), owner_user_id: 11, resource: { ...adminResources[0].resource, id: 7, name: "private-admin.txt", title: "Private resource" }, publication_state: { resource_id: 7, publication: null, active_block: null } }, { ...structuredClone(adminResources[0]), owner_user_id: 12, resource: { ...adminResources[0].resource, id: 6, name: "unpublished.txt", title: "Owner unpublished" }, publication_state: { resource_id: 6, publication: { ...adminResources[0].publication_state.publication, id: 16, state: "unpublished" }, active_block: null } });
const governanceRequests = [];
let governanceSerial = 20;
let governanceHideFault = true, governanceRotateConflict = true, governanceReadFault = false;
let resourceListReads = 0;
let statsReads = 0;
let adminOverride = { user_id: 10, policy_version: 1, capabilities: Object.fromEntries(Object.keys(adminCapabilities).map((key) => [key, null])), numeric_limits: Object.fromEntries(Object.keys(adminLimits).map((key) => [key, null])), created_at: adminUser.created_at, updated_at: adminUser.updated_at };
const adminMutations = [];
let groupConflict = true;
let statusTransportFailure = true;
let overrideContractFailure = true;
const publicID = "A".repeat(43);
const shareToken = `gfs_v2_${"A".repeat(43)}`;
const oneTimeToken = `gfp_v2_${"A".repeat(22)}_${"A".repeat(43)}`;
const publication = {
  public_id: publicID,
  name: "release.txt",
  title: "Release notes",
  description: "Public artifact",
  tags: ["docs"],
  type: "file",
  publisher: "operator",
  size_bytes: 42,
  view_count: 3,
  download_count: 2,
  published_at: "2026-09-21T00:00:00Z",
  detail_path: `/r/${publicID}`,
  raw_path: `/u/${publicID}/release.txt`
};
let scenario = "anonymous";
const authRequests = [];
let authVariant = "normal";
let authChecks = 0;
let authBegins = 0;
const publicImage = (id, title) => ({ ...publication, public_id: id.repeat(43), name: "photo.png", title, description: "Photo", tags: ["blue+green"], publisher: "Alice Smith", type: "image", detail_path: "/r/" + id.repeat(43), raw_path: "/u/" + id.repeat(43) + "/photo.png" });
const publicFixtures = [publication, publicImage("I", "Photo one"), publicImage("J", "Photo two"), { ...publication, public_id: "T".repeat(43), name: "note.txt", title: "Plain note", type: "text", detail_path: "/r/" + "T".repeat(43), raw_path: "/u/" + "T".repeat(43) + "/note.txt" }];
const imageRequests = [];
const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jO1sAAAAASUVORK5CYII=", "base64");
let publicAppendFailure = true;
let imageDetailFailure = true;
const publicFilterDriver = `
(async () => {
  const wait = async (check) => { for (let i = 0; i < 800; i++) { if (check()) return; await new Promise(r => setTimeout(r, 25)); } throw new Error("public filter timeout"); };
  const input = (id, value) => { const element = document.getElementById(id); element.value = value; element.dispatchEvent(new Event(element.tagName === "SELECT" ? "change" : "input", { bubbles: true })); };
  try {
    if (location.pathname.startsWith('/r/')) {
      await wait(() => document.querySelector('.public-catalog [role="alert"]'));
      if (document.querySelector('.public-search, .public-empty, .public-download') || !document.querySelector('.public-back[href="/"]')) throw new Error('wrong detail failure view');
      document.querySelector('.public-catalog section button').click();
      await wait(() => document.querySelectorAll('.public-link-tools button').length === 5);
      const buttons = [...document.querySelectorAll('.public-link-tools button')];
      const labels = buttons.map(button => button.textContent);
      const markdown = buttons.find(button => button.textContent === 'Markdown');
      Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined });
      document.execCommand = () => false;
      markdown.click();
      await wait(() => document.querySelector('.public-detail [role="alert"]')?.textContent.includes('复制失败'));
      if (buttons.some((button, i) => button.textContent !== labels[i])) throw new Error('copy failure lost labels');
      document.execCommand = command => command === 'copy' && document.querySelector('textarea[readonly]').value === '![photo.png](' + document.querySelector('.public-download').href + ')';
      markdown.click();
      await wait(() => markdown.textContent.includes('已复制') && !document.querySelector('.public-detail [role="alert"]'));
      document.documentElement.dataset.copySmoke = 'passed';
      return;
    }
    await wait(() => document.querySelector(".public-grid")?.textContent.includes("Release notes"));
    if (!document.getElementById('login-view').hidden) throw new Error('login visible on public home');
    document.querySelector('.public-login-link').click();
    await wait(() => !document.getElementById('login-view').hidden && !document.querySelector('.public-catalog'));
    history.back();
    await wait(() => document.querySelector('.public-grid'));
    const form = document.querySelector(".public-search"), panel = document.querySelector(".public-catalog");
    const category = index => panel.querySelectorAll('.catalog-nav button')[index];
    panel.querySelector('summary').click();
    input("public-sort", "views");
    await Promise.resolve();
    await wait(() => document.querySelector('.public-grid') && !category(1).disabled);
    input("public-query", "photo"); input("public-tag", "blue+green"); input("public-publisher", "Alice Smith"); category(1).click(); form.requestSubmit(); form.requestSubmit();
    await wait(() => panel.textContent.includes("Photo one") && panel.querySelectorAll(".public-grid > li").length === 1 && panel.querySelector(".public-more") && !form.querySelector('button[type="submit"]').disabled);
    if (panel.textContent.includes("Release notes")) throw new Error("new filters retained old results");
    input("public-query", "draft"); input("public-tag", "draft"); input("public-publisher", "other");
    panel.querySelector(".public-more").click();
    await wait(() => panel.querySelector('[role="alert"]'));
    if (!panel.textContent.includes("Photo one") || !panel.querySelector(".public-more")) throw new Error("append error discarded page or retry cursor");
    panel.querySelector(".public-more").click();
    await wait(() => panel.textContent.includes("Photo two") && !panel.querySelector(".public-more"));
    if (panel.querySelectorAll(".public-grid > li").length !== 2) throw new Error("pagination did not append exactly once");
    const choices = panel.querySelectorAll(".resource-views button");
    choices[0].click(); await wait(() => panel.querySelector(".public-list"));
    if (panel.querySelector("img")) throw new Error("list fetched image preview");
    choices[2].click(); await wait(() => panel.querySelector(".public-gallery img"));
    for (const image of panel.querySelectorAll("img")) image.scrollIntoView();
    await wait(() => panel.querySelector("img")?.naturalWidth === 1 && panel.textContent.includes("图片预览不可用"));
    if (panel.querySelectorAll(".public-gallery > li").length !== 2 || panel.querySelector("img").getAttribute("src") !== "/u/" + "I".repeat(43) + "/photo.png" || choices[2].getAttribute("aria-pressed") !== "true") throw new Error("gallery target or selected state mismatch");
    choices[1].click(); await wait(() => panel.querySelector(".public-card"));
    if (panel.querySelector("img") || panel.querySelectorAll(".public-card > li").length !== 2) throw new Error("cards lost image page or retained preview");
    panel.querySelector('.public-reset').click();
    await wait(() => panel.textContent.includes("Release notes") && !form.querySelector('button[type="submit"]').disabled);
    if (["public-query", "public-tag", "public-publisher"].some(id => document.getElementById(id).value) || category(0).getAttribute('aria-pressed') !== 'true') throw new Error("reset retained filters");
    category(2).click();
    await wait(() => panel.querySelectorAll(".public-grid > li").length === 1 && !form.querySelector('button[type="submit"]').disabled);
    if (!panel.textContent.includes("Release notes") || panel.textContent.includes("Photo one")) throw new Error("file filter includes images");
    input("public-publisher", "a".repeat(192)); choices[2].click();
    await wait(() => panel.querySelector('[role="alert"]')?.textContent.includes("长度"));
    if (!panel.querySelector('.public-card') || category(2).getAttribute('aria-pressed') !== 'true') throw new Error('invalid draft switched public gallery');
    input("public-publisher", "");
    const fetchBeforeGallery = window.fetch;
    let attempts = 0;
    window.fetch = async (...args) => {
      if (!String(args[0]).includes('/api/v1/publications?')) return fetchBeforeGallery(...args);
      attempts++;
      return attempts === 1 ? new Response(null, {status: 503}) : Response.json({publications: [], has_more: false, next_cursor: null});
    };
    choices[2].click();
    await wait(() => attempts === 1 && choices[2].getAttribute('aria-pressed') === 'true' && panel.querySelector('[role="alert"]') && !choices[2].disabled);
    choices[2].click();
    await wait(() => attempts === 2 && panel.querySelector('.public-empty') && !choices[2].disabled);
    window.fetch = fetchBeforeGallery;
    choices[1].click(); await wait(() => !category(3).disabled);
    category(3).click();
    await wait(() => panel.textContent.includes("Plain note") && !form.querySelector('button[type="submit"]').disabled);
    input("public-publisher", "missing"); form.requestSubmit();
    await wait(() => panel.querySelector(".public-empty"));
    input("public-publisher", "a".repeat(192)); form.requestSubmit();
    await wait(() => panel.querySelector('[role="alert"]')?.textContent.includes("长度"));
    document.querySelector('[data-locale="en"]').click();
    await wait(() => document.getElementById("public-publisher").placeholder === "Exact publisher name");
    if (form.scrollWidth > form.clientWidth + 1) throw new Error("public filters overflow viewport");
    panel.querySelector('.public-reset').focus();
    if (document.activeElement !== panel.querySelector('.public-reset')) throw new Error("reset is not focusable");
    const nativeFetch = window.fetch; let release, waiting = false;
    window.fetch = async (...args) => { const result = await nativeFetch(...args); waiting = true; return new Promise(resolve => { release = () => resolve(result); }); };
    panel.querySelector('.public-reset').click(); await wait(() => waiting);
    window.dispatchEvent(new CustomEvent("gfs:session", { detail: { public: false } })); release(); window.fetch = nativeFetch;
    await new Promise(r => setTimeout(r, 25));
    if (document.querySelector(".public-catalog")) throw new Error("late public request reopened hidden catalog");
    document.documentElement.dataset.publicFiltersSmoke = "passed";
  } catch (error) { document.documentElement.dataset.publicFiltersSmoke = "PUBLIC_FILTER_FAIL: " + error.message; }
})();`;
const authDriver = `
(async () => {
  const wait = async (check) => { for (let i = 0; i < 800; i++) { if (check()) return; await new Promise(r => setTimeout(r, 25)); } throw new Error("auth timeout"); };
  const field = (id, value) => { document.getElementById(id).value = value; };
  try {
    await wait(() => document.getElementById("setup-view")?.hidden === false);
    field("setup-username", "smoke-admin"); field("setup-password", "initial password"); field("setup-password-confirm", "mismatch"); field("setup-token", "A".repeat(43));
    const setup = document.getElementById("setup-form"); setup.requestSubmit();
    await wait(() => document.getElementById("setup-status").textContent.includes("一致"));
    field("setup-password-confirm", "initial password"); field("setup-token", "A".repeat(42) + "B"); setup.requestSubmit();
    await wait(() => document.activeElement.id === "setup-token");
    field("setup-token", "A".repeat(43)); setup.requestSubmit(); setup.requestSubmit();
    if (document.body.dataset.authVariant === "uncertain") {
      await wait(() => !document.getElementById("setup-recheck").hidden && !document.getElementById("setup-recheck").disabled && document.getElementById("setup-status").textContent.includes("不确定"));
      document.querySelector('[data-locale="en"]').click();
      if (document.getElementById("setup-button").textContent.includes("Creating")) throw new Error("locked setup looks busy");
      if (!document.getElementById("setup-button").disabled || document.getElementById("setup-view").hidden) throw new Error("unconfirmed bootstrap unlocked");
      document.getElementById("setup-recheck").click();
      await wait(() => document.getElementById("login-view").hidden === false);
    }
    await wait(() => document.getElementById("login-view").hidden === false);
    if (["setup-password", "setup-password-confirm", "setup-token"].some(id => document.getElementById(id).value)) throw new Error("setup secrets retained");
    document.querySelector('[data-locale="en"]').click();
    if (document.getElementById("login-button").textContent !== "Sign in") throw new Error("auth localization failed");
    field("username", "smoke-admin"); field("password", "wrong password");
    const login = document.getElementById("login-form"); login.requestSubmit(); login.requestSubmit();
    await wait(() => !document.getElementById("login-button").disabled && !document.getElementById("password").value);
    field("password", "wrong password"); login.requestSubmit();
    await wait(() => !document.getElementById("login-button").disabled && !document.getElementById("password").value);
    field("password", "initial password"); login.requestSubmit();
    await wait(() => document.getElementById("app-view").hidden === false);
    if (document.getElementById("password").value || document.querySelector(".admin-panel")) throw new Error("login cleanup or role gating failed");
    document.documentElement.dataset.authSmoke = "passed";
  } catch (error) { document.documentElement.dataset.authSmoke = "failed"; document.body.append(Object.assign(document.createElement("p"), { textContent: "AUTH_FAIL: " + error.message + "; setup=" + document.getElementById("setup-view")?.hidden + "; login=" + document.getElementById("login-view")?.hidden })); }
})();`;
const publicationQueries = [];
const shareEntryQueries = [];
const shareReads = [];
const shareRetryDriver = `
(async () => {
  const find = selector => document.querySelector('.share-page ' + selector);
  const wait = async selector => {
    for (let i = 0; i < 200; i++) {
      if (find(selector)) return find(selector);
      await new Promise(resolve => setTimeout(resolve, 20));
    }
    throw Error(selector);
  };
  async function retry() {
    const button = await wait('.share-retry');
    if (button.textContent !== '重试') throw Error('missing retry label');
    window.dispatchEvent(new CustomEvent('gfs:locale', { detail: { locale: 'en' } }));
    await Promise.resolve();
    if (button.textContent !== 'Retry') throw Error('missing English retry label');
    window.dispatchEvent(new CustomEvent('gfs:locale', { detail: { locale: 'zh-CN' } }));
    button.focus();
    if (document.activeElement !== button || !find('[role=alert]')) throw Error('retry inaccessible');
    button.click(); button.click();
    await Promise.resolve();
  }
  await retry();
  await retry();
  (await wait('.share-more')).click();
  await wait('.share-retry');
  if (!find('.share-file') || find('.share-more')) throw Error('lost first page');
  await retry();
  await wait('.share-file + .share-file');
  if (document.querySelectorAll('.share-file').length !== 2 || document.documentElement.scrollWidth > innerWidth) throw Error('bad append or overflow');
  find('.share-folder').click();
  await retry();
  await wait('.share-parent');
  if (find('.share-file') || find('[role=alert]')) throw Error('stale folder state');
  find('.share-parent').click();
  await wait('h1[role=alert]');
  if (find('.share-browser') || find('a[href*="download"]')) throw Error('stale share links');
  document.documentElement.dataset.shareRetry = 'passed';
})();`;
const tokenMutations = [];
const uploadMutations = [];
const recycleQueries = [];
const recycleMutations = [];
const activeResourceQueries = [];
const libraryMutations = [];
const publicationMutations = [];
const shareQueries = [];
const shareMutations = [];
const mockFailures = [];
const uploadAttempts = new Map();
let activeUploads = 0;
let maxActiveUploads = 0;
let nextTokenID = 12;
let tokens = [{
  id: 11, name: "Existing curl", scopes: ["upload:file"], expires_at: new Date(Date.now() + 86400000).toISOString(),
  last_used_at: null, revoked_at: null, created_at: "2026-09-01T00:00:00Z"
}];
const recycledResource = (id, name) => ({
  id, folder_id: 1, name, title: "", description: "", tag_ids: [], type: "file", state: "recycled", size_bytes: id,
  created_at: "2026-09-22T00:00:00Z", updated_at: "2026-09-23T00:00:00Z"
});
let recycled = [recycledResource(31, "restore.txt"), recycledResource(32, "purge.txt"), recycledResource(33, "uncertain.txt"), recycledResource(34, "older.txt")];
const restored = new Map();
const stamp = "2026-09-23T00:00:00Z";
const folder = (id, parentID, name) => ({ id, parent_id: parentID, name, created_at: stamp, updated_at: stamp });
const tag = (id, name) => ({ id, name, created_at: stamp, updated_at: stamp });
let folders = [folder(2, 1, "docs")];
let tags = [tag(3, "important")];
let nextFolderID = 5;
let nextTagID = 6;
const activeResources = new Map([[41, {
  id: 41, folder_id: 1, name: "report.txt", title: "Report", description: "Quarterly", tag_ids: [], type: "file", state: "active", size_bytes: 41,
  created_at: stamp, updated_at: stamp
}]]);
const uploadMetadata = new Map();
let managedPublication = null;
let managedPublicIDSerial = 1;
const nextManagedPublicID = () => String.fromCharCode(65 + managedPublicIDSerial++).repeat(43);
let managedPublicID = nextManagedPublicID();
let managedPublicationID = 51;
let failShareRefresh = false;
let managedShares = [{
  id: 60, target_type: "resource", target_id: 41, sharer_display_name: "browser-smoke", status: "active",
  expires_at: new Date(Date.now() + 86400000).toISOString(), revoked_at: null, max_downloads: 4, consumed_downloads: 0,
  remaining_downloads: 4, page_views: 0, created_at: "2026-09-23T00:00:00Z"
}];
let nextShareID = 61;
let viewsOnly = false;
let filtersOnly = false;
let batchOnly = false;
let batchMode = "normal";
const batchRequests = [];
const batchResources = new Map();
function resetBatchResources() {
  batchResources.clear();
  for (const id of [71, 72, 73, 74]) batchResources.set(id, { id, folder_id: 1, name: "batch-" + id + ".png", title: "current title", description: "current description", tag_ids: [99], type: "file", state: "active", size_bytes: 41, created_at: stamp, updated_at: stamp });
}
const batchDriver = `
(async () => {
  const wait = async check => { for (let i = 0; i < 1000; i++) { if (check()) return; await new Promise(r => setTimeout(r, 25)); } throw new Error("batch timeout"); };
  const select = (node, value) => { node.value = value; node.dispatchEvent(new Event("change", { bubbles: true })); };
  let stage = "initial";
  try {
    await wait(() => document.querySelector(".library-list > li") && !document.querySelector(".resource-views button").disabled);
    const panel = document.querySelector(".library-panel"), views = panel.querySelectorAll(".resource-views button");
    const all = () => panel.querySelector(".resource-selection button").click();
    const clear = () => panel.querySelectorAll(".resource-selection button")[1].click();
    const count = n => panel.querySelector(".resource-selection span").textContent.includes(" " + n + " ");
    const idle = () => !views[0].disabled;
    all(); await wait(() => count(2));
    stage = "card-selection"; views[1].click(); await wait(() => panel.querySelector(".library-card") && panel.querySelectorAll('.resource-checkbox input:checked').length === 2);
    stage = "gallery-selection"; views[2].click(); await wait(() => idle() && panel.querySelector(".library-gallery") && count(0));
    all(); await wait(() => count(2));
    panel.querySelector(".library-more").click(); await wait(() => idle() && panel.querySelectorAll(".library-list > li").length === 4);
    if (!count(2)) throw new Error("append lost selection");
    all(); await wait(() => count(4)); clear(); await wait(() => count(0)); all(); await wait(() => panel.querySelector(".resource-batch"));
    stage = "add-tags";
    let form = panel.querySelector(".resource-batch"); select(form.querySelector("select"), "add_tags");
    await wait(() => form.querySelector('input[type="checkbox"]')); form.querySelector('input[type="checkbox"]').click();
    form.requestSubmit(); form.requestSubmit();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout unlocked during batch");
    await wait(() => idle() && panel.querySelectorAll('.batch-results [data-state="success"]').length === 4);
    if (!count(0)) throw new Error("successful targets remained selected");
    stage = "remove-tags"; all(); await wait(() => panel.querySelector(".resource-batch")); form = panel.querySelector(".resource-batch"); select(form.querySelector("select"), "remove_tags"); form.requestSubmit();
    await wait(() => idle() && panel.querySelectorAll('.batch-results [data-state="success"]').length === 4 && !panel.querySelector(".resource-batch"));
    stage = "move"; all(); await wait(() => panel.querySelector(".resource-batch")); form = panel.querySelector(".resource-batch"); select(form.querySelector("select"), "move"); await wait(() => form.querySelectorAll("select").length === 2); select(form.querySelectorAll("select")[1], "2"); form.requestSubmit();
    await wait(() => idle() && !panel.querySelector(".library-list") && panel.querySelectorAll('.batch-results [data-state="success"]').length === 4);
    stage = "folder"; panel.querySelector(".folder-grid button").click(); await wait(() => idle() && panel.querySelectorAll(".library-list > li").length === 2 && count(0));
    panel.querySelector(".library-more").click(); await wait(() => idle() && panel.querySelectorAll(".library-list > li").length === 4);
    stage = "recycle-confirm"; all(); await wait(() => panel.querySelector(".resource-batch")); form = panel.querySelector(".resource-batch"); select(form.querySelector("select"), "recycle"); form.requestSubmit();
    await wait(() => form.querySelectorAll(".batch-confirmation li").length === 4);
    if (panel.querySelectorAll(".library-list > li").length !== 4) throw new Error("recycle ran before confirmation");
    form.requestSubmit(); await wait(() => idle() && !panel.querySelector(".library-list") && panel.querySelectorAll('.batch-results [data-state="success"]').length === 4);
    stage = "uncertain-partial";
    await fetch("/batch/reset"); panel.querySelector(".library-trail button").click(); await wait(() => idle() && panel.querySelectorAll(".library-list > li").length === 2);
    panel.querySelector(".library-more").click(); await wait(() => idle() && panel.querySelectorAll(".library-list > li").length === 4);
    all(); await wait(() => panel.querySelector(".resource-batch")); form = panel.querySelector(".resource-batch"); select(form.querySelector("select"), "add_tags"); await wait(() => form.querySelector('input[type="checkbox"]')); if (!form.querySelector('input[type="checkbox"]').checked) form.querySelector('input[type="checkbox"]').click(); form.requestSubmit();
    await wait(() => idle() && panel.querySelector('.batch-results [data-state="uncertain"]'));
    if (panel.querySelectorAll('.batch-results [data-state="success"]').length !== 1 || panel.querySelectorAll('.batch-results [data-state="failed"]').length !== 1 || panel.querySelectorAll('.batch-results [data-state="not_run"]').length !== 1) throw new Error("partial states missing");
    if (!panel.querySelector('.resource-batch button[type="submit"]').disabled) throw new Error("uncertain target not locked");
    panel.querySelector("#refresh-button").click(); await wait(() => idle() && count(0)); panel.querySelector(".library-more").click(); await wait(() => idle() && panel.querySelectorAll(".library-list > li").length === 4); all(); await wait(() => panel.querySelector(".resource-batch"));
    if (!panel.querySelector('.resource-batch button[type="submit"]').disabled) throw new Error("refresh cleared uncertain write lock");
    stage = "filters-clear"; clear(); all(); panel.querySelector(".library-filters").requestSubmit(); await wait(() => idle() && count(0));
    stage = "old-session"; await fetch("/batch/normal");
    const original = window.gfsLibraryAPI; let release, waiting = false;
    window.gfsLibraryAPI = { ...original, patchResource: async (...args) => { const response = await original.patchResource(...args); waiting = true; return new Promise(resolve => { release = () => resolve(response); }); } };
    clear(); panel.querySelector('.resource-checkbox input').click(); await wait(() => panel.querySelector(".resource-batch")); form = panel.querySelector(".resource-batch"); select(form.querySelector("select"), "move"); await wait(() => form.querySelectorAll("select").length === 2); select(form.querySelectorAll("select")[1], "2"); form.requestSubmit(); await wait(() => waiting);
    window.dispatchEvent(new CustomEvent("gfs:session", { detail: { authenticated: false } })); release(); window.gfsLibraryAPI = original; await new Promise(r => setTimeout(r, 25));
    if (panel.querySelector(".library-list") || panel.querySelector(".batch-results") || panel.querySelector(".resource-batch")) throw new Error("old Session restored batch state");
    document.documentElement.dataset.batchSmoke = "passed";
  } catch (error) { document.documentElement.dataset.batchSmoke = "BATCH_FAIL: " + stage + ": " + error.message; }
})();`;
const privateGalleryDriver = `
(async () => {
  const wait = async check => { for (let i = 0; i < 800; i++) { if (check()) return; await new Promise(r => setTimeout(r, 25)); } throw new Error("private views timeout"); };
  let stage = "initial";
  try {
    await wait(() => document.querySelector(".library-list > li"));
    const panel = document.querySelector(".library-panel"), choices = panel.querySelectorAll(".resource-views button");
    await wait(() => !choices[1].disabled);
    if (panel.querySelector("img")) throw new Error("default list fetched preview");
    stage = "card"; choices[1].click(); await wait(() => panel.querySelector(".library-card"));
    if (panel.querySelector("img")) throw new Error("cards fetched unverified preview");
    stage = "gallery failure";
    const beforeGallery = window.gfsLibraryAPI;
    window.gfsLibraryAPI = { ...beforeGallery, listResources: async () => { throw Error('mock unavailable'); } };
    choices[2].click();
    await wait(() => !choices[2].disabled && panel.querySelector('.library-resources [role="alert"]'));
    if (panel.textContent.includes('没有匹配的资源') || panel.textContent.includes('No matching resources')) throw Error('read failure reported as empty');
    window.gfsLibraryAPI = beforeGallery;
    stage = "gallery"; choices[2].click();
    await wait(() => panel.querySelector(".library-gallery img"));
    if (panel.querySelector('.library-resources [role="alert"]')) throw Error('retry retained gallery failure');
    stage = "preview-loading";
    panel.querySelector("img").scrollIntoView();
    await wait(() => panel.querySelector("img").naturalWidth === 1 && !choices[2].disabled);
    if (panel.querySelector("img").getAttribute("src") !== "/api/v1/resources/42/preview" || choices[2].getAttribute("aria-pressed") !== "true" || panel.querySelectorAll(".library-list > li").length !== 1) throw new Error("private image page target mismatch");
    const filters = panel.querySelector(".library-filters"), query = document.querySelector(".library-searchbox input");
    query.value = "unsubmitted"; query.dispatchEvent(new Event("input", { bubbles: true }));
    stage = "append"; panel.querySelector(".library-more").click();
    await wait(() => panel.querySelectorAll(".library-list > li").length === 2 && !panel.querySelector(".library-more"));
    for (const image of panel.querySelectorAll("img")) image.scrollIntoView();
    await wait(() => panel.textContent.includes("图片预览不可用") || panel.textContent.includes("Image preview unavailable"));
    if (panel.querySelector(".library-resources").scrollWidth > panel.querySelector(".library-resources").clientWidth + 1) throw new Error("gallery overflows viewport");
    stage = "list"; await wait(() => !choices[0].disabled); choices[0].click(); await wait(() => panel.querySelector(".library-list.library-list"));
    if (panel.querySelector("img")) throw new Error("list retained private preview");
    stage = "reset"; filters.querySelector('button[type="button"]').click();
    await wait(() => !choices[2].disabled && panel.querySelector(".library-list > li")?.textContent.includes("report.txt"));
    const original = window.gfsLibraryAPI; let release, waiting = false;
    window.gfsLibraryAPI = { ...original, listResources: async (...args) => { const result = await original.listResources(...args); waiting = true; return new Promise(resolve => { release = () => resolve(result); }); } };
    stage = "old-session"; choices[2].click(); await wait(() => waiting);
    window.dispatchEvent(new CustomEvent("gfs:session", { detail: { authenticated: false } }));
    release(); window.gfsLibraryAPI = original; await new Promise(r => setTimeout(r, 25));
    if (panel.querySelector("img") || panel.querySelector(".library-list")) throw new Error("old Session restored private images");
    document.documentElement.dataset.privateViewsSmoke = "passed";
  } catch (error) { document.documentElement.dataset.privateViewsSmoke = "PRIVATE_VIEWS_FAIL: " + stage + ": " + error.message; }
})();`;

const privateFiltersDriver = `
(async () => {
  const wait = async check => { for (let i = 0; i < 800; i++) { if (check()) return; await new Promise(r => setTimeout(r, 25)); } throw new Error("private filters timeout"); };
  let stage = "initial";
  try {
    await wait(() => document.querySelector(".library-panel .library-list > li"));
    const panel = document.querySelector(".library-panel");
    const form = panel.querySelector(".library-filters");
    const fields = form.querySelectorAll('input[type="date"]');
    stage = "set filters";
    fields[0].value = "2026-09-23"; fields[1].value = "2026-09-23";
    for (const field of fields) field.dispatchEvent(new Event("input", { bubbles: true }));
    const status = [...form.querySelectorAll("select")].at(-1);
    status.value = "public"; status.dispatchEvent(new Event("change", { bubbles: true })); form.requestSubmit();
    stage = "public";
    await wait(() => panel.querySelectorAll(".library-list > li").length === 1 && !form.querySelector('button[type="submit"]').disabled && panel.querySelector(".library-list > li")?.textContent.includes("report.txt"));
    if (!panel.querySelector(".library-list > li")?.textContent.includes("report.txt")) throw new Error("public status leaked private resource");
    const originalAPI = window.gfsLibraryAPI;
    async function changePublication(id, active) {
      let published = active;
      const publication = { id: 51, public_id: 'A'.repeat(43), publisher: 'Alice', view_count: 0, download_count: 0, published_at: '2026-09-23T00:00:00Z' };
      const state = () => ({ resource_id: id, publication: published ? { ...publication, state: 'active' } : active ? { ...publication, state: 'unpublished' } : null, active_block: null });
      window.gfsLibraryAPI = { ...originalAPI, getPublication: async () => state(),
        unpublish: async () => { published = false; return state(); },
        publish: async () => { published = true; throw {status: 503}; } };
      panel.querySelector('.resource-checkbox input').click();
      await wait(() => panel.querySelector('.resource-batch')?.offsetWidth && !panel.querySelector('.row-more').offsetWidth);
      panel.querySelector('.resource-checkbox input').click();
      await wait(() => panel.querySelector('.row-more').offsetWidth);
      panel.querySelector('.row-more').click();
      await wait(() => panel.querySelector('.publish-entry').offsetWidth);
      panel.querySelector('.publish-entry').click();
      const selector = active ? '.publication-actions button' : '.publication-private button';
      await wait(() => panel.querySelector(selector)?.offsetWidth && !panel.querySelector('.resource-batch'));
      panel.querySelector(selector).click();
      await wait(() => !panel.querySelector('.publication-manager') && !panel.querySelector('.resource-batch'));
      if (published === active || panel.querySelector('.library-list > li')) throw Error('publication filter retained stale row');
      window.gfsLibraryAPI = originalAPI;
    }
    fields[1].value = "2026-09-22"; fields[1].dispatchEvent(new Event("input", { bubbles: true })); form.requestSubmit();
    stage = "invalid";
    await wait(() => panel.textContent.includes("请检查创建日期范围"));
    panel.querySelectorAll('.resource-views button')[2].click();
    await new Promise(resolve => setTimeout(resolve, 0));
    if (panel.querySelector('.library-gallery') || form.querySelector('select').value) throw new Error('invalid draft switched private gallery');
    fields[1].value = "2026-09-23"; fields[1].dispatchEvent(new Event("input", { bubbles: true }));
    stage = 'unpublish filtered row'; await changePublication(41, true);
    status.value = "private"; status.dispatchEvent(new Event("change", { bubbles: true })); form.requestSubmit();
    stage = "private";
    await wait(() => panel.querySelectorAll(".library-list > li").length === 1 && panel.querySelector(".library-list > li")?.textContent.includes("private-only.txt") && !form.querySelector('button[type="submit"]').disabled);
    if (panel.textContent.includes("report.txt")) throw new Error("private status leaked public resource");
    if (panel.textContent.includes('请检查创建日期范围')) throw new Error('corrected date left stale validation alert');
    stage = 'publish filtered row after uncertain response'; await changePublication(44, false);
    form.querySelector('button[type="button"]').click();
    stage = "reset";
    await wait(() => panel.querySelectorAll(".library-list > li").length === 2 && !form.querySelector('button[type="submit"]').disabled);
    if ([...fields].some(field => field.value) || status.value) throw new Error("reset retained creation/publication filter");
    document.documentElement.dataset.privateFiltersSmoke = "passed";
  } catch (error) { document.documentElement.dataset.privateFiltersSmoke = "PRIVATE_FILTER_FAIL: " + stage + ": " + error.message + "; fields=" + [...document.querySelectorAll('.library-filters input[type=date]')].map(x => x.value).join(',') + "; selection=" + document.querySelector('.library-filters select:last-of-type')?.value + "; status=" + document.querySelector('.library-panel .status-line')?.textContent; }
})();`;
const browserDriver = `
const waitFor = async (check, timeout = 20000) => {
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    const value = check();
    if (value) return value;
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
  throw new Error("browser smoke driver timed out");
};
const input = (element, value) => {
  element.value = value;
  element.dispatchEvent(new Event("input", { bubbles: true }));
};
const uploadItem = (panel, name) => [...panel.querySelectorAll(".upload-list > li")].find((node) => node.textContent.includes(name));
const step = (value) => { document.documentElement.dataset.smokeStep = value; };
(async () => {
  try {
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: () => Promise.reject(new Error("smoke clipboard denial")) } });
    let fallbackCopies = 0;
    document.execCommand = (command) => {
      const field = document.activeElement;
      if (command !== 'copy' || !(field instanceof HTMLTextAreaElement) || !field.value || field.selectionStart !== 0 || field.selectionEnd !== field.value.length) return false;
      fallbackCopies++;
      return true;
    };
    step("loading-upload-panel");
    const uploadPanel = await waitFor(() => document.querySelector(".upload-panel"));
    await waitFor(() => document.getElementById("app-view").hidden === false);
    const navigate = async name => {
      const control = document.querySelector('[data-panel="' + name + '"]');
      if (!control.offsetWidth) { document.querySelector('.nav-more').click(); await waitFor(() => control.offsetWidth); }
      control.click();
      await waitFor(() => !document.getElementById(name + '-app').hidden);
      if (document.querySelectorAll('#workspace > div[id$="-app"]:not([hidden])').length !== 1) throw Error('overlapping workspace panels');
    };
    await navigate('usage');
    const usage = await waitFor(() => document.querySelector('.usage-panel .usage-grid'));
    if (!usage.offsetWidth || !usage.textContent.includes('5.5 KiB') || !usage.textContent.includes('33%') || !usage.textContent.includes('12 KiB')) throw Error('incorrect available quota or reserved file count');
    await navigate('admin');
    const adminPanel = await waitFor(() => document.querySelector(".admin-panel"));
    await waitFor(() => adminPanel.textContent.includes("browser-smoke") && adminPanel.textContent.includes("4 KiB") && adminPanel.textContent.includes("8 KiB"));
    await waitFor(() => adminPanel.textContent.includes("Hidden resource") && adminPanel.textContent.includes("Blocked resource"));
    step("admin-interactions");
    const select = (element, value) => { element.value = value; element.dispatchEvent(new Event("change", { bubbles: true })); };
    const trend = await waitFor(() => adminPanel.querySelector('.publication-stats'));
    await waitFor(() => trend.querySelector('tbody td')?.textContent.includes('guide.pdf') && trend.querySelector('input')?.max === '6');
    select(trend.querySelector('select'), 'downloads');
    await waitFor(() => trend.querySelector('tbody td')?.textContent.includes('package.zip'));
    trend.querySelector('header button:last-child').click();
    await waitFor(() => trend.querySelector('input')?.max === '29' && trend.querySelector('output')?.offsetWidth);
    const adminIdle = () => !adminPanel.querySelector(".admin-controls").disabled;
    const groupRow = () => [...adminPanel.querySelectorAll(".admin-group-row")].find((node) => node.textContent.includes("#10"));
    const userRow = () => [...adminPanel.querySelectorAll(".admin-user-row")].find((node) => node.textContent.includes("#10"));
    window.confirm = () => true;
    if (adminPanel.querySelector(".admin-group-row .admin-actions .button-quiet")) throw new Error("system group delete is visible");
    step("admin-pagination");
    const groupCard = adminPanel.querySelector(".admin-group-row").closest(".admin-card");
    const userCard = adminPanel.querySelector(".admin-user-row").closest(".admin-card");
    groupCard.querySelector(":scope > .button-secondary").click();
    await waitFor(() => groupCard.querySelectorAll(".admin-group-row").length === 2 && adminIdle());
    if (userCard.querySelectorAll(".admin-user-row").length !== 1) throw new Error("Group paging changed User rows");
    userCard.querySelector(":scope > .button-secondary").click();
    await waitFor(() => userCard.querySelectorAll(".admin-user-row").length === 2 && adminIdle());
    if (groupCard.querySelectorAll(".admin-group-row").length !== 2) throw new Error("User paging changed Group rows");
    const groupForm = adminPanel.querySelectorAll(".admin-grid form")[1];
    step("admin-create-group");
    input(groupForm.querySelector("input"), "smoke-group"); groupForm.requestSubmit();
    await waitFor(() => groupRow() && adminIdle());
    step("admin-group-conflict");
    input(groupRow().querySelector(".admin-inline input"), "stale-name"); groupRow().requestSubmit();
    await waitFor(() => adminPanel.textContent.includes("数据已变化") && adminIdle());
    adminPanel.querySelector(".admin-heading button").click();
    step("admin-refresh-conflict");
    await waitFor(() => groupRow()?.querySelector(".admin-inline input").value === "server-name" && adminIdle());
    await waitFor(() => adminPanel.querySelector('[role="alert"]')?.textContent.includes("全站统计"));
    if (![...adminPanel.querySelectorAll('[role="alert"]')].some((node) => node.textContent.includes("全站资源"))) throw new Error("resource read failure was not independent");
    input(groupRow().querySelector(".admin-inline input"), "edited-group"); groupRow().requestSubmit();
    step("admin-save-group");
    await waitFor(() => groupRow()?.querySelector("strong").textContent === "edited-group" && adminIdle());
    const userForm = adminPanel.querySelectorAll(".admin-grid form")[0];
    step("admin-create-user");
    input(userForm.querySelector("input"), "smoke-user"); input(userForm.querySelector('input[type="password"]'), "smoke initial password"); select(userForm.querySelector("select"), "10"); userForm.requestSubmit();
    await waitFor(() => userRow() && adminIdle());
    if (userForm.querySelector('input[type="password"]').value) throw new Error("password retained");
    groupRow().querySelector(".admin-actions .button-quiet").click();
    await waitFor(() => adminPanel.textContent.includes("数据已变化") && adminIdle());
    userRow().querySelector(".button-quiet").click();
    step("admin-disable-unknown");
    await waitFor(() => userRow()?.textContent.includes("已禁用") && adminIdle());
    step("admin-enable");
    userRow().querySelector(".button-quiet").click();
    await waitFor(() => userRow()?.textContent.includes("有效") && adminIdle());
    step("admin-move");
    select(userRow().querySelector("select"), "2");
    await new Promise((resolve) => setTimeout(resolve, 25));
    await waitFor(() => userRow()?.querySelector("select").value === "2" && adminIdle());
    step("admin-override-load");
    userRow().querySelector(".button-secondary").click();
    const overrideCard = await waitFor(() => [...adminPanel.querySelectorAll(".admin-card")].find((node) => node.querySelector(".admin-override")));
    select(overrideCard.querySelectorAll("select")[1], "false"); input(overrideCard.querySelector("input"), "0");
    overrideCard.querySelector(".button-primary").click();
    step("admin-override-save");
    await waitFor(() => overrideCard.textContent.includes("v2") && adminIdle());
    overrideCard.querySelector(".button-quiet").click();
    await waitFor(() => overrideCard.textContent.includes("v3") && adminIdle());
    if ([...overrideCard.querySelectorAll("select,input")].some((node) => node.value !== "")) throw new Error("override was not cleared");
    groupRow().querySelector(".admin-actions .button-quiet").click();
    await waitFor(() => !groupRow() && adminIdle());
    step("admin-governance");
    const resourceRow = (id) => adminPanel.querySelector('[data-resource-id="' + id + '"]');
    const governButton = (id, action) => resourceRow(id)?.querySelector('[data-govern="' + action + '"]');
    const resourceCard = adminPanel.querySelector(".admin-resources");
    resourceCard.querySelector(":scope > .button-secondary").click();
    await waitFor(() => resourceRow(6) && adminIdle());
    if (governButton(6, "unhide") || governButton(6, "hide") || governButton(6, "publish") || governButton(9, "rotate") || governButton(8, "clear-publish")) throw new Error("illegal governance action visible");
    step("admin-unhide-truncated"); governButton(9, "unhide").click();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during governance");
    await waitFor(() => governButton(9, "hide") && adminIdle());
    step("admin-hide-wrong-target"); governButton(9, "hide").click();
    await waitFor(() => adminPanel.textContent.includes("操作结果不确定") && !adminPanel.querySelector(".admin-heading button").disabled);
    if (adminIdle()) throw new Error("failed governance read unlocked writes");
    governButton(9, "hide").click();
    step("admin-governance-refresh"); adminPanel.querySelector(".admin-heading button").click();
    await waitFor(() => governButton(9, "unhide") && adminIdle());
    step("admin-unhide"); governButton(9, "unhide").click();
    await waitFor(() => governButton(9, "hide") && adminIdle());
    const originalPublicID = resourceRow(9).querySelector(".admin-publication-id").textContent;
    step("admin-rotate-conflict"); governButton(9, "rotate").click();
    await waitFor(() => adminPanel.textContent.includes("数据已变化") && adminIdle());
    step("admin-rotate"); governButton(9, "rotate").click();
    await waitFor(() => resourceRow(9).querySelector(".admin-publication-id").textContent !== originalPublicID && adminIdle());
    step("admin-revoke"); input(resourceRow(9).querySelector(".admin-revoke input"), "smoke policy"); resourceRow(9).querySelector(".admin-revoke").requestSubmit();
    await waitFor(() => governButton(9, "clear-publish") && adminIdle());
    step("admin-clear-publish"); governButton(9, "clear-publish").click();
    await waitFor(() => resourceRow(9).textContent.includes("Publication #20") && adminIdle());
    step("admin-second-revoke"); input(resourceRow(9).querySelector(".admin-revoke input"), "second policy"); resourceRow(9).querySelector(".admin-revoke").requestSubmit();
    await waitFor(() => governButton(9, "clear") && adminIdle());
    step("admin-clear"); governButton(9, "clear").click();
    await waitFor(() => governButton(9, "publish") && adminIdle());
    step("admin-publish"); governButton(9, "publish").click();
    await waitFor(() => resourceRow(9).textContent.includes("Publication #21") && adminIdle());
    step("admin-clear-recycled"); governButton(8, "clear").click();
    await waitFor(() => !governButton(8, "clear") && resourceRow(8).textContent.includes("已回收") && adminIdle());
    resourceCard.querySelector(":scope > .button-secondary").click();
    await waitFor(() => resourceRow(6) && adminIdle());
    step("admin-rotate-unpublished"); governButton(6, "rotate").click();
    await waitFor(() => resourceRow(6).querySelector(".admin-publication-id").textContent.includes("Z".repeat(43)) && adminIdle());
    if (governButton(6, "unhide") || governButton(6, "hide") || !resourceRow(6).textContent.includes("已取消公开")) throw new Error("rotate republished owner-unpublished resource");
    document.documentElement.dataset.governanceSmoke = "passed";
    step("admin-create-uncertain");
    input(groupForm.querySelector("input"), "uncertain-group"); groupForm.requestSubmit();
    await waitFor(() => adminPanel.textContent.includes("操作结果不确定") && adminPanel.querySelector(".admin-controls").disabled && !adminPanel.querySelector(".admin-heading button").disabled);
    groupForm.requestSubmit();
    adminPanel.querySelector(".admin-heading button").click();
    await waitFor(() => adminPanel.textContent.includes("uncertain-group") && !adminPanel.querySelector(".admin-heading button").disabled);
    if (!adminPanel.querySelector(".admin-controls").disabled) throw new Error("uncertain creation unlocked");
    document.documentElement.dataset.adminSmoke = "passed";
    step("admin-publication-create-uncertain");
    window.dispatchEvent(new CustomEvent("gfs:session", { detail: { authenticated: true, role: "admin" } }));
    await waitFor(() => adminPanel.textContent.includes("Hidden resource") && adminIdle());
    resourceCard.querySelector(":scope > .button-secondary").click();
    await waitFor(() => resourceRow(7) && adminIdle());
    governButton(7, "publish").click();
    await waitFor(() => resourceRow(7).textContent.includes("Publication #22") && !adminPanel.querySelector(".admin-heading button").disabled);
    if (adminIdle()) throw new Error("unknown generation identity unlocked");
    governButton(7, "hide").click();
    step("admin-publication-create-read-stale");
    const originalAdminAPI = window.gfsAdminAPI;
    let releaseRead, readWaiting = false;
    window.gfsAdminAPI = { ...originalAdminAPI, getAdminResource: async (id) => { const value = await originalAdminAPI.getAdminResource(id); readWaiting = true; return new Promise((resolve) => { releaseRead = () => resolve(value); }); } };
    adminPanel.querySelector(".admin-heading button").click();
    await waitFor(() => readWaiting);
    window.dispatchEvent(new CustomEvent("gfs:session", { detail: { authenticated: true, role: "user" } }));
    releaseRead(); window.gfsAdminAPI = originalAdminAPI;
    await new Promise((resolve) => setTimeout(resolve, 25));
    if (document.querySelector(".admin-panel")) throw new Error("stale administrator response restored UI");
    document.documentElement.dataset.governanceCreationSmoke = "passed";
    step("using-private-library");
    const library = await waitFor(() => document.querySelector(".library-panel"));
    step("loading-private-library");
    await waitFor(() => library.textContent.includes("report.txt") && library.textContent.includes("docs"));
    step("creating-folder");
    library.querySelector('.folder-toggle').click();
    const folderForm = library.querySelector(".library-folders .compact-form:not(.folder-edit-form)");
    input(folderForm.querySelector("input"), "smoke");
    folderForm.requestSubmit();
    const folderButton = await waitFor(() => [...library.querySelectorAll(".folder-grid button")].find((node) => node.textContent.includes("smoke") && !node.disabled));
    step("entering-folder");
    folderButton.click();
    const folderEdit = await waitFor(() => library.querySelector(".folder-edit-form"));
    step("renaming-folder");
    library.querySelector('.folder-toggle').click();
    input(folderEdit.querySelector("input"), "smoke-renamed");
    folderEdit.requestSubmit();
    await waitFor(() => [...library.querySelectorAll(".folder-grid button")].some((node) => node.textContent.includes("smoke-renamed")));
    step("creating-tag");
    library.querySelector('.tag-toggle').click();
    const tagForm = library.querySelector(".tag-manager form");
    input(tagForm.querySelector("input"), "smoke-tag");
    tagForm.requestSubmit();
    let tagItem = await waitFor(() => [...library.querySelectorAll(".tag-manager li")].find((node) => node.textContent.includes("smoke-tag")));
    step("renaming-tag");
    tagItem.querySelector(".button-quiet").click();
    input(await waitFor(() => tagItem.querySelector("input")), "smoke-renamed-tag");
    (await waitFor(() => tagItem.querySelector(".button-secondary:not(:disabled)"))).click();
    tagItem = await waitFor(() => [...library.querySelectorAll(".tag-manager li")].find((node) => node.textContent.includes("smoke-renamed-tag") && !node.querySelector(".button-danger")?.disabled));
    step("deleting-tag");
    const deleteTag = tagItem.querySelector(".button-danger");
    deleteTag.click();
    await waitFor(() => deleteTag.textContent.includes("确认删除"));
    deleteTag.click();
    await waitFor(() => !library.textContent.includes("smoke-renamed-tag"));
    step("editing-resource");
    const reportItem = await waitFor(() => [...library.querySelectorAll(".library-list > li")].find((node) => node.textContent.includes("report.txt")));
    reportItem.querySelector('.row-more').click();
    (await waitFor(() => reportItem.querySelector(".button-quiet:not(:disabled)"))).click();
    const editor = await waitFor(() => reportItem.querySelector(".resource-editor"));
    input(editor.querySelectorAll("input")[1], "Edited report");
    input(editor.querySelector("textarea"), "Edited description");
    editor.querySelector('input[type="checkbox"]').click();
    editor.requestSubmit();
    await waitFor(() => reportItem.textContent.includes("Edited report"));
    step("sharing-resource");
    [...reportItem.querySelectorAll("button")].find((node) => node.textContent === "分享").click();
    let shareDialog = await waitFor(() => document.querySelector(".share-manager-dialog[open]"));
    await waitFor(() => shareDialog.textContent.includes("report.txt") && shareDialog.textContent.includes("目标 41") && !shareDialog.querySelector('.share-manager-form button[type="submit"]').disabled);
    input(shareDialog.querySelector('[name="share-max-downloads"]'), "3");
    shareDialog.querySelector(".share-manager-form").requestSubmit();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during Share creation");
    let capability = await waitFor(() => shareDialog.querySelector(".share-manager-capability"));
    const resourceURLs = [...capability.querySelectorAll("output")].map((node) => node.textContent);
    if (resourceURLs.length !== 2 || !resourceURLs[0].includes("/s/gfs_v2_") || resourceURLs[1] !== resourceURLs[0] + "/download") throw new Error("Resource Share capability URLs were not shown once");
    for (const copy of capability.querySelectorAll(".button-secondary")) {
      copy.focus();
      copy.click();
      await waitFor(() => copy.textContent.includes("已复制"));
      if (document.activeElement !== copy || shareDialog.querySelector('textarea')) throw new Error('Share copy lost focus or retained a temporary field');
    }
    if (fallbackCopies !== 2) throw new Error("Share URL copy did not use the fallback");
    capability.querySelector(".button-quiet").click();
    await waitFor(() => !shareDialog.querySelector(".share-manager-capability"));
    step("revoking-resource-share");
    const resourceShare = await waitFor(() => [...shareDialog.querySelectorAll(".share-manager-list > li")].find((node) => node.textContent.includes("分享 #61")));
    const revokeShare = resourceShare.querySelector(".button-danger");
    revokeShare.click();
    await waitFor(() => revokeShare.textContent.includes("确认撤销"));
    revokeShare.click();
    await waitFor(() => shareDialog.querySelector('[role="alert"]')?.textContent.includes('分享已撤销。 暂时无法读取分享。'));
    if (resourceShare.isConnected) throw new Error('revoked Share still actionable after failed refresh');
    shareDialog.querySelector('.share-manager-index-heading button').click();
    await waitFor(() => [...shareDialog.querySelectorAll('.share-manager-list > li')].some(node => node.textContent.includes('分享 #61') && node.textContent.includes('已撤销') && !node.querySelector('.button-danger')));
    (await waitFor(() => [...shareDialog.querySelectorAll("button")].find((node) => node.getAttribute("aria-label") === "关闭分享控制" && !node.disabled))).click();
    await waitFor(() => !shareDialog.open);
    await new Promise((resolve) => setTimeout(resolve, 25));
    step("sharing-folder");
    [...library.querySelectorAll(".library-current button")].find((node) => node.textContent === "分享当前文件夹").click();
    shareDialog = await waitFor(() => document.querySelector(".share-manager-dialog[open]"));
    await waitFor(() => shareDialog.textContent.includes("根目录") && shareDialog.textContent.includes("目标 1") && !shareDialog.querySelector('.share-manager-form button[type="submit"]').disabled);
    input(shareDialog.querySelector('[name="share-max-downloads"]'), "2");
    shareDialog.querySelector(".share-manager-form").requestSubmit();
    capability = await waitFor(() => shareDialog.querySelector(".share-manager-capability"));
    const folderURLs = capability.querySelectorAll("output");
    if (folderURLs.length !== 1 || !folderURLs[0].textContent.includes("/s/gfs_v2_") || capability.textContent.includes("直接下载地址")) throw new Error("Folder Share exposed a download URL");
    (await waitFor(() => [...shareDialog.querySelectorAll("button")].find((node) => node.getAttribute("aria-label") === "关闭分享控制" && !node.disabled))).click();
    await waitFor(() => !shareDialog.open);
    await new Promise((resolve) => setTimeout(resolve, 25));
    step("publishing-resource");
    if (!reportItem.querySelector('.publish-entry').offsetWidth) reportItem.querySelector('.row-more').click();
    await waitFor(() => reportItem.querySelector('.publish-entry').offsetWidth);
    reportItem.querySelector('.publish-entry').click();
    const publicationManager = await waitFor(() => library.querySelector(".publication-manager[open]"));
    const publish = await waitFor(() => [...publicationManager.querySelectorAll("button")].find((node) => node.textContent === "发布"));
    publish.click();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during publish");
    await waitFor(() => publicationManager.textContent.includes("公开中"));
    const firstPublicID = publicationManager.querySelector("code").textContent;
    if (!(await fetch("/api/v1/publications/" + firstPublicID)).ok) throw new Error("published Resource was not anonymously visible");
    step("unpublishing-resource");
    [...publicationManager.querySelectorAll("button")].find((node) => node.textContent === "取消公开").click();
    await waitFor(() => publicationManager.textContent.includes("已取消公开"));
    if ((await fetch("/api/v1/publications/" + firstPublicID)).status !== 404) throw new Error("unpublished Resource remained visible");
    step("republishing-resource");
    [...publicationManager.querySelectorAll("button")].find((node) => node.textContent === "恢复公开").click();
    await waitFor(() => publicationManager.textContent.includes("公开中"));
    if (publicationManager.querySelector("code").textContent !== firstPublicID || !(await fetch("/api/v1/publications/" + firstPublicID)).ok) throw new Error("republish did not restore the same public ID");
    step("rotating-publication");
    [...publicationManager.querySelectorAll("button")].find((node) => node.textContent === "轮换公开 ID").click();
    const rotatedPublicID = await waitFor(() => publicationManager.querySelector("code")?.textContent !== firstPublicID && publicationManager.querySelector("code")?.textContent);
    if ((await fetch("/api/v1/publications/" + firstPublicID)).status !== 404 || !(await fetch("/api/v1/publications/" + rotatedPublicID)).ok) throw new Error("public ID rotation did not replace the public URL");
    if (!(await fetch("/r/" + rotatedPublicID)).ok || !(await fetch("/u/" + rotatedPublicID + "/report.txt")).ok) throw new Error("managed publication links were not usable");
    step("recycling-active-resource");
    publicationManager.querySelector('header button').click();
    const recycleReport = await waitFor(() => reportItem.querySelector(".button-danger:not(:disabled)"));
    reportItem.querySelector('.resource-checkbox input').click();
    await waitFor(() => library.querySelector('.resource-batch'));
    reportItem.querySelector('.resource-checkbox input').click();
    await waitFor(() => reportItem.querySelector('.row-more').offsetWidth);
    reportItem.querySelector('.row-more').click();
    await waitFor(() => recycleReport.offsetWidth);
    recycleReport.click();
    await waitFor(() => recycleReport.textContent.includes("确认回收"));
    recycleReport.click();
    await waitFor(() => !library.textContent.includes("report.txt"));
    if (library.querySelector('.resource-batch')) throw Error('recycled row still selected');
    let resourceChanges = 0;
    window.addEventListener("gfs:resources-changed", () => { resourceChanges++; });
    await navigate('shares');
    await waitFor(() => document.querySelector('#shares-app .share-manager-list')?.offsetWidth);
    if (document.querySelector('.share-manager-dialog').open || document.body.textContent.includes(resourceURLs[0])) throw Error('history retained a private URL');
    await navigate('library');
    library.querySelector('.library-upload').click();
    await waitFor(() => document.querySelector('#quick-upload[open] .drop-zone')?.offsetWidth);
    const gap = uploadPanel.querySelector('.resource-views').getBoundingClientRect().top - uploadPanel.querySelector('.panel-heading').getBoundingClientRect().bottom;
    if (gap < 0 || gap > 24) throw Error('upload controls detached from heading: ' + gap);
    uploadPanel.querySelector('fieldset button').click();
    const picker = uploadPanel.querySelector('input[type="file"]');
    const uploadFields = uploadPanel.querySelector(".upload-metadata");
    const destination = uploadFields.querySelector("select");
    step('opening-folder-picker');
    uploadFields.querySelector('.folder-choose').click();
    const browser = await waitFor(() => uploadFields.querySelector('.folder-browser[open]'));
    (await waitFor(() => [...browser.querySelectorAll('.destinations button')].find(b => b.offsetWidth && b.textContent.includes('smoke-renamed')))).click();
    step('choosing-upload-folder');
    (await waitFor(() => browser.querySelector('nav button:last-child')?.textContent.includes('smoke-renamed') && browser.querySelector('footer .button-primary:not(:disabled)'))).click();
    step('checking-upload-folder');
    await waitFor(() => !browser.open && destination.value === '5');
    if (destination.selectedOptions[0].textContent !== '/smoke-renamed' || !document.querySelector('#quick-upload[open]')) throw Error('wrong upload folder or closed parent dialog');
    input(uploadFields.querySelector('input[type="text"]'), "Smoke title");
    input(uploadFields.querySelector("textarea"), "Smoke description");
    uploadFields.querySelector('input[type="checkbox"]').click();
    uploadFields.querySelector('.upload-tags input[value="3"]').click();
    const selected = new DataTransfer();
    selected.items.add(new File(["alpha"], 'a"b.txt', { type: "text/plain" }));
    selected.items.add(new File(["beta"], "beta.txt", { type: "text/plain" }));
    Object.defineProperty(picker, "files", { configurable: true, value: selected.files });
    picker.dispatchEvent(new Event("change", { bubbles: true }));
    const dropped = new DataTransfer();
    dropped.items.add(new File(["dropped"], "dropped.txt", { type: "text/plain" }));
    const drop = new Event("drop", { bubbles: true, cancelable: true });
    Object.defineProperty(drop, "dataTransfer", { value: dropped });
    uploadPanel.querySelector(".drop-zone").dispatchEvent(drop);
    const pasted = new DataTransfer();
    pasted.items.add(new File([new Uint8Array([1, 2, 3])], "pasted.png", { type: "image/png" }));
    const paste = new Event("paste", { bubbles: true, cancelable: true });
    Object.defineProperty(paste, "clipboardData", { value: pasted });
    document.dispatchEvent(paste);
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during uploads");
    document.querySelector('#quick-upload .panel-heading button:last-child').click();
    await waitFor(() => !document.querySelector('#quick-upload').open && document.querySelector('#upload-app .upload-panel'));
    await navigate('upload');
    const alphaItem = await waitFor(() => uploadItem(uploadPanel, 'a"b.txt'));
    const betaItem = await waitFor(() => uploadItem(uploadPanel, "beta.txt"));
    const pastedItem = await waitFor(() => uploadItem(uploadPanel, "pasted.png"));
    const droppedItem = await waitFor(() => uploadItem(uploadPanel, "dropped.txt"));
    await waitFor(() => alphaItem.textContent.includes("结果不确定") && betaItem.textContent.includes("上传失败") && pastedItem.textContent.includes("上传完成") && droppedItem.textContent.includes("结果不确定"));
    if (!alphaItem.textContent.includes('请勿重试') || alphaItem.querySelector('.button-secondary')) throw Error('unsafe upload retry');
    const checkUpload = droppedItem.querySelector('.button-secondary');
    if (checkUpload.textContent !== '复查') throw Error('missing upload reconciliation');
    checkUpload.click(); checkUpload.click();
    await waitFor(() => droppedItem.textContent.includes('上传完成'));
    await waitFor(() => document.getElementById("logout-button").disabled === false);
    step("retrying-upload");
    const retryUpload = betaItem.querySelector(".button-secondary");
    retryUpload.click(); retryUpload.click();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during upload retry");
    await waitFor(() => betaItem.textContent.includes("上传完成"), 20000).catch(() => { throw new Error("beta retry state: " + betaItem.textContent); });
    await waitFor(() => resourceChanges >= 2);
    step("creating-text-resource");
    if (destination.value !== '5') throw Error('background refresh changed selected target');
    destination.value = '1';
    destination.dispatchEvent(new Event('change', { bubbles:true }));
    uploadPanel.querySelector('.resource-views button:last-child').click();
    const textForm = uploadPanel.querySelector("form.upload-metadata");
    await waitFor(() => textForm.offsetWidth);
    input(textForm.querySelector('input[type="text"]'), "browser-note.txt");
    input(textForm.querySelector("textarea"), "<script>plain text</script>\\n中文");
    textForm.requestSubmit(); textForm.requestSubmit();
    const textItem = await waitFor(() => uploadItem(uploadPanel, "browser-note.txt"));
    await waitFor(() => textItem.textContent.includes("上传完成"));
    if (textForm.querySelector("textarea").value !== "") throw new Error("text form retained submitted body");
    document.documentElement.dataset.textSmoke = "passed";
    step("loading-recycle-panel");
    await navigate('recycle');
    const recyclePanel = await waitFor(() => document.querySelector(".recycle-panel"));
    const recycleItem = (name) => [...recyclePanel.querySelectorAll(".recycle-list > li")].find((node) => node.textContent.includes(name));
    await waitFor(() => recycleItem("restore.txt") && recycleItem("purge.txt") && recycleItem("uncertain.txt"));
    recyclePanel.querySelector(".recycle-more").click();
    await waitFor(() => recycleItem("older.txt"));
    step("restoring-resource");
    const restoreItem = recycleItem("restore.txt");
    restoreItem.querySelector(".button-secondary").click();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during restore");
    await waitFor(() => !recycleItem("restore.txt") && recyclePanel.textContent.includes("资源已恢复") && document.getElementById("resource-list")?.textContent.includes("restore.txt"));
    document.getElementById("refresh-button").click();
    await waitFor(() => document.getElementById("refresh-button").disabled === false && document.getElementById("resource-list").textContent.includes("restore.txt"));
    step("purging-resource");
    const purgeItem = recycleItem("purge.txt");
    const purgeButton = purgeItem.querySelector(".button-danger");
    purgeButton.click();
    await waitFor(() => purgeButton.textContent.includes("确认永久删除"));
    if (document.getElementById("logout-button").disabled) throw new Error("logout disabled before purge confirmation");
    recyclePanel.querySelector('dialog[open] .button-danger').click();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during purge");
    await waitFor(() => !recycleItem("purge.txt") && recyclePanel.textContent.includes("永久删除请求已提交"));
    step("reconciling-restore");
    const uncertainItem = recycleItem("uncertain.txt");
    uncertainItem.querySelector(".button-secondary").click();
    await waitFor(() => recyclePanel.textContent.includes("请求结果不确定") && recycleItem("uncertain.txt"));
    await waitFor(() => document.getElementById("logout-button").disabled === false);
    step("loading-token-panel");
    await navigate('token');
    const panel = await waitFor(() => document.querySelector(".token-panel"));
    await waitFor(() => panel.textContent.includes("Existing curl"));
    step("creating-first-token");
    panel.querySelector('.token-new').click();
    input(panel.querySelector('[name="token-name"]'), "Smoke PicGo");
    const expiry = new Date(Date.now() + 7 * 86400000);
    input(panel.querySelector('[name="token-expiry"]'), expiry.toISOString().slice(0, 16));
    for (const scope of ["upload:image", "publish:public"]) {
      const checkbox = panel.querySelector('.token-scope input[value="' + scope + '"]');
      if (!checkbox.checked) checkbox.click();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    panel.querySelector(".token-form").requestSubmit();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during token creation");
    const secret = await waitFor(() => panel.querySelector(".token-secret output")?.textContent);
    await waitFor(() => document.getElementById("logout-button").disabled === false);
    if (!secret.startsWith("gfp_v2_")) throw new Error("one-time secret was not displayed");
    panel.querySelector(".token-secret .button-secondary").click();
    await waitFor(() => panel.querySelector(".token-secret .button-secondary").textContent.includes("已复制"));
    panel.querySelector(".token-secret .button-quiet").click();
    await waitFor(() => !panel.querySelector(".token-secret"));
    step("revoking-token");
    const item = await waitFor(() => [...panel.querySelectorAll(".token-list > li")].find((node) => node.textContent.includes("Smoke PicGo")));
    const revoke = item.querySelector("button");
    revoke.click();
    await waitFor(() => revoke.textContent.includes("确认撤销"));
    panel.querySelector('dialog[open] .button-danger').click();
    await waitFor(() => item.textContent.includes("已撤销"));
    step("creating-logout-token");
    panel.querySelector('.token-new').click();
    input(panel.querySelector('[name="token-name"]'), "Logout secret");
    input(panel.querySelector('[name="token-expiry"]'), expiry.toISOString().slice(0, 16));
    for (const scope of ["upload:image", "publish:public"]) {
      const checkbox = panel.querySelector('.token-scope input[value="' + scope + '"]');
      if (!checkbox.checked) checkbox.click();
      await new Promise((resolve) => setTimeout(resolve, 0));
    }
    panel.querySelector(".token-form").requestSubmit();
    if (!document.getElementById("logout-button").disabled) throw new Error("logout remained enabled during token creation");
    await waitFor(() => panel.querySelector(".token-secret output")?.textContent === secret);
    await waitFor(() => document.getElementById("logout-button").disabled === false);
    window.dispatchEvent(new Event("pagehide"));
    await waitFor(() => !document.body.textContent.includes(secret));
    step('delayed-token-and-usage');
    const issues = [];
    const tokenAPI = window.gfsTokenAPI;
    let finishCreate;
    window.gfsTokenAPI = { ...tokenAPI, create: async data => {
      const value = await tokenAPI.create(data);
      return new Promise(resolve => { finishCreate = () => resolve(value); });
    }};
    panel.querySelector('.token-new').click();
    await waitFor(() => panel.querySelector('.token-form').offsetWidth);
    input(panel.querySelector('[name="token-name"]'), 'Delayed creation');
    panel.querySelector('.token-form button[type=submit]').click();
    await waitFor(() => finishCreate);
    await navigate('usage');
    await navigate('token');
    finishCreate();
    await waitFor(() => panel.querySelector('.token-list').textContent.includes('Delayed creation') && !document.getElementById('logout-button').disabled);
    window.gfsTokenAPI = tokenAPI;
    if (panel.querySelector('.token-secret')) issues.push('late token displayed after navigation');
    if (!panel.querySelector('.token-list [role=status]')) issues.push('missing late creation notice');
    await navigate('usage');
    const usagePanel = document.querySelector('.usage-panel');
    const refreshUsage = usagePanel.querySelector('button');
    await waitFor(() => !refreshUsage.disabled);
    const fetchUsage = window.fetch;
    const originalStats = await (await fetchUsage('/api/v1/me/stats')).json();
    const replies = [];
    window.fetch = (url, opts) => url !== '/api/v1/me/stats' ? fetchUsage(url, opts) : new Promise(resolve => replies.push(bytes => {
      resolve({ok: !!bytes, json: async () => ({...originalStats, storage:{...originalStats.storage, committed_bytes:bytes}})});
    }));
    const session = authenticated => window.dispatchEvent(new CustomEvent('gfs:session',{detail:{authenticated,role:'user'}}));
    refreshUsage.click();
    session(false); session(true);
    await navigate('usage');
    const tick = () => new Promise(r => setTimeout(r, 0));
    if (replies.length !== 2) issues.push('new account request skipped');
    replies[1]?.(3072); await tick(); replies[0](1024); await tick();
    if (usagePanel.querySelector('strong')?.textContent !== '3 KiB') issues.push('old account overwrote usage');
    if (issues.length) throw Error(issues.join('; '));
    refreshUsage.click(); session(false); session(true); await navigate('usage');
    replies[2](0); await tick();
    if (!refreshUsage.disabled || usagePanel.querySelector('[role=alert],strong')) throw Error('stale error changed pending usage');
    for (let i=0;i<3;i++) window.dispatchEvent(new Event('gfs:resources-changed'));
    replies[3](4096); await tick();
    if (replies.length !== 5) throw Error('usage refresh not coalesced: '+replies.length);
    replies[4](5120); await tick();
    if (usagePanel.querySelector('strong')?.textContent !== '5 KiB' || refreshUsage.disabled) throw Error('usage refresh lost');
    refreshUsage.click(); session(false); replies[5](6144); await tick();
    if (usagePanel.querySelector('strong,[role=alert]')) throw Error('usage leaked after logout');
    window.fetch = fetchUsage;
    session(true);
    await waitFor(() => panel.querySelector('.token-list'));
    if (panel.querySelector('.token-secret')) throw Error('unexpected token state');
    step("logging-out");
    document.getElementById("logout-button").click();
    await waitFor(() => document.getElementById("login-view").hidden === false && !document.body.textContent.includes(secret));
    step("passed");
    const result = document.createElement("output");
    result.id = "browser-smoke-result";
    result.textContent = "P8_LIBRARY_RECYCLE_UPLOAD_TOKEN_INTERACTION_PASS";
    document.body.append(result);
  } catch (error) {
    const failedAt = document.documentElement.dataset.smokeStep;
    step("failed");
    const result = document.createElement("output");
    result.id = "browser-smoke-result";
    result.textContent = "P8_LIBRARY_RECYCLE_UPLOAD_TOKEN_INTERACTION_FAIL at " + failedAt + ": " + error.message + "; share=" + document.querySelector(".share-manager-dialog .status-line")?.textContent;
    document.body.append(result);
  }
})();`;

const routes = new Map([
  ["/", ["index.html", "text/html; charset=utf-8"]],
  ["/assets/app.css", ["app.css", "text/css; charset=utf-8"]],
  ["/assets/app.js", ["app.js", "text/javascript; charset=utf-8"]],
  ["/assets/vue.css", ["vue.css", "text/css; charset=utf-8"]],
  ["/assets/vue.js", ["vue.js", "text/javascript; charset=utf-8"]]
]);

function json(response, value, status = 200, headers = {}) {
  response.writeHead(status, { "Content-Type": "application/json", "Cache-Control": "no-store", ...headers });
  response.end(JSON.stringify(value));
}

async function requestJSON(request) {
  let body = "";
  for await (const chunk of request) body += chunk;
  return JSON.parse(body);
}

async function requestBody(request) {
  const chunks = [];
  for await (const chunk of request) chunks.push(chunk);
  return Buffer.concat(chunks);
}

function uploadResource(name, size, id, metadata = { folderID: 1, title: "", description: "", tagIDs: [] }) {
  return { resource: {
    id, folder_id: metadata.folderID, name, title: metadata.title, description: metadata.description, tag_ids: metadata.tagIDs, type: "file", state: "active", size_bytes: size,
    created_at: "2026-09-23T00:00:00Z", updated_at: "2026-09-23T00:00:00Z"
  } };
}

function managedPublicationResponse() {
  return { resource_id: 41, publication: managedPublication, active_block: null };
}

function managedPublicPublication() {
  const resource = activeResources.get(41);
  return {
    public_id: managedPublication.public_id, name: resource.name, title: resource.title, description: resource.description, tags: ["important"],
    type: resource.type, publisher: managedPublication.publisher, size_bytes: resource.size_bytes, view_count: managedPublication.view_count,
    download_count: managedPublication.download_count, published_at: managedPublication.published_at,
    detail_path: `/r/${managedPublication.public_id}`, raw_path: `/u/${managedPublication.public_id}/${resource.name}`
  };
}

function parseUpload(request, body, expectedSearch = "") {
  assert.equal(new URL(request.url ?? "/", "http://127.0.0.1").search, expectedSearch);
  assert.equal(request.headers.authorization, undefined);
  assert.equal(Object.keys(request.headers).some((name) => name.includes("publish")), false);
  const contentType = request.headers["content-type"] ?? "";
  const boundaryMatch = /^multipart\/form-data; boundary=(----gfs-[0-9a-f]{36})$/.exec(contentType);
  assert.ok(boundaryMatch);
  const boundary = boundaryMatch[1];
  const value = body.toString("latin1");
  const prefix = `--${boundary}\r\n`;
  const suffix = `\r\n--${boundary}--\r\n`;
  assert.ok(value.startsWith(prefix) && value.endsWith(suffix));
  assert.equal(value.split("Content-Disposition:").length - 1, 1);
  const headerEnd = value.indexOf("\r\n\r\n", prefix.length);
  assert.ok(headerEnd > 0);
  const headers = value.slice(prefix.length, headerEnd).split("\r\n");
  assert.equal(headers.length, 2);
  const disposition = /^Content-Disposition: form-data; name="file"; filename="((?:\\.|[^"\\])*)"$/.exec(headers[0]);
  assert.ok(disposition);
  assert.match(headers[1], /^Content-Type: [!#$%&'*+.^_`|~0-9A-Za-z-]+\/[!#$%&'*+.^_`|~0-9A-Za-z-]+$/);
  const payload = body.subarray(Buffer.byteLength(value.slice(0, headerEnd + 4), "latin1"), body.length - Buffer.byteLength(suffix, "latin1"));
  return { name: disposition[1].replace(/\\(.)/g, "$1"), size: payload.length };
}

function validMutation(request) {
  return request.headers.origin === `http://${request.headers.host}` && request.headers["x-csrf-token"] === (scenario === "auth" ? "A".repeat(43) : "browser-smoke-csrf");
}

async function handleRequest(request, response) {
  const url = new URL(request.url ?? "/", "http://127.0.0.1");
  const asset = routes.get(url.pathname);
  const managedPage = /^\/r\/[A-Za-z0-9_-]{43}$/.test(url.pathname) && managedPublication?.state === "active" && url.pathname === `/r/${managedPublication.public_id}`;
  const page = url.pathname === `/r/${publicID}` || scenario === "image-detail" && url.pathname === `/r/${"I".repeat(43)}` || url.pathname === `/s/${shareToken}` || managedPage ? routes.get("/") : asset;
  if (page) {
    response.writeHead(200, {
      "Content-Type": page[1],
      "Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'",
      "Cache-Control": "no-store"
    });
    let body = await readFile(path.join(assetsRoot, page[0]));
    if (scenario === "auth" && page[0] === "index.html") body = Buffer.from(body.toString().replace("<body>", '<body data-auth-variant="' + authVariant + '">'));
    if ((scenario === "authenticated" || scenario === "auth" || scenario === "public-filters" || scenario === "image-detail" || scenario === "share-retry") && page[0] === "index.html") {
      body = Buffer.from(body.toString().replace("</body>", '<script src="/assets/browser-smoke-driver.js"></script></body>'));
    }
    response.end(body);
    return;
  }
  if (url.pathname === "/assets/browser-smoke-driver.js" && (scenario === "authenticated" || scenario === "auth" || scenario === "public-filters" || scenario === "image-detail" || scenario === "share-retry")) {
    response.writeHead(200, { "Content-Type": "text/javascript; charset=utf-8", "Cache-Control": "no-store" });
    if (scenario === "share-retry") return response.end(shareRetryDriver);
    response.end(scenario === "auth" ? authDriver : scenario === "public-filters" || scenario === "image-detail" ? publicFilterDriver : batchOnly ? batchDriver : viewsOnly ? privateGalleryDriver : filtersOnly ? privateFiltersDriver : browserDriver);
    return;
  }
  if (scenario === "auth" && url.pathname === "/bootstrap") {
    assert.equal(request.method, "POST"); assert.equal(request.headers.origin, `http://${request.headers.host}`); assert.equal(request.headers["x-csrf-token"], undefined);
    assert.deepEqual(await requestJSON(request), { username: "smoke-admin", password: "initial password", bootstrap_secret: "A".repeat(43) }); authRequests.push("bootstrap");
    return json(response, authVariant === "normal" ? { user: { username: "smoke-admin", role: "admin" } } : {}, 201);
  }
  if (scenario === "auth" && url.pathname === "/auth/login/begin") {
    authRequests.push("begin"); return json(response, ++authBegins === 1 ? {} : { csrf_token: "A".repeat(43), expires_at: new Date(Date.now() + 600000).toISOString() }, 201, { "Set-Cookie": "gfs_insecure_http_csrf=" + "A".repeat(43) + "; Path=/; SameSite=Strict" });
  }
  if (scenario === "auth" && url.pathname === "/auth/login") {
    assert.ok(validMutation(request)); const input = await requestJSON(request); authRequests.push("login");
    return input.password === "wrong password" ? json(response, { error: { code: "authentication_failed", message: "authentication failed" } }, 401) : json(response, { user: { username: "smoke-admin", role: "user" } });
  }
  if (url.pathname === "/setup/status") {
    if (scenario === "auth") {
      authChecks++;
      if (authVariant === "uncertain" && authChecks === 2) return json(response, {}, 503);
      const installed = authRequests.includes("bootstrap") && (authVariant !== "uncertain" || authChecks >= 3);
      return json(response, { installed, setup_available: !installed });
    }
    return json(response, { installed: scenario !== "setup", setup_available: scenario === "setup" });
  }
  if (url.pathname === "/auth/session") {
    if (scenario === "authenticated") return json(response, { user: { username: "browser-smoke", role: "admin" } }, 200, { "Set-Cookie": [
      "gfs_insecure_http_session=browser-smoke-session; Path=/; HttpOnly; SameSite=Strict",
      "gfs_insecure_http_csrf=browser-smoke-csrf; Path=/; SameSite=Strict"
    ] });
    response.writeHead(401, { "Content-Type": "application/json", "Cache-Control": "no-store" });
    response.end('{"error":{"code":"authentication_failed","message":"authentication failed"}}');
    return;
  }
  if (url.pathname === "/resources") throw new Error("legacy Resource list route was called");
  if (batchOnly && ["/batch/reset", "/batch/normal"].includes(url.pathname)) {
    if (url.pathname === "/batch/reset") { batchMode = "partial"; resetBatchResources(); } else batchMode = "normal";
    return json(response, {});
  }
  if (batchOnly && url.pathname === "/api/v1/resources" && url.searchParams.get("state") === "active") {
    assert.ok([...url.searchParams.keys()].every(key => ["folder_id", "limit", "state", "type", "cursor"].includes(key)));
    const values = [...batchResources.values()].filter(item => item.state === "active" && item.folder_id === Number(url.searchParams.get("folder_id")));
    const offset = url.searchParams.has("cursor") ? 2 : 0;
    return json(response, { resources: values.slice(offset, offset + 2), has_more: offset === 0 && values.length > 2, next_cursor: offset === 0 && values.length > 2 ? "batch.cursor" : null });
  }
  const batchMatch = /^\/api\/v1\/resources\/(7[1-4])$/.exec(url.pathname);
  if (batchOnly && batchMatch) {
    const id = Number(batchMatch[1]), value = batchResources.get(id);
    batchRequests.push(request.method + ":" + id);
    if (request.method === "GET") return json(response, { resource: value });
    assert.ok(validMutation(request));
    if (request.method === "PATCH") {
      const input = await requestJSON(request);
      assert.deepEqual(Object.keys(input).sort(), input.action === "move" ? ["action", "folder_id"] : ["action", "tag_ids"]);
      if (batchMode === "partial" && id !== 71) return json(response, { error: { code: id === 72 ? "not_found" : "service_unavailable", message: "batch proof", request_id: "smoke" } }, id === 72 ? 404 : 503);
      const updated = input.action === "move" ? { ...value, folder_id: input.folder_id } : { ...value, tag_ids: input.action === "add_tags" ? [...new Set([...value.tag_ids, ...input.tag_ids])].sort((a, b) => a - b) : value.tag_ids.filter(tag => !input.tag_ids.includes(tag)) };
      assert.equal(updated.title, "current title"); assert.equal(updated.description, "current description");
      assert.ok(updated.tag_ids.includes(99)); batchResources.set(id, updated); return json(response, { resource: updated });
    }
    if (request.method === "DELETE") {
      assert.equal((await requestBody(request)).length, 0); batchResources.set(id, { ...value, state: "recycled" }); response.writeHead(204); response.end(); return;
    }
  }
  if (url.pathname === "/api/v1/folders/root" && scenario === "authenticated" && request.method === "GET") return json(response, { folder: folder(1, null, null) });
  if (url.pathname === "/api/v1/folders" && scenario === "authenticated" && request.method === "GET") {
    assert.deepEqual([...url.searchParams.keys()], ["parent_id"]);
    const parentID = Number(url.searchParams.get("parent_id"));
    return json(response, { folders: folders.filter((item) => item.parent_id === parentID).sort((a, b) => a.name.localeCompare(b.name)) });
  }
  if (url.pathname === "/api/v1/folders" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    const input = await requestJSON(request);
    assert.deepEqual(Object.keys(input).sort(), ["name", "parent_id"]);
    const value = folder(nextFolderID++, input.parent_id, input.name);
    folders.push(value);
    libraryMutations.push(`folder-create:${value.id}`);
    return json(response, { folder: value }, 201);
  }
  const folderMatch = /^\/api\/v1\/folders\/([1-9][0-9]*)$/.exec(url.pathname);
  if (folderMatch && scenario === "authenticated" && request.method === "GET") {
    const value = Number(folderMatch[1]) === 1 ? folder(1, null, null) : folders.find((item) => item.id === Number(folderMatch[1]));
    return value ? json(response, { folder: value }) : json(response, { error: { code: "not_found", message: "not found", request_id: "smoke" } }, 404);
  }
  if (folderMatch && scenario === "authenticated" && request.method === "PUT") {
    assert.ok(validMutation(request));
    const id = Number(folderMatch[1]);
    const input = await requestJSON(request);
    folders = folders.map((item) => item.id === id ? { ...item, name: input.name, parent_id: input.parent_id, updated_at: stamp } : item);
    libraryMutations.push(`folder-replace:${id}`);
    return json(response, { folder: folders.find((item) => item.id === id) });
  }
  if (url.pathname === "/api/v1/tags" && scenario === "authenticated" && request.method === "GET") return json(response, { tags: [...tags].sort((a, b) => a.name.localeCompare(b.name)) });
  if (url.pathname === "/api/v1/tags" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    const input = await requestJSON(request);
    const value = tag(nextTagID++, input.name);
    tags.push(value);
    libraryMutations.push(`tag-create:${value.id}`);
    return json(response, { tag: value }, 201);
  }
  const tagMatch = /^\/api\/v1\/tags\/([1-9][0-9]*)$/.exec(url.pathname);
  if (tagMatch && scenario === "authenticated" && request.method === "GET") {
    const value = tags.find((item) => item.id === Number(tagMatch[1]));
    return value ? json(response, { tag: value }) : json(response, { error: { code: "not_found", message: "not found", request_id: "smoke" } }, 404);
  }
  if (tagMatch && scenario === "authenticated" && request.method === "PUT") {
    assert.ok(validMutation(request));
    const id = Number(tagMatch[1]);
    const input = await requestJSON(request);
    tags = tags.map((item) => item.id === id ? { ...item, name: input.name, updated_at: stamp } : item);
    libraryMutations.push(`tag-replace:${id}`);
    return json(response, { tag: tags.find((item) => item.id === id) });
  }
  if (tagMatch && scenario === "authenticated" && request.method === "DELETE") {
    assert.ok(validMutation(request));
    const id = Number(tagMatch[1]);
    tags = tags.filter((item) => item.id !== id);
    for (const [resourceID, value] of activeResources) activeResources.set(resourceID, { ...value, tag_ids: value.tag_ids.filter((tagID) => tagID !== id) });
    libraryMutations.push(`tag-delete:${id}`);
    return json(response, { deleted_tag_id: id });
  }
  if (url.pathname === "/api/v1/resources" && scenario === "authenticated" && request.method === "GET" && url.searchParams.get("state") === "recycled") {
    assert.deepEqual([...url.searchParams.keys()].sort(), url.searchParams.has("cursor") ? ["cursor", "limit", "state"] : ["limit", "state"]);
    assert.equal(url.searchParams.get("limit"), "20");
    recycleQueries.push(request.url ?? "");
    const cursor = url.searchParams.get("cursor");
    if (cursor === null) return json(response, { resources: recycled.filter((resource) => resource.id !== 34), has_more: recycled.some((resource) => resource.id === 34), next_cursor: recycled.some((resource) => resource.id === 34) ? "recycle.cursor" : null });
    assert.equal(cursor, "recycle.cursor");
    return json(response, { resources: recycled.filter((resource) => resource.id === 34), has_more: false, next_cursor: null });
  }
  if (url.pathname === "/api/v1/resources" && scenario === "authenticated" && request.method === "GET" && url.searchParams.get("state") === "active") {
    if (filtersOnly) {
      activeResourceQueries.push(request.url ?? "");
      const status = url.searchParams.get("publication");
      if (status) {
        assert.equal(url.searchParams.get("created_from"), "2026-09-23");
        assert.equal(url.searchParams.get("created_to"), "2026-09-23");
      }
      return json(response, { resources: status === "private" ? [{ ...activeResources.get(41), id: 44, name: "private-only.txt" }] : status === "public" ? [activeResources.get(41)] : [activeResources.get(41), { ...activeResources.get(41), id: 44, name: "private-only.txt" }], has_more: false, next_cursor: null });
    }
    if (url.searchParams.get("type") === "image") {
      assert.equal(url.searchParams.has("q"), false); assert.equal(url.searchParams.get("folder_id"), "1");
      const id = url.searchParams.has("cursor") ? 43 : 42;
      if (id === 43) assert.equal(url.searchParams.get("cursor"), "private.images.cursor");
      return json(response, { resources: [{ ...activeResources.get(41), id, name: "private-" + id + ".png", type: "file", title: "Private image", state: "active", folder_id: 1 }], has_more: id === 42, next_cursor: id === 42 ? "private.images.cursor" : null });
    }
    assert.deepEqual([...url.searchParams.keys()].sort(), ["folder_id", "limit", "state"]);
    assert.equal(url.searchParams.get("limit"), "20");
    activeResourceQueries.push(request.url ?? "");
    const folderID = Number(url.searchParams.get("folder_id"));
    return json(response, { resources: [...activeResources.values(), ...restored.values()].filter((resource) => resource.folder_id === folderID), has_more: false, next_cursor: null });
  }
  const privatePreview = /^\/api\/v1\/resources\/(42|43)\/preview$/.exec(url.pathname);
  if (privatePreview && scenario === "authenticated") {
    assert.match(request.headers.cookie ?? "", /gfs_insecure_http_session=browser-smoke-session/);
    assert.equal(request.headers.authorization, undefined); assert.equal(url.search, ""); imageRequests.push(url.pathname);
    response.writeHead(privatePreview[1] === "42" ? 200 : 404, { "Content-Type": "image/png", "Cache-Control": "no-store" }); response.end(privatePreview[1] === "42" ? png : ""); return;
  }
  const activeResourceMatch = /^\/api\/v1\/resources\/(41)$/.exec(url.pathname);
  if (activeResourceMatch && scenario === "authenticated" && request.method === "GET") {
    const value = activeResources.get(41);
    return value ? json(response, { resource: value }) : json(response, { error: { code: "not_found", message: "not found", request_id: "smoke" } }, 404);
  }
  if (activeResourceMatch && scenario === "authenticated" && request.method === "PUT") {
    assert.ok(validMutation(request));
    const input = await requestJSON(request);
    assert.deepEqual(Object.keys(input).sort(), ["description", "folder_id", "name", "tag_ids", "title"]);
    assert.equal(input.folder_id, 1);
    assert.equal(input.name, "report.txt");
    assert.deepEqual(input.tag_ids, [3]);
    const value = { ...activeResources.get(41), ...input, updated_at: stamp };
    activeResources.set(41, value);
    libraryMutations.push("resource-replace:41");
    return json(response, { resource: value });
  }
  if (url.pathname === "/api/v1/resources/41/publication" && scenario === "authenticated" && request.method === "GET") {
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_session=browser-smoke-session(?:;|$)/);
    assert.equal(url.search, "");
    return json(response, managedPublicationResponse());
  }
  if (url.pathname === "/api/v1/resources/41/publication" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_session=browser-smoke-session(?:;|$)/);
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_csrf=browser-smoke-csrf(?:;|$)/);
    assert.equal(request.headers.authorization, undefined);
    assert.equal(request.headers["content-type"], undefined);
    assert.equal((await requestBody(request)).length, 0);
    if (managedPublication !== null || !activeResources.has(41)) return json(response, { error: { code: "conflict", message: "conflict", request_id: "smoke" } }, 409);
    managedPublication = { id: managedPublicationID, public_id: managedPublicID, state: "active", publisher: "browser-smoke", view_count: 0, download_count: 0, published_at: stamp };
    publicationMutations.push("publish:41");
    return json(response, managedPublicationResponse(), 201);
  }
  const publicationActionMatch = /^\/api\/v1\/publications\/([1-9][0-9]*)\/(unpublish|republish|rotate)$/.exec(url.pathname);
  if (publicationActionMatch && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_session=browser-smoke-session(?:;|$)/);
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_csrf=browser-smoke-csrf(?:;|$)/);
    assert.equal(request.headers.authorization, undefined);
    assert.equal(request.headers["content-type"], undefined);
    assert.equal((await requestBody(request)).length, 0);
    const action = publicationActionMatch[2];
    if (!managedPublication || Number(publicationActionMatch[1]) !== managedPublication.id || action === "unpublish" && managedPublication.state !== "active" || action === "republish" && managedPublication.state !== "unpublished" || action === "rotate" && !["active", "unpublished"].includes(managedPublication.state)) {
      return json(response, { error: { code: "conflict", message: "conflict", request_id: "smoke" } }, 409);
    }
    if (action === "unpublish") managedPublication = { ...managedPublication, state: "unpublished" };
    if (action === "republish") managedPublication = { ...managedPublication, state: "active" };
    if (action === "rotate") { managedPublicID = nextManagedPublicID(); managedPublication = { ...managedPublication, public_id: managedPublicID }; }
    publicationMutations.push(`${action}:${managedPublication.id}`);
    return json(response, managedPublicationResponse());
  }
  if (activeResourceMatch && scenario === "authenticated" && request.method === "DELETE") {
    assert.ok(validMutation(request));
    assert.equal((await requestBody(request)).length, 0);
    const value = activeResources.get(41);
    activeResources.delete(41);
    managedPublication = null;
    managedPublicationID++;
    managedPublicID = nextManagedPublicID();
    recycled.push({ ...value, state: "recycled", updated_at: stamp });
    libraryMutations.push("resource-recycle:41");
    response.writeHead(204, { "Cache-Control": "no-store" });
    response.end();
    return;
  }
  const recycleMatch = /^\/api\/v1\/resources\/(31|32|33)\/(restore|purge)$/.exec(url.pathname);
  if (recycleMatch && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_session=browser-smoke-session(?:;|$)/);
    assert.equal(request.headers.authorization, undefined);
    assert.equal((await requestBody(request)).length, 0);
    const id = Number(recycleMatch[1]);
    const action = recycleMatch[2];
    recycleMutations.push(`${action}:${id}`);
    await new Promise((resolve) => setTimeout(resolve, 100));
    if (id === 33 && action === "restore") return json(response, { error: { code: "service_unavailable", message: "outcome unknown", request_id: "smoke" } }, 503);
    if (action === "restore") restored.set(id, { ...recycled.find((resource) => resource.id === id), state: "active", updated_at: "2026-09-23T01:00:00Z" });
    recycled = recycled.filter((resource) => resource.id !== id);
    response.writeHead(action === "purge" ? 202 : 204, { "Cache-Control": "no-store" });
    response.end();
    return;
  }
  if (url.pathname === "/api/v1/me/stats") return json(response, stats);
  if (url.pathname === '/api/v1/admin/publication-stats' && scenario === 'authenticated' && request.method === 'GET') {
    const days = Number(url.searchParams.get('days'));
    assert.ok(days === 7 || days === 30);
    const daily = Array.from({length:days}, (_,i) => {
      const ago = days-1-i;
      return {date:new Date(Date.UTC(2026,11,13-ago)).toISOString().slice(0,10),views:ago===4?0:35+ago*19%73,downloads:ago===4?0:13+ago*7%21};
    });
    return json(response,{as_of_utc:'2026-12-13T16:00:00Z',has_history:true,daily,top:[
      {publication_id:1,name:'guide.pdf',views:days*15,downloads:days*3},
      {publication_id:2,name:'package.zip',views:days*10,downloads:days*6}]});
  }
  if (url.pathname === "/api/v1/admin/stats" && scenario === "authenticated" && request.method === "GET") return json(response, ++statsReads === 2 ? {} : adminStats);
  if (url.pathname === "/api/v1/admin/resources" && scenario === "authenticated" && request.method === "GET") {
    assert.deepEqual([...url.searchParams.keys()].sort(), url.searchParams.has("before_id") ? ["before_id", "limit"] : ["limit"]);
    const before = url.searchParams.has("before_id") ? Number(url.searchParams.get("before_id")) : null;
    assert.equal(url.searchParams.get("limit"), "20");
    if (++resourceListReads === 2) return json(response, { error: { code: "service_unavailable", message: "unavailable", request_id: "resource-list-smoke" } }, 503);
    const values = adminResources.filter((item) => before === null || item.resource.id < before);
    const page = values.slice(0, 2);
    adminPages.push("resources:" + (before ?? "first"));
    return json(response, { resources: page, has_more: values.length > page.length, next_before_id: values.length > page.length ? page.at(-1).resource.id : null });
  }
  const adminResourceMatch = /^\/api\/v1\/admin\/resources\/([1-9][0-9]*)(?:\/(publication|publication-block\/clear))?$/.exec(url.pathname);
  if (adminResourceMatch && scenario === "authenticated") {
    assert.equal(request.headers.authorization, undefined); assert.equal(url.search, "");
    const item = adminResources.find((value) => value.resource.id === Number(adminResourceMatch[1]));
    assert.ok(item);
    if (request.method === "GET") {
      assert.equal((await requestBody(request)).length, 0); governanceRequests.push("get:" + item.resource.id);
      if (governanceReadFault) { governanceReadFault = false; return json(response, { error: { code: "service_unavailable", message: "unavailable", request_id: "governance-smoke" } }, 503); }
      return json(response, item);
    }
    assert.equal(request.method, "POST"); assert.ok(validMutation(request));
    const action = adminResourceMatch[2]; governanceRequests.push(action + ":" + item.resource.id);
    if (action === "publication") assert.equal((await requestBody(request)).length, 0);
    else { const body = await requestJSON(request); assert.deepEqual(Object.keys(body), ["publish"]); assert.equal(typeof body.publish, "boolean"); assert.ok(item.publication_state.active_block); item.publication_state.active_block = null; if (!body.publish) return json(response, item.publication_state); }
    assert.equal(item.resource.state, "active"); assert.equal(item.publication_state.publication, null);
    item.publication_state.publication = { id: governanceSerial++, public_id: String.fromCharCode(65 + governanceSerial).repeat(43), state: "active", publisher: "browser-smoke", view_count: 0, download_count: 0, published_at: "2026-09-28T00:00:00Z" };
    if (item.resource.id === 7) return json(response, { ...item.publication_state, resource_id: 999 }, 201);
    return json(response, item.publication_state, action === "publication" ? 201 : 200);
  }
  const adminPublicationMatch = /^\/api\/v1\/admin\/publications\/([1-9][0-9]*)\/(hide|unhide|rotate|revoke)$/.exec(url.pathname);
  if (adminPublicationMatch && scenario === "authenticated") {
    assert.ok(validMutation(request)); assert.equal(request.headers.authorization, undefined); assert.equal(request.method, "POST");
    const id = Number(adminPublicationMatch[1]), action = adminPublicationMatch[2];
    const item = adminResources.find((value) => value.publication_state.publication?.id === id), pub = item?.publication_state.publication;
    assert.ok(pub); governanceRequests.push(action + ":" + id);
    if (action === "revoke") { const body = await requestJSON(request); assert.deepEqual(Object.keys(body), ["reason"]); item.publication_state.publication = null; item.publication_state.active_block = { reason: body.reason, blocked_at: "2026-09-28T00:00:00Z" }; }
    else {
      assert.equal((await requestBody(request)).length, 0);
      if (action === "hide") { assert.equal(pub.state, "active"); pub.state = "hidden"; }
      if (action === "unhide") { assert.equal(pub.state, "hidden"); pub.state = "active"; }
      if (action === "rotate") { if (governanceRotateConflict) { governanceRotateConflict = false; return json(response, { error: { code: "conflict", message: "conflict", request_id: "governance-smoke" } }, 409); } assert.notEqual(pub.state, "hidden"); pub.public_id = "Z".repeat(43); }
    }
    if (action === "unhide" && id === 19 && governanceRequests.filter((value) => value === "unhide:19").length === 1) { response.writeHead(200, { "content-type": "application/json", "content-length": "2000" }); response.write('{"resource_id":'); setTimeout(() => response.destroy(), 10); return; }
    if (action === "hide" && governanceHideFault) { governanceHideFault = false; governanceReadFault = true; return json(response, { ...item.publication_state, resource_id: 999 }); }
    return json(response, item.publication_state);
  }
  if (url.pathname === "/api/v1/groups" && scenario === "authenticated" && request.method === "GET") {
    assert.equal(url.searchParams.get("limit"), "20");
    adminPages.push("groups:" + (url.searchParams.get("before_id") ?? "first"));
    const all = [...adminGroups].sort((a, b) => b.id - a.id).filter((item) => !url.searchParams.has("before_id") || item.id < Number(url.searchParams.get("before_id")));
    const page = all.slice(0, adminGroups.some((item) => item.id >= 10) ? 2 : 1);
    return json(response, { groups: page, has_more: all.length > page.length, next_before_id: all.length > page.length ? page.at(-1).id : null });
  }
  if (url.pathname === "/api/v1/users" && scenario === "authenticated" && request.method === "GET") {
    assert.equal(url.searchParams.get("limit"), "20");
    adminPages.push("users:" + (url.searchParams.get("before_id") ?? "first"));
    const all = [...adminUsers].sort((a, b) => b.id - a.id).filter((item) => !url.searchParams.has("before_id") || item.id < Number(url.searchParams.get("before_id")));
    const page = all.slice(0, adminUsers.some((item) => item.id >= 10) ? 2 : 1);
    return json(response, { users: page, has_more: all.length > page.length, next_before_id: all.length > page.length ? page.at(-1).id : null });
  }
  const adminError = (status, code) => json(response, { error: { code, message: code, request_id: "admin-smoke" } }, status);
  const adminGroupMatch = /^\/api\/v1\/groups\/([1-9][0-9]*)$/.exec(url.pathname);
  if (adminGroupMatch && scenario === "authenticated") {
    const id = Number(adminGroupMatch[1]), current = adminGroups.find((item) => item.id === id);
    if (request.method === "GET") return current ? json(response, { group: current }) : adminError(404, "not_found");
    assert.ok(validMutation(request)); assert.equal(request.headers.authorization, undefined);
    if (request.method === "PUT") {
      const input = await requestJSON(request); adminMutations.push("group-put");
      if (groupConflict) { groupConflict = false; current.name = "server-name"; current.policy_version++; return adminError(409, "conflict"); }
      assert.equal(input.expected_policy_version, current.policy_version);
      Object.assign(current, input, { policy_version: current.policy_version + 1 }); delete current.expected_policy_version;
      return json(response, { group: current });
    }
    if (request.method === "DELETE") { adminMutations.push("group-delete"); if (adminUsers.some((item) => item.group.id === id)) return adminError(409, "conflict"); adminGroups = adminGroups.filter((item) => item.id !== id); return json(response, { deleted_group_id: id }); }
  }
  if (url.pathname === "/api/v1/groups" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request)); const input = await requestJSON(request); const value = { ...adminGroup, ...input, id: input.name === "uncertain-group" ? 11 : 10, system_key: null }; adminGroups.push(value); adminMutations.push("group-create"); return json(response, input.name === "uncertain-group" ? {} : { group: value }, 201);
  }
  if (url.pathname === "/api/v1/users" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request)); const input = await requestJSON(request); const value = { ...adminUser, id: 10, username: input.username, role: "user", group: { ...adminUser.group, id: input.group_id } }; adminUsers.push(value); adminMutations.push("user-create"); return json(response, { user: value }, 201);
  }
  const adminUserMatch = /^\/api\/v1\/users\/10\/(status|group|policy-override)$/.exec(url.pathname);
  if (adminUserMatch && scenario === "authenticated") {
    const action = adminUserMatch[1], user = adminUsers.find((item) => item.id === 10);
    if (request.method === "GET") return json(response, { policy_override: adminOverride });
    assert.ok(validMutation(request)); assert.equal(request.headers.authorization, undefined);
    const input = request.method === "DELETE" ? null : await requestJSON(request); adminMutations.push(action + ":" + request.method);
    if (action === "status") { user.status = input.status; if (statusTransportFailure) { statusTransportFailure = false; response.writeHead(200, { "content-type": "application/json", "content-length": "2000" }); response.write('{"user":'); setTimeout(() => response.destroy(), 10); return; } return json(response, { user }); }
    if (action === "group") { user.group = { ...adminUser.group, id: input.group_id }; return json(response, { user }); }
    if (request.method === "DELETE") adminOverride = { ...adminOverride, capabilities: Object.fromEntries(Object.keys(adminCapabilities).map((key) => [key, null])), numeric_limits: Object.fromEntries(Object.keys(adminLimits).map((key) => [key, null])), policy_version: adminOverride.policy_version + 1 };
    else { assert.equal(input.expected_policy_version, adminOverride.policy_version); assert.equal(input.capabilities.can_upload_web, false); assert.equal(input.capabilities.can_login, null); assert.equal(input.numeric_limits.storage_quota_bytes, 0); adminOverride = { ...adminOverride, capabilities: input.capabilities, numeric_limits: input.numeric_limits, policy_version: adminOverride.policy_version + 1 }; }
    if (overrideContractFailure) { overrideContractFailure = false; return json(response, { policy_override: { ...adminOverride, user_id: 99 } }); }
    return json(response, { policy_override: adminOverride });
  }
  if (url.pathname === "/api/v1/me/policy" && scenario === "authenticated" && request.method === "GET") return json(response, { policy: {
    user_id: 1, group: { id: 2, name: "Users", system_key: "default_user", status: "active", policy_version: 1 }, override_policy_version: 1,
    capabilities: { can_login: true, can_upload_web: true, can_upload_api: true, can_publish_public: true, can_create_private_share: true, can_share_folder: true, can_create_api_token: true },
    numeric_limits: { storage_quota_bytes: 8192, max_file_size_bytes: 4096, max_file_count: 12, monthly_egress_bytes: 16384, download_bandwidth_bps: 1024, max_share_lifetime_seconds: 604800, max_share_downloads: 5 },
    system_hard_limits: { storage_quota_bytes: 0, max_file_size_bytes: 0, max_file_count: 0, monthly_egress_bytes: 0, download_bandwidth_bps: 0, max_share_lifetime_seconds: 31536000, max_share_downloads: 0 }
  } });
  if (url.pathname === "/api/v1/shares" && scenario === "authenticated" && request.method === "GET") {
    assert.deepEqual([...url.searchParams.keys()].sort(), url.searchParams.has("before_id") ? ["before_id", "limit"] : ["limit"]);
    assert.equal(url.searchParams.get("limit"), "20");
    const beforeID = url.searchParams.has("before_id") ? Number(url.searchParams.get("before_id")) : null;
    assert.ok(beforeID === null || Number.isSafeInteger(beforeID) && beforeID > 0);
    shareQueries.push(request.url ?? "");
    if (failShareRefresh) {
      failShareRefresh = false;
      return json(response, { error: { code: "internal_error" } }, 503);
    }
    return json(response, { shares: managedShares.filter((share) => beforeID === null || share.id < beforeID).slice(0, 20), has_more: false, next_before_id: null });
  }
  if (url.pathname === "/api/v1/shares" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    assert.match(request.headers["content-type"] ?? "", /^application\/json(?:;|$)/);
    const input = await requestJSON(request);
    assert.deepEqual(Object.keys(input).sort(), ["expires_at", "max_downloads", "target_id", "target_type"]);
    assert.equal(input.target_type === "resource" && input.target_id === 41 || input.target_type === "folder" && input.target_id === 1, true);
    assert.equal(input.max_downloads, input.target_type === "resource" ? 3 : 2);
    assert.ok(Number.isFinite(Date.parse(input.expires_at)));
    const id = nextShareID++;
    const share = {
      id, target_type: input.target_type, target_id: input.target_id, sharer_display_name: "browser-smoke", status: "active",
      expires_at: new Date(Date.parse(input.expires_at)).toISOString(), revoked_at: null, max_downloads: input.max_downloads,
      consumed_downloads: 0, remaining_downloads: input.max_downloads, page_views: 0,
      created_at: new Date(Math.min(Date.now(), Date.parse(input.expires_at) - 1000)).toISOString()
    };
    assert.equal(Date.parse(share.expires_at), Date.parse(input.expires_at));
    managedShares = [share, ...managedShares];
    shareMutations.push(`create:${share.target_type}:${share.target_id}:${id}`);
    const token = `gfs_v2_${String.fromCharCode(5 + id).repeat(42)}A`;
    const detailURL = `http://${request.headers.host}/s/${token}`;
    return json(response, { share, detail_url: detailURL, download_url: share.target_type === "resource" ? `${detailURL}/download` : null }, 201);
  }
  const shareRevokeMatch = /^\/api\/v1\/shares\/([1-9][0-9]*)$/.exec(url.pathname);
  if (shareRevokeMatch && scenario === "authenticated" && request.method === "DELETE") {
    assert.ok(validMutation(request));
    assert.equal(request.headers["content-type"], undefined);
    assert.equal((await requestBody(request)).length, 0);
    const id = Number(shareRevokeMatch[1]);
    assert.ok(managedShares.some((share) => share.id === id && share.status === "active"));
    managedShares = managedShares.map((share) => share.id === id ? { ...share, status: "revoked", revoked_at: new Date().toISOString(), remaining_downloads: 0 } : share);
    shareMutations.push(`revoke:${id}`);
    failShareRefresh = true;
    return json(response, { revoked_share_id: id });
  }
  if (url.pathname === "/api/v1/uploads/images/session" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_session=browser-smoke-session(?:;|$)/);
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_csrf=browser-smoke-csrf(?:;|$)/);
    assert.equal(url.search, "?publish=true");
    activeUploads++;
    try {
      const body = await requestBody(request);
      const parsed = parseUpload(request, body, "?publish=true");
      assert.equal(parsed.name, "pasted.png");
      const size = Number(request.headers["x-file-size"]);
      const metadata = { folderID: Number(request.headers["x-folder-id"]), title: request.headers["x-resource-title"] ?? "", description: request.headers["x-resource-description"] ?? "", tagIDs: (request.headers["x-tag-ids"] ?? "").split(",").filter(Boolean).map(Number) };
      assert.deepEqual(metadata, { folderID: 5, title: "Smoke title", description: "Smoke description", tagIDs: [3] });
      uploadMutations.push("pasted.png:image");
      const output = uploadResource("pasted.png", size, 23, metadata);
      activeResources.set(output.resource.id, output.resource);
      const publicID = "P".repeat(43);
      return json(response, { resource: output.resource, public_id: publicID, url: `http://${request.headers.host}/u/${publicID}/pasted.png` }, 201);
    } finally {
      activeUploads--;
    }
  }
  if (url.pathname === "/api/v1/uploads/files" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_session=browser-smoke-session(?:;|$)/);
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_csrf=browser-smoke-csrf(?:;|$)/);
    assert.match(request.headers["x-file-size"] ?? "", /^(?:0|[1-9][0-9]*)$/);
    activeUploads++;
    maxActiveUploads = Math.max(maxActiveUploads, activeUploads);
    try {
      const body = await requestBody(request);
      const parsed = parseUpload(request, body);
      const name = parsed.name;
      const size = Number(request.headers["x-file-size"]);
      assert.equal(parsed.size, size);
      const metadata = {
        folderID: Number(request.headers["x-folder-id"]),
        title: request.headers["x-resource-title"] ?? "",
        description: request.headers["x-resource-description"] ?? "",
        tagIDs: (request.headers["x-tag-ids"] ?? "").split(",").filter(Boolean).map(Number)
      };
      assert.deepEqual(metadata, { folderID: 5, title: "Smoke title", description: "Smoke description", tagIDs: [3] });
      if (uploadMetadata.has(name)) assert.deepEqual(metadata, uploadMetadata.get(name));
      else uploadMetadata.set(name, metadata);
      assert.ok(name === 'a"b.txt' || name === "beta.txt" || name === "pasted.png" || name === "dropped.txt");
      const attempt = (uploadAttempts.get(name) ?? 0) + 1;
      uploadAttempts.set(name, attempt);
      uploadMutations.push(`${name}:${attempt}`);
      await new Promise((resolve) => setTimeout(resolve, 100));
      if (name === "beta.txt" && attempt === 1) return json(response, { error: { code: "rate_limited", message: "retry later", request_id: "smoke" } }, 429);
      if (name === "pasted.png") return json(response, { error: { code: "commit_unknown", message: "reconcile", request_id: "smoke" }, resource_id: 23 }, 500);
      const output = uploadResource(name, size, name === 'a"b.txt' ? 21 : name === "dropped.txt" ? 25 : 22, metadata);
      activeResources.set(output.resource.id, output.resource);
      if (name === 'dropped.txt') return json(response, { error: { code: 'commit_unknown', message: 'reconcile', request_id: 'smoke' }, resource_id: 25 }, 500);
      if (name === 'a"b.txt') return json(response, { error: { code: 'internal_error', message: 'failed', request_id: 'smoke' } }, 500);
      return json(response, output, 201);
    } finally {
      activeUploads--;
    }
  }
  if (url.pathname === "/api/v1/uploads/text" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_session=browser-smoke-session(?:;|$)/);
    const body = await requestBody(request);
    const parsed = parseUpload(request, body);
    assert.equal(parsed.name, "browser-note.txt");
    assert.equal(parsed.size, Buffer.byteLength("<script>plain text</script>\n中文"));
    assert.equal(request.headers["x-file-size"], String(parsed.size));
    assert.deepEqual({ folderID: Number(request.headers["x-folder-id"]), title: request.headers["x-resource-title"], description: request.headers["x-resource-description"], tagIDs: request.headers["x-tag-ids"].split(",").map(Number) }, { folderID: 1, title: "Smoke title", description: "Smoke description", tagIDs: [3] });
    uploadMutations.push("browser-note.txt:text");
    const output = uploadResource(parsed.name, parsed.size, 24, { folderID: 1, title: "Smoke title", description: "Smoke description", tagIDs: [3] });
    output.resource.type = "text";
    return json(response, output, 201);
  }
  if (url.pathname === "/api/v1/resources/25" && scenario === "authenticated" && request.method === "GET") {
    uploadMutations.push('recheck:25');
    return json(response, { resource: activeResources.get(25) });
  }
  if (url.pathname === "/api/v1/resources/23" && scenario === "authenticated" && request.method === "GET") {
    uploadMutations.push("recheck:23");
    return json(response, uploadResource("pasted.png", 3, 23, uploadMetadata.get("pasted.png")));
  }
  const resourceGetMatch = /^\/api\/v1\/resources\/(31|32|33)$/.exec(url.pathname);
  if (resourceGetMatch && scenario === "authenticated" && request.method === "GET") {
    assert.match(request.headers.cookie ?? "", /(?:^|; )gfs_insecure_http_session=browser-smoke-session(?:;|$)/);
    assert.equal(request.headers.authorization, undefined);
    assert.equal(url.search, "");
    const id = Number(resourceGetMatch[1]);
    const resource = restored.get(id) ?? recycled.find((candidate) => candidate.id === id);
    if (resource) return json(response, { resource });
    return json(response, { error: { code: "not_found", message: "not found", request_id: "smoke" } }, 404);
  }
  if (url.pathname === "/api/v1/tokens" && scenario === "authenticated" && request.method === "GET") {
    assert.equal(url.searchParams.get("limit"), "20");
    assert.equal(url.searchParams.has("before_id"), false);
    return json(response, { tokens, has_more: false, next_before_id: null });
  }
  if (url.pathname === "/api/v1/tokens" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    assert.match(request.headers["content-type"] ?? "", /^application\/json(?:;|$)/);
    const input = await requestJSON(request);
    assert.ok(["Smoke PicGo", "Logout secret", "Delayed creation"].includes(input.name));
    assert.deepEqual(input.scopes, input.name === "Delayed creation" ? ["upload:file"] : ["upload:file", "upload:image", "publish:public"]);
    assert.ok(typeof input.expires_at === "string" && input.expires_at.endsWith("Z"));
    const token = { id: nextTokenID++, name: input.name, scopes: input.scopes, expires_at: input.expires_at, last_used_at: null, revoked_at: null, created_at: new Date().toISOString() };
    tokens = [token, ...tokens];
    tokenMutations.push(`create:${token.id}`);
    return json(response, { token, secret: oneTimeToken }, 201);
  }
  const revokeMatch = /^\/api\/v1\/tokens\/([1-9][0-9]*)$/.exec(url.pathname);
  if (revokeMatch && scenario === "authenticated" && request.method === "DELETE") {
    assert.ok(validMutation(request));
    const id = Number(revokeMatch[1]);
    tokens = tokens.map((token) => token.id === id ? { ...token, revoked_at: new Date().toISOString() } : token);
    tokenMutations.push(`revoke:${id}`);
    return json(response, { revoked_token_id: id });
  }
  if (url.pathname === "/auth/logout" && scenario === "authenticated" && request.method === "POST") {
    assert.ok(validMutation(request));
    tokenMutations.push("logout");
    response.writeHead(204, { "Cache-Control": "no-store" });
    response.end();
    return;
  }
  if (url.pathname === "/api/v1/publications") {
    publicationQueries.push(request.url ?? "");
    if (scenario === "public-filters") {
      assert.equal(request.headers.cookie, undefined); assert.equal(request.headers.authorization, undefined);
      const params = url.searchParams;
      const values = publicFixtures.filter(item => (!params.has("type") || item.type === params.get("type")) && (!params.has("publisher") || item.publisher === params.get("publisher")) && (!params.has("tag") || item.tags.includes(params.get("tag"))) && (!params.has("q") || [item.name, item.title, item.description, item.publisher, ...item.tags].some(value => value.toLowerCase().includes(params.get("q")))));
      if (params.has("cursor")) {
        assert.equal(params.get("cursor"), "public.images.cursor");
        assert.equal(params.get("type"), "image"); assert.equal(params.get("publisher"), "Alice Smith"); assert.equal(params.get("tag"), "blue+green"); assert.equal(params.get("q"), "photo"); assert.equal(params.get("sort"), "views");
        if (publicAppendFailure) { publicAppendFailure = false; return json(response, {}, 503); }
        return json(response, { publications: values.slice(1), has_more: false, next_cursor: null });
      }
      const paged = params.get("type") === "image" && values.length > 1;
      return json(response, { publications: paged ? values.slice(0, 1) : values, has_more: paged, next_cursor: paged ? "public.images.cursor" : null });
    }
    return json(response, { publications: [publication], has_more: false, next_cursor: null });
  }
  if (url.pathname === `/api/v1/publications/${publicID}`) return json(response, { publication });
  if (scenario === "image-detail" && url.pathname === `/api/v1/publications/${"I".repeat(43)}`) {
    if (imageDetailFailure) { imageDetailFailure = false; return json(response, {}, 503); }
    return json(response, { publication: publicImage("I", "Photo one") });
  }
  const managedPublicMatch = /^\/api\/v1\/publications\/([A-Za-z0-9_-]{43})$/.exec(url.pathname);
  if (managedPublicMatch && managedPublication?.state === "active" && managedPublicMatch[1] === managedPublication.public_id) {
    managedPublication = { ...managedPublication, view_count: managedPublication.view_count + 1 };
    return json(response, { publication: managedPublicPublication() });
  }
  const managedRawMatch = /^\/u\/([A-Za-z0-9_-]{43})\/[^/?#]+$/.exec(url.pathname);
  if (managedRawMatch && scenario === "public-filters") {
    assert.ok(publicFixtures.some(item => item.type === "image" && item.raw_path === url.pathname));
    imageRequests.push(url.pathname); const success = managedRawMatch[1] === "I".repeat(43);
    response.writeHead(success ? 200 : 404, { "Content-Type": "image/png", "Cache-Control": "no-store" }); response.end(success ? png : ""); return;
  }
  if (managedRawMatch && managedPublication?.state === "active" && managedRawMatch[1] === managedPublication.public_id) {
    response.writeHead(200, { "Content-Type": "application/octet-stream", "Content-Disposition": 'attachment; filename="report.txt"', "Cache-Control": "no-store" });
    response.end("report");
    return;
  }
  if (url.pathname === `/s/${shareToken}/metadata`) {
    const origin = `http://${request.headers.host}`;
    if (scenario === "share-resource") return json(response, { share: {
      target_type: "resource", target_id: 7, name: "photo.png", sharer_display_name: "Alice",
      created_at: "2026-09-22T00:00:00Z", expires_at: "2026-09-23T00:00:00Z", page_views: 2,
      consumed_downloads: 1, max_downloads: 5, remaining_downloads: 4, size_bytes: 42, type: "file",
      thumbnail_url: `${origin}/s/${shareToken}/thumbnail`, download_url: `${origin}/s/${shareToken}/download`
    } });
    if (scenario === "share-retry" && shareReads.push('metadata') === 1) return json(response, {}, 503);
    if (scenario === "share-folder" || scenario === "share-retry") return json(response, { share: {
      target_type: "folder", target_id: 4, name: "project", sharer_display_name: "Alice",
      created_at: "2026-09-22T00:00:00Z", expires_at: "2026-09-23T00:00:00Z", page_views: 2,
      consumed_downloads: 1, max_downloads: null, remaining_downloads: null, size_bytes: null, type: null,
      thumbnail_url: null, download_url: null
    } });
  }
  if (url.pathname === `/s/${shareToken}/entries` && (scenario === "share-folder" || scenario === "share-retry")) {
    shareEntryQueries.push(request.url ?? "");
    const origin = `http://${request.headers.host}`;
    if (scenario === "share-retry") {
      const count = shareReads.push(url.search);
      if (url.searchParams.get('folder_id') === '4') return json(response, {}, 404);
      if (count === 7) {
        response.writeHead(200, { 'Content-Type': 'application/json', 'Content-Length': '100' });
        response.write('{');
        return setImmediate(() => response.destroy());
      }
      if (count % 2) return json(response, {}, 503);
      if (url.searchParams.get('folder_id') === '5') return json(response, {
        current_folder: { folder_id: 5, name: 'docs' }, parent_folder: { folder_id: 4, name: 'project' },
        folders: [], files: [], has_more: false, next_cursor: null
      });
      if (url.searchParams.has('cursor')) return json(response, {
        current_folder: { folder_id: 4, name: 'project' }, parent_folder: null, folders: [],
        files: [{ resource_id: 10, name: 'x'.repeat(150) + '.txt', size_bytes: 1, type: 'file', thumbnail_url: null, download_url: `${origin}/s/${shareToken}/files/10/download` }],
        has_more: false, next_cursor: null
      });
    }
    return json(response, {
      current_folder: { folder_id: 4, name: "project" }, parent_folder: null,
      folders: [{ folder_id: 5, name: "docs" }],
      files: [{ resource_id: 9, name: "photo.png", size_bytes: 42, type: "file", thumbnail_url: `${origin}/s/${shareToken}/files/9/thumbnail`, download_url: `${origin}/s/${shareToken}/files/9/download` }],
      has_more: true, next_cursor: "opaque-cursor"
    });
  }
  response.writeHead(404, { "Content-Type": "application/json", "Cache-Control": "no-store" });
  response.end('{"error":{"code":"not_found","message":"not found"}}');
}

const server = http.createServer((request, response) => {
  handleRequest(request, response).catch((error) => {
    mockFailures.push(error?.stack ?? String(error));
    if (!response.headersSent) json(response, { error: { code: "smoke_failure", message: "browser smoke mock failed" } }, 500);
    else response.destroy();
  });
});

function findBrowser() {
  const candidates = [
    process.env.BROWSER_BIN,
    "chromium",
    "google-chrome"
  ].filter(Boolean);
  for (const candidate of candidates) {
    const result = spawnSync(candidate, ["--version"], { stdio: "ignore" });
    if (!result.error && result.status === 0) return candidate;
  }
  throw new Error("Chromium was not found; set BROWSER_BIN");
}

function runBrowser(browser, args) {
  return new Promise((resolve, reject) => {
    const child = spawn(browser, args, { detached: true, stdio: ["ignore", "pipe", "pipe"] });
    let stdout = "";
    let stderr = "";
    let killTimer;
    const terminate = (force = false) => {
      try {
        process.kill(-child.pid, force ? "SIGKILL" : "SIGTERM");
      } catch (error) {
        if (error?.code !== "ESRCH") throw error;
      }
    };
    const timeout = setTimeout(() => {
      terminate();
      killTimer = setTimeout(() => terminate(true), 2000);
    }, 60000);
    child.stdout.setEncoding("utf8").on("data", (chunk) => { stdout += chunk; });
    child.stderr.setEncoding("utf8").on("data", (chunk) => { stderr += chunk; });
    child.once("error", reject);
    child.once("close", (status) => {
      clearTimeout(timeout);
      clearTimeout(killTimer);
      terminate();
      killTimer = setTimeout(() => {
        terminate(true);
        resolve({ status, stdout, stderr });
      }, 250);
    });
  });
}

const profile = await mkdtemp(path.join(os.tmpdir(), "gfp-browser-smoke-"));
new Function(browserDriver);
try {
  await access(assetsRoot);
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  const address = server.address();
  assert.equal(typeof address, "object");
  const browser = findBrowser();
  async function page(pathname, expected, forbidden = [], virtualTimeBudget = 3000, windowSize = "1280,900") {
    const result = await runBrowser(browser, [
      "--headless=new", "--disable-gpu", "--disable-extensions", "--no-first-run", "--no-default-browser-check",
      `--virtual-time-budget=${virtualTimeBudget}`, `--window-size=${windowSize}`, `--user-data-dir=${profile}`, "--dump-dom", `http://127.0.0.1:${address.port}${pathname}`
    ]);
    assert.equal(result.status, 0, result.stderr);
    const publicFailure = /PUBLIC_FILTER_FAIL:[^"]*/.exec(result.stdout)?.[0];
    const privateFailure = /PRIVATE_VIEWS_FAIL:[^"]*/.exec(result.stdout)?.[0];
    const filterFailure = /PRIVATE_FILTER_FAIL:[^"]*/.exec(result.stdout)?.[0];
    if (filterFailure) throw new Error(filterFailure + "; queries=" + activeResourceQueries.join(",") + "; mock=" + (mockFailures[0] ?? "none"));
    const batchFailure = /BATCH_FAIL:[^"]*/.exec(result.stdout)?.[0];
    if (batchFailure) throw new Error(batchFailure + "; requests=" + batchRequests.join(",") + "; mock=" + (mockFailures[0] ?? "none"));
    if (privateFailure) throw new Error(privateFailure + "; images=" + imageRequests.join(",") + "; queries=" + activeResourceQueries.join(",") + "; mock=" + (mockFailures[0] ?? "none"));
    if (publicFailure) throw new Error(publicFailure + "; queries=" + publicationQueries.join(",") + "; mock=" + (mockFailures[0] ?? "none"));
    const authFailure = /AUTH_FAIL:[^<]*/.exec(result.stdout)?.[0];
    if (authFailure) throw new Error(authFailure + "; variant=" + authVariant + "; checks=" + authChecks + "; requests=" + authRequests.join(","));
    const interactionFailure = /P8_LIBRARY_RECYCLE_UPLOAD_TOKEN_INTERACTION_FAIL[^<]*/.exec(result.stdout)?.[0];
    if (interactionFailure) throw new Error(`${interactionFailure}; governance=${governanceRequests.join(",")}; library=${libraryMutations.join(",")}; publications=${publicationMutations.join(",")}; shares=${shareMutations.join(",")}; tokens=${tokenMutations.join(",")}; uploads=${uploadMutations.join(",")}; recycle=${recycleMutations.join(",")}; mock=${mockFailures[0] ?? "none"}`);
    for (const pattern of expected) {
      if (!pattern.test(result.stdout)) throw new Error(`browser missing ${pattern}; step=${/data-smoke-step="([^"]*)"/.exec(result.stdout)?.[1]}; uploads=${uploadMutations.join(",")}; mock=${mockFailures[0] ?? "none"}`);
    }
    for (const pattern of forbidden) assert.doesNotMatch(result.stdout, pattern);
  }

  scenario = "setup";
  await page("/", [/id="setup-view"[^>]*>/, /初始化访问权限/], [/class="public-catalog"/]);
  scenario = "anonymous";
  await page("/", [/class="public-catalog"/, /Release notes/, /Public artifact/]);
  assert.ok(publicationQueries.some((value) => value.includes("sort=latest")));
  scenario = "public-filters";
  for (const windowSize of ["1280,900", "390,844"]) {
    publicAppendFailure = true; publicationQueries.length = 0;
    await page("/", [/data-public-filters-smoke="passed"/], [/PUBLIC_FILTER_FAIL:/], 30000, windowSize);
    assert.equal(publicationQueries.filter(value => value.includes("type=image") && !value.includes("cursor=")).length, 1);
    assert.equal(publicationQueries.filter(value => value.includes("cursor=")).length, 2);
    assert.ok(publicationQueries.some(value => value.includes("publisher=Alice%20Smith") && value.includes("tag=blue%2Bgreen")));
    assert.ok(publicationQueries.every(value => !value.includes("draft") && !value.includes("publisher=other") && !value.includes("publisher=" + "a".repeat(192))));
  }
  process.stdout.write("P8_PUBLIC_FILTER_BROWSER_PASS\n");
  scenario = "auth";
  for (const variant of ["normal", "malformed", "uncertain"]) {
    authVariant = variant; authRequests.length = 0; authChecks = 0; authBegins = 0;
    await page("/", [/data-auth-smoke="passed"/], [/AUTH_FAIL:/], 30000);
    assert.deepEqual(authRequests, ["bootstrap", "begin", "begin", "login", "begin", "login"]);
    assert.equal(authChecks, variant === "normal" ? 1 : variant === "malformed" ? 2 : 3);
  }
  scenario = "authenticated";
    await page("/", [/browser-smoke/, /class="usage-panel"/, /class="library-panel"/, /class="recycle-panel"/, /用量概览/, /P8_LIBRARY_RECYCLE_UPLOAD_TOKEN_INTERACTION_PASS/, /data-text-smoke="passed"/, /data-smoke-step="passed"/, /data-admin-smoke="passed"/, /data-governance-smoke="passed"/, /data-governance-creation-smoke="passed"/], [new RegExp(oneTimeToken), /P8_LIBRARY_RECYCLE_UPLOAD_TOKEN_INTERACTION_FAIL/], 60000);
  assert.equal(maxActiveUploads, 2);
  assert.deepEqual(uploadMutations.slice(0, 2).sort(), ['a"b.txt:1', "beta.txt:1"].sort());
  assert.deepEqual(uploadMutations.slice(2), ["dropped.txt:1", "pasted.png:image", "recheck:25", "beta.txt:2", "browser-note.txt:text"]);
  assert.deepEqual(recycleMutations, ["restore:31", "purge:32", "restore:33"]);
  assert.ok(recycleQueries.some((value) => value.includes("cursor=recycle.cursor")));
  assert.ok(recycleQueries.filter((value) => !value.includes("cursor=")).length >= 2);
  assert.ok(activeResourceQueries.length >= 2);
  assert.deepEqual(libraryMutations, ["folder-create:5", "folder-replace:5", "tag-create:6", "tag-replace:6", "tag-delete:6", "resource-replace:41", "resource-recycle:41"]);
  assert.deepEqual(publicationMutations, ["publish:41", "unpublish:51", "republish:51", "rotate:51"]);
  assert.deepEqual(shareMutations, ["create:resource:41:61", "revoke:61", "create:folder:1:62"]);
  assert.ok(shareQueries.length >= 3 && shareQueries.every((value) => value === "/api/v1/shares?limit=20"));
  assert.deepEqual(tokenMutations, ["create:12", "revoke:12", "create:13", "create:14", "logout"]);
  assert.deepEqual(adminMutations, ["group-create", "group-put", "group-put", "user-create", "group-delete", "status:PUT", "status:PUT", "group:PUT", "policy-override:PUT", "policy-override:DELETE", "group-delete", "group-create"]);
  assert.ok(adminPages.includes("groups:2") && adminPages.includes("users:3"));
  assert.ok(adminPages.includes("resources:8"));
  assert.deepEqual(governanceRequests, ["unhide:19", "get:9", "hide:19", "get:9", "get:9", "unhide:19", "rotate:19", "get:9", "rotate:19", "revoke:19", "publication-block/clear:9", "revoke:20", "publication-block/clear:9", "publication:9", "publication-block/clear:8", "rotate:16", "publication:7", "get:7", "get:7"]);
  viewsOnly = true;
  activeResources.set(41, { id: 41, folder_id: 1, name: "report.txt", title: "Report", description: "", tag_ids: [], type: "file", state: "active", size_bytes: 41, created_at: stamp, updated_at: stamp });
  for (const windowSize of ["1280,900", "390,844"]) await page("/", [/data-private-views-smoke="passed"/], [/PRIVATE_VIEWS_FAIL:/], 30000, windowSize);
  viewsOnly = false;
  assert.ok(imageRequests.some(value => value === "/api/v1/resources/42/preview") && imageRequests.some(value => value === "/api/v1/resources/43/preview"));
  process.stdout.write("P8_THREE_VIEWS_BROWSER_PASS\n");
  filtersOnly = true; activeResourceQueries.length = 0;
  for (const windowSize of ["1280,900", "390,844"]) await page("/", [/data-private-filters-smoke="passed"/], [/PRIVATE_FILTER_FAIL:/], 30000, windowSize);
  filtersOnly = false;
  assert.equal(activeResourceQueries.filter(value => value.includes("publication=public")).length, 2);
  assert.equal(activeResourceQueries.filter(value => value.includes("publication=private")).length, 2);
  process.stdout.write("P8_PRIVATE_FILTER_BROWSER_PASS\n");
  batchOnly = true;
  for (const windowSize of ["1280,900", "390,844"]) {
    batchMode = "normal"; batchRequests.length = 0; resetBatchResources();
    folders = [folder(2, 1, "docs")]; tags = [tag(3, "important")];
    await page("/", [/data-batch-smoke="passed"/], [/BATCH_FAIL:/], 60000, windowSize);
    assert.deepEqual(batchRequests, [
      ...["PATCH", "PATCH", "PATCH", "DELETE"].flatMap(method => [71, 72, 73, 74].map(id => method + ":" + id)),
      "PATCH:71", "PATCH:72", "PATCH:73", "GET:73", "PATCH:71"
    ]);
  }
  batchOnly = false;
  process.stdout.write("P8_RESOURCE_BATCH_BROWSER_PASS\n");
  scenario = "detail";
  await page(`/r/${publicID}`, [/class="public-detail"/, /Release notes/, /release.txt/, /public-qr/, /href="\/u\/A{43}\/release.txt"/]);
  scenario = "image-detail";
  await page(`/r/${"I".repeat(43)}`, [/class="public-detail"/, /Photo one/, /public-qr/, /image-preview/, /photo.png/, /data-copy-smoke="passed"/]);
  scenario = "share-resource";
  await page(`/s/${shareToken}`, [/class="share-page"/, /photo.png/, /href="http:\/\/127.0.0.1:\d+\/s\/gfs_v2_A{43}\/download"/, /复制直链/, /类型<\/dt><dd>图片/, /最大下载次数<\/dt><dd>5/, /剩余下载<\/dt><dd>4/], [/id="public-share-view"/]);
  scenario = "share-folder";
  await page(`/s/${shareToken}`, [/class="share-browser"/, /docs/, /photo.png/, /files\/9\/download/, /加载更多/, /类型<\/dt><dd>文件夹/, /最大下载次数<\/dt><dd>不限/], [/id="public-share-view"/]);
  assert.ok(shareEntryQueries.some((value) => value.includes("limit=50")));
  scenario = 'share-retry';
  for (const size of ['1280,900', '390,844']) {
    shareReads.length = 0;
    await page(`/s/${shareToken}`, [/data-share-retry="passed"/], [], 12000, size);
    assert.deepEqual(shareReads, ['metadata', 'metadata', '?limit=50', '?limit=50', '?limit=50&cursor=opaque-cursor', '?limit=50&cursor=opaque-cursor', '?limit=50&folder_id=5', '?limit=50&folder_id=5', '?limit=50&folder_id=4']);
  }
  process.stdout.write('P8_SHARE_RETRY_PASS\n');
  process.stdout.write("P8_BROWSER_SMOKE_PASS\n");
} finally {
  await new Promise((resolve) => server.close(resolve));
  await rm(profile, { recursive: true, force: true });
}
