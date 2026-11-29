import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Grainqa {
  id: string
  title: string
  question: string
  answer: string
  source: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface GrainqaForm {
  title: string
  question: string
  answer: string
  source: string
  status: string
}

/** AI 粮情问答 / 报告处置建议的返回体。 */
export interface QaAnswer {
  id: string
  answer: string
  sources: string[]
  model: string
  createdAt: string
}

/** AI 能力开关与当前模型。 */
export interface QaStatus {
  enabled: boolean
  model: string
}

/** 处置建议的报告周期。 */
export type ReportPeriod = 'week' | 'month'

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type GrainqaQuery = PageQuery

const KEY = ['grainqa'] as const

export function useGrainqaList(query: GrainqaQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Grainqa>>('/grainqas', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveGrainqa() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: GrainqaForm }) =>
      id ? api.put<Grainqa>(`/grainqas/${id}`, data) : api.post<Grainqa>('/grainqas', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteGrainqas() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/grainqas/${ids[0]}`) : api.del('/grainqas', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** AI 问答开关状态；未配置时 enabled 为 false，入口自动降级。 */
export function useGrainqaStatus() {
  return useQuery({
    queryKey: [...KEY, 'status'],
    queryFn: () => api.get<QaStatus>('/grainqa/status'),
    staleTime: 30_000,
    retry: false,
  })
}

/** 向大模型提问粮情，只读不落库；失败由 http 拦截器统一提示。 */
export function useAskGrainqa() {
  return useMutation({
    mutationFn: (question: string) => api.post<QaAnswer>('/grainqa/ask', { question }),
  })
}

/** 生成指定周期的粮情处置建议，只读不落库。 */
export function useReportAdvice() {
  return useMutation({
    mutationFn: (period: ReportPeriod) => api.post<QaAnswer>('/grainqa/report-advice', { period }),
  })
}