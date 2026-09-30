export const tokenScopes = ["upload:file", "upload:image", "publish:public"] as const;
export type TokenScope = typeof tokenScopes[number];

export interface APIToken {
  id: number;
  name: string;
  scopes: TokenScope[];
  expires_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
  created_at: string;
}

export interface TokenPage {
  tokens: APIToken[];
  has_more: boolean;
  next_before_id: number | null;
}

function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}

function exact(value: Record<string, unknown>, keys: string[]): boolean {
  const expected = [...keys].sort();
  const actual = Object.keys(value).sort();
  return actual.length === expected.length && actual.every((key, index) => key === expected[index]);
}

function positive(value: unknown): value is number {
  return Number.isSafeInteger(value) && Number(value) > 0;
}

function timestamp(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(value);
  const parsed = new Date(value);
  return Boolean(match) && !Number.isNaN(parsed.getTime()) && parsed.getUTCFullYear() === Number(match?.[1]) &&
    parsed.getUTCMonth() + 1 === Number(match?.[2]) && parsed.getUTCDate() === Number(match?.[3]) &&
    parsed.getUTCHours() === Number(match?.[4]) && parsed.getUTCMinutes() === Number(match?.[5]) && parsed.getUTCSeconds() === Number(match?.[6]);
}

function tokenName(value: unknown): value is string {
  return typeof value === "string" && value.trim() === value && value.length > 0 && [...value].length <= 255 && !/\p{Cc}/u.test(value);
}

function scopes(value: unknown): value is TokenScope[] {
  return Array.isArray(value) && value.length > 0 && value.length <= tokenScopes.length &&
    value.every((scope) => typeof scope === "string" && tokenScopes.includes(scope as TokenScope)) &&
    new Set(value).size === value.length;
}

function parseToken(value: unknown): APIToken {
  const token = record(value);
  const keys = ["id", "name", "scopes", "expires_at", "last_used_at", "revoked_at", "created_at"];
  if (!token || !exact(token, keys) || !positive(token.id) || !tokenName(token.name) || !scopes(token.scopes) ||
      !timestamp(token.expires_at) || !(token.last_used_at === null || timestamp(token.last_used_at)) ||
      !(token.revoked_at === null || timestamp(token.revoked_at)) || !timestamp(token.created_at)) {
    throw new Error("invalid token response");
  }
  return token as unknown as APIToken;
}

export function parseTokenPage(value: unknown, beforeID: number | null = null): TokenPage {
  const page = record(value);
  if (!page || !exact(page, ["tokens", "has_more", "next_before_id"]) || !Array.isArray(page.tokens) ||
      typeof page.has_more !== "boolean" || !(page.next_before_id === null || positive(page.next_before_id)) ||
      page.has_more !== (page.next_before_id !== null)) {
    throw new Error("invalid token list response");
  }
  const tokens = page.tokens.map(parseToken);
  if (!(beforeID === null || positive(beforeID)) || tokens.some((token) => beforeID !== null && token.id >= beforeID) ||
      new Set(tokens.map((token) => token.id)).size !== tokens.length || tokens.some((token, index) => index > 0 && token.id >= tokens[index - 1].id) ||
      page.has_more && (tokens.length === 0 || page.next_before_id !== tokens.at(-1)?.id)) {
    throw new Error("invalid token list response");
  }
  return { tokens, has_more: page.has_more, next_before_id: page.next_before_id as number | null };
}

export function parseTokenCreation(value: unknown): { token: APIToken; secret: string } {
  const response = record(value);
  if (!response || !exact(response, ["token", "secret"]) || typeof response.secret !== "string" ||
      !/^gfp_v2_[A-Za-z0-9_-]{21}[AQgw]_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(response.secret)) {
    throw new Error("invalid token creation response");
  }
  return { token: parseToken(response.token), secret: response.secret };
}

export function parseTokenRevocation(value: unknown, expectedID: number): number {
  const response = record(value);
  if (!positive(expectedID) || !response || !exact(response, ["revoked_token_id"]) || response.revoked_token_id !== expectedID) {
    throw new Error("invalid token revocation response");
  }
  return expectedID;
}
