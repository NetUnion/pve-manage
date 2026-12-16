<script setup lang="ts">
import { HardDrive, Network } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import MiniTrend from './MiniTrend.vue'
import type { StorageDisplay } from './overview-utils'
import type { ClusterOverviewRange } from '@/lib/types'

defineProps<{
  item: StorageDisplay
  now: number
  range: ClusterOverviewRange
}>()
</script>

<template>
  <section
    class="min-w-0 rounded-lg border border-border bg-card p-3"
    :data-storage-trend-key="item.storage.key"
    :data-storage-trend-node="item.storage.shared ? '' : item.storage.nodes[0]"
  >
    <header class="mb-2 flex min-w-0 flex-wrap items-center gap-1.5">
      <Network v-if="item.storage.shared" class="size-3.5 shrink-0 text-warning" aria-hidden="true" />
      <HardDrive v-else class="size-3.5 shrink-0 text-warning" aria-hidden="true" />
      <h4 class="break-words text-xs font-semibold">{{ item.storage.name }}</h4>
      <span class="break-all font-mono text-[10px] text-muted-foreground">{{ item.storage.key }}</span>
      <Badge :variant="item.availabilityBadgeVariant" class="px-1.5 py-0 text-[9px]">{{ item.availabilityBadgeLabel }}</Badge>
    </header>
    <MiniTrend :label="`${item.storage.name} 存储使用率`" :series="item.trendSeries" :now="now" :range="range" />
    <dl class="mt-3 grid gap-2 border-t border-border pt-2 text-[10px] leading-4 sm:grid-cols-2">
      <div class="min-w-0">
        <dt class="text-muted-foreground">所属节点（配置范围）</dt>
        <dd class="mt-0.5 break-words font-medium">{{ item.storage.nodes.length ? item.storage.nodes.join('、') : '无可见节点' }}</dd>
      </div>
      <div class="min-w-0">
        <dt class="text-muted-foreground">{{ item.availableNodesLabel }}</dt>
        <dd class="mt-0.5 break-words font-medium" :class="item.availableNodesClass">{{ item.availableNodesText }}</dd>
      </div>
      <div v-if="item.unavailableNodes.length" class="text-warning sm:col-span-2">不可用 / 离线：{{ item.unavailableNodes.join('、') }}</div>
    </dl>
    <p v-if="item.storage.configured && !item.availableNodes.length" class="mt-1 text-[10px] font-medium leading-4 text-warning">
      {{ item.availabilityState === 'fresh' ? '当前不可用于创建虚拟机' : item.availabilityState === 'stale' ? '上次采样不可用于创建，请刷新确认' : '可用状态未知，请刷新确认' }}
    </p>
  </section>
</template>
