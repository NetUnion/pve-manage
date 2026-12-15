<script setup lang="ts">
import { Skeleton } from '@/components/ui/skeleton'
</script>

<template>
  <div role="status" aria-live="polite" class="flex min-w-0 flex-col gap-5">
    <span class="sr-only">正在加载虚拟机详情</span>

    <div class="border-b border-border pb-6">
      <div class="flex flex-wrap gap-2">
        <Skeleton class="h-5 w-20 rounded-full" />
        <Skeleton class="h-5 w-16 rounded-full" />
      </div>
      <Skeleton class="mt-4 h-8 w-full max-w-xl" />
      <div class="mt-4 flex flex-wrap gap-x-5 gap-y-2">
        <Skeleton class="h-3.5 w-20" />
        <Skeleton class="h-3.5 w-24" />
        <Skeleton class="h-3.5 w-28" />
        <Skeleton class="h-3.5 w-24" />
      </div>
    </div>

    <div class="grid min-w-0 gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <div v-for="card in 4" :key="card" class="panel min-w-0 p-4 sm:p-5">
        <Skeleton class="h-7 w-28" />
        <Skeleton class="mt-4 h-7 w-28" />
        <Skeleton class="mt-3 h-3.5 w-40 max-w-full" />
      </div>
    </div>

    <div class="panel min-w-0 overflow-hidden">
      <div class="flex flex-col gap-3 border-b border-border px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-5">
        <div>
          <Skeleton class="h-4 w-24" />
          <Skeleton class="mt-2 h-3 w-44 max-w-full" />
        </div>
        <Skeleton class="h-7 w-36" />
      </div>
      <div class="grid min-w-0 xl:grid-cols-2">
        <div v-for="panel in 2" :key="panel" class="min-w-0 p-4 sm:p-5">
          <div class="flex items-center justify-between gap-3">
            <Skeleton class="h-3.5 w-20" />
            <Skeleton class="h-3 w-32" />
          </div>
          <Skeleton class="mt-3 h-48 w-full sm:h-56" />
        </div>
      </div>
    </div>

    <div class="grid min-w-0 gap-4 sm:gap-5 md:grid-cols-2 xl:grid-cols-3">
      <div
        v-for="panel in 3"
        :key="panel"
        :class="['panel min-w-0 p-4 sm:p-5', panel === 3 ? 'md:col-span-2 xl:col-span-1' : '']"
      >
        <Skeleton class="h-4 w-24" />
        <div v-for="row in 5" :key="row" class="mt-4 flex items-center justify-between gap-4">
          <Skeleton class="h-3 w-16" />
          <Skeleton class="h-3 w-32 max-w-[55%]" />
        </div>
      </div>
    </div>

    <div class="panel min-w-0 overflow-hidden">
      <div class="border-b border-border px-4 py-4 sm:px-5">
        <Skeleton class="h-4 w-20" />
        <Skeleton class="mt-2 h-3 w-36 max-w-full" />
      </div>
      <div class="flex flex-col gap-3 p-4 sm:p-5">
        <Skeleton class="h-20 w-full" />
        <Skeleton class="h-20 w-full" />
      </div>
    </div>
  </div>
</template>
