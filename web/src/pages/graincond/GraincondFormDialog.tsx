import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DateTimePicker } from '@/framework/components/DateTimePicker'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveGraincond, type Graincond, type GraincondForm } from './api'

export interface GraincondFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Graincond | null
}

interface FormValues {
  name: string
  warehouse: string
  metric: string
  value: string
  unit: string
  collectedAt: string
}

const empty: FormValues = {
  name: '',
  warehouse: '',
  metric: '',
  value: '',
  unit: '',
  collectedAt: '',
}

function toValues(r: Graincond): FormValues {
  return {
    name: r.name,
    warehouse: r.warehouse,
    metric: r.metric,
    value: String(r.value),
    unit: r.unit,
    collectedAt: r.collectedAt ?? '',
  }
}

function toBody(v: FormValues): GraincondForm {
  return {
    name: v.name.trim(),
    warehouse: v.warehouse.trim(),
    metric: v.metric.trim(),
    value: Number(v.value) || 0,
    unit: v.unit.trim(),
    collectedAt: v.collectedAt || null,
  }
}

export function GraincondFormDialog({ open, onOpenChange, editing }: GraincondFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveGraincond()

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().trim().max(255).min(1, t('graincond.validation.nameRequired')),
        warehouse: z.string().trim().max(255),
        metric: z.string().trim().max(255),
        value: z.string().regex(/^-?\d*\.?\d*$/),
        unit: z.string().trim().max(255),
        collectedAt: z.string(),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) form.reset(editing ? toValues(editing) : empty)
  }, [open, editing, form])

  const onSubmit = form.handleSubmit(async (v) => {
    try {
      await save.mutateAsync({ id: editing?.id, data: toBody(v) })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'graincond-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('graincond.action.edit') : t('graincond.action.add')}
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
          <FormGrid cols={1}>
            <FormField
              control={form.control}
              name="name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('graincond.field.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="warehouse"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('graincond.field.warehouse')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="metric"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('graincond.field.metric')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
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
                  <FormLabel>{t('graincond.field.value')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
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
                  <FormLabel>{t('graincond.field.unit')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="collectedAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('graincond.field.collectedAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
