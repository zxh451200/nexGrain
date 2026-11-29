import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export interface Videoai {
  id: string
  channel: string
  behavior: string
  level: string
  occurredAt: string | null
  status: string
  createdAt: string
  updatedAt: string
}

export interface VideoaiForm {
  channel: string
  behavior: string
  level: string
  occurredAt: string | null
  status: string
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type VideoaiQuery = PageQuery

const KEY = ['videoai'] as const

export function useVideoaiList(query: VideoaiQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Videoai>>('/videoais', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveVideoai() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: VideoaiForm }) =>
      id ? api.put<Videoai>(`/videoais/${id}`, data) : api.post<Videoai>('/videoais', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 推进视频AI行为处置状态（pending -> confirmed / ignored）：后端 /videoais/:id/status，权限 videoai:edit。 */
export function useSetVideoaiStatus() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) => api.post<Videoai>(`/videoais/${id}/status`, { status }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteVideoais() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/videoais/${ids[0]}`) : api.del('/videoais', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
