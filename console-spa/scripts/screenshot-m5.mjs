/**
 * M5 平台运营后台真实数据 + 越权截图验收
 *
 * 前置：网关运行于 8088（AI_KERNEL_UI=spa, AI_KERNEL_AUTH_MODE=saas,
 *       平台管理员 root/Platform@2026#Root, 独立 m5-shot.db）
 * 用法：node scripts/screenshot-m5.mjs
 */
import { chromium } from 'playwright-core'
import { mkdirSync, writeFileSync, existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const APP = process.env.APP_BASE || 'http://127.0.0.1:8088'
const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe'
const OUT_DIR = process.env.SHOT_OUT_DIR || 'E:/全ai开发通用架构/evidence/federation/m5/screenshots'
mkdirSync(OUT_DIR, { recursive: true })

const PLAT_USER = 'root'
const PLAT_PASS = 'Platform@2026#Root'

async function main() {
  const browser = await chromium.launch({
    executablePath: CHROME,
    headless: true,
    args: ['--no-sandbox', '--disable-gpu', '--force-device-scale-factor=1']
  })
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1 })
  const page = await context.newPage()

  const pageErrors = []
  const consoleErrors = []
  page.on('pageerror', (err) => pageErrors.push(String(err?.message || err)))
  page.on('console', (msg) => { if (msg.type() === 'error') consoleErrors.push(msg.text().slice(0, 300)) })

  const results = []
  const shot = async (name, waitMs = 1200) => {
    await page.waitForTimeout(waitMs)
    const path = join(OUT_DIR, name)
    await page.screenshot({ path, fullPage: true })
    results.push({ file: name, url: page.url(), pageErrors: [...pageErrors], consoleErrors: [...consoleErrors] })
    console.log(`  ✓ ${name}`)
  }

  // ---------- 1. 平台登录页（未登录） ----------
  console.log('1. 平台登录页')
  await page.goto(`${APP}/#/platform/login`, { waitUntil: 'load', timeout: 30000 })
  await shot('platform-login.png', 1000)

  // ---------- 2. 平台登录 → 运营看板 ----------
  console.log('2. 平台登录 → 运营看板')
  await page.locator('input[placeholder*="平台管理员账号"]').fill(PLAT_USER)
  await page.locator('input[type="password"]').first().fill(PLAT_PASS)
  await page.getByRole('button', { name: /登录平台后台/ }).click()
  await page.waitForTimeout(2500)
  await shot('platform-dashboard.png', 800)

  // ---------- 3. 租户治理列表 ----------
  console.log('3. 租户治理列表')
  await page.goto(`${APP}/#/platform/tenants`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(2000)
  await shot('platform-tenants-list.png', 800)

  // ---------- 4. UI 开通第二个租户 ----------
  console.log('4. 开通第二个租户')
  await page.getByRole('button', { name: /开通租户/ }).click()
  await page.waitForSelector('.el-dialog', { state: 'visible', timeout: 8000 })
  await page.locator('.el-dialog input[placeholder*="演示科技"]').fill('M5生命周期租户')
  await page.getByRole('button', { name: /确认开通/ }).last().click()
  // 等待对话框关闭（或失败时 Escape 兜底）
  try {
    await page.waitForSelector('.el-dialog', { state: 'detached', timeout: 6000 })
  } catch {
    await page.keyboard.press('Escape')
    await page.waitForTimeout(800)
  }
  await page.waitForTimeout(1800)
  await shot('platform-tenants-created.png', 800)

  // ---------- 5. 生命周期操作：停用 → 恢复 → 调套餐 ----------
  console.log('5. 停用/恢复/调套餐')
  await page.keyboard.press('Escape')
  await page.waitForTimeout(500)
  // 停用第一行
  await page.locator('.el-table__row button', { hasText: '停用' }).first().click()
  await page.waitForSelector('.el-message-box', { state: 'visible', timeout: 5000 })
  await page.locator('.el-message-box button', { hasText: '确定' }).first().click()
  await page.waitForTimeout(1500)
  // 恢复
  await page.locator('.el-table__row button', { hasText: '恢复' }).first().click()
  await page.waitForSelector('.el-message-box', { state: 'visible', timeout: 5000 })
  await page.locator('.el-message-box button', { hasText: '确定' }).first().click()
  await page.waitForTimeout(1500)
  // 调套餐（standard）
  await page.locator('.el-table__row button', { hasText: '调套餐' }).first().click()
  await page.locator('.el-dialog:visible', { hasText: '调整租户套餐' }).waitFor({ state: 'visible', timeout: 8000 })
  await page.locator('.el-dialog:visible .el-radio', { hasText: '标准版' }).first().click()
  await page.locator('.el-dialog:visible button', { hasText: '确认调整' }).click()
  await page.waitForTimeout(1800)
  await shot('platform-tenants-actions.png', 800)

  // ---------- 6. 租户详情抽屉 ----------
  console.log('6. 租户详情抽屉')
  await page.locator('.el-table__row button', { hasText: '详情' }).first().click()
  await page.waitForSelector('.el-drawer', { state: 'visible', timeout: 8000 })
  await shot('platform-tenant-detail.png', 1500)
  await page.keyboard.press('Escape')

  // ---------- 7. 套餐 ----------
  console.log('7. 套餐')
  await page.goto(`${APP}/#/platform/plans`, { waitUntil: 'load', timeout: 30000 })
  await shot('platform-plans.png', 1200)

  // ---------- 8. 支付监管 ----------
  console.log('8. 支付监管')
  await page.goto(`${APP}/#/platform/payments`, { waitUntil: 'load', timeout: 30000 })
  await shot('platform-payments.png', 1200)

  // ---------- 9. 平台审计（应见 provision/suspend/resume/set-plan 记录） ----------
  console.log('9. 平台审计')
  await page.goto(`${APP}/#/platform/audit`, { waitUntil: 'load', timeout: 30000 })
  await shot('platform-audit.png', 1500)

  // ---------- 10. 越权A：平台会话访问租户业务视图（应被挡回租户登录页） ----------
  console.log('10. 越权守卫：平台会话 → 租户视图')
  // 清空租户会话（只保留平台会话）
  await page.evaluate(() => {
    localStorage.removeItem('kernel-saas.auth.token')
    localStorage.removeItem('kernel-saas.auth.user')
    localStorage.removeItem('kernel-saas.auth.mode')
  })
  await page.goto(`${APP}/#/overview`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(1200)
  await shot('cross-tenant-guard.png', 800) // 应落在 #/login

  // ---------- 11. 越权B：租户会话访问平台视图（应被挡回平台登录页） ----------
  console.log('11. 越权守卫：租户会话 → 平台视图')
  // 先清平台会话（硬导航确保 store 重新初始化）
  await page.evaluate(() => {
    localStorage.removeItem('kernel-platform.auth.token')
    localStorage.removeItem('kernel-platform.auth.user')
  })
  await page.goto(`${APP}/`, { waitUntil: 'load', timeout: 30000 })
  // 直接 API 登录拿 token 注入租户会话
  let saasToken = ''
  let tenantId = ''
  try {
    await fetch(`${APP}/v1/saas/register`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tenantName: 'M5越权租户', username: 'admin', password: 'Passw0rd!' })
    }).catch(() => {})
    const loginRes = await fetch(`${APP}/v1/saas/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tenantName: 'M5越权租户', username: 'admin', password: 'Passw0rd!' })
    })
    const loginBody = await loginRes.json()
    const data = loginBody.data || loginBody
    saasToken = data.token
    tenantId = data.tenantId
    console.log('  saas login ok, token len:', saasToken.length, 'tenantId:', tenantId)
  } catch (e) { console.log('saas inject warn:', e.message) }
  // 注入租户会话到 localStorage
  await page.evaluate(({ tk, tid }) => {
    localStorage.setItem('kernel-saas.auth.token', tk)
    localStorage.setItem('kernel-saas.auth.mode', 'saas')
    localStorage.setItem('kernel-saas.auth.user', JSON.stringify({ tenantName: 'M5越权租户', username: 'admin', role: 'admin', tenantId: tid }))
  }, { tk: saasToken, tid: tenantId })
  // 硬导航到平台分区——应被守卫挡回 platform-login
  await page.goto(`${APP}/#/platform/tenants`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(1500)
  await shot('cross-platform-guard.png', 800) // 应落在 #/platform/login

  // ---------- 12. 租户端视图（已注入租户会话） ----------
  console.log('12. 租户端视图')
  // 硬 reload 让 Pinia store 读取刚注入的 localStorage 会话
  await page.goto(`${APP}/`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(800)
  await page.goto(`${APP}/#/overview`, { waitUntil: 'load', timeout: 30000 })
  await shot('tenant-overview.png', 1500)
  await page.goto(`${APP}/#/subscription`, { waitUntil: 'load', timeout: 30000 })
  await shot('tenant-subscription.png', 1500)

  await browser.close()

  // ---------- 索引 ----------
  const index = {
    generatedAt: new Date().toISOString(),
    gateway: APP,
    totalPages: results.length,
    pages: results,
    summary: {
      pagesWithPageErrors: results.filter((r) => r.pageErrors.length > 0).length,
      pagesWithConsoleErrors: results.filter((r) => r.consoleErrors.length > 0).length
    }
  }
  writeFileSync(join(OUT_DIR, 'm5-screenshot-index.json'), JSON.stringify(index, null, 2), 'utf8')

  console.log(`\nDONE: ${results.length} screenshots -> ${OUT_DIR}`)
  console.log(`pageErrors total: ${pageErrors.length}`)
  console.log(`consoleErrors total: ${consoleErrors.length}`)
}

main().catch((err) => { console.error('FATAL:', err); process.exit(1) })
