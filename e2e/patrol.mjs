#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：智能巡仓（patrol）「开始 / 上报 / 完成」状态流转闭环走 mock 桩。
//   node e2e/patrol.mjs                                  # 自起 dev server（默认 5214），跑完自动关
//   node e2e/patrol.mjs --base-url http://localhost:5199  # 复用已在跑的服务
//
// 覆盖 web/src/pages/patrol：巡仓任务台账（两个 Tab）、待执行 -> 开始 -> 进行中、
// 进行中任务详情里的检查项明细、异常上报（report）、进行中 -> 完成 -> 已完成。
import { spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const webDir = join(root, 'web')
const require = createRequire(join(webDir, 'package.json'))
const args = process.argv.slice(2)
const argOf = (n, d) => { const i = args.indexOf('--' + n); return i >= 0 && args[i + 1] ? args[i + 1] : d }
const port = Number(argOf('port', '5214'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out'))

const results = []
const check = (name, ok, detail = '') => { results.push(ok); console.log((ok ? 'PASS  ' : 'FAIL  ') + name + (detail ? '  — ' + detail : '')) }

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

let dev = null
function startDevServer() {
  dev = spawn(process.execPath, [join(webDir, 'node_modules', 'vite', 'bin', 'vite.js'), '--port', String(port), '--strictPort'], { cwd: webDir, stdio: 'ignore' })
}
function stopDevServer() {
  if (!dev) return
  try {
    if (process.platform === 'win32') spawnSync('taskkill', ['/pid', String(dev.pid), '/T', '/F'], { stdio: 'ignore' })
    else dev.kill('SIGKILL')
  } catch { dev.kill() }
  dev = null
}
async function waitForServer(url, timeoutMs = 90000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try { const res = await fetch(url, { signal: AbortSignal.timeout(3000) }); if (res.status < 500) return true } catch { /* not up yet */ }
    await new Promise((r) => setTimeout(r, 700))
  }
  return false
}

// 登录后的「重要公告」弹窗带遮罩会拦截点击：循环点掉「我知道了 / 全部已读」直到连续多次无弹窗。
// 弹窗是异步拉取的，所以不能「第一次没看到就收手」——要等它出现再关掉。
async function closeOverlays(page) {
  let quiet = 0
  for (let i = 0; i < 24 && quiet < 4; i++) {
    const closed = await page.evaluate(() => {
      const dlg = document.querySelector('[role="dialog"]')
      if (!dlg) return false
      const btns = Array.from(dlg.querySelectorAll('button'))
      const target = btns.find((b) => /已读|我知道了/.test(b.textContent || '')) || btns[btns.length - 1]
      if (!target) return false
      target.click()
      return true
    })
    if (closed) { quiet = 0; await page.waitForTimeout(600) } else { quiet++; await page.waitForTimeout(400) }
  }
  await page.waitForSelector('[role="dialog"]', { state: 'detached', timeout: 5000 }).catch(() => {})
}

const dialogText = async (page) => (await page.locator('[role="dialog"]').first().innerText().catch(() => '')).replace(/\s+/g, ' ')
const bodyText = async (page) => (await page.locator('body').innerText().catch(() => '')).replace(/\s+/g, ' ')

/** 等页面上的 toast 散尽（best-effort，超时忽略）。 */
const clearToasts = (page) => page.waitForFunction(() => document.querySelectorAll('[data-sonner-toast]').length === 0, null, { timeout: 12000 }).catch(() => {})
/** 等出现「命中给定文案」的 toast（不看栈里旧 toast 的顺序），返回当前所有 toast 文本。 */
const waitToast = async (page, re, timeout = 15000) => {
  await page.waitForFunction((src) => {
    const r = new RegExp(src)
    return Array.from(document.querySelectorAll('[data-sonner-toast]')).some((t) => r.test(t.textContent || ''))
  }, re.source, { timeout })
  return (await page.locator('[data-sonner-toast]').allInnerTexts()).join(' | ').replace(/\s+/g, ' ')
}

/** 「检查项明细」区块里 <ul> 的条目数（-1 表示区块未渲染）。 */
const countItems = (page) => page.evaluate(() => {
  const h3 = Array.from(document.querySelectorAll('h3')).find((h) => (h.textContent || '').trim() === '检查项明细')
  const section = h3 && h3.closest('section')
  const ul = section && section.querySelector('ul')
  return ul ? ul.querySelectorAll('li').length : -1
})
/** 包含指定文本的行，其状态徽标文本是否命中期望值。 */
const rowHasStatus = (page, rowText, status) => page.evaluate(([t, s]) => {
  const tr = Array.from(document.querySelectorAll('tr')).find((x) => (x.textContent || '').includes(t))
  return !!tr && (tr.textContent || '').includes(s)
}, [rowText, status])

const waitRowStatus = (page, rowText, status, timeout = 15000) => page.waitForFunction(([t, s]) => {
  const tr = Array.from(document.querySelectorAll('tr')).find((x) => (x.textContent || '').includes(t))
  return !!tr && (tr.textContent || '').includes(s)
}, [rowText, status], { timeout }).catch(() => {})

/** 等检查项明细加载完（出现 ul），再返回条目数。 */
async function waitItemsReady(page, timeout = 15000) {
  await page.waitForFunction(() => {
    const h3 = Array.from(document.querySelectorAll('h3')).find((h) => (h.textContent || '').trim() === '检查项明细')
    const section = h3 && h3.closest('section')
    return !!(section && section.querySelector('ul'))
  }, null, { timeout }).catch(() => {})
  return countItems(page)
}

async function main() {
  const watchdog = setTimeout(() => { console.error('脚本超时（>8min）'); stopDevServer(); process.exit(2) }, 8 * 60 * 1000)
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium')
  if (!explicit) {
    console.log('· 启动 dev server：vite --port ' + port)
    startDevServer()
    if (!(await waitForServer(baseUrl))) throw new Error('dev server 未在 90s 内就绪：' + baseUrl)
  }
  mkdirSync(outDir, { recursive: true })
  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 } })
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
    await page.waitForURL(/dashboard/, { timeout: 30000 }).catch(() => {})
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await closeOverlays(page)

    /* ---------- 打开 /patrol 台账 ---------- */
    await page.goto(baseUrl + '/patrol', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1800)
    await closeOverlays(page)
    await page.waitForSelector('[role="tab"]:text-is("巡仓任务")', { timeout: 20000 })
    await page.waitForSelector('tr:has-text("3号浅圆仓")', { timeout: 20000 })
    const tabs = await page.locator('[role="tab"]').allInnerTexts()
    const body1 = await bodyText(page)
    check('巡仓台账渲染（表头 + 两个 Tab + 演示数据）',
      tabs.includes('巡仓任务') && tabs.includes('检查项模板') && /仓房/.test(body1) && /负责人/.test(body1) && /状态/.test(body1) && /1号平房仓/.test(body1) && /3号浅圆仓/.test(body1),
      'tabs=' + tabs.join('/'))
    check('三种状态徽标齐全（待执行 / 进行中 / 已完成）',
      /待执行/.test(body1) && /进行中/.test(body1) && /已完成/.test(body1), 'badges')
    await page.screenshot({ path: join(outDir, 'patrol-ledger.png') })

    /* ---------- 检查项模板 Tab ---------- */
    await page.click('[role="tab"]:text-is("检查项模板")', { timeout: 15000 })
    await page.waitForTimeout(600)
    const tpl = await bodyText(page)
    check('「检查项模板」Tab 渲染内置模板', /仓房外观/.test(tpl) && /仓顶无破损、无漏雨/.test(tpl) && /消防/.test(tpl), 'templates')
    await page.click('[role="tab"]:text-is("巡仓任务")', { timeout: 15000 })
    await page.waitForSelector('tr:has-text("1号平房仓")', { timeout: 15000 })

    /* ---------- 开始巡仓：待执行 -> 进行中 ---------- */
    await page.locator('tr:has-text("1号平房仓") button[aria-label="开始巡仓"]').first().click({ timeout: 15000 })
    const startToast = await waitToast(page, /操作成功/)
    check('开始巡仓成功提示', /操作成功/.test(startToast), startToast)
    await waitRowStatus(page, '1号平房仓', '进行中')
    const started = await rowHasStatus(page, '1号平房仓', '进行中')
    check('待执行行「开始」后推进为进行中', started === true, 'status=' + started)

    /* ---------- 进行中任务详情：检查项明细 ---------- */
    await page.locator('tr:has-text("3号浅圆仓") button[aria-label="任务详情"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"] h3', { timeout: 15000 })
    await page.waitForSelector('[role="dialog"] li:has-text("门窗关闭严密、密封条完好")', { timeout: 15000 })
    const itemsBefore = await waitItemsReady(page)
    const detail = await dialogText(page)
    check('详情弹窗含检查项明细（门窗密闭异常条目）',
      /检查项明细/.test(detail) && /门窗关闭严密、密封条完好/.test(detail) && /异常/.test(detail), detail.slice(0, 100))

    /* ---------- 异常上报：勾选检查项 -> 上报 ---------- */
    await page.locator('[role="dialog"] li:has-text("仓顶无破损、无漏雨") [role="checkbox"]').first().click({ timeout: 15000 })
    await page.locator('[role="dialog"]').getByRole('button', { name: '上报', exact: true }).click({ timeout: 15000 })
    const reportToast = await waitToast(page, /已上报/)
    check('异常上报成功提示', /已上报/.test(reportToast), reportToast)
    await page.waitForFunction((n) => {
      const h3 = Array.from(document.querySelectorAll('h3')).find((h) => (h.textContent || '').trim() === '检查项明细')
      const section = h3 && h3.closest('section')
      const ul = section && section.querySelector('ul')
      return !!ul && ul.querySelectorAll('li').length >= n
    }, itemsBefore + 1, { timeout: 15000 }).catch(() => {})
    const itemsAfter = await countItems(page)
    check('上报后检查项明细新增一条', itemsAfter === itemsBefore + 1, itemsBefore + ' -> ' + itemsAfter)
    await page.screenshot({ path: join(outDir, 'patrol-detail-report.png') })

    await page.locator('[role="dialog"]').getByRole('button', { name: '关闭', exact: true }).click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { state: 'detached', timeout: 15000 }).catch(() => {})

    /* ---------- 完成巡仓：进行中 -> 已完成 ---------- */
    await clearToasts(page)
    await page.locator('tr:has-text("3号浅圆仓") button[aria-label="完成巡仓"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"] textarea', { timeout: 15000 })
    const finishText = await dialogText(page)
    check('完成巡仓弹窗（带仓房名与结论字段）',
      /完成巡仓/.test(finishText) && /3号浅圆仓/.test(finishText) && /检查结论/.test(finishText), finishText.slice(0, 100))
    await page.fill('[role="dialog"] textarea', '巡仓无异常，仓温、粮温正常，未发现虫害与结露')
    await page.locator('[role="dialog"]').getByRole('button', { name: '完成巡仓', exact: true }).click({ timeout: 15000 })
    const finishToast = await waitToast(page, /操作成功/)
    check('完成巡仓成功提示', /操作成功/.test(finishToast), finishToast)
    await waitRowStatus(page, '3号浅圆仓', '已完成')
    const finished = await rowHasStatus(page, '3号浅圆仓', '已完成')
    check('进行中行「完成」后推进为已完成', finished === true, 'status=' + finished)
    await page.screenshot({ path: join(outDir, 'patrol-finished.png') })

    check('无未捕获的页面 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    await browser.close().catch(() => {})
    clearTimeout(watchdog)
    stopDevServer()
  }
  const failed = results.filter((x) => !x).length
  console.log((failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过'))
  process.exit(failed ? 1 : 0)
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); stopDevServer(); process.exit(2) })
