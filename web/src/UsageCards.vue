<script setup lang="ts">
import { computed } from "vue";
import { formatBytes, usagePercent, type AdminStats, type UsageStats } from "./stats";

const props = defineProps<{ stats: UsageStats | AdminStats; locale: string }>();
const en = computed(() => props.locale === "en");
const bytes = (n: number) => formatBytes(n, props.locale);
const count = (n: number) => n.toLocaleString(props.locale);
const cards = computed(() => {
  const { storage: s, monthly_egress: e } = props.stats;
  const personal = "effective_download_bandwidth_bps" in props.stats ? props.stats : null;
  return [
    { name: en.value ? "Storage" : "存储空间", used: s.committed_bytes, reserved: s.reserved_bytes, limit: personal?.storage.limit_bytes, format: bytes },
    { name: en.value ? "Files" : "文件数量", used: s.committed_count, reserved: s.reserved_count, limit: personal?.storage.limit_count, format: count },
    { name: en.value ? "Monthly transfer" : "本月流量", used: e.committed_bytes, reserved: e.reserved_bytes, limit: personal?.monthly_egress.limit_bytes, format: bytes }
  ].map(c => ({ ...c, percent: usagePercent(c.used, c.reserved, c.limit ?? 0) }));
});
</script>

<template>
  <div class="usage-grid">
    <article v-for="c in cards" :key="c.name" class="usage-card">
      <h3>{{ c.name }}</h3>
      <p><strong>{{ c.format(c.used) }}</strong> <span v-if="c.limit !== undefined">/ {{ c.limit ? c.format(c.limit) : (en ? 'Unlimited' : '不限') }}</span></p>
      <div v-if="c.percent !== null" class="usage-meter">
        <progress :aria-label="c.name" :value="c.percent" max="100"></progress><span>{{ c.reserved ? (en ? 'Incl. reserved' : '含预留') : '' }} {{ c.percent }}%</span>
      </div>
      <small>{{ en ? 'Reserved' : '预留' }} {{ c.format(c.reserved) }}<template v-if="c.limit"> · {{ en ? 'Available' : '可用' }} {{ c.format(Math.max(0, c.limit - c.used - c.reserved)) }}</template></small>
    </article>
  </div>
  <div class="usage-notes">
    <span>{{ en ? 'Transfer period (UTC)' : '流量周期（UTC）' }} {{ stats.monthly_egress.period_start_utc.slice(0,10) }} → {{ stats.monthly_egress.period_end_utc.slice(0,10) }} {{ en ? '(exclusive)' : '（不含）' }}</span>
    <span v-if="'effective_download_bandwidth_bps' in stats">{{ en ? 'Download limit' : '下载限速' }} · {{ stats.effective_download_bandwidth_bps ? bytes(stats.effective_download_bandwidth_bps) + '/s' : (en ? 'No limit' : '不限速') }}</span>
  </div>
</template>
