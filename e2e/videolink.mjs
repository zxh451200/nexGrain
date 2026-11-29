#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：视频联网对接 videolink 页（web/src/pages/videolink，route /videolink，perm videolink:list）。
// 覆盖：
//   - 台账表头 / 基线数据 / 「共 N 条」计数（GET /videolinks）
//   - 关键字筛选（先改条件、再点「搜索」才生效）+ 重置
//   - 新增必填校验（对接平台不能为空）+ 新增成功列表 +1
//   - 在线率巡检 POST /videolinks/:id/check、信令探测 POST /videolinks/:id/probe 成功与 502 失败提示
//   - 编辑 PUT /videolinks/:id、删除 DELETE /videolinks/:id（确认弹窗后 -1）
//   - 轻量存在性：「对接参数清单」GET /videolinks/params（深覆盖见 e2e/p39.mjs）
//     、「历史回放」POST /videolinks/:id/record-info（深覆盖见 e2e/smoke.mjs）
// 全程走 mock（VITE mock 默认开启），不触碰真实视频平台 / 信令。
//   node e2e/videolink.mjs                                  # 自起 dev server（默认 5266），跑完自动关
//   node e2e/videolink.mjs --base-url http://localhost:5173 # 复用已在跑的服务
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
const port = Number(argOf('port', '5266'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out'))

const results = []
const check = (name, ok, detail = '') => { results.push(!!ok); console.log((ok ? 'PASS  ' : 'FAIL  ') + name + (detail ? '  — ' + detail : '')) }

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

// 登录后 / 导航后带遮罩的公告弹窗会拦截点击：循环关掉（「我知道了」/「全部已读（N 条）」/兜底最后一个按钮）。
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
const bodyText = (page) => page.locator('body').innerText().then(clamp).catch(() => '')
const dialogText = (page) => page.locator('[role="dialog"]').first().innerText().then(clamp).catch(() => '')
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const rowText = (page, needle) => page.evaluate((n) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(n))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, needle)

/** 等「共 N 条」计数出现（分页器 total）。 */
const waitTotal = (page, n, timeout = 25000) => page.waitForFunction(
  (want) => (document.body.innerText || '').includes('共 ' + want + ' 条'), n, { timeout },
).then(() => true).catch(() => false)

/** 等任意 toast 文本命中子串。 */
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

/** 变更前先等旧 toast 消失，避免误判。 */
async function waitToastGone(page, timeout = 12000) {
  const deadline = Date.now() + timeout
  while (Date.now() < deadline) {
    const n = await page.locator('[data-sonner-toast]').count().catch(() => 0)
    if (n === 0) return true
    await page.waitForTimeout(200)
  }
  return false
}

const KEYWORD_PLACEHOLDER = '搜索关键字'
const SEARCH_FORM = 'form:has(input[placeholder="' + KEYWORD_PLACEHOLDER + '"])'
const searchBtn = (page) => page.locator(SEARCH_FORM + ' button[type="submit"]').first()
const resetBtn = (page) => page.locator(SEARCH_FORM + ' button:has-text("重置")').first()
const rowAction = (page, needle, label) => page.locator('tr:has-text("' + needle + '") button[aria-label="' + label + '"]').first()
// 表单字段：限定在弹窗内、精确匹配 label（避免与弹窗标题「新增/编辑对接平台」同名冲突）。
const field = (page, label) => page.locator('[role="dialog"]').getByLabel(label, { exact: true }).first()

async function applyFilter(page, keyword) {
  const input = page.locator(SEARCH_FORM + ' input').first()
  await input.fill(keyword)
  await searchBtn(page).click({ timeout: 15000 })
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
    for (let i = 0; i < 2; i++) {
      try { await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded', timeout: 150000 }); break }
      catch (e) { if (i === 1) throw e; await page.waitForTimeout(1500) }
    }
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 60000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 60000 })
    await page.waitForTimeout(1500)
    await dismissDialogs(page)
    await page.waitForTimeout(1000)
    await dismissDialogs(page)
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())

    /* ---------- 打开 /videolink：等台账就绪，关掉公告遮罩 ---------- */
    await page.goto(baseUrl + '/videolink', { waitUntil: 'domcontentloaded', timeout: 120000 })
    await page.waitForSelector('table tbody tr', { timeout: 60000 })
    await dismissDialogs(page)
    await page.waitForTimeout(800)
    await dismissDialogs(page)

    const head = await page.evaluate(() => { const t = document.querySelector('table thead'); return t ? (t.textContent || '').replace(/\s+/g, ' ').trim() : '' })
    check('台账表头渲染（对接平台 / 通道号 / 在线率 / 状态）',
      ['对接平台', '通道号', '在线率', '状态'].every((h) => head.includes(h)), head.slice(0, 80))

    await waitTotal(page, 5)
    const base = await rowTexts(page)
    const baseText = await bodyText(page)
    check('台账基线数据（5 行 + 「共 5 条」+ 平台名）',
      base.length === 5 && baseText.includes('共 5 条') && baseText.includes('省级粮食监管视频平台') && baseText.includes('库内综合安防平台'),
      'rows=' + base.length + ' · ' + base.map((t) => t.slice(0, 12)).join(' | ').slice(0, 90))
    await page.screenshot({ path: join(outDir, 'videolink-ledger.png') })

    /* ---------- 关键字筛选：先改条件、再点「搜索」才生效 ---------- */
    await applyFilter(page, '库内')
    const filteredOk = await waitTotal(page, 2)
    const filteredRows = await rowTexts(page)
    check('关键字筛选「库内」→ 命中 2 行（先改条件再搜索）',
      filteredOk && filteredRows.length === 2 && filteredRows.every((t) => t.includes('库内综合安防平台')),
      'rows=' + filteredRows.length)
    await page.screenshot({ path: join(outDir, 'videolink-filter.png') })

    /* ---------- 重置 ---------- */
    await resetBtn(page).click({ timeout: 15000 })
    const resetOk = await waitTotal(page, 5)
    const resetRows = await rowTexts(page)
    check('重置筛选 → 恢复全部 5 行', resetOk && resetRows.length === 5, 'rows=' + resetRows.length)

    /* ---------- 新增必填校验：对接平台不能为空（不新增） ---------- */
    await page.click('button:has-text("新增对接平台")', { timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.click('[role="dialog"] button:has-text("保存")', { timeout: 15000 })
    const valShown = await page.waitForFunction(() => {
      const d = document.querySelector('[role="dialog"]')
      return !!d && (d.textContent || '').includes('对接平台不能为空')
    }, null, { timeout: 15000 }).then(() => true).catch(() => false)
    const stillFive = (await bodyText(page)).includes('共 5 条')
    check('新增必填校验提示「对接平台不能为空」且未新增（仍 5 条）', valShown && stillFive, 'msg=' + valShown + ' total5=' + stillFive)
    await page.screenshot({ path: join(outDir, 'videolink-create-validate.png') })
    await page.click('[role="dialog"] button:has-text("取消")', { timeout: 15000 })
    await page.waitForTimeout(600)

    /* ---------- 新增成功：列表 +1 ---------- */
    await page.click('button:has-text("新增对接平台")', { timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await field(page, '对接平台').fill('E2E视频联网平台')
    await field(page, '通道号').fill('34020000001320000099')
    await field(page, '在线率').fill('90')
    await field(page, '状态').fill('normal')
    await waitToastGone(page)
    await page.click('[role="dialog"] button:has-text("保存")', { timeout: 15000 })
    const addToast = await expectToast(page, '操作成功')
    const grewTo6 = await waitTotal(page, 6)
    check('新增成功提示「操作成功」且列表 +1（共 6 条）', addToast.includes('操作成功') && grewTo6, 'toast=' + addToast.slice(0, 40) + ' total6=' + grewTo6)

    /* ---------- 新增行内容：通道号 + 状态 ---------- */
    await applyFilter(page, 'E2E视频联网平台')
    await waitTotal(page, 1)
    const created = await rowText(page, '34020000001320000099')
    check('新增行内容落地（通道号 …099 + 状态「正常」）', created.includes('34020000001320000099') && created.includes('正常'), created.slice(0, 100))
    await page.screenshot({ path: join(outDir, 'videolink-created.png') })

    /* ---------- 在线率巡检 check：onlineRate 90 < 95 → 状态回写「异常」 ---------- */
    await waitToastGone(page)
    await rowAction(page, '34020000001320000099', '在线率巡检').click({ timeout: 15000 })
    const checkToast = await expectToast(page, '操作成功')
    const becameAbnormal = await page.waitForFunction(
      () => { const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes('34020000001320000099')); return !!tr && (tr.textContent || '').includes('异常') },
      null, { timeout: 15000 },
    ).then(() => true).catch(() => false)
    check('在线率巡检提示「操作成功」', checkToast.includes('操作成功'), checkToast.slice(0, 40))
    check('巡检后状态由「正常」回写为「异常」（在线率 90% < 95%）', becameAbnormal, 'abnormal=' + becameAbnormal)
    await page.screenshot({ path: join(outDir, 'videolink-check.png') })

    /* ---------- 信令探测 probe：未配平台 IP → 502 失败提示 ---------- */
    await waitToastGone(page)
    await rowAction(page, '34020000001320000099', '信令探测').click({ timeout: 15000 })
    const probeFail = await expectToast(page, '未配置平台 IP')
    check('信令探测缺参失败提示（未配置平台 IP / 设备编码…）', probeFail.includes('未配置平台 IP'), probeFail.slice(0, 70))
    await page.screenshot({ path: join(outDir, 'videolink-probe-fail.png') })

    /* ---------- 编辑：改通道号，行内容更新 ---------- */
    await waitToastGone(page)
    await rowAction(page, '34020000001320000099', '编辑').click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await field(page, '通道号').fill('34020000001320000098')
    await page.click('[role="dialog"] button:has-text("保存")', { timeout: 15000 })
    const editToast = await expectToast(page, '操作成功')
    const edited = await page.waitForFunction(
      () => Array.from(document.querySelectorAll('table tbody tr')).some((t) => (t.textContent || '').includes('34020000001320000098')),
      null, { timeout: 15000 },
    ).then(() => true).catch(() => false)
    check('编辑保存提示「操作成功」且行通道号更新为 …098', editToast.includes('操作成功') && edited, 'toast=' + editToast.slice(0, 30) + ' edited=' + edited)
    await page.screenshot({ path: join(outDir, 'videolink-edit.png') })

    /* ---------- 信令探测 probe 成功（基线行：库内综合安防平台 …011，6/6 → 100%）---------- */
    await resetBtn(page).click({ timeout: 15000 })
    await waitTotal(page, 6)
    await applyFilter(page, '库内综合安防平台')
    await waitTotal(page, 2)
    await waitToastGone(page)
    await rowAction(page, '34020000001320000011', '信令探测').click({ timeout: 15000 })
    const probeOk = await expectToast(page, '探测成功：通道 6 路 / 在线 6 路')
    check('信令探测成功提示「探测成功：通道 6 路 / 在线 6 路」', probeOk.includes('探测成功：通道 6 路 / 在线 6 路'), probeOk.slice(0, 70))
    await page.screenshot({ path: join(outDir, 'videolink-probe-success.png') })

    /* ---------- 删除：确认弹窗 → 列表 -1 ---------- */
    await resetBtn(page).click({ timeout: 15000 })
    await waitTotal(page, 6)
    await waitToastGone(page)
    await rowAction(page, 'E2E视频联网平台', '删除').click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const confirmTxt = await page.locator('[role="alertdialog"]').first().innerText().then(clamp).catch(() => '')
    check('删除确认弹窗提示（确定要删除吗？此操作不可恢复。）', confirmTxt.includes('确定要删除吗？此操作不可恢复。'), confirmTxt.slice(0, 60))
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const delToast = await expectToast(page, '操作成功')
    const shrankTo5 = await waitTotal(page, 5)
    const gone = (await rowTexts(page)).every((t) => !t.includes('E2E视频联网平台'))
    check('删除成功提示「操作成功」且列表 -1（共 5 条、行已移除）', delToast.includes('操作成功') && shrankTo5 && gone, 'total5=' + shrankTo5 + ' gone=' + gone)
    await page.screenshot({ path: join(outDir, 'videolink-delete.png') })

    /* ---------- 「对接参数清单」弹窗：轻量存在性（深覆盖见 p39.mjs）---------- */
    await dismissDialogs(page)
    await page.click('button:has-text("对接参数清单")', { timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const paramsTxt = await page.waitForFunction(() => {
      const d = document.querySelector('[role="dialog"]')
      return !!d && (d.textContent || '').includes('GB/T 28181 平台对接参数清单')
    }, null, { timeout: 15000 }).then(() => true).catch(() => false)
    const paramsDialog = await dialogText(page)
    check('「对接参数清单」弹窗打开（GB/T 28181 平台对接参数清单）', paramsTxt && paramsDialog.includes('GB/T 28181 平台对接参数清单'), paramsDialog.slice(0, 70))
    await page.screenshot({ path: join(outDir, 'videolink-params.png') })
    await page.click('[role="dialog"] button:has-text("关闭")', { timeout: 15000 })
    await page.waitForTimeout(600)

    /* ---------- 「历史回放」弹窗：轻量存在性（深覆盖见 smoke.mjs）---------- */
    await waitToastGone(page)
    await rowAction(page, '34020000001320000011', '历史回放').click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const recTxt = await page.waitForFunction(() => {
      const d = document.querySelector('[role="dialog"]')
      return !!d && (d.textContent || '').includes('历史回放记录') && (d.textContent || '').includes('最近 24 小时')
    }, null, { timeout: 15000 }).then(() => true).catch(() => false)
    const recDialog = await dialogText(page)
    check('「历史回放」弹窗打开（历史回放记录 + 最近 24 小时时间窗）', recTxt && recDialog.includes('历史回放记录') && recDialog.includes('最近 24 小时'), recDialog.slice(0, 70))
    await page.screenshot({ path: join(outDir, 'videolink-record-info.png') })
    await page.click('[role="dialog"] button:has-text("关闭")', { timeout: 15000 })
    await page.waitForTimeout(400)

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
