#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：安全生产「审批 / 闭环 / 隐患整治」闭环。
// 覆盖 web/src/pages/safety 的页面级业务动作：
//   - 安全事项台账（GET /safeties）渲染
//   - 审批（POST /safeties/:id/approve）、闭环（POST /safeties/:id/close）
//   - 隐患排查台账（GET /safeties/:id/hazards）与状态机推进（POST /safeties/:id/hazards/:hid/status）
//   node e2e/safety.mjs                                   # 自起 dev server（默认 5213），跑完自动关
//   node e2e/safety.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5213'))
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

const clamp = (s) => String(s || '').replace(/\s+/g, ' ').trim()
const bodyText = (page) => page.locator('body').innerText().then(clamp).catch(() => '')
const rowText = (page, needle) => page.evaluate((n) => {
  const tr = Array.from(document.querySelectorAll('tr')).find((t) => (t.textContent || '').includes(n))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, needle)
const dialogText = (page, role = 'dialog') => page.locator('[role="' + role + '"]').first().innerText().then(clamp).catch(() => '')
const toastText = (page) => page.locator('[data-sonner-toast]').first().innerText().then(clamp).catch(() => '')

/**
 * 登录后会出现「重要公告」弹窗（带遮罩），会拦截行内按钮点击。
 * 循环关掉：只点弹窗内「我知道了 / 全部已读」按钮，最后等遮罩彻底移除。
 */
async function dismissAnnouncements(page) {
  for (let i = 0; i < 5; i++) {
    await page.waitForSelector('[role="dialog"]', { timeout: 3000 }).catch(() => {})
    const clicked = await page.evaluate(() => {
      const dlgs = Array.from(document.querySelectorAll('[role="dialog"]'))
      for (const dlg of dlgs) {
        const btn = Array.from(dlg.querySelectorAll('button')).find((b) => /我知道了|全部已读/.test(b.textContent || ''))
        if (btn) { btn.click(); return true }
      }
      return false
    })
    if (!clicked) break
    await page.waitForTimeout(500)
  }
  await page.waitForFunction(() => !document.querySelector('[role="dialog"]'), null, { timeout: 5000 }).catch(() => {})
}

/** 点击确认框里的「确定」（AlertDialogAction 为最后一个按钮），返回弹窗文案与是否命中期望文案。 */
async function confirmDialog(page, expectText) {
  await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
  const txt = await dialogText(page, 'alertdialog')
  await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
  return { ok: txt.includes(expectText), txt }
}

const waitForSuccessToast = (page) =>
  page.waitForFunction(() => Array.from(document.querySelectorAll('[data-sonner-toast]')).some((n) => /操作成功/.test(n.textContent || '')), null, { timeout: 15000 }).catch(() => {})

const waitForRowText = (page, needle, re) =>
  page.waitForFunction((cfg) => {
    const tr = Array.from(document.querySelectorAll('tr')).find((t) => (t.textContent || '').includes(cfg.needle))
    return !!tr && new RegExp(cfg.pattern).test(tr.textContent || '')
  }, { needle, pattern: re.source }, { timeout: 15000 }).catch(() => {})

/** 隐患台账弹窗内为紧凑卡片布局（无 table/tr）：取包含隐患标题且带按钮的最小容器文本。 */
const hazardCardText = (page, needle) => page.evaluate((n) => {
  const dlg = document.querySelector('[role="dialog"]')
  if (!dlg) return ''
  const holders = Array.from(dlg.querySelectorAll('div')).filter((el) => (el.textContent || '').includes(n) && el.querySelector('button'))
  const el = holders[holders.length - 1]
  return el ? (el.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, needle)

/** 登录：跳过初始化向导 → admin/admin123；dev server 冷启动偶发慢，失败重试以免 flake。 */
async function login(page) {
  for (let attempt = 1; attempt <= 3; attempt++) {
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1500)
    await page.waitForSelector('input[name="username"]', { timeout: 20000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]')
    const ok = await page
      .waitForFunction(() => /dashboard/.test(location.pathname), null, { timeout: 25000 })
      .then(() => true)
      .catch(() => false)
    if (ok) break
  }
  check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
}

async function main() {
  const watchdog = setTimeout(() => { console.error('脚本超时（>8min）'); stopDevServer(); process.exit(2) }, 8 * 60 * 1000)
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium：请先 npx playwright install chromium，或设 PLAYWRIGHT_EXECUTABLE')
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

  const APPROVE_ROW = '起重设备年度检验整改单'      // mock：status=open
  const CLOSE_ROW = '输送廊道机械设备隐患排查治理单'  // mock：status=open
  const LEDGER_ROW = '筒仓区粉尘防爆专项检查'        // mock：含 open / rectified 隐患
  const HAZARD_ROW = '除尘风管法兰静电跨接脱落'      // mock：status=open（待整改）

  try {
    await login(page)
    await page.goto(baseUrl + '/safety', { waitUntil: 'domcontentloaded' })
    await dismissAnnouncements(page)
    await page.waitForSelector('tr', { timeout: 20000 })

    /* ---------- 台账渲染 ---------- */
    const body = await bodyText(page)
    check(
      '安全台账渲染（表头 + 真实数据）',
      /事项标题/.test(body) && /类别/.test(body) && /等级/.test(body) && /状态/.test(body) &&
        /筒仓区粉尘防爆专项检查/.test(body) && /粉尘防爆/.test(body),
      body.slice(0, 140),
    )
    await page.screenshot({ path: join(outDir, 'safety-list.png') })

    /* ---------- 审批 ---------- */
    const beforeApprove = await rowText(page, APPROVE_ROW)
    check('存在可审批行（' + APPROVE_ROW + ' 为「待处理」）', /待处理/.test(beforeApprove), beforeApprove)

    await page.locator('tr:has-text("' + APPROVE_ROW + '") button[aria-label="审批"]').first().click({ timeout: 15000 })
    const cApprove = await confirmDialog(page, '确认审批通过该安全事项？')
    check('审批确认弹窗提示（确认审批通过该安全事项？）', cApprove.ok, cApprove.txt.slice(0, 60))
    await waitForSuccessToast(page)
    const tApprove = await toastText(page)
    check('审批成功提示（操作成功）', /操作成功/.test(tApprove), tApprove)
    await waitForRowText(page, APPROVE_ROW, /已审批/)
    const afterApprove = await rowText(page, APPROVE_ROW)
    check('审批后状态推进为「已审批」', /已审批/.test(afterApprove), afterApprove)
    const approveLeft = await page.locator('tr:has-text("' + APPROVE_ROW + '") button[aria-label="审批"]').count()
    check('审批入口消失（已审批不可再审批）', approveLeft === 0, 'count=' + approveLeft)
    await page.screenshot({ path: join(outDir, 'safety-approve.png') })

    /* ---------- 闭环 ---------- */
    const beforeClose = await rowText(page, CLOSE_ROW)
    check('存在可闭环行（' + CLOSE_ROW + ' 为「待处理」）', /待处理/.test(beforeClose), beforeClose)

    await page.locator('tr:has-text("' + CLOSE_ROW + '") button[aria-label="闭环"]').first().click({ timeout: 15000 })
    const cClose = await confirmDialog(page, '确认闭环该安全事项？')
    check('闭环确认弹窗提示（确认闭环该安全事项？）', cClose.ok, cClose.txt.slice(0, 60))
    await waitForSuccessToast(page)
    const tClose = await toastText(page)
    check('闭环成功提示（操作成功）', /操作成功/.test(tClose), tClose)
    await waitForRowText(page, CLOSE_ROW, /已闭环/)
    const afterClose = await rowText(page, CLOSE_ROW)
    check('闭环后状态变为「已闭环」', /已闭环/.test(afterClose), afterClose)
    const closeLeft = await page.locator('tr:has-text("' + CLOSE_ROW + '") button[aria-label="闭环"]').count()
    check('闭环入口消失（已闭环不可逆）', closeLeft === 0, 'count=' + closeLeft)
    await page.screenshot({ path: join(outDir, 'safety-close.png') })

    /* ---------- 隐患整治 ---------- */
    await page.locator('tr:has-text("' + LEDGER_ROW + '") button[aria-label="隐患台账"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const ledger = await dialogText(page)
    check('隐患台账弹窗打开（隐患排查台账）', /隐患排查台账/.test(ledger), ledger.slice(0, 80))
    // 弹窗内为紧凑卡片布局（无 <tr>）：等隐患样本渲染出来再断言
    await page.waitForFunction((n) => { const d = document.querySelector('[role="dialog"]'); return !!d && (d.textContent || '').includes(n) }, HAZARD_ROW, { timeout: 15000 }).catch(() => {})

    const cardBefore = await hazardCardText(page, HAZARD_ROW)
    check('隐患存在推进入口（' + HAZARD_ROW + ' 为「待整改」→ 动作「整改」）', /整改/.test(cardBefore) && !/验收/.test(cardBefore), cardBefore)

    await page.locator('[role="dialog"] div:has(button)').filter({ hasText: HAZARD_ROW }).last().locator('button:text-is("整改")').click({ timeout: 15000 })
    const cHazard = await confirmDialog(page, '确认将该隐患标记为已整改？')
    check('隐患推进确认弹窗提示（确认将该隐患标记为已整改？）', cHazard.ok, cHazard.txt.slice(0, 60))
    await waitForSuccessToast(page)
    const tHazard = await toastText(page)
    check('隐患推进成功提示（操作成功）', /操作成功/.test(tHazard), tHazard)
    await page.waitForFunction((n) => {
      const d = document.querySelector('[role="dialog"]')
      if (!d) return false
      const holders = Array.from(d.querySelectorAll('div')).filter((el) => (el.textContent || '').includes(n) && el.querySelector('button'))
      const el = holders[holders.length - 1]
      return !!el && /验收/.test(el.textContent || '')
    }, HAZARD_ROW, { timeout: 15000 }).catch(() => {})
    const cardAfter = await hazardCardText(page, HAZARD_ROW)
    check('隐患状态推进为「已整改」（入口「整改」→「验收」）', /验收/.test(cardAfter) && !/整改/.test(cardAfter), cardAfter)
    await page.screenshot({ path: join(outDir, 'safety-hazard.png') })

    check('无未捕获的页面 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    await browser.close().catch(() => {})
    clearTimeout(watchdog)
    stopDevServer()
  }

  const failed = results.filter((x) => !x).length
  console.log(failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过')
  process.exit(failed ? 1 : 0)
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); stopDevServer(); process.exit(2) })
