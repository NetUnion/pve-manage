import { test, expect, type Page } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { createApiFixture, installApiFixture } from './api-fixtures'

const screenshotDirectory = process.env.BUILD_SCREENSHOT_DIR
const GiB = 1024 ** 3

async function capture(page: Page, name: string) {
  if (!screenshotDirectory) return
  await mkdir(screenshotDirectory, { recursive: true })
  await page.screenshot({ path: join(screenshotDirectory, `${name}.png`), fullPage: true })
}

async function expectNoDocumentOverflow(page: Page) {
  const dimensions = await page.evaluate(() => ({ document: document.documentElement.scrollWidth, viewport: window.innerWidth }))
  expect(dimensions.document, JSON.stringify(dimensions)).toBeLessThanOrEqual(dimensions.viewport)
}

function runtimeErrors(page: Page) {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error' && !message.text().startsWith('Failed to load resource:')) errors.push(message.text())
  })
  return errors
}

async function openCreateAtResources(page: Page) {
  await page.getByRole('button', { name: '新建虚拟机', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '新建 VM', exact: true })
  await expect(dialog.getByRole('combobox', { name: 'Cluster', exact: true })).toHaveValue('alpha')
  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  return dialog
}

test('集群概览支持全部/单集群、共享本地去重、过期未知与六组截图', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await installApiFixture(page)
  await page.goto('/clusters')
  await expect(page.getByRole('heading', { name: '集群概览', exact: true })).toBeVisible()
  expect(state.requests).toContain('GET /api/cluster-overview')

  const alpha = page.locator('[aria-labelledby="cluster-alpha"]')
  await expect(alpha.getByRole('heading', { name: 'Alpha Cluster', exact: true })).toBeVisible()
  await expect(alpha.locator('[data-storage-key="shared-nas"][data-storage-shared="true"]')).toHaveCount(1)
  await expect(alpha.locator('[data-storage-key="local"][data-storage-shared="false"]')).toHaveCount(2)
  await expect(alpha).toContainText('CPU 实际')
  await expect(alpha).toContainText('CPU 静态分配')
  await expect(alpha).toContainText('48 GiB / 128 GiB')
  await expect(alpha).toContainText('未配置 · 不用于创建')
  await expect(alpha.getByRole('img', { name: 'pve1 CPU 与内存最近 24 小时趋势' })).toBeVisible()
  await expect(alpha).toContainText('pve2')
  await expect(alpha).toContainText('不可用 / 离线：pve2')

  const beta = page.locator('[aria-labelledby="cluster-beta"]')
  await expect(beta).toContainText('节点采样已过期')
  await expect(beta).toContainText('存储采样未知')
  await expect(beta).toContainText('暂无有效采样')

  await page.getByLabel('选择集群', { exact: true }).selectOption('beta')
  await expect(page.locator('[aria-labelledby="cluster-alpha"]')).toHaveCount(0)
  await expect(page.locator('[aria-labelledby="cluster-beta"]')).toBeVisible()
  await page.getByLabel('选择集群', { exact: true }).selectOption('all')
  await expectNoDocumentOverflow(page)
  await capture(page, 'clusters-light-desktop')
  for (const node of ['pve1', 'pve2']) {
    await alpha.getByRole('button', { name: `展开 ${node} 详情`, exact: true }).click()
  }
  await expect(alpha.locator('[data-node-details="pve1"]')).toBeVisible()
  await expect(alpha.locator('[data-node-details="pve2"]')).toBeVisible()
  await capture(page, 'clusters-expanded-light-desktop')
  for (const node of ['pve1', 'pve2']) {
    await alpha.getByRole('button', { name: `收起 ${node} 详情`, exact: true }).click()
  }

  await page.getByRole('button', { name: '切换深色主题', exact: true }).click()
  await expect(page.locator('html')).toHaveClass(/dark/)
  await capture(page, 'clusters-dark-desktop')
  for (const node of ['pve1', 'pve2']) {
    await alpha.getByRole('button', { name: `展开 ${node} 详情`, exact: true }).click()
  }
  await capture(page, 'clusters-expanded-dark-desktop')
  for (const node of ['pve1', 'pve2']) {
    await alpha.getByRole('button', { name: `收起 ${node} 详情`, exact: true }).click()
  }
  await page.setViewportSize({ width: 390, height: 844 })
  await expectNoDocumentOverflow(page)
  await capture(page, 'clusters-dark-mobile-390')
  await page.getByRole('button', { name: '切换浅色主题', exact: true }).click()
  await capture(page, 'clusters-light-mobile-390')
  await expect(page.getByRole('navigation', { name: '移动端主导航' }).getByRole('link', { name: '集群概览', exact: true })).toBeVisible()
  expect(errors).toEqual([])
})

test('本地存储归入节点行，共享存储独立聚合并支持展开完整趋势', async ({ page }) => {
  const errors = runtimeErrors(page)
  await installApiFixture(page)
  await page.goto('/clusters')
  const alpha = page.locator('[aria-labelledby="cluster-alpha"]')
  const pve1 = alpha.locator('[data-node-row="pve1"]')
  const pve2 = alpha.locator('[data-node-row="pve2"]')
  await expect(pve1.locator('[data-storage-key="local"][data-storage-shared="false"]')).toHaveCount(1)
  await expect(pve2.locator('[data-storage-key="local"][data-storage-shared="false"]')).toHaveCount(1)
  await expect(pve2.locator('[data-storage-key="raw-pve2"][data-storage-shared="false"]')).toHaveCount(1)

  const dedicated = alpha.getByTestId('dedicated-storage-section')
  await expect(dedicated.locator('[data-storage-key="shared-nas"][data-storage-shared="true"]')).toHaveCount(1)
  await expect(dedicated.locator('[data-storage-key="local"]')).toHaveCount(0)
  await expect(dedicated.locator('[data-storage-key="raw-pve2"]')).toHaveCount(0)

  await alpha.getByRole('button', { name: '展开 pve1 详情', exact: true }).click()
  const nodeDetails = alpha.locator('[data-node-details="pve1"]')
  await expect(nodeDetails).toBeVisible()
  await expect(nodeDetails.getByRole('img', { name: 'pve1 CPU 与内存最近 24 小时趋势', exact: true })).toBeVisible()
  await expect(nodeDetails.locator('[data-storage-trend-key="local"][data-storage-trend-node="pve1"]')).toBeVisible()
  await expect(nodeDetails.locator('[data-storage-trend-key="local"][data-storage-trend-node="pve1"]').getByRole('img', { name: 'Local SSD · pve1 存储使用率最近 24 小时趋势', exact: true })).toBeVisible()
  await expect(nodeDetails.locator('[data-trend-mode="full"]')).toHaveCount(2)
  await expect(nodeDetails.getByRole('tablist', { name: '本地存储趋势', exact: true })).toHaveCount(0)
  await expect(nodeDetails).toContainText('历史桶末值')
  await alpha.getByRole('button', { name: '收起 pve1 详情', exact: true }).click()
  await expect(alpha.locator('[data-node-details="pve1"]')).toHaveCount(0)

  await alpha.getByRole('button', { name: '展开 pve2 详情', exact: true }).click()
  const pve2Details = alpha.locator('[data-node-details="pve2"]')
  const localTab = pve2Details.getByRole('tab', { name: /Local SSD · pve2/ })
  const rawTab = pve2Details.getByRole('tab', { name: /PVE Unclassified/ })
  await expect(localTab).toHaveAttribute('aria-selected', 'true')
  await expect(rawTab).toHaveAttribute('aria-selected', 'false')
  await expect(pve2Details.locator('[data-storage-trend-key]')).toHaveCount(1)
  await expect(pve2Details.locator('[data-storage-trend-key="local"][data-storage-trend-node="pve2"]')).toBeVisible()
  await expect(pve2Details.locator('[data-trend-mode="full"]')).toHaveCount(2)
  await rawTab.click()
  await expect(rawTab).toHaveAttribute('aria-selected', 'true')
  await expect(localTab).toHaveAttribute('aria-selected', 'false')
  await expect(pve2Details.locator('[data-storage-trend-key]')).toHaveCount(1)
  await expect(pve2Details.locator('[data-storage-trend-key="raw-pve2"][data-storage-trend-node="pve2"]')).toBeVisible()
  await expect(pve2Details.getByRole('img', { name: 'PVE Unclassified 存储使用率最近 24 小时趋势', exact: true })).toBeVisible()
  await expect(pve2Details.locator('[data-trend-mode="full"]')).toHaveCount(2)

  const shared = dedicated.locator('[data-storage-key="shared-nas"]')
  await shared.getByRole('button', { name: '展开 Remote High Capacity 趋势', exact: true }).click()
  const storageDetails = dedicated.locator('[data-storage-details="shared-nas"]')
  await expect(storageDetails).toBeVisible()
  await expect(storageDetails.getByRole('img', { name: 'Remote High Capacity 存储使用率最近 24 小时趋势', exact: true })).toBeVisible()
  await expect(storageDetails).toContainText('当前可用节点')
  await shared.getByRole('button', { name: '收起 Remote High Capacity 趋势', exact: true }).click()
  await expect(dedicated.locator('[data-storage-details="shared-nas"]')).toHaveCount(0)
  expect(errors).toEqual([])
})

test('切换趋势时间范围请求独立窗口并更新完整趋势交互', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await installApiFixture(page)
  await page.goto('/clusters')
  const alpha = page.locator('[aria-labelledby="cluster-alpha"]')
  await alpha.getByRole('button', { name: '展开 pve1 详情', exact: true }).click()
  const details = alpha.locator('[data-node-details="pve1"]')
  const nodeTrend = details.locator('[aria-label="pve1 完整趋势"]')

  for (const item of [
    { range: '1h', aria: 'pve1 CPU 与内存最近 1 小时趋势' },
    { range: '6h', aria: 'pve1 CPU 与内存最近 6 小时趋势' },
    { range: '24h', aria: 'pve1 CPU 与内存最近 24 小时趋势' },
    { range: '7d', aria: 'pve1 CPU 与内存最近 7 天趋势' },
  ] as const) {
    const toggle = page.getByRole('group', { name: '趋势时间范围', exact: true }).getByRole('button', { name: item.range, exact: true })
    await toggle.click()
    await expect(toggle).toHaveAttribute('aria-pressed', 'true')
    const requestRecord = item.range === '24h' ? 'GET /api/cluster-overview' : `GET /api/cluster-overview?range=${item.range}`
    await expect.poll(() => state.requests.includes(requestRecord)).toBe(true)
    await expect(alpha.getByRole('heading', { name: 'Alpha Cluster', exact: true })).toBeVisible()
    const chart = details.getByRole('img', { name: item.aria, exact: true })
    await expect(chart).toBeVisible()
    await expect(nodeTrend.locator('[data-trend-mode="full"]')).toHaveAttribute('data-trend-range', item.range)
    const tickCount = await nodeTrend.locator('[data-trend-x-tick]').count()
    expect(tickCount).toBeGreaterThanOrEqual(3)
    expect(tickCount).toBeLessThanOrEqual(6)
    const dimensions = await chart.evaluate((svg) => ({
      width: Number(svg.getAttribute('width')),
      height: Number(svg.getAttribute('height')),
      viewBox: svg.getAttribute('viewBox'),
    }))
    expect(dimensions.viewBox).toBe(`0 0 ${dimensions.width} ${dimensions.height}`)
    expect([196, 224]).toContain(dimensions.height)

    const bounds = await chart.boundingBox()
    expect(bounds).not.toBeNull()
    await page.mouse.move(bounds!.x + bounds!.width * 0.55, bounds!.y + bounds!.height * 0.45)
    const tooltip = nodeTrend.locator('[data-trend-tooltip]')
    await expect(tooltip).toBeVisible()
    await expect(tooltip).toContainText(/\d{2}\/\d{2}\s+\d{2}:\d{2}/)
    await expect(tooltip).toContainText(/\d+(?:\.\d+)?%/)
    await expect(tooltip.getByText('CPU', { exact: true })).toBeVisible()
    await expect(tooltip.getByText('内存', { exact: true })).toBeVisible()
    await page.mouse.move(5, 5)
    await expect(nodeTrend.locator('[data-trend-tooltip]')).toHaveCount(0)
  }
  expect(state.requests).toContain('GET /api/cluster-overview?range=1h')
  expect(state.requests).toContain('GET /api/cluster-overview?range=6h')
  expect(state.requests).toContain('GET /api/cluster-overview?range=7d')
  expect(errors).toEqual([])
})

test('完整趋势在空值与长时间断档处分段，悬停不把空值当作零', async ({ page }) => {
  const state = createApiFixture()
  const pve1 = state.clusterOverview.clusters[0]!.nodes.find((node) => node.name === 'pve1')!
  pve1.history = pve1.history.filter((_, index) => index < 16 || index >= 32)
  pve1.history[10]!.cpu_ratio = null
  const nullTime = Date.parse(pve1.history[10]!.at)
  const startTime = Date.parse(pve1.history[0]!.at)
  const endTime = Date.parse(pve1.history[pve1.history.length - 1]!.at)
  await installApiFixture(page, state)
  await page.goto('/clusters')
  const alpha = page.locator('[aria-labelledby="cluster-alpha"]')
  await alpha.getByRole('button', { name: '展开 pve1 详情', exact: true }).click()
  const nodeTrend = alpha.locator('[data-node-details="pve1"] [aria-label="pve1 完整趋势"]')
  await expect(nodeTrend.locator('path[data-trend-series="cpu"][data-trend-line]')).toHaveCount(3)
  await expect(nodeTrend.locator('path[data-trend-series="memory"][data-trend-line]')).toHaveCount(2)
  await expect(nodeTrend.locator('path[data-trend-series="cpu"][data-trend-area]')).toHaveCount(3)

  const chart = nodeTrend.getByRole('img', { name: 'pve1 CPU 与内存最近 24 小时趋势', exact: true })
  const bounds = await chart.boundingBox()
  const width = Number(await chart.getAttribute('width'))
  const ratio = (nullTime - startTime) / (endTime - startTime)
  await page.mouse.move(bounds!.x + (36 + (width - 48) * ratio) * bounds!.width / width, bounds!.y + bounds!.height / 2)
  const tooltip = nodeTrend.locator('[data-trend-tooltip]')
  await expect(tooltip).toBeVisible()
  await expect(tooltip.getByText('CPU', { exact: true }).locator('..')).toContainText('—')
  await expect(tooltip.getByText('内存', { exact: true }).locator('..')).toContainText('%')
})

test('本地存储过多时容器限高并可滚动', async ({ page }) => {
  const state = createApiFixture()
  const alpha = state.clusterOverview.clusters[0]!
  const local = alpha.storages.find((storage) => storage.key === 'local' && storage.nodes[0] === 'pve1')!
  for (const key of ['local-cache', 'local-archive', 'local-backup']) {
    alpha.storages.push({ ...local, key, name: `${key} · pve1`, history: local.history.map((point) => ({ ...point })) })
  }
  await installApiFixture(page, state)
  await page.goto('/clusters')
  const list = page.locator('[aria-labelledby="cluster-alpha"] [data-node-row="pve1"] [data-local-storage-list]')
  await expect(list.locator('[data-storage-key]')).toHaveCount(4)
  await expect.poll(() => list.evaluate((element) => element.clientHeight)).toBeLessThanOrEqual(144)
  await expect.poll(() => list.evaluate((element) => element.scrollHeight > element.clientHeight)).toBe(true)
})

test('创建参考按 CPU 与存储可用节点取交集，超余量只提示且本地共享可切换', async ({ page }) => {
  const errors = runtimeErrors(page)
  const state = await installApiFixture(page)
  await page.goto('/vms')
  await expect(page.getByRole('heading', { name: '虚拟机', exact: true })).toBeVisible()
  expect(state.requests.filter((item) => item === 'GET /api/cluster-overview')).toHaveLength(0)

  const dialog = await openCreateAtResources(page)
  expect(state.requests.filter((item) => item === 'GET /api/cluster-overview')).toHaveLength(1)
  const capacity = dialog.getByTestId('create-capacity')
  await expect(capacity).toBeVisible()
  await expect(capacity).toContainText('共同可用节点 pve1')
  const pve1 = capacity.locator('[data-capacity-node="pve1"]')
  await expect(pve1).toContainText('CPU 静态余量')
  await expect(pve1).toContainText('6 核')
  await expect(pve1).toContainText('64 GiB')
  await expect(pve1).toContainText('内存采样空闲')
  await expect(pve1).toContainText('80 GiB')
  await expect(pve1).toContainText('600 GiB')
  await expect(pve1).toContainText('Intel Xeon E-2388G')
  await expect(pve1).toContainText('同节点可满足')

  await dialog.getByRole('combobox', { name: 'CPU Type', exact: true }).selectOption('balanced')
  await dialog.getByRole('combobox', { name: 'Storage Type', exact: true }).selectOption('shared-nas')
  await expect(capacity).toContainText('共享存储')
  await expect(capacity.getByText('4 TiB', { exact: true })).toHaveCount(1)
  await expect(capacity).toContainText('未计入 pve2')
  await expect(capacity).not.toContainText('8 TiB')
  await expect(pve1).not.toContainText('本地盘实余')
  await dialog.getByRole('combobox', { name: 'Storage Type', exact: true }).selectOption('local')
  await expect(capacity).toContainText('本地存储')
  await expect(pve1).toContainText('600 GiB')

  await dialog.getByLabel('名称', { exact: true }).fill('capacity-check')
  await dialog.getByLabel('CPU 核数', { exact: true }).fill('7')
  await dialog.getByLabel('Disk GB', { exact: true }).fill('650')
  await expect(capacity).toContainText('参考余量不足')
  await expect(capacity).toContainText('CPU 申请 7 核')
  await expect(capacity).toContainText('磁盘申请 650 GB')
  await expect(capacity).toContainText('没有单个候选节点可同时满足')
  await expect(dialog.getByRole('button', { name: '下一步', exact: true })).toBeEnabled()
  await capture(page, 'create-capacity-light-desktop')
  await page.getByRole('button', { name: '切换深色主题', exact: true }).evaluate((button: HTMLButtonElement) => button.click())
  await capture(page, 'create-capacity-dark-desktop')
  await page.setViewportSize({ width: 390, height: 844 })
  await expectNoDocumentOverflow(page)
  await capture(page, 'create-capacity-dark-mobile-390')
  await page.getByRole('button', { name: '切换浅色主题', exact: true }).evaluate((button: HTMLButtonElement) => button.click())
  await capture(page, 'create-capacity-light-mobile-390')
  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  await expect(dialog.locator('[data-stage-heading="3"]')).toBeVisible()
  expect(errors).toEqual([])
})

test('分散余量不跨节点相加，单台 VM 必须由同一节点同时满足', async ({ page }) => {
  const state = createApiFixture()
  const alpha = state.clusterOverview.clusters[0]!
  const pve2 = alpha.nodes.find((node) => node.name === 'pve2')!
  pve2.status = 'online'
  pve2.allocated_mem = 64 * GiB
  const local2 = alpha.storages.find((storage) => storage.key === 'local' && storage.nodes[0] === 'pve2')!
  local2.available_nodes = ['pve2']
  local2.used = 550 * GiB
  await installApiFixture(page, state)
  await page.goto('/vms')
  const dialog = await openCreateAtResources(page)
  await dialog.getByRole('combobox', { name: 'CPU Type', exact: true }).selectOption('balanced')
  const capacity = dialog.getByTestId('create-capacity')
  const pve1 = capacity.locator('[data-capacity-node="pve1"]')
  const second = capacity.locator('[data-capacity-node="pve2"]')
  await expect(pve1).toContainText('6 核')
  await expect(pve1).toContainText('600 GiB')
  await expect(second).toContainText('8 核')
  await expect(second).toContainText('450 GiB')

  await dialog.getByLabel('名称', { exact: true }).fill('split-capacity')
  await dialog.getByLabel('CPU 核数', { exact: true }).fill('7')
  await dialog.getByLabel('Memory GB', { exact: true }).fill('100')
  await dialog.getByLabel('Disk GB', { exact: true }).fill('500')
  await expect(pve1.getByText('参考不足', { exact: true })).toBeVisible()
  await expect(second.getByText('参考不足', { exact: true })).toBeVisible()
  await expect(capacity).toContainText('内存申请 100 GB')
  await expect(capacity).toContainText('没有单个候选节点可同时满足')
  await expect(capacity.getByText('同节点可满足', { exact: true })).toHaveCount(0)
  await expect(capacity).not.toContainText('14 核')
  await expect(capacity).not.toContainText('128 GiB')
  await expect(capacity).not.toContainText('1.03 TiB')
  await expect(dialog.getByRole('button', { name: '下一步', exact: true })).toBeEnabled()
})

test('静态内存足够但当前空闲不足时单独提醒且不显示可满足', async ({ page }) => {
  const state = createApiFixture()
  const pve1 = state.clusterOverview.clusters[0]!.nodes.find((node) => node.name === 'pve1')!
  pve1.mem_used = 100 * GiB
  await installApiFixture(page, state)
  await page.goto('/vms')
  const dialog = await openCreateAtResources(page)
  await dialog.getByLabel('名称', { exact: true }).fill('memory-free-shortage')
  const capacity = dialog.getByTestId('create-capacity')
  const node = capacity.locator('[data-capacity-node="pve1"]')
  await expect(node).toContainText('64 GiB')
  await expect(node).toContainText('内存采样空闲')
  await expect(node).toContainText('28 GiB')

  await dialog.getByLabel('Memory GB', { exact: true }).fill('50')
  await expect(capacity.getByTestId('memory-shortage')).toContainText('当前内存不足')
  await expect(capacity.getByTestId('memory-shortage')).toContainText('pve1')
  await expect(node.getByText('同节点可满足', { exact: true })).toHaveCount(0)
  await expect(capacity).not.toContainText('同节点参考可满足')
  await expect(dialog.getByRole('button', { name: '下一步', exact: true })).toBeEnabled()
})

test('仅静态内存不足时不误报当前内存不足', async ({ page }) => {
  const state = createApiFixture()
  const pve1 = state.clusterOverview.clusters[0]!.nodes.find((node) => node.name === 'pve1')!
  pve1.mem_used = 32 * GiB
  pve1.allocated_mem = 100 * GiB
  await installApiFixture(page, state)
  await page.goto('/vms')
  const dialog = await openCreateAtResources(page)
  await dialog.getByLabel('名称', { exact: true }).fill('static-memory-shortage')
  const capacity = dialog.getByTestId('create-capacity')
  const node = capacity.locator('[data-capacity-node="pve1"]')
  await expect(node).toContainText('28 GiB')
  await expect(node).toContainText('96 GiB')

  await dialog.getByLabel('Memory GB', { exact: true }).fill('50')
  await expect(capacity).toContainText('参考余量不足')
  await expect(capacity.getByTestId('memory-shortage')).toHaveCount(0)
  await expect(node.getByText('同节点可满足', { exact: true })).toHaveCount(0)
  await expect(dialog.getByRole('button', { name: '下一步', exact: true })).toBeEnabled()
})

for (const stateName of ['stale', 'unknown'] as const) {
  test(`${stateName} 节点采样不误报当前内存不足或可满足`, async ({ page }) => {
    const state = createApiFixture()
    const alpha = state.clusterOverview.clusters[0]!
    alpha.nodes_at = stateName === 'stale' ? new Date(Date.now() - 91_000).toISOString() : null
    const pve1 = alpha.nodes.find((node) => node.name === 'pve1')!
    pve1.mem_used = 120 * GiB
    await installApiFixture(page, state)
    await page.goto('/vms')
    const dialog = await openCreateAtResources(page)
    await dialog.getByLabel('名称', { exact: true }).fill(`${stateName}-memory-sampling`)
    const capacity = dialog.getByTestId('create-capacity')
    await expect(capacity.locator('[data-capacity-node="pve1"]')).toContainText('8 GiB')
    await dialog.getByLabel('Memory GB', { exact: true }).fill('50')
    await expect(capacity.getByTestId('memory-shortage')).toHaveCount(0)
    await expect(capacity).not.toContainText('参考余量不足')
    await expect(capacity.getByText('同节点可满足', { exact: true })).toHaveCount(0)
    await expect(capacity).not.toContainText('同节点参考可满足')
    await expect(dialog.getByRole('button', { name: '下一步', exact: true })).toBeEnabled()
  })
}

test('过期采样只展示已有余量，不误导不足也不会成为创建硬阻断', async ({ page }) => {
  const state = createApiFixture()
  const alpha = state.clusterOverview.clusters[0]!
  alpha.storage_at = new Date(Date.now() - 181_000).toISOString()
  const local = alpha.storages.find((storage) => storage.key === 'local' && storage.nodes[0] === 'pve1')!
  local.used = 850 * GiB
  await installApiFixture(page, state)
  await page.goto('/vms')
  const dialog = await openCreateAtResources(page)
  const capacity = dialog.getByTestId('create-capacity')
  await expect(capacity).toContainText('150 GiB')
  await expect(capacity).toContainText('存储采样过期')
  await dialog.getByLabel('名称', { exact: true }).fill('over-reference')
  await dialog.getByLabel('Disk GB', { exact: true }).fill('160')
  await expect(capacity).not.toContainText('参考余量不足')
  await expect(capacity.getByText('同节点可满足', { exact: true })).toHaveCount(0)
  await expect(capacity).toContainText('不判断是否可满足')
  await expect(dialog.getByRole('button', { name: '下一步', exact: true })).toBeEnabled()

  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  await expect(dialog.getByRole('combobox', { name: 'Security Group', exact: true })).toHaveValue('default-sg')
  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  const createRequest = page.waitForRequest((request) => request.method() === 'POST' && new URL(request.url()).pathname === '/api/vms')
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  expect((await createRequest).postDataJSON()).toMatchObject({ vmname: 'over-reference', disk_gb: 160, storage_key: 'local' })
  await expect(dialog).toHaveCount(0)
  await expect(page.getByText('over-reference', { exact: true }).first()).toBeVisible()
})

test('无可用节点与未知采样不展示假余量、假可满足或不足警告', async ({ page }) => {
  const state = createApiFixture()
  const alpha = state.clusterOverview.clusters[0]!
  alpha.nodes_at = null
  alpha.storage_at = null
  const pve1 = alpha.nodes.find((node) => node.name === 'pve1')!
  pve1.status = 'offline'
  const local = alpha.storages.find((storage) => storage.key === 'local' && storage.nodes[0] === 'pve1')!
  local.available_nodes = []
  await installApiFixture(page, state)
  await page.goto('/vms')
  const dialog = await openCreateAtResources(page)
  const capacity = dialog.getByTestId('create-capacity')
  await expect(capacity).toContainText('共同可用节点 暂无')
  await expect(capacity).toContainText('节点采样未知')
  await expect(capacity).toContainText('存储采样未知')
  await expect(capacity.locator('[data-capacity-node]')).toHaveCount(0)
  await expect(capacity).not.toContainText('0 核')
  await expect(capacity).not.toContainText('0 GiB')
  await expect(capacity).not.toContainText('参考余量不足')
  await expect(capacity.getByText('同节点可满足', { exact: true })).toHaveCount(0)
  await expect(capacity).toContainText('没有共同可用的在线节点')
  await dialog.getByLabel('名称', { exact: true }).fill('no-capacity-reference')
  await expect(dialog.getByRole('button', { name: '下一步', exact: true })).toBeEnabled()
  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  await expect(dialog.locator('[data-stage-heading="3"]')).toBeVisible()
})

test('仅创建对话框与概览页启用共享 Query 轮询', async ({ page }) => {
  await page.clock.install({ time: new Date() })
  const state = await installApiFixture(page)
  const overviewRequests = () => state.requests.filter((item) => item === 'GET /api/cluster-overview').length
  await page.goto('/vms')
  await expect(page.getByRole('heading', { name: '虚拟机', exact: true })).toBeVisible()
  await page.clock.runFor(61_000)
  expect(overviewRequests()).toBe(0)

  await page.getByRole('button', { name: '新建虚拟机', exact: true }).click()
  const create = page.getByRole('dialog', { name: '新建 VM', exact: true })
  await expect(create).toBeVisible()
  await expect.poll(overviewRequests).toBe(1)
  await page.clock.runFor(31_000)
  await expect.poll(overviewRequests).toBe(2)
  await create.getByRole('button', { name: '取消', exact: true }).click()
  await page.clock.runFor(61_000)
  expect(overviewRequests()).toBe(2)

  await page.getByRole('button', { name: '编辑 alice-web', exact: true }).click()
  await expect(page.getByRole('dialog', { name: /编辑 VM/ })).toBeVisible()
  await page.clock.runFor(61_000)
  expect(overviewRequests()).toBe(2)
  await page.getByRole('dialog', { name: /编辑 VM/ }).getByRole('button', { name: '取消', exact: true }).click()

  await page.goto('/clusters')
  await expect(page.getByRole('heading', { name: '集群概览', exact: true })).toBeVisible()
  await expect.poll(overviewRequests).toBe(3)
  await page.clock.runFor(31_000)
  await expect.poll(overviewRequests).toBe(4)
  await page.goto('/vms')
  await page.clock.runFor(61_000)
  expect(overviewRequests()).toBe(4)
})

test('普通用户可见概览、默认首页仍为 VM，错误与空数据可恢复', async ({ page }) => {
  const state = createApiFixture(false)
  await installApiFixture(page, state)
  await page.goto('/clusters')
  await expect(page.getByRole('heading', { name: '集群概览', exact: true })).toBeVisible()
  await expect(page.getByText('PVE Unclassified', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('navigation', { name: '主导航' }).getByRole('link', { name: '集群概览', exact: true })).toBeVisible()
  await page.goto('/')
  await expect(page).toHaveURL(/\/vms$/)
  await expect(page.getByRole('heading', { name: '虚拟机', exact: true })).toBeVisible()

  state.failPaths.push('/api/cluster-overview')
  await page.goto('/clusters')
  await expect(page.getByRole('heading', { name: '无法加载集群概览', exact: true })).toBeVisible()
  state.failPaths.length = 0
  state.clusterOverview.clusters = []
  await page.getByRole('button', { name: '重新加载', exact: true }).click()
  await expect(page.getByRole('heading', { name: '暂无可见集群', exact: true })).toBeVisible()
  await page.goto('/vms')
  await expect(page.getByRole('heading', { name: '虚拟机', exact: true })).toBeVisible()
})
