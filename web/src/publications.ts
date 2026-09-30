export interface PublicPublication {
  public_id: string;
  name: string;
  title: string;
  description: string;
  tags: string[];
  type: "file" | "text" | "image";
  publisher: string;
  size_bytes: number;
  view_count: number;
  download_count: number;
  published_at: string;
  detail_path: string;
  raw_path: string;
}

export interface PublicPublicationPage {
  publications: PublicPublication[];
  has_more: boolean;
  next_cursor: string | null;
}

export interface PublicationManagement {
  id: number;
  public_id: string;
  state: "active" | "unpublished" | "hidden";
  publisher: string;
  view_count: number;
  download_count: number;
  published_at: string;
}

export interface ResourcePublication {
  resource_id: number;
  publication: PublicationManagement | null;
  active_block: { reason: string; blocked_at: string } | null;
}

function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}

function exact(value: Record<string, unknown>, keys: string[]): boolean {
  const actual = Object.keys(value).sort();
  const expected = [...keys].sort();
  return actual.length === expected.length && actual.every((key, index) => key === expected[index]);
}

function positive(value: unknown): value is number { return Number.isSafeInteger(value) && Number(value) > 0; }
function count(value: unknown): value is number { return Number.isSafeInteger(value) && Number(value) >= 0; }

function timestamp(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?Z$/.exec(value);
  const date = new Date(value);
  return Boolean(match) && !Number.isNaN(date.getTime()) && date.getUTCFullYear() === Number(match?.[1]) &&
    date.getUTCMonth() + 1 === Number(match?.[2]) && date.getUTCDate() === Number(match?.[3]) &&
    date.getUTCHours() === Number(match?.[4]) && date.getUTCMinutes() === Number(match?.[5]) && date.getUTCSeconds() === Number(match?.[6]);
}

function strictText(value: unknown, maximum: number): value is string {
  return typeof value === "string" && value.length > 0 && [...value].length <= maximum && value.trim() === value && !/\p{Cc}/u.test(value);
}

function text(value: unknown, maximum: number): value is string {
  return typeof value === "string" && [...value].length <= maximum && !/\p{Cc}/u.test(value);
}

function resourceName(value: unknown): value is string {
  return text(value, 1024) && value.length > 0 && value.trim() === value && !/[\\/]/.test(value) && new TextEncoder().encode(value).length <= 1024;
}

function byteCompare(left: string, right: string): number {
  const a = new TextEncoder().encode(left);
  const b = new TextEncoder().encode(right);
  for (let index = 0; index < Math.min(a.length, b.length); index++) if (a[index] !== b[index]) return a[index] - b[index];
  return a.length - b.length;
}

function isPublication(value: unknown): value is PublicPublication {
  const item = record(value);
  const tags = item?.tags;
  return Boolean(item && exact(item, ["public_id", "name", "title", "description", "tags", "type", "publisher", "size_bytes", "view_count", "download_count", "published_at", "detail_path", "raw_path"]) &&
    typeof item.public_id === "string" && /^[A-Za-z0-9_-]{43}$/.test(item.public_id) && resourceName(item.name) && text(item.title, 255) && text(item.description, 4096) &&
    Array.isArray(tags) && tags.length <= 100 && tags.every((tag, index) => strictText(tag, 255) && (index === 0 || byteCompare(String(tags[index - 1]), tag) < 0)) &&
    (item.type === "file" || item.type === "text" || item.type === "image") && strictText(item.publisher, 191) && count(item.size_bytes) && count(item.view_count) && count(item.download_count) && timestamp(item.published_at) &&
    item.detail_path === `/r/${item.public_id}` && typeof item.raw_path === "string" && new RegExp(`^/u/${item.public_id}/[^/?#]+$`).test(item.raw_path));
}

export function parsePublication(value: unknown): PublicPublication {
  if (!isPublication(value)) throw new Error("invalid publication response");
  return value;
}

export function parsePublicationResponse(value: unknown): PublicPublication {
  const response = record(value);
  if (!response || !exact(response, ["publication"])) throw new Error("invalid publication response");
  return parsePublication(response.publication);
}

export function parsePublicationPage(value: unknown): PublicPublicationPage {
  const page = record(value);
  if (!page || !exact(page, ["publications", "has_more", "next_cursor"]) || !Array.isArray(page.publications) || !page.publications.every(isPublication) || typeof page.has_more !== "boolean" ||
      !(page.next_cursor === null || typeof page.next_cursor === "string" && page.next_cursor.length > 0 && page.next_cursor.length <= 4096) || page.has_more !== (typeof page.next_cursor === "string")) {
    throw new Error("invalid publication page response");
  }
  return page as unknown as PublicPublicationPage;
}

export function parseResourcePublication(value: unknown, expectedResourceID: number): ResourcePublication {
  const response = record(value);
  if (!positive(expectedResourceID) || !response || !exact(response, ["resource_id", "publication", "active_block"]) || response.resource_id !== expectedResourceID) {
    throw new Error("invalid publication management response");
  }
  const publication = record(response.publication);
  if (response.publication !== null && (!publication || !exact(publication, ["id", "public_id", "state", "publisher", "view_count", "download_count", "published_at"]) ||
      !positive(publication.id) || typeof publication.public_id !== "string" || !/^[A-Za-z0-9_-]{43}$/.test(publication.public_id) ||
      publication.state !== "active" && publication.state !== "unpublished" && publication.state !== "hidden" ||
      !strictText(publication.publisher, 191) || !count(publication.view_count) || !count(publication.download_count) || !timestamp(publication.published_at))) {
    throw new Error("invalid publication management response");
  }
  const block = record(response.active_block);
  if (response.active_block !== null && (!block || !exact(block, ["reason", "blocked_at"]) || !strictText(block.reason, 1024) || !timestamp(block.blocked_at))) {
    throw new Error("invalid publication management response");
  }
  if (publication && block) throw new Error("invalid publication management response");
  return response as unknown as ResourcePublication;
}

export function publicationQuery(values: Record<string, string>): string {
  for (const [key, value] of Object.entries(values)) {
    const valid = key === "q" || key === "tag" || key === "publisher" ? strictText(value, key === "publisher" ? 191 : 255) && value.isWellFormed() :
      key === "type" ? ["file", "text", "image"].includes(value) :
      key === "sort" ? ["latest", "views", "downloads"].includes(value) :
      key === "limit" ? /^[1-9][0-9]*$/.test(value) && Number(value) <= 100 :
      key === "cursor" ? /^[A-Za-z0-9_.-]{1,4096}$/.test(value) : false;
    if (!valid) throw new Error("invalid public publication query");
  }
  return new URLSearchParams(values).toString().replaceAll("+", "%20");
}
