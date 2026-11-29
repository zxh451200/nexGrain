#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：第 39 轮三项新功能 UI —— 设备「标准点表库」弹窗、
// 视频联网「对接参数清单」弹窗、报表「官方表样 ↔ 甲方盖章件比对」区块。
//   node e2e/p39.mjs                                  # 自起 dev server（默认 5210），跑完自动关
//   node e2e/p39.mjs --base-url http://localhost:5173  # 复用已在跑的服务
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
const port = Number(argOf('port', '5210'))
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

const dialogText = async (page) => (await page.locator('[role="dialog"]').first().innerText().catch(() => '')).replace(/\s+/g, ' ')
const bodyText = async (page) => (await page.locator('body').innerText().catch(() => '')).replace(/\s+/g, ' ')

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
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(2500)
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]')
    await page.waitForTimeout(4000)
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())

    /* ---------- 设备「标准点表库」---------- */
    await page.goto(baseUrl + '/device', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1800)
    await dismissDialog(page)
    await page.click('[role="tab"]:text-is("设备点表")', { timeout: 15000 })
    await page.waitForTimeout(700)
    await page.click('button:has-text("标准点表库")', { timeout: 15000 })
    await page.waitForTimeout(1200)
    const lib = await dialogText(page)
    check('设备页「标准点表库」弹窗打开', /标准点表库/.test(lib), lib.slice(0, 60))
    const libGroups = ['粮情测温', '气体检测', '虫害在线监测', '在线水分']
    check('弹窗含 4 组样例点表', libGroups.every((g) => lib.includes(g)), libGroups.filter((g) => !lib.includes(g)).join(',') || 'all')
    check('弹窗含样例测点与下载入口', /TC-01-A-01/.test(lib) && /下载全库 CSV/.test(lib), 'TC/CSV')
    await page.screenshot({ path: join(outDir, 'p39-point-library.png') })

    /* ---------- 视频联网「对接参数清单」---------- */
    await page.goto(baseUrl + '/videolink', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1800)
    await dismissDialog(page)
    await page.click('button:has-text("对接参数清单")', { timeout: 15000 })
    await page.waitForTimeout(1200)
    const vp = await dialogText(page)
    check('视频联网「对接参数清单」弹窗打开', /GB\/T 28181 平台对接参数清单/.test(vp), vp.slice(0, 60))
    const vpGroups = ['平台信息', '注册与鉴权', '媒体传输', '目录与订阅']
    check('弹窗含 4 组参数', vpGroups.every((g) => vp.includes(g)), vpGroups.filter((g) => !vp.includes(g)).join(',') || 'all')
    check('弹窗标注「待甲方确认」徽标', /待甲方确认/.test(vp), 'badge')
    await page.screenshot({ path: join(outDir, 'p39-videolink-params.png') })

    /* ---------- 报表「官方表样 ↔ 甲方盖章件比对」---------- */
    await page.goto(baseUrl + '/report', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(1800)
    await dismissDialog(page)
    await page.click('[role="tab"]:text-is("表样模板")', { timeout: 15000 })
    await page.waitForTimeout(700)
    await page.getByRole('button', { name: '官方表样', exact: true }).first().click({ timeout: 15000 })
    await page.waitForTimeout(1200)
    const off = await dialogText(page)
    check('官方表样弹窗含「比对盖章件」区块', /官方表样/.test(off) && /比对盖章件/.test(off), off.slice(0, 60))
    await page.fill('#official-compare-csv', '接口编号,字段标识,中文名称\n1101,dwdm,单位代码')
    await page.click('button:text-is("比对")', { timeout: 15000 })
    await page.waitForTimeout(1500)
    const cmp = await dialogText(page)
    check('比对返回汇总（参与比对的表样 N 张）', /参与比对的表样/.test(cmp), cmp.slice(0, 90))
    check('比对分组差异命中「一致」', /一致/.test(cmp), 'matched')
    await page.screenshot({ path: join(outDir, 'p39-official-compare.png') })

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