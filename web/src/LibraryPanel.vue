<script setup lang="ts">
import { panel } from "./workspace";
import { computed, nextTick, watch, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import {
  parseFolderList, parseFolderResponse, parseResourcePage, parseResourceResponse, parseRootFolderResponse,
  parseTagDeletion, parseTagList, parseTagResponse, resourceQuery, runResourceBatch,
  type ResourceBatchAction, type ResourceBatchResult, type Folder, type Resource, type Tag
} from "./resources";
import { parseResourcePublication, type ResourcePublication } from "./publications";
import ImagePreview from "./ImagePreview.vue";
import FolderPicker from './FolderPicker.vue';
import { folderOptions } from './resources';

interface ResourceDraft { folder_id: number; name: string; title: string; description: string; tag_ids: number[] }

const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const tool = ref<"" | "folder" | "tags" | "filters">("");
const more = ref<number | null>(null);
const mobileTools = ref<HTMLDetailsElement>();
function closeTools() { if (mobileTools.value) mobileTools.value.open = false; }
const publicationDialog = ref<HTMLDialogElement>();
function toggleTool(next: typeof tool.value) {
  tool.value = tool.value === next ? "" : next;
}
function toggleMore(id: number, event: MouseEvent) {
  if (selected.value.length || busy.value || editingResource.value === id) return;
  const row = (event.currentTarget as HTMLElement).closest('li');
  const menu = row?.querySelector<HTMLDialogElement>('.row-options');
  const trigger = row?.querySelector<HTMLButtonElement>('.row-more');
  if (!menu || !trigger) return;
  more.value = id;
  confirmingResource.value = null;
  trigger.focus({ preventScroll: true });
  const anchor = trigger.getBoundingClientRect();
  menu.showModal();
  menu.style.setProperty('--menu-top', `${Math.max(8,Math.min(anchor.bottom + 4,innerHeight - menu.offsetHeight - 8))}px`);
  menu.style.setProperty('--menu-left', `${Math.max(8,anchor.right - menu.offsetWidth)}px`);
}
function closeMore() {
  document.querySelector<HTMLDialogElement>('.row-options[open]')?.close();
  more.value = null;
  confirmingResource.value = null;
}
watch(panel, () => { closeTools(); closeMore(); });
const authenticated = ref(false);
const loading = ref(false);
const resourceLoading = ref(false);
const view = ref<"list" | "card" | "gallery">("list");
const views = ["list", "card", "gallery"] as const;
const busy = ref(false);
const root = ref<Folder | null>(null);
const trail = ref<Folder[]>([]);
const children = ref<Folder[]>([]);
const knownFolders = ref<Folder[]>([]);
const destinations = computed(() => folderOptions(knownFolders.value));
function chooseFolder(path: Folder[]) {
  remember(path);
  return path[path.length - 1].id;
}
const tags = ref<Tag[]>([]);
const resources = ref<Resource[]>([]);
const cursor = ref<string | null>(null);
const hasMore = ref(false);
const query = ref("");
const typeFilter = ref<"" | Resource["type"] | "image">("");
const tagFilter = ref<number | null>(null);
const createdFrom = ref("");
const createdTo = ref("");
const publicationFilter = ref<"" | "public" | "private">("");
const statusKind = ref<"" | "error" | "success" | "uncertain">("");
const statusMessage = ref("");
const newFolderName = ref("");
const folderName = ref("");
const folderParent = ref<number | null>(null);
const newTagName = ref("");
const editingTag = ref<number | null>(null);
const tagName = ref("");
const confirmingTag = ref<number | null>(null);
const editingResource = ref<number | null>(null);
const confirmingResource = ref<number | null>(null);
const blockedResources = ref<number[]>([]);
const blockedTags = ref<number[]>([]);
const blockedFolders = ref<number[]>([]);
const publicationResource = ref<Resource | null>(null);
const publicationState = ref<ResourcePublication | null>(null);
const publicationLoading = ref(false);
const blockedPublications = ref<number[]>([]);
const drafts = reactive(new Map<number, ResourceDraft>());
const selected = ref<number[]>([]);
const batchAction = ref<ResourceBatchAction["action"]>("move");
const batchFolder = ref<number | null>(null);
const batchTags = ref<number[]>([]);
const batchConfirming = ref(false);
const batchResults = ref<ResourceBatchResult[]>([]);
const batchBlocked = ref<number[]>([]);
let epoch = 0;
let requestID = 0;
let folderRequestID = 0;
let publicationRequestID = 0;
let createFolderBlocked = false;
let createTagBlocked = false;
const applied = ref<NonNullable<Parameters<typeof resourceQuery>[0]>>({});
const activeFilters = computed(() => {
  const f = applied.value;
  return [f.query, f.type && text.value[f.type], f.tagID && (tags.value.find(t => t.id === f.tagID)?.name ?? `#${f.tagID}`),
    f.publication && (f.publication === 'public' ? text.value.publicOnly : text.value.privateOnly),
    f.createdFrom && `≥ ${f.createdFrom}`, f.createdTo && `≤ ${f.createdTo}`].filter(Boolean).join(' · ');
});
const imagePage = ref(false);
const resourceError = ref<"" | "invalidFilters" | "failed">("");

const current = computed(() => trail.value.at(-1) ?? root.value);
const batchTargets = computed(() => resources.value.filter((item) => selected.value.includes(item.id)));
const batchReady = computed(() => batchTargets.value.length > 0 && batchTargets.value.length <= 100 &&
  !batchTargets.value.some((item) => blockedResources.value.includes(item.id)) &&
  (batchAction.value === "recycle" || batchAction.value === "move" ? batchAction.value === "recycle" || batchFolder.value !== null : batchTags.value.length > 0 && batchTags.value.length <= 100));
const text = computed(() => locale.value === "en" ? {
  select: "Select", selectLoaded: "Select loaded items", clearSelection: "Clear selection", selected: "{count} selected (maximum 100 per batch)", batch: "Batch operation", move: "Move", add_tags: "Add tags", remove_tags: "Remove tags", runBatch: "Run batch", batchConfirm: "Recycle these {count} resources? Their publications and direct shares will be revoked.", success: "Succeeded", failedItem: "Failed", not_run: "Not executed", uncertainItem: "Result uncertain", batchFinished: "Batch finished. Review each result below.",
  view: "View", list: "List", card: "Cards", gallery: "Image gallery", image: "Images", previewFailed: "Image preview unavailable.", galleryHint: "Gallery uses the image filter. Original-image requests count towards traffic.",
  sequence: "02 / Private library", title: "Folders and resources", description: "Browse folders, edit metadata and tags, or move files to the recycle bin.",
  refresh: "Refresh", root: "Root", folders: "Folders", shareFolder: "Share current folder", resources: "Resources", emptyFolders: "No child folders.", emptyResources: "No matching resources.",
  createFolder: "Create folder", folderName: "Folder name", renameMove: "Rename or move current folder", saveFolder: "Save folder", parent: "Parent folder",
  search: "Search name, title, or description", type: "Type", allTypes: "All types", file: "File", text: "Text", tag: "Tag", allTags: "All tags", from: "Created from (UTC)", to: "Created to (UTC)", publicationFilter: "Publication", allPublications: "Any publication status", publicOnly: "Public", privateOnly: "Private", invalidFilters: "Check the creation dates and publication filter.", apply: "Apply", clear: "Clear",
  loadMore: "Load more", edit: "Edit", save: "Save", cancel: "Cancel", download: "Download", publication: "Publication", shares: "Shares", recycle: "Recycle", confirmRecycle: "Confirm recycle",
  name: "Name", resourceTitle: "Title", resourceDescription: "Description", destination: "Folder", selectedTags: "Tags", size: "Size", updated: "Updated", id: "Resource {id}",
  tagManager: "Tag manager", createTag: "Create tag", rename: "Rename", remove: "Delete", confirmRemove: "Confirm delete", noTags: "No tags.",
  loading: "Loading private library...", saved: "Changes saved.", created: "Created.", recycled: "Resource moved to the recycle bin.", removed: "Tag deleted.",
  failed: "The private-library request could not be completed.", uncertain: "The result could not be confirmed. Do not retry automatically; refresh before another mutation.", rootLocked: "The root folder cannot be renamed or moved.",
  publicationTitle: "Public publication", publicationNone: "This resource is private.", publicationLoading: "Loading publication state...", publish: "Publish", unpublish: "Unpublish", republish: "Republish", rotate: "Rotate public ID", active: "Public", unpublished: "Private / reusable ID", hidden: "Hidden by an administrator", blocked: "Publishing blocked", publisher: "Publisher", publishedAt: "Published", views: "Views", downloads: "Downloads", detailLink: "Public detail", rawLink: "Public file", publicationSaved: "Publication state updated."
} : {
  select: "选择", selectLoaded: "全选已加载项", clearSelection: "清空选择", selected: "已选 {count} 项（每批最多 100 项）", batch: "批量操作", move: "移动", add_tags: "添加标签", remove_tags: "移除标签", runBatch: "执行批量操作", batchConfirm: "确认回收这 {count} 个资源？关联公开发布和直接分享将被撤销。", success: "成功", failedItem: "失败", not_run: "未执行", uncertainItem: "结果不确定", batchFinished: "批量操作结束，请查看逐项结果。",
  view: "视图", list: "列表", card: "卡片", gallery: "图片画廊", image: "图片", previewFailed: "图片预览不可用。", galleryHint: "画廊使用图片筛选；原图请求计入流量。",
  sequence: "02 / 私有资源库", title: "文件夹与资源", description: "浏览文件夹、编辑元数据和标签，或将文件移入回收站。",
  refresh: "刷新", root: "根目录", folders: "文件夹", shareFolder: "分享当前文件夹", resources: "资源", emptyFolders: "当前目录没有子文件夹。", emptyResources: "没有匹配的资源。",
  createFolder: "新建文件夹", folderName: "文件夹名称", renameMove: "重命名或移动当前文件夹", saveFolder: "保存文件夹", parent: "父文件夹",
  search: "搜索名称、标题或描述", type: "类型", allTypes: "全部类型", file: "文件", text: "文本", tag: "标签", allTags: "全部标签", from: "创建日期起（UTC）", to: "创建日期止（UTC）", publicationFilter: "公开状态", allPublications: "全部公开状态", publicOnly: "公开中", privateOnly: "非公开", invalidFilters: "请检查创建日期范围和公开状态。", apply: "应用", clear: "清除",
  loadMore: "加载更多", edit: "编辑", save: "保存", cancel: "取消", download: "下载", publication: "公开发布", shares: "分享", recycle: "回收", confirmRecycle: "确认回收",
  name: "名称", resourceTitle: "标题", resourceDescription: "描述", destination: "文件夹", selectedTags: "标签", size: "大小", updated: "更新时间", id: "资源 {id}",
  tagManager: "标签管理", createTag: "新建标签", rename: "重命名", remove: "删除", confirmRemove: "确认删除", noTags: "暂无标签。",
  loading: "正在读取私有资源库...", saved: "修改已保存。", created: "已创建。", recycled: "资源已移入回收站。", removed: "标签已删除。",
  failed: "无法完成私有资源库请求。", uncertain: "无法确认请求结果，请勿自动重试；再次操作前请先刷新。", rootLocked: "根目录不能重命名或移动。",
  publicationTitle: "公开发布", publicationNone: "该资源当前为私有状态。", publicationLoading: "正在读取发布状态...", publish: "发布", unpublish: "取消公开", republish: "恢复公开", rotate: "轮换公开 ID", active: "公开中", unpublished: "已取消公开 / ID 可恢复", hidden: "已被管理员隐藏", blocked: "已被管理员阻止发布", publisher: "发布者", publishedAt: "发布时间", views: "浏览", downloads: "下载", detailLink: "公开详情", rawLink: "公开文件", publicationSaved: "发布状态已更新。"
});

function format(template: string, values: Record<string, string | number>): string {
  let result = template;
  for (const [key, value] of Object.entries(values)) result = result.replaceAll(`{${key}}`, String(value));
  return result;
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1048576) return `${(bytes / 1024).toFixed(1)} KiB`;
  if (bytes < 1073741824) return `${(bytes / 1048576).toFixed(1)} MiB`;
  return `${(bytes / 1073741824).toFixed(1)} GiB`;
}

function errorStatus(error: unknown): number {
  return error !== null && typeof error === "object" && "status" in error && Number.isInteger(error.status) ? Number(error.status) : 0;
}

function errorCode(error: unknown): string {
  return error !== null && typeof error === "object" && "code" in error && typeof error.code === "string" ? error.code : "";
}

function uncertain(error: unknown): boolean {
  return errorCode(error) !== "resource_mutation_busy" && ([0, 502, 503, 504].includes(errorStatus(error)) || errorCode(error) === "response_contract_mismatch");
}

function setStatus(kind: "" | "error" | "success" | "uncertain", message = "") {
  statusKind.value = kind;
  statusMessage.value = message;
}

function setBusy(value: boolean) {
  busy.value = value;
  window.dispatchEvent(new CustomEvent("gfs:library-busy", { detail: { busy: value } }));
}

function remember(folders: Folder[]) {
  const values = new Map(knownFolders.value.map((folder) => [folder.id, folder]));
  for (const folder of folders) values.set(folder.id, folder);
  knownFolders.value = [...values.values()];
}

function publishContext() {
  if (!current.value) return;
  window.dispatchEvent(new CustomEvent("gfs:library-context", { detail: { folderID: current.value.id, folders: knownFolders.value, tags: tags.value } }));
}

function quickUpload() {
  if (!current.value || loading.value) return;
  publishContext();
  window.dispatchEvent(new CustomEvent('gfs:quick-upload', { detail: current.value.id }));
}

async function loadResources(append = false, nextView = view.value): Promise<boolean> {
  if (!authenticated.value || !current.value || resourceLoading.value) return false;
  const currentEpoch = epoch;
  const currentRequest = ++requestID;
  const filters = append ? { ...applied.value, cursor: cursor.value ?? undefined } : {
    folderID: current.value.id,
    query: query.value || undefined,
    tagID: tagFilter.value ?? undefined,
    type: nextView === "gallery" ? "image" as const : typeFilter.value || undefined,
    createdFrom: createdFrom.value || undefined,
    createdTo: createdTo.value || undefined,
    publication: publicationFilter.value || undefined
  };
  let encoded: string;
  try { encoded = resourceQuery(filters); } catch { resourceError.value = "invalidFilters"; return false; }
  resourceError.value = "";
  resourceLoading.value = true;
  if (!append) {
    view.value = nextView;
    if (nextView === "gallery") { typeFilter.value = "image"; resources.value = []; }
    clearSelection(); cursor.value = null; hasMore.value = false; imagePage.value = false;
  }
  try {
    const page = parseResourcePage(await window.gfsLibraryAPI.listResources(encoded), "active");
    if (!authenticated.value || currentEpoch !== epoch || currentRequest !== requestID) return false;
    if (append) {
      const ids = new Set(resources.value.map((resource) => resource.id));
      if (page.resources.some((resource) => ids.has(resource.id))) throw new Error("duplicate Resource page");
      resources.value = [...resources.value, ...page.resources];
    } else {
      resources.value = page.resources;
      if (publicationResource.value) {
        publicationResource.value = page.resources.find((resource) => resource.id === publicationResource.value?.id) ?? null;
        if (!publicationResource.value) { publicationRequestID++; publicationState.value = null; publicationLoading.value = false; }
      }
    }
    cursor.value = page.next_cursor;
    hasMore.value = page.has_more;
    if (!append) { applied.value = filters; imagePage.value = filters.type === "image"; }
    window.dispatchEvent(new Event("gfs:resources-changed"));
    return true;
  } catch {
    if (currentEpoch === epoch && currentRequest === requestID) resourceError.value = "failed";
    return false;
  } finally {
    if (currentEpoch === epoch && currentRequest === requestID) resourceLoading.value = false;
  }
}

function setView(next: typeof view.value) {
  if (loading.value || resourceLoading.value || busy.value) return;
  if (next === "gallery" && !imagePage.value) return void loadResources(false, next);
  view.value = next;
  if (next === "gallery") typeFilter.value = "image";
}

function clearFilters() {
  if (busy.value || resourceLoading.value || loading.value) return;
  query.value = ""; typeFilter.value = ""; tagFilter.value = null; createdFrom.value = ""; createdTo.value = ""; publicationFilter.value = "";
  if (view.value === "gallery") view.value = "list";
  void loadResources();
}

async function loadFolder(folder: Folder, nextTrail: Folder[]): Promise<boolean> {
  if (!authenticated.value) return false;
  clearSelection();
  const currentEpoch = epoch;
  closeMore();
  const currentRequest = ++folderRequestID;
  requestID++;
  resourceLoading.value = false;
  loading.value = true;
  setStatus("", "");
  try {
    const [nextChildren, nextTags] = await Promise.all([
      window.gfsLibraryAPI.listFolders(folder.id).then((value) => parseFolderList(value, folder.id)),
      window.gfsLibraryAPI.listTags().then(parseTagList)
    ]);
    if (!authenticated.value || currentEpoch !== epoch || currentRequest !== folderRequestID) return false;
    trail.value = nextTrail;
    children.value = nextChildren;
    tags.value = nextTags;
    resources.value = [];
    publicationRequestID++;
    publicationResource.value = null;
    publicationState.value = null;
    publicationLoading.value = false;
    cursor.value = null;
    hasMore.value = false;
    folderName.value = folder.name ?? "";
    folderParent.value = folder.parent_id;
    remember([folder, ...nextTrail, ...nextChildren]);
    publishContext();
    if (!await loadResources(false)) return false;
    createFolderBlocked = false;
    createTagBlocked = false;
    blockedResources.value = [...batchBlocked.value];
    blockedTags.value = [];
    blockedFolders.value = [];
    return true;
  } catch {
    if (currentEpoch === epoch && currentRequest === folderRequestID) setStatus("error", text.value.failed);
    return false;
  } finally {
    if (currentEpoch === epoch && currentRequest === folderRequestID) loading.value = false;
  }
}

async function initialize() {
  const currentEpoch = epoch;
  loading.value = true;
  setStatus("", "");
  try {
    const value = parseRootFolderResponse(await window.gfsLibraryAPI.root());
    if (!authenticated.value || currentEpoch !== epoch) return;
    root.value = value;
    knownFolders.value = [value];
    trail.value = [];
    await loadFolder(value, []);
  } catch {
    if (authenticated.value && currentEpoch === epoch) setStatus("error", text.value.failed);
  } finally {
    if (currentEpoch === epoch) loading.value = false;
  }
}

async function enter(folder: Folder) { await loadFolder(folder, [...trail.value, folder]); }
async function navigate(index: number) {
  const folder = index < 0 ? root.value : trail.value[index];
  if (folder) await loadFolder(folder, index < 0 ? [] : trail.value.slice(0, index + 1));
}

async function createFolder() {
  if (!current.value || busy.value || createFolderBlocked) return;
  const requestEpoch = epoch;
  setBusy(true);
  try {
    const folder = parseFolderResponse(await window.gfsLibraryAPI.createFolder({ name: newFolderName.value, parent_id: current.value.id }));
    if (!authenticated.value || requestEpoch !== epoch) return;
    newFolderName.value = ""; tool.value = "";
    remember([folder]);
    await loadFolder(current.value, [...trail.value]);
    setStatus("success", text.value.created);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (uncertain(error)) { createFolderBlocked = true; setStatus("uncertain", text.value.uncertain); }
    else setStatus("error", text.value.failed);
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

function startFolderEdit() {
  if (!current.value || current.value.parent_id === null) { setStatus("error", text.value.rootLocked); return; }
  folderName.value = current.value.name ?? "";
  folderParent.value = current.value.parent_id;
}

async function saveFolder() {
  if (!current.value || current.value.parent_id === null || folderParent.value === null || busy.value || blockedFolders.value.includes(current.value.id)) return;
  const target = current.value;
  const input = { name: folderName.value, parent_id: folderParent.value };
  const requestEpoch = epoch;
  setBusy(true);
  try {
    parseFolderResponse(await window.gfsLibraryAPI.replaceFolder(target.id, input), target.id);
    if (!authenticated.value || requestEpoch !== epoch) return;
    folderName.value = "";
    await initialize();
    setStatus("success", text.value.saved);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (uncertain(error)) {
      try {
        const currentFolder = parseFolderResponse(await window.gfsLibraryAPI.getFolder(target.id), target.id);
        if (currentFolder.name === input.name && currentFolder.parent_id === input.parent_id) { await initialize(); setStatus("success", text.value.saved); return; }
      } catch { /* Leave the mutation blocked when reconciliation is unavailable. */ }
      blockedFolders.value = [...new Set([...blockedFolders.value, target.id])];
      setStatus("uncertain", text.value.uncertain);
    } else setStatus("error", text.value.failed);
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

async function createTag() {
  if (busy.value || createTagBlocked) return;
  const requestEpoch = epoch;
  setBusy(true);
  try {
    const created = parseTagResponse(await window.gfsLibraryAPI.createTag({ name: newTagName.value }));
    if (!authenticated.value || requestEpoch !== epoch) return;
    newTagName.value = "";
    tags.value = [...tags.value, created];
    publishContext();
    setStatus("success", text.value.created);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (uncertain(error)) { createTagBlocked = true; setStatus("uncertain", text.value.uncertain); }
    else setStatus("error", text.value.failed);
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

function startTagEdit(tag: Tag) { editingTag.value = tag.id; tagName.value = tag.name; confirmingTag.value = null; }

async function saveTag(tag: Tag) {
  if (busy.value || blockedTags.value.includes(tag.id)) return;
  const wanted = tagName.value;
  const requestEpoch = epoch;
  setBusy(true);
  try {
    const updated = parseTagResponse(await window.gfsLibraryAPI.replaceTag(tag.id, { name: wanted }), tag.id);
    if (!authenticated.value || requestEpoch !== epoch) return;
    editingTag.value = null;
    tags.value = tags.value.map((item) => item.id === tag.id ? updated : item);
    publishContext();
    await loadResources(false);
    setStatus("success", text.value.saved);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (uncertain(error)) {
      try {
        const currentTag = parseTagResponse(await window.gfsLibraryAPI.getTag(tag.id), tag.id);
        if (currentTag.name === wanted) { editingTag.value = null; tags.value = parseTagList(await window.gfsLibraryAPI.listTags()); publishContext(); setStatus("success", text.value.saved); return; }
      } catch { /* Block below. */ }
      blockedTags.value = [...new Set([...blockedTags.value, tag.id])];
      setStatus("uncertain", text.value.uncertain);
    } else setStatus("error", text.value.failed);
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

async function removeTag(tag: Tag) {
  if (confirmingTag.value !== tag.id) { confirmingTag.value = tag.id; return; }
  confirmingTag.value = null;
  const requestEpoch = epoch;
  blockedTags.value = [...new Set([...blockedTags.value, tag.id])];
  setBusy(true);
  const applyDeletion = () => {
    blockedTags.value = blockedTags.value.filter((id) => id !== tag.id);
    for (const draft of drafts.values()) draft.tag_ids = draft.tag_ids.filter((id) => id !== tag.id);
    if (tagFilter.value === tag.id) tagFilter.value = null;
    tags.value = tags.value.filter((item) => item.id !== tag.id);
    publishContext();
  };
  try {
    parseTagDeletion(await window.gfsLibraryAPI.deleteTag(tag.id), tag.id);
    if (!authenticated.value || requestEpoch !== epoch) return;
    applyDeletion();
    await loadResources(false);
    setStatus("success", text.value.removed);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (errorStatus(error) === 404 || errorCode(error) === "not_found") {
      applyDeletion();
      await loadResources(false);
      setStatus("success", text.value.removed);
      return;
    }
    if (uncertain(error)) {
      try { await window.gfsLibraryAPI.getTag(tag.id); }
      catch (readError) {
        if (errorStatus(readError) === 404 || errorCode(readError) === "not_found") { applyDeletion(); await loadResources(false); setStatus("success", text.value.removed); return; }
      }
      setStatus("uncertain", text.value.uncertain);
    } else {
      blockedTags.value = blockedTags.value.filter((id) => id !== tag.id);
      setStatus("error", text.value.failed);
    }
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

function editResource(resource: Resource) {
  closeMore();
  editingResource.value = resource.id;
  void nextTick(() => document.querySelector<HTMLInputElement>('.resource-editor input')?.focus());
  confirmingResource.value = null;
  drafts.set(resource.id, { folder_id: resource.folder_id, name: resource.name, title: resource.title, description: resource.description, tag_ids: [...resource.tag_ids] });
}

function downloadURL(resourceID: number): string { return window.gfsLibraryAPI.downloadURL(resourceID); }
function openShares(resource: Resource) { window.gfsLibraryAPI.openShares(resource); }
function openFolderShares() { if (current.value) window.gfsLibraryAPI.openFolderShares(current.value); }

async function openPublication(resource: Resource) {
  if (busy.value) return;
  closeMore();
  const requestEpoch = epoch;
  const currentRequest = ++publicationRequestID;
  publicationResource.value = resource;
  void nextTick(() => publicationDialog.value?.showModal());
  publicationState.value = null;
  publicationLoading.value = true;
  try {
    const next = parseResourcePublication(await window.gfsLibraryAPI.getPublication(resource.id), resource.id);
    if (!authenticated.value || requestEpoch !== epoch || currentRequest !== publicationRequestID || publicationResource.value?.id !== resource.id) return;
    publicationState.value = next;
    blockedPublications.value = blockedPublications.value.filter((id) => id !== resource.id);
  } catch {
    if (authenticated.value && requestEpoch === epoch && currentRequest === publicationRequestID && publicationResource.value?.id === resource.id) setStatus("error", text.value.failed);
  } finally {
    if (requestEpoch === epoch && currentRequest === publicationRequestID && publicationResource.value?.id === resource.id) publicationLoading.value = false;
  }
}

function publicationApplied(action: "publish" | "unpublish" | "republish" | "rotate", before: ResourcePublication, after: ResourcePublication): boolean {
  const previous = before.publication;
  const current = after.publication;
  if (action === "publish") return previous === null && before.active_block === null && current?.state === "active" && current.view_count === 0 && current.download_count === 0 && after.active_block === null;
  if (!previous || !current || current.id !== previous.id) return false;
  const unchanged = current.public_id === previous.public_id && current.publisher === previous.publisher && current.view_count >= previous.view_count &&
    current.download_count >= previous.download_count && current.published_at === previous.published_at;
  if (action === "unpublish") return previous.state === "active" && current.state === "unpublished" && unchanged;
  if (action === "republish") return previous.state === "unpublished" && current.state === "active" && unchanged;
  return (previous.state === "active" || previous.state === "unpublished") && current.public_id !== previous.public_id && current.state === previous.state &&
    current.publisher === previous.publisher && current.view_count >= previous.view_count && current.download_count >= previous.download_count && current.published_at === previous.published_at;
}

function publicationStateLabel(state: "active" | "unpublished" | "hidden"): string {
  return state === "active" ? text.value.active : state === "unpublished" ? text.value.unpublished : text.value.hidden;
}

function publicationRawPath(): string {
  const publication = publicationState.value?.publication;
  if (!publication || !publicationResource.value) return "";
  const name = publicationResource.value.name;
  return `/u/${publication.public_id}/${name === "." || name === ".." ? "file" : encodeURIComponent(name)}`;
}

function removeFromPage(id: number) {
  resources.value = resources.value.filter(item => item.id !== id);
  if (selected.value.includes(id)) {
    selected.value = selected.value.filter(value => value !== id);
    batchConfirming.value = false;
  }
  if (confirmingResource.value === id) confirmingResource.value = null;
  if (publicationResource.value?.id === id) {
    publicationRequestID++;
    publicationResource.value = null;
    publicationState.value = null;
    publicationLoading.value = false;
  }
}

function applyPublication(next: ResourcePublication) {
  const status = next.publication?.state === "active" ? "public" : "private";
  if (applied.value.publication && applied.value.publication !== status) removeFromPage(next.resource_id);
  else publicationState.value = next;
}

async function mutatePublication(action: "publish" | "unpublish" | "republish" | "rotate") {
  const resource = publicationResource.value;
  const before = publicationState.value;
  if (!resource || !before || busy.value || blockedPublications.value.includes(resource.id)) return;
  const requestEpoch = epoch;
  const publicationID = before.publication?.id;
  setBusy(true);
  try {
    const raw = action === "publish" ? await window.gfsLibraryAPI.publish(resource.id) :
      action === "unpublish" && publicationID ? await window.gfsLibraryAPI.unpublish(publicationID) :
      action === "republish" && publicationID ? await window.gfsLibraryAPI.republish(publicationID) :
      action === "rotate" && publicationID ? await window.gfsLibraryAPI.rotatePublication(publicationID) : null;
    if (raw === null) throw new Error("invalid Publication action");
    let next: ResourcePublication;
    try { next = parseResourcePublication(raw, resource.id); }
    catch { throw { status: 200, code: "response_contract_mismatch" }; }
    if (!publicationApplied(action, before, next)) throw { status: 200, code: "response_contract_mismatch" };
    if (!authenticated.value || requestEpoch !== epoch || publicationResource.value?.id !== resource.id) return;
    applyPublication(next);
    setStatus("success", text.value.publicationSaved);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch || publicationResource.value?.id !== resource.id) return;
    if (uncertain(error) || errorStatus(error) === 500) {
      try {
        const next = parseResourcePublication(await window.gfsLibraryAPI.getPublication(resource.id), resource.id);
        if (!authenticated.value || requestEpoch !== epoch || publicationResource.value?.id !== resource.id) return;
        applyPublication(next);
        if (publicationApplied(action, before, next)) { setStatus("success", text.value.publicationSaved); return; }
      } catch { /* Block below. */ }
      if (!authenticated.value || requestEpoch !== epoch) return;
      blockedPublications.value = [...new Set([...blockedPublications.value, resource.id])];
      setStatus("uncertain", text.value.uncertain);
    } else {
      if (errorStatus(error) === 409) {
        try {
          const next = parseResourcePublication(await window.gfsLibraryAPI.getPublication(resource.id), resource.id);
          if (authenticated.value && requestEpoch === epoch && publicationResource.value?.id === resource.id) applyPublication(next);
        } catch { /* Keep the last confirmed state. */ }
        if (!authenticated.value || requestEpoch !== epoch) return;
      }
      setStatus("error", text.value.failed);
    }
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

async function saveResource(resource: Resource) {
  const draft = drafts.get(resource.id);
  if (!draft || busy.value || blockedResources.value.includes(resource.id)) return;
  const input = { ...draft, tag_ids: [...draft.tag_ids].sort((a, b) => a - b) };
  const requestEpoch = epoch;
  setBusy(true);
  try {
    parseResourceResponse(await window.gfsLibraryAPI.replaceResource(resource.id, input), resource.id, "active");
    if (!authenticated.value || requestEpoch !== epoch) return;
    editingResource.value = null;
    drafts.delete(resource.id);
    await loadResources(false);
    setStatus("success", text.value.saved);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (uncertain(error)) {
      try {
        const value = parseResourceResponse(await window.gfsLibraryAPI.getResource(resource.id), resource.id, "active");
        if (value.folder_id === input.folder_id && value.name === input.name && value.title === input.title && value.description === input.description && value.tag_ids.join() === input.tag_ids.join()) {
          editingResource.value = null; drafts.delete(resource.id); await loadResources(false); setStatus("success", text.value.saved); return;
        }
      } catch { /* Block below. */ }
      blockedResources.value = [...new Set([...blockedResources.value, resource.id])];
      setStatus("uncertain", text.value.uncertain);
    } else setStatus("error", text.value.failed);
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

async function recycle(resource: Resource) {
  if (busy.value || blockedResources.value.includes(resource.id)) return;
  if (confirmingResource.value !== resource.id) { confirmingResource.value = resource.id; editingResource.value = null; return; }
  closeMore();
  const requestEpoch = epoch;
  const applyRecycle = () => {
    removeFromPage(resource.id);
    window.dispatchEvent(new Event("gfs:recycle-changed"));
  };
  setBusy(true);
  try {
    await window.gfsLibraryAPI.recycle(resource.id);
    if (!authenticated.value || requestEpoch !== epoch) return;
    applyRecycle();
    window.dispatchEvent(new Event("gfs:resources-changed"));
    setStatus("success", text.value.recycled);
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (uncertain(error) || errorStatus(error) === 409) {
      try {
        const currentResource = parseResourceResponse(await window.gfsLibraryAPI.getResource(resource.id), resource.id);
        if (!authenticated.value || requestEpoch !== epoch) return;
        if (currentResource.state === "recycled") { applyRecycle(); setStatus("success", text.value.recycled); return; }
        blockedResources.value = blockedResources.value.filter((id) => id !== resource.id);
      } catch (readError) {
        if (!authenticated.value || requestEpoch !== epoch) return;
        if (errorStatus(readError) === 404 || errorCode(readError) === "not_found") { applyRecycle(); setStatus("success", text.value.recycled); return; }
        blockedResources.value = [...new Set([...blockedResources.value, resource.id])];
      }
      setStatus("uncertain", text.value.uncertain);
    } else setStatus("error", text.value.failed);
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

function clearSelection() { selected.value = []; batchConfirming.value = false; }
function toggleSelection(id: number, checked: boolean) {
  if (busy.value) return;
  more.value = null;
  confirmingResource.value = null;
  selected.value = checked ? [...new Set([...selected.value, id])] : selected.value.filter((value) => value !== id);
  batchConfirming.value = false;
}

async function runBatch() {
  if (!authenticated.value || busy.value || loading.value || resourceLoading.value || !batchReady.value) return;
  if (batchAction.value === "recycle" && !batchConfirming.value) { batchConfirming.value = true; return; }
  const targets = [...batchTargets.value];
  const input: ResourceBatchAction = batchAction.value === "recycle" ? { action: "recycle" } : batchAction.value === "move" ?
    { action: "move", folder_id: batchFolder.value! } : { action: batchAction.value, tag_ids: [...batchTags.value].sort((a, b) => a - b) };
  const requestEpoch = epoch;
  batchConfirming.value = false;
  editingResource.value = null;
  drafts.clear();
  setBusy(true);
  batchResults.value = targets.map(({ id, name }) => ({ id, name, state: "not_run", code: "" }));
  try {
    await runResourceBatch(targets, input, window.gfsLibraryAPI, () => authenticated.value && requestEpoch === epoch, (results) => { batchResults.value = results; });
    if (!authenticated.value || requestEpoch !== epoch) return;
    for (const result of batchResults.value) {
      if (result.state === "uncertain") {
        batchBlocked.value = [...new Set([...batchBlocked.value, result.id])];
        blockedResources.value = [...new Set([...blockedResources.value, result.id])];
      }
      if (result.state !== "success") continue;
      selected.value = selected.value.filter((id) => id !== result.id);
      if (input.action === "recycle" || result.resource && result.resource.folder_id !== current.value?.id ||
          result.resource && applied.value.tagID !== undefined && !result.resource.tag_ids.includes(applied.value.tagID)) {
        resources.value = resources.value.filter((item) => item.id !== result.id);
      } else if (result.resource) resources.value = resources.value.map((item) => item.id === result.id ? result.resource! : item);
      if (publicationResource.value?.id === result.id) { publicationRequestID++; publicationResource.value = null; publicationState.value = null; publicationLoading.value = false; }
    }
    window.dispatchEvent(new Event("gfs:resources-changed"));
    if (input.action === "recycle") window.dispatchEvent(new Event("gfs:recycle-changed"));
    setStatus(batchResults.value.some((item) => item.state === "uncertain") ? "uncertain" : batchResults.value.some((item) => item.state !== "success") ? "error" : "success", text.value.batchFinished);
  } finally { if (requestEpoch === epoch) setBusy(false); }
}

function clear() {
  tool.value = ""; more.value = null;
  newFolderName.value = ""; newTagName.value = ""; tagName.value = "";
  editingTag.value = null; confirmingTag.value = null;
  publicationDialog.value?.close();
  epoch++;
  requestID++;
  folderRequestID++;
  publicationRequestID++;
  loading.value = false;
  resourceLoading.value = false;
  imagePage.value = false;
  resourceError.value = "";
  applied.value = {};
  view.value = "list";
  typeFilter.value = "";
  query.value = "";
  tagFilter.value = null;
  createdFrom.value = ""; createdTo.value = ""; publicationFilter.value = "";
  setBusy(false);
  root.value = null;
  trail.value = [];
  children.value = [];
  knownFolders.value = [];
  tags.value = [];
  resources.value = [];
  cursor.value = null;
  hasMore.value = false;
  editingResource.value = null;
  confirmingResource.value = null;
  blockedResources.value = [];
  clearSelection();
  batchResults.value = [];
  batchBlocked.value = [];
  batchAction.value = "move";
  batchFolder.value = null;
  batchTags.value = [];
  blockedTags.value = [];
  blockedFolders.value = [];
  publicationResource.value = null;
  publicationState.value = null;
  publicationLoading.value = false;
  blockedPublications.value = [];
  drafts.clear();
  createFolderBlocked = false;
  createTagBlocked = false;
  setStatus("", "");
}

function onSession(event: Event) {
  authenticated.value = Boolean((event as CustomEvent<{ authenticated?: boolean }>).detail?.authenticated);
  clear();
  if (authenticated.value) void initialize();
}
function onLocale(event: Event) { locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN"; }
function onRefresh(event: Event) {
  const detail = (event as CustomEvent<{ resolve?: () => void; reject?: () => void }>).detail;
  if (!authenticated.value || busy.value || !current.value) { detail?.reject?.(); return; }
  void loadFolder(current.value, [...trail.value]).then((ok) => ok ? detail?.resolve?.() : detail?.reject?.());
}
function onRestored(event: Event) {
  const detail = (event as CustomEvent<{ resource?: Resource }>).detail?.resource;
  if (detail && current.value?.id === detail.folder_id) void loadResources(false);
}

onMounted(() => {
  window.addEventListener("gfs:session", onSession);
  window.addEventListener("gfs:locale", onLocale);
  window.addEventListener("gfs:library-refresh", onRefresh);
  window.addEventListener("gfs:library-resource-restored", onRestored);
  if (document.getElementById("app-view")?.hidden === false) { authenticated.value = true; void initialize(); }
});
onBeforeUnmount(() => {
  clear();
  window.removeEventListener("gfs:session", onSession);
  window.removeEventListener("gfs:locale", onLocale);
  window.removeEventListener("gfs:library-refresh", onRefresh);
  window.removeEventListener("gfs:library-resource-restored", onRestored);
});
</script>

<template>
  <section class="library-panel" aria-labelledby="library-title">
    <header class="library-heading">
      <h1 id="library-title">{{ locale === 'en' ? 'My files' : '我的文件' }}</h1>
      <button class="button button-primary library-upload" :disabled="!current || loading" @click="quickUpload">↑ {{ locale === 'en' ? 'Upload' : '上传' }}</button>
      <button class="button button-secondary folder-toggle" :aria-expanded="tool === 'folder'" @click="toggleTool('folder')">＋ {{ text.folders }}</button>
      <button class="button button-quiet filter-toggle" :aria-expanded="tool === 'filters'" @click="toggleTool('filters')">{{ locale === 'en' ? 'Filters' : '筛选' }}{{ typeFilter || tagFilter || publicationFilter || createdFrom || createdTo ? ' •' : '' }}</button>
      <button class="button button-quiet tag-toggle" :aria-expanded="tool === 'tags'" @click="toggleTool('tags')">{{ text.tagManager }}</button>
      <button id="refresh-button" class="button button-quiet" type="button" :disabled="loading || busy || !current" @click="current && loadFolder(current, [...trail])">{{ text.refresh }}</button>
      <details ref="mobileTools" class="mobile-tools" @keydown.esc="closeTools(); mobileTools?.querySelector('summary')?.focus()" @focusout="!mobileTools?.contains($event.relatedTarget as Node) && closeTools()">
        <summary :aria-label="locale === 'en' ? 'More file tools' : '更多文件工具'">•••</summary>
        <div @click="closeTools">
          <button v-for="choice in views" :key="choice" class="button button-quiet" :aria-pressed="view === choice" :disabled="loading || resourceLoading || busy" @click="setView(choice)">{{ text[choice] }}</button>
          <button class="button button-quiet" @click="toggleTool('tags')">{{ text.tagManager }}</button>
          <button class="button button-quiet" :disabled="loading || busy || !current" @click="current && loadFolder(current, [...trail])">{{ text.refresh }}</button>
          <button class="button button-quiet" :disabled="busy || loading || resourceLoading || !resources.length" @click="selected = resources.map(item => item.id); batchConfirming = false">{{ text.selectLoaded }}</button>
        </div>
      </details>
    </header>
    <p v-if="statusMessage" class="status-line" :class="{ error: statusKind === 'error' || statusKind === 'uncertain' }" :role="statusKind === 'error' ? 'alert' : 'status'">{{ statusMessage }}</p>
    <p v-if="loading && !current" class="status-line" role="status">{{ text.loading }}</p>
    <template v-else-if="current">
      <div class="library-current"><nav class="library-trail" :aria-label="text.folders"><button type="button" :disabled="busy" @click="navigate(-1)">{{ text.root }}</button><button v-for="(folder, index) in trail" :key="folder.id" type="button" :disabled="busy" @click="navigate(index)">{{ folder.name }}</button></nav><button class="button button-secondary" type="button" :disabled="busy" @click="openFolderShares">{{ text.shareFolder }}</button></div>

      <div class="library-folders" :hidden="tool !== 'folder'">
        <form class="compact-form" @submit.prevent="createFolder"><strong>{{ text.createFolder }}</strong><label><span>{{ text.folderName }}</span><input v-model="newFolderName" required maxlength="255"></label><button class="button button-secondary" type="submit" :disabled="busy || createFolderBlocked">{{ text.createFolder }}</button></form>
        <form v-if="current.parent_id !== null" class="compact-form folder-edit-form" @submit.prevent="saveFolder">
          <strong>{{ text.renameMove }}</strong><label><span>{{ text.folderName }}</span><input v-model="folderName" required maxlength="255"></label>
          <label><span>{{ text.parent }}</span><select v-model.number="folderParent" required><option v-for="folder in folderOptions(knownFolders,current.id)" :key="folder.id" :value="folder.id">{{ folder.path }}</option></select></label>
          <FolderPicker v-if="root && !busy" :root="root" :locale="locale" :exclude="current.id" @choose="folderParent = chooseFolder($event)" />
          <button class="button button-secondary" type="submit" :disabled="busy || folderParent === null || blockedFolders.includes(current.id)">{{ text.saveFolder }}</button>
        </form>
      </div>

      <form id="library-search" class="library-filters" :hidden="tool !== 'filters'" @submit.prevent="!busy && !loading && !resourceLoading && loadResources(false)">
        <Teleport to="#search-slot">
          <div v-if="panel === 'library'" class="library-searchbox">
            <input form="library-search" v-model="query" type="search" :placeholder="locale === 'en' ? 'Search files in this folder' : '搜索当前目录中的文件'" :aria-label="text.search" maxlength="255">
            <button form="library-search" type="submit" :aria-label="text.apply" :disabled="loading || resourceLoading || busy"><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10" cy="10" r="7"/><path d="m15 15 6 6"/></svg></button>
          </div>
        </Teleport>
        <label><span>{{ text.type }}</span><select v-model="typeFilter" :disabled="view === 'gallery' || resourceLoading"><option value="">{{ text.allTypes }}</option><option value="image">{{ text.image }}</option><option value="file">{{ text.file }}</option><option value="text">{{ text.text }}</option></select></label>
        <label><span>{{ text.tag }}</span><select v-model="tagFilter"><option :value="null">{{ text.allTags }}</option><option v-for="tag in tags" :key="tag.id" :value="tag.id">{{ tag.name }}</option></select></label>
        <label><span>{{ text.from }}</span><input v-model="createdFrom" type="date" min="1970-01-01" max="9998-12-31"></label>
        <label><span>{{ text.to }}</span><input v-model="createdTo" type="date" min="1970-01-01" max="9998-12-31"></label>
        <label><span>{{ text.publicationFilter }}</span><select v-model="publicationFilter"><option value="">{{ text.allPublications }}</option><option value="public">{{ text.publicOnly }}</option><option value="private">{{ text.privateOnly }}</option></select></label>
        <div><button class="button button-secondary" type="submit" :disabled="loading || resourceLoading || busy">{{ text.apply }}</button><button class="button button-quiet" type="button" :disabled="loading || resourceLoading || busy" @click="clearFilters">{{ text.clear }}</button></div>
      </form>

      <section :hidden="tool !== 'tags'" class="tag-manager" aria-labelledby="tag-manager-title"><h3 id="tag-manager-title">{{ text.tagManager }}</h3><form @submit.prevent="createTag"><input v-model="newTagName" required maxlength="255" :aria-label="text.tag"><button class="button button-secondary" type="submit" :disabled="busy || createTagBlocked">{{ text.createTag }}</button></form><p v-if="!tags.length" class="library-empty">{{ text.noTags }}</p><ul><li v-for="tag in tags" :key="tag.id"><template v-if="editingTag === tag.id"><input v-model="tagName" maxlength="255" :aria-label="`${text.rename}: ${tag.name}`"><button class="button button-secondary" type="button" :disabled="busy" @click="saveTag(tag)">{{ text.save }}</button><button class="button button-quiet" type="button" @click="editingTag = null">{{ text.cancel }}</button></template><template v-else><span>{{ tag.name }}</span><button class="button button-quiet" type="button" :disabled="busy || blockedTags.includes(tag.id)" @click="startTagEdit(tag)">{{ text.rename }}</button><button class="button button-danger" type="button" :disabled="busy || blockedTags.includes(tag.id)" @click="removeTag(tag)">{{ confirmingTag === tag.id ? text.confirmRemove : text.remove }}</button></template></li></ul></section>

      <section class="library-resources" aria-labelledby="resource-list-title">
        <h3 class="sr-only" id="resource-list-title">{{ text.resources }}</h3>
        <div v-if="activeFilters" class="active-filters">{{ locale === 'en' ? 'Applied' : '已应用' }} · {{ activeFilters }} <button class="button button-quiet" type="button" :disabled="loading || resourceLoading || busy" @click="clearFilters">{{ text.clear }}</button></div>
        <div class="library-tools" :class="{ selecting: selected.length }">
        <div class="resource-views" role="group" :aria-label="text.view"><button v-for="choice in views" :key="choice" class="button button-quiet" type="button" :aria-pressed="view === choice" :disabled="loading || resourceLoading || busy" @click="setView(choice)">{{ text[choice] }}</button></div>
        <div class="resource-selection" :hidden="!resources.length"><button class="button button-quiet" type="button" :disabled="busy || resourceLoading || loading" @click="selected = resources.map((item) => item.id); batchConfirming = false">{{ text.selectLoaded }}</button><button class="button button-quiet" type="button" :disabled="busy" @click="clearSelection" :hidden="!selected.length">{{ text.clearSelection }}</button><span :hidden="!selected.length" role="status">{{ format(text.selected, { count: selected.length }) }}</span></div>
        </div>
        <p v-if="view === 'gallery'" class="library-empty">{{ text.galleryHint }}</p>
        <form v-if="selected.length" class="resource-batch" @submit.prevent="runBatch">
          <label><span>{{ text.batch }}</span><select v-model="batchAction" :disabled="busy" @change="batchConfirming = false"><option v-for="action in (['move', 'add_tags', 'remove_tags', 'recycle'] as const)" :key="action" :value="action">{{ text[action] }}</option></select></label>
          <label v-if="batchAction === 'move'"><span>{{ text.destination }}</span><select v-model="batchFolder" :disabled="busy" required><option :value="null">—</option><option v-for="folder in destinations" :key="folder.id" :value="folder.id">{{ folder.path }}</option></select></label>
          <FolderPicker v-if="batchAction === 'move' && root && !busy" :root="root" :locale="locale" @choose="batchFolder = chooseFolder($event)" />
          <fieldset v-if="batchAction === 'add_tags' || batchAction === 'remove_tags'"><legend>{{ text.selectedTags }}</legend><label v-for="tag in tags" :key="tag.id"><input v-model="batchTags" type="checkbox" :value="tag.id" :disabled="busy"> {{ tag.name }}</label></fieldset>
          <div v-if="batchConfirming" class="batch-confirmation" role="alert"><p>{{ format(text.batchConfirm, { count: batchTargets.length }) }}</p><ul><li v-for="resource in batchTargets" :key="resource.id">{{ resource.name }} (#{{ resource.id }})</li></ul></div>
          <button class="button" :class="batchAction === 'recycle' ? 'button-danger' : 'button-secondary'" type="submit" :disabled="busy || loading || resourceLoading || !batchReady">{{ batchConfirming ? text.confirmRecycle : text.runBatch }}</button><button v-if="batchConfirming" class="button button-quiet" type="button" @click="batchConfirming = false">{{ text.cancel }}</button>
        </form>
        <ul v-if="batchResults.length" class="batch-results" aria-live="polite"><li v-for="result in batchResults" :key="result.id" :data-state="result.state">{{ result.name }} (#{{ result.id }}): {{ result.state === 'failed' ? text.failedItem : result.state === 'uncertain' ? text.uncertainItem : text[result.state] }} <code v-if="result.code">{{ result.code }}</code></li></ul>
        <div v-if="view === 'list'" class="file-columns" aria-hidden="true"><span></span><span>{{ text.name }}</span><span>{{ locale === 'en' ? 'Size' : '大小' }}</span><span>{{ locale === 'en' ? 'Modified' : '修改时间' }}</span><span>{{ locale === 'en' ? 'Actions' : '操作' }}</span></div>
        <div class="folder-grid" :class="{ 'folder-rows': view === 'list' }"><button v-for="folder in children" :key="folder.id" type="button" :disabled="busy" @click="enter(folder)"><span aria-hidden="true">/</span><strong>{{ folder.name }}</strong></button></div>
        <p v-if="resourceLoading" class="status-line" role="status">{{ text.loading }}</p>
        <p v-else-if="resourceError" class="status-line error" role="alert">{{ text[resourceError] }}</p>
        <p v-else-if="!resources.length" class="library-empty">{{ text.emptyResources }}</p>
        <ul v-if="resources.length" id="resource-list" class="library-list" :class="`library-${view}`" aria-live="polite">
          <li v-for="resource in resources" :key="resource.id" @contextmenu="if (editingResource !== resource.id && !selected.length) { $event.preventDefault(); toggleMore(resource.id,$event) }">
            <label class="resource-checkbox"><input type="checkbox" :checked="selected.includes(resource.id)" :disabled="busy || loading || resourceLoading" @change="toggleSelection(resource.id, ($event.target as HTMLInputElement).checked)"><span class="sr-only">{{ text.select }} {{ resource.name }} #{{ resource.id }}</span></label>
            <template v-if="editingResource === resource.id && drafts.get(resource.id)">
              <form class="resource-editor" @submit.prevent="saveResource(resource)">
                <label><span>{{ text.name }}</span><input v-model="drafts.get(resource.id)!.name" required maxlength="1024"></label>
                <label><span>{{ text.resourceTitle }}</span><input v-model="drafts.get(resource.id)!.title" maxlength="255"></label>
                <label class="wide"><span>{{ text.resourceDescription }}</span><textarea v-model="drafts.get(resource.id)!.description" maxlength="4096" rows="3"></textarea></label>
                <label><span>{{ text.destination }}</span><select v-model.number="drafts.get(resource.id)!.folder_id" required><option v-for="folder in destinations" :key="folder.id" :value="folder.id">{{ folder.path }}</option></select></label>
                <FolderPicker v-if="root && !busy" :root="root" :locale="locale" @choose="drafts.get(resource.id)!.folder_id = chooseFolder($event)" />
                <fieldset class="wide"><legend>{{ text.selectedTags }}</legend><label v-for="tag in tags" :key="tag.id"><input v-model="drafts.get(resource.id)!.tag_ids" type="checkbox" :value="tag.id"> {{ tag.name }}</label></fieldset>
                <div class="wide resource-actions"><button class="button button-secondary" type="submit" :disabled="busy">{{ text.save }}</button><button class="button button-quiet" type="button" @click="editingResource = null; drafts.delete(resource.id)">{{ text.cancel }}</button></div>
              </form>
            </template>
            <template v-else>
              <ImagePreview v-if="view === 'gallery' && imagePage" :key="`${epoch}-${resource.id}`" :src="`/api/v1/resources/${resource.id}/preview`" :name="resource.name" :unavailable="text.previewFailed" />
              <div class="resource-identity">
                <span class="file-symbol" :data-kind="imagePage ? 'image' : resource.type" aria-hidden="true">{{ imagePage ? 'IMG' : resource.type === 'text' ? 'TXT' : resource.name.match(/\.([a-z0-9]{1,4})$/i)?.[1].toUpperCase() || 'FILE' }}</span>
                <strong>{{ resource.name }}</strong><span v-if="resource.title && resource.title !== resource.name">{{ resource.title }}</span>
              </div>
              <div class="resource-facts"><span>{{ formatBytes(resource.size_bytes) }}</span><span>{{ new Date(resource.updated_at).toLocaleString(locale) }}</span><span>{{ resource.tag_ids.map((id) => tags.find((tag) => tag.id === id)?.name).filter(Boolean).join(', ') }}</span></div>
              <div class="resource-actions"><a class="button button-secondary" :href="downloadURL(resource.id)" :download="resource.name">{{ text.download }}</a><button class="button button-secondary" type="button" @click="openShares(resource)">{{ text.shares }}</button><button class="button row-more" :aria-label="`${locale === 'en' ? 'More' : '更多操作'}: ${resource.name}`" aria-haspopup="dialog" :aria-expanded="more === resource.id" @click="toggleMore(resource.id,$event)">•••</button></div>
              <dialog class="row-options" :aria-label="resource.name" @click.self="closeMore" @cancel.prevent="closeMore">
                <strong>{{ resource.name }}</strong>
                <small>{{ format(text.id, { id: resource.id }) }}</small>
                <button class="button button-secondary publish-entry" :disabled="busy" @click="openPublication(resource)">{{ text.publicationTitle }}</button>
                <button class="button button-quiet" type="button" :disabled="busy || blockedResources.includes(resource.id)" @click="editResource(resource)">{{ text.edit }}</button>
                <p v-if="confirmingResource === resource.id" role="alert">{{ locale === 'en' ? 'Recycling revokes the publication and direct shares.' : '回收将撤销公开发布和该文件的直接分享。' }}</p>
                <button class="button button-danger" type="button" :disabled="busy || blockedResources.includes(resource.id)" @click="recycle(resource)">{{ confirmingResource === resource.id ? text.confirmRecycle : text.recycle }}</button>
                <button class="button button-quiet" type="button" @click="closeMore">{{ text.cancel }}</button>
              </dialog>
            </template>
          </li>
        </ul>
        <button v-if="hasMore" id="load-more-button" class="button button-secondary library-more" type="button" :disabled="loading || resourceLoading || busy" @click="loadResources(true)">{{ text.loadMore }}</button>
      </section>
      <dialog v-if="publicationResource" ref="publicationDialog" class="publication-manager" aria-labelledby="publication-manager-title" @cancel="busy && $event.preventDefault()" @close="publicationResource = null">
        <header><h3 id="publication-manager-title">{{ text.publicationTitle }} · {{ publicationResource.name }}</h3>
          <button class="button button-quiet" :disabled="busy" @click="publicationDialog?.close()">{{ locale === 'en' ? 'Close' : '关闭' }}</button></header>
        <p v-if="statusKind === 'error' || statusKind === 'uncertain'" role="alert">{{ statusMessage }}</p>
        <p v-if="publicationLoading" class="status-line" role="status">{{ text.publicationLoading }}</p>
        <template v-else-if="publicationResource && publicationState">
          <div v-if="publicationState.active_block" class="publication-block" role="status"><strong>{{ text.blocked }}</strong><p>{{ publicationState.active_block.reason }}</p><time :datetime="publicationState.active_block.blocked_at">{{ new Date(publicationState.active_block.blocked_at).toLocaleString(locale) }}</time></div>
          <div v-else-if="publicationState.publication" class="publication-state">
            <div><strong>{{ publicationStateLabel(publicationState.publication.state) }}</strong><code>{{ publicationState.publication.public_id }}</code></div>
            <dl><div><dt>{{ text.publisher }}</dt><dd>{{ publicationState.publication.publisher }}</dd></div><div><dt>{{ text.publishedAt }}</dt><dd>{{ new Date(publicationState.publication.published_at).toLocaleString(locale) }}</dd></div><div><dt>{{ text.views }}</dt><dd>{{ publicationState.publication.view_count }}</dd></div><div><dt>{{ text.downloads }}</dt><dd>{{ publicationState.publication.download_count }}</dd></div></dl>
            <div v-if="publicationState.publication.state === 'active'" class="publication-links"><a class="button button-secondary" :href="`/r/${publicationState.publication.public_id}`">{{ text.detailLink }}</a><a class="button button-secondary" :href="publicationRawPath()">{{ text.rawLink }}</a></div>
            <div class="publication-actions"><button v-if="publicationState.publication.state === 'active'" class="button button-quiet" type="button" :disabled="busy || blockedPublications.includes(publicationResource.id)" @click="mutatePublication('unpublish')">{{ text.unpublish }}</button><button v-if="publicationState.publication.state === 'unpublished'" class="button button-primary" type="button" :disabled="busy || blockedPublications.includes(publicationResource.id)" @click="mutatePublication('republish')">{{ text.republish }}</button><button v-if="publicationState.publication.state !== 'hidden'" class="button button-quiet" type="button" :disabled="busy || blockedPublications.includes(publicationResource.id)" @click="mutatePublication('rotate')">{{ text.rotate }}</button></div>
          </div>
          <div v-else class="publication-private"><p>{{ text.publicationNone }} {{ locale === 'en' ? 'Publishing lets anyone download this file.' : '发布后所有访客均可下载该文件。' }}</p><button class="button button-primary" type="button" :disabled="busy || blockedPublications.includes(publicationResource.id)" @click="mutatePublication('publish')">{{ text.publish }}</button></div>
        </template>
      </dialog>
    </template>
  </section>
</template>
