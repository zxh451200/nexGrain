import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Safety {
  id: string
  title: string
  category: string
  level: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface SafetyForm {
  title: string
  category: string
  level: string
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type SafetyQuery = PageQuery

const KEY = ['safety'] as const

export function useSafetyList(query: SafetyQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Safety>>('/safeties', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveSafety() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: SafetyForm }) =>
      id ? api.put<Safety>(`/safeties/${id}`, data) : api.post<Safety>('/safeties', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteSafetys() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/safeties/${ids[0]}`) : api.del('/safeties', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 闭环一条安全记录（状态置 closed）；已审批通过的记录不可再闭环。 */
export function useSafetyClose() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Safety>(`/safeties/${id}/close`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 审批通过一条安全记录（状态置 approved）。 */
export function useSafetyApprove() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Safety>(`/safeties/${id}/approve`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 隐患排查明细：登记 → 整改 → 验收 → 闭环。 */
export interface Hazard {
  id: string
  safetyId: string
  title: string
  hazardType: string
  level: string
  location: string
  description: string
  measure: string
  owner: string
  dueAt: string | null
  status: string
  foundAt: string
  createdAt: string
  updatedAt: string
}

/** 隐患登记请求体；status 由状态机推进，不在表单里填写。 */
export interface HazardForm {
  title: string
  hazardType: string
  level: string
  location: string
  description: string
  measure: string
  owner: string
  dueAt: string | null
}

/** 某安全事项的隐患排查台账（按发现时间升序，只读）；id 为空时不查询。 */
export function useSafetyHazards(id?: string | null) {
  return useQuery({
    queryKey: [...KEY, 'hazards', id],
    queryFn: () => api.get<{ items: Hazard[] }>(`/safeties/${id}/hazards`),
    enabled: !!id,
  })
}

/** 登记一条隐患。 */
export function useCreateHazard() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: HazardForm }) => api.post<Hazard>(`/safeties/${id}/hazards`, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 推进隐患状态：整改（open→rectified）/ 验收（rectified→verified）/ 闭环（verified→closed）。 */
export function useHazardStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, hazardId, status }: { id: string; hazardId: string; status: string }) =>
      api.post<Hazard>(`/safeties/${id}/hazards/${hazardId}/status`, { status }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交安全记录导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportSafeties(params: SafetyQuery) {
  return api.post<ExportTask>('/safeties/export-async', params)
}
