import assert from "node:assert/strict";
import test from "node:test";
import { parsePublication, parsePublicationPage, parsePublicationResponse, parseResourcePublication, publicationQuery } from "./publications.ts";

const item = {
  public_id: "A".repeat(43), name: "release.txt", title: "Release notes", description: "Public artifact", tags: ["docs"],
  type: "file", publisher: "operator", size_bytes: 42, view_count: 3, download_count: 2,
  published_at: "2026-09-21T00:00:00Z", detail_path: `/r/${"A".repeat(43)}`, raw_path: `/u/${"A".repeat(43)}/release.txt`
};

test("validates public list and detail", () => {
  assert.equal(parsePublication(item), item);
  assert.equal(parsePublicationResponse({ publication: item }), item);
  assert.deepEqual(parsePublicationPage({ publications: [item], has_more: false, next_cursor: null }).publications, [item]);
});

test("rejects inconsistent cursor and unsafe paths", () => {
  assert.throws(() => parsePublicationPage({ publications: [item], has_more: true, next_cursor: null }), /invalid publication page/);
  assert.throws(() => parsePublication({ ...item, raw_path: "https://example.test/file" }), /invalid publication response/);
  assert.throws(() => parsePublication({ ...item, raw_path: `/u/${item.public_id}/../file` }), /invalid publication response/);
  assert.throws(() => parsePublication({ ...item, detail_path: `/r/${"B".repeat(43)}` }), /invalid publication response/);
  assert.throws(() => parsePublication({ ...item, extra: true }), /invalid publication response/);
  assert.throws(() => parsePublicationResponse({ publication: item, active_block: { reason: "leak" } }), /invalid publication response/);
  assert.equal(parsePublication({ ...item, type: "image" }).type, "image");
  assert.throws(() => parsePublication({ ...item, type: "video" }), /invalid publication response/);
  assert.throws(() => parsePublication({ ...item, tags: ["z", "a"] }), /invalid publication response/);
  assert.throws(() => parsePublication({ ...item, published_at: "2026-02-30T00:00:00Z" }), /invalid publication response/);
  assert.throws(() => parsePublicationPage({ publications: [item], has_more: true, next_cursor: "" }), /invalid publication page/);
  assert.throws(() => parsePublicationPage({ publications: [item], has_more: true, next_cursor: "x".repeat(4097) }), /invalid publication page/);
  assert.throws(() => parsePublicationPage({ publications: [item], has_more: false, next_cursor: null, extra: true }), /invalid publication page/);
});

test("encodes strict public queries without form-style plus spaces", () => {
  assert.equal(publicationQuery({ q: "release notes", tag: "blue+green", publisher: "Alice Smith" }), "q=release%20notes&tag=blue%2Bgreen&publisher=Alice%20Smith");
  assert.equal(publicationQuery({ type: "image", sort: "views", limit: "24", cursor: "opaque.cursor" }), "type=image&sort=views&limit=24&cursor=opaque.cursor");
  for (const value of [{ type: "video" }, { q: " padded " }, { publisher: "\ud800" }, { publisher: "a".repeat(192) }, { tag: "bad\ntag" }, { sort: "oldest" }, { limit: "01" }, { limit: "101" }, { cursor: "cursor&publisher=other" }, { owner: "internal" }]) assert.throws(() => publicationQuery(value));
});

const management = {
  resource_id: 41,
  publication: { id: 51, public_id: "B".repeat(43), state: "active", publisher: "operator", view_count: 3, download_count: 2, published_at: "2026-09-21T00:00:00Z" },
  active_block: null
};

test("parses route-bound Publication management state", () => {
  assert.equal(parseResourcePublication(management, 41), management);
  const blocked = { resource_id: 41, publication: null, active_block: { reason: "policy review", blocked_at: "2026-09-22T00:00:00Z" } };
  assert.equal(parseResourcePublication(blocked, 41), blocked);
  assert.deepEqual(parseResourcePublication({ resource_id: 41, publication: null, active_block: null }, 41), { resource_id: 41, publication: null, active_block: null });
});

test("rejects malformed or inconsistent Publication management state", () => {
  assert.throws(() => parseResourcePublication(management, 42), /invalid publication management/);
  assert.throws(() => parseResourcePublication({ ...management, extra: true }, 41), /invalid publication management/);
  assert.throws(() => parseResourcePublication({ ...management, publication: { ...management.publication, state: "revoked" } }, 41), /invalid publication management/);
  assert.throws(() => parseResourcePublication({ ...management, publication: { ...management.publication, published_at: "2026-02-30T00:00:00Z" } }, 41), /invalid publication management/);
  assert.throws(() => parseResourcePublication({ ...management, active_block: { reason: "blocked", blocked_at: "2026-09-22T00:00:00Z" } }, 41), /invalid publication management/);
  assert.throws(() => parseResourcePublication({ resource_id: 41, publication: null, active_block: { reason: " padded ", blocked_at: "2026-09-22T00:00:00Z" } }, 41), /invalid publication management/);
});
