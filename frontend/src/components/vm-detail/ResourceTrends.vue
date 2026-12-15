<script setup lang="ts">
import { computed } from 'vue'
import { Activity } from '@lucide/vue'
import StatePanel from '@/components/feedback/StatePanel.vue'
import TrendChart from './TrendChart.vue'
import { SERIES_COLORS, TREND_RANGES, trendRangeMeta, type ChartSeries, type TrendRange } from './trend'
import { formatPercent, formatRate } from '@/lib/format'
import type { VMMetricPoint } from '@/lib/mock-data'

const props = defineProps<{
  points: VMMetricPoint[]
  hasHistory: boolean
}>()

const range = defineModel<TrendRange>('range', { required: true })

const activeRange = computed(() => trendRangeMeta(range.value))
const withDate = computed(() => range.value === '24h')

const computeSeries: ChartSeries[] = [
  { key: 'cpu', label: 'CPU 使用率', color: SERIES_COLORS.cpu, value: (point) => point.cpu, format: (value) => formatPercent(value) },
  { key: 'memory', label: '内存使用率', color: SERIES_COLORS.memory, value: (point) => point.memory, format: (value) => formatPercent(value) },
]

const throughputSeries: ChartSeries[] = [
  { key: 'disk_io', label: '磁盘 IO', color: SERIES_COLORS.disk, value: (point) => point.disk_io, format: (value) => formatRate(value) },
  { key: 'network', label: '网络吞吐', color: SERIES_COLORS.network, value: (point) => point.network, format: (value) => formatRate(value) },
]

const summaryText = computed(() => {
  if (!props.hasHistory) return '5 分钟采样 · 指标历史'
  return `5 分钟采样 · 最近 ${activeRange.value.name} · ${props.points.length} 个采样点`
})

</script>

<template>
  <section class="panel min-w-0 overflow-hidden">
    <div class="flex flex-col gap-3 border-b border-border px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-5">
      <div class="flex min-w-0 items-start gap-2.5">
        <span class="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-md border border-border bg-surface-subtle text-muted-foreground">
          <Activity class="size-3.5" :stroke-width="1.8" aria-hidden="true" />
        </span>
        <div class="min-w-0">
          <h2 class="text-[13px] font-semibold tracking-[-0.01em] text-foreground">资源趋势</h2>
          <p class="mt-0.5 text-[11px] text-muted-foreground">{{ summaryText }}</p>
        </div>
      </div>

      <div
        v-if="hasHistory"
        role="group"
        aria-label="时间范围"
        class="inline-flex w-fit shrink-0 rounded-md border border-border bg-surface-subtle p-0.5"
      >
        <button
          v-for="item in TREND_RANGES"
          :key="item.key"
          type="button"
          :aria-pressed="range === item.key"
          :aria-label="`最近 ${item.name}`"
          :class="[
            'rounded-[5px] px-2.5 py-1 text-[11px] font-medium transition-colors',
            range === item.key ? 'bg-card text-foreground shadow-xs' : 'text-muted-foreground hover:text-foreground',
          ]"
          @click="range = item.key"
        >{{ item.label }}</button>
      </div>
    </div>

    <StatePanel
      v-if="!hasHistory"
      type="empty"
      compact
      title="等待指标采集"
      description="这台虚拟机还没有可用的指标历史。首次 5 分钟采样完成后，会在这里展示 CPU、内存、磁盘 IO 与网络趋势。"
    />

    <StatePanel
      v-else-if="points.length === 0"
      type="empty"
      compact
      title="当前区间暂无采样"
      description="所选时间范围内没有可用的指标采样点，请尝试切换时间范围。"
    />

    <div v-else class="grid min-w-0 divide-y divide-border xl:grid-cols-2 xl:divide-x xl:divide-y-0">
      <div class="min-w-0 p-4 sm:p-5">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-xs font-semibold text-foreground">计算资源</h3>
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span v-for="item in computeSeries" :key="item.key" class="inline-flex items-center gap-1.5 text-[11px] text-muted-foreground">
              <span class="h-0.5 w-3 rounded-full" :style="{ backgroundColor: item.color }" aria-hidden="true" />{{ item.label }}
            </span>
          </div>
        </div>
        <TrendChart
          :points="points"
          :series="computeSeries"
          mode="percent"
          :with-date="withDate"
          :chart-label="`计算资源趋势：CPU 与内存使用率，最近 ${activeRange.name}，${points.length} 个采样点`"
        />
      </div>

      <div class="min-w-0 p-4 sm:p-5">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-xs font-semibold text-foreground">存储与网络</h3>
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span v-for="item in throughputSeries" :key="item.key" class="inline-flex items-center gap-1.5 text-[11px] text-muted-foreground">
              <span class="h-0.5 w-3 rounded-full" :style="{ backgroundColor: item.color }" aria-hidden="true" />{{ item.label }}
            </span>
          </div>
        </div>
        <TrendChart
          :points="points"
          :series="throughputSeries"
          mode="rate"
          :with-date="withDate"
          :chart-label="`存储与网络趋势：磁盘 IO 与网络吞吐，最近 ${activeRange.name}，${points.length} 个采样点`"
        />
      </div>
    </div>
  </section>
</template>
