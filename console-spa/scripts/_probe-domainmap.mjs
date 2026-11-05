// 快速探测 domain-map 页渲染状态
import { chromium } from 'playwright-core'

const GATEWAY = 'http://127.0.0.1:8088'
const APP = 'http://127.0.0.1:5173'
const CHROME = 'C:/Program Files/Google/Chrome/Application/chrome.exe'

const res = await fetch(`${GATEWAY}/v1/auth/login`, {
  method: 'POST', headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ subject: '本地开发者' })
})
const body = await res.json()
const session = (body.data || body)

const browser = await chromium.launch({ executablePath: CHROME, headless: true, args: ['--no-sandbox', '--disable-gpu'] })
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } })
await context.addInitScript(({ tk, md, usr }) => {
  localStorage.setItem('kernel-saas.auth.token', tk)
  localStorage.setItem('kernel-saas.auth.mode', md)
  localStorage.setItem('kernel-saas.auth.user', usr)
}, { tk: session.token, md: 'local', usr: JSON.stringify({ mode: 'local', subject: session.subject, roles: session.roles }) })
const page = await context.newPage()
const errs = []
page.on('pageerror', (e) => errs.push(String(e)))
page.on('console', (m) => { if (m.type() === 'error') errs.push(m.text().slice(0, 200)) })

await page.goto(`${APP}/#/domain-map`, { waitUntil: 'load', timeout: 30000 })
await page.waitForTimeout(3000)
console.log('=== 页面文本 ===')
console.log((await page.evaluate(() => document.body.innerText)).slice(0, 1000))
console.log('=== canvas 数量 ===', await page.locator('canvas').count())
console.log('=== errors ===', JSON.stringify(errs, null, 2))
await page.screenshot({ path: 'E:/全ai开发通用架构/evidence/federation/stage-1-3/screenshots/_probe-domainmap.png', fullPage: true })
await browser.close()
