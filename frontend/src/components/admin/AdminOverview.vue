<script setup lang="ts">
import { computed, ref } from 'vue'
import { clusterMetricHistory } from '@/lib/mock-data'
import type { VM } from '@/lib/mock-data'
import { formatPercent, powerFrom } from '@/lib/format'
import ClusterTrendChart from './ClusterTrendChart.vue'

const props = defineProps<{ items: VM[] }>()

const rangeOptions: Array<6 | 12 | 24> = [6, 12, 24]
const range = ref<6 | 12 | 24>(6)

const summary = computed(() => {
  const total = props.items.length
  let running = 0
  let stopped = 0
  let paused = 0
  let unknown = 0
  let managed = 0
  let failed = 0
  let pending = 0
  let syncing = 0
  let synced = 0
  let quotaExempt = 0
  let cpuSum = 0
  let memorySum = 0
  let metricCount = 0
  let vcpu = 0
  let memoryGb = 0

  for (const vm of props.items) {
    const power = powerFrom(vm)
    if (power === 'running') running += 1
    else if (power === 'stopped') stopped += 1
    else if (power === 'paused') paused += 1
    else unknown += 1

    if (vm.managed) managed += 1
    if (vm.quota_exempt) quotaExempt += 1

    if (vm.sync_state === 'failed') failed += 1
    else if (vm.sync_state === 'pending') pending += 1
    else if (vm.sync_state === 'syncing') syncing += 1
    else if (vm.sync_state === 'synced') synced += 1

    vcpu += vm.config.cpu_cores
    memoryGb += vm.config.memory_gb

    if (vm.metrics) {
      cpuSum += vm.metrics.cpu
      memorySum += vm.metrics.memory
      metricCount += 1
    }
  }

  return {
    total,
    running,
    stopped,
    paused,
    unknown,
    managed,
    unmanaged: total - managed,
    failed,
    pending,
    syncing,
    synced,
    quotaExempt,
    vcpu,
    memoryGb,
    metricCount,
    avgCpu: metricCount > 0 ? cpuSum / metricCount : null,
    avgMemory: metricCount > 0 ? memorySum / metricCount : null,
  }
})

const sliceCount = computed(() => range.value * 12)
const slicedHistory = computed(() => clusterMetricHistory.slice(-sliceCount.value))
const chartPoints = computed(() => ({
  cpu: slicedHistory.value.map((point) => ({ time: point.time, value: point.cpu })),
  memory: slicedHistory.value.map((point) => ({ time: point.time, value: point.memory })),
  network: slicedHistory.value.map((point) => ({ time: point.time, value: point.network })),
}))

const managedRate = computed(() => formatPercent(summary.value.total > 0 ? summary.value.managed / summary.value.total : 0, 1))
const quotaRate = computed(() => formatPercent(summary.value.total > 0 ? summary.value.quotaExempt / summary.value.total : 0, 1))
const avgCpuLabel = computed(() => (summary.value.avgCpu === null ? '—' : formatPercent(summary.value.avgCpu, 1)))
const avgMemoryLabel = computed(() => (summary.value.avgMemory === null ? '—' : formatPercent(summary.value.avgMemory, 1)))
const memoryAllocatedLabel = computed(() => `${summary.value.memoryGb.toLocaleString('zh-CN')} GiB`)

function powerDetail(): string {
  const parts = [`运行 ${summary.value.running}`, `停止 ${summary.value.stopped}`]
  if (summary.value.paused > 0) parts.push(`暂停 ${summary.value.paused}`)
  if (summary.value.unknown > 0) parts.push(`未知 ${summary.value.unknown}`)
  return parts.join(' · ')
}
</script>

<template>
  <section class="space-y-2.5" aria-label="集群资源概览">
    <div class="panel overflow-hidden">
      <div class="grid grid-cols-2 gap-px bg-border sm:grid-cols-3 xl:grid-cols-6">
        <div class="min-w-0 bg-card px-3.5 py-3">
          <div class="text-[11px] font-medium text-muted-foreground">虚拟机总数</div>
          <div class="mt-1 flex items-baseline gap-1.5">
            <span class="text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ summary.total }}</span>
            <span class="text-[10px] text-muted-foreground">台</span>
          </div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">{{ powerDetail() }}</div>
        </div>

        <div class="min-w-0 bg-card px-3.5 py-3">
          <div class="text-[11px] font-medium text-muted-foreground">托管率</div>
          <div class="mt-1 text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ managedRate }}</div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">
            已托管 {{ summary.managed }}
            <template v-if="summary.unmanaged > 0"> · 未托管 <span class="font-medium text-warning">{{ summary.unmanaged }}</span></template>
          </div>
        </div>

        <div class="min-w-0 bg-card px-3.5 py-3">
          <div class="text-[11px] font-medium text-muted-foreground">同步失败</div>
          <div :class="['mt-1 text-xl font-semibold leading-6 tracking-[-0.025em] tabular-nums', summary.failed > 0 ? 'text-danger' : 'text-foreground']">{{ summary.failed }}</div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">待同步 {{ summary.pending }} · 同步中 {{ summary.syncing }} · 已同步 {{ summary.synced }}</div>
        </div>

        <div class="min-w-0 bg-card px-3.5 py-3">
          <div class="text-[11px] font-medium text-muted-foreground">配额豁免</div>
          <div class="mt-1 flex items-baseline gap-1.5">
            <span class="text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ summary.quotaExempt }}</span>
            <span class="text-[10px] text-muted-foreground">台</span>
          </div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">占全部 {{ quotaRate }}</div>
        </div>

        <div class="min-w-0 bg-card px-3.5 py-3">
          <div class="text-[11px] font-medium text-muted-foreground">CPU 平均使用率</div>
          <div class="mt-1 text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ avgCpuLabel }}</div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">{{ summary.vcpu }} vCPU 已分配</div>
        </div>

        <div class="min-w-0 bg-card px-3.5 py-3">
          <div class="text-[11px] font-medium text-muted-foreground">内存平均使用率</div>
          <div class="mt-1 text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ avgMemoryLabel }}</div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">{{ memoryAllocatedLabel }} 已分配</div>
        </div>
      </div>
    </div>

    <div class="panel p-3.5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-sm font-semibold tracking-[-0.01em] text-foreground">集群时间序列</h2>
            <span class="rounded border border-border px-1.5 py-px text-[10px] text-muted-foreground">5 分钟采样</span>
          </div>
          <p class="mt-0.5 text-[11px] text-muted-foreground">最近 {{ range }} 小时 · {{ slicedHistory.length }} 个数据点 · 在图上悬停可查看具体时间点</p>
        </div>
        <div class="inline-flex items-center rounded-md border border-border bg-surface-subtle p-0.5" role="group" aria-label="时间范围">
          <button
            v-for="option in rangeOptions"
            :key="option"
            type="button"
            :aria-pressed="range === option"
            :class="[
              'rounded px-2 py-1 text-[11px] font-medium transition-colors',
              range === option ? 'bg-card text-foreground shadow-xs' : 'text-muted-foreground hover:text-foreground',
            ]"
            @click="range = option"
          >
            {{ option }} 小时
          </button>
        </div>
      </div>

      <div class="grid gap-2.5 lg:grid-cols-3">
        <ClusterTrendChart legend="CPU 使用率" unit="percent" :points="chartPoints.cpu" :hours="range" color="var(--primary)" />
        <ClusterTrendChart legend="内存使用率" unit="percent" :points="chartPoints.memory" :hours="range" color="var(--success)" />
        <ClusterTrendChart legend="网络吞吐" unit="rate" :points="chartPoints.network" :hours="range" color="var(--muted-foreground)" />
      </div>
    </div>
  </section>
</template>
