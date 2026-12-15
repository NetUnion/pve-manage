<script setup lang="ts">
import { computed } from 'vue'
import { ArrowDown, ArrowUp, ArrowUpDown } from '@lucide/vue'
import type { AdminVmSortDir, AdminVmSortKey } from './types'

const props = withDefaults(defineProps<{
  label: string
  column: AdminVmSortKey
  activeKey: AdminVmSortKey
  dir: AdminVmSortDir
  align?: 'left' | 'right'
  title?: string
}>(), { align: 'left' })

const emit = defineEmits<{ sort: [column: AdminVmSortKey] }>()

const active = computed(() => props.activeKey === props.column)
const icon = computed(() => (!active.value ? ArrowUpDown : props.dir === 'asc' ? ArrowUp : ArrowDown))
const directionLabel = computed(() => (props.dir === 'asc' ? '当前升序' : '当前降序'))
</script>

<template>
  <button
    type="button"
    :title="title ?? `按${label}排序`"
    :aria-label="`按${label}排序${active ? `，${directionLabel}` : ''}`"
    :class="[
      'group/sort -mx-1 inline-flex w-full items-center gap-1 rounded px-1 py-0.5 text-[11px] font-medium transition-colors',
      align === 'right' ? 'justify-end' : 'justify-start',
      active ? 'text-foreground' : 'text-muted-foreground hover:text-foreground',
    ]"
    @click="emit('sort', column)"
  >
    <span>{{ label }}</span>
    <component
      :is="icon"
      :class="[
        'size-3 shrink-0 transition-opacity',
        active ? 'text-primary' : 'text-muted-foreground/50 group-hover/sort:text-muted-foreground',
      ]"
      :stroke-width="2"
      aria-hidden="true"
    />
  </button>
</template>
