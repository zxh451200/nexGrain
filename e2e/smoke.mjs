#!/usr/bin/env node
// 用户区 UI 冒烟脚本（非框架区）：粮情大屏四场景 + 表样「字段映射」表格。
// 覆盖两类历史真 bug：① mock 路由遮蔽导致聚合接口 404（KPI 变「—」）；
// ② ECharts setOption 默认 merge 导致切换场景残留上一场景 series。用法见 e2e/README.md。
//
//   node e2e/smoke.mjs                                  # 自起 dev server（默认 5199）→ 跑完自动关
//   node e2e/smoke.mjs --base-url http://localhost:5173  # 复用已在跑的服务
//   node e2e/smoke.mjs --out e2e/out --keep-open         # 指定出图目录、保留浏览器

import { spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const webDir = join(root, 'web')
const require = createRequire(join(webDir, 'package.json'))

const args = process.argv.slice(2)
const argOf = (name, def) => {
  const i = args.indexOf('--' + name)
  return i >= 0 && args[i + 1] ? args[i + 1] : def
}
const port = Number(argOf('port', '5199'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out'))
const keepOpen = args.includes('--keep-open')

const results = []
const check = (name, ok, detail = '') => {
  results.push({ name, ok })
  console.log((ok ? 'PASS  ' : 'FAIL  ') + name + (detail ? '  — ' + detail : ''))
}

/** Chromium 可执行文件：PLAYWRIGHT_EXECUTABLE / CHROME_PATH 优先，其次 ms-playwright 缓存。 */
function findChromium() {
  const env = process.env.PLAYWRIGHT_EXECUTABLE || process.env.CHROME_PATH
  if (env && existsSync(env)) return env
  const bases = [process.env.PLAYWRIGHT_BROWSERS_PATH, process.env.LOCALAPPDATA && join(process.env.LOCALAPPDATA, 'ms-playwright')].filter(Boolean)
  const rels = [
    ['chrome-win64', 'chrome.exe'],
    ['chrome-win', 'chrome.exe'],
    ['chrome-linux', 'chrome'],
    ['chrome-mac', 'Chromium.app', 'Contents', 'MacOS', 'Chromium'],
  ]
  for (const base of bases) {
    if (!existsSync(base)) continue
    for (const dir of readdirSync(base).filter((d) => d.startsWith('chromium')).sort().reverse()) {
      for (const rel of rels) {
        const p = join(base, dir, ...rel)
        if (existsSync(p)) return p
      }
    }
  }
  return null
}

let dev = null
/** 直接拉起 vite（不经 npm shell），避免 Windows 下 shell:true 的安全告警与子进程难回收。 */
function startDevServer() {
  dev = spawn(process.execPath, [join(webDir, 'node_modules', 'vite', 'bin', 'vite.js'), '--port', String(port), '--strictPort'], {
    cwd: webDir,
    stdio: 'ignore',
  })
}
function stopDevServer() {
  if (!dev) return
  // Windows 下 vite 会派生 esbuild 等子进程；只 kill 父进程会留下占住 stdout 管道的孤儿子进程，
  // 导致父 shell 等 EOF 永久挂住 —— 用 taskkill /T 结束整棵进程树。
  try {
    if (process.platform === 'win32') spawnSync('taskkill', ['/pid', String(dev.pid), '/T', '/F'], { stdio: 'ignore' })
    else dev.kill('SIGKILL')
  } catch {
    dev.kill()
  }
  dev = null
}
async function waitForServer(url, timeoutMs = 90000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const res = await fetch(url, { signal: AbortSignal.timeout(3000) })
      if (res.status < 500) return true
    } catch {
      /* 还没起来 */
    }
    await new Promise((r) => setTimeout(r, 700))
  }
  return false
}

/** 关掉框架自动弹窗（如「系统升级维护通知」）：点「全部已读」或最后一个按钮。 */
async function dismissDialog(page) {
  await page.evaluate(() => {
    const dlg = document.querySelector('[role="dialog"]')
    if (!dlg) return
    const btns = Array.from(dlg.querySelectorAll('button'))
    const target = btns.find((b) => (b.textContent || '').includes('已读')) || btns[btns.length - 1]
    if (target) target.click()
  })
  await page.waitForTimeout(700)
}

async function clickTab(page, label) {
  await page.click('[role="tab"]:text-is("' + label + '")', { timeout: 15000 })
  await page.waitForTimeout(1900)
}

/** 每个 EChart 容器当前生效的 series 数量（依赖 EChart.tsx 的 DEV 钩子）。 */
const seriesCounts = (page) =>
  page.evaluate(() =>
    Array.from(document.querySelectorAll('[data-echart]')).map((el) => {
      const inst = el.__echart
      const opt = inst && typeof inst.getOption === 'function' ? inst.getOption() : null
      return Array.isArray(opt && opt.series) ? opt.series.length : -1
    }),
  )

const tilesOf = (page) => page.evaluate(() => Array.from(document.querySelectorAll('.num')).map((e) => (e.textContent || '').trim()))

/** 从各页面目录的 route.tsx 读取业务路由路径（跳过带参数的路由），保证清单与代码同步。 */
function routePaths() {
  const dir = join(webDir, 'src', 'pages')
  const out = []
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue
    const file = join(dir, entry.name, 'route.tsx')
    if (!existsSync(file)) continue
    const src = readFileSync(file, 'utf8')
    for (const m of src.matchAll(/path:\s*'([^']+)'/g)) {
      const p = m[1]
      if (p && !p.includes(':') && !out.includes(p)) out.push(p)
    }
  }
  return out.sort()
}

async function main() {
  // 看门狗：无人值守运行不会永久挂住（8 分钟封顶），超时按脚本异常退出
  const watchdog = setTimeout(() => {
    console.error('冒烟脚本超时（>8min），强制退出')
    stopDevServer()
    process.exit(2)
  }, 8 * 60 * 1000)
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium：请先执行 npx playwright install chromium，或用 PLAYWRIGHT_EXECUTABLE 指定浏览器路径')
  const { chromium } = require('playwright-core')

  if (!explicit) {
    console.log('· 启动 dev server：npm run dev -- --port ' + port)
    startDevServer()
    if (!(await waitForServer(baseUrl))) throw new Error('dev server 未在 90s 内就绪：' + baseUrl)
  }
  mkdirSync(outDir, { recursive: true })

  // launchServer + connect：BrowserServer 暴露 process()，可拿到真实 PID 并整树强杀；
  // 避免 playwright-core ≥1.6 里 Browser 不再有 process()、且 Windows 上 browser.close() 偶发挂住/残留子进程占住 stdout 管道。
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browserPid = server.process()?.pid ?? null
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 } })
  // 冷启动首个导航在负载下可能 > 默认 30s：放宽导航超时，避免误报 flake。
  page.setDefaultNavigationTimeout(60000)
  const pageErrors = []
  page.on('pageerror', (e) => pageErrors.push(String(e)))

  try {
    /* ---------- 登录（mock 模式：admin / admin123） ---------- */
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(2500)
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]')
    await page.waitForTimeout(4000)
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())

    /* ---------- 粮情大屏：四场景 + 图表 series 无残留 ---------- */
    await page.goto(baseUrl + '/screen', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(3800)
    await dismissDialog(page)

    const tabs = await page.evaluate(() => Array.from(document.querySelectorAll('[role="tab"]')).map((e) => (e.textContent || '').trim()))
    const scenes = ['库区总览', '粮情监测', '预警处置', '领导驾驶舱']
    check('大屏四场景 Tab 齐全', scenes.every((s) => tabs.includes(s)), tabs.join('/'))

    await page.click('button:has-text("暂停轮播")', { timeout: 15000 })
    await page.waitForTimeout(600)

    await clickTab(page, '库区总览')
    const overviewSeries = await seriesCounts(page)
    check('库区总览图表 series 有效（2 图且都有 series）', overviewSeries.length === 2 && overviewSeries.every((n) => n >= 1), JSON.stringify(overviewSeries))
    const overviewTiles = await tilesOf(page)
    check('概览 KPI 有真实数据（无「—」）', !overviewTiles.includes('—'), overviewTiles.join(' / '))
    // 趋势序列来源说明：有采集数据走「取自粮情采集记录」，无数据回落「演示数据」（buildTrend 的分支）。
    const footNote = await page.evaluate(() => (document.body.innerText || '').split('\n').filter((l) => /采集记录|演示数据/.test(l)).join(' '))
    check('趋势曲线走真数据分支（取自粮情采集记录）', /采集记录/.test(footNote), footNote.slice(0, 80))
    await page.screenshot({ path: join(outDir, 'screen-overview.png') })

    await clickTab(page, '粮情监测')
    const grainSeries = await seriesCounts(page)
    check('粮情监测图表 series 有效（2 图且都有 series）', grainSeries.length === 2 && grainSeries.every((n) => n >= 1), JSON.stringify(grainSeries))
    await page.screenshot({ path: join(outDir, 'screen-grain.png') })

    await clickTab(page, '库区总览')
    const backSeries = await seriesCounts(page)
    check('切回概览无上一场景 series 残留（与首次进入逐项一致）', JSON.stringify(backSeries) === JSON.stringify(overviewSeries), JSON.stringify(backSeries))

    await clickTab(page, '预警处置')
    const alarmSeries = await seriesCounts(page)
    check('预警处置无残留图表', alarmSeries.length === 0, JSON.stringify(alarmSeries))
    await page.screenshot({ path: join(outDir, 'screen-alarm.png') })

    await clickTab(page, '领导驾驶舱')
    const cockpitSeries = await seriesCounts(page)
    check('领导驾驶舱图表 series 有效（2 图且都有 series）', cockpitSeries.length === 2 && cockpitSeries.every((n) => n >= 1), JSON.stringify(cockpitSeries))
    await page.screenshot({ path: join(outDir, 'screen-cockpit.png') })
    /* ---------- buildTrend 纯函数：真数据 / 回落演示 两条分支 ---------- */
    const trendCases = await page.evaluate(() => {
      const fn = globalThis.__buildTrend
      if (typeof fn !== 'function') return null
      const demo = { labels: ['d1', 'd2'], temp: [[1, 2]], humidity: [50] }
      const make = (wh, n, metric, base) =>
        Array.from({ length: n }, (_, i) => ({
          id: wh + '-' + metric + '-' + i,
          warehouse: wh,
          metric,
          value: base + i,
          unit: 'u',
          collectedAt: '2026-01-0' + (i + 1) + 'T08:00:00Z',
        }))
      const one = fn(make('T1', 1, 'temp', 10), demo)
      const none = fn([], demo)
      const real = fn([...make('T1', 3, 'temp', 20), ...make('T1', 3, 'humidity', 60), make('T2', 1, 'temp', 30)[0]].filter(Boolean), demo)
      return {
        oneReal: one.real,
        noneReal: none.real,
        noneTemp: none.temp.map((s) => s.length),
        real: real.real,
        names: real.names,
        tempLens: real.temp.map((s) => s.length),
        labels: real.labels,
        humLen: real.humidity.length,
      }
    })
    if (!trendCases) check('buildTrend 测试接缝可用', false, 'globalThis.__buildTrend 缺失')
    else {
      check(
        'buildTrend：单点/空数据 → 回落演示序列',
        trendCases.oneReal === false && trendCases.noneReal === false && JSON.stringify(trendCases.noneTemp) === JSON.stringify([2]),
        JSON.stringify(trendCases.noneTemp),
      )
      check(
        'buildTrend：同仓房 ≥2 点 → 走真数据',
        trendCases.real === true &&
          JSON.stringify(trendCases.names) === JSON.stringify(['T1']) &&
          JSON.stringify(trendCases.tempLens) === JSON.stringify([3]) &&
          trendCases.humLen === 3,
        JSON.stringify({ names: trendCases.names, tempLens: trendCases.tempLens, labels: trendCases.labels, humLen: trendCases.humLen }),
      )
    }


    /* ---------- 表样「字段映射」表格 ↔ JSON 双向同步 ---------- */
    await page.goto(baseUrl + '/report', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(3600)
    await dismissDialog(page)
    await clickTab(page, '表样模板')
    await page.click('button:has-text("新增表样")', { timeout: 15000 })
    await page.waitForTimeout(1500)
    const dlgText = await page.evaluate(() => (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '))
    check('表样表单含字段映射区', dlgText.includes('字段映射') && dlgText.includes('映射 JSON（高级）'))

    await page.click('[role="dialog"] button:has-text("添加映射")', { timeout: 15000 })
    await page.waitForTimeout(400)
    await page.click('[role="dialog"] button:has-text("添加映射")', { timeout: 15000 })
    await page.waitForTimeout(400)
    const keyInputs = page.locator('[role="dialog"] input[list="tpl-map-keys"]')
    const colInputs = page.locator('[role="dialog"] input[list="tpl-map-cols"]')
    await keyInputs.nth(0).fill('warehouse')
    await colInputs.nth(0).fill('id')
    await keyInputs.nth(1).fill('grain_temp')
    await colInputs.nth(1).fill('row_no')
    await page.waitForTimeout(700)
    const syncedJson = await page.locator('[role="dialog"] textarea').inputValue()
    check('表格 → JSON 同步', syncedJson.includes('"warehouse": "id"') && syncedJson.includes('"grain_temp": "row_no"'), syncedJson.replace(/\s+/g, ' '))
    await page.screenshot({ path: join(outDir, 'report-template-mapping-table.png') })

    const ta = page.locator('[role="dialog"] textarea')
    await ta.fill('{"_source":"stock","a":"id","b":"row_no","nested":{"x":1},"n":7}')
    await page.waitForTimeout(700)
    const rowsAfter = await keyInputs.evaluateAll((els) => els.map((e) => e.value))
    const textAfter = await page.evaluate(() => (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '))
    check('JSON → 表格同步（仅标量行）', JSON.stringify(rowsAfter) === JSON.stringify(['a', 'b', 'n']), JSON.stringify(rowsAfter))
    check('非标量映射保留并提示', textAfter.includes('非标量'))

    await ta.fill('{ bad json')
    await page.waitForTimeout(600)
    const badRows = await keyInputs.evaluateAll((els) => els.map((e) => e.value))
    const badText = await page.evaluate(() => (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '))
    check('非法 JSON 标红且不丢表格行', badText.includes('JSON 非法') && JSON.stringify(badRows) === JSON.stringify(['a', 'b', 'n']), JSON.stringify(badRows))
    await page.screenshot({ path: join(outDir, 'report-template-mapping-json-sync.png') })

    await page.keyboard.press('Escape')
    await page.waitForTimeout(400)

    /* ---------- 官方表样（内置只读）：弹窗列出 25 张官方表样 + 字段口径列 ---------- */
    await page.click('button:has-text("官方表样")', { timeout: 15000 })
    await page.waitForTimeout(1200)
    const offText = await page.evaluate(() => (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '))
    const OFFICIAL_NUMBERS = ['1101', '1102', '1103', '1104', '1105', '1106', '1107', '1201', '1202', '1203', '1204', '1205', '1206', '1207', '1208', '1209', '1301', '1302', '1303', '1304', '1305', '1401', '1402', '1403', '1501']
    const offCodes = OFFICIAL_NUMBERS.filter((c) => offText.includes(c))
    check('官方表样弹窗列出 25 张官方表样', offCodes.length === 25, offCodes.join('/'))
    check('官方表样弹窗含逐字段口径列', /字段标识/.test(offText) && /取数口径/.test(offText))
    const hasOfficialExport = await page.evaluate(() => {
      const d = document.querySelector('[role="dialog"]')
      return !!d && Array.from(d.querySelectorAll('button')).some((b) => (b.textContent || '').includes('导出 CSV'))
    })
    check('官方表样弹窗提供「导出 CSV」按钮', hasOfficialExport)
    await page.screenshot({ path: join(outDir, 'report-official-templates.png') })
    await page.keyboard.press('Escape')
    await page.waitForTimeout(400)

    /* ---------- 监管上报：令牌签名（access_token）展示 ---------- */
    await page.goto(baseUrl + '/regreport', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1200)
    await dismissDialog(page)
    // 上传通道 / 令牌签名由 mock 异步返回（axios 适配器带随机延迟），先等数据真正渲染（占位为「-」），再断言。
    await page
      .waitForFunction(
        () => {
          const b = document.body.textContent || ''
          return b.includes('令牌签名') && b.includes('上报通道') && b.includes('plain')
        },
        { timeout: 20000 },
      )
      .catch(() => {})
    const upText = await page.evaluate(() => (document.body.textContent || '').replace(/\s+/g, ' '))
    check('监管上报页展示令牌签名与上传通道', upText.includes('令牌签名') && upText.includes('上报通道') && upText.includes('plain'), 'ok')

    /* ---------- 监管上报：上报报文预检（POST /regreports/interfaces/:number/validate，只读） ---------- */
    await page.click('button:has-text("上报接口目录")', { timeout: 15000 })
    await page.waitForTimeout(1100)
    await page.locator('[role="dialog"]').getByText('1207', { exact: true }).first().click({ timeout: 15000 })
    await page.waitForTimeout(900)
    const sectText = await page.evaluate(() =>
      (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '),
    )
    check('上报接口目录弹窗选中接口后出现「上报预检」区块', sectText.includes('上报预检') && sectText.includes('校验'))

    const vTa = page.locator('[role="dialog"] textarea')
    await vTa.fill('{ bad json')
    await page.waitForTimeout(400)
    const badJsonText = await page.evaluate(() =>
      (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '),
    )
    check('预检：非法 JSON 内联标红提示且不抛异常', badJsonText.includes('JSON 解析失败'))

    await vTa.fill('[{"hwdm":"HW001","not_official":1}]')
    await page.waitForTimeout(400)
    await page.click('[role="dialog"] button:has-text("校验")', { timeout: 15000 })
    // mock 走 axios 适配器带随机延迟：等结果区渲染出来再断言
    await page
      .waitForFunction(
        () => /不合规记录|全部合规/.test((document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '') || ''),
        { timeout: 20000 },
      )
      .catch(() => {})
    const issueText = await page.evaluate(() =>
      (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '),
    )
    check(
      '预检：缺主键/必填与未知字段判为不合规',
      issueText.includes('不合规记录') && issueText.includes('lspzdm') && issueText.includes('not_official'),
      issueText.slice(0, 200),
    )

    await vTa.fill(
      '[{"hwdm":"HW001","lspzdm":"1110000","rcsj":"2024-09-01 08:30:00","lsxzdm":"1","shnd":"2024","gb":"156","cd":"110000","lqgsdwdm":"91330000MA00000X00","glfs":"01","scdd":"1","clfs":"1","hwzt":"3","czbz":"i","zhgxsj":"2024-09-01 09:00:00"}]',
    )
    await page.waitForTimeout(400)
    await page.click('[role="dialog"] button:has-text("校验")', { timeout: 15000 })
    await page
      .waitForFunction(
        () => /全部合规/.test((document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '') || ''),
        { timeout: 20000 },
      )
      .catch(() => {})
    const okText = await page.evaluate(() =>
      (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '),
    )
    check('预检：合规报文判定「全部合规」', okText.includes('全部合规'), okText.slice(0, 120))
    await page.waitForTimeout(600)
    const rulesText = await page.evaluate(() =>
      (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '),
    )
    check(
      '预检：提供「问题码说明」（含全部问题码）',
      rulesText.includes('问题码说明') && /missing_required/.test(rulesText) && /no_field_table/.test(rulesText),
      rulesText.slice(-200),
    )
    await page.screenshot({ path: join(outDir, 'regreport-validate.png') })
    await page.keyboard.press('Escape')
    await page.waitForTimeout(400)

    /* ---------- 视频联网：历史回放（GB/T 28181 RecordInfo 信令，只做信令、不落库） ---------- */
    await page.goto(baseUrl + '/videolink', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1500)
    await dismissDialog(page)
    await page
      .waitForFunction(() => document.querySelectorAll('button[aria-label="历史回放"]').length > 0, { timeout: 20000 })
      .catch(() => {})
    const recBtn = page.locator('button[aria-label="历史回放"]')
    const recCount = await recBtn.count()
    check('视频联网页出现「历史回放」入口', recCount > 0, 'count=' + recCount)
    if (recCount > 0) {
      await recBtn.first().click({ timeout: 15000 })
      await page.waitForTimeout(1400)
      const recText = await page.evaluate(() =>
        (document.querySelector('[role="dialog"]') ? document.querySelector('[role="dialog"]').textContent : '').replace(/\s+/g, ' '),
      )
      check('历史回放弹窗展示回放记录与 24h 时间窗提示', /回放记录/.test(recText) && /最近 24 小时/.test(recText) && /共 3 条/.test(recText), recText.slice(0, 140))
      await page.keyboard.press('Escape')
      await page.waitForTimeout(400)
    }

    /* ---------- 告警处置闭环：open -> acked -> resolved（后端 rule.go 状态机） ---------- */
    await page.goto(baseUrl + '/alarm', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(2600)
    await dismissDialog(page)
    const ackBtns = () => page.locator('button[aria-label="接单"]')
    const resolveBtns = () => page.locator('button[aria-label="处置完成"]')
    // 首屏列表晚于固定等待时计数会偏小（竞态）：先等 mock 数据渲染出接单/处置入口再计数
    await page
      .waitForFunction(
        () => document.querySelectorAll('button[aria-label="接单"]').length > 0 && document.querySelectorAll('button[aria-label="处置完成"]').length > 0,
        { timeout: 20000 },
      )
      .catch(() => {})
    const openBefore = await ackBtns().count()
    const ackedBefore = await resolveBtns().count()
    check('处置闭环：列表出现「未处置」行（接单入口）', openBefore > 0 && ackedBefore > 0, 'open=' + openBefore + ', acked=' + ackedBefore)

    await ackBtns().first().click({ timeout: 15000 })
    await page.waitForTimeout(1900)
    const openAfterAck = await ackBtns().count()
    const ackedAfterAck = await resolveBtns().count()
    check(
      '处置闭环：接单后未处置 -1、已接单 +1',
      openAfterAck === openBefore - 1 && ackedAfterAck === ackedBefore + 1,
      'open ' + openBefore + '→' + openAfterAck + ', acked ' + ackedBefore + '→' + ackedAfterAck,
    )
    await page.screenshot({ path: join(outDir, 'alarm-acked.png') })

    await resolveBtns().first().click({ timeout: 15000 })
    await page.waitForTimeout(800)
    const confirmBtns = page.locator('[role="alertdialog"] button')
    await confirmBtns.nth((await confirmBtns.count()) - 1).click()
    await page.waitForTimeout(1900)
    const ackedAfterResolve = await resolveBtns().count()
    check('处置闭环：处置完成后该行不再有推进入口（已归档不可回退）', ackedAfterResolve === ackedAfterAck - 1, 'acked ' + ackedAfterAck + '→' + ackedAfterResolve)
    await page.screenshot({ path: join(outDir, 'alarm-resolved.png') })

    const loopText = await page.evaluate(() => (document.body.innerText || '').replace(/\s+/g, ' '))
    check('处置闭环：列表存在「已处置」归档态', loopText.includes('已处置'), loopText.slice(0, 0) || 'ok')

    /* ---------- 药剂流转 + 双人复核（关键环节，复刻后端 pesticide/flow.go 与 edoc.Review） ---------- */
    await page.goto(baseUrl + '/pesticide', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(2600)
    await dismissDialog(page)
    const bodyText = () => page.evaluate(() => (document.body.innerText || '').replace(/\s+/g, ' '))
    const radioRow = page.locator('tr', { hasText: '2026PH3-0117' })
    // 冷启动/首次编译页面时列表渲染可能晚于固定等待：等目标行出现再断言，避免竞态误判
    await page.waitForSelector('tr:has-text("2026PH3-0117")', { timeout: 20000 }).catch(() => {})
    check('药剂：列表存在「在库」药剂且有流转入口', (await radioRow.count()) > 0 && (await radioRow.locator('button[aria-label="流转"]').count()) > 0, 'rows=' + (await radioRow.count()))

    const pickSelect = async (index, label) => {
      const triggers = page.locator('[role="dialog"] button[role="combobox"]')
      await triggers.nth(index).click({ timeout: 15000 })
      await page.waitForTimeout(400)
      const opt = page.locator('[role="option"]').filter({ hasText: new RegExp('^' + label + '$') }).first()
      await opt.click({ timeout: 15000 })
      await page.waitForTimeout(300)
    }

    await radioRow.locator('button[aria-label="流转"]').click({ timeout: 15000 })
    await page.waitForTimeout(1200)
    await page.fill('[role="dialog"] input[placeholder*="复核人登录账号"]', 'admin')
    await pickSelect(1, '通过')
    await page.click('[role="dialog"] button[type="submit"]', { timeout: 15000 })
    await page.waitForTimeout(1900)
    const rejectText = await bodyText()
    check('双人复核：复核人与提交人同一账号被拒（提示后端原因）', rejectText.includes('双人复核未通过'), rejectText.slice(0, 0) || 'checked')

    await page.fill('[role="dialog"] input[placeholder*="复核人登录账号"]', 'liqiang')
    await page.waitForTimeout(300)
    await page.click('[role="dialog"] button[type="submit"]', { timeout: 15000 })
    await page.waitForTimeout(2100)
    const issuedRow = page.locator('tr', { hasText: '2026PH3-0117' })
    const issuedText = (await issuedRow.count()) ? await issuedRow.first().innerText() : ''
    check('双人复核：复核人不同且通过后流转成功（在库 → 已领用）', issuedText.includes('已领用'), issuedText.replace(/\s+/g, ' ').slice(0, 60))
    await page.screenshot({ path: join(outDir, 'pesticide-flow.png') })

    await issuedRow.first().locator('button[aria-label="台账"]').click({ timeout: 15000 })
    await page.waitForTimeout(1800)
    // 弹窗可能有多个（刚关闭的流转弹窗仍在动画中）：轮询任一弹窗出现复核人后再取全部弹窗文本
    await page
      .waitForFunction(
        () => Array.from(document.querySelectorAll('[role="dialog"]')).some((d) => (d.textContent || '').includes('liqiang')),
        { timeout: 15000 },
      )
      .catch(() => {})
    const ledgerText = await page.evaluate(() =>
      Array.from(document.querySelectorAll('[role="dialog"]')).map((d) => d.textContent || '').join(' ').replace(/\s+/g, ' '),
    )
    check('流转台账：新增「领用」记录且带复核人', ledgerText.includes('领用') && ledgerText.includes('liqiang'), ledgerText.slice(0, 120))
    await page.keyboard.press('Escape')
    await page.waitForTimeout(500)

    /* ---------- 全站页面冒烟：逐页导航，断言非 404、非空白、无 JS 错误 ---------- */
    await page.goto(baseUrl + '/__no_such_route__', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1500)
    const notFoundText = await page.evaluate(() => (document.body.innerText || '').replace(/\s+/g, ' ').trim())
    await page.goto(baseUrl + '/alarm', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1600)
    const goodText = await page.evaluate(() => (document.body.innerText || '').replace(/\s+/g, ' ').trim())
    // 404 与正常页共享布局头部，取「最长公共前缀之后的差异片段」作为标记，避免误判。
    let common = 0
    while (common < Math.min(notFoundText.length, goodText.length) && notFoundText[common] === goodText[common]) common++
    const notFoundMark = notFoundText.slice(common).trim().slice(0, 24)
    const pages = routePaths()
    const badPages = []
    // vite dev 每整页重载会重下整套未打包模块，28 页连跑易触发 ERR_INSUFFICIENT_RESOURCES（空白页）；
    // 改为优先走 SPA 内跳转（点侧边栏链接 / pushState + popstate），仅首个页面整页加载。
    const spaGo = async (path) => {
      const via = await page.evaluate((p) => {
        const a = document.querySelector('a[href="/' + p + '"]') || document.querySelector('a[href="#/' + p + '"]')
        if (a) {
          a.click()
          return 'link'
        }
        history.pushState({}, '', '/' + p)
        window.dispatchEvent(new PopStateEvent('popstate'))
        return 'history'
      }, path)
      await page.waitForTimeout(1300)
      const url = await page.evaluate(() => location.pathname)
      if (url !== '/' + path) {
        await page.goto(baseUrl + '/' + path, { waitUntil: 'domcontentloaded' })
        await page.waitForTimeout(1300)
        return 'goto'
      }
      return via
    }
    for (const path of pages) {
      const errsBefore = pageErrors.length
      const via = await spaGo(path)
      const info = await page.evaluate(() => ({
        text: (document.body.innerText || '').replace(/\s+/g, ' ').trim(),
        nodes: document.querySelectorAll('#root *').length,
      }))
      const isNotFound = notFoundMark.length > 6 && info.text.includes(notFoundMark)
      const ok = !isNotFound && info.text.length > 120 && info.nodes > 40 && pageErrors.length === errsBefore
      if (!ok) badPages.push(path + '[via:' + via + ',404:' + isNotFound + ',chars:' + info.text.length + ',nodes:' + info.nodes + ',err:' + (pageErrors.length - errsBefore) + ']')
    }
    check('全站 ' + pages.length + ' 个业务页面均可打开、非 404、无 JS 错误', badPages.length === 0, badPages.join(' | '))
    console.log('· 404 判定标记：' + JSON.stringify(notFoundMark))

    check('无未捕获的页面 JS 错误', pageErrors.length === 0, pageErrors.slice(0, 2).join(' | '))
  } finally {
    if (!keepOpen) {
      // browser.close() 在 Windows 上偶发挂住（残留渲染进程）：加超时兜底，保证脚本必然退出
      await Promise.race([server.close().catch(() => {}), new Promise((r) => setTimeout(r, 8000))])
      // chromium 子进程仍存活会继承 stdout 句柄并让父 shell 一直等 EOF：按进程树强制结束
      try {
        if (browserPid) {
          if (process.platform === 'win32') spawnSync('taskkill', ['/pid', String(browserPid), '/T', '/F'], { stdio: 'ignore' })
          else process.kill(browserPid, 'SIGKILL')
        }
      } catch {
        /* ignore */
      }
      stopDevServer()
    }
  }
  clearTimeout(watchdog)

  const failed = results.filter((r) => !r.ok)
  console.log('')
  console.log((failed.length ? '✗ ' + failed.length + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过') + '；截图目录 ' + outDir)
  process.exit(failed.length ? 1 : 0)
}

main().catch((e) => {
  console.error('冒烟脚本异常：' + (e && e.message ? e.message : String(e)))
  stopDevServer()
  process.exit(2)
})

