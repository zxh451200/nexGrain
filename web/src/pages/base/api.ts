import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Base {
  id: string
  name: string
  zone: string
  grainType: string
  capacity: number
  status: string
  // 监管上报编码与地理字段（可空）：kqdm/cfdm 引用 LS/T 1714-2018，xzqh 引用 GB/T 2260，
  // jd/wd 引用数据规范 2020（Decimal(20,6)），cflx 引用 LS/T 1705，cfzt 引用 LS/T 1715-2023。
  kqdm: string
  cfdm: string
  ajdh: string
  hwdm: string
  xzqh: string
  jd: number | null
  wd: number | null
  cflx: string
  cfzt: string
  createdAt: string
  updatedAt: string
}

export interface BaseForm {
  name: string
  zone: string
  grainType: string
  capacity: number
  status: string
  // 监管上报编码与地理字段（可空）：kqdm/cfdm 引用 LS/T 1714-2018，xzqh 引用 GB/T 2260，
  // jd/wd 引用数据规范 2020（Decimal(20,6)），cflx 引用 LS/T 1705，cfzt 引用 LS/T 1715-2023。
  kqdm: string
  cfdm: string
  ajdh: string
  hwdm: string
  xzqh: string
  jd: number | null
  wd: number | null
  cflx: string
  cfzt: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type BaseQuery = PageQuery

const KEY = ['base'] as const

export function useBaseList(query: BaseQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Base>>('/bases', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveBase() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: BaseForm }) =>
      id ? api.put<Base>(`/bases/${id}`, data) : api.post<Base>('/bases', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteBases() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/bases/${ids[0]}`) : api.del('/bases', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 启用 / 停用库房：状态只接受 enabled / disabled（后端 /bases/:id/status，权限 base:edit）。 */
export function useSetBaseStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) => api.post<Base>(`/bases/${id}/status`, { status }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交库房档案导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportBases(params: BaseQuery) {
  return api.post<ExportTask>('/bases/export-async', params)
}

/** 编码生成口径（LS/T 1714-2018 与 2020 上报接口）。 */
export type CodeMode = 'ls-t-1714' | 'interface-2020'

export interface CodeSpecSegment {
  key: string
  name: string
  width: number
  min: string
  max: string
  charset: string
  note: string
}

export interface CodeSpecMode {
  mode: string
  standard: string
  houseWidth: number
  widths: Record<string, number>
  lengths: Record<string, number>
}

/** 编码口径说明：各段位数/取值 + 两代差异 + 存疑项（只读）。 */
export interface CodeSpec {
  source: string
  enterprise: CodeSpecSegment
  segments: CodeSpecSegment[]
  modes: CodeSpecMode[]
  differences: string[]
  openItems: string[]
}

/** 干跑生成结果：四级标识与各段长度。 */
export interface CodePreview {
  mode: string
  area: string
  house: string
  room: string
  location: string
  lengths: Record<string, number>
}

export interface CodeQuery {
  enterprise: string
  area: string
  house: string
  room: string
  location: string
  mode: CodeMode
}

/** 编码口径说明（只读，权限沿用 base:list）。 */
export function useCodeSpec() {
  return useQuery({
    queryKey: [...KEY, 'codes', 'spec'],
    queryFn: () => api.get<CodeSpec>('/bases/codes/spec'),
    staleTime: Infinity,
  })
}

/** 干跑生成 库区/仓房/廒间/货位 四级标识（只读、纯计算；query 为 null 时不请求）。 */
export function useCodePreview(query: CodeQuery | null) {
  return useQuery({
    queryKey: [...KEY, 'codes', 'preview', query],
    queryFn: () => api.get<CodePreview>('/bases/codes/preview', query as CodeQuery),
    enabled: query !== null,
  })
}
