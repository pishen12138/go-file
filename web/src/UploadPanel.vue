<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watchEffect } from "vue";
import { navigatePanel, panel, transfers } from "./workspace";
import { parseImageUploadResponse, parseUploadResponse, uploadError, type UploadMetadata } from "./uploads";
import { copyText, imageLinkSet } from "./linkTools";
import QRCode from "./QRCode.vue";
import { folderOptions, type Folder, type Tag } from "./resources";
import FolderPicker from './FolderPicker.vue';

type UploadState = "queued" | "uploading" | "processing" | "succeeded" | "failed" | "unknown" | "checking";

interface UploadItem {
  id: number;
  file: File;
  state: UploadState;
  progress: number | null;
  resourceID: number | null;
  errorCode: string;
  errorStatus: number;
  metadata: UploadMetadata;
  destination: string;
  image: boolean;
  text: boolean;
  imagePublish: boolean;
  imageURL: string | null;
  copyState: string;
}

const concurrency = 2;
const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const authenticated = ref(false);
const dragging = ref(false);
const items = ref<UploadItem[]>([]);
const input = ref<HTMLInputElement | null>(null);
const folderID = ref<number | null>(null);
const folders = ref<Folder[]>([]);
const destinations = computed(() => folderOptions(folders.value));
const root = computed(() => folders.value.find(f => f.parent_id === null));
function chooseFolder(path: Folder[]) {
  const known = new Map(folders.value.map(f => [f.id, f]));
  for (const f of path) known.set(f.id, f);
  folders.value = [...known.values()];
  folderID.value = path[path.length - 1].id;
}
const tags = ref<Tag[]>([]);
const title = ref("");
const description = ref("");
const selectedTags = ref<number[]>([]);
const publishImages = ref(false);
const textName = ref("note.txt");
const textBody = ref("");
let nextID = 1;
let active = 0;
let epoch = 0;
let refreshNeeded = false;
let refreshing = false;
const requests = new Map<number, () => void>();

const text = computed(() => locale.value === "en" ? {
  sequence: "01 / New resources", title: "Upload files", description: "Choose, drop, or paste images. Each file uploads independently.",
  choose: "Choose or drop files", paste: "You can also paste images from the clipboard.", empty: "No files queued.",
  queue: "Upload queue", queued: "Queued", uploading: "Uploading", processing: "Processing", succeeded: "Uploaded", failed: "Failed",
  unknown: "Outcome unknown", checking: "Checking", retry: "Retry", recheck: "Recheck", remove: "Remove", clear: "Clear finished",
  progress: "Upload progress for {name}", resource: "Resource {id}", generic: "The upload could not be completed.",
  invalid: "The server rejected this file.", permission: "Your current policy does not allow this upload.", quota: "Your storage quota is exhausted.",
  large: "This file exceeds the upload limit.", rate: "Too many uploads are active. Retry later.", storage: "Host storage is unavailable.",
  unavailable: "The upload service is unavailable.", uncertain: "Do not retry. Recheck whether resource {id} was created.",
  uncertainNoID: "Do not retry. Refresh the resource list and reconcile this upload manually.", notFound: "The resource was not found yet. Recheck later.",
  target: "Upload destination", metadata: "Metadata for newly queued files", resourceTitle: "Title", resourceDescription: "Description", tags: "Tags", loadingFolders: "Loading folders...", publishImages: "Validate and publish images", textName: "Text filename (.txt)", textBody: "Plain text", createText: "Create text resource", copyURL: "Copy URL", copyMarkdown: "Copy Markdown", copyHTML: "Copy HTML", copyBBCode: "Copy BBCode", qr: "Image link QR code", copied: "Copied", copyFailed: "Copy failed"
} : {
  sequence: "01 / 新建资源", title: "上传文件", description: "选择、拖放或粘贴图片；每个文件独立上传。",
  choose: "选择或拖放多个文件", paste: "也可以直接粘贴剪贴板中的图片。", empty: "暂无待上传文件。",
  queue: "上传队列", queued: "等待上传", uploading: "正在上传", processing: "服务端处理中", succeeded: "上传完成", failed: "上传失败",
  unknown: "结果不确定", checking: "正在复查", retry: "重试", recheck: "复查", remove: "移除", clear: "清除已完成项",
  progress: "{name} 的上传进度", resource: "资源 {id}", generic: "上传未能完成。",
  invalid: "服务端拒绝了此文件。", permission: "当前策略不允许此上传。", quota: "存储配额已用尽。",
  large: "文件超过上传大小限制。", rate: "当前上传过多，请稍后重试。", storage: "宿主存储空间不足。",
  unavailable: "上传服务暂时不可用。", uncertain: "请勿重试。请复查资源 {id} 是否已创建。",
  uncertainNoID: "请勿重试。请刷新资源列表并手动核对此上传。", notFound: "尚未找到该资源，请稍后复查。",
  target: "上传目标", metadata: "新入队文件的元数据", resourceTitle: "标题", resourceDescription: "描述", tags: "标签", loadingFolders: "正在读取文件夹...", publishImages: "验证并公开图片", textName: "文本文件名（.txt）", textBody: "纯文本内容", createText: "新建文本资源", copyURL: "复制原图 URL", copyMarkdown: "复制 Markdown", copyHTML: "复制 HTML", copyBBCode: "复制 BBCode", qr: "原图链接二维码", copied: "已复制", copyFailed: "复制失败"
});

const pending = computed(() => items.value.some((item) => item.state === "queued" || item.state === "uploading" || item.state === "processing"));
watchEffect(() => { transfers.value = items.value.filter(item => item.state !== "succeeded").length; });
const mode = ref<"files" | "text">("files");
const quick = ref<HTMLDialogElement>();
const popup = ref(false);
let libraryFolder: number | null = null;
function openQuick(event: Event) {
  if (!authenticated.value || panel.value !== 'library' || document.querySelector('dialog[open]') || !libraryFolder || (event as CustomEvent).detail !== libraryFolder) return;
  mode.value = 'files';
  publishImages.value = false;
  folderID.value = libraryFolder;
  popup.value = true;
  quick.value?.showModal();
}
const metadataOpen = ref(false);
const canClear = computed(() => items.value.some((item) => item.state === "succeeded" || item.state === "failed"));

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

function setBusy() {
  window.dispatchEvent(new CustomEvent("gfs:upload-busy", { detail: { busy: pending.value } }));
}

function add(files: Iterable<File>, textResource = false) {
  if (!authenticated.value || folderID.value === null) return;
  const destination = destinations.value.find(f => f.id === folderID.value)?.path;
  if (!destination) return;
  const metadata = { folderID: folderID.value, title: title.value, description: description.value, tagIDs: [...selectedTags.value].sort((a, b) => a - b) };
  for (const file of files) {
    const image = file.type.startsWith("image/") || /\.(?:jpe?g|png|gif|webp)$/i.test(file.name);
    items.value.push({ id: nextID++, file, destination, state: "queued", progress: 0, resourceID: null, errorCode: "", errorStatus: 0, metadata: { ...metadata, tagIDs: [...metadata.tagIDs] }, image: !textResource && image, text: textResource, imagePublish: !textResource && publishImages.value && image, imageURL: null, copyState: "" });
  }
  pump();
}

function createText() {
  if (pending.value || !authenticated.value || folderID.value === null) return;
  if (!textName.value.endsWith(".txt") || new TextEncoder().encode(textBody.value).length > 1 << 20) return;
  add([new File([textBody.value], textName.value, { type: "text/plain" })], true);
  textBody.value = "";
}

function choose(event: Event) {
  const field = event.target as HTMLInputElement;
  if (field.files) add(field.files);
  field.value = "";
}

function drop(event: DragEvent) {
  dragging.value = false;
  if (event.dataTransfer?.files) add(event.dataTransfer.files);
}

function paste(event: ClipboardEvent) {
  if (!authenticated.value || mode.value !== 'files' || document.querySelector('dialog[open]:not(.quick-upload)')) return;
  if (panel.value !== 'upload' && !(panel.value === 'library' && quick.value?.open)) return;
  if (event.target instanceof Element && event.target.closest("input, textarea, select, [contenteditable]")) return;
  const files = [...(event.clipboardData?.items ?? [])]
    .filter((item) => item.kind === "file" && item.type.startsWith("image/"))
    .map((item) => item.getAsFile())
    .filter((file): file is File => file !== null);
  if (files.length) {
    event.preventDefault();
    add(files);
  }
}

function pump() {
  if (!authenticated.value) return;
  while (active < concurrency) {
    const item = items.value.find((candidate) => candidate.state === "queued");
    if (!item) break;
    void upload(item);
  }
  setBusy();
  if (active === 0 && !items.value.some((item) => item.state === "queued") && refreshNeeded) void refresh();
}

async function upload(item: UploadItem) {
  const requestEpoch = epoch;
  active++;
  item.state = "uploading";
  item.progress = 0;
  item.resourceID = null;
  item.errorCode = "";
  item.errorStatus = 0;
  setBusy();
  try {
    const progress = (loaded: number, total: number, computable: boolean) => {
      if (requestEpoch !== epoch || item.state !== "uploading") return;
      item.progress = computable && total > 0 ? Math.min(100, Math.round(loaded * 100 / total)) : null;
      if (item.progress === 100) item.state = "processing";
    };
    const request = item.image ? window.gfsUploadAPI.uploadImage(item.file, item.metadata, item.imagePublish, progress) : window.gfsUploadAPI.upload(item.file, item.metadata, progress, item.text ? "text" : undefined);
    requests.set(item.id, request.abort);
    const response = await request.promise;
    const image = item.image ? parseImageUploadResponse(response, item.file, item.metadata, item.imagePublish) : null;
    const resource = image ? image.resource : parseUploadResponse(response, item.file, item.metadata, item.text ? "text" : "file");
    if (requestEpoch !== epoch || !authenticated.value) return;
    item.resourceID = resource.id;
    item.progress = 100;
    item.state = "succeeded";
    item.imageURL = image?.url ?? null;
    refreshNeeded = true;
  } catch (error) {
    if (requestEpoch !== epoch || !authenticated.value) return;
    const detail = uploadError(error);
    item.errorCode = detail.code;
    item.errorStatus = detail.status;
    item.resourceID = detail.resourceID;
    item.state = detail.code === "commit_unknown" || detail.code === "response_contract_mismatch" || detail.status === 0 ||
      (detail.status >= 500 && detail.status !== 507) ? "unknown" : "failed";
  } finally {
    requests.delete(item.id);
    if (requestEpoch === epoch) {
      active--;
      pump();
    }
  }
}

async function refresh() {
  if (refreshing || !authenticated.value) return;
  const requestEpoch = epoch;
  let failed = false;
  refreshing = true;
  refreshNeeded = false;
  try {
    await window.gfsUploadAPI.refreshResources();
  } catch {
    // The legacy resource panel reports its own refresh error.
    failed = true;
    refreshNeeded = true;
  } finally {
    if (requestEpoch === epoch) {
      refreshing = false;
      if (!failed && refreshNeeded && active === 0 && !items.value.some((item) => item.state === "queued")) void refresh();
    }
  }
}

function retry(item: UploadItem) {
  if (item.state !== "failed") return;
  item.state = "queued";
  item.progress = 0;
  pump();
}

async function recheck(item: UploadItem) {
  if (item.state !== "unknown" || item.resourceID === null) return;
  const requestEpoch = epoch;
  item.state = "checking";
  try {
    const resource = parseUploadResponse(await window.gfsUploadAPI.recheck(item.resourceID), item.file, item.metadata, item.text ? "text" : "file");
    if (resource.id !== item.resourceID) throw new Error("wrong upload target");
    if (requestEpoch !== epoch || !authenticated.value) return;
    item.resourceID = resource.id;
    item.progress = 100;
    item.state = "succeeded";
    refreshNeeded = true;
    pump();
  } catch (error) {
    if (requestEpoch !== epoch || !authenticated.value) return;
    const detail = uploadError(error);
    item.errorCode = detail.status === 404 ? "not_found" : detail.code;
    item.errorStatus = detail.status;
    item.state = "unknown";
  }
}

function remove(item: UploadItem) {
  if (item.state === "uploading" || item.state === "processing" || item.state === "queued" || item.state === "checking") return;
  items.value = items.value.filter((candidate) => candidate.id !== item.id);
}

function clearFinished() {
  items.value = items.value.filter((item) => item.state !== "succeeded" && item.state !== "failed");
}

function stateText(item: UploadItem): string {
  if (item.state === "uploading") return item.progress === null ? text.value.uploading : `${text.value.uploading} ${item.progress}%`;
  if (item.state === "succeeded" && item.resourceID !== null) return `${text.value.succeeded} / ${format(text.value.resource, { id: item.resourceID })}`;
  return text.value[item.state];
}

function errorText(item: UploadItem): string {
  if (item.state === "unknown") {
    if (item.errorCode === "not_found") return text.value.notFound;
    return item.resourceID === null ? text.value.uncertainNoID : format(text.value.uncertain, { id: item.resourceID });
  }
  if (item.errorCode === "permission_denied") return text.value.permission;
  if (item.errorCode === "quota_exceeded") return text.value.quota;
  if (item.errorCode === "invalid_request") return item.errorStatus === 413 ? text.value.large : text.value.invalid;
  if (item.errorCode === "rate_limited" || item.errorStatus === 429) return text.value.rate;
  if (item.errorCode === "insufficient_storage" || item.errorStatus === 507) return text.value.storage;
  if (item.errorCode === "service_unavailable" || item.errorStatus === 503) return text.value.unavailable;
  return text.value.generic;
}

function clearAll() {
  quick.value?.close();
  popup.value = false;
  libraryFolder = null;
  epoch++;
  for (const abort of requests.values()) abort();
  requests.clear();
  active = 0;
  refreshNeeded = false;
  refreshing = false;
  dragging.value = false;
  items.value = [];
  folderID.value = null;
  folders.value = [];
  tags.value = [];
  title.value = "";
  description.value = "";
  selectedTags.value = [];
  publishImages.value = false;
  mode.value = "files";
  metadataOpen.value = false;
  textName.value = "note.txt";
  textBody.value = "";
  if (input.value) input.value.value = "";
  setBusy();
}

function onSession(event: Event) {
  authenticated.value = Boolean((event as CustomEvent<{ authenticated?: boolean }>).detail?.authenticated);
  clearAll();
}

function onLocale(event: Event) {
  locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN";
}

function onLibraryContext(event: Event) {
  const detail = (event as CustomEvent<{ folderID?: number; folders?: Folder[]; tags?: Tag[] }>).detail;
  if (!detail || !Number.isSafeInteger(detail.folderID) || Number(detail.folderID) <= 0 || !Array.isArray(detail.folders) || !Array.isArray(detail.tags)) return;
  const known = new Map(folders.value.map(f => [f.id, f]));
  for (const f of detail.folders) known.set(f.id, f);
  folders.value = [...known.values()];
  tags.value = detail.tags;
  if (!popup.value && (libraryFolder !== detail.folderID || folderID.value === null)) folderID.value = Number(detail.folderID);
  libraryFolder = Number(detail.folderID);
  const available = new Set(tags.value.map((tag) => tag.id));
  selectedTags.value = selectedTags.value.filter((id) => available.has(id));
}

function onPageShow(event: PageTransitionEvent) {
  if (event.persisted) {
    clearAll();
    location.reload();
  }
}

onMounted(() => {
  window.addEventListener("gfs:session", onSession);
  window.addEventListener("gfs:locale", onLocale);
  window.addEventListener("gfs:library-context", onLibraryContext);
  window.addEventListener('gfs:quick-upload', openQuick);
  window.addEventListener("pagehide", clearAll);
  window.addEventListener("pageshow", onPageShow);
  document.addEventListener("paste", paste);
  if (document.getElementById("app-view")?.hidden === false) authenticated.value = true;
});

onBeforeUnmount(() => {
  clearAll();
  window.removeEventListener("gfs:session", onSession);
  window.removeEventListener("gfs:locale", onLocale);
  window.removeEventListener("gfs:library-context", onLibraryContext);
  window.removeEventListener('gfs:quick-upload', openQuick);
  window.removeEventListener("pagehide", clearAll);
  window.removeEventListener("pageshow", onPageShow);
  document.removeEventListener("paste", paste);
});
</script>

<template>
  <Teleport to="#workspace"><dialog id="quick-upload" ref="quick" class="quick-upload" aria-labelledby="upload-title" @close="popup = false"></dialog></Teleport>
  <Teleport to="#quick-upload" :disabled="!popup">
  <section class="upload-panel" aria-labelledby="upload-title">
    <div class="panel-index" aria-hidden="true">01</div>
    <div class="panel-heading">
      <p class="sequence">{{ text.sequence }}</p>
      <h2 id="upload-title">{{ mode === 'files' ? text.title : text.createText }}</h2>
      <template v-if="popup">
        <button class="button button-quiet" @click="quick?.close(); navigatePanel('upload')">{{ locale === 'en' ? 'Transfers' : '传输中心' }}</button>
        <button class="button button-quiet" @click="quick?.close()">{{ locale === 'en' ? 'Close' : '关闭' }}</button>
      </template>
      <button v-else class="button button-quiet" @click="navigatePanel('library')">← {{ locale === 'en' ? 'My files' : '我的文件' }}</button>
    </div>
    <div class="upload-work">
      <div class="resource-views">
        <button class="button button-quiet" :aria-pressed="mode === 'files'" @click="mode = 'files'">{{ text.title }}</button>
        <button class="button button-quiet" :aria-pressed="mode === 'text'" @click="mode = 'text'">{{ text.createText }}</button>
      </div>
      <fieldset class="upload-metadata" :disabled="pending || folderID === null">
        <legend>{{ locale === 'en' ? 'Apply to new files' : '仅应用于之后添加的文件' }}</legend>
        <label><span>{{ text.target }}</span><select v-model.number="folderID"><option v-if="folderID === null" :value="null">{{ text.loadingFolders }}</option><option v-for="folder in destinations" :key="folder.id" :value="folder.id">{{ folder.path }}</option></select></label>
        <label class="publish-option" :hidden="mode !== 'files'"><input v-model="publishImages" type="checkbox"> {{ text.publishImages }}</label>
        <button class="button button-quiet" type="button" :aria-expanded="metadataOpen" @click="metadataOpen = !metadataOpen">{{ metadataOpen ? '−' : '+' }} {{ text.resourceTitle }} · {{ text.resourceDescription }} · {{ text.tags }}</button>
        <FolderPicker v-if="root" :root="root" :locale="locale" @choose="chooseFolder" />
        <div class="upload-extra" :hidden="!metadataOpen">
        <label><span>{{ text.resourceTitle }}</span><input v-model="title" type="text" maxlength="255"></label>
        <label class="upload-description"><span>{{ text.resourceDescription }}</span><textarea v-model="description" maxlength="4096" rows="2"></textarea></label>
        <div class="upload-tags"><span>{{ text.tags }}</span><label v-for="tag in tags" :key="tag.id"><input v-model="selectedTags" type="checkbox" :value="tag.id"> {{ tag.name }}</label></div>
        </div>
      </fieldset>
      <label :hidden="mode !== 'files'" class="drop-zone" :class="{ 'drag-active': dragging }" @dragenter.prevent="dragging = true" @dragover.prevent="dragging = true" @dragleave.prevent="dragging = false" @drop.prevent="drop">
        <span class="drop-glyph" aria-hidden="true">+</span>
        <span class="drop-copy"><strong>{{ text.choose }}</strong><span>{{ text.paste }}</span></span>
       <input ref="input" type="file" multiple :aria-label="text.choose" :disabled="folderID === null" @change="choose">
      </label>
      <form :hidden="mode !== 'text'" class="upload-metadata" @submit.prevent="createText">
        <label><span>{{ text.textName }}</span><input v-model="textName" type="text" required maxlength="255" pattern=".*\.txt" :disabled="pending || folderID === null"></label>
        <label class="upload-description"><span>{{ text.textBody }}</span><textarea v-model="textBody" rows="4" maxlength="1048576" :disabled="pending || folderID === null"></textarea></label>
        <button class="button button-secondary" type="submit" :disabled="pending || folderID === null">{{ text.createText }}</button>
      </form>
      <header v-if="items.length" class="upload-queue-heading">
        <strong>{{ text.queue }}</strong>
        <button v-if="canClear" class="button button-quiet" type="button" :disabled="pending" @click="clearFinished">{{ text.clear }}</button>
      </header>
      <p v-else class="upload-empty">{{ text.empty }}</p>
      <ul v-if="items.length" class="upload-list" aria-live="polite">
        <li v-for="item in items" :key="item.id" :data-state="item.state">
          <div class="upload-file"><strong>{{ item.file.name }}</strong><span>{{ formatBytes(item.file.size) }} · {{ item.destination }}</span></div>
          <progress v-if="item.state === 'uploading' || item.state === 'processing'" max="100" :value="item.progress ?? undefined" :aria-label="format(text.progress, { name: item.file.name })"></progress>
          <p class="upload-result">{{ stateText(item) }}</p>
          <p v-if="item.state === 'failed' || item.state === 'unknown'" class="upload-error" role="alert">{{ errorText(item) }}</p>
          <div class="upload-actions">
            <button v-if="item.state === 'failed'" class="button button-secondary" type="button" @click="retry(item)">{{ text.retry }}</button>
            <button v-if="item.state === 'unknown' && item.resourceID !== null" class="button button-secondary" type="button" @click="recheck(item)">{{ text.recheck }}</button>
             <button v-if="item.state === 'succeeded' || item.state === 'failed' || item.state === 'unknown'" class="button button-quiet" type="button" @click="remove(item)">{{ locale === 'en' ? 'Remove from queue' : '从队列移除' }}</button>
           </div>
            <div v-if="item.imageURL" class="image-link-tools">
              <button v-for="tool in Object.entries(imageLinkSet(item.imageURL, item.file.name))" :key="tool[0]" class="button button-quiet" type="button" @click="copyText(tool[1]).then(ok => item.copyState = ok ? tool[0] : 'failed')">{{ tool[0] === 'url' ? text.copyURL : tool[0] === 'markdown' ? text.copyMarkdown : tool[0] === 'html' ? text.copyHTML : text.copyBBCode }}<span v-if="item.copyState === tool[0]"> · {{ text.copied }}</span></button>
              <span v-if="item.copyState === 'failed'" role="alert">{{ text.copyFailed }}</span>
            </div>
           <QRCode v-if="item.imageURL" :url="item.imageURL" :label="text.qr" />
        </li>
      </ul>
    </div>
  </section>
  </Teleport>
</template>
