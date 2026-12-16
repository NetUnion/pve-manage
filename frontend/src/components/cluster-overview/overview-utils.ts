import type { SampleState } from '@/lib/cluster-capacity'
import type { NodeOverview, StorageOverview } from '@/lib/types'

export interface StorageDisplay {
  storage: StorageOverview
  usedRatio: number | null
  remaining: number | null
  availableNodes: string[]
  unavailableNodes: string[]
  availabilityState: SampleState
  availabilityBadgeLabel: string
  availabilityBadgeVariant: 'secondary' | 'warning' | 'success'
  availableNodesLabel: string
  availableNodesText: string
  availableNodesClass: string
  trendSeries: Array<{
    key: string
    label: string
    color: string
    points: Array<{ at: string, value: number | null }>
  }>
}

export function barStyle(value: number | null) {
  return { width: `${Math.max(0, Math.min(1, value ?? 0)) * 100}%` }
}

export function nodeStatus(node: NodeOverview, nodesState: SampleState) {
  const connected = node.status === 'online' || node.status === 'offline'
  if (connected && nodesState === 'stale') {
    return { label: `上次采样${node.status === 'online' ? '在线' : '离线'}`, variant: 'warning' as const, dot: 'bg-warning' }
  }
  if (connected && nodesState === 'unknown') {
    return { label: '在线状态未知', variant: 'secondary' as const, dot: 'bg-muted-foreground' }
  }
  if (node.status === 'online') return { label: '在线', variant: 'success' as const, dot: 'bg-success' }
  if (node.status === 'offline') return { label: '离线', variant: 'danger' as const, dot: 'bg-danger' }
  return { label: '在线状态未知', variant: 'secondary' as const, dot: 'bg-muted-foreground' }
}

export function storageDisplay(
  storage: StorageOverview,
  nodes: NodeOverview[],
  nodesState: SampleState,
  storageState: SampleState,
): StorageDisplay {
  const usedRatio = storage.total && storage.used !== null ? storage.used / storage.total : null
  const remaining = storage.total !== null && storage.used !== null ? Math.max(0, storage.total - storage.used) : null
  const onlineNodes = new Set(nodes.filter((node) => node.status === 'online').map((node) => node.name))
  const availableNodes = storage.available_nodes.filter((node) => onlineNodes.has(node))
  const available = new Set(availableNodes)
  const unavailableNodes = storage.nodes.filter((node) => !available.has(node))
  const availabilityState: SampleState = nodesState === 'unknown' || storageState === 'unknown'
    ? 'unknown'
    : nodesState === 'stale' || storageState === 'stale' ? 'stale' : 'fresh'
  const hasAvailable = availableNodes.length > 0
  const availabilityBadgeLabel = availabilityState === 'unknown'
    ? '可用节点采样未知'
    : availabilityState === 'stale'
      ? hasAvailable ? '上次采样有可用节点' : '上次采样无可用节点'
      : hasAvailable ? '当前有可用节点' : '当前无可用节点'
  const availabilityBadgeVariant = availabilityState === 'unknown'
    ? 'secondary' as const
    : availabilityState === 'stale' || !hasAvailable ? 'warning' as const : 'success' as const
  const availableNodesLabel = availabilityState === 'unknown'
    ? '可用节点（采样未知）'
    : availabilityState === 'stale' ? '上次采样可用节点' : '当前可用节点'
  const availableNodesText = availableNodes.length
    ? availableNodes.join('、')
    : availabilityState === 'unknown' ? '未知' : '暂无'
  const availableNodesClass = availabilityState === 'fresh'
    ? hasAvailable ? 'text-success' : 'text-warning'
    : availabilityState === 'stale' ? 'text-warning' : 'text-muted-foreground'

  return {
    storage,
    usedRatio,
    remaining,
    availableNodes,
    unavailableNodes,
    availabilityState,
    availabilityBadgeLabel,
    availabilityBadgeVariant,
    availableNodesLabel,
    availableNodesText,
    availableNodesClass,
    trendSeries: [{
      key: 'used',
      label: '已用',
      color: 'var(--warning)',
      points: storage.history.map((point) => ({ at: point.at, value: point.used_ratio })),
    }],
  }
}
