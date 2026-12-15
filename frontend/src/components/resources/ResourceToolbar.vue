<script setup lang="ts">
import { computed } from 'vue'
import { FilterX, Search, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

const props = withDefaults(defineProps<{
  resultCount: number
  totalCount: number
  searchPlaceholder: string
  searchLabel: string
  unit?: string
  hasActiveFilters?: boolean
}>(), {
  unit: '条',
  hasActiveFilters: false,
})

const emit = defineEmits<{ clear: [] }>()
const search = defineModel<string>('search', { required: true })

const countLabel = computed(() =>
  props.hasActiveFilters
    ? `筛选结果 ${props.resultCount} / ${props.totalCount} ${props.unit}`
    : `${props.totalCount} ${props.unit}`,
)
</script>

<template>
  <div class="flex flex-col gap-3 border-b border-border px-3.5 py-3 lg:flex-row lg:items-center lg:justify-between">
    <div class="flex min-w-0 flex-1 flex-col gap-2.5 sm:flex-row sm:items-center">
      <div class="relative w-full min-w-0 sm:w-64 sm:shrink-0">
        <Search
          class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
          :stroke-width="1.8"
          aria-hidden="true"
        />
        <Input
          v-model="search"
          type="text"
          inputmode="search"
          autocomplete="off"
          spellcheck="false"
          enterkeyhint="search"
          :aria-label="searchLabel"
          :placeholder="searchPlaceholder"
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
      <slot name="filters" />
    </div>

    <div class="flex shrink-0 items-center justify-between gap-2 lg:justify-end">
      <span class="tabular-nums text-[12px] text-muted-foreground" aria-live="polite">{{ countLabel }}</span>
      <Button
        v-if="hasActiveFilters"
        variant="ghost"
        size="sm"
        class="h-7 px-2 text-[12px]"
        @click="emit('clear')"
      >
        <FilterX />清除筛选
      </Button>
    </div>
  </div>
</template>
