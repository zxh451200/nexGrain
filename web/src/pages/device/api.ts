import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, http } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Device {
  id: string
  name: string
  kind: string
  model: string
  protocol: string
  location: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface DeviceForm {
  name: string
  kind: string
  model: string
  protocol: string
  location: string
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type DeviceQuery = PageQuery

const KEY = ['device'] as const

export function useDeviceList(query: DeviceQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Device>>('/devices', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveDevice() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: DeviceForm }) =>
      id ? api.put<Device>(`/devices/${id}`, data) : api.post<Device>('/devices', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteDevices() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/devices/${ids[0]}`) : api.del('/devices', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 上线 / 下线设备：状态只接受 online / offline（后端 /devices/:id/status，权限 device:edit）。 */
export function useSetDeviceStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) => api.post<Device>(`/devices/${id}/status`, { status }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export interface ExportTask {
  id: string
  type: string
  status: string
}

/** 异步导出：提交设备台账导出任务到导出中心，立即返回任务 ID（进度在导出中心查看）。 */
export function exportDevices(params: DeviceQuery) {
  return api.post<ExportTask>('/devices/export-async', params)
}

// ---------------------------------------------------------------------------
// 设备点表（device_point）：一个 device_code 一个测点，与企业后端 /devices/points 契约一致。
// ---------------------------------------------------------------------------

export interface DevicePoint {
  id: string
  deviceCode: string
  zone: string
  warehouse: string
  pointType: string
  unit: string
  protocol: string
  address: string
  range: string
  interval: string
  alarmHigh: number | null
  enabled: boolean
  createdAt: string
  updatedAt: string
}

/** 导入单条：对应后端 pointForm（enabled 缺省视为启用）。 */
export interface DevicePointInput {
  deviceCode: string
  zone?: string
  warehouse?: string
  pointType: string
  unit?: string
  protocol?: string
  address?: string
  range?: string
  interval?: string
  alarmHigh?: number | null
  enabled?: boolean
}

export interface PointImportResult {
  created: number
  updated: number
  total: number
}

/** 点表列表查询：keyword + zone / warehouse / protocol 筛选。 */
export type PointQuery = PageQuery

const POINT_KEY = ['device', 'points'] as const

export function usePointList(query: PointQuery) {
  return useQuery({
    queryKey: [...POINT_KEY, 'list', query],
    queryFn: () => api.get<Page<DevicePoint>>('/devices/points', query),
    placeholderData: keepPreviousData,
  })
}

export function useImportPoints() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (csv: string) => api.post<PointImportResult>('/devices/points/import', { csv }),
    onSuccess: () => qc.invalidateQueries({ queryKey: POINT_KEY }),
  })
}

/** 单条点表保存：复用导入接口的 upsert（按 device_code 幂等更新/新增），用于行级编辑。 */
export function useSavePoint() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: DevicePointInput) => api.post<PointImportResult>('/devices/points/import', { points: [data] }),
    onSuccess: () => qc.invalidateQueries({ queryKey: POINT_KEY }),
  })
}

export function useDeletePoints() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) => api.del('/devices/points', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: POINT_KEY }),
  })
}

/** 触发浏览器下载一个 CSV Blob（与导出中心下载入口同一写法）。 */
function downloadBlob(data: unknown, filename: string) {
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

/** 下载点表模板 CSV（表头固定：device_code,zone,warehouse,point_type,unit,protocol,address,range,interval,alarm_high）。 */
export async function downloadPointsTemplate(): Promise<void> {
  const res = await http.get<unknown>('/devices/points/template', { responseType: 'blob' })
  downloadBlob(res.data, 'device-points-template.csv')
}

/** 按当前筛选导出点表 CSV。 */
export async function exportPoints(params: PointQuery): Promise<void> {
  const res = await http.get<unknown>('/devices/points/export', { params, responseType: 'blob' })
  downloadBlob(res.data, 'device-points.csv')
}

// ---------------------------------------------------------------------------
// 标准点表库（device_points_library）：依据 LS/T 标准整理的样例点表，
// 与后端 /devices/points/library 契约一致；真机寻址与现场联调待甲方提供。
// ---------------------------------------------------------------------------

export interface PointLibraryTemplate {
  key: string
  name: string
  basis: string
  count: number
  points: DevicePoint[]
}

export interface PointLibraryResult {
  templates: PointLibraryTemplate[]
  total: number
}

const POINT_LIBRARY_KEY = ['device', 'points', 'library'] as const

/** 标准点表库（只读样例）：enabled 控制弹窗打开时才拉取。 */
export function usePointLibrary(enabled = true) {
  return useQuery({
    queryKey: POINT_LIBRARY_KEY,
    queryFn: () => api.get<PointLibraryResult>('/devices/points/library'),
    enabled,
  })
}

/** 下载标准点表库 CSV（首列 template 为分组标注，可整库导入）。 */
export async function exportPointLibrary(): Promise<void> {
  const res = await http.get<unknown>('/devices/points/library/export', { responseType: 'blob' })
  downloadBlob(res.data, 'device-points-library.csv')
}

