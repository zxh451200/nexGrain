import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { DataQaCode, DataQaFinding, DataQaPoint, DataQaReport, DataQaSpec, DataQaSummary, ForecastResponse, ForecastRisk, Graincond, GraincondForm, SeriesGroup, SeriesResponse } from './api'

// 粮情检测（graincond）mock：真实粮库业务样例数据。含「1 号仓同一仓房 ≥2 个温度点」的一组数据。
let items: Graincond[] = [
  {
    id: '1880000000000000001',
    name: '1号仓-东1测温点',
    warehouse: '1号仓',
    metric: 'temperature',
    value: 22.5,
    unit: '℃',
    collectedAt: '2026-03-10T01:00:00.000Z',
    createdAt: '2026-03-10T01:00:00.000Z',
    updatedAt: '2026-03-10T01:01:00.000Z',
  },
  {
    id: '1880000000000000002',
    name: '1号仓-东2测温点',
    warehouse: '1号仓',
    metric: 'temperature',
    value: 23.1,
    unit: '℃',
    collectedAt: '2026-03-10T05:00:00.000Z',
    createdAt: '2026-03-10T05:00:00.000Z',
    updatedAt: '2026-03-10T05:01:00.000Z',
  },
  {
    id: '1880000000000000003',
    name: '1号仓-湿度测点',
    warehouse: '1号仓',
    metric: 'humidity',
    value: 63,
    unit: '%',
    collectedAt: '2026-03-10T01:00:00.000Z',
    createdAt: '2026-03-10T01:00:00.000Z',
    updatedAt: '2026-03-10T01:01:00.000Z',
  },
  {
    id: '1880000000000000004',
    name: '1号仓-气体测点',
    warehouse: '1号仓',
    metric: 'co2',
    value: 480,
    unit: 'ppm',
    collectedAt: '2026-03-10T01:00:00.000Z',
    createdAt: '2026-03-10T01:00:00.000Z',
    updatedAt: '2026-03-10T01:01:00.000Z',
  },
  {
    id: '1880000000000000005',
    name: '1号仓-磷化氢测点',
    warehouse: '1号仓',
    metric: 'ph3',
    value: 0,
    unit: 'ppm',
    collectedAt: '2026-03-10T01:00:00.000Z',
    createdAt: '2026-03-10T01:00:00.000Z',
    updatedAt: '2026-03-10T01:01:00.000Z',
  },
  {
    id: '1880000000000000006',
    name: '2号仓-东1测温点',
    warehouse: '2号仓',
    metric: 'temperature',
    value: 21.8,
    unit: '℃',
    collectedAt: '2026-03-11T02:00:00.000Z',
    createdAt: '2026-03-11T02:00:00.000Z',
    updatedAt: '2026-03-11T02:01:00.000Z',
  },
  {
    id: '1880000000000000007',
    name: '2号仓-水分测点',
    warehouse: '2号仓',
    metric: 'moisture',
    value: 13.2,
    unit: '%',
    collectedAt: '2026-03-11T02:00:00.000Z',
    createdAt: '2026-03-11T02:00:00.000Z',
    updatedAt: '2026-03-11T02:01:00.000Z',
  },
  {
    id: '1880000000000000008',
    name: '3号仓-东1测温点',
    warehouse: '3号仓',
    metric: 'temperature',
    value: 24.6,
    unit: '℃',
    collectedAt: '2026-03-12T02:30:00.000Z',
    createdAt: '2026-03-12T02:30:00.000Z',
    updatedAt: '2026-03-12T02:31:00.000Z',
  },
  {
    id: '1880000000000000009',
    name: '3号仓-湿度测点',
    warehouse: '3号仓',
    metric: 'humidity',
    value: 58,
    unit: '%',
    collectedAt: '2026-03-12T02:30:00.000Z',
    createdAt: '2026-03-12T02:30:00.000Z',
    updatedAt: '2026-03-12T02:31:00.000Z',
  },
  {
    id: '1880000000000000010',
    name: '4号仓-气体测点',
    warehouse: '4号仓',
    metric: 'co2',
    value: 620,
    unit: 'ppm',
    collectedAt: '2026-03-13T03:00:00.000Z',
    createdAt: '2026-03-13T03:00:00.000Z',
    updatedAt: '2026-03-13T03:01:00.000Z',
  },
]

// 可用采集器：P0 的 simulator + 驱动注册表（modbus / mqtt / rs485 / serial）；pointCounts 为设备点表里各驱动可用测点数。
const COLLECTORS = ['simulator', 'modbus', 'mqtt', 'rs485', 'serial']
const COLLECTOR_POINT_COUNTS: Record<string, number> = { modbus: 12, mqtt: 4, rs485: 6 }

const SERIES_DEFAULT_LIMIT = 200
const SERIES_MAX_LIMIT = 2000

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Graincond, b: Graincond) => b.id.localeCompare(a.id)

/** 解析时间参数：空串返回 null；非法返回 400（与后端 queryTime 口径一致）。 */
function parseSeriesTime(raw: unknown, label: string): Date | null {
  const v = String(raw ?? '').trim()
  if (!v) return null
  const d = new Date(v.length > 10 ? v.replace(' ', 'T') : v)
  if (Number.isNaN(d.getTime())) mockError(400, `${label} 时间格式不合法：${v}`)
  return d
}

/** 与后端 buildSeries 一致：按 collected_at 升序按 metric 分组，组内时间升序，组按 metric 字典序。 */
function buildSeries(rows: Graincond[]): SeriesResponse {
  const groups = new Map<string, SeriesGroup>()
  let start = ''
  let end = ''
  for (const r of rows) {
    const at = String(r.collectedAt)
    let g = groups.get(r.metric)
    if (!g) {
      g = { metric: r.metric, unit: r.unit, points: [] }
      groups.set(r.metric, g)
    }
    if (!g.unit) g.unit = r.unit
    g.points.push({ at, value: r.value })
    if (!start || at < start) start = at
    if (!end || at > end) end = at
  }
  const series = Array.from(groups.keys()).sort().map((k) => groups.get(k) as SeriesGroup)
  return { start, end, series }
}

// ---------------------------------------------------------------------------
// 采集数据质量校验（dataqa）：缺失 / 超量程 / 冻结 / 跳变 / 时钟偏移 / 乱序重复
// ---------------------------------------------------------------------------

/** 质检口径（与后端 internal/x/dataqa 的 SpecDoc 一致）。 */
const DATAQA_SPEC: DataQaSpec = {
  source: '采集数据质量校验（工程默认口径）',
  codes: [
    { code: 'missing', title: '缺失', severity: 'error', note: '未采到读数（传感器无响应 / 采集失败）' },
    { code: 'out_of_range', title: '超量程', severity: 'error', note: '读数越出传感器量程上下限' },
    { code: 'frozen', title: '冻结', severity: 'warn', note: '与上一条读数完全相同，疑似传感器卡死' },
    { code: 'abrupt', title: '跳变', severity: 'warn', note: '较上一条读数变化超过该指标阈值' },
    { code: 'clock_skew', title: '时钟偏移', severity: 'warn', note: '采集时间与服务端时间偏差超阈值（时间同步 / NTP）或数据陈旧' },
    { code: 'time_order', title: '乱序 / 重复', severity: 'warn', note: '采集时间不晚于上一条' },
  ],
  thresholds: { clockSkewSeconds: 300, staleSeconds: 86400 },
  maxStep: { temperature: 5, moisture: 1.5, humidity: 15, co2: 800, ph3: 1, pest: 5 },
  note: '阈值为工程默认值，可按测点 / 仓房调整；接入现场后以甲方点表与现场标定为准。',
}

/** 与后端 dataqa.Evaluate 逐条一致的质检实现（纯函数）。 */
function evalDataQa(points: DataQaPoint[]): DataQaReport {
  const now = Date.now()
  const skewMs = DATAQA_SPEC.thresholds.clockSkewSeconds * 1000
  const staleMs = DATAQA_SPEC.thresholds.staleSeconds * 1000
  const findings: DataQaFinding[] = []
  const summary: DataQaSummary = { total: points.length, ok: 0, missing: 0, outOfRange: 0, frozen: 0, abrupt: 0, clockSkew: 0, timeOrder: 0 }
  const parse = (s: string): number | null => {
    const v = String(s ?? '').trim()
    if (!v) return null
    const t = Date.parse(v.replace(' ', 'T'))
    return Number.isNaN(t) ? null : t
  }
  points.forEach((pt, i) => {
    const idx = i + 1
    const before = findings.length
    const add = (code: DataQaCode, severity: 'error' | 'warn', message: string) =>
      findings.push({ index: idx, metric: pt.metric, name: pt.name, code, severity, message })
    if (pt.missing) {
      add('missing', 'error', '缺失：未采到读数')
    } else {
      if (pt.rangeMin !== null && pt.rangeMin !== undefined && pt.value < pt.rangeMin) add('out_of_range', 'error', '超量程：' + pt.value.toFixed(2) + ' 低于下限 ' + pt.rangeMin.toFixed(2))
      if (pt.rangeMax !== null && pt.rangeMax !== undefined && pt.value > pt.rangeMax) add('out_of_range', 'error', '超量程：' + pt.value.toFixed(2) + ' 高于上限 ' + pt.rangeMax.toFixed(2))
      if (pt.prevValue !== null && pt.prevValue !== undefined) {
        if (pt.value === pt.prevValue) add('frozen', 'warn', '冻结：与上一条读数相同（' + pt.value.toFixed(2) + '）')
        const step = DATAQA_SPEC.maxStep[pt.metric] as number | undefined
        if (step !== undefined && Math.abs(pt.value - pt.prevValue) > step) add('abrupt', 'warn', '跳变：较上一条变化 ' + Math.abs(pt.value - pt.prevValue).toFixed(2) + ' 超过阈值 ' + step.toFixed(2))
      }
    }
    const ts = parse(pt.collectedAt)
    if (ts !== null) {
      if (ts > now + skewMs) add('clock_skew', 'warn', '时钟偏移：采集时间晚于服务端时间超过阈值（检查时间同步 / NTP）')
      else if (now - ts > staleMs) add('clock_skew', 'warn', '时钟偏移：采集时间早于服务端时间超过阈值（数据陈旧）')
      const prev = parse(pt.prevAt ?? '')
      if (prev !== null && !(ts > prev)) add('time_order', 'warn', '乱序 / 重复：采集时间不晚于上一条')
    } else if (!pt.missing) {
      add('clock_skew', 'warn', '时钟偏移：采集时间缺失或不可解析')
    }
    if (findings.length === before) summary.ok++
  })
  for (const f of findings) {
    if (f.code === 'missing') summary.missing++
    else if (f.code === 'out_of_range') summary.outOfRange++
    else if (f.code === 'frozen') summary.frozen++
    else if (f.code === 'abrupt') summary.abrupt++
    else if (f.code === 'clock_skew') summary.clockSkew++
    else if (f.code === 'time_order') summary.timeOrder++
  }
  return { checkedAt: new Date().toISOString(), summary, findings }
}

// ---------------------------------------------------------------------------
// 粮情趋势预测（forecast）：历史最小二乘线性外推 + 期末风险打分 + 结露预测
// ---------------------------------------------------------------------------

const FORECAST_DEFAULT_HORIZON = 6
const FORECAST_MAX_HORIZON = 48
const FORECAST_DEFAULT_STEP_MS = 60 * 60 * 1000
const FORECAST_MAX_STEP_MS = 24 * 60 * 60 * 1000
const FORECAST_MAX_DAYS = 36500
const TREND_EPSILON = 1e-9

/** 解析 Go 风格时长串（如 "30m" "1h" "1h0m0s" "1.5h"）；非法返回 null。 */
function parseGoDuration(raw: string): number | null {
  const s = raw.trim()
  if (!s) return null
  const re = /([0-9]+(?:\.[0-9]+)?)(ns|us|µs|ms|s|m|h)/g
  let ms = 0
  let last = 0
  let m: RegExpExecArray | null
  while ((m = re.exec(s)) !== null) {
    if (m.index !== last) return null
    last = m.index + m[0].length
    const n = Number(m[1])
    switch (m[2]) {
      case 'h':
        ms += n * 3600000
        break
      case 'm':
        ms += n * 60000
        break
      case 's':
        ms += n * 1000
        break
      case 'ms':
        ms += n
        break
      case 'us':
      case 'µs':
        ms += n / 1000
        break
      default:
        ms += n / 1000000
    }
  }
  if (last === 0 || last !== s.length) return null
  return ms
}

/** 把毫秒时长格式化成 Go 的 Duration.String() 口径（如 "1h0m0s" "30m0s" "1m30s"）。 */
function goDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms === 0) return '0s'
  const sign = ms < 0 ? '-' : ''
  const u = Math.abs(ms)
  if (u < 1000) return `${sign}${Math.round(u)}ms`
  const whole = Math.floor(u / 1000)
  const fracNs = Math.round((u / 1000 - whole) * 1e9)
  const frac = fracNs ? `.${String(fracNs).padStart(9, '0').replace(/0+$/, '')}` : ''
  const h = Math.floor(whole / 3600)
  const m = Math.floor((whole % 3600) / 60)
  const s = whole % 60
  if (h > 0) return `${sign}${h}h${m}m${s}${frac}s`
  if (m > 0) return `${sign}${m}m${s}${frac}s`
  return `${sign}${s}${frac}s`
}

const clamp100 = (v: number) => (Number.isNaN(v) ? 0 : Math.min(100, Math.max(0, v)))
const round1 = (v: number) => Math.round(v * 10) / 10
const round4 = (v: number) => Math.round(v * 10000) / 10000

/** 最小二乘线性回归（x = 序号 0..n-1）：返回斜率与截距；少于 2 个点时斜率记 0。 */
function linreg(values: number[]): { slope: number; intercept: number } {
  const n = values.length
  if (n === 0) return { slope: 0, intercept: 0 }
  if (n === 1) return { slope: 0, intercept: values[0] }
  let sumX = 0
  let sumY = 0
  let sumXY = 0
  let sumXX = 0
  for (let i = 0; i < n; i++) {
    sumX += i
    sumY += values[i]
    sumXY += i * values[i]
    sumXX += i * i
  }
  const den = n * sumXX - sumX * sumX
  if (den === 0) return { slope: 0, intercept: sumY / n }
  const slope = (n * sumXY - sumX * sumY) / den
  return { slope, intercept: sumY / n - slope * (sumX / n) }
}

/** 等级映射（与后端 aimodel.levelFor 一致）：<30 low，<55 medium，<75 high，否则 critical。 */
function levelFor(score: number): ForecastRisk['level'] {
  const s = clamp100(score)
  if (s < 30) return 'low'
  if (s < 55) return 'medium'
  if (s < 75) return 'high'
  return 'critical'
}

/** 霉变风险（对齐后端 aimodel.MoldRisk，虫害计数固定为 0）：水分 / 粮温 / CO2 / 储藏天数加权。 */
function moldRisk(temp: number, moisture: number, co2: number, days: number): ForecastRisk {
  const w = clamp100(((moisture - 13) / 3) * 100)
  const t = clamp100(((temp - 20) / 10) * 100)
  const c = clamp100(((co2 - 600) / 900) * 100)
  const d = clamp100((days / 180) * 100)
  const score = clamp100(w * 0.4 + t * 0.3 + c * 0.2 + d * 0.1)
  const factors: string[] = []
  if (moisture >= 14) factors.push(`水分 ${moisture.toFixed(1)}% ≥ 14% 高水分`)
  if (temp >= 25) factors.push(`粮温 ${temp.toFixed(1)}℃ ≥ 25℃ 高温`)
  if (co2 >= 1000) factors.push(`CO2 ${co2.toFixed(0)}ppm 异常升高`)
  if (days >= 90) factors.push(`储藏 ${days} 天 ≥ 90 天 久储`)
  return { score: round1(score), level: levelFor(score), factors }
}

/** 虫害风险（对齐后端 aimodel.PestRisk，虫害计数固定为 0）：粮温 + 水分共同驱动。 */
function pestRisk(temp: number, moisture: number): ForecastRisk {
  const t = clamp100(((temp - 15) / 20) * 100)
  const w = clamp100(((moisture - 12) / 4) * 100)
  const score = clamp100(t * 0.15 + w * 0.1)
  const factors: string[] = []
  if (temp >= 25) factors.push(`粮温 ${temp.toFixed(1)}℃ ≥ 25℃ 利于害虫繁殖`)
  if (moisture >= 14) factors.push(`水分 ${moisture.toFixed(1)}% ≥ 14% 利于害虫滋生`)
  return { score: round1(score), level: levelFor(score), factors }
}

/** 结露风险（对齐后端 aimodel.CondensationRisk）：粮温与露点温差越小越易结露。 */
function condensationRisk(grainTemp: number, rhPercent: number): ForecastRisk {
  if (rhPercent <= 0) return { score: 0, level: 'low', factors: [] }
  const rh = rhPercent > 100 ? 100 : rhPercent
  const a = 17.27
  const b = 237.7
  let dew: number
  if (b + grainTemp === 0) {
    dew = round1(grainTemp)
  } else {
    const alpha = (a * grainTemp) / (b + grainTemp) + Math.log(rh / 100)
    const den = a - alpha
    dew = den === 0 ? round1(grainTemp) : round1((b * alpha) / den)
  }
  const margin = round1(grainTemp - dew)
  const score = clamp100(((4 - margin) / 4) * 100)
  const factors: string[] = []
  if (rhPercent >= 85) factors.push(`仓湿 ${rhPercent.toFixed(0)}% ≥ 85% 空气接近饱和`)
  if (margin <= 2) factors.push(`粮温与露点仅差 ${margin.toFixed(1)}℃（露点 ${dew.toFixed(1)}℃）易结露`)
  return { score: round1(score), level: levelFor(score), factors }
}

/** 依据预测期末风险给 1 条中文处置建议（确定性）。 */
function forecastAdvice(mold: ForecastRisk['level'], pest: ForecastRisk['level'], condensation: ForecastRisk['level'] | null): string {
  const severe = (l: ForecastRisk['level']) => l === 'critical' || l === 'high'
  if (mold === 'critical' || pest === 'critical') return '预测期末风险已达严重级：建议立即通风降温、排查虫情并启动处置流程（必要时熏蒸），并留痕。'
  if (severe(mold) || severe(pest)) return '预测期末风险偏高：建议加强通风、加密测温测气频次并复核水分。'
  if (mold === 'medium' || pest === 'medium') return '预测期末存在中等风险：建议按周期巡仓，跟踪温湿度与 CO2 变化趋势。'
  if (condensation !== null && severe(condensation)) return '存在结露风险：建议降低仓湿 / 提高粮温至露点以上，避免粮面结露引发霉变。'
  return '预测期末各维度正常：保持现有保管措施，按周期巡仓即可。'
}
// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/grainconds',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.name.toLowerCase().includes(kw) || x.warehouse.toLowerCase().includes(kw) || x.metric.toLowerCase().includes(kw) || x.unit.toLowerCase().includes(kw))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  {
    method: 'GET',
    url: '/grainconds/collectors',
    handler: () => ({ collectors: COLLECTORS, pointCounts: COLLECTOR_POINT_COUNTS }),
  },
  {
    method: 'GET',
    url: '/grainconds/series',
    handler: ({ query }) => {
      const limitRaw = String(query.limit ?? '').trim()
      let limit = SERIES_DEFAULT_LIMIT
      if (limitRaw) {
        const n = Number(limitRaw)
        if (!Number.isInteger(n) || n < 1 || n > SERIES_MAX_LIMIT) mockError(400, `limit 需在 1..${SERIES_MAX_LIMIT}，得到 ${limitRaw}`)
        limit = n
      }
      const from = parseSeriesTime(query.from, 'from')
      const to = parseSeriesTime(query.to, 'to')
      if (from && to && from.getTime() > to.getTime()) mockError(400, 'from 不能晚于 to')
      const warehouse = String(query.warehouse ?? '').trim()
      const metric = String(query.metric ?? '').trim()
      const rows = items
        .filter((x) => x.collectedAt !== null)
        .filter((x) => (warehouse ? x.warehouse === warehouse : true))
        .filter((x) => (metric ? x.metric === metric : true))
        .filter((x) => (from ? new Date(String(x.collectedAt)).getTime() >= from.getTime() : true))
        .filter((x) => (to ? new Date(String(x.collectedAt)).getTime() <= to.getTime() : true))
        .sort((a, b) => String(a.collectedAt).localeCompare(String(b.collectedAt)))
        .slice(0, limit)
      return buildSeries(rows)
    },
  },
  { method: 'GET', url: '/grainconds/quality/spec', handler: () => DATAQA_SPEC },
  { method: 'POST', url: '/grainconds/quality', handler: ({ body }) => evalDataQa((((body as { points?: DataQaPoint[] }) || {}).points) || []) },
  {
    // 趋势预测（GET /grainconds/forecast）：按 warehouse / metric 过滤历史序列，逐 metric 最小二乘外推
    // horizon 步并给期末霉变 / 虫害风险与结露预测（只读、不落库）；horizon / step / days 非法 → 400。
    method: 'GET',
    url: '/grainconds/forecast',
    handler: ({ query }) => {
      const horizonRaw = String(query.horizon ?? '').trim()
      let horizon = FORECAST_DEFAULT_HORIZON
      if (horizonRaw) {
        const n = Number(horizonRaw)
        if (!Number.isInteger(n) || n < 1 || n > FORECAST_MAX_HORIZON) mockError(400, `horizon 需在 1..${FORECAST_MAX_HORIZON}，得到 ${horizonRaw}`)
        horizon = n
      }
      const stepRaw = String(query.step ?? '').trim()
      let stepMs = FORECAST_DEFAULT_STEP_MS
      if (stepRaw) {
        const parsed = parseGoDuration(stepRaw)
        if (parsed === null || parsed <= 0 || parsed > FORECAST_MAX_STEP_MS) mockError(400, `step 需为 (0, 24h] 的时长，得到 ${stepRaw}`)
        stepMs = parsed
      }
      const daysRaw = String(query.days ?? '').trim()
      let days = 0
      if (daysRaw) {
        const n = Number(daysRaw)
        if (!Number.isInteger(n) || n < 0 || n > FORECAST_MAX_DAYS) mockError(400, `days 需在 0..${FORECAST_MAX_DAYS}，得到 ${daysRaw}`)
        days = n
      }
      const warehouse = String(query.warehouse ?? '').trim()
      const metric = String(query.metric ?? '').trim()

      const rows = items
        .filter((x) => x.collectedAt !== null)
        .filter((x) => (warehouse ? x.warehouse === warehouse : true))
        .filter((x) => (metric ? x.metric === metric : true))
        .sort((a, b) => String(a.collectedAt).localeCompare(String(b.collectedAt)))

      const byMetric = new Map<string, Graincond[]>()
      for (const r of rows) {
        const list = byMetric.get(r.metric) ?? []
        list.push(r)
        byMetric.set(r.metric, list)
      }

      const series: ForecastResponse['series'] = []
      const forecasted: Record<string, number | undefined> = {}
      for (const key of Array.from(byMetric.keys()).sort()) {
        const group = byMetric.get(key) ?? []
        const values = group.map((r) => r.value)
        const lastAt = new Date(String(group[group.length - 1].collectedAt)).getTime()
        const { slope, intercept } = linreg(values)
        const trend = slope > TREND_EPSILON ? 'rising' : slope < -TREND_EPSILON ? 'falling' : 'flat'
        const predicted: { at: string; value: number }[] = []
        for (let k = 1; k <= horizon; k++) {
          predicted.push({
            at: new Date(lastAt + k * stepMs).toISOString(),
            value: round1(intercept + slope * (values.length - 1 + k)),
          })
        }
        series.push({
          metric: key,
          unit: group.find((r) => r.unit)?.unit ?? '',
          count: values.length,
          last: round1(values[values.length - 1]),
          trend,
          slope: round4(slope),
          predicted,
        })
        forecasted[key] = predicted.length ? predicted[predicted.length - 1].value : values[values.length - 1]
      }

      const risks = {
        mold: moldRisk(forecasted.temperature ?? 0, forecasted.moisture ?? 0, forecasted.co2 ?? 0, days),
        pest: pestRisk(forecasted.temperature ?? 0, forecasted.moisture ?? 0),
      }
      const fTemp = forecasted.temperature
      const fRh = forecasted.humidity
      const condensation = fTemp !== undefined && fRh !== undefined ? condensationRisk(fTemp, fRh) : null
      const advice = [forecastAdvice(risks.mold.level, risks.pest.level, condensation ? condensation.level : null)]

      return { warehouse, horizon, step: goDuration(stepMs), series, risks, condensation, advice }
    },
  },
  { method: 'GET', url: '/grainconds/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/grainconds',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as GraincondForm
      const row: Graincond = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    // 模拟采集：一次触发采集 + 整批落库（P0 来源为模拟器）；未知驱动且无可用测点时 400。
    method: 'POST',
    url: '/grainconds/ingest',
    handler: ({ query }) => {
      const name = String(query.collector ?? '').trim()
      if (name && name !== 'simulator' && !COLLECTOR_POINT_COUNTS[name]) {
        mockError(400, `采集器 ${name} 没有可用测点：请先在「设备点表」导入协议归属该驱动的启用测点`)
      }
      const now = new Date().toISOString()
      const samples: Graincond[] = [
        { id: genId(), name: 'sim-1', warehouse: '1号仓', metric: 'temperature', value: 22.5, unit: '℃', collectedAt: now, createdAt: now, updatedAt: now },
        { id: genId(), name: 'sim-1', warehouse: '1号仓', metric: 'humidity', value: 63, unit: '%', collectedAt: now, createdAt: now, updatedAt: now },
        { id: genId(), name: 'sim-1', warehouse: '1号仓', metric: 'co2', value: 480, unit: 'ppm', collectedAt: now, createdAt: now, updatedAt: now },
        { id: genId(), name: 'sim-1', warehouse: '1号仓', metric: 'ph3', value: 0, unit: 'ppm', collectedAt: now, createdAt: now, updatedAt: now },
      ]
      items = [...items, ...samples]
      return { source: name || 'simulator', collected: samples.length }
    },
  },
  {
    method: 'PUT',
    url: '/grainconds/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Graincond = { ...cur, ...(body as GraincondForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/grainconds/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/grainconds',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
