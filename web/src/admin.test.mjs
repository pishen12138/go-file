import assert from "node:assert/strict";
import test from "node:test";
import { parseAdminResource, parseAdminResourcePage, parseDeletedGroup, parseGroup, parseGroupPage, parseOverride, parseUser, parseUserPage, verifyAdminPublication } from "./admin.ts";

const caps = { can_login: true, can_upload_web: true, can_upload_api: false, can_publish_public: false, can_create_private_share: true, can_share_folder: false, can_create_api_token: true };
const limits = { storage_quota_bytes: 0, max_file_size_bytes: 0, max_file_count: 0, monthly_egress_bytes: 0, download_bandwidth_bps: 0, max_share_lifetime_seconds: 604800, max_share_downloads: 0 };
const group = { id: 3, name: "Editors", system_key: null, status: "active", policy_version: 2, capabilities: caps, numeric_limits: limits, created_at: "2026-09-26T00:00:00Z", updated_at: "2026-09-26T00:00:00Z" };
const user = { id: 7, username: "reader", role: "user", status: "active", group: { id: 3, name: "Editors", system_key: null, status: "active", policy_version: 2 }, created_at: "2026-09-26T00:00:00Z", updated_at: "2026-09-26T00:00:00Z" };
const nullableCaps = Object.fromEntries(Object.keys(caps).map((key) => [key, null]));
const nullableLimits = Object.fromEntries(Object.keys(limits).map((key) => [key, null]));

test("parses exact descending User and Group pages", () => {
  assert.equal(parseGroupPage({ groups: [group], has_more: false, next_before_id: null }).groups[0].id, 3);
  assert.equal(parseUserPage({ users: [user], has_more: false, next_before_id: null }).users[0].username, "reader");
  assert.throws(() => parseUserPage({ users: [{ ...user, extra: true }], has_more: false, next_before_id: null }), /invalid user/);
  assert.throws(() => parseGroupPage({ groups: [group], has_more: true, next_before_id: 2 }), /admin page/);
  assert.throws(() => parseUserPage({ users: [user], has_more: false, next_before_id: null }, 7), /admin page/);
});

test("parses nullable policy override and rejects unsafe fields", () => {
  const value = { policy_override: { user_id: 7, policy_version: 4, capabilities: nullableCaps, numeric_limits: nullableLimits, created_at: "2026-09-26T00:00:00Z", updated_at: "2026-09-26T00:00:00Z" } };
  assert.equal(parseOverride(value).policy_version, 4);
  assert.throws(() => parseOverride({ ...value, policy_override: { ...value.policy_override, numeric_limits: { ...nullableLimits, max_file_count: -1 } } }), /invalid policy override/);
  assert.throws(() => parseOverride({ ...value, extra: true }), /invalid policy override/);
});

test("binds group deletion response to requested ID", () => {
  assert.equal(parseDeletedGroup({ deleted_group_id: 3 }, 3), 3);
  assert.throws(() => parseDeletedGroup({ deleted_group_id: 4 }, 3), /invalid group deletion/);
});

test("binds mutation targets, replacement policy and version", () => {
  assert.equal(parseGroup({ group }, { id: 3, policy_version: 2, capabilities: caps }).id, 3);
  assert.throws(() => parseGroup({ group }, { id: 4 }), /target/);
  assert.throws(() => parseGroup({ group }, { policy_version: 3 }), /target/);
  assert.throws(() => parseUser({ user }, { id: 8 }), /target/);
  assert.throws(() => parseUser({ user }, { group: { id: 4 } }), /target/);
  assert.throws(() => parseUser({ user }, { status: "disabled" }), /target/);
  const value = { policy_override: { user_id: 7, policy_version: 4, capabilities: nullableCaps, numeric_limits: { ...nullableLimits, max_file_count: 0 }, created_at: "2026-09-26T00:00:00Z", updated_at: "2026-09-26T00:00:00Z" } };
  assert.equal(parseOverride(value, { user_id: 7, numeric_limits: value.policy_override.numeric_limits }).numeric_limits.max_file_count, 0);
  assert.throws(() => parseOverride(value, { user_id: 8 }), /target/);
  assert.throws(() => parseOverride(value, { numeric_limits: nullableLimits }), /target/);
});

test("parses administrator resource governance pages and binds cursors", () => {
  const resource = { id: 12, folder_id: 2, name: "report.txt", title: "Report", description: "", tag_ids: [3], type: "file", state: "active", size_bytes: 42, created_at: "2026-09-26T00:00:00Z", updated_at: "2026-09-26T00:00:00Z" };
  const governance = { resource_id: 12, publication: { id: 8, public_id: "A".repeat(43), state: "hidden", publisher: "owner", view_count: 2, download_count: 1, published_at: "2026-09-26T00:00:00Z" }, active_block: null };
  const page = parseAdminResourcePage({ resources: [{ owner_user_id: 7, resource, publication_state: governance }], has_more: false, next_before_id: null });
  assert.equal(page.resources[0].publication_state.publication?.state, "hidden");
  assert.throws(() => parseAdminResourcePage({ resources: [{ owner_user_id: 7, resource: { ...resource, id: 11 }, publication_state: governance }], has_more: false, next_before_id: null }), /publication management/);
  assert.throws(() => parseAdminResourcePage({ resources: [{ owner_user_id: 7, resource, publication_state: governance }], has_more: true, next_before_id: null }), /resource page/);
  assert.throws(() => parseAdminResourcePage({ resources: [{ owner_user_id: 7, resource: { ...resource, tag_ids: [3, 2] }, publication_state: governance }], has_more: false, next_before_id: null }), /resource/);
  assert.throws(() => parseAdminResourcePage({ resources: [{ owner_user_id: 7, resource, publication_state: { ...governance, active_block: { reason: "blocked", blocked_at: "2026-09-26T00:00:00+00:00" } } }], has_more: false, next_before_id: null }), /publication management/);
  const row = { owner_user_id: 7, resource, publication_state: governance };
  assert.equal(parseAdminResource(row, 12, 7).resource.id, 12);
  assert.throws(() => parseAdminResource(row, 11, 7));
  assert.throws(() => parseAdminResource(row, 12, 8));
  assert.throws(() => parseAdminResource({ ...row, resource: { ...resource, owner_user_id: 7 } }));
  assert.throws(() => parseAdminResource({ ...row, resource: { ...resource, type: "image" } }));
  assert.throws(() => parseAdminResource({ ...row, publication_state: { ...governance, active_block: { reason: "blocked", blocked_at: "2026-09-26T00:00:00Z" } } }));
});

test("governance outcomes bind Resource, generation, public ID, creator and immutable creation time", () => {
  const pub = { id: 8, public_id: "A".repeat(43), state: "active", publisher: "owner", view_count: 2, download_count: 1, published_at: "2026-09-26T00:00:00Z" };
  const before = { resource_id: 12, publication: pub, active_block: null };
  const hidden = { ...before, publication: { ...pub, state: "hidden" } };
  assert.equal(verifyAdminPublication(hidden, before, "hide", "admin").publication.state, "hidden");
  assert.equal(verifyAdminPublication(before, hidden, "unhide", "admin").publication.id, 8);
  assert.throws(() => verifyAdminPublication(before, { ...before, publication: { ...pub, state: "unpublished" } }, "unhide", "admin"));
  assert.throws(() => verifyAdminPublication(before, before, "rotate", "admin"));
  assert.throws(() => verifyAdminPublication({ ...hidden, resource_id: 13 }, before, "hide", "admin"));
  assert.throws(() => verifyAdminPublication({ ...hidden, publication: { ...hidden.publication, id: 9 } }, before, "hide", "admin"));
  assert.throws(() => verifyAdminPublication({ ...hidden, publication: { ...hidden.publication, publisher: "admin" } }, before, "hide", "admin"));
  assert.equal(verifyAdminPublication({ ...before, publication: { ...pub, public_id: "B".repeat(43) } }, before, "rotate", "admin").publication.id, 8);
  const blocked = { resource_id: 12, publication: null, active_block: { reason: "policy", blocked_at: "2026-09-26T00:00:00Z" } };
  assert.equal(verifyAdminPublication(blocked, before, "revoke", "admin", "policy").publication, null);
  assert.throws(() => verifyAdminPublication(blocked, before, "revoke", "admin", "wrong"));
  assert.throws(() => verifyAdminPublication(before, blocked, "clear-publish", "admin", "", pub));
  const created = { ...before, publication: { ...pub, id: 9, public_id: "B".repeat(43), publisher: "admin", view_count: 0, download_count: 0 } };
  assert.equal(verifyAdminPublication(created, blocked, "clear-publish", "admin", "", pub).publication.id, 9);
  assert.equal(verifyAdminPublication({ ...blocked, active_block: null }, blocked, "clear", "admin").active_block, null);
});
