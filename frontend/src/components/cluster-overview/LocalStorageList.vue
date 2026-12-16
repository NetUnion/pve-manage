<script setup lang="ts">
import { HardDrive } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { formatBytes, formatPercent } from '@/lib/format'
import { barStyle, type StorageDisplay } from './overview-utils'

defineProps<{ items: StorageDisplay[] }>()

function availabilityBadge(item: StorageDisplay) {
  if (item.availabilityState === 'unknown') return { label: '采样未知', variant: 'secondary' as const }
  if (item.availabilityState === 'stale') return { label: item.availableNodes.length ? '采样过期' : '不可用', variant: 'warning' as const }
  if (!item.availableNodes.length) return { label: '不可用', variant: 'warning' as const }
  if (item.unavailableNodes.length) return { label: '部分不可用', variant: 'warning' as const }
  return null
}
</script>

<template>
  <div v-if="items.length" class="max-h-36 space-y-1 overflow-y-auto pr-0.5" data-local-storage-list>
    <div
      v-for="item in items"
      :key="`${item.storage.key}:${item.storage.nodes.join(',')}`"
      class="min-w-0 rounded-md border border-border/70 bg-surface-subtle/60 p-1"
      :data-storage-key="item.storage.key"
      :data-storage-shared="item.storage.shared"
    >
      <div class="flex h-4 min-w-0 items-center gap-1 overflow-hidden whitespace-nowrap text-[10px] leading-3">
        <HardDrive class="size-3 shrink-0 text-warning" aria-hidden="true" />
        <span class="flex min-w-0 flex-1 items-baseline gap-1 overflow-hidden">
          <span class="min-w-0 flex-1 truncate font-medium" :title="item.storage.name">{{ item.storage.name }}</span>
          <span class="max-w-16 min-w-0 shrink truncate font-mono text-[9px] text-muted-foreground" :title="item.storage.key">{{ item.storage.key }}</span>
        </span>
        <Badge variant="secondary" class="shrink-0 px-1 py-0 text-[9px] leading-3 uppercase">{{ item.storage.type || '未知类型' }}</Badge>
        <Badge v-if="item.storage.configured && availabilityBadge(item)" :variant="availabilityBadge(item)!.variant" class="shrink-0 px-1 py-0 text-[9px] leading-3">{{ availabilityBadge(item)!.label }}</Badge>
        <span class="shrink-0 font-semibold tabular-nums" :class="(item.usedRatio ?? 0) > 0.9 ? 'text-danger' : ''">{{ formatPercent(item.usedRatio) }}</span>
      </div>
      <div class="mt-1 flex h-3 min-w-0 items-center gap-1.5 text-[9px] leading-3">
        <div class="h-1 min-w-4 flex-1 overflow-hidden rounded-full bg-muted">
          <div class="h-full rounded-full" :class="(item.usedRatio ?? 0) > 0.9 ? 'bg-danger' : 'bg-warning'" :style="barStyle(item.usedRatio)" />
        </div>
        <span class="shrink-0 whitespace-nowrap tabular-nums text-muted-foreground">
          {{ formatBytes(item.storage.used) }} / {{ formatBytes(item.storage.total) }}（余 {{ formatBytes(item.remaining) }}）
        </span>
      </div>
      <div v-if="!item.storage.configured || item.unavailableNodes.length || !item.availableNodes.length" class="mt-0.5 flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[9px] leading-3 text-warning">
        <Badge v-if="!item.storage.configured" variant="warning" class="shrink-0 px-1 py-0 text-[9px] leading-3">未配置 · 不用于创建</Badge>
        <span v-if="item.unavailableNodes.length" class="break-words">不可用 / 离线：{{ item.unavailableNodes.join('、') }}</span>
        <span v-else-if="!item.availableNodes.length">当前不可用</span>
        <span v-if="item.storage.configured && !item.availableNodes.length">
          {{ item.availabilityState === 'fresh' ? '当前不可用于创建虚拟机' : item.availabilityState === 'stale' ? '上次采样不可用于创建，请刷新确认' : '可用状态未知，请刷新确认' }}
        </span>
      </div>
    </div>
  </div>
  <span v-else class="text-muted-foreground">—</span>
</template>
