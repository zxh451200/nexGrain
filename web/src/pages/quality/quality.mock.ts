import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import { DISPOSITIONS, isDisposed, type Disposition, type Quality, type QualityForm } from './api'

let items: Quality[] = [
  {
    id: '1880000000000000001',
    sampleNo: 'QY-2026-0001',
    grainType: '小麦',
    moisture: 12.6,
    grade: '一等',
    result: 'qualified',
    sampledAt: '2026-01-12',
    createdAt: '2026-01-12T09:15:00+08:00',
    updatedAt: '2026-01-12T10:02:00+08:00',
  },
  {
    id: '1880000000000000002',
    sampleNo: 'QY-2026-0002',
    grainType: '玉米',
    moisture: 14.8,
    grade: '二等',
    result: '水分超标，建议降等收购',
    sampledAt: '2026-03-04',
    createdAt: '2026-03-04T14:20:00+08:00',
    updatedAt: '2026-03-04T14:20:00+08:00',
  },
  {
    id: '1880000000000000003',
    sampleNo: 'QY-2026-0003',
    grainType: '稻谷',
    moisture: 13.2,
    grade: '一等',
    result: 'degraded',
    sampledAt: '2026-04-18',
    createdAt: '2026-04-18T08:40:00+08:00',
    updatedAt: '2026-04-18T11:05:00+08:00',
  },
  {
    id: '1880000000000000004',
    sampleNo: 'QY-2026-0004',
    grainType: '小麦',
    moisture: 15.9,
    grade: '等外',
    result: '杂质与水分双超标，建议拒收',
    sampledAt: '2026-06-09',
    createdAt: '2026-06-09T16:10:00+08:00',
    updatedAt: '2026-06-09T16:10:00+08:00',
  },
  {
    id: '1880000000000000005',
    sampleNo: 'QY-2026-0005',
    grainType: '玉米',
    moisture: 13.8,
    grade: '一等',
    result: 'qualified',
    sampledAt: '2026-07-21',
    createdAt: '2026-07-21T10:35:00+08:00',
    updatedAt: '2026-07-21T12:00:00+08:00',
  },
  {
    id: '1880000000000000006',
    sampleNo: 'QY-2026-0006',
    grainType: '稻谷',
    moisture: 14.5,
    grade: '三等',
    result: 'rejected',
    sampledAt: '2026-09-02',
    createdAt: '2026-09-02T07:55:00+08:00',
    updatedAt: '2026-09-02T09:30:00+08:00',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Quality, b: Quality) => b.id.localeCompare(a.id)

// 处置留痕链：按质检单 id 串接，任一版本改动都会断链（与后端 edoc 语义一致）。
const seals = new Map<string, { hash: string; prev: string; version: number }>()

/** 生成 64 位十六进制摘要（模拟 SHA-256，仅用于演示链式留痕）。 */
function pseudoHash(input: string): string {
  let h1 = 0x811c9dc5
  let h2 = 0x01000193
  for (let i = 0; i < input.length; i++) {
    const c = input.charCodeAt(i)
    h1 = Math.imul(h1 ^ c, 0x01000193) >>> 0
    h2 = (Math.imul(h2, 31) + c) >>> 0
  }
  const part = h1.toString(16).padStart(8, '0') + h2.toString(16).padStart(8, '0')
  return part.repeat(4)
}

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/qualities',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.sampleNo.toLowerCase().includes(kw) || x.grainType.toLowerCase().includes(kw) || x.grade.toLowerCase().includes(kw) || x.result.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 不合格处置：写回结论并落一条防篡改留痕（不可重复处置）
    method: 'POST',
    url: '/qualities/:id/dispose',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const disposition = String((body as { disposition?: string } | undefined)?.disposition ?? '').trim()
      if (!(DISPOSITIONS as readonly string[]).includes(disposition)) {
        return mockError(400, `非法的质检处置：${disposition || '(空)'}`)
      }
      if (isDisposed(cur.result)) return mockError(400, '该记录已处置，不能重复处置')
      const prev = seals.get(cur.id)
      const version = (prev?.version ?? 0) + 1
      const prevHash = prev?.hash ?? ''
      const payload = JSON.stringify({ qualityId: cur.id, sampleNo: cur.sampleNo, grainType: cur.grainType, grade: cur.grade, disposition })
      const seal = { hash: pseudoHash(prevHash + payload), prev: prevHash, version }
      seals.set(cur.id, seal)
      const next: Quality = { ...cur, result: disposition as Disposition, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return { quality: next, seal }
    },
  },
  { method: 'GET', url: '/qualities/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/qualities',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as QualityForm
      const row: Quality = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/qualities/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Quality = { ...cur, ...(body as QualityForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/qualities/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/qualities',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/qualities/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.sampleNo.toLowerCase().includes(kw) || x.grainType.toLowerCase().includes(kw) || x.grade.toLowerCase().includes(kw) || x.result.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.sampleNo, r.grainType, r.moisture, r.grade, r.result, r.sampledAt ?? ''].join(','))
      const content = `\uFEFF样品编号,粮种,水分,等级,结果,取样时间\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('quality.export', `qualities-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])