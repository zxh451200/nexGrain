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
import { useSaveReport, type Report, type ReportForm } from './api'

export interface ReportFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Report | null
}

interface FormValues {
  title: string
  kind: string
  period: string
  status: string
  generatedAt: string
}

const empty: FormValues = {
  title: '',
  kind: '',
  period: '',
  status: '',
  generatedAt: '',
}

function toValues(r: Report): FormValues {
  return {
    title: r.title,
    kind: r.kind,
    period: r.period,
    status: r.status,
    generatedAt: r.generatedAt ?? '',
  }
}

function toBody(v: FormValues): ReportForm {
  return {
    title: v.title.trim(),
    kind: v.kind.trim(),
    period: v.period.trim(),
    status: v.status.trim(),
    generatedAt: v.generatedAt || null,
  }
}

export function ReportFormDialog({ open, onOpenChange, editing }: ReportFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveReport()

  const schema = useMemo(
    () =>
      z.object({
        title: z.string().trim().max(255).min(1, t('report.validation.titleRequired')),
        kind: z.string().trim().max(255),
        period: z.string().trim().max(255),
        status: z.string().trim().max(255),
        generatedAt: z.string(),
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

  const formId = 'report-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('report.action.edit') : t('report.action.add')}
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
              name="title"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('report.field.title')}</FormLabel>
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
                  <FormLabel>{t('report.field.kind')}</FormLabel>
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
                  <FormLabel>{t('report.field.period')}</FormLabel>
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
                  <FormLabel>{t('report.field.status')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="generatedAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('report.field.generatedAt')}</FormLabel>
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
