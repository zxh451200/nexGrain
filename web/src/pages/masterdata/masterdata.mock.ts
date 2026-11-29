import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Masterdata, MasterdataForm } from './api'

// 主数据与编码变更样例：覆盖 仓房 / 品种 / 货位 / 部门 / 其它，及 草稿 / 已审批 / 已生效 / 已驳回。
let items: Masterdata[] = [
  {
    id: '1880000000000000101',
    kind: 'grain_type',
    code: 'GR-0001',
    name: '郑麦379',
    oldValue: '品种编码 GR-001（农户自编）',
    newValue: '品种编码 GR-0001（国标小麦）',
    reason: '统一品种编码规则，接入国标粮食分类',
    status: 'applied',
    effectiveAt: '2026-03-12T02:30:00.000Z',
    operator: '王建国',
    createdAt: '2026-03-10T01:00:00.000Z',
    updatedAt: '2026-03-12T02:30:00.000Z',
  },
  {
    id: '1880000000000000102',
    kind: 'warehouse',
    code: 'WH-01',
    name: '1号平房仓',
    oldValue: '仓房名称「东一仓」',
    newValue: '仓房名称「1号平房仓」',
    reason: '按库区统一编号，便于台账与粮情关联',
    status: 'approved',
    effectiveAt: null,
    operator: '李秀兰',
    createdAt: '2026-04-08T00:40:00.000Z',
    updatedAt: '2026-04-09T02:10:00.000Z',
  },
  {
    id: '1880000000000000103',
    kind: 'position',
    code: 'POS-02-01',
    name: '2号浅圆仓东1货位',
    oldValue: '货位编码 E1',
    newValue: '货位编码 POS-02-01',
    reason: '货位编码与仓房编码对齐，避免跨仓重号',
    status: 'draft',
    effectiveAt: null,
    operator: '张志强',
    createdAt: '2026-05-06T07:20:00.000Z',
    updatedAt: '2026-05-06T07:20:00.000Z',
  },
  {
    id: '1880000000000000104',
    kind: 'department',
    code: 'DEP-07',
    name: '仓储管理科',
    oldValue: '责任科室「保管一组」',
    newValue: '责任科室「仓储管理科」',
    reason: '机构调整，科室更名',
    status: 'rejected',
    effectiveAt: null,
    operator: '赵敏',
    createdAt: '2026-05-18T03:05:00.000Z',
    updatedAt: '2026-05-19T01:30:00.000Z',
  },
  {
    id: '1880000000000000105',
    kind: 'grain_type',
    code: 'GR-0002',
    name: '济麦22',
    oldValue: '品种名称「济麦-22」',
    newValue: '品种名称「济麦22」',
    reason: '按品种审定公告规范名称',
    status: 'applied',
    effectiveAt: '2026-05-20T01:15:00.000Z',
    operator: '陈国强',
    createdAt: '2026-05-19T06:00:00.000Z',
    updatedAt: '2026-05-20T01:15:00.000Z',
  },
  {
    id: '1880000000000000106',
    kind: 'position',
    code: 'POS-04-03',
    name: '4号浅圆仓3货位',
    oldValue: '货位编码 C3',
    newValue: '货位编码 POS-04-03',
    reason: '货位编码统一号段，贯通入库与盘点',
    status: 'draft',
    effectiveAt: null,
    operator: '刘海燕',
    createdAt: '2026-06-11T08:45:00.000Z',
    updatedAt: '2026-06-11T08:45:00.000Z',
  },
  {
    id: '1880000000000000107',
    kind: 'other',
    code: 'OT-0001',
    name: '计量单位（吨）',
    oldValue: '计量单位「T」',
    newValue: '计量单位「t」',
    reason: '统一计量单位书写规范',
    status: 'approved',
    effectiveAt: null,
    operator: '王建国',
    createdAt: '2026-07-02T02:25:00.000Z',
    updatedAt: '2026-07-02T05:40:00.000Z',
  },
]

const KIND_LABEL: Record<string, string> = {
  warehouse: '仓房',
  grain_type: '品种',
  position: '货位',
  department: '部门',
  other: '其它',
}
const STATUS_LABEL: Record<string, string> = {
  draft: '草稿',
  approved: '已审批',
  applied: '已生效',
  rejected: '已驳回',
}

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, '主数据变更记录不存在')
const order = (a: Masterdata, b: Masterdata) => b.id.localeCompare(a.id)
const advance = (id: string, status: string, patch: Partial<Masterdata> = ({} as Partial<Masterdata>)) => {
  const cur = find(id)
  const next: Masterdata = { ...cur, ...patch, status, updatedAt: new Date().toISOString() }
  items = items.map((x) => (x.id === cur.id ? next : x))
  return next
}

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/masterdatas',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) {
        rows = rows.filter(
          (x) =>
            x.kind.toLowerCase().includes(kw) ||
            x.code.toLowerCase().includes(kw) ||
            x.name.toLowerCase().includes(kw) ||
            x.status.toLowerCase().includes(kw) ||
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
    // 异步导出：登记一个模拟任务，进度与下载在导出中心查看（契约与真实后端一致）
    method: 'POST',
    url: '/masterdatas/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter((x) => x.kind.toLowerCase().includes(kw) || x.code.toLowerCase().includes(kw) || x.name.toLowerCase().includes(kw))
        : items.slice()
      const lines = rows.map((r) =>
        [
          KIND_LABEL[r.kind] ?? r.kind,
          r.code,
          r.name,
          r.oldValue,
          r.newValue,
          r.reason,
          STATUS_LABEL[r.status] ?? r.status,
          r.effectiveAt ?? '',
          r.operator,
        ].join(','),
      )
      const content = `\uFEFF主数据类别,编码,名称,变更前,变更后,变更原因,状态,生效时间,操作人\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('masterdata.export', `masterdatas-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
  {
    method: 'POST',
    url: '/masterdatas/:id/approve',
    handler: ({ params }) => advance(params.id, 'approved', { operator: find(params.id).operator || 'admin' }),
  },
  {
    method: 'POST',
    url: '/masterdatas/:id/reject',
    handler: ({ params }) => advance(params.id, 'rejected'),
  },
  {
    method: 'POST',
    url: '/masterdatas/:id/apply',
    handler: ({ params }) => advance(params.id, 'applied', { effectiveAt: new Date().toISOString(), operator: find(params.id).operator || 'admin' }),
  },
  { method: 'GET', url: '/masterdatas/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/masterdatas',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as MasterdataForm
      const row: Masterdata = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/masterdatas/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Masterdata = { ...cur, ...(body as MasterdataForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/masterdatas/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/masterdatas',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
