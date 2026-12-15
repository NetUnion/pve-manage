import { clusterLabels } from '@/lib/format'
import type { FirewallAction } from '@/lib/types'

export function normalizePolicy(value: string | null | undefined): FirewallAction {
  return value?.trim().toLowerCase() === 'drop' ? 'drop' : 'accept'
}

export function shortPublicKey(value: string): string {
  const compact = value.replace(/\s+/g, ' ').trim()
  return compact.length > 96 ? `${compact.slice(0, 96)}…` : compact
}

export function templateClusterLabel(clusterKey: string): string {
  return clusterLabels[clusterKey] ?? clusterKey
}
