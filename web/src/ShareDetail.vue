<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { formatBytes } from "./stats";
import { copyText } from "./linkTools";
import { parseShareEntries, parseShareMetadata, shareEntriesQuery, shareTokenFromPath, type ShareEntriesPage, type ShareFileEntry, type ShareMetadata } from "./shares";

const token = shareTokenFromPath(location.pathname) ?? "";
const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const metadata = ref<ShareMetadata | null>(null);
const page = ref<ShareEntriesPage | null>(null);
const loading = ref(false);
const entriesLoading = ref(false);
const unavailable = ref(false);
const retryFolder = ref<{ id: number | null; append: boolean } | null>(null);
const copied = ref("");
let folderID: number | null = null;

const text = computed(() => locale.value === "en" ? {
  private: "Private share", eyebrow: "Restricted access", loading: "Loading share...", unavailable: "This share is not available.",
  readFailed: "Could not load the share.", folderFailed: "Could not load folder contents.", retry: "Retry",
  sharedBy: "Shared by", created: "Created", expires: "Expires", size: "Size", views: "Page views", downloads: "Downloads",
  maximum: "Maximum downloads", type: "Type", plainText: "Plain text", image: "Image",
  remaining: "Downloads remaining", unlimited: "Unlimited", download: "Download file", copy: "Copy direct link", copied: "Link copied",
  parent: "Back to parent folder", folder: "Folder", file: "File", empty: "This folder is empty.", more: "Load more", browse: "Shared contents"
} : {
  private: "私密分享", eyebrow: "受限访问", loading: "正在读取分享...", unavailable: "此分享当前不可用。",
  readFailed: "暂时无法读取分享。", folderFailed: "暂时无法读取文件夹内容。", retry: "重试",
  sharedBy: "分享者", created: "创建时间", expires: "过期时间", size: "大小", views: "页面访问", downloads: "下载次数",
  maximum: "最大下载次数", type: "类型", plainText: "纯文本", image: "图片",
  remaining: "剩余下载", unlimited: "不限次数", download: "下载文件", copy: "复制直链", copied: "链接已复制",
  parent: "返回上级目录", folder: "文件夹", file: "文件", empty: "此文件夹为空。", more: "加载更多", browse: "分享内容"
});

const entries = computed(() => (page.value?.folders.length ?? 0) + (page.value?.files.length ?? 0));

function onLocale(event: Event) {
  locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN";
}

function date(value: string) {
  return new Intl.DateTimeFormat(locale.value, { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}

async function loadFolder(nextFolderID: number | null, append = false) {
  if (entriesLoading.value || !metadata.value) return;
  entriesLoading.value = true;
  retryFolder.value = null;
  try {
    const cursor = append ? page.value?.next_cursor ?? null : null;
    const response = await fetch(`/s/${token}/entries?${shareEntriesQuery(nextFolderID, cursor)}`, { credentials: "omit", headers: { Accept: "application/json" } });
    if (response.status === 404 || response.status === 410) {
      page.value = null;
      metadata.value = null;
      unavailable.value = true;
      return;
    }
    if (!response.ok) throw new Error("entries request failed");
    const next = parseShareEntries(await response.json(), token);
    if (next.current_folder.folder_id !== (nextFolderID ?? metadata.value.target_id)) throw new Error("wrong folder");
    folderID = nextFolderID;
    page.value = append && page.value ? { ...next, folders: page.value.folders.concat(next.folders), files: page.value.files.concat(next.files) } : next;
  } catch {
    retryFolder.value = { id: nextFolderID, append };
  } finally {
    entriesLoading.value = false;
  }
}

async function copy(url: string) {
  copied.value = await copyText(url) ? url : "failed";
  window.setTimeout(() => { if (copied.value === url) copied.value = ""; }, 1400);
}

async function load() {
  if (loading.value) return;
  loading.value = true;
  unavailable.value = false;
  try {
    const response = await fetch(`/s/${token}/metadata`, { credentials: "omit", headers: { Accept: "application/json" } });
    if (response.status === 404 || response.status === 410) { unavailable.value = true; return; }
    if (!response.ok) throw new Error("metadata request failed");
    metadata.value = parseShareMetadata(await response.json(), token);
    if (metadata.value.target_type === "folder") await loadFolder(null);
  } catch {
    metadata.value = null;
  } finally {
    loading.value = false;
  }
}

function resourceType(item: ShareMetadata | ShareFileEntry) {
  if (item.type === null) return text.value.folder;
  if (item.type === "text") return text.value.plainText;
  return item.thumbnail_url ? text.value.image : text.value.file;
}

onMounted(() => {
  window.addEventListener("gfs:locale", onLocale);
  void load();
});
onBeforeUnmount(() => window.removeEventListener("gfs:locale", onLocale));
</script>

<template>
  <main class="share-page">
    <header class="share-header">
      <a class="share-wordmark" href="/" aria-label="GFS">GFS</a>
      <span>{{ text.private }}</span>
    </header>

    <section class="share-content" aria-labelledby="share-title">
      <p class="sequence">{{ text.eyebrow }}</p>
      <h1 v-if="loading" id="share-title" role="status">{{ text.loading }}</h1>
      <template v-else-if="!metadata">
        <h1 id="share-title" role="alert">{{ unavailable ? text.unavailable : text.readFailed }}</h1>
        <button type="button" class="button button-secondary share-retry" @click="load">{{ text.retry }}</button>
      </template>

      <template v-else>
        <div class="share-intro">
          <div>
            <h1 id="share-title">{{ metadata.name || text.browse }}</h1>
            <p>{{ text.sharedBy }} <strong>{{ metadata.sharer_display_name }}</strong></p>
            <p v-if="metadata.size_bytes !== null">{{ formatBytes(metadata.size_bytes, locale) }} · {{ resourceType(metadata) }}</p>
            <p>{{ text.expires }}：{{ date(metadata.expires_at) }} · {{ text.remaining }}：{{ metadata.remaining_downloads ?? text.unlimited }}</p>
          </div>
          <img v-if="metadata.thumbnail_url" class="share-preview" :src="metadata.thumbnail_url" alt="">
        </div>

        <p v-if="copied === 'failed'" role="alert">{{ locale === 'en' ? 'Copy failed. Copy the download link manually.' : '复制失败，请手动复制下载链接。' }}</p>
        <div v-if="metadata.download_url" class="share-actions">
          <a class="button button-primary" :href="metadata.download_url" :aria-label="`${text.download}: ${metadata.name}`">{{ text.download }}</a>
          <button class="button button-secondary" type="button" :aria-label="`${text.copy}: ${metadata.name}`" @click="copy(metadata.download_url)">{{ copied === metadata.download_url ? text.copied : text.copy }}</button>
        </div>

        <details class="share-info"><summary>{{ locale === 'en' ? 'Share details' : '分享详情' }}</summary>
        <dl class="share-facts">
          <div><dt>{{ text.created }}</dt><dd>{{ date(metadata.created_at) }}</dd></div>
          <div><dt>{{ text.expires }}</dt><dd>{{ date(metadata.expires_at) }}</dd></div>
          <div><dt>{{ text.type }}</dt><dd>{{ resourceType(metadata) }}</dd></div>
          <div v-if="metadata.size_bytes !== null"><dt>{{ text.size }}</dt><dd>{{ formatBytes(metadata.size_bytes, locale) }}</dd></div>
          <div><dt>{{ text.views }}</dt><dd>{{ metadata.page_views }}</dd></div>
          <div><dt>{{ text.downloads }}</dt><dd>{{ metadata.consumed_downloads }}</dd></div>
          <div><dt>{{ text.maximum }}</dt><dd>{{ metadata.max_downloads ?? text.unlimited }}</dd></div>
          <div><dt>{{ text.remaining }}</dt><dd>{{ metadata.remaining_downloads === null ? text.unlimited : metadata.remaining_downloads }}</dd></div>
        </dl>
        </details>

        <section v-if="metadata.target_type === 'folder'" class="share-browser" :aria-label="text.browse">
          <button v-if="page?.parent_folder" class="button button-quiet share-parent" type="button" :disabled="entriesLoading" @click="loadFolder(page.parent_folder.folder_id)">{{ text.parent }}</button>
          <p v-if="entriesLoading && !page" class="status-line" role="status">{{ text.loading }}</p>
          <p v-else-if="page && entries === 0" class="share-empty">{{ text.empty }}</p>
          <ul v-else-if="page" class="share-entries">
            <li v-for="entry in page.folders" :key="`folder-${entry.folder_id}`">
              <button class="share-folder" type="button" :disabled="entriesLoading" @click="loadFolder(entry.folder_id)">
                <span>{{ text.folder }}</span><strong>{{ entry.name }}</strong><span aria-hidden="true">→</span>
              </button>
            </li>
            <li v-for="file in page.files" :key="`file-${file.resource_id}`" class="share-file" :class="{ 'without-thumbnail': !file.thumbnail_url }">
              <img v-if="file.thumbnail_url" :src="file.thumbnail_url" alt="">
              <div><span>{{ resourceType(file) }}</span><strong>{{ file.name }}</strong><small>{{ formatBytes(file.size_bytes, locale) }}</small></div>
              <div class="share-file-actions">
                <a class="button button-primary" :href="file.download_url" :aria-label="`${text.download}: ${file.name}`">{{ text.download }}</a>
                <button class="button button-secondary" type="button" :aria-label="`${text.copy}: ${file.name}`" @click="copy(file.download_url)">{{ copied === file.download_url ? text.copied : text.copy }}</button>
              </div>
            </li>
          </ul>
          <template v-if="retryFolder">
            <p class="status-line error" role="alert">{{ text.folderFailed }}</p>
            <button type="button" class="button button-secondary share-retry" @click="retryFolder && loadFolder(retryFolder.id, retryFolder.append)">{{ text.retry }}</button>
          </template>
          <button v-if="page?.next_cursor && !retryFolder?.append" class="button button-secondary share-more" type="button" :disabled="entriesLoading" @click="loadFolder(folderID, true)">{{ text.more }}</button>
        </section>
      </template>
    </section>
  </main>
</template>
