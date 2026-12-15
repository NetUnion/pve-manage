<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { formatPercent, formatRate } from '@/lib/format'

const props = defineProps<{
  legend: string
  unit: 'percent' | 'rate'
  points: { time: string; value: number }[]
  color: string
  hours: number
}>()

const gradientId = useId()
const hoverIndex = ref<number | null>(null)

watch(() => props.points, () => {
  hoverIndex.value = null
})

function nicePercentMax(maxValue: number): number {
  if (!Number.isFinite(maxValue) || maxValue <= 0) return 0.1
  return Math.min(1, Math.max(0.1, Math.ceil(maxValue * 10) / 10))
}

function niceRateMax(maxValue: number): number {
  if (!Number.isFinite(maxValue) || maxValue <= 0) return 1024
  const base = 2 ** Math.floor(Math.log2(maxValue))
  const fraction = maxValue / base
  const steps = [1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10]
  const step = steps.find((candidate) => fraction <= candidate) ?? 10
  return step * base
}

const values = computed(() => props.points.map((point) => point.value).filter((value) => Number.isFinite(value)))

const stats = computed(() => {
  const list = values.value
  if (list.length === 0) return { average: 0, max: 0 }
  let sum = 0
  let max = 0
  for (const value of list) {
    sum += value
    if (value > max) max = value
  }
  return { average: sum / list.length, max }
})

const yMax = computed(() => (props.unit === 'percent' ? nicePercentMax(stats.value.max) : niceRateMax(stats.value.max)))
const coords = computed(() => {
  const count = props.points.length
  const max = yMax.value || 1
  return props.points.map((point, index) => ({
    x: count > 1 ? (index / (count - 1)) * 100 : 0,
    y: 100 - Math.min(100, Math.max(0, point.value / max)) * 100,
  }))
})

const linePath = computed(() => coords.value.map((coord, index) => `${index === 0 ? 'M' : 'L'}${coord.x.toFixed(2)},${coord.y.toFixed(2)}`).join(' '))

const areaPath = computed(() => {
  const list = coords.value
  if (list.length === 0 || !linePath.value) return ''
  const first = list[0]
  const last = list[list.length - 1]
  return `${linePath.value} L${last.x.toFixed(2)},100 L${first.x.toFixed(2)},100 Z`
})

const activeIndex = computed(() => hoverIndex.value ?? Math.max(0, props.points.length - 1))
const activePoint = computed(() => props.points[activeIndex.value] ?? null)
const activeCoord = computed(() => coords.value[activeIndex.value] ?? null)

const timeFormatter = new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })

function formatTime(time?: string): string {
  if (!time) return '—'
  const date = new Date(time)
  if (Number.isNaN(date.getTime())) return time
  return timeFormatter.format(date)
}

function formatValue(value: number, digits = 1): string {
  return props.unit === 'percent' ? formatPercent(value, digits) : formatRate(value)
}

function formatAxis(value: number): string {
  return props.unit === 'percent' ? formatPercent(value, 0) : formatRate(value)
}

const axisLabels = computed(() => [
  formatAxis(yMax.value),
  formatAxis(yMax.value / 2),
  formatAxis(0),
])

const hasActive = computed(() => activePoint.value !== null && activeCoord.value !== null)
const activeValueLabel = computed(() => (activePoint.value ? formatValue(activePoint.value.value) : '—'))
const activeTimeLabel = computed(() => {
  if (!activePoint.value) return ''
  return hoverIndex.value !== null ? formatTime(activePoint.value.time) : '最新'
})
const activeX = computed(() => activeCoord.value?.x ?? 0)
const activeY = computed(() => activeCoord.value?.y ?? 100)

const xLabels = computed(() => {
  const count = props.points.length
  if (count === 0) return []
  if (count === 1) return [formatTime(props.points[0].time)]
  const indexes = [0, Math.round((count - 1) / 3), Math.round(((count - 1) * 2) / 3), count - 1]
  return [...new Set(indexes)].map((index) => formatTime(props.points[index].time))
})

function updateHover(event: PointerEvent) {
  const target = event.currentTarget as HTMLElement | null
  if (!target || props.points.length === 0) return
  const rect = target.getBoundingClientRect()
  if (rect.width <= 0) return
  const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width))
  hoverIndex.value = Math.round(ratio * (props.points.length - 1))
}
</script>

<template>
  <figure class="min-w-0 rounded-lg border border-border bg-surface-subtle/40 p-3">
    <figcaption class="flex items-start justify-between gap-3">
      <div class="min-w-0">
        <div class="flex items-center gap-1.5">
          <span class="size-1.5 shrink-0 rounded-full" :style="{ backgroundColor: color }" aria-hidden="true" />
          <span class="truncate text-[11px] font-medium text-muted-foreground">{{ legend }}</span>
        </div>
        <div class="mt-1 flex items-baseline gap-1.5">
          <span class="text-xl font-semibold leading-6 tracking-[-0.025em] text-foreground tabular-nums">
            {{ activeValueLabel }}
          </span>
          <span class="text-[10px] text-muted-foreground tabular-nums">
            {{ activeTimeLabel }}
          </span>
        </div>
      </div>
      <div class="shrink-0 space-y-0.5 text-right text-[10px] leading-4 text-muted-foreground tabular-nums">
        <div>均值 <span class="text-foreground/80">{{ formatValue(stats.average) }}</span></div>
        <div>峰值 <span class="text-foreground/80">{{ formatValue(stats.max) }}</span></div>
      </div>
    </figcaption>

    <div class="mt-2.5 grid grid-cols-[64px_minmax(0,1fr)] gap-x-2">
      <div class="flex h-28 flex-col justify-between text-right text-[10px] leading-none whitespace-nowrap text-muted-foreground tabular-nums">
        <span v-for="(label, index) in axisLabels" :key="index">{{ label }}</span>
      </div>
      <div
        class="relative h-28 touch-pan-y select-none rounded-[3px] border border-grid-line bg-card"
        role="img"
        :aria-label="`${legend}最近 ${hours} 小时趋势，当前 ${activeValueLabel}`"
        @pointermove="updateHover"
        @pointerdown="updateHover"
        @pointerleave="hoverIndex = null"
      >
        <div
          v-for="offset in [0, 50, 100]"
          :key="`h-${offset}`"
          class="pointer-events-none absolute inset-x-0 border-t border-grid-line"
          :style="{ top: `${offset}%` }"
        />
        <div
          v-for="offset in [25, 50, 75]"
          :key="`v-${offset}`"
          class="pointer-events-none absolute inset-y-0 border-l border-grid-line/70"
          :style="{ left: `${offset}%` }"
        />

        <svg
          viewBox="0 0 100 100"
          preserveAspectRatio="none"
          class="pointer-events-none absolute inset-0 h-full w-full"
          aria-hidden="true"
        >
          <defs>
            <linearGradient :id="gradientId" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" :style="{ stopColor: color, stopOpacity: 0.2 }" />
              <stop offset="100%" :style="{ stopColor: color, stopOpacity: 0 }" />
            </linearGradient>
          </defs>
          <path v-if="areaPath" :d="areaPath" :fill="`url(#${gradientId})`" />
          <path
            v-if="linePath"
            :d="linePath"
            fill="none"
            :style="{ stroke: color }"
            stroke-width="1.5"
            stroke-linecap="round"
            stroke-linejoin="round"
            vector-effect="non-scaling-stroke"
          />
        </svg>

        <template v-if="hasActive">
          <div
            v-if="hoverIndex !== null"
            class="pointer-events-none absolute inset-y-0 border-l border-dashed border-muted-foreground/50"
            :style="{ left: `${activeX}%` }"
          />
          <span
            class="pointer-events-none absolute size-2 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-card"
            :style="{ left: `${activeX}%`, top: `${activeY}%`, backgroundColor: color }"
            aria-hidden="true"
          />
        </template>
      </div>
    </div>

    <div class="mt-1.5 grid grid-cols-[64px_minmax(0,1fr)] gap-x-2">
      <span />
      <div class="flex justify-between gap-2 text-[10px] leading-4 text-muted-foreground tabular-nums">
        <span v-for="(label, index) in xLabels" :key="index">{{ label }}</span>
      </div>
    </div>
  </figure>
</template>
