import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Energy, EnergyForm, EnergySummary } from './api'

const T = '2026-01-05T10:00:00.000Z'

// 与后端 carbon.go 一致的示例因子（tCO₂e / 归一单位）与归一单位。
const KINDS = ['electricity', 'water', 'gas', 'steam', 'diesel'] as const
const FACTOR: Record<string, number> = { electricity: 0.0005703, water: 0.000344, gas: 0.0021622, steam: 0.3, diesel: 0.00266 }
const UNIT: Record<string, string> = { electricity: 'kW·h', water: 't', gas: 'm³', steam: 't', diesel: 'L' }
// 各仓房储粮量（t），用于「单位储粮能耗」。
const STOCK: Record<string, number> = { '1号平房仓': 8200, '2号浅圆仓': 5400, '3号立筒仓': 3600 }
const STOCK_TOTAL = Object.values(STOCK).reduce((sum, v) => sum + v, 0)

const round = (v: number, digits: number) => {
  const p = 10 ** digits
  return Math.round(v * p) / p
}

const row = (
  id: string,
  warehouse: string,
  meter: string,
  kind: string,
  value: number,
  periodStart: string,
  periodEnd: string,
  cost: number | null,
  remark = '',
): Energy => ({ id, warehouse, meter, kind, value, unit: UNIT[kind] ?? '', periodStart, periodEnd, cost, remark, createdAt: T, updatedAt: T })

let items: Energy[] = [
  row('1880000000000000101', '1号平房仓', '电表 A-01', 'electricity', 12800, '2026-01-01', '2026-01-31', 8960, '冬季机械通风'),
  row('1880000000000000102', '2号浅圆仓', '电表 A-02', 'electricity', 9600, '2026-01-01', '2026-01-31', 6720),
  row('1880000000000000103', '1号平房仓', '气表 G-01', 'gas', 420, '2026-01-01', '2026-01-31', 1260, '粮食烘干用气'),
  row('1880000000000000104', '3号立筒仓', '水表 W-01', 'water', 36, '2026-01-01', '2026-01-31', 180),
  row('1880000000000000105', '3号立筒仓', '油表 D-01', 'diesel', 800, '2026-01-01', '2026-01-31', 6400, '移动式输送机用油'),
  row('1880000000000000106', '2号浅圆仓', '蒸汽表 S-01', 'steam', 12, '2026-02-01', '2026-02-28', 3600),
  row('1880000000000000107', '1号平房仓', '电表 A-01', 'electricity', 10400, '2026-02-01', '2026-02-28', 7280),
  row('1880000000000000108', '2号浅圆仓', '电表 A-02', 'electricity', 11200, '2026-02-01', '2026-02-28', 7840),
  row('1880000000000000109', '1号平房仓', '电表 A-01', 'electricity', 15600, '2026-03-01', '2026-03-31', 10920, '春季内环流控温'),
  row('1880000000000000110', '2号浅圆仓', '气表 G-02', 'gas', 380, '2026-03-01', '2026-03-31', 1140),
  row('1880000000000000111', '1号平房仓', '水表 W-02', 'water', 42, '2026-03-01', '2026-03-31', 210, '熏蒸后清扫用水'),
  row('1880000000000000112', '1号平房仓', '蒸汽表 S-01', 'steam', 9, '2026-04-01', '2026-04-30', 2700),
  row('1880000000000000113', '3号立筒仓', '电表 A-03', 'electricity', 8800, '2026-04-01', '2026-04-30', 6160),
  row('1880000000000000114', '2号浅圆仓', '油表 D-02', 'diesel', 620, '2026-05-01', '2026-05-31', 4960),
  row('1880000000000000115', '1号平房仓', '电表 A-01', 'electricity', 13200, '2026-05-01', '2026-05-31', 9240, '夏季控温通风'),
  row('1880000000000000116', '2号浅圆仓', '电表 A-02', 'electricity', 10200, '2026-06-01', '2026-06-30', 7140),
  row('1880000000000000117', '1号平房仓', '水表 W-02', 'water', 28, '2026-06-01', '2026-06-30', 140),
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Energy, b: Energy) => b.id.localeCompare(a.id)

/** 按同一套规则过滤（keyword + kind + warehouse + 日期范围），列表与导出共用。 */
function filterRows(query: Record<string, unknown>) {
  let rows = items.slice()
  const kw = String(query.keyword ?? '').trim().toLowerCase()
  if (kw) rows = rows.filter((x) => x.warehouse.toLowerCase().includes(kw) || x.meter.toLowerCase().includes(kw) || x.remark.toLowerCase().includes(kw))
  const kind = String(query.kind ?? '').trim()
  if (kind) rows = rows.filter((x) => x.kind === kind)
  const warehouse = String(query.warehouse ?? '').trim()
  if (warehouse) rows = rows.filter((x) => x.warehouse === warehouse)
  const from = String(query.from ?? '').trim()
  if (from) rows = rows.filter((x) => (x.periodStart ?? '') >= from)
  const to = String(query.to ?? '').trim()
  if (to) rows = rows.filter((x) => (x.periodStart ?? '') <= to)
  return rows
}

/** 与后端 summarize 同构的汇总（仅用于 mock 展示）。 */
function summarize(rows: Energy[], warehouse: string): EnergySummary {
  const totals = KINDS.map((kind) => {
    const rs = rows.filter((r) => r.kind === kind)
    const value = rs.reduce((s, r) => s + r.value, 0)
    const cost = rs.reduce((s, r) => s + (r.cost ?? 0), 0)
    return { kind, unit: UNIT[kind], value: round(value, 4), cost: round(cost, 2), co2e: round(value * FACTOR[kind], 4) }
  }).filter((x) => x.value !== 0)

  const co2eTotal = round(totals.reduce((s, x) => s + x.co2e, 0), 4)

  const byWarehouse = Object.entries(
    rows.reduce<Record<string, { value: number; co2e: number }>>((acc, r) => {
      const cur = (acc[r.warehouse] ??= { value: 0, co2e: 0 })
      cur.value += r.value
      cur.co2e += r.value * (FACTOR[r.kind] ?? 0)
      return acc
    }, {}),
  )
    .map(([name, v]) => ({ warehouse: name, value: round(v.value, 4), co2e: round(v.co2e, 4) }))
    .sort((a, b) => b.co2e - a.co2e || a.warehouse.localeCompare(b.warehouse))

  const months = Array.from(new Set(rows.map((r) => (r.periodStart ?? r.periodEnd ?? '').slice(0, 7)).filter(Boolean))).sort()
  const trend = months.map((period) => {
    const rs = rows.filter((r) => (r.periodStart ?? r.periodEnd ?? '').slice(0, 7) === period)
    const value = rs.reduce((s, r) => s + r.value, 0)
    return { period, value: round(value, 4), co2e: round(rs.reduce((s, r) => s + r.value * (FACTOR[r.kind] ?? 0), 0), 4) }
  })

  const stock = warehouse ? STOCK[warehouse] ?? 0 : STOCK_TOTAL
  const electricity = totals.find((x) => x.kind === 'electricity')?.value ?? 0
  return {
    totals,
    co2eTotal,
    byWarehouse,
    trend,
    stockAmount: stock,
    energyPerStock: stock > 0 ? round(electricity / stock, 4) : 0,
  }
}

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/energies/summary',
    handler: ({ query }) => summarize(filterRows(query), String(query.warehouse ?? '').trim()),
  },
  {
    method: 'GET',
    url: '/energies',
    handler: ({ query }) => {
      const rows = filterRows(query).sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/energies/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/energies',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as EnergyForm
      const created: Energy = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [created, ...items]
      return created
    },
  },
  {
    method: 'PUT',
    url: '/energies/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Energy = { ...cur, ...(body as EnergyForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/energies/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/energies',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',').filter(Boolean)
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/energies/export-async',
    handler: ({ query, body }) => {
      const merged = { ...query, ...((body as Record<string, unknown> | undefined) ?? {}) }
      const rows = filterRows(merged).sort(order)
      const lines = rows.map((r) => [r.warehouse, r.meter, r.kind, r.value, r.unit, r.periodStart ?? '', r.periodEnd ?? '', r.cost ?? '', r.remark].join(','))
      const content = `\uFEFF仓房,计量点,能耗类型,用量,单位,开始日期,结束日期,费用,备注\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('energy.export', `energies-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])
