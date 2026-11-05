/**
 * M5 收尾真实截图（m5-closeout-contract）
 * - 运营看板新收入四列（mrr/recognized/pending/refunded）
 * - 租户治理调配额对话框真实提交
 * - domain-map 归一化（无告警条 + low/medium/high）
 * - 平台审计写操作留痕
 * - 租户端总览 + 越权复核
 */
import { chromium } from 'playwright-core'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const APP = process.env.APP_BASE || 'http://127.0.0.1:8088'
const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe'
const OUT_DIR = process.env.SHOT_OUT_DIR || 'E:/全ai开发通用架构/evidence/federation/m5-closeout/screenshots'
mkdirSync(OUT_DIR, { recursive: true })

const PLAT_USER = 'root'
const PLAT_PASS = 'Closeout#Root2026'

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
    await page.screenshot({ path: join(OUT_DIR, name), fullPage: true })
    results.push({ file: name, url: page.url(), pageErrors: [...pageErrors], consoleErrors: [...consoleErrors] })
    console.log(`  ✓ ${name}`)
  }

  // ---------- 1. 平台登录页 ----------
  console.log('1. 平台登录页')
  await page.goto(`${APP}/#/platform/login`, { waitUntil: 'load', timeout: 30000 })
  await shot('closeout-platform-login.png', 1000)

  // ---------- 2. 平台登录 → 开通 2 租户 + 调套餐 ----------
  console.log('2. 登录 → 开通 2 租户 + 调套餐')
  await page.locator('input[placeholder*="平台管理员账号"]').fill(PLAT_USER)
  await page.locator('input[type="password"]').first().fill(PLAT_PASS)
  await page.getByRole('button', { name: /登录平台后台/ }).click()
  await page.waitForTimeout(2500)

  // 去租户治理
  await page.goto(`${APP}/#/platform/tenants`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(1500)

  // 开通租户 A
  await page.getByRole('button', { name: /开通租户/ }).click()
  await page.waitForSelector('.el-dialog', { state: 'visible', timeout: 8000 })
  await page.locator('.el-dialog input[placeholder*="演示科技"]').fill('收尾租户甲')
  // 填合规管理员密码（后端密码策略：≥10位+大小写+数字+符号）
  await page.locator('.el-dialog input[placeholder*="可选，默认 admin"]').fill('admin')
  await page.locator('.el-dialog input[type="password"]').first().fill('Closeout#Admin2026')
  await page.locator('.el-dialog button', { hasText: '确认开通' }).last().click()
  try { await page.waitForSelector('.el-dialog:visible', { state: 'hidden', timeout: 6000 }) } catch { await page.keyboard.press('Escape') }
  await page.waitForTimeout(1500)

  // 开通租户 B
  await page.getByRole('button', { name: /开通租户/ }).click()
  await page.waitForSelector('.el-dialog:visible', { state: 'visible', timeout: 8000 })
  await page.locator('.el-dialog:visible input[placeholder*="演示科技"]').fill('收尾租户乙')
  await page.locator('.el-dialog:visible input[placeholder*="可选，默认 admin"]').fill('admin')
  await page.locator('.el-dialog:visible input[type="password"]').first().fill('Closeout#Admin2026')
  await page.locator('.el-dialog:visible button', { hasText: '确认开通' }).click()
  try { await page.waitForSelector('.el-dialog:visible', { state: 'hidden', timeout: 6000 }) } catch { await page.keyboard.press('Escape') }
  await page.waitForTimeout(1500)

  // 对第一行（收尾租户甲）调套餐为 standard
  await page.locator('.el-table__row button', { hasText: '调套餐' }).first().click()
  await page.locator('.el-dialog:visible', { hasText: '调整租户套餐' }).waitFor({ state: 'visible', timeout: 8000 })
  await page.locator('.el-dialog:visible .el-radio', { hasText: '标准版' }).first().click()
  await page.locator('.el-dialog:visible button', { hasText: '确认调整' }).click()
  await page.waitForTimeout(2000)

  // ---------- 3. 运营看板（新收入四列） ----------
  console.log('3. 运营看板')
  await page.goto(`${APP}/#/platform/dashboard`, { waitUntil: 'load', timeout: 30000 })
  await shot('closeout-dashboard.png', 2000)

  // ---------- 4. 租户治理列表（五件套） ----------
  console.log('4. 租户治理列表')
  await page.goto(`${APP}/#/platform/tenants`, { waitUntil: 'load', timeout: 30000 })
  await shot('closeout-tenants-list.png', 1500)

  // ---------- 5. 调配额对话框真实提交 ----------
  console.log('5. 调配额对话框')
  await page.locator('.el-table__row button', { hasText: '调配额' }).first().click()
  await page.locator('.el-dialog:visible', { hasText: '调整租户配额' }).waitFor({ state: 'visible', timeout: 8000 })
  await shot('closeout-quota-dialog-open.png', 800)
  // 填表单：limit 输入框
  await page.locator('.el-dialog:visible .el-input-number input').fill('500')
  // resource 选第一个
  await page.locator('.el-dialog:visible .el-select').first().click()
  await page.waitForTimeout(400)
  await page.locator('.el-select-dropdown__item', { hasText: '月度任务包数' }).first().click()
  await page.waitForTimeout(300)
  // period 默认 monthly
  await page.locator('.el-dialog:visible button', { hasText: '确认调整' }).click()
  await page.waitForTimeout(2000)
  await shot('closeout-quota-submitted.png', 1000)

  // ---------- 6. 平台审计（写操作留痕） ----------
  console.log('6. 平台审计')
  await page.goto(`${APP}/#/platform/audit`, { waitUntil: 'load', timeout: 30000 })
  await shot('closeout-audit.png', 1500)

  // ---------- 7. 租户端回归 + domain-map + 越权复核 ----------
  console.log('7. 租户端回归')
  // 清平台会话，注入租户会话
  await page.evaluate(() => {
    localStorage.removeItem('kernel-platform.auth.token')
    localStorage.removeItem('kernel-platform.auth.user')
  })
  await page.goto(`${APP}/`, { waitUntil: 'load', timeout: 30000 })
  let saasToken = '', tenantId = ''
  try {
    await fetch(`${APP}/v1/saas/register`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tenantName: '收尾回归租户', username: 'admin', password: 'Closeout#Admin2026' })
    }).catch(() => {})
    const lr = await (await fetch(`${APP}/v1/saas/login`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tenantName: '收尾回归租户', username: 'admin', password: 'Closeout#Admin2026' })
    })).json()
    const d = lr.data || lr
    saasToken = d.token; tenantId = d.tenantId
  } catch (e) { console.log('saas inject warn:', e.message) }
  await page.evaluate(({ tk, tid }) => {
    localStorage.setItem('kernel-saas.auth.token', tk)
    localStorage.setItem('kernel-saas.auth.mode', 'saas')
    localStorage.setItem('kernel-saas.auth.user', JSON.stringify({ tenantName: '收尾回归租户', username: 'admin', role: 'admin', tenantId: tid }))
  }, { tk: saasToken, tid: tenantId })
  await page.goto(`${APP}/`, { waitUntil: 'load', timeout: 30000 })
  await page.goto(`${APP}/#/overview`, { waitUntil: 'load', timeout: 30000 })
  await shot('closeout-tenant-overview.png', 2000)
  // domain-map（租户会话下，归一化 + 无告警条）
  await page.goto(`${APP}/#/domain-map`, { waitUntil: 'load', timeout: 30000 })
  await shot('closeout-domain-map.png', 2500)
  // 越权复核：租户会话访问平台视图应挡回
  await page.goto(`${APP}/#/platform/tenants`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(1000)
  await shot('closeout-cross-guard.png', 800)

  await browser.close()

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
  writeFileSync(join(OUT_DIR, 'm5-closeout-index.json'), JSON.stringify(index, null, 2), 'utf8')
  console.log(`\nDONE: ${results.length} screenshots -> ${OUT_DIR}`)
  console.log(`pageErrors total: ${pageErrors.length}`)
  console.log(`consoleErrors total: ${consoleErrors.length}`)
}

main().catch((err) => { console.error('FATAL:', err); process.exit(1) })
