import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Control {
  id: string
  name: string
  kind: string
  warehouse: string
  action: string
  status: string
  decision: string
  decidedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface ControlForm {
  name: string
  kind: string
  warehouse: string
  action: string
  status: string
  decision: string
  decidedAt: string | null
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type ControlQuery = PageQuery

const KEY = ['control'] as const

export function useControlList(query: ControlQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Control>>('/controls', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveControl() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: ControlForm }) =>
      id ? api.put<Control>(`/controls/${id}`, data) : api.post<Control>('/controls', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteControls() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/controls/${ids[0]}`) : api.del('/controls', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 下发任务状态：与后端 control_task 状态机一致（pending -> sent -> ack / failed）。 */
export type TaskStatus = 'pending' | 'sent' | 'ack' | 'failed'

/** 一条控制指令的下发任务（P0 为模拟下发，不真正操作设备）。 */
export interface TaskView {
  id: string
  controlId: string
  warehouse: string
  action: string
  payload: string
  status: TaskStatus
  attempts: number
  lastCode: number
  lastMessage: string
  nextRetryAt: string | null
  sentAt: string | null
  createdAt: string
  updatedAt: string
}

/** 下发任务列表查询：status + controlId 过滤。 */
export type TaskQuery = PageQuery & { status?: string; controlId?: string }

/** 下发任务列表（/controls/tasks）。 */
export function useTaskList(query: TaskQuery) {
  return useQuery({
    queryKey: [...KEY, 'tasks', query],
    queryFn: () => api.get<Page<TaskView>>('/controls/tasks', query),
    placeholderData: keepPreviousData,
  })
}

/** 当前可用的下发器（P0 只有 mock：只登记 / 记录，不真正下发设备）。 */
export function useDispatchers() {
  return useQuery({
    queryKey: [...KEY, 'dispatchers'],
    queryFn: () => api.get<{ dispatchers: string[] }>('/controls/dispatchers'),
  })
}

/** 手动下发一次：成功 status=sent，失败 status=failed 并带 lastCode/lastMessage/nextRetryAt。 */
export function useDispatchTask() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<TaskView>(`/controls/tasks/${id}/dispatch`, undefined, { silent: true }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 失败重试：重置并立即下发。 */
export function useRetryTask() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<TaskView>(`/controls/tasks/${id}/retry`, undefined, { silent: true }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 下达指令：登记控制指令 + 自动入队一条 pending 下发任务；成功后刷新台账与下发任务。 */
export function useIssueControl() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Control>(`/controls/${id}/issue`, { gassing: false }, { silent: true }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

  /** 手动补跑到期下发结果：可用下发器 + 单批上限。 */
export interface DispatchDueResult {
  dispatchers: string[]
  batch: number
}

  // 手动补跑语义：到期下发已由用户区调度器按间隔自动执行（见 docs-biz/16），本接口同步跑一轮补发；
  // 批内单条失败只计入计数、不中断整批（DispatchDue 直连 dispatchWith，不受严格模式影响）。
  /** 手动补跑到期下发（POST /controls/tasks/dispatch-due）：立即跑一轮断点续传补发。 */
export function useDispatchDue() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<DispatchDueResult>('/controls/tasks/dispatch-due', undefined, { silent: true }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
