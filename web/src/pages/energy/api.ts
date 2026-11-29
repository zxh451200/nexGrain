import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

/** 能耗类型：与后端 internal/modules/energy/carbon.go 的 kind 常量一致。 */
export const ENERGY_KINDS = ['electricity', 'water', 'gas', 'steam', 'diesel'] as const
export type EnergyKind = (typeof ENERGY_KINDS)[number]

/** 各能耗类型的默认计量单位（与后端 canonical 单位一致）。 */
export const ENERGY_DEFAULT_UNIT: Record<EnergyKind, string> = {
  electricity: 'kW·h',
  water: 't',
  gas: 'm³',
  steam: 't',
  diesel: 'L',
}

export interface Energy {
  id: string
  warehouse: string
  meter: string
  kind: string
  value: number
  unit: string
  periodStart: string | null
  periodEnd: string | null
  cost: number | null
  remark: string
  createdAt: string
  updatedAt: string
}

export interface EnergyForm {
  warehouse: string
  meter: string
  kind: string
  value: number
  unit: string
  periodStart: string | null
  periodEnd: string | null
  cost: number | null
  remark: string
}

/** 列表查询：keyword + 类型 / 仓房 / 日期范围筛选。 */
export interface EnergyQuery extends PageQuery {
  kind?: string
  warehouse?: string
  from?: string
  to?: string
}

export interface EnergyKindTotal {
  kind: string
  unit: string
  value: number
  cost: number
  co2e: number
}

export interface EnergyWarehouseAgg {
  warehouse: string
  value: number
  co2e: number
}

export interface EnergyTrendPoint {
  period: string
  value: number
  co2e: number
}

/** 与后端 GET /energies/summary 的返回体一一对应。 */
export interface EnergySummary {
  totals: EnergyKindTotal[]
  co2eTotal: number
  byWarehouse: EnergyWarehouseAgg[]
  trend: EnergyTrendPoint[]
  /** 储粮数量（t），取不到库存时为 0 */
  stockAmount: number
  /** 单位储粮能耗（kW·h/t），储粮为 0 时为 0 */
  energyPerStock: number
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

const KEY = ['energy'] as const

export function useEnergyList(query: EnergyQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Energy>>('/energies', query),
    placeholderData: keepPreviousData,
  })
}

/** 汇总（只读）：总额卡与月度趋势的数据来源。 */
export function useEnergySummary(query: EnergyQuery) {
  return useQuery({
    queryKey: [...KEY, 'summary', query],
    queryFn: () => api.get<EnergySummary>('/energies/summary', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveEnergy() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: EnergyForm }) =>
      id ? api.put<Energy>(`/energies/${id}`, data) : api.post<Energy>('/energies', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteEnergies() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/energies/${ids[0]}`) : api.del('/energies', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 异步导出：提交能耗碳排导出任务到导出中心，立即返回任务 ID（进度与下载在导出中心）。 */
export function exportEnergies(params: EnergyQuery) {
  return api.post<ExportTask>('/energies/export-async', params)
}
