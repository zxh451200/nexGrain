#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：技术选型与授权台账 extensions 页 —— 纯前端静态数据页（无后端接口）。
// 覆盖 web/src/pages/extensions 的渲染与交互（全部基于本地 data.ts 静态数据，不发任何请求）：
//   - 标题 / 描述 / 顶部说明卡 / 底部来源说明 渲染
//   - 汇总行计数与 data.ts 三个数组长度一致（components / banned / xc，运行时读取，不写死）
//   - 三个 Tab（已采用组件 / 禁选清单 / 信创与授权结论）各自表头 + 行数
//   - 关键词即时过滤（useMemo，无需点搜索）与清空恢复
//   - commercial / status / responsibility 徽标文案（yes→可商用 / caution→需注意 / adopted→已采用 / evaluating→评估中 / 框架方 / 用户区）
//   - repo 列为 http 的行渲染为外链（<a target="_blank">）
//   node e2e/extensions.mjs                                   # 自起 dev server（默认 5271），跑完自动关
//   node e2e/extensions.mjs --base-url http://localhost:5275  # 复用已在跑的服务
import { spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const webDir = join(root, 'web')
const require = createRequire(join(webDir, 'package.json'))
const args = process.argv.slice(2)
const argOf = (n, d) => { const i = args.indexOf('--' + n); return i >= 0 && args[i + 1] ? args[i + 1] : d }
const port = Number(argOf('port', '5271'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out-extensions'))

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

// 常驻后台关窗器：公告 / 维护遮罩在每次整页导航后重新挂载并拦截点击，需持续兜底。
let keeper = null
let keeperBusy = false
function startDialogKeeper(page) {
  keeper = setInterval(() => {
    if (keeperBusy) return
    keeperBusy = true
    dismissDialogs(page).catch(() => {}).finally(() => { keeperBusy = false })
  }, 2500)
}
function stopDialogKeeper() { if (keeper) clearInterval(keeper); keeper = null }

// 可重试点击兜底：遮罩偶发拦截时先关窗再重试，最后再 force 一次。
async function clickRetry(page, locator, attempts = 4) {
  for (let i = 0; i < attempts; i++) {
    try { await locator.click({ timeout: 6000 }); return true } catch { await dismissDialogs(page); await page.waitForTimeout(400) }
  }
  try { await locator.click({ timeout: 6000, force: true }); return true } catch { return false }
}

// 首次整页导航较慢（冷启动 vite 首次加载整个模块图）：150s 超时 + 失败重试一次。
async function gotoRetry(page, url, timeout = 150000, attempts = 2) {
  let last
  for (let i = 0; i < attempts; i++) {
    try { await page.goto(url, { waitUntil: 'domcontentloaded', timeout }); return true } catch (e) { last = e; if (i < attempts - 1) await page.waitForTimeout(1500) }
  }
  throw last
}

// 表格查询限定在当前激活的 Tab 面板内（Radix Tabs：非激活面板默认卸载，但仍显式限定更稳）。
const ACTIVE = '[role="tabpanel"][data-state="active"]'
const rowSel = ACTIVE + ' table tbody tr'
const headSel = ACTIVE + ' table thead'

const rowCount = (page) => page.locator(rowSel).count()
const rowText = (page, name) => page.evaluate(({ s, nm }) => {
  const tr = Array.from(document.querySelectorAll(s)).find((x) => (x.textContent || '').includes(nm))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, { s: rowSel, nm: name })
const headText = (page) => page.locator(headSel).innerText().then((t) => t.replace(/\s+/g, ' '))
const waitRows = (page, n, timeout = 20000) =>
  page.waitForFunction(({ s, want }) => document.querySelectorAll(s).length === want, { s: rowSel, want: n }, { timeout }).then(() => true).catch(() => false)

// 从 data.ts 运行时读取三个数组（不写死数字，避免文档 / 数据更新后断言失真）。
function readLedgerData() {
  const src = readFileSync(join(webDir, 'src', 'pages', 'extensions', 'data.ts'), 'utf8')
  const grab = (name) => {
    const i = src.indexOf('export const ' + name)
    if (i < 0) throw new Error('data.ts 未找到数组 ' + name)
    const j = src.indexOf('= [', i) + 2
    let depth = 0, k = j
    for (; k < src.length; k++) {
      const ch = src[k]
      if (ch === '[') depth++
      else if (ch === ']') { depth--; if (depth === 0) break }
    }
    return src.slice(j, k + 1)
  }
  const entries = (name) => {
    const block = grab(name)
    const out = []
    const re = /\{([^{}]*)\}/g
    let m
    while ((m = re.exec(block))) out.push(m[1])
    return out
  }
  const field = (obj, key) => {
    const r = new RegExp(key + ":\\s*'([^']*)'").exec(obj)
    return r ? r[1] : ''
  }
  const components = entries('components').map((o) => ({
    name: field(o, 'name'), license: field(o, 'license'), spdx: field(o, 'spdx'),
    commercial: field(o, 'commercial'), status: field(o, 'status'),
  }))
  const banned = entries('banned').map((o) => ({ name: field(o, 'name'), license: field(o, 'license') }))
  const xc = entries('xc').map((o) => ({ item: field(o, 'item'), responsibility: field(o, 'responsibility') }))
  return { components, banned, xc }
}

async function main() {
  const watchdog = setTimeout(() => { console.error('脚本超时（>8min）'); stopDevServer(); process.exit(2) }, 8 * 60 * 1000)

  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium')
  if (!explicit) {
    console.log('· 启动 dev server：vite --port ' + port)
    startDevServer()
    if (!(await waitForServer(baseUrl, 180000))) throw new Error('dev server 未在 180s 内就绪：' + baseUrl)
  }
  mkdirSync(outDir, { recursive: true })

  const ledger = readLedgerData()
  const N_COMP = ledger.components.length
  const N_BAN = ledger.banned.length
  const N_XC = ledger.xc.length
  console.log('· data.ts 数组长度：components=' + N_COMP + ' banned=' + N_BAN + ' xc=' + N_XC)

  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultNavigationTimeout(120000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  try {
    startDialogKeeper(page)

    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123）---------- */
    await gotoRetry(page, baseUrl + '/')
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded', timeout: 180000 })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 30000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await dismissDialogs(page)

    /* ---------- 打开 /extensions，等已采用组件表首屏数据行 ---------- */
    await gotoRetry(page, baseUrl + '/extensions')
    const loaded = await waitRows(page, N_COMP, 40000)
    await dismissDialogs(page)
    check('路由 /extensions 打开并渲染已采用组件表（' + N_COMP + ' 行）', loaded, 'rows=' + (await rowCount(page)))
    await page.screenshot({ path: join(outDir, 'extensions-components.png') })

    const body0 = await page.locator('body').innerText()
    check('标题「技术选型与授权台账」与描述渲染', body0.includes('技术选型与授权台账') && body0.includes('是否立足开源'), 'title/desc')
    check('顶部说明卡（extensions.hint）渲染', body0.includes('已安装插件的授权导入请到') && body0.includes('插件管理'), 'hint')
    check('底部来源说明（extensions.sourceNote）渲染', body0.includes('开源选型与授权台账') && body0.includes('部署与信创'), 'sourceNote')

    /* ---------- 汇总行：数字必须等于 data.ts 三个数组长度（运行时读取，不写死）---------- */
    const wantSummary = '组件台账 ' + N_COMP + ' 项（已采用 / 评估中），禁选 ' + N_BAN + ' 项'
    const summaryOK = body0.includes('组件台账 ' + N_COMP + ' 项') && body0.includes('禁选 ' + N_BAN + ' 项')
    check('汇总行计数与 data.ts 一致：' + wantSummary, summaryOK, summaryOK ? '' : '未匹配')

    /* ---------- 三个 Tab 标签 ---------- */
    const tabTexts = await page.locator('[role="tab"]').allInnerTexts()
    check('三个 Tab 标签渲染（已采用组件 / 禁选清单（含替代品）/ 信创与授权结论）',
      ['已采用组件', '禁选清单（含替代品）', '信创与授权结论'].every((x) => tabTexts.some((t) => t.includes(x))),
      tabTexts.join(' | '))

    /* ---------- Tab 1：已采用组件（表头 + 行数 + 徽标 + 外链）---------- */
    const compHead = await headText(page)
    check('已采用组件表头（组件/类型/用途/许可证/可商用/Star/状态/仓库）',
      ['组件', '类型', '用途', '许可证', '可商用', 'Star', '状态', '仓库'].every((h) => compHead.includes(h)), compHead)

    const goRow = await rowText(page, 'Go')
    check('徽标 commercial=yes →「可商用」，status=adopted →「已采用」（Go 行）',
      goRow.includes('可商用') && goRow.includes('已采用'), goRow.slice(0, 80))

    const cautionRow = await rowText(page, 'Mosquitto')
    check('徽标 commercial=caution →「需注意」，status=evaluating →「评估中」（Mosquitto 行，名称唯一避免与其他行 purpose 撞词）',
      cautionRow.includes('需注意') && cautionRow.includes('评估中'), cautionRow.slice(0, 80))

    const repoLinks = page.locator(ACTIVE + ' table tbody a[target="_blank"]')
    const linkCount = await repoLinks.count()
    const linkHrefs = await repoLinks.evaluateAll((els) => els.map((e) => e.getAttribute('href') || ''))
    check('repo 列为 http 的渲染为外链（<a target="_blank">，≥1 条）',
      linkCount >= 1 && linkHrefs.every((h) => /^https?:\/\//.test(h)),
      'links=' + linkCount + ' sample=' + (linkHrefs[0] || ''))

    /* ---------- Tab 2：禁选清单（表头 + 行数 = banned.length）---------- */
    await clickRetry(page, page.getByRole('tab', { name: '禁选清单（含替代品）' }))
    const banOK = await waitRows(page, N_BAN, 20000)
    const banHead = await headText(page)
    check('禁选清单表头（组件/许可证/禁选理由/替代品）',
      ['组件', '许可证', '禁选理由', '替代品'].every((h) => banHead.includes(h)), banHead)
    check('禁选清单行数 = banned.length（' + N_BAN + '）', banOK, 'rows=' + (await rowCount(page)))
    await page.screenshot({ path: join(outDir, 'extensions-banned.png') })

    /* ---------- Tab 3：信创与授权结论（表头 + 行数 = xc.length + 责任方徽标）---------- */
    await clickRetry(page, page.getByRole('tab', { name: '信创与授权结论' }))
    const xcOK = await waitRows(page, N_XC, 20000)
    const xcHead = await headText(page)
    check('信创与授权结论表头（维度/目标/责任方/现状）',
      ['维度', '目标', '责任方', '现状'].every((h) => xcHead.includes(h)), xcHead)
    check('信创与授权结论行数 = xc.length（' + N_XC + '）', xcOK, 'rows=' + (await rowCount(page)))

    const fwRow = await rowText(page, '信创数据库')
    const userRow = await rowText(page, '信创操作系统')
    check('责任方徽标：framework →「框架方」，user →「用户区」',
      fwRow.includes('框架方') && userRow.includes('用户区'),
      'fw="' + fwRow.slice(0, 40) + '" user="' + userRow.slice(0, 40) + '"')
    await page.screenshot({ path: join(outDir, 'extensions-xc.png') })

    /* ---------- 关键词即时过滤（useMemo，无需点搜索）---------- */
    await clickRetry(page, page.getByRole('tab', { name: '已采用组件' }))
    await waitRows(page, N_COMP, 20000)
    const KW = 'Three.js'
    const expectFiltered = ledger.components.filter((c) => (c.name + ' ' + c.license + ' ' + c.spdx).toLowerCase().includes(KW.toLowerCase())).length
    const input = page.getByPlaceholder('搜索组件名称 / 许可证').first()
    await input.fill(KW)
    const shrunk = await waitRows(page, expectFiltered, 15000)
    const targetRow = await rowText(page, KW)
    check('关键词过滤「' + KW + '」→ 行数 ' + N_COMP + ' → ' + expectFiltered + '（变小）且目标行可见',
      shrunk && expectFiltered < N_COMP && targetRow.includes(KW),
      'rows=' + (await rowCount(page)) + ' row="' + targetRow.slice(0, 60) + '"')
    await page.screenshot({ path: join(outDir, 'extensions-filter.png') })

    await input.fill('')
    const restored = await waitRows(page, N_COMP, 15000)
    check('清空关键词后行数恢复为 ' + N_COMP, restored, 'rows=' + (await rowCount(page)))

    check('无未捕获的页面 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    stopDialogKeeper()
    await browser.close().catch(() => {})
    clearTimeout(watchdog)
    stopDevServer()
  }
  const failed = results.filter((x) => !x).length
  console.log(failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过')
  process.exit(failed ? 1 : 0)
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); stopDialogKeeper(); stopDevServer(); process.exit(2) })