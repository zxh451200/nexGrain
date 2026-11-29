import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Security, SecurityForm } from './api'

let items: Security[] = [
  {
    id: '1880000000000000001',
    name: '1 号仓点型感烟探测器',
    kind: '感烟探测器',
    location: '1 号平房仓',
    status: 'normal',
    createdAt: '2026-01-09T08:00:00.000Z',
    updatedAt: '2026-01-09T08:00:00.000Z',
  },
  {
    id: '1880000000000000002',
    name: '2 号仓点型感温探测器',
    kind: '感温探测器',
    location: '2 号浅圆仓',
    status: 'alarm',
    createdAt: '2026-02-14T09:30:00.000Z',
    updatedAt: '2026-02-14T09:35:00.000Z',
  },
  {
    id: '1880000000000000003',
    name: '中控室消防报警主机',
    kind: '消防报警主机',
    location: '中控室',
    status: 'normal',
    createdAt: '2026-03-05T10:15:00.000Z',
    updatedAt: '2026-03-05T10:15:00.000Z',
  },
  {
    id: '1880000000000000004',
    name: '3 号仓可燃气体探测器',
    kind: '可燃气体探测器',
    location: '3 号立筒仓',
    status: 'acked',
    createdAt: '2026-04-20T14:40:00.000Z',
    updatedAt: '2026-04-20T15:05:00.000Z',
  },
  {
    id: '1880000000000000005',
    name: '东库区手动火灾报警按钮',
    kind: '手动报警按钮',
    location: '东库区大门',
    status: 'closed',
    createdAt: '2026-05-27T11:25:00.000Z',
    updatedAt: '2026-05-27T12:10:00.000Z',
  },
  {
    id: '1880000000000000006',
    name: '库区周界声光警报器',
    kind: '声光警报器',
    location: '库区周界',
    status: 'normal',
    createdAt: '2026-06-30T08:45:00.000Z',
    updatedAt: '2026-06-30T08:45:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Security, b: Security) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/securities',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.name.toLowerCase().includes(kw) || x.kind.toLowerCase().includes(kw) || x.location.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 处置状态推进：仅接受 normal / alarm / acked / closed，非法状态返回 400（与后端 /securities/:id/status 一致）
    method: 'POST',
    url: '/securities/:id/status',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const status = String((body as { status?: string } | undefined)?.status ?? '')
      if (status !== 'normal' && status !== 'alarm' && status !== 'acked' && status !== 'closed') mockError(400, `非法的处置状态: ${status}`)
      const next: Security = { ...cur, status, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/securities/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/securities',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as SecurityForm
      const row: Security = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/securities/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Security = { ...cur, ...(body as SecurityForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/securities/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/securities',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
