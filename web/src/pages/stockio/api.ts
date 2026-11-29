import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Stockio {
  id: string
  warehouse: string
  variety: string
  kind: string
  qty: number
  unit: string
  docNo: string
  counterparty: string
  planAt: string | null
  occurredAt: string | null
  status: string
  operator: string
  remark: string
  createdAt: string
  updatedAt: string
}

/** 表单载荷：不含 id / createdAt / updatedAt，也不含 status（状态只由确认 / 作废流转）。 */
export interface StockioForm {
  warehouse: string
  variety: string
  kind: string
  qty: number
  unit: string
  docNo: string
  counterparty: string
  planAt: string | null
  occurredAt: string | null
  operator: string
  remark: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type StockioQuery = PageQuery

const KEY = ['stockio'] as const

export function useStockioList(query: StockioQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Stockio>>('/stockios', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveStockio() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: StockioForm }) =>
      id ? api.put<Stockio>(`/stockios/${id}`, data) : api.post<Stockio>('/stockios', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteStockios() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/stockios/${ids[0]}`) : api.del('/stockios', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 确认单据：草稿 -> 已完成（后端在完成时补写实际发生时间）。 */
export function useStockioConfirm() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Stockio>(`/stockios/${id}/confirm`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 作废单据：草稿 -> 已作废（终态，不可再迁移）。 */
export function useStockioCancel() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Stockio>(`/stockios/${id}/cancel`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
