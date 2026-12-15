<script setup lang="ts">
import { Skeleton } from '@/components/ui/skeleton'

const rows = Array.from({ length: 12 }, (_, index) => index)
</script>

<template>
  <div class="space-y-2.5" role="status" aria-busy="true" aria-label="正在加载管理员虚拟机数据">
    <span class="sr-only">正在加载管理员虚拟机数据…</span>

    <div class="panel grid grid-cols-2 gap-px overflow-hidden bg-border sm:grid-cols-3 xl:grid-cols-6">
      <div v-for="n in 6" :key="`tile-${n}`" class="bg-card px-3.5 py-3">
        <Skeleton class="h-3 w-20" />
        <Skeleton class="mt-2 h-5 w-16" />
        <Skeleton class="mt-2 h-2.5 w-full max-w-[120px]" />
      </div>
    </div>

    <div class="panel p-3.5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-3">
        <div>
          <Skeleton class="h-4 w-32" />
          <Skeleton class="mt-1.5 h-2.5 w-56 max-w-full" />
        </div>
        <Skeleton class="h-6 w-40 rounded-md" />
      </div>
      <div class="grid gap-2.5 lg:grid-cols-3">
        <div v-for="n in 3" :key="`chart-${n}`" class="rounded-lg border border-border bg-surface-subtle/40 p-3">
          <div class="flex items-start justify-between gap-3">
            <div class="space-y-1.5">
              <Skeleton class="h-3 w-20" />
              <Skeleton class="h-5 w-16" />
            </div>
            <div class="space-y-1.5">
              <Skeleton class="h-2.5 w-16" />
              <Skeleton class="h-2.5 w-16" />
            </div>
          </div>
          <Skeleton class="mt-3 h-28 w-full rounded-[3px]" />
        </div>
      </div>
    </div>

    <div class="panel overflow-hidden">
      <div class="flex flex-wrap items-center gap-2 border-b border-border px-3.5 py-3">
        <Skeleton class="h-8 w-full rounded-md sm:w-[250px]" />
        <Skeleton class="h-8 w-28 rounded-md" />
        <Skeleton class="h-8 w-28 rounded-md" />
      </div>
      <div class="overflow-hidden">
        <div class="flex h-8 items-center gap-4 border-b border-border bg-surface-subtle px-3.5">
          <Skeleton v-for="n in 8" :key="`head-${n}`" class="h-2.5 flex-1" />
        </div>
        <div v-for="row in rows" :key="`row-${row}`" class="flex items-center gap-4 border-b border-border px-3.5 py-2.5 last:border-b-0">
          <div class="w-[200px] shrink-0"><Skeleton class="h-3 w-4/5" /></div>
          <Skeleton class="h-2.5 flex-1" />
          <Skeleton class="h-2.5 flex-1" />
          <Skeleton class="h-2.5 w-16 shrink-0" />
          <Skeleton class="h-2.5 w-14 shrink-0" />
          <Skeleton class="h-2.5 w-20 shrink-0" />
        </div>
      </div>
    </div>
  </div>
</template>
