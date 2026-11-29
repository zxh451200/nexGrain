#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：docseal 页「电子单证存证」台账 + 留痕链弹窗走 mock 桩。
//   node e2e/docseal.mjs --base-url http://localhost:5199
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

async function main() {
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
  try {
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(2500)
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]')
    await page.waitForTimeout(4000)
    check('登录', /dashboard/.test(page.url()), page.url())

    await page.goto(baseUrl + '/docseal', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1500)
    await dismissDialog(page)
    await page.waitForSelector('button[aria-label="查看留痕链"]', { timeout: 20000 })
    const body = await page.locator('body').innerText()
    check('单证台账有真实数据', /pesticide/.test(body) && /quality/.test(body), body.replace(/\s+/g, ' ').slice(0, 120))
    check('展示链自洽徽标', /链自洽/.test(body))
    check('台账展示签名状态', /SM2 有效/.test(body) && /未签名/.test(body), body.replace(/\s+/g, ' ').slice(0, 160))

    await page.click('button[aria-label="查看留痕链"]', { timeout: 15000 })
    await page.waitForTimeout(1200)
    const dlg = page.locator('[role="dialog"]')
    check('留痕链弹窗打开', await dlg.count() > 0)
    const dtxt = await dlg.innerText()
    check('留痕链自洽校验通过', /校验通过/.test(dtxt), dtxt.replace(/\s+/g, ' ').slice(0, 80))
    check('弹窗展示留痕口径', /留痕口径/.test(dtxt))
    check('弹窗展示签名覆盖', /已签名 3\/3/.test(dtxt) && /SM2 有效/.test(dtxt), dtxt.replace(/\s+/g, ' ').slice(0, 120))
    check('无未捕获 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    await browser.close().catch(() => {})
  }
  const failed = results.filter((x) => !x).length
  console.log((failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过'))
  process.exit(failed ? 1 : 0)
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); process.exit(2) })
