<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { panel } from "./workspace";
import { parsePublicationPage, parsePublicationResponse, publicationQuery, type PublicPublication } from "./publications";
import { formatBytes } from "./stats";
import ImagePreview from "./ImagePreview.vue";
import QRCode from "./QRCode.vue";
import { copyText, imageLinkSet } from "./linkTools";

const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const query = ref("");
const tag = ref("");
const type = ref<"" | "image" | "file" | "text">("");
const publisher = ref("");
const sort = ref("latest");
const view = ref<"list" | "card" | "gallery">("card");
const views = ["list", "card", "gallery"] as const;
const categories = ["", "image", "file", "text"] as const;
const icons = ["M3 3h18v18H3zM3 9h18M10 9v12", "M3 4h18v16H3zM3 16l6-6 5 5 3-3 4 4M16 8h1", "M6 2h8l5 5v15H6zM14 2v6h5", "M4 5h16M4 11h16M4 17h10"];
const filtered = ref(false);
const loading = ref(false);
const failed = ref(false);
const invalid = ref(false);
const items = ref<PublicPublication[]>([]);
const nextCursor = ref<string | null>(null);
const detail = ref<PublicPublication | null>(null);
const detailID = /^\/r\/([A-Za-z0-9_-]{43})$/.exec(location.pathname)?.[1] ?? "";
const detailCopyState = ref("");
const detailURL = computed(() => detail.value ? new URL(detail.value.detail_path, location.origin).toString() : "");
const publicVisible = ref(Boolean(detailID));
const embedded = computed(() => panel.value === "catalog");
const visible = computed(() => Boolean(detailID) || publicVisible.value || embedded.value);
watch(embedded, active => {
  if (active) void load();
  else { requestEpoch++; loading.value = false; }
});
let applied: Record<string, string> = { limit: "24", sort: "latest" };
let requestEpoch = 0;

const text = computed(() => locale.value === "en" ? {
   view: "View", list: "List", card: "Cards", gallery: "Image gallery", previewFailed: "Image preview unavailable.", galleryHint: "Gallery uses the image filter. Original-image requests count towards downloads and traffic.", copied: "Copied", copyFailed: "Copy failed", url: "URL", detailUrl: "Copy detail link", rawUrl: "Copy original link", qr: "Detail link QR code", filename: "Filename", tags: "Tags", markdown: "Markdown", html: "HTML", bbcode: "BBCode",
  title: "Public files", all: "All resources", filters: "More filters", first: "No public files yet", hint: "Files will appear here when published.",
  search: "Search name, title, description, tags or publisher", tag: "Filter by tag", filterPublisher: "Exact publisher name", allTypes: "All types", file: "Files", image: "Images", text: "Text", type: "Resource type", reset: "Reset filters", invalid: "Check the filter text and length.", submit: "Search", more: "Load more", latest: "Latest", views: "Most viewed", downloads: "Most downloaded",
  loading: "Loading public resources...", error: "Public resources are unavailable.", empty: "No matching publications.",
  detailTitle: "Resource details", detailError: "This resource is unavailable.", retry: "Retry", size: "Size", viewCount: "Views", downloadCount: "Downloads",
  publisher: "Published by", download: "Download", back: "Back to public resources", viewsLabel: "views", downloadsLabel: "downloads"
} : {
   view: "视图", list: "列表", card: "卡片", gallery: "图片画廊", previewFailed: "图片预览不可用。", galleryHint: "画廊使用图片筛选；原图请求计入下载和流量。", copied: "已复制", copyFailed: "复制失败", url: "原图 URL", detailUrl: "复制详情链接", rawUrl: "复制原图链接", qr: "详情链接二维码", filename: "文件名", tags: "标签", markdown: "Markdown", html: "HTML", bbcode: "BBCode",
  title: "公开资源", all: "全部资源", filters: "更多筛选", first: "还没有公开资源", hint: "文件发布后会在这里显示。",
  search: "搜索文件名、标题、描述、标签或发布者", tag: "按标签筛选", filterPublisher: "精确发布者名称", allTypes: "全部类型", file: "普通文件", image: "图片", text: "文本", type: "资源类型", reset: "重置筛选", invalid: "请检查筛选文本及长度。", submit: "搜索", more: "加载更多", latest: "最新发布", views: "最多浏览", downloads: "最多下载",
  loading: "正在加载公开资源...", error: "暂时无法读取公开资源。", empty: "没有匹配的公开资源。",
  detailTitle: "资源详情", detailError: "暂时无法读取此资源。", retry: "重试", size: "大小", viewCount: "浏览量", downloadCount: "下载量",
  publisher: "发布者", download: "下载", back: "返回公开资源", viewsLabel: "次浏览", downloadsLabel: "次下载"
});

function onLocale(event: Event) {
  locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN";
}

function onSession(event: Event) {
  publicVisible.value = (event as CustomEvent<{ public?: boolean }>).detail?.public === true;
  if (!visible.value) { requestEpoch++; loading.value = false; }
  if (publicVisible.value && items.value.length === 0 && !detail.value) void load();
}

function date(value: string) {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? "" : new Intl.DateTimeFormat(locale.value, { dateStyle: "medium" }).format(parsed);
}

async function copyDetail(kind: "url" | "markdown" | "html" | "bbcode") {
  if (!detail.value) return;
  const links = imageLinkSet(new URL(detail.value.raw_path, location.origin).toString(), detail.value.name);
  detailCopyState.value = await copyText(links[kind]) ? kind : "failed";
}
async function copyPath(kind: "detailUrl" | "rawUrl") {
  if (!detail.value) return;
  detailCopyState.value = await copyText(new URL(kind === "detailUrl" ? detail.value.detail_path : detail.value.raw_path, location.origin).toString()) ? kind : "failed";
}

async function load(reset = true, nextView = view.value) {
  if (loading.value || !reset && !nextCursor.value) return;
  let values = { ...applied };
  if (reset && !detailID) {
    values = { limit: "24", sort: sort.value };
    for (const [key, value] of Object.entries({ q: query.value, tag: tag.value, type: nextView === "gallery" ? "image" : type.value, publisher: publisher.value })) if (value.trim()) values[key] = value.trim();
  }
  if (!reset && nextCursor.value) values.cursor = nextCursor.value;
  let encoded = "";
  try { encoded = publicationQuery(values); } catch { invalid.value = true; return; }
  if (reset) {
    view.value = nextView;
    if (nextView === "gallery") type.value = "image";
    filtered.value = Boolean(values.q || values.tag || values.publisher || values.type);
    applied = values; items.value = []; nextCursor.value = null;
  }
  const epoch = ++requestEpoch;
  loading.value = true;
  failed.value = false; invalid.value = false;
  try {
    if (detailID) {
      const response = await fetch(`/api/v1/publications/${encodeURIComponent(detailID)}`, { credentials: "omit", headers: { Accept: "application/json" } });
      if (response.status !== 200 || response.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "application/json") throw new Error("detail request failed");
      const publication = parsePublicationResponse(await response.json());
      if (publication.public_id !== detailID) throw new Error("wrong detail target");
      if (epoch === requestEpoch) detail.value = publication;
      return;
    }
    const response = await fetch(`/api/v1/publications?${encoded}`, { credentials: "omit", headers: { Accept: "application/json" } });
    if (response.status !== 200 || response.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "application/json") throw new Error("list request failed");
    const page = parsePublicationPage(await response.json());
    if (epoch !== requestEpoch) return;
    items.value = reset ? page.publications : items.value.concat(page.publications);
    nextCursor.value = page.next_cursor;
  } catch {
    if (epoch !== requestEpoch) return;
    detail.value = null;
    failed.value = true;
  } finally {
    if (epoch === requestEpoch) loading.value = false;
  }
}

function setView(next: typeof view.value) {
  if (loading.value) return;
  if (next === "gallery" && (applied.type !== "image" || failed.value && !items.value.length)) return void load(true, next);
  view.value = next;
  if (next === "gallery") type.value = "image";
}

function resetFilters() { query.value = ""; tag.value = ""; type.value = ""; publisher.value = ""; sort.value = "latest"; if (view.value === "gallery") view.value = "card"; void load(); }

onMounted(() => {
  window.addEventListener("gfs:locale", onLocale);
  window.addEventListener("gfs:session", onSession);
  if (visible.value) void load();
});
onBeforeUnmount(() => {
  requestEpoch++;
  window.removeEventListener("gfs:locale", onLocale);
  window.removeEventListener("gfs:session", onSession);
});
</script>

<template>
  <Teleport to="#catalog-app" :disabled="!embedded">
  <component :is="embedded ? 'section' : 'main'" v-if="visible" class="public-catalog">
    <header class="public-catalog-hero">
      <a v-if="!embedded" class="public-wordmark" href="/" aria-label="GFS">GFS</a>
      <div v-if="detailID">
        <h1>{{ detail?.title || detail?.name || text.detailTitle }}</h1>
        <p v-if="detail?.description">{{ detail.description }}</p>
      </div>
      <template v-else>
        <form class="public-search" id="public-search" role="search" @submit.prevent="load(true)">
          <input id="public-query" v-model="query" type="search" :aria-label="text.search" :placeholder="text.search" maxlength="510" :disabled="loading">
          <button type="submit" :aria-label="text.submit" :disabled="loading"><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10" cy="10" r="7"/><path d="m15 15 6 6"/></svg></button>
        </form>
        <a v-if="!embedded" class="button button-primary public-login-link" href="#login-view">{{ locale === "en" ? "Manage files" : "管理文件" }}</a>
      </template>
    </header>

    <section v-if="detailID && !detail">
      <a class="public-back" href="/">{{ text.back }}</a>
      <p v-if="loading" role="status">{{ text.loading }}</p>
      <template v-else-if="failed">
        <p class="status-line error" role="alert">{{ text.detailError }}</p>
        <button type="button" class="button button-secondary" @click="load()">{{ text.retry }}</button>
      </template>
    </section>
    <article v-else-if="detail" class="public-detail">
      <a class="public-back" href="/">{{ text.back }}</a>
      <div class="public-detail-main">
        <p>{{ text.publisher }} <strong>{{ detail.publisher }}</strong> · {{ date(detail.published_at) }}</p>
        <code>{{ detail.name }}</code>
        <ImagePreview v-if="detail.type === 'image'" :key="detail.raw_path" :src="detail.raw_path" :name="detail.name" :unavailable="text.previewFailed" />
        <div class="public-tags"><span v-for="tag in detail.tags" :key="tag">{{ tag }}</span></div>
      </div>
      <div class="detail-actions">
      <a class="button button-primary public-download" :href="detail.raw_path">{{ text.download }}</a>
      <dl class="public-facts">
        <div><dt>{{ text.size }}</dt><dd>{{ formatBytes(detail.size_bytes, locale) }}</dd></div>
        <div><dt>{{ text.viewCount }}</dt><dd>{{ detail.view_count }} {{ text.viewsLabel }}</dd></div>
        <div><dt>{{ text.downloadCount }}</dt><dd>{{ detail.download_count }} {{ text.downloadsLabel }}</dd></div>
      </dl>
      <div class="public-link-tools"><button v-for="kind in ['detailUrl', 'rawUrl'] as const" :key="kind" class="button button-quiet" type="button" @click="copyPath(kind)">{{ text[kind] }}<span v-if="detailCopyState === kind"> · {{ text.copied }}</span></button></div>
      <div v-if="detail.type === 'image'" class="public-link-tools" :aria-label="text.url"><button v-for="kind in ['markdown', 'html', 'bbcode'] as const" :key="kind" class="button button-quiet" type="button" @click="copyDetail(kind)">{{ text[kind] }}<span v-if="detailCopyState === kind"> · {{ text.copied }}</span></button></div>
      <details><summary>{{ text.qr }}</summary>
      <QRCode :url="detailURL" :label="text.qr" />
      </details>
      <span v-if="detailCopyState === 'failed'" role="alert">{{ text.copyFailed }}</span>
      </div>
    </article>

    <div v-else class="catalog-layout">
      <nav class="catalog-nav" :aria-label="text.type">
        <p>{{ text.title }}</p>
        <button v-for="(category, i) in categories" :key="category" type="button" :aria-pressed="type === category" :disabled="loading" @click="type = category; load(true, view === 'gallery' && category !== 'image' ? 'card' : view)">
          <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons[i]"/></svg>{{ category ? text[category] : text.all }}
        </button>
      </nav>
      <section id="public-results" tabindex="-1">
      <div class="catalog-toolbar">
        <h1>{{ type ? text[type] : text.all }} <small v-if="items.length">{{ items.length }}{{ nextCursor ? '+' : '' }} {{ locale === 'en' ? 'items' : '项' }}</small></h1>
        <select id="public-sort" v-model="sort" :disabled="loading" :aria-label="locale === 'en' ? 'Sort publications' : '公开资源排序'" @change="load()">
          <option value="latest">{{ text.latest }}</option>
          <option value="views">{{ text.views }}</option>
          <option value="downloads">{{ text.downloads }}</option>
        </select>
        <div class="resource-views" role="group" :aria-label="text.view"><button v-for="choice in views" :key="choice" class="button button-quiet" type="button" :aria-label="text[choice]" :title="text[choice]" :aria-pressed="view === choice" :disabled="loading" @click="setView(choice)"><svg viewBox="0 0 24 24" aria-hidden="true"><path :d="choice === 'gallery' ? icons[1] : choice === 'list' ? 'M3 6h2m3 0h13M3 12h2m3 0h13M3 18h2m3 0h13' : 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z'"/></svg></button></div>
      </div>
      <div class="catalog-filters">
        <details><summary>{{ text.filters }} <span v-if="tag || publisher">· {{ [tag, publisher].filter(Boolean).join(' · ') }}</span></summary>
          <div><input id="public-tag" v-model="tag" form="public-search" type="search" :aria-label="text.tag" :placeholder="text.tag" maxlength="510" :disabled="loading">
          <input id="public-publisher" v-model="publisher" form="public-search" type="search" :aria-label="text.filterPublisher" :placeholder="text.filterPublisher" maxlength="382" :disabled="loading">
          <button class="button button-primary" form="public-search" type="submit" :disabled="loading">{{ text.submit }}</button></div>
        </details>
        <button v-if="filtered || query || publisher || tag || sort !== 'latest'" class="button button-quiet public-reset" type="button" :disabled="loading" @click="resetFilters">{{ text.reset }}</button>
      </div>
      <p v-if="view === 'gallery'" class="status-line">{{ text.galleryHint }}</p>
      <p v-if="invalid" class="status-line error" role="alert">{{ text.invalid }}</p>
      <p v-if="loading" class="status-line" role="status">{{ text.loading }}</p>
      <p v-else-if="failed" class="status-line error" role="alert">{{ text.error }} <button v-if="!nextCursor" class="button button-secondary" @click="load()">{{ text.retry }}</button></p>
      <div v-if="!loading && !invalid && !failed && items.length === 0" class="public-empty" role="status"><span class="folder-icon" aria-hidden="true"></span><h2>{{ filtered ? text.empty : text.first }}</h2><p v-if="!filtered">{{ text.hint }}</p></div>
      <ul v-if="items.length" class="public-grid" :class="`public-${view}`" aria-live="polite">
        <li v-for="item in items" :key="item.public_id">
          <a :href="item.detail_path" target="_blank" rel="noopener noreferrer" :title="locale === 'en' ? 'Open details in a new tab' : '在新标签页查看详情'">
            <ImagePreview v-if="view === 'gallery' && item.type === 'image'" :key="item.raw_path" :src="item.raw_path" :name="item.name" :unavailable="text.previewFailed" />
            <span v-else class="file-art" :data-type="item.type"><svg viewBox="0 0 24 24" aria-hidden="true"><path :d="icons[categories.indexOf(item.type)]"/></svg>{{ text[item.type] }}</span>
            <h2>{{ item.title || item.name }}</h2>
            <p v-if="item.title" class="public-filename">{{ text.filename }}: {{ item.name }}</p>
            <p v-if="item.tags.length" class="public-item-tags">{{ text.tags }}: {{ item.tags.join(' · ') }}</p>
            <p v-if="item.description">{{ item.description }}</p>
            <footer><span>{{ item.publisher }}</span><span>{{ formatBytes(item.size_bytes, locale) }}</span></footer>
          </a>
        </li>
      </ul>
      <button v-if="nextCursor" class="button button-secondary public-more" type="button" :disabled="loading" @click="load(false)">{{ text.more }}</button>
      </section>
    </div>
  </component>
  </Teleport>
</template>
