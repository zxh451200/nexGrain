import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveQuantity, type Quantity, type QuantityForm } from './api'

export interface QuantityFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Quantity | null
}

interface FormValues {
  warehouse: string
  bookQty: string
  measuredQty: string
  deviation: string
  status: string
}

const empty: FormValues = {
  warehouse: '',
  bookQty: '',
  measuredQty: '',
  deviation: '',
  status: '',
}

function toValues(r: Quantity): FormValues {
  return {
    warehouse: r.warehouse,
    bookQty: String(r.bookQty),
    measuredQty: String(r.measuredQty),
    deviation: String(r.deviation),
    status: r.status,
  }
}

function toBody(v: FormValues): QuantityForm {
  return {
    warehouse: v.warehouse.trim(),
    bookQty: Number(v.bookQty) || 0,
    measuredQty: Number(v.measuredQty) || 0,
    deviation: Number(v.deviation) || 0,
    status: v.status.trim(),
  }
}

export function QuantityFormDialog({ open, onOpenChange, editing }: QuantityFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveQuantity()

  const schema = useMemo(
    () =>
      z.object({
        warehouse: z.string().trim().max(255).min(1, t('quantity.validation.warehouseRequired')),
        bookQty: z.string().regex(/^-?\d*\.?\d*$/),
        measuredQty: z.string().regex(/^-?\d*\.?\d*$/),
        deviation: z.string().regex(/^-?\d*\.?\d*$/),
        status: z.string().trim().max(255),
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

  const formId = 'quantity-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('quantity.action.edit') : t('quantity.action.add')}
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
                  <FormLabel>{t('quantity.field.warehouse')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="bookQty"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quantity.field.bookQty')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="measuredQty"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quantity.field.measuredQty')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="deviation"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quantity.field.deviation')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="status"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quantity.field.status')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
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
