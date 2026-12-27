<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue';
import { parseFolderList, type Folder } from './resources';

const props = defineProps<{ root: Folder; locale: string; exclude?: number }>();
const emit = defineEmits<{ choose: [path: Folder[]] }>();
const dialog = ref<HTMLDialogElement>();
const trail = ref<Folder[]>([]);
const children = ref<Folder[]>([]);
const loading = ref(false);
const failed = ref(false);
let request = 0;

async function browse(path: Folder[]) {
  const id = path[path.length - 1].id;
  const ticket = ++request;
  trail.value = path;
  children.value = [];
  failed.value = false;
  loading.value = true;
  try {
    const rows = parseFolderList(await window.gfsLibraryAPI.listFolders(id), id);
    if (ticket === request) children.value = rows.filter(row => row.id !== props.exclude && !path.some(p => p.id === row.id));
  } catch {
    if (ticket === request) failed.value = true;
  } finally {
    if (ticket === request) loading.value = false;
  }
}
function close() { request++; dialog.value?.close(); trail.value = []; children.value = []; }
onBeforeUnmount(close);
</script>
<template>
  <button class="button button-quiet folder-choose" type="button" @click="dialog?.showModal(); browse([root])">{{ locale === 'en' ? 'Browse folders' : '浏览目录' }}</button>
  <dialog ref="dialog" class="folder-browser" :aria-label="locale === 'en' ? 'Destination' : '目标目录'" @cancel.prevent="close">
    <h3>{{ locale === 'en' ? 'Choose destination' : '选择目标目录' }}</h3>
    <nav><button v-for="(folder,i) in trail" :key="folder.id" type="button" class="button button-quiet" @click="browse(trail.slice(0,i+1))">{{ i ? '› ' : '' }}{{ folder.name ?? (locale === 'en' ? 'Root' : '根目录') }}</button></nav>
    <p v-if="loading" role="status">{{ locale === 'en' ? 'Loading…' : '正在加载…' }}</p>
    <button v-else-if="failed" type="button" class="button button-secondary" @click="browse(trail)">{{ locale === 'en' ? 'Load failed. Retry' : '加载失败，重试' }}</button>
    <div v-else class="destinations"><button v-for="folder in children" :key="folder.id" type="button" class="button button-quiet" @click="browse([...trail,folder])">› {{ folder.name }}</button></div>
    <footer><button class="button button-quiet" type="button" @click="close">{{ locale === 'en' ? 'Cancel' : '取消' }}</button><button class="button button-primary" type="button" :disabled="loading || failed || !trail.length" @click="emit('choose',trail); close()">{{ locale === 'en' ? 'Select this folder' : '选择此目录' }}</button></footer>
  </dialog>
</template>
