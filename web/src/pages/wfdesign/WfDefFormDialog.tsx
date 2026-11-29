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
import { WfGraphPreview } from './WfGraphPreview'

const STATUSES: WfDefStatus[] = ['draft', 'published', 'disabled']


export interface WfDefFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: WfDef | null
}

export function WfDefFormDialog({ open, onOpenChange, editing }: WfDefFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveWfDef()
  const validate = useValidateWfDef()
  const [key, setKey] = useState('')
  const [name, setName] = useState('')
  const [status, setStatus] = useState<WfDefStatus>('draft')
  const [text, setText] = useState('')
  const [errors, setErrors] = useState<string[]>([])

  // 默认流程模板（新建时预填）：节点名走 i18n，避免把中文写死在代码里。
  const defaultTemplate = useMemo<WfDefinition>(
    () => ({
      key: '',
      name: '',
      start: 'start',
      nodes: [
        { key: 'start', name: t('wfdesign.nodeKind.start'), kind: 'start' },
        { key: 'approve', name: t('wfdesign.nodeKind.approval'), kind: 'approval', approvers: [], mode: 'any' },
        { key: 'end', name: t('wfdesign.nodeKind.end'), kind: 'end' },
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
    const definition = editing?.definition ?? defaultTemplate
    setKey(editing?.key ?? '')
    setName(editing?.name ?? '')
    setStatus(editing?.status ?? 'draft')
    setText(JSON.stringify(definition, null, 2))
    setErrors([])
  }, [open, editing, defaultTemplate])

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
      setErrors([t('wfdesign.def.invalidJson')])
      return
    }
    try {
      const result = await validate.mutateAsync(parsed)
      setErrors(result.errors ?? [])
      if (result.valid) toast.success(t('wfdesign.def.validateOk'))
      else toast.error(t('wfdesign.def.validateFail'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onSubmit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!parsed) {
      toast.error(t('wfdesign.def.invalidJson'))
      return
    }
    try {
      if (editing) {
        await save.mutateAsync({ id: editing.id, data: { name: name.trim(), definition: parsed, status } })
      } else {
        await save.mutateAsync({
          data: { key: key.trim(), name: name.trim(), definition: { ...parsed, key: key.trim(), name: name.trim() } },
        })
      }
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.operateFailed'))
    }
  }

  const formId = 'wfdesign-def-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={editing ? t('wfdesign.def.edit') : t('wfdesign.def.add')}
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
        <FormGrid cols={2}>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-key`} className="text-sm font-medium text-foreground">
              {t('wfdesign.def.field.key')}
            </label>
            <Input
              id={`${formId}-key`}
              value={key}
              disabled={!!editing}
              onChange={(e) => setKey(e.target.value)}
              placeholder="leave"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor={`${formId}-name`} className="text-sm font-medium text-foreground">
              {t('wfdesign.def.field.name')}
            </label>
            <Input
              id={`${formId}-name`}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t('wfdesign.def.field.name')}
            />
          </div>
          {editing ? (
            <div className="flex flex-col gap-1.5">
              <label htmlFor={`${formId}-status`} className="text-sm font-medium text-foreground">
                {t('wfdesign.def.field.status')}
              </label>
              <Select value={status} onValueChange={(v) => setStatus(v as WfDefStatus)}>
                <SelectTrigger id={`${formId}-status`}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {STATUSES.map((s) => (
                    <SelectItem key={s} value={s}>
                      {t(`wfdesign.def.status.${s}`)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          ) : null}
          <FormGridFull>
            <label htmlFor={`${formId}-definition`} className="mb-1.5 block text-sm font-medium text-foreground">
              {t('wfdesign.def.field.definition')}
            </label>
            <Textarea
              id={`${formId}-definition`}
              className="min-h-[220px] font-mono text-xs"
              value={text}
              onChange={(e) => setText(e.target.value)}
              spellCheck={false}
            />
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <Button type="button" variant="outline" size="sm" onClick={onValidate} disabled={validate.isPending}>
                <ShieldCheck aria-hidden="true" />
                {t('wfdesign.def.validate')}
              </Button>
              <span className="text-xs text-muted-foreground">
                {parsed ? t('wfdesign.def.jsonOk') : t('wfdesign.def.invalidJson')}
              </span>
            </div>
            {errors.length > 0 ? (
              <ul className="mt-2 flex flex-col gap-1 rounded-md border border-destructive/40 bg-destructive/5 p-2 text-xs text-destructive">
                {errors.map((msg, i) => (
                  <li key={`${msg}-${i}`}>{msg}</li>
                ))}
              </ul>
            ) : null}
          </FormGridFull>
          {parsed ? (
            <FormGridFull>
              <WfGraphPreview definition={parsed} />
            </FormGridFull>
          ) : null}
        </FormGrid>
      </FormLayout>
    </ResponsiveDialog>
  )
}
