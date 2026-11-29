import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { Send } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Checkbox } from '@/framework/ui/checkbox'
import { Input } from '@/framework/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Separator } from '@/framework/ui/separator'
import { Skeleton } from '@/framework/ui/skeleton'
import { ITEM_RESULTS, usePatrolItems, usePatrolTemplates, useReportItem, type Patrol } from './api'
import { RESULT_VARIANT, STATUS_VARIANT } from './meta'

export interface PatrolDetailDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Patrol | null
}

function fmt(v: string | null, lang: string) {
  if (!v) return '-'
  const d = new Date(v.length === 10 ? `${v}T00:00:00` : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(d)
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-xs font-medium text-muted-foreground">{label}</p>
      {children}
    </div>
  )
}

/** 任务详情：基础信息 + 检查项明细列表 + 按模板勾选异常上报。 */
export function PatrolDetailDialog({ open, onOpenChange, record }: PatrolDetailDialogProps) {
  const { t, i18n } = useTranslation()
  const templates = usePatrolTemplates()
  const itemsQuery = usePatrolItems(record?.id, open)
  const report = useReportItem()

  const points = useMemo(() => templates.data ?? [], [templates.data])
  const [point, setPoint] = useState('')
  const [checked, setChecked] = useState<string[]>([])
  const [result, setResult] = useState<string>('normal')
  const [remark, setRemark] = useState('')

  useEffect(() => {
    if (!open) return
    setPoint(points[0]?.point ?? '')
    setChecked([])
    setResult('normal')
    setRemark('')
  }, [open, points])

  const current = points.find((p) => p.point === point)
  const editable = record?.status !== 'done'

  const toggleItem = (name: string) => {
    setChecked((list) => (list.includes(name) ? list.filter((x) => x !== name) : [...list, name]))
  }

  const onReport = async () => {
    if (!record || checked.length === 0 || report.isPending) return
    try {
      for (const name of checked) {
        await report.mutateAsync({ id: record.id, data: { point, item: name, result, remark: remark.trim() } })
      }
      toast.success(t('patrol.report.done', { n: checked.length }))
      setChecked([])
      setRemark('')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const items = itemsQuery.data ?? []

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={record?.warehouse || t('patrol.detail.title')}
      description={t('patrol.detail.description')}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      {record ? (
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label={t('patrol.field.status')}>
              <div>
                <Badge variant={STATUS_VARIANT[record.status] ?? 'secondary'}>{t(`patrol.status.${record.status}`, { defaultValue: record.status })}</Badge>
              </div>
            </Field>
            <Field label={t('patrol.field.assignee')}>
              <span className="text-sm text-foreground">{record.assignee || '-'}</span>
            </Field>
            <Field label={t('patrol.field.route')}>
              <span className="text-sm text-foreground">{record.route || '-'}</span>
            </Field>
            <Field label={t('patrol.field.scheduledAt')}>
              <span className="num text-sm text-foreground">{fmt(record.scheduledAt, i18n.language)}</span>
            </Field>
            <Field label={t('patrol.field.startedAt')}>
              <span className="num text-sm text-foreground">{fmt(record.startedAt, i18n.language)}</span>
            </Field>
            <Field label={t('patrol.field.finishedAt')}>
              <span className="num text-sm text-foreground">{fmt(record.finishedAt, i18n.language)}</span>
            </Field>
          </div>

          <Field label={t('patrol.field.findings')}>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground">{record.findings || '-'}</p>
          </Field>

          <Separator />

          <section className="flex flex-col gap-3">
            <h3 className="text-sm font-semibold text-foreground">{t('patrol.items.title')}</h3>
            {itemsQuery.isLoading ? (
              <div className="space-y-2">
                <Skeleton className="h-4 w-2/3" />
                <Skeleton className="h-4 w-1/2" />
              </div>
            ) : items.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('patrol.items.empty')}</p>
            ) : (
              <ul className="flex flex-col gap-2">
                {items.map((it) => (
                  <li key={it.id} className="rounded-lg border border-border bg-background p-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-xs text-muted-foreground">{it.point}</span>
                      <span className="text-sm font-medium text-foreground">{it.item}</span>
                      <Badge variant={RESULT_VARIANT[it.result] ?? 'secondary'}>
                        {t(`patrol.result.${it.result}`, { defaultValue: it.result })}
                      </Badge>
                      <span className="num ms-auto text-xs text-muted-foreground">{fmt(it.createdAt, i18n.language)}</span>
                    </div>
                    {it.remark ? <p className="mt-1 whitespace-pre-wrap text-sm text-muted-foreground">{it.remark}</p> : null}
                  </li>
                ))}
              </ul>
            )}
          </section>

          {editable ? (
            <Can perm="patrol:edit">
              <section className="flex flex-col gap-3 rounded-lg border border-border bg-muted/40 p-4">
                <h3 className="text-sm font-semibold text-foreground">{t('patrol.report.title')}</h3>

                <div className="flex flex-col gap-3 md:flex-row md:items-end">
                  <div className="flex flex-col gap-1.5 md:w-56">
                    <span className="text-xs font-medium text-muted-foreground">{t('patrol.field.point')}</span>
                    <Select value={point} onValueChange={setPoint}>
                      <SelectTrigger aria-label={t('patrol.field.point')}>
                        <SelectValue placeholder={t('patrol.report.pointPlaceholder')} />
                      </SelectTrigger>
                      <SelectContent>
                        {points.map((p) => (
                          <SelectItem key={p.point} value={p.point}>
                            {p.point}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="flex flex-col gap-1.5 md:w-40">
                    <span className="text-xs font-medium text-muted-foreground">{t('patrol.field.result')}</span>
                    <Select value={result} onValueChange={setResult}>
                      <SelectTrigger aria-label={t('patrol.field.result')}>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {ITEM_RESULTS.map((r) => (
                          <SelectItem key={r} value={r}>
                            {t(`patrol.result.${r}`)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                </div>

                <div className="flex flex-col gap-2">
                  <span className="text-xs font-medium text-muted-foreground">{t('patrol.report.selectItems')}</span>
                  {(current?.items ?? []).length === 0 ? (
                    <p className="text-sm text-muted-foreground">{t('patrol.report.noItems')}</p>
                  ) : (
                    <ul className="flex flex-col gap-2">
                      {(current?.items ?? []).map((name) => (
                        <li key={name}>
                          <label className="flex min-h-11 cursor-pointer items-center gap-3 md:min-h-0">
                            <Checkbox checked={checked.includes(name)} onCheckedChange={() => toggleItem(name)} />
                            <span className="text-sm text-foreground">{name}</span>
                          </label>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>

                <Input
                  value={remark}
                  onChange={(e) => setRemark(e.target.value)}
                  placeholder={t('patrol.report.remarkPlaceholder')}
                  aria-label={t('patrol.field.remark')}
                />

                <Button
                  type="button"
                  className="min-h-11 w-full md:min-h-0 md:w-auto md:self-end"
                  disabled={checked.length === 0 || report.isPending}
                  onClick={onReport}
                >
                  <Send aria-hidden="true" />
                  {t('patrol.action.report')}
                </Button>
              </section>
            </Can>
          ) : null}
        </div>
      ) : null}
    </ResponsiveDialog>
  )
}
