#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：三维粮情 / 通风模拟页 —— web/src/pages/thermal3d（路由 /thermal3d，perm monitor:screen）。
// 覆盖：三维温度场渲染（KPI 四卡 / 温度色阶图例 / canvas 挂载容器）、Tab 切换，
// 以及「通风气流仿真」面板：填/选参数 → POST /grainconds/airflow-sim → 结果区块与提示。
// 全程走 mock（VITE_MOCK 默认开启），不触碰后端。
//   node e2e/thermal3d.mjs                                   # 自起 dev server（默认 5267），跑完自动关
//   node e2e/thermal3d.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5267'))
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

// 公告类遮罩弹窗可能在任意时刻弹出：点击前先关掉，被遮罩拦截时重试，最后兜底 force click。
async function robustClick(page, target, opts = {}) {
  for (let i = 0; i < 10; i++) {
    await dismissDialogs(page)
    try { await target.click({ timeout: 4000, ...opts }); return } catch { await page.waitForTimeout(400) }
  }
  await dismissDialogs(page)
  await target.click({ force: true, timeout: 10000 })
}
async function robustFill(page, selector, value) {
  for (let i = 0; i < 10; i++) {
    await dismissDialogs(page)
    try { await page.locator(selector).fill(value, { timeout: 4000 }); return } catch { await page.waitForTimeout(400) }
  }
  await page.locator(selector).fill(value, { force: true, timeout: 10000 })
}

const bodyText = (page) => page.locator('body').innerText().then((s) => (s || '').replace(/\s+/g, ' ').trim()).catch(() => '')

// 读取某个结果指标 tile 的值（label 为 tile 首个子元素，值在 .num 里）。
const tileValue = (page, label) => page.evaluate((lbl) => {
  const divs = Array.from(document.querySelectorAll('div'))
  for (const d of divs) {
    const first = d.firstElementChild
    if (first && (first.textContent || '').trim() === lbl) {
      const valEl = d.querySelector('.num') || d.children[1]
      return valEl ? (valEl.textContent || '').replace(/\s+/g, ' ').trim() : ''
    }
  }
  return ''
}, label)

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
  const runSim = async () => {
    const btn = page.locator('button[type="submit"]').filter({ hasText: '开始仿真' }).first()
    await btn.waitFor({ state: 'visible', timeout: 20000 })
    await robustClick(page, btn)
  }
  const avgSpeed = () => tileValue(page, '平均风速')
  let dialogGuard = null
  try {
    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123）---------- */
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded', timeout: 150000 }).catch(() => {})
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    try {
      await page.reload({ waitUntil: 'domcontentloaded', timeout: 150000 })
    } catch {
      await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded', timeout: 150000 })
    }
    await page.waitForSelector('input[name="username"]', { timeout: 60000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 60000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await dismissDialogs(page)
    await page.waitForTimeout(1200) // 等公告类遮罩稳定
    await dismissDialogs(page)
    // 公告弹窗落地时刻不定：常驻间隔器随出现随关，避免遮罩拦截后续点击/输入
    dialogGuard = setInterval(() => { dismissDialogs(page).catch(() => {}) }, 800)

    /* ---------- 打开 /thermal3d：标题 + 双 Tab ---------- */
    try {
      await page.goto(baseUrl + '/thermal3d', { waitUntil: 'domcontentloaded', timeout: 150000 })
    } catch {
      await page.goto(baseUrl + '/thermal3d', { waitUntil: 'domcontentloaded', timeout: 150000 })
    }
    await page.waitForSelector('[role="tab"]', { timeout: 60000 })
    await dismissDialogs(page)
    await page.waitForTimeout(2500) // 让可能的公告弹窗出现并被关掉
    await dismissDialogs(page)
    // 等温度场数据就绪（KPI 卡片随 GET /thermal3d/field 异步渲染）
    await page.waitForFunction(() => (document.body.innerText || '').includes('最高温度'), null, { timeout: 40000 }).catch(() => {})
    const h1 = (await page.locator('h1').first().innerText().catch(() => '')).replace(/\s+/g, ' ').trim()
    check('打开 /thermal3d 渲染标题「三维温度场」（未被权限拒绝）', h1.includes('三维温度场'), 'h1=' + h1)

    /* ---------- Tab 双项 ---------- */
    const tabField = page.locator('[role="tab"]:text-is("三维温度场")')
    const tabAirflow = page.locator('[role="tab"]:text-is("通风气流仿真")')
    check('Tab「三维温度场」与「通风气流仿真」渲染', (await tabField.count()) > 0 && (await tabAirflow.count()) > 0, 'tabs')

    /* ---------- 三维温度场：KPI 四卡 ---------- */
    const fieldText = await bodyText(page)
    const kpiLabels = ['最高温度', '最低温度', '平均温度', '高温点']
    const kpiHit = kpiLabels.filter((k) => fieldText.includes(k)).length
    check('场视图 KPI 四卡（最高/最低/平均/高温点）渲染', kpiHit === 4 && fieldText.includes('℃'), 'hit=' + kpiHit)

    /* ---------- 图例与温度色阶 ---------- */
    const rampCount = await page.evaluate(() => Array.from(document.querySelectorAll('[style]')).filter((e) => (e.getAttribute('style') || '').includes('--chart')).length)
    check('温度色阶图例文案（温度分布 / 低温 / 高温 / 过热）', fieldText.includes('温度分布') && fieldText.includes('低温') && fieldText.includes('过热'), 'legend')
    check('温度色阶渐变色块 5 段（--chart-1..5）', rampCount === 5, 'ramp=' + rampCount)

    /* ---------- 三维点云 canvas / 挂载容器（headless 下 WebGL 可能不可用 → 退化为容器断言）---------- */
    const canvasCount = await page.locator('canvas').count()
    const mountCount = await page.evaluate(() => {
      const divs = Array.from(document.querySelectorAll('div'))
      return divs.filter((d) => typeof d.className === 'string' && (d.className.includes('h-[360px]') || d.className.includes('h-full w-full'))).length
    })
    check('三维视图视图容器/画布渲染（canvas 或挂载容器存在）', canvasCount > 0 || mountCount > 0, 'canvas=' + canvasCount + ' mount=' + mountCount)
    await page.screenshot({ path: join(outDir, 'thermal3d-field.png') })

    /* ---------- 通风气流仿真：切 Tab → 表单 ---------- */
    await robustClick(page, tabAirflow)
    await page.waitForSelector('#airflow-lengthM', { timeout: 60000 })
    const inputCount = await page.locator('input[id^="airflow-"]').count()
    check('通风参数表单：11 个数字输入 + 粮种/风道下拉', inputCount === 11 && (await page.locator('#airflow-grain').count()) === 1 && (await page.locator('#airflow-duct').count()) === 1, 'inputs=' + inputCount)

    const beforeRun = await bodyText(page)
    check('运行前结果区为空态提示（填写参数后点击「开始仿真」查看结果）', beforeRun.includes('填写参数后点击') && beforeRun.includes('开始仿真'), 'empty')

    /* ---------- 运行默认参数 → 结果区块 ---------- */
    await runSim()
    await page.waitForFunction(() => (document.body.innerText || '').includes('平均风速'), null, { timeout: 30000 })
    const afterRun = await bodyText(page)
    const tileLabels = ['平均风速', '最大风速', '可达风量', '床层阻力', '可达风量比', '气流效率', '预计冷却时长', '预测粮温', '冷却前沿高度', '死角单元', '网格']
    const tileHit = tileLabels.filter((k) => afterRun.includes(k)).length
    check('运行后返回结果区块（仿真结果 + 11 项指标）', afterRun.includes('仿真结果') && tileHit === 11, 'hit=' + tileHit)
    check('结果含单位与网格维度（m/s + 5×5×N）', /\d+(\.\d+)? m\/s/.test(afterRun) && /5×5×[3-8]/.test(afterRun), 'units')
    const avg0 = await avgSpeed()
    await page.screenshot({ path: join(outDir, 'thermal3d-airflow.png') })

    /* ---------- 切换风道形式（地槽 → 垂直管）+ 粮种（稻谷 → 小麦）→ 重跑数据变化 ---------- */
    const pickOption = async (triggerId, wantText) => {
      for (let attempt = 0; attempt < 6; attempt++) {
        await dismissDialogs(page)
        await page.locator(triggerId).click({ timeout: 6000 }).catch(() => {})
        const opened = await page.waitForSelector('[role="listbox"] [role="option"]', { timeout: 6000 }).then(() => true).catch(() => false)
        if (!opened) { await page.waitForTimeout(400); continue }
        const opts = page.locator('[role="listbox"] [role="option"]')
        const texts = (await opts.allInnerTexts()).map((s) => (s || '').trim()).filter(Boolean)
        const opt = opts.filter({ hasText: wantText }).first()
        if ((await opt.count()) === 0) { await page.keyboard.press('Escape').catch(() => {}); await page.waitForTimeout(300); continue }
        await opt.click({ force: true, timeout: 6000 }).catch(() => {})
        return texts
      }
      return []
    }
    const grainTexts = await pickOption('#airflow-grain', '小麦')
    const ductTexts = await pickOption('#airflow-duct', '垂直管')
    check('粮种/风道可选（粮种 3 项 / 风道 3 项）', grainTexts.length === 3 && ductTexts.length === 3, 'grain=[' + grainTexts.join('|') + '] duct=[' + ductTexts.join('|') + ']')
    await runSim()
    await page.waitForFunction((prev) => {
      const divs = Array.from(document.querySelectorAll('div'))
      for (const d of divs) {
        const f = d.firstElementChild
        if (f && (f.textContent || '').trim() === '平均风速') {
          const v = d.querySelector('.num') || d.children[1]
          return !!v && (v.textContent || '').trim() !== prev
        }
      }
      return false
    }, avg0, { timeout: 30000 }).catch(() => {})
    const avg1 = await avgSpeed()
    check('切换风道/粮种后重跑，结果随之变化（平均风速）', avg1 !== '' && avg1 !== avg0, avg0 + ' → ' + avg1)

    /* ---------- 强制告警：进风温度 ≥ 粮温 → 提示区块 ---------- */
    await robustFill(page, '#airflow-airTempC', '30')
    await runSim()
    await page.waitForFunction(() => (document.body.innerText || '').includes('无法降温'), null, { timeout: 30000 }).catch(() => {})
    const warnText = await bodyText(page)
    check('进风温度≥粮温时返回提示区块（提示 / 无法降温）', warnText.includes('无法降温') && warnText.includes('提示'), 'warn')
    await page.screenshot({ path: join(outDir, 'thermal3d-airflow-warning.png') })

    /* ---------- 重置 → 回到空态 ---------- */
    await robustClick(page, page.locator('button:text-is("重置")').first())
    await page.waitForFunction(() => !(document.body.innerText || '').includes('平均风速'), null, { timeout: 15000 }).catch(() => {})
    const resetText = await bodyText(page)
    check('「重置」清空结果回到空态', resetText.includes('填写参数后点击') && !resetText.includes('平均风速'), 'reset')

    check('无未捕获的页面 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    if (dialogGuard) clearInterval(dialogGuard)
    await browser.close().catch(() => {})
    clearTimeout(watchdog)
    stopDevServer()
  }
  const failed = results.filter((x) => !x).length
  console.log((failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过'))
  process.exit(failed ? 1 : 0)
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); stopDevServer(); process.exit(2) })
