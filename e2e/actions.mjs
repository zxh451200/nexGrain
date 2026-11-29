#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：本轮新拆的细粒度动作权限码对应的页面动作按钮「可见且可用」。
// 覆盖 graincond:collect（模拟采集）/ regreport:send（上报）/ quantity:check（账实比对）三个按钮码。
//   node e2e/actions.mjs --base-url http://localhost:5199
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
const bodyText = (page) => page.evaluate(() => document.body.innerText)

async function main() {
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium：请先 npx playwright install chromium，或设 PLAYWRIGHT_EXECUTABLE')
  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 } })
  // 冷启动首个导航在负载下可能 > 默认 30s：放宽导航/动作超时，避免误报 flake。
  page.setDefaultNavigationTimeout(60000)
  const pageErrors = []
  page.on('pageerror', (e) => pageErrors.push(String(e)))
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

    /* ---------- graincond:collect 模拟采集 ---------- */
    await page.goto(baseUrl + '/graincond', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1600)
    await dismissDialog(page)
    const collectBtn = page.locator('button:has-text("模拟采集")')
    await collectBtn.first().waitFor({ timeout: 20000 }).catch(() => {})
    const collectCount = await collectBtn.count()
    check('粮情页出现「模拟采集」按钮（graincond:collect）', collectCount > 0, 'count=' + collectCount)
    if (collectCount) {
      await collectBtn.first().click({ timeout: 15000 })
      await page.waitForTimeout(1600)
      const t1 = await bodyText(page)
      check('模拟采集触发成功提示', /模拟采集完成/.test(t1), (t1.match(/模拟采集完成[^\n]*/) || [''])[0].slice(0, 80))
    }

    /* ---------- regreport:send 上报 ---------- */
    await page.goto(baseUrl + '/regreport', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1600)
    await dismissDialog(page)
    const sendBtn = page.locator('button[aria-label="上报"]')
    await sendBtn.first().waitFor({ timeout: 20000 }).catch(() => {})
    const sendCount = await sendBtn.count()
    check('监管上报页出现「上报」按钮（regreport:send）', sendCount > 0, 'count=' + sendCount)
    if (sendCount) {
      await sendBtn.first().click({ timeout: 15000 })
      await page.waitForTimeout(1800)
      const t2 = await bodyText(page)
      check('上报动作返回成功提示', /上报成功/.test(t2), (t2.match(/上报成功[^\n]*/) || [''])[0].slice(0, 60))
    }

    /* ---------- quantity:check 账实比对 ---------- */
    await page.goto(baseUrl + '/quantity', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1600)
    await dismissDialog(page)
    const chkBtn = page.locator('button[aria-label="账实比对"]')
    await chkBtn.first().waitFor({ timeout: 20000 }).catch(() => {})
    const chkCount = await chkBtn.count()
    check('数量监测页出现「账实比对」按钮（quantity:check）', chkCount > 0, 'count=' + chkCount)
    if (chkCount) {
      await chkBtn.first().click({ timeout: 15000 })
      await page.waitForTimeout(1200)
      const dlg = await page.evaluate(() => (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '))
      check('账实比对弹窗展示容差与实时预览', /容差（%）/.test(dlg) && /偏差率/.test(dlg), dlg.slice(0, 110))
      await page.click('button:has-text("提交比对")', { timeout: 15000 })
      await page.waitForTimeout(1700)
      const t3 = await bodyText(page)
      check('账实比对提交返回比对结果', /比对结果/.test(t3) && /容差内|超容差/.test(t3), (t3.match(/比对结果[^\n]*/) || [''])[0].slice(0, 60))
      await page.keyboard.press('Escape')
      await page.waitForTimeout(400)
    }

    /* ---------- workflow:submit / approve / reject 审批动作（本轮新拆按钮码） ---------- */
    await page.goto(baseUrl + '/workflow', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1600)
    await dismissDialog(page)
    await page.click('[role="tab"]:text-is("单据")', { timeout: 20000 }).catch(() => {})
    await page.waitForTimeout(1800)
    const subBtn = page.locator('button[aria-label="提交"]')
    const apprBtn = page.locator('button[aria-label="同意"]')
    const rejBtn = page.locator('button[aria-label="驳回"]')
    await page
      .waitForFunction(() => document.querySelectorAll('button[aria-label="提交"]').length > 0, { timeout: 20000 })
      .catch(() => {})
    const subN = await subBtn.count()
    const apprN = await apprBtn.count()
    const rejN = await rejBtn.count()
    check(
      '审批单据页出现「提交 / 同意 / 驳回」按钮（workflow:submit/approve/reject）',
      subN > 0 && apprN > 0 && rejN > 0,
      'submit=' + subN + ', approve=' + apprN + ', reject=' + rejN,
    )
    if (subN > 0) {
      await subBtn.first().click({ timeout: 15000 })
      await page.waitForTimeout(800)
      const cfBtns = page.locator('[role="alertdialog"] button')
      await cfBtns.nth((await cfBtns.count()) - 1).click()
      await page
        .waitForFunction((n) => document.querySelectorAll('button[aria-label="同意"]').length > n, apprN, { timeout: 20000 })
        .catch(() => {})
      const apprAfter = await apprBtn.count()
      const t4 = await bodyText(page)
      check('提交流转成功（draft → pending）', /操作成功/.test(t4) && apprAfter > apprN, 'approve ' + apprN + '→' + apprAfter)
    }

    check('无未捕获的页面 JS 错误', pageErrors.length === 0, pageErrors.slice(0, 2).join(' | '))
  } finally {
    await browser.close().catch(() => {})
    try { server.close() } catch {}
  }
  const failed = results.filter((x) => !x).length
  console.log(failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过')
  process.exit(failed ? 1 : 0)
}

main().catch((e) => { console.error('异常：' + e.message); process.exit(2) })
