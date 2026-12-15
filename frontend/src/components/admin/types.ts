import type { SyncState } from '@/lib/mock-data'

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
