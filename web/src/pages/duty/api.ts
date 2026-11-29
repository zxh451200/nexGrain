import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Duty {
  id: string
  shift: string
  keeper: string
  handoverAt: string | null
  note: string
  createdAt: string
  updatedAt: string
}

export interface DutyForm {
  shift: string
  keeper: string
  handoverAt: string | null
  note: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type DutyQuery = PageQuery

const KEY = ['duty'] as const

export function useDutyList(query: DutyQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Duty>>('/duties', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveDuty() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: DutyForm }) =>
      id ? api.put<Duty>(`/duties/${id}`, data) : api.post<Duty>('/duties', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteDutys() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/duties/${ids[0]}`) : api.del('/duties', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 交接班：写入交接时间（接班 / 交班确认）。 */
export function useDutyHandover() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Duty>(`/duties/${id}/handover`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交值班台账导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportDuties(params: DutyQuery) {
  return api.post<ExportTask>('/duties/export-async', params)
}
