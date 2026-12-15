<script setup lang="ts">
import type { Component } from 'vue'

defineProps<{
  label: string
  icon: Component
  accent: string
  value: string
  unit?: string
  meta: string
  empty?: boolean
}>()
</script>

<template>
  <div class="panel min-w-0 p-4 sm:p-5">
    <div class="flex items-center gap-2.5">
      <span class="flex size-7 shrink-0 items-center justify-center rounded-md border border-border bg-surface-subtle">
        <component :is="icon" class="size-3.5" :stroke-width="1.8" :style="{ color: accent }" aria-hidden="true" />
      </span>
      <span class="truncate text-xs font-medium text-muted-foreground">{{ label }}</span>
    </div>
    <div class="mt-4 flex flex-wrap items-baseline gap-x-1 gap-y-0.5">
      <span :class="['metric-number text-[26px] leading-none font-semibold tracking-[-0.035em]', empty ? 'text-muted-foreground' : 'text-foreground']">{{ value }}</span>
      <span v-if="unit" class="text-xs font-medium text-muted-foreground">{{ unit }}</span>
    </div>
    <p class="mt-2.5 text-[11px] leading-4 text-muted-foreground [overflow-wrap:anywhere]">{{ meta }}</p>
  </div>
</template>
