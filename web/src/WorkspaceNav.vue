<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { administrator, navigatePanel, panel, transfers, type Panel } from "./workspace";

const english = ref(false);
const expanded = ref(false);
const entries = [
  ["library", "我的文件", "My files", "M3 6q0-2 2-2h5l2 3h8q1 0 1 2v9q0 2-2 2H5q-2 0-2-2zM3 10h18"],
  ["upload", "上传", "Uploads", "M12 17V3m-6 6 6-6 6 6M3 15v5h18v-5"],
  ["shares", "我的分享", "My shares", "M4 12v7q0 2 2 2h12q2 0 2-2v-7M14 3l5 4-5 4M19 7H9q-3 0-3 6"],
  ["recycle", "回收站", "Recycle bin", "M3 6h18M6 6l1 15h10l1-15M9 6V3h6v3M10 10v7m4-7v7"],
  ["catalog", "公开资源", "Public files", "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3q-8 9 0 18 8-9 0-18"],
  ["usage", "用量统计", "Usage", "M3 14l3-10h12l3 10v6H3zM3 14h18M6 17h1"],
  ["token", "API Token", "API tokens", "M15 14a6 6 0 1 0-5-5L2 17v5h5v-3h3v-3zM16 7h.2"],
  ["admin", "系统管理", "Administration", "M12 2l9 4q0 13-9 16Q3 19 3 6zM8 12l3 3 5-6"]
] as const;
const visible = computed(() => entries.filter(([key]) => key !== "admin" || administrator.value));
function select(key: Panel) {
  expanded.value = false;
  navigatePanel(key);
}
function session(event: Event) {
  const detail = (event as CustomEvent).detail;
  administrator.value = detail?.authenticated && detail.role === "admin";
  expanded.value = false;
  navigatePanel("library", false);
  const switcher = document.getElementById("language-switcher")!;
  if (detail?.authenticated) document.querySelector(".account-block")!.prepend(switcher);
  else document.getElementById("setup-loading")!.before(switcher);
}
function locale() { english.value = document.documentElement.lang === "en"; }
onMounted(() => { window.addEventListener("gfs:session", session); window.addEventListener("gfs:locale", locale); });
onBeforeUnmount(() => { window.removeEventListener("gfs:session", session); window.removeEventListener("gfs:locale", locale); });
</script>
<template>
  <div class="nav-items" :class="{ expanded }" @keydown.esc="expanded = false">
    <button v-for="[key, zh, en, path] in visible" :key="key" :data-panel="key" :aria-current="panel === key ? 'page' : undefined" @click="select(key)">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="path" /></svg>
      {{ english ? en : zh }}<span v-if="key === 'upload' && transfers">({{ transfers }})</span>
    </button>
    <button class="nav-more" :aria-expanded="expanded" @click="expanded = !expanded">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 6h18M3 12h18M3 18h18" /></svg>{{ english ? 'More' : '更多' }}
    </button>
  </div>
</template>
