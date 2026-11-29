import { useTranslation } from 'react-i18next'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Skeleton } from '@/framework/ui/skeleton'
import { useCalibTemplates } from './api'

export interface CalibTemplatesDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** 计量标定 / 防雷接地检测的参考项目与周期（只读）：内置参考模板，落地以属地确认为准。 */
export function CalibTemplatesDialog({ open, onOpenChange }: CalibTemplatesDialogProps) {
  const { t } = useTranslation()
  const { data, isLoading } = useCalibTemplates(open)
  const rows = data?.templates ?? []

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('calib.templates.title')}
      description={t('calib.templates.description')}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      {isLoading ? (
        <div className="flex flex-col gap-4">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-2/3" />
        </div>
      ) : rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('calib.templates.empty')}</p>
      ) : (
        <div className="flex flex-col gap-4">
          <div className="flex flex-col divide-y rounded-md border">
            {rows.map((r) => (
              <div key={r.item} className="flex flex-col gap-1.5 p-3">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-medium text-foreground">{r.item}</span>
                  <Badge variant="outline" className="border-border text-muted-foreground">
                    {r.confirmed ? t('calib.templates.confirmed') : t('calib.templates.unconfirmed')}
                  </Badge>
                </div>
                <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                  <span>
                    {t('calib.templates.field.kind')}: {r.kind}
                  </span>
                  <span className="num">
                    {t('calib.templates.field.cycle')}: {t('calib.templates.cycleMonths', { months: r.cycleMonths })}
                  </span>
                </div>
                <p className="text-xs text-muted-foreground">
                  {t('calib.templates.field.basis')}: {r.basis}
                </p>
              </div>
            ))}
          </div>
          {data?.note ? <p className="text-xs text-muted-foreground">{data.note}</p> : null}
        </div>
      )}
    </ResponsiveDialog>
  )
}
