<script setup lang="ts">
import { computed } from 'vue'
import { Box, Clock3, HardDrive, Server } from '@lucide/vue'
import NodeOverviewCard from './NodeOverviewCard.vue'
import StorageOverviewCard from './StorageOverviewCard.vue'
import { formatBytes, formatDateTime } from '@/lib/format'
import { NODE_SAMPLE_STALE_AFTER, STORAGE_SAMPLE_STALE_AFTER, sampleState, type SampleState } from '@/lib/cluster-capacity'
import type { ClusterOverviewCluster } from '@/lib/types'

const props = defineProps<{
  cluster: ClusterOverviewCluster
  now: number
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

function stateLabel(kind: string, state: SampleState) {
  return `${kind}采样${state === 'fresh' ? '正常' : state === 'stale' ? '已过期' : '未知'}`
}

function stateClass(state: SampleState) {
  return state === 'fresh'
    ? 'border-success/15 bg-success-surface text-success'
    : state === 'stale'
      ? 'border-warning/20 bg-warning-surface text-warning'
      : 'border-border bg-surface-subtle text-muted-foreground'
}
</script>

<template>
  <section class="overflow-hidden rounded-2xl border border-border bg-surface-subtle/45 shadow-xs" :aria-labelledby="`cluster-${cluster.key}`">
    <header class="border-b border-border bg-card px-4 py-5 sm:px-5">
      <div class="flex flex-col gap-4 xl:flex-row xl:items-center xl:justify-between">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2.5">
            <span class="flex size-8 items-center justify-center rounded-lg border border-primary/15 bg-primary/5 text-primary"><Server class="size-4" :stroke-width="1.7" /></span>
            <h2 :id="`cluster-${cluster.key}`" class="truncate text-lg font-semibold tracking-[-0.025em]">{{ cluster.name }}</h2>
            <span class="rounded-md border border-border bg-surface-subtle px-2 py-0.5 font-mono text-[10px] text-muted-foreground">{{ cluster.key }}</span>
          </div>
          <div class="mt-3 flex flex-wrap gap-2 text-[10px]">
            <span :class="['inline-flex items-center gap-1.5 rounded-md border px-2 py-1', stateClass(nodesState)]" :title="`最后成功节点采样：${cluster.nodes_at || '未知'}；超过 90 秒视为过期`">
              <Clock3 class="size-3" />{{ stateLabel('节点', nodesState) }}<span class="tabular-nums">· {{ formatDateTime(cluster.nodes_at) }}</span>
            </span>
            <span :class="['inline-flex items-center gap-1.5 rounded-md border px-2 py-1', stateClass(storageState)]" :title="`最后成功存储采样：${cluster.storage_at || '未知'}；超过 180 秒视为过期`">
              <Clock3 class="size-3" />{{ stateLabel('存储', storageState) }}<span class="tabular-nums">· {{ formatDateTime(cluster.storage_at) }}</span>
            </span>
          </div>
        </div>
        <dl class="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-border bg-border sm:grid-cols-4">
          <div class="bg-surface-subtle px-3.5 py-2.5">
            <dt class="text-[9px] uppercase tracking-wider text-muted-foreground">{{ nodesState === 'stale' ? '上次采样在线' : nodesState === 'unknown' ? '在线节点（采样未知）' : '在线节点' }}</dt>
            <dd class="mt-1 text-sm font-semibold tabular-nums">{{ nodesState === 'unknown' ? '—' : onlineCount }} <span class="text-[10px] font-normal text-muted-foreground">/ {{ cluster.nodes.length || '—' }}</span></dd>
          </div>
          <div class="bg-surface-subtle px-3.5 py-2.5">
            <dt class="text-[9px] uppercase tracking-wider text-muted-foreground">QEMU VM</dt>
            <dd class="mt-1 text-sm font-semibold tabular-nums">{{ vmCount ?? '—' }}</dd>
          </div>
          <div class="bg-surface-subtle px-3.5 py-2.5">
            <dt class="text-[9px] uppercase tracking-wider text-muted-foreground">逻辑 CPU</dt>
            <dd class="mt-1 text-sm font-semibold tabular-nums">{{ cpuCount ?? '—' }} <span class="text-[10px] font-normal text-muted-foreground">核</span></dd>
          </div>
          <div class="bg-surface-subtle px-3.5 py-2.5">
            <dt class="text-[9px] uppercase tracking-wider text-muted-foreground">物理内存</dt>
            <dd class="mt-1 text-sm font-semibold tabular-nums">{{ formatBytes(memoryTotal) }}</dd>
          </div>
        </dl>
      </div>
    </header>

    <div class="space-y-5 p-3 sm:p-4">
      <section :aria-label="`${cluster.name} 计算节点`">
        <div class="mb-2.5 flex items-center justify-between px-1">
          <h3 class="flex items-center gap-2 text-xs font-semibold"><Box class="size-3.5 text-primary" />计算节点 <span class="font-normal text-muted-foreground">{{ cluster.nodes.length }}</span></h3>
          <span class="hidden text-[10px] text-muted-foreground sm:inline">实际使用与平台静态分配互不作为对方口径</span>
        </div>
        <div v-if="cluster.nodes.length" class="grid gap-3 2xl:grid-cols-2"><NodeOverviewCard v-for="node in cluster.nodes" :key="node.name" :node="node" :nodes-state="nodesState" :now="now" /></div>
        <div v-else class="rounded-xl border border-dashed border-border bg-card px-4 py-8 text-center text-xs text-muted-foreground">当前集群没有可见节点</div>
      </section>

      <section :aria-label="`${cluster.name} 存储资源`">
        <div class="mb-2.5 flex items-center justify-between px-1">
          <h3 class="flex items-center gap-2 text-xs font-semibold"><HardDrive class="size-3.5 text-warning" />存储资源 <span class="font-normal text-muted-foreground">{{ cluster.storages.length }}</span></h3>
          <span class="hidden text-[10px] text-muted-foreground sm:inline">共享存储每集群仅展示与计数一次</span>
        </div>
        <div v-if="cluster.storages.length" class="grid gap-3 2xl:grid-cols-2"><StorageOverviewCard v-for="(storage, index) in cluster.storages" :key="`${storage.key}:${storage.shared ? 'shared' : storage.nodes.join(',')}:${index}`" :storage="storage" :nodes="cluster.nodes" :nodes-state="nodesState" :storage-state="storageState" :now="now" /></div>

        <div v-else class="rounded-xl border border-dashed border-border bg-card px-4 py-8 text-center text-xs text-muted-foreground">当前集群没有可见存储</div>
      </section>
    </div>
  </section>
</template>
