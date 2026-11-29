import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Stock {
  id: string
  warehouse: string
  grainType: string
  quantity: number
  unit: string
  batchNo: string
  inDate: string | null
  createdAt: string
  updatedAt: string
}

export interface StockForm {
  warehouse: string
  grainType: string
  quantity: number
  unit: string
  batchNo: string
  inDate: string | null
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type StockQuery = PageQuery

const KEY = ['stock'] as const

export function useStockList(query: StockQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Stock>>('/stocks', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveStock() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: StockForm }) =>
      id ? api.put<Stock>(`/stocks/${id}`, data) : api.post<Stock>('/stocks', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteStocks() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/stocks/${ids[0]}`) : api.del('/stocks', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 保管生命周期（只读）：已储存年限与是否超期需轮换（>3 年视为超期）。与后端 lifecycle 一致。 */
export interface StockLifecycle {
  years: number
  overdue: boolean
}

export function useStockLifecycle(id?: string, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'lifecycle', id],
    queryFn: () => api.get<StockLifecycle>(`/stocks/${id}/lifecycle`),
    enabled: enabled && !!id,
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交库存台账导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportStocks(params: StockQuery) {
  return api.post<ExportTask>('/stocks/export-async', params)
}

export interface LossSurplusInput {
  inQty: number
  inMoisture: number
  inImpurity: number
  flatMoisture: number
  flatImpurity: number
  outMoisture: number
  outImpurity: number
  outQty: number
  isOil: boolean
  naturalLossRate: number
}

export interface LossSurplusResult {
  inProcessMoistureLoss: number
  inProcessImpurityLoss: number
  inProcessWaterImpurityLoss: number
  flatQty: number
  storageMoistureNet: number
  storageImpurityNet: number
  storageWaterImpurityLoss: number
  storageWaterImpurityGain: number
  storageLoss: number
  storageLossRate: number
  naturalLoss: number
  naturalLossQuota: number
  reasonableLoss: number
  excessLoss: number
  storageSurplus: number
  reasonableSurplus: number
  excessSurplus: number
  verdict: string
  lossClause: string
  surplusClause: string
}

export interface LossSurplusForm extends LossSurplusInput {
  warehouse: string
  positionCode: string
  batchNo: string
  grainType: string
  bizDate: string | null
  reason: string
}

export interface LossSurplusRecord {
  id: string
  warehouse: string
  positionCode: string
  batchNo: string
  grainType: string
  bizDate: string | null
  inQty: number
  outQty: number
  flatQty: number
  waterImpurityLoss: number
  waterImpurityGain: number
  storageLoss: number
  storageLossRate: number
  reasonableLoss: number
  excessLoss: number
  storageSurplus: number
  reasonableSurplus: number
  excessSurplus: number
  verdict: string
  reason: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface LossSurplusRateBand {
  label: string
  rate: number
  confirmed: boolean
}

export interface LossSurplusSpec {
  source: string
  formula: string[]
  rateBands: LossSurplusRateBand[]
  signConvention: string
  oilExcluded: string
  disclaimer: string
}

const LOSS_KEY = [...KEY, 'loss-surplus'] as const

/** 核算口径（来源 / 公式 / 参考定额率 / 符号约定），国粮仓规〔2025〕296 号。 */
export function useLossSurplusSpec() {
  return useQuery({
    queryKey: [...LOSS_KEY, 'spec'],
    queryFn: () => api.get<LossSurplusSpec>('/stocks/loss-surplus/spec'),
  })
}

/** 已生成的损溢单列表。 */
export function useLossSurplusList(query: StockQuery) {
  return useQuery({
    queryKey: [...LOSS_KEY, 'list', query],
    queryFn: () => api.get<Page<LossSurplusRecord>>('/stocks/loss-surplus', query),
    placeholderData: keepPreviousData,
  })
}

/** 试算（只读，不落库）。 */
export function previewLossSurplus(input: LossSurplusInput) {
  return api.post<LossSurplusResult>('/stocks/loss-surplus/preview', input)
}

/** 核算并生成损溢单。 */
export function useSaveLossSurplus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: LossSurplusForm) => api.post<LossSurplusRecord>('/stocks/loss-surplus', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: LOSS_KEY }),
  })
}

/** 删除损溢单。 */
export function useDeleteLossSurplus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.del('/stocks/loss-surplus/' + id),
    onSuccess: () => qc.invalidateQueries({ queryKey: LOSS_KEY }),
  })
}
