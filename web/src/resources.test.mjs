import assert from "node:assert/strict";
import test from "node:test";
import {
  parseFolderList, parseFolderResponse, parseResourcePage, parseResourceResponse, parseRootFolderResponse,
  parseTagDeletion, parseTagList, parseTagResponse, resourceQuery, runResourceBatch
} from "./resources.ts";
import { imageLinkSet } from "./linkTools.ts";

const resource = {
  id: 7, folder_id: 1, name: "report.txt", title: "Report", description: "Quarterly", tag_ids: [2, 5],
  type: "file", state: "recycled", size_bytes: 12, created_at: "2026-09-22T00:00:00Z", updated_at: "2026-09-23T00:00:00Z"
};

test("parses an exact recycled Resource page", () => {
  const page = parseResourcePage({ resources: [resource], has_more: true, next_cursor: "opaque.cursor" }, "recycled");
  assert.equal(page.resources[0].id, 7);
  assert.equal(page.next_cursor, "opaque.cursor");
});

test("binds page state and cursor consistency", () => {
  assert.throws(() => parseResourcePage({ resources: [{ ...resource, state: "active" }], has_more: false, next_cursor: null }, "recycled"), /invalid resource/);
  assert.throws(() => parseResourcePage({ resources: [resource], has_more: true, next_cursor: null }, "recycled"), /invalid resource list/);
  assert.throws(() => parseResourcePage({ resources: [resource], has_more: false, next_cursor: "cursor" }, "recycled"), /invalid resource list/);
  assert.throws(() => parseResourcePage({ resources: [resource, resource], has_more: false, next_cursor: null }, "recycled"), /invalid resource list/);
});

test("rejects unsafe IDs, malformed fields, and unknown fields", () => {
  assert.throws(() => parseResourcePage({ resources: [{ ...resource, id: Number.MAX_SAFE_INTEGER + 1 }], has_more: false, next_cursor: null }, "recycled"), /invalid resource/);
  assert.throws(() => parseResourcePage({ resources: [{ ...resource, tag_ids: [5, 2] }], has_more: false, next_cursor: null }, "recycled"), /invalid resource/);
  assert.throws(() => parseResourcePage({ resources: [{ ...resource, updated_at: "2026-02-30T00:00:00Z" }], has_more: false, next_cursor: null }, "recycled"), /invalid resource/);
  assert.throws(() => parseResourcePage({ resources: [{ ...resource, secret: "leak" }], has_more: false, next_cursor: null }, "recycled"), /invalid resource/);
});

test("binds a single Resource response to its requested ID and state", () => {
  assert.equal(parseResourceResponse({ resource }, 7, "recycled").name, "report.txt");
  assert.equal(parseResourceResponse({ resource: { ...resource, state: "active" } }, 7).state, "active");
  assert.throws(() => parseResourceResponse({ resource }, 8, "recycled"), /invalid resource/);
  assert.throws(() => parseResourceResponse({ resource: { ...resource, state: "active" } }, 7, "recycled"), /invalid resource/);
});

test("rejects oversized opaque cursors", () => {
  assert.throws(() => parseResourcePage({ resources: [resource], has_more: true, next_cursor: "x".repeat(4097) }, "recycled"), /invalid resource list/);
});

const root = { id: 1, parent_id: null, name: null, created_at: "2026-09-22T00:00:00Z", updated_at: "2026-09-23T00:00:00Z" };
const folder = { id: 2, parent_id: 1, name: "docs", created_at: "2026-09-22T00:00:00Z", updated_at: "2026-09-23T00:00:00Z" };
const tag = { id: 3, name: "important", created_at: "2026-09-22T00:00:00Z", updated_at: "2026-09-23T00:00:00Z" };

test("parses exact root, folder, and ordered child responses", () => {
  assert.equal(parseRootFolderResponse({ folder: root }).id, 1);
  assert.equal(parseFolderResponse({ folder }, 2).name, "docs");
  assert.deepEqual(parseFolderList({ folders: [{ ...folder, name: "alpha" }, { ...folder, id: 4, name: "docs" }] }, 1).map((item) => item.id), [2, 4]);
  assert.throws(() => parseFolderList({ folders: [{ ...folder, parent_id: 9 }] }, 1), /invalid folder list/);
  assert.throws(() => parseRootFolderResponse({ folder }), /invalid folder/);
  assert.throws(() => parseFolderResponse({ folder: { ...folder, name: " bad" } }, 2), /invalid folder/);
});

test("parses exact tags and binds mutation targets", () => {
  assert.equal(parseTagResponse({ tag }, 3).name, "important");
  assert.deepEqual(parseTagList({ tags: [{ ...tag, name: "a/b" }, { ...tag, id: 4, name: "z" }] }).map((item) => item.id), [3, 4]);
  assert.equal(parseTagDeletion({ deleted_tag_id: 3 }, 3), 3);
  assert.throws(() => parseTagList({ tags: [{ ...tag, name: "z" }, { ...tag, id: 4, name: "a" }] }), /invalid tag list/);
  assert.throws(() => parseTagDeletion({ deleted_tag_id: 4 }, 3), /invalid tag deletion/);
});

test("encodes a strict active Resource query", () => {
  assert.equal(new URLSearchParams(resourceQuery({ type: "image" })).get("type"), "image");
  assert.throws(() => resourceQuery({ type: "video" }), /invalid resource query/);
  assert.throws(() => parseResourceResponse({ resource: { ...resource, type: "image" } }, 7), /invalid resource/);
  assert.equal(resourceQuery({ folderID: 2, query: "a+b value", tagID: 3, type: "file", cursor: "opaque+ value" }), "state=active&limit=20&folder_id=2&q=a%2Bb%20value&tag_id=3&type=file&cursor=opaque%2B%20value");
  assert.throws(() => resourceQuery({ query: " bad" }), /invalid resource query/);
  assert.throws(() => resourceQuery({ cursor: "x".repeat(4097) }), /invalid resource query/);
  const filtered = new URLSearchParams(resourceQuery({ createdFrom: "2026-09-01", createdTo: "2026-09-30", publication: "private" }));
  assert.equal(filtered.get("created_from"), "2026-09-01");
  assert.equal(filtered.get("created_to"), "2026-09-30");
  assert.equal(filtered.get("publication"), "private");
  for (const invalid of [{ createdFrom: "2026-02-30" }, { createdFrom: "2026-10-02", createdTo: "2026-10-01" }, { publication: "hidden" }]) assert.throws(() => resourceQuery(invalid), /invalid resource query/);
});

test("formats image links with an escaped filename", () => {
  const links = imageLinkSet("https://files.example/u/A/image.png", `a\"<&].png`);
  assert.equal(links.url, "https://files.example/u/A/image.png");
  assert.equal(links.html, `<img src="https://files.example/u/A/image.png" alt="a&quot;&lt;&amp;].png">`);
  assert.equal(links.bbcode, "[img]https://files.example/u/A/image.png[/img]");
  const url = "https://files.example/u/A/%5Bdraft.png";
  assert.equal(imageLinkSet(url, "[draft.png").markdown, `![\\[draft.png](${url})`);
});

test("batch keeps partial success, binds targets and stops on uncertain results without retry", async () => {
  const targets = [7, 8, 9, 10].map((id) => ({ ...resource, id, state: "active" }));
  const calls = [];
  const results = await runResourceBatch(targets, { action: "add_tags", tag_ids: [3] }, {
    patchResource: async (id, input) => {
      calls.push(["PATCH", id, input]);
      if (id === 8) throw { status: 404, code: "not_found" };
      if (id === 9) return { resource: { ...targets[2], id: 10, tag_ids: [2, 3, 5] } };
      return { resource: { ...targets[0], title: "current title", tag_ids: [2, 3, 5] } };
    },
    recycle: async () => assert.fail("unexpected DELETE"),
    getResource: async (id) => { calls.push(["GET", id]); return { resource: targets.find((item) => item.id === id) }; }
  }, () => true, () => {});
  assert.deepEqual(results.map((item) => item.state), ["success", "failed", "uncertain", "not_run"]);
  assert.equal(results[0].resource.title, "current title");
  assert.deepEqual(calls.map(([method, id]) => [method, id]), [["PATCH", 7], ["PATCH", 8], ["PATCH", 9], ["GET", 9]]);
  assert.deepEqual(calls[0][2], { action: "add_tags", tag_ids: [3] });
});

test("batch reconciles only intended fields and never treats a missing recycled object as confirmed", async () => {
  let writes = 0;
  const api = {
    patchResource: async () => { writes++; throw { status: 500, code: "internal_error" }; },
    recycle: async () => { writes++; throw { status: 503, code: "service_unavailable" }; },
    getResource: async () => ({ resource: { ...resource, state: "active", folder_id: 4, title: "newer" } })
  };
  const moved = await runResourceBatch([resource], { action: "move", folder_id: 4 }, api, () => true, () => {});
  assert.equal(moved[0].state, "success");
  api.getResource = async () => { throw { status: 404, code: "not_found" }; };
  const deleted = await runResourceBatch([resource], { action: "recycle" }, api, () => true, () => {});
  assert.equal(deleted[0].state, "uncertain");
  assert.equal(writes, 2);
});

test("batch rejects duplicate/oversized selection and drops old-session responses", async () => {
  let release;
  let active = true;
  let writes = 0, updates = 0;
  const api = { patchResource: () => { writes++; return new Promise((resolve) => { release = resolve; }); }, recycle: async () => {}, getResource: async () => assert.fail("old-session GET") };
  await assert.rejects(runResourceBatch([resource, resource], { action: "move", folder_id: 2 }, api, () => true, () => {}));
  await assert.rejects(runResourceBatch(Array.from({ length: 101 }, (_, i) => ({ ...resource, id: i + 1 })), { action: "move", folder_id: 2 }, api, () => true, () => {}));
  await assert.rejects(runResourceBatch([resource], { action: "add_tags", tag_ids: [3, 3] }, api, () => true, () => {}));
  await assert.rejects(runResourceBatch([resource], { action: "add_tags", tag_ids: Array.from({ length: 101 }, (_, i) => i + 1) }, api, () => true, () => {}));
  const pending = runResourceBatch([resource, { ...resource, id: 8 }], { action: "move", folder_id: 2 }, api, () => active, () => { updates++; });
  active = false;
  release({ resource: { ...resource, state: "active", folder_id: 2 } });
  await pending;
  assert.equal(writes, 1); assert.equal(updates, 0);
});
