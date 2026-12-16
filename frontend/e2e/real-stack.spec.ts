import { test, expect, type Page } from '@playwright/test'
import type { ClusterOverviewResponse } from '../src/lib/types'

const appURL = process.env.E2E_BASE_URL ?? ''
const oidcURL = process.env.E2E_REAL_OIDC_URL ?? ''
const expiryAppURL = process.env.E2E_REAL_EXPIRY_BASE_URL ?? ''
const cookieName = process.env.E2E_REAL_COOKIE_NAME ?? ''
const GiB = 1024 ** 3

test.skip(!appURL || !oidcURL || !expiryAppURL, 'run through scripts/run-browser-integration.sh')

const primaryID = Number(process.env.E2E_REAL_PRIMARY_VM_ID)
const privateID = Number(process.env.E2E_REAL_PRIVATE_VM_ID)
const overQuotaID = Number(process.env.E2E_REAL_OVER_QUOTA_VM_ID)
const removableID = Number(process.env.E2E_REAL_REMOVABLE_VM_ID)

function observeRealTraffic(page: Page) {
  const errors: string[] = []
  const localOrigins = new Set([appURL, expiryAppURL, oidcURL].map((value) => new URL(value).origin))
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('request', (request) => {
    const origin = new URL(request.url()).origin
    if (!localOrigins.has(origin)) errors.push(`unexpected external request: ${request.url()}`)
  })
  return errors
}

async function signInAtOIDC(page: Page, username: string, admin = false) {
  await page.getByRole('link', { name: '使用统一身份认证', exact: true }).click()
  await expect(page).toHaveURL(/\/authorize\?/)
  await expect(page.getByRole('heading', { name: 'Fake OIDC login', exact: true })).toBeVisible()
  await page.getByLabel('OIDC username', { exact: true }).fill(username)
  await page.getByLabel('OIDC role', { exact: true }).selectOption(admin ? 'admin' : 'user')
  await page.getByRole('button', { name: 'Sign in with fake OIDC', exact: true }).click()
}

async function loginDeepLink(page: Page, path: string, username: string, admin = false, baseURL = appURL) {
  await page.goto(baseURL + path)
  await expect(page).toHaveURL(/\/login\?.*redirect=/)
  await signInAtOIDC(page, username, admin)
}

async function openQuotaDialog(page: Page, vmName: string) {
  const row = page.getByRole('row', { name: new RegExp(vmName) })
  await row.getByRole('button', { name: `设置 ${vmName} 配额豁免`, exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '设置超限', exact: true })
  await expect(dialog.getByRole('checkbox', { name: /不计入 owner 配额/ })).toBeChecked()
  return { row, dialog }
}

test('普通用户可查看集群概览并在创建 VM 时看到真实容量提示', async ({ page }) => {
  const errors = observeRealTraffic(page)
  let createSubmissions = 0
  page.on('request', (request) => {
    if (request.method() === 'POST' && new URL(request.url()).pathname === '/api/vms') createSubmissions++
  })

  await loginDeepLink(page, '/clusters', 'creator')
  await expect(page).toHaveURL(/\/clusters$/)
  await expect(page.getByRole('heading', { name: '集群概览', exact: true })).toBeVisible()

  const response = await page.request.get(`${appURL}/api/cluster-overview`)
  expect(response.status()).toBe(200)
  const overview = await response.json() as ClusterOverviewResponse
  expect(Object.keys(overview)).toEqual(['clusters'])
  expect(overview.clusters).toHaveLength(1)
  const cluster = overview.clusters[0]!
  expect(cluster.key).toBe('alpha')
  expect(cluster.name).toBe('Browser Integration Alpha')
  expect(cluster.nodes_at).toEqual(expect.any(String))
  expect(cluster.storage_at).toEqual(expect.any(String))
  expect(cluster.nodes).toEqual([
    expect.objectContaining({
      name: 'pve-a', status: 'online', cpu_model: 'Browser Integration CPU', cpus: 32, cpu_ratio: 0.25,
      mem_used: 32 * GiB, mem_total: 128 * GiB, vm_count: 12, allocated_cpu: 7, allocated_mem: 12 * GiB,
    }),
    expect.objectContaining({
      name: 'pve-b', status: 'offline', cpu_model: 'Browser Integration CPU', cpus: 32, cpu_ratio: 0,
      mem_used: 0, mem_total: 128 * GiB, vm_count: 4, allocated_cpu: 0, allocated_mem: 0,
    }),
  ])
  expect(cluster.nodes.every((node) => node.history.length === 2)).toBe(true)
  expect(cluster.storages).toEqual([
    expect.objectContaining({ key: 'local', name: 'Local', type: 'zfs', shared: false, configured: true, nodes: ['pve-a'], available_nodes: ['pve-a'], used: 75 * GiB, total: 100 * GiB }),
    expect.objectContaining({ key: 'local', name: 'Local', type: 'zfs', shared: false, configured: true, nodes: ['pve-b'], available_nodes: [], used: 40 * GiB, total: 100 * GiB }),
    expect.objectContaining({ key: 'shared-nas', name: 'Integration NAS', type: 'nfs', shared: true, configured: true, nodes: ['pve-a', 'pve-b'], available_nodes: ['pve-a'], used: 250 * GiB, total: 1000 * GiB }),
  ])
  expect(cluster.storages.every((storage) => storage.history.length === 2)).toBe(true)
  expect(cluster.storages.some((storage) => !storage.configured || storage.key === 'raw-pve-b')).toBe(false)

  const clusterRegion = page.locator('[aria-labelledby="cluster-alpha"]')
  await expect(clusterRegion.getByRole('heading', { name: 'Browser Integration Alpha', exact: true })).toBeVisible()
  await expect(clusterRegion.getByRole('article', { name: 'pve-a 主机资源', exact: true })).toContainText('Browser Integration CPU')
  await expect(clusterRegion.locator('[data-storage-key="local"][data-storage-shared="false"]')).toHaveCount(2)
  await expect(clusterRegion.locator('[data-storage-key="local"]').filter({ hasText: 'pve-a' })).toContainText('75 GiB / 100 GiB')
  await expect(clusterRegion.locator('[data-storage-key="shared-nas"][data-storage-shared="true"]')).toHaveCount(1)
  await expect(clusterRegion.locator('[data-storage-key="shared-nas"]')).toContainText('Integration NAS')
  await expect(clusterRegion.locator('[data-storage-key="raw-pve-b"]')).toHaveCount(0)

  await page.getByRole('navigation', { name: '主导航', exact: true }).getByRole('link', { name: '虚拟机', exact: true }).click()
  await expect(page).toHaveURL(/\/vms$/)
  await page.getByLabel('新建虚拟机', { exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '新建 VM', exact: true })
  await expect(dialog.getByRole('combobox', { name: 'Cluster', exact: true })).toHaveValue('alpha')
  const next = dialog.getByRole('button', { name: '下一步', exact: true })
  await expect(next).toBeEnabled()
  await next.click()

  await dialog.getByLabel('名称', { exact: true }).fill('capacity-preview')
  await dialog.getByRole('combobox', { name: 'Template', exact: true }).selectOption('9001')
  await dialog.getByRole('combobox', { name: 'CPU Type', exact: true }).selectOption('standard')
  await dialog.getByLabel('CPU 核数', { exact: true }).fill('2')
  await dialog.getByLabel('Memory GB', { exact: true }).fill('2')
  await dialog.getByRole('combobox', { name: 'Storage Type', exact: true }).selectOption('local')
  await dialog.getByLabel('Disk GB', { exact: true }).fill('30')

  const capacity = dialog.getByTestId('create-capacity')
  await expect(capacity).toContainText('pve-a')
  await expect(capacity).toContainText('pve-b')
  await expect(capacity).toContainText(/25\s*核/)
  await expect(capacity).toContainText(/116\s*GiB/)
  await expect(capacity).toContainText(/25\s*GiB/)
  await expect(capacity).toContainText('参考余量不足')
  await expect(capacity).toContainText(/30\s*GB/)
  await expect(capacity).toContainText('仍可提交')
  await expect(next).toBeEnabled()
  await next.click()

  await expect(dialog.locator('[data-stage-heading="3"]')).toBeVisible()
  await dialog.getByRole('combobox', { name: 'Network', exact: true }).selectOption('vmbr0')
  await dialog.getByRole('combobox', { name: 'Security Group', exact: true }).selectOption('default-sg')
  await expect(next).toBeEnabled()
  await next.click()

  await expect(dialog.locator('[data-stage-heading="4"]')).toBeVisible()
  await expect(dialog.getByRole('button', { name: '保存', exact: true })).toBeEnabled()
  expect(createSubmissions).toBe(0)
  expect(errors).toEqual([])
})

test('管理员可查看已完成的 VM 任务并提交全局巡检', async ({ page }) => {
  await loginDeepLink(page, '/admin/vm-tasks', 'admin-user', true)
  const row = page.getByRole('row').filter({ hasText: 'other-private' })
  await expect(row).toContainText('关机')
  await expect(row).toContainText('已完成')
  await page.goto(appURL + '/admin/maintenance')
  const submitted = page.waitForResponse(r => r.url().endsWith('/api/admin/maintenance-tasks/inventory-scan'))
  await page.getByRole('button', { name: '立即巡检' }).click()
  expect((await submitted).status()).toBe(202)
  await expect(page.getByText('手动 · admin-user')).toBeVisible()
  await expect(page.getByRole('button', { name: '巡检已安排' })).toBeDisabled()
})

test('owner：实际 OIDC 深链接、owner 凭据与越权拒绝', async ({ page }) => {
  const errors = observeRealTraffic(page)
  await loginDeepLink(page, `/vms/${primaryID}`, 'owner-user')
  await expect(page).toHaveURL(new RegExp(`/vms/${primaryID}$`))
  await expect(page.getByRole('heading', { name: 'owner-workstation', exact: true })).toBeVisible()
  await expect(page.getByText('owner-integration-password', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: '全部虚拟机', exact: true })).toHaveCount(0)

  const privateVM = await page.request.get(`${appURL}/api/vms/${privateID}`)
  expect(privateVM.status()).toBe(403)
  const adminVMs = await page.request.get(`${appURL}/api/admin/vms`)
  expect(adminVMs.status()).toBe(403)
  const cancelExemption = await page.request.patch(`${appURL}/api/admin/vms/${overQuotaID}/quota-exempt`, { data: { quota_exempt: false } })
  expect(cancelExemption.status()).toBe(403)
  expect(errors).toEqual([])
})

test('shared：实际 OIDC 可见性、只读边界及允许的电源操作', async ({ page }) => {
  const errors = observeRealTraffic(page)
  await loginDeepLink(page, `/vms/${primaryID}`, 'shared-user')
  await expect(page).toHaveURL(new RegExp(`/vms/${primaryID}$`))
  await expect(page.getByRole('heading', { name: 'owner-workstation', exact: true })).toBeVisible()
  await expect(page.getByText('owner-integration-password', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '编辑 owner-workstation', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '删除 owner-workstation', exact: true })).toHaveCount(0)
  await expect(page.getByRole('link', { name: '全部虚拟机', exact: true })).toHaveCount(0)

  const powerResponse = page.waitForResponse((response) => new URL(response.url()).pathname === `/api/vms/${primaryID}/power` && response.request().method() === 'POST')
  await page.getByRole('button', { name: '开启 owner-workstation', exact: true }).click()
  expect((await powerResponse).status()).toBe(200)
  const privateVM = await page.request.get(`${appURL}/api/vms/${privateID}`)
  expect(privateVM.status()).toBe(403)
  const adminVMs = await page.request.get(`${appURL}/api/admin/vms`)
  expect(adminVMs.status()).toBe(403)
  expect(errors).toEqual([])
})

test('admin：全量清单可见且符合配额时取消豁免成功', async ({ page }) => {
  const errors = observeRealTraffic(page)
  await loginDeepLink(page, '/admin/vms', 'admin-user', true)
  await expect(page).toHaveURL(/\/admin\/vms$/)
  await expect(page.getByText('other-private', { exact: true })).toBeVisible()
  const { row, dialog } = await openQuotaDialog(page, 'removable-exempt')
  await dialog.getByRole('checkbox', { name: /不计入 owner 配额/ }).uncheck()
  const responsePromise = page.waitForResponse((response) => new URL(response.url()).pathname === `/api/admin/vms/${removableID}/quota-exempt` && response.request().method() === 'PATCH')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  const response = await responsePromise
  expect(response.status()).toBe(200)
  expect(await response.json()).toMatchObject({ quota_exempt: false })
  await expect(dialog).toHaveCount(0)
  await expect(row.getByTitle('不豁免配额')).toBeVisible()
  expect(errors).toEqual([])
})

test('admin：owner 仍超配额时专用接口拒绝取消且不落库', async ({ page }) => {
  const errors = observeRealTraffic(page)
  await loginDeepLink(page, '/admin/vms', 'admin-user', true)
  const { dialog } = await openQuotaDialog(page, 'over-quota-exempt')
  await dialog.getByRole('checkbox', { name: /不计入 owner 配额/ }).uncheck()
  const responsePromise = page.waitForResponse((response) => new URL(response.url()).pathname === `/api/admin/vms/${overQuotaID}/quota-exempt` && response.request().method() === 'PATCH')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  const response = await responsePromise
  expect.soft(response.status()).toBe(400)
  expect.soft(await response.json()).toMatchObject({ error: 'quota exceeded' })
  const inventory = await page.request.get(`${appURL}/api/admin/vms`)
  const body = await inventory.json() as { items: Array<{ id: number; quota_exempt: boolean }> }
  expect(body.items.find((vm) => vm.id === overQuotaID)?.quota_exempt).toBe(true)
  expect(errors).toEqual([])
})

test('session：真实签名会话过期后返回 401、清理用户缓存并允许换账号登录', async ({ page, context }) => {
  const errors = observeRealTraffic(page)
  await loginDeepLink(page, `/vms/${primaryID}`, 'owner-user', false, expiryAppURL)
  await expect(page.getByText('owner-integration-password', { exact: true })).toBeVisible()

  // Chromium removes a cookie when its transport expiry passes. Preserve the
  // original signed value so the real handler can observe its internal expiry.
  const session = (await context.cookies(expiryAppURL)).find((cookie) => cookie.name === cookieName)
  expect(session?.sameSite).toBe('Strict')
  expect(new URL(oidcURL).hostname).not.toBe(new URL(expiryAppURL).hostname)
  await context.addCookies([{ ...session!, expires: Math.floor(Date.now() / 1000) + 3600 }])

  let expiredBody: unknown
  await expect.poll(async () => {
    const expired = await page.request.get(`${expiryAppURL}/api/me`)
    expiredBody = await expired.json()
    return expired.status()
  }, { message: 'the real handler must reject the signed session after its internal expiry' }).toBe(401)
  expect(expiredBody.error).toBeTruthy()

  await page.getByRole('button', { name: '刷新虚拟机详情', exact: true }).click()
  await expect(page).toHaveURL(/\/login\?.*reason=expired/)
  await expect(page.getByRole('status')).toContainText('登录会话已失效')
  await signInAtOIDC(page, 'shared-user')
  await expect(page).toHaveURL(new RegExp(`/vms/${primaryID}$`))
  await expect(page.getByRole('heading', { name: 'owner-workstation', exact: true })).toBeVisible()
  await expect(page.getByText('owner-integration-password', { exact: true })).toHaveCount(0)
  const current = await page.request.get(`${expiryAppURL}/api/me`)
  expect(await current.json()).toMatchObject({ username: 'shared-user', is_admin: false })
  expect(errors).toEqual([])
})

// Let the real server finish, then simulate losing the response at the browser.
async function loseResponse(page: Page, path: string) {
  await page.evaluate(target => {
    const original = window.fetch
    window.fetch = async (...args) => {
      const response = await original(...args)
      if (new URL(response.url).pathname === target && args[1]?.method === 'POST' && response.ok) {
        window.fetch = original
        await response.text()
        throw new TypeError('connection lost after commit')
      }
      return response
    }
  }, path)
}

async function submitAcceptedRequestThreeTimes(page: Page, path: string, submit: () => Promise<void>) {
  await loseResponse(page, path)
  const keys: string[] = []
  for (const status of [200, 409, 409]) {
    const pending = page.waitForResponse(r => new URL(r.url()).pathname === path && r.request().method() === 'POST')
    await submit()
    const result = await pending
    if (status === 200) expect(result.ok(), await result.text()).toBeTruthy()
    else expect(result.status(), await result.text()).toBe(status)
    keys.push(result.request().headers()['idempotency-key'])
  }
  expect(keys[0]).toMatch(/^[0-9a-f]{32}$/)
  expect(keys[1]).toBe(keys[0])
  expect(keys[2]).toBe(keys[0])
  return keys[0]
}

for (const legacy of [false, true]) {
  test(`${legacy ? 'legacy' : 'Vue'} 重启请求丢失响应后复用请求键`, async ({ page }) => {
    await loginDeepLink(page, `/vms/${primaryID}`, 'owner-user')
    await expect(page.getByRole('heading', { name: 'owner-workstation', exact: true })).toBeVisible()
    if (legacy) await page.goto(appURL + '/legacy.html?path=/vms')
    const reboot = legacy
      ? page.locator(`button[data-id="${primaryID}"][data-power="reboot"]`).first()
      : page.getByRole('button', { name: '重启 owner-workstation', exact: true })
    const path = `/api/vms/${primaryID}/power`
    const first = await submitAcceptedRequestThreeTimes(page, path, () => reboot.click())
    if (!legacy) {
      const keys = new Set([first])
      for (const label of ['关闭', '开启', '重启', '重启']) {
        const pending = page.waitForResponse(r => new URL(r.url()).pathname === path && r.request().method() === 'POST')
        await page.getByRole('button', { name: `${label} owner-workstation`, exact: true }).click()
        const response = await pending
        expect(response.status()).toBe(200)
        const key = response.request().headers()['idempotency-key']
        expect(key).toBeTruthy()
        expect(keys.has(key)).toBe(false)
        keys.add(key)
      }
    }
  })
}

test('Vue 创建丢失响应后三次提交复用请求键且只创建一台 VM', async ({ page }) => {
  await loginDeepLink(page, '/vms', 'creator')
  await page.getByRole('button', { name: '新建虚拟机', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '新建 VM', exact: true })
  const next = dialog.getByRole('button', { name: '下一步', exact: true })
  await next.click()
  await dialog.getByLabel('名称', { exact: true }).fill('created-vue-once')
  await next.click()
  await next.click()
  await submitAcceptedRequestThreeTimes(page, '/api/vms', () => dialog.getByRole('button', { name: '保存', exact: true }).click())
})

test('legacy 创建丢失响应后三次提交复用请求键且只创建一台 VM', async ({ page }) => {
  await loginDeepLink(page, '/vms', 'creator')
  await page.goto(appURL + '/legacy.html?path=/vms')
  await page.locator('#create-vm-btn').click()
  const dialog = page.locator('#vm-dialog')
  await expect(dialog).toBeVisible()
  const next = dialog.locator('#vm-wizard-next')
  await next.click()
  await dialog.locator('#vm-name').fill('created-legacy-once')
  await next.click()
  await next.click()
  const submit = dialog.locator('#vm-submit')
  await expect(submit).toBeVisible()
  await submitAcceptedRequestThreeTimes(page, '/api/vms', () => submit.click())
})
