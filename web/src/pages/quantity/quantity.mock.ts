import { defineMock, genId, mockError } from '@/framework/request/mock'
import { DEFAULT_TOLERANCE, compareQuantities, type Quantity, type QuantityForm } from './api'

let items: Quantity[] = [
  {
    id: '1880000000000000001',
    warehouse: '1号仓',
    bookQty: 1200,
    measuredQty: 1200,
    deviation: 0,
    status: 'normal',
    createdAt: '2026-01-08T09:00:00+08:00',
    updatedAt: '2026-01-08T09:00:00+08:00',
  },
  {
    id: '1880000000000000002',
    warehouse: '2号仓',
    bookQty: 860,
    measuredQty: 873,
    deviation: 13,
    status: 'normal',
    createdAt: '2026-02-19T15:30:00+08:00',
    updatedAt: '2026-02-19T15:30:00+08:00',
  },
  {
    id: '1880000000000000003',
    warehouse: '3号仓',
    bookQty: 950,
    measuredQty: 922,
    deviation: -28,
    status: 'abnormal',
    createdAt: '2026-03-27T11:05:00+08:00',
    updatedAt: '2026-03-27T11:05:00+08:00',
  },
  {
    id: '1880000000000000004',
    warehouse: '4号仓',
    bookQty: 1500,
    measuredQty: 1500,
    deviation: 0,
    status: 'normal',
    createdAt: '2026-05-14T08:20:00+08:00',
    updatedAt: '2026-05-14T08:20:00+08:00',
  },
  {
    id: '1880000000000000005',
    warehouse: '5号仓',
    bookQty: 640,
    measuredQty: 652,
    deviation: 12,
    status: 'normal',
    createdAt: '2026-07-30T17:40:00+08:00',
    updatedAt: '2026-07-30T17:40:00+08:00',
  },
  {
    id: '1880000000000000006',
    warehouse: '6号仓',
    bookQty: 1100,
    measuredQty: 1068,
    deviation: -32,
    status: 'abnormal',
    createdAt: '2026-09-15T13:10:00+08:00',
    updatedAt: '2026-09-15T13:10:00+08:00',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Quantity, b: Quantity) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/quantities',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.warehouse.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 账实比对：按 偏差=实测-账面、|偏差|/账面>容差 判超限，回写偏差与状态
    method: 'POST',
    url: '/quantities/:id/check',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const raw = (body as { tolerance?: unknown } | undefined)?.tolerance
      if (raw !== undefined && raw !== null && typeof raw !== 'number') {
        return mockError(400, '容差必须为数字')
      }
      const tolerance = typeof raw === 'number' && raw > 0 ? raw : DEFAULT_TOLERANCE
      const { deviation, abnormal } = compareQuantities(cur.bookQty, cur.measuredQty, tolerance)
      const next: Quantity = {
        ...cur,
        deviation,
        status: abnormal ? 'abnormal' : 'normal',
        updatedAt: new Date().toISOString(),
      }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/quantities/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/quantities',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as QuantityForm
      const row: Quantity = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/quantities/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Quantity = { ...cur, ...(body as QuantityForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/quantities/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/quantities',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])