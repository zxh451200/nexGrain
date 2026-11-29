import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Kb {
  id: string
  title: string
  category: string
  content: string
  tags: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface KbForm {
  title: string
  category: string
  content: string
  tags: string
  status: string
}

/** 智能问答的单条命中片段。 */
export interface KbHit {
  docId: string
  title: string
  category: string
  score: number
  snippet: string
}

/** 智能问答返回体：AI 是否启用、答案文本与命中片段。 */
export interface KbAnswer {
  answer: string
  enabled: boolean
  hits: KbHit[]
}

/** 知识库 AI 与索引状态。 */
export interface KbStatus {
  enabled: boolean
  model: string
  docs: number
  chunks: number
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type KbQuery = PageQuery

const KEY = ['kb'] as const

export function useKbList(query: KbQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Kb>>('/kbs', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveKb() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: KbForm }) =>
      id ? api.put<Kb>(`/kbs/${id}`, data) : api.post<Kb>('/kbs', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteKbs() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/kbs/${ids[0]}`) : api.del('/kbs', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** AI 与索引状态；未配置时 enabled 为 false，问答入口自动降级为只展示命中。 */
export function useKbStatus() {
  return useQuery({
    queryKey: [...KEY, 'status'],
    queryFn: () => api.get<KbStatus>('/kb/status'),
    staleTime: 30_000,
    retry: false,
  })
}

/** 向知识库提问：先检索命中，再由大模型基于命中作答（只读，不落库）。 */
export function useKbAsk() {
  return useMutation({
    mutationFn: ({ question, topK }: { question: string; topK?: number }) =>
      api.post<KbAnswer>('/kb/ask', { question, topK }),
  })
}

/** 重建索引：docId 缺省表示按当前租户全量重建；返回写入的片段数。 */
export function useReindex() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (docId?: string) => api.post<{ chunks: number }>('/kb/reindex', docId ? { docId } : {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 导入内置标准摘录（按标题幂等，返回新增条数）。 */
export function useSeedStandards() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<{ created: number }>('/kb/seed-standards', {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}