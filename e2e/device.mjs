#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：设备页「设备点表」Tab（/devices/points*）与设备「状态」动作。
// 覆盖：点表列表渲染 + 工具栏（模板下载 / 导入点表 / 导出 CSV）；导入新增一条测点 → 列表出现；
// 勾选后批量删除该测点 → 列表消失；设备台账对离线行执行「上线」状态动作（POST /devices/:id/status）。
// 说明：点表 UI 无独立「新增 / 编辑点表」表单，新增走「导入点表」、删除走行勾选 + 批量删除；
// 「标准点表库」弹窗已由 e2e/p39.mjs 覆盖，本脚本不重复。
//   node e2e/device.mjs                                    # 自起 dev server（默认 5218），跑完自动关
//   node e2e/device.mjs --base-url http://localhost:5173    # 复用已在跑的服务
import { spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, readdirSync, readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const webDir = join(root, 'web')
const require = createRequire(join(webDir, 'package.json'))
const args = process.argv.slice(2)
const argOf = (n, d) => { const i = args.indexOf('--' + n); return i >= 0 && args[i + 1] ? args[i + 1] : d }
const port = Number(argOf('port', '5218'))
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

/** 关闭登录后弹的重要公告（AnnouncementPopup：「我知道了」/「全部已读（N 条）」）；整页 reload 后会重弹，故每次导航后都要调用。 */
async function closeAnnouncement(page, timeoutMs = 12000) {
  const btn = page.locator('[role="dialog"] button:has-text("我知道了"), [role="dialog"] button:has-text("全部已读")').first()
  const deadline = Date.now() + timeoutMs
  let clicked = false
  while (Date.now() < deadline) {
    if (await btn.count().catch(() => 0)) {
      await btn.click({ timeout: 3000 }).catch(() => {})
      clicked = true
      await page.waitForTimeout(500)
      if ((await page.locator('[role="dialog"]').count().catch(() => 0)) === 0) return true
      continue
    }
    await page.waitForTimeout(250)
  }
  return clicked
}

const bodyText = async (page) => (await page.locator('body').innerText().catch(() => '')).replace(/\s+/g, ' ')
const rowText = (page, key) => page.evaluate((k) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes(k))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, key)
const rowExists = (page, key) => page.evaluate((k) => Array.from(document.querySelectorAll('table tbody tr')).some((t) => (t.textContent || '').includes(k)), key)

/** 关闭当前确认弹窗（AlertDialog）并返回弹窗文本；expect 命中则 ok。 */
async function confirmAlert(page, expect) {
  await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
  const text = (await page.locator('[role="alertdialog"]').first().innerText().catch(() => '')).replace(/\s+/g, ' ')
  await page.click('[role="alertdialog"] button:text-is("确定")', { timeout: 15000 })
  return { text, ok: expect ? expect.test(text) : true }
}

/** 等待任意 toast 文本命中子串（忽略已驻留的旧 toast 造成误判）。 */
async function expectToast(page, sub, timeout = 15000) {
  const deadline = Date.now() + timeout
  let seen = ''
  while (Date.now() < deadline) {
    const toasts = await page.locator('[data-sonner-toast]').allInnerTexts().catch(() => [])
    seen = toasts.map((x) => x.replace(/\s+/g, ' ')).join(' | ')
    if (toasts.some((t) => sub.test(t))) return { ok: true, text: seen }
    await page.waitForTimeout(200)
  }
  return { ok: false, text: seen }
}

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
  const page = await browser.newPage({ viewport: { width: 1600, height: 900 }, acceptDownloads: true })
  page.setDefaultNavigationTimeout(60000)
  const errors = []
  page.on('pageerror', (e) => errors.push(String(e)))
  try {
    /* ---------- 登录（先置 mock-initialized 再 reload → admin/admin123）---------- */
    await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded' })
    await page.evaluate(() => localStorage.setItem('mock-initialized', 'true'))
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('input[name="username"]', { timeout: 30000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 30000 }).catch(() => {})
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await closeAnnouncement(page)

    /* ---------- 打开 /device：设备台账渲染 ---------- */
    await page.goto(baseUrl + '/device', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('[role="tab"]:text-is("设备点表")', { timeout: 30000 })
    await closeAnnouncement(page)
    await page.waitForSelector('table tbody tr:has-text("东库区大门门磁")', { timeout: 30000 })
    const ledger = await bodyText(page)
    check('设备台账渲染（表头 + 真实数据）', /设备名称/.test(ledger) && /设备类型/.test(ledger) && /通信协议/.test(ledger) && /东库区大门门磁/.test(ledger), ledger.slice(0, 100))

    /* ---------- 切到「设备点表」Tab：列表 + 工具栏 ---------- */
    await page.click('[role="tab"]:text-is("设备点表")')
    await page.waitForSelector('table tbody tr:has-text("TC-101")', { timeout: 30000 })
    const pts = await bodyText(page)
    check('设备点表列表渲染（表头 + 样例测点）', /设备编码/.test(pts) && /寻址/.test(pts) && /报警上限/.test(pts) && /TC-101/.test(pts), pts.slice(0, 100))
    check(
      '点表工具栏入口（导入点表 / 下载模板 / 导出 CSV）',
      (await page.locator('button:has-text("导入点表")').count()) > 0 &&
        (await page.locator('button:has-text("下载模板")').count()) > 0 &&
        (await page.locator('button:has-text("导出 CSV")').count()) > 0,
      'toolbar',
    )

    /* ---------- 模板下载 ---------- */
    {
      const dlp = page.waitForEvent('download', { timeout: 15000 }).catch(() => null)
      await page.click('button:has-text("下载模板")')
      const dl = await dlp
      let name = ''
      let content = ''
      if (dl) {
        name = dl.suggestedFilename()
        try { await dl.saveAs(join(outDir, 'template-download.csv')); content = readFileSync(join(outDir, 'template-download.csv'), 'utf8') } catch (e) { content = 'ERR:' + (e && e.message) }
      }
      check('模板下载（CSV 文件名 + 固定表头）', name === 'device-points-template.csv' && /device_code/.test(content), name + ' | len=' + content.length + ' | head=' + content.slice(0, 60).replace(/\s/g, '_'))
    }

    /* ---------- 导出 CSV ---------- */
    {
      const dlp = page.waitForEvent('download', { timeout: 15000 }).catch(() => null)
      await page.click('button:has-text("导出 CSV")')
      const dl = await dlp
      let name = ''
      if (dl) { name = dl.suggestedFilename(); try { await dl.saveAs(join(outDir, 'points-export.csv')) } catch { /* ignore */ } }
      check('导出 CSV（下载文件名）', name === 'device-points.csv', name || 'no-download')
    }

    /* ---------- 行级「编辑点表」：改 TC-101 的寻址 ---------- */
    {
      const editBtn = 'table tbody tr:has-text("TC-101") button[aria-label="编辑点表"]'
      const editCount = await page.locator(editBtn).count()
      check('点表行提供「编辑点表」入口', editCount === 1, 'count=' + editCount)
      const beforeEdit = await rowText(page, 'TC-101')
      await page.click(editBtn)
      await page.waitForSelector('[role="dialog"] input[name="address"]', { timeout: 15000 })
      const prefilled = await page.inputValue('[role="dialog"] input[name="address"]')
      check('编辑弹窗预填当前寻址', prefilled === 'reg=1', 'value=' + prefilled)
      const codeRO = await page.getAttribute('[role="dialog"] input#device-point-code', 'readonly')
      check('设备编码只读（不可编辑）', codeRO !== null, 'readonly=' + codeRO)
      await page.fill('[role="dialog"] input[name="address"]', 'reg=101-edit')
      await page.click('[role="dialog"] button:has-text("保存")')
      const editToast = await expectToast(page, /操作成功/)
      check('编辑提交成功提示', editToast.ok, editToast.text.slice(0, 60))
      await page.waitForFunction(() => {
        const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes('TC-101'))
        return !!tr && (tr.textContent || '').includes('reg=101-edit')
      }, null, { timeout: 15000 }).catch(() => {})
      const afterEdit = await rowText(page, 'TC-101')
      check('列表该行寻址已更新', afterEdit.includes('reg=101-edit') && !beforeEdit.includes('reg=101-edit'), afterEdit.slice(0, 90))
      await page.screenshot({ path: join(outDir, 'device-point-edit.png') })
    }

    /* ---------- 导入新增一条测点 ---------- */
    await page.click('button:has-text("导入点表")')
    await page.waitForSelector('#device-points-csv', { timeout: 15000 })
    const csv = 'device_code,zone,warehouse,point_type,unit,protocol,address,range,interval,alarm_high\n' +
      'TC-901,9区,9号仓,temperature,℃,RS485,reg=99,0~50,5m,45'
    await page.fill('#device-points-csv', csv)
    await page.click('button:has-text("开始导入")')
    const imp = await expectToast(page, /导入完成/)
    check('导入成功提示（新增 1 条）', imp.ok && /新增\s*1\s*条/.test(imp.text), imp.text.slice(0, 90))
    await page.waitForFunction(() => Array.from(document.querySelectorAll('table tbody tr')).some((t) => (t.textContent || '').includes('TC-901')), null, { timeout: 15000 }).catch(() => {})
    check('新增测点出现在列表', await rowExists(page, 'TC-901'), (await rowText(page, 'TC-901')).slice(0, 80))
    await page.screenshot({ path: join(outDir, 'device-points.png') })

    /* ---------- 勾选并批量删除该测点 ---------- */
    const boxSel = 'table tbody tr:has-text("TC-901") [role="checkbox"]'
    check('新增行有勾选入口', (await page.locator(boxSel).count()) === 1, 'count=' + (await page.locator(boxSel).count()))
    await page.locator(boxSel).first().click()
    await page.waitForSelector('[aria-label="批量操作"]', { timeout: 15000 })
    await page.click('[aria-label="批量操作"] button:has-text("删除")')
    const del = await confirmAlert(page, /确定要删除吗/)
    check('删除确认弹窗（不可恢复提示）', del.ok, del.text.slice(0, 60))
    const delToast = await expectToast(page, /操作成功/)
    check('删除成功提示', delToast.ok, delToast.text.slice(0, 60))
    await page.waitForFunction(() => !Array.from(document.querySelectorAll('table tbody tr')).some((t) => (t.textContent || '').includes('TC-901')), null, { timeout: 15000 }).catch(() => {})
    check('删除后测点从列表消失', !(await rowExists(page, 'TC-901')), 'gone')

    /* ---------- 回设备台账：对离线行执行「上线」状态动作 ---------- */
    await page.click('[role="tab"]:text-is("设备台账")')
    await page.waitForSelector('table tbody tr:has-text("东库区大门门磁")', { timeout: 30000 })
    const before = await rowText(page, '东库区大门门磁')
    const upBtn = 'table tbody tr:has-text("东库区大门门磁") button[aria-label="上线"]'
    check('离线行提供「上线」状态动作入口', /离线/.test(before) && (await page.locator(upBtn).count()) === 1, before.slice(0, 60))
    await page.click(upBtn)
    const st = await confirmAlert(page, /确认上线该设备/)
    check('状态动作确认弹窗（确认上线该设备？）', st.ok, st.text.slice(0, 50))
    const stToast = await expectToast(page, /操作成功/)
    check('状态动作成功提示', stToast.ok, stToast.text.slice(0, 60))
    await page.waitForFunction(() => {
      const tr = Array.from(document.querySelectorAll('table tbody tr')).find((t) => (t.textContent || '').includes('东库区大门门磁'))
      return !!tr && (tr.textContent || '').includes('在线')
    }, null, { timeout: 15000 }).catch(() => {})
    const after = await rowText(page, '东库区大门门磁')
    check('状态推进（离线 → 在线）', after.includes('在线') && !after.includes('离线'), after.slice(0, 60))
    await page.screenshot({ path: join(outDir, 'device-status.png') })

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
