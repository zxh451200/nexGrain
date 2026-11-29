#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：框架内置 SSO「应用管理」页在 mock 模式下的列表 / 新增 / 密钥轮换。
//   node e2e/sso.mjs --base-url http://localhost:5199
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
    await page.goto(baseUrl + '/system/sso-apps', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1500)
    await dismissDialog(page)

    const title = await page.locator('h1').first().innerText({ timeout: 20000 }).catch(() => '')
    check('页标题「应用管理」', title.trim() === '应用管理', title.trim())
    const header = await page.locator('h1').first().locator('xpath=../p').innerText().catch(() => '')
    check('副标题含「统一登录」', /统一登录/.test(header), header)

    await page.waitForFunction(() => document.querySelectorAll('table tbody tr').length === 3, null, { timeout: 20000 })
    const seedRows = await page.locator('table tbody tr').allInnerTexts()
    check('种子应用 3 条', seedRows.length === 3, 'rows=' + seedRows.length)
    check(
      '种子应用名称齐全',
      ['企业邮箱', 'OA 办公', 'BI 报表'].every((n) => seedRows.some((r) => r.includes(n))),
      seedRows.map((r) => r.split('\n')[0]).join(' | '),
    )
    check('Client ID 以 app_ 开头', seedRows.length > 0 && seedRows.every((r) => /app_[0-9a-z]+/i.test(r)), seedRows.join(' ; ').replace(/\s+/g, ' ').slice(0, 150))

    await page.locator('button:has-text("新增应用")').first().click({ timeout: 15000 })
    // 弹窗退场动画期间页面上可能同时存在多个 [role="dialog"]，按标题文本定位避免 first() 抢占。
    const formDialog = page.locator('[role="dialog"]').filter({ has: page.locator('h2', { hasText: '新增应用' }) })
    await formDialog.waitFor({ timeout: 15000 })
    const formTitle = await formDialog.locator('h2').first().innerText()
    check('新增表单标题「新增应用」', formTitle.trim() === '新增应用', formTitle.trim())

    await formDialog.locator('input[name="name"]').fill('E2E 测试应用')
    await formDialog.locator('textarea[name="redirectUris"]').fill('https://e2e.example.com/oauth/callback')
    await formDialog.locator('button[form="sso-app-form"]').click({ timeout: 15000 })

    await page.waitForSelector('[data-sonner-toast]', { timeout: 15000 })
    const toast = await page.locator('[data-sonner-toast]').first().innerText()
    check('保存成功提示「操作成功」', /操作成功/.test(toast), toast)

    await page.waitForFunction(() => document.querySelectorAll('table tbody tr').length === 4, null, { timeout: 15000 })
    const afterRows = await page.locator('table tbody tr').allInnerTexts()
    check('列表 3 → 4', afterRows.length === 4 && afterRows.some((r) => r.includes('E2E 测试应用')), '3 -> ' + afterRows.length)

    // 新增成功会先弹出「应用密钥」（只显示一次），关闭后再验证密钥轮换。
    const secretDialog = page.locator('[role="dialog"]').filter({ has: page.locator('h2', { hasText: '应用密钥' }) })
    await secretDialog.waitFor({ timeout: 15000 })
    const secretTitle = await secretDialog.locator('h2').first().innerText()
    check('新增后弹出应用密钥', secretTitle.trim() === '应用密钥', secretTitle.trim())
    await secretDialog.locator('button:has-text("我已保存")').click({ timeout: 15000 })
    await secretDialog.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})

    await page.locator('button:has-text("密钥轮换")').first().click({ timeout: 15000 })
    const keyDialog = page.locator('[role="dialog"]').filter({ has: page.locator('h2', { hasText: '签名密钥' }) })
    await keyDialog.waitFor({ timeout: 15000 })
    const keyTitle = await keyDialog.locator('h2').first().innerText()
    check('密钥轮换弹窗标题「签名密钥」', keyTitle.trim() === '签名密钥', keyTitle.trim())

    check('无未捕获 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    await browser.close().catch(() => {})
  }
  finish()
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); process.exit(2) })
