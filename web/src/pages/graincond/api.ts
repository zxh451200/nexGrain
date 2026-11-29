import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Graincond {
  id: string
  name: string
  warehouse: string
  metric: string
  value: number
  unit: string
  collectedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface GraincondForm {
  name: string
  warehouse: string
  metric: string
  value: number
  unit: string
  collectedAt: string | null
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type GraincondQuery = PageQuery

const KEY = ['graincond'] as const

export function useGraincondList(query: GraincondQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Graincond>>('/grainconds', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveGraincond() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: GraincondForm }) =>
      id ? api.put<Graincond>(`/grainconds/${id}`, data) : api.post<Graincond>('/grainconds', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteGrainconds() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/grainconds/${ids[0]}`) : api.del('/grainconds', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---------------------------------------------------------------------------
// 采集器（collectors）+ 趋势序列（series）+ 模拟采集（ingest）
// ---------------------------------------------------------------------------

/** 采集器 / 驱动列表（GET /grainconds/collectors）：P0 的 simulator + 驱动注册表；pointCounts 为各驱动可用测点数。 */
export interface CollectorsResponse {
  collectors: string[]
  pointCounts: Record<string, number>
}

/** 可用采集器（simulator + P1 驱动）与各驱动可用测点数；静态内容 5 分钟内不重复请求。 */
export function useGraincondCollectors() {
  return useQuery({
    queryKey: [...KEY, 'collectors'],
    queryFn: () => api.get<CollectorsResponse>('/grainconds/collectors'),
    staleTime: 5 * 60 * 1000,
  })
}

/** 序列上的一个点：采集时间（RFC3339）+ 读数。 */
export interface SeriesPoint {
  at: string
  value: number
}

/** 同一 metric 的点集（组内按时间升序）。 */
export interface SeriesGroup {
  metric: string
  unit: string
  points: SeriesPoint[]
}

/** GET /grainconds/series 返回体：start/end 为返回数据的时间跨度（无数据为空串），series 始终是数组。 */
export interface SeriesResponse {
  start: string
  end: string
  series: SeriesGroup[]
}

/** 序列查询：warehouse / metric / 时间窗（RFC3339 或 YYYY-MM-DD HH:mm:ss）/ limit（1..2000，缺省 200）。 */
export interface SeriesQuery {
  warehouse?: string
  metric?: string
  from?: string
  to?: string
  limit?: number
}

/** 仓房粮情历史序列（GET /grainconds/series）：from > to 或 limit 非法时后端返回 400。 */
export function useGraincondSeries(query: SeriesQuery) {
  return useQuery({
    queryKey: [...KEY, 'series', query],
    queryFn: () => api.get<SeriesResponse>('/grainconds/series', query),
    placeholderData: keepPreviousData,
    retry: false,
  })
}

/** 模拟采集结果（POST /grainconds/ingest）：source 为实际使用的采集器名，collected 为落库条数。 */
export interface IngestResult {
  source: string
  collected: number
}

// 采集语义：Ingest 为一次性触发采集 + 整批同事务落库（P0 来源为模拟器）。collector 缺省 simulator；
// 选真实驱动时测点取自「设备点表」，没有可用测点时后端返回 400。
/** 模拟采集（POST /grainconds/ingest?collector=...）：触发一次采集并落库，返回来源与落库条数。 */
export function useIngestGraincond() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (collector?: string) =>
      api.post<IngestResult>('/grainconds/ingest', undefined, {
        params: collector ? { collector } : undefined,
        silent: true,
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---------------------------------------------------------------------------
// 采集数据质量校验（dataqa）：缺失 / 超量程 / 冻结 / 跳变 / 时钟偏移 / 乱序重复
// ---------------------------------------------------------------------------

/** 质检项编码（与后端 internal/x/dataqa 的常量同步，勿改）。 */
export type DataQaCode = 'missing' | 'out_of_range' | 'frozen' | 'abrupt' | 'clock_skew' | 'time_order'

/** 一条待校验的采集读数；missing 表示未采到读数，range / prev 为可选项。 */
export interface DataQaPoint {
  metric: string
  name: string
  unit: string
  value: number
  missing: boolean
  collectedAt: string
  rangeMin?: number | null
  rangeMax?: number | null
  prevValue?: number | null
  prevAt?: string
}

/** 一条质检发现。 */
export interface DataQaFinding {
  index: number
  metric: string
  name: string
  code: DataQaCode
  severity: 'error' | 'warn'
  message: string
}

/** 质检汇总计数。 */
export interface DataQaSummary {
  total: number
  ok: number
  missing: number
  outOfRange: number
  frozen: number
  abrupt: number
  clockSkew: number
  timeOrder: number
}

/** 一次质检结果。 */
export interface DataQaReport {
  checkedAt: string
  summary: DataQaSummary
  findings: DataQaFinding[]
}

/** 质检项口径。 */
export interface DataQaCodeSpec {
  code: DataQaCode
  title: string
  severity: 'error' | 'warn'
  note: string
}

/** 质检口径（GET /grainconds/quality/spec）。 */
export interface DataQaSpec {
  source: string
  codes: DataQaCodeSpec[]
  thresholds: Record<string, number>
  maxStep: Record<string, number>
  note: string
}

/** 质检口径（GET /grainconds/quality/spec）：静态内容 10 分钟内不重复请求。 */
export function useDataQaSpec() {
  return useQuery({
    queryKey: [...KEY, 'quality', 'spec'],
    queryFn: () => api.get<DataQaSpec>('/grainconds/quality/spec'),
    staleTime: 10 * 60 * 1000,
  })
}

/** 对一批采集读数做质量校验（POST /grainconds/quality，只读不落库）。 */
export function runDataQa(points: DataQaPoint[]) {
  return api.post<DataQaReport>('/grainconds/quality', { points })
}

// ---------------------------------------------------------------------------
// 粮情趋势预测（forecast）：历史线性外推 + 预测期末风险打分 + 结露预测（只读）
// ---------------------------------------------------------------------------

/** 一个预测点：外推时间（RFC3339）+ 预测读数。 */
export interface ForecastPoint {
  at: string
  value: number
}

/** 单条 metric 的趋势外推结果：样本数、末值、趋势方向与每步斜率、horizon 个预测点。 */
export interface ForecastSeries {
  metric: string
  unit: string
  count: number
  last: number
  trend: 'rising' | 'falling' | 'flat'
  slope: number
  predicted: ForecastPoint[]
}

/** 单个风险维度的评分（0-100，越大越危险）与等级。 */
export interface ForecastRisk {
  score: number
  level: 'low' | 'medium' | 'high' | 'critical'
  factors: string[]
}

/** 预测期末风险：霉变 / 虫害。 */
export interface ForecastRisks {
  mold: ForecastRisk
  pest: ForecastRisk
}

/** GET /grainconds/forecast 返回体：condensation 仅在同时有粮温与仓湿时有值。 */
export interface ForecastResponse {
  warehouse: string
  horizon: number
  step: string
  series: ForecastSeries[]
  risks: ForecastRisks
  condensation: ForecastRisk | null
  advice: string[]
}

/** 预测查询：warehouse / metric / horizon（1..48，缺省 6）/ step（时长串如 "30m" "1h"）/ days（0..36500，缺省 0）。 */
export interface ForecastQuery {
  warehouse?: string
  metric?: string
  horizon?: number
  step?: string
  days?: number
}

/** 仓房粮情趋势预测（GET /grainconds/forecast）：horizon / step / days 非法时后端返回 400。 */
export function useGraincondForecast(query: ForecastQuery) {
  return useQuery({
    queryKey: [...KEY, 'forecast', query],
    queryFn: () => api.get<ForecastResponse>('/grainconds/forecast', query),
    placeholderData: keepPreviousData,
    retry: false,
  })
}
