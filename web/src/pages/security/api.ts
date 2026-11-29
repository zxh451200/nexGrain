import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Security {
  id: string
  name: string
  kind: string
  location: string
  status: string
  createdAt: string
  updatedAt: string
}

export interface SecurityForm {
  name: string
  kind: string
  location: string
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type SecurityQuery = PageQuery

const KEY = ['security'] as const

export function useSecurityList(query: SecurityQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Security>>('/securities', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveSecurity() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: SecurityForm }) =>
      id ? api.put<Security>(`/securities/${id}`, data) : api.post<Security>('/securities', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 推进消防安防处置状态（normal -> alarm -> acked -> closed）：后端 /securities/:id/status，权限 security:edit。 */
export function useSetSecurityStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) => api.post<Security>(`/securities/${id}/status`, { status }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteSecuritys() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/securities/${ids[0]}`) : api.del('/securities', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
