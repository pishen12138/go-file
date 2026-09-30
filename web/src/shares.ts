export interface ShareMetadata {
  target_type: "resource" | "folder";
  target_id: number;
  name: string | null;
  sharer_display_name: string;
  created_at: string;
  expires_at: string;
  page_views: number;
  consumed_downloads: number;
  max_downloads: number | null;
  remaining_downloads: number | null;
  size_bytes: number | null;
  type: "file" | "text" | null;
  thumbnail_url: string | null;
  download_url: string | null;
}

export interface ShareFolderEntry {
  folder_id: number;
  name: string | null;
}

export interface ShareFileEntry {
  resource_id: number;
  name: string;
  size_bytes: number;
  type: "file" | "text";
  thumbnail_url: string | null;
  download_url: string;
}

export interface ShareEntriesPage {
  current_folder: ShareFolderEntry;
  parent_folder: ShareFolderEntry | null;
  folders: Array<{ folder_id: number; name: string }>;
  files: ShareFileEntry[];
  has_more: boolean;
  next_cursor: string | null;
}

export type ShareTargetType = "resource" | "folder";

export interface ShareManagement {
  id: number;
  target_type: ShareTargetType;
  target_id: number;
  sharer_display_name: string;
  status: "active" | "expired" | "revoked";
  expires_at: string;
  revoked_at: string | null;
  max_downloads: number | null;
  consumed_downloads: number;
  remaining_downloads: number | null;
  page_views: number;
  created_at: string;
}

export interface SharePage {
  shares: ShareManagement[];
  has_more: boolean;
  next_before_id: number | null;
}

export interface ShareCreateInput {
  target_type: ShareTargetType;
  target_id: number;
  expires_at: string;
  max_downloads: number | null;
}

export interface ShareCreation {
  share: ShareManagement;
  detail_url: string;
  download_url: string | null;
}

export interface SharePolicy {
  can_create_private_share: boolean;
  can_share_folder: boolean;
  max_share_lifetime_seconds: number;
  max_share_downloads: number;
}

const tokenPattern = /^gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/;

function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}

function exact(value: Record<string, unknown>, keys: string[]): boolean {
  const actual = Object.keys(value).sort();
  return actual.length === keys.length && actual.every((key, index) => key === [...keys].sort()[index]);
}

function positive(value: unknown): value is number {
  return Number.isSafeInteger(value) && Number(value) > 0;
}

function nonnegative(value: unknown): value is number {
  return Number.isSafeInteger(value) && Number(value) >= 0;
}

function timestamp(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(value);
  const date = new Date(value);
  return Boolean(match) && !Number.isNaN(date.getTime()) && date.getUTCFullYear() === Number(match?.[1]) &&
    date.getUTCMonth() + 1 === Number(match?.[2]) && date.getUTCDate() === Number(match?.[3]) &&
    date.getUTCHours() === Number(match?.[4]) && date.getUTCMinutes() === Number(match?.[5]) && date.getUTCSeconds() === Number(match?.[6]);
}

function name(value: unknown, nullable = false): value is string | null {
  return nullable && value === null || typeof value === "string" && value.length > 0;
}

function capabilityURL(value: unknown, token: string, suffix: string, origin: string): value is string {
  return typeof value === "string" && value === `${origin}/s/${token}${suffix}`;
}

export function shareTokenFromPath(pathname: string): string | null {
  return /^\/s\/(gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048])$/.exec(pathname)?.[1] ?? null;
}

export function parseShareMetadata(value: unknown, token: string, origin = location.origin): ShareMetadata {
  if (!tokenPattern.test(token)) throw new Error("invalid share metadata response");
  const envelope = record(value);
  const share = record(envelope?.share);
  const keys = ["target_type", "target_id", "name", "sharer_display_name", "created_at", "expires_at", "page_views", "consumed_downloads", "max_downloads", "remaining_downloads", "size_bytes", "type", "thumbnail_url", "download_url"];
  if (!envelope || !exact(envelope, ["share"]) || !share || !exact(share, keys) ||
      (share.target_type !== "resource" && share.target_type !== "folder") || !positive(share.target_id) ||
      !name(share.name, share.target_type === "folder") || typeof share.sharer_display_name !== "string" || share.sharer_display_name.length === 0 ||
      !timestamp(share.created_at) || !timestamp(share.expires_at) || !nonnegative(share.page_views) || !nonnegative(share.consumed_downloads) ||
      !(share.max_downloads === null || positive(share.max_downloads)) || !(share.remaining_downloads === null || nonnegative(share.remaining_downloads)) ||
      (share.max_downloads === null) !== (share.remaining_downloads === null)) {
    throw new Error("invalid share metadata response");
  }
  if (share.target_type === "resource") {
    if (!nonnegative(share.size_bytes) || (share.type !== "file" && share.type !== "text") ||
        !(share.thumbnail_url === null || capabilityURL(share.thumbnail_url, token, "/thumbnail", origin)) ||
        !capabilityURL(share.download_url, token, "/download", origin)) {
      throw new Error("invalid share metadata response");
    }
  } else if (share.size_bytes !== null || share.type !== null || share.thumbnail_url !== null || share.download_url !== null) {
    throw new Error("invalid share metadata response");
  }
  return share as unknown as ShareMetadata;
}

function folder(value: unknown, nullableName: boolean): ShareFolderEntry | null {
  const item = record(value);
  return item && exact(item, ["folder_id", "name"]) && positive(item.folder_id) && name(item.name, nullableName) ? item as unknown as ShareFolderEntry : null;
}

export function parseShareEntries(value: unknown, token: string, origin = location.origin): ShareEntriesPage {
  if (!tokenPattern.test(token)) throw new Error("invalid share entries response");
  const page = record(value);
  const current = folder(page?.current_folder, true);
  const parent = page?.parent_folder === null ? null : folder(page?.parent_folder, true);
  if (!page || !exact(page, ["current_folder", "parent_folder", "folders", "files", "has_more", "next_cursor"]) || !current ||
      (page.parent_folder !== null && !parent) || !Array.isArray(page.folders) || !Array.isArray(page.files) || typeof page.has_more !== "boolean" ||
      !(page.next_cursor === null || typeof page.next_cursor === "string" && page.next_cursor.length > 0 && page.next_cursor.length <= 4096) ||
      page.has_more !== (typeof page.next_cursor === "string")) {
    throw new Error("invalid share entries response");
  }
  const folders = page.folders.map((value) => folder(value, false));
  if (folders.some((value) => value === null)) throw new Error("invalid share entries response");
  for (const value of page.files) {
    const file = record(value);
    if (!file || !exact(file, ["resource_id", "name", "size_bytes", "type", "thumbnail_url", "download_url"]) ||
        !positive(file.resource_id) || !name(file.name) || !nonnegative(file.size_bytes) || (file.type !== "file" && file.type !== "text") ||
        !(file.thumbnail_url === null || capabilityURL(file.thumbnail_url, token, `/files/${file.resource_id}/thumbnail`, origin)) ||
        !capabilityURL(file.download_url, token, `/files/${file.resource_id}/download`, origin)) {
      throw new Error("invalid share entries response");
    }
  }
  return { ...page, current_folder: current, parent_folder: parent, folders: folders as ShareEntriesPage["folders"], files: page.files as ShareFileEntry[] } as ShareEntriesPage;
}

export function shareEntriesQuery(folderID: number | null, cursor: string | null): string {
  const values = new URLSearchParams({ limit: "50" });
  if (folderID !== null) values.set("folder_id", String(folderID));
  if (cursor) values.set("cursor", cursor);
  return values.toString().replaceAll("+", "%20");
}

function strictText(value: unknown, maximum: number): value is string {
  return typeof value === "string" && value.length > 0 && [...value].length <= maximum && value.trim() === value && !/\p{Cc}/u.test(value);
}

function management(value: unknown): ShareManagement | null {
  const share = record(value);
  if (!share || !exact(share, ["id", "target_type", "target_id", "sharer_display_name", "status", "expires_at", "revoked_at", "max_downloads", "consumed_downloads", "remaining_downloads", "page_views", "created_at"]) ||
      !positive(share.id) || share.target_type !== "resource" && share.target_type !== "folder" || !positive(share.target_id) || !strictText(share.sharer_display_name, 191) ||
      share.status !== "active" && share.status !== "expired" && share.status !== "revoked" || !timestamp(share.expires_at) || !timestamp(share.created_at) ||
      Date.parse(share.created_at as string) >= Date.parse(share.expires_at as string) ||
      !(share.revoked_at === null || timestamp(share.revoked_at)) || (share.status === "revoked") !== (share.revoked_at !== null) ||
      !(share.max_downloads === null || positive(share.max_downloads)) || !nonnegative(share.consumed_downloads) ||
      !(share.remaining_downloads === null || nonnegative(share.remaining_downloads)) || (share.max_downloads === null) !== (share.remaining_downloads === null) ||
      !nonnegative(share.page_views)) return null;
  const expired = Date.parse(share.expires_at as string) <= Date.now();
  if (share.status === "active" && expired || share.status === "expired" && !expired) return null;
  if (share.max_downloads !== null && (Number(share.consumed_downloads) > Number(share.max_downloads) || Number(share.remaining_downloads) > Number(share.max_downloads) - Number(share.consumed_downloads) ||
      (share.status === "expired" || share.status === "revoked") && share.remaining_downloads !== 0)) return null;
  return share as unknown as ShareManagement;
}

export function parseSharePage(value: unknown, beforeID: number | null = null): SharePage {
  const page = record(value);
  if (beforeID !== null && !positive(beforeID) || !page || !exact(page, ["shares", "has_more", "next_before_id"]) || !Array.isArray(page.shares) ||
      typeof page.has_more !== "boolean" || !(page.next_before_id === null || positive(page.next_before_id)) || page.has_more !== (page.next_before_id !== null)) {
    throw new Error("invalid share management response");
  }
  const shares = page.shares.map(management);
  if (shares.some((share) => share === null) || shares.some((share, index) => beforeID !== null && Number(share?.id) >= beforeID || index > 0 && Number(shares[index - 1]?.id) <= Number(share?.id)) ||
      (page.has_more && (shares.length === 0 || page.next_before_id !== shares.at(-1)?.id))) {
    throw new Error("invalid share management response");
  }
  return { shares: shares as ShareManagement[], has_more: page.has_more, next_before_id: page.next_before_id as number | null };
}

export function parseShareCreation(value: unknown, input: ShareCreateInput, origin = location.origin): ShareCreation {
  const response = record(value);
  const share = management(response?.share);
  if (!positive(input.target_id) || input.target_type !== "resource" && input.target_type !== "folder" || !response ||
      !exact(response, ["share", "detail_url", "download_url"]) || !share || share.target_type !== input.target_type || share.target_id !== input.target_id ||
      share.status !== "active" || share.created_at >= share.expires_at || Date.parse(share.expires_at) !== Date.parse(input.expires_at) || share.max_downloads !== input.max_downloads ||
      share.consumed_downloads !== 0 || share.page_views !== 0 || share.remaining_downloads !== input.max_downloads || typeof response.detail_url !== "string") {
    throw new Error("invalid share creation response");
  }
  const token = new RegExp(`^${origin.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}/s/(gfs_v2_[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048])$`).exec(response.detail_url)?.[1];
  if (!token || input.target_type === "resource" && !capabilityURL(response.download_url, token, "/download", origin) ||
      input.target_type === "folder" && response.download_url !== null) throw new Error("invalid share creation response");
  return response as unknown as ShareCreation;
}

export function parseShareRevocation(value: unknown, expectedShareID: number): number {
  const response = record(value);
  if (!positive(expectedShareID) || !response || !exact(response, ["revoked_share_id"]) || response.revoked_share_id !== expectedShareID) {
    throw new Error("invalid share revocation response");
  }
  return expectedShareID;
}

function capabilitySet(value: unknown): Record<string, boolean> | null {
  const item = record(value);
  const keys = ["can_login", "can_upload_web", "can_upload_api", "can_publish_public", "can_create_private_share", "can_share_folder", "can_create_api_token"];
  return item && exact(item, keys) && keys.every((key) => typeof item[key] === "boolean") ? item as Record<string, boolean> : null;
}

function limitSet(value: unknown): Record<string, number> | null {
  const item = record(value);
  const keys = ["storage_quota_bytes", "max_file_size_bytes", "max_file_count", "monthly_egress_bytes", "download_bandwidth_bps", "max_share_lifetime_seconds", "max_share_downloads"];
  return item && exact(item, keys) && keys.every((key) => nonnegative(item[key])) ? item as Record<string, number> : null;
}

export function parseSharePolicy(value: unknown): SharePolicy {
  const response = record(value);
  const policy = record(response?.policy);
  const group = record(policy?.group);
  const capabilities = capabilitySet(policy?.capabilities);
  const limits = limitSet(policy?.numeric_limits);
  const hardLimits = limitSet(policy?.system_hard_limits);
  if (!response || !exact(response, ["policy"]) || !policy || !exact(policy, ["user_id", "group", "override_policy_version", "capabilities", "numeric_limits", "system_hard_limits"]) ||
      !positive(policy.user_id) || !positive(policy.override_policy_version) || !group || !exact(group, ["id", "name", "system_key", "status", "policy_version"]) ||
      !positive(group.id) || typeof group.name !== "string" || !(group.system_key === null || group.system_key === "default_admin" || group.system_key === "default_user") ||
      group.status !== "active" && group.status !== "disabled" || !positive(group.policy_version) || !capabilities || !limits || !hardLimits ||
      !positive(limits.max_share_lifetime_seconds) || hardLimits.max_share_lifetime_seconds !== 31536000 || hardLimits.max_share_downloads !== 0 ||
      limits.max_share_lifetime_seconds > hardLimits.max_share_lifetime_seconds) throw new Error("invalid Share policy response");
  return {
    can_create_private_share: capabilities.can_create_private_share,
    can_share_folder: capabilities.can_share_folder,
    max_share_lifetime_seconds: limits.max_share_lifetime_seconds,
    max_share_downloads: limits.max_share_downloads
  };
}
