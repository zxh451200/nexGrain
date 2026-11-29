#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：质检「不合格处置」闭环（POST /qualities/:id/dispose）。
// 登录 → /quality 台账 → 未处置行点「不合格处置」→ 弹窗显示当前结论 → 选处置结论 →
// 提交 → 成功 toast（含留痕版本）→ 该行徽标变结论、处置入口消失（已处置不可重复）。
//   node e2e/quality.mjs                                   # 自起 dev server（默认 5211），跑完自动关
//   node e2e/quality.mjs --base-url http://localhost:5173   # 复用已在跑的服务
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
const port = Number(argOf('port', '5211'))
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

/** 关闭登录后弹的重要公告（AnnouncementPopup：「我知道了」/「全部已读（N 条）」）；整页 reload 后会重弹，故每次导航后都要调用。 */
async function closeAnnouncement(page, timeoutMs = 8000) {
  const deadline = Date.now() + timeoutMs
  const btn = page.locator('[role="dialog"] button:has-text("我知道了"), [role="dialog"] button:has-text("全部已读")').first()
  while (Date.now() < deadline) {
    if (await btn.count()) {
      await btn.click({ timeout: 3000 }).catch(() => {})
      await page.waitForTimeout(500)
      return true
    }
    await page.waitForTimeout(300)
  }
  return false
}

const dialogText = async (page) => (await page.locator('[role="dialog"]').first().innerText().catch(() => '')).replace(/\s+/g, ' ')
/** 返回包含指定样品编号的表格行文本（找不到返回空串）。 */
const rowText = (page, sampleNo) => page.evaluate((no) => {
  const tr = Array.from(document.querySelectorAll('tr')).find((t) => (t.textContent || '').includes(no))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, sampleNo)

const SAMPLE = 'QY-2026-0002'         // mock 未处置行：result='水分超标，建议降等收购'
const PICKED = '拒收退货'              // DISPOSITIONS rejected → quality.disposition.rejected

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
    /* ---------- 登录（照 duty.mjs：先置 mock-initialized 再 reload） ---------- */
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]')
    await page.waitForFunction(() => /dashboard/.test(location.pathname), null, { timeout: 30000 }).catch(() => {})
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())

    /* ---------- 质检台账 ---------- */
    await page.goto(baseUrl + '/quality', { waitUntil: 'domcontentloaded' })
    await closeAnnouncement(page)
    await page.waitForSelector('tr:has-text("QY-2026-0002")', { timeout: 20000 })
    const body = await page.locator('body').innerText()
    check('质检台账渲染（表头 + 真实数据）', /样品编号/.test(body) && /粮种/.test(body) && /水分/.test(body) && /检验结果/.test(body) && /(小麦|玉米|稻谷)/.test(body), body.replace(/\s+/g, ' ').slice(0, 120))
    const beforeRow = await rowText(page, SAMPLE)
    check('未处置行存在（含真实业务结论文本）', beforeRow.includes(SAMPLE) && beforeRow.includes('玉米') && beforeRow.includes('水分超标'), beforeRow.slice(0, 90))

    /* ---------- 打开不合格处置弹窗 ---------- */
    const disposeEntry = page.locator('tr:has-text("' + SAMPLE + '") button[aria-label="不合格处置"]')
    check('未处置行有「不合格处置」入口', (await disposeEntry.count()) === 1, 'count=' + (await disposeEntry.count()))
    await disposeEntry.first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const dlg = await dialogText(page)
    check('弹出「不合格处置」弹窗并显示当前结论', /不合格处置/.test(dlg) && /当前结论/.test(dlg) && /水分超标/.test(dlg), dlg.slice(0, 100))

    /* ---------- 选择处置结论并提交 ---------- */
    await page.click('#quality-dispose-result', { timeout: 15000 })
    await page.getByRole('option', { name: PICKED, exact: true }).click({ timeout: 15000 })
    await page.click('button[type="submit"]:has-text("提交处置")', { timeout: 15000 })
    await page.waitForSelector('[data-sonner-toast]', { timeout: 15000 })
    const toast = (await page.locator('[data-sonner-toast]').first().innerText()).replace(/\s+/g, ' ')
    check('处置成功提示（含处置语义 / 留痕版本）', /处置完成/.test(toast) && /留痕版本\s*v\d+/.test(toast), toast)
    await page.screenshot({ path: join(outDir, 'quality-dispose.png') })

    /* ---------- 列表回写：结论徽标更新 + 入口消失 ---------- */
    await page.waitForFunction(({ no, picked }) => {
      const tr = Array.from(document.querySelectorAll('tr')).find((t) => (t.textContent || '').includes(no))
      return !!tr && (tr.textContent || '').includes(picked)
    }, { no: SAMPLE, picked: PICKED }, { timeout: 15000 }).catch(() => {})
    const afterRow = await rowText(page, SAMPLE)
    check('该行结论徽标变为所选结论', afterRow.includes(PICKED) && !afterRow.includes('水分超标'), afterRow.slice(0, 90))
    const entryAfter = await page.locator('tr:has-text("' + SAMPLE + '") button[aria-label="不合格处置"]').count()
    check('已处置行不可重复处置（入口消失）', entryAfter === 0, 'count=' + entryAfter)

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
