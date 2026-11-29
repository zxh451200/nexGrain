import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ShieldCheck } from 'lucide-react'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormGridFull, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { useSaveWfDef, useValidateWfDef, type WfDef, type WfDefStatus, type WfDefinition } from './api'
import { defStatuses } from './display'

export interface WfDefDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: WfDef | null
}

export function WfDefDialog({ open, onOpenChange, editing }: WfDefDialogProps) {
  const { t } = useTranslation()
  const save = useSaveWfDef()
  const validate = useValidateWfDef()
  const [key, setKey] = useState('')
  const [name, setName] = useState('')
  const [status, setStatus] = useState<WfDefStatus>('draft')
  const [text, setText] = useState('')
  const [errors, setErrors] = useState<string[]>([])
  const formId = 'workflow-def-form'

  // 新建时的默认骨架：节点名走 i18n，避免把中文写死在代码里。
  const defaultDefinition = useMemo<WfDefinition>(
    () => ({
      key: '',
      name: '',
      start: 'start',
      nodes: [
        { key: 'start', name: t('workflow.def.kind.start'), kind: 'start' },
        { key: 'approve', name: t('workflow.def.kind.approval'), kind: 'approval', approvers: [], mode: 'any' },
        { key: 'end', name: t('workflow.def.kind.end'), kind: 'end' },
      ],
      edges: [
        { from: 'start', to: 'approve' },
        { from: 'approve', to: 'end' },
      ],
    }),
    [t],
  )

  useEffect(() => {
    if (!open) return
    const definition = editing?.definition ?? defaultDefinition
    setKey(editing?.key ?? '')
    setName(editing?.name ?? '')
    setStatus(editing?.status ?? 'draft')
    setText(JSON.stringify(definition, null, 2))
    setErrors([])
  }, [open, editing, defaultDefinition])

  const parsed = useMemo<WfDefinition | null>(() => {
    try {
      const value = JSON.parse(text) as WfDefinition
      return value && typeof value === 'object' ? value : null
    } catch {
      return null
    }
  }, [text])

  const onValidate = async () => {
    if (!parsed) {
      setErrors([t('workflow.def.invalidJson')])
      return
    }
    try {
      const result = await validate.mutateAsync(parsed)
      setErrors(result.errors ?? [])
      if (result.valid) toast.success(t('workflow.def.validateOk'))
      else toast.error(t('workflow.def.validateFail'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.operateFailed'))
    }
  }

  const onSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!parsed) {
      toast.error(t('workflow.def.invalidJson'))
      return
    }
    if (!name.trim()) {
      toast.error(t('workflow.validation.titleRequired'))
      return
    }
    try {
      if (editing) {
        await save.mutateAsync({ id: editing.id, data: { key: key.trim(), name: name.trim(), status, definition: parsed } })
      } else {
        await save.mutateAsync({
          data: { key: key.trim(), name: name.trim(), status, definition: { ...parsed, key: key.trim() || parsed.key, name: name.trim() } },
        })
      }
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
      size="xl"
      title={editing ? t('workflow.def.edit') : t('workflow.def.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={onValidate} disabled={validate.isPending}>
            <ShieldCheck aria-hidden="true" />
            {t('workflow.def.validate')}
          </Button>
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
        <FormGrid cols={2}>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-key`} className="text-sm font-medium text-foreground">
              {t('workflow.def.key')}
            </label>
            <Input id={`${formId}-key`} value={key} disabled={!!editing} onChange={(e) => setKey(e.target.value)} placeholder="fumigation_job" />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-name`} className="text-sm font-medium text-foreground">
              {t('workflow.def.name')}
            </label>
            <Input id={`${formId}-name`} value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-status`} className="text-sm font-medium text-foreground">
              {t('workflow.def.status')}
            </label>
            <Select value={status} onValueChange={(value) => setStatus(value as WfDefStatus)}>
              <SelectTrigger id={`${formId}-status`}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {defStatuses.map((value) => (
                  <SelectItem key={value} value={value}>
                    {t(`workflow.def.statusMap.${value}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </FormGrid>
        <FormGridFull>
          <label htmlFor={`${formId}-def`} className="mb-1.5 block text-sm font-medium text-foreground">
            {t('workflow.def.definition')}
          </label>
          <Textarea
            id={`${formId}-def`}
            className="min-h-[240px] font-mono text-xs"
            value={text}
            onChange={(e) => setText(e.target.value)}
            spellCheck={false}
          />
        </FormGridFull>
        {errors.length > 0 ? (
          <ul className="flex flex-col gap-1 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
            {errors.map((error) => (
              <li key={error}>{error}</li>
            ))}
          </ul>
        ) : null}
      </FormLayout>
    </ResponsiveDialog>
  )
}
