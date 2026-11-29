#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：智能控制 control 页 —— 「控制台账 / 下发任务」双 Tab 与下发闭环。
// 覆盖：下达指令 POST /controls/:id/issue（P0 仅登记 + 入队 pending，绝不真下发）、任务 dispatch / retry、
// 手动补跑 POST /controls/tasks/dispatch-due。全程走 mock（VITE mock 默认开启），不触碰真实设备。
//   node e2e/control.mjs                                  # 自起 dev server（默认 5215），跑完自动关
//   node e2e/control.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5215'))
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

// 重要公告弹窗带遮罩会拦截点击：循环关掉（「我知道了」/「全部已读（N 条）」/兜底最后一个按钮）。
async function dismissDialogs(page) {
  for (let i = 0; i < 6; i++) {
    const open = await page.locator('[role="dialog"]').count().catch(() => 0)
    if (!open) return
    await page.evaluate(() => {
      const dlgs = Array.from(document.querySelectorAll('[role="dialog"]'))
      const dlg = dlgs[dlgs.length - 1]
      if (!dlg) return
      const btns = Array.from(dlg.querySelectorAll('button'))
      const target = btns.find((b) => /已读|我知道了|关闭/.test(b.textContent || '')) || btns[btns.length - 1]
      if (target) target.click()
    })
    await page.waitForTimeout(600)
  }
}

// 读取下发任务表格每一行的可见文本。
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const countWith = async (page, sub) => (await rowTexts(page)).filter((t) => t.includes(sub)).length

// 任务列表就绪（至少一行带状态徽标，排除 loading 骨架行）。
const waitReady = (page) => page.waitForFunction(
  () => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => /已下发|已确认|待下发|失败/.test(tr.textContent || '')),
  null,
  { timeout: 30000 },
)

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
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  try {
    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123）---------- */
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 30000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await dismissDialogs(page)

    /* ---------- 打开 /control，断言双 Tab ---------- */
    await page.goto(baseUrl + '/control', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[role="tab"]:text-is("控制台账")', { timeout: 30000 })
    await dismissDialogs(page)
    check('Tab「控制台账」渲染', await page.locator('[role="tab"]:text-is("控制台账")').isVisible(), 'ledger')
    check('Tab「下发任务」渲染', await page.locator('[role="tab"]:text-is("下发任务")').isVisible(), 'tasks')

    /* ---------- 控制台账：存在「下达指令」行入口 ---------- */
    await page.waitForSelector('table tbody tr button[aria-label="下达指令"]', { timeout: 30000 })
    const ledgerRows = await page.locator('table tbody tr').count()
    check('控制台账渲染表格行 + 「下达指令」入口', ledgerRows > 0 && /智能控制|控制台账/.test(await page.locator('body').innerText()), 'rows=' + ledgerRows)
    await page.screenshot({ path: join(outDir, 'control-ledger.png') })

    /* ---------- 切到「下发任务」Tab：记录基线 ---------- */
    await page.click('[role="tab"]:text-is("下发任务")')
    await page.waitForSelector('button:has-text("手动补跑下发")', { timeout: 30000 })
    await waitReady(page)
    const panelText = await page.locator('body').innerText()
    check('下发任务面板渲染（采集器/下发器提示 + 手动补跑入口）', /采集器 \/ 下发器/.test(panelText) && /P0 为模拟下发/.test(panelText) && /手动补跑下发/.test(panelText), 'panel')
    const n0 = (await rowTexts(page)).length
    const pending0 = await countWith(page, '待下发')
    const failed0 = await countWith(page, '失败')
    check('任务列表有基线数据（存在待下发与失败）', n0 > 0 && pending0 > 0 && failed0 > 0, 'rows=' + n0 + ' pending=' + pending0 + ' failed=' + failed0)
    await page.screenshot({ path: join(outDir, 'control-tasks.png') })

    /* ---------- 手动下发一条「待下发」任务：status → sent ---------- */
    await page.locator('tr:has-text("待下发") button[aria-label="下发"]').first().click({ timeout: 15000 })
    const okToast = await expectToast(page, '下发成功')
    check('手动下发成功提示「下发成功」', okToast.includes('下发成功'), okToast.slice(0, 60))
    await page.waitForFunction((want) => Array.from(document.querySelectorAll('table tbody tr')).filter((tr) => /待下发/.test(tr.textContent || '')).length === want, pending0 - 1, { timeout: 15000 }).catch(() => {})
    const pending1 = await countWith(page, '待下发')
    check('下发后「待下发」计数 -1（该行转「已下发」）', pending1 === pending0 - 1, 'pending=' + pending1)

    /* ---------- 失败重试：非严格模式仍 200 + status=failed → 「已受理…断点续传」 ---------- */
    await page.locator('tr:has-text("失败") button[aria-label="重试"]').first().click({ timeout: 15000 })
    const retryToast = await expectToast(page, '断点续传')
    check('失败重试提示「已受理；下发失败将自动重试（断点续传）」', retryToast.includes('已受理') && retryToast.includes('断点续传'), retryToast.slice(0, 90))
    const failedAfterRetry = await countWith(page, '失败')
    check('重试失败后仍为「失败」（不误报成功）', failedAfterRetry === failed0, 'failed=' + failedAfterRetry)

    /* ---------- 台账「下达指令」→ 入队一条 pending 下发任务 ---------- */
    await page.click('[role="tab"]:text-is("控制台账")')
    await page.waitForSelector('tr:has-text("2号仓") button[aria-label="下达指令"]', { timeout: 30000 })
    await page.locator('tr:has-text("2号仓") button[aria-label="下达指令"]').first().click({ timeout: 15000 })
    /* 下达指令新增确认弹窗：先断言文案，再点「确定」 */
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const issueDialog = (await page.locator('[role="alertdialog"]').first().innerText()).replace(/\s+/g, ' ')
    check('下达指令确认弹窗提示（确认下达该控制指令？… 入队一条…）', issueDialog.includes('确认下达该控制指令？') && issueDialog.includes('入队一条'), issueDialog.slice(0, 80))
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const issueToast = await expectToast(page, '已入队一条下发任务')
    check('下达指令成功提示「已入队一条下发任务」', issueToast.includes('已入队一条下发任务'), issueToast.slice(0, 60))

    /* ---------- 回「下发任务」Tab：新增任务出现且状态合理 ---------- */
    await page.click('[role="tab"]:text-is("下发任务")')
    await waitReady(page)
    await page.waitForFunction((want) => document.querySelectorAll('table tbody tr').length === want, n0 + 1, { timeout: 20000 }).catch(() => {})
    const n1 = (await rowTexts(page)).length
    const texts1 = await rowTexts(page)
    check('下达指令后任务列表新增 1 条（' + n0 + ' → ' + n1 + '）', n1 === n0 + 1, 'rows=' + n1)
    check('新增任务为「2号仓」且状态「待下发」', texts1.some((t) => t.includes('2号仓') && t.includes('待下发')), texts1.filter((t) => t.includes('2号仓')).join(' || ').slice(0, 90))

    /* ---------- 手动补跑到期下发（dispatch-due）---------- */
    await page.click('button:has-text("手动补跑下发")', { timeout: 15000 })
    const dueToast = await expectToast(page, '已手动补跑一轮')
    check('手动补跑提示「已手动补跑一轮：单批最多 50 条」', dueToast.includes('已手动补跑一轮') && dueToast.includes('50'), dueToast.slice(0, 70))
    await page.waitForFunction(() => !Array.from(document.querySelectorAll('table tbody tr')).some((tr) => /待下发/.test(tr.textContent || '')), null, { timeout: 20000 }).catch(() => {})
    const pendingAfter = await countWith(page, '待下发')
    const failedAfter = await countWith(page, '失败')
    check('补跑后列表刷新：无「待下发」残留，失败被扫除', pendingAfter === 0 && failedAfter < failed0, 'pending=' + pendingAfter + ' failed=' + failedAfter + ' (was ' + failed0 + ')')
    await page.screenshot({ path: join(outDir, 'control-after-dispatch-due.png') })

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
