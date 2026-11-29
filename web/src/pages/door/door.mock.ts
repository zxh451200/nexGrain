import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Door, DoorForm } from './api'

let items: Door[] = [
  {
    id: '1880000000000000001',
    warehouse: '1 号平房仓',
    doorNo: 'M01',
    eventType: '非工作时间开启',
    occurredAt: '2026-03-04T22:15:00.000Z',
    status: 'open',
    createdAt: '2026-03-04T22:16:00.000Z',
    updatedAt: '2026-03-04T22:16:00.000Z',
  },
  {
    id: '1880000000000000002',
    warehouse: '2 号浅圆仓',
    doorNo: 'M02',
    eventType: '仓门未按时关闭',
    occurredAt: '2026-03-15T06:30:00.000Z',
    status: 'acked',
    createdAt: '2026-03-15T06:31:00.000Z',
    updatedAt: '2026-03-15T07:05:00.000Z',
  },
  {
    id: '1880000000000000003',
    warehouse: '3 号立筒仓',
    doorNo: 'M03',
    eventType: '门磁触发',
    occurredAt: '2026-04-12T14:05:00.000Z',
    status: 'closed',
    createdAt: '2026-04-12T14:06:00.000Z',
    updatedAt: '2026-04-12T15:20:00.000Z',
  },
  {
    id: '1880000000000000004',
    warehouse: '4 号平房仓',
    doorNo: 'M04',
    eventType: '强行开锁告警',
    occurredAt: '2026-05-20T09:50:00.000Z',
    status: 'open',
    createdAt: '2026-05-20T09:51:00.000Z',
    updatedAt: '2026-05-20T09:51:00.000Z',
  },
  {
    id: '1880000000000000005',
    warehouse: '5 号楼房仓',
    doorNo: 'M05',
    eventType: '仓门长时间敞开',
    occurredAt: '2026-06-08T11:20:00.000Z',
    status: 'acked',
    createdAt: '2026-06-08T11:21:00.000Z',
    updatedAt: '2026-06-08T11:48:00.000Z',
  },
  {
    id: '1880000000000000006',
    warehouse: '6 号浅圆仓',
    doorNo: 'M06',
    eventType: '非授权时段进入',
    occurredAt: '2026-07-01T19:35:00.000Z',
    status: 'closed',
    createdAt: '2026-07-01T19:36:00.000Z',
    updatedAt: '2026-07-01T20:10:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Door, b: Door) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/doors',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.warehouse.toLowerCase().includes(kw) || x.doorNo.toLowerCase().includes(kw) || x.eventType.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 处置状态推进：仅接受 open / acked / closed，非法状态返回 400（与后端 /doors/:id/status 一致）
    method: 'POST',
    url: '/doors/:id/status',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const status = String((body as { status?: string } | undefined)?.status ?? '')
      if (status !== 'open' && status !== 'acked' && status !== 'closed') mockError(400, `非法的处置状态: ${status}`)
      const next: Door = { ...cur, status, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/doors/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/doors',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as DoorForm
      const row: Door = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/doors/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Door = { ...cur, ...(body as DoorForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/doors/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/doors',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
