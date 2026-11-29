import { defineMock, genId, mockError } from '@/framework/request/mock'
import type {
  AiInput,
  AiResult,
  Alarm,
  AlarmForm,
  HealthDimension,
  HealthGrade,
  HealthResult,
  RiskAssessment,
  RiskLevel,
  RuleCondition,
  RuleDryRunInput,
  RuleDryRunResult,
  RuleLogic,
  RuleOp,
} from './api'

/** P0 示例规则：指标/阈值取自 docs-biz/04「报警规则明细」示例表；等级码 low/medium/high/critical，处置状态 open/acked/resolved。 */
let items: Alarm[] = [
  {
    id: '1880000000000000011',
    ruleName: '粮温高温报警',
    level: 'high',
    metric: 'temperature',
    threshold: 25,
    status: 'open',
    createdAt: '2026-06-18T00:12:00.000Z',
    updatedAt: '2026-06-18T00:12:00.000Z',
  },
  {
    id: '1880000000000000012',
    ruleName: '粮温趋势报警（接近上限）',
    level: 'medium',
    metric: 'temperature',
    threshold: 23,
    status: 'open',
    createdAt: '2026-06-17T22:40:00.000Z',
    updatedAt: '2026-06-17T22:40:00.000Z',
  },
  {
    id: '1880000000000000013',
    ruleName: '水分超标报警',
    level: 'high',
    metric: 'moisture',
    threshold: 13.5,
    status: 'acked',
    createdAt: '2026-06-17T09:05:00.000Z',
    updatedAt: '2026-06-17T10:30:00.000Z',
  },
  {
    id: '1880000000000000014',
    ruleName: 'CO2 升高报警',
    level: 'critical',
    metric: 'co2',
    threshold: 1500,
    status: 'open',
    createdAt: '2026-06-16T18:22:00.000Z',
    updatedAt: '2026-06-16T18:22:00.000Z',
  },
  {
    id: '1880000000000000015',
    ruleName: '磷化氢浓度报警（熏蒸期间）',
    level: 'critical',
    metric: 'ph3',
    threshold: 1000,
    status: 'resolved',
    createdAt: '2026-06-12T02:15:00.000Z',
    updatedAt: '2026-06-14T16:48:00.000Z',
  },
  {
    id: '1880000000000000016',
    ruleName: '数量账实偏差报警',
    level: 'critical',
    metric: 'deviation',
    threshold: 2,
    status: 'acked',
    createdAt: '2026-06-11T07:31:00.000Z',
    updatedAt: '2026-06-11T08:02:00.000Z',
  },
  {
    id: '1880000000000000017',
    ruleName: '仓门异动报警（非作业时段）',
    level: 'high',
    metric: 'door_event',
    threshold: 1,
    status: 'open',
    createdAt: '2026-06-10T23:47:00.000Z',
    updatedAt: '2026-06-10T23:47:00.000Z',
  },
  {
    id: '1880000000000000018',
    ruleName: '设备在线率偏低报警',
    level: 'medium',
    metric: 'online_rate',
    threshold: 95,
    status: 'resolved',
    createdAt: '2026-06-08T11:20:00.000Z',
    updatedAt: '2026-06-08T15:10:00.000Z',
  },
  {
    id: '1880000000000000019',
    ruleName: '虫害风险报警',
    level: 'medium',
    metric: 'pest_count',
    threshold: 5,
    status: 'open',
    createdAt: '2026-06-05T05:58:00.000Z',
    updatedAt: '2026-06-05T05:58:00.000Z',
  },
]

/** 处置状态白名单与流转（复刻后端 internal/modules/alarm/rule.go 的 checkTransition）。 */
const ALARM_STATUS: string[] = ['open', 'acked', 'resolved']

/** 处置闭环流转校验：同状态幂等；只允许 open -> acked -> resolved 逐级推进，空状态视为 open。 */
function checkTransition(from: string, to: string) {
  const cur = from === '' ? 'open' : from
  if (cur === to) return
  if ((cur === 'open' && to === 'acked') || (cur === 'acked' && to === 'resolved')) return
  mockError(400, '处置状态只能按 open -> acked -> resolved 逐级推进，当前 ' + cur + ' 不能改为 ' + to)
}

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Alarm, b: Alarm) => b.id.localeCompare(a.id)

const clampScore = (n: number) => Math.max(0, Math.min(100, Math.round(n)))
const scoreLevel = (score: number): RiskLevel =>
  score >= 80 ? 'critical' : score >= 60 ? 'high' : score >= 40 ? 'medium' : 'low'
const RISK_ORDER: RiskLevel[] = ['low', 'medium', 'high', 'critical']

/** 确定性 AI 风险：水分/湿度偏高、虫害计数/CO2 偏高时等级更高。 */
function evaluateRisk(input: AiInput): AiResult {
  const { temp, moisture, co2, days, pestCount, humidity } = input
  const moldFactors: string[] = []
  let moldScore = 25
  if (moisture >= 14) {
    moldScore += 30
    moldFactors.push(`水分 ${moisture}% ≥ 14%`)
  } else if (moisture >= 13) {
    moldScore += 15
    moldFactors.push(`水分 ${moisture}% 偏高`)
  }
  if (humidity !== undefined && humidity >= 75) {
    moldScore += 15
    moldFactors.push(`相对湿度 ${humidity}% ≥ 75%`)
  }
  if (temp >= 20 && temp <= 35) {
    moldScore += 10
    moldFactors.push(`粮温 ${temp}℃ 处于霉变活跃区`)
  }
  if (days >= 180) {
    moldScore += 10
    moldFactors.push(`储藏 ${days} 天，陈粮风险上升`)
  }
  const pestFactors: string[] = []
  let pestScore = 20
  if (pestCount >= 5) {
    pestScore += 40
    pestFactors.push(`虫害计数 ${pestCount} ≥ 5`)
  } else if (pestCount > 0) {
    pestScore += pestCount * 6
    pestFactors.push(`检出虫害 ${pestCount} 头`)
  }
  if (co2 >= 1000) {
    pestScore += 25
    pestFactors.push(`CO2 ${co2}ppm ≥ 1000ppm`)
  }
  if (temp >= 20) {
    pestScore += 10
    pestFactors.push(`粮温 ${temp}℃ 利于虫害繁殖`)
  }
  const mold: RiskAssessment = { score: clampScore(moldScore), level: scoreLevel(moldScore), factors: moldFactors }
  const pest: RiskAssessment = { score: clampScore(pestScore), level: scoreLevel(pestScore), factors: pestFactors }
  const level = RISK_ORDER.indexOf(mold.level) >= RISK_ORDER.indexOf(pest.level) ? mold.level : pest.level
  return { mold, pest, level }
}

const OP_LABEL: Record<RuleOp, string> = { gt: '>', gte: '≥', lt: '<', lte: '≤', eq: '=', ne: '≠' }

function evalCondition(cond: RuleCondition, readings: Record<string, number>): { ok: boolean; text: string } {
  const reading = readings[cond.metric]
  if (reading === undefined) return { ok: false, text: `${cond.metric} 缺少读数` }
  let ok = false
  switch (cond.op) {
    case 'gt':
      ok = reading > cond.value
      break
    case 'gte':
      ok = reading >= cond.value
      break
    case 'lt':
      ok = reading < cond.value
      break
    case 'lte':
      ok = reading <= cond.value
      break
    case 'eq':
      ok = reading === cond.value
      break
    case 'ne':
      ok = reading !== cond.value
      break
  }
  return { ok, text: `${cond.metric}(${reading}) ${OP_LABEL[cond.op]} ${cond.value}` }
}

/** 规则干跑：按 logic 聚合各条件求值结果，只返回命中与否。 */
function dryRun(input: RuleDryRunInput): RuleDryRunResult {
  const conditions = input.conditions ?? []
  const readings = input.readings ?? {}
  const logic: RuleLogic = input.logic === 'or' ? 'or' : 'and'
  const results = conditions.map((c) => evalCondition(c, readings))
  const matched = results.length > 0 && (logic === 'or' ? results.some((r) => r.ok) : results.every((r) => r.ok))
  const joiner = logic === 'or' ? ' 或 ' : ' 且 '
  const reason =
    results.length === 0
      ? '规则未包含任何条件'
      : `${logic === 'or' ? '任一条件满足' : '全部条件满足'}则命中：${results
          .map((r) => `${r.text} [${r.ok ? '满足' : '不满足'}]`)
          .join(joiner)}`
  return { matched, level: input.level, reason }
}

function healthScore(body: AiInput): HealthResult {
  const clamp = (n: number) => Math.max(0, Math.min(100, n))
  const lin = (x: number, good: number, bad: number) => (bad === good ? 100 : clamp(100 - clamp(((x - good) / (bad - good)) * 100)))
  const { temp, moisture, co2, days, pestCount, humidity } = body
  const dimensions: HealthDimension[] = [
    { key: 'temp', score: lin(temp, 20, 38), note: temp >= 25 ? `粮温 ${temp}℃ 偏高，建议通风降温` : '' },
    { key: 'moisture', score: lin(moisture, 13, 17), note: moisture >= 14 ? `水分 ${moisture}% ≥ 14% 高于安全水分` : '' },
    { key: 'co2', score: lin(co2, 600, 2000), note: co2 >= 1000 ? `CO2 ${co2}ppm ≥ 1000ppm` : '' },
    { key: 'pest', score: lin(pestCount, 0, 20), note: pestCount >= 1 ? `检出虫害 ${pestCount} 头` : '' },
  ]
  if (humidity !== undefined && humidity > 0) {
    dimensions.push({ key: 'humidity', score: lin(humidity, 65, 90), note: humidity >= 75 ? `仓湿 ${humidity}% ≥ 75%` : '' })
  }
  dimensions.push({ key: 'age', score: lin(days, 180, 720), note: days >= 365 ? `储藏 ${days} 天 已满一年` : '' })
  const rounded = dimensions.map((d) => ({ ...d, score: Math.round(d.score * 10) / 10 }))
  const score = Math.round((rounded.reduce((s, d) => s + d.score, 0) / rounded.length) * 10) / 10
  const grade: HealthGrade = score >= 85 ? 'excellent' : score >= 70 ? 'good' : score >= 55 ? 'fair' : 'poor'
  const risks = evaluateRisk(body)
  const advice: string[] = []
  if (risks.level === 'critical') {
    advice.push('风险已达严重级：建议立即通风降温、排查虫情并启动处置流程。')
  } else if (risks.level === 'high') {
    advice.push('风险偏高：建议加强通风、加密测温测气频次并复核水分。')
  } else {
    advice.push('风险可控：建议按周期巡仓，跟踪温湿度与 CO2 变化趋势。')
  }
  if (moisture >= 14) advice.push('水分高于安全水分：优先安排干燥通风或机械通风降水。')
  if (temp >= 25) advice.push('粮温偏高：在气温较低的时段通风降温。')
  return { score, grade, dimensions: rounded, advice, risks: { mold: risks.mold, pest: risks.pest } }
}

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/alarms',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.ruleName.toLowerCase().includes(kw) || x.level.toLowerCase().includes(kw) || x.metric.toLowerCase().includes(kw) || x.status.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    method: 'POST',
    url: '/alarms/ai-evaluate',
    handler: ({ body }) => evaluateRisk(body as AiInput),
  },
  {
    method: 'POST',
    url: '/alarms/health-score',
    handler: ({ body }) => healthScore(body as AiInput),
  },
  {
    method: 'POST',
    url: '/alarms/evaluate',
    handler: ({ body }) => dryRun(body as RuleDryRunInput),
  },
  { method: 'GET', url: '/alarms/:id', handler: ({ params }) => find(params.id) },
  {
    // 处置闭环：open -> acked -> resolved，只允许逐级推进（同状态幂等），非法流转 400（与后端 rule.go 一致）
    method: 'POST',
    url: '/alarms/:id/status',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next = String((body as { status?: string } | undefined)?.status ?? '')
      if (!ALARM_STATUS.includes(next)) mockError(400, '非法的处置状态: ' + next)
      checkTransition(cur.status, next)
      const row: Alarm = { ...cur, status: next, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? row : x))
      return row
    },
  },
  {
    method: 'POST',
    url: '/alarms',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as AlarmForm
      const row: Alarm = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/alarms/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Alarm = { ...cur, ...(body as AlarmForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/alarms/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/alarms',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
