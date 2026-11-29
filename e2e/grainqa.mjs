#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：粮情质量答疑 grainqa 页 —— 历史问答台账 CRUD + 智能问答 + 周期报告建议。
// 覆盖 web/src/pages/grainqa 的页面级业务动作（全程走 mock，VITE mock 默认开启，不触碰真实数据）：
//   - 台账 GET /grainqas 渲染；关键词 / 状态筛选（先改条件、再点「搜索」才生效）+ 重置
//   - 新增 POST /grainqas（必填校验 + 列表 +1）、编辑 PUT /grainqas/:id、删除 DELETE /grainqas/:id（确认弹窗 + 列表 -1）
//   - 详情弹窗（完整问答 + 引用来源）
//   - 智能问答 POST /grainqa/ask（答案 + 引用来源 + 模型）
//   - 周期报告建议 POST /grainqa/report-advice（本周 / 本月，生成结果）
// 注意：kb 页也有一套问答面板，但端点是 /kb/ask、文案不同，切勿混用。
//   node e2e/grainqa.mjs                                   # 自起 dev server（默认 5264），跑完自动关
//   node e2e/grainqa.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5264'))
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
const bodyText = (page) => page.locator('body').innerText().then(clamp).catch(() => '')
const dialogText = (page) => page.locator('[role="dialog"]').first().innerText().then(clamp).catch(() => '')
const alertText = (page) => page.locator('[role="alertdialog"]').first().innerText().then(clamp).catch(() => '')
const screenshot = (page, name) => page.screenshot({ path: join(outDir, name) })

// 分页总数取自分页条「共 N 条」。注意表格「回答」列正文里也可能出现「共 N 条」，
// 所以不能按 body 文本解析，必须定位到分页容器（nav[aria-label="pagination"] 的外层）里的总数 span。
const READ_TOTAL = () => {
  const nav = document.querySelector('nav[aria-label="pagination"]')
  const root = nav && nav.parentElement && nav.parentElement.parentElement
  const span = root && root.querySelector('span')
  const m = span && span.textContent && span.textContent.match(/共\s*(\d+)\s*条/)
  return m ? Number(m[1]) : -1
}
const totalOf = (page) => page.evaluate(READ_TOTAL).catch(() => -1)
const waitTotal = (page, n, timeout = 20000) => page.waitForFunction((want) => {
  const nav = document.querySelector('nav[aria-label="pagination"]')
  const root = nav && nav.parentElement && nav.parentElement.parentElement
  const span = root && root.querySelector('span')
  const m = span && span.textContent && span.textContent.match(/共\s*(\d+)\s*条/)
  return (m ? Number(m[1]) : -1) === want
}, n, { timeout }).catch(() => {})
const waitBody = (page, sub, timeout = 20000) => page.waitForFunction((s) => (document.body.innerText || '').includes(s), sub, { timeout }).catch(() => {})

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
// 变更动作前先等旧 toast 消失，避免叠计数 / 内容误判。
async function clearToasts(page, timeout = 8000) {
  const deadline = Date.now() + timeout
  while (Date.now() < deadline) {
    const n = await page.locator('[data-sonner-toast]').count().catch(() => 0)
    if (n === 0) return
    await page.waitForTimeout(200)
  }
}

// 首个导航冷启动很慢：放宽超时并失败重试一次。
async function gotoRetry(page, url, timeout = 150000) {
  for (let i = 0; i < 2; i++) {
    try { await page.goto(url, { waitUntil: 'domcontentloaded', timeout }); return } catch (e) { if (i === 1) throw e }
  }
}

const KEYWORD_PH = '搜索标题或来源'
const FILTER_FORM = 'form:has(input[placeholder="' + KEYWORD_PH + '"])'
const NEW_TITLE = 'E2E粮情答疑-新增记录'
const EDIT_TITLE = 'E2E粮情答疑-编辑记录'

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
    await gotoRetry(page, baseUrl + '/')
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded', timeout: 120000 })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 60000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await dismissDialogs(page)

    /* ---------- 打开 /grainqa：标题 + 台账表头 + 基线数据 ---------- */
    await page.goto(baseUrl + '/grainqa', { waitUntil: 'domcontentloaded', timeout: 120000 })
    await page.waitForTimeout(1500)
    await dismissDialogs(page)
    await page.waitForTimeout(600)
    await dismissDialogs(page)
    await page.waitForSelector('table tbody tr:has-text("本周粮温概览")', { timeout: 30000 })

    check('页面标题「粮情问答」+ 描述渲染',
      (await page.locator('h1:has-text("粮情问答")').isVisible().catch(() => false)) && (await bodyText(page)).includes('大模型粮情问答与自动报告处置建议'),
      'grainqa header')

    await page.waitForTimeout(400)
    const headText = clamp(await page.locator('table thead').first().innerText().catch(() => ''))
    check('台账表头渲染（标题 / 问题 / 回答 / 来源 / 状态）',
      ['标题', '问题', '回答', '来源', '状态'].every((h) => headText.includes(h)), headText.slice(0, 80))

    const baseTotal = await totalOf(page)
    const baseTitles = await page.evaluate(() =>
      Array.from(document.querySelectorAll('table tbody tr td:nth-child(2)')).map((td) => (td.textContent || '').trim()))
    check('基线数据：3 条历史记录 + 分页「共 3 条」',
      baseTotal === 3 && baseTitles.includes('本周粮温概览') && baseTitles.includes('未闭环告警清单') && baseTitles.includes('3号仓虫害处置建议'),
      'total=' + baseTotal + ' titles=' + baseTitles.join('|').slice(0, 60))
    await screenshot(page, 'grainqa-list.png')

    /* ---------- 筛选：先改条件、再点「搜索」才生效 ---------- */
    await page.fill('input[placeholder="' + KEYWORD_PH + '"]', '本周')
    const beforeSearch = await totalOf(page)
    check('关键词输入后未点「搜索」列表不变（筛选需显式提交）', beforeSearch === 3, 'total=' + beforeSearch)
    await page.click(FILTER_FORM + ' button[type="submit"]', { timeout: 15000 })
    await waitTotal(page, 1)
    check('关键词筛选「本周」→ 命中 1 条', (await totalOf(page)) === 1, 'total=' + (await totalOf(page)))
    await page.click(FILTER_FORM + ' button:has-text("重置")', { timeout: 15000 })
    await waitTotal(page, 3)
    check('点「重置」恢复全量 3 条', (await totalOf(page)) === 3, 'total=' + (await totalOf(page)))

    /* ---------- 状态筛选（字典）→ 空态 ---------- */
    await page.locator(FILTER_FORM + ' button:has-text("状态")').first().click({ timeout: 15000 })
    await page.locator('[role="option"] button:has-text("停用")').first().click({ timeout: 15000 })
    await page.click(FILTER_FORM + ' button[type="submit"]', { timeout: 15000 })
    await waitBody(page, '暂无历史记录')
    check('状态筛选「停用」→ 空态「暂无历史记录」', (await bodyText(page)).includes('暂无历史记录'), 'empty state')
    await screenshot(page, 'grainqa-filter-empty.png')
    await page.click(FILTER_FORM + ' button:has-text("重置")', { timeout: 15000 })
    await waitTotal(page, 3)
    check('状态重置后恢复 3 条', (await totalOf(page)) === 3, 'total=' + (await totalOf(page)))

    /* ---------- 新增：必填校验 + 列表 +1 ---------- */
    await page.click('button:has-text("新增记录")', { timeout: 15000 })
    await page.waitForSelector('[role="dialog"] #grainqa-form', { timeout: 15000 })
    await page.locator('[role="dialog"] button[form="grainqa-form"]').first().click({ timeout: 15000 })
    await waitBody(page, '标题不能为空')
    check('新增必填校验：空标题提示「标题不能为空」', (await dialogText(page)).includes('标题不能为空'), 'validation')

    await page.locator('#grainqa-form input').first().fill(NEW_TITLE)
    await clearToasts(page)
    await page.locator('[role="dialog"] button[form="grainqa-form"]').first().click({ timeout: 15000 })
    const addToast = await expectToast(page, '操作成功')
    await page.waitForSelector('[role="dialog"] #grainqa-form', { state: 'detached', timeout: 15000 }).catch(() => {})
    await waitTotal(page, 4)
    await waitBody(page, NEW_TITLE)
    check('新增成功：提示「操作成功」且列表 3 → 4、新记录出现',
      addToast.includes('操作成功') && (await totalOf(page)) === 4 && (await bodyText(page)).includes(NEW_TITLE),
      'toast=' + addToast.slice(0, 30) + ' total=' + (await totalOf(page)))
    await screenshot(page, 'grainqa-after-add.png')

    /* ---------- 编辑 ---------- */
    await page.locator('tr:has-text("' + NEW_TITLE + '") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"] #grainqa-form', { timeout: 15000 })
    await page.locator('#grainqa-form input').first().fill(EDIT_TITLE)
    await clearToasts(page)
    await page.locator('[role="dialog"] button[form="grainqa-form"]').first().click({ timeout: 15000 })
    const editToast = await expectToast(page, '操作成功')
    await waitBody(page, EDIT_TITLE)
    check('编辑成功：标题更新为「' + EDIT_TITLE + '」且总数仍 4',
      editToast.includes('操作成功') && (await totalOf(page)) === 4 && (await bodyText(page)).includes(EDIT_TITLE),
      'total=' + (await totalOf(page)))

    /* ---------- 详情弹窗 ---------- */
    await page.locator('tr:has-text("未闭环告警清单") button[aria-label="查看详情"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const detail = await dialogText(page)
    check('详情弹窗：展示完整问答与引用来源',
      detail.includes('查看完整的问答内容与引用来源。') && detail.includes('有哪些未闭环告警？') && detail.includes('启用'),
      detail.slice(0, 90))
    await screenshot(page, 'grainqa-detail.png')
    await page.locator('[role="dialog"] button:has-text("关闭")').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { state: 'detached', timeout: 15000 }).catch(() => {})

    /* ---------- 智能问答 POST /grainqa/ask ---------- */
    const qaPlaceholder = 'textarea[placeholder^="请输入粮情问题"]'
    await page.fill(qaPlaceholder, '当前各仓粮温是否正常？')
    await page.locator('button:has-text("提问")').first().click({ timeout: 15000 })
    await waitBody(page, '模型：qwen-plus', 20000)
    const qaText = await bodyText(page)
    check('智能问答：提问后展示答案 + 引用来源 + 模型',
      qaText.includes('粮温') && qaText.includes('引用来源') && qaText.includes('模型：qwen-plus'),
      (qaText.match(/模型：qwen-plus/) || [qaText.slice(0, 60)])[0])
    await screenshot(page, 'grainqa-ask.png')
    check('快捷提问按钮渲染（未闭环告警 / 本周注意）',
      (await page.locator('button:has-text("有哪些未闭环告警？")').first().isVisible().catch(() => false)) &&
      (await page.locator('button:has-text("本周需要注意什么？")').first().isVisible().catch(() => false)),
      'quick buttons')

    /* ---------- 周期报告建议 POST /grainqa/report-advice ---------- */
    await page.locator('button:has-text("生成处置建议")').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    await page.locator('[role="dialog"] button:has-text("生成建议")').first().click({ timeout: 15000 })
    await waitBody(page, '本周粮情处置建议', 20000)
    const adviceText = await dialogText(page)
    check('周期报告建议：生成结果含「处置建议」正文（本周）',
      adviceText.includes('处置建议') && adviceText.includes('本周粮情处置建议'),
      adviceText.slice(0, 80))
    await screenshot(page, 'grainqa-advice.png')
    await page.locator('[role="dialog"] button:has-text("关闭")').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { state: 'detached', timeout: 15000 }).catch(() => {})

    /* ---------- 删除（确认后 -1）---------- */
    await clearToasts(page)
    await page.locator('tr:has-text("' + EDIT_TITLE + '") button[aria-label="删除"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const confirmTxt = await alertText(page)
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const delToast = await expectToast(page, '操作成功')
    await waitTotal(page, 3)
    check('删除：确认弹窗提示「确定要删除吗？此操作不可恢复。」且确认后 4 → 3',
      confirmTxt.includes('确定要删除吗？此操作不可恢复。') && delToast.includes('操作成功') && (await totalOf(page)) === 3 && !(await bodyText(page)).includes(EDIT_TITLE),
      'total=' + (await totalOf(page)))
    await screenshot(page, 'grainqa-after-delete.png')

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
