<script setup lang="ts">
import { cn } from '@/lib/utils'
const props = defineProps<{ class?: string }>()
</script>
<template>
  <div role="presentation" :class="cn('skeleton-shimmer rounded-md bg-muted', props.class)" />
</template>
