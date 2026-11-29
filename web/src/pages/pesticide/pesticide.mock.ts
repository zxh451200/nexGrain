import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Ledger, Pesticide, PesticideForm } from './api'

/** P0 示例药剂：状态码存于 action 字段（in_stock 在库 / issued 已领用 / scrapped 已废弃），与后端状态机一致。 */
let items: Pesticide[] = [
  {
    id: '1880000000000000021',
    name: '磷化铝片剂（56% 熏蒸剂）',
    batchNo: '2026PH3-0117',
    quantity: 30,
    unit: 'kg',
    action: 'in_stock',
    occurredAt: '2026-04-02T09:10:00.000Z',
    createdAt: '2026-04-02T09:10:00.000Z',
    updatedAt: '2026-04-02T09:10:00.000Z',
  },
  {
    id: '1880000000000000022',
    name: '磷化铝片剂（56% 熏蒸剂）',
    batchNo: '2026PH3-0118',
    quantity: 12,
    unit: 'kg',
    action: 'issued',
    occurredAt: '2026-05-19T07:40:00.000Z',
    createdAt: '2026-05-19T07:40:00.000Z',
    updatedAt: '2026-05-19T08:05:00.000Z',
  },
  {
    id: '1880000000000000023',
    name: '敌敌畏乳油（80%）',
    batchNo: '2026DDV-0703',
    quantity: 8,
    unit: 'L',
    action: 'in_stock',
    occurredAt: '2026-03-28T03:25:00.000Z',
    createdAt: '2026-03-28T03:25:00.000Z',
    updatedAt: '2026-03-28T03:25:00.000Z',
  },
  {
    id: '1880000000000000024',
    name: '惰性粉（硅藻土防虫剂）',
    batchNo: '2026IDP-0311',
    quantity: 25,
    unit: 'kg',
    action: 'in_stock',
    occurredAt: '2026-04-16T06:00:00.000Z',
    createdAt: '2026-04-16T06:00:00.000Z',
    updatedAt: '2026-04-16T06:00:00.000Z',
  },
  {
    id: '1880000000000000025',
    name: '硫酰氟熏蒸剂',
    batchNo: '2026SOF-0106',
    quantity: 6,
    unit: 'kg',
    action: 'scrapped',
    occurredAt: '2026-02-11T02:30:00.000Z',
    createdAt: '2026-02-11T02:30:00.000Z',
    updatedAt: '2026-06-20T09:15:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Pesticide, b: Pesticide) => b.id.localeCompare(a.id)

// 流转台账样例：每条对应一次流转（领用 / 归还 / 废弃），关键环节含双人复核
const ledgers: Ledger[] = [
  {
    id: '1880000000000000901',
    pesticideId: '1880000000000000021',
    name: '磷化铝片剂（56% 熏蒸剂）',
    batchNo: '2026PH3-0117',
    fromState: 'in_stock',
    toState: 'issued',
    action: 'issue',
    submitter: 'zhangwei',
    reviewer: 'liqiang',
    approved: true,
    occurredAt: '2026-05-19T07:40:00.000Z',
  },
  {
    id: '1880000000000000902',
    pesticideId: '1880000000000000021',
    name: '磷化铝片剂（56% 熏蒸剂）',
    batchNo: '2026PH3-0117',
    fromState: 'issued',
    toState: 'in_stock',
    action: 'return',
    submitter: 'zhangwei',
    reviewer: 'liqiang',
    approved: true,
    occurredAt: '2026-05-26T08:20:00.000Z',
  },
  {
    id: '1880000000000000903',
    pesticideId: '1880000000000000022',
    name: '磷化铝片剂（56% 熏蒸剂）',
    batchNo: '2026PH3-0118',
    fromState: 'in_stock',
    toState: 'issued',
    action: 'issue',
    submitter: 'zhangwei',
    reviewer: '',
    approved: false,
    occurredAt: '2026-05-19T08:05:00.000Z',
  },
  {
    id: '1880000000000000904',
    pesticideId: '1880000000000000025',
    name: '硫酰氟熏蒸剂',
    batchNo: '2026SOF-0106',
    fromState: 'issued',
    toState: 'scrapped',
    action: 'scrap',
    submitter: 'liqiang',
    reviewer: 'zhangwei',
    approved: true,
    occurredAt: '2026-06-20T09:15:00.000Z',
  },
]

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/pesticides',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.name.toLowerCase().includes(kw) || x.batchNo.toLowerCase().includes(kw) || x.unit.toLowerCase().includes(kw) || x.action.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 流转台账：固定三段路径，返回 { items } 契约与真实后端一致
    method: 'GET',
    url: '/pesticides/:id/ledger',
    handler: ({ params }) => ({ items: ledgers.filter((x) => x.pesticideId === params.id) }),
  },
  { method: 'GET', url: '/pesticides/:id', handler: ({ params }) => find(params.id) },
  {
    // 药剂流转：复刻后端 internal/modules/pesticide/flow.go 的 Next() 状态机 + 双人复核校验，
    // 成功时追加一条流转台账（与后端 appendLedger 一致）。
    method: 'POST',
    url: '/pesticides/:id/flow',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const b = (body ?? {}) as { action?: string; reviewer?: string; approved?: boolean }
      const action = String(b.action ?? '').trim()
      const reviewer = String(b.reviewer ?? '').trim()
      const approved = !!b.approved
      const submitter = 'admin'
      if (reviewer !== '' || approved) {
        if (!(submitter !== reviewer && approved)) mockError(400, '双人复核未通过：提交人与复核人须为不同账号且复核通过')
      }
      const from = cur.action || 'in_stock'
      let to = ''
      if (action === 'issue' && from === 'in_stock') to = 'issued'
      else if (action === 'return' && from === 'issued') to = 'in_stock'
      else if (action === 'scrap' && from === 'issued') to = 'scrapped'
      if (!to) mockError(400, '非法的药剂流转动作: ' + action)
      const now = new Date().toISOString()
      const row: Pesticide = { ...cur, action: to, updatedAt: now }
      items = items.map((x) => (x.id === cur.id ? row : x))
      ledgers.push({
        id: genId(),
        pesticideId: row.id,
        name: row.name,
        batchNo: row.batchNo,
        fromState: from,
        toState: to,
        action,
        submitter,
        reviewer,
        approved,
        occurredAt: now,
      })
      return row
    },
  },
  {
    method: 'POST',
    url: '/pesticides',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as PesticideForm
      const row: Pesticide = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/pesticides/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Pesticide = { ...cur, ...(body as PesticideForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/pesticides/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/pesticides',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/pesticides/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.name.toLowerCase().includes(kw) || x.batchNo.toLowerCase().includes(kw) || x.unit.toLowerCase().includes(kw) || x.action.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.name, r.batchNo, r.quantity, r.unit, r.action, r.occurredAt ?? ''].join(','))
      const content = `\uFEFF名称,批次号,数量,单位,作业,发生时间\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('pesticide.export', `pesticides-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])
