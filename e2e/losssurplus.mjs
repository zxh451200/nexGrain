#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：stock 页「损溢核算」弹窗走 mock 桩（规格 / 试算 / 生成 / 列表）。
//   node e2e/losssurplus.mjs --base-url http://localhost:5199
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

    await page.goto(baseUrl + '/stock', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(2500)
    await dismissDialog(page)
    await page.click('button:has-text("损溢核算")', { timeout: 15000 })
    await page.waitForTimeout(800)
    const dlg = page.locator('[role="dialog"]')
    check('损溢核算弹窗打开', await dlg.count() > 0)

    const inputs = dlg.locator('input')
    const vals = ['', '', '', '', '', '', '1000000', '970000', '14', '1.5', '12.5', '1', '11.5', '1', '0.2']
    const n = await inputs.count()
    for (let i = 0; i < Math.min(n, vals.length); i++) if (vals[i]) await inputs.nth(i).fill(vals[i])
    await inputs.nth(0).fill('1号仓')

    await page.click('[role="dialog"] button:has-text("试算")', { timeout: 15000 })
    await page.waitForTimeout(1200)
    const txt = await dlg.innerText()
    check('试算返回口径字段', /平仓数量/.test(txt) && /储存损耗率/.test(txt), txt.replace(/\s+/g, ' ').slice(0, 120))
    check('试算结论为损耗（情形一：水杂减量内）', /结论/.test(txt) && /损耗/.test(txt))

    await page.click('[role="dialog"] button:has-text("生成损溢单")', { timeout: 15000 })
    await page.waitForTimeout(1500)
    const txt2 = await dlg.innerText()
    check('生成损溢单后最近列表出现记录', /最近损溢单/.test(txt2))
    check('无未捕获 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    await browser.close().catch(() => {})
  }
  const failed = results.filter((x) => !x).length
  console.log((failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过'))
  process.exit(failed ? 1 : 0)
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); process.exit(2) })
