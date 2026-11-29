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
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveEmergency, type Emergency, type EmergencyForm } from './api'

export interface EmergencyFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Emergency | null
}

/** 演练 / 培训类型：与后端 emergency.type 编码一致。 */
const TYPES = ['drill', 'training'] as const

interface FormValues {
  type: string
  title: string
  planAt: string
  actualAt: string
  host: string
  participants: string
  location: string
  result: string
  note: string
}

const empty: FormValues = {
  type: 'drill',
  title: '',
  planAt: '',
  actualAt: '',
  host: '',
  participants: '',
  location: '',
  result: '',
  note: '',
}

function toValues(r: Emergency): FormValues {
  return {
    type: r.type,
    title: r.title,
    planAt: r.planAt ?? '',
    actualAt: r.actualAt ?? '',
    host: r.host,
    participants: String(r.participants),
    location: r.location,
    result: r.result,
    note: r.note,
  }
}

function toBody(v: FormValues): EmergencyForm {
  return {
    type: v.type.trim(),
    title: v.title.trim(),
    planAt: v.planAt || null,
    actualAt: v.actualAt || null,
    host: v.host.trim(),
    participants: Number(v.participants) || 0,
    location: v.location.trim(),
    result: v.result,
    note: v.note,
  }
}

export function EmergencyFormDialog({ open, onOpenChange, editing }: EmergencyFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveEmergency()

  const schema = useMemo(
    () =>
      z.object({
        type: z.string().trim().min(1, t('emergency.validation.typeRequired')),
        title: z.string().trim().max(255).min(1, t('emergency.validation.titleRequired')),
        planAt: z.string(),
        actualAt: z.string(),
        host: z.string().trim().max(255),
        participants: z.string().regex(/^\d*$/),
        location: z.string().trim().max(255),
        result: z.string(),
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

  const formId = 'emergency-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('emergency.action.edit') : t('emergency.action.add')}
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
              name="type"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('emergency.field.type')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue placeholder={t('emergency.field.type')} />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      {TYPES.map((s) => (
                        <SelectItem key={s} value={s}>
                          {t(`emergency.type.${s}`)}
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
              name="title"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('emergency.field.title')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="planAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('emergency.field.planAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="actualAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('emergency.field.actualAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="host"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('emergency.field.host')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="participants"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('emergency.field.participants')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="numeric" min={0} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="location"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('emergency.field.location')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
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
                  <FormLabel>{t('emergency.field.result')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} value={field.value as string} />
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
                  <FormLabel>{t('emergency.field.note')}</FormLabel>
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
