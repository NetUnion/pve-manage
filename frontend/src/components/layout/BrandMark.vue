<script setup lang="ts">
withDefaults(defineProps<{ compact?: boolean; class?: string }>(), { compact: false })
</script>

<template>
  <div :class="['flex items-center gap-3', $props.class]">
    <div class="relative flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-[9px] bg-zinc-950 text-white shadow-sm dark:bg-white dark:text-zinc-950" aria-hidden="true">
      <svg viewBox="0 0 28 28" class="size-5" fill="none">
        <path d="M6 20V8l8 12V8" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" />
        <path d="M18.5 8v12" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" />
      </svg>
      <span class="absolute inset-x-1 bottom-0 h-px bg-blue-500" />
    </div>
    <div v-if="!compact" class="min-w-0 leading-none">
      <div class="flex items-center gap-2">
        <span class="text-[14px] font-semibold tracking-[-0.025em] text-foreground">Cloud Console</span>
      </div>
      <span class="mt-1.5 block truncate text-[10px] font-medium tracking-[0.035em] text-muted-foreground">NETUNION INFRASTRUCTURE</span>
    </div>
  </div>
</template>
