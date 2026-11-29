import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Duty, DutyForm } from './api'

// 值班交接班样例：覆盖 已交接 / 待交接，时间落在 2026 年内不同时刻。
let items: Duty[] = [
  { id: '1880000000000000001', shift: '白班', keeper: '张建国', handoverAt: '2026-02-05T08:30:00.000Z', note: '1号平房仓粮温正常，东区消防通道已清障', createdAt: '2026-02-05T00:10:00.000Z', updatedAt: '2026-02-05T08:30:00.000Z' },
  { id: '1880000000000000002', shift: '夜班', keeper: '李秀兰', handoverAt: '2026-02-06T20:30:00.000Z', note: '夜间巡查正常，2号浅圆仓通风窗已关闭', createdAt: '2026-02-06T12:05:00.000Z', updatedAt: '2026-02-06T20:30:00.000Z' },
  { id: '1880000000000000003', shift: '中班', keeper: '王志强', handoverAt: null, note: '3号输送机皮带待更换，检修未完成（遗留问题）', createdAt: '2026-03-18T08:00:00.000Z', updatedAt: '2026-03-18T08:00:00.000Z' },
  { id: '1880000000000000004', shift: '白班', keeper: '赵敏', handoverAt: '2026-04-22T08:35:00.000Z', note: '完成 4号仓密闭检查，发现一处密封条老化已报修', createdAt: '2026-04-22T00:15:00.000Z', updatedAt: '2026-04-22T08:35:00.000Z' },
  { id: '1880000000000000005', shift: '夜班', keeper: '陈国强', handoverAt: '2026-05-09T20:25:00.000Z', note: '夜间无明显异常，做好防汛值班与门禁管理', createdAt: '2026-05-09T12:10:00.000Z', updatedAt: '2026-05-09T20:25:00.000Z' },
  { id: '1880000000000000006', shift: '中班', keeper: '刘海燕', handoverAt: '2026-06-15T16:40:00.000Z', note: '交接消防器材检查记录，灭火器压力正常', createdAt: '2026-06-15T08:00:00.000Z', updatedAt: '2026-06-15T16:40:00.000Z' },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, '值班记录不存在')
const order = (a: Duty, b: Duty) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/duties',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.shift.toLowerCase().includes(kw) || x.keeper.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    method: 'POST',
    url: '/duties/:id/handover',
    handler: ({ params }) => {
      const cur = find(params.id)
      const next: Duty = { ...cur, handoverAt: new Date().toISOString(), updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/duties/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/duties',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as DutyForm
      const row: Duty = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/duties/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Duty = { ...cur, ...(body as DutyForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/duties/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/duties',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/duties/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.shift.toLowerCase().includes(kw) || x.keeper.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.shift, r.keeper, r.handoverAt ?? '', r.note].join(','))
      const content = `\uFEFF班次,值班人,交接时间,备注\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('duty.export', `duties-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])
