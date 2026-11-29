import { useCallback, useEffect, useState } from 'react'
import { Download, Eye, Pencil, Plus, ScrollText, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageHeader } from '@/framework/components/PageHeader'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import {
  exportOfficialTemplatesCSV,
  exportTemplateCSV,
  previewTemplate,
  useDeleteTemplates,
  useOfficialTemplates,
  useTemplateList,
  type OfficialTemplateColumn,
  type ReportTemplate,
  type TemplatePreview,
  type TemplateQuery,
} from './api'
import { TemplateFormDialog } from './TemplateFormDialog'
import { OfficialCompareSection } from './OfficialCompareSection'

interface TemplateFilters extends TemplateQuery {
  keyword?: string
  reportKind?: string
  enabled?: string
}

function EnabledTag({ enabled }: { enabled: boolean }) {
  const { t } = useTranslation()
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className={enabled ? 'h-2 w-2 rounded-full bg-primary' : 'h-2 w-2 rounded-full bg-muted-foreground'} aria-hidden="true" />
      <span className={enabled ? 'text-foreground' : 'text-muted-foreground'}>
        {enabled ? t('report.template.enabled.on') : t('report.template.enabled.off')}
      </span>
    </span>
  )
}

/** 表样预览：输入 period 后从 report 台账实时取数，把 columns 作表头、rows 作数据行渲染。 */
function TemplatePreviewDialog({
  open,
  onOpenChange,
  template,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  template: ReportTemplate | null
}) {
  const { t } = useTranslation()
  const [period, setPeriod] = useState('')
  const [preview, setPreview] = useState<TemplatePreview | null>(null)
  const [loading, setLoading] = useState(false)

  const run = useCallback(
    async (id: string, p: string) => {
      setLoading(true)
      try {
        setPreview(await previewTemplate(id, { period: p }))
      } catch (e) {
        setPreview(null)
        toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
      } finally {
        setLoading(false)
      }
    },
    [t],
  )

  useEffect(() => {
    if (!open || !template) return
    setPeriod('')
    setPreview(null)
    void run(template.id, '')
  }, [open, template, run])

  const columns: Column<Record<string, string>>[] = (preview?.columns ?? []).map((c, idx) => ({
    key: c.key,
    title: c.title && c.title.trim() ? c.title : c.key,
    mobile: idx === 0 ? 'title' : 'normal',
  }))
  const rows: Record<string, string>[] = (preview?.rows ?? []).map((r, i) => ({ ...r, __k: String(i) }))

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('report.template.previewDialog.title')}
      description={template?.name}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
          <Button type="button" onClick={() => template && void run(template.id, period)} disabled={loading || !template}>
            {t('report.template.previewDialog.query')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <FormLayout
          onSubmit={(e) => {
            e.preventDefault()
            if (template) void run(template.id, period)
          }}
        >
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="tpl-preview-period">{t('report.template.previewDialog.period')}</Label>
            <Input
              id="tpl-preview-period"
              value={period}
              placeholder={t('report.template.previewDialog.periodPlaceholder')}
              onChange={(e) => setPeriod(e.target.value)}
            />
          </div>
        </FormLayout>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-sm text-muted-foreground">
            {t('report.template.previewDialog.matched', { count: preview?.count ?? 0 })}
          </span>
          {preview?.period ? <span className="num text-xs text-muted-foreground">{preview.period}</span> : null}
        </div>

        <DataTable
          columns={columns}
          data={rows}
          rowKey={(row) => row.__k}
          loading={loading}
          emptyText={t('report.template.previewDialog.emptyRows')}
        />
      </div>
    </ResponsiveDialog>
  )
}

/** 导出 CSV：读入 period 后触发浏览器下载（走统一 http 封装，自动带鉴权头）。 */
function TemplateExportDialog({
  open,
  onOpenChange,
  template,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  template: ReportTemplate | null
}) {
  const { t } = useTranslation()
  const [period, setPeriod] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    setPeriod('')
    setBusy(false)
  }, [open])

  const submit = async () => {
    if (!template || busy) return
    setBusy(true)
    try {
      await exportTemplateCSV(template, period)
      toast.success(t('report.template.exportHint'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      title={t('report.template.exportCsv')}
      description={template?.name}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="button" onClick={submit} disabled={busy || !template}>
            <Download aria-hidden="true" />
            {t('report.template.exportCsv')}
          </Button>
        </>
      }
    >
      <FormLayout
        onSubmit={(e) => {
          e.preventDefault()
          void submit()
        }}
      >
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="tpl-export-period">{t('report.template.previewDialog.period')}</Label>
          <Input
            id="tpl-export-period"
            value={period}
            placeholder={t('report.template.previewDialog.periodPlaceholder')}
            onChange={(e) => setPeriod(e.target.value)}
          />
          <p className="text-xs text-muted-foreground">{t('report.template.exportPeriodHint')}</p>
        </div>
      </FormLayout>
    </ResponsiveDialog>
  )
}

/** 内置官方表样（只读）：展示 25 张官方监管上报表样（2020 规范全部上传接口）的逐字段列定义与取数口径，供与甲方正式表样比对。 */
function OfficialTemplatesDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation()
  const { data, isLoading } = useOfficialTemplates()
  const [active, setActive] = useState('')
  const list = data?.list ?? []

  useEffect(() => {
    const arr = data?.list ?? []
    if (open && arr.length > 0 && !arr.some((x) => x.code === active)) setActive(arr[0].code)
  }, [open, data, active])

  const current = list.find((x) => x.code === active) ?? null
  const columns: Column<OfficialTemplateColumn>[] = [
    { key: 'key', title: t('report.template.official.colKey'), mobile: 'title' },
    { key: 'title', title: t('report.template.official.colTitle') },
    { key: 'type', title: t('report.template.official.colType') },
    { key: 'unit', title: t('report.template.official.colUnit') },
    { key: 'required', title: t('report.template.official.colRequired') },
    { key: 'rule', title: t('report.template.official.colRule') },
  ]

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('report.template.official.title')}
      description={data?.source}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => void exportOfficialTemplatesCSV()}>
            <Download aria-hidden="true" />
            {t('report.template.official.export')}
          </Button>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted-foreground">{t('report.template.official.hint')}</p>
        <div className="flex flex-wrap gap-2">
          {list.map((tp) => (
            <Button
              key={tp.code}
              type="button"
              size="sm"
              variant={tp.code === active ? 'default' : 'outline'}
              onClick={() => setActive(tp.code)}
            >
              {tp.interface} · {tp.name}
            </Button>
          ))}
        </div>
        {current ? (
          <>
            <div className="flex flex-col gap-1 text-sm">
              <span>
                <span className="text-muted-foreground">{t('report.template.official.source')}: </span>
                {current.source}
              </span>
              <span className="text-muted-foreground">{current.sourceNote}</span>
            </div>
            <DataTable
              columns={columns}
              data={current.columns}
              rowKey="key"
              loading={isLoading}
              emptyText={t('report.template.official.empty')}
            />
          </>
        ) : null}
        <OfficialCompareSection />
      </div>
    </ResponsiveDialog>
  )
}

/** 表样模板：筛选 + 列表 + 新增 / 编辑 / 预览 / 导出 CSV / 删除。 */
export function TemplatePanel() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<TemplateFilters>({})
  const [filters, setFilters] = useState<TemplateFilters>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<ReportTemplate | null>(null)
  const [previewOpen, setPreviewOpen] = useState(false)
  const [previewRow, setPreviewRow] = useState<ReportTemplate | null>(null)
  const [exportOpen, setExportOpen] = useState(false)
  const [exportRow, setExportRow] = useState<ReportTemplate | null>(null)
  const [officialOpen, setOfficialOpen] = useState(false)

  const query: TemplateQuery = {
    ...filters,
    ...(filters.enabled && filters.enabled !== 'all' ? { enabled: filters.enabled } : {}),
    page,
    pageSize,
  }
  const { data, isLoading } = useTemplateList(query)
  const remove = useDeleteTemplates()

  const openForm = (row: ReportTemplate | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const onPreview = (row: ReportTemplate) => {
    setPreviewRow(row)
    setPreviewOpen(true)
  }

  const onExport = (row: ReportTemplate) => {
    setExportRow(row)
    setExportOpen(true)
  }

  const fmt = (v: string) => {
    if (!v) return ''
    const d = new Date(v.replace(' ', 'T'))
    if (Number.isNaN(d.getTime())) return v
    return new Intl.DateTimeFormat(i18n.language, {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    }).format(d)
  }

  const columns: Column<ReportTemplate>[] = [
    { key: 'name', title: t('report.template.field.name'), mobile: 'title' },
    { key: 'code', title: t('report.template.field.code'), mobile: 'sub' },
    { key: 'reportKind', title: t('report.template.field.reportKind') },
    { key: 'periodScope', title: t('report.template.field.periodScope') },
    { key: 'version', title: t('report.template.field.version') },
    { key: 'enabled', title: t('report.template.field.enabled'), render: (r) => <EnabledTag enabled={r.enabled} /> },
    { key: 'updatedAt', title: t('report.template.field.updatedAt'), render: (r) => <span className="num">{fmt(r.updatedAt)}</span> },
  ]

  return (
    <>
      <PageHeader
        title={t('report.template.title')}
        description={t('report.template.description')}
        actions={
          <>
            <Can perm="report:list">
              <Button variant="outline" onClick={() => setOfficialOpen(true)}>
                <ScrollText aria-hidden="true" />
                {t('report.template.official.open')}
              </Button>
            </Can>
            <Can perm="report:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('report.template.add')}
              </Button>
            </Can>
          </>
        }
      />

      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
          setSelected([])
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
          setSelected([])
        }}
      >
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('report.template.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <Input
          className="md:w-40"
          value={draft.reportKind ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, reportKind: e.target.value }))}
          placeholder={t('report.template.reportKindPlaceholder')}
          aria-label={t('report.template.field.reportKind')}
        />
        <Select
          value={draft.enabled ?? 'all'}
          onValueChange={(v) => setDraft((d) => ({ ...d, enabled: v }))}
        >
          <SelectTrigger className="md:w-36" aria-label={t('report.template.field.enabled')}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{t('report.template.enabledAll')}</SelectItem>
            <SelectItem value="true">{t('report.template.enabled.on')}</SelectItem>
            <SelectItem value="false">{t('report.template.enabled.off')}</SelectItem>
          </SelectContent>
        </Select>
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="report-templates-list"
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <Can perm="report:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('report.template.empty')}
        rowActions={(r) => (
          <>
            <Can perm="report:list">
              <Button variant="ghost" size="icon" aria-label={t('report.template.preview')} onClick={() => onPreview(r)}>
                <Eye aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="report:list">
              <Button variant="ghost" size="icon" aria-label={t('report.template.exportCsv')} onClick={() => onExport(r)}>
                <Download aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="report:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="report:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <TemplateFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <TemplatePreviewDialog open={previewOpen} onOpenChange={setPreviewOpen} template={previewRow} />
      <TemplateExportDialog open={exportOpen} onOpenChange={setExportOpen} template={exportRow} />
      <OfficialTemplatesDialog open={officialOpen} onOpenChange={setOfficialOpen} />
    </>
  )
}

export default TemplatePanel
