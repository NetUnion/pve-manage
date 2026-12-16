import type { AdminVMTask, SecurityGroupRule } from '@/lib/types'

export function taskKindLabel(kind: string): string {
  switch (kind) {
    case 'inventory_scan':
      return 'PVE 资源巡检'
    case 'provision':
      return '创建'
    case 'apply':
      return '配置'
    case 'power':
      return '电源'
    case 'reboot':
      return '重启'
    case 'delete':
      return '删除'
    default:
      return kind || '未知'
  }
}

export function taskStatusLabel(status: string): string {
  switch (status) {
    case 'pending':
      return '等待中'
    case 'running':
      return '执行中'
    case 'done':
      return '已完成'
    case 'failed':
      return '失败'
    case 'canceled':
      return '已取消'
    default:
      return status || '未知'
  }
}

export function isActiveTaskStatus(status: string): boolean {
  return status === 'pending' || status === 'running'
}

export function vmTaskKey(task: Pick<AdminVMTask, 'vm_id' | 'id'>): string {
  return `${task.vm_id}:${task.id}`
}

export function formatRulePorts(
  rule: Pick<SecurityGroupRule, 'protocol' | 'port_start' | 'port_end'>,
): string {
  if (rule.protocol === 'icmp') return '无端口'
  const start = typeof rule.port_start === 'number' && Number.isFinite(rule.port_start)
    ? rule.port_start
    : null
  const end = typeof rule.port_end === 'number' && Number.isFinite(rule.port_end)
    ? rule.port_end
    : null
  if (start === null && end === null) return '全部端口'
  if (start !== null && end !== null) return start === end ? `端口 ${start}` : `端口 ${start}-${end}`
  if (start !== null) return `端口 ${start}-`
  return `端口 -${end}`
}

export async function writeClipboard(text: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // Fall back to the legacy copy path below.
    }
  }
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.setAttribute('readonly', '')
  textarea.style.position = 'fixed'
  textarea.style.top = '-9999px'
  textarea.style.opacity = '0'
  document.body.appendChild(textarea)
  textarea.select()
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    document.body.removeChild(textarea)
  }
}

export function vmAction(task: AdminVMTask): string {
  if (task.kind === 'power') {
    switch (task.payload?.power) {
      case 'running': return '开机'
      case 'stopped': return '关机'
      case 'reboot': return '重启'
    }
  }
  if (task.kind === 'apply' && task.payload?.adopt) return '接管'
  return taskKindLabel(task.kind)
}

export function taskDuration(task: { started_at?: string | null; finished_at?: string | null }): string {
  if (!task.started_at || !task.finished_at) return '—'
  const seconds = (Date.parse(task.finished_at) - Date.parse(task.started_at)) / 1000
  if (!Number.isFinite(seconds) || seconds < 0) return '—'
  if (seconds < 1) return `${Math.round(seconds * 1000)} ms`
  if (seconds < 60) return `${seconds.toFixed(1)} 秒`
  return `${Math.floor(seconds / 60)} 分 ${Math.floor(seconds % 60)} 秒`
}
