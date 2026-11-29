import { useState } from 'react'
import { Download, Pencil, Plus, Sparkles, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import { useAsyncJob } from '@/framework/hooks/use-async-job'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { exportReports, useDeleteReports, useGenerateReport, useReportList, type Report, type ReportQuery } from './api'
import { ReportFormDialog } from './ReportFormDialog'
import { TemplatePanel } from './TemplatePanel'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

function ReportLedger() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<ReportQuery>({})
  const [filters, setFilters] = useState<ReportQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useReportList({ ...filters, page, pageSize })
  const remove = useDeleteReports()
  const { start: startExportJob } = useAsyncJob()
  const generate = useGenerateReport()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Report | null>(null)

  const openForm = (row: Report | null) => {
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

  const onExport = async () => {
    try {
      await startExportJob(() => exportReports(filters))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  // 生成报表：状态推进为 generated 并记录生成时间（POST /reports/:id/generate，请求体可空）。
  const onGenerate = async (id: string) => {
    try {
      await generate.mutateAsync(id)
      toast.success(t('report.action.generateOk'))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Report>[] = [
    {
      key: 'title',
      title: t('report.field.title'),
      mobile: 'title',
    },
    {
      key: 'kind',
      title: t('report.field.kind'),
      mobile: 'sub',
    },
    {
      key: 'period',
      title: t('report.field.period'),
    },
    {
      key: 'status',
      title: t('report.field.status'),
    },
    {
      key: 'generatedAt',
      title: t('report.field.generatedAt'),
      render: (r) => <span className="num">{fmt(r.generatedAt, i18n.language, true)}</span>,
    },
  ]

  return (
    <>
      <PageHeader
        title={t('report.menu')}
        description={t('report.description')}
        actions={
          <>
            <Can perm="report:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('report.action.export')}
              </Button>
            </Can>
            <Can perm="report:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('report.action.add')}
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
          placeholder={t('report.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="report-list"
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
        emptyText={t('report.empty')}
        rowActions={(r) => (
          <>
            <Can perm="report:edit">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 min-w-11 md:min-h-0 md:min-w-0"
                aria-label={t('report.action.generate')}
                disabled={generate.isPending}
                onClick={() => onGenerate(r.id)}
              >
                <Sparkles aria-hidden="true" />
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

      <ReportFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </>
  )
}

export default function ReportPage() {
  const { t } = useTranslation()
  return (
    <PageContainer>
      <Tabs defaultValue="ledger" className="flex flex-col gap-3 md:gap-5">
        <TabsList className="w-full flex-wrap overflow-visible sm:w-fit">
          <TabsTrigger value="ledger" className="flex-1 sm:flex-none">
            {t('report.tab.ledger')}
          </TabsTrigger>
          <TabsTrigger value="template" className="flex-1 sm:flex-none">
            {t('report.tab.template')}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="ledger" className="flex flex-col gap-3 md:gap-5">
          <ReportLedger />
        </TabsContent>
        <TabsContent value="template" className="flex flex-col gap-3 md:gap-5">
          <TemplatePanel />
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}
