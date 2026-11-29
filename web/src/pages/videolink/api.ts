import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Videolink {
  id: string
  platform: string
  channelNo: string
  onlineRate: number
  status: string
  platformIp: string
  platformPort: number
  platformId: string
  deviceId: string
  deviceUser: string
  channelTotal: number
  channelOnline: number
  lastProbeAt: string | null
  lastProbeMessage: string
  createdAt: string
  updatedAt: string
}

export interface VideolinkForm {
  platform: string
  channelNo: string
  onlineRate: number
  status: string
  platformIp: string
  platformPort: number
  platformId: string
  deviceId: string
  deviceUser: string
  devicePassword: string
}

/** 在线率巡检：按通道在线率回写 normal / abnormal（后端 logic.go 的 Check，无请求体）。 */
export function useCheckVideolink() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Videolink>('/videolinks/' + id + '/check'),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 信令探测：后端执行 REGISTER + Keepalive + Catalog 并回写通道数 / 在线率 / 状态（见 docs-biz/17）。 */
export function useProbeVideolink() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Videolink>('/videolinks/' + id + '/probe'),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 历史回放记录项（GB/T 28181 RecordInfo 应答，字段均为字符串、不落库）。 */
export interface RecordInfoItem {
  deviceId: string
  name: string
  filePath: string
  address: string
  startTime: string
  endTime: string
  secrecy: string
  type: string
  recorderId: string
  fileSize: string
}

export interface RecordInfoView {
  ok: boolean
  sumNum: number
  items: RecordInfoItem[]
  message?: string
}

/**
 * 历史回放（GB/T 28181 RecordInfo 信令）：只查信令、不落库，请求体可空（默认最近 24 小时）。
 * 非严格模式失败为 HTTP 200 + ok=false 的软失败，故 silent 处理、由调用方在弹窗内提示。
 */
export function useRecordInfo() {
  return useMutation({
    mutationFn: (id: string) => api.post<RecordInfoView>(`/videolinks/${id}/record-info`, {}, { silent: true }),
  })
}

/**
 * 一条 GB/T 28181 平台对接必需参数（只读，不落库）。
 * `confirmed` 一律 false：参数数值仍待甲方提供（与 calib 参考模板同口径）。
 */
export interface VideolinkDialParam {
  group: string
  key: string
  name: string
  required: boolean
  confirmed: boolean
  basis: string
  example: string
}

export interface VideolinkParamsResp {
  params: VideolinkDialParam[]
  note: string
}

/** GB/T 28181 平台对接参数清单（只读）：内置参数清单，按 group 分组展示，全部待甲方确认。 */
export function useVideolinkParams(enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'params'],
    queryFn: () => api.get<VideolinkParamsResp>('/videolinks/params'),
    enabled,
  })
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type VideolinkQuery = PageQuery

const KEY = ['videolink'] as const

export function useVideolinkList(query: VideolinkQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Videolink>>('/videolinks', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveVideolink() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: VideolinkForm }) =>
      id ? api.put<Videolink>(`/videolinks/${id}`, data) : api.post<Videolink>('/videolinks', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteVideolinks() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/videolinks/${ids[0]}`) : api.del('/videolinks', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
