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
import { useSaveControl, type Control, type ControlForm } from './api'

export interface ControlFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Control | null
}

interface FormValues {
  name: string
  kind: string
  warehouse: string
  action: string
  status: string
  decision: string
  decidedAt: string
}

const empty: FormValues = {
  name: '',
  kind: '',
  warehouse: '',
  action: '',
  status: '',
  decision: '',
  decidedAt: '',
}

function toValues(r: Control): FormValues {
  return {
    name: r.name,
    kind: r.kind,
    warehouse: r.warehouse,
    action: r.action,
    status: r.status,
    decision: r.decision,
    decidedAt: r.decidedAt ?? '',
  }
}

function toBody(v: FormValues): ControlForm {
  return {
    name: v.name.trim(),
    kind: v.kind.trim(),
    warehouse: v.warehouse.trim(),
    action: v.action.trim(),
    status: v.status.trim(),
    decision: v.decision.trim(),
    decidedAt: v.decidedAt || null,
  }
}

export function ControlFormDialog({ open, onOpenChange, editing }: ControlFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveControl()

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().trim().max(255).min(1, t('control.validation.nameRequired')),
        kind: z.string().trim().max(255),
        warehouse: z.string().trim().max(255),
        action: z.string().trim().max(255),
        status: z.string().trim().max(255),
        decision: z.string().trim().max(255),
        decidedAt: z.string(),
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

  const formId = 'control-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('control.action.edit') : t('control.action.add')}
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
                  <FormLabel>{t('control.field.name')}</FormLabel>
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
                  <FormLabel>{t('control.field.kind')}</FormLabel>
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
                  <FormLabel>{t('control.field.warehouse')}</FormLabel>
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
                  <FormLabel>{t('control.field.action')}</FormLabel>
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
                  <FormLabel>{t('control.field.status')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="decision"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('control.field.decision')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="decidedAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('control.field.decidedAt')}</FormLabel>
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
