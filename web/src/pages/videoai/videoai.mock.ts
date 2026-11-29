import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Videoai, VideoaiForm } from './api'

let items: Videoai[] = [
  {
    id: '1880000000000000001',
    channel: '1 号仓东侧',
    behavior: '烟火识别',
    level: '高',
    occurredAt: '2026-03-10T03:20:00.000Z',
    status: 'pending',
    createdAt: '2026-03-10T03:21:00.000Z',
    updatedAt: '2026-03-10T03:21:00.000Z',
  },
  {
    id: '1880000000000000002',
    channel: '2 号仓西门',
    behavior: '未戴安全帽',
    level: '中',
    occurredAt: '2026-04-02T08:45:00.000Z',
    status: 'confirmed',
    createdAt: '2026-04-02T08:46:00.000Z',
    updatedAt: '2026-04-02T09:05:00.000Z',
  },
  {
    id: '1880000000000000003',
    channel: '库区周界-南',
    behavior: '人员越界',
    level: '高',
    occurredAt: '2026-04-18T23:10:00.000Z',
    status: 'confirmed',
    createdAt: '2026-04-18T23:11:00.000Z',
    updatedAt: '2026-04-18T23:30:00.000Z',
  },
  {
    id: '1880000000000000004',
    channel: '3 号仓作业面',
    behavior: '明火识别',
    level: '高',
    occurredAt: '2026-05-06T13:25:00.000Z',
    status: 'ignored',
    createdAt: '2026-05-06T13:26:00.000Z',
    updatedAt: '2026-05-06T13:40:00.000Z',
  },
  {
    id: '1880000000000000005',
    channel: '库区主干道',
    behavior: '人员聚集',
    level: '低',
    occurredAt: '2026-06-15T10:05:00.000Z',
    status: 'pending',
    createdAt: '2026-06-15T10:06:00.000Z',
    updatedAt: '2026-06-15T10:06:00.000Z',
  },
  {
    id: '1880000000000000006',
    channel: '4 号仓作业面',
    behavior: '人员跌倒',
    level: '中',
    occurredAt: '2026-07-09T16:40:00.000Z',
    status: 'ignored',
    createdAt: '2026-07-09T16:41:00.000Z',
    updatedAt: '2026-07-09T17:00:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Videoai, b: Videoai) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/videoais',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.channel.toLowerCase().includes(kw) || x.behavior.toLowerCase().includes(kw) || x.level.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 处置状态推进：仅接受 pending / confirmed / ignored，非法状态返回 400（与后端 /videoais/:id/status 一致）
    method: 'POST',
    url: '/videoais/:id/status',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const status = String((body as { status?: string } | undefined)?.status ?? '')
      if (status !== 'pending' && status !== 'confirmed' && status !== 'ignored') mockError(400, `非法的处置状态: ${status}`)
      const next: Videoai = { ...cur, status, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/videoais/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/videoais',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as VideoaiForm
      const row: Videoai = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/videoais/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Videoai = { ...cur, ...(body as VideoaiForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/videoais/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/videoais',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
