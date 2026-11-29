import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Door {
  id: string
  warehouse: string
  doorNo: string
  eventType: string
  occurredAt: string | null
  status: string
  createdAt: string
  updatedAt: string
}

export interface DoorForm {
  warehouse: string
  doorNo: string
  eventType: string
  occurredAt: string | null
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type DoorQuery = PageQuery

const KEY = ['door'] as const

export function useDoorList(query: DoorQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Door>>('/doors', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveDoor() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: DoorForm }) =>
      id ? api.put<Door>(`/doors/${id}`, data) : api.post<Door>('/doors', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 推进仓门异动处置状态（open -> acked -> closed）：后端 /doors/:id/status，权限 door:edit。 */
export function useSetDoorStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) => api.post<Door>(`/doors/${id}/status`, { status }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteDoors() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/doors/${ids[0]}`) : api.del('/doors', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
