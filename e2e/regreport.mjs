#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：监管上报 regreport 页 —— 「上报 / 重试」动作语义 + 「上报接口目录」只读弹窗。
// 覆盖：行内「上报」(POST /regreports/:id/send) 与「重试」(POST /regreports/:id/retry) 的动作反馈、
// 台账「最近反馈」列对失败记录 last_code / last_message / next_retry_at 的渲染、以及「上报接口目录」
// (GET /regreports/interfaces) 只读弹窗列出的官方接口编号与接口名。全程走 mock（VITE mock 默认开启）。
// 失败分支覆盖：regreport.mock.ts 对「仓储设施年报」一条设确定性失败桩（非严格模式 HTTP 200 + report.status=failed +
// last_code / last_message / next_retry_at），故「已受理；上报失败将自动重试（断点续传）」的 queuedRetry 分支已可在
// 运行期覆盖；本脚本对该确定性失败记录点「重试」，断言 queuedRetry 提示与「仍为失败」的最终态（不误报成功）。
// 缺口（脚本不改业务逻辑 / 不改 mock 路由，仅记录）：
//  1) 弹窗内 DataTable 容器 < 640px 落入紧凑布局，每行仅渲染「接口编号 + 接口名称」，类目 / 适用版本 / 取数模块
//     不进入冒烟断言。
//   node e2e/regreport.mjs                                  # 自起 dev server（默认 5216），跑完自动关
//   node e2e/regreport.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5216'))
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

// 登录后「重要公告」弹窗（AnnouncementPopup，Radix Dialog）带遮罩会拦截点击：等它出现后循环关掉
// （「我知道了」/「全部已读（N 条）」/兜底最后一个按钮）。goto 整页刷新会重挂 layout、弹窗重弹，故每次导航后都调用。
async function dismissDialogs(page) {
  for (let i = 0; i < 8; i++) {
    await page.locator('[role="dialog"]').first().waitFor({ state: 'visible', timeout: 5000 }).catch(() => {})
    if (!(await page.locator('[role="dialog"]').count().catch(() => 0))) return
    await page.evaluate(() => {
      const dlgs = Array.from(document.querySelectorAll('[role="dialog"]'))
      const dlg = dlgs[dlgs.length - 1]
      if (!dlg) return
      const btns = Array.from(dlg.querySelectorAll('button'))
      const target = btns.find((b) => /已读|我知道了|关闭/.test(b.textContent || '')) || btns[btns.length - 1]
      if (target) target.click()
    })
    await page.waitForTimeout(700)
  }
}

const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const bodyText = async (page) => (await page.locator('body').innerText().catch(() => '')).replace(/\s+/g, ' ')
const dialogText = async (page) => (await page.locator('[role="dialog"]').last().innerText().catch(() => '')).replace(/\s+/g, ' ')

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

// 失败样例：粮情检测周报上报（attempts 2，last_code 4001、last_message「报文校验不通过：期次格式错误」）
const FAIL_ROW = '粮情检测周报上报'
// 另一条失败样例：仓储设施年报（last_code 5001、last_message「省平台连接超时」）
const FAIL_ROW_2 = '仓储设施年报'
const DATETIME_RE = /\d{4}[\/\-]\d{1,2}[\/\-]\d{1,2}\s+\d{1,2}:\d{2}/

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
    /* ---------- 登录（mock：admin / admin123） ---------- */
    await page.addInitScript(() => localStorage.setItem('mock-initialized', 'true'))
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 30000 })
    check('登录成功进入后台（admin/admin123）', /dashboard/.test(page.url()), page.url())
    await dismissDialogs(page)

    /* ---------- 台账渲染 ---------- */
    await page.goto(baseUrl + '/regreport', { waitUntil: 'domcontentloaded' })
    await dismissDialogs(page)
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    const head = await bodyText(page)
    const rows0 = await rowTexts(page)
    check('监管上报台账渲染（标题 + 上传通道 + 最近反馈列 + 6 条样例）',
      /监管上报/.test(head) && /上报通道（上传方式）/.test(head) && /最近反馈/.test(head) && rows0.length >= 6,
      'rows=' + rows0.length)
    await page.screenshot({ path: join(outDir, 'regreport-ledger.png') })

    /* ---------- 失败记录的「最近反馈」：错误码 / 信息 / 下次重试时间 ---------- */
    const failRow = rows0.find((t) => t.includes(FAIL_ROW)) || ''
    const failRow2 = rows0.find((t) => t.includes(FAIL_ROW_2)) || ''
    check('失败记录「最近反馈」渲染 last_code / last_message / next_retry_at',
      failRow.includes('4001') && failRow.includes('报文校验不通过：期次格式错误') && DATETIME_RE.test(failRow) &&
      failRow2.includes('5001') && failRow2.includes('省平台连接超时') && DATETIME_RE.test(failRow2),
      (failRow || failRow2).slice(0, 130))

    /* ---------- 「上报」（regreport:send）：mock 上传器恒成功 / sent 幂等 → 成功提示 ---------- */
    await page.locator('button[aria-label="上报"]').first().click({ timeout: 15000 })
    const sendToast = await expectToast(page, '上报成功')
    check('行内「上报」成功提示「上报成功」', sendToast.includes('上报成功'), sendToast.slice(0, 60))

    /* ---------- 失败记录「重试」（regreport:edit）：→ 「重试成功」且状态 failed → sent ---------- */
    await page.locator('tr:has-text("' + FAIL_ROW + '") button[aria-label="重试"]').first().click({ timeout: 15000 })
    const retryToast = await expectToast(page, '重试成功')
    check('失败记录「重试」成功提示「重试成功」', retryToast.includes('重试成功'), retryToast.slice(0, 60))
    await page.waitForFunction((name) => {
      const tr = Array.from(document.querySelectorAll('table tbody tr')).find((x) => (x.textContent || '').includes(name))
      if (!tr) return false
      const t = tr.textContent || ''
      return /sent/.test(t) && !/failed/.test(t)
    }, FAIL_ROW, { timeout: 15000 }).catch(() => {})
    const afterRetry = (await rowTexts(page)).find((t) => t.includes(FAIL_ROW)) || ''
    check('重试后该行状态由「failed」推进为「sent」（不误报 / 幂等）',
      /sent/.test(afterRetry) && !/failed/.test(afterRetry), afterRetry.slice(0, 130))

    /* ---------- 确定性失败记录「重试」：非严格模式 200 + status=failed → queuedRetry（断点续传），不误报成功 ---------- */
    // regreport.mock.ts 对「仓储设施年报」设了确定性失败桩；上面的成功路径断言只针对另一条失败记录 FAIL_ROW，互不影响。
    await page.locator('tr:has-text("' + FAIL_ROW_2 + '") button[aria-label="重试"]').first().click({ timeout: 15000 })
    const queuedToast = await expectToast(page, '已受理')
    check('确定性失败记录「重试」提示「已受理；上报失败将自动重试（断点续传）」',
      queuedToast.includes('已受理') && queuedToast.includes('断点续传'), queuedToast.slice(0, 90))
    check('queuedRetry 提示携带失败反馈（错误码 5001 / 信息 / 下次重试时间）',
      queuedToast.includes('5001') && queuedToast.includes('省平台连接超时') && DATETIME_RE.test(queuedToast),
      queuedToast.slice(0, 130))
    await page.waitForFunction((name) => {
      const tr = Array.from(document.querySelectorAll('table tbody tr')).find((x) => (x.textContent || '').includes(name))
      if (!tr) return false
      const t = tr.textContent || ''
      return /failed/.test(t) && !/sent/.test(t) && /5001/.test(t)
    }, FAIL_ROW_2, { timeout: 15000 }).catch(() => {})
    const stillFailed = (await rowTexts(page)).find((t) => t.includes(FAIL_ROW_2)) || ''
    check('重试后该行仍为「失败」且展示失败码 / 下次重试时间（不误报成功）',
      /failed/.test(stillFailed) && !/sent/.test(stillFailed) && stillFailed.includes('5001') &&
      stillFailed.includes('省平台连接超时') && DATETIME_RE.test(stillFailed), stillFailed.slice(0, 130))

    /* ---------- 「上报接口目录」只读弹窗 ---------- */
    await page.click('button:has-text("上报接口目录")', { timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.waitForFunction(() => /1101/.test((document.querySelector('[role="dialog"]') || {}).textContent || ''), null, { timeout: 15000 }).catch(() => {})
    const dlg = await dialogText(page)
    check('「上报接口目录」弹窗打开（标题「上报接口目录」+ 内置只读说明）',
      /上报接口目录/.test(dlg) && /内置只读/.test(dlg), dlg.slice(0, 80))
    // 弹窗内 DataTable 落在紧凑/窄栏布局（容器 < 640px），每行只渲染「接口编号 + 接口名称」两栏，
    // 故类目 / 适用版本 / 取数模块不在此断言（见 script 头部缺口说明）。
    const listed = new Set(dlg.match(/\b1[1-5]\d{2}\b/g) || [])
    check('弹窗列出内置接口编号与接口名（1101 单位信息 / 1207 粮食库存数据 等）',
      ['1101', '1207', '1302', '1501'].every((n) => listed.has(n)) && /单位信息/.test(dlg) && /粮食库存数据/.test(dlg) && listed.size >= 20,
      'distinct=' + listed.size + ' missing=' + (['1101', '1207', '1302', '1501'].filter((n) => !listed.has(n)).join(',') || '-'))
    await page.screenshot({ path: join(outDir, 'regreport-interfaces.png') })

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
