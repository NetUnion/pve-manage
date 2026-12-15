<script setup lang="ts">
import { cn } from '@/lib/utils'
const props = defineProps<{ class?: string }>()
</script>
<template><tr :class="cn('border-b border-border transition-colors data-[state=selected]:bg-muted', props.class)"><slot /></tr></template>
