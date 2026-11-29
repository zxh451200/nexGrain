import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { DISPOSITIONS, useDisposeQuality, type Disposition, type Quality } from './api'
import { QualityDispositionBadge } from './QualityDispositionBadge'

export interface QualityDisposeDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Quality | null
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-xs font-medium text-muted-foreground">{label}</p>
      {children}
    </div>
  )
}

/** 不合格处置：选择处置结论后写回，后端同步落一条防篡改留痕（qualified|degraded|rejected）。 */
export function QualityDisposeDialog({ open, onOpenChange, record }: QualityDisposeDialogProps) {
  const { t } = useTranslation()
  const dispose = useDisposeQuality()
  const [disposition, setDisposition] = useState<Disposition>('qualified')

  useEffect(() => {
    if (open) setDisposition('qualified')
  }, [open])

  const onSubmit = async () => {
    if (!record || dispose.isPending) return
    try {
      const res = await dispose.mutateAsync({ id: record.id, disposition })
      toast.success(t('quality.dispose.done', { version: res.seal.version }))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const formId = 'quality-dispose-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('quality.dispose.title')}
      description={t('quality.dispose.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={dispose.isPending}>
            {t('quality.dispose.confirm')}
          </Button>
        </>
      }
    >
      {record ? (
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            <Field label={t('quality.field.sampleNo')}>
              <span className="text-sm text-foreground">{record.sampleNo || '-'}</span>
            </Field>
            <Field label={t('quality.field.grainType')}>
              <span className="text-sm text-foreground">{record.grainType || '-'}</span>
            </Field>
            <Field label={t('quality.field.grade')}>
              <span className="text-sm text-foreground">{record.grade || '-'}</span>
            </Field>
            <Field label={t('quality.dispose.current')}>
              <div>
                <QualityDispositionBadge value={record.result} />
              </div>
            </Field>
          </div>

          <FormLayout
            id={formId}
            onSubmit={(e) => {
              e.preventDefault()
              void onSubmit()
            }}
          >
            <FormGrid cols={1}>
              <div className="flex flex-col gap-1.5">
                <label className="text-sm font-medium text-foreground" htmlFor="quality-dispose-result">
                  {t('quality.dispose.result')}
                </label>
                <Select value={disposition} onValueChange={(v) => setDisposition(v as Disposition)}>
                  <SelectTrigger id="quality-dispose-result" className="min-h-11 md:min-h-0">
                    <SelectValue placeholder={t('common.pleaseSelect')} />
                  </SelectTrigger>
                  <SelectContent>
                    {DISPOSITIONS.map((d) => (
                      <SelectItem key={d} value={d}>
                        {t(`quality.disposition.${d}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </FormGrid>
          </FormLayout>
        </div>
      ) : null}
    </ResponsiveDialog>
  )
}