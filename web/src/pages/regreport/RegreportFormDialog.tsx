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
import { useSaveRegreport, type Regreport, type RegreportForm } from './api'

export interface RegreportFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Regreport | null
}

interface FormValues {
  reportType: string
  period: string
  status: string
  sentAt: string
}

const empty: FormValues = {
  reportType: '',
  period: '',
  status: '',
  sentAt: '',
}

function toValues(r: Regreport): FormValues {
  return {
    reportType: r.reportType,
    period: r.period,
    status: r.status,
    sentAt: r.sentAt ?? '',
  }
}

function toBody(v: FormValues): RegreportForm {
  return {
    reportType: v.reportType.trim(),
    period: v.period.trim(),
    status: v.status.trim(),
    sentAt: v.sentAt || null,
  }
}

export function RegreportFormDialog({ open, onOpenChange, editing }: RegreportFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveRegreport()

  const schema = useMemo(
    () =>
      z.object({
        reportType: z.string().trim().max(255).min(1, t('regreport.validation.reportTypeRequired')),
        period: z.string().trim().max(255),
        status: z.string().trim().max(255),
        sentAt: z.string(),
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

  const formId = 'regreport-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('regreport.action.edit') : t('regreport.action.add')}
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
              name="reportType"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('regreport.field.reportType')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="period"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('regreport.field.period')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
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
                  <FormLabel>{t('regreport.field.status')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="sentAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('regreport.field.sentAt')}</FormLabel>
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
