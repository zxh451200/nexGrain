#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：masterdata 页「主数据变更」台账 + 审批 / 生效流转走 mock 桩。
//   node e2e/masterdata.mjs --base-url http://localhost:5199
import { existsSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const webDir = join(root, 'web')
const require = createRequire(join(webDir, 'package.json'))
const args = process.argv.slice(2)
const argOf = (n, d) => { const i = args.indexOf('--' + n); return i >= 0 && args[i + 1] ? args[i + 1] : d }
const baseUrl = argOf('base-url', 'http://localhost:5199').replace(/\/$/, '')

function findChromium() {
  const env = process.env.PLAYWRIGHT_EXECUTABLE || process.env.CHROME_PATH
  if (env && existsSync(env)) return env
  const bases = [process.env.PLAYWRIGHT_BROWSERS_PATH, process.env.LOCALAPPDATA && join(process.env.LOCALAPPDATA, 'ms-playwright')].filter(Boolean)
  for (const b of bases) {
    if (!existsSync(b)) continue
    for (const d of readdirSync(b).filter((x) => x.startsWith('chromium')).sort().reverse()) {
      const p = join(b, d, 'chrome-win64', 'chrome.exe')
      if (existsSync(p)) return p
    }
  }
  return null
}

async function dismissDialog(page) {
  await page.evaluate(() => {
    const dlg = document.querySelector('[role="dialog"]')
    if (!dlg) return
    const btns = Array.from(dlg.querySelectorAll('button'))
    const target = btns.find((b) => (b.textContent || '').includes('已读')) || btns[btns.length - 1]
    if (target) target.click()
  })
  await page.waitForTimeout(800)
}

const results = []
const check = (name, ok, detail = '') => { results.push(ok); console.log((ok ? 'PASS  ' : 'FAIL  ') + name + (detail ? '  — ' + detail : '')) }

async function launch() {
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium')
  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  // 冷启动首个导航在负载下可能 > 默认 30s：放宽导航超时，避免误报 flake。
  page.setDefaultNavigationTimeout(60000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
  await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
  await page.reload({ waitUntil: 'domcontentloaded' })
  await page.waitForTimeout(2500)
  await page.fill('input[name="username"]', 'admin')
  await page.fill('input[name="password"]', 'admin123')
  await page.click('button[type="submit"]')
  await page.waitForTimeout(4000)
  check('登录', /dashboard/.test(page.url()), page.url())
  return { browser, page, errors }
}

function finish() {
  const failed = results.filter((x) => !x).length
  console.log((failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过'))
  process.exit(failed ? 1 : 0)
}

async function main() {
  const { browser, page, errors } = await launch()
  try {
    await page.goto(baseUrl + '/masterdata', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1500)
    await dismissDialog(page)
    await page.waitForSelector('button:has-text("审批通过")', { timeout: 20000 })
    const body = await page.locator('body').innerText()
    check('主数据变更台账有真实数据', /仓房/.test(body) && /品种/.test(body) && /货位/.test(body), body.replace(/\s+/g, ' ').slice(0, 120))
    check('展示多种状态徽标', /草稿/.test(body) && /已生效/.test(body) && /已审批/.test(body))

    const applyBefore = await page.locator('button:has-text("生效应用")').count()
    const draftBefore = await page.locator('button:has-text("审批通过")').count()
    check('草稿记录显示「审批通过」入口', draftBefore >= 1, 'count=' + draftBefore)

    await page.locator('button:has-text("审批通过")').first().click({ timeout: 15000 })
    await page.waitForTimeout(700)
    await page.click('[role="alertdialog"] button:has-text("确定")', { timeout: 15000 })
    await page.waitForSelector('[data-sonner-toast]', { timeout: 15000 })
    const toast = await page.locator('[data-sonner-toast]').first().innerText()
    check('审批通过成功提示', /操作成功/.test(toast), toast)
    await page.waitForFunction((n) => document.querySelectorAll('button').length > 0 && Array.from(document.querySelectorAll('button')).filter((b) => (b.textContent || '').includes('生效应用')).length === n, applyBefore + 1, { timeout: 15000 }).catch(() => {})
    const applyAfter = await page.locator('button:has-text("生效应用")').count()
    check('审批通过后出现「生效应用」入口', applyAfter === applyBefore + 1, applyBefore + ' -> ' + applyAfter)
    check('无未捕获 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    await browser.close().catch(() => {})
  }
  finish()
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); process.exit(2) })