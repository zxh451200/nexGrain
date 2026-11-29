#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：业务工作台首页 —— web/src/pages/workbench（路由 /workbench，无 perm 限制，菜单 dashboard 组 order 12）。
// 全程走 mock（VITE_MOCK 默认开启），不触碰后端：
//   - 标题/描述、问候语（workbench.welcome，含角色名）与角色徽标（workbench.roles）
//   - 概览 6 张 StatCard（在管仓房/设备总数/在线设备/今日告警/在库数量/平均粮温）取自 GET /reports/overview
//   - 待办看板：卡片 = 当前用户有权限的模块（checkPerm），计数取自各模块列表接口 total
//   - 快捷入口：按菜单组呈现，点击可导航到目标页
// 依赖的登录账号：沿用 e2e 的 admin/admin123；auth.mock 里 admin 的 perms 为 ['*']（超管），
//   checkPerm 对所有权限恒真 —— 9 张待办卡片与「粮情概览」区块都会出现（换成 demo/operator 会随权限变少，属正常行为）。
//   node e2e/workbench.mjs                                    # 自起 dev server（默认 5270），跑完自动关
//   node e2e/workbench.mjs --base-url http://localhost:5275   # 复用已在跑的服务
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
const port = Number(argOf('port', '5270'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out-workbench'))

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

// 公告类遮罩可能在每次整页导航后重新挂载：点击前先关窗，被遮罩拦截时重试，最后兜底 force click。
async function robustClick(page, target, opts = {}) {
  for (let i = 0; i < 10; i++) {
    await dismissDialogs(page)
    try { await target.click({ timeout: 4000, ...opts }); return } catch { await page.waitForTimeout(400) }
  }
  await dismissDialogs(page)
  await target.click({ force: true, timeout: 10000 })
}

const bodyText = (page) => page.locator('body').innerText().then((s) => (s || '').replace(/\s+/g, ' ').trim()).catch(() => '')
const h1Text = (page) => page.locator('h1').first().innerText().then((s) => (s || '').replace(/\s+/g, ' ').trim()).catch(() => '')

// 首屏 goto：150s + 失败重试一次（冷启动 vite 首次编译整模块图较慢）。
async function gotoWithRetry(page, url) {
  try {
    await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 150000 })
  } catch {
    await page.goto(url, { waitUntil: 'domcontentloaded', timeout: 150000 })
  }
}

async function waitForPath(page, pathname, timeout = 30000) {
  return page.waitForFunction((p) => location.pathname === p, pathname, { timeout }).then(() => true).catch(() => false)
}

// 概览区 6 张 StatCard 的数值（.num）；看板卡片（标题 + 计数 + 目标 href）；快捷入口（链接 + 分组数）。
const readOverview = (page) => page.evaluate(() => {
  const sec = Array.from(document.querySelectorAll('section')).find((s) => (s.querySelector('h2')?.textContent || '').trim() === '粮情概览')
  if (!sec) return { values: [], text: '' }
  return {
    values: Array.from(sec.querySelectorAll('.num')).map((n) => (n.textContent || '').trim()),
    text: (sec.innerText || '').replace(/\s+/g, ' ').trim(),
  }
})
const readCards = (page) => page.evaluate(() => {
  const sec = Array.from(document.querySelectorAll('section')).find((s) => (s.querySelector('h2')?.textContent || '').trim() === '我的待办')
  if (!sec) return []
  return Array.from(sec.querySelectorAll('a')).map((a) => {
    const ps = Array.from(a.querySelectorAll('p')).map((p) => (p.textContent || '').trim())
    return { title: ps[0] || '', count: ps[1] || '', href: a.getAttribute('href') || '' }
  })
})
const readQuick = (page) => page.evaluate(() => {
  const sec = Array.from(document.querySelectorAll('section')).find((s) => (s.querySelector('h2')?.textContent || '').trim() === '快捷入口')
  if (!sec) return { links: [], groups: 0 }
  const links = Array.from(sec.querySelectorAll('a')).map((a) => ({ text: (a.textContent || '').trim(), path: a.getAttribute('href') || '' }))
  const groups = Array.from(sec.querySelectorAll('div > p')).length
  return { links, groups }
})

// 等数据就绪：三个区块标题都在 + 看板计数已非「—」。
async function waitWorkbenchReady(page) {
  await page.waitForFunction(() => {
    const t = document.body.innerText || ''
    return t.includes('粮情概览') && t.includes('我的待办') && t.includes('快捷入口')
  }, null, { timeout: 40000 }).catch(() => {})
  await page.waitForFunction(() => {
    const sec = Array.from(document.querySelectorAll('section')).find((s) => (s.querySelector('h2')?.textContent || '').trim() === '我的待办')
    if (!sec) return false
    const nums = Array.from(sec.querySelectorAll('a p.num'))
    return nums.length > 0 && nums.every((n) => /^\d+$/.test((n.textContent || '').trim()))
  }, null, { timeout: 40000 }).catch(() => {})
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
  page.setDefaultNavigationTimeout(120000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  let dialogGuard = null
  try {
    /* ---------- 登录（localStorage mock-initialized 跳过向导 → admin/admin123）---------- */
    await gotoWithRetry(page, baseUrl + '/')
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded', timeout: 150000 })
    await page.waitForSelector('input[name="username"]', { timeout: 60000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 60000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await dismissDialogs(page)
    await page.waitForTimeout(1200)
    await dismissDialogs(page)
    // 公告弹窗落地时刻不定：常驻间隔器随出现随关，避免遮罩拦截后续点击
    dialogGuard = setInterval(() => { dismissDialogs(page).catch(() => {}) }, 800)

    /* ---------- 打开 /workbench ---------- */
    await gotoWithRetry(page, baseUrl + '/workbench')
    await waitWorkbenchReady(page)
    await dismissDialogs(page)
    await page.waitForTimeout(1200)
    await dismissDialogs(page)
    await waitWorkbenchReady(page)

    const title = await h1Text(page)
    const body0 = await bodyText(page)
    check('打开 /workbench 渲染标题「业务工作台」与描述（未被权限拒绝）',
      title.includes('业务工作台') && body0.includes('按你的角色与权限聚合'),
      'h1=' + title + ' url=' + page.url())

    /* ---------- 问候语：workbench.welcome 含角色名 + 时段问候 ---------- */
    const greetings = ['夜深了', '早上好', '中午好', '下午好', '晚上好']
    const greeting = greetings.find((g) => body0.includes(g)) || ''
    check('问候语渲染（时段问候 + 角色名「超级管理员」）',
      !!greeting && body0.includes(greeting + '，超级管理员'),
      'greeting=' + greeting)

    /* ---------- 角色徽标：workbench.roles + admin 徽标 ---------- */
    check('角色徽标渲染（「我的角色」+ 徽标 admin）',
      body0.includes('我的角色') && body0.includes('admin'),
      'roles block')

    /* ---------- 概览 6 张 StatCard：标题齐全 ---------- */
    const overview = await readOverview(page)
    const statTitles = ['在管仓房', '设备总数', '在线设备', '今日告警', '在库数量', '平均粮温']
    const missingTitles = statTitles.filter((k) => !overview.text.includes(k))
    check('概览渲染 6 张 StatCard（仓房/设备/在线设备/今日告警/库存总量/平均粮温）',
      missingTitles.length === 0 && overview.values.length === 6,
      'cards=' + overview.values.length + ' missing=[' + missingTitles.join('|') + ']')

    /* ---------- 概览数值来自 GET /reports/overview（report.mock 桩值）---------- */
    const wantValues = ['18', '420', '409', '6', '52400', '22.3']
    const gotValues = overview.values.map((v) => v.replace(/[,\s]/g, ''))
    const sameValues = gotValues.length === wantValues.length && wantValues.every((v, i) => gotValues[i] === v)
    check('概览数值与 /reports/overview mock 一致且无「—」',
      sameValues && overview.values.every((v) => v !== '—' && v !== ''),
      'values=[' + overview.values.join(',') + ']')
    await page.screenshot({ path: join(outDir, 'workbench-overview.png') })

    /* ---------- 待办看板：卡片 = 有权限模块数（admin 权限为 * → 9 张）---------- */
    const cards = await readCards(page)
    const wantCardTitles = ['告警记录', '待执行巡仓', '进行中巡仓', '审批工单', '监管上报', '质检记录', '数量监测', '药剂台账', '仓门异动']
    const cardTitles = cards.map((c) => c.title)
    const sameCards = cardTitles.length === wantCardTitles.length && wantCardTitles.every((t, i) => cardTitles[i] === t)
    check('待办看板卡片数 = 当前账号有权限的模块数（admin 权限为 * → 9 张）',
      sameCards,
      'cards=' + cardTitles.length + ' [' + cardTitles.join('|') + ']')

    /* ---------- 待办卡片计数来自各列表接口 total，均为 ≥1 的整数（非「—」）---------- */
    const numericCounts = cards.length >= 1 && cards.every((c) => /^\d+$/.test(c.count) && Number(c.count) >= 1)
    check('待办卡片计数取自各列表接口 total（均为 ≥1 的整数，无「—」）',
      numericCounts,
      'counts=[' + cards.map((c) => c.count).join(',') + ']')

    /* ---------- 待办卡片 href 指向各模块页（to）---------- */
    const wantHrefs = ['/alarm', '/patrol', '/patrol', '/workflow', '/regreport', '/quality', '/quantity', '/pesticide', '/door']
    const hrefsOk = cards.length === wantHrefs.length && wantHrefs.every((h, i) => cards[i].href === h)
    check('待办卡片 href 指向对应模块页（to）', hrefsOk, 'hrefs=[' + cards.map((c) => c.href).join(',') + ']')
    await page.screenshot({ path: join(outDir, 'workbench-board.png') })

    /* ---------- 快捷入口：按菜单组呈现，≥1 个快捷链接 ---------- */
    const quick = await readQuick(page)
    check('快捷入口（workbench.quick.title）按菜单组呈现且存在 ≥1 个快捷链接',
      quick.links.length >= 1 && quick.groups >= 1,
      'links=' + quick.links.length + ' groups=' + quick.groups)

    /* ---------- 点击某张待办卡片 → 跳到其 to（/alarm）---------- */
    const boardSection = page.locator('section').filter({ hasText: '我的待办' })
    await robustClick(page, boardSection.locator('a[href="/alarm"]').first())
    const atAlarm = await waitForPath(page, '/alarm')
    await page.waitForFunction(() => (document.querySelector('h1')?.textContent || '').includes('告警'), null, { timeout: 30000 }).catch(() => {})
    const alarmH1 = await h1Text(page)
    check('点击待办卡片「告警记录」导航到 /alarm 且目标页标题「告警」',
      atAlarm && alarmH1.includes('告警'),
      'url=' + page.url() + ' h1=' + alarmH1)

    /* ---------- 回到 /workbench，点击某快捷链接 → 导航到对应 path（/patrol）---------- */
    await gotoWithRetry(page, baseUrl + '/workbench')
    await waitWorkbenchReady(page)
    await dismissDialogs(page)
    const quickSection = page.locator('section').filter({ hasText: '快捷入口' })
    await robustClick(page, quickSection.locator('a[href="/patrol"]').first())
    const atPatrol = await waitForPath(page, '/patrol')
    await page.waitForFunction(() => (document.querySelector('h1')?.textContent || '').includes('智能巡仓'), null, { timeout: 30000 }).catch(() => {})
    const patrolH1 = await h1Text(page)
    check('点击快捷入口「智能巡仓」导航到 /patrol 且目标页标题「智能巡仓」',
      atPatrol && patrolH1.includes('智能巡仓'),
      'url=' + page.url() + ' h1=' + patrolH1)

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
