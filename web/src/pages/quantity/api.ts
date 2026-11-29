import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Quantity {
  id: string
  warehouse: string
  bookQty: number
  measuredQty: number
  deviation: number
  status: string
  createdAt: string
  updatedAt: string
}

export interface QuantityForm {
  warehouse: string
  bookQty: number
  measuredQty: number
  deviation: number
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type QuantityQuery = PageQuery

const KEY = ['quantity'] as const

export function useQuantityList(query: QuantityQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Quantity>>('/quantities', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveQuantity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: QuantityForm }) =>
      id ? api.put<Quantity>(`/quantities/${id}`, data) : api.post<Quantity>('/quantities', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteQuantitys() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/quantities/${ids[0]}`) : api.del('/quantities', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** check 接口的缺省容差：2%，与后端一致（未传或 <=0 时按 2% 处理）。 */
export const DEFAULT_TOLERANCE = 0.02

export interface CompareResult {
  /** 偏差 = 实测数量 - 账面数量。 */
  deviation: number
  /** 偏差率 = |偏差| / 账面数量；账面量非正或容差为负时为 null（不判异常）。 */
  rate: number | null
  /** 是否超容差（疑似擅自动用）。 */
  abnormal: boolean
}

/**
 * 账实比对：偏差 = 实测 - 账面；账面量非正或容差为负时不判异常，
 * 否则偏差绝对值占账面量的比例超过容差即判为疑似擅自动用。与后端 Compare 完全一致。
 */
export function compareQuantities(book: number, measured: number, tolerance: number): CompareResult {
  const deviation = measured - book
  if (book <= 0 || tolerance < 0) return { deviation, rate: null, abnormal: false }
  const rate = Math.abs(deviation) / book
  return { deviation, rate, abnormal: rate > tolerance }
}

/** 账实比对：回写偏差与状态，超容差置为 abnormal（疑似擅自动用）。tolerance 为正数时生效。 */
export function useCheckQuantity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, tolerance }: { id: string; tolerance?: number }) =>
      api.post<Quantity>(`/quantities/${id}/check`, tolerance && tolerance > 0 ? { tolerance } : {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}