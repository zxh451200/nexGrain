#!/usr/bin/env node
// 用户区聚焦验证（非框架区）：流程设计器 wfdesign 页 —— web/src/pages/wfdesign（路由 /wfdesign，perm workflow:def:list）。
// 覆盖页面级业务动作（全程 mock，VITE_MOCK 默认开启，不碰后端）：
//   - 「流程定义」Tab：表头 + 基线数据 + 关键词筛选（FilterBar 表单作用域内点「搜索」）+ 重置
//   - 新建流程：WfDefFormDialog 预填模板 + POST /wf-defs/validate 校验反馈 + POST /wf-defs 保存 → 总数 +1
//   - 行内「预览」：WfGraphPreview 节点图
//   - 「审批实例」Tab：表头 + 基线 + 状态下拉筛选（先改条件再「搜索」）+ 行内「预览」WfInstDetailDialog（标题/当前节点/审批轨迹）
//   - 删除流程定义：useConfirm 确认弹窗 → 总数 -1
//   node e2e/wfdesign.mjs                                    # 自起 dev server（默认 5268），跑完自动关
//   node e2e/wfdesign.mjs --base-url http://localhost:5275   # 复用已在跑的服务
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
const port = Number(argOf('port', '5268'))
const explicit = argOf('base-url', '')
const baseUrl = (explicit || 'http://localhost:' + port).replace(/\/$/, '')
const outDir = resolve(root, argOf('out', 'e2e/out-wfdesign'))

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

// 重要公告 / 系统升级维护通知 遮罩：只关公告类弹窗（含「系统公告」或「我知道了 / 全部已读」），
// 避免误关本页自己的表单 / 预览 / 确认弹窗。整页导航后遮罩会在 1-3s 重新挂载，故需常驻兜底。
async function dismissDialogs(page) {
  for (let i = 0; i < 6; i++) {
    const closed = await page.evaluate(() => {
      const dlgs = Array.from(document.querySelectorAll('[role="dialog"]'))
      let hit = false
      for (const dlg of dlgs) {
        const txt = dlg.textContent || ''
        if (!/系统公告|我知道了|全部已读/.test(txt)) continue
        const btns = Array.from(dlg.querySelectorAll('button'))
        const target = btns.find((b) => /我知道了|全部已读/.test(b.textContent || '')) || btns[btns.length - 1]
        if (target) { target.click(); hit = true }
      }
      return hit
    })
    if (!closed) return
    await page.waitForTimeout(500)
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

// 公告遮罩可能拦截点击：点击前先关掉，被拦截时重试，最后兜底 force click。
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

// 行读取辅助（mock 新增行 id 由 genId 生成、比种子小，按 id 排序会落末页，因此断言以分页总数文案为主）。
const rowTexts = (page) => page.evaluate(() =>
  Array.from(document.querySelectorAll('table tbody tr')).map((tr) => (tr.textContent || '').replace(/\s+/g, ' ').trim()),
)
const rowCount = (page) => page.locator('table tbody tr').count()
const rowText = (page, name) => page.evaluate((nm) => {
  const tr = Array.from(document.querySelectorAll('table tbody tr')).find((x) => (x.textContent || '').includes(nm))
  return tr ? (tr.textContent || '').replace(/\s+/g, ' ').trim() : ''
}, name)
const waitRowCount = (page, n, timeout = 20000) =>
  page.waitForFunction((want) => document.querySelectorAll('table tbody tr').length === want, n, { timeout }).then(() => true).catch(() => false)

// DataTable 桌面分页总数文案「共 N 条」。
const totalCount = (page) => page.evaluate(() => {
  const nodes = Array.from(document.querySelectorAll('span,div'))
  for (const n of nodes) {
    const t = (n.textContent || '').trim()
    if (/^共\s*\d+\s*条$/.test(t)) return Number(t.replace(/\D/g, ''))
  }
  return -1
})
const waitTotalCount = (page, want, timeout = 25000) => page.waitForFunction((w) => {
  const nodes = Array.from(document.querySelectorAll('span,div'))
  return nodes.some((n) => {
    const t = (n.textContent || '').trim()
    return /^共\s*\d+\s*条$/.test(t) && Number(t.replace(/\D/g, '')) === w
  })
}, want, { timeout }).then(() => true).catch(() => false)

// 等待任意 [role=dialog] 命中子串（弹窗内容随接口异步渲染，如详情弹窗的节点名来自 /wf-defs/:id）。
const waitDialogText = (page, sub, timeout = 15000) => page.waitForFunction((s) =>
  Array.from(document.querySelectorAll('[role="dialog"]')).some((d) => (d.textContent || '').includes(s)),
  sub, { timeout }).then(() => true).catch(() => false)

// useConfirm 的命令式确认弹窗：role=alertdialog，读文案（标题+描述）后点最后一个按钮（=确认）。
async function confirmDialog(page) {
  await page.waitForSelector('[role="alertdialog"]', { timeout: 15000 })
  const txt = (await page.locator('[role="alertdialog"]').first().innerText()).replace(/\s+/g, ' ')
  await robustClick(page, page.locator('[role="alertdialog"] button').last())
  return txt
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
    // 用 addInitScript 在文档创建时即写入标记，避免首次 goto 偶发未落地时落到 about:blank 读不到 localStorage。
    await page.addInitScript(() => { try { localStorage.setItem('mock-initialized', 'true') } catch { /* ignore */ } })
    let onApp = false
    for (let i = 0; i < 3 && !onApp; i++) {
      try {
        await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded', timeout: 150000 })
        onApp = /^https?:/.test(page.url())
      } catch { await page.waitForTimeout(1000) }
    }
    if (!onApp) throw new Error('无法打开应用首页：' + baseUrl)
    if (!/mock-initialized/.test(await page.evaluate(() => localStorage.getItem('mock-initialized') || ''))) {
      await page.goto(baseUrl + '/', { waitUntil: 'domcontentloaded', timeout: 150000 }).catch(() => {})
    }
    await page.waitForSelector('input[name="username"]', { timeout: 60000 })
    await page.fill('input[name="username"]', 'admin')
    await page.fill('input[name="password"]', 'admin123')
    await page.click('button[type="submit"]', { noWaitAfter: true })
    await page.waitForURL(/dashboard/, { timeout: 60000 })
    check('登录成功进入后台', /dashboard/.test(page.url()), page.url())
    await dismissDialogs(page)
    await page.waitForTimeout(1200)
    await dismissDialogs(page)
    // 公告弹窗落地时刻不定：常驻间隔器随出现随关，避免遮罩拦截后续点击/输入
    dialogGuard = setInterval(() => { dismissDialogs(page).catch(() => {}) }, 800)

    /* ---------- 打开 /wfdesign（整页导航，失败重试一次）---------- */
    try {
      await page.goto(baseUrl + '/wfdesign', { waitUntil: 'domcontentloaded', timeout: 150000 })
    } catch {
      await page.goto(baseUrl + '/wfdesign', { waitUntil: 'domcontentloaded', timeout: 150000 })
    }
    await page.waitForSelector('table tbody tr', { timeout: 60000 })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes('pesticide_requisition')),
      null,
      { timeout: 60000 },
    )
    await dismissDialogs(page)
    await page.waitForTimeout(1500)
    await dismissDialogs(page)

    /* ---------- 1. 标题 / 说明 ---------- */
    const body0 = await page.locator('body').innerText()
    const h1 = (await page.locator('h1').first().innerText().catch(() => '')).replace(/\s+/g, ' ').trim()
    check('打开 /wfdesign 渲染标题「流程设计」与说明', h1.includes('流程设计') && body0.includes('BPMN 流程定义设计与审批实例处理'), 'h1=' + h1)

    /* ---------- 2. Tabs ---------- */
    const tabDefs = page.getByRole('tab', { name: '流程定义', exact: true })
    const tabInsts = page.getByRole('tab', { name: '审批实例', exact: true })
    check('Tab「流程定义」与「审批实例」渲染', (await tabDefs.count()) > 0 && (await tabInsts.count()) > 0, 'tabs')

    /* ---------- 3. 流程定义表头 ---------- */
    const defHead = (await page.locator('table thead').innerText()).replace(/\s+/g, ' ')
    check('流程定义表头含「流程标识 / 流程名称 / 状态 / 版本 / 更新时间」',
      ['流程标识', '流程名称', '状态', '版本', '更新时间'].every((h) => defHead.includes(h)), defHead)

    /* ---------- 4. 流程定义基线 ---------- */
    const defsBase = await rowTexts(page)
    const defsTotal = await totalCount(page)
    check('流程定义基线 4 行（共 4 条）且「已发布 / 草稿」徽标齐全',
      defsBase.length === 4 && defsTotal === 4 && defsBase.some((t) => t.includes('已发布')) && defsBase.some((t) => t.includes('草稿')),
      'rows=' + defsBase.length + ' total=' + defsTotal)
    await page.screenshot({ path: join(outDir, 'wfdesign-defs.png') })

    /* ---------- 5. 关键词筛选（限定 FilterBar 表单作用域，避开顶栏同名「搜索」）---------- */
    const defForm = page.locator('form:has(input[aria-label="关键词"])')
    await robustFill(page, 'form:has(input[aria-label="关键词"]) input', '熏蒸')
    await robustClick(page, defForm.locator('button[type="submit"]'))
    const kwOk = await waitTotalCount(page, 1)
    const kwRow = (await rowTexts(page))[0] ?? ''
    check('关键词筛选「熏蒸」→ 仅 1 条且命中「熏蒸作业审批」',
      kwOk && (await rowCount(page)) === 1 && kwRow.includes('熏蒸作业审批'),
      'rows=' + (await rowCount(page)) + ' row="' + kwRow.slice(0, 60) + '"')
    await page.screenshot({ path: join(outDir, 'wfdesign-def-filter.png') })

    /* ---------- 6. 重置 ---------- */
    await robustClick(page, defForm.getByRole('button', { name: '重置' }))
    const resetOk = await waitTotalCount(page, 4)
    check('点「重置」恢复基线 4 条', resetOk && (await rowCount(page)) === 4, 'total=' + (await totalCount(page)))

    /* ---------- 7. 新建流程：打开弹窗（预填模板为合法 JSON）---------- */
    const stamp = Date.now()
    const KEY = 'e2e_wf_' + stamp
    const NAME = 'E2E流程-' + stamp
    await robustClick(page, page.getByRole('button', { name: '新建流程' }))
    const addDlg = page.locator('[role="dialog"]').filter({ hasText: '新建流程' }).last()
    await addDlg.waitFor({ state: 'visible', timeout: 15000 })
    const addDlgText = (await addDlg.innerText()).replace(/\s+/g, ' ')
    const prefilled = await addDlg.locator('#wfdesign-def-form-definition').inputValue()
    check('点「新建流程」打开 WfDefFormDialog 且预填模板为合法 JSON（JSON 格式正确）',
      addDlgText.includes('新建流程') && prefilled.includes('"nodes"') && addDlgText.includes('JSON 格式正确'), 'prefilled-json')

    /* ---------- 8. 填 key/name/definition → 触发流程校验（POST /wf-defs/validate）---------- */
    await robustFill(page, '#wfdesign-def-form-key', KEY)
    await robustFill(page, '#wfdesign-def-form-name', NAME)
    const defJson = JSON.stringify({
      key: KEY,
      name: NAME,
      start: 'start',
      nodes: [
        { key: 'start', name: '开始', kind: 'start' },
        { key: 'approve', name: '审批', kind: 'approval', approvers: [], mode: 'any' },
        { key: 'end', name: '结束', kind: 'end' },
      ],
      edges: [{ from: 'start', to: 'approve' }, { from: 'approve', to: 'end' }],
    })
    await robustFill(page, '#wfdesign-def-form-definition', defJson)
    await page.screenshot({ path: join(outDir, 'wfdesign-def-add.png') })
    await robustClick(page, addDlg.getByRole('button', { name: '校验' }))
    const vToast = await expectToast(page, '校验通过')
    check('点「校验」→ 触发流程校验（POST /wf-defs/validate）反馈「校验通过」', vToast.includes('校验通过'), vToast.slice(0, 60))

    /* ---------- 9. 保存（POST /wf-defs）→ 总数 +1 ---------- */
    await robustClick(page, addDlg.getByRole('button', { name: '保存' }))
    const saveToast = await expectToast(page, '操作成功')
    await addDlg.waitFor({ state: 'hidden', timeout: 15000 }).catch(() => {})
    const grew = await waitTotalCount(page, 5)
    check('保存新增 → 提示「操作成功」且总数 4 → 5（分页总数文案）',
      saveToast.includes('操作成功') && grew && (await rowCount(page)) === 5,
      'total=' + (await totalCount(page)))

    /* ---------- 10. 行内「预览」→ WfGraphPreview ---------- */
    await robustClick(page, page.locator('table tbody tr', { hasText: '药剂领用审批' }).first().getByRole('button', { name: '预览' }))
    const graphDlg = page.locator('[role="dialog"]').filter({ hasText: '只读预览' }).last()
    await graphDlg.waitFor({ state: 'visible', timeout: 15000 })
    const graphText = (await graphDlg.innerText()).replace(/\s+/g, ' ')
    check('行内「预览」打开 WfGraphPreview：标题/描述 + 关键节点文案（双人复核（会签）/ 库主任审批）',
      graphText.includes('药剂领用审批') && graphText.includes('pesticide_requisition') && graphText.includes('双人复核（会签）') && graphText.includes('库主任审批') && graphText.includes('只读预览'),
      graphText.slice(0, 80))
    await page.screenshot({ path: join(outDir, 'wfdesign-def-preview.png') })
    await page.keyboard.press('Escape')
    await graphDlg.waitFor({ state: 'hidden', timeout: 10000 }).catch(() => {})

    /* ---------- 11. 切到「审批实例」Tab ---------- */
    await robustClick(page, tabInsts)
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes('磷化氢熏蒸作业审批')),
      null,
      { timeout: 30000 },
    )
    await dismissDialogs(page)

    const instHead = (await page.locator('table thead').innerText()).replace(/\s+/g, ' ')
    check('审批实例表头含「标题 / 流程标识 / 状态 / 当前节点 / 更新时间」',
      ['标题', '流程标识', '状态', '当前节点', '更新时间'].every((h) => instHead.includes(h)), instHead)

    const instBase = await rowTexts(page)
    const instTotal = await totalCount(page)
    check('审批实例基线 7 行（共 7 条）且「进行中 / 已通过 / 已驳回」徽标齐全',
      instBase.length === 7 && instTotal === 7 && ['进行中', '已通过', '已驳回'].every((s) => instBase.some((t) => t.includes(s))),
      'rows=' + instBase.length + ' total=' + instTotal)
    await page.screenshot({ path: join(outDir, 'wfdesign-insts.png') })

    /* ---------- 12. 状态筛选「已通过」（先改条件再「搜索」）---------- */
    const instForm = page.locator('form:has(input[aria-label="关键词"])')
    await robustClick(page, instForm.getByRole('combobox'))
    await page.waitForSelector('[role="listbox"]', { timeout: 8000 }).catch(() => {})
    await robustClick(page, page.getByRole('option', { name: '已通过' }))
    await robustClick(page, instForm.locator('button[type="submit"]'))
    const apprOk = await waitTotalCount(page, 1)
    const apprRow = (await rowTexts(page))[0] ?? ''
    check('状态筛选「已通过」→ 仅 1 条（出入库作业审批 · 2026年10月轮换入库）',
      apprOk && (await rowCount(page)) === 1 && apprRow.includes('2026年10月轮换入库'),
      'rows=' + (await rowCount(page)) + ' row="' + apprRow.slice(0, 60) + '"')

    /* ---------- 13. 状态筛选「进行中」---------- */
    await robustClick(page, instForm.getByRole('combobox'))
    await page.waitForSelector('[role="listbox"]', { timeout: 8000 }).catch(() => {})
    await robustClick(page, page.getByRole('option', { name: '进行中' }))
    await robustClick(page, instForm.locator('button[type="submit"]'))
    const runOk = await waitTotalCount(page, 5)
    check('状态筛选「进行中」→ 5 条', runOk && (await rowCount(page)) === 5, 'total=' + (await totalCount(page)))
    await page.screenshot({ path: join(outDir, 'wfdesign-inst-filter.png') })

    /* ---------- 14. 重置实例筛选 ---------- */
    await robustClick(page, instForm.getByRole('button', { name: '重置' }))
    const instReset = await waitTotalCount(page, 7)
    check('点「重置」恢复实例基线 7 条', instReset && (await rowCount(page)) === 7, 'total=' + (await totalCount(page)))

    /* ---------- 15. 行内「预览」→ WfInstDetailDialog ---------- */
    await robustClick(page, page.locator('table tbody tr', { hasText: '磷化铝 2t' }).first().getByRole('button', { name: '预览' }))
    const instDlg = page.locator('[role="dialog"]').filter({ hasText: '流转记录' }).last()
    await instDlg.waitFor({ state: 'visible', timeout: 15000 })
    await waitDialogText(page, '双人复核（会签）')
    const instDlgText = (await instDlg.innerText()).replace(/\s+/g, ' ')
    check('行内「预览」打开 WfInstDetailDialog：实例标题 + 当前节点「双人复核（会签）」+ 审批轨迹「通过」',
      instDlgText.includes('药剂领用审批 · 磷化铝 2t') && instDlgText.includes('双人复核（会签）') && instDlgText.includes('流转记录') && instDlgText.includes('通过'),
      instDlgText.slice(0, 80))
    await page.screenshot({ path: join(outDir, 'wfdesign-inst-detail.png') })
    await robustClick(page, instDlg.getByRole('button', { name: '关闭' }))
    await instDlg.waitFor({ state: 'hidden', timeout: 10000 }).catch(() => {})

    /* ---------- 16. 删除流程定义（useConfirm 确认弹窗）→ 总数 -1 ---------- */
    await robustClick(page, tabDefs)
    await page.waitForSelector('table tbody tr', { timeout: 30000 })
    await page.waitForFunction(
      () => Array.from(document.querySelectorAll('table tbody tr')).some((tr) => (tr.textContent || '').includes('E2E流程-')),
      null,
      { timeout: 30000 },
    )
    const beforeDel = await totalCount(page)
    await robustClick(page, page.locator('table tbody tr', { hasText: NAME }).first().getByRole('button', { name: '删除' }))
    const delTxt = await confirmDialog(page)
    const delToast = await expectToast(page, '操作成功')
    const shrank = await waitTotalCount(page, 4)
    check('删除：确认弹窗描述「确定要删除吗？此操作不可恢复。」→ 总数 5 → 4（行数 -1）',
      delTxt.includes('确定要删除吗？此操作不可恢复。') && delToast.includes('操作成功') && shrank && (await rowCount(page)) === 4,
      'before=' + beforeDel + ' total=' + (await totalCount(page)))
    await page.screenshot({ path: join(outDir, 'wfdesign-def-deleted.png') })

    check('无未捕获的页面 JS 错误', errors.length === 0, errors.slice(0, 3).join(' | '))
  } finally {
    if (dialogGuard) clearInterval(dialogGuard)
    await browser.close().catch(() => {})
    clearTimeout(watchdog)
    stopDevServer()
  }
  const failed = results.filter((x) => !x).length
  console.log(failed ? '✗ ' + failed + ' / ' + results.length + ' 项失败' : '✓ ' + results.length + ' 项全部通过')
  process.exit(failed ? 1 : 0)
}
main().catch((e) => { console.error('异常：' + (e && e.message ? e.message : String(e))); stopDevServer(); process.exit(2) })