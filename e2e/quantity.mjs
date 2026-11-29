#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：数量监测 / 账实核对页（web/src/pages/quantity，路由 /quantity，perm `quantity:list`）。
// 覆盖页面真实存在的业务动作：台账表头与基线、关键词筛选（先改条件再点「搜索」才生效）、
// 新增（必填校验 + 分页总数 +1）、编辑、删除（确认弹窗后 -1），以及「账实比对」弹窗的完整闭环
// （容差默认 2% → 实时预览容差内/超容差 → 提交比对 → 列表状态推进 normal → abnormal）。
// 与 e2e/actions.mjs 分工：actions.mjs 只验证「账实比对」按钮存在且弹窗/提交基本可用；
// 本脚本不重复其断言，进一步核对容差取值、偏差率预览、结论徽标与提交后的状态推进。
// 全程走 mock（VITE mock 默认开启），不触碰真实后端。
//   node e2e/quantity.mjs                                   # 自起 dev server（默认 5262），跑完自动关
//   node e2e/quantity.mjs --base-url http://localhost:5173   # 复用已在跑的服务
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
const port = Number(argOf('port', '5262'))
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
// 冷启动偏慢：放宽到 180s。
async function waitForServer(url, timeoutMs = 180000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try { const res = await fetch(url, { signal: AbortSignal.timeout(3000) }); if (res.status < 500) return true } catch { /* not up yet */ }
    await new Promise((r) => setTimeout(r, 800))
  }
  return false
}

// 登录后公告类遮罩弹窗（1~3s 才出现且拦截点击）：循环关掉（「我知道了」/「全部已读」/兜底最后一个按钮）。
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

const clamp = (s) => String(s || '').replace(/\s+/g, ' ').trim()
const bodyText = (page) => page.evaluate(() => document.body.innerText).then(clamp).catch(() => '')
const dialogText = (page) => page.locator('[role="dialog"]').last().innerText().then(clamp).catch(() => '')
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const rowTextBy = (page, needle) => page.evaluate((n) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(n))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, needle)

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

// 分页总数（桌面端「共 N 条」）刷新到期望值。
const waitTotal = (page, n, timeout = 20000) =>
  page.waitForFunction((want) => new RegExp('共\\s*' + want + '\\s*条').test(document.body.innerText), n, { timeout })
const waitNoDialog = (page, timeout = 15000) =>
  page.waitForFunction(() => document.querySelectorAll('[role="dialog"]').length === 0, null, { timeout })
const dialogHas = (page, re, timeout = 8000) =>
  page.waitForFunction((src) => { const d = document.querySelector('[role="dialog"]'); return !!d && new RegExp(src).test(d.textContent || '') }, re, { timeout }).catch(() => {})

// 首个导航在冷启动负载下可能 > 默认超时：150s 且失败重试一次。
async function gotoWithRetry(page, url) {
  for (let i = 0; i < 2; i++) {
    try { await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 150000 }); return } catch (e) { if (i === 1) throw e; await page.waitForTimeout(2000) }
  }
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
    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123）---------- */
    await gotoWithRetry(page, baseUrl + '/')
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 30000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await page.waitForTimeout(1200)
    await dismissDialogs(page)

    /* ---------- 打开 /quantity，等台账就绪 ---------- */
    await page.goto(baseUrl + '/quantity', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    await page.waitForTimeout(600)
    await dismissDialogs(page)

    const banner = await bodyText(page)
    check('数量监测页标题/描述渲染', /数量监测/.test(banner) && /仓房库存数量账实核对/.test(banner), banner.slice(0, 0) || 'banner ok')

    const headers = await page.evaluate(() => Array.from(document.querySelectorAll('table thead th')).map((th) => (th.textContent || '').trim()))
    const need = ['所在仓房', '账面数量', '实测数量', '偏差', '状态']
    check('台账表头齐全（所在仓房/账面数量/实测数量/偏差/状态）', need.every((h) => headers.some((x) => x.includes(h))), headers.filter(Boolean).join(' / '))

    await waitTotal(page, 6)
    const rows0 = (await rowTexts(page)).length
    const t0 = await bodyText(page)
    check('基线数据：分页总数「共 6 条」+ 表格 6 行', /共\s*6\s*条/.test(t0) && rows0 === 6, 'rows=' + rows0)
    await page.screenshot({ path: join(outDir, 'quantity-list.png') })

    const nCheck = await page.locator('table tbody button[aria-label="账实比对"]').count()
    const nEdit = await page.locator('table tbody button[aria-label="编辑"]').count()
    const nDel = await page.locator('table tbody button[aria-label="删除"]').count()
    check('行内动作入口齐全（账实比对/编辑/删除）', nCheck > 0 && nEdit > 0 && nDel > 0, 'check=' + nCheck + ' edit=' + nEdit + ' del=' + nDel)

    /* ---------- 关键词筛选：先改条件、再点「搜索」才生效；顶栏「全局搜索」同名 → 限定 FilterBar 表单作用域 ---------- */
    const filterForm = page.locator('form:has(input[placeholder="搜索仓房"])')
    await filterForm.locator('input').fill('6号仓')
    await filterForm.locator('button[type="submit"]').click({ timeout: 15000 })
    await waitTotal(page, 1)
    await page.waitForTimeout(300)
    const filtered = await rowTexts(page)
    const filterOk = filtered.length === 1 && filtered[0].includes('6号仓')
    await filterForm.locator('button[type="button"]').click({ timeout: 15000 })
    await waitTotal(page, 6)
    check('筛选「6号仓」→ 仅 1 行且共 1 条；重置 → 共 6 条', filterOk, 'filteredRows=' + filtered.length)

    /* ---------- 新增：弹窗标题 + 必填校验 + 保存后总数 +1 ---------- */
    await page.click('button:has-text("新增数量记录")', { timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.waitForTimeout(300)
    const addDlg = await dialogText(page)
    check('新增弹窗标题「新增数量记录」', addDlg.includes('新增数量记录'), addDlg.slice(0, 60))

    await page.locator('[role="dialog"] button:has-text("保存")').click({ timeout: 15000 })
    await dialogHas(page, '所在仓房不能为空', 8000)
    const vDlg = await dialogText(page)
    const openAfterInvalid = await page.locator('[role="dialog"]').count()
    check('新增必填校验：提示「所在仓房不能为空」且弹窗不关闭', /所在仓房不能为空/.test(vDlg) && openAfterInvalid > 0, vDlg.slice(0, 80))

    await page.fill('[role="dialog"] input[name="warehouse"]', '测试仓E2E')
    await page.fill('[role="dialog"] input[name="bookQty"]', '100')
    await page.fill('[role="dialog"] input[name="measuredQty"]', '105')
    await page.fill('[role="dialog"] input[name="deviation"]', '5')
    await page.fill('[role="dialog"] input[name="status"]', 'normal')
    await page.locator('[role="dialog"] button:has-text("保存")').click({ timeout: 15000 })
    const addToast = await expectToast(page, '操作成功')
    await waitNoDialog(page, 15000).catch(() => {})
    await waitTotal(page, 7)
    check('新增成功：toast「操作成功」+ 分页总数升到「共 7 条」', addToast.includes('操作成功') && /共\s*7\s*条/.test(await bodyText(page)), addToast.slice(0, 40))
    await page.screenshot({ path: join(outDir, 'quantity-after-add.png') })

    /* ---------- 编辑：标题 + 预填 + 保存后可见 ---------- */
    await page.locator('tr:has-text("测试仓E2E") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.waitForTimeout(300)
    const editDlg = await dialogText(page)
    const prefill = await page.locator('[role="dialog"] input[name="warehouse"]').inputValue().catch(() => '')
    check('编辑弹窗标题「编辑数量记录」+ 预填「测试仓E2E」', editDlg.includes('编辑数量记录') && prefill === '测试仓E2E', 'prefill=' + prefill)

    await page.fill('[role="dialog"] input[name="warehouse"]', '测试仓E2E改')
    await page.locator('[role="dialog"] button:has-text("保存")').click({ timeout: 15000 })
    const editToast = await expectToast(page, '操作成功')
    await waitNoDialog(page, 15000).catch(() => {})
    await page.waitForFunction(() => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes('测试仓E2E改')), null, { timeout: 20000 }).catch(() => {})
    const hasEdited = (await rowTexts(page)).some((t) => t.includes('测试仓E2E改'))
    check('编辑保存成功：列表出现「测试仓E2E改」', editToast.includes('操作成功') && hasEdited, 'editedRow=' + hasEdited)

    /* ---------- 删除：确认弹窗文案 + 确认后总数 -1 ---------- */
    await page.locator('tr:has-text("测试仓E2E改") button[aria-label="删除"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const confirmText = (await page.locator('[role="alertdialog"]').first().innerText()).replace(/\s+/g, ' ').trim()
    check('删除确认弹窗含「确定要删除吗？此操作不可恢复。」', confirmText.includes('确定要删除吗？此操作不可恢复。'), confirmText.slice(0, 80))

    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const delToast = await expectToast(page, '操作成功')
    await waitTotal(page, 6)
    const gone = !(await rowTexts(page)).some((t) => t.includes('测试仓E2E改'))
    check('删除后 toast「操作成功」+ 分页总数回落到「共 6 条」', delToast.includes('操作成功') && /共\s*6\s*条/.test(await bodyText(page)) && gone, 'gone=' + gone)

    /* ---------- 账实比对弹窗：结构 + 容差默认 2% ---------- */
    const row2Before = await rowTextBy(page, '2号仓')
    await page.locator('tr:has-text("2号仓") button[aria-label="账实比对"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.waitForTimeout(300)
    const chkDlg = await dialogText(page)
    const tol0 = await page.locator('[role="dialog"] input[name="tolerance"]').inputValue().catch(() => '')
    check('账实比对弹窗：标题「账实比对」+ 描述 + 容差默认 2（%）', chkDlg.includes('账实比对') && chkDlg.includes('以实测数量核对账面数量') && tol0 === '2', 'tol=' + tol0)
    await page.screenshot({ path: join(outDir, 'quantity-check-dialog.png') })

    /* ---------- 容差实时预览：2% → 容差内（偏差率 1.51%）；改 1% → 超容差 ---------- */
    const previewWithin = /偏差率/.test(chkDlg) && /1\.51%/.test(chkDlg) && /容差内/.test(chkDlg)
    await page.fill('[role="dialog"] input[name="tolerance"]', '1')
    await dialogHas(page, '超容差', 8000)
    const overText = await dialogText(page)
    check('容差实时预览：2% → 容差内(1.51%)；改 1% → 超容差', previewWithin && /超容差/.test(overText), 'previewWithin=' + previewWithin)

    /* ---------- 提交比对（容差 1%）：结果徽标「异常」+ toast 预警 ---------- */
    await page.locator('[role="dialog"] button:has-text("提交比对")').click({ timeout: 15000 })
    const chkToast = await expectToast(page, '超出容差')
    await dialogHas(page, '比对结果', 10000)
    const resultText = await dialogText(page)
    check('提交比对 → 结果区「比对结果 / 异常」+ toast「超出容差」', /比对结果/.test(resultText) && /异常/.test(resultText) && chkToast.includes('超出容差'), 'result=' + /比对结果/.test(resultText))

    /* ---------- 关闭弹窗：列表状态推进 normal → abnormal（2号仓 正常 → 异常）---------- */
    await page.locator('[role="dialog"] button:has-text("取消")').click({ timeout: 15000 })
    await waitNoDialog(page, 15000).catch(() => {})
    await page.waitForFunction(() => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes('2号仓') && /异常/.test(tr.textContent || '')), null, { timeout: 20000 }).catch(() => {})
    const row2After = await rowTextBy(page, '2号仓')
    check('提交后列表状态推进：2号仓「正常」→「异常」', row2Before.includes('正常') && row2After.includes('异常'), 'before=' + row2Before.slice(0, 30) + ' / after=' + row2After.slice(0, 30))
    await page.screenshot({ path: join(outDir, 'quantity-after-check.png') })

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
