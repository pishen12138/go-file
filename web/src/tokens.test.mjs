import assert from "node:assert/strict";
import test from "node:test";
import { parseTokenCreation, parseTokenPage, parseTokenRevocation } from "./tokens.ts";

const token = {
  id: 9,
  name: "PicGo",
  scopes: ["upload:image", "publish:public"],
  expires_at: "2026-12-01T00:00:00Z",
  last_used_at: null,
  revoked_at: null,
  created_at: "2026-09-23T00:00:00Z"
};
const secret = `gfp_v2_${"A".repeat(22)}_${"A".repeat(43)}`;

test("parses token metadata pagination without secret material", () => {
  const page = parseTokenPage({ tokens: [token], has_more: true, next_before_id: 9 });
  assert.equal(page.tokens[0].name, "PicGo");
  assert.throws(() => parseTokenPage({ tokens: [{ ...token, secret: "gfp_v2_leak" }], has_more: false, next_before_id: null }), /invalid token/);
  assert.throws(() => parseTokenPage({ tokens: [token], has_more: false, next_before_id: 9 }), /invalid token list/);
});

test("rejects unsafe IDs, unknown fields, scopes, and malformed timestamps", () => {
  assert.throws(() => parseTokenPage({ tokens: [{ ...token, id: Number.MAX_SAFE_INTEGER + 1 }], has_more: false, next_before_id: null }), /invalid token/);
  assert.throws(() => parseTokenPage({ tokens: [{ ...token, scopes: ["upload:image", "upload:image"] }], has_more: false, next_before_id: null }), /invalid token/);
  assert.throws(() => parseTokenPage({ tokens: [{ ...token, expires_at: "2026-12-01T00:00:00+01:00" }], has_more: false, next_before_id: null }), /invalid token/);
  assert.throws(() => parseTokenPage({ tokens: [{ ...token, expires_at: "2026-12-01 00:00:00Z" }], has_more: false, next_before_id: null }), /invalid token/);
  assert.throws(() => parseTokenPage({ tokens: [{ ...token, expires_at: "2026-02-30T00:00:00Z" }], has_more: false, next_before_id: null }), /invalid token/);
  assert.throws(() => parseTokenPage({ tokens: [{ ...token, name: "bad\u0085name" }], has_more: false, next_before_id: null }), /invalid token/);
});

test("binds descending pagination cursor to the last token", () => {
  const older = { ...token, id: 8, name: "Older" };
  assert.equal(parseTokenPage({ tokens: [token, older], has_more: true, next_before_id: 8 }).next_before_id, 8);
  assert.throws(() => parseTokenPage({ tokens: [older, token], has_more: true, next_before_id: 9 }), /invalid token list/);
  assert.throws(() => parseTokenPage({ tokens: [token, older], has_more: true, next_before_id: 9 }), /invalid token list/);
  assert.throws(() => parseTokenPage({ tokens: [], has_more: true, next_before_id: 8 }), /invalid token list/);
  assert.throws(() => parseTokenPage({ tokens: [older], has_more: false, next_before_id: null }, 8), /invalid token list/);
});

test("parses one-time creation secret only in creation response", () => {
  const created = parseTokenCreation({ token, secret });
  assert.equal(created.secret, secret);
  assert.throws(() => parseTokenCreation({ token, secret: "gfp_v1_old" }), /invalid token creation/);
  assert.throws(() => parseTokenCreation({ token, secret, extra: true }), /invalid token creation/);
});

test("binds revocation response to the requested token", () => {
  assert.equal(parseTokenRevocation({ revoked_token_id: 9 }, 9), 9);
  assert.throws(() => parseTokenRevocation({ revoked_token_id: 8 }, 9), /invalid token revocation/);
});
