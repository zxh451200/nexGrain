import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormGridFull, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { useSaveWfDef, useStartWfInst, useWfDefList, useWfTemplates } from './api'

export interface WfTemplatePickerProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** 「用模板发起」：套用内置模板 -> 需要时先落一条流程定义 -> 再发起实例。 */
export function WfTemplatePicker({ open, onOpenChange }: WfTemplatePickerProps) {
  const { t } = useTranslation()
  const { data: templates = [] } = useWfTemplates()
  const { data: defData } = useWfDefList({ page: 1, pageSize: 100 })
  const saveDef = useSaveWfDef()
  const startInst = useStartWfInst()
  const [tplKey, setTplKey] = useState('')
  const [title, setTitle] = useState('')
  const [bizType, setBizType] = useState('')
  const [businessKey, setBusinessKey] = useState('')
  const [varsText, setVarsText] = useState('{}')
  const formId = 'workflow-template-form'
  const pending = saveDef.isPending || startInst.isPending

  const selected = useMemo(() => templates.find((tpl) => tpl.key === tplKey) ?? null, [templates, tplKey])

  useEffect(() => {
    if (!open) return
    setTplKey('')
    setTitle('')
    setBizType('')
    setBusinessKey('')
    setVarsText('{}')
  }, [open])

  const onSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!selected) {
      toast.error(t('workflow.template.templateRequired'))
      return
    }
    if (!title.trim()) {
      toast.error(t('workflow.template.titleRequired'))
      return
    }
    let vars: Record<string, string> = {}
    try {
      const parsed = JSON.parse(varsText || '{}') as Record<string, string>
      vars = parsed && typeof parsed === 'object' ? parsed : {}
    } catch {
      toast.error(t('workflow.template.varsInvalid'))
      return
    }
    try {
      let defId = defData?.list.find((def) => def.key === selected.key)?.id
      if (!defId) {
        const created = await saveDef.mutateAsync({
          data: { key: selected.key, name: selected.name, status: 'published', definition: selected.definition },
        })
        defId = created.id
      }
      await startInst.mutateAsync({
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
      title={t('workflow.template.title')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={pending}>
            {t('workflow.template.submit')}
          </Button>
        </>
      }
    >
      <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
        <FormGrid cols={1}>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-tpl`} className="text-sm font-medium text-foreground">
              {t('workflow.template.pick')}
            </label>
            <Select value={tplKey} onValueChange={setTplKey}>
              <SelectTrigger id={`${formId}-tpl`}>
                <SelectValue placeholder={t('workflow.template.pickPlaceholder')} />
              </SelectTrigger>
              <SelectContent>
                {templates.map((tpl) => (
                  <SelectItem key={tpl.key} value={tpl.key}>
                    {tpl.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <p className="text-xs text-muted-foreground">{t('workflow.template.createHint')}</p>
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-title`} className="text-sm font-medium text-foreground">
              {t('workflow.template.instTitle')}
            </label>
            <Input id={`${formId}-title`} value={title} onChange={(e) => setTitle(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-biz`} className="text-sm font-medium text-foreground">
              {t('workflow.template.bizType')}
            </label>
            <Input id={`${formId}-biz`} value={bizType} onChange={(e) => setBizType(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-key`} className="text-sm font-medium text-foreground">
              {t('workflow.template.businessKey')}
            </label>
            <Input id={`${formId}-key`} value={businessKey} onChange={(e) => setBusinessKey(e.target.value)} />
          </div>
          <FormGridFull>
            <label htmlFor={`${formId}-vars`} className="mb-1.5 block text-sm font-medium text-foreground">
              {t('workflow.template.vars')}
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
