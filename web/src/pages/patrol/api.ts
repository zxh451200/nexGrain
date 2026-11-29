import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

/** 巡仓任务状态：与后端 internal/modules/patrol 的状态机一致（pending -> in_progress -> done）。 */
export const PATROL_STATUSES = ['pending', 'in_progress', 'done'] as const
export type PatrolStatus = (typeof PATROL_STATUSES)[number]

/** 检查项结果：正常 / 异常 / 不适用。字符串编码，不依赖字典。 */
export const ITEM_RESULTS = ['normal', 'abnormal', 'na'] as const
export type PatrolItemResult = (typeof ITEM_RESULTS)[number]

export interface Patrol {
  id: string
  warehouse: string
  route: string
  assignee: string
  status: string
  scheduledAt: string | null
  startedAt: string | null
  finishedAt: string | null
  findings: string
  createdAt: string
  updatedAt: string
}

/** 新增 / 修改巡仓任务：状态流转与结论走各自接口，不在这里改。 */
export interface PatrolForm {
  warehouse: string
  route: string
  assignee: string
  scheduledAt: string | null
}

/** 一条检查项明细 / 异常上报。 */
export interface PatrolItem {
  id: string
  patrolId: string
  point: string
  item: string
  result: string
  remark: string
  images: string[]
  createdAt: string
  updatedAt: string
}

export interface PatrolItemForm {
  point: string
  item: string
  result: string
  remark?: string
  images?: string[]
}

/** 完成巡仓：填结论，并可选把检查项一并落库。 */
export interface PatrolFinishForm {
  findings?: string
  items?: PatrolItemForm[]
}

/** 内置巡仓检查项模板：一个检查点 + 若干检查项。 */
export interface PatrolTemplate {
  point: string
  items: string[]
}

/** 列表查询：keyword + 状态筛选。 */
export type PatrolQuery = PageQuery & { status?: string }

const KEY = ['patrol'] as const

export function usePatrolList(query: PatrolQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Patrol>>('/patrols', query),
    placeholderData: keepPreviousData,
  })
}

export function useSavePatrol() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: PatrolForm }) =>
      id ? api.put<Patrol>(`/patrols/${id}`, data) : api.post<Patrol>('/patrols', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeletePatrols() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/patrols/${ids[0]}`) : api.del('/patrols', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 内置巡仓检查项模板（只读，纯函数，不落库）。 */
export function usePatrolTemplates() {
  return useQuery({
    queryKey: [...KEY, 'templates'],
    queryFn: () => api.get<PatrolTemplate[]>('/patrols/templates'),
    staleTime: Infinity,
  })
}

/** 某任务下的检查项明细。 */
export function usePatrolItems(patrolId?: string, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'items', patrolId],
    queryFn: () => api.get<PatrolItem[]>(`/patrols/${patrolId}/items`),
    enabled: enabled && !!patrolId,
  })
}

/** 开始巡仓：pending / in_progress -> in_progress。 */
export function useStartPatrol() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Patrol>(`/patrols/${id}/start`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 完成巡仓：写结论并把检查项落库。 */
export function useFinishPatrol() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: PatrolFinishForm }) => api.post<Patrol>(`/patrols/${id}/finish`, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 异常上报：落一条检查项明细，不改任务状态。 */
export function useReportItem() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: PatrolItemForm }) => api.post<PatrolItem>(`/patrols/${id}/report`, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
