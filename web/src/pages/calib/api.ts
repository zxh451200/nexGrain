import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Calib {
  id: string
  name: string
  kind: string
  deviceCode: string
  checkDate: string | null
  nextDue: string | null
  result: string
  remark: string
  createdAt: string
  updatedAt: string
}

export interface CalibForm {
  name: string
  kind: string
  deviceCode: string
  checkDate: string | null
  nextDue: string | null
  result: string
  remark: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type CalibQuery = PageQuery

const KEY = ['calib'] as const

export function useCalibList(query: CalibQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Calib>>('/calibs', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveCalib() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: CalibForm }) =>
      id ? api.put<Calib>(`/calibs/${id}`, data) : api.post<Calib>('/calibs', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteCalibs() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/calibs/${ids[0]}`) : api.del('/calibs', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 到期判断（只读）：距下次标定日天数与是否逾期。与后端 due 一致。 */
export interface CalibDue {
  hasDue: boolean
  daysLeft: number
  overdue: boolean
}

export function useCalibDue(id?: string, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'due', id],
    queryFn: () => api.get<CalibDue>(`/calibs/${id}/due`),
    enabled: enabled && !!id,
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交计量标定与防雷检测导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportCalibs(params: CalibQuery) {
  return api.post<ExportTask>('/calibs/export-async', params)
}

export interface CalibTemplate {
  kind: string
  item: string
  cycleMonths: number
  basis: string
  confirmed: boolean
}

export interface CalibTemplatesResp {
  templates: CalibTemplate[]
  note: string
}

/** 参考项目与周期（只读）：内置计量标定 / 防雷接地检测的参考项目、周期与依据。 */
export function useCalibTemplates(enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'templates'],
    queryFn: () => api.get<CalibTemplatesResp>('/calibs/templates'),
    enabled,
  })
}
