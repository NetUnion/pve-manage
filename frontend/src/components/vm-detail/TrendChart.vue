<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { formatDateTime, formatPercent, formatRate } from '@/lib/format'
import type { VMMetricPoint } from '@/lib/mock-data'
import { nextTrendChartId, type ChartSeries } from './trend'

const props = withDefaults(defineProps<{
  points: VMMetricPoint[]
  series: ChartSeries[]
  mode: 'percent' | 'rate'
  chartLabel: string
  withDate?: boolean
}>(), { withDate: false })

const uid = nextTrendChartId()
const containerRef = ref<HTMLDivElement | null>(null)
const width = ref(640)
const hoverIndex = ref(-1)
let observer: ResizeObserver | null = null

const height = computed(() => (width.value < 460 ? 196 : 224))

const padding = computed(() => ({
  top: 14,
  right: 12,
  bottom: 30,
  left: props.mode === 'rate' ? 72 : 36,
}))

const plot = computed(() => ({
  left: padding.value.left,
  right: Math.max(padding.value.left + 20, width.value - padding.value.right),
  top: padding.value.top,
  bottom: height.value - padding.value.bottom,
}))

const plotWidth = computed(() => plot.value.right - plot.value.left)
const plotHeight = computed(() => plot.value.bottom - plot.value.top)

function safeValue(value: number): number {
  return Number.isFinite(value) ? Math.max(0, value) : 0
}

function niceCeil(value: number): number {
  if (!Number.isFinite(value) || value <= 0) return 1
  const exponent = Math.floor(Math.log10(value))
  const fraction = value / 10 ** exponent
  const niceFraction = fraction <= 1 ? 1 : fraction <= 2 ? 2 : fraction <= 2.5 ? 2.5 : fraction <= 5 ? 5 : 10
  return niceFraction * 10 ** exponent
}

function niceRateMax(maxBytes: number): number {
  if (!Number.isFinite(maxBytes) || maxBytes <= 0) return 1024
  let scale = 1
  while (maxBytes / scale >= 1024 && scale < 1024 ** 4) scale *= 1024
  let nice = niceCeil(maxBytes / scale)
  if (nice > 1024 && scale < 1024 ** 4) {
    scale *= 1024
    nice = niceCeil(maxBytes / scale)
  }
  return nice * scale
}

const domainMax = computed(() => {
  let max = 0
  for (const point of props.points) {
    for (const item of props.series) {
      const value = safeValue(item.value(point))
      if (value > max) max = value
    }
  }
  if (props.mode === 'percent') return Math.max(1, max)
  return niceRateMax(max)
})

interface YTick {
  label: string
  y: number
}

const yTicks = computed<YTick[]>(() => {
  const max = domainMax.value
  return [0, 0.25, 0.5, 0.75, 1].map((ratio) => {
    const value = max * ratio
    return {
      y: plot.value.bottom - plotHeight.value * ratio,
      label: props.mode === 'percent' ? formatPercent(value, 0) : formatRate(value),
    }
  })
})

const xTickIndices = computed<number[]>(() => {
  const count = props.points.length
  if (count === 0) return []
  if (count === 1) return [0]
  const plotW = plotWidth.value
  const target = props.withDate
    ? plotW < 400 ? 3 : plotW < 540 ? 4 : 6
    : plotW < 280 ? 4 : plotW < 480 ? 5 : 6
  const ticks = Math.min(count, target)
  const seen = new Set<number>()
  for (let index = 0; index < ticks; index += 1) {
    seen.add(Math.round((index * (count - 1)) / (ticks - 1)))
  }
  return [...seen].sort((a, b) => a - b)
})

function xForIndex(index: number): number {
  const count = props.points.length
  if (count <= 1) return plot.value.left + plotWidth.value / 2
  return plot.value.left + (index / (count - 1)) * plotWidth.value
}

function formatTickTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  const pad = (value: number) => String(value).padStart(2, '0')
  const time = `${pad(date.getHours())}:${pad(date.getMinutes())}`
  if (!props.withDate) return time
  return `${pad(date.getMonth() + 1)}/${pad(date.getDate())} ${time}`
}

interface ChartPoint {
  x: number
  time: string
  values: Record<string, number>
  ys: Record<string, number>
}

const chartPoints = computed<ChartPoint[]>(() => {
  const count = props.points.length
  const left = plot.value.left
  const bottom = plot.value.bottom
  const domain = domainMax.value
  const spacing = plotWidth.value
  return props.points.map((point, index) => {
    const x = count <= 1 ? left + spacing / 2 : left + (index / (count - 1)) * spacing
    const values: Record<string, number> = {}
    const ys: Record<string, number> = {}
    for (const item of props.series) {
      const value = safeValue(item.value(point))
      values[item.key] = value
      const ratio = Math.max(0, Math.min(1, value / domain))
      ys[item.key] = bottom - ratio * plotHeight.value
    }
    return { x, time: point.time, values, ys }
  })
})

interface SeriesPath {
  series: ChartSeries
  line: string
  area: string
}

function round2(value: number): number {
  return Math.round(value * 100) / 100
}

const paths = computed<SeriesPath[]>(() => {
  const points = chartPoints.value
  const base = plot.value.bottom
  return props.series.map((item) => {
    const coords = points.map((point) => ({ x: point.x, y: point.ys[item.key] ?? base }))
    if (coords.length === 0) return { series: item, line: '', area: '' }
    const line = coords
      .map((coord, index) => `${index === 0 ? 'M' : 'L'} ${round2(coord.x)} ${round2(coord.y)}`)
      .join(' ')
    const first = coords[0]!
    const last = coords[coords.length - 1]!
    const area = `${line} L ${round2(last.x)} ${round2(base)} L ${round2(first.x)} ${round2(base)} Z`
    return { series: item, line, area }
  })
})

const lastChartPoint = computed<ChartPoint | null>(() => {
  const points = chartPoints.value
  return points.length > 0 ? points[points.length - 1]! : null
})

const hovered = computed<ChartPoint | null>(() => (
  hoverIndex.value >= 0 ? chartPoints.value[hoverIndex.value] ?? null : null
))

const tooltipStyle = computed(() => {
  if (!hovered.value) return {}
  const half = 92
  const maxLeft = Math.max(half, width.value - half)
  const left = Math.min(Math.max(hovered.value.x, half), maxLeft)
  return {
    left: `${left}px`,
    top: '6px',
    transform: 'translateX(-50%)',
  }
})

function onPointerMove(event: PointerEvent) {
  if (chartPoints.value.length === 0) return
  const svg = event.currentTarget as SVGSVGElement | null
  if (!svg) return
  const rect = svg.getBoundingClientRect()
  if (!rect.width) return
  const internalX = ((event.clientX - rect.left) / rect.width) * width.value
  const count = chartPoints.value.length
  if (count === 1) {
    hoverIndex.value = 0
    return
  }
  const ratio = (internalX - plot.value.left) / Math.max(1, plotWidth.value)
  const clamped = Math.max(0, Math.min(1, ratio))
  hoverIndex.value = Math.round(clamped * (count - 1))
}

function clearHover() {
  hoverIndex.value = -1
}

function updateWidth() {
  const el = containerRef.value
  if (!el) return
  const next = Math.floor(el.clientWidth)
  if (next > 0 && next !== width.value) width.value = next
}

watch(() => props.points, () => {
  hoverIndex.value = -1
})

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
  <div ref="containerRef" class="relative min-w-0">
    <svg
      :width="width"
      :height="height"
      :viewBox="`0 0 ${width} ${height}`"
      preserveAspectRatio="xMidYMid meet"
      class="block max-w-full touch-pan-y select-none"
      role="img"
      :aria-label="chartLabel"
      @pointermove="onPointerMove"
      @pointerleave="clearHover"
      @pointercancel="clearHover"
    >
      <defs>
        <linearGradient
          v-for="item in series"
          :key="item.key"
          :id="`${uid}-${item.key}`"
          x1="0"
          y1="0"
          x2="0"
          y2="1"
        >
          <stop offset="0%" :style="{ stopColor: item.color, stopOpacity: 0.18 }" />
          <stop offset="100%" :style="{ stopColor: item.color, stopOpacity: 0.01 }" />
        </linearGradient>
      </defs>

      <rect x="0" y="0" :width="width" :height="height" fill="transparent" />

      <g aria-hidden="true">
        <line
          v-for="(tick, tickIndex) in yTicks"
          :key="`y-${tickIndex}`"
          :x1="plot.left"
          :x2="plot.right"
          :y1="tick.y"
          :y2="tick.y"
          style="stroke: var(--grid-line)"
          stroke-width="1"
        />
        <line
          v-for="index in xTickIndices"
          :key="`x-${index}`"
          :x1="xForIndex(index)"
          :x2="xForIndex(index)"
          :y1="plot.top"
          :y2="plot.bottom"
          style="stroke: var(--grid-line)"
          stroke-width="1"
          stroke-opacity="0.65"
        />
      </g>

      <g aria-hidden="true">
        <path
          v-for="item in paths"
          :key="`area-${item.series.key}`"
          :d="item.area"
          :style="{ fill: `url(#${uid}-${item.series.key})` }"
        />
      </g>

      <g aria-hidden="true">
        <path
          v-for="item in paths"
          :key="`line-${item.series.key}`"
          :d="item.line"
          fill="none"
          :style="{ stroke: item.series.color }"
          stroke-width="1.75"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </g>

      <g aria-hidden="true" class="metric-number" font-size="10">
        <text
          v-for="(tick, tickIndex) in yTicks"
          :key="`yl-${tickIndex}`"
          :x="plot.left - 8"
          :y="tick.y + 3.5"
          text-anchor="end"
          :style="{ fill: 'var(--muted-foreground)' }"
        >{{ tick.label }}</text>
        <text
          v-for="index in xTickIndices"
          :key="`xl-${index}`"
          :x="xForIndex(index)"
          :y="height - 8"
          :text-anchor="index === 0 ? 'start' : index === points.length - 1 ? 'end' : 'middle'"
          :style="{ fill: 'var(--muted-foreground)' }"
        >{{ formatTickTime(points[index]?.time ?? '') }}</text>
      </g>

      <g v-if="!hovered && lastChartPoint" aria-hidden="true">
        <circle
          v-for="item in series"
          :key="`end-${item.key}`"
          :cx="lastChartPoint.x"
          :cy="lastChartPoint.ys[item.key] ?? plot.bottom"
          r="2.5"
          :style="{ fill: item.color, stroke: 'var(--card)' }"
          stroke-width="1.5"
        />
      </g>

      <g v-if="hovered" aria-hidden="true">
        <line
          :x1="hovered.x"
          :x2="hovered.x"
          :y1="plot.top"
          :y2="plot.bottom"
          style="stroke: var(--border)"
          stroke-width="1"
          stroke-dasharray="3 3"
        />
        <circle
          v-for="item in series"
          :key="`dot-${item.key}`"
          :cx="hovered.x"
          :cy="hovered.ys[item.key] ?? plot.bottom"
          r="3.5"
          :style="{ fill: item.color, stroke: 'var(--card)' }"
          stroke-width="2"
        />
      </g>
    </svg>

    <div
      v-if="hovered"
      class="pointer-events-none absolute z-10 w-max min-w-[132px] rounded-lg border border-border bg-popover px-3 py-2 text-[11px] text-popover-foreground shadow-md"
      :style="tooltipStyle"
      aria-hidden="true"
    >
      <div class="metric-number text-[10px] font-medium text-muted-foreground">{{ formatDateTime(hovered.time) }}</div>
      <div class="mt-1.5 flex flex-col gap-1">
        <div v-for="item in series" :key="`tip-${item.key}`" class="flex items-center justify-between gap-4">
          <span class="flex items-center gap-1.5 text-muted-foreground">
            <span class="size-1.5 shrink-0 rounded-full" :style="{ backgroundColor: item.color }" />{{ item.label }}
          </span>
          <span class="metric-number font-medium text-foreground">{{ item.format(hovered.values[item.key] ?? 0) }}</span>
        </div>
      </div>
    </div>
  </div>
</template>
