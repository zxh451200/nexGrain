import { defineMock, genId, mockError } from '@/framework/request/mock'
import { createMockJob } from '@/framework/modules/exportcenter/exportcenter.mock'
import type { Emergency, EmergencyForm } from './api'

// 应急演练 / 安全培训样例：覆盖 已演练（有完成时间）/ 未完成，类型覆盖 drill / training。
let items: Emergency[] = [
  {
    id: '1880000000000000001',
    type: 'drill',
    title: '1号平房仓初起火灾应急处置演练',
    planAt: '2026-03-12T01:00:00.000Z',
    actualAt: '2026-03-12T01:10:00.000Z',
    host: '张建国',
    participants: 42,
    location: '1号平房仓',
    result: '响应迅速、处置到位，8分钟内完成扑救与人员疏散',
    note: '按《生产安全事故应急预案》年度计划组织',
    createdAt: '2026-03-01T00:20:00.000Z',
    updatedAt: '2026-03-12T01:10:00.000Z',
  },
  {
    id: '1880000000000000002',
    type: 'training',
    title: '仓储作业有限空间安全培训',
    planAt: '2026-04-08T01:00:00.000Z',
    actualAt: '2026-04-08T01:05:00.000Z',
    host: '李秀兰',
    participants: 36,
    location: '综合办公楼三楼会议室',
    result: '参训人员考核合格率100%，掌握气体检测与应急救援流程',
    note: '结合粮食熏蒸作业风险讲解',
    createdAt: '2026-03-28T02:00:00.000Z',
    updatedAt: '2026-04-08T01:05:00.000Z',
  },
  {
    id: '1880000000000000003',
    type: 'drill',
    title: '浅圆仓机械通风故障应急处置演练',
    planAt: '2026-05-20T00:30:00.000Z',
    actualAt: '2026-05-20T00:40:00.000Z',
    host: '王志强',
    participants: 28,
    location: '3号浅圆仓作业区',
    result: '故障排查与设备切换顺畅，未影响粮情安全',
    note: '联合机电班组开展',
    createdAt: '2026-05-11T01:00:00.000Z',
    updatedAt: '2026-05-20T00:40:00.000Z',
  },
  {
    id: '1880000000000000004',
    type: 'training',
    title: '消防设施操作与初期火灾扑救培训',
    planAt: '2026-06-18T01:00:00.000Z',
    actualAt: '2026-06-18T01:15:00.000Z',
    host: '刘海燕',
    participants: 45,
    location: '库区消防泵房前广场',
    result: '全员完成灭火器实操，消防水带连接合格',
    note: '年度消防安全培训计划第五期',
    createdAt: '2026-06-08T03:00:00.000Z',
    updatedAt: '2026-06-18T01:15:00.000Z',
  },
  {
    id: '1880000000000000005',
    type: 'drill',
    title: '防汛应急疏散演练',
    planAt: '2026-11-05T01:00:00.000Z',
    actualAt: null,
    host: '赵敏',
    participants: 0,
    location: '库区东大门及防汛重点部位',
    result: '',
    note: '待汛期前组织，含排水泵启动与物资转移科目',
    createdAt: '2026-10-10T02:00:00.000Z',
    updatedAt: '2026-10-10T02:00:00.000Z',
  },
  {
    id: '1880000000000000006',
    type: 'training',
    title: '粮食熏蒸作业安全操作培训',
    planAt: '2026-12-10T01:00:00.000Z',
    actualAt: null,
    host: '陈国强',
    participants: 0,
    location: '综合办公楼一楼培训室',
    result: '',
    note: '计划邀请市粮食和物资储备局专家授课',
    createdAt: '2026-10-15T02:00:00.000Z',
    updatedAt: '2026-10-15T02:00:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, '演练 / 培训记录不存在')
const order = (a: Emergency, b: Emergency) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/emergencies',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) {
        rows = rows.filter(
          (x) =>
            x.type.toLowerCase().includes(kw) ||
            x.title.toLowerCase().includes(kw) ||
            x.host.toLowerCase().includes(kw) ||
            x.location.toLowerCase().includes(kw),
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
    url: '/emergencies/export-async',
    handler: ({ query, body }) => {
      const kw = String((body as { keyword?: string } | undefined)?.keyword ?? query.keyword ?? '').trim().toLowerCase()
      const rows = kw
        ? items.filter(
            (x) =>
              x.type.toLowerCase().includes(kw) ||
              x.title.toLowerCase().includes(kw) ||
              x.host.toLowerCase().includes(kw) ||
              x.location.toLowerCase().includes(kw),
          )
        : items.slice()
      const label = (v: string) => (v === 'drill' ? '应急演练' : v === 'training' ? '安全培训' : v)
      const lines = rows.map((r) =>
        [label(r.type), r.title, r.planAt ?? '', r.actualAt ?? '', r.host, r.participants, r.location, r.result].join(','),
      )
      const content = `\uFEFF类型,标题,计划时间,完成时间,主持人,参加人数,地点,结果\r\n${lines.join('\r\n')}\r\n`
      const day = new Date().toISOString().slice(0, 10).replace(/-/g, '')
      const j = createMockJob('emergency.export', `emergencies-${day}.csv`, rows.length, content)
      return { id: j.id, type: j.type, status: j.status }
    },
  },
  {
    // 完成登记：写入 actualAt（契约与真实后端一致）
    method: 'POST',
    url: '/emergencies/:id/complete',
    handler: ({ params }) => {
      const cur = find(params.id)
      const next: Emergency = { ...cur, actualAt: new Date().toISOString(), updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  { method: 'GET', url: '/emergencies/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/emergencies',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as EmergencyForm
      const row: Emergency = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/emergencies/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Emergency = { ...cur, ...(body as EmergencyForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/emergencies/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/emergencies',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
