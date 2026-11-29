#!/usr/bin/env node
// 用户区：一键串跑聚焦 e2e。只起一个 vite dev server，先做一次浏览器预热（消除冷启动超时），
// 再按顺序以 --base-url 复用跑各 e2e/*.mjs（失败自动重试），最后汇总 PASS/FAIL。
//   node e2e/run-all.mjs                        # 跑全部聚焦脚本（默认排除 smoke / miniapp-smoke 两个重型脚本）
//   node e2e/run-all.mjs --include-heavy        # 连 smoke / miniapp-smoke 一起跑
//   node e2e/run-all.mjs --only control,energy  # 只跑指定脚本（可带或不带 .mjs 后缀）
//   node e2e/run-all.mjs --list                 # 只打印将被执行的脚本
//   node e2e/run-all.mjs --port 5240            # 指定共享 dev server 起始端口（默认 5229，被占自动向后换号）
//   node e2e/run-all.mjs --retries 2            # 单个脚本失败重试次数（默认 1）
import { spawn, spawnSync } from 'node:child_process'
import { existsSync, readdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const NL = String.fromCharCode(10)
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const e2eDir = join(root, 'e2e')
const webDir = join(root, 'web')
const require = createRequire(join(webDir, 'package.json'))
const SELF = 'run-all.mjs'
// 需自起静态服务、不能复用 --base-url 的脚本（跑时自行起服务）
const noBaseUrl = new Set(['miniapp-smoke.mjs'])
const heavy = ['smoke.mjs', 'miniapp-smoke.mjs']

const args = process.argv.slice(2)
const argOf = (n, d) => { const i = args.indexOf('--' + n); return i >= 0 && args[i + 1] ? args[i + 1] : d }
const hasFlag = (n) => args.includes('--' + n)
const startPort = Number(argOf('port', '5229'))
const retries = Math.max(0, Number(argOf('retries', '1')))
const perScriptMs = Number(argOf('script-timeout', '420000'))
let baseUrl = ''

let names = readdirSync(e2eDir).filter((f) => f.endsWith('.mjs') && f !== SELF).sort()
if (!hasFlag('include-heavy')) names = names.filter((f) => !heavy.includes(f))
const only = argOf('only', '')
if (only) {
  const want = new Set(only.split(',').map((s) => s.trim().replace(/\.mjs$/, '')).filter(Boolean))
  names = names.filter((f) => want.has(f.replace(/\.mjs$/, '')))
}
if (names.length === 0) { console.error('没有匹配的脚本'); process.exit(2) }
if (hasFlag('list')) { console.log('将执行 ' + names.length + ' 个脚本：'); for (const n of names) console.log('  e2e/' + n); process.exit(0) }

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

function stop(child) {
  if (!child) return
  try {
    if (process.platform === 'win32') spawnSync('taskkill', ['/pid', String(child.pid), '/T', '/F'], { stdio: 'ignore' })
    else child.kill('SIGKILL')
  } catch { try { child.kill() } catch { /* ignore */ } }
}

let dev = null
async function waitForServer(url, timeoutMs) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try { const res = await fetch(url, { signal: AbortSignal.timeout(3000) }); if (res.status < 500) return true } catch { /* not up yet */ }
    await new Promise((r) => setTimeout(r, 700))
  }
  return false
}

// 浏览器预热：走一遍「登录 → /dashboard」，让 vite 完成依赖预打包与首屏模块编译，
// 否则串跑的第一个脚本极易在冷启动期撞上 60s 导航超时（机器越忙越明显）。
async function warmUp() {
  const exe = findChromium()
  if (!exe) { console.log('· 未找到 Chromium，跳过预热'); return }
  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  page.setDefaultNavigationTimeout(150000)
  try {
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 120000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 120000 })
    console.log('· 预热完成（首屏已编译）')
  } catch (e) { console.log('· 预热未完成（忽略）：' + (e && e.message ? e.message : String(e))) }
  await browser.close().catch(() => {})
}

// 跑单个脚本：复用 --base-url，实时转发其输出，解析末尾「N 项全部通过 / x / y 项失败」。
function runScript(name) {
  return new Promise((done) => {
    const file = join(e2eDir, name)
    const argv = [file]
    if (!noBaseUrl.has(name)) argv.push('--base-url', baseUrl)
    const child = spawn(process.execPath, argv, { cwd: root, stdio: ['ignore', 'pipe', 'pipe'] })
    let buf = ''
    let killed = false
    const timer = setTimeout(() => { killed = true; stop(child) }, perScriptMs)
    const onChunk = (d) => {
      const s = d.toString()
      buf += s
      for (const line of s.split(NL)) if (line.trim()) process.stdout.write('  [' + name + '] ' + line + NL)
    }
    child.stdout.on('data', onChunk)
    child.stderr.on('data', onChunk)
    child.on('close', (code) => {
      clearTimeout(timer)
      let total = 0, passed = 0
      const mAll = buf.match(/(\d+) 项全部通过/)
      const mFail = buf.match(/(\d+) \/ (\d+) 项失败/)
      if (mAll) { total = Number(mAll[1]); passed = total }
      else if (mFail) { total = Number(mFail[2]); passed = total - Number(mFail[1]) }
      const fails = buf.split(NL).filter((l) => l.startsWith('FAIL')).length
      const ok = code === 0 && !killed && mAll !== null && fails === 0
      const summary = killed ? '超时(' + Math.round(perScriptMs / 1000) + 's)' : (total ? passed + '/' + total : '无汇总 code=' + code)
      done({ name, ok, total, passed, fails, summary, code, tail: buf.split(NL).filter((l) => l.trim()).slice(-12).join(NL) })
    })
  })
}

async function runWithRetry(name) {
  let r = null
  for (let i = 0; i <= retries; i++) {
    if (i > 0) process.stdout.write('  ↻ 重试 ' + name + '（第 ' + (i + 1) + ' 次）' + NL)
    r = await runScript(name)
    if (r.ok) { r.attempts = i + 1; return r }
  }
  r.attempts = retries + 1
  return r
}

const start = Date.now()
const results = []
try {
  const vite = join(webDir, 'node_modules', 'vite', 'bin', 'vite.js')
  if (!existsSync(vite)) throw new Error('未找到 web/node_modules/vite（先在 web 下执行 npm install）')
  let up = false
  for (let i = 0; i < 6 && !up; i++) {
    const p = startPort + i
    const url = 'http://localhost:' + p
    console.log('· 启动共享 dev server：vite --port ' + p)
    dev = spawn(process.execPath, [vite, '--port', String(p), '--strictPort'], { cwd: webDir, stdio: 'ignore' })
    up = await waitForServer(url, 180000)
    if (up) baseUrl = url
    else { console.log('· 端口 ' + p + ' 未在 180s 内就绪，换下一个'); stop(dev); dev = null }
  }
  if (!up) throw new Error('无法在 ' + startPort + '..' + (startPort + 5) + ' 起共享 dev server')
  await warmUp()
  console.log('· 复用地址 ' + baseUrl + '，共 ' + names.length + ' 个脚本' + NL)
  for (const name of names) {
    process.stdout.write('▶ ' + name + NL)
    const r = await runWithRetry(name)
    results.push(r)
    process.stdout.write('  ' + (r.ok ? '✓' : '✗') + ' ' + name + '  ' + r.summary + NL + NL)
  }
} catch (e) {
  console.error('异常：' + (e && e.message ? e.message : String(e)))
  stop(dev)
  process.exit(2)
} finally {
  stop(dev)
}

console.log('··· 汇总 ···')
let failed = 0
for (const r of results) { if (!r.ok) failed++; console.log((r.ok ? 'PASS  ' : 'FAIL  ') + r.name.padEnd(20) + r.summary) }
for (const r of results) if (!r.ok) { console.log(NL + '--- ' + r.name + ' 末尾输出 ---' + NL + r.tail) }
const secs = Math.round((Date.now() - start) / 1000)
if (failed) { console.log('✗ ' + failed + ' / ' + results.length + ' 个脚本失败（耗时 ' + secs + 's）'); process.exit(1) }
console.log('✓ ' + results.length + ' / ' + results.length + ' 个脚本全部通过（耗时 ' + secs + 's）')
process.exit(0)
