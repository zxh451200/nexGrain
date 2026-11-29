import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Stockio, StockioForm } from './api'

// 出入库 / 轮换作业样例：覆盖 入库 / 出库 / 轮换 / 倒仓 四种类型与 草稿 / 已完成 / 已作废 三种状态。
let items: Stockio[] = [
  {
    id: '1880000000000000001',
    warehouse: '1号平房仓',
    variety: '小麦',
    kind: 'in',
    qty: 1200,
    unit: '吨',
    docNo: 'RK-2026-0001',
    counterparty: '中储粮 XX 直属库',
    planAt: '2026-03-05T01:00:00.000Z',
    occurredAt: '2026-03-05T02:30:00.000Z',
    status: 'done',
    operator: '张建国',
    remark: '新粮轮入，容重与水分检验合格',
    createdAt: '2026-03-01T00:20:00.000Z',
    updatedAt: '2026-03-05T02:30:00.000Z',
  },
  {
    id: '1880000000000000002',
    warehouse: '2号平房仓',
    variety: '玉米',
    kind: 'out',
    qty: 800,
    unit: '吨',
    docNo: 'CK-2026-0002',
    counterparty: 'XX 饲料有限公司',
    planAt: '2026-03-18T01:00:00.000Z',
    occurredAt: '2026-03-18T03:10:00.000Z',
    status: 'done',
    operator: '李秀兰',
    remark: '定向销售出库，检斤检质无误',
    createdAt: '2026-03-10T02:00:00.000Z',
    updatedAt: '2026-03-18T03:10:00.000Z',
  },
  {
    id: '1880000000000000003',
    warehouse: '3号浅圆仓',
    variety: '稻谷',
    kind: 'rotate',
    qty: 1500,
    unit: '吨',
    docNo: 'LH-2026-0003',
    counterparty: '本库轮换',
    planAt: '2026-04-06T01:00:00.000Z',
    occurredAt: null,
    status: 'draft',
    operator: '王志强',
    remark: '储备粮轮换，待空仓腾并后执行',
    createdAt: '2026-04-01T01:00:00.000Z',
    updatedAt: '2026-04-01T01:00:00.000Z',
  },
  {
    id: '1880000000000000004',
    warehouse: '1号平房仓',
    variety: '小麦',
    kind: 'transfer',
    qty: 600,
    unit: '吨',
    docNo: 'DC-2026-0004',
    counterparty: '本库倒仓',
    planAt: '2026-05-12T01:00:00.000Z',
    occurredAt: null,
    status: 'draft',
    operator: '刘海燕',
    remark: '为机械通风作业腾退仓房，倒仓至 3 号仓',
    createdAt: '2026-05-06T02:00:00.000Z',
    updatedAt: '2026-05-06T02:00:00.000Z',
  },
  {
    id: '1880000000000000005',
    warehouse: '4号立筒仓',
    variety: '玉米',
    kind: 'in',
    qty: 950,
    unit: '吨',
    docNo: 'RK-2026-0005',
    counterparty: 'XX 粮油贸易公司',
    planAt: '2026-05-28T01:00:00.000Z',
    occurredAt: null,
    status: 'canceled',
    operator: '赵敏',
    remark: '对方车皮计划取消，单据作废',
    createdAt: '2026-05-20T02:00:00.000Z',
    updatedAt: '2026-05-26T02:00:00.000Z',
  },
  {
    id: '1880000000000000006',
    warehouse: '2号平房仓',
    variety: '稻谷',
    kind: 'out',
    qty: 700,
    unit: '吨',
    docNo: 'CK-2026-0006',
    counterparty: 'XX 米业有限公司',
    planAt: '2026-06-15T01:00:00.000Z',
    occurredAt: null,
    status: 'draft',
    operator: '陈国强',
    remark: '加工用粮出库，待磅单回传后确认',
    createdAt: '2026-06-08T02:00:00.000Z',
    updatedAt: '2026-06-08T02:00:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, '出入库单不存在')
const order = (a: Stockio, b: Stockio) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/stockios',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) {
        rows = rows.filter(
          (x) =>
            x.warehouse.toLowerCase().includes(kw) ||
            x.variety.toLowerCase().includes(kw) ||
            x.docNo.toLowerCase().includes(kw) ||
            x.counterparty.toLowerCase().includes(kw) ||
            x.operator.toLowerCase().includes(kw),
        )
      }
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 确认：草稿 -> 已完成（完成时补写实际发生时间），契约与真实后端一致
    method: 'POST',
    url: '/stockios/:id/confirm',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (cur.status !== 'draft') mockError(400, '仅草稿可确认 / 作废')
      const now = new Date().toISOString()
      const next: Stockio = { ...cur, status: 'done', occurredAt: cur.occurredAt ?? now, updatedAt: now }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    // 作废：草稿 -> 已作废（终态），契约与真实后端一致
    method: 'POST',
    url: '/stockios/:id/cancel',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (cur.status !== 'draft') mockError(400, '仅草稿可确认 / 作废')
      const next: Stockio = { ...cur, status: 'canceled', updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/stockios/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/stockios',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as StockioForm
      const row: Stockio = { ...f, status: 'draft', id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/stockios/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Stockio = { ...cur, ...(body as StockioForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/stockios/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/stockios',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
