import type { WfDefStatus, WfInstStatus } from './api'

export type BadgeVariant = 'default' | 'secondary' | 'destructive' | 'success' | 'warning' | 'info' | 'outline'

export const defStatusVariant: Record<WfDefStatus, BadgeVariant> = {
  published: 'success',
  draft: 'warning',
  disabled: 'secondary',
}

export const instStatusVariant: Record<WfInstStatus, BadgeVariant> = {
  running: 'info',
  approved: 'success',
  rejected: 'destructive',
  cancelled: 'secondary',
}

export const docStatusVariant: Record<string, BadgeVariant> = {
  draft: 'warning',
  pending: 'info',
  approved: 'success',
  rejected: 'destructive',
}

export const instStatuses: WfInstStatus[] = ['running', 'approved', 'rejected', 'cancelled']
export const doneStatuses: WfInstStatus[] = ['approved', 'rejected', 'cancelled']
export const defStatuses: WfDefStatus[] = ['draft', 'published', 'disabled']

export const fmtTime = (value?: string) => (value ? new Date(value).toLocaleString() : '-')

/** InstView 没有单独的发起人字段，从流转记录里的 start 事件推导（后端真实数据）。 */
export const instInitiator = (inst: { history: { action: string; actor: string }[] }) =>
  inst.history.find((item) => item.action === 'start')?.actor ?? '-'
