<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { formatBytes, parseUsageStats, usagePercent, type UsageStats } from "./stats";

const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const authenticated = ref(false);
const loading = ref(false);
const failed = ref(false);
const stats = ref<UsageStats | null>(null);

const text = computed(() => locale.value === "en" ? {
  eyebrow: "Account capacity", title: "Usage at a glance", refresh: "Refresh", loading: "Reading authoritative usage...",
  error: "Usage is unavailable.", storage: "Stored files", transfer: "Monthly transfer", bandwidth: "Download limit",
  unlimited: "Unlimited", reserved: "reserved", files: "files", noLimit: "No limit"
} : {
  eyebrow: "账户容量", title: "用量概览", refresh: "刷新", loading: "正在读取权威用量...",
  error: "暂时无法读取用量。", storage: "已存文件", transfer: "本月流量", bandwidth: "下载限速",
  unlimited: "不限", reserved: "预留", files: "个文件", noLimit: "不限速"
});

const storagePercent = computed(() => stats.value ? usagePercent(stats.value.storage.committed_bytes, stats.value.storage.reserved_bytes, stats.value.storage.limit_bytes) : null);
const egressPercent = computed(() => stats.value ? usagePercent(stats.value.monthly_egress.committed_bytes, stats.value.monthly_egress.reserved_bytes, stats.value.monthly_egress.limit_bytes) : null);
const bytes = (value: number) => formatBytes(value, locale.value);
const limit = (value: number) => value === 0 ? text.value.unlimited : bytes(value);

async function load() {
  if (!authenticated.value || loading.value) return;
  loading.value = true;
  failed.value = false;
  try {
    const response = await fetch("/api/v1/me/stats", { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!response.ok) throw new Error("usage request failed");
    stats.value = parseUsageStats(await response.json());
  } catch {
    stats.value = null;
    failed.value = true;
  } finally {
    loading.value = false;
  }
}

function onSession(event: Event) {
  authenticated.value = Boolean((event as CustomEvent<{ authenticated?: boolean }>).detail?.authenticated);
  if (authenticated.value) void load();
  else stats.value = null;
}

function onLocale(event: Event) {
  locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN";
}

function onResourcesChanged() {
  void load();
}

onMounted(() => {
  window.addEventListener("gfs:session", onSession);
  window.addEventListener("gfs:locale", onLocale);
  window.addEventListener("gfs:resources-changed", onResourcesChanged);
  if (document.getElementById("app-view")?.hidden === false) {
    authenticated.value = true;
    void load();
  }
});

onBeforeUnmount(() => {
  window.removeEventListener("gfs:session", onSession);
  window.removeEventListener("gfs:locale", onLocale);
  window.removeEventListener("gfs:resources-changed", onResourcesChanged);
});
</script>

<template>
  <section class="usage-panel" aria-labelledby="usage-title">
    <header class="usage-heading">
      <div>
        <p class="sequence">{{ text.eyebrow }}</p>
        <h2 id="usage-title">{{ text.title }}</h2>
      </div>
      <button class="button button-quiet" type="button" :disabled="loading" @click="load">{{ text.refresh }}</button>
    </header>
    <p v-if="loading && !stats" class="status-line" role="status">{{ text.loading }}</p>
    <p v-if="failed" class="status-line error" role="alert">{{ text.error }}</p>
    <div v-if="stats" class="usage-grid">
      <article class="usage-card">
        <h3>{{ text.storage }}</h3>
        <strong>{{ bytes(stats.storage.committed_bytes) }} / {{ limit(stats.storage.limit_bytes) }}</strong>
        <progress v-if="storagePercent !== null" :value="storagePercent" max="100">{{ storagePercent }}%</progress>
        <p>{{ stats.storage.committed_count }} {{ text.files }} · {{ bytes(stats.storage.reserved_bytes) }} {{ text.reserved }}</p>
      </article>
      <article class="usage-card">
        <h3>{{ text.transfer }}</h3>
        <strong>{{ bytes(stats.monthly_egress.committed_bytes) }} / {{ limit(stats.monthly_egress.limit_bytes) }}</strong>
        <progress v-if="egressPercent !== null" :value="egressPercent" max="100">{{ egressPercent }}%</progress>
        <p>{{ bytes(stats.monthly_egress.reserved_bytes) }} {{ text.reserved }}</p>
      </article>
      <article class="usage-card usage-card-accent">
        <h3>{{ text.bandwidth }}</h3>
        <strong>{{ stats.effective_download_bandwidth_bps === 0 ? text.noLimit : bytes(stats.effective_download_bandwidth_bps) + "/s" }}</strong>
      </article>
    </div>
  </section>
</template>
