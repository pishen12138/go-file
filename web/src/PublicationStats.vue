<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { parsePublicationStats, type PublicationStats } from './stats';

const props = defineProps<{ locale: string; revision: number }>();
const en = computed(() => props.locale === 'en');
const days = ref<7 | 30>(7);
const sort = ref<'views' | 'downloads'>('views');
const cursor = ref(6);
const retry = ref(0);
const data = ref<PublicationStats>();
const failed = ref(false);
watch([days, retry, () => props.revision], async ([period], _, cleanup) => {
  let active = true;
  cleanup(() => { active = false; });
  data.value = undefined;
  failed.value = false;
  cursor.value = period - 1;
  try {
    const result = await window.gfsAdminAPI.publicationStats(period);
    if (active) {
      data.value = parsePublicationStats(result, period);
      if (!ranking.value.length && data.value.top.length) sort.value = sort.value === 'views' ? 'downloads' : 'views';
    }
  } catch { if (active) failed.value = true; }
}, { immediate: true });

const daily = computed(() => data.value?.daily ?? []);
const current = computed(() => daily.value[cursor.value]);
const ranking = computed(() => {
  const key = sort.value;
  return (data.value?.top ?? []).filter(r => r[key] > 0)
    .sort((a,b) => b[key] - a[key] || a.publication_id - b.publication_id).slice(0,10);
});
const views = computed(() => daily.value.reduce((s,d) => s+d.views,0));
const downloads = computed(() => daily.value.reduce((s,d) => s+d.downloads,0));
const ceiling = computed(() => Math.max(2, Math.ceil(Math.max(...daily.value.map(d => Math.max(d.views,d.downloads))) / 2) * 2));
const x = (i: number) => i * 1000 / (days.value - 1);
function points(key: 'views' | 'downloads') {
  return daily.value.map((d,i) => `${x(i)},${150*(1-d[key]/ceiling.value)}`).join(' ');
}
function inspect(e: PointerEvent) {
  if (e.pointerType !== 'mouse') return;
  const rect = (e.currentTarget as SVGElement).getBoundingClientRect();
  cursor.value = Math.max(0,Math.min(days.value-1,Math.round((e.clientX-rect.left)/rect.width*(days.value-1))));
}
</script>

<template>
  <section class="admin-card publication-stats" aria-labelledby="publication-stats-title">
    <header><h3 id="publication-stats-title">{{ en ? 'Public access' : '公开访问分析' }}</h3>
      <button v-for="n in [7,30] as const" :key="n" type="button" class="button button-quiet" :aria-pressed="days === n" @click="days = n">{{ en ? `${n} days` : `近 ${n} 天` }}</button>
    </header>
    <p v-if="failed" role="alert">{{ en ? 'Could not load access data.' : '访问数据加载失败。' }} <button class="button button-secondary" @click="retry++">{{ en ? 'Retry' : '重试' }}</button></p>
    <p v-else-if="!data" role="status">{{ en ? 'Loading…' : '加载中…' }}</p>
    <template v-else>
      <small>{{ daily[0].date }} → {{ data.as_of_utc.slice(0,16).replace('T',' ') }} UTC · {{ en ? 'Partial last day' : '末日未结束' }}</small>
      <p v-if="!data.has_history" role="status">{{ en ? 'No recorded public access yet.' : '尚无公开访问记录。' }}</p>
      <p v-else-if="!views && !downloads" role="status">{{ en ? 'No public access in this period.' : '此期间无公开访问。' }}</p>
      <template v-else>
        <p class="trend-totals"><b>━ {{ en ? 'Views' : '浏览' }} {{ views.toLocaleString(locale) }}</b><b>┅ {{ en ? 'Downloads' : '下载' }} {{ downloads.toLocaleString(locale) }}</b></p>
        <div class="access-plot">
          <div class="axis-y"><span>{{ ceiling }}</span><span>{{ ceiling/2 }}</span><span>0</span></div>
          <svg viewBox="0 0 1000 150" preserveAspectRatio="none" aria-hidden="true" @pointermove="inspect">
            <path d="M0 0H1000 M0 75H1000 M0 150H1000" stroke="#c5d5e8" />
            <polyline :points="points('views')" stroke="#0067bf" />
            <polyline :points="points('downloads')" stroke="#007665" stroke-dasharray="6 4" />
            <path :d="`M${x(cursor)} 0v150`" stroke="#617995" stroke-dasharray="3 3" vector-effect="non-scaling-stroke" />
          </svg>
          <div class="axis-x"><span v-for="i in (days === 7 ? [0,2,4,6] : [0,7,14,21,29])" :key="i" :style="{left: `${x(i)/10}%`}">{{ daily[i].date.slice(5) }}</span></div>
          <input type="range" min="0" :max="days-1" v-model.number="cursor" :aria-label="en ? 'Inspect date' : '查看日期'" :aria-valuetext="current.date">
        </div>
        <output>{{ current.date }} · {{ en ? 'Views' : '浏览' }} {{ current.views }} · {{ en ? 'Downloads' : '下载' }} {{ current.downloads }}</output>
        <header><h4>{{ en ? 'Top active publications' : '热门公开资源' }}</h4><select v-model="sort" :aria-label="en ? 'Rank by' : '排行依据'"><option value="views">{{ en ? 'By views' : '按浏览量' }}</option><option value="downloads">{{ en ? 'By downloads' : '按下载量' }}</option></select></header>
        <table v-if="ranking.length"><thead><tr><th>{{ en ? 'Name' : '名称' }}</th><th>{{ en ? 'Views' : '浏览' }}</th><th>{{ en ? 'Downloads' : '下载' }}</th></tr></thead>
          <tbody><tr v-for="row in ranking" :key="row.publication_id"><td>{{ row.name }} <small>#{{ row.publication_id }}</small></td><td>{{ row.views }}</td><td>{{ row.downloads }}</td></tr></tbody>
        </table>
        <p v-else>{{ en ? 'No active publications for this ranking.' : '暂无符合条件的公开资源。' }}</p>
        <small>{{ en ? 'Totals retain past events. Rankings show up to 10 active publications. Downloads count starts, not completed transfers.' : '合计保留历史事件，排行仅列当前有效发布的前 10 项。下载按开始次数统计，不代表传输完成。' }}</small>
      </template>
    </template>
  </section>
</template>

<style scoped>
header,.trend-totals { display:flex; align-items:center; flex-wrap:wrap; gap:8px; }
h3,h4 { margin:0 auto 0 0; }
small,.access-plot { color:var(--paper-muted); font-size:.8rem; }
header button[aria-pressed=true] { background:#0067bf; color:white; }
.trend-totals { color:#0067bf; gap:18px; }
.trend-totals b:last-child { color:#007665; }
.access-plot { display:grid; grid-template-columns:auto minmax(0,1fr); column-gap:8px; }
.axis-y { display:flex;flex-direction:column;justify-content:space-between;text-align:right;margin:-8px 0; }
svg { width:100%;height:150px;overflow:visible; }
polyline { fill:none;stroke-width:2.5;vector-effect:non-scaling-stroke; }
.axis-x { grid-column:2;position:relative;height:23px;margin-top:6px; }
.axis-x span { position:absolute;transform:translateX(-50%);white-space:nowrap; }
.axis-x span:first-child,.axis-x span:last-child { transform:none; }
.axis-x span:last-child { transform:translateX(-100%); }
input { grid-column:2;width:100%;margin:0;accent-color:#0067bf;min-height:32px; }
output { display:block;background:var(--tint);padding:8px;text-align:center;margin:4px 0 14px; }
select { font:inherit;color:inherit;background:white;border:1px solid var(--line);border-radius:6px;padding:8px; }
table { width:100%;border-collapse:collapse;margin:8px 0;table-layout:fixed; }
td,th { padding:7px 2px;border-bottom:1px solid var(--line);text-align:right;overflow-wrap:anywhere; }
td:first-child,th:first-child { width:52%;text-align:left; }
@media(max-width:480px) {
  .publication-stats { padding:10px; }
  h3 { width:100%; }
  table { font-size:12px; }
  td:first-child,th:first-child { width:40%; }
  td:last-child,th:last-child { width:36%; }
  .axis-x { font-size:11px; }
  .axis-x span:nth-child(even):not(:last-child) { visibility:hidden; }
}
</style>
