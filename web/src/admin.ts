import { parseResourceResponse, type Resource } from "./resources.ts";
import { parseResourcePublication, type ResourcePublication } from "./publications.ts";

export const capabilityKeys = [
  "can_login", "can_upload_web", "can_upload_api", "can_publish_public",
  "can_create_private_share", "can_share_folder", "can_create_api_token"
] as const;
export const limitKeys = [
  "storage_quota_bytes", "max_file_size_bytes", "max_file_count", "monthly_egress_bytes",
  "download_bandwidth_bps", "max_share_lifetime_seconds", "max_share_downloads"
] as const;

export type CapabilityKey = typeof capabilityKeys[number];
export type LimitKey = typeof limitKeys[number];
export type Capabilities = Record<CapabilityKey, boolean>;
export type Limits = Record<LimitKey, number>;
export type NullableCapabilities = Record<CapabilityKey, boolean | null>;
export type NullableLimits = Record<LimitKey, number | null>;

export interface GroupReference {
  id: number; name: string; system_key: "default_admin" | "default_user" | null;
  status: "active" | "disabled"; policy_version: number;
}
export interface Group extends GroupReference {
  capabilities: Capabilities; numeric_limits: Limits; created_at: string; updated_at: string;
}
export interface User {
  id: number; username: string; role: "admin" | "user"; status: "active" | "disabled";
  group: GroupReference; created_at: string; updated_at: string;
}
export interface GroupPage { groups: Group[]; has_more: boolean; next_before_id: number | null }
export interface UserPage { users: User[]; has_more: boolean; next_before_id: number | null }
export interface Override {
  user_id: number; policy_version: number; capabilities: NullableCapabilities; numeric_limits: NullableLimits;
  created_at: string; updated_at: string;
}
export interface AdminResourceItem { owner_user_id: number; resource: Resource; publication_state: ResourcePublication }
export interface AdminResourcePage { resources: AdminResourceItem[]; has_more: boolean; next_before_id: number | null }
export type AdminPublicationAction = "publish" | "hide" | "unhide" | "rotate" | "revoke" | "clear" | "clear-publish";

function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}
function exact(value: Record<string, unknown>, keys: string[]): boolean {
  const expected = [...keys].sort(), actual = Object.keys(value).sort();
  return expected.length === actual.length && expected.every((key, index) => key === actual[index]);
}
function positive(value: unknown): value is number { return Number.isSafeInteger(value) && Number(value) > 0; }
function nonnegative(value: unknown): value is number { return Number.isSafeInteger(value) && Number(value) >= 0; }
function timestamp(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(value);
  const date = new Date(value);
  return Boolean(match) && !Number.isNaN(date.getTime()) && date.getUTCFullYear() === Number(match?.[1]) &&
    date.getUTCMonth() + 1 === Number(match?.[2]) && date.getUTCDate() === Number(match?.[3]) &&
    date.getUTCHours() === Number(match?.[4]) && date.getUTCMinutes() === Number(match?.[5]) && date.getUTCSeconds() === Number(match?.[6]);
}
function text(value: unknown, max: number): value is string {
  return typeof value === "string" && value.length > 0 && [...value].length <= max && value.trim() === value && !/\p{Cc}/u.test(value);
}
function capabilities(value: unknown, nullable: boolean): Capabilities | NullableCapabilities | null {
  const item = record(value);
  if (!item || !exact(item, [...capabilityKeys])) return null;
  if (!capabilityKeys.every((key) => nullable ? item[key] === null || typeof item[key] === "boolean" : typeof item[key] === "boolean")) return null;
  return item as Capabilities | NullableCapabilities;
}
function limits(value: unknown, nullable: boolean): Limits | NullableLimits | null {
  const item = record(value);
  if (!item || !exact(item, [...limitKeys])) return null;
  if (!limitKeys.every((key) => nullable ? item[key] === null || nonnegative(item[key]) : nonnegative(item[key]))) return null;
  return item as Limits | NullableLimits;
}
function groupReference(value: unknown): GroupReference | null {
  const item = record(value);
  return item && exact(item, ["id", "name", "system_key", "status", "policy_version"]) && positive(item.id) && text(item.name, 255) &&
    (item.system_key === null || item.system_key === "default_admin" || item.system_key === "default_user") &&
    (item.status === "active" || item.status === "disabled") && positive(item.policy_version) ? item as unknown as GroupReference : null;
}
function group(value: unknown): Group {
  const item = record(value), caps = capabilities(item?.capabilities, false), numeric = limits(item?.numeric_limits, false);
  if (!item || !exact(item, ["id", "name", "system_key", "status", "policy_version", "capabilities", "numeric_limits", "created_at", "updated_at"]) ||
      !positive(item.id) || !text(item.name, 255) || (item.system_key !== null && item.system_key !== "default_admin" && item.system_key !== "default_user") ||
      (item.status !== "active" && item.status !== "disabled") || !positive(item.policy_version) || !caps || !numeric ||
      !timestamp(item.created_at) || !timestamp(item.updated_at)) throw new Error("invalid group response");
  return item as unknown as Group;
}
function user(value: unknown): User {
  const item = record(value);
  if (!item || !exact(item, ["id", "username", "role", "status", "group", "created_at", "updated_at"]) || !positive(item.id) || !text(item.username, 191) ||
      (item.role !== "admin" && item.role !== "user") || (item.status !== "active" && item.status !== "disabled") || !groupReference(item.group) ||
      !timestamp(item.created_at) || !timestamp(item.updated_at)) throw new Error("invalid user response");
  return item as unknown as User;
}
export function parseAdminResource(value: unknown, expectedID?: number, expectedOwner?: number): AdminResourceItem {
  const row = record(value), metadata = record(row?.resource);
  if (!row || !exact(row, ["owner_user_id", "resource", "publication_state"]) || !positive(row.owner_user_id) || !positive(metadata?.id) || expectedOwner !== undefined && row.owner_user_id !== expectedOwner) throw new Error("invalid admin resource item");
  const resource = parseResourceResponse({ resource: row.resource }, expectedID ?? metadata.id);
  return { owner_user_id: row.owner_user_id, resource, publication_state: parseResourcePublication(row.publication_state, resource.id) };
}
export function parseAdminResourcePage(value: unknown, beforeID: number | null = null): AdminResourcePage {
  const item = record(value);
  if (!item || !exact(item, ["resources", "has_more", "next_before_id"]) || !Array.isArray(item.resources) || typeof item.has_more !== "boolean" || !(item.next_before_id === null || positive(item.next_before_id)) || item.has_more !== (item.next_before_id !== null)) throw new Error("invalid admin resource page response");
  if (item.resources.length > 100) throw new Error("invalid admin resource page response");
  const resources = item.resources.map((entry) => parseAdminResource(entry));
  if ((beforeID !== null && !positive(beforeID)) || resources.some((value) => beforeID !== null && value.resource.id >= beforeID) || resources.some((value, index) => index > 0 && value.resource.id >= resources[index - 1].resource.id) || item.has_more && (resources.length === 0 || item.next_before_id !== resources.at(-1)?.resource.id)) throw new Error("invalid admin resource cursor");
  return { resources, has_more: item.has_more, next_before_id: item.next_before_id as number | null };
}

export function verifyAdminPublication(value: unknown, before: ResourcePublication, action: AdminPublicationAction, publisher: string, reason = "", prior = before.publication): ResourcePublication {
  const next = parseResourcePublication(value, before.resource_id), old = before.publication, pub = next.publication;
  let valid = false;
  if (action === "publish" || action === "clear-publish") {
    valid = !old && (action === "publish" ? !before.active_block : Boolean(before.active_block)) && !next.active_block && Boolean(pub && pub.state === "active" && pub.publisher === publisher && (!prior || pub.id !== prior.id && pub.public_id !== prior.public_id));
  } else if (action === "clear") {
    valid = !old && Boolean(before.active_block) && !pub && !next.active_block;
  } else if (action === "revoke") {
    valid = Boolean(old) && !pub && next.active_block?.reason === reason;
  } else if (old && pub && !before.active_block && !next.active_block) {
    valid = pub.id === old.id && pub.publisher === old.publisher && pub.published_at === old.published_at &&
      (action === "rotate" ? old.state !== "hidden" && pub.state === old.state && pub.public_id !== old.public_id : pub.public_id === old.public_id &&
        (action === "hide" ? old.state === "active" && pub.state === "hidden" : old.state === "hidden" && pub.state === "active"));
  }
  if (!valid) throw new Error("publication outcome cannot be verified");
  return next;
}
function page(value: unknown, key: "groups" | "users", beforeID: number | null): GroupPage | UserPage {
  const item = record(value);
  if (!item || !exact(item, [key, "has_more", "next_before_id"]) || !Array.isArray(item[key]) || typeof item.has_more !== "boolean" ||
      !(item.next_before_id === null || positive(item.next_before_id)) || item.has_more !== (item.next_before_id !== null)) throw new Error("invalid admin page response");
  const values: Array<Group | User> = key === "groups" ? (item[key] as unknown[]).map(group) : (item[key] as unknown[]).map(user);
  if (beforeID !== null && !positive(beforeID) || values.some((value) => beforeID !== null && value.id >= beforeID) ||
      values.some((value, index) => index > 0 && value.id >= values[index - 1].id) || item.has_more && (values.length === 0 || item.next_before_id !== values.at(-1)?.id)) {
    throw new Error("invalid admin page response");
  }
  return { [key]: values, has_more: item.has_more, next_before_id: item.next_before_id as number | null } as unknown as GroupPage | UserPage;
}
export function parseGroupPage(value: unknown, beforeID: number | null = null): GroupPage { return page(value, "groups", beforeID) as GroupPage; }
export function parseUserPage(value: unknown, beforeID: number | null = null): UserPage { return page(value, "users", beforeID) as UserPage; }
function matches(value: unknown, expected: unknown): boolean {
  const fields = record(expected), actual = record(value);
  return fields ? Boolean(actual) && Object.entries(fields).every(([key, item]) => matches(actual?.[key], item)) : value === expected;
}
export function parseGroup(value: unknown, expected: Partial<Group> = {}): Group {
  const item = record(value);
  if (!item || !exact(item, ["group"])) throw new Error("invalid group response");
  const result = group(item.group);
  if (!matches(result, expected)) throw new Error("invalid group target response");
  return result;
}
export function parseUser(value: unknown, expected: Partial<Omit<User, "group">> & { group?: Partial<GroupReference> } = {}): User {
  const item = record(value);
  if (!item || !exact(item, ["user"])) throw new Error("invalid user response");
  const result = user(item.user);
  if (!matches(result, expected)) throw new Error("invalid user target response");
  return result;
}
export function parseOverride(value: unknown, expected: Partial<Override> = {}): Override {
  const envelope = record(value), item = record(envelope?.policy_override), caps = capabilities(item?.capabilities, true), numeric = limits(item?.numeric_limits, true);
  if (!envelope || !exact(envelope, ["policy_override"]) || !item || !exact(item, ["user_id", "policy_version", "capabilities", "numeric_limits", "created_at", "updated_at"]) ||
      !positive(item.user_id) || !positive(item.policy_version) || !caps || !numeric || !timestamp(item.created_at) || !timestamp(item.updated_at)) throw new Error("invalid policy override response");
  if (!matches(item, expected)) throw new Error("invalid policy override target response");
  return item as unknown as Override;
}
export function parseDeletedGroup(value: unknown, expectedID: number): number {
  const item = record(value);
  if (!positive(expectedID) || !item || !exact(item, ["deleted_group_id"]) || item.deleted_group_id !== expectedID) throw new Error("invalid group deletion response");
  return expectedID;
}
