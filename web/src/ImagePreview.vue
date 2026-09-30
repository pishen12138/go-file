<script setup lang="ts">
import { ref } from "vue";
defineProps<{ src: string; name: string; unavailable: string }>();
const failed = ref(false);
</script>

<template>
  <div class="image-preview">
    <p v-if="failed" role="status">{{ unavailable }}</p>
    <img v-else :src="src" :alt="name" width="256" height="256" loading="lazy" decoding="async" referrerpolicy="no-referrer" @error="failed = true">
  </div>
</template>
