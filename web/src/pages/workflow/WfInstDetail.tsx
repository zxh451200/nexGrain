import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ArrowUpRight, Check, CornerUpLeft, UserPlus, X } from 'lucide-react'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Textarea } from '@/framework/ui/textarea'
import { useWfDef, useWfInst, useWfInstAction, type WfInstAction, type WfNode } from './api'
import { fmtTime, instStatusVariant } from './display'
import { WfTimeline } from './WfTimeline'

export interface WfInstDetailProps {
  instId: string | null
  onClose: () => void
}

const ACTIONS: { key: WfInstAction; labelKey: string; icon: ReactNode }[] = [
  { key: 'approve', labelKey: 'workflow.inst.action.approve', icon: <Check aria-hidden="true" /> },
  { key: 'reject', labelKey: 'workflow.inst.action.reject', icon: <X aria-hidden="true" /> },
  { key: 'countersign', labelKey: 'workflow.inst.action.countersign', icon: <UserPlus aria-hidden="true" /> },
  { key: 'rollback', labelKey: 'workflow.inst.action.rollback', icon: <CornerUpLeft aria-hidden="true" /> },
  { key: 'escalate', labelKey: 'workflow.inst.action.escalate', icon: <ArrowUpRight aria-hidden="true" /> },
]

export function WfInstDetail({ instId, onClose }: WfInstDetailProps) {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const { data: inst, isLoading } = useWfInst(instId ?? undefined)
  const { data: def } = useWfDef(inst?.defId)
  const approve = useWfInstAction('approve')
  const reject = useWfInstAction('reject')
  const countersign = useWfInstAction('countersign')
  const rollback = useWfInstAction('rollback')
  const escalate = useWfInstAction('escalate')
  const [action, setAction] = useState<WfInstAction | null>(null)
  const [comment, setComment] = useState('')
  const [approver, setApprover] = useState('')
  const [toNode, setToNode] = useState('')

  useEffect(() => {
    setAction(null)
    setComment('')
    setApprover('')
    setToNode('')
  }, [instId])

  const pending = approve.isPending || reject.isPending || countersign.isPending || rollback.isPending || escalate.isPending
  const nodes: WfNode[] = def?.definition.nodes ?? []
  const nodeName = (key: string) => nodes.find((node) => node.key === key)?.name ?? key
  const running = inst?.status === 'running'
  const currentNode = inst?.current[0]
  const escalateAvailable = !!nodes.find((node) => node.key === currentNode)?.escalateTo
  const rollbackNodes = inst ? inst.done.filter((key) => nodes.some((node) => node.key === key && node.kind === 'approval')) : []
  const canConfirm =
    action === 'countersign' ? approver.trim() !== '' : action === 'rollback' ? toNode !== '' : action === null ? false : true

  const run = async () => {
    if (!inst || !action) return
    const label = t(`workflow.inst.action.${action}`)
    if (!(await confirm({ description: t('workflow.inst.confirmAction', { action: label }) }))) return
    try {
      if (action === 'approve') await approve.mutateAsync({ id: inst.id, data: { comment } })
      else if (action === 'reject') await reject.mutateAsync({ id: inst.id, data: { comment } })
      else if (action === 'countersign') await countersign.mutateAsync({ id: inst.id, data: { approver: approver.trim(), comment } })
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

  return (
    <ResponsiveDialog
      open={instId !== null}
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
      size="lg"
      title={inst ? inst.title : t('workflow.detail')}
      description={inst ? `${inst.defKey} · ${inst.businessKey}` : undefined}
      footer={
        running ? (
          <>
            <Button variant="outline" onClick={onClose}>
              {t('common.close')}
            </Button>
            <Button disabled={!canConfirm || pending} onClick={run}>
              {action ? t(`workflow.inst.action.${action}`) : t('common.confirm')}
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
            <Badge variant={instStatusVariant[inst.status]}>{t(`workflow.inst.status.${inst.status}`)}</Badge>
            <span className="num text-xs text-muted-foreground">{inst.defKey}</span>
            {inst.bizType ? <Badge variant="outline">{inst.bizType}</Badge> : null}
          </div>

          <dl className="grid grid-cols-1 gap-x-6 gap-y-3 text-sm md:grid-cols-2">
            <div className="flex items-center justify-between gap-2 md:justify-start">
              <dt className="shrink-0 text-muted-foreground">{t('workflow.inst.field.businessKey')}</dt>
              <dd className="num truncate text-foreground">{inst.businessKey || '-'}</dd>
            </div>
            <div className="flex items-center justify-between gap-2 md:justify-start">
              <dt className="shrink-0 text-muted-foreground">{t('workflow.inst.field.updatedAt')}</dt>
              <dd className="text-foreground">{fmtTime(inst.updatedAt)}</dd>
            </div>
          </dl>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('workflow.inst.field.current')}</h4>
            {inst.current.length > 0 ? (
              <div className="flex flex-wrap gap-1.5">
                {inst.current.map((key) => (
                  <Badge key={key} variant="info">
                    {nodeName(key)}
                  </Badge>
                ))}
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">{t('workflow.inst.currentEmpty')}</p>
            )}
          </section>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('workflow.inst.field.vars')}</h4>
            {Object.keys(inst.vars).length > 0 ? (
              <dl className="grid grid-cols-1 gap-x-6 gap-y-2 text-sm md:grid-cols-2">
                {Object.entries(inst.vars).map(([key, value]) => (
                  <div key={key} className="flex items-center justify-between gap-2 md:justify-start">
                    <dt className="num shrink-0 text-muted-foreground">{key}</dt>
                    <dd className="truncate text-foreground">{value}</dd>
                  </div>
                ))}
              </dl>
            ) : (
              <p className="text-sm text-muted-foreground">{t('workflow.inst.varsEmpty')}</p>
            )}
          </section>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('workflow.inst.field.votes')}</h4>
            {Object.keys(inst.votes).length > 0 ? (
              <div className="flex flex-col gap-2">
                {Object.entries(inst.votes).map(([nodeKey, byActor]) => (
                  <div key={nodeKey} className="rounded-md border border-border p-2">
                    <div className="mb-1 text-xs font-medium text-muted-foreground">{nodeName(nodeKey)}</div>
                    <div className="flex flex-wrap gap-1.5">
                      {Object.entries(byActor).map(([actor, result]) => (
                        <Badge key={actor} variant={result === 'reject' ? 'destructive' : 'outline'} className="num">
                          {actor}: {result}
                        </Badge>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">{t('workflow.inst.votesEmpty')}</p>
            )}
          </section>

          <section>
            <h4 className="mb-2 text-sm font-medium text-foreground">{t('workflow.inst.field.history')}</h4>
            {inst.history.length > 0 ? (
              <WfTimeline items={inst.history} nodeLabel={nodeName} />
            ) : (
              <p className="text-sm text-muted-foreground">{t('workflow.inst.historyEmpty')}</p>
            )}
          </section>

          {running ? (
            <section className="rounded-lg border border-border p-3">
              <div className="mb-2 text-sm font-medium text-foreground">{t('common.actions')}</div>
              <div className="flex flex-wrap gap-2">
                {ACTIONS.map((item) => {
                  const disabled = item.key === 'escalate' && !escalateAvailable
                  return (
                    <Button
                      key={item.key}
                      type="button"
                      size="sm"
                      variant={action === item.key ? 'default' : 'outline'}
                      disabled={disabled}
                      onClick={() => setAction(item.key)}
                    >
                      {item.icon}
                      {t(item.labelKey)}
                    </Button>
                  )
                })}
              </div>
              {action === 'escalate' && !escalateAvailable ? (
                <p className="mt-2 text-xs text-muted-foreground">{t('workflow.inst.escalateUnavailable')}</p>
              ) : null}
              {action ? (
                <div className="mt-3 flex flex-col gap-2">
                  {action === 'countersign' ? (
                    <Input
                      value={approver}
                      onChange={(e) => setApprover(e.target.value)}
                      placeholder={t('workflow.inst.approver')}
                      aria-label={t('workflow.inst.approver')}
                    />
                  ) : null}
                  {action === 'rollback' ? (
                    <Select value={toNode} onValueChange={setToNode}>
                      <SelectTrigger aria-label={t('workflow.inst.toNode')}>
                        <SelectValue placeholder={t('workflow.inst.toNode')} />
                      </SelectTrigger>
                      <SelectContent>
                        {rollbackNodes.map((key) => (
                          <SelectItem key={key} value={key}>
                            {nodeName(key)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  ) : null}
                  <Textarea
                    value={comment}
                    onChange={(e) => setComment(e.target.value)}
                    placeholder={t('workflow.inst.commentPlaceholder')}
                    aria-label={t('workflow.inst.comment')}
                  />
                </div>
              ) : null}
            </section>
          ) : (
            <p className="rounded-lg border border-border bg-muted/50 p-3 text-sm text-muted-foreground">
              {t('workflow.inst.notRunning')}
            </p>
          )}
        </div>
      )}
    </ResponsiveDialog>
  )
}
