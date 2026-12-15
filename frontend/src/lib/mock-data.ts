export type DemoScenario = 'default' | 'empty' | 'error' | 'loading'
export type SyncState = 'synced' | 'pending' | 'syncing' | 'failed'
export type PowerState = 'running' | 'stopped' | 'paused' | 'unknown'

export interface DemoUser {
  username: string
  name: string
  email: string
  groups: string[]
  is_admin: boolean
}

export interface VMConfig {
  cpu_key: string
  cpu_cores: number
  memory_gb: number
  storage_key: string
  disk_gb: number
  bridge_key: string
  gateway: string
  boot_order: string
  template_vmid: number
  os: string
}

export interface VMRealStatus {
  power: PowerState
  uptime?: number
  cpu?: number
  mem?: number
  maxmem?: number
  disk?: number
  maxdisk?: number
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
  disk_read: number
  disk_write: number
  disk_io: number
  network: number
}

export interface VMTask {
  id: number
  vm_id: number
  seq: number
  kind: 'provision' | 'apply' | 'power' | 'reboot' | 'delete'
  status: 'pending' | 'running' | 'done' | 'failed'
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
  real_status: VMRealStatus
  sync_state: SyncState
  sync_error?: string | null
  version: number
  created_at: string
  updated_at: string
  metrics?: VMMetrics | null
  metrics_history?: VMMetricPoint[]
  tasks?: VMTask[]
  password?: string
  console_url?: string
}

export interface ClusterMetricPoint {
  time: string
  cpu: number
  memory: number
  storage: number
  network: number
}

export const currentUser: DemoUser = {
  username: 'yifan.chen',
  name: 'Yifan Chen',
  email: 'yifan.chen@netunion.org',
  groups: ['NetUnion', 'CNSS'],
  is_admin: true,
}

export const demoScenarioLabels: Record<DemoScenario, string> = {
  default: '正常数据',
  empty: '空状态',
  error: '加载失败',
  loading: '持续加载',
}

export function parseDemoScenario(value: unknown): DemoScenario {
  return value === 'empty' || value === 'error' || value === 'loading' ? value : 'default'
}

function createVM(input: Partial<VM> & Pick<VM, 'id' | 'vmid' | 'vmname'>): VM {
  const cpu = input.config?.cpu_cores ?? 4
  const memory = input.config?.memory_gb ?? Math.max(cpu * 2, 4)
  const power = input.real_status?.power ?? 'running'
  return {
    owner_username: 'yifan.chen',
    cluster_key: 'cnss_sg2',
    ip: `10.12.65.${(input.vmid % 200) + 20}/18`,
    node: 'pve-sg2-03',
    sshkeys: ['yifan-ed25519'],
    shared_usernames: [],
    security_group_name: 'default-egress',
    uestc_restricted: false,
    quota_exempt: false,
    managed: true,
    task_queue_paused: false,
    sync_state: 'synced',
    version: 3,
    created_at: '2026-08-18T03:20:00Z',
    updated_at: '2026-12-15T06:27:00Z',
    ...input,
    vmname: input.vmname.startsWith(`${input.owner_username ?? 'yifan.chen'}-`) ? input.vmname : `${input.owner_username ?? 'yifan.chen'}-${input.vmname}`,
    config: {
      cpu_key: 'intel',
      cpu_cores: cpu,
      memory_gb: memory,
      storage_key: 'ceph-ssd',
      disk_gb: 80,
      bridge_key: 'vmbr1',
      gateway: '10.12.0.1',
      boot_order: 'order=scsi0;ide2;net0',
      template_vmid: 9000,
      os: 'Ubuntu 24.04 LTS',
      ...input.config,
    },
    real_status: {
      power,
      uptime: power === 'running' ? 1637280 : 0,
      cpu: power === 'running' ? 0.186 : 0,
      mem: power === 'running' ? memory * 0.54 * 1024 ** 3 : 0,
      maxmem: memory * 1024 ** 3,
      disk: 42 * 1024 ** 3,
      maxdisk: (input.config?.disk_gb ?? 80) * 1024 ** 3,
      ...input.real_status,
    },
    metrics: input.metrics === null ? null : {
      window_seconds: 2592000,
      samples: 8640,
      cpu: 0.182,
      memory: 0.538,
      disk_io: 18.4 * 1024 ** 2,
      network: 7.2 * 1024 ** 2,
      ...input.metrics,
    },
  }
}

const userVMs: VM[] = [
  createVM({
    id: 4201, vmid: 1101, vmname: 'research-llm-inference-a100-01', cluster_key: 'nscc_gpu', node: 'pve-nscc-02',
    config: { cpu_key: 'epyc', cpu_cores: 16, memory_gb: 64, storage_key: 'nvme-rbd', disk_gb: 320, bridge_key: 'vmbr2', gateway: '10.20.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9102, os: 'Ubuntu 24.04 LTS' },
    real_status: { power: 'running', cpu: 0.483, mem: 41.6 * 1024 ** 3 },
    metrics: { window_seconds: 2592000, samples: 8640, cpu: 0.462, memory: 0.651, disk_io: 126 * 1024 ** 2, network: 32.8 * 1024 ** 2 },
    shared_usernames: ['rui.guo', 'ming.liu'], quota_exempt: true, ip: '10.20.8.31/20', updated_at: '2026-12-15T06:29:00Z',
  }),
  createVM({
    id: 4202, vmid: 1102, vmname: 'gitlab-runner-prod-01', cluster_key: 'netunion_prod', node: 'pve-nu-01',
    config: { cpu_key: 'intel', cpu_cores: 8, memory_gb: 16, storage_key: 'ceph-ssd', disk_gb: 160, bridge_key: 'vmbr0', gateway: '10.12.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9001, os: 'Debian 13' },
    metrics: { window_seconds: 2592000, samples: 8638, cpu: 0.327, memory: 0.712, disk_io: 42.7 * 1024 ** 2, network: 11.6 * 1024 ** 2 },
    real_status: { power: 'running', cpu: 0.301, mem: 11.4 * 1024 ** 3 }, ip: '10.12.32.42/18',
  }),
  createVM({
    id: 4203, vmid: 1103, vmname: 'netunion-portal-staging', node: 'pve-sg2-02',
    config: { cpu_key: 'intel', cpu_cores: 4, memory_gb: 8, storage_key: 'ceph-ssd', disk_gb: 80, bridge_key: 'vmbr1', gateway: '10.12.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9000, os: 'Ubuntu 24.04 LTS' },
    real_status: { power: 'stopped', uptime: 0, cpu: 0, mem: 0 }, metrics: null, ip: '10.12.45.17/18', updated_at: '2026-12-14T10:16:00Z',
  }),
  createVM({
    id: 4204, vmid: 1104,
    vmname: 'cnss-packet-analysis-and-long-term-network-forensics-platform-western-campus-production-01',
    config: { cpu_key: 'intel', cpu_cores: 12, memory_gb: 48, storage_key: 'ceph-hdd', disk_gb: 500, bridge_key: 'vmbr1', gateway: '10.12.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9000, os: 'Ubuntu 24.04 LTS' },
    sync_state: 'failed', sync_error: 'PVE task UPID:pve-sg2-03: worker timeout after 300s', uestc_restricted: true,
    metrics: { window_seconds: 2592000, samples: 8631, cpu: 0.728, memory: 0.837, disk_io: 248 * 1024 ** 2, network: 89.3 * 1024 ** 2 },
    real_status: { power: 'running', cpu: 0.814, mem: 40.2 * 1024 ** 3 }, ip: '10.12.63.104/18',
  }),
  createVM({
    id: 4205, vmid: 1105, vmname: 'nscc-dataset-preprocessor', cluster_key: 'nscc_gpu', node: 'pve-nscc-01',
    config: { cpu_key: 'epyc', cpu_cores: 8, memory_gb: 32, storage_key: 'nvme-rbd', disk_gb: 240, bridge_key: 'vmbr2', gateway: '10.20.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9102, os: 'Rocky Linux 10' },
    sync_state: 'syncing', ip: '10.20.10.55/20',
    metrics: { window_seconds: 2592000, samples: 8619, cpu: 0.593, memory: 0.484, disk_io: 317 * 1024 ** 2, network: 18.7 * 1024 ** 2 },
  }),
  createVM({
    id: 4206, vmid: 1106, vmname: 'windows-analysis-sandbox', node: 'pve-sg2-04',
    config: { cpu_key: 'intel', cpu_cores: 4, memory_gb: 16, storage_key: 'ceph-ssd', disk_gb: 120, bridge_key: 'vmbr1', gateway: '10.12.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9010, os: 'Windows 11 Pro' },
    real_status: { power: 'paused', uptime: 68200, cpu: 0, mem: 6.2 * 1024 ** 3 }, task_queue_paused: true,
    metrics: { window_seconds: 2592000, samples: 6860, cpu: 0.124, memory: 0.392, disk_io: 8.1 * 1024 ** 2, network: 1.7 * 1024 ** 2 },
  }),
  createVM({
    id: 4207, vmid: 1089, vmname: 'rui.guo-postgresql-lab-shared', owner_username: 'rui.guo', node: 'pve-sg2-01',
    shared_usernames: ['yifan.chen'], sshkeys: ['rui-guo-rsa'],
    config: { cpu_key: 'intel', cpu_cores: 8, memory_gb: 32, storage_key: 'ceph-ssd', disk_gb: 200, bridge_key: 'vmbr1', gateway: '10.12.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9000, os: 'Ubuntu 24.04 LTS' },
    metrics: { window_seconds: 2592000, samples: 8640, cpu: 0.209, memory: 0.677, disk_io: 77.3 * 1024 ** 2, network: 5.9 * 1024 ** 2 },
  }),
  createVM({
    id: 4208, vmid: 1108, vmname: 'metrics-pending-vm', node: 'pve-sg2-02', created_at: '2026-12-15T06:20:00Z',
    config: { cpu_key: 'intel', cpu_cores: 2, memory_gb: 4, storage_key: 'ceph-ssd', disk_gb: 40, bridge_key: 'vmbr1', gateway: '10.12.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9000, os: 'Ubuntu 24.04 LTS' },
    real_status: { power: 'stopped', uptime: 0, cpu: 0, mem: 0 }, metrics: null, sync_state: 'pending',
  }),
]

const owners = ['rui.guo', 'ming.liu', 'jin.wang', 'xuan.zhou', 'qi.sun', 'han.zhao']
const workloads = ['web-proxy', 'course-lab', 'dns-resolver', 'artifact-cache', 'win-research', 'batch-compute', 'siem-indexer', 'image-build-worker']

const adminInventory: VM[] = Array.from({ length: 69 }, (_, index): VM => {
  const id = 5000 + index
  const vmid = 1200 + index
  const cores = [2, 4, 4, 8, 8, 16][index % 6]
  const memory = Math.min(cores * (index % 3 === 0 ? 4 : 2), 64)
  const power: PowerState = index % 9 === 0 ? 'stopped' : index % 17 === 0 ? 'paused' : 'running'
  const cpuBase = power === 'running' ? 0.06 + ((index * 37) % 73) / 100 : 0
  return createVM({
    id, vmid, vmname: `${workloads[index % workloads.length]}-${String(Math.floor(index / workloads.length) + 1).padStart(2, '0')}`,
    owner_username: owners[index % owners.length],
    cluster_key: index % 5 === 0 ? 'nscc_gpu' : index % 3 === 0 ? 'netunion_prod' : 'cnss_sg2',
    node: `pve-${index % 5 === 0 ? 'nscc' : index % 3 === 0 ? 'nu' : 'sg2'}-${String((index % 4) + 1).padStart(2, '0')}`,
    managed: index % 11 !== 0, quota_exempt: index % 13 === 0, uestc_restricted: index % 8 === 0,
    sync_state: index % 19 === 0 ? 'failed' : index % 14 === 0 ? 'pending' : 'synced',
    sync_error: index % 19 === 0 ? 'Node did not acknowledge the pending configuration' : null,
    config: { cpu_key: index % 5 === 0 ? 'epyc' : 'intel', cpu_cores: cores, memory_gb: memory, storage_key: index % 4 === 0 ? 'ceph-hdd' : 'ceph-ssd', disk_gb: 40 + (index % 6) * 40, bridge_key: index % 5 === 0 ? 'vmbr2' : 'vmbr1', gateway: index % 5 === 0 ? '10.20.0.1' : '10.12.0.1', boot_order: 'order=scsi0;ide2;net0', template_vmid: 9000, os: index % 7 === 0 ? 'Windows Server 2025' : 'Ubuntu 24.04 LTS' },
    real_status: { power, cpu: cpuBase, mem: power === 'stopped' ? 0 : memory * (0.31 + (index % 49) / 100) * 1024 ** 3, uptime: power === 'stopped' ? 0 : 3600 * (index + 3) },
    metrics: index % 9 === 0 ? null : { window_seconds: 2592000, samples: 8600 - index, cpu: cpuBase, memory: 0.31 + (index % 49) / 100, disk_io: (4 + (index * 13) % 170) * 1024 ** 2, network: (0.8 + (index * 7) % 62) * 1024 ** 2 },
  })
})

export const adminVMs: VM[] = [...userVMs, ...adminInventory].sort((a, b) => a.cluster_key.localeCompare(b.cluster_key) || a.vmid - b.vmid)

const detailTasks: Record<number, VMTask[]> = {
  4201: [
    { id: 9422, vm_id: 4201, seq: 2, kind: 'apply', status: 'done', attempt_count: 1, created_at: '2026-12-14T08:41:00Z', updated_at: '2026-12-14T08:41:48Z', started_at: '2026-12-14T08:41:03Z', finished_at: '2026-12-14T08:41:48Z' },
    { id: 9410, vm_id: 4201, seq: 1, kind: 'provision', status: 'done', attempt_count: 1, created_at: '2026-08-18T03:20:00Z', updated_at: '2026-08-18T03:24:20Z', started_at: '2026-08-18T03:20:04Z', finished_at: '2026-08-18T03:24:20Z' },
  ],
  4204: [
    { id: 9457, vm_id: 4204, seq: 4, kind: 'apply', status: 'failed', error: 'PVE task worker timeout after 300s. VM is still running; no automatic rollback was performed.', attempt_count: 3, created_at: '2026-12-15T05:54:00Z', updated_at: '2026-12-15T06:12:32Z', started_at: '2026-12-15T06:06:12Z', finished_at: '2026-12-15T06:12:32Z' },
    { id: 9401, vm_id: 4204, seq: 3, kind: 'power', status: 'done', attempt_count: 1, created_at: '2026-12-01T02:10:00Z', updated_at: '2026-12-01T02:10:09Z', started_at: '2026-12-01T02:10:02Z', finished_at: '2026-12-01T02:10:09Z' },
  ],
  4205: [
    { id: 9461, vm_id: 4205, seq: 2, kind: 'apply', status: 'running', attempt_count: 1, created_at: '2026-12-15T06:26:00Z', updated_at: '2026-12-15T06:26:03Z', started_at: '2026-12-15T06:26:03Z' },
    { id: 9451, vm_id: 4205, seq: 1, kind: 'provision', status: 'done', attempt_count: 1, created_at: '2026-11-30T09:10:00Z', updated_at: '2026-11-30T09:13:42Z', started_at: '2026-11-30T09:10:03Z', finished_at: '2026-11-30T09:13:42Z' },
  ],
}

export function makeMetricHistory(vm: VM, count = 288): VMMetricPoint[] {
  if (vm.metrics == null) return []
  const seed = vm.id % 97
  const end = new Date('2026-12-15T06:30:00Z').getTime()
  return Array.from({ length: count }, (_, index) => {
    const wave = Math.sin((index + seed) / 15) * 0.085
    const slowWave = Math.cos((index + seed) / 47) * 0.052
    const spike = index % 89 === seed % 89 ? 0.13 : 0
    const stopped = vm.real_status.power === 'stopped'
    const cpu = stopped ? 0 : Math.min(0.97, Math.max(0.008, vm.real_status.cpu! * 0.74 + wave + slowWave + spike))
    const memory = stopped ? 0 : Math.min(0.96, Math.max(0.05, vm.metrics!.memory + slowWave * 0.45 + Math.sin(index / 28) * 0.018))
    const diskRead = stopped ? 0 : vm.metrics!.disk_io * (0.52 + Math.sin(index / 9 + seed) * 0.31)
    const diskWrite = stopped ? 0 : vm.metrics!.disk_io * (0.29 + Math.cos(index / 12 + seed) * 0.19)
    return {
      time: new Date(end - (count - 1 - index) * 5 * 60_000).toISOString(),
      cpu, memory, disk_read: diskRead, disk_write: diskWrite, disk_io: diskRead + diskWrite,
      network: stopped ? 0 : Math.max(128 * 1024, vm.metrics!.network * (0.78 + Math.sin(index / 17 + seed) * 0.36)),
    }
  })
}

export const clusterMetricHistory: ClusterMetricPoint[] = Array.from({ length: 288 }, (_, index) => ({
  time: new Date(new Date('2026-12-15T06:30:00Z').getTime() - (287 - index) * 5 * 60_000).toISOString(),
  cpu: 0.314 + Math.sin(index / 19) * 0.052 + Math.cos(index / 43) * 0.025,
  memory: 0.672 + Math.sin(index / 37 + 1) * 0.028 + Math.cos(index / 71) * 0.017,
  storage: 0.584 + index * 0.000012,
  network: (42 + Math.sin(index / 12) * 18 + Math.cos(index / 29) * 7) * 1024 ** 2,
}))

async function resolveScenario<T>(scenario: DemoScenario, value: T, delay = 480): Promise<T> {
  if (scenario === 'loading') return new Promise<T>(() => undefined)
  await new Promise((resolve) => setTimeout(resolve, delay))
  if (scenario === 'error') throw new Error('模拟接口返回 500：暂时无法读取资源数据。')
  return value
}

export function listUserVMs(scenario: DemoScenario = 'default'): Promise<{ items: VM[] }> {
  return resolveScenario(scenario, { items: scenario === 'empty' ? [] : userVMs })
}

export function listAdminVMs(scenario: DemoScenario = 'default'): Promise<{ items: VM[] }> {
  return resolveScenario(scenario, { items: scenario === 'empty' ? [] : adminVMs }, 560)
}

export function getVM(id: number, scenario: DemoScenario = 'default'): Promise<VM> {
  const vm = adminVMs.find((item) => item.id === id)
  if (!vm) return Promise.reject(new Error('未找到该虚拟机，或当前原型账户不可见。'))
  const history = scenario === 'empty' ? [] : makeMetricHistory(vm)
  const detail: VM = {
    ...vm,
    metrics_history: history,
    tasks: scenario === 'empty' ? [] : detailTasks[id] ?? [],
    ...(vm.owner_username === currentUser.username ? { password: 'Nu#7f29a!qL8', console_url: `https://pve.local/?console=kvm&vmid=${vm.vmid}` } : {}),
  }
  return resolveScenario(scenario, detail, 520)
}
