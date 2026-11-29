#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：导出中心 —— 列表渲染 / 下载 / 类型与状态筛选 / 重试 / 删除闭环。
// 覆盖框架模块 web/src/framework/modules/exportcenter（路由 path=jobs，URL=/jobs）与 /jobs* 契约；
// 全程走 mock（`exportcenter.mock.ts` 预置：成功可下载的 users-20260116.csv + 失败「没有符合条件的数据」）。
//   node e2e/exportcenter.mjs                                   # 自起 dev server（默认 5219），跑完自动关
//   node e2e/exportcenter.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5219'))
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

// 导出中心表格每一行的可见文本（排除 loading 骨架行）。
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const countWith = async (page, sub) => (await rowTexts(page)).filter((t) => t.includes(sub)).length
const headText = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table thead th')).map((th) => (th.textContent || '').trim()).join(' | '),
)
const rowCount = (page) => page.locator('table tbody tr').count()
const waitRows = (page, n, timeout = 20000) => page.waitForFunction((want) => document.querySelectorAll('table tbody tr').length === want, n, { timeout }).catch(() => {})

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

// 在筛选栏某个下拉里选值（Radix Select：触发器带 id，选项 role=option）。
async function selectOption(page, triggerId, label) {
  await page.click('#' + triggerId, { timeout: 15000 })
  await page.locator('[role="option"]').filter({ hasText: label }).first().click({ timeout: 15000 })
}
const applyFilter = (page) => page.locator('button[type="submit"]:has-text("搜索")').first().click({ timeout: 15000 })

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
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 }, acceptDownloads: true })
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

    /* ---------- 打开 /jobs，断言表头 + 基线数据 ---------- */
    await page.goto(baseUrl + '/jobs', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    await dismissDialogs(page)
    await waitRows(page, 2)
    const head = await headText(page)
    check('导出中心表头渲染（任务类型 / 状态 / 进度）', /任务类型/.test(head) && /状态/.test(head) && /进度/.test(head), head)

    const rows0 = await rowTexts(page)
    check('基线任务列表 2 行', rows0.length === 2, 'rows=' + rows0.length)
    const done0 = await countWith(page, '已完成')
    const failed0 = await countWith(page, '失败')
    check('基线含「已完成」与「失败」各一', done0 === 1 && failed0 === 1, 'done=' + done0 + ' failed=' + failed0)
    const failedRow = rows0.find((t) => t.includes('失败')) || ''
    check('失败行展示错误原因「没有符合条件的数据」', failedRow.includes('没有符合条件的数据'), failedRow.slice(0, 90))
    await page.screenshot({ path: join(outDir, 'exportcenter-baseline.png') })

    /* ---------- 「已完成」行下载结果文件 ---------- */
    {
      const dlp = page.waitForEvent('download', { timeout: 15000 }).catch(() => null)
      await page.locator('tr:has-text("已完成") button[aria-label="下载"]').first().click({ timeout: 15000 })
      const dl = await dlp
      let name = ''
      if (dl) { name = dl.suggestedFilename(); try { await dl.saveAs(join(outDir, 'exportcenter-download.csv')) } catch { /* ignore */ } }
      check('「已完成」行下载捕获文件名 users-20260116.csv', name === 'users-20260116.csv', name || 'no-download')
    }

    /* ---------- 状态筛选「失败」→ 只剩 1 行 ---------- */
    await selectOption(page, 'job-status', '失败')
    await applyFilter(page)
    await waitRows(page, 1)
    const filteredStatus = await rowTexts(page)
    check('状态筛选「失败」后仅 1 行且为「失败」', filteredStatus.length === 1 && filteredStatus[0].includes('失败') && !filteredStatus[0].includes('已完成'), 'rows=' + filteredStatus.length + ' | ' + (filteredStatus[0] || '').slice(0, 60))
    await page.screenshot({ path: join(outDir, 'exportcenter-filter-status.png') })

    /* ---------- 重置后按类型筛选「用户导出」→ 仍 2 行 ---------- */
    await page.locator('button:has-text("重置")').first().click({ timeout: 15000 })
    await waitRows(page, 2)
    await selectOption(page, 'job-type', '用户导出')
    await applyFilter(page)
    await waitRows(page, 2)
    const filteredType = await rowTexts(page)
    check('类型筛选「用户导出」后仍为 2 行', filteredType.length === 2, 'rows=' + filteredType.length)
    await page.screenshot({ path: join(outDir, 'exportcenter-filter-type.png') })

    /* ---------- 清空筛选，重试「失败」行 → 状态推进「已完成」 ---------- */
    await page.locator('button:has-text("重置")').first().click({ timeout: 15000 })
    await waitRows(page, 2)
    await page.locator('tr:has-text("失败") button[aria-label="重试"]').first().click({ timeout: 15000 })
    const retryToast = await expectToast(page, '已重新提交')
    check('失败行「重试」提示「已重新提交」', retryToast.includes('已重新提交'), retryToast.slice(0, 60) || 'no-toast')
    await page.waitForFunction(() => Array.from(document.querySelectorAll('table tbody tr')).filter((tr) => /已完成/.test(tr.textContent || '')).length === 2, null, { timeout: 30000 }).catch(() => {})
    const doneAfter = await countWith(page, '已完成')
    check('重试后该任务推进为「已完成」（2 行均完成）', doneAfter === 2, 'done=' + doneAfter)
    await page.screenshot({ path: join(outDir, 'exportcenter-retried.png') })

    /* ---------- 删除「已完成」行 → 确认弹窗 → toast → 行数 -1 ---------- */
    const before = await rowCount(page)
    await page.locator('tr:has-text("已完成") button[aria-label="删除"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const dlg = await page.locator('[role="alertdialog"]').first().innerText().then((s) => s.replace(/\s+/g, ' ').trim()).catch(() => '')
    check('删除确认弹窗命中「确定删除该任务及其结果文件？此操作不可恢复。」', dlg.includes('确定删除该任务及其结果文件？此操作不可恢复。'), dlg.slice(0, 80))
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const delToast = await expectToast(page, '已删除')
    check('删除成功提示「已删除」', delToast.includes('已删除'), delToast.slice(0, 60) || 'no-toast')
    await waitRows(page, before - 1)
    const after = await rowCount(page)
    check('删除后列表行数 -1（' + before + ' → ' + after + '）', after === before - 1, 'rows=' + after)
    await page.screenshot({ path: join(outDir, 'exportcenter-deleted.png') })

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
