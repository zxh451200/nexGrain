#!/usr/bin/env node
// 小程序 H5 冒烟（用户区，非框架区）：把「第二个消费端 miniapp/ 的 H5 构建产物」当作真实 SPA 跑一遍
// —— 登录（mock）→ 概览 → 四个 tabBar 页（粮情 / 报警 / 我的）→ 报警详情路由可达，断言各页 mock 数据渲染且无 JS 错误。
// 覆盖单测 / selfcheck 之外的「运行期可跑」缺口：静态门禁绿不代表页面能在浏览器里站起来。
//
//   node e2e/miniapp-smoke.mjs              # 自起静态服务器（默认 5299）跑 miniapp/dist/build/h5
//   node e2e/miniapp-smoke.mjs --build      # 先执行 uni build 重建 H5 产物再跑
//   node e2e/miniapp-smoke.mjs --base-url http://localhost:5173   # 复用已在跑的服务
//   node e2e/miniapp-smoke.mjs --out e2e/out-miniapp --keep-open

import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, readdirSync, statSync } from 'node:fs'
import http from 'node:http'
import { createRequire } from 'node:module'
import { dirname, extname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const miniappDir = join(root, 'miniapp')
const distDir = join(miniappDir, 'dist', 'build', 'h5')
const require = createRequire(join(root, 'web', 'package.json'))

const args = process.argv.slice(2)
const argOf = (name, def) => {
  const i = args.indexOf('--' + name)
  return i >= 0 && args[i + 1] ? args[i + 1] : def
}
const port = Number(argOf('port', '5299'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out-miniapp'))
const keepOpen = args.includes('--keep-open')
const doBuild = args.includes('--build')

const results = []
const check = (name, ok, detail = '') => {
  results.push({ name, ok })
  console.log((ok ? 'PASS  ' : 'FAIL  ') + name + (detail ? '  — ' + detail : ''))
}

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript',
  '.css': 'text/css',
  '.json': 'application/json',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.jpeg': 'image/jpeg',
  '.svg': 'image/svg+xml',
  '.ico': 'image/x-icon',
  '.woff2': 'font/woff2',
  '.woff': 'font/woff',
  '.ttf': 'font/ttf',
  '.map': 'application/json',
}

/** 纯 Node 静态服务器：SPA 回退到 index.html（uni-app H5 走 hash 路由，非资源路径一律给 index）。 */
function startStaticServer() {
  return new Promise((res) => {
    const srv = http.createServer((req, resp) => {
      let p = decodeURIComponent((req.url || '/').split('?')[0])
      if (p === '/') p = '/index.html'
      let file = join(distDir, p)
      if (!existsSync(file) || statSync(file).isDirectory()) {
        const alt = join(distDir, p, 'index.html')
        file = existsSync(alt) ? alt : join(distDir, 'index.html')
      }
      try {
        const buf = readFileSync(file)
        resp.writeHead(200, { 'Content-Type': MIME[extname(file)] || 'application/octet-stream' })
        resp.end(buf)
      } catch {
        resp.writeHead(404)
        resp.end('404')
      }
    })
    srv.listen(port, () => res(srv))
  })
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

async function buildH5() {
  const cli = join(miniappDir, 'node_modules', '@dcloudio', 'vite-plugin-uni', 'bin', 'uni.js')
  console.log('· 重建 H5 产物：node ' + cli + ' build')
  const r = spawnSync(process.execPath, [cli, 'build'], { cwd: miniappDir, stdio: 'inherit' })
  if (r.status !== 0) throw new Error('uni build 失败，退出码 ' + r.status)
}

const bodyText = (page) => page.evaluate(() => document.body.innerText || '')

/** 点底部 tabBar 项（按文本匹配）；返回是否命中。 */
async function clickTab(page, label) {
  const ok = await page.evaluate((l) => {
    const items = Array.from(document.querySelectorAll('uni-tabbar .uni-tabbar__item'))
    const it = items.find((e) => (e.textContent || '').includes(l))
    if (!it) return false
    it.click()
    return true
  }, label)
  await page.waitForTimeout(2200)
  return ok
}

/** 点击文本完全等于 label 的最内层元素（列表卡片 / 按钮）。 */
async function clickText(page, label) {
  const ok = await page.evaluate((l) => {
    const els = Array.from(document.querySelectorAll('*')).filter((e) => (e.textContent || '').trim() === l)
    const t = els.find((e) => e.children.length === 0) || els[0]
    if (!t) return false
    t.click()
    return true
  }, label)
  await page.waitForTimeout(2500)
  return ok
}

async function main() {
  const watchdog = setTimeout(() => {
    console.error('小程序冒烟超时（>8min），强制退出')
    process.exit(2)
  }, 8 * 60 * 1000)

  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium：请先执行 npx playwright install chromium，或用 PLAYWRIGHT_EXECUTABLE 指定浏览器路径')
  const { chromium } = require('playwright-core')

  if (doBuild) await buildH5()
  if (!existsSync(join(distDir, 'index.html'))) {
    throw new Error('缺少 H5 产物 ' + distDir + '/index.html：先执行 `npm run build:h5`（或给脚本加 --build）')
  }

  let srv = null
  if (!explicit) {
    srv = await startStaticServer()
    console.log('· 静态服务器已起：' + baseUrl + '（' + distDir + '）')
  }
  mkdirSync(outDir, { recursive: true })

  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 390, height: 844 } })
  page.setDefaultNavigationTimeout(60000)
  const pageErrors = []
  page.on('pageerror', (e) => pageErrors.push(String(e)))

  try {
    /* ---------- 登录：hash 路由落到登录页，点「登录」用 mock 账号（默认 keeper/123456）进入概览 ---------- */
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.waitForTimeout(4000)
    const loginText = await bodyText(page)
    check('登录页渲染（品牌 + 表单）', /nexGrain 粮情检测/.test(loginText) && /登录/.test(loginText), page.url())
    await page.screenshot({ path: join(outDir, '01-login.png') })

    const submitted = await page.evaluate(() => {
      const b = Array.from(document.querySelectorAll('.btn')).find((e) => (e.textContent || '').trim() === '登录')
      if (!b) return false
      b.click()
      return true
    })
    if (!submitted) check('登录按钮存在', false, '未找到 .btn 登录按钮')
    await page.waitForFunction(() => !location.hash.includes('/pages/login/login'), null, { timeout: 20000 }).catch(() => {})
    await page.waitForTimeout(2500)
    let t = await bodyText(page)
    check('mock 登录后进入概览并渲染当前用户', /你好，张保管/.test(t), page.url())
    check('概览 KPI + 健康评分渲染', /设备在线率/.test(t) && /粮情健康评分/.test(t) && /在库数量/.test(t))
    await page.screenshot({ path: join(outDir, '02-overview.png') })

    /* ---------- 四个 tabBar 页 ---------- */
    const tabs = await page.evaluate(() => Array.from(document.querySelectorAll('uni-tabbar .uni-tabbar__item')).map((e) => (e.textContent || '').trim()))
    check('tabBar 四项齐全（概览 / 粮情 / 报警 / 我的）', ['概览', '粮情', '报警', '我的'].every((s) => tabs.some((x) => x.includes(s))), tabs.join('/'))

    await clickTab(page, '粮情')
    t = await bodyText(page)
    check('粮情页渲染仓房卡片 + 趋势入口', /搜索仓房/.test(t) && /查看趋势/.test(t) && /东库区1号仓/.test(t), page.url())
    await page.screenshot({ path: join(outDir, '03-grain.png') })

    await clickTab(page, '报警')
    t = await bodyText(page)
    check('报警页渲染级别/状态筛选与告警条目', /报警中心/.test(t) && /待处置/.test(t) && /实测/.test(t), page.url())
    await page.screenshot({ path: join(outDir, '04-alarm.png') })

    /* ---------- 报警详情路由可达（点击首条告警卡片） ---------- */
    await clickText(page, '粮温高温')
    const detailOk = /pages\/alarm\/detail/.test(page.url())
    check('点击告警进入详情路由', detailOk, page.url())
    if (detailOk) {
      const dt = await bodyText(page)
      check('报警详情渲染处置入口', /处置|接单|归档|意见/.test(dt), dt.slice(0, 60).replace(/\n/g, ' '))
      await page.screenshot({ path: join(outDir, '05-alarm-detail.png') })
      await page.goto(baseUrl + '/#/pages/alarm/alarm', { waitUntil: 'domcontentloaded' })
      await page.waitForTimeout(2000)
    }

    await clickTab(page, '我的')
    t = await bodyText(page)
    check('我的页渲染当前用户 + 关于 + 退出', /张保管/.test(t) && /退出登录/.test(t) && /v0\.1\.0/.test(t), page.url())
    await page.screenshot({ path: join(outDir, '06-mine.png') })

    check('运行期无未捕获的页面 JS 错误', pageErrors.length === 0, pageErrors.join(' | ').slice(0, 120))
  } finally {
    clearTimeout(watchdog)
    if (!keepOpen) {
      await browser.close().catch(() => {})
      await server.close().catch(() => {})
    }
    if (srv) srv.close()
  }

  const failed = results.filter((r) => !r.ok).length
  // 汇总行沿用聚焦脚本统一口径（run-all 解析「N 项全部通过 / X / Y 项失败」），并附截图目录。
  console.log('\n' + (failed
    ? '✗ ' + failed + ' / ' + results.length + ' 项失败'
    : '✓ ' + results.length + ' 项全部通过') + '；截图目录 ' + outDir)
  process.exit(failed ? 1 : 0)
}

main().catch((e) => {
  console.error('小程序冒烟异常：', e)
  process.exit(2)
})