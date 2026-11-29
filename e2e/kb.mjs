#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：领域知识库 kb 页 —— 「文档台账 / 智能问答」双 Tab 与文档增删改查闭环。
// 覆盖 web/src/pages/kb 的页面级业务动作（全程走 mock，VITE mock 默认开启，不触碰真实数据）：
//   - 文档台账 GET /kbs 渲染；关键词筛选（先改条件、再点「搜索」才生效）
//   - 新增 POST /kbs、编辑 PUT /kbs/:id、删除 DELETE /kbs/:id（确认弹窗 + 列表增减）
//   - 文档详情弹窗（分类 / 标签 / 正文）
//   - 智能问答 POST /kb/ask（命中片段 + 评分）
//   node e2e/kb.mjs                                      # 自起 dev server（默认 5225），跑完自动关
//   node e2e/kb.mjs --base-url http://localhost:5173     # 复用已在跑的服务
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
const port = Number(argOf('port', '5225'))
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

const clamp = (s) => String(s || '').replace(/\s+/g, ' ').trim()
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const rowCount = (page) => page.locator('table tbody tr').count()
const hasRow = async (page, sub) => (await rowTexts(page)).some((t) => t.includes(sub))
const waitRows = (page, n, timeout = 20000) =>
  page.waitForFunction((want) => document.querySelectorAll('table tbody tr').length === want, n, { timeout }).catch(() => {})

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

// 知识库筛选输入框（FilterBar 内唯一 Input）；顶栏「全局搜索」按钮与 FilterBar「搜索」按钮同名，
// 故筛选操作限定在 FilterBar 表单作用域内（form:has(...)）以免误点顶栏。
const FILTER_INPUT = 'input[placeholder="搜索标题 / 分类 / 标签"]'
const FILTER_FORM = 'form:has(' + FILTER_INPUT + ')'
// 智能问答输入框（KbAskPanel）。
const ASK_INPUT = 'textarea[placeholder="输入问题，例如：粮情测控系统有哪些技术要求？"]'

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

    /* ---------- 打开 /kb：标题 + 双 Tab ---------- */
    await page.goto(baseUrl + '/kb', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    await dismissDialogs(page)
    check('知识库页标题「领域知识库」渲染', (await clamp(await page.locator('body').innerText())).includes('领域知识库'))
    check('双 Tab「文档台账 / 智能问答」渲染',
      (await page.locator('[role="tab"]:text-is("文档台账")').isVisible()) && (await page.locator('[role="tab"]:text-is("智能问答")').isVisible()))

    /* ---------- 文档台账：基线数据 ---------- */
    const n0 = await rowCount(page)
    const base = await rowTexts(page)
    check('文档台账基线数据渲染（3 条，含 GB/T 26882 与 197 号政策）',
      n0 === 3 && base.some((t) => t.includes('GB/T 26882')) && base.some((t) => t.includes('197')),
      'rows=' + n0 + ' ' + base.join(' || ').slice(0, 90))
    await page.screenshot({ path: join(outDir, 'kb-list.png') })

    /* ---------- 关键词筛选（先改条件、再点 FilterBar 内「搜索」）---------- */
    await page.fill(FILTER_INPUT, '政策')
    await page.locator(FILTER_FORM + ' button[type="submit"]').click({ timeout: 15000 })
    await waitRows(page, 1)
    const filtered = await rowTexts(page)
    check('关键词筛选生效（「政策」→ 命中 1 条且含「国粮仓」）',
      filtered.length === 1 && filtered[0].includes('国粮仓'), filtered.join(' || ').slice(0, 80))
    await page.screenshot({ path: join(outDir, 'kb-filter.png') })
    await page.locator(FILTER_FORM + ' button:has-text("重置")').click({ timeout: 15000 })
    await waitRows(page, 3)
    check('重置筛选恢复全量（回到 3 条）', (await rowCount(page)) === 3, 'rows=' + (await rowCount(page)))

    /* ---------- 新增文档：打开表单 + 必填校验 ---------- */
    const ts = Date.now()
    const NEW_TITLE = 'E2E 新增文档 ' + ts
    const EDIT_TITLE = 'E2E 编辑后 ' + ts
    await page.getByRole('button', { name: '新增文档' }).click({ timeout: 15000 })
    const dlg = page.locator('[role="dialog"]').last()
    await dlg.waitFor({ state: 'visible', timeout: 15000 })
    check('打开新增文档表单（标题「新增文档」）', (await clamp(await dlg.innerText())).includes('新增文档'))
    await dlg.getByRole('button', { name: '保存' }).click({ timeout: 15000 })
    await dlg.getByText('标题不能为空').waitFor({ timeout: 5000 }).catch(() => {})
    check('必填校验：空标题保存提示「标题不能为空」',
      await dlg.getByText('标题不能为空').isVisible().catch(() => false))

    /* ---------- 新增文档：填写标题保存 → 列表 +1 ---------- */
    await dlg.locator('#kb-form input').first().fill(NEW_TITLE)
    await dlg.getByRole('button', { name: '保存' }).click({ timeout: 15000 })
    const addToast = await expectToast(page, '操作成功')
    await waitRows(page, 4)
    check('新增保存成功：提示「操作成功」且列表 3 → 4、新文档在列',
      addToast.includes('操作成功') && (await rowCount(page)) === 4 && (await hasRow(page, NEW_TITLE)),
      'toast=' + addToast.slice(0, 30) + ' rows=' + (await rowCount(page)))
    await page.screenshot({ path: join(outDir, 'kb-after-add.png') })

    /* ---------- 详情弹窗：分类 / 标签 / 正文 ---------- */
    await page.locator('tr:has-text("' + NEW_TITLE + '") button[aria-label="查看"]').first().click({ timeout: 15000 })
    const detail = page.locator('[role="dialog"]').last()
    await detail.waitFor({ state: 'visible', timeout: 15000 })
    const detailText = await clamp(await detail.innerText())
    check('详情弹窗渲染分类 / 标签 / 正文',
      detailText.includes('查看文档分类、标签与正文') && detailText.includes('分类') && detailText.includes('标签') && detailText.includes('正文'),
      detailText.slice(0, 80))
    await page.screenshot({ path: join(outDir, 'kb-detail.png') })
    await detail.getByRole('button', { name: '关闭' }).click({ timeout: 15000 })
    await detail.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})

    /* ---------- 编辑文档：打开表单 + 改标题保存 → 列表标题更新 ---------- */
    await page.locator('tr:has-text("' + NEW_TITLE + '") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    const editDlg = page.locator('[role="dialog"]').last()
    await editDlg.waitFor({ state: 'visible', timeout: 15000 })
    check('打开编辑表单（标题「编辑文档」）', (await clamp(await editDlg.innerText())).includes('编辑文档'))
    await editDlg.locator('#kb-form input').first().fill(EDIT_TITLE)
    await editDlg.getByRole('button', { name: '保存' }).click({ timeout: 15000 })
    const editToast = await expectToast(page, '操作成功')
    await page.waitForFunction((sub) => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes(sub)), EDIT_TITLE, { timeout: 15000 }).catch(() => {})
    check('编辑保存成功且列表标题更新为「' + EDIT_TITLE + '」',
      editToast.includes('操作成功') && (await hasRow(page, EDIT_TITLE)),
      'toast=' + editToast.slice(0, 30))
    await page.screenshot({ path: join(outDir, 'kb-after-edit.png') })

    /* ---------- 删除文档：确认弹窗文案 + 确认 → 列表 -1 ---------- */
    await page.locator('tr:has-text("' + EDIT_TITLE + '") button[aria-label="删除"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const confirmText = await clamp(await page.locator('[role="alertdialog"]').first().innerText())
    check('删除确认弹窗文案命中「确定要删除吗？此操作不可恢复。」',
      confirmText.includes('确定要删除吗？此操作不可恢复。'), confirmText.slice(0, 60))
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const delToast = await expectToast(page, '操作成功')
    await waitRows(page, 3)
    check('删除成功：提示「操作成功」且列表 4 → 3',
      delToast.includes('操作成功') && (await rowCount(page)) === 3,
      'toast=' + delToast.slice(0, 30) + ' rows=' + (await rowCount(page)))
    await page.screenshot({ path: join(outDir, 'kb-after-delete.png') })

    /* ---------- 智能问答面板：提问 → 命中片段 + 评分 ---------- */
    await page.click('[role="tab"]:text-is("智能问答")')
    await page.waitForSelector(ASK_INPUT, { timeout: 15000 })
    await page.fill(ASK_INPUT, '粮情测控')
    await page.getByRole('button', { name: '提问' }).click({ timeout: 15000 })
    await page.waitForFunction(() => /命中片段（\d+）/.test(document.body.innerText), null, { timeout: 15000 }).catch(() => {})
    const askText = await clamp(await page.locator('body').innerText())
    const hit = askText.match(/命中片段（(\d+)）/)
    check('智能问答命中片段（「粮情测控」→ 命中 N>0 且含评分）',
      !!hit && Number(hit[1]) > 0 && /评分/.test(askText),
      hit ? '命中 ' + hit[1] + ' 条' : askText.slice(0, 80))
    await page.screenshot({ path: join(outDir, 'kb-ask.png') })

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