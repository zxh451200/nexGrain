import { useState } from 'react'
import { BookMarked, CalendarClock, Download, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { useAsyncJob } from '@/framework/hooks/use-async-job'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { exportCalibs, useDeleteCalibs, useCalibList, type Calib, type CalibQuery } from './api'
import { CalibDueDialog } from './CalibDueDialog'
import { CalibFormDialog } from './CalibFormDialog'
import { CalibTemplatesDialog } from './CalibTemplatesDialog'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function CalibPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<CalibQuery>({})
  const [filters, setFilters] = useState<CalibQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useCalibList({ ...filters, page, pageSize })
  const remove = useDeleteCalibs()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Calib | null>(null)
  const [dueOpen, setDueOpen] = useState(false)
  const [viewing, setViewing] = useState<Calib | null>(null)
  const [tplOpen, setTplOpen] = useState(false)

  const openForm = (row: Calib | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openDue = (row: Calib) => {
    setViewing(row)
    setDueOpen(true)
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onExport = async () => {
    try {
      await startExportJob(() => exportCalibs(filters))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Calib>[] = [
    {
      key: 'name',
      title: t('calib.field.name'),
      mobile: 'title',
    },
    {
      key: 'kind',
      title: t('calib.field.kind'),
      mobile: 'sub',
    },
    {
      key: 'deviceCode',
      title: t('calib.field.deviceCode'),
    },
    {
      key: 'checkDate',
      title: t('calib.field.checkDate'),
      render: (r) => <span className="num">{fmt(r.checkDate, i18n.language, false)}</span>,
    },
    {
      key: 'nextDue',
      title: t('calib.field.nextDue'),
      render: (r) => <span className="num">{fmt(r.nextDue, i18n.language, false)}</span>,
    },
    {
      key: 'result',
      title: t('calib.field.result'),
    },
    {
      key: 'remark',
      title: t('calib.field.remark'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('calib.menu')}
        description={t('calib.description')}
        actions={
          <>
            <Can perm="calib:list">
              <Button
                variant="outline"
                aria-label={t('calib.templates.action')}
                onClick={() => setTplOpen(true)}
              >
                <BookMarked aria-hidden="true" />
                {t('calib.templates.action')}
              </Button>
            </Can>
            <Can perm="calib:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('calib.action.export')}
              </Button>
            </Can>
            <Can perm="calib:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('calib.action.add')}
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
          placeholder={t('calib.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="calib-list"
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
          <Can perm="calib:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('calib.empty')}
        rowActions={(r) => (
          <>
            <Can perm="calib:list">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 md:min-h-0"
                aria-label={t('calib.due.action')}
                onClick={() => openDue(r)}
              >
                <CalendarClock aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="calib:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="calib:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <CalibFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <CalibDueDialog open={dueOpen} onOpenChange={setDueOpen} record={viewing} />
      <CalibTemplatesDialog open={tplOpen} onOpenChange={setTplOpen} />
    </PageContainer>
  )
}
