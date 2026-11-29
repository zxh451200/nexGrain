import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { useSaveWorkflow, type Workflow } from './api'

export interface DocDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Workflow | null
}

const STATUSES = ['draft', 'pending', 'approved', 'rejected']

export function DocDialog({ open, onOpenChange, editing }: DocDialogProps) {
  const { t } = useTranslation()
  const save = useSaveWorkflow()
  const [title, setTitle] = useState('')
  const [bizType, setBizType] = useState('')
  const [submitter, setSubmitter] = useState('')
  const [status, setStatus] = useState('draft')
  const formId = 'workflow-doc-form'

  useEffect(() => {
    if (!open) return
    setTitle(editing?.title ?? '')
    setBizType(editing?.bizType ?? '')
    setSubmitter(editing?.submitter ?? '')
    setStatus(editing?.status ?? 'draft')
  }, [open, editing])

  const onSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!title.trim()) {
      toast.error(t('workflow.validation.titleRequired'))
      return
    }
    try {
      await save.mutateAsync({
        id: editing?.id,
        data: { title: title.trim(), bizType: bizType.trim(), submitter: submitter.trim(), status },
      })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.operateFailed'))
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('workflow.doc.edit') : t('workflow.doc.add')}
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
      <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
        <FormGrid cols={1}>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-title`} className="text-sm font-medium text-foreground">
              {t('workflow.doc.field.title')}
            </label>
            <Input id={`${formId}-title`} value={title} onChange={(e) => setTitle(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-biz`} className="text-sm font-medium text-foreground">
              {t('workflow.doc.field.bizType')}
            </label>
            <Input id={`${formId}-biz`} value={bizType} onChange={(e) => setBizType(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-submitter`} className="text-sm font-medium text-foreground">
              {t('workflow.doc.field.submitter')}
            </label>
            <Input id={`${formId}-submitter`} value={submitter} onChange={(e) => setSubmitter(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-status`} className="text-sm font-medium text-foreground">
              {t('workflow.doc.field.status')}
            </label>
            <Select value={status} onValueChange={setStatus}>
              <SelectTrigger id={`${formId}-status`}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {STATUSES.map((value) => (
                  <SelectItem key={value} value={value}>
                    {t(`workflow.doc.statusMap.${value}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </FormGrid>
      </FormLayout>
    </ResponsiveDialog>
  )
}
