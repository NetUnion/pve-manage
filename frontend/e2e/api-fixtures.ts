import type { Page, Route } from '@playwright/test'
import type { AdminVMTask, MaintenanceTask, Me, SecurityGroup, SSHKey, Template, VM, VMTask } from '../src/lib/types'

function vm(overrides: Partial<VM> & Pick<VM, 'id' | 'vmid' | 'vmname' | 'owner_username'>): VM {
  return {
    cluster_key: 'alpha', ip: '10.0.0.10/24', node: 'pve1', target_node: 'pve1',
    sshkeys: [], shared_usernames: [], security_group_name: 'default-sg', uestc_restricted: false,
    quota_exempt: false, managed: true, task_queue_paused: false, sync_state: 'synced', sync_error: null,
    version: 1, created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-15T00:00:00Z',
    config: { cpu_key: 'small', cpu_cores: 2, memory_gb: 4, storage_key: 'local', disk_gb: 40, bridge_key: 'vmbr0', gateway: '10.0.0.1', boot_order: 'scsi0', template_vmid: 9001, os: 'Debian 13' },
    real_status: { power: 'running', uptime: 3600 }, metrics: { window_seconds: 2592000, samples: 288, cpu: 0.125, memory: 0.5, disk_io: 2048, network: 4096 },
    ...overrides,
  }
}

const primaryVm = () => vm({ id: 1, vmid: 1001, vmname: 'alice-web', owner_username: 'alice', ip: '10.0.0.11/24' })
const sharedVm = () => vm({ id: 2, vmid: 1002, vmname: 'bob-shared', owner_username: 'bob', ip: '10.0.0.12/24', shared_usernames: ['alice'], real_status: { power: 'stopped' }, sync_state: 'failed', sync_error: 'worker unavailable' })
const unmanagedVm = () => vm({ id: 3, vmid: 1003, vmname: 'discovered-node', owner_username: '', ip: '10.0.0.13/24', managed: false, sync_state: 'unmanaged', config: {}, metrics: null })

export interface ApiFixtureState {
  authenticated: boolean
  me: Me
  vms: VM[]
  securityGroups: SecurityGroup[]
  sshKeys: SSHKey[]
  templates: Template[]
  vmTasks: VMTask[]
  adminVmTasks: AdminVMTask[]
  maintenanceTasks: MaintenanceTask[]
  requests: string[]
  failPaths: string[]
}

export function createApiFixture(admin = true): ApiFixtureState {
  return {
    authenticated: true,
    me: {
      username: 'alice', name: 'Alice Tester', email: 'alice@example.test', groups: ['developers'], is_admin: admin,
      quota: { number: 10, cpu: 16, memory: 64, storage: 500, security_group: 5, uestc: 'choose' },
      usage: { count: 1, cpu: 2, memory: 4, storage: 40, security_group: 1 },
    },
    vms: [primaryVm(), sharedVm(), unmanagedVm()],
    securityGroups: [{
      id: 1, owner_username: 'alice', name: 'default-sg', policy_in: 'accept', policy_out: 'accept',
      rules: [{ direction: 'in', action: 'accept', ethertype: 'ipv4', protocol: 'tcp', cidr: '0.0.0.0/0', port_start: 22, port_end: 22 }],
      created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z',
    }],
    sshKeys: [{ id: 1, owner_username: 'alice', name: 'laptop', public_key: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITestFixtureKey alice@laptop', created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z' }],
    templates: [{ id: 1, cluster_key: 'alpha', template_vmid: 9001, name: 'debian-13', description: 'Minimal Debian', os_type: 'debian', real_status: {}, last_seen_at: '2026-12-15T00:00:00Z', created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-15T00:00:00Z' }],
    vmTasks: [
      { id: 500, vm_id: 1, seq: 1, kind: 'apply', status: 'failed', error: 'test task failure', attempt_count: 5, created_at: '2026-12-15T00:00:00Z', updated_at: '2026-12-15T00:01:00Z' },
      { id: 501, vm_id: 2, seq: 1, kind: 'apply', status: 'failed', error: 'shared task failure', attempt_count: 5, created_at: '2026-12-15T00:00:00Z', updated_at: '2026-12-15T00:01:00Z' },
    ],
    adminVmTasks: [{ id: 500, vm_id: 1, seq: 1, kind: 'apply', status: 'failed', error: 'test task failure', attempt_count: 5, created_at: '2026-12-15T00:00:00Z', updated_at: '2026-12-15T00:01:00Z', owner_username: 'alice', cluster_key: 'alpha', vmid: 1001, vmname: 'alice-web', node: 'pve1', managed: true, quota_exempt: false, sync_state: 'synced' }],
    maintenanceTasks: [{ id: 800, kind: 'scan-templates', payload: {}, status: 'done', created_at: '2026-12-15T00:00:00Z', updated_at: '2026-12-15T00:02:00Z', started_at: '2026-12-15T00:01:00Z', finished_at: '2026-12-15T00:02:00Z' }],
    requests: [],
    failPaths: [],
  }
}

function metricHistory() {
  const end = Date.parse('2026-12-15T00:00:00Z')
  return Array.from({ length: 288 }, (_, index) => ({
    time: new Date(end - (287 - index) * 5 * 60_000).toISOString(),
    cpu: (index % 20) / 100,
    memory: 0.4 + (index % 10) / 100,
    disk_read: 1024 + index,
    disk_write: 2048 + index,
    disk_io: 3072 + index * 2,
    network: 4096 + index * 3,
  }))
}

function bodyOf(route: Route): Record<string, unknown> {
  const raw = route.request().postData()
  if (!raw) return {}
  return JSON.parse(raw) as Record<string, unknown>
}

function text(value: unknown, fallback = ''): string {
  return typeof value === 'string' ? value : fallback
}

function numberValue(value: unknown, fallback = 0): number {
  return typeof value === 'number' ? value : fallback
}

export async function installApiFixture(page: Page, state = createApiFixture()) {
  await page.route('**/auth/logout', async (route) => {
    state.requests.push('POST /auth/logout')
    state.authenticated = false
    await route.fulfill({ status: 302, headers: { location: '/' }, body: '' })
  })

  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    const method = request.method()
    const record = `${method} ${path}`
    state.requests.push(record)
    const json = async (payload: unknown, status = 200) => {
      await route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(payload) })
    }
    if (!state.authenticated && path !== '/api/config/options') return json({ error: 'missing session' }, 401)
    if (state.failPaths.includes(path)) return json({ error: `isolated failure: ${path}` }, 500)

    if (path === '/api/me') return json(state.me)
    if (path === '/api/config/options') {
      return json({ clusters: [{ key: 'alpha', name: 'Alpha Cluster', limit: 100, start_vmid: 1000,
        cpu: [{ key: 'small', name: 'Shared vCPU', limit: 8, memory_limit: 32, node: ['pve1'] }],
        storage: [{ key: 'local', name: 'Local SSD', limit: 500 }],
        network: [{ key: 'vmbr0', uestc: 'choose', ipv4: { type: 'static', start_ip: '10.0.0.10', cidr: 24, gateway: '10.0.0.1' }, ipv6: { type: 'slaac' }, ipfilter: [] }],
      }] })
    }
    if (path === '/api/vms' && method === 'GET') {
      const items = state.vms.filter((item) => !item.deleted_at && (item.owner_username === state.me.username || item.shared_usernames.includes(state.me.username)))
      return json({ items })
    }
    if (path === '/api/vms' && method === 'POST') {
      const payload = bodyOf(route)
      const id = Math.max(...state.vms.map((item) => item.id), 0) + 1
      const created = vm({
        id, vmid: 1000 + id, owner_username: state.me.username,
        vmname: text(payload.vmname, 'unnamed'), ip: '10.0.0.50/24',
        security_group_name: text(payload.security_group_name), shared_usernames: Array.isArray(payload.shared_usernames) ? payload.shared_usernames.map(String) : [],
        sync_state: 'pending', real_status: { power: 'stopped' },
        config: {
          cpu_key: text(payload.cpu_key), cpu_cores: numberValue(payload.cpu_cores), memory_gb: numberValue(payload.memory_gb),
          storage_key: text(payload.storage_key), disk_gb: numberValue(payload.disk_gb), bridge_key: text(payload.bridge_key),
          boot_order: text(payload.boot_order), template_vmid: numberValue(payload.template_vmid), gateway: '10.0.0.1',
        },
      })
      state.vms.push(created)
      return json({ ...created, password: 'created-test-password' }, 201)
    }
    if (path === '/api/admin/vms' && method === 'GET') return json({ items: state.vms.filter((item) => !item.deleted_at) })

    const adminMatch = path.match(/^\/api\/admin\/vms\/(\d+)(?:\/(adopt|quota-exempt))?$/)
    if (adminMatch) {
      const target = state.vms.find((item) => item.id === Number(adminMatch[1]))
      if (!target) return json({ error: 'vm not found' }, 404)
      const payload = bodyOf(route)
      if (adminMatch[2] === 'quota-exempt' && method === 'PATCH') target.quota_exempt = payload.quota_exempt === true
      else if (adminMatch[2] === 'adopt' && method === 'POST') {
        target.managed = true
        target.sync_state = 'pending'
        target.owner_username = text(payload.owner_username)
        target.vmname = text(payload.vmname)
        target.quota_exempt = payload.quota_exempt === true
        target.security_group_name = text(payload.security_group_name)
      } else if (!adminMatch[2] && method === 'PATCH') target.ip = text(payload.ip, target.ip)
      return json(target)
    }

    const vmMatch = path.match(/^\/api\/vms\/(\d+)(?:\/(.*))?$/)
    if (vmMatch) {
      const target = state.vms.find((item) => item.id === Number(vmMatch[1]))
      if (!target) return json({ error: 'vm not found' }, 404)
      const action = vmMatch[2] ?? ''
      const payload = bodyOf(route)
      if (!action && method === 'GET') {
        const owner = target.owner_username === state.me.username
        return json({ ...target, metrics_history: metricHistory(), tasks: state.vmTasks.filter((task) => task.vm_id === target.id), ...(owner ? { password: 'owner-test-password', console_url: 'https://pve.example.test/console/1001' } : {}) })
      }
      if (!action && method === 'PATCH') {
        if (typeof payload.vmname === 'string') target.vmname = payload.vmname
        if (typeof payload.owner_username === 'string') target.owner_username = payload.owner_username
        if (typeof payload.quota_exempt === 'boolean') target.quota_exempt = payload.quota_exempt
        target.sync_state = 'pending'
        return json(target)
      }
      if (!action && method === 'DELETE') { target.sync_state = 'deleting'; target.delete_requested_at = '2026-12-15T01:00:00Z'; return json({ ok: true }) }
      if (action === 'restore') { target.sync_state = 'synced'; target.delete_requested_at = null; return json({ ok: true }) }
      if (action === 'delete-now') { target.deleted_at = '2026-12-15T01:00:00Z'; return json({ ok: true }) }
      if (action === 'power') { target.real_status.power = text(payload.power, target.real_status.power); target.sync_state = 'pending'; return json({ ok: true }) }
      if (action === 'tasks/pause') { target.task_queue_paused = true; return json({ ok: true }) }
      if (action === 'tasks/resume') { target.task_queue_paused = false; return json({ ok: true }) }
      if (/^tasks\/\d+\/retry$/.test(action)) return json({ ok: true, requeued: true })
    }

    if (path === '/api/security-groups' && method === 'GET') return json({ items: state.securityGroups.filter((item) => item.owner_username === state.me.username) })
    if (path === '/api/security-groups' && method === 'POST') {
      const payload = bodyOf(route)
      const group: SecurityGroup = { id: Math.max(...state.securityGroups.map((item) => item.id), 0) + 1, owner_username: state.me.username, name: text(payload.name), policy_in: payload.policy_in === 'drop' ? 'drop' : 'accept', policy_out: payload.policy_out === 'drop' ? 'drop' : 'accept', rules: Array.isArray(payload.rules) ? payload.rules as SecurityGroup['rules'] : [], created_at: '2026-12-15T01:00:00Z', updated_at: '2026-12-15T01:00:00Z' }
      state.securityGroups.push(group)
      return json(group, 201)
    }
    if (path === '/api/admin/security-groups') return json({ items: state.securityGroups })
    const sgMatch = path.match(/^\/api\/security-groups\/([^/]+)$/)
    if (sgMatch) {
      const name = decodeURIComponent(sgMatch[1]!)
      const target = state.securityGroups.find((item) => item.owner_username === state.me.username && item.name === name)
      if (!target) return json({ error: 'security group not found' }, 404)
      if (method === 'GET') return json(target)
      if (method === 'PATCH') { const payload = bodyOf(route); target.policy_in = payload.policy_in === 'drop' ? 'drop' : 'accept'; target.policy_out = payload.policy_out === 'drop' ? 'drop' : 'accept'; return json({ ok: true, requeued: true }) }
      if (method === 'DELETE') { state.securityGroups = state.securityGroups.filter((item) => item !== target); return json({ ok: true }) }
    }

    if (path === '/api/ssh-keys' && method === 'GET') return json({ items: state.sshKeys.filter((item) => item.owner_username === state.me.username) })
    if (path === '/api/ssh-keys' && method === 'POST') {
      const payload = bodyOf(route)
      const key: SSHKey = { id: Math.max(...state.sshKeys.map((item) => item.id), 0) + 1, owner_username: state.me.username, name: text(payload.name), public_key: text(payload.public_key), created_at: '2026-12-15T01:00:00Z', updated_at: '2026-12-15T01:00:00Z' }
      state.sshKeys.push(key)
      return json(key, 201)
    }
    if (path === '/api/admin/ssh-keys') return json({ items: state.sshKeys })
    const sshMatch = path.match(/^\/api\/ssh-keys\/(\d+)$/)
    if (sshMatch && method === 'DELETE') { state.sshKeys = state.sshKeys.filter((item) => item.id !== Number(sshMatch[1])); return json({ ok: true }) }

    if (path === '/api/templates') return json({ items: state.templates.filter((item) => !url.searchParams.get('cluster_key') || item.cluster_key === url.searchParams.get('cluster_key')) })
    if (path === '/api/admin/users') return json({ items: [state.me, { username: 'bob', name: 'Bob Tester', email: 'bob@example.test', groups: ['developers'], is_admin: false, quota: state.me.quota, usage: { count: 1, cpu: 2, memory: 4, storage: 40, security_group: 0 } }] })
    if (path === '/api/admin/vm-tasks') return json({ items: state.adminVmTasks.filter((task) => url.searchParams.get('include_completed') === '1' || task.status === 'pending' || task.status === 'running' || task.status === 'failed') })
    if (path === '/api/admin/maintenance-tasks/inventory-scan' && method === 'POST') {
      state.maintenanceTasks.unshift({ id: 801, kind: 'inventory_scan', payload: { requested_by: 'admin' }, status: 'pending', created_at: '2026-12-15T00:05:00Z', updated_at: '2026-12-15T00:05:00Z' })
      return json({ id: 801, created: true }, 202)
    }
    if (path === '/api/admin/maintenance-tasks') return json({ items: state.maintenanceTasks, inventory: { succeeded: 99, failed: 1, next_at: null } })
    return json({ error: `unhandled fixture route ${record}` }, 500)
  })
  return state
}
