import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Kb, KbAnswer, KbForm, KbHit, KbStatus } from './api'

const T = '2026-09-20T02:00:00.000Z'

const GB = '来源：GB/T 26882 系列国家标准《粮油储藏 粮情测控系统》。摘录要点：规定粮情测控系统的术语、组成与技术要求，用于粮堆温度、湿度（水分）等粮情参数的自动检测与控制，覆盖系统结构、性能指标与试验方法。本条为要点摘录，具体条款以标准原文为准。'
const LS = '来源：LS/T 1714 粮食行业标准。摘录要点：规定数字式粮情测控分机的术语和定义、技术要求、试验方法与检验规则，用于粮情测控系统中数字式分机的选型、检测与验收。本条为要点摘录，具体条款以标准原文为准。'
const POLICY = '来源：国粮仓〔2026〕197 号文件。要点摘录：围绕粮食仓储管理、质量安全与规范化作业提出的政策要求。本条仅记录文件要点，未转述条款原文，具体以文件原文为准。'

let items: Kb[] = [
  { id: '1880000000000000001', title: 'GB/T 26882《粮油储藏 粮情测控系统》系列标准（摘录）', category: '国家标准', content: GB, tags: '粮情测控,储藏,标准', status: '1', createdAt: T, updatedAt: T },
  { id: '1880000000000000002', title: 'LS/T 1714《粮油储藏 粮情测控 数字式粮情测控分机》（摘录）', category: '行业标准', content: LS, tags: '粮情测控,分机,标准', status: '1', createdAt: T, updatedAt: T },
  { id: '1880000000000000003', title: '国粮仓〔2026〕197 号（政策文件要点摘录）', category: '政策文件', content: POLICY, tags: '粮食仓储,政策,质量安全', status: '1', createdAt: T, updatedAt: T },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Kb, b: Kb) => b.id.localeCompare(a.id)

/** 片段数：按 400 字一片估算（不重叠），与后端 Chunk 大致对齐。 */
const chunkCount = () => items.reduce((sum, x) => sum + Math.max(1, Math.ceil(x.content.length / 400)), 0)

/** 从问题里抽取查询词：整句 + 相邻 bigram + 单字（与后端 CJK 分词同理，确定性）。 */
function termsOf(question: string): string[] {
  const q = question.trim()
  if (!q) return []
  const terms = new Set<string>([q])
  for (let i = 0; i + 1 < q.length; i++) terms.add(q.slice(i, i + 2))
  for (const ch of q) terms.add(ch)
  return Array.from(terms).filter(Boolean)
}

function snippetOf(content: string, terms: string[]): string {
  const hit = terms.find((t) => t.length >= 2 && content.includes(t))
  const at = hit ? content.indexOf(hit) : 0
  const start = Math.max(0, at - 20)
  const text = content.slice(start, start + 120)
  return `${start > 0 ? '…' : ''}${text}${start + 120 < content.length ? '…' : ''}`
}

/** 确定性检索：按命中词频打分，命中多的排前；无命中返回空。 */
function search(question: string): KbHit[] {
  const terms = termsOf(question)
  if (terms.length === 0) return []
  const hits: KbHit[] = []
  for (const doc of items) {
    const hay = `${doc.title}\n${doc.category}\n${doc.content}`
    let score = 0
    for (const t of terms) {
      const n = hay.split(t).length - 1
      score += n * (t.length >= 2 ? 2 : 1)
    }
    if (score > 0) {
      hits.push({ docId: doc.id, title: doc.title, category: doc.category, score, snippet: snippetOf(doc.content, terms) })
    }
  }
  hits.sort((a, b) => b.score - a.score || (a.docId < b.docId ? -1 : 1))
  return hits.slice(0, 5)
}

function answerFor(hits: KbHit[]): string {
  if (hits.length === 0) {
    return '知识库中没有检索到与该问题相关的文档片段，无法作答。'
  }
  const top = hits[0]
  return `根据知识库中检索到的片段：${top.snippet}\n\n以上为示例回答（命中来源：${top.title}【1】），实际由大模型基于命中片段生成。`
}

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/kb/status',
    handler: () => ({ enabled: true, model: 'qwen-plus', docs: items.length, chunks: chunkCount() }) as KbStatus,
  },
  {
    method: 'POST',
    url: '/kb/ask',
    handler: ({ body }) => {
      const question = String((body as { question?: string })?.question ?? '').trim()
      if (!question) mockError(400, 'question required')
      const hits = search(question)
      return { answer: answerFor(hits), enabled: true, hits } as KbAnswer
    },
  },
  {
    method: 'POST',
    url: '/kb/reindex',
    handler: () => ({ chunks: chunkCount() }),
  },
  {
    method: 'POST',
    url: '/kb/seed-standards',
    handler: () => ({ created: 0 }),
  },
  {
    method: 'GET',
    url: '/kbs',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.title.toLowerCase().includes(kw) || x.category.toLowerCase().includes(kw) || x.tags.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/kbs/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/kbs',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as KbForm
      const row: Kb = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/kbs/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Kb = { ...cur, ...(body as KbForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/kbs/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/kbs',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])