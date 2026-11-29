import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Alarm {
  id: string
  ruleName: string
  level: string
  metric: string
  threshold: number
  status: string
  createdAt: string
  updatedAt: string
}

export interface AlarmForm {
  ruleName: string
  level: string
  metric: string
  threshold: number
  status: string
}

/** 风险等级：low→chart-3 / medium→chart-4 / high·critical→destructive */
export type RiskLevel = 'low' | 'medium' | 'high' | 'critical'

export interface RiskAssessment {
  score: number
  level: RiskLevel
  factors: string[]
}

export interface AiInput {
  temp: number
  moisture: number
  co2: number
  days: number
  pestCount: number
  humidity?: number
}

export interface AiResult {
  mold: RiskAssessment
  pest: RiskAssessment
  level: RiskLevel
}

export interface AiRiskPair {
  mold: RiskAssessment
  pest: RiskAssessment
}

/** 健康等级：excellent→chart-2 / good→chart-3 / fair→chart-4 / poor→destructive */
export type HealthGrade = 'excellent' | 'good' | 'fair' | 'poor'

export interface HealthDimension {
  key: string
  score: number
  note: string
}

export interface HealthResult {
  score: number
  grade: HealthGrade
  dimensions: HealthDimension[]
  advice: string[]
  risks: AiRiskPair
}

export type RuleLogic = 'and' | 'or'
export type RuleOp = 'gt' | 'gte' | 'lt' | 'lte' | 'eq' | 'ne'

export interface RuleCondition {
  metric: string
  op: RuleOp
  value: number
}

export interface RuleDryRunInput {
  logic: RuleLogic
  conditions: RuleCondition[]
  level: string
  readings: Record<string, number>
}

export interface RuleDryRunResult {
  matched: boolean
  level: string
  reason: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type AlarmQuery = PageQuery

const KEY = ['alarm'] as const

export function useAlarmList(query: AlarmQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Alarm>>('/alarms', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveAlarm() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: AlarmForm }) =>
      id ? api.put<Alarm>(`/alarms/${id}`, data) : api.post<Alarm>('/alarms', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteAlarms() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/alarms/${ids[0]}`) : api.del('/alarms', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** AI 干跑：按储藏环境读数评估霉变/虫害风险，只读不落库。 */
export function useAIRisk() {
  return useMutation({
    mutationFn: (data: AiInput) => api.post<AiResult>('/alarms/ai-evaluate', data),
  })
}

/** 粮情健康综合评分：按储藏环境读数给出 0-100 健康分、维度明细与处置建议，只读不落库。 */
export function useHealthScore() {
  return useMutation({
    mutationFn: (data: AiInput) => api.post<HealthResult>('/alarms/health-score', data),
  })
}

/** 处置状态：open（新报）→ acked（已接单）→ resolved（已处置/归档），与后端处置闭环状态机一致。 */
export type AlarmStatus = 'open' | 'acked' | 'resolved'

/** 处置状态顺序：只允许逐级推进。 */
export const ALARM_STATUSES: AlarmStatus[] = ['open', 'acked', 'resolved']

/** 处置闭环推进：open → acked → resolved。后端只允许逐级推进（同状态幂等，跳级/回退返回 400）。 */
export function useSetAlarmStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, status }: { id: string; status: AlarmStatus }) =>
      api.post<Alarm>('/alarms/' + id + '/status', { status }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 规则干跑：按规则条件对读数求值，只读不落库。 */
export function useRuleDryRun() {
  return useMutation({
    mutationFn: (data: RuleDryRunInput) => api.post<RuleDryRunResult>('/alarms/evaluate', data),
  })
}
