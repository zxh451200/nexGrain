import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, http } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Report {
  id: string
  title: string
  kind: string
  period: string
  status: string
  generatedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface ReportForm {
  title: string
  kind: string
  period: string
  status: string
  generatedAt: string | null
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type ReportQuery = PageQuery

const KEY = ['report'] as const

export function useReportList(query: ReportQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Report>>('/reports', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveReport() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: ReportForm }) =>
      id ? api.put<Report>(`/reports/${id}`, data) : api.post<Report>('/reports', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteReports() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/reports/${ids[0]}`) : api.del('/reports', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 生成报表（POST /reports/:id/generate，请求体可空）：把状态推进为 generated 并记录生成时间，返回最新视图。 */
export function useGenerateReport() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Report>(`/reports/${id}/generate`, undefined, { silent: true }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交报表台账导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportReports(params: ReportQuery) {
  return api.post<ExportTask>('/reports/export-async', params)
}

// ---------------------------------------------------------------------------
// 表样模板（report_template）：官方表样报表机制先打通；表样真实列与取数口径待甲方提供。
// ---------------------------------------------------------------------------

export type TemplateColumnType = 'string' | 'number' | 'date' | 'datetime'

/** 列定义允许的类型（与后端 columns_json 的 type 口径一致）。 */
export const TEMPLATE_COLUMN_TYPES: TemplateColumnType[] = ['string', 'number', 'date', 'datetime']

/** columns_json 里的一项列定义。 */
export interface TemplateColumn {
  key: string
  title: string
  type: TemplateColumnType
  unit?: string
  required?: boolean
}

export interface ReportTemplate {
  id: string
  name: string
  code: string
  reportKind: string
  periodScope: string
  version: string
  columns: TemplateColumn[]
  mapping: Record<string, string>
  enabled: boolean
  remark: string
  createdAt: string
  updatedAt: string
}

/** 表样取数可用数据源（mapping_json 根键 _source 的可选值）。 */
export interface TemplateSource {
  name: string
  table: string
  dateCol: string
}

/** 数据源列表响应：default 为默认源名（report）。 */
export interface TemplateSourcesResponse {
  default: string
  sources: TemplateSource[]
}

/** 新增 / 编辑请求体：columns_json / mapping_json 以 JSON 文本提交（字段名与后端一致）。 */
export interface TemplateForm {
  name: string
  code: string
  report_kind: string
  period_scope: string
  version: string
  columns_json: string
  mapping_json: string
  enabled: boolean
  remark: string
}

/** 预览返回的列定义（与后端契约一致：type / unit 均为字符串）。 */
export interface TemplatePreviewColumn {
  key: string
  title: string
  type: string
  unit: string
}

/** 表样预览请求参数：period 可空，limit 缺省 20、上限 200。 */
export interface TemplatePreviewParams {
  period?: string
  limit?: number
}

/** 表样预览结果：columns 为表头，rows 为每个匹配的 report 台账行，count 为匹配总数（未按 limit 截断）。 */
export interface TemplatePreview {
  columns: TemplatePreviewColumn[]
  mapping: Record<string, string>
  rows: Record<string, string>[]
  count: number
  period: string
}

/** 表样列表查询：keyword + reportKind / enabled 筛选。 */
export type TemplateQuery = PageQuery

const TEMPLATE_KEY = ['report', 'templates'] as const

export function useTemplateList(query: TemplateQuery) {
  return useQuery({
    queryKey: [...TEMPLATE_KEY, 'list', query],
    queryFn: () => api.get<Page<ReportTemplate>>('/report-templates', query),
    placeholderData: keepPreviousData,
  })
}

/** 表样取数数据源列表：静态内容，5 分钟内不重复请求（供编辑对话框的数据源下拉）。 */
export function useTemplateSources() {
  return useQuery({
    queryKey: [...TEMPLATE_KEY, 'sources'],
    queryFn: () => api.get<TemplateSourcesResponse>('/report-templates/sources'),
    staleTime: 5 * 60 * 1000,
  })
}

/** 某数据源在当前库中的真实列名（供字段映射提示）；rowNo=true 表示通用列 row_no 也可映射。 */
export interface TemplateSourceColumns {
  source: string
  table: string
  columns: string[]
  rowNo: boolean
}

/** 按数据源名取该源的库内列名；name 为空则不请求（enabled:false），静态内容 5 分钟内不重复请求。 */
export function useTemplateSourceColumns(name: string | undefined) {
  return useQuery({
    queryKey: [...TEMPLATE_KEY, 'sources', name, 'columns'],
    queryFn: () => api.get<TemplateSourceColumns>(`/report-templates/sources/${encodeURIComponent(name ?? '')}/columns`),
    enabled: !!name,
    staleTime: 5 * 60 * 1000,
  })
}

export function useSaveTemplate() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: TemplateForm }) =>
      id ? api.put<ReportTemplate>(`/report-templates/${id}`, data) : api.post<ReportTemplate>('/report-templates', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: TEMPLATE_KEY }),
  })
}

export function useDeleteTemplates() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/report-templates/${ids[0]}`) : api.del('/report-templates', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: TEMPLATE_KEY }),
  })
}

/** 表样预览：按 period 从 report 台账实时取数（limit 缺省由后端取 20、上限 200）。 */
export function previewTemplate(id: string, params: TemplatePreviewParams = {}) {
  const body: TemplatePreviewParams = {}
  const period = params.period?.trim()
  if (period) body.period = period
  if (params.limit !== undefined) body.limit = params.limit
  return api.post<TemplatePreview>(`/report-templates/${id}/preview`, body)
}

/** 导出 CSV 接口 URL（带 period 查询参数）；需要直接打开链接时使用。 */
export function exportTemplateCsvUrl(id: string, period?: string): string {
  const base = http.defaults.baseURL ?? ''
  const trimmed = period?.trim()
  const qs = trimmed ? `?period=${encodeURIComponent(trimmed)}` : ''
  return `${base}/report-templates/${id}/export-csv${qs}`
}

function saveBlob(data: unknown, filename: string) {
  const blob = data instanceof Blob ? data : new Blob([String(data)], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 0)
}

/** 导出表样 CSV：表头按列 title（缺省回退 key）生成，数据行为匹配的 report 台账行；走统一 http 封装（自动带鉴权头）。 */
export async function exportTemplateCSV(row: ReportTemplate, period?: string): Promise<void> {
  const trimmed = period?.trim()
  const res = await http.get<unknown>(`/report-templates/${row.id}/export-csv`, {
    params: trimmed ? { period: trimmed } : undefined,
    responseType: 'blob',
  })
  saveBlob(res.data, `${row.code}.csv`)
}


// ---------------------------------------------------------------------------
// 内置官方表样（只读）：字段与取数口径逐字段取自 2020《粮食和物资储备管理平台
// 数据互通共享技术规范（非涉密数据部分）》接口字段表（1207/1301/1302/1303/1501）；
// 后端内置于 internal/modules/report/official_templates.go。甲方正式表样到位后可据此比对差异。
// ---------------------------------------------------------------------------

export interface OfficialTemplateColumn {
  key: string
  title: string
  type: string
  unit: string
  required: string
  rule: string
}

export interface OfficialTemplate {
  code: string
  name: string
  interface: string
  reportKind: string
  periodScope: string
  source: string
  sourceNote: string
  columns: OfficialTemplateColumn[]
}

export interface OfficialTemplatesResponse {
  source: string
  list: OfficialTemplate[]
}

/** 内置官方表样（只读）：静态内容，5 分钟内不重复请求。 */
export function useOfficialTemplates() {
  return useQuery({
    queryKey: [...TEMPLATE_KEY, 'official'],
    queryFn: () => api.get<OfficialTemplatesResponse>('/report-templates/official'),
    staleTime: 5 * 60 * 1000,
  })
}

/** 导出全部内置官方表样 CSV（一行 = 一个官方字段列，含 UTF-8 BOM），走统一 http 封装（自动带鉴权头）。 */
export async function exportOfficialTemplatesCSV(): Promise<void> {
  const res = await http.get<unknown>('/report-templates/official/export-csv', { responseType: 'blob' })
  saveBlob(res.data, 'official-templates.csv')
}

// ---------------------------------------------------------------------------
// 官方表样 ↔ 甲方盖章正式件 逐字段比对（只读）：POST /report-templates/official/compare。
// 甲方盖章件到手后人工录入 / OCR 成 CSV 粘贴比对；后端在 internal/modules/report/official_compare.go。
// ---------------------------------------------------------------------------

/** 比对结果里一条字段的状态。 */
export type OfficialCompareStatus = 'matched' | 'nameDiff' | 'missingInOur' | 'extraInOurs'

/** 一条字段引用（我方或甲方）。 */
export interface OfficialCompareField {
  table: string
  code: string
  name: string
}

/** 一条「字段标识一致、中文名称不同」的差异。 */
export interface OfficialCompareNameDiff {
  table: string
  code: string
  ourName: string
  theirName: string
}

/** 按表样分组的一组比对结果（四个分组互斥：同一字段只落在一组）。 */
export interface OfficialCompareTable {
  table: string
  name: string
  matched: OfficialCompareField[]
  nameDiff: OfficialCompareNameDiff[]
  missingInOur: OfficialCompareField[]
  extraInOurs: OfficialCompareField[]
}

/** 比对汇总计数。 */
export interface OfficialCompareSummary {
  tables: number
  fields: number
  ok: number
  diff: number
}

/** 比对结果：汇总 + 按表样分组的差异。 */
export interface OfficialCompareResult {
  summary: OfficialCompareSummary
  tables: OfficialCompareTable[]
}

/** 比对请求体：可给 CSV 文本或等价的字段行集合（二者可同时给，后端会合并）。 */
export interface OfficialCompareRequest {
  csv?: string
  rows?: { table?: string; code: string; name?: string }[]
}

/** 官方表样 ↔ 甲方盖章件逐字段比对（只读、不落库、不审计）；输入非法后端返回 400。 */
export function useCompareOfficialTemplates() {
  return useMutation({
    mutationFn: (payload: OfficialCompareRequest) =>
      api.post<OfficialCompareResult>('/report-templates/official/compare', payload, { silent: true }),
  })
}
