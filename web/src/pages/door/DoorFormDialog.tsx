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
import { useSaveDoor, type Door, type DoorForm } from './api'

export interface DoorFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Door | null
}

interface FormValues {
  warehouse: string
  doorNo: string
  eventType: string
  occurredAt: string
  status: string
}

const empty: FormValues = {
  warehouse: '',
  doorNo: '',
  eventType: '',
  occurredAt: '',
  status: '',
}

function toValues(r: Door): FormValues {
  return {
    warehouse: r.warehouse,
    doorNo: r.doorNo,
    eventType: r.eventType,
    occurredAt: r.occurredAt ?? '',
    status: r.status,
  }
}

function toBody(v: FormValues): DoorForm {
  return {
    warehouse: v.warehouse.trim(),
    doorNo: v.doorNo.trim(),
    eventType: v.eventType.trim(),
    occurredAt: v.occurredAt || null,
    status: v.status.trim(),
  }
}

export function DoorFormDialog({ open, onOpenChange, editing }: DoorFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveDoor()

  const schema = useMemo(
    () =>
      z.object({
        warehouse: z.string().trim().max(255).min(1, t('door.validation.warehouseRequired')),
        doorNo: z.string().trim().max(255),
        eventType: z.string().trim().max(255),
        occurredAt: z.string(),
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

  const formId = 'door-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('door.action.edit') : t('door.action.add')}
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
                  <FormLabel>{t('door.field.warehouse')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="doorNo"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('door.field.doorNo')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="eventType"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('door.field.eventType')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="occurredAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('door.field.occurredAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker value={field.value as string} onChange={field.onChange} />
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
                  <FormLabel>{t('door.field.status')}</FormLabel>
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
