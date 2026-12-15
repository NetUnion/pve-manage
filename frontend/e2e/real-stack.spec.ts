import { test, expect, type Page } from '@playwright/test'

const appURL = process.env.E2E_BASE_URL ?? ''
const oidcURL = process.env.E2E_REAL_OIDC_URL ?? ''
const expiryAppURL = process.env.E2E_REAL_EXPIRY_BASE_URL ?? ''
const cookieName = process.env.E2E_REAL_COOKIE_NAME ?? ''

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
  expect(session).toBeDefined()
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
