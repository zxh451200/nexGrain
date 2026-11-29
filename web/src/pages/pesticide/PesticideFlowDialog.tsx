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
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { usePesticideFlow, type Pesticide } from './api'

export interface PesticideFlowDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Pesticide | null
}

const ACTIONS = ['issue', 'return', 'scrap'] as const

interface FormValues {
  action: string
  reviewer: string
  approved: 'yes' | 'no'
}

const YES = 'yes'
const NO = 'no'

export function PesticideFlowDialog({ open, onOpenChange, record }: PesticideFlowDialogProps) {
  const { t } = useTranslation()
  const flow = usePesticideFlow()

  const schema = useMemo(
    () =>
      z.object({
        action: z.enum(ACTIONS),
        reviewer: z.string().trim().max(255),
        approved: z.enum([YES, NO]),
      }),
    [],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: { action: 'issue', reviewer: '', approved: NO } })

  useEffect(() => {
    if (open) form.reset({ action: 'issue', reviewer: '', approved: NO })
  }, [open, form])

  const onSubmit = form.handleSubmit(async (v) => {
    if (!record) return
    try {
      await flow.mutateAsync({ id: record.id, action: v.action, reviewer: v.reviewer.trim(), approved: v.approved === YES })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'pesticide-flow-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('pesticide.flow.title')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={flow.isPending}>
            {t('common.submit')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit}>
          <FormGrid cols={1}>
            <FormField
              control={form.control}
              name="action"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('pesticide.flow.action')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      {ACTIONS.map((a) => (
                        <SelectItem key={a} value={a}>
                          {t(`pesticide.flow.${a}`)}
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
              name="reviewer"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('pesticide.flow.reviewer')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} placeholder={t('pesticide.flow.reviewerPlaceholder')} />
                  </FormControl>
                  <FormDescription>{t('pesticide.flow.reviewHint')}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="approved"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('pesticide.flow.approved')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      <SelectItem value={YES}>{t('pesticide.flow.yes')}</SelectItem>
                      <SelectItem value={NO}>{t('pesticide.flow.no')}</SelectItem>
                    </SelectContent>
                  </Select>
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