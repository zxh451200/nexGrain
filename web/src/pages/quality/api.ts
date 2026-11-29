import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Quality {
  id: string
  sampleNo: string
  grainType: string
  moisture: number
  grade: string
  result: string
  sampledAt: string | null
  createdAt: string
  updatedAt: string
}

export interface QualityForm {
  sampleNo: string
  grainType: string
  moisture: number
  grade: string
  result: string
  sampledAt: string | null
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type QualityQuery = PageQuery

const KEY = ['quality'] as const

export function useQualityList(query: QualityQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Quality>>('/qualities', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveQuality() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: QualityForm }) =>
      id ? api.put<Quality>(`/qualities/${id}`, data) : api.post<Quality>('/qualities', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteQualitys() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/qualities/${ids[0]}`) : api.del('/qualities', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 质检处置结论：与后端 dispose 接口一致，只接受这三种取值，其它取值报 400。 */
export const DISPOSITIONS = ['qualified', 'degraded', 'rejected'] as const
export type Disposition = (typeof DISPOSITIONS)[number]

/** 是否已写入处置结论（未处置时才展示处置入口）。 */
export function isDisposed(result: string): result is Disposition {
  return (DISPOSITIONS as readonly string[]).includes(result)
}

/** 处置留痕（哈希链摘要），字段与后端 edoc.Seal 一致。 */
export interface DispositionSeal {
  hash: string
  prev: string
  version: number
}

/** 处置返回：写回后的质检记录 + 本次留痕。 */
export interface DisposeResult {
  quality: Quality
  seal: DispositionSeal
}

/** 不合格处置：disposition 只接受 qualified | degraded | rejected，后端同步落一条防篡改留痕。 */
export function useDisposeQuality() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, disposition }: { id: string; disposition: Disposition }) =>
      api.post<DisposeResult>(`/qualities/${id}/dispose`, { disposition }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交质量检验导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportQualities(params: QualityQuery) {
  return api.post<ExportTask>('/qualities/export-async', params)
}