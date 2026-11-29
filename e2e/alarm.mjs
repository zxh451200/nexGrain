#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：报警中心 alarm 页 —— 本页独有能力的运行期覆盖（mock 模式）。
// 覆盖 web/src/pages/alarm 的页面级动作：
//   - 告警台账渲染 / 关键词筛选（先改条件再点「搜索」才生效）/ 分页总数
//   - 告警规则新增（POST /alarms）、编辑（PUT /alarms/:id）、删除（DELETE /alarms/:id + 确认弹窗）
//   - 规则干跑弹窗（POST /alarms/evaluate：命中 / 未命中，只读不落库）
//   - AI 预警评估弹窗（POST /alarms/ai-evaluate：必填校验 + 霉变/虫害风险结果）
//   - 粮情健康评分弹窗（POST /alarms/health-score：综合健康分 / 维度明细 / 处置建议）
// 注：告警「处置闭环」（接单 → 已处置）已由 e2e/smoke.mjs 覆盖，本脚本刻意不重复。
//   node e2e/alarm.mjs                                    # 自起 dev server（默认 5260），跑完自动关
//   node e2e/alarm.mjs --base-url http://localhost:5173   # 复用已在跑的服务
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
const port = Number(argOf('port', '5260'))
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
    await new Promise((r) => setTimeout(r, 800))
  }
  return false
}

/** 首次加入是整页加载，冷启动可能 >60s：150s 超时并失败重试一次。 */
async function gotoWithRetry(page, url) {
  for (let attempt = 1; attempt <= 2; attempt++) {
    try { await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 150000 }); return }
    catch (e) { if (attempt === 2) throw e; await page.waitForTimeout(2500) }
  }
}

/** 重要公告类遮罩弹窗会在加载后 1~3s 才出现并拦截点击：循环关掉最后一个弹窗。 */
async function dismissDialogs(page) {
  for (let i = 0; i < 8; i++) {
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

/** 关掉公告弹窗后等「稳」：连续 ~2.5s 无 [role="dialog"] 再操作。 */
async function settle(page) {
  const deadline = Date.now() + 12000
  let stableSince = Date.now()
  while (Date.now() < deadline) {
    const n = await page.locator('[role="dialog"]').count().catch(() => 0)
    if (n === 0) {
      if (Date.now() - stableSince >= 2500) return
    } else {
      stableSince = Date.now()
      await dismissDialogs(page)
    }
    await page.waitForTimeout(300)
  }
}

// 等待任意 toast 文本命中子串（忽略已驻留的旧 toast）。
async function expectToast(page, sub, timeout = 15000) {
  const deadline = Date.now() + timeout
  let last = ''
  while (Date.now() < deadline) {
    const texts = await page.locator('[data-sonner-toast]').allInnerTexts().catch(() => [])
    last = texts.join(' | ')
    if (texts.some((t) => t.includes(sub))) return last
    await page.waitForTimeout(200)
  }
  return ''
}

const bodyText = (page) => page.locator('body').innerText().then(clamp).catch(() => '')
const rows = (page) => page.locator('table tbody tr')
const rowTexts = (page) => page.evaluate(() => Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()))
const lastDialogText = (page) => page.locator('[role="dialog"]').last().innerText().then(clamp).catch(() => '')
const totalText = (page) => page.locator('body').innerText().then((t) => (clamp(t).match(/共\s*\d+\s*条/) || [''])[0]).catch(() => '')

/** 等待最后一个弹窗内出现某段文案（结果区/校验提示）。 */
const waitDialogText = (page, sub, timeout = 20000) => page.waitForFunction(
  (s) => { const ds = document.querySelectorAll('[role="dialog"]'); const d = ds[ds.length - 1]; return !!d && (d.textContent || '').includes(s) },
  sub,
  { timeout },
).catch(() => {})

/** 登录：跳过初始化向导 → admin/admin123。dev server 冷启动首屏可能 >60s，失败重试以免 flake。 */
async function login(page) {
  for (let attempt = 1; attempt <= 3; attempt++) {
    await gotoWithRetry(page, baseUrl + '/')
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded', timeout: 120000 })
    const ready = await page.waitForSelector('input[name="username"]', { timeout: 90000 }).then(() => true).catch(() => false)
    if (!ready) continue
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    const done = await page.waitForURL(/dashboard/, { timeout: 45000 }).then(() => true).catch(() => false)
    if (done) return true
  }
  return false
}

/** 关闭最上层弹窗（footer「关闭」按钮）。 */
async function closeTopDialog(page) {
  await page.locator('[role="dialog"] button:has-text("关闭")').last().click({ timeout: 15000 }).catch(() => {})
  await page.waitForTimeout(400)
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

  const NEW_NAME = 'E2E 新增规则'
  const EDIT_ROW = '粮温高温报警'      // mock 种子：level=high, metric=temperature, threshold=25, status=open
  const FILTER_HIT = '水分超标报警'     // 关键词「水分」唯一命中
  const FILTER_MISS = '粮温高温报警'    // 关键词「水分」不应命中

  try {
    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123）---------- */
    const logged = await login(page)
    check('登录成功进入后台', logged && /dashboard/.test(page.url()), page.url())
    await settle(page)

    /* ---------- 打开 /alarm ---------- */
    await gotoWithRetry(page, baseUrl + '/alarm')
    try {
      await page.waitForSelector('table tbody tr', { timeout: 120000 })
    } catch (e) {
      console.log('DEBUG /alarm body:', (await bodyText(page)).slice(0, 300))
      throw e
    }
    await settle(page)

    /* ---------- 台账渲染 ---------- */
    const body = await bodyText(page)
    check(
      '告警台账渲染（表头 5 列 + 种子数据）',
      /规则名称/.test(body) && /告警等级/.test(body) && /监测指标/.test(body) && /阈值/.test(body) && /处置状态/.test(body) &&
        /粮温高温报警/.test(body) && /未处置/.test(body),
      body.slice(0, 120),
    )
    await page.screenshot({ path: join(outDir, 'alarm-list.png') })

    /* ---------- 分页总数基线 ---------- */
    const total0 = await totalText(page)
    check('分页总数基线「共 9 条」', /共\s*9\s*条/.test(total0), total0)

    /* ---------- 关键词筛选：先改条件再点「搜索」才生效（FilterBar draft→filters）---------- */
    const filterForm = page.locator('form:has(input[aria-label="关键词"])')
    await filterForm.locator('input[aria-label="关键词"]').fill('水分')
    await filterForm.locator('button[type="submit"]').click()
    await page.waitForFunction(() => (document.body.innerText || '').includes('共 1 条'), null, { timeout: 15000 }).catch(() => {})
    const filtered = await rowTexts(page)
    const totalFiltered = await totalText(page)
    check(
      '关键词「水分」筛选生效（共 1 条且仅命中「水分超标报警」）',
      /共\s*1\s*条/.test(totalFiltered) && filtered.some((t) => t.includes(FILTER_HIT)) && !filtered.some((t) => t.includes(FILTER_MISS)),
      'total=' + totalFiltered + ' rows=' + filtered.length,
    )
    await page.screenshot({ path: join(outDir, 'alarm-filter.png') })

    /* ---------- 重置恢复 ---------- */
    await filterForm.locator('button:has-text("重置")').click()
    await page.waitForFunction(() => (document.body.innerText || '').includes('共 9 条'), null, { timeout: 15000 }).catch(() => {})
    const totalReset = await totalText(page)
    check('重置后恢复「共 9 条」', /共\s*9\s*条/.test(totalReset), totalReset)

    /* ---------- 新增告警规则（POST /alarms）---------- */
    await page.getByRole('button', { name: '新增告警规则' }).click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const addTitle = await lastDialogText(page)
    check('新增弹窗标题「新增告警规则」', addTitle.includes('新增告警规则'), addTitle.slice(0, 40))
    const addInputs = page.locator('[role="dialog"]').last().locator('input')
    await addInputs.nth(0).fill(NEW_NAME)      // 规则名称
    await addInputs.nth(1).fill('high')        // 告警等级
    await addInputs.nth(2).fill('temperature') // 监测指标
    await addInputs.nth(3).fill('30')          // 阈值
    await page.locator('[role="dialog"]').last().locator('button[type="submit"]').click({ timeout: 15000 })
    const addToast = await expectToast(page, '操作成功')
    await page.waitForFunction(() => (document.body.innerText || '').includes('共 10 条'), null, { timeout: 15000 }).catch(() => {})
    const totalAfterAdd = await totalText(page)
    check('新增成功（toast 操作成功 + 总数 9 → 10）', addToast.includes('操作成功') && /共\s*10\s*条/.test(totalAfterAdd), 'toast=' + addToast.slice(0, 40) + ' total=' + totalAfterAdd)
    await page.screenshot({ path: join(outDir, 'alarm-create.png') })

    /* ---------- 新增行可被检索到（等级「高」）---------- */
    await filterForm.locator('input[aria-label="关键词"]').fill('E2E')
    await filterForm.locator('button[type="submit"]').click()
    await page.waitForFunction((n) => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes(n)), NEW_NAME, { timeout: 15000 }).catch(() => {})
    const addRows = await rowTexts(page)
    check('新增行可检索且等级为「高」', addRows.some((t) => t.includes(NEW_NAME) && t.includes('高')), addRows.join(' || ').slice(0, 90))

    /* ---------- 编辑告警规则（PUT /alarms/:id）：阈值 25 → 26 ---------- */
    await filterForm.locator('button:has-text("重置")').click()
    await page.waitForFunction(() => (document.body.innerText || '').includes('共 10 条'), null, { timeout: 15000 }).catch(() => {})
    await page.locator('tr:has-text("' + EDIT_ROW + '") button[aria-label="编辑"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const editTitle = await lastDialogText(page)
    check('编辑弹窗标题「编辑告警规则」', editTitle.includes('编辑告警规则'), editTitle.slice(0, 40))
    await page.locator('[role="dialog"]').last().locator('input').nth(3).fill('26')
    await page.locator('[role="dialog"]').last().locator('button[type="submit"]').click({ timeout: 15000 })
    const editToast = await expectToast(page, '操作成功')
    await page.waitForFunction((n) => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes(n) && /26/.test(tr.textContent || '')), EDIT_ROW, { timeout: 15000 }).catch(() => {})
    const editedRows = await rowTexts(page)
    const editedRow = editedRows.find((t) => t.includes(EDIT_ROW)) || ''
    check('编辑成功（toast 操作成功 + 行内阈值 25 → 26）', editToast.includes('操作成功') && /26/.test(editedRow), 'row=' + editedRow.slice(0, 60))

    /* ---------- 删除刚新增的行（DELETE /alarms/:id + 确认弹窗）---------- */
    await filterForm.locator('input[aria-label="关键词"]').fill('E2E')
    await filterForm.locator('button[type="submit"]').click()
    await page.waitForFunction((n) => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes(n)), NEW_NAME, { timeout: 15000 }).catch(() => {})
    await page.locator('tr:has-text("' + NEW_NAME + '") button[aria-label="删除"]').first().click({ timeout: 15000 })
    await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
    const confirmText = await page.locator('[role="alertdialog"]').first().innerText().then(clamp).catch(() => '')
    check('删除确认弹窗描述（确定要删除吗？此操作不可恢复。）', confirmText.includes('确定要删除吗？此操作不可恢复。'), confirmText.slice(0, 60))
    await page.locator('[role="alertdialog"] button').last().click({ timeout: 15000 })
    const delToast = await expectToast(page, '操作成功')
    await page.screenshot({ path: join(outDir, 'alarm-delete.png') })
    await filterForm.locator('button:has-text("重置")').click()
    await page.waitForFunction(() => (document.body.innerText || '').includes('共 9 条'), null, { timeout: 15000 }).catch(() => {})
    const totalAfterDel = await totalText(page)
    check('删除成功（toast 操作成功 + 总数回到 共 9 条）', delToast.includes('操作成功') && /共\s*9\s*条/.test(totalAfterDel), 'toast=' + delToast.slice(0, 30) + ' total=' + totalAfterDel)

    /* ---------- 规则干跑弹窗（POST /alarms/evaluate）：命中 ---------- */
    await page.getByRole('button', { name: '规则干跑' }).click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const dryDialog = page.locator('[role="dialog"]').last()
    const dryTitle = await lastDialogText(page)
    await dryDialog.locator('button:has-text("开始干跑")').click({ timeout: 15000 })
    await waitDialogText(page, '命中结果')
    const dryText = await lastDialogText(page)
    check(
      '规则干跑弹窗打开并命中（标题 + 只读说明 + temp 28.5 > 25「满足」→「命中」）',
      dryTitle.includes('规则干跑') && dryTitle.includes('只读，不落库') && dryText.includes('命中结果') && dryText.includes('命中') && dryText.includes('满足'),
      dryText.slice(-100),
    )

    /* ---------- 规则干跑：改读数 → 未命中 ---------- */
    await dryDialog.locator('textarea').nth(1).fill('{"temp":10}')
    await dryDialog.locator('button:has-text("开始干跑")').click({ timeout: 15000 })
    await waitDialogText(page, '未命中')
    const dryText2 = await lastDialogText(page)
    check('规则干跑未命中（temp 10 不满足 →「未命中」）', dryText2.includes('未命中'), dryText2.slice(-80))
    await page.screenshot({ path: join(outDir, 'alarm-dryrun.png') })
    await closeTopDialog(page)

    /* ---------- AI 预警评估弹窗（POST /alarms/ai-evaluate）：必填校验 + 风险结果 ---------- */
    await page.getByRole('button', { name: 'AI 预警评估' }).click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const aiDialog = page.locator('[role="dialog"]').last()
    const aiTitle = await lastDialogText(page)
    await aiDialog.locator('button:has-text("开始评估")').click({ timeout: 15000 })
    await waitDialogText(page, '请输入粮温')
    const aiRequired = await lastDialogText(page)
    check(
      'AI 评估弹窗打开 + 必填校验（标题 + 只读说明 + 空提交提示「请输入粮温」）',
      aiTitle.includes('AI 预警评估') && aiTitle.includes('只读，不落库') && aiRequired.includes('请输入粮温'),
      aiRequired.slice(0, 60),
    )
    const aiInputs = aiDialog.locator('input')
    await aiInputs.nth(0).fill('28')     // 粮温
    await aiInputs.nth(1).fill('14.5')   // 水分
    await aiInputs.nth(2).fill('1200')   // CO2
    await aiInputs.nth(3).fill('400')    // 储藏天数
    await aiInputs.nth(4).fill('6')      // 虫害计数
    await aiInputs.nth(5).fill('80')     // 相对湿度
    await aiDialog.locator('button:has-text("开始评估")').click({ timeout: 15000 })
    await waitDialogText(page, '综合等级')
    const aiResult = await lastDialogText(page)
    check(
      'AI 评估结果（综合等级 + 霉变/虫害风险，高风险读数判「严重」）',
      aiResult.includes('综合等级') && aiResult.includes('霉变风险') && aiResult.includes('虫害风险') && aiResult.includes('严重'),
      aiResult.slice(-120),
    )
    await page.screenshot({ path: join(outDir, 'alarm-ai.png') })
    await closeTopDialog(page)

    /* ---------- 粮情健康评分弹窗（POST /alarms/health-score）：综合分 / 维度 / 建议 ---------- */
    await page.getByRole('button', { name: '粮情健康评分' }).click({ timeout: 15000 })
    await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
    const healthDialog = page.locator('[role="dialog"]').last()
    const healthTitle = await lastDialogText(page)
    const healthInputs = healthDialog.locator('input')
    await healthInputs.nth(0).fill('28')
    await healthInputs.nth(1).fill('14.5')
    await healthInputs.nth(2).fill('1200')
    await healthInputs.nth(3).fill('400')
    await healthInputs.nth(4).fill('6')
    await healthInputs.nth(5).fill('80')
    await healthDialog.locator('button:has-text("开始评分")').click({ timeout: 15000 })
    await waitDialogText(page, '综合健康分')
    const healthResult = await lastDialogText(page)
    check(
      '健康评分弹窗打开并出结果（标题 + 综合健康分 + 维度明细 + 处置建议）',
      healthTitle.includes('粮情健康综合评分') && healthTitle.includes('只读，不落库') && healthResult.includes('综合健康分') && healthResult.includes('维度明细') && healthResult.includes('处置建议') &&
        /粮温/.test(healthResult) && /水分/.test(healthResult),
      healthResult.slice(-120),
    )
    await page.screenshot({ path: join(outDir, 'alarm-health.png') })
    await closeTopDialog(page)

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
