import type { SyncState, VM } from '@/lib/types'

export type AdminVmSortKey =
  | 'name'
  | 'owner'
  | 'cluster'
  | 'node'
  | 'vmid'
  | 'power'
  | 'managed'
  | 'quota'
  | 'cpu'
  | 'memory'
  | 'disk_io'
  | 'network'
  | 'sync'

export type AdminVmSortDir = 'asc' | 'desc'

export type AdminVmMetricKey = 'cpu' | 'memory' | 'disk_io' | 'network'

const metricKeys: readonly AdminVmSortKey[] = ['cpu', 'memory', 'disk_io', 'network']

export function isAdminVmMetricKey(key: AdminVmSortKey): key is AdminVmMetricKey {
  return metricKeys.includes(key)
}

export type AdminVmManagedFilter = 'all' | 'managed' | 'unmanaged'

export type AdminVmSyncFilter = 'all' | SyncState

export function adminVmPower(vm: Pick<VM, 'real_status'>): 'running' | 'stopped' | 'paused' | 'unknown' {
  const power = vm.real_status.power
  return power === 'running' || power === 'stopped' || power === 'paused' ? power : 'unknown'
}

export function metricWindowLabel(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '近 30 天'
  const days = seconds / 86400
  if (days >= 1) return `近 ${Number.isInteger(days) ? days : days.toFixed(1)} 天`
  const hours = seconds / 3600
  return `近 ${Number.isInteger(hours) ? hours : hours.toFixed(1)} 小时`
}
