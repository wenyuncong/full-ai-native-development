/**
 * taskpack 真实 API 截图验收（后端就绪后运行）
 *
 * 前置：网关运行于 8088（AI_KERNEL_AUTH_MODE=local），dev server 运行于 5173（proxy→8088）
 * 用法：node scripts/screenshot-taskpack-real.mjs
 *
 * 流程：
 *   1. local 软鉴权登录（真实 API）
 *   2. #/taskpack：输入真实目标 + 选模板 → 生成 → 截九段详情
 *   3. 截任务包列表（含新增行）
 *   4. 编辑补全（PUT）并截图证明可保存（捕获 PUT 响应码）
 *   5. #/domain-map、#/scorecards、#/overview 真实数据截图
 *   6. 全流程 pageErrors / consoleErrors 采集，合并入 screenshot-index
 */
import { chromium } from 'playwright-core'
import { mkdirSync, writeFileSync, readFileSync, existsSync } from 'node:fs'
import { join } from 'node:path'

const GATEWAY = process.env.GATEWAY_BASE || 'http://127.0.0.1:8088'
const APP = process.env.APP_BASE || 'http://127.0.0.1:5173'
const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe'
const OUT_DIR = process.env.SHOT_OUT_DIR || 'E:/全ai开发通用架构/evidence/federation/stage-1-3/screenshots'
const GOAL = '为 SaaS 后台提供租户用量月度聚合能力'

mkdirSync(OUT_DIR, { recursive: true })

async function loginLocal() {
  const res = await fetch(`${GATEWAY}/v1/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ subject: '本地开发者' })
  })
  const body = await res.json()
  if (!res.ok) throw new Error(`login failed: HTTP ${res.status} ${JSON.stringify(body)}`)
  return body.data || body
}

async function main() {
  const session = await loginLocal()
  session.user = { mode: 'local', subject: session.subject, roles: session.roles || ['developer'] }

  const browser = await chromium.launch({
    executablePath: CHROME,
    headless: true,
    args: ['--no-sandbox', '--disable-gpu', '--force-device-scale-factor=1']
  })
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1 })
  await context.addInitScript(({ tk, md, usr }) => {
    localStorage.setItem('kernel-saas.auth.token', tk)
    localStorage.setItem('kernel-saas.auth.mode', md)
    localStorage.setItem('kernel-saas.auth.user', usr)
  }, { tk: session.token, md: session.mode, usr: JSON.stringify(session.user) })

  const page = await context.newPage()
  const pageErrors = []
  const consoleErrors = []
  const putResponses = []
  page.on('pageerror', (err) => pageErrors.push(String(err?.message || err)))
  page.on('console', (msg) => { if (msg.type() === 'error') consoleErrors.push(msg.text().slice(0, 300)) })
  page.on('response', (resp) => {
    if (resp.url().includes('/v1/taskpack/') && resp.request().method() === 'PUT') {
      putResponses.push({ status: resp.status(), url: resp.url() })
    }
  })

  const results = []
  const shot = async (name, waitMs = 1200) => {
    await page.waitForTimeout(waitMs)
    const path = join(OUT_DIR, name)
    await page.screenshot({ path, fullPage: true })
    results.push({ file: name, path, pageErrors: [...pageErrors], consoleErrors: [...consoleErrors], putResponses: [...putResponses] })
    pageErrors.length = 0; consoleErrors.length = 0
  }

  // ---------- 1. 任务包生成 ----------
  await page.goto(`${APP}/#/taskpack`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForTimeout(1000)
  await page.getByPlaceholder('输入一句业务目标').fill(GOAL)
  await page.locator('.el-select').first().click()
  await page.waitForTimeout(400)
  await page.locator('.el-select-dropdown__item', { hasText: '领域服务' }).first().click()
  await page.waitForTimeout(300)
  await page.getByRole('button', { name: /开始生成/ }).click()
  await page.waitForSelector('.el-drawer', { state: 'visible', timeout: 15000 })
  await shot('taskpack-real-detail.png', 1800)
  console.log('九段详情截图完成')

  // ---------- 2. 任务包列表（含新增行） ----------
  await page.keyboard.press('Escape')
  await page.waitForTimeout(1200)
  await page.getByRole('button', { name: /刷新/ }).click()
  await page.waitForTimeout(1600)
  await shot('taskpack-real-list.png', 1000)
  console.log('列表截图完成')

  // ---------- 3. 编辑补全（PUT） ----------
  await page.locator('.el-table__row button', { hasText: '查看' }).first().click()
  await page.waitForSelector('.el-drawer', { state: 'visible', timeout: 15000 })
  await page.waitForTimeout(1200)
  await page.getByRole('button', { name: /编辑补全/ }).click()
  await page.waitForSelector('.el-dialog', { state: 'visible', timeout: 10000 })
  await page.waitForTimeout(600)
  // dialog 内 textarea 顺序：goal, inputs, outputs, nonGoals, acceptance, scenarios, boundaries, risks, tasks
  const nonGoalsTextarea = page.locator('.el-dialog textarea').nth(3)
  const existing = await nonGoalsTextarea.inputValue()
  const parsed = JSON.parse(existing)
  parsed.push('不扩展示例数据导入')
  await nonGoalsTextarea.fill(JSON.stringify(parsed, null, 2))
  await page.getByRole('button', { name: /保存补全/ }).click()
  await page.waitForTimeout(1800)
  await shot('taskpack-real-edit.png', 1000)
  console.log('编辑补全截图完成，PUT 响应:', JSON.stringify(putResponses))

  // 关闭抽屉返回
  await page.keyboard.press('Escape')
  await page.waitForTimeout(800)

  // ---------- 4. 领域地图 ----------
  await page.goto(`${APP}/#/domain-map`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForSelector('canvas', { state: 'attached', timeout: 15000 })
  await shot('domainmap-real.png', 2000)
  console.log('领域地图截图完成')

  // ---------- 5. 评分卡 ----------
  await page.goto(`${APP}/#/scorecards`, { waitUntil: 'load', timeout: 30000 })
  await page.waitForSelector('.score-card', { state: 'attached', timeout: 15000 })
  await shot('scorecards-real.png', 1800)
  console.log('评分卡截图完成')

  // ---------- 6. 总览（确认其余正常） ----------
  await page.goto(`${APP}/#/overview`, { waitUntil: 'load', timeout: 30000 })
  await shot('overview-real.png', 1800)
  console.log('总览截图完成')

  // ---------- 7. 文本取证 ----------
  const taskpackText = (await page.evaluate(() => document.body.innerText)).slice(0, 200)

  await browser.close()

  // ---------- 索引合并 ----------
  let existingPages = []
  try {
    const idxFile = join(OUT_DIR, 'screenshot-index.json')
    if (existsSync(idxFile)) existingPages = JSON.parse(readFileSync(idxFile, 'utf8')).pages || []
  } catch { existingPages = [] }
  const merged = {}
  for (const r of existingPages) merged[r.file] = r
  for (const r of results) merged[r.file] = {
    file: r.file, title: titleOf(r.file), route: routeOf(r.file), mode: 'local',
    pageErrors: r.pageErrors, consoleErrors: r.consoleErrors, dataProbe: {}, putResponses: r.putResponses
  }
  const allPages = Object.values(merged)
  const failed = allPages.filter((r) => (r.pageErrors || []).length > 0)
  const index = {
    generatedAt: new Date().toISOString(),
    gateway: GATEWAY,
    app: APP,
    totalPages: allPages.length,
    pages: allPages,
    summary: { pagesWithJsErrors: failed.length, failedPages: failed.map((f) => f.file) }
  }
  writeFileSync(join(OUT_DIR, 'screenshot-index.json'), JSON.stringify(index, null, 2), 'utf8')

  // 追加索引 markdown 段落
  const mdPath = join(OUT_DIR, 'screenshot-index.md')
  let md = existsSync(mdPath) ? readFileSync(mdPath, 'utf8') : '# 前端截图验收索引\n'
  md += `\n## taskpack 真实 API 截图（后端就绪后）\n\n生成目标：${GOAL}\n\n`
  for (const r of results) {
    md += `- **${r.file}**：pageErrors=${r.pageErrors.length}，consoleErrors=${r.consoleErrors.length}${r.putResponses.length ? `，PUT ${r.putResponses.map((p) => `${p.status}`).join('/')}` : ''}\n`
  }
  writeFileSync(mdPath, md, 'utf8')

  console.log(`\nDONE: ${results.length} real screenshots -> ${OUT_DIR}`)
  console.log(`pageErrors total: ${pageErrors.length}（已按页清零记录，最终汇总见索引）`)
  console.log(`PUT 响应: ${JSON.stringify(putResponses)}`)
}

function titleOf(file) {
  const map = {
    'taskpack-real-detail.png': '任务包生成结果（九段）',
    'taskpack-real-list.png': '任务包列表（含新增行）',
    'taskpack-real-edit.png': '任务包编辑补全（PUT 保存）',
    'domainmap-real.png': '领域/能力地图（真实数据）',
    'scorecards-real.png': '治理评分卡（真实数据）',
    'overview-real.png': '总览仪表盘（回归确认）'
  }
  return map[file] || file
}

function routeOf(file) {
  const map = {
    'taskpack-real-detail.png': '#/taskpack',
    'taskpack-real-list.png': '#/taskpack',
    'taskpack-real-edit.png': '#/taskpack',
    'domainmap-real.png': '#/domain-map',
    'scorecards-real.png': '#/scorecards',
    'overview-real.png': '#/overview'
  }
  return map[file] || ''
}

main().catch((err) => {
  console.error('FATAL:', err)
  process.exit(1)
})
