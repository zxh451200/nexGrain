import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { DictTag } from '@/framework/components/DictTag'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Separator } from '@/framework/ui/separator'
import type { Grainqa } from './api'

export interface GrainqaDetailDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Grainqa | null
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-xs font-medium text-muted-foreground">{label}</p>
      {children}
    </div>
  )
}

/** 历史记录详情：查看完整问答、来源与状态。 */
export function GrainqaDetailDialog({ open, onOpenChange, record }: GrainqaDetailDialogProps) {
  const { t } = useTranslation()
  const sources = record?.source ? record.source.split(/[,，;；\s]+/).filter(Boolean) : []

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={record?.title || t('grainqa.detail.title')}
      description={t('grainqa.detail.description')}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      {record ? (
        <div className="flex flex-col gap-4">
          <Field label={t('grainqa.field.question')}>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground">{record.question || '-'}</p>
          </Field>
          <Separator />
          <Field label={t('grainqa.field.answer')}>
            <p className="whitespace-pre-wrap text-sm leading-relaxed text-foreground">{record.answer || '-'}</p>
          </Field>
          <Separator />
          <Field label={t('grainqa.field.source')}>
            {sources.length > 0 ? (
              <div className="flex flex-wrap gap-2">
                {sources.map((src) => (
                  <Badge key={src} variant="secondary">
                    {src}
                  </Badge>
                ))}
              </div>
            ) : (
              <span className="text-sm text-muted-foreground">-</span>
            )}
          </Field>
          <Separator />
          <Field label={t('grainqa.field.status')}>
            <DictTag dict="sys_status" value={record.status} />
          </Field>
        </div>
      ) : null}
    </ResponsiveDialog>
  )
}