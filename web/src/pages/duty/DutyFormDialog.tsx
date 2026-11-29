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
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveDuty, type Duty, type DutyForm } from './api'

export interface DutyFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Duty | null
}

interface FormValues {
  shift: string
  keeper: string
  handoverAt: string
  note: string
}

const empty: FormValues = {
  shift: '',
  keeper: '',
  handoverAt: '',
  note: '',
}

function toValues(r: Duty): FormValues {
  return {
    shift: r.shift,
    keeper: r.keeper,
    handoverAt: r.handoverAt ?? '',
    note: r.note,
  }
}

function toBody(v: FormValues): DutyForm {
  return {
    shift: v.shift.trim(),
    keeper: v.keeper.trim(),
    handoverAt: v.handoverAt || null,
    note: v.note,
  }
}

export function DutyFormDialog({ open, onOpenChange, editing }: DutyFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveDuty()

  const schema = useMemo(
    () =>
      z.object({
        shift: z.string().trim().max(255).min(1, t('duty.validation.shiftRequired')),
        keeper: z.string().trim().max(255),
        handoverAt: z.string(),
        note: z.string(),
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

  const formId = 'duty-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('duty.action.edit') : t('duty.action.add')}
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
              name="shift"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('duty.field.shift')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="keeper"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('duty.field.keeper')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="handoverAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('duty.field.handoverAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="note"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('duty.field.note')}</FormLabel>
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
