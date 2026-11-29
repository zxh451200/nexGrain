import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveAlarm, type Alarm, type AlarmForm } from './api'

export interface AlarmFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Alarm | null
}

interface FormValues {
  ruleName: string
  level: string
  metric: string
  threshold: string
  status: string
}

// 新增规则默认从「未处置」开始，与后端处置闭环状态机一致（提交后由「接单 / 处置完成」逐级推进）
const empty: FormValues = {
  ruleName: '',
  level: '',
  metric: '',
  threshold: '',
  status: 'open',
}

function toValues(r: Alarm): FormValues {
  return {
    ruleName: r.ruleName,
    level: r.level,
    metric: r.metric,
    threshold: String(r.threshold),
    status: r.status,
  }
}

function toBody(v: FormValues): AlarmForm {
  return {
    ruleName: v.ruleName.trim(),
    level: v.level.trim(),
    metric: v.metric.trim(),
    threshold: Number(v.threshold) || 0,
    status: v.status.trim(),
  }
}

export function AlarmFormDialog({ open, onOpenChange, editing }: AlarmFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveAlarm()

  const schema = useMemo(
    () =>
      z.object({
        ruleName: z.string().trim().max(255).min(1, t('alarm.validation.ruleNameRequired')),
        level: z.string().trim().max(255),
        metric: z.string().trim().max(255),
        threshold: z.string().regex(/^-?\d*\.?\d*$/),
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

  const formId = 'alarm-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('alarm.action.edit') : t('alarm.action.add')}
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
              name="ruleName"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.field.ruleName')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="level"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.field.level')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="metric"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.field.metric')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="threshold"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('alarm.field.threshold')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>
          {editing ? <p className="text-xs text-muted-foreground">{t('alarm.status.hint')}</p> : null}
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
