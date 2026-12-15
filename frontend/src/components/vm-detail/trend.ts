import type { VMMetricPoint } from '@/lib/mock-data'

export type TrendRange = '1h' | '6h' | '24h'

export interface TrendRangeMeta {
  key: TrendRange
  label: string
  name: string
  points: number
}

export const TREND_RANGES: readonly TrendRangeMeta[] = [
  { key: '1h', label: '1h', name: '1 小时', points: 12 },
  { key: '6h', label: '6h', name: '6 小时', points: 72 },
  { key: '24h', label: '24h', name: '24 小时', points: 288 },
]

export function trendRangeMeta(key: TrendRange): TrendRangeMeta {
  return TREND_RANGES.find((item) => item.key === key) ?? TREND_RANGES[0]!
}

export const SERIES_COLORS = {
  cpu: 'var(--primary)',
  memory: '#8b5cf6',
  disk: 'var(--warning)',
  network: 'var(--success)',
} as const

export interface ChartSeries {
  key: string
  label: string
  color: string
  value: (point: VMMetricPoint) => number
  format: (value: number) => string
}

let chartIdSequence = 0

export function nextTrendChartId(): string {
  chartIdSequence += 1
  return `vm-trend-${chartIdSequence}`
}
