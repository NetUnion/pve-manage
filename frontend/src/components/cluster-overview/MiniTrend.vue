<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { formatDateTime, formatPercent } from '@/lib/format'
import type { ClusterOverviewRange } from '@/lib/types'
import { nextTrendChartId } from '../vm-detail/trend'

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

interface DataPoint {
  at: number
  value: number
}

interface DataSegment {
  points: DataPoint[]
}

const props = withDefaults(defineProps<{
  label: string
  series: MiniTrendSeries[]
  now: number
  range?: ClusterOverviewRange
  compact?: boolean
}>(), { range: '24h', compact: false })

const uid = nextTrendChartId()
const containerRef = ref<HTMLDivElement | null>(null)
const width = ref(640)
const hoverTime = ref<number | null>(null)
let observer: ResizeObserver | null = null

const compactWidth = 260
const compactHeight = 86
const compactTop = 4
const compactBottom = 82
const gridTicks = [1, 0.75, 0.5, 0.25, 0]
const rangeConfig: Record<ClusterOverviewRange, {
  duration: number
  maximumConnectedGap: number
  rangeLabel: string
}> = {
  '1h': {
    duration: 60 * 60_000,
    maximumConnectedGap: 5 * 60_000,
    rangeLabel: '1 小时',
  },
  '6h': {
    duration: 6 * 60 * 60_000,
    maximumConnectedGap: 20 * 60_000,
    rangeLabel: '6 小时',
  },
  '24h': {
    duration: 24 * 60 * 60_000,
    maximumConnectedGap: 60 * 60_000,
    rangeLabel: '24 小时',
  },
  '7d': {
    duration: 7 * 24 * 60 * 60_000,
    maximumConnectedGap: 3 * 60 * 60_000,
    rangeLabel: '7 天',
  },
}

const config = computed(() => rangeConfig[props.range])
const ariaLabel = computed(() => `${props.label}最近 ${config.value.rangeLabel}趋势`)
const withDate = computed(() => props.range === '24h' || props.range === '7d')
const height = computed(() => width.value < 460 ? 196 : 224)
const padding = computed(() => ({ top: 14, right: 12, bottom: 30, left: 36 }))
const plot = computed(() => ({
  left: padding.value.left,
  right: Math.max(padding.value.left + 20, width.value - padding.value.right),
  top: padding.value.top,
  bottom: height.value - padding.value.bottom,
}))
const plotWidth = computed(() => plot.value.right - plot.value.left)
const plotHeight = computed(() => plot.value.bottom - plot.value.top)

function finiteRatio(value: number | null | undefined): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

function pointY(value: number, top: number, bottom: number) {
  const ratio = Math.max(0, Math.min(1, value))
  return bottom - ratio * (bottom - top)
}

function round2(value: number): number {
  return Math.round(value * 100) / 100
}

const timeline = computed(() => {
  const timedSeries = props.series.map((series) => series.points
    .map((point) => ({ at: Date.parse(point.at), value: point.value }))
    .filter((point) => Number.isFinite(point.at))
    .sort((left, right) => left.at - right.at))

  let windowEnd = props.now
  for (const points of timedSeries) {
    for (const point of points) windowEnd = Math.max(windowEnd, point.at)
  }
  return { timedSeries, windowEnd, windowStart: windowEnd - config.value.duration }
})

const seriesData = computed(() => {
  const { timedSeries, windowEnd, windowStart } = timeline.value
  return props.series.map((series, index) => {
    // Missing buckets are absent from the API. Infer the normal cadence from
    // this series, break at nulls and outages, and never bridge a long gap.
    const points = timedSeries[index].filter((point) => point.at >= windowStart && point.at <= windowEnd)
    const gaps = points.slice(1)
      .map((point, pointIndex) => point.at - points[pointIndex].at)
      .filter((gap) => gap > 0)
      .sort((left, right) => left - right)
    const medianGap = gaps.length ? gaps[Math.floor((gaps.length - 1) / 2)] : null
    const connectedGap = medianGap === null
      ? config.value.maximumConnectedGap
      : Math.min(config.value.maximumConnectedGap, medianGap * 1.5)

    const segments: DataSegment[] = []
    const values = new Map<number, number | null>()
    let segmentPoints: DataPoint[] = []
    let previousAt: number | null = null
    let latest: DataPoint | null = null

    function closeSegment() {
      if (segmentPoints.length) segments.push({ points: segmentPoints })
      segmentPoints = []
    }

    for (const point of points) {
      values.set(point.at, point.value)
      if (!finiteRatio(point.value)) {
        closeSegment()
        previousAt = null
        continue
      }
      if (previousAt === null || point.at - previousAt > connectedGap) closeSegment()
      segmentPoints.push({ at: point.at, value: point.value })
      previousAt = point.at
      latest = { at: point.at, value: point.value }
    }
    closeSegment()
    return { ...series, segments, values, latest }
  })
})

const paths = computed(() => {
  const left = props.compact ? 0 : plot.value.left
  const availableWidth = props.compact ? compactWidth : plotWidth.value
  const top = props.compact ? compactTop : plot.value.top
  const bottom = props.compact ? compactBottom : plot.value.bottom
  const { windowStart } = timeline.value

  return seriesData.value.map((item) => {
    const isolated: PlottedPoint[] = []
    const segments = item.segments.map((segment) => {
      const coords = segment.points.map((point) => ({
        x: left + ((point.at - windowStart) / config.value.duration) * availableWidth,
        y: pointY(point.value, top, bottom),
      }))
      const line = coords
        .map((coord, index) => `${index === 0 ? 'M' : 'L'} ${round2(coord.x)} ${round2(coord.y)}`)
        .join(' ')
      if (coords.length === 1) isolated.push(coords[0])
      let area = ''
      if (!props.compact && coords.length) {
        const first = coords[0]
        const last = coords[coords.length - 1]
        area = `${line} L ${round2(last.x)} ${round2(bottom)} L ${round2(first.x)} ${round2(bottom)} Z`
      }
      return { line, area }
    })
    const end = item.latest ? {
      x: left + ((item.latest.at - windowStart) / config.value.duration) * availableWidth,
      y: pointY(item.latest.value, top, bottom),
    } : null
    return { ...item, segments, isolated, end }
  })
})

const hasSamples = computed(() => seriesData.value.some((series) => series.latest !== null))
const latestSampleLabel = computed(() => {
  let latest: number | null = null
  for (const series of seriesData.value) {
    if (series.latest) latest = Math.max(latest ?? 0, series.latest.at)
  }
  return latest === null ? '' : formatDateTime(new Date(latest).toISOString())
})

const sampleTimes = computed(() => {
  const times = new Set<number>()
  for (const item of seriesData.value) {
    for (const segment of item.segments) {
      for (const point of segment.points) times.add(point.at)
    }
  }
  return [...times].sort((left, right) => left - right)
})

const yTicks = computed(() => gridTicks.map((value) => ({
  value,
  y: pointY(value, plot.value.top, plot.value.bottom),
})))

function formatTickTime(at: number): string {
  const date = new Date(at)
  if (Number.isNaN(date.getTime())) return ''
  const pad = (value: number) => String(value).padStart(2, '0')
  const time = `${pad(date.getHours())}:${pad(date.getMinutes())}`
  if (!withDate.value) return time
  return `${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${time}`
}

const xTicks = computed(() => {
  const times = sampleTimes.value
  if (!times.length) return []
  const target = plotWidth.value < 320 ? 3 : plotWidth.value < 520 ? 4 : 6
  const count = Math.min(times.length, target)
  if (count === 1) {
    return [{ at: times[0], x: plot.value.left + ((times[0] - timeline.value.windowStart) / config.value.duration) * plotWidth.value, anchor: 'middle' }]
  }
  const indices = new Set<number>()
  for (let index = 0; index < count; index += 1) {
    indices.add(Math.round((index * (times.length - 1)) / (count - 1)))
  }
  const sorted = [...indices].sort((left, right) => left - right)
  return sorted.map((sampleIndex, tickIndex) => {
    const at = times[sampleIndex]
    return {
      at,
      x: plot.value.left + ((at - timeline.value.windowStart) / config.value.duration) * plotWidth.value,
      anchor: tickIndex === 0 ? 'start' : tickIndex === sorted.length - 1 ? 'end' : 'middle',
    }
  })
})

const hovered = computed(() => {
  const at = hoverTime.value
  if (at === null) return null
  const entries = seriesData.value.map((item) => {
    const raw = item.values.get(at)
    const value = finiteRatio(raw) ? raw : null
    return {
      key: item.key,
      label: item.label,
      color: item.color,
      value,
      y: value === null ? null : pointY(value, plot.value.top, plot.value.bottom),
    }
  })
  return {
    at,
    time: new Date(at).toISOString(),
    x: plot.value.left + ((at - timeline.value.windowStart) / config.value.duration) * plotWidth.value,
    entries,
  }
})

const tooltipStyle = computed(() => {
  if (!hovered.value) return {}
  const half = 92
  const maxLeft = Math.max(half, width.value - half)
  const left = Math.min(Math.max(hovered.value.x, half), maxLeft)
  return { left: `${left}px`, top: '6px', transform: 'translateX(-50%)' }
})

function nearestSampleTime(target: number): number | null {
  const times = sampleTimes.value
  if (!times.length) return null
  let low = 0
  let high = times.length - 1
  while (low < high) {
    const middle = Math.floor((low + high) / 2)
    if (times[middle] < target) low = middle + 1
    else high = middle
  }
  if (low === 0) return times[0]
  const before = times[low - 1]
  const after = times[low]
  return target - before <= after - target ? before : after
}

function onPointerMove(event: PointerEvent) {
  if (props.compact || !sampleTimes.value.length) return
  const svg = event.currentTarget as SVGSVGElement | null
  if (!svg) return
  const rect = svg.getBoundingClientRect()
  if (!rect.width) return
  const internalX = ((event.clientX - rect.left) / rect.width) * width.value
  const ratio = (internalX - plot.value.left) / Math.max(1, plotWidth.value)
  const clamped = Math.max(0, Math.min(1, ratio))
  hoverTime.value = nearestSampleTime(timeline.value.windowStart + clamped * config.value.duration)
}

function clearHover() {
  hoverTime.value = null
}

function updateWidth() {
  const el = containerRef.value
  if (!el || props.compact) return
  const next = Math.floor(el.clientWidth)
  if (next > 0 && next !== width.value) width.value = next
}

watch([() => props.series, () => props.now, () => props.range], clearHover)

onMounted(() => {
  updateWidth()
  if (typeof ResizeObserver !== 'undefined' && containerRef.value) {
    observer = new ResizeObserver(() => updateWidth())
    observer.observe(containerRef.value)
  }
})

onBeforeUnmount(() => {
  observer?.disconnect()
  observer = null
})
</script>

<template>
  <div
    ref="containerRef"
    :class="compact ? 'w-[156px] max-w-full min-w-0' : 'min-w-0'"
    :data-trend-range="range"
    :data-trend-mode="compact ? 'compact' : 'full'"
  >
    <div :class="compact ? 'mb-1 flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5 text-[10px]' : 'mb-2 flex flex-wrap items-center gap-x-3 gap-y-1'">
      <span v-if="!compact" class="text-[11px] font-medium uppercase tracking-[0.08em] text-muted-foreground">{{ range }} 趋势</span>
      <span v-for="item in paths" :key="item.key" class="inline-flex items-center gap-1 whitespace-nowrap text-muted-foreground" :class="compact ? '' : 'text-[11px]'">
        <svg class="h-1 w-3 shrink-0 overflow-visible" viewBox="0 0 12 2" aria-hidden="true"><line x1="0" y1="1" x2="12" y2="1" :stroke="item.color" stroke-width="2" :stroke-dasharray="item.dashed ? '3 2' : undefined" /></svg>
        {{ compact ? item.label : `${item.label}末值` }} <span class="font-medium tabular-nums text-foreground">{{ formatPercent(item.latest?.value, 0) }}</span>
      </span>
      <span v-if="!compact && latestSampleLabel" class="ml-auto text-[10px] text-muted-foreground">历史桶末值 {{ latestSampleLabel }} · 非当前实时值</span>
    </div>

    <svg
      v-if="compact && hasSamples"
      class="block h-10 w-full overflow-visible"
      :viewBox="`-2 -2 ${compactWidth + 4} ${compactHeight + 4}`"
      preserveAspectRatio="none"
      role="img"
      :aria-label="ariaLabel"
    >
      <title>{{ ariaLabel }}</title>
      <line v-for="tick in gridTicks" :key="tick" x1="0" :y1="pointY(tick, compactTop, compactBottom)" :x2="compactWidth" :y2="pointY(tick, compactTop, compactBottom)" :stroke="tick === 0 || tick === 1 ? 'var(--border)' : 'var(--grid-line)'" stroke-width="1" :stroke-dasharray="tick === 0 || tick === 1 ? undefined : '3 5'" vector-effect="non-scaling-stroke" />
      <line :x1="compactWidth" :y1="compactTop" :x2="compactWidth" :y2="compactBottom" stroke="var(--grid-line)" stroke-width="1" stroke-dasharray="2 4" vector-effect="non-scaling-stroke" />
      <template v-for="item in paths" :key="item.key">
        <path v-for="(segment, index) in item.segments" :key="index" :d="segment.line" fill="none" :stroke="item.color" :stroke-dasharray="item.dashed ? '5 3' : undefined" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke" />
        <circle v-for="point in item.isolated" :key="`${point.x}:${point.y}`" :cx="point.x" :cy="point.y" r="1.5" :fill="item.color" />
        <circle v-if="item.end" :cx="item.end.x" :cy="item.end.y" r="2.3" fill="var(--card)" :stroke="item.color" stroke-width="1.5" vector-effect="non-scaling-stroke" />
      </template>
    </svg>

    <div v-else-if="!compact && hasSamples" class="relative min-w-0">
      <svg
        :width="width"
        :height="height"
        :viewBox="`0 0 ${width} ${height}`"
        preserveAspectRatio="xMidYMid meet"
        class="block max-w-full touch-pan-y select-none"
        role="img"
        :aria-label="ariaLabel"
        @pointermove="onPointerMove"
        @pointerleave="clearHover"
        @pointercancel="clearHover"
      >
        <title>{{ ariaLabel }}</title>
        <defs>
          <linearGradient v-for="item in paths" :key="item.key" :id="`${uid}-${item.key}`" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" :style="{ stopColor: item.color, stopOpacity: 0.18 }" />
            <stop offset="100%" :style="{ stopColor: item.color, stopOpacity: 0.01 }" />
          </linearGradient>
        </defs>
        <rect x="0" y="0" :width="width" :height="height" fill="transparent" />

        <g aria-hidden="true">
          <line v-for="tick in yTicks" :key="`y-${tick.value}`" :x1="plot.left" :x2="plot.right" :y1="tick.y" :y2="tick.y" style="stroke: var(--grid-line)" stroke-width="1" />
          <line v-for="tick in xTicks" :key="`x-${tick.at}`" :x1="tick.x" :x2="tick.x" :y1="plot.top" :y2="plot.bottom" style="stroke: var(--grid-line)" stroke-width="1" stroke-opacity="0.65" />
        </g>

        <g aria-hidden="true">
          <template v-for="item in paths" :key="`areas-${item.key}`">
            <path v-for="(segment, index) in item.segments" :key="index" :d="segment.area" :style="{ fill: `url(#${uid}-${item.key})` }" :data-trend-series="item.key" data-trend-area />
          </template>
        </g>
        <g aria-hidden="true">
          <template v-for="item in paths" :key="item.key">
            <path v-for="(segment, index) in item.segments" :key="index" :d="segment.line" fill="none" :style="{ stroke: item.color }" :stroke-dasharray="item.dashed ? '5 3' : undefined" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" :data-trend-series="item.key" data-trend-line />
            <circle v-for="point in item.isolated" :key="`${point.x}:${point.y}`" :cx="point.x" :cy="point.y" r="1.5" :fill="item.color" />
          </template>
        </g>

        <g aria-hidden="true" class="metric-number" font-size="10">
          <text v-for="tick in yTicks" :key="`yl-${tick.value}`" :x="plot.left - 8" :y="tick.y + 3.5" text-anchor="end" :style="{ fill: 'var(--muted-foreground)' }">{{ formatPercent(tick.value, 0) }}</text>
          <text v-for="tick in xTicks" :key="`xl-${tick.at}`" :x="tick.x" :y="height - 8" :text-anchor="tick.anchor" :style="{ fill: 'var(--muted-foreground)' }" data-trend-x-tick :data-trend-time="new Date(tick.at).toISOString()">{{ formatTickTime(tick.at) }}</text>
        </g>

        <g v-if="!hovered" aria-hidden="true">
          <template v-for="item in paths" :key="`end-${item.key}`">
            <circle v-if="item.end" :cx="item.end.x" :cy="item.end.y" r="2.5" :style="{ fill: item.color, stroke: 'var(--card)' }" stroke-width="1.5" />
          </template>
        </g>
        <g v-if="hovered" aria-hidden="true">
          <line :x1="hovered.x" :x2="hovered.x" :y1="plot.top" :y2="plot.bottom" style="stroke: var(--border)" stroke-width="1" stroke-dasharray="3 3" data-trend-crosshair />
          <template v-for="entry in hovered.entries" :key="`dot-${entry.key}`">
            <circle v-if="entry.value !== null" :cx="hovered.x" :cy="entry.y!" r="3.5" :style="{ fill: entry.color, stroke: 'var(--card)' }" stroke-width="2" />
          </template>
        </g>
      </svg>

      <div
        v-if="hovered"
        class="pointer-events-none absolute z-10 w-max min-w-[132px] rounded-lg border border-border bg-popover px-3 py-2 text-[11px] text-popover-foreground shadow-md"
        :style="tooltipStyle"
        data-trend-tooltip
        aria-hidden="true"
      >
        <div class="metric-number text-[10px] font-medium text-muted-foreground">{{ formatDateTime(hovered.time) }}</div>
        <div class="mt-1.5 flex flex-col gap-1">
          <div v-for="entry in hovered.entries" :key="`tip-${entry.key}`" class="flex items-center justify-between gap-4">
            <span class="flex items-center gap-1.5 text-muted-foreground"><span class="size-1.5 shrink-0 rounded-full" :style="{ backgroundColor: entry.color }" />{{ entry.label }}</span>
            <span class="metric-number font-medium text-foreground">{{ entry.value === null ? '—' : formatPercent(entry.value) }}</span>
          </div>
        </div>
      </div>
    </div>

    <div v-else :class="compact ? 'flex h-10 items-center justify-center rounded-md border border-dashed border-border px-2 text-[10px] text-muted-foreground' : 'flex h-9 items-center justify-between gap-3 rounded-md border border-dashed border-border px-2.5 text-[10px] text-muted-foreground'" role="img" :aria-label="ariaLabel">
      <span v-if="!compact">{{ formatTickTime(timeline.windowStart) }} — {{ formatTickTime(timeline.windowEnd) }}</span><span>暂无有效采样</span>
    </div>
  </div>
</template>
