<script setup lang="ts">
import { computed } from 'vue'
import type { VM } from '@/lib/types'
import { formatPercent, formatRate } from '@/lib/format'
import { adminVmPower, metricWindowLabel } from './types'

const props = defineProps<{ items: VM[] }>()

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
  let cpuCount = 0
  let memorySum = 0
  let memoryCount = 0
  let diskIoSum = 0
  let diskIoCount = 0
  let networkSum = 0
  let networkCount = 0
  let metricCount = 0
  let totalSamples = 0
  let windowSeconds = 0
  let vcpu = 0
  let memoryGb = 0

  for (const vm of props.items) {
    const power = adminVmPower(vm)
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

    vcpu += vm.config.cpu_cores ?? 0
    memoryGb += vm.config.memory_gb ?? 0

    if (vm.metrics) {
      metricCount += 1
      if (Number.isFinite(vm.metrics.samples)) totalSamples += vm.metrics.samples
      if (Number.isFinite(vm.metrics.window_seconds) && vm.metrics.window_seconds > 0) {
        windowSeconds = Math.max(windowSeconds, vm.metrics.window_seconds)
      }
      if (Number.isFinite(vm.metrics.cpu)) {
        cpuSum += vm.metrics.cpu
        cpuCount += 1
      }
      if (Number.isFinite(vm.metrics.memory)) {
        memorySum += vm.metrics.memory
        memoryCount += 1
      }
      if (Number.isFinite(vm.metrics.disk_io)) {
        diskIoSum += vm.metrics.disk_io
        diskIoCount += 1
      }
      if (Number.isFinite(vm.metrics.network)) {
        networkSum += vm.metrics.network
        networkCount += 1
      }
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
    totalSamples,
    windowSeconds,
    cpuCount,
    memoryCount,
    avgCpu: cpuCount > 0 ? cpuSum / cpuCount : null,
    avgMemory: memoryCount > 0 ? memorySum / memoryCount : null,
    avgDiskIo: diskIoCount > 0 ? diskIoSum / diskIoCount : null,
    avgNetwork: networkCount > 0 ? networkSum / networkCount : null,
  }
})

const managedRate = computed(() => formatPercent(summary.value.total > 0 ? summary.value.managed / summary.value.total : 0, 1))
const quotaRate = computed(() => formatPercent(summary.value.total > 0 ? summary.value.quotaExempt / summary.value.total : 0, 1))
const avgCpuLabel = computed(() => (summary.value.avgCpu === null ? '—' : formatPercent(summary.value.avgCpu, 1)))
const avgMemoryLabel = computed(() => (summary.value.avgMemory === null ? '—' : formatPercent(summary.value.avgMemory, 1)))
const avgDiskIoLabel = computed(() => (summary.value.avgDiskIo === null ? '—' : formatRate(summary.value.avgDiskIo)))
const avgNetworkLabel = computed(() => (summary.value.avgNetwork === null ? '—' : formatRate(summary.value.avgNetwork)))
const memoryAllocatedLabel = computed(() => `${summary.value.memoryGb.toLocaleString('zh-CN')} GiB`)
const windowLabel = computed(() => metricWindowLabel(summary.value.windowSeconds))

function powerDetail(): string {
  const parts = [`运行 ${summary.value.running}`, `停止 ${summary.value.stopped}`]
  if (summary.value.paused > 0) parts.push(`暂停 ${summary.value.paused}`)
  if (summary.value.unknown > 0) parts.push(`未知 ${summary.value.unknown}`)
  return parts.join(' · ')
}
</script>

<template>
  <section class="space-y-2.5" aria-label="资源概览">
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
            <h2 class="text-sm font-semibold tracking-[-0.01em] text-foreground">资源指标摘要</h2>
            <span class="rounded border border-border px-1.5 py-px text-[10px] text-muted-foreground">{{ windowLabel }}窗口</span>
          </div>
          <p class="mt-0.5 text-[11px] text-muted-foreground">
            {{ summary.metricCount }} / {{ summary.total }} 台有指标数据 · 共 {{ summary.totalSamples.toLocaleString('zh-CN') }} 个样本
          </p>
        </div>
      </div>

      <div class="grid gap-2.5 min-[380px]:grid-cols-2 lg:grid-cols-4">
        <div class="min-w-0 rounded-lg border border-border bg-surface-subtle/40 p-3">
          <div class="text-[11px] font-medium text-muted-foreground">CPU 窗口平均</div>
          <div class="mt-1 text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ avgCpuLabel }}</div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">{{ summary.cpuCount }} 台有指标数据</div>
        </div>

        <div class="min-w-0 rounded-lg border border-border bg-surface-subtle/40 p-3">
          <div class="text-[11px] font-medium text-muted-foreground">内存窗口平均</div>
          <div class="mt-1 text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ avgMemoryLabel }}</div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">{{ summary.memoryCount }} 台有指标数据</div>
        </div>

        <div class="min-w-0 rounded-lg border border-border bg-surface-subtle/40 p-3">
          <div class="text-[11px] font-medium text-muted-foreground">Disk I/O 均值</div>
          <div class="mt-1 text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ avgDiskIoLabel }}</div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">每台虚拟机的平均速率</div>
        </div>

        <div class="min-w-0 rounded-lg border border-border bg-surface-subtle/40 p-3">
          <div class="text-[11px] font-medium text-muted-foreground">网络吞吐均值</div>
          <div class="mt-1 text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">{{ avgNetworkLabel }}</div>
          <div class="mt-1 text-[10px] leading-4 text-muted-foreground">每台虚拟机的平均速率</div>
        </div>
      </div>
    </div>
  </section>
</template>
