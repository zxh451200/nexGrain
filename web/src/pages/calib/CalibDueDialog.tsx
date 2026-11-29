import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Skeleton } from '@/framework/ui/skeleton'
import { cn } from '@/lib/utils'
import { useCalibDue, type Calib } from './api'

export interface CalibDueDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Calib | null
}

const OVERDUE_CLASS = 'border-destructive/30 bg-destructive/10 text-destructive'
const NORMAL_CLASS = 'border-chart-2/30 bg-chart-2/10 text-chart-2'

function fmtDate(v: string | null, lang: string) {
  if (!v) return '-'
  const d = new Date(v.length === 10 ? `${v}T00:00:00` : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-xs font-medium text-muted-foreground">{label}</p>
      {children}
    </div>
  )
}

/** 某仪表的到期 / 超期信息（只读）：距下次标定日天数与逾期判断。 */
export function CalibDueDialog({ open, onOpenChange, record }: CalibDueDialogProps) {
  const { t, i18n } = useTranslation()
  const { data, isLoading } = useCalibDue(record?.id, open)

  const overdue = data?.overdue ?? false
  const daysLeft = data?.daysLeft ?? 0
  const daysText = overdue
    ? t('calib.due.overdueDays', { days: Math.abs(daysLeft) })
    : daysLeft === 0
      ? t('calib.due.dueToday')
      : t('calib.due.daysLeft', { days: daysLeft })

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('calib.due.title')}
      description={record?.name ? t('calib.due.description', { name: record.name }) : t('calib.due.descriptionShort')}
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
      ) : !data?.hasDue ? (
        <p className="text-sm text-muted-foreground">{t('calib.due.noDue')}</p>
      ) : (
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-3">
            <Badge variant="outline" className={cn(overdue ? OVERDUE_CLASS : NORMAL_CLASS)}>
              {overdue ? t('calib.due.overdue') : t('calib.due.normal')}
            </Badge>
            <span className="num text-sm font-medium text-foreground">{daysText}</span>
          </div>

          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label={t('calib.field.checkDate')}>
              <span className="num text-sm text-foreground">{fmtDate(record.checkDate, i18n.language)}</span>
            </Field>
            <Field label={t('calib.field.nextDue')}>
              <span className="num text-sm text-foreground">{fmtDate(record.nextDue, i18n.language)}</span>
            </Field>
            <Field label={t('calib.field.deviceCode')}>
              <span className="num text-sm text-foreground">{record.deviceCode || '-'}</span>
            </Field>
            <Field label={t('calib.field.result')}>
              <span className="text-sm text-foreground">{record.result || '-'}</span>
            </Field>
          </div>
        </div>
      )}
    </ResponsiveDialog>
  )
}