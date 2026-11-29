import { useQuery } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page } from '@/framework/request/types'

/** GET /reports/overview 的返回体（report 模块只读聚合，见 docs-biz/03）。 */
export interface ScreenOverview {
  warehouses: number
  devices: number
  onlineDevices: number
  alarmsToday: number
  alarmsByLevel: Record<string, number>
  stockTotal: number
  avgGrainTemp: number | null
}

/** 大屏用到的告警最小字段集（GET /alarms 列表项）。 */
export interface ScreenAlarm {
  id: string
  ruleName: string
  level: string
  metric: string
  status: string
  createdAt: string
}

/** 库区总览聚合：与工作台复用同一后端接口（非独立重复开发）。 */
export function useScreenOverview() {
  return useQuery({
    queryKey: ['screen', 'overview'],
    queryFn: () => api.get<ScreenOverview>('/reports/overview'),
    staleTime: 60_000,
    retry: false,
  })
}

/** 最近告警：预警处置场景用；未处置（status=open）在页面内高亮。 */
export function useRecentAlarms() {
  return useQuery({
    queryKey: ['screen', 'alarms'],
    queryFn: () => api.get<Page<ScreenAlarm>>('/alarms', { page: 1, pageSize: 20 }),
    staleTime: 60_000,
    retry: false,
  })
}

/** 大屏趋势用到的采集记录字段（GET /grainconds 列表项）。 */
export interface ScreenGrainCond {
  id: string
  warehouse: string
  metric: string
  value: number
  unit: string
  collectedAt: string | null
}

/** 最近粮情采集记录：与粮情模块同一数据源（非独立重复开发）。 */
export function useRecentGrainConds() {
  return useQuery({
    queryKey: ['screen', 'grainconds'],
    queryFn: () => api.get<Page<ScreenGrainCond>>('/grainconds', { page: 1, pageSize: 60 }),
    staleTime: 60_000,
    retry: false,
  })
}

/** 趋势序列：real=false 时即下文的演示序列（页面据此显示对应说明文案）。 */
export interface TrendSeries {
  labels: string[]
  names: string[]
  temp: number[][]
  humidity: number[]
  real: boolean
  rows: number
}

const METRIC_TEMP = /temp|温度|粮温/i
const METRIC_HUMID = /humid|湿/i
const byTime = (a: ScreenGrainCond, b: ScreenGrainCond) => String(a.collectedAt).localeCompare(String(b.collectedAt))

/**
 * 把采集记录整理成趋势序列：温度按仓房分组，取点数最多的前 3 个仓房（每组至少 2 个点才算可用）；
 * 湿度过少或无温度数据时回落演示序列并置 real=false。纯粹函数，便于单测/复用。
 */
export function buildTrend(rows: ScreenGrainCond[], demo: { labels: string[]; temp: number[][]; humidity: number[] }): TrendSeries {
  const usable = (list: ScreenGrainCond[]) =>
    list.filter((r) => r.collectedAt && Number.isFinite(Number(r.value)))
  const group = (list: ScreenGrainCond[]) => {
    const map = new Map<string, ScreenGrainCond[]>()
    for (const row of list) {
      const key = row.warehouse || '-'
      const arr = map.get(key)
      if (arr) arr.push(row)
      else map.set(key, [row])
    }
    return [...map.entries()].sort((a, b) => b[1].length - a[1].length).filter(([, l]) => l.length >= 2)
  }
  const groups = group(usable(rows.filter((r) => METRIC_TEMP.test(r.metric)))).slice(0, 3)
  if (groups.length === 0) return { ...demo, names: demo.temp.map(() => ''), real: false, rows: rows.length }
  const sorted = groups.map(([, list]) => list.slice().sort(byTime))
  const humid = group(usable(rows.filter((r) => METRIC_HUMID.test(r.metric))))
  return {
    labels: sorted[0].map((r) => String(r.collectedAt).slice(5, 10)),
    names: groups.map(([name]) => name),
    temp: sorted.map((list) => list.map((r) => Number(r.value))),
    humidity: humid.length ? humid[0][1].slice().sort(byTime).map((r) => Number(r.value)) : demo.humidity,
    real: true,
    rows: rows.length,
  }
}
