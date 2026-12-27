<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { parseResourcePage, parseResourceResponse, type Resource } from "./resources";

const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const authenticated = ref(false);
const loading = ref(false);
const busy = ref(false);
const resources = ref<Resource[]>([]);
const hasMore = ref(false);
const nextCursor = ref<string | null>(null);
const confirmingID = ref<number | null>(null);
const confirmation = ref<HTMLDialogElement>();
const target = computed(() => resources.value.find(r => r.id === confirmingID.value));
const blockedIDs = ref<number[]>([]);
const busyID = ref<number | null>(null);
const busyAction = ref<"restore" | "purge" | null>(null);
const statusKind = ref<"" | "restored" | "purged" | "uncertain" | "conflict" | "error">("");
let epoch = 0;
let refreshPending = false;

const text = computed(() => locale.value === "en" ? {
  sequence: "03 / Recycle bin", title: "Recoverable files", description: "Restore before cleanup starts. Restoring a file does not publish it again.",
  refresh: "Refresh", loading: "Loading recycle bin...", empty: "The recycle bin is empty.", loadMore: "Load more",
  restore: "Restore", restoring: "Restoring...", purge: "Delete permanently", confirmPurge: "Confirm permanent deletion", purging: "Requesting deletion...",
  restored: "Resource restored.", purged: "Permanent deletion requested; background cleanup will remove the file.",
  uncertain: "The outcome is uncertain. Current server state was re-read; do not retry automatically.",
  conflict: "The resource changed concurrently. Current server state was re-read.", error: "The recycle bin request could not be completed.",
  size: "Size", updated: "Updated", id: "Resource {id}"
} : {
  sequence: "03 / 回收站", title: "可恢复的文件", description: "请在清理开始前恢复文件。恢复后不会自动重新公开。",
  refresh: "刷新", loading: "正在读取回收站...", empty: "回收站为空。", loadMore: "加载更多",
  restore: "恢复", restoring: "正在恢复...", purge: "永久删除", confirmPurge: "确认永久删除", purging: "正在提交删除请求...",
  restored: "资源已恢复。", purged: "永久删除请求已提交，文件将由后台清理。",
  uncertain: "请求结果不确定，已重新读取服务端状态；请勿自动重试。",
  conflict: "资源已被并发修改，已重新读取服务端状态。", error: "无法完成回收站请求。",
  size: "大小", updated: "更新时间", id: "资源 {id}"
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

function date(value: string): string {
  return new Date(value).toLocaleString(locale.value);
}

function errorCode(error: unknown): string {
  return error !== null && typeof error === "object" && "code" in error && typeof error.code === "string" ? error.code : "";
}

function setBusy(value: boolean) {
  busy.value = value;
  window.dispatchEvent(new CustomEvent("gfs:recycle-busy", { detail: { busy: value } }));
}

function status(error: unknown): number {
  return error !== null && typeof error === "object" && "status" in error && Number.isInteger(error.status) ? Number(error.status) : 0;
}

async function load(append = false): Promise<boolean> {
  if (!authenticated.value || busy.value) return false;
  if (loading.value) {
    if (!append) refreshPending = true;
    return false;
  }
  const requestEpoch = epoch;
  const cursor = append ? nextCursor.value : null;
  confirmingID.value = null;
  loading.value = true;
  statusKind.value = "";
  try {
    const page = parseResourcePage(await window.gfsRecycleAPI.list(cursor), "recycled");
    if (!authenticated.value || requestEpoch !== epoch) return false;
    if (append) {
      const existing = new Set(resources.value.map((resource) => resource.id));
      if (page.resources.some((resource) => existing.has(resource.id))) throw new Error("duplicate recycled resource");
      resources.value = [...resources.value, ...page.resources];
    } else {
      resources.value = page.resources;
    }
    hasMore.value = page.has_more;
    nextCursor.value = page.next_cursor;
    if (!append) blockedIDs.value = [];
    return true;
  } catch {
    if (authenticated.value && requestEpoch === epoch) statusKind.value = "error";
    return false;
  } finally {
    if (requestEpoch === epoch) {
      loading.value = false;
      if (refreshPending && authenticated.value && !busy.value) {
        refreshPending = false;
        void load(false);
      }
    }
  }
}

async function reconcile(resource: Resource, kind: "uncertain" | "conflict", requestEpoch: number) {
  blockedIDs.value = [...new Set([...blockedIDs.value, resource.id])];
  confirmingID.value = null;
  try {
    const current = parseResourceResponse(await window.gfsRecycleAPI.get(resource.id), resource.id);
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (current.state === "active") {
      resources.value = resources.value.filter((candidate) => candidate.id !== resource.id);
      window.gfsRecycleAPI.refreshActive(current);
    } else {
      resources.value = resources.value.map((candidate) => candidate.id === current.id ? current : candidate);
    }
    statusKind.value = kind;
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    if (errorCode(error) === "not_found" || status(error) === 404) {
      resources.value = resources.value.filter((candidate) => candidate.id !== resource.id);
      statusKind.value = kind;
      return;
    }
    statusKind.value = "error";
  }
}

async function mutate(resource: Resource, action: "restore" | "purge", confirmed = false) {
  if (busy.value || loading.value || blockedIDs.value.includes(resource.id)) return;
  if (action === "restore") confirmingID.value = null;
  if (action === "purge" && !confirmed) {
    confirmingID.value = resource.id;
    confirmation.value?.showModal();
    return;
  }
  if (action === "purge" && resource.id !== confirmingID.value) return;
  confirmation.value?.close();
  const requestEpoch = epoch;
  confirmingID.value = null;
  busyID.value = resource.id;
  busyAction.value = action;
  setBusy(true);
  statusKind.value = "";
  try {
    if (action === "restore") await window.gfsRecycleAPI.restore(resource.id);
    else await window.gfsRecycleAPI.purge(resource.id);
    if (!authenticated.value || requestEpoch !== epoch) return;
    resources.value = resources.value.filter((candidate) => candidate.id !== resource.id);
    statusKind.value = action === "restore" ? "restored" : "purged";
    if (action === "restore") {
      try {
        const current = parseResourceResponse(await window.gfsRecycleAPI.get(resource.id), resource.id, "active");
        if (!authenticated.value || requestEpoch !== epoch) return;
        window.gfsRecycleAPI.refreshActive(current);
      } catch {
        // Restore is already confirmed by its exact 204; active-list sync is secondary.
      }
    }
  } catch (error) {
    if (!authenticated.value || requestEpoch !== epoch) return;
    const code = errorCode(error);
    if (code === "resource_mutation_busy") { statusKind.value = "error"; return; }
    if (code === "service_unavailable" || code === "conflict" || code === "response_contract_mismatch" || [0, 409, 502, 503, 504].includes(status(error))) {
      await reconcile(resource, code === "conflict" || status(error) === 409 ? "conflict" : "uncertain", requestEpoch);
      return;
    }
    statusKind.value = "error";
  } finally {
    if (requestEpoch === epoch) {
      busyID.value = null;
      busyAction.value = null;
      setBusy(false);
      if (refreshPending && authenticated.value) {
        refreshPending = false;
        void load(false);
      }
    }
  }
}

function clear() {
  confirmation.value?.close();
  epoch++;
  loading.value = false;
  setBusy(false);
  resources.value = [];
  hasMore.value = false;
  nextCursor.value = null;
  confirmingID.value = null;
  blockedIDs.value = [];
  busyID.value = null;
  busyAction.value = null;
  statusKind.value = "";
  refreshPending = false;
}

function onSession(event: Event) {
  authenticated.value = Boolean((event as CustomEvent<{ authenticated?: boolean }>).detail?.authenticated);
  clear();
  if (authenticated.value) void load();
}

function onLocale(event: Event) {
  locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN";
}

function onRecycleChanged() {
  if (!authenticated.value) return;
  if (loading.value || busy.value) refreshPending = true;
  else void load(false);
}

onMounted(() => {
  window.addEventListener("gfs:session", onSession);
  window.addEventListener("gfs:locale", onLocale);
  window.addEventListener("gfs:recycle-changed", onRecycleChanged);
  if (document.getElementById("app-view")?.hidden === false) {
    authenticated.value = true;
    void load();
  }
});

onBeforeUnmount(() => {
  clear();
  window.removeEventListener("gfs:session", onSession);
  window.removeEventListener("gfs:locale", onLocale);
  window.removeEventListener("gfs:recycle-changed", onRecycleChanged);
});
</script>

<template>
  <section class="recycle-panel" aria-labelledby="recycle-title">
    <header class="recycle-heading">
      <div>
        <p class="sequence">{{ text.sequence }}</p>
        <h2 id="recycle-title">{{ text.title }}</h2>
        <p>{{ text.description }}</p>
      </div>
      <button class="button button-quiet" type="button" :disabled="loading || busy" @click="load(false)">{{ text.refresh }}</button>
    </header>

    <p v-if="statusKind" class="status-line" :class="{ error: statusKind === 'error' || statusKind === 'uncertain' || statusKind === 'conflict' }" :role="statusKind === 'error' ? 'alert' : 'status'">
      {{ text[statusKind] }}
    </p>
    <p v-if="loading && resources.length === 0" class="status-line" role="status">{{ text.loading }}</p>
    <p v-else-if="!loading && resources.length === 0" class="recycle-empty">{{ text.empty }}</p>
    <ul v-else class="recycle-list" aria-live="polite">
      <li v-for="resource in resources" :key="resource.id">
        <div class="recycle-name">
          <strong>{{ resource.name }}</strong>
          <code>{{ format(text.id, { id: resource.id }) }}</code>
        </div>
        <dl>
          <div><dt>{{ text.size }}</dt><dd>{{ formatBytes(resource.size_bytes) }}</dd></div>
          <div><dt>{{ text.updated }}</dt><dd>{{ date(resource.updated_at) }}</dd></div>
        </dl>
        <div class="recycle-actions">
          <button class="button button-secondary" type="button" :aria-label="`${text.restore}: ${resource.name}`" :disabled="busy || loading || blockedIDs.includes(resource.id)" @click="mutate(resource, 'restore')">{{ busyID === resource.id && busyAction === 'restore' ? text.restoring : text.restore }}</button>
          <button class="button button-danger" type="button" :aria-label="`${confirmingID === resource.id ? text.confirmPurge : text.purge}: ${resource.name}`" :disabled="busy || loading || blockedIDs.includes(resource.id)" @click="mutate(resource, 'purge')">
            {{ busyID === resource.id && busyAction === 'purge' ? text.purging : confirmingID === resource.id ? text.confirmPurge : text.purge }}
          </button>
        </div>
      </li>
    </ul>
    <dialog ref="confirmation" class="danger-dialog" aria-labelledby="purge-title" @close="confirmingID = null">
      <h3 id="purge-title">{{ text.confirmPurge }}</h3>
      <strong>{{ target?.name }}</strong>
      <p>{{ locale === 'en' ? 'This file cannot be restored after deletion.' : '删除后无法恢复该文件。' }}</p>
      <button autofocus class="button button-quiet" @click="confirmation?.close()">{{ locale === 'en' ? 'Cancel' : '取消' }}</button>
      <button class="button button-danger" :disabled="!target || busy || loading" @click="target && mutate(target, 'purge', true)">{{ text.confirmPurge }}</button>
    </dialog>
    <button v-if="hasMore" class="button button-secondary recycle-more" type="button" :disabled="loading || busy" @click="load(true)">{{ text.loadMore }}</button>
  </section>
</template>
