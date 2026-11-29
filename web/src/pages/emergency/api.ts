import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Emergency {
  id: string
  type: string
  title: string
  planAt: string | null
  actualAt: string | null
  host: string
  participants: number
  location: string
  result: string
  note: string
  createdAt: string
  updatedAt: string
}

export interface EmergencyForm {
  type: string
  title: string
  planAt: string | null
  actualAt: string | null
  host: string
  participants: number
  location: string
  result: string
  note: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type EmergencyQuery = PageQuery

const KEY = ['emergency'] as const

export function useEmergencyList(query: EmergencyQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Emergency>>('/emergencies', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveEmergency() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: EmergencyForm }) =>
      id ? api.put<Emergency>(`/emergencies/${id}`, data) : api.post<Emergency>('/emergencies', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteEmergencys() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/emergencies/${ids[0]}`) : api.del('/emergencies', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 演练 / 培训完成登记：写入完成时间（actualAt）。 */
export function useEmergencyComplete() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Emergency>(`/emergencies/${id}/complete`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交演练 / 培训台账导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportEmergencies(params: EmergencyQuery) {
  return api.post<ExportTask>('/emergencies/export-async', params)
}
