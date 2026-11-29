import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Patrol, PatrolFinishForm, PatrolForm, PatrolItem, PatrolItemForm, PatrolTemplate } from './api'

// 与后端 templates.go 一致的内置检查项模板。
const TEMPLATES: PatrolTemplate[] = [
  { point: '仓房外观', items: ['仓顶无破损、无漏雨', '墙体无裂缝、无渗水', '散水坡与排水沟完好畅通'] },
  { point: '门窗密闭', items: ['门窗关闭严密、密封条完好', '防鼠板、挡鼠板完好', '通风口密闭良好'] },
  { point: '粮面', items: ['粮面平整无结露', '无结顶、无发热点', '无霉变、无异味'] },
  { point: '测温点', items: ['测温电缆完好、读数正常', '各层测温点无离线', '粮温在安全范围内'] },
  { point: '虫害', items: ['无活虫、无虫孽生', '仓内无鼠迹、无鸟粪', '诱虫灯、诱捕器正常'] },
  { point: '防潮', items: ['仓内地坪干燥无积水', '防潮层完好', '挡水墙、防潮门完好'] },
  { point: '消防', items: ['灭火器在有效期内、压力正常', '消防通道畅通', '电气线路无老化、无裸露'] },
  { point: '标识', items: ['仓房标识、货位卡信息正确', '安全警示标识齐全清晰', '出入库记录完整'] },
]

const row = (
  id: string,
  warehouse: string,
  route: string,
  assignee: string,
  status: string,
  scheduledAt: string | null,
  startedAt: string | null,
  finishedAt: string | null,
  findings: string,
  createdAt: string,
  updatedAt: string,
): Patrol => ({ id, warehouse, route, assignee, status, scheduledAt, startedAt, finishedAt, findings, createdAt, updatedAt })

// 巡仓任务样例：覆盖 待执行 / 进行中 / 已完成 三种状态，时间落在 2026 年内不同时刻。
let items: Patrol[] = [
  row('1880000000000000001', '1号平房仓', '东区巡检路线', '张建国', 'pending', '2026-02-18T01:30:00.000Z', null, null, '', '2026-02-16T02:10:00.000Z', '2026-02-16T02:10:00.000Z'),
  row('1880000000000000002', '3号浅圆仓', '西区巡检路线', '李秀兰', 'in_progress', '2026-03-05T00:40:00.000Z', '2026-03-05T00:58:00.000Z', null, '东侧门窗密封条老化，已登记待更换', '2026-03-04T06:20:00.000Z', '2026-03-05T00:58:00.000Z'),
  row('1880000000000000003', '5号立筒仓', '北区巡检路线', '王志强', 'done', '2026-04-12T01:00:00.000Z', '2026-04-12T01:05:00.000Z', '2026-04-12T01:47:00.000Z', '仓温、粮温正常，未发现虫害与结露', '2026-04-11T07:30:00.000Z', '2026-04-12T01:47:00.000Z'),
  row('1880000000000000004', '7号平房仓', '南区巡检路线', '赵敏', 'pending', '2026-05-20T02:00:00.000Z', null, null, '', '2026-05-18T03:05:00.000Z', '2026-05-18T03:05:00.000Z'),
  row('1880000000000000005', '2号浅圆仓', '中心库区巡检路线', '陈国强', 'done', '2026-06-03T00:30:00.000Z', '2026-06-03T00:36:00.000Z', '2026-06-03T01:22:00.000Z', '东南角局部结露已开窗通风，其余正常', '2026-06-02T08:15:00.000Z', '2026-06-03T01:22:00.000Z'),
  row('1880000000000000006', '6号浅圆仓', '东区巡检路线', '刘海燕', 'in_progress', '2026-07-15T01:20:00.000Z', '2026-07-15T01:26:00.000Z', null, '', '2026-07-14T09:40:00.000Z', '2026-07-15T01:26:00.000Z'),
]

const item = (
  id: string,
  patrolId: string,
  point: string,
  name: string,
  result: string,
  remark = '',
  images: string[] = [],
  createdAt = new Date().toISOString(),
  updatedAt = createdAt,
): PatrolItem => ({ id, patrolId, point, item: name, result, remark, images, createdAt, updatedAt })

// 检查项明细样例：正常 / 异常，挂在进行中与已完成的任务下。
let detailItems: PatrolItem[] = [
  item('2880000000000000001', '1880000000000000002', '门窗密闭', '门窗关闭严密、密封条完好', 'abnormal', '东侧窗户密封条老化开裂，已登记待更换', [], '2026-03-05T01:02:00.000Z', '2026-03-05T01:02:00.000Z'),
  item('2880000000000000002', '1880000000000000002', '粮面', '粮面平整无结露', 'normal', '粮面平整，未见结露', [], '2026-03-05T01:08:00.000Z', '2026-03-05T01:08:00.000Z'),
  item('2880000000000000003', '1880000000000000003', '测温点', '粮温在安全范围内', 'normal', '最高粮温 21.5℃，处于安全区间', [], '2026-04-12T01:18:00.000Z', '2026-04-12T01:18:00.000Z'),
  item('2880000000000000004', '1880000000000000003', '虫害', '无活虫、无虫孽生', 'normal', '诱虫灯工作正常，未见活虫', [], '2026-04-12T01:33:00.000Z', '2026-04-12T01:33:00.000Z'),
  item('2880000000000000005', '1880000000000000005', '粮面', '粮面平整无结露', 'abnormal', '东南角局部结露，已开窗通风', [], '2026-06-03T00:52:00.000Z', '2026-06-03T00:52:00.000Z'),
  item('2880000000000000006', '1880000000000000005', '消防', '灭火器在有效期内、压力正常', 'normal', '灭火器压力正常，在有效期内', [], '2026-06-03T01:06:00.000Z', '2026-06-03T01:06:00.000Z'),
  item('2880000000000000007', '1880000000000000006', '仓房外观', '仓顶无破损、无漏雨', 'normal', '仓顶与墙体完好，无渗漏', [], '2026-07-15T01:30:00.000Z', '2026-07-15T01:30:00.000Z'),
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, '巡检任务不存在')
const order = (a: Patrol, b: Patrol) => b.id.localeCompare(a.id)

const report = (patrolId: string, f: PatrolItemForm): PatrolItem => {
  const next = item(genId(), patrolId, f.point, f.item, f.result, f.remark ?? '', f.images ?? [])
  detailItems = [...detailItems, next]
  return next
}

// 固定路径必须先于 /:id 注册（/patrols/templates 与 /patrols/:id 同为两段）
defineMock([
  { method: 'GET', url: '/patrols/templates', handler: () => TEMPLATES },
  {
    method: 'GET',
    url: '/patrols/:id/items',
    handler: ({ params }) => {
      find(params.id)
      return detailItems.filter((x) => x.patrolId === params.id)
    },
  },
  {
    method: 'POST',
    url: '/patrols/:id/start',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (cur.status === 'done') mockError(400, '该巡检任务已完成，不能重新开始')
      const next: Patrol = { ...cur, status: 'in_progress', startedAt: new Date().toISOString(), updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'POST',
    url: '/patrols/:id/finish',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      if (cur.status === 'done') mockError(400, '该巡检任务已完成，不能重复完成')
      const f = (body ?? {}) as PatrolFinishForm
      for (const it of f.items ?? []) report(cur.id, it)
      const next: Patrol = {
        ...cur,
        status: 'done',
        finishedAt: new Date().toISOString(),
        findings: f.findings ?? '',
        updatedAt: new Date().toISOString(),
      }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'POST',
    url: '/patrols/:id/report',
    handler: ({ params, body }) => report(find(params.id).id, body as PatrolItemForm),
  },
  {
    method: 'GET',
    url: '/patrols',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.warehouse.toLowerCase().includes(kw) || x.route.toLowerCase().includes(kw) || x.assignee.toLowerCase().includes(kw))
      const status = String(query.status ?? '').trim()
      if (status) rows = rows.filter((x) => x.status === status)
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/patrols/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/patrols',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as PatrolForm
      const next: Patrol = { ...f, id: genId(), status: 'pending', startedAt: null, finishedAt: null, findings: '', createdAt: now, updatedAt: now }
      items = [...items, next]
      return next
    },
  },
  {
    method: 'PUT',
    url: '/patrols/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Patrol = { ...cur, ...(body as PatrolForm), id: cur.id, status: cur.status, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/patrols/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      detailItems = detailItems.filter((x) => x.patrolId !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/patrols',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      detailItems = detailItems.filter((x) => !ids.includes(x.patrolId))
      return null
    },
  },
])
