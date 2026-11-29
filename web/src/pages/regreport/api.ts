import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Regreport {
  id: string
  reportType: string
  period: string
  status: string
  sentAt: string | null
  /** 上报尝试次数（后端 regreport 模型列；成功 / 失败都 +1）。 */
  attempts?: number
  /** 平台返回的最近反馈码：0 表示成功，-1 表示传输层失败，其余为平台码。 */
  lastCode?: number
  /** 最近反馈说明（失败原因），成功时为 "ok"。 */
  lastMessage?: string
  /** 下次重试时间（断点续传兜底，RFC3339）；成功后为空。 */
  nextRetryAt?: string | null
  createdAt: string
  updatedAt: string
}

export interface RegreportForm {
  reportType: string
  period: string
  status: string
  sentAt: string | null
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type RegreportQuery = PageQuery

const KEY = ['regreport'] as const

export function useRegreportList(query: RegreportQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Regreport>>('/regreports', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveRegreport() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: RegreportForm }) =>
      id ? api.put<Regreport>(`/regreports/${id}`, data) : api.post<Regreport>('/regreports', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteRegreports() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/regreports/${ids[0]}`) : api.del('/regreports', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---------------------------------------------------------------------------
// 上报通道（上传器）与上报 / 重试
// 失败语义（docs-biz/03 §8）：默认「非严格」模式下，上传失败仍返回 HTTP 200，以 report.status=failed 表达，
// 并写 last_code / last_message / next_retry_at（失败重试已由用户区调度器按间隔自动执行，见 docs-biz/16；退避 1→30 分钟封顶）；
// 开启严格模式后失败额外返回 502（error.regreport.upload_failed）。前端据此区分「成功」与「已受理、待重试」。
// ---------------------------------------------------------------------------

/** 可用上报通道（上传器）名列表响应：P0 只有 mock。 */
export interface UploadersResponse {
  uploaders: string[]
  /** 令牌签名方式（access_token）：plain 明文（2020 兼容）/ sm2 国密（2022，待框架方国密支持）。 */
  signers: string[]
}

/** 上报成功后落库的防篡改摘要（edoc.Seal）：当前摘要 + 前驱摘要 + 版本号。 */
export interface ReportSeal {
  hash: string
  prev: string
  version: number
}

/** 上报 / 重试返回体：report 为最新视图，seal 为成功落库的摘要（失败或幂等时为空）。 */
export interface SendResult {
  report: Regreport
  seal: ReportSeal | null
}

/** 可用上报通道（上传器）列表；静态内容 5 分钟内不重复请求。 */
export function useRegreportUploaders() {
  return useQuery({
    queryKey: [...KEY, 'uploaders'],
    queryFn: () => api.get<UploadersResponse>('/regreports/uploaders'),
    staleTime: 5 * 60 * 1000,
  })
}

/** 上报（POST /regreports/:id/send）：生成报文并上报；sent 幂等，失败置 failed 并写重试时间（重试队列兜底）。 */
export function useSendRegreport() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<SendResult>(`/regreports/${id}/send`, undefined, { silent: true }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 重试（POST /regreports/:id/retry）：failed 重发、sent 幂等；失败语义与上报一致。 */
export function useRetryRegreport() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<SendResult>(`/regreports/${id}/retry`, undefined, { silent: true }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---------------------------------------------------------------------------
// 上报接口目录（内置只读）：后端内置于 internal/modules/regreport/interfaces.go，
// 逐条对应官方上传接口清单（2020 规范 25 个 / 2022 规范 41 个）；编号与名称以原文为准，
// 不编造（原文未列出者标注「待甲方」）。source 为本地取数模块（我方映射，非官方字段）。
// ---------------------------------------------------------------------------

export interface ReportInterfaceEntry {
  number: string
  name: string
  category: string
  version: string
  versions: string[]
  source: string
}

export interface ReportInterfacesResponse {
  source: string
  list: ReportInterfaceEntry[]
}

export interface ReportInterfacesQuery {
  version?: string
  category?: string
}

/** 上报接口目录（只读）：静态内容，5 分钟内不重复请求。 */
export function useReportInterfaces(query: ReportInterfacesQuery = {}) {
  return useQuery({
    queryKey: [...KEY, 'interfaces', query],
    queryFn: () => api.get<ReportInterfacesResponse>('/regreports/interfaces', query),
    staleTime: 5 * 60 * 1000,
  })
}

export interface ReportInterfaceTemplateField {
  key: string
  title: string
  required: 'K' | 'Y' | 'N'
  rule?: string
}

export interface ReportInterfaceTemplate {
  number: string
  name: string
  category: string
  version: string
  have: boolean
  status: string
  source: string
  fields: ReportInterfaceTemplateField[]
}

/** 报文模板（只读）：字段表取自 2020 规范接口字段表；静态内容 5 分钟内不重复请求。number 为空时不请求。 */
export function useReportInterfaceTemplate(number: string | null, version?: string) {
  return useQuery({
    queryKey: [...KEY, 'interface-template', number, version ?? ''],
    queryFn: () =>
      api.get<ReportInterfaceTemplate>(`/regreports/interfaces/${number}/template`, version ? { version } : undefined),
    enabled: !!number,
    staleTime: 5 * 60 * 1000,
  })
}

export interface ValidateIssue {
  index: number
  field: string
  code: string
  message: string
}

export interface ValidateResult {
  number: string
  name: string
  version: string
  have: boolean
  records: number
  valid: boolean
  invalidRecords: number
  issues: ValidateIssue[]
}

/** 上报报文预检（只读）：按 2020 官方字段表校验一批记录；不落库、不写审计。 */
export function useValidateRecords() {
  return useMutation({
    mutationFn: ({ number, version, data }: { number: string; version?: string; data: Record<string, unknown>[] }) =>
      api.post<ValidateResult>(`/regreports/interfaces/${number}/validate`, version ? { version, data } : { data }),
  })
}

export interface ValidateRule {
  code: string
  message: string
}

/** 预检问题码字典（只读）：返回全部问题码与说明，用于「问题码说明」；静态内容 30 分钟内不重复请求。 */
export function useValidateRules() {
  return useQuery({
    queryKey: [...KEY, 'validate-rules'],
    queryFn: () => api.get<{ rules: ValidateRule[] }>('/regreports/interfaces/validate-rules'),
    staleTime: 30 * 60 * 1000,
  })
}
