#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：审批中心「会签」与「回退」闭环（运行期 e2e）。
// 覆盖 web/src/pages/workflow（接 /wf-defs*、/wf-insts*、/wf-templates）：
//   登录 -> 我的待办 -> 实例详情 ->
//     ① 会签节点「同意」完结并推进（双人复核（会签）-> 库主任审批）；
//     ② 「加签」（POST /wf-insts/:id/countersign）；
//     ③ 「回退」（POST /wf-insts/:id/rollback）到上一审批节点。
// 断言一律取渲染后的中文文案（不碰 i18n key）。走 mock（VITE_MOCK 默认开启）。
//   node e2e/workflow.mjs                                    # 自起 dev server（默认 5212），跑完自动关
//   node e2e/workflow.mjs --base-url http://localhost:5173   # 复用已在跑的服务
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
const port = Number(argOf('port', '5212'))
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
/** 预热 Vite：先请求入口模块，触发 esbuild 依赖预打包，避免浏览器首次导航超时。 */
async function warmup() {
  for (let i = 0; i < 3; i++) {
    try {
      await fetch(baseUrl + '/', { signal: AbortSignal.timeout(30000) })
      await fetch(baseUrl + '/src/main.tsx', { signal: AbortSignal.timeout(30000) })
    } catch { /* ignore */ }
  }
}

const normalize = (s) => (s || '').replace(/\s+/g, ' ').trim()
const bodyText = async (page) => normalize(await page.locator('body').innerText().catch(() => ''))

/** 读取详情弹窗里某个 h4 小节（当前节点 / 表决记录 / 审批轨迹）的文本。 */
const sectionText = (page, heading) => page.evaluate((h) => {
  const dlg = document.querySelector('[role="dialog"]')
  if (!dlg) return ''
  const h4 = Array.from(dlg.querySelectorAll('h4')).find((e) => (e.textContent || '').trim() === h)
  const sec = h4 && h4.closest('section')
  return sec ? (sec.innerText || '').replace(/\s+/g, ' ').trim() : ''
}, heading)

/** 读取详情弹窗「审批轨迹」里的逐条记录文本。 */
const timelineItems = (page) => page.evaluate(() => {
  const dlg = document.querySelector('[role="dialog"]')
  if (!dlg) return []
  const h4 = Array.from(dlg.querySelectorAll('h4')).find((e) => (e.textContent || '').trim() === '审批轨迹')
  const sec = h4 && h4.closest('section')
  if (!sec) return []
  return Array.from(sec.querySelectorAll('li')).map((li) => (li.innerText || '').replace(/\s+/g, ' ').trim())
})

async function waitSection(page, heading, needle, timeout = 15000) {
  await page.waitForFunction(({ h, n }) => {
    const dlg = document.querySelector('[role="dialog"]')
    if (!dlg) return false
    const h4 = Array.from(dlg.querySelectorAll('h4')).find((e) => (e.textContent || '').trim() === h)
    const sec = h4 && h4.closest('section')
    return !!sec && (sec.innerText || '').includes(n)
  }, { h: heading, n: needle }, { timeout })
}

/** 打开「我的待办」里标题匹配的实例详情，并等待「当前节点」小节渲染。 */
async function openInst(page, title) {
  await dismissDialog(page)
  const row = page.locator(`tr:has-text("${title}")`).first()
  await row.waitFor({ timeout: 20000 })
  await row.locator('button[aria-label="预览"]').first().click({ timeout: 15000 })
  await page.waitForSelector('[role="dialog"]', { timeout: 15000 })
  await page.waitForFunction(() => {
    const dlg = document.querySelector('[role="dialog"]')
    return !!dlg && Array.from(dlg.querySelectorAll('h4')).some((e) => (e.textContent || '').trim() === '当前节点')
  }, null, { timeout: 15000 })
}

/** 详情弹窗底部「关闭」并等待弹窗卸载。 */
async function closeInst(page) {
  const dlg = page.locator('[role="dialog"]').first()
  await dlg.getByRole('button', { name: '关闭', exact: true }).first().click({ timeout: 15000 }).catch(() => {})
  await page.waitForSelector('[role="dialog"]', { state: 'detached', timeout: 15000 }).catch(() => {})
}

/** 点击详情里的动作按钮（操作区；同名按钮 DOM 靠前者）。 */
const clickAction = (page, label) => page.locator('[role="dialog"]').first().getByRole('button', { name: label, exact: true }).first().click({ timeout: 15000 })

/** 提交动作：点底部确认按钮 -> 确认框出现 -> 点「确定」；返回确认框文案。 */
async function submitAction(page, label) {
  await page.locator('[role="dialog"]').first().getByRole('button', { name: label, exact: true }).last().click({ timeout: 15000 })
  await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
  const text = normalize(await page.locator('[role="alertdialog"]').first().innerText().catch(() => ''))
  await page.click('[role="alertdialog"] button:has-text("确定")', { timeout: 15000 })
  return text
}

/** 等待并读取最新 toast 文案（读前已清空历史 toast）。 */
async function readToast(page) {
  await page.waitForSelector('[data-sonner-toast]', { timeout: 15000 })
  const texts = await page.locator('[data-sonner-toast]').allInnerTexts()
  return normalize(texts.join(' | '))
}
async function clearToasts(page) {
  await page.waitForFunction(() => document.querySelectorAll('[data-sonner-toast]').length === 0, null, { timeout: 12000 }).catch(() => {})
}

async function gotoAndWait(page, path, selector) {
  await navTo(page, baseUrl + path, { waitUntil: 'commit', timeout: 120000 })
  await page.waitForSelector(selector, { timeout: 120000 })
}

/** 带重试的导航：dev server 偶发 ERR_ABORTED 时重试。 */
async function navTo(page, url, opts) {
  let lastErr
  for (let i = 0; i < 3; i++) {
    try { await page.goto(url, opts); return } catch (err) { lastErr = err; await page.waitForTimeout(800) }
  }
  throw lastErr
}

async function login(page) {
  // 先跳过初始化向导：mock 把初始化状态存 localStorage['mock-initialized']，须在页面脚本前写入
  await page.addInitScript(() => { try { localStorage.setItem('mock-initialized', 'true') } catch { /* ignore */ } })
  await navTo(page, baseUrl + '/', { waitUntil: 'commit', timeout: 120000 })
  await page.waitForSelector('input[name="username"]', { timeout: 120000 })
  await page.fill('input[name="username"]', 'admin')
  await page.fill('input[name="password"]', 'admin123')
  await page.click('button[type="submit"]')
  await page.waitForURL(/dashboard/, { timeout: 60000 }).catch(() => {})
}

/** 关闭登录后「重要公告」等遮罩弹窗（循环点「我知道了」/最后一个按钮，直到无遮罩）。跳过实例详情弹窗。 */
async function dismissDialog(page) {
  for (let i = 0; i < 12; i++) {
    const state = await page.evaluate(() => {
      const dlg = document.querySelector('[role="dialog"]')
      if (!dlg) return 'none'
      const isDetail = Array.from(dlg.querySelectorAll('h4')).some((e) => (e.textContent || '').trim() === '当前节点')
      if (isDetail) return 'detail'
      const btns = Array.from(dlg.querySelectorAll('button'))
      const target = btns.find((b) => (b.textContent || '').includes('我知道了')) || btns[btns.length - 1]
      if (target) target.click()
      return 'dismissed'
    })
    if (state !== 'dismissed') return
    await page.waitForTimeout(400)
  }
}

async function main() {
  const watchdog = setTimeout(() => { console.error('脚本超时（>8min）'); stopDevServer(); process.exit(2) }, 8 * 60 * 1000)
  const exe = findChromium()
  if (!exe) throw new Error('未找到 Chromium')
  if (!explicit) {
    console.log('· 启动 dev server：vite --port ' + port)
    startDevServer()
    if (!(await waitForServer(baseUrl))) throw new Error('dev server 未在 90s 内就绪：' + baseUrl)
    console.log('· 预热 Vite（首次依赖预打包）…')
    await warmup()
  }
  mkdirSync(outDir, { recursive: true })
  const { chromium } = require('playwright-core')
  const server = await chromium.launchServer({ executablePath: exe, headless: true })
  const browser = await chromium.connect(server.wsEndpoint())
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 } })
  page.setDefaultNavigationTimeout(120000)
  page.setDefaultTimeout(30000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  try {
    /* ---------- 登录 ---------- */
    await login(page)
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())

    /* ---------- 审批中心首页 ---------- */
    await gotoAndWait(page, '/workflow', '[role="tab"]')
    // 登录后「重要公告」弹窗若出现会遮罩页面：等它出现（最多 3s）后关闭，未出现则继续
    await page.waitForSelector('[role="dialog"]', { timeout: 3000 }).catch(() => {})
    await dismissDialog(page)
    const tabs = ['我的待办', '我已办', '流程定义', '单据']
    // 标题与四个页签文案需等布局完成后再读（innerText 依赖渲染）
    await page.waitForFunction((labels) => {
      const text = document.body.innerText || ''
      return text.includes('审批中心') && labels.every((x) => text.includes(x))
    }, tabs, { timeout: 20000 }).catch(() => {})
    const head = await bodyText(page)
    check('审批中心渲染（标题 + 四个页签）', /审批中心/.test(head) && tabs.every((x) => head.includes(x)), (head ? '' : 'empty|') + (tabs.filter((x) => !head.includes(x)).join(',') || 'all'))

    await page.click('[role="tab"]:text-is("我的待办")', { timeout: 15000 })
    await page.waitForSelector('tr:has-text("药剂领用审批")', { timeout: 20000 })
    const todo = await bodyText(page)
    const wanted = ['药剂领用审批 · 会签待办单', '药剂领用审批 · 磷化铝 2t', '药剂领用审批 · 防护面具 20 套']
    check('我的待办列出运行中实例（含会签 / 可回退样本）', wanted.every((x) => todo.includes(x)), wanted.filter((x) => !todo.includes(x)).join(',') || 'all')

    /* ---------- ① 会签节点「同意」完结并推进 ---------- */
    await clearToasts(page)
    await openInst(page, '药剂领用审批 · 会签待办单')
    await waitSection(page, '当前节点', '双人复核（会签）') // 等流程定义加载，节点显示名而非 key
    const cur0 = await sectionText(page, '当前节点')
    check('会签实例详情打开（当前节点 = 双人复核（会签））', cur0.includes('双人复核（会签）'), cur0)
    const tl0 = await timelineItems(page)
    await clickAction(page, '同意')
    const alert1 = await submitAction(page, '同意')
    check('会签「同意」确认框文案正确', /确定要执行「同意」吗/.test(alert1), alert1)
    const toast1 = await readToast(page)
    check('会签同意成功提示（操作成功）', /操作成功/.test(toast1), toast1)
    await waitSection(page, '当前节点', '库主任审批')
    const cur1 = await sectionText(page, '当前节点')
    check('会签节点推进：当前节点 双人复核（会签）-> 库主任审批', cur1.includes('库主任审批') && !cur1.includes('双人复核'), cur1)
    const tl1 = await timelineItems(page)
    check('会签后审批轨迹新增「同意」记录', tl1.some((x) => x.includes('同意')) && tl1.length === tl0.length + 1, tl0.length + '->' + tl1.length)
    await page.screenshot({ path: join(outDir, 'workflow-countersign-approve.png') })
    await closeInst(page)

    /* ---------- ② 会签节点「加签」（countersign） ---------- */
    await clearToasts(page)
    await openInst(page, '药剂领用审批 · 磷化铝 2t')
    await waitSection(page, '当前节点', '双人复核（会签）')
    const cur2 = await sectionText(page, '当前节点')
    check('待会签实例详情打开（当前节点 = 双人复核（会签））', cur2.includes('双人复核（会签）'), cur2)
    const tl2 = await timelineItems(page)
    await clickAction(page, '加签')
    await page.waitForSelector('[role="dialog"] input[aria-label="加签人（用户名）"]', { timeout: 15000 })
    await page.fill('[role="dialog"] input[aria-label="加签人（用户名）"]', 'warehouse_mgr')
    await page.fill('[role="dialog"] textarea[aria-label="审批意见"]', '会签加签复核')
    const alert2 = await submitAction(page, '加签')
    check('加签确认框文案正确', /确定要执行「加签」吗/.test(alert2), alert2)
    const toast2 = await readToast(page)
    check('加签（countersign）成功提示（操作成功）', /操作成功/.test(toast2), toast2)
    await waitSection(page, '审批轨迹', '加签')
    const tl2b = await timelineItems(page)
    check('加签后审批轨迹新增「加签」记录', !tl2.some((x) => x.includes('加签')) && tl2b.some((x) => x.includes('加签')), tl2b[tl2b.length - 1] || '')
    await page.screenshot({ path: join(outDir, 'workflow-countersign.png') })
    await closeInst(page)

    /* ---------- ③ 「回退」（rollback）到上一审批节点 ---------- */
    await clearToasts(page)
    await openInst(page, '药剂领用审批 · 防护面具 20 套')
    await waitSection(page, '当前节点', '库主任审批')
    const cur3 = await sectionText(page, '当前节点')
    check('可回退实例详情打开（当前节点 = 库主任审批）', cur3.includes('库主任审批'), cur3)
    const votes3 = await sectionText(page, '表决记录')
    check('回退前存在表决记录', !votes3.includes('暂无表决记录'), votes3.slice(0, 40))
    await clickAction(page, '回退')
    await page.waitForSelector('[role="dialog"] button[aria-label="回退到节点"]', { timeout: 15000 })
    await page.locator('[role="dialog"] button[aria-label="回退到节点"]').first().click({ timeout: 15000 })
    await page.getByRole('option', { name: '保管员初审', exact: true }).click({ timeout: 15000 })
    const alert3 = await submitAction(page, '回退')
    check('回退确认框文案正确', /确定要执行「回退」吗/.test(alert3), alert3)
    const toast3 = await readToast(page)
    check('回退（rollback）成功提示（操作成功）', /操作成功/.test(toast3), toast3)
    await waitSection(page, '当前节点', '保管员初审')
    const cur3b = await sectionText(page, '当前节点')
    check('回退后当前节点回到「保管员初审」', cur3b.includes('保管员初审'), cur3b)
    const votes3b = await sectionText(page, '表决记录')
    const tl3b = await timelineItems(page)
    check('回退后该节点及下游表决记录被清空', votes3b.includes('暂无表决记录'), votes3b)
    check('回退后审批轨迹新增「回退」记录', tl3b.some((x) => x.includes('回退')), tl3b[tl3b.length - 1] || '')
    await page.screenshot({ path: join(outDir, 'workflow-rollback.png') })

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
