#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：AI 视频分析 videoai 页 —— 台账筛选 + 新增/编辑/删除闭环 + 处置状态推进。
// 覆盖：GET /videoais、POST /videoais、PUT /videoais/:id、DELETE /videoais/:id、POST /videoais/:id/status（pending -> confirmed / ignored）。
// 全程走 mock（VITE mock 默认开启），不触碰真实视频设备与算法服务。
//   node e2e/videoai.mjs                                   # 自起 dev server（默认 5228），跑完自动关
//   node e2e/videoai.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5228'))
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

// 端口占用探测（netstat）。
function portListenerPid(p) {
  try {
    const out = spawnSync('netstat', ['-ano', '-p', 'tcp'], { encoding: 'utf8' }).stdout || ''
    for (const line of out.split(/\r?\n/)) {
      if (!/LISTENING/i.test(line)) continue
      const cols = line.trim().split(/\s+/)
      if ((cols[1] || '').endsWith(':' + p)) return Number(cols[cols.length - 1]) || 0
    }
  } catch { /* ignore */ }
  return 0
}
// 仅当占用者是「本仓库的 vite + 本脚本的端口」时才认定是自己的残留，绝不误伤他人端口。
function isOwnVite(pid) {
  try {
    const out = spawnSync('powershell', ['-NoProfile', '-Command', "(Get-CimInstance Win32_Process -Filter 'ProcessId=" + pid + "').CommandLine"], { encoding: 'utf8' }).stdout || ''
    return /vite/i.test(out) && out.includes(String(port)) && /nexGrain/i.test(out)
  } catch { return false }
}
function taskkill(pid) {
  if (!pid) return
  try { spawnSync('taskkill', ['/pid', String(pid), '/T', '/F'], { stdio: 'ignore' }) } catch { /* ignore */ }
}

let dev = null
let weStarted = false
function startDevServer() {
  weStarted = true
  dev = spawn(process.execPath, [join(webDir, 'node_modules', 'vite', 'bin', 'vite.js'), '--port', String(port), '--strictPort'], { cwd: webDir, stdio: 'ignore' })
}
function stopDevServer() {
  const pid = dev && dev.pid
  dev = null
  taskkill(pid)
  if (!weStarted) return
  weStarted = false
  // Windows 偶发：node 被 taskkill 后仍持有端口；只在确认是本仓库 vite 时按端口兜底，绝不 kill 他人端口。
  const owner = portListenerPid(port)
  if (owner && owner !== pid && isOwnVite(owner)) taskkill(owner)
}
async function waitForServer(url, timeoutMs = 90000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try { const res = await fetch(url, { signal: AbortSignal.timeout(3000) }); if (res.status < 500) return true } catch { /* 未就绪 */ }
    await new Promise((r) => setTimeout(r, 700))
  }
  return false
}

// 关掉会拦截点击的「重要公告」等遮罩弹窗：等到连续 2.5s 探测不到 dialog 才返回
// （公告在整页加载后常延迟出现，不能一探测到空就退出）。
async function dismissDialogs(page) {
  const quietMs = 2500
  const started = Date.now()
  let lastSeen = Date.now()
  for (;;) {
    const open = await page.locator('[role="dialog"]').count().catch(() => 0)
    if (open) {
      lastSeen = Date.now()
      const text = await page.evaluate(() => {
        const dlgs = Array.from(document.querySelectorAll('[role="dialog"]'))
        const dlg = dlgs[dlgs.length - 1]
        if (!dlg) return ''
        const btns = Array.from(dlg.querySelectorAll('button'))
        const target = btns.find((b) => /已读|我知道了|关闭/.test(b.textContent || '')) || btns[btns.length - 1]
        if (target) target.click()
        return (dlg.textContent || '').replace(/\s+/g, ' ').trim()
      })
      if (text) console.log('· 关闭拦路弹窗：' + text.slice(0, 60))
      await page.waitForTimeout(500)
      continue
    }
    if (Date.now() - lastSeen >= quietMs) return
    if (Date.now() - started > 25000) return
    await page.waitForTimeout(400)
  }
}

const clamp = (s) => String(s || '').replace(/\s+/g, ' ').trim()
const bodyText = (page) => page.locator('body').innerText().then(clamp).catch(() => '')
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const rowCount = async (page) => (await rowTexts(page)).length
const countWith = async (page, sub) => (await rowTexts(page)).filter((t) => t.includes(sub)).length
const rowText = (page, needle) => page.evaluate((n) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(n))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, needle)

// 列表就绪：出现真实状态徽标（排除 loading 骨架行）。
const waitReady = (page) => page.waitForFunction(
  () => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => /待处置|已确认|已忽略/.test(tr.textContent || '')),
  null,
  { timeout: 30000 },
)
const waitRows = (page, n) => page.waitForFunction((want) => document.querySelectorAll('table tbody tr').length === want, n, { timeout: 20000 }).catch(() => {})
const waitRowHas = (page, needle, sub) => page.waitForFunction((cfg) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(cfg.needle))
  return !!tr && (tr.textContent || '').includes(cfg.sub)
}, { needle, sub }, { timeout: 15000 }).catch(() => {})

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

// 顶栏「全局搜索」与 FilterBar「搜索」同名，筛选一律限定 FilterBar 表单作用域。
const filterForm = (page) => page.locator('form:has(input[aria-label="关键词"])')
// 确认框：AlertDialogAction 为最后一个按钮。
async function confirmDialog(page) {
  await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
  const txt = clamp(await page.locator('[role="alertdialog"]').first().innerText())
  await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
  return txt
}
// 冷启动偶发慢：整页导航给足超时并重试。
async function gotoRetry(page, url, tries = 3) {
  for (let i = 1; i <= tries; i++) {
    try { await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 90000 }); return true } catch { await page.waitForTimeout(1200) }
  }
  return false
}

// 登录：跳过初始化向导 → admin/admin123；dev server 冷启动偶发慢，失败重试以免 flake。
async function login(page) {
  for (let attempt = 1; attempt <= 4; attempt++) {
    try {
      await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded', timeout: 90000 })
      await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
      await page.reload({ waitUntil: 'domcontentloaded', timeout: 90000 })
      await page.waitForTimeout(1200)
      await page.waitForSelector('input[name="username"]', { timeout: 25000 })
      await page.fill('input[name="username"]', 'admin')
      await page.fill('input[name="password"]', 'admin123')
      await page.click('button[type="submit"]', { noWaitAfter: true })
      if (await page.waitForURL(/dashboard/, { timeout: 25000 }).then(() => true).catch(() => false)) return true
    } catch { /* 冷启动慢或热更新打断，重试 */ }
  }
  return false
}

async function main() {
  const watchdog = setTimeout(() => { console.error('脚本超时（>8min）'); stopDevServer(); process.exit(2) }, 8 * 60 * 1000)
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium')
  if (!explicit) {
    // 端口被占：自己的残留顺手清掉，别人的端口一律不碰，直接报错。
    const busy = portListenerPid(port)
    if (busy) {
      if (isOwnVite(busy)) { console.log('· 清理残留的本脚本 vite（PID ' + busy + '，端口 ' + port + '）'); taskkill(busy) }
      else throw new Error('端口 ' + port + ' 已被占用（PID ' + busy + '，非本脚本启动）；请改用 --base-url 或 --port，本脚本不会 kill 他人端口')
    }
    console.log('· 启动 dev server：vite --port ' + port)
    startDevServer()
    if (!(await waitForServer(baseUrl))) throw new Error('dev server 未在 90s 内就绪：' + baseUrl)
    await new Promise((r) => setTimeout(r, 500))
    // strictPort：端口被占时 vite 会立刻退出，这里显式报错，避免拿到半死服务。
    if (dev && dev.exitCode !== null) throw new Error('端口 ' + port + ' 启动失败（可能被占用），请释放端口或改用 --base-url')
  }
  mkdirSync(outDir, { recursive: true })
  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 } })
  page.setDefaultNavigationTimeout(90000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  try {
    /* ---------- 登录：mock-initialized → admin/admin123 → 关「重要公告」遮罩 ---------- */
    const logged = await login(page)
    check('登录成功进入后台', logged && /dashboard/.test(page.url()), page.url())

    /* ---------- 打开 /videoai ---------- */
    await gotoRetry(page, baseUrl + '/videoai')
    await dismissDialogs(page)
    await waitReady(page)
    check('页面标题/描述渲染（视频智能分析 / 视频智能分析管理）', (await bodyText(page)).includes('视频智能分析管理'), page.url())

    /* ---------- 表头 5 列 ---------- */
    const headers = await page.evaluate(() => Array.from(document.querySelectorAll('table thead th')).map((th) => (th.textContent || '').trim()))
    const wantHeads = ['视频通道', '识别行为', '告警级别', '发生时间', '状态']
    check('表头 5 列齐全（视频通道 / 识别行为 / 告警级别 / 发生时间 / 状态）', wantHeads.every((h) => headers.includes(h)), headers.filter(Boolean).join('/'))

    /* ---------- 基线数据：6 行 + 状态分布 ---------- */
    const base = await rowTexts(page)
    check('基线列表渲染 6 行', base.length === 6, 'rows=' + base.length)
    const np = await countWith(page, '待处置')
    const nc = await countWith(page, '已确认')
    const ni = await countWith(page, '已忽略')
    check('基线状态徽标分布（待处置 2 / 已确认 2 / 已忽略 2）', np === 2 && nc === 2 && ni === 2, 'pending=' + np + ' confirmed=' + nc + ' ignored=' + ni)
    await page.screenshot({ path: join(outDir, 'videoai-list.png') })

    /* ---------- 关键字筛选：FilterBar 表单内输入「烟火」→ 需点「搜索」才生效 ---------- */
    await dismissDialogs(page)
    const ff = filterForm(page)
    await ff.locator('input[aria-label="关键词"]').fill('烟火')
    await ff.locator('button[type="submit"]').click()
    await waitRows(page, 1)
    const filtered = await rowTexts(page)
    check('筛选「烟火」命中 1 行且为「烟火识别」', filtered.length === 1 && filtered[0].includes('烟火识别'), 'rows=' + filtered.length)

    /* ---------- 重置恢复基线 6 行 ---------- */
    await ff.locator('button:has-text("重置")').click()
    await waitRows(page, 6)
    check('重置后恢复基线 6 行', (await rowCount(page)) === 6, 'rows=' + (await rowCount(page)))

    /* ---------- 新增闭环：先空表单校验，再填写保存 ---------- */
    await dismissDialogs(page)
    await page.click('button:has-text("新增分析记录")', { timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const addDlg = page.locator('[role="dialog"]').last()
    await addDlg.locator('button:has-text("保存")').click({ timeout: 15000 })
    await page.waitForTimeout(700)
    const addErr = clamp(await addDlg.innerText())
    check('新增弹窗标题「新增分析记录」+ 空「视频通道」校验提示「视频通道不能为空」', addErr.includes('新增分析记录') && addErr.includes('视频通道不能为空'), addErr.slice(0, 80))

    const fields = addDlg.locator('form#videoai-form input')
    await fields.nth(0).fill('E2E-视频通道A')
    await fields.nth(1).fill('E2E-行为')
    await fields.nth(2).fill('高')
    await fields.nth(3).fill('pending')
    await addDlg.locator('button:has-text("保存")').click({ timeout: 15000 })
    const createToast = await expectToast(page, '操作成功')
    await waitRows(page, 7)
    await waitRowHas(page, 'E2E-视频通道A', '待处置')
    const createdRow = await rowText(page, 'E2E-视频通道A')
    check('新增保存成功（提示「操作成功」+ 列表 7 行 + 新行「待处置」）', createToast.includes('操作成功') && createdRow.includes('E2E-视频通道A') && createdRow.includes('待处置') && (await rowCount(page)) === 7, 'rows=' + (await rowCount(page)))

    /* ---------- 编辑闭环：改「识别行为」 ---------- */
    await page.locator('tr:has-text("E2E-视频通道A") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const editDlg = page.locator('[role="dialog"]').last()
    const editTitle = clamp(await editDlg.innerText())
    await editDlg.locator('form#videoai-form input').nth(1).fill('E2E-行为改')
    await editDlg.locator('button:has-text("保存")').click({ timeout: 15000 })
    const editToast = await expectToast(page, '操作成功')
    await waitRowHas(page, 'E2E-视频通道A', 'E2E-行为改')
    check('编辑弹窗标题「编辑分析记录」+ 保存后行内容更新为「E2E-行为改」', editTitle.includes('编辑分析记录') && editToast.includes('操作成功') && (await rowText(page, 'E2E-视频通道A')).includes('E2E-行为改'), editTitle.slice(0, 60))

    /* ---------- 处置推进：pending -> confirmed（确认为真实事件）---------- */
    await page.locator('tr:has-text("E2E-视频通道A") button[aria-label="确认为真实事件"]').first().click({ timeout: 15000 })
    const accTxt = await confirmDialog(page)
    const accToast = await expectToast(page, '操作成功')
    await waitRowHas(page, 'E2E-视频通道A', '已确认')
    check('处置「确认为真实事件」确认文案「确认该视频AI事件为真实告警？」→ 状态转「已确认」', accTxt.includes('确认该视频AI事件为真实告警？') && accToast.includes('操作成功') && (await rowText(page, 'E2E-视频通道A')).includes('已确认'), accTxt.slice(0, 70))

    /* ---------- 处置推进：pending -> ignored（忽略，换基线行「库区主干道」）---------- */
    await page.locator('tr:has-text("库区主干道") button[aria-label="忽略"]').first().click({ timeout: 15000 })
    const ignTxt = await confirmDialog(page)
    const ignToast = await expectToast(page, '操作成功')
    await waitRowHas(page, '库区主干道', '已忽略')
    check('处置「忽略」确认文案「忽略该视频AI事件？」→ 状态转「已忽略」', ignTxt.includes('忽略该视频AI事件？') && ignToast.includes('操作成功') && (await rowText(page, '库区主干道')).includes('已忽略'), ignTxt.slice(0, 60))

    /* ---------- 删除闭环：确认文案 + 行移除 ---------- */
    await page.locator('tr:has-text("E2E-视频通道A") button[aria-label="删除"]').first().click({ timeout: 15000 })
    const delTxt = await confirmDialog(page)
    const delToast = await expectToast(page, '操作成功')
    await waitRows(page, 6)
    const afterDelete = await rowTexts(page)
    check('删除确认文案「确定要删除吗？此操作不可恢复。」→ 提示「操作成功」且该行移除（回到 6 行）', delTxt.includes('确定要删除吗？此操作不可恢复。') && delToast.includes('操作成功') && afterDelete.length === 6 && !afterDelete.some((t) => t.includes('E2E-视频通道A')), 'rows=' + afterDelete.length)
    await page.screenshot({ path: join(outDir, 'videoai-after-delete.png') })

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
