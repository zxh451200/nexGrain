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
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveQuality, type Quality, type QualityForm } from './api'

export interface QualityFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Quality | null
}

interface FormValues {
  sampleNo: string
  grainType: string
  moisture: string
  grade: string
  result: string
  sampledAt: string
}

const empty: FormValues = {
  sampleNo: '',
  grainType: '',
  moisture: '',
  grade: '',
  result: '',
  sampledAt: '',
}

function toValues(r: Quality): FormValues {
  return {
    sampleNo: r.sampleNo,
    grainType: r.grainType,
    moisture: String(r.moisture),
    grade: r.grade,
    result: r.result,
    sampledAt: r.sampledAt ?? '',
  }
}

function toBody(v: FormValues): QualityForm {
  return {
    sampleNo: v.sampleNo.trim(),
    grainType: v.grainType.trim(),
    moisture: Number(v.moisture) || 0,
    grade: v.grade.trim(),
    result: v.result.trim(),
    sampledAt: v.sampledAt || null,
  }
}

export function QualityFormDialog({ open, onOpenChange, editing }: QualityFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveQuality()

  const schema = useMemo(
    () =>
      z.object({
        sampleNo: z.string().trim().max(255).min(1, t('quality.validation.sampleNoRequired')),
        grainType: z.string().trim().max(255),
        moisture: z.string().regex(/^-?\d*\.?\d*$/),
        grade: z.string().trim().max(255),
        result: z.string().trim().max(255),
        sampledAt: z.string(),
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

  const formId = 'quality-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('quality.action.edit') : t('quality.action.add')}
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
              name="sampleNo"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quality.field.sampleNo')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="grainType"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quality.field.grainType')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="moisture"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quality.field.moisture')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="grade"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quality.field.grade')}</FormLabel>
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
                  <FormLabel>{t('quality.field.result')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="sampledAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('quality.field.sampledAt')}</FormLabel>
                  <FormControl>
                    <DatePicker value={field.value as string} onChange={field.onChange} />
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
