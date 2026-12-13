import assert from "node:assert/strict";
import test from "node:test";
import { parseImageUploadResponse, parseUploadResponse, uploadError } from "./uploads.ts";

const file = { name: "report.txt", size: 12 };
const resource = {
  id: 7, folder_id: 1, name: file.name, title: "", description: "", tag_ids: [], type: "file", state: "active",
  size_bytes: file.size, created_at: "2026-09-23T00:00:00Z", updated_at: "2026-09-23T00:00:00Z"
};
const metadata = { folderID: 1, title: "", description: "", tagIDs: [] };

test("binds an exact upload response to the submitted file", () => {
  assert.equal(parseUploadResponse({ resource }, file, metadata).id, 7);
  assert.throws(() => parseUploadResponse({ resource: { ...resource, name: "other.txt" } }, file), /invalid upload response/);
  assert.throws(() => parseUploadResponse({ resource: { ...resource, size_bytes: 13 } }, file), /invalid upload response/);
  assert.throws(() => parseUploadResponse({ resource, secret: "leak" }, file), /invalid upload response/);
});

test("binds upload metadata captured when the file was queued", () => {
  assert.equal(parseUploadResponse({ resource: { ...resource, title: "Report", tag_ids: [3] } }, file, { ...metadata, title: "Report", tagIDs: [3] }).folder_id, 1);
  assert.throws(() => parseUploadResponse({ resource: { ...resource, folder_id: 2 } }, file, metadata), /invalid upload response/);
  assert.throws(() => parseUploadResponse({ resource: { ...resource, title: "other" } }, file, metadata), /invalid upload response/);
});

test("binds a created text resource to its text response and read-only reconciliation", () => {
  const text = { ...resource, type: "text" };
  assert.equal(parseUploadResponse({ resource: text }, file, metadata, "text").type, "text");
  assert.throws(() => parseUploadResponse({ resource }, file, metadata, "text"), /invalid upload response/);
  assert.throws(() => parseUploadResponse({ resource: text }, file, metadata), /invalid upload response/);
});

test("rejects unsafe IDs, malformed timestamps, and unsorted tags", () => {
  assert.throws(() => parseUploadResponse({ resource: { ...resource, id: Number.MAX_SAFE_INTEGER + 1 } }, file), /invalid upload response/);
  assert.throws(() => parseUploadResponse({ resource: { ...resource, created_at: "2026-02-30T00:00:00Z" } }, file), /invalid upload response/);
  assert.throws(() => parseUploadResponse({ resource: { ...resource, tag_ids: [3, 2] } }, file), /invalid upload response/);
});

test("extracts only a safe reconciliation resource ID", () => {
  assert.deepEqual(uploadError({ status: 500, code: "commit_unknown", payload: { resource_id: 9 } }), { status: 500, code: "commit_unknown", resourceID: 9 });
  assert.equal(uploadError({ status: 500, code: "commit_unknown", payload: { resource_id: Number.MAX_SAFE_INTEGER + 1 } }).resourceID, null);
  assert.equal(uploadError({ status: 500, code: "response_contract_mismatch", payload: { resource_id: 9 } }).resourceID, null);
});

test("binds an image upload publication response", () => {
  const image = { ...resource, name: "image.png" };
  const imageFile = { name: "image.png", size: 12 };
  assert.equal(parseImageUploadResponse({ resource: image, public_id: "A".repeat(43), url: "https://app.example/u/" + "A".repeat(43) + "/image.png" }, imageFile, metadata, true).public_id?.length, 43);
  assert.equal(parseImageUploadResponse({ resource: image, public_id: null, url: null }, imageFile, metadata, false).url, null);
  assert.throws(() => parseImageUploadResponse({ resource: image, public_id: "A", url: "javascript:alert(1)" }, imageFile, metadata, true), /invalid image upload/);
});
