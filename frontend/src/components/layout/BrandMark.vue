<script setup lang="ts">
withDefaults(defineProps<{ compact?: boolean; class?: string }>(), { compact: false })
</script>

<template>
  <div :class="['flex items-center gap-3', $props.class]">
    <div class="relative flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-[9px] bg-zinc-950 text-white shadow-sm dark:bg-white dark:text-zinc-950" aria-hidden="true">
      <img src="/icon.png" alt="" width="321" height="321" class="size-full object-cover" />
    </div>
    <div v-if="!compact" class="min-w-0 leading-none">
      <div class="flex items-center gap-2">
        <span class="text-[14px] font-semibold tracking-[-0.025em] text-foreground">NetUnion Cloud</span>
      </div>
      <span class="mt-1.5 block truncate text-[10px] font-medium tracking-[0.035em] text-muted-foreground">NETUNION INFRASTRUCTURE</span>
    </div>
  </div>
</template>
