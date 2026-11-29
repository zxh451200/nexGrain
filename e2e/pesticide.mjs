#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：药剂管理 pesticide 页 —— 台账 / 筛选 / 增删改 / 流转台账 / 异步导出。
// 覆盖 web/src/pages/pesticide（路由 /pesticide，perm pesticide:list）：
//   - 台账渲染（GET /pesticides）：表头 + 基线数据 + 总数
//   - 筛选（keyword）与重置：先改条件、再点「搜索」才生效
//   - 新增（POST /pesticides）必填校验 + 列表 +1、编辑（PUT /pesticides/:id）、删除（DELETE /pesticides/:id，确认后 -1）
//   - 流转台账弹窗（GET /pesticides/:id/ledger，只读）
//   - 异步导出（POST /pesticides/export-async → toast「已提交到导出中心」）
// 不覆盖「药剂流转 + 双人复核（同人复核被拒 / 不同人通过）」动作本身 —— 那由 e2e/smoke.mjs 负责；本脚本仅做行内入口的轻量存在性。
//   node e2e/pesticide.mjs                                  # 自起 dev server（默认 5265），跑完自动关
//   node e2e/pesticide.mjs --base-url http://localhost:5173 # 复用已在跑的服务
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
const port = Number(argOf('port', '5265'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out'))

const results = []
const check = (name, ok, detail = '') => { results.push(ok); console.log((ok ? 'PASS  ' : 'FAIL  ') + name + (detail ? '  — ' + detail : '')) }
const clamp = (s) => String(s || '').replace(/\s+/g, ' ').trim()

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

// 硬导航：冷启动慢，首个 goto 给足 150s 且失败重试一次
async function gotoHard(page, url, timeout = 150000, tries = 2) {
  for (let attempt = 1; attempt <= tries; attempt++) {
    try { await page.goto(url, { waitUntil: 'domcontentloaded', timeout }); return }
    catch (e) { if (attempt === tries) throw e; await page.waitForTimeout(1500) }
  }
}

// 公告类遮罩会拦截点击：循环关掉（「我知道了」/「全部已读（N 条）」/兜底最后一个按钮）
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

// 登录后公告弹窗 1~3s 才出现 → 关一次、等稳、再关一次
async function settleAnnouncements(page) {
  await dismissDialogs(page)
  await page.waitForTimeout(2500)
  await dismissDialogs(page)
}

// 等待任意 toast 文本命中子串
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

// 变更前先等旧 toast 消失，避免误命中上一步残留的「操作成功」
async function toastsGone(page, timeout = 12000) {
  const deadline = Date.now() + timeout
  while (Date.now() < deadline) {
    const n = await page.locator('[data-sonner-toast]').count().catch(() => 0)
    if (!n) return
    await page.waitForTimeout(250)
  }
}

async function waitNoDialog(page, timeout = 10000) {
  await page.waitForFunction(() => !document.querySelector('[role="dialog"]'), null, { timeout }).catch(() => {})
}

const bodyText = (page) => page.locator('body').innerText().then(clamp).catch(() => '')
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()))
const totalCount = async (page) => { const m = /共\s*(\d+)\s*条/.exec(await bodyText(page)); return m ? Number(m[1]) : -1 }

// 登录：mock-initialized 跳过向导 → admin/admin123（照抄 control.mjs，失败重试一次）
async function login(page) {
  for (let attempt = 1; attempt <= 2; attempt++) {
    try {
      await gotoHard(page, baseUrl + '/', 150000, attempt === 1 ? 2 : 1)
      await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
      await page.reload({ waitUntil: 'domcontentloaded', timeout: 120000 })
      await page.waitForSelector('input[name="username"]', { timeout: 120000 })
      await page.fill('input[name="username"]', 'admin')
      await page.fill('input[name="password"]', 'admin123')
      await page.click('button[type="submit"]', { noWaitAfter: true })
      await page.waitForURL(/dashboard/, { timeout: 60000 })
      if (/dashboard/.test(page.url())) return
    } catch { /* retry */ }
  }
}

async function main() {
  const watchdog = setTimeout(() => { console.error('脚本超时（>8min）'); stopDevServer(); process.exit(2) }, 8 * 60 * 1000)
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium：请先 npx playwright install chromium，或设 PLAYWRIGHT_EXECUTABLE')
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

  const UNIQUE1 = 'E2E新增-' + Date.now()   // 新增用
  const UNIQUE2 = 'E2E编辑-' + Date.now()   // 编辑后
  const BASE_ROW = '2026PH3-0117'            // mock：在库药剂（磷化铝片剂（56% 熏蒸剂）），含流转台账

  try {
    /* ---------- 登录 ---------- */
    await login(page)
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await settleAnnouncements(page)

    /* ---------- 打开 /pesticide ---------- */
    await gotoHard(page, baseUrl + '/pesticide', 150000)
    await page.waitForSelector('table tbody tr', { timeout: 120000 })
    await settleAnnouncements(page)
    await page.waitForFunction(() => document.querySelectorAll('table tbody tr').length >= 5, null, { timeout: 60000 }).catch(() => {})

    /* ---------- 台账渲染：表头 + 基线数据 ---------- */
    const body0 = await bodyText(page)
    check(
      '药剂台账渲染（表头 + 基线数据）',
      /药剂管理/.test(body0) && /药剂名称/.test(body0) && /批次号/.test(body0) && /数量/.test(body0) && /单位/.test(body0) && /状态/.test(body0) && /发生时间/.test(body0) &&
        /磷化铝片剂（56% 熏蒸剂）/.test(body0) && /2026PH3-0117/.test(body0),
      body0.slice(0, 140),
    )
    const rows0 = (await rowTexts(page)).length
    const total0 = await totalCount(page)
    check('基线列表 5 行且总数「共 5 条」', rows0 === 5 && total0 === 5, 'rows=' + rows0 + ' total=' + total0)
    check('行内存在「流转」入口（轻量存在性，流转闭环见 smoke.mjs）', (await page.locator('table tbody tr button[aria-label="流转"]').count()) > 0, '')
    await page.screenshot({ path: join(outDir, 'pesticide-list.png') })

    /* ---------- 筛选：先改条件、再点「搜索」才生效 ---------- */
    const searchForm = page.locator('form:has(input[placeholder*="搜索药剂名称"])')
    await searchForm.locator('input').first().fill('敌敌畏')
    await searchForm.locator('button[type="submit"]').click({ timeout: 15000 })
    await page.waitForFunction(() => { const m = /共\s*(\d+)\s*条/.exec(document.body.innerText || ''); return m && Number(m[1]) === 1 }, null, { timeout: 15000 }).catch(() => {})
    const filtered = await rowTexts(page)
    const totalFiltered = await totalCount(page)
    check('筛选「敌敌畏」：命中 1 行且含「敌敌畏乳油（80%）」，总数「共 1 条」', filtered.length === 1 && filtered[0].includes('敌敌畏乳油（80%）') && totalFiltered === 1, 'rows=' + filtered.length + ' total=' + totalFiltered)
    await page.screenshot({ path: join(outDir, 'pesticide-filter.png') })

    /* ---------- 重置筛选 ---------- */
    await searchForm.getByRole('button', { name: '重置', exact: true }).click({ timeout: 15000 })
    await page.waitForFunction(() => document.querySelectorAll('table tbody tr').length === 5, null, { timeout: 15000 }).catch(() => {})
    const rowsReset = (await rowTexts(page)).length
    const totalReset = await totalCount(page)
    check('重置筛选：恢复 5 行 / 共 5 条', rowsReset === 5 && totalReset === 5, 'rows=' + rowsReset + ' total=' + totalReset)

    /* ---------- 新增：必填校验 ---------- */
    await toastsGone(page)
    await page.getByRole('button', { name: '新增药剂', exact: true }).first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const addDlg = page.locator('[role="dialog"]').last()
    await addDlg.locator('button[type="submit"]').click({ timeout: 15000 })
    await page.waitForFunction(() => Array.from(document.querySelectorAll('[role="dialog"]')).some((d) => (d.textContent || '').includes('药剂名称不能为空')), null, { timeout: 10000 }).catch(() => {})
    const addText = await addDlg.innerText().then(clamp).catch(() => '')
    check('新增：名称为空点「保存」→ 必填校验「药剂名称不能为空」', addText.includes('药剂名称不能为空'), addText.slice(0, 80))
    await page.screenshot({ path: join(outDir, 'pesticide-form.png') })

    /* ---------- 新增：填写并提交 → 列表 +1 ---------- */
    await addDlg.getByLabel('药剂名称').fill(UNIQUE1)
    await addDlg.getByLabel('批次号').fill('E2E-BATCH-1')
    await addDlg.getByLabel('数量').fill('7')
    await addDlg.getByLabel('单位').fill('kg')
    await addDlg.locator('button[type="submit"]').click({ timeout: 15000 })
    const addToast = await expectToast(page, '操作成功')
    check('新增提交成功提示「操作成功」', addToast.includes('操作成功'), addToast.slice(0, 60))
    await waitNoDialog(page)
    await page.waitForFunction(() => document.querySelectorAll('table tbody tr').length === 6, null, { timeout: 15000 }).catch(() => {})
    const totalAdded = await totalCount(page)
    check('新增后列表 +1（共 5 → 6 条）', totalAdded === 6, 'total=' + totalAdded)
    const bodyAdded = await bodyText(page)
    check('新增行出现在列表（名称 ' + UNIQUE1 + '）', bodyAdded.includes(UNIQUE1), bodyAdded.includes(UNIQUE1) ? 'found' : bodyAdded.slice(0, 80))

    /* ---------- 编辑：改名 → 行内更新且总数不变 ---------- */
    await toastsGone(page)
    await page.locator('tr:has-text("' + UNIQUE1 + '") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const editDlg = page.locator('[role="dialog"]').last()
    await editDlg.getByLabel('药剂名称').fill(UNIQUE2)
    await editDlg.locator('button[type="submit"]').click({ timeout: 15000 })
    const editToast = await expectToast(page, '操作成功')
    check('编辑提交成功提示「操作成功」', editToast.includes('操作成功'), editToast.slice(0, 60))
    await waitNoDialog(page)
    await page.waitForFunction((n) => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes(n)), UNIQUE2, { timeout: 15000 }).catch(() => {})
    const totalEdited = await totalCount(page)
    const editedRow = await page.locator('tr:has-text("' + UNIQUE2 + '")').count()
    const oldRow = await page.locator('tr:has-text("' + UNIQUE1 + '")').count()
    check('编辑后行内名称更新（旧名消失 / 新名出现）且总数不变（6）', editedRow === 1 && oldRow === 0 && totalEdited === 6, 'new=' + editedRow + ' old=' + oldRow + ' total=' + totalEdited)

    /* ---------- 删除：确认后 -1 ---------- */
    await toastsGone(page)
    await page.locator('tr:has-text("' + UNIQUE2 + '") button[aria-label="删除"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const delTxt = await page.locator('[role="alertdialog"]').first().innerText().then(clamp).catch(() => '')
    check('删除确认弹窗提示（确定要删除吗？此操作不可恢复。）', delTxt.includes('确定要删除吗？') && delTxt.includes('不可恢复'), delTxt.slice(0, 60))
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    await expectToast(page, '操作成功')
    await page.waitForFunction(() => document.querySelectorAll('table tbody tr').length === 5, null, { timeout: 15000 }).catch(() => {})
    const totalDeleted = await totalCount(page)
    const goneRow = await page.locator('tr:has-text("' + UNIQUE2 + '")').count()
    check('删除后列表 -1（共 6 → 5 条）且该行消失', totalDeleted === 5 && goneRow === 0, 'total=' + totalDeleted + ' row=' + goneRow)

    /* ---------- 流转台账弹窗（只读） ---------- */
    await toastsGone(page)
    await page.locator('tr:has-text("' + BASE_ROW + '") button[aria-label="台账"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]:has-text("流转台账")', { timeout: 15000 })
    // 台账记录异步加载：等弹窗内出现条目（如「领用」）再断言，避免只读到表头
    await page.waitForFunction(() => Array.from(document.querySelectorAll('[role="dialog"]')).some((d) => (d.textContent || '').includes('领用')), null, { timeout: 15000 }).catch(() => {})
    const ledgerDlg = page.locator('[role="dialog"]', { hasText: '流转台账' }).last()
    const ledgerTxt = await ledgerDlg.innerText().then(clamp).catch(() => '')
    const ledgerSubmit = await ledgerDlg.locator('button[type="submit"]').count()
    check(
      '流转台账弹窗渲染（只读：表头 + 记录，无提交按钮）',
      /流转台账/.test(ledgerTxt) && /时间/.test(ledgerTxt) && /动作/.test(ledgerTxt) && /原状态/.test(ledgerTxt) && /新状态/.test(ledgerTxt) && /提交人/.test(ledgerTxt) && /复核人/.test(ledgerTxt) && /复核结果/.test(ledgerTxt) &&
        /领用/.test(ledgerTxt) && /liqiang/.test(ledgerTxt) && ledgerSubmit === 0,
      ledgerTxt.slice(0, 120),
    )
    await page.screenshot({ path: join(outDir, 'pesticide-ledger.png') })
    await page.keyboard.press('Escape')
    await waitNoDialog(page)

    /* ---------- 异步导出 → 已提交到导出中心 ---------- */
    await toastsGone(page)
    await page.getByRole('button', { name: '导出', exact: true }).first().click({ timeout: 15000 })
    const exportToast = await expectToast(page, '已提交到导出中心')
    check('异步导出提交提示「已提交到导出中心」', exportToast.includes('已提交到导出中心'), exportToast.slice(0, 60))
    await page.screenshot({ path: join(outDir, 'pesticide-done.png') })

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
