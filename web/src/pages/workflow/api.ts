import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

// ==================== 嵌入式 BPMN 流程（/wf-defs、/wf-templates、/wf-insts） ====================

export type WfDefStatus = 'draft' | 'published' | 'disabled'
export type WfNodeKind = 'start' | 'approval' | 'exclusive' | 'end'
export type WfApproveMode = 'any' | 'all'
export type WfInstStatus = 'running' | 'approved' | 'rejected' | 'cancelled'

/** 流程节点（internal/x/bpmn.Node）。approvers 用「用户名」标识审批人。 */
export interface WfNode {
  key: string
  name: string
  kind: WfNodeKind
  approvers?: string[]
  mode?: WfApproveMode
  escalateTo?: string
}

/** 顺序流；when 为条件表达式（如 amount>50000），空表示默认/无条件。 */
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

/** 流程定义（biz_wf_def -> DefView）。 */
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

/** 内置流程模板（GET /wf-templates，不落库）。 */
export interface WfTemplate {
  key: string
  name: string
  definition: WfDefinition
}

/** 流程定义请求体（DefForm）。 */
export interface WfDefForm {
  key: string
  name: string
  status?: WfDefStatus
  definition: WfDefinition
}

export interface WfValidateResult {
  valid: boolean
  errors: string[]
}

/** 单条流转历史（bpmn.Event）。 */
export interface WfHistoryItem {
  at: string
  node: string
  actor: string
  action: string
  comment?: string
}

/** 流程实例（biz_wf_inst -> InstView）；current/done/votes/history 来自状态快照。 */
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

/** 发起实例请求体（InstForm）。 */
export interface WfInstForm {
  defId: string
  title: string
  bizType: string
  businessKey: string
  vars: Record<string, string>
}

/** 审批动作（对应后端 5 个 POST）。 */
export type WfInstAction = 'approve' | 'reject' | 'countersign' | 'rollback' | 'escalate'

/** 审批动作请求体（ActionForm）：comment 通用，approver 用于加签，toNode 用于回退。 */
export interface WfActionForm {
  comment?: string
  approver?: string
  toNode?: string
}

export type WfDefQuery = PageQuery
export type WfInstQuery = PageQuery

const KEY = ['workflow'] as const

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
    mutationFn: ({ id, data }: { id?: string; data: WfDefForm }) =>
      id ? api.put<WfDef>(`/wf-defs/${id}`, data) : api.post<WfDef>('/wf-defs', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteWfDef() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.del<null>(`/wf-defs/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useValidateWfDef() {
  return useMutation({
    mutationFn: (definition: WfDefinition) =>
      api.post<WfValidateResult>('/wf-defs/validate', { definition }),
  })
}

/** 内置流程模板：后端直接返回数组（非分页）。 */
export function useWfTemplates() {
  return useQuery({
    queryKey: [...KEY, 'templates'],
    queryFn: () => api.get<WfTemplate[]>('/wf-templates'),
    staleTime: 5 * 60 * 1000,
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

export function useStartWfInst() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: WfInstForm) => api.post<WfInst>('/wf-insts', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useWfInstAction(action: WfInstAction) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id: string; data: WfActionForm }) =>
      api.post<WfInst>(`/wf-insts/${id}/${action}`, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ==================== 旧版审批单据（/workflows，兼容保留） ====================

/** 旧版单据（Workflow -> View）。 */
export interface Workflow {
  id: string
  title: string
  bizType: string
  status: string
  submitter: string
  createdAt: string
  updatedAt: string
}

export interface WorkflowForm {
  title: string
  bizType: string
  status: string
  submitter: string
}

export type WorkflowAction = 'submit' | 'approve' | 'reject' | 'withdraw'
export type WorkflowQuery = PageQuery

export function useWorkflowList(query: WorkflowQuery) {
  return useQuery({
    queryKey: [...KEY, 'docs', query],
    queryFn: () => api.get<Page<Workflow>>('/workflows', query),
    placeholderData: keepPreviousData,
  })
}

export function useSaveWorkflow() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: WorkflowForm }) =>
      id ? api.put<Workflow>(`/workflows/${id}`, data) : api.post<Workflow>('/workflows', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteWorkflows() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del<null>(`/workflows/${ids[0]}`) : api.del<null>('/workflows', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useWorkflowAction(action: WorkflowAction) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<Workflow>(`/workflows/${id}/${action}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}
