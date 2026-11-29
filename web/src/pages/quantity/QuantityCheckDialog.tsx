import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { cn } from '@/lib/utils'
import { DEFAULT_TOLERANCE, compareQuantities, useCheckQuantity, type Quantity } from './api'
import { QuantityStatusBadge } from './QuantityStatusBadge'

export interface QuantityCheckDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Quantity | null
}

interface FormValues {
  tolerance: string
}

const empty: FormValues = { tolerance: '2' }
const NUMBER_RE = /^\d*\.?\d*$/
const ABNORMAL_CLASS = 'border-destructive/30 bg-destructive/10 text-destructive'
const NORMAL_CLASS = 'border-chart-2/30 bg-chart-2/10 text-chart-2'

const fmtNum = (n: number) => (Number.isFinite(n) ? n.toLocaleString(undefined, { maximumFractionDigits: 3 }) : '-')
const fmtPct = (r: number) => `${(r * 100).toFixed(2)}%`

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-xs font-medium text-muted-foreground">{label}</p>
      {children}
    </div>
  )
}

/** 账实比对：填容差（%），后端按 偏差=实测-账面、|偏差|/账面>容差 判超限并回写状态。 */
export function QuantityCheckDialog({ open, onOpenChange, record }: QuantityCheckDialogProps) {
  const { t } = useTranslation()
  const check = useCheckQuantity()
  const [result, setResult] = useState<Quantity | null>(null)

  const schema = useMemo(
    () =>
      z.object({
        tolerance: z.string().trim().regex(NUMBER_RE, t('quantity.check.toleranceInvalid')),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) {
      form.reset(empty)
      setResult(null)
    }
  }, [open, form])

  const tolerancePct = Number(form.watch('tolerance'))
  const tolerance = Number.isFinite(tolerancePct) && tolerancePct > 0 ? tolerancePct / 100 : DEFAULT_TOLERANCE
  const preview = record ? compareQuantities(record.bookQty, record.measuredQty, tolerance) : null

  const onSubmit = form.handleSubmit(async (v) => {
    if (!record) return
    const pct = v.tolerance.trim() === '' ? null : Number(v.tolerance)
    try {
      const res = await check.mutateAsync({ id: record.id, tolerance: pct && pct > 0 ? pct / 100 : undefined })
      setResult(res)
      if (res.status === 'abnormal') toast.warning(t('quantity.check.hintAbnormal'))
      else toast.success(t('quantity.check.hintNormal'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'quantity-check-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('quantity.check.title')}
      description={t('quantity.check.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={check.isPending}>
            {t('quantity.check.confirm')}
          </Button>
        </>
      }
    >
      {record ? (
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
            <Field label={t('quantity.field.warehouse')}>
              <span className="text-sm text-foreground">{record.warehouse || '-'}</span>
            </Field>
            <Field label={t('quantity.field.bookQty')}>
              <span className="num text-sm text-foreground">{fmtNum(record.bookQty)}</span>
            </Field>
            <Field label={t('quantity.field.measuredQty')}>
              <span className="num text-sm text-foreground">{fmtNum(record.measuredQty)}</span>
            </Field>
          </div>

          <Form {...form}>
            <FormLayout id={formId} onSubmit={onSubmit}>
              <FormGrid cols={1}>
                <FormField
                  control={form.control}
                  name="tolerance"
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('quantity.check.tolerance')}</FormLabel>
                      <FormControl>
                        <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </FormGrid>
            </FormLayout>
          </Form>

          {preview ? (
            <div className="rounded-lg border border-border bg-muted/40 p-4">
              <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
                <span className="text-muted-foreground">{t('quantity.field.deviation')}</span>
                <span className="num text-foreground">{fmtNum(preview.deviation)}</span>
                <span className="text-muted-foreground">{t('quantity.check.rate')}</span>
                <span className="num text-foreground">{preview.rate === null ? '-' : fmtPct(preview.rate)}</span>
                <Badge variant="outline" className={cn(preview.abnormal ? ABNORMAL_CLASS : NORMAL_CLASS)}>
                  {preview.abnormal ? t('quantity.check.abnormal') : t('quantity.check.normal')}
                </Badge>
              </div>
              <p className="mt-1 text-xs text-muted-foreground">
                {preview.abnormal ? t('quantity.check.hintAbnormal') : t('quantity.check.hintNormal')}
              </p>
            </div>
          ) : null}

          {result ? (
            <div className="flex flex-wrap items-center gap-3 rounded-lg border border-border p-4">
              <span className="text-sm font-medium text-foreground">{t('quantity.check.result')}</span>
              <QuantityStatusBadge value={result.status} />
              <span className="num text-sm text-foreground">
                {t('quantity.field.deviation')}: {fmtNum(result.deviation)}
              </span>
            </div>
          ) : null}
        </div>
      ) : null}
    </ResponsiveDialog>
  )
}