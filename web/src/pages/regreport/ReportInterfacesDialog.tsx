import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Textarea } from '@/framework/ui/textarea'
import {
  useReportInterfaces,
  useReportInterfaceTemplate,
  useValidateRules,
  useValidateRecords,
  type ReportInterfaceEntry,
  type ReportInterfaceTemplateField,
  type ValidateIssue,
  type ValidateResult,
} from './api'

const ALL = 'all'

/** 官方类目（以原文为准；2020 与 2022 命名不同，故并存）。值为后端返回的官方类目名，非界面文案。 */
const CATEGORIES = ['基础信息', '粮食出入库', '粮库日常管理', '轮换计划及合同', '质检', '粮食购销', '粮库管理', '行政管理']

/**
 * 上报接口目录（内置只读）：展示官方上传接口清单（编号 / 名称 / 类目 / 适用版本 / 取数模块），
 * 支持按规范版本与类目筛选；选中某条接口后，下方按官方字段表展示其报文 data 字段清单
 * （来源 GET /regreports/interfaces/:number/template；归档原文未含字段表时给出提示）。
 */
export function ReportInterfacesDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const [version, setVersion] = useState(ALL)
  const [category, setCategory] = useState(ALL)
  const [picked, setPicked] = useState<ReportInterfaceEntry | null>(null)
  const { data, isLoading } = useReportInterfaces({
    version: version === ALL ? undefined : version,
    category: category === ALL ? undefined : category,
  })
  const list = data?.list ?? []
  const tpl = useReportInterfaceTemplate(picked?.number ?? null, picked?.version)

  const [validateInput, setValidateInput] = useState('')
  const [validateResult, setValidateResult] = useState<ValidateResult | null>(null)
  const validate = useValidateRecords()
  const rules = useValidateRules()

  const parsed = useMemo(() => {
    const text = validateInput.trim()
    if (!text) return { ok: false, data: [] as Record<string, unknown>[] }
    try {
      const value: unknown = JSON.parse(text)
      if (!Array.isArray(value)) return { ok: false, data: [] as Record<string, unknown>[] }
      return { ok: true, data: value as Record<string, unknown>[] }
    } catch {
      return { ok: false, data: [] as Record<string, unknown>[] }
    }
  }, [validateInput])
  const showInvalidJson = validateInput.trim() !== '' && !parsed.ok

  // 切换接口时清空预检输入与结果
  useEffect(() => {
    setValidateInput('')
    setValidateResult(null)
  }, [picked])

  const runValidate = () => {
    if (!picked || !parsed.ok || validate.isPending) return
    validate.mutate(
      { number: picked.number, version: picked.version, data: parsed.data },
      { onSuccess: (r) => setValidateResult(r) },
    )
  }

  const clearValidate = () => {
    setValidateInput('')
    setValidateResult(null)
  }

  const columns: Column<ReportInterfaceEntry>[] = [
    { key: 'number', title: t('regreport.interfaces.colNumber'), mobile: 'title' },
    { key: 'name', title: t('regreport.interfaces.colName'), mobile: 'sub' },
    { key: 'category', title: t('regreport.interfaces.colCategory') },
    {
      key: 'versions',
      title: t('regreport.interfaces.colVersion'),
      render: (r) => <span className="num">{r.versions.join(' / ')}</span>,
    },
    { key: 'source', title: t('regreport.interfaces.colSource'), render: (r) => <span className="num">{r.source}</span> },
  ]

  const fieldColumns: Column<ReportInterfaceTemplateField>[] = [
    { key: 'key', title: t('regreport.interfaces.fieldKey'), mobile: 'title' },
    { key: 'title', title: t('regreport.interfaces.fieldTitle'), mobile: 'sub' },
    {
      key: 'required',
      title: t('regreport.interfaces.fieldRequired'),
      render: (r) => <Badge variant="secondary">{r.required}</Badge>,
    },
    {
      key: 'rule',
      title: t('regreport.interfaces.fieldRule'),
      mobile: 'hidden',
      render: (r) => <span className="text-muted-foreground">{r.rule || '-'}</span>,
    },
  ]

  const issueColumns: Column<ValidateIssue>[] = [
    {
      key: 'index',
      title: t('regreport.interfaces.validateIssueIndex'),
      mobile: 'title',
      render: (r) => <span className="num">{r.index >= 0 ? r.index : '-'}</span>,
    },
    {
      key: 'field',
      title: t('regreport.interfaces.validateIssueField'),
      mobile: 'sub',
      render: (r) => <span className="num">{r.field || '-'}</span>,
    },
    {
      key: 'code',
      title: t('regreport.interfaces.validateIssueCode'),
      mobile: 'sub',
      render: (r) => <Badge variant="secondary">{r.code}</Badge>,
    },
    {
      key: 'message',
      title: t('regreport.interfaces.validateIssueMessage'),
      render: (r) => <span className="text-muted-foreground">{r.message}</span>,
    },
  ]

  const template = tpl.data

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('regreport.interfaces.title')}
      description={data?.source}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted-foreground">{t('regreport.interfaces.hint')}</p>
        <div className="flex flex-wrap gap-2">
          <Select value={version} onValueChange={setVersion}>
            <SelectTrigger className="md:w-32" aria-label={t('regreport.interfaces.version')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>{t('regreport.interfaces.versionAll')}</SelectItem>
              <SelectItem value="2020">2020</SelectItem>
              <SelectItem value="2022">2022</SelectItem>
            </SelectContent>
          </Select>
          <Select value={category} onValueChange={setCategory}>
            <SelectTrigger className="md:w-44" aria-label={t('regreport.interfaces.category')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL}>{t('regreport.interfaces.categoryAll')}</SelectItem>
              {CATEGORIES.map((c) => (
                <SelectItem key={c} value={c}>
                  {c}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <DataTable
          columns={columns}
          data={list}
          rowKey={(r) => r.version + '-' + r.number}
          loading={isLoading}
          onRowClick={setPicked}
          emptyText={t('regreport.interfaces.empty')}
        />

        <div className="flex flex-col gap-2 border-t border-border pt-4">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-medium text-foreground">{t('regreport.interfaces.templateTitle')}</span>
            {picked ? (
              <Badge variant="secondary">{picked.version + ' · ' + picked.number + ' ' + picked.name}</Badge>
            ) : null}
          </div>
          {!picked ? (
            <p className="text-sm text-muted-foreground">{t('regreport.interfaces.templateHint')}</p>
          ) : tpl.isLoading ? (
            <p className="text-sm text-muted-foreground">{t('regreport.interfaces.templateLoading')}</p>
          ) : template && template.have ? (
            <>
              <p className="text-xs text-muted-foreground">{template.source}</p>
              <DataTable
                columns={fieldColumns}
                data={template.fields}
                rowKey="key"
                emptyText={t('regreport.interfaces.empty')}
              />
            </>
          ) : (
            <p className="text-sm text-muted-foreground">{t('regreport.interfaces.templateMissing')}</p>
          )}
        </div>

        {template && template.have ? (
          <div className="flex flex-col gap-2 border-t border-border pt-4">
            <span className="text-sm font-medium text-foreground">{t('regreport.interfaces.validateSection')}</span>
            <p className="text-xs text-muted-foreground">{t('regreport.interfaces.validateHint')}</p>
            <Textarea
              value={validateInput}
              onChange={(e) => setValidateInput(e.target.value)}
              placeholder={t('regreport.interfaces.validatePlaceholder')}
              rows={4}
              className="font-mono text-xs"
              aria-label={t('regreport.interfaces.validateSection')}
            />
            {showInvalidJson ? (
              <p className="text-sm text-destructive">{t('regreport.interfaces.validateInvalidJson')}</p>
            ) : null}
            <div className="flex flex-wrap gap-2">
              <Button type="button" onClick={runValidate} disabled={!parsed.ok || validate.isPending}>
                {t('regreport.interfaces.validateRun')}
              </Button>
              <Button type="button" variant="outline" onClick={clearValidate}>
                {t('regreport.interfaces.validateClear')}
              </Button>
            </div>
            {validateResult ? (
              <div className="flex flex-col gap-2 pt-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-medium text-foreground">
                    {t('regreport.interfaces.validateResult')}
                  </span>
                  {validateResult.valid ? (
                    <Badge variant="success">{t('regreport.interfaces.validateValid')}</Badge>
                  ) : (
                    <span className="text-sm text-muted-foreground">
                      {t('regreport.interfaces.validateRecords', { n: validateResult.records })}
                      {' · '}
                      {t('regreport.interfaces.validateInvalidRecords', { n: validateResult.invalidRecords })}
                    </span>
                  )}
                </div>
                <DataTable
                  columns={issueColumns}
                  data={validateResult.issues}
                  rowKey={(r) => r.index + '-' + r.code + '-' + r.field}
                  emptyText={t('regreport.interfaces.validateEmpty')}
                />
              </div>
            ) : null}
            {rules.data && rules.data.rules.length > 0 ? (
              <details className="text-xs text-muted-foreground">
                <summary className="cursor-pointer select-none">{t('regreport.interfaces.validateRules')}</summary>
                <ul className="mt-1 list-disc space-y-0.5 ps-5">
                  {rules.data.rules.map((r) => (
                    <li key={r.code}>
                      <span className="num">{r.code}</span>
                      {' — '}
                      {r.message}
                    </li>
                  ))}
                </ul>
              </details>
            ) : null}
          </div>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
