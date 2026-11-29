#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：能耗碳排 energy 页 —— 列表渲染 / 筛选 / 新增 / 编辑 / 删除闭环。
// 全程走 mock（VITE mock 默认开启），不触碰真实后端与设备。
//   node e2e/energy.mjs                                   # 自起 dev server（默认 5220），跑完自动关
//   node e2e/energy.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5220'))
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

// 文案常量（取自 web/src/pages/energy/locales/zh-CN.json 与框架 common / dataTable）
const SEARCH_PLACEHOLDER = '搜索仓房、计量点、备注'
const WAREHOUSE_PLACEHOLDER = '仓房或库区'
const DELETE_CONFIRM = '确定要删除吗？此操作不可恢复。'
const SUCCESS_TOAST = '操作成功'
const TOTAL = (n) => '共 ' + n + ' 条'

const clamp = (s) => String(s || '').replace(/\s+/g, ' ').trim()
const bodyText = (page) => page.locator('body').innerText().then(clamp).catch(() => '')
const dialogText = (page, role = 'dialog') => page.locator('[role="' + role + '"]').first().innerText().then(clamp).catch(() => '')
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)

const waitBody = (page, sub, timeout = 30000) =>
  page.waitForFunction((s) => (document.body.innerText || '').includes(s), sub, { timeout }).then(() => true).catch(() => false)

const waitRow = (page, needle, timeout = 30000) =>
  page.waitForFunction((n) => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes(n)), needle, { timeout }).then(() => true).catch(() => false)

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

    /* ---------- 打开 /energy ---------- */
    await page.goto(baseUrl + '/energy', { waitUntil: 'domcontentloaded' })
    await dismissDialogs(page)
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    await waitBody(page, TOTAL(17))
    await dismissDialogs(page)

    const body0 = await bodyText(page)
    check(
      '能耗页渲染（标题 + 统计卡 + 月度趋势图）',
      /能耗碳排/.test(body0) && /碳排放总量/.test(body0) && /总电耗/.test(body0) && /总费用/.test(body0) && /单位储粮能耗/.test(body0) && /能耗与碳排月度趋势/.test(body0),
      body0.slice(0, 120),
    )
    const rows0 = await rowTexts(page)
    check(
      '表格表头 + 基线真实数据',
      /仓房\/库区/.test(body0) && /计量点\/表号/.test(body0) && /能耗类型/.test(body0) && /3号立筒仓/.test(body0) && /油表 D-02/.test(body0),
      'rows=' + rows0.length,
    )
    check('分页基线（共 17 条 / 当页 10 行）', /共 17 条/.test(body0) && rows0.length === 10, 'rows=' + rows0.length)
    await page.screenshot({ path: join(outDir, 'energy-list.png') })

    // 筛选栏表单：页面顶部「全局搜索」按钮的 aria-label 也叫「搜索」，用表单作用域避免误点。
    const filterForm = page.locator('form:has(input[placeholder="' + SEARCH_PLACEHOLDER + '"])')

    /* ---------- 关键字筛选 → 共 3 条 ---------- */
    await filterForm.getByPlaceholder(SEARCH_PLACEHOLDER).fill('3号立筒仓')
    await filterForm.locator('button[type="submit"]').click()
    const kwOk = await waitBody(page, TOTAL(3))
    const kwRows = await rowTexts(page)
    check('关键字筛选生效（3号立筒仓 → 共 3 条且行内命中）', kwOk && kwRows.length === 3 && kwRows.every((t) => t.includes('3号立筒仓')), 'rows=' + kwRows.length + ' :: ' + kwRows.join(' | ').slice(0, 80))
    await page.screenshot({ path: join(outDir, 'energy-filter-keyword.png') })
    await filterForm.getByRole('button', { name: '重置' }).click()
    check('重置筛选恢复全量（共 17 条）', await waitBody(page, TOTAL(17)), 'reset')

    /* ---------- 仓房筛选 → 共 6 条 ---------- */
    await filterForm.getByPlaceholder(WAREHOUSE_PLACEHOLDER).fill('2号浅圆仓')
    await filterForm.locator('button[type="submit"]').click()
    const whOk = await waitBody(page, TOTAL(6))
    const whRows = await rowTexts(page)
    check('仓房筛选生效（2号浅圆仓 → 共 6 条且行内命中）', whOk && whRows.length === 6 && whRows.every((t) => t.includes('2号浅圆仓')), 'rows=' + whRows.length)
    await filterForm.getByRole('button', { name: '重置' }).click()
    check('重置筛选再次恢复全量（共 17 条）', await waitBody(page, TOTAL(17)), 'reset2')

    /* ---------- 新增：空必填校验 → 保存成功，总数 17 → 18 ---------- */
    await page.getByRole('button', { name: '新增能耗记录' }).click()
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.locator('[role="dialog"] button[type="submit"]').click()
    const vOk = await page
      .waitForFunction(() => (document.querySelector('[role="dialog"]')?.textContent || '').includes('请填写仓房/库区'), null, { timeout: 8000 })
      .then(() => true)
      .catch(() => false)
    check('新增表单空必填提交出现校验文案（请填写仓房/库区）', vOk, 'validation')
    await page.screenshot({ path: join(outDir, 'energy-form-validation.png') })

    await page.locator('[role="dialog"]').getByLabel('仓房/库区').fill('E2E新增仓')
    await page.locator('[role="dialog"]').getByLabel('用量').fill('123.5')
    await page.locator('[role="dialog"] button[type="submit"]').click()
    const addToast = await expectToast(page, SUCCESS_TOAST)
    const addOk = addToast.includes(SUCCESS_TOAST) && (await waitBody(page, TOTAL(18), 15000))
    check('新增保存成功（toast「操作成功」且总数 17 → 18）', addOk, addToast.slice(0, 60))

    /* ---------- 编辑一条：改仓房 → 该行变化 ---------- */
    await page.locator('tr:has-text("油表 D-02") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.locator('[role="dialog"]').getByLabel('仓房/库区').fill('E2E编辑仓')
    await page.locator('[role="dialog"] button[type="submit"]').click()
    const editToast = await expectToast(page, SUCCESS_TOAST)
    const editRowOk = (await waitRow(page, 'E2E编辑仓', 15000)) && (await rowTexts(page)).some((t) => t.includes('油表 D-02') && t.includes('E2E编辑仓'))
    check('编辑保存成功（该行仓房变为 E2E编辑仓）', editToast.includes(SUCCESS_TOAST) && editRowOk, 'row=' + (await rowTexts(page)).filter((t) => t.includes('油表 D-02')).join(' | ').slice(0, 80))
    await page.screenshot({ path: join(outDir, 'energy-after-edit.png') })

    /* ---------- 删除：确认弹窗文案命中 → 总数 18 → 17 ---------- */
    await page.locator('tr:has-text("E2E编辑仓") button[aria-label="删除"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const confirmTxt = await dialogText(page, 'alertdialog')
    check('删除确认弹窗命中「' + DELETE_CONFIRM + '」', confirmTxt.includes(DELETE_CONFIRM), confirmTxt.slice(0, 80))
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const delToast = await expectToast(page, SUCCESS_TOAST)
    const delOk = delToast.includes(SUCCESS_TOAST) && (await waitBody(page, TOTAL(17), 15000))
    check('删除成功（总数 18 → 17）', delOk, delToast.slice(0, 60))
    await page.screenshot({ path: join(outDir, 'energy-after-delete.png') })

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