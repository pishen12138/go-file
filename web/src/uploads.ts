export interface UploadedResource {
  id: number;
  folder_id: number;
  name: string;
  title: string;
  description: string;
  tag_ids: number[];
  type: "file" | "text";
  state: "active";
  size_bytes: number;
  created_at: string;
  updated_at: string;
}

export interface UploadMetadata {
  folderID: number;
  title: string;
  description: string;
  tagIDs: number[];
}

export interface UploadedImage {
  resource: UploadedResource;
  public_id: string | null;
  url: string | null;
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

function cleanText(value: unknown, maximum: number): value is string {
  return typeof value === "string" && [...value].length <= maximum && !/\p{Cc}/u.test(value);
}

function filename(value: unknown): value is string {
  return cleanText(value, 1024) && new TextEncoder().encode(value).length <= 1024 && value.trim() === value && !/[\\/]/.test(value);
}

function httpURL(value: unknown): value is string {
  if (typeof value !== "string") return false;
  try {
    const parsed = new URL(value);
    return (parsed.protocol === "https:" || parsed.protocol === "http:") && parsed.username === "" && parsed.password === "";
  } catch { return false; }
}

export function parseUploadResponse(value: unknown, file: Pick<File, "name" | "size">, metadata?: UploadMetadata, kind: "file" | "text" = "file"): UploadedResource {
  const response = record(value);
  const resource = response && record(response.resource);
  const tagIDs = resource?.tag_ids;
  const keys = ["id", "folder_id", "name", "title", "description", "tag_ids", "type", "state", "size_bytes", "created_at", "updated_at"];
  if (!response || !exact(response, ["resource"]) || !resource || !exact(resource, keys) ||
      !positive(resource.id) || !positive(resource.folder_id) || resource.name !== file.name || !filename(resource.name) ||
      !cleanText(resource.title, 255) || !cleanText(resource.description, 4096) ||
      !Array.isArray(tagIDs) || tagIDs.length > 100 || tagIDs.some((id, index) => !positive(id) || index > 0 && Number(id) <= Number(tagIDs[index - 1])) ||
      resource.type !== kind || resource.state !== "active" || !Number.isSafeInteger(resource.size_bytes) || Number(resource.size_bytes) < 0 ||
      resource.size_bytes !== file.size || !timestamp(resource.created_at) || !timestamp(resource.updated_at) || metadata !== undefined &&
      (resource.folder_id !== metadata.folderID || resource.title !== metadata.title || resource.description !== metadata.description ||
       tagIDs.length !== metadata.tagIDs.length || tagIDs.some((id, index) => id !== metadata.tagIDs[index]))) {
    throw new Error("invalid upload response");
  }
  return resource as unknown as UploadedResource;
}

export function parseImageUploadResponse(value: unknown, file: Pick<File, "name" | "size">, metadata: UploadMetadata, publish: boolean): UploadedImage {
  const response = record(value);
  if (!response || !exact(response, ["resource", "public_id", "url"]) ||
       (publish ? typeof response.public_id !== "string" || !/^[A-Za-z0-9_-]{43}$/.test(response.public_id) || !httpURL(response.url) : response.public_id !== null || response.url !== null)) {
    throw new Error("invalid image upload response");
  }
  return { resource: parseUploadResponse({ resource: response.resource }, file, metadata), public_id: response.public_id as string | null, url: response.url as string | null };
}

export function uploadError(error: unknown): { status: number; code: string; resourceID: number | null } {
  const value = record(error);
  const payload = value && record(value.payload);
  const resourceID = payload?.resource_id;
  return {
    status: value && Number.isInteger(value.status) ? Number(value.status) : 0,
    code: value && typeof value.code === "string" ? value.code : "",
    resourceID: value?.status === 500 && value.code === "commit_unknown" && positive(resourceID) ? resourceID : null
  };
}
