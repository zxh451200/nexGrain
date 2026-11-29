import { defineMock, genId, mockError, sleep } from '@/framework/request/mock'
import type { Grainqa, GrainqaForm, QaAnswer, QaStatus, ReportPeriod } from './api'

const T = '2026-09-28T02:00:00.000Z'

let items: Grainqa[] = [
  {
    id: '1880000000000000001',
    title: '本周粮温概览',
    question: '当前各仓粮温是否正常？',
    answer: '1号仓 粮温 22.5℃、仓湿 63%；2号仓 粮温 23.1℃、仓湿 65%；3号仓 粮温 26.8℃、仓湿 71%。整体平稳，仅 3号仓仓湿偏高，未见明显异常。',
    source: '温度传感器/仓房档案',
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000002',
    title: '未闭环告警清单',
    question: '有哪些未闭环告警？',
    answer: '共 2 条未闭环告警：1号仓虫害等级预警（处理中，已安排复测）；3号仓仓湿偏高告警（待处理）。',
    source: '告警中心/规则引擎',
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000003',
    title: '3号仓虫害处置建议',
    question: '3号仓要不要熏蒸？',
    answer: '3号仓近 7 天平均粮温 26.8℃、仓湿 71%，虫口密度 8 头/kg。建议先机械通风降温除湿，一周后复测再决定是否熏蒸。',
    source: 'AI 风险模型/A级虫情',
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
]

/** 按问题关键词生成中文示例回答。 */
function answerFor(question: string): string {
  if (/告警|闭环/.test(question)) {
    return '当前共有 2 条未闭环告警：1号仓虫害等级预警（处理中，已安排 3 日内复测）；3号仓仓湿偏高告警（待处理，建议开启机械通风）。其余告警均已闭环，闭环率约 93%。'
  }
  if (/粮温|温度|仓湿|湿度/.test(question)) {
    return '1号仓 粮温 22.5℃、仓湿 63%；2号仓 粮温 23.1℃、仓湿 65%；3号仓 粮温 26.8℃、仓湿 71%。整体粮温平稳，仅 3号仓仓湿偏高，建议加强通风，未见明显异常。'
  }
  if (/本周|一周|注意|建议/.test(question)) {
    return '本周需重点关注三点：\n1. 3号仓仓湿升至 71%，建议开启机械通风；\n2. 1号仓虫害预警尚未闭环，复测后按需处理；\n3. 昼夜温差加大，夜间注意关闭门窗、防止结露。'
  }
  return '结合最近 7 天的粮情数据综合分析：各仓粮温整体平稳（22~27℃），仓湿以 3号仓偏高（71%）需留意；另有 1 条虫害预警待闭环。建议保持通风、定期抽检，异常仓优先处置。'
}

function sourcesFor(question: string): string[] {
  const s = ['粮情监测']
  if (/告警|闭环/.test(question)) s.push('告警中心')
  if (/粮温|温度|仓湿|湿度/.test(question)) s.push('温度传感器')
  s.push('AI 大模型')
  return s
}

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Grainqa, b: Grainqa) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/grainqa/status',
    handler: () => ({ enabled: true, model: 'qwen-plus' }) as QaStatus,
  },
  {
    method: 'POST',
    url: '/grainqa/ask',
    handler: async ({ body }) => {
      await sleep(500 + Math.floor(Math.random() * 500))
      const question = String(body?.question ?? '').trim()
      if (!question) mockError(400, 'question required')
      return {
        id: genId(),
        answer: answerFor(question),
        sources: sourcesFor(question),
        model: 'qwen-plus',
        createdAt: new Date().toISOString(),
      } as QaAnswer
    },
  },
  {
    method: 'POST',
    url: '/grainqa/report-advice',
    handler: async ({ body }) => {
      await sleep(700 + Math.floor(Math.random() * 500))
      const period: ReportPeriod = body?.period === 'month' ? 'month' : 'week'
      const scope = period === 'month' ? '本月' : '本周'
      return {
        id: genId(),
        answer: `${scope}粮情处置建议：\n1. 3号仓仓湿持续偏高（平均 71%），建议每日机械通风 4~6 小时并复测；\n2. 1号仓虫害预警未闭环，建议 3 日内完成虫情复测，必要时局部熏蒸；\n3. 各仓粮温平稳，维持常规测温频次，关注夜间温差与结露风险；\n4. 建议将 2号仓列入重点抽检，防范隐性霉变。`,
        sources: ['粮情日报', '告警中心', 'AI 大模型'],
        model: 'qwen-plus',
        createdAt: new Date().toISOString(),
      } as QaAnswer
    },
  },
  {
    method: 'GET',
    url: '/grainqas',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.title.toLowerCase().includes(kw) || x.source.toLowerCase().includes(kw))
      if (query.status) rows = rows.filter((x) => x.status === query.status)
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/grainqas/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/grainqas',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as GrainqaForm
      const row: Grainqa = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/grainqas/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Grainqa = { ...cur, ...(body as GrainqaForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/grainqas/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/grainqas',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])