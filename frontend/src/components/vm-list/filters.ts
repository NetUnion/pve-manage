import type { PowerState, SyncState, VM } from '@/lib/types'
import { clusterLabels, displayVmName, powerFrom } from '@/lib/format'

export type PowerFilter = 'all' | PowerState
export type SyncFilter = 'all' | SyncState

export interface VmFilters {
  search: string
  power: PowerFilter
  sync: SyncFilter
}

export const powerFilterOptions: { value: PowerFilter; label: string }[] = [
  { value: 'all', label: '全部电源' },
  { value: 'running', label: '运行中' },
  { value: 'stopped', label: '已停止' },
  { value: 'paused', label: '已暂停' },
  { value: 'unknown', label: '未知' },
]

export const syncFilterOptions: { value: SyncFilter; label: string }[] = [
  { value: 'all', label: '全部同步状态' },
  { value: 'synced', label: '已同步' },
  { value: 'pending', label: '待同步' },
  { value: 'syncing', label: '同步中' },
  { value: 'failed', label: '失败' },
]

export function filterVms(vms: VM[], filters: VmFilters): VM[] {
  const query = filters.search.trim().toLowerCase()
  return vms.filter((vm) => {
    if (filters.power !== 'all' && powerFrom(vm) !== filters.power) return false
    if (filters.sync !== 'all' && vm.sync_state !== filters.sync) return false
    if (!query) return true
    return (
      vm.vmname.toLowerCase().includes(query) ||
      displayVmName(vm).toLowerCase().includes(query) ||
      vm.ip.toLowerCase().includes(query) ||
      String(vm.vmid).includes(query) ||
      vm.owner_username.toLowerCase().includes(query)
    )
  })
}

export function clusterName(vm: Pick<VM, 'cluster_key'>): string {
  return clusterLabels[vm.cluster_key] ?? vm.cluster_key
}

export function nodeName(vm: Pick<VM, 'node' | 'target_node'>): string {
  return vm.node ?? vm.target_node ?? '—'
}

export function isSharedVm(vm: Pick<VM, 'owner_username' | 'shared_usernames'>, currentUsername = ''): boolean {
  return (Boolean(currentUsername) && vm.owner_username !== currentUsername) || vm.shared_usernames.length > 0
}

export function shareDetail(vm: Pick<VM, 'owner_username' | 'shared_usernames'>): string {
  const parts = [`所有者 ${vm.owner_username}`]
  if (vm.shared_usernames.length > 0) parts.push(`共享给 ${vm.shared_usernames.join('、')}`)
  return parts.join(' · ')
}
