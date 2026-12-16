<script setup lang="ts">
import { computed } from 'vue'
import { formatDateTime, formatPercent } from '@/lib/format'

export interface MiniTrendPoint {
  at: string
  value: number | null
}

export interface MiniTrendSeries {
  key: string
  label: string
  color: string
  dashed?: boolean
  points: MiniTrendPoint[]
}

interface PlottedPoint {
  x: number
  y: number
}

const props = defineProps<{
  label: string
  series: MiniTrendSeries[]
  now: number
}>()

const width = 260
const height = 86
const top = 4
const bottom = 82
const day = 24 * 60 * 60_000
const maximumConnectedGap = 60 * 60_000
const gridTicks = [1, 0.75, 0.5, 0.25, 0]

function finiteRatio(value: number | null | undefined): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

function pointX(at: number, start: number) {
  return ((at - start) / day) * width
}

function pointY(value: number) {
  const ratio = Math.max(0, Math.min(1, value))
  return bottom - ratio * (bottom - top)
}

const paths = computed(() => {
  const timedSeries = props.series.map((series) => series.points
    .map((point) => ({ at: Date.parse(point.at), value: point.value }))
    .filter((point) => Number.isFinite(point.at))
    .sort((left, right) => left.at - right.at))

  let windowEnd = props.now
  for (const points of timedSeries) {
    for (const point of points) windowEnd = Math.max(windowEnd, point.at)
  }
  const windowStart = windowEnd - day

  return props.series.map((series, index) => {
    // Missing buckets are absent from the API. Infer the normal cadence from
    // this series, break at nulls and outages, and never bridge a long gap.
    const points = timedSeries[index].filter((point) => point.at >= windowStart && point.at <= windowEnd)
    const gaps = points.slice(1)
      .map((point, pointIndex) => point.at - points[pointIndex].at)
      .filter((gap) => gap > 0)
      .sort((left, right) => left - right)
    const medianGap = gaps.length ? gaps[Math.floor((gaps.length - 1) / 2)] : null
    const connectedGap = medianGap === null ? maximumConnectedGap : Math.min(maximumConnectedGap, medianGap * 1.5)

    const segments: string[] = []
    const isolated: PlottedPoint[] = []
    let segment: string[] = []
    let segmentPoints: PlottedPoint[] = []
    let previousAt: number | null = null
    let latest: { value: number, at: number } | null = null
    let end: PlottedPoint | null = null

    function closeSegment() {
      if (!segment.length) return
      segments.push(segment.join(' '))
      if (segmentPoints.length === 1) isolated.push(segmentPoints[0])
      segment = []
      segmentPoints = []
    }

    for (const point of points) {
      if (!finiteRatio(point.value)) {
        closeSegment()
        previousAt = null
        continue
      }
      if (previousAt === null || point.at - previousAt > connectedGap) closeSegment()
      const plotted = { x: pointX(point.at, windowStart), y: pointY(point.value) }
      segment.push(`${segment.length ? 'L' : 'M'} ${plotted.x.toFixed(2)} ${plotted.y.toFixed(2)}`)
      segmentPoints.push(plotted)
      previousAt = point.at
      latest = { value: point.value, at: point.at }
      end = plotted
    }
    closeSegment()
    return { ...series, segments, isolated, latest, end }
  })
})

const hasSamples = computed(() => paths.value.some((series) => series.latest !== null))
const latestSampleLabel = computed(() => {
  let latest: number | null = null
  for (const series of paths.value) {
    if (series.latest) latest = Math.max(latest ?? 0, series.latest.at)
  }
  return latest === null ? '' : formatDateTime(new Date(latest).toISOString())
})
</script>

<template>
  <div class="min-w-0">
    <div class="mb-2 flex flex-wrap items-center gap-x-3 gap-y-1">
      <span class="text-[11px] font-medium uppercase tracking-[0.08em] text-muted-foreground">24h 趋势</span>
      <span v-for="item in paths" :key="item.key" class="inline-flex items-center gap-1 text-[11px] text-muted-foreground">
        <svg class="h-1 w-3 overflow-visible" viewBox="0 0 12 2" aria-hidden="true"><line x1="0" y1="1" x2="12" y2="1" :stroke="item.color" stroke-width="2" :stroke-dasharray="item.dashed ? '3 2' : undefined" /></svg>
        {{ item.label }}末值 <span class="font-medium tabular-nums text-foreground">{{ formatPercent(item.latest?.value, 0) }}</span>
      </span>
      <span v-if="latestSampleLabel" class="ml-auto text-[10px] text-muted-foreground">历史桶末值 {{ latestSampleLabel }} · 非当前实时值</span>
    </div>

    <template v-if="hasSamples">
      <div class="grid grid-cols-[28px_minmax(0,1fr)] items-center gap-2">
        <div class="flex h-24 flex-col justify-between py-1 text-right text-[9px] leading-none tabular-nums text-muted-foreground sm:h-28" aria-hidden="true">
          <span v-for="tick in gridTicks" :key="tick">{{ tick * 100 }}%</span>
        </div>
        <svg class="block h-24 w-full overflow-visible sm:h-28" :viewBox="`-2 -2 ${width + 4} ${height + 4}`" preserveAspectRatio="none" role="img" :aria-label="`${label}最近 24 小时趋势`">
          <title>{{ label }}最近 24 小时趋势</title>
          <line v-for="tick in gridTicks" :key="tick" x1="0" :y1="pointY(tick)" :x2="width" :y2="pointY(tick)" :stroke="tick === 0 || tick === 1 ? 'var(--border)' : 'var(--grid-line)'" stroke-width="1" :stroke-dasharray="tick === 0 || tick === 1 ? undefined : '3 5'" vector-effect="non-scaling-stroke" />
          <line :x1="width" :y1="top" :x2="width" :y2="bottom" stroke="var(--grid-line)" stroke-width="1" stroke-dasharray="2 4" vector-effect="non-scaling-stroke" />
          <template v-for="item in paths" :key="item.key">
            <path v-for="segment in item.segments" :key="segment" :d="segment" fill="none" :stroke="item.color" :stroke-dasharray="item.dashed ? '5 3' : undefined" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke" />
            <circle v-for="point in item.isolated" :key="`${point.x}:${point.y}`" :cx="point.x" :cy="point.y" r="1.5" :fill="item.color" />
            <circle v-if="item.end" :cx="item.end.x" :cy="item.end.y" r="2.3" fill="var(--card)" :stroke="item.color" stroke-width="1.5" vector-effect="non-scaling-stroke" />
          </template>
        </svg>
      </div>
      <div class="mt-1 grid grid-cols-[28px_minmax(0,1fr)] gap-2 text-[10px] text-muted-foreground" aria-hidden="true">
        <span />
        <div class="flex items-center justify-between gap-2"><span>24 小时前</span><span>12 小时前</span><span>现在</span></div>
      </div>
    </template>
    <div v-else class="flex h-9 items-center justify-between gap-3 rounded-md border border-dashed border-border px-2.5 text-[10px] text-muted-foreground" role="img" :aria-label="`${label}最近 24 小时趋势`">
      <span>24 小时前 — 现在</span><span>暂无有效采样</span>
    </div>
  </div>
</template>
