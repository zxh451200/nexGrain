import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ArrowUpRight, Check, CornerUpLeft, UserPlus, X } from 'lucide-react'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import {
  useApproveInst,
  useCountersignInst,
  useEscalateInst,
  useRejectInst,
  useRollbackInst,
  useWfDef,
  useWfInst,
  type WfInstStatus,
} from './api'

type InstAction = 'approve' | 'reject' | 'countersign' | 'rollback' | 'escalate'

const instStatusVariant: Record<WfInstStatus, 'info' | 'success' | 'destructive' | 'secondary'> = {
  running: 'info',
  approved: 'success',
  rejected: 'destructive',
  cancelled: 'secondary',
}

const fmtTime = (value?: string) => (value ? new Date(value).toLocaleString() : '-')

export interface WfInstDetailDialogProps {
  instId: string | null
  onClose: () => void
}

export function WfInstDetailDialog({ instId, onClose }: WfInstDetailDialogProps) {
  const { t } = useTranslation()
  const { data: inst, isLoading } = useWfInst(instId ?? undefined)
  const { data: def } = useWfDef(inst?.defId)
  const approve = useApproveInst()
  const reject = useRejectInst()
  const countersign = useCountersignInst()
  const rollback = useRollbackInst()
  const escalate = useEscalateInst()
  const [action, setAction] = useState<InstAction | null>(null)
  const [comment, setComment] = useState('')
  const [approver, setApprover] = useState('')
  const [toNode, setToNode] = useState('')

  useEffect(() => {
    setAction(null)
    setComment('')
    setApprover('')
    setToNode('')
  }, [instId])

  const pending =
    approve.isPending || reject.isPending || countersign.isPending || rollback.isPending || escalate.isPending
  const nodeName = (nodeKey: string) => def?.definition.nodes.find((n) => n.key === nodeKey)?.name ?? nodeKey
  const canConfirm =
    action === 'countersign' ? approver.trim() !== '' : action === 'rollback' ? toNode !== '' : true

  const run = async () => {
    if (!inst || !action) return
    try {
      if (action === 'approve') await approve.mutateAsync({ id: inst.id, data: { comment } })
      else if (action === 'reject') await reject.mutateAsync({ id: inst.id, data: { comment } })
      else if (action === 'countersign')
        await countersign.mutateAsync({ id: inst.id, data: { approver: approver.trim(), comment } })
      else if (action === 'rollback') await rollback.mutateAsync({ id: inst.id, data: { toNode, comment } })
      else await escalate.mutateAsync({ id: inst.id, data: { comment } })
      toast.success(t('common.operateSuccess'))
      setAction(null)
      setComment('')
      setApprover('')
      setToNode('')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.operateFailed'))
    }
  }

  const actions: { key: InstAction; label: string; icon: ReactNode }[] = [
    { key: 'approve', label: t('wfdesign.inst.action.approve'), icon: <Check aria-hidden="true" /> },
    { key: 'reject', label: t('wfdesign.inst.action.reject'), icon: <X aria-hidden="true" /> },
    { key: 'countersign', label: t('wfdesign.inst.action.countersign'), icon: <UserPlus aria-hidden="true" /> },
    { key: 'rollback', label: t('wfdesign.inst.action.rollback'), icon: <CornerUpLeft aria-hidden="true" /> },
    { key: 'escalate', label: t('wfdesign.inst.action.escalate'), icon: <ArrowUpRight aria-hidden="true" /> },
  ]

  const running = inst?.status === 'running'

  return (
    <ResponsiveDialog
      open={instId !== null}
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
      size="lg"
      title={inst ? inst.title : t('wfdesign.inst.detail')}
      description={inst ? `${inst.defKey} · ${inst.businessKey}` : undefined}
      footer={
        running ? (
          <>
            <Button variant="outline" onClick={onClose}>
              {t('common.close')}
            </Button>
            <Button disabled={!action || !canConfirm || pending} onClick={run}>
              {action ? t(`wfdesign.inst.action.${action}`) : t('common.confirm')}
            </Button>
          </>
        ) : (
          <Button variant="outline" onClick={onClose}>
            {t('common.close')}
          </Button>
        )
      }
    >
      {isLoading || !inst ? (
        <p className="py-8 text-center text-sm text-muted-foreground">{t('common.loading')}</p>
      ) : (
        <div className="flex flex-col gap-5">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant={instStatusVariant[inst.status]}>{t(`wfdesign.inst.status.${inst.status}`)}</Badge>
            <span className="text-xs text-muted-foreground">
              {t('wfdesign.inst.field.bizType')}: {inst.bizType || '-'}
            </span>
            <span className="text-xs text-muted-foreground">
              {t('common.updatedAt')}: {fmtTime(inst.updatedAt)}
            </span>
          </div>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('wfdesign.inst.currentNodes')}</h4>
            <div className="flex flex-wrap gap-1.5">
              {inst.current.length > 0 ? (
                inst.current.map((nodeKey) => (
                  <Badge key={nodeKey} variant="default">
                    {nodeName(nodeKey)}
                  </Badge>
                ))
              ) : (
                <span className="text-sm text-muted-foreground">-</span>
              )}
            </div>
          </section>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('wfdesign.inst.doneNodes')}</h4>
            <div className="flex flex-wrap gap-1.5">
              {inst.done.length > 0 ? (
                inst.done.map((nodeKey) => (
                  <Badge key={nodeKey} variant="secondary">
                    {nodeName(nodeKey)}
                  </Badge>
                ))
              ) : (
                <span className="text-sm text-muted-foreground">-</span>
              )}
            </div>
          </section>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('wfdesign.inst.field.vars')}</h4>
            {Object.keys(inst.vars).length > 0 ? (
              <dl className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                {Object.entries(inst.vars).map(([k, v]) => (
                  <div
                    key={k}
                    className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-1.5 text-sm"
                  >
                    <dt className="text-muted-foreground">{k}</dt>
                    <dd className="num truncate text-foreground">{v}</dd>
                  </div>
                ))}
              </dl>
            ) : (
              <p className="text-sm text-muted-foreground">{t('wfdesign.inst.noVars')}</p>
            )}
          </section>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('wfdesign.inst.field.votes')}</h4>
            {Object.keys(inst.votes).length > 0 ? (
              <div className="flex flex-col gap-2">
                {Object.entries(inst.votes).map(([nodeKey, byActor]) => (
                  <div key={nodeKey} className="rounded-md border border-border p-2">
                    <div className="mb-1 text-xs font-medium text-muted-foreground">{nodeName(nodeKey)}</div>
                    <div className="flex flex-wrap gap-1.5">
                      {Object.entries(byActor).map(([actor, result]) => (
                        <Badge key={actor} variant="outline" className="num">
                          {actor}: {result}
                        </Badge>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">{t('wfdesign.inst.noVotes')}</p>
            )}
          </section>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('wfdesign.inst.field.history')}</h4>
            <ol className="relative ms-1.5 flex flex-col gap-3 border-s border-border ps-4">
              {inst.history.map((h, i) => (
                <li key={`${h.at}-${i}`} className="relative">
                  <span className="absolute -start-[21px] top-1.5 h-2.5 w-2.5 rounded-full bg-primary" />
                  <div className="flex flex-wrap items-center gap-2 text-sm">
                    <span className="font-medium text-foreground">
                      {t(`wfdesign.inst.action.${h.action}`, { defaultValue: h.action })}
                    </span>
                    <span className="text-muted-foreground">{nodeName(h.node)}</span>
                    <span className="num text-xs text-muted-foreground">{h.actor}</span>
                    <span className="text-xs text-muted-foreground">{fmtTime(h.at)}</span>
                  </div>
                  {h.comment ? <p className="mt-0.5 text-xs text-muted-foreground">{h.comment}</p> : null}
                </li>
              ))}
            </ol>
          </section>

          {running ? (
            <section className="rounded-lg border border-border p-3">
              <div className="mb-2 text-sm font-medium text-foreground">{t('common.actions')}</div>
              <div className="flex flex-wrap gap-2">
                {actions.map((a) => (
                  <Button
                    key={a.key}
                    type="button"
                    size="sm"
                    variant={action === a.key ? 'default' : 'outline'}
                    onClick={() => setAction(a.key)}
                  >
                    {a.icon}
                    {a.label}
                  </Button>
                ))}
              </div>
              {action ? (
                <div className="mt-3 flex flex-col gap-2">
                  {action === 'countersign' ? (
                    <Input
                      value={approver}
                      onChange={(e) => setApprover(e.target.value)}
                      placeholder={t('wfdesign.inst.approver')}
                      aria-label={t('wfdesign.inst.approver')}
                    />
                  ) : null}
                  {action === 'rollback' ? (
                    <Select value={toNode} onValueChange={setToNode}>
                      <SelectTrigger aria-label={t('wfdesign.inst.toNode')}>
                        <SelectValue placeholder={t('wfdesign.inst.toNode')} />
                      </SelectTrigger>
                      <SelectContent>
                        {inst.done.map((nodeKey) => (
                          <SelectItem key={nodeKey} value={nodeKey}>
                            {nodeName(nodeKey)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  ) : null}
                  <Textarea
                    value={comment}
                    onChange={(e) => setComment(e.target.value)}
                    placeholder={t('wfdesign.inst.commentPlaceholder')}
                    aria-label={t('wfdesign.inst.comment')}
                  />
                </div>
              ) : null}
            </section>
          ) : (
            <p className="rounded-lg border border-border bg-muted/50 p-3 text-sm text-muted-foreground">
              {t('wfdesign.inst.notRunning')}
            </p>
          )}
        </div>
      )}
    </ResponsiveDialog>
  )
}
