<script setup lang="ts">
import { computed } from 'vue'
import { ChevronDown, Search, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { powerFilterOptions, syncFilterOptions, type PowerFilter, type SyncFilter } from './filters'

const props = defineProps<{
  resultCount: number
  totalCount: number
}>()

const search = defineModel<string>('search', { default: '' })
const power = defineModel<PowerFilter>('power', { default: 'all' })
const sync = defineModel<SyncFilter>('sync', { default: 'all' })

const hasActiveFilters = computed(() =>
  search.value.trim() !== '' || power.value !== 'all' || sync.value !== 'all',
)

const countLabel = computed(() =>
  hasActiveFilters.value
    ? `筛选结果 ${props.resultCount} / ${props.totalCount} 台`
    : `${props.totalCount} 台虚拟机`,
)

function clearFilters() {
  search.value = ''
  power.value = 'all'
  sync.value = 'all'
}
</script>

<template>
  <div class="flex flex-col gap-3 min-[1200px]:flex-row min-[1200px]:items-center min-[1200px]:justify-between">
    <div class="flex min-w-0 flex-1 flex-col gap-2.5 sm:flex-row sm:items-center">
      <div class="relative w-full min-w-0 sm:w-64 sm:shrink-0 min-[1200px]:w-72">
        <Search class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" :stroke-width="1.8" aria-hidden="true" />
        <Input
          v-model="search"
          type="text"
          inputmode="search"
          autocomplete="off"
          spellcheck="false"
          enterkeyhint="search"
          aria-label="搜索虚拟机名称、IP、VMID 或所有者"
          placeholder="搜索名称 / IP / VMID / 所有者"
          class="h-9 pl-9 pr-9"
          @keydown.esc="search = ''"
        />
        <button
          v-if="search"
          type="button"
          aria-label="清除搜索"
          class="absolute right-1.5 top-1/2 flex size-6 -translate-y-1/2 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-surface-hover hover:text-foreground"
          @click="search = ''"
        >
          <X class="size-3.5" />
        </button>
      </div>

      <div class="grid grid-cols-2 gap-2 sm:flex sm:items-center">
        <div class="relative">
          <select
            v-model="power"
            aria-label="按电源状态筛选"
            class="h-9 w-full appearance-none rounded-md border border-input bg-card pl-3 pr-8 text-[13px] text-foreground shadow-xs transition-colors hover:bg-surface-hover focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none sm:w-auto"
          >
            <option v-for="option in powerFilterOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <ChevronDown class="pointer-events-none absolute right-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
        </div>

        <div class="relative">
          <select
            v-model="sync"
            aria-label="按同步状态筛选"
            class="h-9 w-full appearance-none rounded-md border border-input bg-card pl-3 pr-8 text-[13px] text-foreground shadow-xs transition-colors hover:bg-surface-hover focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 focus-visible:outline-none sm:w-auto"
          >
            <option v-for="option in syncFilterOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <ChevronDown class="pointer-events-none absolute right-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
        </div>
      </div>
    </div>

    <div class="flex shrink-0 items-center justify-between gap-2 min-[1200px]:justify-end">
      <span class="tabular-nums text-[12px] text-muted-foreground" aria-live="polite">{{ countLabel }}</span>
      <Button
        v-if="hasActiveFilters"
        variant="ghost"
        size="sm"
        class="h-7 px-2 text-[12px]"
        @click="clearFilters"
      >
        清除筛选
      </Button>
    </div>
  </div>
</template>
