import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Control, ControlForm, TaskView } from './api'

// 智能控制（control）mock：真实粮库业务样例数据（通风 / 熏蒸 / 环流控制指令与下发任务）。
let items: Control[] = [
  {
    id: '1880000000000000001',
    name: '1号仓机械通风指令',
    kind: 'ventilation',
    warehouse: '1号仓',
    action: 'start-ventilation',
    status: 'issued',
    decision: '粮温分层明显，建议夜间机械通风降温',
    decidedAt: '2026-03-10T13:00:00.000Z',
    createdAt: '2026-03-10T12:55:00.000Z',
    updatedAt: '2026-03-10T13:00:00.000Z',
  },
  {
    id: '1880000000000000002',
    name: '2号仓环流熏蒸指令',
    kind: 'fumigation',
    warehouse: '2号仓',
    action: 'start-fumigation',
    status: 'issued',
    decision: 'CO2 偏高并检出储粮害虫，建议环流熏蒸',
    decidedAt: '2026-03-11T14:30:00.000Z',
    createdAt: '2026-03-11T14:25:00.000Z',
    updatedAt: '2026-03-11T14:30:00.000Z',
  },
  {
    id: '1880000000000000003',
    name: '3号仓内环流均温指令',
    kind: 'circulation',
    warehouse: '3号仓',
    action: 'start-circulation',
    status: 'draft',
    decision: '',
    decidedAt: null,
    createdAt: '2026-03-12T08:00:00.000Z',
    updatedAt: '2026-03-12T08:00:00.000Z',
  },
  {
    id: '1880000000000000004',
    name: '4号仓通风停机指令',
    kind: 'ventilation',
    warehouse: '4号仓',
    action: 'stop-ventilation',
    status: 'issued',
    decision: '粮温已回落至目标区间，建议停止通风',
    decidedAt: '2026-03-12T09:15:00.000Z',
    createdAt: '2026-03-12T09:10:00.000Z',
    updatedAt: '2026-03-12T09:15:00.000Z',
  },
  {
    id: '1880000000000000005',
    name: '5号仓磷化氢熏蒸指令',
    kind: 'fumigation',
    warehouse: '5号仓',
    action: 'start-fumigation',
    status: 'draft',
    decision: '',
    decidedAt: null,
    createdAt: '2026-03-13T07:30:00.000Z',
    updatedAt: '2026-03-13T07:30:00.000Z',
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Control, b: Control) => b.id.localeCompare(a.id)

// ---- 下发任务（control_task）mock ----
// /controls/tasks 与 /controls/:id 同为两段路径，必须先注册，否则会被 /controls/:id 抢先匹配。

/** 单批补发上限（与后端 taskDispatchBatch 一致）。 */
const DISPATCH_BATCH = 50

let taskItems: TaskView[] = [
  {
    id: '1890000000000000001',
    controlId: '1880000000000000001',
    warehouse: '1号仓',
    action: 'start-ventilation',
    payload: '{"device":"1号仓-通风机组A","params":{"durationMin":120,"targetTemp":20}}',
    status: 'sent',
    attempts: 1,
    lastCode: 0,
    lastMessage: '已下发（模拟）',
    nextRetryAt: null,
    sentAt: '2026-03-10T13:05:00.000Z',
    createdAt: '2026-03-10T13:01:00.000Z',
    updatedAt: '2026-03-10T13:05:00.000Z',
  },
  {
    id: '1890000000000000002',
    controlId: '1880000000000000002',
    warehouse: '2号仓',
    action: 'start-fumigation',
    payload: '{"device":"2号仓-环流熏蒸机","params":{"doseGPerT":3,"durationH":48}}',
    status: 'ack',
    attempts: 1,
    lastCode: 0,
    lastMessage: '设备已确认（模拟）',
    nextRetryAt: null,
    sentAt: '2026-03-11T14:35:00.000Z',
    createdAt: '2026-03-11T14:31:00.000Z',
    updatedAt: '2026-03-11T14:40:00.000Z',
  },
  {
    id: '1890000000000000003',
    controlId: '1880000000000000003',
    warehouse: '3号仓',
    action: 'start-circulation',
    payload: '{"device":"3号仓-内环流风机","params":{"durationMin":180}}',
    status: 'pending',
    attempts: 0,
    lastCode: 0,
    lastMessage: '',
    nextRetryAt: null,
    sentAt: null,
    createdAt: '2026-03-12T08:00:30.000Z',
    updatedAt: '2026-03-12T08:00:30.000Z',
  },
  {
    id: '1890000000000000004',
    controlId: '1880000000000000004',
    warehouse: '4号仓',
    action: 'stop-ventilation',
    payload: '{"device":"4号仓-通风机组B","params":{"reason":"粮温回升"}}',
    status: 'failed',
    attempts: 2,
    lastCode: 5001,
    lastMessage: '设备无响应（模拟）',
    nextRetryAt: '2026-03-12T10:00:00.000Z',
    sentAt: '2026-03-12T09:20:00.000Z',
    createdAt: '2026-03-12T09:16:00.000Z',
    updatedAt: '2026-03-12T09:25:00.000Z',
  },
  {
    id: '1890000000000000005',
    controlId: '1880000000000000005',
    warehouse: '5号仓',
    action: 'start-fumigation',
    payload: '{"device":"5号仓-环流熏蒸机","params":{"doseGPerT":2.5,"durationH":72}}',
    status: 'pending',
    attempts: 0,
    lastCode: 0,
    lastMessage: '',
    nextRetryAt: null,
    sentAt: null,
    createdAt: '2026-03-13T07:31:00.000Z',
    updatedAt: '2026-03-13T07:31:00.000Z',
  },
  {
    id: '1890000000000000006',
    controlId: '1880000000000000001',
    warehouse: '1号仓',
    action: 'start-ventilation',
    payload: '{"device":"1号仓-通风机组A","params":{"durationMin":90,"targetTemp":19}}',
    status: 'failed',
    attempts: 1,
    lastCode: 4003,
    lastMessage: '网关超时（模拟）',
    nextRetryAt: '2026-03-10T15:00:00.000Z',
    sentAt: null,
    createdAt: '2026-03-10T13:02:00.000Z',
    updatedAt: '2026-03-10T13:10:00.000Z',
  },
]

const findTask = (id: string) => taskItems.find((x) => x.id === id) ?? mockError(404, '任务不存在')
const taskOrder = (a: TaskView, b: TaskView) => b.id.localeCompare(a.id)

/** 下达指令：按控制记录登记一条 pending 下发任务。 */
function enqueue(control: Control): TaskView {
  const now = new Date().toISOString()
  const row: TaskView = {
    id: genId(),
    controlId: control.id,
    warehouse: control.warehouse,
    action: control.action,
    payload: '{"gassing":false}',
    status: 'pending',
    attempts: 0,
    lastCode: 0,
    lastMessage: '',
    nextRetryAt: null,
    sentAt: null,
    createdAt: now,
    updatedAt: now,
  }
  taskItems = [row, ...taskItems]
  return row
}

/** 补发成功：置 sent 并写 sent_at（与断点续传补发的成功分支一致）。 */
function markSent(t: TaskView): TaskView {
  const now = new Date().toISOString()
  return { ...t, status: 'sent', attempts: t.attempts + 1, lastCode: 0, lastMessage: '已补发（模拟）', nextRetryAt: null, sentAt: now, updatedAt: now }
}

defineMock([
  {
    method: 'GET',
    url: '/controls',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.name.toLowerCase().includes(kw) || x.kind.toLowerCase().includes(kw) || x.warehouse.toLowerCase().includes(kw) || x.action.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw) || x.decision.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    method: 'GET',
    url: '/controls/tasks',
    handler: ({ query }) => {
      let rows = taskItems.slice()
      const status = String(query.status ?? '').trim()
      if (status) rows = rows.filter((x) => x.status === status)
      const controlId = String(query.controlId ?? '').trim()
      if (controlId) rows = rows.filter((x) => x.controlId === controlId)
      rows.sort(taskOrder)
      const page = Math.max(1, Number(query.page ?? 1))
      const pageSize = Math.max(1, Number(query.pageSize ?? 10))
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/controls/dispatchers', handler: () => ({ dispatchers: ['mock'] }) },
  {
    // 手动触发到期下发：提交一次断点续传补发任务（单批 50）。mock 里直接模拟批内把到期的 pending / failed
    // 任务补发为 sent（与后端 DispatchDue 取 pending / failed 且 next_retry_at 已到期的口径一致）。
    method: 'POST',
    url: '/controls/tasks/dispatch-due',
    handler: () => {
      const now = Date.now()
      let changed = 0
      taskItems = taskItems.map((t) => {
        if (changed >= DISPATCH_BATCH) return t
        const due = t.status === 'pending' || (t.status === 'failed' && (!t.nextRetryAt || new Date(t.nextRetryAt).getTime() <= now))
        if (!due) return t
        changed += 1
        return markSent(t)
      })
      return { dispatchers: ['mock'], batch: DISPATCH_BATCH }
    },
  },
  { method: 'GET', url: '/controls/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/controls',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as ControlForm
      const row: Control = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'POST',
    url: '/controls/tasks/:id/dispatch',
    handler: ({ params }) => {
      const cur = findTask(params.id)
      if (cur.status === 'sent' || cur.status === 'ack') mockError(400, '任务已下发，无需重复操作')
      const now = new Date().toISOString()
      const next: TaskView = {
        ...cur,
        status: 'sent',
        attempts: cur.attempts + 1,
        lastCode: 0,
        lastMessage: '已下发（模拟）',
        nextRetryAt: null,
        sentAt: now,
        updatedAt: now,
      }
      taskItems = taskItems.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'POST',
    url: '/controls/tasks/:id/retry',
    handler: ({ params }) => {
      const cur = findTask(params.id)
      if (cur.status === 'sent' || cur.status === 'ack') mockError(400, '任务已下发，无需重复操作')
      const now = new Date().toISOString()
      const attempts = cur.attempts + 1
      // 确定性行为：首次重试成功转 sent，再次失败转 failed 并安排下次重试时间。
      const next: TaskView =
        attempts <= 1
          ? { ...cur, status: 'sent', attempts, lastCode: 0, lastMessage: '重试成功（模拟）', nextRetryAt: null, sentAt: now, updatedAt: now }
          : { ...cur, status: 'failed', attempts, lastCode: 5001, lastMessage: '设备无响应（模拟）', nextRetryAt: new Date(Date.now() + 60000).toISOString(), updatedAt: now }
      taskItems = taskItems.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'POST',
    url: '/controls/:id/issue',
    handler: ({ params }) => {
      const cur = find(params.id)
      enqueue(cur)
      return cur
    },
  },
  {
    method: 'PUT',
    url: '/controls/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Control = { ...cur, ...(body as ControlForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/controls/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/controls',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
