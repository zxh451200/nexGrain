import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { OfficialCompareResult, OfficialCompareTable, Report, ReportForm } from './api'
import { OFFICIAL_TEMPLATES } from './template.mock'

// 报表台账（report）mock：真实粮库业务样例数据（日报 / 月报 / 保管台账 / 年报等）。
let items: Report[] = [
  {
    id: '1880000000000000001',
    title: '保管台账月报',
    kind: 'ledger',
    period: '2026-01',
    status: 'generated',
    generatedAt: '2026-01-06T09:00:00.000Z',
    createdAt: '2026-01-06T08:55:00.000Z',
    updatedAt: '2026-01-06T09:00:00.000Z',
  },
  {
    id: '1880000000000000002',
    title: '粮情检测日报',
    kind: 'daily',
    period: '2026-03-15',
    status: 'generated',
    generatedAt: '2026-03-16T01:10:00.000Z',
    createdAt: '2026-03-16T01:05:00.000Z',
    updatedAt: '2026-03-16T01:10:00.000Z',
  },
  {
    id: '1880000000000000003',
    title: '储备粮质量月报',
    kind: 'monthly',
    period: '2026-02',
    status: 'pending',
    generatedAt: null,
    createdAt: '2026-02-28T07:30:00.000Z',
    updatedAt: '2026-02-28T07:30:00.000Z',
  },
  {
    id: '1880000000000000004',
    title: '仓储设施年报',
    kind: 'annual',
    period: '2026',
    status: 'pending',
    generatedAt: null,
    createdAt: '2026-01-20T02:15:00.000Z',
    updatedAt: '2026-01-20T02:15:00.000Z',
  },
  {
    id: '1880000000000000005',
    title: '轮换进度周报',
    kind: 'weekly',
    period: '2026-04',
    status: 'generated',
    generatedAt: '2026-04-13T02:00:00.000Z',
    createdAt: '2026-04-13T01:50:00.000Z',
    updatedAt: '2026-04-13T02:00:00.000Z',
  },
  {
    id: '1880000000000000006',
    title: '粮油购销存月报',
    kind: 'monthly',
    period: '2026-05',
    status: 'pending',
    generatedAt: null,
    createdAt: '2026-05-31T06:00:00.000Z',
    updatedAt: '2026-05-31T06:00:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Report, b: Report) => b.id.localeCompare(a.id)

// ---------------------------------------------------------------------------
// 官方表样 ↔ 甲方盖章件逐字段比对（与后端 internal/modules/report/official_compare.go 规则一致）。
// 甲方盖章件到手后人工录入 / OCR 成 CSV 粘贴比对：只读、不落库、不审计。
// ---------------------------------------------------------------------------

type CompareRowIn = { table?: string; code: string; name?: string }

// 表头单元格（归一化后）到角色的精确映射；精确匹配故「表样名称」不会误判为字段名称。
const COMPARE_HEADER_ROLES: Record<string, 'table' | 'code' | 'name'> = {
  '接口编号': 'table', '表样编号': 'table', '表样': 'table', '接口': 'table', '编号': 'table', '表样代码': 'table',
  'table': 'table', 'interface': 'table', 'iface': 'table',
  '字段标识': 'code', '字段编码': 'code', '字段代码': 'code', '字段名': 'code', '字段': 'code', '标识': 'code', '字段key': 'code',
  'code': 'code', 'key': 'code', 'field': 'code',
  '中文名称': 'name', '字段中文名称': 'name', '字段名称': 'name', '名称': 'name', 'name': 'name', 'title': 'name',
}

function toHalfWidth(s: string): string {
  let out = ''
  for (const ch of s) {
    const code = ch.codePointAt(0) ?? 0
    if (code === 0x3000) out += ' '
    else if (code >= 0xff01 && code <= 0xff5e) out += String.fromCharCode(code - 0xfee0)
    else out += ch
  }
  return out
}

function normalizeCompareTable(s: string): string {
  const v = toHalfWidth(String(s ?? '')).trim().toLowerCase()
  if (!v) return ''
  const m = v.match(/\d{4}/)
  return m ? m[0] : v
}

const normalizeCompareCode = (s: string) => toHalfWidth(String(s ?? '')).trim().toLowerCase()
const normalizeCompareName = (s: string) => toHalfWidth(String(s ?? '')).replace(/\s+/g, '')
const hasCJK = (s: string) => /[\u3000-\u9fff]/.test(s)

function splitCompareCsvLine(line: string): string[] {
  const out: string[] = []
  let buf = ''
  let inQuote = false
  for (let i = 0; i < line.length; i++) {
    const ch = line[i]
    if (ch === '"') {
      if (inQuote && line[i + 1] === '"') {
        buf += '"'
        i++
      } else {
        inQuote = !inQuote
      }
    } else if (ch === ',' && !inQuote) {
      out.push(buf.trim())
      buf = ''
    } else {
      buf += ch
    }
  }
  out.push(buf.trim())
  return out
}

type CompareHeaderRoles = { table: number; code: number; name: number }

function detectCompareHeader(cells: string[]): CompareHeaderRoles | null {
  const roles: CompareHeaderRoles = { table: -1, code: -1, name: -1 }
  let found = false
  cells.forEach((cell, i) => {
    const k = toHalfWidth(cell).trim().toLowerCase().replace(/\s+/g, '')
    const role = COMPARE_HEADER_ROLES[k]
    if (role === 'table' && roles.table < 0) {
      roles.table = i
      found = true
    } else if (role === 'code' && roles.code < 0) {
      roles.code = i
      found = true
    } else if (role === 'name' && roles.name < 0) {
      roles.name = i
      found = true
    }
  })
  return found ? roles : null
}

function classifyCompareRow(cells: string[]): CompareRowIn {
  const row: CompareRowIn = { code: '' }
  for (const cell of cells) {
    const c = cell.trim()
    if (!c) continue
    if (!row.table && /^(official-)?\d{4}$/i.test(c)) row.table = c
    else if (!row.code && /^[A-Za-z][A-Za-z0-9_]*$/.test(c)) row.code = c
    else if (!row.name && hasCJK(c)) row.name = c
  }
  return row
}

function parseCompareCsv(text: string): CompareRowIn[] {
  const src = toHalfWidth(String(text ?? '').replace(/^\ufeff/, '').trim())
  const rows: CompareRowIn[] = []
  let roles: CompareHeaderRoles | null = null
  for (const raw of src.split('\n')) {
    const line = raw.replace(/\r$/, '')
    if (!line.trim()) continue
    const cells = splitCompareCsvLine(line)
    const header = detectCompareHeader(cells)
    if (header) {
      if (!roles) roles = header
      continue
    }
    const pick = (i: number) => (i >= 0 && i < cells.length ? cells[i].trim() : '')
    const row = roles
      ? { table: pick(roles.table), code: pick(roles.code), name: pick(roles.name) }
      : classifyCompareRow(cells)
    if (!String(row.code ?? '').trim() && !String(row.name ?? '').trim()) continue
    rows.push(row)
  }
  return rows
}

function compareOfficialTemplates(rows: CompareRowIn[]): OfficialCompareResult | null {
  const ours = new Map<string, { name: string; fields: Map<string, string> }>()
  const codeIndex = new Map<string, string[]>()
  OFFICIAL_TEMPLATES.forEach((tpl) => {
    const key = normalizeCompareTable(tpl.code)
    if (!key) return
    const fields = new Map<string, string>()
    tpl.columns.forEach((col) => {
      const code = normalizeCompareCode(col.key)
      if (!code) return
      fields.set(code, col.title)
      codeIndex.set(code, [...(codeIndex.get(code) ?? []), key])
    })
    ours.set(key, { name: tpl.name, fields })
  })

  const theirs = new Map<string, Map<string, string>>()
  rows.forEach((r) => {
    const code = normalizeCompareCode(r.code ?? '')
    if (!code) return
    let key = normalizeCompareTable(r.table ?? '')
    if (!key || !ours.has(key)) {
      const uniq = new Set(codeIndex.get(code) ?? [])
      key = uniq.size === 1 ? [...uniq][0] : ''
    }
    const bucket = theirs.get(key) ?? new Map<string, string>()
    bucket.set(code, String(r.name ?? '').trim())
    theirs.set(key, bucket)
  })
  if (theirs.size === 0) return null

  const keys = [...new Set([...ours.keys(), ...theirs.keys()])].sort()
  const tables: OfficialCompareTable[] = []
  const summary = { tables: 0, fields: 0, ok: 0, diff: 0 }
  keys.forEach((key) => {
    const ot = ours.get(key)
    const th = theirs.get(key)
    const group: OfficialCompareTable = {
      table: key,
      name: ot?.name ?? '',
      matched: [],
      nameDiff: [],
      missingInOur: [],
      extraInOurs: [],
    }
    if (ot) {
      ot.fields.forEach((ourTitle, code) => {
        if (!th || !th.has(code)) {
          group.extraInOurs.push({ table: key, code, name: ourTitle })
          return
        }
        const theirName = th.get(code) ?? ''
        const equiv = !normalizeCompareName(theirName) || normalizeCompareName(theirName) === normalizeCompareName(ourTitle)
        if (equiv) group.matched.push({ table: key, code, name: ourTitle })
        else group.nameDiff.push({ table: key, code, ourName: ourTitle, theirName })
      })
    }
    if (th) {
      th.forEach((theirName, code) => {
        if (ot && ot.fields.has(code)) return
        group.missingInOur.push({ table: key, code, name: theirName })
      })
    }
    if (group.matched.length + group.nameDiff.length + group.missingInOur.length + group.extraInOurs.length === 0) return
    const byCode = (a: { code: string }, b: { code: string }) => a.code.localeCompare(b.code)
    group.matched.sort(byCode)
    group.nameDiff.sort(byCode)
    group.missingInOur.sort(byCode)
    group.extraInOurs.sort(byCode)
    tables.push(group)
    summary.tables++
    summary.ok += group.matched.length
    summary.diff += group.nameDiff.length + group.missingInOur.length + group.extraInOurs.length
  })
  summary.fields = summary.ok + summary.diff
  return { summary, tables }
}

// 固定路径必须先于 /:id 注册
defineMock([
  {
    // 官方表样 ↔ 甲方盖章件逐字段比对（只读、不落库、不审计）；与后端 official_compare.go 规则一致，非法输入 400。
    method: 'POST',
    url: '/report-templates/official/compare',
    handler: ({ body }) => {
      const payload = (body ?? {}) as { csv?: string; rows?: CompareRowIn[] }
      const rows: CompareRowIn[] = [...(payload.rows ?? [])]
      const csv = String(payload.csv ?? '').trim()
      if (csv) rows.push(...parseCompareCsv(csv))
      const result = compareOfficialTemplates(rows)
      if (!result) mockError(400, '输入无法解析为可比对字段')
      return result
    },
  },
  // 只读聚合桩（工作台 / 粮情大屏共用 GET /reports/overview）：必须排在 /:id 之前，否则会被 :id 路由吞掉。
  {
    method: 'GET',
    url: '/reports/overview',
    handler: () => ({
      warehouses: 18,
      devices: 420,
      onlineDevices: 409,
      alarmsToday: 6,
      alarmsByLevel: { low: 3, medium: 2, high: 1, critical: 0 },
      stockTotal: 52400,
      avgGrainTemp: 22.3,
    }),
  },
  {
    method: 'GET',
    url: '/reports',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.title.toLowerCase().includes(kw) || x.kind.toLowerCase().includes(kw) || x.period.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/reports/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/reports',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as ReportForm
      const row: Report = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    // 生成报表：状态推进为 generated 并记录生成时间（请求体可空）。
    method: 'POST',
    url: '/reports/:id/generate',
    handler: ({ params }) => {
      const cur = find(params.id)
      const now = new Date().toISOString()
      const next: Report = { ...cur, status: 'generated', generatedAt: now, updatedAt: now }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'PUT',
    url: '/reports/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Report = { ...cur, ...(body as ReportForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/reports/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/reports',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/reports/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.title.toLowerCase().includes(kw) || x.kind.toLowerCase().includes(kw) || x.period.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.title, r.kind, r.period, r.status, r.generatedAt ?? ''].join(','))
      const content = `\uFEFF标题,类型,周期,状态,生成时间\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('report.export', `reports-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])
