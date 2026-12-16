<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Activity, Boxes, Database, RotateCw, Server } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import StatePanel from '@/components/feedback/StatePanel.vue'
import ClusterSection from '@/components/cluster-overview/ClusterSection.vue'
import { useClusterOverview, useOverviewClock } from '@/composables/useClusterOverview'
import { NODE_SAMPLE_STALE_AFTER, sampleState } from '@/lib/cluster-capacity'

const selectedCluster = ref('all')
const now = useOverviewClock()
const { data, isPending, isFetching, isError, error, refetch } = useClusterOverview()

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
  <div class="page-container space-y-6">
    <header class="flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
      <div class="min-w-0">
        <div class="eyebrow mb-2 flex items-center gap-1.5"><Activity class="size-3" />Infrastructure Pulse</div>
        <h1 class="page-title" data-testid="cluster-overview-title">集群概览</h1>
        <p class="mt-2 max-w-3xl text-xs leading-5 text-muted-foreground sm:text-[13px]">查看主机实际运行、平台静态分配和存储水位。每个集群的最后成功采样独立标记，窗口内无数据不会被当作零。</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <label class="min-w-0 flex-1 sm:flex-none">
          <span class="sr-only">选择集群</span>
          <select v-model="selectedCluster" aria-label="选择集群" class="h-9 w-full min-w-40 rounded-md border border-input bg-card px-3 text-xs text-foreground shadow-xs outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/15 sm:w-auto">
            <option value="all">{{ clusters.length ? `全部集群 · ${clusters.length}` : '全部集群' }}</option>
            <option v-for="cluster in clusters" :key="cluster.key" :value="cluster.key">{{ cluster.name }}</option>
          </select>
        </label>
        <Button variant="outline" size="sm" class="h-9" aria-label="刷新集群概览" :disabled="isFetching" @click="refresh"><RotateCw :class="isFetching ? 'animate-spin' : ''" />刷新</Button>
      </div>
    </header>

    <section aria-label="集群汇总" class="grid grid-cols-2 gap-px overflow-hidden rounded-xl border border-border bg-border lg:grid-cols-4">
      <div class="min-w-0 bg-card px-4 py-4 sm:px-5">
        <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><Boxes class="size-3 text-primary" />可见集群</div>
        <div class="mt-2 text-2xl font-semibold leading-none tabular-nums">{{ hasClusters ? visibleClusters.length : '—' }}</div>
        <p class="mt-2 text-[11px] text-foreground/65">{{ selectedCluster === 'all' ? '全部可见范围' : '单集群视图' }}</p>
      </div>
      <div class="min-w-0 bg-card px-4 py-4 sm:px-5">
        <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground">
          <Server class="size-3" :class="onlineSummary.state === 'fresh' ? 'text-success' : onlineSummary.state === 'stale' ? 'text-warning' : 'text-muted-foreground'" />{{ onlineSummary.label }}
        </div>
        <div class="mt-2 text-2xl font-semibold leading-none tabular-nums">{{ onlineSummary.value ?? '—' }} <span class="text-xs font-normal text-muted-foreground">/ {{ onlineSummary.total ?? '—' }}</span></div>
        <p class="mt-2 text-[11px] text-foreground/65">{{ onlineSummary.caption }}</p>
      </div>
      <div class="min-w-0 bg-card px-4 py-4 sm:px-5">
        <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><Activity class="size-3 text-violet-500" />QEMU VM</div>
        <div class="mt-2 text-2xl font-semibold leading-none tabular-nums">{{ vmCount ?? '—' }}</div>
        <p class="mt-2 text-[11px] text-foreground/65">{{ vmCountCaption }}</p>
      </div>
      <div class="min-w-0 bg-card px-4 py-4 sm:px-5">
        <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><Database class="size-3 text-warning" />存储条目</div>
        <div class="mt-2 text-2xl font-semibold leading-none tabular-nums">{{ hasClusters ? storages.length : '—' }}</div>
        <p class="mt-2 text-[11px] text-foreground/65">{{ storageCaption }}</p>
      </div>
    </section>

    <div class="flex items-start gap-2 rounded-lg border border-border bg-card px-3.5 py-3 text-xs leading-5 text-foreground/70 sm:text-[11px]">
      <span class="mt-1.5 size-1.5 shrink-0 rounded-full bg-primary" />过期数据仅供参考，请刷新确认；未配置存储不能用于创建。

    </div>

    <div v-if="isError && data" class="flex items-center gap-3 rounded-lg border border-warning/20 bg-warning-surface px-3.5 py-3 text-xs text-warning" role="alert">
      <span class="min-w-0 flex-1">刷新失败，正在显示上次成功结果：{{ errorMessage }}</span>
      <Button variant="outline" size="sm" @click="refresh">重试</Button>
    </div>

    <div v-if="isPending" class="space-y-4" aria-label="正在加载集群概览" aria-busy="true">
      <div v-for="index in 2" :key="index" class="panel overflow-hidden">
        <div class="flex items-center justify-between border-b border-border p-5"><div class="skeleton-shimmer h-6 w-56 rounded bg-muted" /><div class="skeleton-shimmer h-12 w-72 max-w-[45%] rounded bg-muted" /></div>
        <div class="grid gap-3 p-4 xl:grid-cols-2"><div v-for="card in 2" :key="card" class="skeleton-shimmer h-64 rounded-xl bg-muted" /></div>
      </div>
    </div>
    <StatePanel v-else-if="isError && !data" type="error" title="无法加载集群概览" :description="errorMessage" @retry="refresh" />
    <StatePanel v-else-if="!visibleClusters.length" type="empty" title="暂无可见集群" description="当前账号没有可见的集群采样；空数据不会影响虚拟机等其他页面。" />
    <div v-else class="space-y-5"><ClusterSection v-for="cluster in visibleClusters" :key="cluster.key" :cluster="cluster" :now="now" /></div>
  </div>
</template>
