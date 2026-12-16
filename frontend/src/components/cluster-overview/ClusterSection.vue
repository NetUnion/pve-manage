<script setup lang="ts">
import { computed } from 'vue'
import { Box, Clock3, HardDrive, Server } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import NodeOverviewTable from './NodeOverviewTable.vue'
import StorageOverviewTable from './StorageOverviewTable.vue'
import { formatBytes, formatDateTime } from '@/lib/format'
import { NODE_SAMPLE_STALE_AFTER, STORAGE_SAMPLE_STALE_AFTER, sampleState, type SampleState } from '@/lib/cluster-capacity'
import type { ClusterOverviewCluster, ClusterOverviewRange, StorageOverview } from '@/lib/types'

const props = defineProps<{
  cluster: ClusterOverviewCluster
  now: number
  range: ClusterOverviewRange
}>()

const nodesState = computed(() => sampleState(props.cluster.nodes_at, NODE_SAMPLE_STALE_AFTER, props.now))
const storageState = computed(() => sampleState(props.cluster.storage_at, STORAGE_SAMPLE_STALE_AFTER, props.now))
const onlineCount = computed(() => props.cluster.nodes.filter((node) => node.status === 'online').length)
const vmCount = computed(() => {
  let total = 0
  for (const node of props.cluster.nodes) {
    if (node.vm_count === null) return null
    total += node.vm_count
  }
  return total
})
const cpuCount = computed(() => {
  let total = 0
  for (const node of props.cluster.nodes) {
    if (node.cpus === null) return null
    total += node.cpus
  }
  return total
})
const memoryTotal = computed(() => {
  let total = 0
  for (const node of props.cluster.nodes) {
    if (node.mem_total === null) return null
    total += node.mem_total
  }
  return total
})
const storageGroups = computed(() => {
  const local = new Map<string, StorageOverview[]>()
  const dedicated: StorageOverview[] = []
  const nodeNameSet = new Set(props.cluster.nodes.map((node) => node.name))
  for (const storage of props.cluster.storages) {
    if (!storage.shared && storage.nodes.length === 1 && nodeNameSet.has(storage.nodes[0])) {
      const nodeName = storage.nodes[0]
      const items = local.get(nodeName) ?? []
      items.push(storage)
      local.set(nodeName, items)
    } else {
      // Shared, multi-node, and orphaned local records all stay visible.
      dedicated.push(storage)
    }
  }
  return { local, dedicated }
})
const localStorages = computed(() => storageGroups.value.local)
const dedicatedStorages = computed(() => storageGroups.value.dedicated)
const localStorageCount = computed(() => {
  let count = 0
  for (const items of localStorages.value.values()) count += items.length
  return count
})

function stateLabel(kind: string, state: SampleState) {
  return `${kind}采样${state === 'fresh' ? '正常' : state === 'stale' ? '已过期' : '未知'}`
}

function stateVariant(state: SampleState) {
  return state === 'fresh' ? 'success' as const : state === 'stale' ? 'warning' as const : 'secondary' as const
}
</script>

<template>
  <section class="overflow-hidden rounded-xl border border-border bg-surface-subtle/45 shadow-xs" :aria-labelledby="`cluster-${cluster.key}`">
    <header class="flex flex-wrap items-center justify-between gap-x-5 gap-y-2 border-b border-border bg-card px-3 py-3 sm:px-4">
      <div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1.5">
        <span class="flex size-7 shrink-0 items-center justify-center rounded-md border border-primary/15 bg-primary/5 text-primary"><Server class="size-3.5" :stroke-width="1.7" /></span>
        <h2 :id="`cluster-${cluster.key}`" class="break-words text-base font-semibold tracking-[-0.025em]">{{ cluster.name }}</h2>
        <span class="rounded border border-border bg-surface-subtle px-1.5 py-0.5 font-mono text-[9px] text-muted-foreground">{{ cluster.key }}</span>
        <Badge :variant="stateVariant(nodesState)" class="px-1.5 py-0 text-[9px]" :title="`最后成功节点采样：${cluster.nodes_at || '未知'}；超过 90 秒视为过期`">
          <Clock3 class="size-2.5" />{{ stateLabel('节点', nodesState) }}<span class="tabular-nums">· {{ formatDateTime(cluster.nodes_at) }}</span>
        </Badge>
        <Badge :variant="stateVariant(storageState)" class="px-1.5 py-0 text-[9px]" :title="`最后成功存储采样：${cluster.storage_at || '未知'}；超过 180 秒视为过期`">
          <Clock3 class="size-2.5" />{{ stateLabel('存储', storageState) }}<span class="tabular-nums">· {{ formatDateTime(cluster.storage_at) }}</span>
        </Badge>
      </div>
      <dl class="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1">
        <div class="flex items-baseline gap-1.5">
          <dt class="text-[9px] text-muted-foreground">{{ nodesState === 'stale' ? '上次采样在线' : nodesState === 'unknown' ? '在线节点（采样未知）' : '在线节点' }}</dt>
          <dd class="text-xs font-semibold tabular-nums">{{ nodesState === 'unknown' ? '—' : onlineCount }} <span class="text-[9px] font-normal text-muted-foreground">/ {{ cluster.nodes.length || '—' }}</span></dd>
        </div>
        <div class="flex items-baseline gap-1.5"><dt class="text-[9px] text-muted-foreground">QEMU VM</dt><dd class="text-xs font-semibold tabular-nums">{{ vmCount ?? '—' }}</dd></div>
        <div class="flex items-baseline gap-1.5"><dt class="text-[9px] text-muted-foreground">逻辑 CPU</dt><dd class="text-xs font-semibold tabular-nums">{{ cpuCount ?? '—' }} <span class="text-[9px] font-normal text-muted-foreground">核</span></dd></div>
        <div class="flex items-baseline gap-1.5"><dt class="text-[9px] text-muted-foreground">物理内存</dt><dd class="text-xs font-semibold tabular-nums">{{ formatBytes(memoryTotal) }}</dd></div>
      </dl>
    </header>

    <div class="space-y-3 p-2 sm:p-3">
      <section v-if="cluster.nodes.length" :aria-label="`${cluster.name} 计算节点与本地存储`">
        <div class="mb-1.5 flex flex-wrap items-center justify-between gap-1 px-0.5">
          <h3 class="flex items-center gap-1.5 text-xs font-semibold"><Box class="size-3.5 text-primary" />计算节点与本地存储 <span class="font-normal text-muted-foreground">{{ cluster.nodes.length }} 节点 · {{ localStorageCount }} 本地存储</span></h3>
          <span class="hidden text-[9px] text-muted-foreground sm:inline">实际使用与平台静态分配互不作为对方口径</span>
        </div>
        <NodeOverviewTable :cluster-key="cluster.key" :nodes="cluster.nodes" :all-nodes="cluster.nodes" :local-storages="localStorages" :nodes-state="nodesState" :storage-state="storageState" :now="now" :range="range" />
      </section>

      <section v-if="dedicatedStorages.length" :aria-label="`${cluster.name} 专用与共享存储`" data-testid="dedicated-storage-section">
        <div class="mb-1.5 flex flex-wrap items-center justify-between gap-1 px-0.5">
          <h3 class="flex items-center gap-1.5 text-xs font-semibold"><HardDrive class="size-3.5 text-warning" />专用 / 共享存储 <span class="font-normal text-muted-foreground">{{ dedicatedStorages.length }}</span></h3>
          <span class="hidden text-[9px] text-muted-foreground sm:inline">共享存储每集群仅展示与计数一次；孤立本地存储也在此保留</span>
        </div>
        <StorageOverviewTable :cluster-key="cluster.key" :storages="dedicatedStorages" :nodes="cluster.nodes" :nodes-state="nodesState" :storage-state="storageState" :now="now" :range="range" />
      </section>

      <div v-if="!cluster.nodes.length && !cluster.storages.length" class="rounded-lg border border-dashed border-border bg-card px-4 py-8 text-center text-xs text-muted-foreground">当前集群没有可见节点或存储</div>
    </div>
  </section>
</template>
