import { test, expect, type Page } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { createApiFixture, installApiFixture, type ApiFixtureState } from './api-fixtures'

const screenshotDirectory = process.env.BUILD_SCREENSHOT_DIR

async function capture(page: Page, name: string) {
  if (!screenshotDirectory) return
  await mkdir(screenshotDirectory, { recursive: true })
  await page.screenshot({ path: join(screenshotDirectory, `${name}.png`), fullPage: true })
}

function runtimeErrors(page: Page) {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error' && !message.text().startsWith('Failed to load resource:')) errors.push(message.text())
  })
  return errors
}

async function setup(page: Page, admin = true): Promise<ApiFixtureState> {
  const state = createApiFixture(admin)
  await installApiFixture(page, state)
  return state
}

async function expectNoDocumentOverflow(page: Page) {
  const dimensions = await page.evaluate(() => ({ document: document.documentElement.scrollWidth, viewport: window.innerWidth }))
  expect(dimensions.document, JSON.stringify(dimensions)).toBeLessThanOrEqual(dimensions.viewport)
}

test('真实会话恢复、OIDC 深链接与登录页无原型入口', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await setup(page)
  state.authenticated = false
  await page.goto('/vms/1')
  await expect(page).toHaveURL(/\/login\?.*redirect=/)
  await expect(page.getByRole('heading', { name: 'NetUnion Cloud', exact: true })).toBeVisible()
  const brandIcon = page.locator('img[src="/icon.png"]').first()
  await expect(brandIcon).toBeVisible()
  expect(await brandIcon.evaluate(image => (image as HTMLImageElement).naturalWidth)).toBe(321)
  await expect(page.locator('link[rel="icon"]')).toHaveAttribute('href', '/icon.png')
  await expect(page.getByRole('link', { name: '使用统一身份认证' })).toHaveAttribute('href', '/auth/login')
  await expect(page.getByRole('link', { name: /浏览本地原型/ })).toHaveCount(0)
  await expect(page.getByText(/Mock environment|模拟资源库存/)).toHaveCount(0)
  await capture(page, '01-login-light-desktop')
  await page.setViewportSize({ width: 390, height: 844 })
  await capture(page, '01-login-light-mobile-390')
  await expectNoDocumentOverflow(page)

  state.authenticated = true
  await page.evaluate(() => window.sessionStorage.setItem('pve-manage-login-redirect', '/vms/1'))
  await page.goto('/')
  await expect(page).toHaveURL(/\/vms\/1$/)
  await expect(page.getByRole('heading', { name: 'web', exact: true })).toBeVisible()
  await expect(page.getByText('owner-test-password', { exact: true })).toBeVisible()
  expect(state.requests).toContain('GET /api/me')
  expect(errors).toEqual([])
})

test('真实 VM 创建、搜索筛选与创建请求契约', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await setup(page)
  await page.goto('/vms')
  await expect(page.getByRole('heading', { name: '虚拟机', exact: true })).toBeVisible()
  expect(state.requests.filter((item) => item === 'GET /api/config/options')).toHaveLength(0)

  await page.getByRole('button', { name: '新建虚拟机', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '新建 VM', exact: true })
  await expect(dialog.getByRole('combobox', { name: 'Cluster', exact: true })).toHaveValue('alpha')
  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  await dialog.getByLabel('名称', { exact: true }).fill('created-web')
  await expect(dialog.getByRole('combobox', { name: 'Template', exact: true })).toHaveValue('9001')
  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  await expect(dialog.getByRole('combobox', { name: 'Security Group', exact: true })).toHaveValue('default-sg')
  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  await dialog.getByRole('checkbox', { name: /laptop/ }).check()
  const createRequest = page.waitForRequest((request) => request.method() === 'POST' && new URL(request.url()).pathname === '/api/vms')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  const request = await createRequest
  const payload = request.postDataJSON() as Record<string, unknown>
  expect(payload).toMatchObject({ cluster_key: 'alpha', vmname: 'created-web', template_vmid: 9001, ssh_key_ids: [1], security_group_name: 'default-sg' })
  expect(payload).not.toHaveProperty('quota_exempt')
  await expect(dialog).toHaveCount(0)
  await expect(page.getByText('created-web', { exact: true }).first()).toBeVisible()
  await capture(page, '02-vms-created-light-desktop')

  const search = page.getByRole('textbox', { name: '搜索虚拟机名称、IP、VMID 或所有者' })
  await search.fill('bob-shared')
  await expect(page.locator('a[href="/vms/2"]:visible').first()).toBeVisible()
  await expect(page.locator('a[href="/vms/1"]:visible')).toHaveCount(0)
  await page.getByRole('combobox', { name: '按电源状态筛选' }).selectOption('stopped')
  await expect(page.locator('a[href="/vms/2"]:visible').first()).toBeVisible()
  await page.getByRole('button', { name: '刷新虚拟机列表' }).click()
  expect(errors).toEqual([])
})

test('VM 电源、删除窗口、恢复与立即删除生命周期', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await setup(page)
  await page.goto('/vms')
  for (const [name, action] of [['开启 alice-web', 'running'], ['关闭 alice-web', 'stopped'], ['重启 alice-web', 'reboot']] as const) {
    const request = page.waitForRequest((candidate) => candidate.method() === 'POST' && new URL(candidate.url()).pathname === '/api/vms/1/power')
    await page.getByRole('button', { name, exact: true }).click()
    expect((await request).postDataJSON()).toEqual({ power: action })
  }

  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: '删除 alice-web', exact: true }).click()
  await expect(page.getByRole('button', { name: '恢复删除 alice-web', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '恢复删除 alice-web', exact: true }).click()
  await expect(page.getByRole('button', { name: '删除 alice-web', exact: true })).toBeVisible()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: '删除 alice-web', exact: true }).click()
  await expect(page.getByRole('button', { name: '立即删除 alice-web', exact: true })).toBeVisible()
  page.once('dialog', (dialog) => dialog.accept())
  await page.getByRole('button', { name: '立即删除 alice-web', exact: true }).click()
  expect(state.requests).toContain('POST /api/vms/1/delete-now')
  expect(errors).toEqual([])
})

test('VM 详情指标、剪贴板、任务队列、重试与 shared 凭据边界', async ({ page, context }) => {
  const errors = runtimeErrors(page)
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await setup(page)
  await page.goto('/vms/1')
  await expect(page.getByText('owner-test-password', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: '打开 PVE Console' })).toHaveAttribute('href', 'https://pve.example.test/console/1001')
  await page.getByRole('button', { name: '最近 1 小时', exact: true }).click()
  await expect(page.getByText(/最近 1 小时 · 12 个采样点/)).toBeVisible()
  await page.getByRole('button', { name: '最近 24 小时', exact: true }).click()
  await expect(page.getByText(/最近 24 小时 · 288 个采样点/)).toBeVisible()
  await expect(page.getByRole('img', { name: /计算资源趋势/ })).toBeVisible()
  await page.getByRole('button', { name: '复制 IP 地址', exact: true }).click()
  await expect(page.getByRole('button', { name: '复制 IP 地址', exact: true })).toContainText('已复制')
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('10.0.0.11/24')

  await page.getByRole('button', { name: '暂停任务队列', exact: true }).click()
  await expect(page.getByRole('button', { name: '恢复任务队列', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '恢复任务队列', exact: true }).click()
  await page.getByRole('button', { name: '重试任务 #500', exact: true }).click()
  await capture(page, '03-vm-detail-light-desktop')

  await page.goto('/vms/2')
  await expect(page.getByRole('heading', { name: 'shared', exact: true })).toBeVisible()
  await expect(page.getByText('owner-test-password', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('link', { name: '打开 PVE Console' })).toHaveCount(0)
  expect(errors).toEqual([])
})

test('长 SSH 公钥在 390px 和桌面详情页均不突破边框', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await setup(page)
  const longPublicKey = `ssh-ed25519 ${'A'.repeat(600)}`
  const primary = state.vms.find(vm => vm.id === 1)
  if (!primary) throw new Error('missing primary VM fixture')
  primary.sshkeys = [longPublicKey]
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/vms/1')
  const keyBadge = page.getByText(longPublicKey, { exact: true })
  await expect(keyBadge).toBeVisible()

  for (const [width, screenshot] of [[390, 'vm-detail-long-ssh-mobile'], [1440, 'vm-detail-long-ssh-desktop']] as const) {
    await page.setViewportSize({ width, height: 1000 })
    const [keyBox, panelBox] = await Promise.all([
      keyBadge.boundingBox(),
      keyBadge.locator('xpath=ancestor::section[1]').boundingBox(),
    ])
    if (!keyBox || !panelBox) throw new Error('missing SSH key or panel bounds')
    expect(keyBox.x).toBeGreaterThanOrEqual(panelBox.x)
    expect(keyBox.x + keyBox.width).toBeLessThanOrEqual(panelBox.x + panelBox.width + 1)
    await expectNoDocumentOverflow(page)
    await capture(page, screenshot)
  }
  expect(errors).toEqual([])
})

test('安全组完整规则 CRUD、SSH 公钥文件与模板筛选', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await setup(page)
  await page.goto('/security%20groups')
  await expect(page.getByRole('heading', { name: '安全组', exact: true })).toBeVisible()
  await page.getByRole('button', { name: '新建安全组', exact: true }).click()
  let dialog = page.getByRole('dialog', { name: '新建安全组', exact: true })
  await dialog.getByLabel('安全组名称', { exact: true }).fill('web-tier')
  await dialog.getByRole('combobox', { name: '默认出站策略', exact: true }).selectOption('drop')
  await dialog.getByRole('button', { name: '新增规则', exact: true }).click()
  await dialog.getByLabel('规则 CIDR', { exact: true }).fill('10.0.0.0/24')
  await dialog.getByLabel('起始端口', { exact: true }).fill('443')
  await dialog.getByLabel('结束端口', { exact: true }).fill('443')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(dialog).toHaveCount(0)
  await expect(page.getByText('web-tier', { exact: true })).toBeVisible()
  expect(state.securityGroups.find((group) => group.name === 'web-tier')?.rules[0]).toMatchObject({ protocol: 'tcp', port_start: 443, port_end: 443, cidr: '10.0.0.0/24' })

  await page.getByRole('row', { name: /web-tier/ }).getByRole('button', { name: '编辑', exact: true }).click()
  dialog = page.getByRole('dialog', { name: '编辑 web-tier', exact: true })
  await expect(dialog.getByLabel('安全组名称', { exact: true })).toBeDisabled()
  await dialog.getByRole('combobox', { name: '规则协议', exact: true }).selectOption('icmp')
  await expect(dialog.getByLabel('起始端口', { exact: true })).toBeDisabled()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(dialog).toHaveCount(0)
  await page.getByRole('row', { name: /web-tier/ }).getByRole('button', { name: '删除', exact: true }).click()
  await page.getByRole('dialog', { name: '删除安全组', exact: true }).getByRole('button', { name: '删除', exact: true }).click()
  await expect(page.getByText('web-tier', { exact: true })).toHaveCount(0)
  await capture(page, '04-security-groups-light-desktop')

  await page.goto('/ssh-keys')
  await page.getByRole('button', { name: '新增 SSH Key', exact: true }).click()
  dialog = page.getByRole('dialog', { name: '新增 SSH Key', exact: true })
  await dialog.locator('input[type=file]').setInputFiles({ name: 'build-key.pub', mimeType: 'text/plain', buffer: Buffer.from('ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBuildFixture build@test\n') })
  await expect(dialog.getByLabel('SSH Key 名称', { exact: true })).toHaveValue('build-key')
  await expect(dialog.getByLabel('SSH 公钥', { exact: true })).toHaveValue(/AAAAC3NzaC1lZDI1NTE5AAAAIBuildFixture/)
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(page.getByText('build-key', { exact: true })).toBeVisible()
  await capture(page, '05-ssh-keys-light-desktop')

  await page.goto('/templates')
  await expect(page.getByText('debian-13', { exact: true })).toBeVisible()
  const filtered = page.waitForRequest((request) => new URL(request.url()).pathname === '/api/templates' && new URL(request.url()).searchParams.get('cluster_key') === 'alpha')
  await page.getByRole('combobox', { name: '按集群筛选模板' }).selectOption('alpha')
  await filtered
  await page.getByRole('textbox', { name: '搜索模板' }).fill('not-found')
  await expect(page.getByRole('heading', { name: '没有匹配的模板' })).toBeVisible()
  expect(errors).toEqual([])
})

test('管理员全量清单、改 IP、配额、接管与任务中心', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await setup(page)
  await page.goto('/admin/vms')
  await expect(page.getByText('discovered-node', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '修改 alice-web 的 IP', exact: true }).click()
  let dialog = page.getByRole('dialog', { name: '修改 IPv4', exact: true })
  await dialog.getByLabel('IP/CIDR', { exact: true }).fill('10.0.0.99/24')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(dialog).toHaveCount(0)
  expect(state.vms.find((item) => item.id === 1)?.ip).toBe('10.0.0.99/24')

  await page.getByRole('button', { name: '设置 alice-web 配额豁免', exact: true }).click()
  dialog = page.getByRole('dialog', { name: '设置超限', exact: true })
  await dialog.getByRole('checkbox', { name: /不计入 owner 配额/ }).check()
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(dialog).toHaveCount(0)
  expect(state.vms.find((item) => item.id === 1)?.quota_exempt).toBe(true)
  await capture(page, '06-admin-vms-light-desktop')

  state.failPaths.push('/api/admin/vms')
  const failedRefresh = page.waitForResponse((response) => new URL(response.url()).pathname === '/api/admin/vms' && response.status() === 500, { timeout: 15_000 })
  await failedRefresh
  await expect(page.getByRole('heading', { name: '后台刷新失败', exact: true })).toBeVisible()
  state.failPaths.length = 0
  await page.getByRole('button', { name: '重新加载', exact: true }).click()
  await expect(page.getByRole('heading', { name: '后台刷新失败', exact: true })).toHaveCount(0)

  await page.getByRole('row', { name: /discovered-node/ }).getByRole('button', { name: '接管', exact: true }).click()
  dialog = page.getByRole('dialog', { name: /接管 VM/ })
  await dialog.getByLabel('Owner', { exact: true }).fill('alice')
  await expect(dialog.getByRole('combobox', { name: 'Security Group', exact: true })).toHaveValue('default-sg')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(dialog).toHaveCount(0)
  expect(state.vms.find((item) => item.id === 3)).toMatchObject({ managed: true, owner_username: 'alice' })

  await page.goto('/admin/users')
  await expect(page.getByText('Alice Tester', { exact: true })).toBeVisible()
  await expect(page.getByText(/2 \/ 16/).first()).toBeVisible()
  await page.goto('/admin/vm-tasks')
  await expect(page.getByText('test task failure', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '重试任务 #500', exact: true }).click()
  await expect.poll(() => state.requests).toContain('POST /api/vms/1/tasks/500/retry')
  await capture(page, '07-admin-tasks-light-desktop')
  await page.goto('/admin/maintenance')
  await expect(page.getByText('scan-templates', { exact: true })).toBeVisible()
  await page.goto('/admin/security-groups')
  await expect(page.getByText('0.0.0.0/0', { exact: true })).toBeVisible()
  expect(errors).toEqual([])
})

test('shared 用户权限、失败重试与登出清理', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await setup(page, false)
  await page.goto('/admin/vms')
  await expect(page).toHaveURL(/\/vms$/)
  expect(state.requests).not.toContain('GET /api/admin/vms')
  await expect(page.getByRole('link', { name: '全部虚拟机', exact: true })).toHaveCount(0)
  await page.goto('/vms/2')
  await expect(page.getByRole('button', { name: '关闭 bob-shared', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '编辑 bob-shared', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '删除 bob-shared', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '暂停任务队列', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '重试任务 #501', exact: true })).toHaveCount(0)

  state.failPaths.push('/api/vms')
  await page.goto('/vms')
  await expect(page.getByRole('heading', { name: '无法加载虚拟机列表' })).toBeVisible()
  state.failPaths.length = 0
  await page.getByRole('button', { name: '重新加载', exact: true }).click()
  await expect(page.locator('a[href="/vms/1"]:visible').first()).toBeVisible()
  await page.getByRole('button', { name: '退出登录', exact: true }).first().click()
  await expect(page).toHaveURL(/\/login$/)
  expect(state.authenticated).toBe(false)
  expect(state.requests).toContain('POST /auth/logout')
  await expect(page.getByText('bob-shared', { exact: true })).toHaveCount(0)
  expect(errors).toEqual([])
})

test('390px 关键页面移动布局与深链接', async ({ page }) => {
  const errors = runtimeErrors(page)
  await setup(page)
  await page.setViewportSize({ width: 390, height: 844 })
  for (const [path, screenshot] of [['/vms', '08-vms-light-mobile'], ['/vms/1', '09-vm-detail-light-mobile'], ['/admin/vms', '10-admin-vms-light-mobile']] as const) {
    await page.goto(path)
    await expect(page.getByRole('navigation', { name: '移动端主导航' })).toBeVisible()
    await expectNoDocumentOverflow(page)
    await capture(page, screenshot)
  }
  expect(errors).toEqual([])
})

test('窄屏首屏可登录、管理导航可达、资源列表无需横滚', async ({ page }) => {
  const state = await setup(page)
  await page.setViewportSize({ width: 390, height: 844 })
  state.authenticated = false
  await page.goto('/login')
  await expect(page.getByRole('link', { name: '使用统一身份认证' })).toBeInViewport({ ratio: 1 })
  state.authenticated = true
  await page.goto('/vms')
  const menu = page.getByRole('button', { name: '管理', exact: true })
  await menu.click()
  const dialog = page.getByRole('dialog', { name: '管理员导航' })
  await dialog.getByRole('link', { name: '用户与配额' }).click()
  await expect(dialog).not.toBeVisible()
  await expect(page).toHaveURL(/\/admin\/users$/)
  for (const path of ['/admin/users', '/ssh-keys', '/security-groups', '/templates']) {
    await page.goto(path)
    const table = page.locator('.stacked-table')
    await expect(table).toBeVisible()
    expect(await table.evaluate(el => el.scrollWidth <= el.parentElement!.clientWidth)).toBe(true)
    await expectNoDocumentOverflow(page)
  }
})

test('键盘可切换新建 VM 步骤并通过 Escape 返回触发按钮', async ({ page }) => {
  await setup(page)
  await page.goto('/vms')
  const create = page.getByRole('button', { name: '新建虚拟机', exact: true })
  await create.click()
  const dialog = page.getByRole('dialog', { name: '新建 VM' })
  await dialog.getByRole('button', { name: '下一步' }).press('Enter')
  await expect(dialog.locator('[data-stage-heading="2"]')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(dialog).not.toBeVisible()
  await expect(create).toBeFocused()
})

test('不可逆删除开始后，列表和详情均不能发起恢复', async ({ page }) => {
  const state = await setup(page)
  const vm = state.vms.find(item => item.id === 1)!
  vm.sync_state = 'deleting'
  vm.delete_requested_at = '2026-12-14T00:00:00Z'
  vm.delete_started_at = '2026-12-15T00:00:00Z'
  for (const path of ['/vms', '/vms/1', '/admin/vms']) {
    await page.goto(path)
    await expect(page.getByRole('status').filter({ hasText: '正在永久删除，无法恢复' })).toBeVisible()
    await expect(page.getByRole('button', { name: '恢复删除 alice-web' })).toHaveCount(0)
  }
})

test('VM 任务仅有已完成记录时仍可见，空筛选可以恢复', async ({ page }) => {
  const state = await setup(page)
  state.adminVmTasks = [{ ...state.adminVmTasks[0], status: 'done', error: null, kind: 'power', payload: { power: 'running' } }]
  await page.goto('/admin/vm-tasks')
  await expect(page.getByText('开机', { exact: false }).first()).toBeVisible()
  await page.getByRole('button', { name: '排队与执行中 0' }).click()
  await expect(page.getByText('没有匹配的 VM 任务')).toBeVisible()
  await page.getByRole('button', { name: '查看全部任务' }).click()
  await expect(page.getByRole('button', { name: '已完成 1' })).toBeVisible()
  state.adminVmTasks = []
  await page.getByRole('button', { name: '刷新 VM 任务列表' }).click()
  await expect(page.getByText('暂无 VM 任务')).toBeVisible()
  await expect(page.getByRole('button', { name: '全部 0' })).toBeVisible()
})

test('系统巡检展示全天统计、步骤结果和手动触发状态', async ({ page }) => {
  const state = await setup(page)
  state.maintenanceTasks[0].kind = 'inventory_scan'
  state.maintenanceTasks[0].payload = { steps: { templates: 'done', nodes: 'done', vms: 'done', metrics: 'failed' } }
  state.maintenanceTasks[0].status = 'failed'
  await page.goto('/admin/maintenance')
  const overview = page.getByRole('region', { name: '巡检概览' })
  await expect(overview).toContainText('99%')
  await expect(overview).toContainText('虚拟机指标 失败')
  await page.getByRole('button', { name: '立即巡检' }).click()
  await expect(page.getByRole('button', { name: '巡检已安排' })).toBeDisabled()
  expect(state.requests.filter(path => path === 'POST /api/admin/maintenance-tasks/inventory-scan')).toHaveLength(1)
  await page.setViewportSize({ width: 390, height: 840 })
  await expectNoDocumentOverflow(page)
})
