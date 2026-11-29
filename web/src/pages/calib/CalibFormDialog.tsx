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
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveCalib, type Calib, type CalibForm } from './api'

export interface CalibFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Calib | null
}

interface FormValues {
  name: string
  kind: string
  deviceCode: string
  checkDate: string
  nextDue: string
  result: string
  remark: string
}

const empty: FormValues = {
  name: '',
  kind: '',
  deviceCode: '',
  checkDate: '',
  nextDue: '',
  result: '',
  remark: '',
}

function toValues(r: Calib): FormValues {
  return {
    name: r.name,
    kind: r.kind,
    deviceCode: r.deviceCode,
    checkDate: r.checkDate ?? '',
    nextDue: r.nextDue ?? '',
    result: r.result,
    remark: r.remark,
  }
}

function toBody(v: FormValues): CalibForm {
  return {
    name: v.name.trim(),
    kind: v.kind.trim(),
    deviceCode: v.deviceCode.trim(),
    checkDate: v.checkDate || null,
    nextDue: v.nextDue || null,
    result: v.result.trim(),
    remark: v.remark,
  }
}

export function CalibFormDialog({ open, onOpenChange, editing }: CalibFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveCalib()

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().trim().max(255).min(1, t('calib.validation.nameRequired')),
        kind: z.string().trim().max(255),
        deviceCode: z.string().trim().max(255),
        checkDate: z.string(),
        nextDue: z.string(),
        result: z.string().trim().max(255),
        remark: z.string(),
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

  const formId = 'calib-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('calib.action.edit') : t('calib.action.add')}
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
                  <FormLabel>{t('calib.field.name')}</FormLabel>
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
                  <FormLabel>{t('calib.field.kind')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="deviceCode"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('calib.field.deviceCode')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="checkDate"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('calib.field.checkDate')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="nextDue"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('calib.field.nextDue')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="result"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('calib.field.result')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="remark"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('calib.field.remark')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} value={field.value as string} />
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
