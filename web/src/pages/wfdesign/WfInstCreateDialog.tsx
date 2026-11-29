import { useEffect, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormGridFull, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { useSaveWfInst, useWfDefList } from './api'

export interface WfInstCreateDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function WfInstCreateDialog({ open, onOpenChange }: WfInstCreateDialogProps) {
  const { t } = useTranslation()
  const { data } = useWfDefList({ page: 1, pageSize: 100 })
  const save = useSaveWfInst()
  const [defId, setDefId] = useState('')
  const [title, setTitle] = useState('')
  const [bizType, setBizType] = useState('')
  const [businessKey, setBusinessKey] = useState('')
  const [varsText, setVarsText] = useState('{}')

  useEffect(() => {
    if (!open) return
    setDefId('')
    setTitle('')
    setBizType('')
    setBusinessKey('')
    setVarsText('{}')
  }, [open])

  const defs = (data?.list ?? []).filter((d) => d.status === 'published')
  const formId = 'wfdesign-inst-form'

  const onSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!defId) {
      toast.error(t('wfdesign.inst.validation.defRequired'))
      return
    }
    if (!title.trim()) {
      toast.error(t('wfdesign.inst.validation.titleRequired'))
      return
    }
    let vars: Record<string, string> = {}
    try {
      const parsed = JSON.parse(varsText || '{}') as Record<string, string>
      vars = parsed && typeof parsed === 'object' ? parsed : {}
    } catch {
      toast.error(t('wfdesign.inst.validation.varsInvalid'))
      return
    }
    try {
      await save.mutateAsync({
        defId,
        title: title.trim(),
        bizType: bizType.trim(),
        businessKey: businessKey.trim(),
        vars,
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
      title={t('wfdesign.inst.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={save.isPending}>
            {t('common.submit')}
          </Button>
        </>
      }
    >
      <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
        <FormGrid cols={1}>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-def`} className="text-sm font-medium text-foreground">
              {t('wfdesign.inst.create.def')}
            </label>
            <Select value={defId} onValueChange={setDefId}>
              <SelectTrigger id={`${formId}-def`}>
                <SelectValue placeholder={t('wfdesign.inst.create.defPlaceholder')} />
              </SelectTrigger>
              <SelectContent>
                {defs.map((d) => (
                  <SelectItem key={d.id} value={d.id}>
                    {d.name} ({d.key})
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-title`} className="text-sm font-medium text-foreground">
              {t('wfdesign.inst.create.instTitle')}
            </label>
            <Input
              id={`${formId}-title`}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={t('wfdesign.inst.create.instTitle')}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-bizType`} className="text-sm font-medium text-foreground">
              {t('wfdesign.inst.create.bizType')}
            </label>
            <Input id={`${formId}-bizType`} value={bizType} onChange={(e) => setBizType(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-businessKey`} className="text-sm font-medium text-foreground">
              {t('wfdesign.inst.create.businessKey')}
            </label>
            <Input
              id={`${formId}-businessKey`}
              value={businessKey}
              onChange={(e) => setBusinessKey(e.target.value)}
            />
          </div>
          <FormGridFull>
            <label htmlFor={`${formId}-vars`} className="mb-1.5 block text-sm font-medium text-foreground">
              {t('wfdesign.inst.create.vars')}
            </label>
            <Textarea
              id={`${formId}-vars`}
              className="min-h-[120px] font-mono text-xs"
              value={varsText}
              onChange={(e) => setVarsText(e.target.value)}
              spellCheck={false}
            />
          </FormGridFull>
        </FormGrid>
      </FormLayout>
    </ResponsiveDialog>
  )
}
