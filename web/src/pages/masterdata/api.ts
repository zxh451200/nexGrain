import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Masterdata {
  id: string
  kind: string
  code: string
  name: string
  oldValue: string
  newValue: string
  reason: string
  status: string
  effectiveAt: string | null
  operator: string
  createdAt: string
  updatedAt: string
}

export interface MasterdataForm {
  kind: string
  code: string
  name: string
  oldValue: string
  newValue: string
  reason: string
  status: string
  effectiveAt: string | null
  operator: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type MasterdataQuery = PageQuery

const KEY = ['masterdata'] as const

export function useMasterdataList(query: MasterdataQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Masterdata>>('/masterdatas', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveMasterdata() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: MasterdataForm }) =>
      id ? api.put<Masterdata>(`/masterdatas/${id}`, data) : api.post<Masterdata>('/masterdatas', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteMasterdatas() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/masterdatas/${ids[0]}`) : api.del('/masterdatas', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 审批 / 驳回 / 生效：动作端点，请求体为空（状态由后端状态机推进）。 */
export function useMasterdataAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: 'approve' | 'reject' | 'apply' }) =>
      api.post<Masterdata>(`/masterdatas/${id}/${action}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交主数据变更导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportMasterdatas(params: MasterdataQuery) {
  return api.post<ExportTask>('/masterdatas/export-async', params)
}

/** 状态集合：供页面徽标与表单状态选择使用。 */
export const MASTERDATA_STATUSES = ['draft', 'approved', 'applied', 'rejected']
