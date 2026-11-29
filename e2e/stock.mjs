#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：stock 页「生命周期」只读闭环 + 台账导出入口。
// 覆盖：GET /stocks/:id/lifecycle（储存年限 / 轮换状态，只读，不落库）与 POST /stocks/export-async
// （提交导出中心，返回任务 ID）。补齐 e2e/README「已知覆盖缺口」里 stock 页面级动作
// （损溢核算已由 e2e/losssurplus.mjs 覆盖，本脚本只断言其入口存在，不重复跑用例）。
// 全程走 mock（VITE mock 默认开启），只读、无副作用。
//   node e2e/stock.mjs                                   # 自起 dev server（默认 5217），跑完自动关
//   node e2e/stock.mjs --base-url http://localhost:5173   # 复用已在跑的服务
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
const port = Number(argOf('port', '5217'))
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

// 关掉「重要公告」弹窗（AnnouncementPopup：「我知道了」/「全部已读（N 条）」/兜底最后一个按钮）。
// 弹窗是异步拉取 /notices/popup 后才出现，且带遮罩会拦截点击：先等它出现，再循环点到连续多次无弹窗为止。
async function dismissDialogs(page) {
  await page.waitForFunction(() => document.querySelectorAll('[role="dialog"]').length > 0, null, { timeout: 4000 }).catch(() => {})
  let clean = 0
  for (let i = 0; i < 12 && clean < 2; i++) {
    const open = await page.locator('[role="dialog"]').count().catch(() => 0)
    if (!open) { clean++; await page.waitForTimeout(400); continue }
    clean = 0
    await page.evaluate(() => {
      const dlgs = Array.from(document.querySelectorAll('[role="dialog"]'))
      const dlg = dlgs[dlgs.length - 1]
      if (!dlg) return
      const btns = Array.from(dlg.querySelectorAll('button'))
      const target = btns.find((b) => /已读|我知道了|关闭/.test(b.textContent || '')) || btns[btns.length - 1]
      if (target) target.click()
    })
    await page.waitForTimeout(500)
  }
  // 等遮罩彻底移除（Radix 会给外部内容加 aria-hidden + 全屏 overlay）
  await page.waitForFunction(() => document.querySelectorAll('[role="dialog"]').length === 0, null, { timeout: 5000 }).catch(() => {})
}

const bodyText = (page) => page.locator('body').innerText().catch(() => '')
const dialogText = (page) => page.locator('[role="dialog"]').last().innerText().catch(() => '')

// 等待任意 toast 文本命中子串（忽略已驻留的旧 toast）。
async function expectToast(page, sub, timeout = 15000) {
  const deadline = Date.now() + timeout
  let last = ''
  while (Date.now() < deadline) {
    const texts = await page.locator('[data-sonner-toast]').allInnerTexts().catch(() => [])
    last = texts.join(' | ').replace(/\s+/g, ' ')
    if (texts.some((t) => t.includes(sub))) return last
    await page.waitForTimeout(200)
  }
  return ''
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
  page.setDefaultTimeout(20000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  try {
    /* ---------- 登录（addInitScript 置 mock-initialized 跳过向导 → admin/admin123）---------- */
    await page.addInitScript(() => localStorage.setItem('mock-initialized', 'true'))
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 30000 })
    await dismissDialogs(page)
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())

    /* ---------- 台账渲染：表头 + 真实数据行 ---------- */
    await page.goto(baseUrl + '/stock', { waitUntil: 'domcontentloaded' })
    await dismissDialogs(page) // 整页重载后「重要公告」可能重弹
    await page.waitForSelector('table tbody tr button[aria-label="保管生命周期"]', { timeout: 30000 })
    const head = (await page.locator('table thead').first().innerText().catch(() => '')).replace(/\s+/g, ' ')
    check('库存台账渲染表头', ['仓房', '粮食品种', '批次号', '入库日期'].every((k) => head.includes(k)), head.slice(0, 80))
    const list = (await bodyText(page)).replace(/\s+/g, ' ')
    const rows = await page.locator('table tbody tr').count()
    check('库存台账渲染真实数据行', rows > 0 && list.includes('1号仓') && list.includes('PC-2026-0101'), 'rows=' + rows)
    await page.screenshot({ path: join(outDir, 'stock-list.png') })

    /* ---------- 「损溢核算」入口存在（用例由 e2e/losssurplus.mjs 覆盖，此处不重复跑）---------- */
    const lossEntry = page.locator('button:has-text("损溢核算")').first()
    check('「损溢核算」入口存在', await lossEntry.isVisible(), 'button「损溢核算」')

    /* ---------- 「保管生命周期」只读弹窗 ---------- */
    await dismissDialogs(page) // 兜底：防公告弹窗晚到挡住行内按钮
    await page.locator('tr:has-text("5号仓") button[aria-label="保管生命周期"]').first().click({ timeout: 15000 })
    await page.waitForFunction(() => {
      const dlg = document.querySelector('[role="dialog"]')
      return !!dlg && /储存年限/.test(dlg.textContent || '')
    }, null, { timeout: 20000 })
    const dlg = (await dialogText(page)).replace(/\s+/g, ' ')
    check('打开「保管生命周期」弹窗', /保管账卡生命周期/.test(dlg), dlg.slice(0, 60))

    // 与 stock.mock.ts 的 /stocks/:id/lifecycle 同一算法：入库日至今天数 / 365 向下取整，>3 年视为超期。
    const expectedYears = Math.floor((Date.now() - Date.parse('2020-09-25T00:00:00Z')) / (24 * 3600 * 1000 * 365))
    check('弹窗展示储存年限 / 轮换状态且数值正确',
      dlg.includes('储存年限') && dlg.includes('轮换状态') &&
        dlg.includes('已储存 ' + expectedYears + ' 年') && dlg.includes('已超期，需轮换'),
      'expect 已储存 ' + expectedYears + ' 年 / 已超期，需轮换')

    const inputs = await page.locator('[role="dialog"] input, [role="dialog"] textarea, [role="dialog"] select').count()
    const btnTexts = (await page.locator('[role="dialog"] button').allInnerTexts()).map((x) => x.trim())
    const writeBtns = btnTexts.filter((x) => /保存|提交|确定|生成|试算|新增/.test(x))
    check('生命周期弹窗为只读（无输入框 / 无提交按钮）',
      inputs === 0 && writeBtns.length === 0 && btnTexts.some((x) => x.includes('关闭')),
      'inputs=' + inputs + ' buttons=[' + btnTexts.join(',') + ']')
    await page.screenshot({ path: join(outDir, 'stock-lifecycle.png') })

    // 关掉只读弹窗，露出页头动作区
    await page.locator('[role="dialog"] button:has-text("关闭")').first().click({ timeout: 15000 })
    await page.waitForFunction(() => !document.querySelector('[role="dialog"]'), null, { timeout: 10000 }).catch(() => {})

    /* ---------- 导出入口：提交到导出中心 ---------- */
    await page.locator('button:text-is("导出")').first().click({ timeout: 15000 })
    const exportToast = await expectToast(page, '已提交到导出中心')
    check('导出入口可用 → 提示「已提交到导出中心」', exportToast.includes('已提交到导出中心'), exportToast.slice(0, 80))
    await page.screenshot({ path: join(outDir, 'stock-export.png') })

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
