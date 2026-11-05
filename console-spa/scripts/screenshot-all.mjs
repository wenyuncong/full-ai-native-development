/**
 * 全量前端截图验收脚本（本机 Chrome + playwright-core）
 *
 * 用法：
 *   node scripts/screenshot-all.mjs
 *
 * 流程：
 *   1. 通过网关真实 API 登录（local / saas），获取真实令牌
 *   2. 以 addInitScript 注入会话（localStorage），逐页全屏截图
 *   3. 采集每页 pageerror / console error，写入结构化索引
 *   4. 探测每页主数据端点，标记数据是否非空
 *   5. 输出到 evidence/federation/stage-1-3/screenshots/
 */
import { chromium } from 'playwright-core'
import { mkdirSync, writeFileSync, readFileSync, existsSync } from 'node:fs'
import { join } from 'node:path'

const GATEWAY = process.env.GATEWAY_BASE || 'http://127.0.0.1:8088'
const APP = process.env.APP_BASE || 'http://127.0.0.1:5173'
const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe'
const OUT_DIR = process.env.SHOT_OUT_DIR || 'E:/全ai开发通用架构/evidence/federation/stage-1-3/screenshots'

mkdirSync(OUT_DIR, { recursive: true })

// ---------- 真实 API 登录 ----------
async function apiJson(path, opts = {}) {
  const res = await fetch(`${GATEWAY}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
    ...opts
  })
  const text = await res.text()
  let body = null
  try { body = JSON.parse(text) } catch { body = { raw: text } }
  if (!res.ok) throw new Error(`${path} => HTTP ${res.status}: ${text.slice(0, 200)}`)
  return body && body.data !== undefined ? body.data : body
}

async function loginLocal() {
  const data = await apiJson('/v1/auth/login', { method: 'POST', body: JSON.stringify({ subject: '本地开发者' }) })
  return { token: data.token, mode: 'local', subject: data.subject, roles: data.roles || ['developer'] }
}

async function loginSaas() {
  const data = await apiJson('/v1/saas/login', {
    method: 'POST',
    body: JSON.stringify({ tenantName: '演示科技', username: 'admin', password: 'Passw0rd!' })
  })
  return {
    token: data.token, mode: 'saas',
    tenantId: data.tenantId, tenantName: data.tenantName,
    username: data.username, role: data.role
  }
}

// ---------- 数据源探测（判断页面是否真实数据非空，需带令牌） ----------
async function probeNonEmpty(endpoints, token) {
  const result = {}
  for (const [label, path] of Object.entries(endpoints)) {
    try {
      const res = await fetch(`${GATEWAY}${path}`, { headers: token ? { Authorization: `Bearer ${token}` } : {} })
      if (!res.ok) { result[label] = { status: res.status, nonEmpty: false }; continue }
      const body = await res.json()
      const data = body?.data !== undefined ? body.data : body
      let nonEmpty = false
      let count = null
      if (Array.isArray(data)) {
        nonEmpty = data.length > 0
        count = data.length
      } else if (Array.isArray(data?.items)) {
        nonEmpty = data.items.length > 0
        count = data.items.length
      } else if (Array.isArray(data?.sources)) {
        nonEmpty = data.sources.length > 0
        count = data.sources.length
      } else if (data && typeof data === 'object') {
        nonEmpty = Object.keys(data).length > 0
      }
      result[label] = { status: 200, nonEmpty, count }
    } catch (err) {
      result[label] = { error: err.message, nonEmpty: false }
    }
  }
  return result
}

const PAGES = {
  overview: { route: 'overview', title: '总览仪表盘', dataEndpoints: { project: '/v1/project-map', gov: '/v1/governance/status' } },
  missions: { route: 'missions', title: '任务', dataEndpoints: { missions: '/v1/missions' } },
  scheduler: { route: 'scheduler', title: '调度', dataEndpoints: { missions: '/v1/missions' } },
  approvals: { route: 'approvals', title: '审批', dataEndpoints: { missions: '/v1/missions' } },
  audit: { route: 'audit', title: '审计链', dataEndpoints: { audit: '/v1/audit?limit=100', chain: '/v1/audit/chain' } },
  taskpack: { route: 'taskpack', title: '任务包', dataEndpoints: { list: '/v1/taskpack', templates: '/v1/taskpack/templates' } },
  'domain-map': { route: 'domain-map', title: '领域地图', dataEndpoints: { map: '/v1/taskpack/domain-map' } },
  scorecards: { route: 'scorecards', title: '评分卡', dataEndpoints: { chain: '/v1/audit/chain', missions: '/v1/missions', gov: '/v1/governance/status', hosts: '/v1/hosts', assets: '/v1/assets/sources' } },
  hosts: { route: 'hosts', title: 'Host', dataEndpoints: { hosts: '/v1/hosts' } },
  assets: { route: 'assets', title: '资产来源', dataEndpoints: { assets: '/v1/assets/sources' } }
}

const SAAS_EXTRA = {
  tenants: { route: 'tenants', title: '租户管理', dataEndpoints: { tenant: '/v1/saas/tenant', status: '/v1/saas/status' } },
  users: { route: 'users', title: '用户管理', dataEndpoints: { users: '/v1/saas/users?page=1&pageSize=20' } },
  subscription: { route: 'subscription', title: '订阅管理', dataEndpoints: { sub: '/v1/saas/subscription', plans: '/v1/saas/plans' } },
  billing: { route: 'billing', title: '计费与支付', dataEndpoints: { payments: '/v1/saas/payments?page=1&pageSize=20' } },
  quota: { route: 'quota', title: '用量与配额', dataEndpoints: { quotas: '/v1/saas/quotas', usage: '/v1/saas/usage' } }
}

async function shotPage(page, session, key, def) {
  const shotName = `${session.mode}-${key}.png`
  const shotPath = join(OUT_DIR, shotName)
  const errors = []
  const consoleErrors = []
  page.removeAllListeners('pageerror')
  page.removeAllListeners('console')
  page.on('pageerror', (err) => errors.push(String(err?.message || err)))
  page.on('console', (msg) => {
    if (msg.type() === 'error') consoleErrors.push(msg.text().slice(0, 300))
  })

  await page.goto(`${APP}/#/${def.route}`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(1400)
  await page.screenshot({ path: shotPath, fullPage: true })
  const probe = await probeNonEmpty(def.dataEndpoints, session.token)
  const pageText = (await page.evaluate(() => document.body.innerText)).slice(0, 300)

  return {
    file: shotName,
    title: def.title,
    route: `#/${def.route}`,
    mode: session.mode,
    pageErrors: errors,
    consoleErrors,
    dataProbe: probe,
    snippet: pageText
  }
}

async function runMode(browser, session, pages, modeLabel) {
  const context = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 1
  })
  const userJson = JSON.stringify(session.user)
  await context.addInitScript(({ tk, md, usr }) => {
    localStorage.setItem('kernel-saas.auth.token', tk)
    localStorage.setItem('kernel-saas.auth.mode', md)
    localStorage.setItem('kernel-saas.auth.user', usr)
  }, { tk: session.token, md: session.mode, usr: userJson })

  const page = await context.newPage()
  const results = []
  for (const [key, def] of Object.entries(pages)) {
    results.push(await shotPage(page, session, key, def))
    console.log(`[${modeLabel}] ${key} done`)
  }
  await context.close()
  return results
}

// ---------- 故障容错截图：拦截 /v1/missions 返回 500 ----------
async function shotFault(browser, session) {
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const userJson = JSON.stringify(session.user)
  await context.addInitScript(({ tk, md, usr }) => {
    localStorage.setItem('kernel-saas.auth.token', tk)
    localStorage.setItem('kernel-saas.auth.mode', md)
    localStorage.setItem('kernel-saas.auth.user', usr)
  }, { tk: session.token, md: session.mode, usr: userJson })
  const page = await context.newPage()
  await page.route('**/v1/missions*', (route) =>
    route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ message: '模拟单端点故障 HTTP 500' }) })
  )
  await page.goto(`${APP}/#/missions`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(1400)
  const shotPath = join(OUT_DIR, `fault-missions-500-${session.mode}.png`)
  await page.screenshot({ path: shotPath, fullPage: true })
  await context.close()
  return { file: `fault-missions-500-${session.mode}.png`, mode: session.mode, note: '拦截 /v1/missions 返回 HTTP 500，验证错误态与重试按钮', pageErrors: [], consoleErrors: [], dataProbe: {} }
}

// ---------- 未登录登录页独立截图 ----------
async function shotLogin(browser) {
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } })
  const page = await context.newPage()
  const errors = []
  const consoleErrors = []
  page.on('pageerror', (err) => errors.push(String(err?.message || err)))
  page.on('console', (msg) => { if (msg.type() === 'error') consoleErrors.push(msg.text().slice(0, 300)) })
  await page.goto(`${APP}/#/login`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(1200)
  const shotPath = join(OUT_DIR, 'login.png')
  await page.screenshot({ path: shotPath, fullPage: true })
  await context.close()
  return { file: 'login.png', title: '登录页（未登录）', route: '#/login', mode: 'anonymous', pageErrors: errors, consoleErrors, dataProbe: {} }
}

async function main() {
  const modeFilter = (process.env.MODE || 'all').toLowerCase()
  const doLocal = modeFilter === 'all' || modeFilter === 'local'
  const doSaas = modeFilter === 'all' || modeFilter === 'saas'
  const local = doLocal ? await loginLocal() : null
  const saas = doSaas ? await loginSaas() : null
  if (local) local.user = { mode: 'local', subject: local.subject, roles: local.roles }
  if (saas) saas.user = { mode: 'saas', tenantId: saas.tenantId, tenantName: saas.tenantName, username: saas.username, role: saas.role }

  const browser = await chromium.launch({
    executablePath: CHROME,
    headless: true,
    args: ['--no-sandbox', '--disable-gpu', '--force-device-scale-factor=1']
  })

  const localPages = { ...PAGES }
  const saasPages = { ...PAGES, ...SAAS_EXTRA }

  const results = []
  results.push(await shotLogin(browser))
  if (doLocal) {
    const localResults = await runMode(browser, local, localPages, 'local')
    results.push(...localResults)
  }
  if (doSaas) {
    const saasResults = await runMode(browser, saas, saasPages, 'saas')
    results.push(...saasResults)
  }
  if (doLocal) {
    results.push(await shotFault(browser, local))
  }

  await browser.close()

  // 合并历史索引（多次模式运行结果合并，按文件名去重）
  let existingPages = []
  try {
    const idxFile = join(OUT_DIR, 'screenshot-index.json')
    if (existsSync(idxFile)) existingPages = JSON.parse(readFileSync(idxFile, 'utf8')).pages || []
  } catch { existingPages = [] }
  const merged = {}
  for (const r of existingPages) merged[r.file] = r
  for (const r of results) merged[r.file] = r
  const allPages = Object.values(merged)

  const failed = allPages.filter((r) => (r.pageErrors || []).length > 0 || (r.consoleErrors || []).length > 0)
  const index = {
    generatedAt: new Date().toISOString(),
    gateway: GATEWAY,
    app: APP,
    totalPages: allPages.length,
    pages: allPages,
    summary: {
      pagesWithJsErrors: failed.length,
      failedPages: failed.map((f) => f.file)
    }
  }
  writeFileSync(join(OUT_DIR, 'screenshot-index.json'), JSON.stringify(index, null, 2), 'utf8')

  let md = `# 前端截图验收索引\n\n- 生成时间：${index.generatedAt}\n- 网关：${GATEWAY} · 应用：${APP}\n- 页面总数：${allPages.length}，JS 报错页面：${failed.length}\n\n| 文件 | 页面 | 模式 | pageErrors | consoleErrors | 数据非空 |\n|---|---|---|---|---|---|\n`
  for (const r of allPages) {
    const nonEmptyKeys = Object.entries(r.dataProbe || {}).filter(([, v]) => v.nonEmpty).map(([k]) => k)
    const nonEmptyText = nonEmptyKeys.length ? nonEmptyKeys.join('、') : '无'
    md += `| ${r.file} | ${r.title} | ${r.mode} | ${(r.pageErrors || []).length} | ${(r.consoleErrors || []).length} | ${nonEmptyText} |\n`
  }
  md += `\n## 故障容错截图\n\n`
  md += `- fault-missions-500-*.png：拦截 /v1/missions 返回 HTTP 500，验证错误态与重试按钮\n`
  writeFileSync(join(OUT_DIR, 'screenshot-index.md'), md, 'utf8')

  console.log(`\nDONE: ${results.length} pages this run (index total ${allPages.length}) -> ${OUT_DIR}`)
  console.log(`本次 JS 错误页面: ${failed.filter((f) => results.some((r) => r.file === f.file)).length}`)
}

main().catch((err) => {
  console.error('FATAL:', err)
  process.exit(1)
})
