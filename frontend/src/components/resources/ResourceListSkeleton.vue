<script setup lang="ts">
import { Skeleton } from '@/components/ui/skeleton'

withDefaults(defineProps<{
  label: string
  rows?: number
}>(), { rows: 6 })
</script>

<template>
  <div class="panel overflow-hidden" role="status" aria-busy="true" :aria-label="label">
    <span class="sr-only">{{ label }}…</span>
    <div class="flex flex-wrap items-center gap-2 border-b border-border px-3.5 py-3">
      <Skeleton class="h-8 w-full rounded-md sm:w-[250px]" />
      <Skeleton class="h-8 w-24 rounded-md" />
    </div>
    <div class="flex h-8 items-center gap-4 border-b border-border bg-surface-subtle px-3.5">
      <Skeleton v-for="n in 5" :key="`head-${n}`" class="h-2.5 flex-1" />
    </div>
    <div
      v-for="row in rows"
      :key="`row-${row}`"
      class="flex items-center gap-4 border-b border-border px-3.5 py-3 last:border-b-0"
    >
      <Skeleton class="h-3 w-1/4" />
      <Skeleton class="h-2.5 flex-1" />
      <Skeleton class="h-2.5 flex-1" />
      <Skeleton class="h-2.5 w-16 shrink-0" />
      <Skeleton class="h-5 w-20 shrink-0 rounded-full" />
    </div>
  </div>
</template>
