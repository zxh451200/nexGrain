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
import { useSavePatrol, type Patrol, type PatrolForm } from './api'

export interface PatrolFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Patrol | null
}

interface FormValues {
  warehouse: string
  route: string
  assignee: string
  scheduledAt: string
}

const empty: FormValues = {
  warehouse: '',
  route: '',
  assignee: '',
  scheduledAt: '',
}

function toValues(r: Patrol): FormValues {
  return {
    warehouse: r.warehouse,
    route: r.route,
    assignee: r.assignee,
    scheduledAt: r.scheduledAt ?? '',
  }
}

function toBody(v: FormValues): PatrolForm {
  return {
    warehouse: v.warehouse.trim(),
    route: v.route.trim(),
    assignee: v.assignee.trim(),
    scheduledAt: v.scheduledAt || null,
  }
}

/** 新增 / 编辑巡仓任务：只改任务本身字段，状态流转与结论在详情里操作。 */
export function PatrolFormDialog({ open, onOpenChange, editing }: PatrolFormDialogProps) {
  const { t } = useTranslation()
  const save = useSavePatrol()

  const schema = useMemo(
    () =>
      z.object({
        warehouse: z.string().trim().max(255).min(1, t('patrol.validation.warehouseRequired')),
        route: z.string().trim().max(255),
        assignee: z.string().trim().max(128),
        scheduledAt: z.string(),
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

  const formId = 'patrol-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('patrol.action.edit') : t('patrol.action.add')}
      description={t('patrol.form.description')}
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
                  <FormLabel>{t('patrol.field.warehouse')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} placeholder={t('patrol.placeholder.warehouse')} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="route"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('patrol.field.route')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} placeholder={t('patrol.placeholder.route')} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="assignee"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('patrol.field.assignee')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} placeholder={t('patrol.placeholder.assignee')} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="scheduledAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('patrol.field.scheduledAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker
                      value={field.value as string}
                      onChange={field.onChange}
                      placeholder={t('patrol.placeholder.scheduledAt')}
                    />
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
