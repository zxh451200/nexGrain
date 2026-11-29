// 本页与「审批中心」（web/src/pages/workflow）共用同一批 /wf-defs、/wf-insts 接口；
// mock 桩路由只注册一次（在 workflow.mock.ts 里，且比本页目录名更晚被 vite glob 加载，
// 若此处再注册一份会互相遮蔽），因此本页目录不再放 *.mock.ts。
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

export type WfDefStatus = 'draft' | 'published' | 'disabled'
export type WfNodeKind = 'start' | 'approval' | 'exclusive' | 'end'
export type WfApproveMode = 'any' | 'all'
export type WfInstStatus = 'running' | 'approved' | 'rejected' | 'cancelled'

export interface WfNode {
  key: string
  name: string
  kind: WfNodeKind
  approvers?: string[]
  mode?: WfApproveMode
  escalateTo?: string
}

export interface WfEdge {
  from: string
  to: string
  when?: string
}

export interface WfDefinition {
  key: string
  name: string
  start: string
  nodes: WfNode[]
  edges: WfEdge[]
}

export interface WfDef {
  id: string
  key: string
  name: string
  status: WfDefStatus
  version: number
  definition: WfDefinition
  createdAt: string
  updatedAt: string
}

export interface WfHistoryItem {
  at: string
  node: string
  actor: string
  action: string
  comment?: string
}

export interface WfInst {
  id: string
  defId: string
  defKey: string
  title: string
  bizType: string
  businessKey: string
  status: WfInstStatus
  current: string[]
  done: string[]
  vars: Record<string, string>
  votes: Record<string, Record<string, string>>
  history: WfHistoryItem[]
  createdAt: string
  updatedAt: string
}

export interface WfDefCreate {
  key: string
  name: string
  definition: WfDefinition
}

export interface WfDefUpdate {
  name: string
  definition: WfDefinition
  status: WfDefStatus
}

export interface WfValidateResult {
  valid: boolean
  errors: string[]
}

export interface WfInstCreate {
  defId: string
  title: string
  bizType: string
  businessKey: string
  vars: Record<string, string>
}

export interface WfActionInput {
  comment?: string
}

export interface WfCountersignInput {
  approver: string
  comment?: string
}

export interface WfRollbackInput {
  toNode: string
  comment?: string
}

export type WfDefQuery = PageQuery
export type WfInstQuery = PageQuery

const KEY = ['wfdesign'] as const

export function useWfDefList(query: WfDefQuery) {
  return useQuery({
    queryKey: [...KEY, 'defs', query],
    queryFn: () => api.get<Page<WfDef>>('/wf-defs', query),
    placeholderData: keepPreviousData,
  })
}

export function useWfDef(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'def', id],
    queryFn: () => api.get<WfDef>(`/wf-defs/${id}`),
    enabled: !!id,
  })
}

export function useSaveWfDef() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: WfDefCreate | WfDefUpdate }) =>
      id ? api.put<WfDef>(`/wf-defs/${id}`, data) : api.post<WfDef>('/wf-defs', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteWfDefs() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (ids: string[]) => {
      for (const id of ids) await api.del<null>(`/wf-defs/${id}`)
      return null
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useValidateWfDef() {
  return useMutation({
    mutationFn: (definition: WfDefinition) => api.post<WfValidateResult>('/wf-defs/validate', { definition }),
  })
}

export function useWfInstList(query: WfInstQuery) {
  return useQuery({
    queryKey: [...KEY, 'insts', query],
    queryFn: () => api.get<Page<WfInst>>('/wf-insts', query),
    placeholderData: keepPreviousData,
  })
}

export function useWfInst(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'inst', id],
    queryFn: () => api.get<WfInst>(`/wf-insts/${id}`),
    enabled: !!id,
  })
}

export function useSaveWfInst() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: WfInstCreate) => api.post<WfInst>('/wf-insts', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

function useInstAction<Input>(action: 'approve' | 'reject' | 'countersign' | 'rollback' | 'escalate') {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: Input }) =>
      api.post<WfInst>(`/wf-insts/${id}/${action}`, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useApproveInst() {
  return useInstAction<WfActionInput>('approve')
}

export function useRejectInst() {
  return useInstAction<WfActionInput>('reject')
}

export function useCountersignInst() {
  return useInstAction<WfCountersignInput>('countersign')
}

export function useRollbackInst() {
  return useInstAction<WfRollbackInput>('rollback')
}

export function useEscalateInst() {
  return useInstAction<WfActionInput>('escalate')
}
