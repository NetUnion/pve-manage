import { test, expect, type Page } from '@playwright/test'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'

const screenshotDirectory = process.env.PROTOTYPE_SCREENSHOT_DIR

async function capture(page: Page, name: string) {
  if (!screenshotDirectory) return
  await mkdir(screenshotDirectory, { recursive: true })
  await page.screenshot({
    path: join(screenshotDirectory, `${name}.png`),
    fullPage: true,
    animations: 'disabled',
  })
}

function collectRuntimeErrors(page: Page): string[] {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  page.on('console', (message) => {
    if (message.type() === 'error') errors.push(message.text())
  })
  return errors
}

async function expectNoDocumentOverflow(page: Page) {
  const dimensions = await page.evaluate(() => ({
    viewport: window.innerWidth,
    document: document.documentElement.scrollWidth,
  }))
  expect(dimensions.document, JSON.stringify(dimensions)).toBeLessThanOrEqual(dimensions.viewport)
}

test('登录页与 VM 列表：品牌、原 OIDC 地址、搜索和筛选', async ({ page }) => {
  const runtimeErrors = collectRuntimeErrors(page)

  await page.goto('/login')
  await expect(page.getByRole('heading', { name: /云计算资源/ })).toBeVisible()
  for (const organization of ['NetUnion', 'CNSS', 'NSCC']) {
    await expect(page.getByText(organization, { exact: true }).first()).toBeVisible()
  }
  await expect(page.getByRole('link', { name: '使用统一身份认证' })).toHaveAttribute('href', '/auth/login')
  await expect(page.getByRole('link', { name: /浏览本地原型/ })).toHaveAttribute('href', '/vms')
  await expectNoDocumentOverflow(page)
  await capture(page, '01-login-light-desktop')

  await page.goto('/vms')
  await expect(page.getByRole('heading', { name: '虚拟机', exact: true })).toBeVisible()
  await expect(page.locator('a[href="/vms/4201"]:visible').first()).toBeVisible()
  await expect(page.locator('a[href="/vms/4208"]:visible').first()).toBeVisible()
  await capture(page, '02-vms-light-desktop')

  const search = page.getByRole('textbox', { name: '搜索虚拟机名称、IP、VMID 或所有者' })
  await search.fill('long-term-network-forensics')
  await expect(page.locator('a[href="/vms/4204"]:visible').first()).toBeVisible()
  await expect(page.locator('a[href="/vms/4201"]:visible')).toHaveCount(0)
  await capture(page, '12-vms-long-name')

  await search.fill('no-such-resource')
  await expect(page.getByRole('heading', { name: '没有匹配的虚拟机' })).toBeVisible()
  await page.getByRole('button', { name: '清除筛选', exact: true }).first().click()
  await page.getByRole('combobox', { name: '按电源状态筛选' }).selectOption('stopped')
  await expect(page.locator('a[href="/vms/4203"]:visible').first()).toBeVisible()
  await expect(page.locator('a[href="/vms/4201"]:visible')).toHaveCount(0)

  await page.getByRole('button', { name: '刷新虚拟机列表' }).click()
  await expect(page.getByRole('button', { name: '刷新虚拟机列表' })).toBeEnabled()
  expect(runtimeErrors).toEqual([])
})

test('VM 列表：空、失败重试、持续加载', async ({ page }) => {
  const runtimeErrors = collectRuntimeErrors(page)

  await page.goto('/vms?scenario=empty')
  await expect(page.getByRole('heading', { name: '还没有虚拟机' })).toBeVisible()
  await capture(page, '13-vms-empty')

  await page.goto('/vms?scenario=error')
  await expect(page.getByRole('alert')).toContainText('无法加载虚拟机列表')
  await capture(page, '14-vms-error')
  await page.getByRole('button', { name: '重新加载', exact: true }).click()
  await expect(page).toHaveURL(/\/vms$/)
  await expect(page.locator('a[href="/vms/4201"]:visible').first()).toBeVisible()

  await page.goto('/vms?scenario=loading')
  await expect(page.locator('[role="status"]').filter({ hasText: '正在加载虚拟机列表' })).toBeVisible()
  await expect(page.locator('.skeleton-shimmer').first()).toBeVisible()
  await capture(page, '15-vms-loading')
  expect(runtimeErrors).toEqual([])
})

test('VM 详情：时间窗口、图表、IP 复制、长名称与失败任务', async ({ page, context }) => {
  const runtimeErrors = collectRuntimeErrors(page)
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: 'http://127.0.0.1:5173' })

  await page.goto('/vms/4201')
  await expect(page.getByRole('heading', { name: 'research-llm-inference-a100-01' })).toBeVisible()
  await expect(page.getByText(/72 个采样点/)).toBeVisible()
  await expect(page.getByRole('img', { name: /计算资源趋势/ })).toBeVisible()
  await capture(page, '03-vm-detail-light-desktop')

  await page.getByRole('button', { name: '最近 1 小时', exact: true }).click()
  await expect(page.getByRole('button', { name: '最近 1 小时', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText(/12 个采样点/)).toBeVisible()
  await page.getByRole('button', { name: '最近 24 小时', exact: true }).click()
  await expect(page.getByText(/288 个采样点/)).toBeVisible()

  await page.getByRole('button', { name: '复制 IP 地址' }).click()
  await expect(page.getByRole('button', { name: '复制 IP 地址' })).toContainText('已复制')
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('10.20.8.31/20')

  await page.goto('/vms/4204')
  await expect(page.getByRole('heading', { name: /western-campus-production-01/ })).toBeVisible()
  await expect(page.getByText('配置同步失败', { exact: true })).toBeVisible()
  await expect(page.getByText(/worker timeout after 300s/).first()).toBeVisible()
  await expectNoDocumentOverflow(page)
  await capture(page, '16-vm-detail-long-failure')
  expect(runtimeErrors).toEqual([])
})

test('VM 详情：无历史、失败重试与加载骨架', async ({ page }) => {
  const runtimeErrors = collectRuntimeErrors(page)

  await page.goto('/vms/4201?scenario=empty')
  await expect(page.getByRole('heading', { name: '等待指标采集' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '暂无任务记录' })).toBeVisible()
  await capture(page, '17-vm-detail-empty')

  await page.goto('/vms/4201?scenario=error')
  await expect(page.getByRole('alert')).toContainText('无法加载虚拟机详情')
  await page.getByRole('button', { name: '重新加载', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'research-llm-inference-a100-01' })).toBeVisible()

  await page.goto('/vms/4201?scenario=loading')
  await expect(page.locator('[role="status"]').filter({ hasText: '正在加载虚拟机详情' })).toBeVisible()
  await expect(page.locator('.skeleton-shimmer').first()).toBeVisible()
  expect(runtimeErrors).toEqual([])
})

test('管理员：77 台库存、时间序列、排序、筛选、分页和失败恢复', async ({ page }) => {
  const runtimeErrors = collectRuntimeErrors(page)

  await page.goto('/admin/vms')
  await expect(page.getByRole('heading', { name: '虚拟机总览' })).toBeVisible()
  await expect(page.getByText('77', { exact: true }).first()).toBeVisible()
  await expect(page.getByRole('img', { name: /CPU 使用率最近 6 小时趋势/ })).toBeVisible()
  const tableRegion = page.getByRole('region', { name: '管理员虚拟机表格，可横向滚动' })
  await expect(tableRegion.locator('tbody tr')).toHaveCount(20)
  await capture(page, '04-admin-vms-light-desktop')

  await page.getByRole('button', { name: '12 小时', exact: true }).click()
  await expect(page.getByRole('img', { name: /CPU 使用率最近 12 小时趋势/ })).toBeVisible()
  await page.getByRole('button', { name: '下一页', exact: true }).click()
  await expect(page.getByText(/第\s*21–40\s*条/)).toBeVisible()
  await page.getByRole('button', { name: /按CPU 均值排序/ }).click()
  await expect(page.locator('th[aria-sort="descending"]').filter({ hasText: 'CPU 均值' })).toHaveCount(1)
  await page.getByRole('combobox', { name: '按托管状态筛选' }).selectOption('unmanaged')
  await expect(tableRegion.locator('tbody')).not.toContainText('已托管')
  await expect(tableRegion.locator('tbody')).toContainText('未托管')

  await page.goto('/admin/vms?scenario=empty')
  await expect(page.getByRole('heading', { name: '暂无虚拟机记录' })).toBeVisible()
  await page.goto('/admin/vms?scenario=error')
  await expect(page.getByRole('alert')).toContainText('无法加载虚拟机清单')
  await page.getByRole('button', { name: '重新加载', exact: true }).click()
  await expect(page.getByRole('heading', { name: '虚拟机总览' })).toBeVisible()
  await expect(tableRegion.locator('tbody tr')).toHaveCount(20)
  await page.goto('/admin/vms?scenario=loading')
  await expect(page.locator('.skeleton-shimmer').first()).toBeVisible()
  expect(runtimeErrors).toEqual([])
})

test('旧版 URL 与完整控制台对照入口保持可用', async ({ page }) => {
  await page.route('**/api/me', (route) => route.fulfill({
    status: 401,
    contentType: 'application/json',
    body: JSON.stringify({ error: 'prototype unauthenticated' }),
  }))

  await page.goto('/security-groups')
  await expect(page).toHaveURL(/\/legacy\.html\?path=%2Fsecurity-groups$/)
  await expect(page.locator('.brand-title')).toContainText('NetUnion')
  await expect(page.locator('#login-btn')).toBeVisible()
  await capture(page, '18-legacy-console')

  await page.goto('/legacy.html?path=%2Fssh-keys')
  await expect(page.locator('.brand-title')).toContainText('NetUnion')
  await expect(page.locator('#app')).not.toBeEmpty()
})

test('深浅主题持久化与 390px 移动端四页布局', async ({ page }) => {
  const runtimeErrors = collectRuntimeErrors(page)

  await page.goto('/vms')
  await expect(page.locator('a[href="/vms/4201"]:visible').first()).toBeVisible()
  await page.getByRole('button', { name: '切换深色主题' }).click()
  await expect(page.locator('html')).toHaveClass(/dark/)
  await capture(page, '05-vms-dark-desktop')

  await page.goto('/vms/4201')
  await expect(page.getByRole('img', { name: /计算资源趋势/ })).toBeVisible()
  await capture(page, '06-vm-detail-dark-desktop')

  await page.goto('/admin/vms')
  await expect(page.getByRole('heading', { name: '虚拟机总览' })).toBeVisible()
  await capture(page, '07-admin-vms-dark-desktop')
  await page.reload()
  await expect(page.locator('html')).toHaveClass(/dark/)

  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: '切换浅色主题' }).click()
  await expect(page.locator('html')).not.toHaveClass(/dark/)
  await expectNoDocumentOverflow(page)
  await capture(page, '11-admin-vms-light-mobile')

  await page.goto('/vms')
  await expect(page.locator('a[href="/vms/4201"]:visible').first()).toBeVisible()
  await expectNoDocumentOverflow(page)
  await capture(page, '09-vms-light-mobile')

  await page.goto('/vms/4204')
  await expect(page.getByRole('heading', { name: /western-campus-production-01/ })).toBeVisible()
  await expectNoDocumentOverflow(page)
  await capture(page, '10-vm-detail-light-mobile')

  await page.goto('/login')
  await expect(page.getByRole('heading', { name: /云计算资源/ })).toBeVisible()
  await expectNoDocumentOverflow(page)
  await capture(page, '08-login-light-mobile')
  expect(runtimeErrors).toEqual([])
})
