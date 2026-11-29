#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：calib 页「参考项目与周期」只读模板走 mock 桩。
//   node e2e/calib.mjs --base-url http://localhost:5199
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
    await page.goto(baseUrl + '/calib', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1500)
    await dismissDialog(page)
    await page.waitForSelector('button[aria-label="参考项目与周期"]', { timeout: 20000 })
    await page.locator('button[aria-label="参考项目与周期"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.waitForTimeout(900)
    const dlg = page.locator('[role="dialog"]').last()
    const text = (await dlg.innerText()).replace(/\s+/g, ' ')
    check('弹窗标题为参考项目与周期', /参考项目与周期/.test(text), text.slice(0, 80))
    check('列出防雷接地参考项目', /防雷接地电阻检测/.test(text), '')
    check('列出计量溯源参考项目', /计量标准器溯源/.test(text), '')
    check('列出温度仪表参考项目', /测温电缆/.test(text), '')
    check('以「待确认」标注属地确认状态', /待确认/.test(text), '')
    check('展示参考依据口径', /GB\/T 26882|JJG 539|JJF 1033/.test(text), '')
    const rows = await dlg.locator('div.divide-y > div').count()
    check('参考模板共 8 条', rows === 8, 'rows=' + rows)
    check('无未捕获 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    await browser.close().catch(() => {})
  }
  finish()
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); process.exit(2) })
