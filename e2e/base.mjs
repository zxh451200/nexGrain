#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：基础数据 / 字典编码 页 —— web/src/pages/base（路由 /base，perm base:list）。
// 覆盖：库房档案列表基线、关键词筛选 / 重置、新增（必填校验 + 列表总数 +1）、编辑、
// 删除（确认后总数 -1）、启用 / 停用状态推进（确认弹窗）、编码生成只读弹窗（LS/T 1714-2018 与 2020 上报接口两代口径干跑）。
// 全程走 mock（web/.env.development 里 VITE_MOCK=true）；对应后端模块 internal/modules/base（业务表 biz_base*）。
//   node e2e/base.mjs                                   # 自起 dev server（默认 5263），跑完自动关
//   node e2e/base.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5263'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out'))

const results = []
const check = (name, ok, detail = '') => { results.push(ok); console.log((ok ? 'PASS  ' : 'FAIL  ') + name + (detail ? '  — ' + detail : '')) }

// —— 页面真实文案（取自 web/src/pages/base/locales/zh-CN.json + framework 组件词条），禁止臆造 ——
const SEARCH_PH = '搜索库房名称 / 库区 / 储粮品种'   // base.searchPlaceholder（FilterBar 内 input，用于与其他「搜索」作用域区分）
const FILTER_ZONE = '东库区'                          // mock：1、2 号库房所属库区，筛选后应剩 2 行
const ADD_NAME = 'E2E测试库房'
const EDIT_NAME = 'E2E改名库房'
const DISABLE_ROW = '1 号平房仓'                      // mock：status=enabled（可停用）
const ENT_CODE = '91110000MA0123456X'                 // 18 位统一社会信用代码（页内 placeholder 示例）
const HOUSE_LS = ENT_CODE + '001' + '001'             // LS/T 1714-2018：库区 3 位 + 仓房 3 位
const HOUSE_2020 = ENT_CODE + '001' + '0001'          // 2020 上报接口：仓房段 4 位（不足补 0）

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
const bodyText = (page) => page.locator('body').innerText().then(clamp).catch(() => '')
const dialogText = (page, role = 'dialog') => page.locator('[role="' + role + '"]').last().innerText().then(clamp).catch(() => '')
const rowCount = (page) => page.locator('table tbody tr').count()
const rowText = (page, needle) => page.evaluate((n) => {
  const tr = Array.from(document.querySelectorAll('tr')).find((t) => (t.textContent || '').includes(n))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, needle)

/** 分页总数：框架 dataTable.totalCount 文本「共 {{count}} 条」。 */
async function readTotal(page) {
  const txt = await page.locator('body').innerText().catch(() => '')
  const m = txt.match(/共\s*(\d+)\s*条/)
  return m ? Number(m[1]) : -1
}
async function waitTotal(page, want, timeout = 20000) {
  const deadline = Date.now() + timeout
  while (Date.now() < deadline) {
    if ((await readTotal(page)) === want) return true
    await page.waitForTimeout(200)
  }
  return false
}

/** 重要公告弹窗带遮罩会拦截点击：循环关掉（「我知道了」/「全部已读」/兜底最后一个按钮）。仅导航后调用，勿在业务弹窗打开时调用。 */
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

const waitForRowText = (page, needle, re) =>
  page.waitForFunction((cfg) => {
    const tr = Array.from(document.querySelectorAll('tr')).find((t) => (t.textContent || '').includes(cfg.needle))
    return !!tr && new RegExp(cfg.pattern).test(tr.textContent || '')
  }, { needle, pattern: re.source }, { timeout: 15000 }).catch(() => {})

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
async function waitToastsGone(page, timeout = 8000) {
  const deadline = Date.now() + timeout
  while (Date.now() < deadline) {
    const n = await page.locator('[data-sonner-toast]').count().catch(() => 0)
    if (n === 0) return true
    await page.waitForTimeout(200)
  }
  return false
}

async function gotoWithRetry(page, url, timeout = 150000) {
  try { await page.goto(url, { waitUntil: 'domcontentloaded', timeout }) }
  catch { await page.goto(url, { waitUntil: 'domcontentloaded', timeout }) }
}

async function login(page) {
  for (let attempt = 1; attempt <= 3; attempt++) {
    try {
      await gotoWithRetry(page, baseUrl + '/')
      await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
      await page.reload({ waitUntil: 'domcontentloaded', timeout: 120000 })
      await page.waitForSelector('input[name="username"]', { timeout: 30000 })
      await page.fill('input[name="username"]', 'admin')
      await page.fill('input[name="password"]', 'admin123')
      await page.click('button[type="submit"]', { noWaitAfter: true })
      const ok = await page.waitForURL(/dashboard/, { timeout: 30000 }).then(() => true).catch(() => false)
      if (ok) break
    } catch { /* 冷启动慢，重试 */ }
  }
  check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
  await page.waitForTimeout(1500)
  await dismissDialogs(page)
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

  // 「搜索」在顶栏全局搜索与 FilterBar 内同名：用 placeholder 限定到筛选表单作用域。
  const filterForm = page.locator('form:has(input[placeholder="' + SEARCH_PH + '"])')

  try {
    await login(page)
    await gotoWithRetry(page, baseUrl + '/base')
    await page.waitForSelector('table tbody tr', { timeout: 40000 })
    await dismissDialogs(page)
    await page.waitForFunction(() => document.body.innerText.includes('1 号平房仓'), null, { timeout: 40000 }).catch(() => {})
    await waitTotal(page, 6)

    /* ---------- 1) 页面与列表基线 ---------- */
    const base = await bodyText(page)
    const baseRows = await rowCount(page)
    check('库房档案页面渲染（标题「库房档案」+ 描述 + 基线数据行）',
      base.includes('库房档案') && base.includes('库区与仓房基础档案维护') && baseRows > 0,
      'rows=' + baseRows)
    await page.screenshot({ path: join(outDir, 'base-list.png') })

    check('表格表头 5 列齐全（库房名称/所属库区/储粮品种/仓容/状态）',
      base.includes('库房名称') && base.includes('所属库区') && base.includes('储粮品种') && base.includes('仓容') && base.includes('状态'),
      'headers')

    check('基线状态徽标含「启用」与「停用」', base.includes('启用') && base.includes('停用'), 'badges')

    const total0 = await readTotal(page)
    check('基线分页总数 = 6（共 ' + total0 + ' 条）', total0 === 6, 'total=' + total0)

    /* ---------- 2) 关键词筛选 / 重置 ---------- */
    await filterForm.locator('input').first().fill(FILTER_ZONE)
    await filterForm.locator('button[type="submit"]').click()
    const filteredTotal = await waitTotal(page, 2)
    const fRows = await page.locator('table tbody tr').allInnerTexts()
    check('关键词筛选「' + FILTER_ZONE + '」生效（总数 6→2，行均含该库区）',
      filteredTotal && fRows.length === 2 && fRows.every((t) => t.includes(FILTER_ZONE)),
      'rows=' + fRows.length)

    await filterForm.locator('button:has-text("重置")').click()
    const resetOk = await waitTotal(page, 6)
    check('重置后恢复基线 6 行', resetOk && (await rowCount(page)) === 6, 'rows=' + (await rowCount(page)))

    /* ---------- 3) 新增：必填校验 + 列表总数 +1 ---------- */
    await page.locator('button:has-text("新增库房档案")').first().click()
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.locator('[role="dialog"] button[type="submit"]').click()
    await page.waitForFunction(() => (document.querySelector('[role="dialog"]')?.textContent || '').includes('库房名称不能为空'), null, { timeout: 10000 }).catch(() => {})
    const vTxt = await dialogText(page)
    check('新增：空名称触发必填校验「库房名称不能为空」',
      vTxt.includes('库房名称不能为空') && vTxt.includes('新增库房档案'), vTxt.slice(0, 90))

    await waitToastsGone(page)
    await page.fill('[role="dialog"] input[name="name"]', ADD_NAME)
    await page.fill('[role="dialog"] input[name="zone"]', 'E2E库区')
    await page.fill('[role="dialog"] input[name="grainType"]', '小麦')
    await page.fill('[role="dialog"] input[name="capacity"]', '3')
    await page.fill('[role="dialog"] input[name="status"]', 'enabled')
    await page.screenshot({ path: join(outDir, 'base-form.png') })
    await page.locator('[role="dialog"] button[type="submit"]').click()
    const addToast = await expectToast(page, '操作成功')
    check('新增：保存提示「操作成功」', addToast.includes('操作成功'), addToast.slice(0, 60))
    await page.waitForSelector('[role="dialog"]', { state: 'detached', timeout: 15000 }).catch(() => {})
    const addTotalOk = await waitTotal(page, 7)
    const addSeen = (await bodyText(page)).includes(ADD_NAME)
    check('新增后总数 6→7 且新行「' + ADD_NAME + '」可见', addTotalOk && addSeen, 'total=' + (await readTotal(page)))

    /* ---------- 4) 编辑：行名更新，总数不变 ---------- */
    await page.locator('tr:has-text("' + ADD_NAME + '") button[aria-label="编辑"]').first().click()
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await waitToastsGone(page)
    await page.fill('[role="dialog"] input[name="name"]', EDIT_NAME)
    await page.locator('[role="dialog"] button[type="submit"]').click()
    const editToast = await expectToast(page, '操作成功')
    await page.waitForSelector('[role="dialog"]', { state: 'detached', timeout: 15000 }).catch(() => {})
    const editTotalOk = await waitTotal(page, 7)
    const editedSeen = (await bodyText(page)).includes(EDIT_NAME)
    check('编辑保存后行名更新为「' + EDIT_NAME + '」且总数不变（7）',
      editToast.includes('操作成功') && editTotalOk && editedSeen, 'total=' + (await readTotal(page)))

    /* ---------- 5) 启用 / 停用：确认弹窗 + 状态徽标 ---------- */
    await waitToastsGone(page)
    await page.locator('tr:has-text("' + DISABLE_ROW + '") button[aria-label="停用"]').first().click()
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const sTxt = await dialogText(page, 'alertdialog')
    check('停用：确认弹窗文案「确认停用该库房？」', sTxt.includes('确认停用该库房？'), sTxt.slice(0, 60))
    await waitToastsGone(page)
    await page.locator('[role="alertdialog"] button').last().click()
    await expectToast(page, '操作成功')
    await waitForRowText(page, DISABLE_ROW, /停用/)
    const afterStatus = await rowText(page, DISABLE_ROW)
    check('停用后「' + DISABLE_ROW + '」状态徽标变「停用」', /停用/.test(afterStatus), afterStatus.slice(0, 90))

    /* ---------- 6) 删除：确认弹窗 + 总数 -1 ---------- */
    await waitToastsGone(page)
    await page.locator('tr:has-text("' + EDIT_NAME + '") button[aria-label="删除"]').first().click()
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const dTxt = await dialogText(page, 'alertdialog')
    const delConfirmOk = dTxt.includes('确定要删除吗？')
    await waitToastsGone(page)
    await page.locator('[role="alertdialog"] button').last().click()
    const delToast = await expectToast(page, '操作成功')
    check('删除：确认弹窗文案「确定要删除吗？」+ 确认后 toast「操作成功」',
      delConfirmOk && delToast.includes('操作成功'), dTxt.slice(0, 40) + ' | ' + delToast.slice(0, 40))
    const delTotalOk = await waitTotal(page, 6)
    const delGone = !(await bodyText(page)).includes(EDIT_NAME)
    check('删除后总数 7→6 且行消失', delTotalOk && delGone, 'total=' + (await readTotal(page)))

    /* ---------- 7) 编码生成只读弹窗（两代口径干跑）---------- */
    await waitToastsGone(page)
    await page.locator('button:has-text("编码生成")').first().click()
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const cEmpty = await dialogText(page)
    check('编码弹窗空态提示「请填写企业代码与各段顺序号」', cEmpty.includes('请填写企业代码与各段顺序号'), cEmpty.slice(0, 90))

    await page.fill('#base-code-enterprise', ENT_CODE)
    await page.fill('#base-code-area', '001')
    await page.fill('#base-code-house', '001')
    await page.fill('#base-code-room', '001')
    await page.fill('#base-code-location', '01')
    await page.waitForFunction((want) => Array.from(document.querySelectorAll('[role="dialog"] code')).some((c) => (c.textContent || '').includes(want)), HOUSE_LS, { timeout: 15000 }).catch(() => {})
    const codesLs = await page.locator('[role="dialog"] code').allInnerTexts()
    const lsOk = codesLs.length === 4 && codesLs.some((c) => c.includes(HOUSE_LS))

    await page.locator('[role="dialog"] button:has-text("2020 上报接口")').first().click()
    await page.waitForFunction((want) => Array.from(document.querySelectorAll('[role="dialog"] code')).some((c) => (c.textContent || '').includes(want)), HOUSE_2020, { timeout: 15000 }).catch(() => {})
    const codes2020 = await page.locator('[role="dialog"] code').allInnerTexts()
    const m2020Ok = codes2020.length === 4 && codes2020.some((c) => c.includes(HOUSE_2020))
    check('编码弹窗生成四级标识（LS/T 1714 仓房段 24 位）+ 切「2020 上报接口」（仓房段 25 位）',
      lsOk && m2020Ok, 'ls=' + codesLs.map((x) => x.length).join('/') + ' 2020=' + codes2020.map((x) => x.length).join('/'))
    await page.screenshot({ path: join(outDir, 'base-code.png') })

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