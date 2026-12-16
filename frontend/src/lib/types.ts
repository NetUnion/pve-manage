export type SyncState = 'synced' | 'pending' | 'syncing' | 'failed' | 'deleting' | 'unmanaged'
export type PowerState = 'running' | 'stopped' | 'paused' | 'unknown'
export type PowerAction = 'running' | 'stopped' | 'reboot'
export type TaskStatus = 'pending' | 'running' | 'done' | 'failed' | 'canceled'
export type ClusterOverviewRange = '1h' | '6h' | '24h' | '7d'

export interface Quota {
  number: number
  cpu: number
  memory: number
  storage: number
  security_group: number
  uestc: 'choose' | 'force' | string
}

export interface Usage {
  count: number
  cpu: number
  memory: number
  storage: number
  security_group: number
}

export interface Me {
  username: string
  email: string
  name: string
  groups: string[]
  is_admin: boolean
  quota?: Quota
  usage?: Usage
}

export type UserRow = Me

export interface OptionItem {
  key: string
  name: string
  limit: number
  memory_limit?: number
  node?: string[]
}

export interface NetworkOption {
  key: string
  uestc: 'choose' | 'force'
  ipv4: { type: string; start_ip: string; cidr: number; gateway: string }
  ipv6: { type: string }
  ipfilter: string[]
}

export interface ClusterOption {
  key: string
  name: string
  limit: number
  start_vmid: number
  cpu: OptionItem[]
  storage: OptionItem[]
  network: NetworkOption[]
}

export interface ConfigOptions { clusters: ClusterOption[] }

export interface VMConfig {
  cpu_key?: string
  cpu_cores?: number
  memory_gb?: number
  storage_key?: string
  disk_gb?: number
  bridge_key?: string
  gateway?: string
  boot_order?: string
  template_vmid?: number
  os?: string
  [key: string]: unknown
}

export interface VMRealStatus {
  power?: PowerState | string
  uptime?: number
  cpu?: number
  mem?: number
  maxmem?: number
  disk?: number
  maxdisk?: number
  [key: string]: unknown
}

export interface VMMetrics {
  window_seconds: number
  samples: number
  cpu: number
  memory: number
  disk_io: number
  network: number
}

export interface VMMetricPoint {
  time: string
  cpu: number
  memory: number
  disk_read?: number
  disk_write?: number
  disk_io: number
  network: number
}

export interface VMTask {
  id: number
  vm_id: number
  seq: number
  kind: string
  payload?: Record<string, unknown>
  status: TaskStatus | string
  error?: string | null
  attempt_count: number
  created_at: string
  updated_at: string
  started_at?: string | null
  finished_at?: string | null
}

export interface VM {
  id: number
  owner_username: string
  cluster_key: string
  vmid: number
  vmname: string
  ip: string
  node?: string
  target_node?: string
  sshkeys: string[]
  shared_usernames: string[]
  security_group_name: string
  uestc_restricted: boolean
  quota_exempt: boolean
  managed: boolean
  task_queue_paused: boolean
  config: VMConfig
  prefer_status?: Record<string, unknown>
  real_status: VMRealStatus
  sync_state: SyncState | string
  sync_error?: string | null
  version: number
  created_at: string
  updated_at: string
  deleted_at?: string | null
  delete_started_at?: string | null
  delete_requested_at?: string | null
  delete_execute_after?: string | null
  password?: string
  console_url?: string
  tasks?: VMTask[]
  metrics?: VMMetrics | null
  metrics_history?: VMMetricPoint[]
}

export interface CreateVmInput {
  cluster_key: string
  vmname: string
  password?: string
  cpu_key: string
  cpu_cores: number
  memory_gb: number
  storage_key: string
  disk_gb: number
  bridge_key: string
  boot_order: string
  template_vmid: number
  ssh_key_ids: number[]
  shared_usernames: string[]
  security_group_name: string
  uestc_restricted: boolean
  power?: PowerAction
}

export interface PatchVmInput {
  owner_username?: string
  vmname?: string
  password?: string
  cpu_key?: string
  cpu_cores?: number
  memory_gb?: number
  storage_key?: string
  disk_gb?: number
  bridge_key?: string
  boot_order?: string
  template_vmid?: number
  ssh_key_ids?: number[]
  shared_usernames?: string[]
  security_group_name?: string
  uestc_restricted?: boolean
  quota_exempt?: boolean
  power?: PowerAction
}

export interface AdoptVmInput {
  owner_username: string
  vmname: string
  ip: string
  password?: string
  cpu_key: string
  cpu_cores: number
  memory_gb: number
  storage_key: string
  disk_gb: number
  bridge_key: string
  boot_order: string
  ssh_key_ids: number[]
  shared_usernames: string[]
  security_group_owner: string
  security_group_name: string
  uestc_restricted: boolean
  quota_exempt?: boolean
  power?: PowerAction
}

export type FirewallDirection = 'in' | 'out'
export type FirewallAction = 'accept' | 'drop'
export type FirewallEtherType = 'ipv4' | 'ipv6'
export type FirewallProtocol = 'tcp' | 'udp' | 'icmp'

export interface SecurityGroupRule {
  direction: FirewallDirection
  action: FirewallAction
  ethertype: FirewallEtherType
  protocol: FirewallProtocol
  cidr: string
  port_start?: number | null
  port_end?: number | null
}

export interface SecurityGroup {
  id: number
  owner_username: string
  name: string
  policy_in: FirewallAction
  policy_out: FirewallAction
  rules: SecurityGroupRule[]
  created_at: string
  updated_at: string
}

export interface SecurityGroupInput {
  name: string
  policy_in: FirewallAction
  policy_out: FirewallAction
  rules: SecurityGroupRule[]
}

export interface SSHKey {
  id: number
  owner_username: string
  name: string
  public_key: string
  created_at: string
  updated_at: string
}

export interface SSHKeyInput { name: string; public_key: string }

export interface Template {
  id: number
  cluster_key: string
  template_vmid: number
  name: string
  description?: string | null
  os_type?: string | null
  real_status: Record<string, unknown>
  last_seen_at: string
  created_at: string
  updated_at: string
}

export interface AdminVMTask extends VMTask {
  owner_username: string
  cluster_key: string
  vmid: number
  vmname: string
  node?: string
  managed: boolean
  quota_exempt: boolean
  sync_state: string
}

export interface MaintenanceTask {
  id: number
  kind: string
  payload: Record<string, unknown>
  status: TaskStatus | string
  error?: string | null
  created_at: string
  updated_at: string
  started_at?: string | null
  finished_at?: string | null
}

export interface NodeMetricPoint {
  at: string
  cpu_ratio: number | null
  mem_ratio: number | null
}

export interface NodeOverview {
  name: string
  status: string
  cpu_model: string | null
  cpus: number | null
  cpu_ratio: number | null
  mem_used: number | null
  mem_total: number | null
  vm_count: number | null
  allocated_cpu: number | null
  allocated_mem: number | null
  history: NodeMetricPoint[]
}

export interface StorageMetricPoint {
  at: string
  used_ratio: number | null
}

export interface StorageOverview {
  key: string
  name: string
  type: string
  shared: boolean
  configured: boolean
  nodes: string[]
  available_nodes: string[]
  used: number | null
  total: number | null
  history: StorageMetricPoint[]
}

export interface ClusterOverviewCluster {
  key: string
  name: string
  nodes_at: string | null
  storage_at: string | null
  nodes: NodeOverview[]
  storages: StorageOverview[]
}

export interface ClusterOverviewResponse { clusters: ClusterOverviewCluster[] }

export interface Items<T> { items: T[] }
