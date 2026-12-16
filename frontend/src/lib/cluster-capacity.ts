import type { ClusterOverviewCluster, OptionItem, StorageOverview } from './types'

export const NODE_SAMPLE_STALE_AFTER = 90_000
export const STORAGE_SAMPLE_STALE_AFTER = 180_000

export type SampleState = 'fresh' | 'stale' | 'unknown'

export function sampleState(value: string | null, staleAfter: number, now = Date.now()): SampleState {
  if (!value) return 'unknown'
  const timestamp = Date.parse(value)
  if (!Number.isFinite(timestamp)) return 'unknown'
  return now - timestamp > staleAfter ? 'stale' : 'fresh'
}

export interface CreateNodeCapacity {
  name: string
  cpuModel: string | null
  cpuCores: number | null
  memoryBytes: number | null
  memoryFreeBytes: number | null
  localStorageBytes: number | null
}

export interface CreateCapacityResult {
  nodes: CreateNodeCapacity[]
  unavailableNodes: string[]
  sharedStorage: { name: string; storageBytes: number | null } | null
  storageRecords: StorageOverview[]
}

function remainder(total: number | null, allocated: number | null): number | null {
  if (total === null || allocated === null) return null
  return Math.max(0, total - allocated)
}

export function calculateCreateCapacity(
  cluster: ClusterOverviewCluster | null | undefined,
  cpu: OptionItem | null | undefined,
  storage: OptionItem | null | undefined,
  storageKey: string,
): CreateCapacityResult {
  const empty: CreateCapacityResult = { nodes: [], unavailableNodes: [], sharedStorage: null, storageRecords: [] }
  if (!cluster || !cpu || !storage || !storageKey) return empty

  const storageRecords = cluster.storages.filter((item) => item.key === storageKey)
  if (!storageRecords.length) return empty

  const configuredCpuNodes = cpu.node?.length ? new Set(cpu.node) : null
  const configuredStorageNodes = storage.node?.length ? new Set(storage.node) : null
  const scopedNodes = cluster.nodes.filter((node) => {
    if (configuredCpuNodes && !configuredCpuNodes.has(node.name)) return false
    if (configuredStorageNodes && !configuredStorageNodes.has(node.name)) return false
    return storageRecords.some((item) => item.nodes.includes(node.name))
  })
  const availableNodes = scopedNodes
    .filter((node) => node.status === 'online')
    .filter((node) => storageRecords.some((item) => item.available_nodes.includes(node.name)))
  const availableNames = new Set(availableNodes.map((node) => node.name))
  const sharedRecord = storageRecords[0]!.shared ? storageRecords[0]! : null

  return {
    nodes: availableNodes.map((node) => {
      const localStorage = sharedRecord ? null : storageRecords.find((item) => item.nodes.includes(node.name))
      return {
        name: node.name,
        cpuModel: node.cpu_model,
        cpuCores: remainder(node.cpus, node.allocated_cpu),
        memoryBytes: remainder(node.mem_total, node.allocated_mem),
        memoryFreeBytes: remainder(node.mem_total, node.mem_used),
        localStorageBytes: localStorage ? remainder(localStorage.total, localStorage.used) : null,
      }
    }),
    unavailableNodes: scopedNodes.map((node) => node.name).filter((name) => !availableNames.has(name)),
    sharedStorage: sharedRecord ? {
      name: sharedRecord.name,
      storageBytes: remainder(sharedRecord.total, sharedRecord.used),
    } : null,
    storageRecords,
  }
}
