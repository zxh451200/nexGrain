#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：报表中心 /report —— 报表台账与表样模板的 CRUD、筛选、分页与生成/导出动作。
// 覆盖前端 web/src/pages/report，对应后端 internal/modules/report 的接口契约（全程走 mock）：
//   - 报表台账 GET/POST/PUT/DELETE /reports：新增 / 编辑 / 删除 / keyword 筛选 / 分页
//   - 生成报表 POST /reports/:id/generate；异步导出 POST /reports/export-async（进导出中心）
//   - 表样模板 GET/POST/PUT/DELETE /report-templates：新增 / 编辑 / 删除 / reportKind 筛选
// 分工：表样 JSON ↔ 表格双向同步、官方表样弹窗 25 张 由 e2e/smoke.mjs 深度覆盖；
//       官方表样 ↔ 甲方盖章件比对 由 e2e/p39.mjs 覆盖 —— 本脚本对上述只做轻量存在性断言，不重复深挖。
//   node e2e/report.mjs                                   # 自起 dev server（默认 5261），跑完自动关
//   node e2e/report.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5261'))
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
async function waitForServer(url, timeoutMs = 180000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try { const res = await fetch(url, { signal: AbortSignal.timeout(3000) }); if (res.status < 500) return true } catch { /* not up yet */ }
    await new Promise((r) => setTimeout(r, 700))
  }
  return false
}

const clamp = (s) => String(s || '').replace(/\s+/g, ' ').trim()

// 表格数据行文本（过滤加载骨架等空行）。
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr'))
    .map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim())
    .filter((t) => t.length > 0),
)
const rowText = (page, needle) => page.evaluate((n) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(n))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, needle)
// 分页「共 N 条」总数（页面仅一处）。
const readTotal = (page) => page.evaluate(() => {
  for (const n of Array.from(document.querySelectorAll('span'))) {
    const m = (n.textContent || '').trim().match(/^共\s*(\d+)\s*条$/)
    if (m && n.getClientRects().length) return Number(m[1])
  }
  return -1
})
async function waitTotal(page, want, timeout = 25000) {
  const deadline = Date.now() + timeout
  let last = -1
  while (Date.now() < deadline) { last = await readTotal(page); if (last === want) return last; await page.waitForTimeout(200) }
  return last
}
async function waitRows(page, want, timeout = 25000) {
  const deadline = Date.now() + timeout
  let n = -1
  while (Date.now() < deadline) { n = (await rowTexts(page)).length; if (n === want) return n; await page.waitForTimeout(200) }
  return n
}
const dialogText = (page) => page.locator('[role="dialog"]').last().innerText().then(clamp).catch(() => '')

// 重要公告弹窗带遮罩会拦截点击：循环关掉（「我知道了」/「全部已读」/兜底最后一个按钮）。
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
// 登录后 / 每次整页加载后等公告遮罩退场，再等一拍求稳。
async function settle(page) {
  await dismissDialogs(page)
  await page.waitForFunction(() => !document.querySelector('[role="dialog"]'), null, { timeout: 6000 }).catch(() => {})
  await page.waitForTimeout(500)
}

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

// 新增一条报表：打开弹窗 → 填「报表标题」→ 保存 → 等弹窗关闭。
async function addReport(page, title) {
  await page.locator('button:has-text("新增报表")').first().click({ timeout: 15000 })
  const dlg = page.locator('[role="dialog"]').last()
  await dlg.waitFor({ state: 'visible', timeout: 15000 })
  await dlg.locator('input').first().fill(title)
  await dlg.locator('button:has-text("保存")').first().click({ timeout: 15000 })
  await dlg.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})
}

async function main() {
  const watchdog = setTimeout(() => { console.error('脚本超时（>8min）'); stopDevServer(); process.exit(2) }, 8 * 60 * 1000)
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium')
  if (!explicit) {
    console.log('· 启动 dev server：vite --port ' + port)
    startDevServer()
    if (!(await waitForServer(baseUrl))) throw new Error('dev server 未在 180s 内就绪：' + baseUrl)
  }
  mkdirSync(outDir, { recursive: true })
  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 } })
  page.setDefaultNavigationTimeout(120000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  try {
    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123） ---------- */
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 60000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 120000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await settle(page)

    /* ---------- 打开 /report（首个 goto 放宽到 150s，失败重试一次） ---------- */
    for (let attempt = 1; attempt <= 2; attempt++) {
      try {
        await page.goto(baseUrl + '/report', { waitUntil: 'domcontentloaded', timeout: 150000 })
        await page.waitForSelector('[role="tab"]:text-is("报表台账")', { timeout: 60000 })
        break
      } catch (e) {
        if (attempt === 2) throw e
        await page.waitForTimeout(1500)
      }
    }
    await settle(page)

    /* ---------- C1：报表台账 Tab 与表格渲染（首屏 6 行 / 合计 6 条） ---------- */
    const tabsOk =
      (await page.locator('[role="tab"]:text-is("报表台账")').first().isVisible()) &&
      (await page.locator('[role="tab"]:text-is("表样模板")').first().isVisible())
    const rows0 = await waitRows(page, 6)
    const total0 = await waitTotal(page, 6)
    check('报表台账 Tab / 表样模板 Tab 渲染，台账首屏 6 行', tabsOk && rows0 === 6 && total0 === 6, 'rows=' + rows0 + ' total=' + total0)
    await page.screenshot({ path: join(outDir, 'report-ledger.png') })

    /* ---------- C2：台账行操作入口齐全 ---------- */
    const genBtns = await page.locator('tr button[aria-label="生成报表"]').count()
    const editBtns = await page.locator('tr button[aria-label="编辑"]').count()
    const delBtns = await page.locator('tr button[aria-label="删除"]').count()
    check('台账行操作入口齐全（生成报表 / 编辑 / 删除）', genBtns >= 6 && editBtns >= 6 && delBtns >= 6, '生成=' + genBtns + ' 编辑=' + editBtns + ' 删除=' + delBtns)

    /* ---------- C3/C4：新增报表（弹窗标题 + 保存 toast + 合计 +1） ---------- */
    await page.locator('button:has-text("新增报表")').first().click({ timeout: 15000 })
    const addDlg = page.locator('[role="dialog"]').last()
    await addDlg.waitFor({ state: 'visible', timeout: 15000 })
    const addTitle = await dialogText(page)
    await addDlg.locator('input').first().fill('E2E 月度报表')
    await page.screenshot({ path: join(outDir, 'report-add.png') })
    await addDlg.locator('button:has-text("保存")').first().click({ timeout: 15000 })
    const addToast = await expectToast(page, '操作成功')
    await addDlg.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})
    const total1 = await waitTotal(page, total0 + 1)
    check('新增报表弹窗标题「新增报表」', addTitle.includes('新增报表'), addTitle.slice(0, 60))
    check('新增报表保存提示「操作成功」且合计 +1', addToast.includes('操作成功') && total1 === total0 + 1, 'toast=' + addToast.slice(0, 30) + ' total=' + total1)

    /* ---------- 补齐台账，越过单页 10 条以覆盖分页 ---------- */
    for (let i = 0; i < 5; i++) await addReport(page, 'E2E 台账补数 ' + (i + 1))

    /* ---------- C5：分页（合计 12 → 两页；第 1 页 10 行，「下一页」可翻；第 2 页 2 行） ---------- */
    const totalPage = await waitTotal(page, 12)
    const rowsPage1 = await waitRows(page, 10)
    const nextEnabled = await page.locator('button[aria-label="下一页"]').first().isEnabled()
    await page.locator('button[aria-label="下一页"]').first().click({ timeout: 15000 })
    const rowsPage2 = await waitRows(page, 2)
    const totalPage2 = await readTotal(page)
    await page.screenshot({ path: join(outDir, 'report-pagination.png') })
    await page.locator('button[aria-label="上一页"]').first().click({ timeout: 15000 })
    await waitRows(page, 10)
    check(
      '分页：合计 12 条跨两页，第 1 页 10 行、下一页可翻至第 2 页 2 行',
      totalPage === 12 && rowsPage1 === 10 && nextEnabled && rowsPage2 === 2 && totalPage2 === 12,
      'total=' + totalPage + ' p1=' + rowsPage1 + ' next=' + nextEnabled + ' p2=' + rowsPage2 + ' total2=' + totalPage2,
    )

    /* ---------- C6：keyword 筛选「粮情」命中 1 条，并「重置」恢复 ---------- */
    const ledgerForm = page.locator('form:has(input[placeholder="搜索关键字"])')
    await ledgerForm.locator('input').first().fill('粮情')
    await ledgerForm.locator('button:has-text("搜索")').first().click({ timeout: 15000 })
    const totalFiltered = await waitTotal(page, 1)
    const filteredRow = (await rowTexts(page))[0] || ''
    await page.screenshot({ path: join(outDir, 'report-filter.png') })
    await ledgerForm.locator('button:has-text("重置")').first().click({ timeout: 15000 })
    const totalReset = await waitTotal(page, 12)
    check(
      '筛选关键字「粮情」命中 1 条；「重置」后恢复合计 12 条',
      totalFiltered === 1 && filteredRow.includes('粮情检测日报') && totalReset === 12,
      'filtered=' + totalFiltered + ' row=' + filteredRow.slice(0, 24) + ' reset=' + totalReset,
    )

    /* ---------- C7：编辑报表（弹窗「编辑报表」+ 保存「操作成功」+ 新标题可检索） ---------- */
    await page.locator('tr:has-text("粮情检测日报") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    const editDlg = page.locator('[role="dialog"]').last()
    await editDlg.waitFor({ state: 'visible', timeout: 15000 })
    const editTitle = await dialogText(page)
    await editDlg.locator('input').first().fill('E2E 检定日报改')
    await page.screenshot({ path: join(outDir, 'report-edit.png') })
    await editDlg.locator('button:has-text("保存")').first().click({ timeout: 15000 })
    const editToast = await expectToast(page, '操作成功')
    await editDlg.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})
    await ledgerForm.locator('input').first().fill('E2E 检定日报改')
    await ledgerForm.locator('button:has-text("搜索")').first().click({ timeout: 15000 })
    const totalEdited = await waitTotal(page, 1)
    const editedRow = (await rowTexts(page))[0] || ''
    await ledgerForm.locator('button:has-text("重置")').first().click({ timeout: 15000 })
    await waitTotal(page, 12)
    check(
      '编辑报表：弹窗「编辑报表」+ 保存「操作成功」+ 新标题「E2E 检定日报改」可检索',
      editTitle.includes('编辑报表') && editToast.includes('操作成功') && totalEdited === 1 && editedRow.includes('E2E 检定日报改'),
      'title=' + editTitle.slice(0, 20) + ' toast=' + editToast.slice(0, 20) + ' total=' + totalEdited,
    )

    /* ---------- C8：生成报表（「报表已生成」+ 状态转 generated） ---------- */
    await page.locator('tr:has-text("储备粮质量月报") button[aria-label="生成报表"]').first().click({ timeout: 15000 })
    const genToast = await expectToast(page, '报表已生成')
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => tr.textContent.includes('储备粮质量月报') && tr.textContent.includes('generated')),
      null,
      { timeout: 15000 },
    ).catch(() => {})
    const genRow = await rowText(page, '储备粮质量月报')
    await page.screenshot({ path: join(outDir, 'report-generate.png') })
    check('生成报表提示「报表已生成」且状态推进为 generated', genToast.includes('报表已生成') && /generated/.test(genRow), 'toast=' + genToast.slice(0, 24) + ' row=' + genRow.slice(0, 40))

    /* ---------- C9：异步导出（「已提交到导出中心」） ---------- */
    await page.locator('button:has-text("导出")').first().click({ timeout: 15000 })
    const exportToast = await expectToast(page, '已提交到导出中心')
    check('异步导出提示「已提交到导出中心」', exportToast.includes('已提交到导出中心'), exportToast.slice(0, 40))

    /* ---------- 切「表样模板」Tab ---------- */
    await page.locator('[role="tab"]:text-is("表样模板")').first().click({ timeout: 15000 })
    await page.waitForSelector('button:has-text("新增表样")', { timeout: 30000 })
    await settle(page)

    /* ---------- C10：表样 Tab 渲染（合计 3 条 + 新增/官方入口） ---------- */
    const tplTotal0 = await waitTotal(page, 3)
    const tplRows0 = await waitRows(page, 3)
    const tplAddEntry = await page.locator('button:has-text("新增表样")').first().isVisible()
    const tplOfficialEntry = await page.locator('button:has-text("官方表样")').first().isVisible()
    await page.screenshot({ path: join(outDir, 'report-template-list.png') })
    check(
      '表样模板 Tab 渲染（合计 3 条 + 新增表样 / 官方表样入口）',
      tplTotal0 === 3 && tplRows0 === 3 && tplAddEntry && tplOfficialEntry,
      'total=' + tplTotal0 + ' rows=' + tplRows0,
    )

    /* ---------- C11：表样筛选 适用报表类型=quarterly 命中「仓储安全季报」 ---------- */
    const tplForm = page.locator('form:has(input[placeholder="搜索表样名称 / 编码"])')
    await tplForm.locator('input[placeholder="适用报表类型"]').fill('quarterly')
    await tplForm.locator('button:has-text("搜索")').first().click({ timeout: 15000 })
    const tplTotalF = await waitTotal(page, 1)
    const tplRowF = (await rowTexts(page))[0] || ''
    await page.screenshot({ path: join(outDir, 'report-template-filter.png') })
    await tplForm.locator('button:has-text("重置")').first().click({ timeout: 15000 })
    await waitTotal(page, 3)
    check('表样筛选「适用报表类型=quarterly」命中「仓储安全季报」', tplTotalF === 1 && tplRowF.includes('仓储安全季报'), 'total=' + tplTotalF + ' row=' + tplRowF.slice(0, 30))

    /* ---------- C12：新增表样（弹窗「新增表样」+ 保存「操作成功」+ 合计 +1） ---------- */
    await page.locator('button:has-text("新增表样")').first().click({ timeout: 15000 })
    const tplAddDlg = page.locator('[role="dialog"]').last()
    await tplAddDlg.waitFor({ state: 'visible', timeout: 15000 })
    const tplAddTitle = await dialogText(page)
    await page.fill('#tpl-name', 'E2E 表样A')
    await page.fill('#tpl-code', 'E2E-TPL-A')
    await page.fill('#tpl-kind', 'daily')
    await tplAddDlg.locator('input[placeholder="列 key"]').first().fill('warehouse')
    await page.screenshot({ path: join(outDir, 'report-template-add.png') })
    await tplAddDlg.locator('button:has-text("保存")').first().click({ timeout: 15000 })
    const tplAddToast = await expectToast(page, '操作成功')
    await tplAddDlg.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})
    const tplTotal1 = await waitTotal(page, 4)
    check(
      '新增表样：弹窗「新增表样」+ 保存「操作成功」+ 合计 +1',
      tplAddTitle.includes('新增表样') && tplAddToast.includes('操作成功') && tplTotal1 === 4,
      'title=' + tplAddTitle.slice(0, 16) + ' toast=' + tplAddToast.slice(0, 16) + ' total=' + tplTotal1,
    )

    /* ---------- C13：编辑表样（弹窗「编辑表样」+ 名称更新） ---------- */
    await page.locator('tr:has-text("E2E 表样A") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    const tplEditDlg = page.locator('[role="dialog"]').last()
    await tplEditDlg.waitFor({ state: 'visible', timeout: 15000 })
    const tplEditTitle = await dialogText(page)
    await page.fill('#tpl-name', 'E2E 表样A（改）')
    await tplEditDlg.locator('button:has-text("保存")').first().click({ timeout: 15000 })
    const tplEditToast = await expectToast(page, '操作成功')
    await tplEditDlg.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => tr.textContent.includes('E2E 表样A（改）')),
      null,
      { timeout: 15000 },
    ).catch(() => {})
    const tplEditedRow = await rowText(page, 'E2E 表样A（改）')
    check(
      '编辑表样：弹窗「编辑表样」+ 保存「操作成功」+ 名称更新为「E2E 表样A（改）」',
      tplEditTitle.includes('编辑表样') && tplEditToast.includes('操作成功') && tplEditedRow.includes('E2E 表样A（改）'),
      'title=' + tplEditTitle.slice(0, 16) + ' row=' + tplEditedRow.slice(0, 24),
    )

    /* ---------- C14：删除表样（确认弹窗 + 「操作成功」+ 合计 -1） ---------- */
    await page.locator('tr:has-text("E2E 表样A") button[aria-label="删除"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const delConfirm = await page.locator('[role="alertdialog"]').first().innerText().then(clamp)
    await page.screenshot({ path: join(outDir, 'report-template-delete.png') })
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const delToast = await expectToast(page, '操作成功')
    const tplTotal2 = await waitTotal(page, 3)
    check(
      '删除表样：确认弹窗「确定要删除吗？」+「操作成功」+ 合计 -1',
      delConfirm.includes('确定要删除吗？') && delToast.includes('操作成功') && tplTotal2 === 3,
      'confirm=' + delConfirm.slice(0, 24) + ' toast=' + delToast.slice(0, 16) + ' total=' + tplTotal2,
    )

    /* ---------- C15：官方表样弹窗存在性（轻量，不重复 smoke/p39 的深挖） ---------- */
    await page.locator('button:has-text("官方表样")').first().click({ timeout: 15000 })
    const offDlg = page.locator('[role="dialog"]').last()
    await offDlg.waitFor({ state: 'visible', timeout: 15000 })
    await page.waitForFunction(() => /比对盖章件/.test((document.querySelector('[role="dialog"]') || {}).textContent || ''), null, { timeout: 15000 }).catch(() => {})
    const offText = await dialogText(page)
    check('官方表样弹窗打开且含「比对盖章件」区块', offText.includes('官方表样') && offText.includes('比对盖章件'), offText.slice(0, 40))
    await page.keyboard.press('Escape')

    /* ---------- C16：无未捕获的页面 JS 错误 ---------- */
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