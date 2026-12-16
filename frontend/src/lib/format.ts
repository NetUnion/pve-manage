import type { VM } from './types'

export function formatPercent(value?: number | null, digits = 1): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '—'
  return `${(value * 100).toFixed(digits)}%`
}

export function formatBytes(value?: number | null): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '—'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
  let current = Math.max(0, value)
  let unit = 0
  while (current >= 1024 && unit < units.length - 1) {
    current /= 1024
    unit++
  }
  const digits = unit === 0 || current >= 100 ? 0 : current >= 10 ? 1 : 2
  return `${Number(current.toFixed(digits))} ${units[unit]}`
}

export function formatRate(value?: number | null): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '—'
  const units = ['B/s', 'KiB/s', 'MiB/s', 'GiB/s']
  let current = value
  let unit = 0
  while (current >= 1024 && unit < units.length - 1) {
    current /= 1024
    unit++
  }
  return `${current.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`
}

export function formatDateTime(value?: string | null): string {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat('zh-CN', {
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
  }).format(date)
}

export function formatUptime(seconds?: number): string {
  if (!seconds) return '—'
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  return days ? `${days} 天 ${hours} 小时` : `${hours} 小时`
}

export function displayVmName(vm: Pick<VM, 'owner_username' | 'vmname'>): string {
  const prefix = `${vm.owner_username}-`
  return vm.vmname.startsWith(prefix) ? vm.vmname.slice(prefix.length) : vm.vmname
}

export function powerFrom(vm: Pick<VM, 'real_status'>): 'running' | 'stopped' | 'paused' | 'unknown' {
  const power = vm.real_status.power
  return power === 'running' || power === 'stopped' || power === 'paused' ? power : 'unknown'
}

export const clusterLabels: Record<string, string> = {
  cnss_sg2: 'CNSS · SG2',
  nscc_gpu: 'NSCC · GPU',
  netunion_prod: 'NetUnion · Prod',
}
