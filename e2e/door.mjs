#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：门禁管理页 web/src/pages/door（路由 /door，perm door:list）。
// 覆盖页面级业务动作，全程走 mock（VITE mock 默认开启），不触碰真实接口/设备：
//   - 列表 GET /doors（分页 + keyword 过滤）
//   - 新增 POST /doors、编辑 PUT /doors/:id
//   - 处置状态推进 POST /doors/:id/status（open -> acked -> closed）
//   - 删除 DELETE /doors/:id（含确认弹窗）
// 以 e2e/control.mjs 为骨架：自起 vite --port --strictPort、8min watchdog、findChromium、
// chromium.launchServer/connect、check(name, ok, detail) 计数、expectToast、dismissDialogs、Windows taskkill。
//   node e2e/door.mjs                                    # 自起 dev server（默认 5226），跑完自动关
//   node e2e/door.mjs --base-url http://localhost:5173    # 复用已在跑的服务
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
const port = Number(argOf('port', '5226'))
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
const rowCount = (page) => page.locator('table tbody tr').count()
const rowText = (page, needle) => page.evaluate((n) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(n))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, needle)
const dialogText = (page, role = 'dialog') => page.locator('[role="' + role + '"]').first().innerText().then(clamp).catch(() => '')
const waitRows = (page, n, timeout = 20000) => page.waitForFunction((want) => document.querySelectorAll('table tbody tr').length === want, n, { timeout }).catch(() => {})

/** 登录后「重要公告」弹窗带遮罩会拦截点击：循环关掉（「我知道了」/「全部已读（N 条）」/兜底最后一个按钮）。 */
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

/** 确认框：AlertDialogAction 为最后一个 button。返回弹窗文案与是否命中期望文案。 */
async function confirmAlert(page, expectText) {
  await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
  const txt = await dialogText(page, 'alertdialog')
  await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
  return { ok: txt.includes(expectText), txt }
}

/** 等待任意 toast 文本命中子串（忽略已驻留的旧 toast）。 */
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

  const ADD = '新增异动记录'
  const EDIT = '编辑'
  const DEL = '删除'
  const ACK = '确认'
  const CLOSE = '闭环'
  const SAVE = '保存'
  const OK = '操作成功'
  const ACK_ROW = '4 号平房仓'   // 基线 open（待处置），用于状态推进
  const NEW_WH = 'E2E 新增仓房'
  const EDITED_WH = 'E2E 已编辑仓房'

  try {
    /* ---------- 登录（localStorage mock-initialized 跳过向导 -> admin/admin123）---------- */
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

    /* ---------- 打开 /door，等表格就绪 ---------- */
    await page.goto(baseUrl + '/door', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    await dismissDialogs(page)
    const h1count = await page.locator('h1').filter({ hasText: '仓门异动' }).count()
    check('打开 /door：页面标题「仓门异动」渲染', h1count > 0, 'h1匹配=' + h1count)

    /* ---------- 表头关键列 + 基线数据 ---------- */
    const headers = clamp(await page.locator('table thead th').allInnerTexts().then((a) => a.join('|')).catch(() => ''))
    check('表头关键列齐全（所在仓房/仓门编号/异动类型/发生时间/状态）',
      ['所在仓房', '仓门编号', '异动类型', '发生时间', '状态'].every((h) => headers.includes(h)), headers.slice(0, 90))
    await waitRows(page, 6)
    const base = await rowCount(page)
    const body0 = clamp(await page.locator('table tbody').innerText().catch(() => ''))
    check('基线数据 6 行（M01~M06）', base === 6 && ['M01', 'M02', 'M03', 'M04', 'M05', 'M06'].every((x) => body0.includes(x)), 'rows=' + base + ' | ' + body0.slice(0, 50))
    await page.screenshot({ path: join(outDir, 'door-list.png') })

    /* ---------- 新增：表单 -> 保存 -> 列表 +1 ---------- */
    await page.locator('button:has-text("' + ADD + '")').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const addTxt = await dialogText(page)
    check('新增：点「新增异动记录」打开表单弹窗（含「所在仓房」字段）', addTxt.includes(ADD) && addTxt.includes('所在仓房'), addTxt.slice(0, 70))
    const addDlg = page.locator('[role="dialog"]').first()
    await addDlg.getByLabel('所在仓房').fill(NEW_WH)
    await addDlg.getByLabel('仓门编号').fill('E99')
    await addDlg.locator('button:has-text("' + SAVE + '")').click({ timeout: 15000 })
    const addToast = await expectToast(page, OK)
    check('新增：保存提示「' + OK + '」', addToast.includes(OK), addToast.slice(0, 50))
    await waitRows(page, 7)
    const afterAdd = await rowCount(page)
    const addedRow = await rowText(page, NEW_WH)
    check('新增：列表 6 -> 7 且出现「' + NEW_WH + '」行', afterAdd === 7 && addedRow.includes(NEW_WH), 'rows=' + afterAdd + ' | ' + addedRow.slice(0, 50))
    await page.screenshot({ path: join(outDir, 'door-add.png') })

    /* ---------- 编辑：改字段 -> 该行变化 ---------- */
    await page.locator('tr:has-text("' + NEW_WH + '") button[aria-label="' + EDIT + '"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const editDlg = page.locator('[role="dialog"]').first()
    const prefilled = await editDlg.getByLabel('所在仓房').inputValue().catch(() => '')
    check('编辑：弹窗打开且「所在仓房」预填原值', prefilled === NEW_WH, 'value=' + prefilled)
    await editDlg.getByLabel('所在仓房').fill(EDITED_WH)
    await editDlg.locator('button:has-text("' + SAVE + '")').click({ timeout: 15000 })
    const editToast = await expectToast(page, OK)
    await page.waitForFunction((n) => Array.from(document.querySelectorAll('table tbody tr')).some((t) => (t.textContent || '').includes(n) && !(t.textContent || '').includes('E2E 新增仓房')), EDITED_WH, { timeout: 15000 }).catch(() => {})
    const editedRow = await rowText(page, EDITED_WH)
    check('编辑：保存后该行变为「' + EDITED_WH + '」（提示「' + OK + '」）', editedRow.includes(EDITED_WH) && editToast.includes(OK), editedRow.slice(0, 60))
    await page.screenshot({ path: join(outDir, 'door-edit.png') })

    /* ---------- 状态推进：open -> acked（确认）---------- */
    await page.locator('tr:has-text("' + ACK_ROW + '") button[aria-label="' + ACK + '"]').first().click({ timeout: 15000 })
    const cAck = await confirmAlert(page, '确认该仓门异动？')
    const ackToast = await expectToast(page, OK)
    await page.waitForFunction((n) => { const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(n)); return !!tr && /已确认/.test(tr.textContent || '') }, ACK_ROW, { timeout: 15000 }).catch(() => {})
    const ackedRow = await rowText(page, ACK_ROW)
    check('状态推进「确认」：弹窗「确认该仓门异动？」-> 状态「待处置」->「已确认」',
      cAck.ok && /已确认/.test(ackedRow) && !/待处置/.test(ackedRow) && ackToast.includes(OK), cAck.txt.slice(0, 40) + ' | ' + ackedRow.slice(0, 45))

    /* ---------- 状态推进：acked -> closed（闭环，终态无动作入口）---------- */
    await page.locator('tr:has-text("' + ACK_ROW + '") button[aria-label="' + CLOSE + '"]').first().click({ timeout: 15000 })
    const cClose = await confirmAlert(page, '确认闭环该仓门异动？')
    await page.waitForFunction((n) => { const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(n)); return !!tr && /已闭环/.test(tr.textContent || '') }, ACK_ROW, { timeout: 15000 }).catch(() => {})
    const closedRow = await rowText(page, ACK_ROW)
    const closeBtnLeft = await page.locator('tr:has-text("' + ACK_ROW + '") button[aria-label="' + CLOSE + '"]').count()
    check('状态推进「闭环」：弹窗「确认闭环该仓门异动？」-> 状态「已闭环」（终态无动作入口）',
      cClose.ok && /已闭环/.test(closedRow) && closeBtnLeft === 0, cClose.txt.slice(0, 40) + ' | ' + closedRow.slice(0, 45))
    await page.screenshot({ path: join(outDir, 'door-status.png') })

    /* ---------- 删除：确认 -> -1 ---------- */
    await page.locator('tr:has-text("' + EDITED_WH + '") button[aria-label="' + DEL + '"]').first().click({ timeout: 15000 })
    const cDel = await confirmAlert(page, '确定要删除吗？此操作不可恢复。')
    const delToast = await expectToast(page, OK)
    await waitRows(page, 6)
    const afterDel = await rowCount(page)
    const delRowGone = !(await rowText(page, EDITED_WH)).includes(EDITED_WH)
    check('删除：确认弹窗「确定要删除吗？此操作不可恢复。」-> 列表 7 -> 6（提示「' + OK + '」）',
      cDel.ok && afterDel === 6 && delToast.includes(OK) && delRowGone, 'rows=' + afterDel + ' | ' + cDel.txt.slice(0, 40))
    await page.screenshot({ path: join(outDir, 'door-delete.png') })

    /* ---------- 筛选：限定 FilterBar 作用域（顶栏「全局搜索」与 FilterBar「搜索」aria-label 同名）---------- */
    const filterForm = page.locator('form:has(input[aria-label="关键词"])')
    await filterForm.locator('input[aria-label="关键词"]').fill('浅圆仓')
    await filterForm.locator('button[type="submit"]').click({ timeout: 15000 })
    await waitRows(page, 2)
    const filtered = await rowCount(page)
    const fBody = clamp(await page.locator('table tbody').innerText().catch(() => ''))
    const fOk = filtered === 2 && fBody.includes('浅圆仓') && !fBody.includes('平房仓')
    await filterForm.locator('button:has-text("重置")').click({ timeout: 15000 })
    await waitRows(page, 6)
    const resetRows = await rowCount(page)
    check('筛选：FilterBar 关键词「浅圆仓」命中 2 行，「重置」恢复 6 行', fOk && resetRows === 6, 'filtered=' + filtered + ' reset=' + resetRows)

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
