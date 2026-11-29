import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormGridFull, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useFinishPatrol, type Patrol } from './api'

export interface PatrolFinishDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Patrol | null
}

interface FormValues {
  findings: string
}

/** 完成巡仓：填写检查结论并置为已完成（异常项在详情里逐条上报）。 */
export function PatrolFinishDialog({ open, onOpenChange, record }: PatrolFinishDialogProps) {
  const { t } = useTranslation()
  const finish = useFinishPatrol()

  const form = useForm<FormValues>({ defaultValues: { findings: '' } })

  useEffect(() => {
    if (open) form.reset({ findings: record?.findings ?? '' })
  }, [open, record, form])

  const onSubmit = form.handleSubmit(async (v) => {
    if (!record) return
    try {
      await finish.mutateAsync({ id: record.id, data: { findings: v.findings.trim(), items: [] } })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'patrol-finish-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('patrol.finish.title')}
      description={record?.warehouse ? t('patrol.finish.description', { warehouse: record.warehouse }) : t('patrol.finish.descriptionShort')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={finish.isPending}>
            {t('patrol.action.finish')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit}>
          <FormGrid cols={1}>
            <FormGridFull>
              <FormField
                control={form.control}
                name="findings"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('patrol.field.findings')}</FormLabel>
                    <FormControl>
                      <Textarea rows={4} {...field} value={field.value as string} placeholder={t('patrol.placeholder.findings')} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </FormGridFull>
          </FormGrid>
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
