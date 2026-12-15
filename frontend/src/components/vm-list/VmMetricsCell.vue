<script setup lang="ts">
import { computed } from 'vue'
import type { VM } from '@/lib/mock-data'
import { formatDateTime, formatPercent, formatRate } from '@/lib/format'

const props = defineProps<{ vm: VM }>()

function barWidth(value?: number | null): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '0%'
  const ratio = Math.min(1, Math.max(0, value))
  return `${Math.round(ratio * 1000) / 10}%`
}

const metricsTitle = computed(() => {
  const metrics = props.vm.metrics
  if (!metrics) return '暂无资源采样数据'
  const days = Math.max(1, Math.round(metrics.window_seconds / 86400))
  return `近 ${days} 天：磁盘 I/O ${formatRate(metrics.disk_io)} · 网络 ${formatRate(metrics.network)} · ${metrics.samples} 个采样点`
})
</script>

<template>
  <div class="min-w-0 space-y-1.5" :title="metricsTitle">
    <template v-if="vm.metrics">
      <div class="flex items-center gap-2">
        <span class="w-7 shrink-0 text-[10px] font-medium uppercase tracking-wide text-muted-foreground">CPU</span>
        <div class="h-1 min-w-[1.5rem] flex-1 overflow-hidden rounded-full bg-muted" aria-hidden="true">
          <div class="h-full rounded-full bg-primary" :style="{ width: barWidth(vm.metrics.cpu) }" />
        </div>
        <span class="w-10 shrink-0 text-right font-numeric text-[11px] leading-4 text-foreground">{{ formatPercent(vm.metrics.cpu) }}</span>
      </div>
      <div class="flex items-center gap-2">
        <span class="w-7 shrink-0 text-[10px] font-medium uppercase tracking-wide text-muted-foreground">MEM</span>
        <div class="h-1 min-w-[1.5rem] flex-1 overflow-hidden rounded-full bg-muted" aria-hidden="true">
          <div class="h-full rounded-full bg-foreground/45" :style="{ width: barWidth(vm.metrics.memory) }" />
        </div>
        <span class="w-10 shrink-0 text-right font-numeric text-[11px] leading-4 text-foreground">{{ formatPercent(vm.metrics.memory) }}</span>
      </div>
    </template>
    <p v-else class="text-[11px] leading-4 text-muted-foreground">暂无资源指标</p>
    <p class="text-[11px] leading-4 text-muted-foreground">更新于 {{ formatDateTime(vm.updated_at) }}</p>
  </div>
</template>
