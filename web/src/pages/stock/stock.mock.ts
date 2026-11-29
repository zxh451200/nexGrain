import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Stock, StockForm, LossSurplusInput, LossSurplusForm, LossSurplusRecord, LossSurplusResult, LossSurplusSpec } from './api'

let items: Stock[] = [
  {
    id: '1880000000000000001',
    warehouse: '1号仓',
    grainType: '小麦',
    quantity: 3200,
    unit: '吨',
    batchNo: 'PC-2026-0101',
    inDate: '2026-01-01',
    createdAt: '2026-01-01T08:00:00+08:00',
    updatedAt: '2026-01-01T08:00:00+08:00',
  },
  {
    id: '1880000000000000002',
    warehouse: '2号仓',
    grainType: '玉米',
    quantity: 1800.5,
    unit: '吨',
    batchNo: 'PC-2026-0215',
    inDate: '2026-02-15',
    createdAt: '2026-02-15T09:30:00+08:00',
    updatedAt: '2026-02-15T09:30:00+08:00',
  },
  {
    id: '1880000000000000003',
    warehouse: '3号仓',
    grainType: '稻谷',
    quantity: 2400,
    unit: '吨',
    batchNo: 'PC-2024-0812',
    inDate: '2024-08-12',
    createdAt: '2026-03-20T14:20:00+08:00',
    updatedAt: '2026-03-20T14:20:00+08:00',
  },
  {
    id: '1880000000000000004',
    warehouse: '4号仓',
    grainType: '小麦',
    quantity: 1500,
    unit: '吨',
    batchNo: 'PC-2021-0405',
    inDate: '2021-04-05',
    createdAt: '2026-04-05T09:00:00+08:00',
    updatedAt: '2026-04-05T09:00:00+08:00',
  },
  {
    id: '1880000000000000005',
    warehouse: '5号仓',
    grainType: '玉米',
    quantity: 900,
    unit: '吨',
    batchNo: 'PC-2020-0925',
    inDate: '2020-09-25',
    createdAt: '2026-05-18T09:45:00+08:00',
    updatedAt: '2026-05-18T09:45:00+08:00',
  },
  {
    id: '1880000000000000006',
    warehouse: '6号仓',
    grainType: '稻谷',
    quantity: 2100,
    unit: '吨',
    batchNo: 'PC-2025-1120',
    inDate: '2025-11-20',
    createdAt: '2026-06-30T16:00:00+08:00',
    updatedAt: '2026-06-30T16:00:00+08:00',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Stock, b: Stock) => b.id.localeCompare(a.id)

/** 解析入库时间（'YYYY-MM-DD' 按 UTC，与后端 time.Parse 一致）。 */
function parseDate(v: string): number {
  return new Date(v.length === 10 ? `${v}T00:00:00Z` : v.replace(' ', 'T')).getTime()
}

const SPEC_RATE_BANDS = [
  { label: '储存 6 个月以内', rate: 0.1, confirmed: false },
  { label: '储存 6 至 12 个月', rate: 0.15, confirmed: false },
  { label: '储存 12 至 24 个月', rate: 0.2, confirmed: false },
  { label: '储存 24 个月以上', rate: 0.3, confirmed: false },
]

const LOSS_SPEC: LossSurplusSpec = {
  source: '国粮仓规〔2025〕296 号《政策性粮食损耗溢余管理办法》（2026-01-01 施行）',
  formula: [
    '入库过程水分减量 = 入库数量 ×（入库水分 − 平仓水分）/（1 − 平仓水分）',
    '入库过程杂质减量 = 入库数量 ×（入库杂质 − 平仓杂质）/（1 − 平仓杂质）',
    '粮食平仓数量 = 入库数量 − 入库过程水杂减量',
    '储存过程水分减量 = 平仓数量 ×（平仓水分 − 出库水分）/（1 − 出库水分）',
    '粮食储存损耗 = 平仓数量 − 出库数量',
    '粮食储存损耗率 =（平仓数量 − 出库数量）/ 平仓数量 × 100%',
    '粮食储存溢余 = 出库数量 − 平仓数量',
    '保管自然损耗定额 = 平仓数量 × 保管定额自然损耗率',
  ],
  rateBands: SPEC_RATE_BANDS,
  signConvention: '损溢数量：损耗为正数、溢余为负数（与 2020 数据互通共享规范 1208 损溢单一致）',
  oilExcluded: '食用植物油不计水杂减（增）量（第十一条）；定量包装成品粮油原则上不计储存损耗和溢余（第三十一条）',
  disclaimer: '保管定额自然损耗率按《粮油仓储管理办法》《政府储备粮食仓储管理办法》及属地规定执行，本参考值待甲方 / 属地确认',
}

function r3(v: number) {
  return Math.round(v * 1000) / 1000
}

function wdelta(qty: number, a: number, b: number) {
  const den = 1 - b / 100
  return den === 0 ? 0 : (qty * (a - b)) / 100 / den
}

/** 与后端 ComputeLossSurplus 逐条一致（国粮仓规〔2025〕296 号第七至二十一条）。 */
function computeLossSurplus(input: LossSurplusInput): LossSurplusResult {
  const oil = !!input.isOil
  let inMoisture = oil ? 0 : wdelta(input.inQty, input.inMoisture, input.flatMoisture)
  if (inMoisture < 0) inMoisture = 0
  let inImpurity = oil ? 0 : wdelta(input.inQty, input.inImpurity, input.flatImpurity)
  if (inImpurity < 0) inImpurity = 0
  const inTotal = inMoisture + inImpurity
  const flatQty = r3(input.inQty - inTotal)
  const moistureNet = oil ? 0 : wdelta(flatQty, input.flatMoisture, input.outMoisture)
  let impurityNet = oil ? 0 : wdelta(flatQty, input.flatImpurity, input.outImpurity)
  if (input.outImpurity > input.flatImpurity) impurityNet = 0
  const waterNet = moistureNet + impurityNet
  const waterLoss = r3(waterNet >= 0 ? waterNet : 0)
  const waterGain = r3(waterNet < 0 ? -waterNet : 0)
  const diff = flatQty - input.outQty
  const quota = r3((flatQty * input.naturalLossRate) / 100)
  const r: LossSurplusResult = {
    inProcessMoistureLoss: r3(inMoisture),
    inProcessImpurityLoss: r3(inImpurity),
    inProcessWaterImpurityLoss: r3(inTotal),
    flatQty,
    storageMoistureNet: r3(moistureNet),
    storageImpurityNet: r3(impurityNet),
    storageWaterImpurityLoss: waterLoss,
    storageWaterImpurityGain: waterGain,
    storageLoss: 0,
    storageLossRate: flatQty > 0 ? r3((diff / flatQty) * 100) : 0,
    naturalLoss: 0,
    naturalLossQuota: quota,
    reasonableLoss: 0,
    excessLoss: 0,
    storageSurplus: 0,
    reasonableSurplus: 0,
    excessSurplus: 0,
    verdict: 'balanced',
    lossClause: '',
    surplusClause: '',
  }
  if (diff > 0) {
    r.verdict = 'loss'
    r.storageLoss = r3(diff)
    if (diff <= waterLoss) {
      r.lossClause = '一'
      r.reasonableLoss = r.storageLoss
    } else if (waterGain > 0) {
      r.lossClause = '三'
      r.naturalLoss = r.storageLoss
      if (r.naturalLoss <= quota) {
        r.reasonableLoss = r.storageLoss
      } else {
        r.reasonableLoss = quota
        r.excessLoss = r3(diff - quota)
      }
    } else {
      r.lossClause = '二'
      r.naturalLoss = r3(diff - waterLoss)
      if (r.naturalLoss <= quota) {
        r.reasonableLoss = r.storageLoss
      } else {
        r.reasonableLoss = r3(waterLoss + quota)
        r.excessLoss = r3(diff - waterLoss - quota)
      }
    }
  } else if (diff < 0) {
    r.verdict = 'surplus'
    r.storageSurplus = r3(-diff)
    if (waterLoss > 0) {
      r.surplusClause = '三'
      r.excessSurplus = r.storageSurplus
    } else if (r.storageSurplus <= waterGain) {
      r.surplusClause = '一'
      r.reasonableSurplus = r.storageSurplus
    } else {
      r.surplusClause = '二'
      r.reasonableSurplus = waterGain
      r.excessSurplus = r3(r.storageSurplus - waterGain)
    }
  }
  return r
}

function toLossRecord(f: LossSurplusForm): LossSurplusRecord {
  const r = computeLossSurplus(f)
  const now = new Date().toISOString()
  return {
    id: genId(),
    warehouse: f.warehouse,
    positionCode: f.positionCode,
    batchNo: f.batchNo,
    grainType: f.grainType,
    bizDate: f.bizDate,
    inQty: f.inQty,
    outQty: f.outQty,
    flatQty: r.flatQty,
    waterImpurityLoss: r.storageWaterImpurityLoss,
    waterImpurityGain: r.storageWaterImpurityGain,
    storageLoss: r.storageLoss,
    storageLossRate: r.storageLossRate,
    reasonableLoss: r.reasonableLoss,
    excessLoss: r.excessLoss,
    storageSurplus: r.storageSurplus,
    reasonableSurplus: r.reasonableSurplus,
    excessSurplus: r.excessSurplus,
    verdict: r.verdict,
    reason: f.reason,
    status: 'confirmed',
    createdAt: now,
    updatedAt: now,
  }
}

let lossRecords: LossSurplusRecord[] = [
  toLossRecord({ warehouse: '1号仓', positionCode: '1101000001', batchNo: 'PC-2026-0101', grainType: '小麦', bizDate: '2026-01-01', reason: '出清核算', isOil: false, inQty: 1000000, inMoisture: 14, inImpurity: 1.5, flatMoisture: 12.5, flatImpurity: 1.0, outMoisture: 11.5, outImpurity: 1.0, outQty: 970000, naturalLossRate: 0.2 }),
  toLossRecord({ warehouse: '2号仓', positionCode: '1101000002', batchNo: 'PC-2026-0215', grainType: '玉米', bizDate: '2026-02-15', reason: '出清核算', isOil: false, inQty: 500000, inMoisture: 14.5, inImpurity: 1.0, flatMoisture: 13, flatImpurity: 1.0, outMoisture: 13.5, outImpurity: 1.0, outQty: 506000, naturalLossRate: 0.2 }),
]

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/stocks',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.warehouse.toLowerCase().includes(kw) || x.grainType.toLowerCase().includes(kw) || x.unit.toLowerCase().includes(kw) || x.batchNo.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  // 储存损耗溢余核算（国粮仓规〔2025〕296 号）：静态路径必须先于 /:id 注册，否则被 /stocks/:id 吞掉。
  {
    method: 'GET',
    url: '/stocks/loss-surplus/spec',
    handler: () => LOSS_SPEC,
  },
  {
    method: 'POST',
    url: '/stocks/loss-surplus/preview',
    handler: ({ body }) => computeLossSurplus(body as LossSurplusInput),
  },
  {
    method: 'GET',
    url: '/stocks/loss-surplus',
    handler: ({ query }) => {
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? lossRecords.filter((x) => x.warehouse.toLowerCase().includes(kw) || x.batchNo.toLowerCase().includes(kw))
        : lossRecords.slice()
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    method: 'POST',
    url: '/stocks/loss-surplus',
    handler: ({ body }) => {
      const row = toLossRecord(body as LossSurplusForm)
      lossRecords = [row, ...lossRecords]
      return row
    },
  },
  {
    method: 'DELETE',
    url: '/stocks/loss-surplus/:id',
    handler: ({ params }) => {
      lossRecords = lossRecords.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    // 保管生命周期：按入库时间算储存年限，>3 年视为超期需轮换（只读，不落库）
    method: 'GET',
    url: '/stocks/:id/lifecycle',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (!cur.inDate) return { years: 0, overdue: false }
      const t = parseDate(cur.inDate)
      if (Number.isNaN(t)) return { years: 0, overdue: false }
      let years = Math.floor((Date.now() - t) / (24 * 3600 * 1000 * 365))
      if (years < 0) years = 0
      return { years, overdue: years > 3 }
    },
  },
  { method: 'GET', url: '/stocks/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/stocks',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as StockForm
      const row: Stock = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/stocks/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Stock = { ...cur, ...(body as StockForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/stocks/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/stocks',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/stocks/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.warehouse.toLowerCase().includes(kw) || x.grainType.toLowerCase().includes(kw) || x.unit.toLowerCase().includes(kw) || x.batchNo.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.warehouse, r.grainType, r.quantity, r.unit, r.batchNo, r.inDate ?? ''].join(','))
      const content = `\uFEFF仓房,粮种,数量,单位,批次号,入库日期\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('stock.export', `stocks-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])