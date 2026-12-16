<script setup lang="ts">
import { computed } from 'vue'
import { HardDrive, Network } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import MiniTrend from './MiniTrend.vue'
import { formatBytes, formatPercent } from '@/lib/format'
import type { SampleState } from '@/lib/cluster-capacity'
import type { NodeOverview, StorageOverview } from '@/lib/types'

const props = defineProps<{
  storage: StorageOverview
  nodes: NodeOverview[]
  nodesState: SampleState
  storageState: SampleState
  now: number
}>()

const usedRatio = computed(() => props.storage.total && props.storage.used !== null
  ? props.storage.used / props.storage.total
  : null)
const remaining = computed(() => props.storage.total !== null && props.storage.used !== null
  ? Math.max(0, props.storage.total - props.storage.used)
  : null)
const onlineNodes = computed(() => new Set(props.nodes.filter((node) => node.status === 'online').map((node) => node.name)))
const availableNodes = computed(() => props.storage.available_nodes.filter((node) => onlineNodes.value.has(node)))
const unavailableNodes = computed(() => {
  const available = new Set(availableNodes.value)
  return props.storage.nodes.filter((node) => !available.has(node))
})
const availabilityState = computed<SampleState>(() => {
  if (props.nodesState === 'unknown' || props.storageState === 'unknown') return 'unknown'
  if (props.nodesState === 'stale' || props.storageState === 'stale') return 'stale'
  return 'fresh'
})
const availabilityBadgeLabel = computed(() => {
  const available = availableNodes.value.length > 0
  if (availabilityState.value === 'unknown') return '可用节点采样未知'
  if (availabilityState.value === 'stale') return available ? '上次采样有可用节点' : '上次采样无可用节点'
  return available ? '当前有可用节点' : '当前无可用节点'
})
const availabilityBadgeVariant = computed<'success' | 'warning' | 'secondary'>(() => {
  if (availabilityState.value === 'unknown') return 'secondary'
  if (availabilityState.value === 'stale') return 'warning'
  return availableNodes.value.length ? 'success' : 'warning'
})
const availableNodesLabel = computed(() => availabilityState.value === 'unknown'
  ? '可用节点（采样未知）'
  : availabilityState.value === 'stale' ? '上次采样可用节点' : '当前可用节点')
const availableNodesText = computed(() => availableNodes.value.length
  ? availableNodes.value.join('、')
  : availabilityState.value === 'unknown' ? '未知' : '暂无')
const availableNodesClass = computed(() => {
  if (availabilityState.value === 'fresh') return availableNodes.value.length ? 'text-success' : 'text-warning'
  return availabilityState.value === 'stale' ? 'text-warning' : 'text-muted-foreground'
})
const trendSeries = computed(() => [{
  key: 'used', label: '已用', color: 'var(--warning)', points: props.storage.history.map((point) => ({ at: point.at, value: point.used_ratio })),
}])
</script>

<template>
  <article class="min-w-0 rounded-xl border border-border bg-card p-4 shadow-xs" :data-storage-key="storage.key" :data-storage-shared="storage.shared">
    <div class="flex flex-wrap items-start gap-3">
      <div class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-warning/15 bg-warning-surface/55 text-warning">
        <Network v-if="storage.shared" class="size-4" :stroke-width="1.7" />
        <HardDrive v-else class="size-4" :stroke-width="1.7" />
      </div>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-1.5">
          <Badge :variant="storage.shared ? 'info' : 'secondary'" class="shrink-0 px-2 py-0 text-[11px]">{{ storage.shared ? '共享存储' : '本地存储' }}</Badge>
          <h4 class="min-w-32 break-all text-sm font-semibold tracking-[-0.015em]">{{ storage.name }}</h4>
          <Badge variant="secondary" class="px-1.5 py-0 font-mono text-[10px]">{{ storage.key }}</Badge>
        </div>
        <div class="mt-2 flex flex-wrap gap-1.5">
          <Badge variant="secondary" class="px-2 py-0 text-[10px] uppercase">{{ storage.type || '未知类型' }}</Badge>
          <Badge :variant="storage.configured ? 'secondary' : 'warning'" class="px-2 py-0 text-[10px]">{{ storage.configured ? '平台已配置' : '未配置 · 不用于创建' }}</Badge>
          <Badge v-if="storage.configured" :variant="availabilityBadgeVariant" class="px-2 py-0 text-[10px]">{{ availabilityBadgeLabel }}</Badge>
        </div>
      </div>
      <div class="shrink-0 text-right">
        <div class="text-lg font-semibold leading-none tabular-nums" :class="(usedRatio ?? 0) > 0.9 ? 'text-danger' : ''">{{ formatPercent(usedRatio) }}</div>
        <div class="mt-1 text-[10px] text-muted-foreground">实际已用</div>
      </div>
    </div>

    <dl :class="['mt-4 grid gap-3 rounded-lg border px-3 py-2.5 text-[11px] sm:grid-cols-2', availableNodes.length ? 'border-border bg-surface-subtle' : 'border-warning/25 bg-warning-surface/60']">
      <div class="min-w-0">
        <dt class="text-muted-foreground">所属节点（配置范围）</dt>
        <dd class="mt-1 break-words font-medium text-foreground">{{ storage.nodes.length ? storage.nodes.join('、') : '无可见节点' }}</dd>
      </div>
      <div class="min-w-0">
        <dt class="text-muted-foreground">{{ availableNodesLabel }}</dt>
        <dd class="mt-1 break-words font-medium" :class="availableNodesClass">{{ availableNodesText }}</dd>
        <p v-if="storage.configured && !availableNodes.length" class="mt-1 font-medium text-warning">{{ availabilityState === 'fresh' ? '当前不可用于创建虚拟机' : availabilityState === 'stale' ? '上次采样不可用于创建，请刷新确认' : '可用状态未知，请刷新确认' }}</p>

      </div>
      <div v-if="unavailableNodes.length" class="text-warning sm:col-span-2">不可用 / 离线：{{ unavailableNodes.join('、') }}</div>
    </dl>

    <div class="mt-4 grid gap-4 sm:grid-cols-[minmax(0,1fr)_minmax(180px,0.8fr)] sm:items-start">
      <div class="min-w-0">
        <div class="flex items-baseline justify-between gap-3 text-[11px]">
          <span class="text-muted-foreground"><span class="font-medium tabular-nums text-foreground">{{ formatBytes(storage.used) }}</span> / {{ formatBytes(storage.total) }}</span>
          <span class="shrink-0 text-muted-foreground">剩余 <span class="font-medium tabular-nums text-foreground">{{ formatBytes(remaining) }}</span></span>
        </div>
        <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-muted">
          <div class="h-full rounded-full" :class="(usedRatio ?? 0) > 0.9 ? 'bg-danger' : 'bg-warning'" :style="{ width: `${Math.max(0, Math.min(1, usedRatio ?? 0)) * 100}%` }" />
        </div>
      </div>
      <div class="min-w-0 rounded-lg bg-surface-subtle px-3 py-2.5">
        <MiniTrend :label="`${storage.name} 存储使用率`" :series="trendSeries" :now="now" />
      </div>
    </div>
  </article>
</template>
