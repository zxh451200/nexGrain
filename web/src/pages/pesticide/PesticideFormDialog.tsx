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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSavePesticide, type Pesticide, type PesticideForm } from './api'

export interface PesticideFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Pesticide | null
}

interface FormValues {
  name: string
  batchNo: string
  quantity: string
  unit: string
  action: string
  occurredAt: string
}

const empty: FormValues = {
  name: '',
  batchNo: '',
  quantity: '',
  unit: '',
	action: 'in_stock',
  occurredAt: '',
}

function toValues(r: Pesticide): FormValues {
  return {
    name: r.name,
    batchNo: r.batchNo,
    quantity: String(r.quantity),
    unit: r.unit,
    action: r.action,
    occurredAt: r.occurredAt ?? '',
  }
}

function toBody(v: FormValues): PesticideForm {
  return {
    name: v.name.trim(),
    batchNo: v.batchNo.trim(),
    quantity: Number(v.quantity) || 0,
    unit: v.unit.trim(),
    action: v.action.trim(),
    occurredAt: v.occurredAt || null,
  }
}

export function PesticideFormDialog({ open, onOpenChange, editing }: PesticideFormDialogProps) {
  const { t } = useTranslation()
  const save = useSavePesticide()

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().trim().max(255).min(1, t('pesticide.validation.nameRequired')),
        batchNo: z.string().trim().max(255),
        quantity: z.string().regex(/^-?\d*\.?\d*$/),
        unit: z.string().trim().max(255),
        action: z.string().trim().max(255),
        occurredAt: z.string(),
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

  const formId = 'pesticide-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('pesticide.action.edit') : t('pesticide.action.add')}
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
                  <FormLabel>{t('pesticide.field.name')}</FormLabel>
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
                  <FormLabel>{t('pesticide.field.batchNo')}</FormLabel>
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
                  <FormLabel>{t('pesticide.field.quantity')}</FormLabel>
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
                  <FormLabel>{t('pesticide.field.unit')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="action"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('pesticide.field.action')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      {(['in_stock', 'issued', 'scrapped'] as const).map((s) => (
                        <SelectItem key={s} value={s}>
                          {t(`pesticide.state.${s}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="occurredAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('pesticide.field.occurredAt')}</FormLabel>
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
