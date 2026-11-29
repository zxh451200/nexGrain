import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout, FormSection } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { useCodePreview, useCodeSpec, type CodeMode, type CodeQuery } from './api'

export interface BaseCodeDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

interface CodeForm {
  enterprise: string
  area: string
  house: string
  room: string
  location: string
}

const emptyForm: CodeForm = { enterprise: '', area: '', house: '', room: '', location: '' }

/** 单个顺序码输入项：label 在上、触控区域 >=44px、手机单列。 */
function CodeField(props: {
  id: string
  label: string
  value: string
  onChange: (v: string) => void
  placeholder?: string
  numeric?: boolean
  mono?: boolean
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={props.id}>{props.label}</Label>
      <Input
        id={props.id}
        value={props.value}
        onChange={(e) => props.onChange(e.target.value)}
        placeholder={props.placeholder}
        autoComplete="off"
        inputMode={props.numeric ? 'numeric' : 'text'}
        className={props.mono ? 'font-mono' : undefined}
      />
    </div>
  )
}

/** 一级编码结果：等宽展示，长串可换行。 */
function CodeRow({ label, value, lengthLabel }: { label: string; value: string; lengthLabel: string }) {
  return (
    <div className="flex flex-col gap-1 rounded-md border border-border bg-muted/40 p-3">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-xs text-muted-foreground">{label}</span>
        <span className="text-xs text-muted-foreground">{lengthLabel}</span>
      </div>
      <code className="break-all font-mono text-sm text-foreground">{value}</code>
    </div>
  )
}

/**
 * 「编码生成」只读工具：输入 企业代码 + 各段顺序号，按 LS/T 1714-2018（或 2020 上报接口）
 * 口径干跑生成 库区/仓房/廒间/货位 四级标识，并展示口径说明。不落库、不写审计。
 */
export function BaseCodeDialog({ open, onOpenChange }: BaseCodeDialogProps) {
  const { t } = useTranslation()
  const [mode, setMode] = useState<CodeMode>('ls-t-1714')
  const [form, setForm] = useState<CodeForm>(emptyForm)
  const spec = useCodeSpec()

  const query: CodeQuery | null = useMemo(() => {
    const { enterprise, area, house, room, location } = form
    if (!enterprise.trim() || !area.trim() || !house.trim() || !room.trim() || !location.trim()) return null
    return {
      enterprise: enterprise.trim(),
      area: area.trim(),
      house: house.trim(),
      room: room.trim(),
      location: location.trim(),
      mode,
    }
  }, [form, mode])

  const { data, error, isFetching } = useCodePreview(query)

  const setField = (key: keyof CodeForm, value: string) => setForm((f) => ({ ...f, [key]: value }))

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('base.code.title')}
      description={t('base.code.description')}
      size="lg"
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      <div className="flex flex-col gap-5">
        <FormSection title={t('base.code.modeTitle')} description={t('base.code.modeHint')}>
          <div className="flex flex-wrap gap-2">
            {(['ls-t-1714', 'interface-2020'] as CodeMode[]).map((m) => (
              <Button key={m} type="button" size="sm" variant={mode === m ? 'default' : 'outline'} onClick={() => setMode(m)}>
                {t(`base.code.mode.${m}`)}
              </Button>
            ))}
          </div>
        </FormSection>

        <FormSection title={t('base.code.inputTitle')}>
          <FormLayout>
            <FormGrid cols={1}>
              <CodeField
                id="base-code-enterprise"
                label={t('base.code.field.enterprise')}
                value={form.enterprise}
                onChange={(v) => setField('enterprise', v)}
                placeholder={t('base.code.ph.enterprise')}
                mono
              />
              <CodeField
                id="base-code-area"
                label={t('base.code.field.area')}
                value={form.area}
                onChange={(v) => setField('area', v)}
                placeholder="001"
                numeric
              />
              <CodeField
                id="base-code-house"
                label={t('base.code.field.house')}
                value={form.house}
                onChange={(v) => setField('house', v)}
                placeholder="001"
                numeric
              />
              <CodeField
                id="base-code-room"
                label={t('base.code.field.room')}
                value={form.room}
                onChange={(v) => setField('room', v)}
                placeholder="001"
                numeric
              />
              <CodeField
                id="base-code-location"
                label={t('base.code.field.location')}
                value={form.location}
                onChange={(v) => setField('location', v)}
                placeholder="01"
                numeric
              />
            </FormGrid>
          </FormLayout>
        </FormSection>

        <FormSection title={t('base.code.resultTitle')}>
          {!query ? (
            <p className="text-sm text-muted-foreground">{t('base.code.resultEmpty')}</p>
          ) : error ? (
            <p className="text-sm text-destructive">{error.message}</p>
          ) : data ? (
            <div className="flex flex-col gap-2">
              <CodeRow label={t('base.code.field.area')} value={data.area} lengthLabel={t('base.code.length', { n: data.lengths.area })} />
              <CodeRow label={t('base.code.field.house')} value={data.house} lengthLabel={t('base.code.length', { n: data.lengths.house })} />
              <CodeRow label={t('base.code.field.room')} value={data.room} lengthLabel={t('base.code.length', { n: data.lengths.room })} />
              <CodeRow label={t('base.code.field.location')} value={data.location} lengthLabel={t('base.code.length', { n: data.lengths.location })} />
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">{t('base.code.calculating')}</p>
          )}
          {query && isFetching ? <p className="mt-1 text-xs text-muted-foreground">{t('base.code.calculating')}</p> : null}
        </FormSection>

        {spec.data ? (
          <FormSection title={t('base.code.specTitle')} description={spec.data.source}>
            <div className="flex flex-col gap-1 text-xs text-muted-foreground">
              {spec.data.modes.map((m) => (
                <div key={m.mode} className="flex flex-wrap items-baseline gap-x-2">
                  <span className="font-medium text-foreground">{t(`base.code.mode.${m.mode}`)}</span>
                  <span>
                    {t('base.code.lengthLine', {
                      area: m.lengths.area,
                      house: m.lengths.house,
                      room: m.lengths.room,
                      location: m.lengths.location,
                    })}
                  </span>
                </div>
              ))}
            </div>
            <div className="mt-3 flex flex-col gap-1">
              <span className="text-xs font-medium text-foreground">{t('base.code.differences')}</span>
              <ul className="flex list-disc flex-col gap-1 ps-5 text-xs text-muted-foreground">
                {spec.data.differences.map((d) => (
                  <li key={d}>{d}</li>
                ))}
              </ul>
            </div>
            <div className="mt-3 flex flex-col gap-1">
              <span className="text-xs font-medium text-foreground">{t('base.code.openItems')}</span>
              <ul className="flex list-disc flex-col gap-1 ps-5 text-xs text-muted-foreground">
                {spec.data.openItems.map((d) => (
                  <li key={d}>{d}</li>
                ))}
              </ul>
            </div>
          </FormSection>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
