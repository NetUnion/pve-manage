<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Activity, Boxes, Database, RotateCw, Server } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ClusterSection from '@/components/cluster-overview/ClusterSection.vue'
import { useClusterOverview, useOverviewClock } from '@/composables/useClusterOverview'
import { NODE_SAMPLE_STALE_AFTER, sampleState } from '@/lib/cluster-capacity'
import type { ClusterOverviewRange } from '@/lib/types'

const ranges: ClusterOverviewRange[] = ['1h', '6h', '24h', '7d']
const range = ref<ClusterOverviewRange>('24h')
const selectedCluster = ref('all')
const now = useOverviewClock()
const { data, isPending, isFetching, isError, error, refetch } = useClusterOverview(true, range)

const clusters = computed(() => data.value?.clusters ?? [])
const visibleClusters = computed(() => selectedCluster.value === 'all'
  ? clusters.value
  : clusters.value.filter((cluster) => cluster.key === selectedCluster.value))
const nodes = computed(() => visibleClusters.value.flatMap((cluster) => cluster.nodes))
const storages = computed(() => visibleClusters.value.flatMap((cluster) => cluster.storages))
const hasClusters = computed(() => visibleClusters.value.length > 0)
const onlineSummary = computed(() => {
  if (!nodes.value.length) {
    return { value: null, total: null, label: '在线节点', caption: '暂无节点数据', state: 'unknown' as const }
  }
  const states = visibleClusters.value
    .filter((cluster) => cluster.nodes.length)
    .map((cluster) => sampleState(cluster.nodes_at, NODE_SAMPLE_STALE_AFTER, now.value))
  if (states.includes('unknown')) {
    return { value: null, total: nodes.value.length, label: '在线节点（采样未知）', caption: '节点采样未知，无法汇总在线数', state: 'unknown' as const }
  }
  const hasStale = states.includes('stale')
  return {
    value: nodes.value.filter((node) => node.status === 'online').length,
    total: nodes.value.length,
    label: hasStale ? '在线节点（含过期采样）' : '在线节点',
    caption: hasStale ? '含上次采样，非实时在线数' : '按配置约束的可见范围',
    state: hasStale ? 'stale' as const : 'fresh' as const,
  }
})
const vmCount = computed(() => {
  if (!nodes.value.length) return null
  let total = 0
  for (const node of nodes.value) {
    if (node.vm_count === null) return null
    total += node.vm_count
  }
  return total
})
const sharedStorageCount = computed(() => storages.value.filter((storage) => storage.shared).length)
const localStorageCount = computed(() => storages.value.length - sharedStorageCount.value)
const vmCountCaption = computed(() => !nodes.value.length
  ? '暂无节点数据'
  : vmCount.value === null ? '部分节点数量未知' : 'PVE QEMU 总数，非纳管数')
const storageCaption = computed(() => hasClusters.value
  ? `${sharedStorageCount.value} 共享 · ${localStorageCount.value} 本地，不重复累计`
  : '暂无存储数据')
const errorMessage = computed(() => error.value instanceof Error ? error.value.message : '暂时无法读取集群概览，请稍后重试。')

watch(clusters, (items) => {
  if (selectedCluster.value !== 'all' && !items.some((cluster) => cluster.key === selectedCluster.value)) {
    selectedCluster.value = 'all'
  }
})

async function refresh() {
  await refetch().catch(() => undefined)
}
</script>

<template>
  <div class="page-container space-y-4">
    <header class="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
      <div class="min-w-0">
        <div class="eyebrow mb-1.5 flex items-center gap-1.5"><Activity class="size-3" />Infrastructure Pulse</div>
        <h1 class="page-title" data-testid="cluster-overview-title">集群概览</h1>
        <p class="mt-1.5 max-w-4xl text-xs leading-5 text-muted-foreground sm:text-[13px]">查看主机实际运行、平台静态分配和存储水位。每个集群的最后成功采样独立标记，窗口内无数据不会被当作零。过期数据仅供参考，请刷新确认；未配置存储不能用于创建。</p>
      </div>
      <div class="flex min-w-0 shrink-0 flex-wrap items-center gap-2 lg:flex-nowrap">
        <div role="group" aria-label="趋势时间范围" class="inline-flex h-9 shrink-0 items-center gap-0.5 rounded-md border border-input bg-surface-subtle p-0.5 shadow-xs">
          <Button
            v-for="item in ranges"
            :key="item"
            type="button"
            variant="ghost"
            size="sm"
            class="h-7 rounded px-2.5 text-[11px]"
            :class="range === item ? 'bg-card text-foreground shadow-xs hover:bg-card' : 'text-muted-foreground'"
            :aria-pressed="range === item"
            @click="range = item"
          >{{ item }}</Button>
        </div>
        <label class="min-w-0 flex-1 sm:flex-none">
          <span class="sr-only">选择集群</span>
          <select v-model="selectedCluster" aria-label="选择集群" class="h-9 w-full min-w-36 rounded-md border border-input bg-card px-2.5 text-xs text-foreground shadow-xs outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 sm:w-auto">
            <option value="all">{{ clusters.length ? `全部集群 · ${clusters.length}` : '全部集群' }}</option>
            <option v-for="cluster in clusters" :key="cluster.key" :value="cluster.key">{{ cluster.name }}</option>
          </select>
        </label>
        <Button variant="outline" size="sm" class="h-9" aria-label="刷新集群概览" :disabled="isFetching" @click="refresh"><RotateCw :class="isFetching ? 'animate-spin' : ''" />刷新</Button>
      </div>
    </header>

    <section aria-label="集群汇总" class="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-border bg-border lg:grid-cols-4">
      <div class="min-w-0 bg-card px-3 py-3 sm:px-4">
        <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><Boxes class="size-3 text-primary" />可见集群</div>
        <div class="mt-1.5 text-xl font-semibold leading-none tabular-nums">{{ hasClusters ? visibleClusters.length : '—' }}</div>
        <p class="mt-1.5 text-[10px] text-foreground/65">{{ selectedCluster === 'all' ? '全部可见范围' : '单集群视图' }}</p>
      </div>
      <div class="min-w-0 bg-card px-3 py-3 sm:px-4">
        <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground">
          <Server class="size-3" :class="onlineSummary.state === 'fresh' ? 'text-success' : onlineSummary.state === 'stale' ? 'text-warning' : 'text-muted-foreground'" />{{ onlineSummary.label }}
        </div>
        <div class="mt-1.5 text-xl font-semibold leading-none tabular-nums">{{ onlineSummary.value ?? '—' }} <span class="text-xs font-normal text-muted-foreground">/ {{ onlineSummary.total ?? '—' }}</span></div>
        <p class="mt-1.5 text-[10px] text-foreground/65">{{ onlineSummary.caption }}</p>
      </div>
      <div class="min-w-0 bg-card px-3 py-3 sm:px-4">
        <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><Activity class="size-3 text-violet-500" />QEMU VM</div>
        <div class="mt-1.5 text-xl font-semibold leading-none tabular-nums">{{ vmCount ?? '—' }}</div>
        <p class="mt-1.5 text-[10px] text-foreground/65">{{ vmCountCaption }}</p>
      </div>
      <div class="min-w-0 bg-card px-3 py-3 sm:px-4">
        <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><Database class="size-3 text-warning" />存储条目</div>
        <div class="mt-1.5 text-xl font-semibold leading-none tabular-nums">{{ hasClusters ? storages.length : '—' }}</div>
        <p class="mt-1.5 text-[10px] text-foreground/65">{{ storageCaption }}</p>
      </div>
    </section>

    <div v-if="isError && data" class="flex items-center gap-3 rounded-lg border border-warning/20 bg-warning-surface px-3.5 py-2.5 text-xs text-warning" role="alert">
      <span class="min-w-0 flex-1">刷新失败，正在显示上次成功结果：{{ errorMessage }}</span>
      <Button variant="outline" size="sm" @click="refresh">重试</Button>
    </div>

    <div v-if="isPending && !data" class="space-y-3" aria-label="正在加载集群概览" aria-busy="true">
      <div v-for="index in 2" :key="index" class="overflow-hidden rounded-xl border border-border bg-card">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-3"><div class="skeleton-shimmer h-6 w-64 max-w-full rounded bg-muted" /><div class="skeleton-shimmer h-5 w-72 max-w-[45%] rounded bg-muted" /></div>
        <div class="space-y-1 p-2"><div v-for="row in 3" :key="row" class="grid grid-cols-5 gap-3 rounded-md p-2"><div v-for="cell in 5" :key="cell" class="skeleton-shimmer h-16 rounded bg-muted" /></div></div>
      </div>
    </div>
    <StatePanel v-else-if="isError && !data" type="error" title="无法加载集群概览" :description="errorMessage" @retry="refresh" />
    <StatePanel v-else-if="!visibleClusters.length" type="empty" title="暂无可见集群" description="当前账号没有可见的集群采样；空数据不会影响虚拟机等其他页面。" />
    <div v-else class="space-y-4"><ClusterSection v-for="cluster in visibleClusters" :key="cluster.key" :cluster="cluster" :now="now" :range="range" /></div>
  </div>
</template>
