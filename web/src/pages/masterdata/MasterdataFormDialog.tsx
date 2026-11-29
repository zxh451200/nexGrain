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
import { useSaveMasterdata, type Masterdata, type MasterdataForm } from './api'

const KINDS = ['warehouse', 'grain_type', 'position', 'department', 'other'] as const
const STATUSES = ['draft', 'approved', 'rejected', 'applied'] as const

export interface MasterdataFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Masterdata | null
}

interface FormValues {
  kind: string
  code: string
  name: string
  oldValue: string
  newValue: string
  reason: string
  status: string
  effectiveAt: string
  operator: string
}

const empty: FormValues = {
  kind: '',
  code: '',
  name: '',
  oldValue: '',
  newValue: '',
  reason: '',
  status: 'draft',
  effectiveAt: '',
  operator: '',
}

function toValues(r: Masterdata): FormValues {
  return {
    kind: r.kind,
    code: r.code,
    name: r.name,
    oldValue: r.oldValue,
    newValue: r.newValue,
    reason: r.reason,
    status: r.status || 'draft',
    effectiveAt: r.effectiveAt ?? '',
    operator: r.operator,
  }
}

function toBody(v: FormValues): MasterdataForm {
  return {
    kind: v.kind.trim(),
    code: v.code.trim(),
    name: v.name.trim(),
    oldValue: v.oldValue,
    newValue: v.newValue,
    reason: v.reason,
    status: v.status.trim(),
    effectiveAt: v.effectiveAt || null,
    operator: v.operator.trim(),
  }
}

export function MasterdataFormDialog({ open, onOpenChange, editing }: MasterdataFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveMasterdata()

  const schema = useMemo(
    () =>
      z.object({
        kind: z.string().trim().max(255).min(1, t('masterdata.validation.kindRequired')),
        code: z.string().trim().max(255).min(1, t('masterdata.validation.codeRequired')),
        name: z.string().trim().max(255).min(1, t('masterdata.validation.nameRequired')),
        oldValue: z.string(),
        newValue: z.string(),
        reason: z.string(),
        status: z.string().trim().max(255),
        effectiveAt: z.string(),
        operator: z.string().trim().max(255),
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

  const formId = 'masterdata-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('masterdata.action.edit') : t('masterdata.action.add')}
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
              name="kind"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('masterdata.field.kind')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue placeholder={t('common.pleaseSelect')} />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      {KINDS.map((k) => (
                        <SelectItem key={k} value={k}>
                          {t(`masterdata.kind.${k}`)}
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
              name="code"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('masterdata.field.code')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('masterdata.field.name')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="oldValue"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('masterdata.field.oldValue')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="newValue"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('masterdata.field.newValue')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="reason"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('masterdata.field.reason')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} value={field.value as string} />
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
                  <FormLabel>{t('masterdata.field.status')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue placeholder={t('common.pleaseSelect')} />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      {STATUSES.map((s) => (
                        <SelectItem key={s} value={s}>
                          {t(`masterdata.status.${s}`)}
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
              name="effectiveAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('masterdata.field.effectiveAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="operator"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('masterdata.field.operator')}</FormLabel>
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
