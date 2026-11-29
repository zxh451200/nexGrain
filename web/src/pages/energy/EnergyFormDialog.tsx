import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DatePicker } from '@/framework/components/DatePicker'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { ENERGY_DEFAULT_UNIT, useSaveEnergy, type Energy, type EnergyForm, type EnergyKind } from './api'
import { EnergyKindSelect } from './EnergyKindSelect'

export interface EnergyFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Energy | null
}

interface FormValues {
  warehouse: string
  meter: string
  kind: string
  value: string
  unit: string
  periodStart: string
  periodEnd: string
  cost: string
  remark: string
}

const empty: FormValues = {
  warehouse: '',
  meter: '',
  kind: 'electricity',
  value: '',
  unit: ENERGY_DEFAULT_UNIT.electricity,
  periodStart: '',
  periodEnd: '',
  cost: '',
  remark: '',
}

function toValues(r: Energy): FormValues {
  return {
    warehouse: r.warehouse,
    meter: r.meter,
    kind: r.kind,
    value: String(r.value),
    unit: r.unit,
    periodStart: r.periodStart ?? '',
    periodEnd: r.periodEnd ?? '',
    cost: r.cost === null || r.cost === undefined ? '' : String(r.cost),
    remark: r.remark,
  }
}

function toBody(v: FormValues): EnergyForm {
  return {
    warehouse: v.warehouse.trim(),
    meter: v.meter.trim(),
    kind: v.kind,
    value: Number(v.value || '0'),
    unit: v.unit.trim(),
    periodStart: v.periodStart || null,
    periodEnd: v.periodEnd || null,
    cost: v.cost === '' ? null : Number(v.cost),
    remark: v.remark,
  }
}

export function EnergyFormDialog({ open, onOpenChange, editing }: EnergyFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveEnergy()

  const schema = useMemo(
    () =>
      z
        .object({
          warehouse: z.string().trim().min(1, t('energy.validation.warehouseRequired')).max(255),
          meter: z.string().trim().max(128),
          kind: z.string().min(1, t('energy.validation.kindRequired')),
          value: z.string().regex(/^\d*\.?\d*$/, t('energy.validation.valueInvalid')),
          unit: z.string().trim().max(32),
          periodStart: z.string(),
          periodEnd: z.string(),
          cost: z.string().regex(/^\d*\.?\d*$/, t('energy.validation.costInvalid')),
          remark: z.string().max(500),
        })
        .refine((v) => !v.periodStart || !v.periodEnd || v.periodStart <= v.periodEnd, {
          message: t('energy.validation.periodInvalid'),
          path: ['periodEnd'],
        }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) form.reset(editing ? toValues(editing) : empty)
  }, [open, editing, form])

  // 切换能耗类型时，若单位还是上一个类型的默认值（或为空），自动换成新类型的默认单位。
  const onKindChange = (kind: string) => {
    const prevDefault = ENERGY_DEFAULT_UNIT[form.getValues('kind') as EnergyKind]
    const unit = form.getValues('unit')
    form.setValue('kind', kind)
    if (!unit || unit === prevDefault) form.setValue('unit', ENERGY_DEFAULT_UNIT[kind as EnergyKind] ?? '')
  }

  const onSubmit = form.handleSubmit(async (v) => {
    try {
      await save.mutateAsync({ id: editing?.id, data: toBody(v) })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'energy-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('energy.action.edit') : t('energy.action.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={save.isPending}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
          <FormGrid cols={2}>
            <FormField
              control={form.control}
              name="warehouse"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('energy.field.warehouse')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="meter"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('energy.field.meter')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="kind"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('energy.field.kind')}</FormLabel>
                  <FormControl>
                    <EnergyKindSelect value={field.value as string} onChange={onKindChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="value"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('energy.field.value')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" min="0" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="unit"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('energy.field.unit')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormDescription>{t('energy.unitHint', { unit: ENERGY_DEFAULT_UNIT[form.watch('kind') as EnergyKind] ?? '' })}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="cost"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('energy.field.cost')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" min="0" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="periodStart"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('energy.field.periodStart')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="periodEnd"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('energy.field.periodEnd')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <div className="md:col-span-full">
              <FormField
                control={form.control}
                name="remark"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('energy.field.remark')}</FormLabel>
                    <FormControl>
                      <Textarea rows={3} {...field} value={field.value as string} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </div>
          </FormGrid>
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
