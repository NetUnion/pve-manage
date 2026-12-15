<script setup lang="ts">
import { Skeleton } from '@/components/ui/skeleton'
</script>

<template>
  <div role="status" aria-live="polite" class="flex flex-col gap-3">
    <span class="sr-only">正在加载虚拟机列表</span>

    <div class="flex flex-col gap-2.5 min-[1200px]:flex-row min-[1200px]:items-center min-[1200px]:justify-between">
      <div class="flex flex-col gap-2.5 sm:flex-row sm:items-center">
        <Skeleton class="h-9 w-full sm:w-64 min-[1200px]:w-72" />
        <div class="grid grid-cols-2 gap-2 sm:flex">
          <Skeleton class="h-9 w-full sm:w-28" />
          <Skeleton class="h-9 w-full sm:w-36" />
        </div>
      </div>
      <Skeleton class="hidden h-4 w-24 min-[1200px]:block" />
    </div>

    <div class="panel hidden min-w-0 overflow-hidden min-[1200px]:block">
      <div class="flex items-center gap-4 border-b border-border bg-surface-subtle/60 px-4 py-3.5">
        <Skeleton class="h-3 w-24" />
        <Skeleton class="h-3 w-12" />
        <Skeleton class="h-3 w-12" />
        <Skeleton class="h-3 w-16" />
        <Skeleton class="h-3 w-16" />
        <Skeleton class="ml-auto h-3 w-20" />
      </div>
      <div v-for="row in 5" :key="row" class="flex items-start gap-4 border-b border-border px-4 py-4 last:border-b-0">
        <div class="w-[24%] min-w-0 space-y-2">
          <Skeleton class="h-3.5 w-3/4" />
          <Skeleton class="h-2.5 w-1/3" />
        </div>
        <div class="flex w-[13%] flex-col gap-1.5">
          <Skeleton class="h-4 w-16 rounded-full" />
          <Skeleton class="h-4 w-16 rounded-full" />
        </div>
        <div class="w-[14%] min-w-0 space-y-2">
          <Skeleton class="h-3 w-20" />
          <Skeleton class="h-2.5 w-16" />
        </div>
        <div class="w-[15%] min-w-0 space-y-2">
          <Skeleton class="h-3 w-20" />
          <Skeleton class="h-2.5 w-16" />
        </div>
        <div class="w-[16%] min-w-0">
          <Skeleton class="h-3 w-24" />
        </div>
        <div class="min-w-0 flex-1 space-y-2">
          <Skeleton class="h-2.5 w-full max-w-[7rem]" />
          <Skeleton class="h-2.5 w-full max-w-[7rem]" />
          <Skeleton class="h-2.5 w-24" />
        </div>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2 min-[1200px]:hidden">
      <div v-for="card in 3" :key="card" class="panel space-y-3 p-4">
        <Skeleton class="h-4 w-2/3" />
        <Skeleton class="h-3 w-1/2" />
        <div class="flex gap-1.5">
          <Skeleton class="h-4 w-16 rounded-full" />
          <Skeleton class="h-4 w-16 rounded-full" />
        </div>
        <div class="grid grid-cols-2 gap-x-4 gap-y-3 border-t border-border pt-3">
          <div class="space-y-1.5">
            <Skeleton class="h-2.5 w-10" />
            <Skeleton class="h-3 w-24" />
          </div>
          <div class="space-y-1.5">
            <Skeleton class="h-2.5 w-10" />
            <Skeleton class="h-3 w-24" />
          </div>
          <div class="col-span-2 space-y-1.5">
            <Skeleton class="h-2.5 w-10" />
            <Skeleton class="h-3 w-40" />
          </div>
        </div>
        <div class="space-y-2 border-t border-border pt-3">
          <Skeleton class="h-2.5 w-full" />
          <Skeleton class="h-2.5 w-full" />
          <Skeleton class="h-2.5 w-24" />
        </div>
      </div>
    </div>
  </div>
</template>
