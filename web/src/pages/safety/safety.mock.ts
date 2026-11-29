import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Hazard, HazardForm, Safety, SafetyForm } from './api'

// 安全生产事项样例：覆盖 待处理 / 已闭环 / 已审批 三种状态，时间落在 2026 年内不同时刻。
let items: Safety[] = [
  { id: '1880000000000000001', title: '筒仓区粉尘防爆专项检查', category: '粉尘防爆', level: '重大', status: 'open', createdAt: '2026-01-08T01:20:00.000Z', updatedAt: '2026-01-08T01:20:00.000Z' },
  { id: '1880000000000000002', title: '清理1号立筒仓有限空间作业票', category: '有限空间作业', level: '重大', status: 'approved', createdAt: '2026-02-11T02:35:00.000Z', updatedAt: '2026-02-13T06:10:00.000Z' },
  { id: '1880000000000000003', title: '输送廊道机械设备隐患排查治理单', category: '隐患排查治理', level: '较大', status: 'open', createdAt: '2026-03-06T01:05:00.000Z', updatedAt: '2026-03-06T01:05:00.000Z' },
  { id: '1880000000000000004', title: '消防设施月度检查记录', category: '消防安全', level: '一般', status: 'closed', createdAt: '2026-04-02T03:15:00.000Z', updatedAt: '2026-04-05T07:40:00.000Z' },
  { id: '1880000000000000005', title: '起重设备年度检验整改单', category: '特种设备', level: '较大', status: 'open', createdAt: '2026-05-14T06:50:00.000Z', updatedAt: '2026-05-14T06:50:00.000Z' },
  { id: '1880000000000000006', title: '粮库防雷接地装置检测记录', category: '防雷防静电', level: '一般', status: 'approved', createdAt: '2026-06-20T00:45:00.000Z', updatedAt: '2026-06-22T01:30:00.000Z' },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, '安全事项不存在')
const order = (a: Safety, b: Safety) => b.id.localeCompare(a.id)

// 隐患状态机的合法单步流转（复刻后端 hazard.go 的 hazardNext）。
const HAZARD_NEXT: Record<string, string> = {
  open: 'rectified',
  rectified: 'verified',
  verified: 'closed',
}

// 隐患状态的中文名（拼接非法流转的提示文案）。
const HAZARD_LABEL: Record<string, string> = {
  open: '待整改',
  rectified: '已整改',
  verified: '已验收',
  closed: '已闭环',
}

// 隐患台账样例：覆盖 待整改 / 已整改 / 已验收 / 已闭环 四种状态。
let hazards: Hazard[] = [
  { id: '1880000000000000901', safetyId: '1880000000000000001', title: '除尘风管法兰静电跨接脱落', hazardType: '粉尘防爆', level: '重大', location: '1号提升机除尘风管', description: '除尘风管法兰跨接导线脱落，存在静电积聚风险', measure: '更换跨接导线并做导通测试', owner: '张建国', dueAt: '2026-01-18T00:00:00.000Z', status: 'open', foundAt: '2026-01-10T01:30:00.000Z', createdAt: '2026-01-10T01:30:00.000Z', updatedAt: '2026-01-10T01:30:00.000Z' },
  { id: '1880000000000000902', safetyId: '1880000000000000001', title: '防爆电机接线盒固定螺栓缺失', hazardType: '粉尘防爆', level: '较大', location: '2号刮板机防爆电机', description: '接线盒缺少固定螺栓，防爆密封失效', measure: '补齐螺栓并做防爆密封检查', owner: '李秀兰', dueAt: '2026-01-24T00:00:00.000Z', status: 'rectified', foundAt: '2026-01-12T07:20:00.000Z', createdAt: '2026-01-12T07:20:00.000Z', updatedAt: '2026-01-20T02:15:00.000Z' },
  { id: '1880000000000000903', safetyId: '1880000000000000002', title: '有限空间作业气体检测记录缺失', hazardType: '有限空间作业', level: '较大', location: '1号立筒仓仓内', description: '作业票缺少作业期间连续气体检测记录', measure: '补充检测记录并加强现场监护', owner: '王志强', dueAt: null, status: 'verified', foundAt: '2026-02-12T01:40:00.000Z', createdAt: '2026-02-12T01:40:00.000Z', updatedAt: '2026-02-18T05:05:00.000Z' },
  { id: '1880000000000000904', safetyId: '1880000000000000002', title: '仓内临时照明未采用安全电压', hazardType: '有限空间作业', level: '一般', location: '1号立筒仓仓内', description: '清理作业临时照明未使用安全电压', measure: '更换为 36V 安全电压照明灯具', owner: '赵敏', dueAt: null, status: 'closed', foundAt: '2026-02-14T03:10:00.000Z', createdAt: '2026-02-14T03:10:00.000Z', updatedAt: '2026-02-25T08:30:00.000Z' },
  { id: '1880000000000000905', safetyId: '1880000000000000003', title: '输送带防护罩固定不牢', hazardType: '机械伤害', level: '较大', location: '1号输送廊道', description: '皮带机尾部防护罩松动，存在机械伤害风险', measure: '紧固防护罩并加装警示标识', owner: '陈国强', dueAt: '2026-03-16T00:00:00.000Z', status: 'open', foundAt: '2026-03-07T02:25:00.000Z', createdAt: '2026-03-07T02:25:00.000Z', updatedAt: '2026-03-07T02:25:00.000Z' },
]

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/safeties',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.title.toLowerCase().includes(kw) || x.category.toLowerCase().includes(kw) || x.level.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 隐患台账：固定三段路径，返回 { items } 契约与真实后端一致
    method: 'GET',
    url: '/safeties/:id/hazards',
    handler: ({ params }) => ({ items: hazards.filter((x) => x.safetyId === params.id) }),
  },
  {
    method: 'POST',
    url: '/safeties/:id/hazards',
    handler: ({ params, body }) => {
      const now = new Date().toISOString()
      const f = body as HazardForm
      if (!String(f?.title ?? '').trim()) mockError(400, '隐患标题不能为空')
      const row: Hazard = { ...f, id: genId(), safetyId: params.id, status: 'open', foundAt: now, createdAt: now, updatedAt: now }
      hazards = [...hazards, row]
      return row
    },
  },
  {
    method: 'POST',
    url: '/safeties/:id/hazards/:hid/status',
    handler: ({ params, body }) => {
      const cur = hazards.find((x) => x.id === params.hid && x.safetyId === params.id) ?? mockError(404, '隐患记录不存在')
      const status = String((body as { status?: string } | undefined)?.status ?? '').trim()
      if (!status) mockError(400, '非法请求：缺少目标状态')
      if (cur.status === status) return cur
      if (HAZARD_NEXT[cur.status] !== status) {
        mockError(400, `隐患状态不能从「${HAZARD_LABEL[cur.status] ?? cur.status}」直接变更为「${HAZARD_LABEL[status] ?? status}」，须按 待整改 → 已整改 → 已验收 → 已闭环 逐级推进`)
      }
      const next: Hazard = { ...cur, status, updatedAt: new Date().toISOString() }
      hazards = hazards.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'POST',
    url: '/safeties/:id/approve',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (cur.status === 'approved') return cur
      const next: Safety = { ...cur, status: 'approved', updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'POST',
    url: '/safeties/:id/close',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (cur.status === 'approved') mockError(400, '已审批通过的安全记录不可再闭环')
      if (cur.status === 'closed') return cur
      const next: Safety = { ...cur, status: 'closed', updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/safeties/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/safeties',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as SafetyForm
      const row: Safety = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/safeties/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Safety = { ...cur, ...(body as SafetyForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/safeties/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/safeties',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/safeties/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.title.toLowerCase().includes(kw) || x.category.toLowerCase().includes(kw) || x.level.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.title, r.category, r.level, r.status].join(','))
      const content = `\uFEFF标题,类别,等级,状态\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('safety.export', `safeties-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])
