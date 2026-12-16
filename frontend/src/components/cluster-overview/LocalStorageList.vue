<script setup lang="ts">
import { HardDrive } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { formatBytes, formatPercent } from '@/lib/format'
import { barStyle, type StorageDisplay } from './overview-utils'

defineProps<{ items: StorageDisplay[] }>()
</script>

<template>
  <div v-if="items.length" class="space-y-1.5">
    <div
      v-for="item in items"
      :key="`${item.storage.key}:${item.storage.nodes.join(',')}`"
      class="min-w-0 rounded-md border border-border/70 bg-surface-subtle/60 p-1.5"
      :data-storage-key="item.storage.key"
      :data-storage-shared="item.storage.shared"
    >
      <div class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[10px]">
        <HardDrive class="size-3 shrink-0 text-warning" aria-hidden="true" />
        <span class="min-w-0 break-words font-medium">{{ item.storage.name }}</span>
        <span class="break-all font-mono text-[9px] text-muted-foreground">{{ item.storage.key }}</span>
        <Badge variant="secondary" class="px-1 py-0 text-[9px] uppercase">{{ item.storage.type || '未知类型' }}</Badge>
        <Badge v-if="!item.storage.configured" variant="warning" class="px-1 py-0 text-[9px]">未配置 · 不用于创建</Badge>
        <span class="ml-auto shrink-0 font-semibold tabular-nums" :class="(item.usedRatio ?? 0) > 0.9 ? 'text-danger' : ''">{{ formatPercent(item.usedRatio) }}</span>
      </div>
      <div class="mt-1 h-1 overflow-hidden rounded-full bg-muted">
        <div class="h-full rounded-full" :class="(item.usedRatio ?? 0) > 0.9 ? 'bg-danger' : 'bg-warning'" :style="barStyle(item.usedRatio)" />
      </div>
      <div class="mt-0.5 break-words text-[9px] leading-4 text-muted-foreground">
        {{ formatBytes(item.storage.used) }} / {{ formatBytes(item.storage.total) }}（余 {{ formatBytes(item.remaining) }}）
      </div>
      <div class="mt-0.5 flex flex-wrap items-center gap-1 text-[9px] leading-4">
        <Badge :variant="item.availabilityBadgeVariant" class="px-1 py-0 text-[9px]">{{ item.availabilityBadgeLabel }}</Badge>
        <span v-if="item.unavailableNodes.length" class="break-words text-warning">不可用 / 离线：{{ item.unavailableNodes.join('、') }}</span>
        <span v-else-if="!item.availableNodes.length" class="text-warning">当前不可用</span>
      </div>
      <p v-if="item.storage.configured && !item.availableNodes.length" class="mt-0.5 text-[9px] leading-4 text-warning">
        {{ item.availabilityState === 'fresh' ? '当前不可用于创建虚拟机' : item.availabilityState === 'stale' ? '上次采样不可用于创建，请刷新确认' : '可用状态未知，请刷新确认' }}
      </p>
    </div>
  </div>
  <span v-else class="text-muted-foreground">—</span>
</template>
