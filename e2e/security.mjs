#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：消防安防 security 页 —— 台账 + 处置状态机闭环。
// 覆盖 web/src/pages/security 的页面级业务动作（全程 mock，VITE mock 默认开启，不碰真实设备）：
//   - 台账（GET /securities）渲染：表头 + 基线数据 + 四种处置状态徽标
//   - 新增 / 编辑 / 删除（删除走 useConfirm 确认弹窗）闭环
//   - 处置状态机推进（POST /securities/:id/status）：normal -> alarm -> acked -> closed
//   - 关键字筛选（FilterBar 表单作用域内点「搜索」才生效）
//   node e2e/security.mjs                                    # 自起 dev server（默认 5227），跑完自动关
//   node e2e/security.mjs --base-url http://localhost:5173   # 复用已在跑的服务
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
const port = Number(argOf('port', '5227'))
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

// 读取消防安防台账表格每一行的可见文本（排除 loading 骨架由调用方负责等待）。
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const rowCount = (page) => page.locator('table tbody tr').count()
const rowText = (page, name) => page.evaluate((nm) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((x) => (x.textContent || '').includes(nm))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, name)
const waitRowCount = (page, n, timeout = 20000) =>
  page.waitForFunction((want) => document.querySelectorAll('table tbody tr').length === want, n, { timeout }).then(() => true).catch(() => false)
const waitRowContains = (page, name, sub, timeout = 15000) =>
  page.waitForFunction(({ nm, sb }) => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => {
    const t = tr.textContent || ''
    return t.includes(nm) && t.includes(sb)
  }), { nm: name, sb: sub }, { timeout }).then(() => true).catch(() => false)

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

// useConfirm 的命令式确认弹窗：role=alertdialog，读文案（标题+描述）后点最后一个按钮（=确认）。
async function confirmDialog(page) {
  await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
  const txt = (await page.locator('[role="alertdialog"]').first().innerText()).replace(/\s+/g, ' ')
  await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
  return txt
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
  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 } })
  // 冷启动下 vite 首次加载整个模块图较慢，给足导航超时，避免误判为失败
  page.setDefaultNavigationTimeout(120000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  try {
    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123）---------- */
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded', timeout: 180000 })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded', timeout: 180000 })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 30000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await dismissDialogs(page)

    /* ---------- 打开 /security，等真实数据行（排除 loading 骨架）---------- */
    await page.goto(baseUrl + '/security', { waitUntil: 'domcontentloaded', timeout: 120000 })
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes('库区周界声光警报器')),
      null,
      { timeout: 30000 },
    )
    await dismissDialogs(page)

    const bodyText0 = await page.locator('body').innerText()
    check('页面渲染「消防安防」标题与说明', bodyText0.includes('消防安防') && bodyText0.includes('消防安防管理'), 'title/desc')

    const headText = (await page.locator('table thead').innerText()).replace(/\s+/g, ' ')
    check('表头含「设施名称 / 设施类型 / 安装位置 / 状态」',
      ['设施名称', '设施类型', '安装位置', '状态'].every((h) => headText.includes(h)), headText)

    const base = await rowTexts(page)
    const wantStatus = ['正常', '报警', '已确认', '已闭环']
    check('基线台账 6 行且四种处置状态徽标齐全',
      base.length === 6 && wantStatus.every((s) => base.some((t) => t.includes(s))), 'rows=' + base.length)
    await page.screenshot({ path: join(outDir, 'security-list.png') })

    /* ---------- 新增：增量 1 行 ---------- */
    const NAME = 'E2E安防-' + Date.now()
    await page.getByRole('button', { name: '新增设施', exact: true }).click()
    const addDlg = page.locator('[role="dialog"]').filter({ hasText: '新增设施' }).last()
    await addDlg.waitFor({ state: 'visible', timeout: 15000 })
    await addDlg.getByLabel('设施名称').fill(NAME)
    await addDlg.getByLabel('设施类型').fill('E2E探测器')
    await addDlg.getByLabel('安装位置').fill('E2E测试位置')
    await addDlg.getByLabel('状态').fill('normal')
    await page.screenshot({ path: join(outDir, 'security-add.png') })
    await addDlg.getByRole('button', { name: '保存' }).click()
    const addToast = await expectToast(page, '操作成功')
    await addDlg.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})
    check('新增：弹窗标题「新增设施」，保存提示「操作成功」', addToast.includes('操作成功'), addToast.slice(0, 60))

    const grew = await waitRowCount(page, 7)
    const newRow = await rowText(page, NAME)
    check('新增后列表 6 → 7 且新行可见', grew && newRow.includes(NAME),
      'rows=' + (await rowCount(page)) + ' row="' + newRow.slice(0, 80) + '"')

    /* ---------- 编辑：改名称 ---------- */
    const NAME2 = NAME + '-改'
    await page.locator('table tbody tr', { hasText: NAME }).first().getByRole('button', { name: '编辑' }).click()
    const editDlg = page.locator('[role="dialog"]').filter({ hasText: '编辑设施' }).last()
    await editDlg.waitFor({ state: 'visible', timeout: 15000 })
    await editDlg.getByLabel('设施名称').fill(NAME2)
    await page.screenshot({ path: join(outDir, 'security-edit.png') })
    await editDlg.getByRole('button', { name: '保存' }).click()
    const editToast = await expectToast(page, '操作成功')
    await editDlg.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})
    check('编辑：保存提示「操作成功」', editToast.includes('操作成功'), editToast.slice(0, 60))
    const renamed = await waitRowContains(page, NAME2, NAME2)
    check('编辑后该行名称更新为「' + NAME2 + '」', renamed, (await rowText(page, NAME2)).slice(0, 80))

    /* ---------- 处置状态机：normal → alarm → acked → closed（基线行「库区周界声光警报器」）---------- */
    const SROW = '库区周界声光警报器'

    await page.locator('table tbody tr', { hasText: SROW }).first().getByRole('button', { name: '触发报警' }).click()
    const trigDialog = await confirmDialog(page)
    const trigToast = await expectToast(page, '操作成功')
    const trigOk = await waitRowContains(page, SROW, '报警')
    check('触发报警：确认弹窗「确认该安防事件触发报警？」→ 提示「操作成功」→ 状态「正常」→「报警」',
      trigDialog.includes('确认该安防事件触发报警？') && trigToast.includes('操作成功') && trigOk,
      'dialog="' + trigDialog.slice(0, 40) + '" row="' + (await rowText(page, SROW)).slice(0, 80) + '"')

    await page.locator('table tbody tr', { hasText: SROW }).first().getByRole('button', { name: '确认' }).click()
    const ackDialog = await confirmDialog(page)
    await expectToast(page, '操作成功')
    const ackOk = await waitRowContains(page, SROW, '已确认')
    check('确认：确认弹窗「确认该安防事件？」→ 状态「报警」→「已确认」',
      ackDialog.includes('确认该安防事件？') && ackOk,
      'dialog="' + ackDialog.slice(0, 40) + '" row="' + (await rowText(page, SROW)).slice(0, 80) + '"')

    await page.locator('table tbody tr', { hasText: SROW }).first().getByRole('button', { name: '闭环' }).click()
    const closeDialog = await confirmDialog(page)
    await expectToast(page, '操作成功')
    const closeOk = await waitRowContains(page, SROW, '已闭环')
    const srow = page.locator('table tbody tr', { hasText: SROW }).first()
    const noNext = (await srow.getByRole('button', { name: '触发报警' }).count()) === 0
      && (await srow.getByRole('button', { name: '闭环' }).count()) === 0
    check('闭环：确认弹窗「确认闭环该安防事件？」→ 状态「已确认」→「已闭环」且推进入口消失（终态无动作）',
      closeDialog.includes('确认闭环该安防事件？') && closeOk && noNext,
      'dialog="' + closeDialog.slice(0, 40) + '" row="' + (await rowText(page, SROW)).slice(0, 80) + '"')
    await page.screenshot({ path: join(outDir, 'security-status.png') })

    /* ---------- 删除：确认弹窗（common.deleteConfirm）→ 行数 7 → 6 ---------- */
    await page.locator('table tbody tr', { hasText: NAME2 }).first().getByRole('button', { name: '删除' }).click()
    const delDialog = await confirmDialog(page)
    const delToast = await expectToast(page, '操作成功')
    const shrunk = await waitRowCount(page, 6)
    const gone = (await rowText(page, NAME2)).length === 0
    check('删除：确认弹窗「确定要删除吗？此操作不可恢复。」→ 提示「操作成功」→ 列表 7 → 6',
      delDialog.includes('确定要删除吗？此操作不可恢复。') && delToast.includes('操作成功') && shrunk && gone,
      'dialog="' + delDialog.slice(0, 40) + '" rows=' + (await rowCount(page)))

    /* ---------- 关键字筛选：限定 FilterBar 表单作用域（避开顶栏同名「全局搜索」）---------- */
    const filterForm = page.locator('form:has(input[placeholder="搜索关键字"])')
    await filterForm.locator('input').fill('中控室')
    await filterForm.locator('button[type="submit"]').click()
    const filtered = await waitRowCount(page, 1)
    const filteredRow = (await rowTexts(page))[0] ?? ''
    check('关键字筛选「中控室」→ 仅剩 1 行且命中',
      filtered && filteredRow.includes('中控室'),
      'rows=' + (await rowCount(page)) + ' row="' + filteredRow.slice(0, 80) + '"')
    await page.screenshot({ path: join(outDir, 'security-filter.png') })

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
