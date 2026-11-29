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
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveStock, type Stock, type StockForm } from './api'

export interface StockFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Stock | null
}

interface FormValues {
  warehouse: string
  grainType: string
  quantity: string
  unit: string
  batchNo: string
  inDate: string
}

const empty: FormValues = {
  warehouse: '',
  grainType: '',
  quantity: '',
  unit: '',
  batchNo: '',
  inDate: '',
}

function toValues(r: Stock): FormValues {
  return {
    warehouse: r.warehouse,
    grainType: r.grainType,
    quantity: String(r.quantity),
    unit: r.unit,
    batchNo: r.batchNo,
    inDate: r.inDate ?? '',
  }
}

function toBody(v: FormValues): StockForm {
  return {
    warehouse: v.warehouse.trim(),
    grainType: v.grainType.trim(),
    quantity: Number(v.quantity) || 0,
    unit: v.unit.trim(),
    batchNo: v.batchNo.trim(),
    inDate: v.inDate || null,
  }
}

export function StockFormDialog({ open, onOpenChange, editing }: StockFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveStock()

  const schema = useMemo(
    () =>
      z.object({
        warehouse: z.string().trim().max(255).min(1, t('stock.validation.warehouseRequired')),
        grainType: z.string().trim().max(255),
        quantity: z.string().regex(/^-?\d*\.?\d*$/),
        unit: z.string().trim().max(255),
        batchNo: z.string().trim().max(255),
        inDate: z.string(),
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

  const formId = 'stock-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('stock.action.edit') : t('stock.action.add')}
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
              name="warehouse"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stock.field.warehouse')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="grainType"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stock.field.grainType')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="quantity"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stock.field.quantity')}</FormLabel>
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
                  <FormLabel>{t('stock.field.unit')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="batchNo"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stock.field.batchNo')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="inDate"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stock.field.inDate')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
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
