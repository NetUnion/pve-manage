<script setup lang="ts">
import { computed } from 'vue'
import { Cpu, MemoryStick } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import MiniTrend from './MiniTrend.vue'
import { formatBytes, formatPercent } from '@/lib/format'
import type { SampleState } from '@/lib/cluster-capacity'
import type { NodeOverview } from '@/lib/types'

const props = defineProps<{ node: NodeOverview, nodesState: SampleState, now: number }>()

const status = computed(() => {
  const connected = props.node.status === 'online' || props.node.status === 'offline'
  if (connected && props.nodesState === 'stale') {
    return { label: `上次采样${props.node.status === 'online' ? '在线' : '离线'}`, variant: 'warning' as const, dot: 'bg-warning' }
  }
  if (connected && props.nodesState === 'unknown') {
    return { label: '在线状态未知', variant: 'secondary' as const, dot: 'bg-muted-foreground' }
  }
  if (props.node.status === 'online') return { label: '在线', variant: 'success' as const, dot: 'bg-success' }

  if (props.node.status === 'offline') return { label: '离线', variant: 'danger' as const, dot: 'bg-danger' }
  return { label: props.node.status || '未知', variant: 'secondary' as const, dot: 'bg-muted-foreground' }
})
const memoryRatio = computed(() => props.node.mem_total && props.node.mem_used !== null
  ? props.node.mem_used / props.node.mem_total
  : null)
const allocatedCpuRatio = computed(() => props.node.cpus && props.node.allocated_cpu !== null
  ? props.node.allocated_cpu / props.node.cpus
  : null)
const allocatedMemoryRatio = computed(() => props.node.mem_total && props.node.allocated_mem !== null
  ? props.node.allocated_mem / props.node.mem_total
  : null)
const trendSeries = computed(() => [
  { key: 'cpu', label: 'CPU', color: 'var(--primary)', points: props.node.history.map((point) => ({ at: point.at, value: point.cpu_ratio })) },
  { key: 'memory', label: '内存', color: '#8b5cf6', dashed: true, points: props.node.history.map((point) => ({ at: point.at, value: point.mem_ratio })) },
])

function barStyle(value: number | null) {
  return { width: `${Math.max(0, Math.min(1, value ?? 0)) * 100}%` }
}
</script>

<template>
  <article class="min-w-0 rounded-xl border border-border bg-card p-4 shadow-xs" :aria-label="`${node.name} 主机资源`">
    <header class="flex items-start gap-3">
      <div class="flex size-9 shrink-0 items-center justify-center rounded-lg border border-primary/15 bg-primary/5 text-primary">
        <Cpu class="size-4" :stroke-width="1.7" />
      </div>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <h4 class="font-mono text-sm font-semibold tracking-[-0.02em]">{{ node.name }}</h4>
          <Badge :variant="status.variant" class="gap-1.5 px-2 py-0 text-[10px]">
            <span :class="['size-1.5 rounded-full', status.dot]" aria-hidden="true" />{{ status.label }}
          </Badge>
        </div>
        <p class="mt-1 truncate text-[11px] text-muted-foreground" :title="`${node.cpu_model || 'CPU 型号未知'} · ${node.cpus ?? '未知'} 物理核`">
          {{ node.cpu_model || 'CPU 型号未知' }} · {{ node.cpus ?? '—' }} 核
        </p>
      </div>
      <div class="shrink-0 text-right">
        <div class="text-lg font-semibold leading-none tabular-nums">{{ node.vm_count ?? '—' }}</div>
        <div class="mt-1 text-[10px] text-muted-foreground">QEMU VM</div>
      </div>
    </header>

    <div class="mt-4 grid gap-3 border-t border-border pt-4 lg:grid-cols-2">
      <section class="min-w-0 rounded-lg border border-primary/15 bg-primary/5 p-3" :aria-label="`${node.name} 实际负载`">
        <div class="flex items-center justify-between gap-2">
          <h5 class="text-[11px] font-semibold">实际负载</h5><span class="text-[10px] text-muted-foreground">动态采样</span>
        </div>
        <div class="mt-3 grid grid-cols-2 gap-3">
          <div class="min-w-0">
            <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><span class="size-1.5 rounded-full bg-primary" />CPU 实际</div>
            <div class="mt-2 text-lg font-semibold leading-none tabular-nums">{{ formatPercent(node.cpu_ratio) }}</div>
            <div class="mt-1.5 truncate text-[10px] text-muted-foreground">{{ node.cpu_ratio !== null && node.cpus !== null ? `${(node.cpu_ratio * node.cpus).toFixed(1)} / ${node.cpus} 核` : '使用未知' }}</div>
            <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-background/70"><div class="h-full rounded-full bg-primary" :style="barStyle(node.cpu_ratio)" /></div>
          </div>
          <div class="min-w-0">
            <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><MemoryStick class="size-3 text-violet-500" />内存实际</div>
            <div class="mt-2 text-lg font-semibold leading-none tabular-nums">{{ formatPercent(memoryRatio) }}</div>
            <div class="mt-1.5 truncate text-[10px] text-muted-foreground" :title="`${formatBytes(node.mem_used)} / ${formatBytes(node.mem_total)}`">{{ formatBytes(node.mem_used) }} / {{ formatBytes(node.mem_total) }}</div>
            <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-background/70"><div class="h-full rounded-full bg-violet-500" :style="barStyle(memoryRatio)" /></div>
          </div>
        </div>
      </section>

      <section class="min-w-0 rounded-lg border border-border bg-surface-subtle p-3" :aria-label="`${node.name} 平台静态分配`">
        <div class="flex items-center justify-between gap-2">
          <h5 class="text-[11px] font-semibold">平台静态分配</h5><span class="text-[10px] text-muted-foreground">容量口径</span>
        </div>
        <div class="mt-3 grid grid-cols-2 gap-3">
          <div class="min-w-0">
            <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><span class="size-1.5 rounded-full bg-warning" />CPU 静态分配</div>
            <div class="mt-2 truncate text-sm font-semibold leading-6 tabular-nums">{{ node.allocated_cpu ?? '—' }} <span class="text-[10px] font-normal text-muted-foreground">/ {{ node.cpus ?? '—' }} 核</span></div>
            <div class="mt-1.5 text-[10px]" :class="(allocatedCpuRatio ?? 0) > 1 ? 'text-warning' : 'text-muted-foreground'">{{ allocatedCpuRatio === null ? '分配未知' : `${formatPercent(allocatedCpuRatio, 0)}${allocatedCpuRatio > 1 ? ' · 超分' : ''}` }}</div>
          </div>
          <div class="min-w-0">
            <div class="flex items-center gap-1.5 text-[10px] font-medium text-muted-foreground"><span class="size-1.5 rounded-full bg-cyan-500" />内存静态分配</div>
            <div class="mt-2 truncate text-sm font-semibold leading-6 tabular-nums" :title="`${formatBytes(node.allocated_mem)} / ${formatBytes(node.mem_total)}`">{{ formatBytes(node.allocated_mem) }} <span class="text-[10px] font-normal text-muted-foreground">/ {{ formatBytes(node.mem_total) }}</span></div>
            <div class="mt-1.5 text-[10px]" :class="(allocatedMemoryRatio ?? 0) > 1 ? 'text-warning' : 'text-muted-foreground'">{{ allocatedMemoryRatio === null ? '分配未知' : `${formatPercent(allocatedMemoryRatio, 0)}${allocatedMemoryRatio > 1 ? ' · 超分' : ''}` }}</div>
          </div>
        </div>
      </section>
    </div>

    <div class="mt-3 rounded-lg bg-surface-subtle px-3 py-2.5">
      <MiniTrend :label="`${node.name} CPU 与内存`" :series="trendSeries" :now="now" />
    </div>
  </article>
</template>
