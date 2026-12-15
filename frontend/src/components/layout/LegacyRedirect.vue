<script setup lang="ts">
import { onBeforeMount } from 'vue'
import BrandMark from './BrandMark.vue'

const props = defineProps<{ path: string }>()

onBeforeMount(() => {
  window.location.replace(`/legacy.html?path=${encodeURIComponent(props.path)}`)
})
</script>

<template>
  <div class="flex min-h-screen flex-col items-center justify-center gap-5 bg-background px-6 text-center">
    <BrandMark />
    <div role="status" class="text-xs text-muted-foreground">正在打开旧版控制台…</div>
  </div>
</template>
