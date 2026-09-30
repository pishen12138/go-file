<script setup lang="ts">
import { computed } from "vue";
import qrcode from "qrcode-generator";

const props = defineProps<{ url: string; label: string }>();
const modules = computed(() => {
  const qr = qrcode(0, "M");
  qr.addData(props.url);
  qr.make();
  const size = qr.getModuleCount();
  return Array.from({ length: size * size }, (_, index) => qr.isDark(Math.floor(index / size), index % size));
});
const size = computed(() => Math.sqrt(modules.value.length));
</script>

<template>
  <figure class="public-qr"><svg :aria-label="label" role="img" :viewBox="`-4 -4 ${size + 8} ${size + 8}`" shape-rendering="crispEdges"><rect :x="-4" :y="-4" :width="size + 8" :height="size + 8" fill="white"/><path :d="modules.flatMap((dark, index) => dark ? [`M${index % size} ${Math.floor(index / size)}h1v1h-1z`] : []).join('')" fill="black"/></svg><figcaption>{{ label }}<br><a :href="url">{{ url }}</a></figcaption></figure>
</template>
