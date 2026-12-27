export interface Resource {
  id: number;
  folder_id: number;
  name: string;
  title: string;
  description: string;
  tag_ids: number[];
  type: "file" | "text";
  state: "active" | "recycled";
  size_bytes: number;
  created_at: string;
  updated_at: string;
}

export interface ResourcePage {
  resources: Resource[];
  has_more: boolean;
  next_cursor: string | null;
}

export interface Folder {
  id: number;
  parent_id: number | null;
  name: string | null;
  created_at: string;
  updated_at: string;
}

export function folderOptions(folders: Folder[], exclude?: number) {
  const byID = new Map(folders.map(f => [f.id, f]));
  return folders.flatMap(folder => {
    const names: string[] = [];
    let node: Folder | undefined = folder;
    while (node && node.id !== exclude && names.length < folders.length) {
      if (node.parent_id === null) return [{ id: folder.id, path: '/' + names.reverse().join('/') }];
      names.push(node.name!);
      node = byID.get(node.parent_id);
    }
    return [];
  });
}

export interface Tag {
  id: number;
  name: string;
  created_at: string;
  updated_at: string;
}

export interface ResourceFilters {
  folderID?: number;
  query?: string;
  tagID?: number;
  type?: Resource["type"] | "image";
  createdFrom?: string;
  createdTo?: string;
  publication?: "public" | "private";
  cursor?: string;
}

export type ResourcePatch = { action: "move"; folder_id: number } | { action: "add_tags" | "remove_tags"; tag_ids: number[] };
export type ResourceBatchAction = ResourcePatch | { action: "recycle" };
export interface ResourceBatchResult {
  id: number;
  name: string;
  state: "success" | "failed" | "not_run" | "uncertain";
  code: string;
  resource?: Resource;
}

export function resourcePatchApplied(resource: Resource, input: ResourceBatchAction): boolean {
  if (input.action === "recycle") return resource.state === "recycled";
  if (resource.state !== "active") return false;
  if (input.action === "move") return resource.folder_id === input.folder_id;
  return input.tag_ids.every((id) => resource.tag_ids.includes(id) === (input.action === "add_tags"));
}

// Each item uses the existing mutation/GET contracts; no write is retried.
export async function runResourceBatch(
  targets: Resource[], input: ResourceBatchAction,
  api: { patchResource(id: number, input: ResourcePatch): Promise<unknown>; recycle(id: number): Promise<unknown>; getResource(id: number): Promise<unknown> },
  active: () => boolean, update: (results: ResourceBatchResult[]) => void
): Promise<ResourceBatchResult[]> {
  if (!targets.length || targets.length > 100 || new Set(targets.map((item) => item.id)).size !== targets.length || targets.some((item) => !positive(item.id))) throw new Error("invalid batch targets");
  if (!["move", "recycle", "add_tags", "remove_tags"].includes(input.action) || (input.action === "move" ? !positive(input.folder_id) : input.action !== "recycle" &&
      (!input.tag_ids.length || input.tag_ids.length > 100 || input.tag_ids.some((id, i) => !positive(id) || i > 0 && id <= input.tag_ids[i - 1])))) throw new Error("invalid batch action");
  const results: ResourceBatchResult[] = targets.map(({ id, name }) => ({ id, name, state: "not_run", code: "" }));
  for (const result of results) {
    if (!active()) break;
    try {
      const raw = input.action === "recycle" ? await api.recycle(result.id) : await api.patchResource(result.id, input);
      if (!active()) break;
      if (input.action !== "recycle") {
        try {
          result.resource = parseResourceResponse(raw, result.id, "active");
          if (!resourcePatchApplied(result.resource, input)) throw new Error("unapplied patch");
        } catch { throw { status: 200, code: "response_contract_mismatch" }; }
      }
      result.state = "success";
    } catch (error) {
      if (!active()) break;
      const detail = record(error);
      const status = typeof detail?.status === "number" ? detail.status : 0;
      result.code = typeof detail?.code === "string" ? detail.code : "";
      if (result.code !== "resource_mutation_busy" && (status === 0 || status >= 500 || result.code === "response_contract_mismatch")) {
        result.state = "uncertain";
        try {
          const current = parseResourceResponse(await api.getResource(result.id), result.id);
          if (!active()) break;
          if (resourcePatchApplied(current, input)) { result.resource = current; result.state = "success"; result.code = ""; }
        } catch { /* A missing object cannot prove that this mutation succeeded. */ }
      } else { result.state = "failed"; }
    }
    if (!active()) break;
    update(results.map((item) => ({ ...item })));
    if (result.state === "uncertain" || ["unauthenticated", "resource_mutation_busy", "rate_limited"].includes(result.code)) break;
  }
  return results;
}

function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}

function exact(value: Record<string, unknown>, keys: string[]): boolean {
  const actual = Object.keys(value).sort();
  const expected = [...keys].sort();
  return actual.length === expected.length && actual.every((key, index) => key === expected[index]);
}

function positive(value: unknown): value is number {
  return Number.isSafeInteger(value) && Number(value) > 0;
}

function timestamp(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(value);
  const date = new Date(value);
  return Boolean(match) && !Number.isNaN(date.getTime()) && date.getUTCFullYear() === Number(match?.[1]) &&
    date.getUTCMonth() + 1 === Number(match?.[2]) && date.getUTCDate() === Number(match?.[3]) &&
    date.getUTCHours() === Number(match?.[4]) && date.getUTCMinutes() === Number(match?.[5]) && date.getUTCSeconds() === Number(match?.[6]);
}

function text(value: unknown, maximum: number): value is string {
  return typeof value === "string" && [...value].length <= maximum && !/\p{Cc}/u.test(value);
}

function resourceName(value: unknown): value is string {
  return text(value, 1024) && value.length > 0 && value.trim() === value && !/[\\/]/.test(value) && new TextEncoder().encode(value).length <= 1024;
}

function shortName(value: unknown, allowSlash: boolean): value is string {
  return text(value, 255) && value.length > 0 && value.trim() === value && (allowSlash || !/[\\/]/.test(value));
}

function byteCompare(left: string, right: string): number {
  const a = new TextEncoder().encode(left);
  const b = new TextEncoder().encode(right);
  for (let index = 0; index < Math.min(a.length, b.length); index++) {
    if (a[index] !== b[index]) return a[index] - b[index];
  }
  return a.length - b.length;
}

function parseResource(value: unknown, expectedState?: Resource["state"]): Resource {
  const resource = record(value);
  const keys = ["id", "folder_id", "name", "title", "description", "tag_ids", "type", "state", "size_bytes", "created_at", "updated_at"];
  const tagIDs = resource?.tag_ids;
  if (!resource || !exact(resource, keys) || !positive(resource.id) || !positive(resource.folder_id) || !resourceName(resource.name) ||
      !text(resource.title, 255) || !text(resource.description, 4096) || !Array.isArray(tagIDs) || tagIDs.length > 100 ||
      tagIDs.some((id, index) => !positive(id) || index > 0 && Number(id) <= Number(tagIDs[index - 1])) ||
      resource.type !== "file" && resource.type !== "text" || resource.state !== "active" && resource.state !== "recycled" ||
      expectedState !== undefined && resource.state !== expectedState ||
      !Number.isSafeInteger(resource.size_bytes) || Number(resource.size_bytes) < 0 || !timestamp(resource.created_at) || !timestamp(resource.updated_at)) {
    throw new Error("invalid resource response");
  }
  return resource as unknown as Resource;
}

function parseFolder(value: unknown): Folder {
  const folder = record(value);
  if (!folder || !exact(folder, ["id", "parent_id", "name", "created_at", "updated_at"]) || !positive(folder.id) ||
      !(folder.parent_id === null && folder.name === null || positive(folder.parent_id) && shortName(folder.name, false)) ||
      !timestamp(folder.created_at) || !timestamp(folder.updated_at)) throw new Error("invalid folder response");
  return folder as unknown as Folder;
}

function parseTag(value: unknown): Tag {
  const tag = record(value);
  if (!tag || !exact(tag, ["id", "name", "created_at", "updated_at"]) || !positive(tag.id) || !shortName(tag.name, true) ||
      !timestamp(tag.created_at) || !timestamp(tag.updated_at)) throw new Error("invalid tag response");
  return tag as unknown as Tag;
}

export function parseResourceResponse(value: unknown, expectedID: number, expectedState?: Resource["state"]): Resource {
  const response = record(value);
  if (!positive(expectedID) || !response || !exact(response, ["resource"])) throw new Error("invalid resource response");
  const resource = parseResource(response.resource, expectedState);
  if (resource.id !== expectedID) throw new Error("invalid resource response");
  return resource;
}

export function parseResourcePage(value: unknown, expectedState: Resource["state"]): ResourcePage {
  const page = record(value);
  if (!page || !exact(page, ["resources", "has_more", "next_cursor"]) || !Array.isArray(page.resources) ||
      typeof page.has_more !== "boolean" || !(page.next_cursor === null || typeof page.next_cursor === "string" && page.next_cursor.length > 0 && page.next_cursor.length <= 4096) ||
      page.has_more !== (page.next_cursor !== null)) {
    throw new Error("invalid resource list response");
  }
  const resources = page.resources.map((resource) => parseResource(resource, expectedState));
  if (new Set(resources.map((resource) => resource.id)).size !== resources.length) throw new Error("invalid resource list response");
  return { resources, has_more: page.has_more, next_cursor: page.next_cursor as string | null };
}

export function parseFolderResponse(value: unknown, expectedID?: number): Folder {
  const response = record(value);
  if (!response || !exact(response, ["folder"]) || expectedID !== undefined && !positive(expectedID)) throw new Error("invalid folder response");
  const folder = parseFolder(response.folder);
  if (expectedID !== undefined && folder.id !== expectedID) throw new Error("invalid folder response");
  return folder;
}

export function parseRootFolderResponse(value: unknown): Folder {
  const folder = parseFolderResponse(value);
  if (folder.parent_id !== null || folder.name !== null) throw new Error("invalid folder response");
  return folder;
}

export function parseFolderList(value: unknown, parentID: number): Folder[] {
  const response = record(value);
  if (!positive(parentID) || !response || !exact(response, ["folders"]) || !Array.isArray(response.folders)) throw new Error("invalid folder list response");
  const folders = response.folders.map(parseFolder);
  if (folders.some((folder, index) => folder.parent_id !== parentID || folder.name === null ||
      index > 0 && byteCompare(folders[index - 1].name as string, folder.name) >= 0) ||
      new Set(folders.map((folder) => folder.id)).size !== folders.length) throw new Error("invalid folder list response");
  return folders;
}

export function parseTagResponse(value: unknown, expectedID?: number): Tag {
  const response = record(value);
  if (!response || !exact(response, ["tag"]) || expectedID !== undefined && !positive(expectedID)) throw new Error("invalid tag response");
  const tag = parseTag(response.tag);
  if (expectedID !== undefined && tag.id !== expectedID) throw new Error("invalid tag response");
  return tag;
}

export function parseTagList(value: unknown): Tag[] {
  const response = record(value);
  if (!response || !exact(response, ["tags"]) || !Array.isArray(response.tags)) throw new Error("invalid tag list response");
  const tags = response.tags.map(parseTag);
  if (tags.some((tag, index) => index > 0 && byteCompare(tags[index - 1].name, tag.name) >= 0) ||
      new Set(tags.map((tag) => tag.id)).size !== tags.length) throw new Error("invalid tag list response");
  return tags;
}

export function parseTagDeletion(value: unknown, expectedID: number): number {
  const response = record(value);
  if (!positive(expectedID) || !response || !exact(response, ["deleted_tag_id"]) || response.deleted_tag_id !== expectedID) throw new Error("invalid tag deletion response");
  return expectedID;
}

export function resourceQuery(filters: ResourceFilters = {}): string {
  const values = new URLSearchParams({ state: "active", limit: "20" });
  if (filters.folderID !== undefined) {
    if (!positive(filters.folderID)) throw new Error("invalid resource query");
    values.set("folder_id", String(filters.folderID));
  }
  if (filters.query !== undefined) {
    if (!shortName(filters.query, true)) throw new Error("invalid resource query");
    values.set("q", filters.query);
  }
  if (filters.tagID !== undefined) {
    if (!positive(filters.tagID)) throw new Error("invalid resource query");
    values.set("tag_id", String(filters.tagID));
  }
  if (filters.type !== undefined) {
    if (filters.type !== "file" && filters.type !== "text" && filters.type !== "image") throw new Error("invalid resource query");
    values.set("type", filters.type);
  }
  for (const [key, value] of [["created_from", filters.createdFrom], ["created_to", filters.createdTo]] as const) {
    if (value === undefined) continue;
    const date = /^\d{4}-\d{2}-\d{2}$/.test(value) ? new Date(`${value}T00:00:00Z`) : new Date(NaN);
    if (Number.isNaN(date.getTime()) || date.toISOString().slice(0, 10) !== value || value < "1970-01-01" || value >= "9999-01-01") throw new Error("invalid resource query");
    values.set(key, value);
  }
  if (filters.createdFrom && filters.createdTo && filters.createdFrom > filters.createdTo) throw new Error("invalid resource query");
  if (filters.publication !== undefined) {
    if (filters.publication !== "public" && filters.publication !== "private") throw new Error("invalid resource query");
    values.set("publication", filters.publication);
  }
  if (filters.cursor !== undefined) {
    if (!filters.cursor || filters.cursor.length > 4096) throw new Error("invalid resource query");
    values.set("cursor", filters.cursor);
  }
  return values.toString().replaceAll("+", "%20");
}
