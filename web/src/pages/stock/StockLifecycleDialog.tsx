import { useTranslation } from 'react-i18next'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Skeleton } from '@/framework/ui/skeleton'
import { cn } from '@/lib/utils'
import { useStockLifecycle, type Stock } from './api'

export interface StockLifecycleDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Stock | null
}

function fmtDate(v: string | null, lang: string) {
  if (!v) return '-'
  const d = new Date(v.length === 10 ? `${v}T00:00:00` : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

interface Step {
  key: string
  title: string
  value: string
  dot: string
  note?: string
}

/** 保管账卡生命周期：按入库时间推算储存年限与轮换建议（只读，用时间线展示）。 */
export function StockLifecycleDialog({ open, onOpenChange, record }: StockLifecycleDialogProps) {
  const { t, i18n } = useTranslation()
  const { data, isLoading } = useStockLifecycle(record?.id, open)

  const hasDate = !!record?.inDate
  const overdue = data?.overdue ?? false
  const years = data?.years ?? 0

  const steps: Step[] = record
    ? [
        {
          key: 'inDate',
          title: t('stock.lifecycle.inDate'),
          value: hasDate ? fmtDate(record.inDate, i18n.language) : '-',
          dot: hasDate ? 'bg-chart-2' : 'bg-muted-foreground',
          note: hasDate ? undefined : t('stock.lifecycle.noDate'),
        },
        {
          key: 'asOf',
          title: t('stock.lifecycle.asOf'),
          value: fmtDate(new Date().toISOString(), i18n.language),
          dot: 'bg-chart-3',
        },
        {
          key: 'storage',
          title: t('stock.lifecycle.storage'),
          value: hasDate ? t('stock.lifecycle.yearsValue', { years }) : '-',
          dot: 'bg-chart-4',
        },
        {
          key: 'rotation',
          title: t('stock.lifecycle.rotation'),
          value: overdue ? t('stock.lifecycle.overdue') : hasDate ? t('stock.lifecycle.normal') : '-',
          dot: overdue ? 'bg-destructive' : hasDate ? 'bg-chart-2' : 'bg-muted-foreground',
        },
      ]
    : []

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('stock.lifecycle.title')}
      description={record?.warehouse ? t('stock.lifecycle.description', { warehouse: record.warehouse }) : t('stock.lifecycle.descriptionShort')}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      {!record ? null : isLoading ? (
        <div className="flex flex-col gap-4">
          <Skeleton className="h-5 w-2/3" />
          <Skeleton className="h-5 w-1/2" />
          <Skeleton className="h-5 w-3/5" />
        </div>
      ) : (
        <ol className="flex flex-col gap-4">
          {steps.map((step, i) => (
            <li key={step.key} className="relative flex gap-3">
              <div className="flex flex-col items-center">
                <span className={cn('mt-1 h-3 w-3 shrink-0 rounded-full', step.dot)} aria-hidden="true" />
                {i < steps.length - 1 ? <span className="mt-1 w-px flex-1 bg-border" aria-hidden="true" /> : null}
              </div>
              <div className="flex min-w-0 flex-1 flex-col gap-0.5 pb-1">
                <span className="text-sm font-medium text-foreground">{step.title}</span>
                <span className="num text-xs text-muted-foreground">{step.value}</span>
                {step.note ? <span className="text-xs text-muted-foreground">{step.note}</span> : null}
              </div>
            </li>
          ))}
        </ol>
      )}
    </ResponsiveDialog>
  )
}