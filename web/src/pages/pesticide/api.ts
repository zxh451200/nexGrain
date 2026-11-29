import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Pesticide {
  id: string
  name: string
  batchNo: string
  quantity: number
  unit: string
  action: string
  occurredAt: string | null
  createdAt: string
  updatedAt: string
}

export interface PesticideForm {
  name: string
  batchNo: string
  quantity: number
  unit: string
  action: string
  occurredAt: string | null
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type PesticideQuery = PageQuery

/** 流转台账：每次流转（领用 / 归还 / 废弃）落一条可查询的业务记录。 */
export interface Ledger {
  id: string
  pesticideId: string
  name: string
  batchNo: string
  fromState: string
  toState: string
  action: string
  submitter: string
  reviewer: string
  approved: boolean
  occurredAt: string
}

const KEY = ['pesticide'] as const

export function usePesticideList(query: PesticideQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Pesticide>>('/pesticides', query),
    placeholderData: keepPreviousData,
  })
}

export function useSavePesticide() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: PesticideForm }) =>
      id ? api.put<Pesticide>(`/pesticides/${id}`, data) : api.post<Pesticide>('/pesticides', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeletePesticides() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/pesticides/${ids[0]}`) : api.del('/pesticides', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 关键环节流转：推进药剂状态（in_stock → issued → scrapped/回库），可带双人复核；成功会落 edoc 留痕。 */
export function usePesticideFlow() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action, reviewer, approved }: { id: string; action: string; reviewer: string; approved: boolean }) =>
      api.post<Pesticide>(`/pesticides/${id}/flow`, { action, reviewer, approved }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 某药剂的流转台账（按发生时间升序，只读）；id 为空时不查询。 */
export function usePesticideLedger(id?: string | null) {
  return useQuery({
    queryKey: [...KEY, 'ledger', id],
    queryFn: () => api.get<{ items: Ledger[] }>(`/pesticides/${id}/ledger`),
    enabled: !!id,
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交药剂台账导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportPesticides(params: PesticideQuery) {
  return api.post<ExportTask>('/pesticides/export-async', params)
}
