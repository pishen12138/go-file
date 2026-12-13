import assert from "node:assert/strict";
import test, { beforeEach } from "node:test";
import {
  parseShareCreation, parseShareEntries, parseShareMetadata, parseSharePage, parseSharePolicy, parseShareRevocation,
  shareEntriesQuery, shareTokenFromPath
} from "./shares.ts";

const token = `gfs_v2_${"A".repeat(43)}`;
const origin = "https://files.example";
beforeEach((t) => t.mock.method(Date, "now", () => Date.parse("2026-09-28T00:00:00Z")));
const resource = {
  target_type: "resource", target_id: 7, name: "photo.png", sharer_display_name: "Alice",
  created_at: "2026-09-22T00:00:00Z", expires_at: "2026-09-23T00:00:00Z", page_views: 2,
  consumed_downloads: 1, max_downloads: 5, remaining_downloads: 4, size_bytes: 42, type: "file",
  thumbnail_url: `${origin}/s/${token}/thumbnail`, download_url: `${origin}/s/${token}/download`
};

test("parses route-bound resource and folder metadata", () => {
  assert.equal(shareTokenFromPath(`/s/${token}`), token);
  assert.equal(shareTokenFromPath(`/s/${token}/download`), null);
  assert.equal(shareTokenFromPath(`/s/gfs_v2_${"A".repeat(42)}B`), null);
  assert.equal(parseShareMetadata({ share: resource }, token, origin).download_url, resource.download_url);
  const folder = { ...resource, target_type: "folder", name: null, size_bytes: null, type: null, thumbnail_url: null, download_url: null };
  assert.equal(parseShareMetadata({ share: folder }, token, origin).target_type, "folder");
});

test("rejects metadata URL substitution and target mismatches", () => {
  assert.throws(() => parseShareMetadata({ share: { ...resource, download_url: "https://evil.example/file" } }, token, origin), /invalid share metadata/);
  assert.throws(() => parseShareMetadata({ share: { ...resource, size_bytes: null } }, token, origin), /invalid share metadata/);
  assert.throws(() => parseShareMetadata({ share: { ...resource, extra: true } }, token, origin), /invalid share metadata/);
});

test("parses folder entries and binds every capability URL", () => {
  const page = {
    current_folder: { folder_id: 4, name: null }, parent_folder: null,
    folders: [{ folder_id: 5, name: "docs" }],
    files: [{ resource_id: 9, name: "photo.png", size_bytes: 42, type: "file", thumbnail_url: `${origin}/s/${token}/files/9/thumbnail`, download_url: `${origin}/s/${token}/files/9/download` }],
    has_more: true, next_cursor: "opaque cursor"
  };
  assert.equal(parseShareEntries(page, token, origin).files[0].resource_id, 9);
  assert.throws(() => parseShareEntries({ ...page, files: [{ ...page.files[0], download_url: `${origin}/s/${token}/files/8/download` }] }, token, origin), /invalid share entries/);
  assert.throws(() => parseShareEntries({ ...page, has_more: false }, token, origin), /invalid share entries/);
});

test("encodes strict folder queries", () => {
  assert.equal(shareEntriesQuery(null, null), "limit=50");
  assert.equal(shareEntriesQuery(5, "blue+green value"), "limit=50&folder_id=5&cursor=blue%2Bgreen%20value");
});

const managed = {
  id: 12, target_type: "resource", target_id: 7, sharer_display_name: "Alice", status: "active",
  expires_at: "2026-10-03T00:00:00Z", revoked_at: null, max_downloads: 5, consumed_downloads: 1,
  remaining_downloads: 4, page_views: 2, created_at: "2026-09-26T00:00:00Z"
};

test("parses exact owner pages and binds keyset pagination", () => {
  const older = { ...managed, id: 11, status: "revoked", revoked_at: "2026-09-27T00:00:00Z", remaining_downloads: 0 };
  const page = parseSharePage({ shares: [managed, older], has_more: true, next_before_id: 11 }, 13);
  assert.equal(page.shares[1].status, "revoked");
  assert.throws(() => parseSharePage({ shares: [{ ...managed, detail_url: `${origin}/s/${token}` }], has_more: false, next_before_id: null }), /invalid share management/);
  assert.throws(() => parseSharePage({ shares: [older, managed], has_more: true, next_before_id: 12 }), /invalid share management/);
  assert.throws(() => parseSharePage({ shares: [managed], has_more: true, next_before_id: 11 }), /invalid share management/);
  assert.throws(() => parseSharePage({ shares: [{ ...managed, expires_at: "2026-02-30T00:00:00Z" }], has_more: false, next_before_id: null }), /invalid share management/);
});

test("binds active and expired Share status to the clock", (t) => {
  const page = (share) => ({ shares: [share], has_more: false, next_before_id: null });
  assert.equal(parseSharePage(page(managed)).shares[0].status, "active");
  const expired = { ...managed, status: "expired", remaining_downloads: 0 };
  assert.throws(() => parseSharePage(page(expired)), /invalid share management/);
  t.mock.method(Date, "now", () => Date.parse(managed.expires_at));
  assert.throws(() => parseSharePage(page(managed)), /invalid share management/);
  assert.equal(parseSharePage(page(expired)).shares[0].status, "expired");
});

test("binds one-time creation URLs and revoke IDs", () => {
  const input = { target_type: "resource", target_id: 7, expires_at: managed.expires_at, max_downloads: 5 };
  const fresh = { ...managed, consumed_downloads: 0, remaining_downloads: 5, page_views: 0 };
  const response = { share: fresh, detail_url: `${origin}/s/${token}`, download_url: `${origin}/s/${token}/download` };
  assert.equal(parseShareCreation(response, input, origin).share.id, 12);
  assert.throws(() => parseShareCreation({ ...response, detail_url: `https://evil.example/s/${token}` }, input, origin), /invalid share creation/);
  assert.throws(() => parseShareCreation({ ...response, share: { ...fresh, target_id: 8 } }, input, origin), /invalid share creation/);
  const folderInput = { ...input, target_type: "folder" };
  assert.equal(parseShareCreation({ ...response, share: { ...fresh, target_type: "folder" }, download_url: null }, folderInput, origin).download_url, null);
  assert.equal(parseShareRevocation({ revoked_share_id: 12 }, 12), 12);
  assert.throws(() => parseShareRevocation({ revoked_share_id: 11 }, 12), /invalid share revocation/);
});

test("parses the effective Share policy without treating limits as defaults", () => {
  const numeric = { storage_quota_bytes: 0, max_file_size_bytes: 1024, max_file_count: 0, monthly_egress_bytes: 0, download_bandwidth_bps: 0, max_share_lifetime_seconds: 86400, max_share_downloads: 3 };
  const capabilities = { can_login: true, can_upload_web: true, can_upload_api: true, can_publish_public: true, can_create_private_share: true, can_share_folder: false, can_create_api_token: true };
  const policy = { policy: { user_id: 1, group: { id: 2, name: "Users", system_key: "default_user", status: "active", policy_version: 1 }, override_policy_version: 1, capabilities, numeric_limits: numeric, system_hard_limits: { ...numeric, max_share_lifetime_seconds: 31536000, max_share_downloads: 0 } } };
  assert.deepEqual(parseSharePolicy(policy), { can_create_private_share: true, can_share_folder: false, max_share_lifetime_seconds: 86400, max_share_downloads: 3 });
  assert.throws(() => parseSharePolicy({ policy: { ...policy.policy, default_share_lifetime_seconds: 604800 } }), /invalid Share policy/);
});
