import { useEffect, useMemo, useState } from 'react'
import { ArrowRight, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { FormGrid, FormLayout, FormSection } from '@/framework/components/FormLayout'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Switch } from '@/framework/ui/switch'
import { Textarea } from '@/framework/ui/textarea'
import {
  TEMPLATE_COLUMN_TYPES,
  useSaveTemplate,
  useTemplateSources,
  useTemplateSourceColumns,
  type ReportTemplate,
  type TemplateColumnType,
  type TemplateForm,
} from './api'

interface ColumnDraft {
  key: string
  title: string
  type: TemplateColumnType
  unit: string
}

interface FormState {
  name: string
  code: string
  reportKind: string
  periodScope: string
  version: string
  enabled: boolean
  remark: string
  columns: ColumnDraft[]
  mappingText: string
  mappingRows: MappingRow[]
  mappingResidual: Record<string, unknown>
  mappingValid: boolean
  source: string
}

const newColumn = (): ColumnDraft => ({ key: '', title: '', type: 'string', unit: '' })

const DEFAULT_TEMPLATE_SOURCE = 'report'
const COLUMN_HINT_MAX = 12

interface MappingRow {
  key: string
  value: string
}

interface ParsedMapping {
  source: string
  rows: MappingRow[]
  residual: Record<string, unknown>
  ok: boolean
}

/** 解析 mapping_json：抽出 _source、可表格编辑的标量键值对，以及需原样保留的非标量残留。 */
function parseMapping(text: string): ParsedMapping {
  const fail: ParsedMapping = { source: '', rows: [], residual: {}, ok: false }
  const raw = text.trim()
  if (!raw) return { source: '', rows: [], residual: {}, ok: true }
  let parsed: unknown
  try {
    parsed = JSON.parse(raw)
  } catch {
    return fail
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return fail
  const out: ParsedMapping = { source: '', rows: [], residual: {}, ok: true }
  for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
    if (k === '_source' && typeof v === 'string') {
      out.source = v.trim()
      continue
    }
    if (v === null || typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean') {
      out.rows.push({ key: k, value: v === null ? '' : String(v) })
    } else {
      out.residual[k] = v
    }
  }
  return out
}

/** 把 _source + 非标量残留 + 表格行序列化为 mapping_json（_source 在前，表格行最后写入以覆盖同名键）。 */
function serializeMapping(source: string, residual: Record<string, unknown>, rows: MappingRow[]): string {
  const obj: Record<string, unknown> = {}
  const src = source.trim()
  if (src) obj._source = src
  Object.assign(obj, residual)
  for (const row of rows) {
    const key = row.key.trim()
    if (key) obj[key] = row.value
  }
  return JSON.stringify(obj, null, 2)
}

const emptyState = (defaultSource: string): FormState => ({
  name: '',
  code: '',
  reportKind: '',
  periodScope: '',
  version: '',
  enabled: true,
  remark: '',
  columns: [newColumn()],
  mappingText: '',
  mappingRows: [],
  mappingResidual: {},
  mappingValid: true,
  source: defaultSource,
})

function toState(row: ReportTemplate, defaultSource: string): FormState {
  const mappingText = row.mapping && Object.keys(row.mapping).length ? JSON.stringify(row.mapping, null, 2) : ''
  const parsed = parseMapping(mappingText)
  return {
    name: row.name,
    code: row.code,
    reportKind: row.reportKind,
    periodScope: row.periodScope,
    version: row.version,
    enabled: row.enabled,
    remark: row.remark,
    columns: row.columns?.length
      ? row.columns.map((c) => ({ key: c.key ?? '', title: c.title ?? '', type: c.type ?? 'string', unit: c.unit ?? '' }))
      : [newColumn()],
    mappingText,
    mappingRows: parsed.rows,
    mappingResidual: parsed.residual,
    mappingValid: parsed.ok,
    source: parsed.source || defaultSource,
  }
}

export interface TemplateFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: ReportTemplate | null
}

/** 表样模板新增 / 编辑：基本字段 + 逐行列定义（columns_json）+ 数据源选择 + 键值对映射表（与映射 JSON 双向同步）。 */
export function TemplateFormDialog({ open, onOpenChange, editing }: TemplateFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveTemplate()
  const sourcesQuery = useTemplateSources()
  const defaultSource = sourcesQuery.data?.default ?? DEFAULT_TEMPLATE_SOURCE
  const [state, setState] = useState<FormState>(() => emptyState(DEFAULT_TEMPLATE_SOURCE))
  // 当前数据源在库中的真实列名（映射提示）：源名变化即重新取数；失败不阻塞表单。
  const columnsQuery = useTemplateSourceColumns(state.source || undefined)
  const availableColumns = useMemo(() => {
    const info = columnsQuery.data
    if (!info) return [] as string[]
    return info.rowNo ? [...info.columns, 'row_no'] : info.columns
  }, [columnsQuery.data])
  const shownColumns = availableColumns.slice(0, COLUMN_HINT_MAX)
  const moreColumns = availableColumns.length - shownColumns.length
  // 映射表左列的候选：模板已定义的列 key（去重、去空）。
  const columnKeys = useMemo(
    () => Array.from(new Set(state.columns.map((c) => c.key.trim()).filter(Boolean))),
    [state.columns],
  )
  const mappingResidualCount = Object.keys(state.mappingResidual).length

  // 下拉选项：来自接口；若当前值不在列表（接口未就绪 / 旧模板自定义源），临时补一项避免空显。
  const sourceOptions = useMemo(() => {
    const list = sourcesQuery.data?.sources ?? []
    if (state.source && !list.some((s) => s.name === state.source)) {
      return [{ name: state.source, table: '', dateCol: '' }, ...list]
    }
    return list
  }, [sourcesQuery.data, state.source])

  useEffect(() => {
    if (open) setState(editing ? toState(editing, defaultSource) : emptyState(defaultSource))
  }, [open, editing, defaultSource])

  const setColumn = (idx: number, patch: Partial<ColumnDraft>) =>
    setState((s) => ({ ...s, columns: s.columns.map((c, i) => (i === idx ? { ...c, ...patch } : c)) }))

  const addColumn = () => setState((s) => ({ ...s, columns: [...s.columns, newColumn()] }))

  const applyRows = (rows: MappingRow[]) =>
    setState((s) => ({ ...s, mappingRows: rows, mappingText: serializeMapping(s.source, s.mappingResidual, rows), mappingValid: true }))

  // 直接编辑 JSON 原文：解析成功即回填映射表；解析失败只标红、暂停同步，不丢用户输入。
  const updateMappingText = (text: string) =>
    setState((s) => {
      const parsed = parseMapping(text)
      return parsed.ok
        ? { ...s, mappingText: text, mappingRows: parsed.rows, mappingResidual: parsed.residual, mappingValid: true, source: parsed.source || s.source }
        : { ...s, mappingText: text, mappingValid: false }
    })

  const changeSource = (name: string) =>
    setState((s) => ({ ...s, source: name, mappingText: serializeMapping(name, s.mappingResidual, s.mappingRows) }))

  const removeColumn = (idx: number) =>
    setState((s) => ({ ...s, columns: s.columns.filter((_, i) => i !== idx) }))

  const addMappingRow = () => applyRows([...state.mappingRows, { key: '', value: '' }])

  const updateMappingRow = (idx: number, patch: Partial<MappingRow>) =>
    applyRows(state.mappingRows.map((row, i) => (i === idx ? { ...row, ...patch } : row)))

  const removeMappingRow = (idx: number) => applyRows(state.mappingRows.filter((_, i) => i !== idx))

  const submit = async () => {
    const name = state.name.trim()
    const code = state.code.trim()
    const kind = state.reportKind.trim()
    if (!name) return void toast.error(t('report.template.validation.nameRequired'))
    if (!code) return void toast.error(t('report.template.validation.codeRequired'))
    if (!kind) return void toast.error(t('report.template.validation.reportKindRequired'))

    const filled = state.columns.filter((c) => c.key.trim() || c.title.trim() || c.unit.trim())
    if (filled.length === 0) return void toast.error(t('report.template.validation.columnsRequired'))
    const columns: { key: string; title: string; type: TemplateColumnType; unit?: string }[] = []
    for (let i = 0; i < filled.length; i++) {
      const key = filled[i].key.trim()
      if (!key) return void toast.error(t('report.template.validation.columnKeyRequired', { n: i + 1 }))
      const unit = filled[i].unit.trim()
      columns.push({ key, title: filled[i].title.trim(), type: filled[i].type, ...(unit ? { unit } : {}) })
    }

    let mappingJson = state.mappingText.trim()
    if (!mappingJson) {
      mappingJson = '{}'
    } else {
      try {
        const parsed: unknown = JSON.parse(mappingJson)
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('mapping is not an object')
      } catch {
        return void toast.error(t('report.template.validation.mappingInvalid'))
      }
    }

    const data: TemplateForm = {
      name,
      code,
      report_kind: kind,
      period_scope: state.periodScope.trim(),
      version: state.version.trim(),
      columns_json: JSON.stringify(columns),
      mapping_json: mappingJson,
      enabled: state.enabled,
      remark: state.remark.trim(),
    }
    try {
      await save.mutateAsync({ id: editing?.id, data })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const formId = 'report-template-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={editing ? t('report.template.edit') : t('report.template.add')}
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
      <FormLayout
        id={formId}
        showRequiredHint
        onSubmit={(e) => {
          e.preventDefault()
          void submit()
        }}
      >
        <FormSection title={t('report.template.dialog.basic')}>
          <FormGrid cols={2}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="tpl-name">{t('report.template.dialog.name')}</Label>
              <Input id="tpl-name" value={state.name} onChange={(e) => setState((s) => ({ ...s, name: e.target.value }))} />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="tpl-code">{t('report.template.dialog.code')}</Label>
              <Input id="tpl-code" value={state.code} onChange={(e) => setState((s) => ({ ...s, code: e.target.value }))} />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="tpl-kind">{t('report.template.dialog.reportKind')}</Label>
              <Input id="tpl-kind" value={state.reportKind} onChange={(e) => setState((s) => ({ ...s, reportKind: e.target.value }))} />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="tpl-period">{t('report.template.dialog.periodScope')}</Label>
              <Input
                id="tpl-period"
                value={state.periodScope}
                placeholder={t('report.template.dialog.periodPlaceholder')}
                onChange={(e) => setState((s) => ({ ...s, periodScope: e.target.value }))}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="tpl-version">{t('report.template.dialog.version')}</Label>
              <Input id="tpl-version" value={state.version} onChange={(e) => setState((s) => ({ ...s, version: e.target.value }))} />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="tpl-remark">{t('report.template.dialog.remark')}</Label>
              <Input id="tpl-remark" value={state.remark} onChange={(e) => setState((s) => ({ ...s, remark: e.target.value }))} />
            </div>
          </FormGrid>
          <div className="flex items-center justify-between gap-3 rounded-lg border border-border p-3">
            <span className="text-sm text-foreground">{t('report.template.dialog.enabled')}</span>
            <Switch checked={state.enabled} onCheckedChange={(v) => setState((s) => ({ ...s, enabled: v }))} />
          </div>
        </FormSection>

        <FormSection title={t('report.template.dialog.columns')} description={t('report.template.dialog.columnsHint')}>
          <div className="flex flex-col gap-3">
            {state.columns.map((col, idx) => (
              <div key={idx} className="flex flex-col gap-2 rounded-lg border border-border p-3">
                <div className="flex items-center justify-between">
                  <span className="text-xs text-muted-foreground">{t('report.template.dialog.columnRow', { n: idx + 1 })}</span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="text-destructive"
                    aria-label={t('report.template.dialog.removeColumn')}
                    onClick={() => removeColumn(idx)}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </div>
                <div className="grid grid-cols-1 gap-2 md:grid-cols-4">
                  <Input
                    value={col.key}
                    placeholder={t('report.template.dialog.columnKey')}
                    aria-label={t('report.template.dialog.columnKey')}
                    onChange={(e) => setColumn(idx, { key: e.target.value })}
                  />
                  <Input
                    value={col.title}
                    placeholder={t('report.template.dialog.columnTitle')}
                    aria-label={t('report.template.dialog.columnTitle')}
                    onChange={(e) => setColumn(idx, { title: e.target.value })}
                  />
                  <Select value={col.type} onValueChange={(v) => setColumn(idx, { type: v as TemplateColumnType })}>
                    <SelectTrigger aria-label={t('report.template.dialog.columnType')}>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {TEMPLATE_COLUMN_TYPES.map((ty) => (
                        <SelectItem key={ty} value={ty}>
                          {t('report.template.type.' + ty)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  <Input
                    value={col.unit}
                    placeholder={t('report.template.dialog.columnUnit')}
                    aria-label={t('report.template.dialog.columnUnit')}
                    onChange={(e) => setColumn(idx, { unit: e.target.value })}
                  />
                </div>
              </div>
            ))}
            <Button type="button" variant="outline" className="self-start" onClick={addColumn}>
              <Plus aria-hidden="true" />
              {t('report.template.dialog.addColumn')}
            </Button>
          </div>
        </FormSection>

        <FormSection title={t('report.template.dialog.mapping')} description={t('report.template.dialog.mappingHint')}>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="tpl-source">{t('report.template.dialog.source')}</Label>
            <Select value={state.source || defaultSource} onValueChange={changeSource}>
              <SelectTrigger id="tpl-source" aria-label={t('report.template.dialog.source')}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {sourceOptions.map((src) => (
                  <SelectItem key={src.name} value={src.name}>
                    {src.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <p className="text-xs text-muted-foreground">{t('report.template.dialog.sourceHint')}</p>
            {columnsQuery.isError ? (
              <p className="text-xs text-muted-foreground">{t('report.template.dialog.columnsError')}</p>
            ) : shownColumns.length ? (
              <p className="text-xs text-muted-foreground">
                {t('report.template.dialog.columnsAvailable')}
                {shownColumns.join(', ')}
                {moreColumns > 0 ? ' ' + t('report.template.dialog.columnsMore', { count: moreColumns }) : ''}
              </p>
            ) : null}
          </div>
        </FormSection>

        <FormSection
          title={t('report.template.dialog.mappingTable')}
          description={t('report.template.dialog.mappingTableHint')}
        >
          <div className="flex flex-col gap-3">
            <datalist id="tpl-map-keys">
              {columnKeys.map((k) => (
                <option key={k} value={k} />
              ))}
            </datalist>
            <datalist id="tpl-map-cols">
              {availableColumns.map((c) => (
                <option key={c} value={c} />
              ))}
            </datalist>
            {state.mappingRows.length === 0 ? (
              <p className="text-xs text-muted-foreground">{t('report.template.dialog.mappingEmpty')}</p>
            ) : (
              state.mappingRows.map((row, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <Input
                    list="tpl-map-keys"
                    value={row.key}
                    placeholder={t('report.template.dialog.mappingKey')}
                    aria-label={t('report.template.dialog.mappingKey')}
                    onChange={(e) => updateMappingRow(idx, { key: e.target.value })}
                  />
                  <ArrowRight aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
                  <Input
                    list="tpl-map-cols"
                    value={row.value}
                    placeholder={t('report.template.dialog.mappingValue')}
                    aria-label={t('report.template.dialog.mappingValue')}
                    onChange={(e) => updateMappingRow(idx, { value: e.target.value })}
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="text-destructive"
                    aria-label={t('report.template.dialog.mappingRemove')}
                    onClick={() => removeMappingRow(idx)}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </div>
              ))
            )}
            <Button type="button" variant="outline" className="self-start" onClick={addMappingRow}>
              <Plus aria-hidden="true" />
              {t('report.template.dialog.mappingAdd')}
            </Button>
            {mappingResidualCount > 0 ? (
              <p className="text-xs text-muted-foreground">
                {t('report.template.dialog.mappingResidual', { count: mappingResidualCount })}
              </p>
            ) : null}
          </div>
        </FormSection>

        <FormSection
          title={t('report.template.dialog.mappingJson')}
          description={t('report.template.dialog.mappingJsonHint')}
        >
          <div className="flex flex-col gap-1.5">
            <Textarea
              value={state.mappingText}
              placeholder={t('report.template.dialog.mappingPlaceholder')}
              className="min-h-32 font-mono text-xs"
              spellCheck={false}
              aria-label={t('report.template.dialog.mappingJson')}
              onChange={(e) => updateMappingText(e.target.value)}
            />
            {state.mappingValid ? null : (
              <p className="text-xs text-destructive">{t('report.template.dialog.mappingJsonInvalid')}</p>
            )}
          </div>
        </FormSection>
      </FormLayout>
    </ResponsiveDialog>
  )
}

export default TemplateFormDialog