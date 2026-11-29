#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：粮情大屏 screen 页 —— web/src/pages/screen（路由 /screen，perm monitor:screen）。
// 覆盖页面级行为（全程 mock，VITE_MOCK 默认开启，不碰真实设备）：
//   - 整页 fixed inset-0 大屏渲染：标题/描述 + 四场景 Tab（库区总览/粮情监测/预警处置/领导驾驶舱）
//   - 概览 4 个 KPI 磁贴来自 GET /reports/overview（非「—」）+ 报警分布/粮温趋势图挂载
//   - 轮播「暂停/开始」按钮文案切换（screen.rotate.pause <-> play）
//   - 预警处置场景：GET /alarms 列表行数 / 等级徽标（低/中/高/严重）/ 处置状态（未处置/已确认/已处置）
//   - 领导驾驶舱：在线率百分比 + 「onlineDevices / devices」提示
//   - 趋势序列来自 buildTrend（graincond mock 的「1 号仓 ≥2 温度点」→ 真数据分支）+ 页脚 liveNote 文案
//   - 「退出大屏」返回上一页
//   node e2e/screen.mjs                                      # 自起 dev server（默认 5269），跑完自动关
//   node e2e/screen.mjs --base-url http://localhost:5275      # 复用已在跑的服务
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
const port = Number(argOf('port', '5269'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out-screen'))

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

// 公告类遮罩弹窗可能在任意时刻弹出（尤其整页导航后重挂载）：点击前先关掉，被遮罩拦截时重试，最后兜底 force click。
async function robustClick(page, target, opts = {}) {
  for (let i = 0; i < 10; i++) {
    await dismissDialogs(page)
    try { await target.click({ timeout: 4000, ...opts }); return } catch { await page.waitForTimeout(400) }
  }
  await dismissDialogs(page)
  await target.click({ force: true, timeout: 10000 })
}

const bodyText = (page) => page.locator('body').innerText().then((s) => (s || '').replace(/\s+/g, ' ').trim()).catch(() => '')
const digits = (s) => ((s || '').match(/\d+/g) || []).join('')

// 读取某个 KPI/磁贴的值（label 为 tile 首个子元素，值在 .num 里，结构见 ScreenPage.tsx 的 TileRow）。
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

// 每个 EChart 容器当前生效的 series 数量（依赖 EChart.tsx 的 DEV 钩子 __echart）。
const seriesCounts = (page) =>
  page.evaluate(() =>
    Array.from(document.querySelectorAll('[data-echart]')).map((el) => {
      const inst = el.__echart
      const opt = inst && typeof inst.getOption === 'function' ? inst.getOption() : null
      return Array.isArray(opt && opt.series) ? opt.series.length : -1
    }),
  )

// 预警处置场景的报警列表行（结构见 ScreenPage.tsx：每行 div 带 justify-between / border-b / last:border-b-0）。
const alarmRowCount = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('div')).filter((e) => typeof e.className === 'string'
    && e.className.includes('justify-between') && e.className.includes('border-b') && e.className.includes('last:border-b-0')).length,
)
// 等级徽标 span（shrink-0 rounded-full ...）的可见文案集合。
const levelBadges = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('span')).filter((s) => typeof s.className === 'string' && s.className.includes('rounded-full'))
    .map((s) => (s.textContent || '').trim()).filter(Boolean),
)

const waitForBody = (page, sub, timeout = 30000) =>
  page.waitForFunction((s) => (document.body.innerText || '').includes(s), sub, { timeout }).then(() => true).catch(() => false)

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
  page.setDefaultNavigationTimeout(120000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  const goto = (path) => page.goto(baseUrl + path, { waitUntil: 'domcontentloaded', timeout: 150000 })
  let dialogGuard = null
  try {
    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123）---------- */
    await goto('/').catch(() => {})
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    try {
      await page.reload({ waitUntil: 'domcontentloaded', timeout: 150000 })
    } catch {
      await goto('/')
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
    // 公告弹窗落地时刻不定：常驻间隔器随出现随关，避免遮罩拦截后续点击
    dialogGuard = setInterval(() => { dismissDialogs(page).catch(() => {}) }, 800)

    /* ---------- 打开 /screen（整页 fixed inset-0，首次 goto 失败重试一次）---------- */
    let opened = false
    for (let i = 0; i < 2 && !opened; i++) {
      try { await goto('/screen'); opened = true } catch { await page.waitForTimeout(1000) }
    }
    await page.waitForSelector('[role="tab"]', { timeout: 60000 })
    await dismissDialogs(page)
    await page.waitForTimeout(2500) // 让可能的公告弹窗出现并被关掉
    await dismissDialogs(page)
    // 等概览数据就绪（KPI 磁贴随 GET /reports/overview 异步渲染，先等「储粮总量」不再显示「—」）
    await page.waitForFunction(() => {
      const divs = Array.from(document.querySelectorAll('div'))
      for (const d of divs) {
        const f = d.firstElementChild
        if (f && (f.textContent || '').trim() === '储粮总量') {
          const v = d.querySelector('.num') || d.children[1]
          return !!v && (v.textContent || '').trim() !== '—'
        }
      }
      return false
    }, null, { timeout: 40000 }).catch(() => {})

    /* ---------- 1) 整页渲染：标题 / 描述 ---------- */
    const h1 = (await page.locator('h1').first().innerText().catch(() => '')).replace(/\s+/g, ' ').trim()
    const firstBody = await bodyText(page)
    check('打开 /screen 渲染标题「粮情大屏」与描述「库区粮情、库存与报警总览」',
      h1.includes('粮情大屏') && firstBody.includes('库区粮情、库存与报警总览'), 'h1=' + h1)
    // 整页沉浸布局（fixed inset-0）
    const immersive = await page.evaluate(() => {
      const el = Array.from(document.querySelectorAll('div')).find((d) => typeof d.className === 'string' && d.className.includes('fixed') && d.className.includes('inset-0') && d.className.includes('z-40'))
      return !!el
    })
    check('大屏整页沉浸布局（fixed inset-0 z-40 容器）', immersive, 'fixed inset-0')

    /* ---------- 2) 四场景 Tab ---------- */
    const tabTexts = (await page.locator('[role="tab"]').allInnerTexts()).map((s) => (s || '').trim()).filter(Boolean)
    const wantTabs = ['库区总览', '粮情监测', '预警处置', '领导驾驶舱']
    check('四场景 Tab 齐全（库区总览/粮情监测/预警处置/领导驾驶舱）',
      wantTabs.every((s) => tabTexts.includes(s)), tabTexts.join('/'))
    const tab = (label) => page.locator('[role="tab"]:text-is("' + label + '")')

    /* ---------- 3) 轮播暂停/开始按钮文案切换（默认 rotate=true → 「暂停轮播」）---------- */
    const pauseBtnText = await page.evaluate(() => {
      const b = Array.from(document.querySelectorAll('button')).find((x) => /暂停轮播|开始轮播/.test(x.textContent || ''))
      return b ? (b.textContent || '').trim() : ''
    })
    await robustClick(page, page.locator('button', { hasText: /暂停轮播|开始轮播/ }).first())
    const resumeOk = await page.waitForFunction(() => {
      const b = Array.from(document.querySelectorAll('button')).find((x) => /暂停轮播|开始轮播/.test(x.textContent || ''))
      return !!b && (b.textContent || '').includes('开始轮播')
    }, null, { timeout: 15000 }).then(() => true).catch(() => false)
    const afterToggle = await page.evaluate(() => {
      const b = Array.from(document.querySelectorAll('button')).find((x) => /暂停轮播|开始轮播/.test(x.textContent || ''))
      return b ? (b.textContent || '').trim() : ''
    })
    check('轮播按钮「暂停轮播」→ 点击 →「开始轮播」',
      pauseBtnText.includes('暂停轮播') && resumeOk && afterToggle.includes('开始轮播'),
      'before="' + pauseBtnText + '" after="' + afterToggle + '"')
    // 保持暂停（rotate=false），后续切 Tab 断言不受 12s 自动轮播打断

    /* ---------- 4) 概览场景：正文关键文案 + KPI 来自 GET /reports/overview ---------- */
    const ovBody = await bodyText(page)
    check('概览场景正文含「粮温趋势（近7日）」与「报警分布」图表标题',
      ovBody.includes('粮温趋势（近7日）') && ovBody.includes('报警分布'), 'overview body')

    const stock = await tileValue(page, '储粮总量')
    const warehouses = await tileValue(page, '在用仓房')
    const alarms = await tileValue(page, '未处置报警')
    const onlineRate = await tileValue(page, '设备在线率')
    const kpiDetail = 'stock="' + stock + '" warehouses="' + warehouses + '" alarms="' + alarms + '" rate="' + onlineRate + '"'
    check('概览 4 个 KPI 磁贴数值来自 /reports/overview（52,400 t / 18 / 5 / 97.4%，非「—」）',
      digits(stock) === '52400' && /t$/.test(stock)
      && warehouses === '18'
      && alarms === '5'
      && /^97[.,]4%$/.test(onlineRate)
      && ![stock, warehouses, alarms, onlineRate].includes('—'),
      kpiDetail)

    /* ---------- 5) 图表容器挂载（不做像素比对）---------- */
    const canvasCount = await page.locator('canvas').count()
    const mountCount = await page.locator('[data-echart]').count()
    check('概览图表容器挂载（[data-echart] ≥1 且 canvas ≥1，不做像素比对）',
      mountCount >= 1 && canvasCount >= 1, 'mount=' + mountCount + ' canvas=' + canvasCount)

    /* ---------- 6) 趋势图 series 数 = buildTrend 真数据分支的温度序列条数（1 号仓 1 条）---------- */
    const ovSeries = await seriesCounts(page)
    check('概览趋势图 series 数 = buildTrend 温度序列条数（mock 1 号仓同一仓房 ≥2 温度点 → 1 条 line）',
      ovSeries.length === 2 && ovSeries[0] === 1 && ovSeries.every((n) => n >= 1), JSON.stringify(ovSeries))
    await page.screenshot({ path: join(outDir, 'screen-overview.png') })

    /* ---------- 7) 页脚说明：graincond mock 有可用温度序列 → liveNote 分支（含点数 count）---------- */
    const noteLine = (await page.evaluate(() => (document.body.innerText || '').split('\n').filter((l) => /采集记录|演示数据/.test(l)).join(' '))).replace(/\s+/g, ' ').trim()
    check('页脚走真数据分支 liveNote（含「粮情采集记录」与点数 10 条，且非 demoNote）',
      /粮情采集记录/.test(noteLine) && /10\s*条/.test(noteLine) && !/演示数据/.test(noteLine), noteLine.slice(0, 90))

    /* ---------- 8) 粮情监测场景：正文关键文案 ---------- */
    await robustClick(page, tab('粮情监测'))
    await waitForBody(page, '温湿度趋势（近7日）', 20000)
    const grainBody = await bodyText(page)
    check('粮情监测场景正文含「温湿度趋势（近7日）」与「气体浓度」图表标题',
      grainBody.includes('温湿度趋势（近7日）') && grainBody.includes('气体浓度'), 'grain body')
    await page.screenshot({ path: join(outDir, 'screen-grain.png') })

    /* ---------- 9) 预警处置场景：列表行数 / 等级徽标 / 处置状态 ---------- */
    await robustClick(page, tab('预警处置'))
    await waitForBody(page, '共 9 条', 20000)
    const alarmBody = await bodyText(page)
    const tiles4 = await Promise.all(['低', '中', '高', '严重'].map((l) => tileValue(page, l)))
    check('预警处置场景正文含「未处置报警」列表标题 +「共 9 条」+ 四档等级磁贴（低/中/高/严重）',
      alarmBody.includes('未处置报警') && alarmBody.includes('共 9 条') && tiles4.every((v) => v !== ''),
      'tiles=' + tiles4.join('|'))

    const rows = await alarmRowCount(page)
    check('告警列表（GET /alarms）行数 = 9（> 0）', rows === 9, 'rows=' + rows)

    const badges = await levelBadges(page)
    const wantLevels = ['高', '中', '严重']
    check('告警等级徽标文案（screen.level.*：高/中/严重）',
      wantLevels.every((l) => badges.includes(l)), 'badges=' + badges.join('/'))

    const wantStatus = ['未处置', '已确认', '已处置']
    check('告警处置状态文案（screen.list.statusOpen/Acked/Resolved：未处置/已确认/已处置）',
      wantStatus.every((s) => alarmBody.includes(s)), 'status in body')
    await page.screenshot({ path: join(outDir, 'screen-alarm.png') })

    /* ---------- 10) 领导驾驶舱场景：在线率百分比 + onlineDevices / devices 提示 ---------- */
    await robustClick(page, tab('领导驾驶舱'))
    await waitForBody(page, '今日报警', 20000)
    const cockpitBody = await bodyText(page)
    const rateText = await page.evaluate(() => {
      const spans = Array.from(document.querySelectorAll('span'))
      const s = spans.find((x) => /^\d+(\.\d+)?%$/.test((x.textContent || '').trim()))
      return s ? (s.textContent || '').trim() : ''
    })
    check('领导驾驶舱含 KPI（今日报警/平均粮温）+ 在线率 97.4% + 「409 / 420」提示',
      cockpitBody.includes('今日报警') && cockpitBody.includes('平均粮温')
      && /^97[.,]4%$/.test(rateText)
      && /409\s*\/\s*420/.test(cockpitBody),
      'rate="' + rateText + '"')
    await page.screenshot({ path: join(outDir, 'screen-cockpit.png') })

    /* ---------- 11) 退出大屏：navigate(-1) 返回上一页 ---------- */
    await robustClick(page, page.locator('button', { hasText: '退出大屏' }).first())
    await page.waitForURL((u) => !String(u).includes('/screen'), { timeout: 20000 }).catch(() => {})
    check('「退出大屏」返回上一页（离开 /screen）', !page.url().includes('/screen'), page.url())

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
