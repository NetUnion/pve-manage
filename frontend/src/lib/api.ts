import { beginVMIntent, setVMAccount } from './vmIntent'
import type {
  AdoptVmInput,
  ClusterOverviewRange,
  ClusterOverviewResponse,
  ConfigOptions,
  CreateVmInput,
  Items,
  MaintenanceTask,
  Me,
  PatchVmInput,
  PowerAction,
  SSHKey,
  SSHKeyInput,
  SecurityGroup,
  SecurityGroupInput,
  Template,
  UserRow,
  VM,
  AdminVMTask,
} from './types'

export class ApiError extends Error {
  constructor(
    message: string,
    public readonly status: number,
    public readonly payload?: unknown,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

export type ApiRequestInit = Omit<RequestInit, 'body'> & { body?: unknown }

let unauthorizedHandler: (() => void) | undefined

export function setUnauthorizedHandler(handler: () => void) {
  unauthorizedHandler = handler
}

async function responsePayload(response: Response): Promise<unknown> {
  if (response.status === 204) return undefined
  const text = await response.text()
  if (!text) return undefined
  try { return JSON.parse(text) as unknown } catch { return text }
}

export async function api<T>(path: string, options: ApiRequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers)
  headers.set('Accept', 'application/json')
  let body: BodyInit | undefined
  if (options.body !== undefined) {
    if (typeof options.body === 'string' || options.body instanceof FormData || options.body instanceof Blob) {
      body = options.body
    } else {
      headers.set('Content-Type', 'application/json')
      body = JSON.stringify(options.body)
    }
  }

  const finish = await beginVMIntent(path, options.method, body, headers)
  let response: Response
  try {
    response = await fetch(path, {
      ...options,
      body,
      headers,
      credentials: 'same-origin',
      redirect: 'manual',
    })
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    throw new ApiError('网络连接失败，请检查服务状态后重试。', 0)
  }

  if (response.type === 'opaqueredirect' || response.status === 401) {
    querySessionExpired()
    throw new ApiError('登录会话已失效，请重新登录。', 401)
  }

  const payload = await responsePayload(response)
  finish?.(response.status)
  if (!response.ok) {
    const serverMessage = typeof payload === 'object' && payload !== null && 'error' in payload && typeof payload.error === 'string'
      ? payload.error
      : undefined
    throw new ApiError(serverMessage ?? `请求失败（HTTP ${response.status}）。`, response.status, payload)
  }
  return payload as T
}

function querySessionExpired() {
  unauthorizedHandler?.()
}

export const getMe = async () => {
  const me = await api<Me>('/api/me')
  setVMAccount(me.username)
  return me
}
export const getConfigOptions = () => api<ConfigOptions>('/api/config/options')
export const getClusterOverview = (range: ClusterOverviewRange = '24h') => api<ClusterOverviewResponse>(
  `/api/cluster-overview${range === '24h' ? '' : `?range=${range}`}`,
)
export const listVMs = () => api<Items<VM>>('/api/vms')
export const getVM = (id: number) => api<VM>(`/api/vms/${id}`)
export const createVM = (input: CreateVmInput) => api<VM>('/api/vms', { method: 'POST', body: input })
export const patchVM = (id: number, input: PatchVmInput) => api<VM>(`/api/vms/${id}`, { method: 'PATCH', body: input })
export const deleteVM = (id: number) => api<unknown>(`/api/vms/${id}`, { method: 'DELETE' })
export const restoreVM = (id: number) => api<unknown>(`/api/vms/${id}/restore`, { method: 'POST' })
export const deleteNowVM = (id: number) => api<unknown>(`/api/vms/${id}/delete-now`, { method: 'POST' })
export const setVMPower = (id: number, power: PowerAction) => api<unknown>(`/api/vms/${id}/power`, { method: 'POST', body: { power } })
export const pauseVMTasks = (id: number) => api<unknown>(`/api/vms/${id}/tasks/pause`, { method: 'POST' })
export const resumeVMTasks = (id: number) => api<unknown>(`/api/vms/${id}/tasks/resume`, { method: 'POST' })
export const retryVMTask = (vmId: number, taskId: number) => api<unknown>(`/api/vms/${vmId}/tasks/${taskId}/retry`, { method: 'POST' })

export const listSecurityGroups = () => api<Items<SecurityGroup>>('/api/security-groups')
export const getSecurityGroup = (name: string) => api<SecurityGroup>(`/api/security-groups/${encodeURIComponent(name)}`)
export const createSecurityGroup = (input: SecurityGroupInput) => api<unknown>('/api/security-groups', { method: 'POST', body: input })
export const patchSecurityGroup = (name: string, input: SecurityGroupInput) => api<unknown>(`/api/security-groups/${encodeURIComponent(name)}`, { method: 'PATCH', body: input })
export const deleteSecurityGroup = (name: string) => api<unknown>(`/api/security-groups/${encodeURIComponent(name)}`, { method: 'DELETE' })

export const listSSHKeys = () => api<Items<SSHKey>>('/api/ssh-keys')
export const createSSHKey = (input: SSHKeyInput) => api<unknown>('/api/ssh-keys', { method: 'POST', body: input })
export const deleteSSHKey = (id: number) => api<unknown>(`/api/ssh-keys/${id}`, { method: 'DELETE' })
export const listTemplates = (clusterKey?: string) => api<Items<Template>>(`/api/templates${clusterKey ? `?cluster_key=${encodeURIComponent(clusterKey)}` : ''}`)

export const listAdminVMs = () => api<Items<VM>>('/api/admin/vms')
export const adoptVM = (id: number, input: AdoptVmInput) => api<unknown>(`/api/admin/vms/${id}/adopt`, { method: 'POST', body: input })
export const patchAdminVMIP = (id: number, ip: string) => api<unknown>(`/api/admin/vms/${id}`, { method: 'PATCH', body: { ip } })
export const setVMQuotaExempt = (id: number, quotaExempt: boolean) => api<unknown>(`/api/admin/vms/${id}/quota-exempt`, { method: 'PATCH', body: { quota_exempt: quotaExempt } })
export const listAdminUsers = () => api<Items<UserRow>>('/api/admin/users')
export const listAdminSecurityGroups = () => api<Items<SecurityGroup>>('/api/admin/security-groups')
export const listAdminSSHKeys = () => api<Items<SSHKey>>('/api/admin/ssh-keys')
export const listAdminVMTasks = (includeCompleted = false) => api<Items<AdminVMTask>>(`/api/admin/vm-tasks?include_completed=${includeCompleted ? '1' : '0'}`)
export const listMaintenanceTasks = () => api<Items<MaintenanceTask> & {
  inventory?: { succeeded: number; failed: number; next_at: string | null }
}>('/api/admin/maintenance-tasks')
export const requestInventoryScan = () => api<{ id: number; created: boolean }>(
  '/api/admin/maintenance-tasks/inventory-scan', { method: 'POST' },
)

export async function logout() {
  const response = await fetch('/auth/logout', { method: 'POST', credentials: 'same-origin', redirect: 'manual' })
  if (response.type !== 'opaqueredirect' && !response.ok) {
    throw new ApiError(`退出请求失败（HTTP ${response.status}）。`, response.status)
  }
}
