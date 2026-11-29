import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Calib, CalibForm } from './api'

let items: Calib[] = [
  {
    id: '1880000000000000001',
    name: '1号仓温度巡检仪',
    kind: '温度仪表',
    deviceCode: 'WD-2026-001',
    checkDate: '2026-01-15',
    nextDue: '2027-01-15',
    result: '合格',
    remark: '标定合格，有效期至下次标定日。',
    createdAt: '2026-01-15T09:20:00+08:00',
    updatedAt: '2026-01-15T09:20:00+08:00',
  },
  {
    id: '1880000000000000002',
    name: '在线水分测定仪',
    kind: '水分仪表',
    deviceCode: 'SF-2026-002',
    checkDate: '2026-03-08',
    nextDue: '2026-09-08',
    result: '合格',
    remark: '标定合格，已超出有效期，需尽快复检。',
    createdAt: '2026-03-08T10:40:00+08:00',
    updatedAt: '2026-03-08T10:40:00+08:00',
  },
  {
    id: '1880000000000000003',
    name: '电子地上衡',
    kind: '衡器',
    deviceCode: 'HC-2026-003',
    checkDate: '2026-05-20',
    nextDue: '2026-11-20',
    result: '合格',
    remark: '计量检定合格，允差范围内。',
    createdAt: '2026-05-20T14:05:00+08:00',
    updatedAt: '2026-05-20T14:05:00+08:00',
  },
  {
    id: '1880000000000000004',
    name: '谷物容重器',
    kind: '容重仪表',
    deviceCode: 'RZ-2026-004',
    checkDate: '2026-06-11',
    nextDue: '2026-12-11',
    result: '合格',
    remark: '标定合格，下次标定日前有效。',
    createdAt: '2026-06-11T08:50:00+08:00',
    updatedAt: '2026-06-11T08:50:00+08:00',
  },
  {
    id: '1880000000000000005',
    name: '防雷接地电阻测试仪',
    kind: '安全检测',
    deviceCode: 'FL-2026-005',
    checkDate: '2026-02-28',
    nextDue: '2026-08-28',
    result: '限用',
    remark: '检测可用但已超出有效期，限用并安排复检。',
    createdAt: '2026-02-28T11:30:00+08:00',
    updatedAt: '2026-02-28T11:30:00+08:00',
  },
  {
    id: '1880000000000000006',
    name: '2号仓温度巡检仪',
    kind: '温度仪表',
    deviceCode: 'WD-2026-006',
    checkDate: '2026-08-30',
    nextDue: '2027-02-28',
    result: '合格',
    remark: '标定合格，有效期至下次标定日。',
    createdAt: '2026-08-30T15:15:00+08:00',
    updatedAt: '2026-08-30T15:15:00+08:00',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Calib, b: Calib) => b.id.localeCompare(a.id)

/** 解析日期（'YYYY-MM-DD' 按 UTC，与后端 time.Parse 一致）。 */
function parseDate(v: string): number {
  return new Date(v.length === 10 ? `${v}T00:00:00Z` : v.replace(' ', 'T')).getTime()
}

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/calibs',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.name.toLowerCase().includes(kw) || x.kind.toLowerCase().includes(kw) || x.deviceCode.toLowerCase().includes(kw) || x.result.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    // 参考项目与周期（只读）：内置计量标定 / 防雷接地检测的参考项目、周期与依据（待属地确认）
    method: 'GET',
    url: '/calibs/templates',
    handler: () => ({
      templates: [
        { kind: '温度仪表', item: '测温电缆 / 测温仪（粮情测控系统温度）标定', cycleMonths: 12, basis: 'GB/T 26882 粮油储藏 粮情测控系统', confirmed: false },
        { kind: '水分仪表', item: '快速水分测定仪校准', cycleMonths: 12, basis: 'GB 5497 粮食、油料检验 水分测定法', confirmed: false },
        { kind: '衡器', item: '数字指示秤（电子衡器 / 地磅）检定', cycleMonths: 12, basis: 'JJG 539 数字指示秤检定规程', confirmed: false },
        { kind: '容重仪表', item: '谷物容重器校准', cycleMonths: 12, basis: 'GB/T 5498 粮食、油料检验 容重测定法', confirmed: false },
        { kind: '安全检测', item: '作业场所可燃 / 有毒气体检测报警仪检定（磷化氢等）', cycleMonths: 12, basis: 'GB 12358 作业场所环境气体检测报警仪通用技术要求', confirmed: false },
        { kind: '防雷接地', item: '防雷接地电阻检测（雷雨季前）', cycleMonths: 12, basis: 'GB 50057 建筑物防雷设计规范 / GB/T 21431 建筑物防雷装置检测技术规范', confirmed: false },
        { kind: '防雷接地', item: '接地装置与等电位连接检查', cycleMonths: 12, basis: 'GB 50057 建筑物防雷设计规范', confirmed: false },
        { kind: '计量溯源', item: '计量标准器溯源（标准器送检）', cycleMonths: 12, basis: 'JJF 1033 计量标准考核规范', confirmed: false },
      ],
      note: '以下为计量标定 / 防雷接地检测的参考项目与周期（依据 GB/T 26882、GB 50057、GB/T 21431、JJG 539 等）；具体项目、周期与判定标准以属地计量 / 防雷主管部门及甲方要求为准，落地时按台账逐条确认。',
    }),
  },
  {
    // 到期判断：距下次到期天数与是否逾期（只读，不落库）
    method: 'GET',
    url: '/calibs/:id/due',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (!cur.nextDue) return { hasDue: false, daysLeft: 0, overdue: false }
      const due = parseDate(cur.nextDue)
      if (Number.isNaN(due)) return { hasDue: false, daysLeft: 0, overdue: false }
      const now = Date.now()
      return { hasDue: true, daysLeft: Math.trunc((due - now) / 86400000), overdue: now > due }
    },
  },
  { method: 'GET', url: '/calibs/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/calibs',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as CalibForm
      const row: Calib = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/calibs/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Calib = { ...cur, ...(body as CalibForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/calibs/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/calibs',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  {
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/calibs/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.name.toLowerCase().includes(kw) || x.kind.toLowerCase().includes(kw) || x.deviceCode.toLowerCase().includes(kw) || x.result.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) => [r.name, r.kind, r.deviceCode, r.checkDate ?? '', r.nextDue ?? '', r.result, r.remark].join(','))
      const content = `\uFEFF检测名称,检测类型,设备编号,检测日期,下次到期,结论,备注\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('calib.export', `calibs-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
])
