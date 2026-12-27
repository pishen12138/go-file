<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { parseUsageStats, type UsageStats } from "./stats";
import UsageCards from "./UsageCards.vue";

const locale = ref(document.documentElement.lang === "en" ? "en" : "zh-CN");
const authenticated = ref(false);
const loading = ref(false);
const failed = ref(false);
const stats = ref<UsageStats | null>(null);
let epoch = 0;
let refreshQueued = false;

const text = computed(() => locale.value === "en" ? {
  eyebrow: "Account capacity", title: "Usage at a glance", refresh: "Refresh", loading: "Reading authoritative usage...",
  error: "Usage is unavailable."
} : {
  eyebrow: "账户容量", title: "用量概览", refresh: "刷新", loading: "正在读取权威用量...",
  error: "暂时无法读取用量。"
});

async function load() {
  if (!authenticated.value || loading.value) return;
  const requestEpoch = epoch;
  loading.value = true;
  failed.value = false;
  try {
    const response = await fetch("/api/v1/me/stats", { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!response.ok) throw new Error("usage request failed");
    const next = parseUsageStats(await response.json());
    if (requestEpoch === epoch) stats.value = next;
  } catch {
    if (requestEpoch !== epoch) return;
    stats.value = null;
    failed.value = true;
  } finally {
    if (requestEpoch === epoch) {
      loading.value = false;
      if (refreshQueued) {
        refreshQueued = false;
        void load();
      }
    }
  }
}

function onSession(event: Event) {
  epoch++;
  refreshQueued = false;
  loading.value = failed.value = false;
  stats.value = null;
  authenticated.value = Boolean((event as CustomEvent<{ authenticated?: boolean }>).detail?.authenticated);
  if (authenticated.value) void load();
}

function onLocale(event: Event) {
  locale.value = (event as CustomEvent<{ locale?: string }>).detail?.locale === "en" ? "en" : "zh-CN";
}

function onResourcesChanged() {
  if (loading.value) refreshQueued = true;
  else void load();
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
  epoch++;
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
    <UsageCards v-if="stats" :stats="stats" :locale="locale" />
  </section>
</template>
