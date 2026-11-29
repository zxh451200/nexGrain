import { useQueries, useQuery } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page } from '@/framework/request/types'

/** GET /reports/overview 的返回体（report 模块，只读聚合）。 */
export interface Overview {
  warehouses: number
  devices: number
  onlineDevices: number
  alarmsToday: number
  alarmsByLevel: Record<string, number>
  stockTotal: number
  avgGrainTemp: number | null
}

/** 概览指标：未启用时（无 report:list 权限）不发起请求。 */
export function useOverview(enabled: boolean) {
  return useQuery({
    queryKey: ['workbench', 'overview'],
    queryFn: () => api.get<Overview>('/reports/overview'),
    enabled,
    staleTime: 60_000,
    retry: false,
  })
}

/** 一个待办计数项：复用某模块既有列表接口，只取第 1 页 total。 */
export interface CountSpec {
  key: string
  url: string
  query?: Record<string, unknown>
}

/** 并发取多个列表接口的 total；pageSize=1 只关心 total，失败时该卡片退化为「—」。 */
export function useCounts(specs: CountSpec[]) {
  return useQueries({
    queries: specs.map((s) => ({
      queryKey: ['workbench', 'count', s.key, s.query ?? {}],
      queryFn: () => api.get<Page<unknown>>(s.url, { ...(s.query ?? {}), page: 1, pageSize: 1 }),
      staleTime: 60_000,
      retry: false,
    })),
  })
}
