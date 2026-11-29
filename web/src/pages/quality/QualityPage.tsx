import { useState } from 'react'
import { Download, Gavel, Pencil, Plus, Trash2 } from 'lucide-react'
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
import { exportQualities, isDisposed, useDeleteQualitys, useQualityList, type Quality, type QualityQuery } from './api'
import { QualityDisposeDialog } from './QualityDisposeDialog'
import { QualityDispositionBadge } from './QualityDispositionBadge'
import { QualityFormDialog } from './QualityFormDialog'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function QualityPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<QualityQuery>({})
  const [filters, setFilters] = useState<QualityQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useQualityList({ ...filters, page, pageSize })
  const remove = useDeleteQualitys()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Quality | null>(null)
  const [disposeOpen, setDisposeOpen] = useState(false)
  const [disposing, setDisposing] = useState<Quality | null>(null)

  const openForm = (row: Quality | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openDispose = (row: Quality) => {
    setDisposing(row)
    setDisposeOpen(true)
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
      await startExportJob(() => exportQualities(filters))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Quality>[] = [
    {
      key: 'sampleNo',
      title: t('quality.field.sampleNo'),
      mobile: 'title',
    },
    {
      key: 'grainType',
      title: t('quality.field.grainType'),
      mobile: 'sub',
    },
    {
      key: 'moisture',
      title: t('quality.field.moisture'),
    },
    {
      key: 'grade',
      title: t('quality.field.grade'),
    },
    {
      key: 'result',
      title: t('quality.field.result'),
      render: (r) => <QualityDispositionBadge value={r.result} />,
    },
    {
      key: 'sampledAt',
      title: t('quality.field.sampledAt'),
      render: (r) => <span className="num">{fmt(r.sampledAt, i18n.language, false)}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('quality.menu')}
        description={t('quality.description')}
        actions={
          <>
            <Can perm="quality:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('quality.action.export')}
              </Button>
            </Can>
            <Can perm="quality:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('quality.action.add')}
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
          placeholder={t('quality.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="quality-list"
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
          <Can perm="quality:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('quality.empty')}
        rowActions={(r) => (
          <>
            {!isDisposed(r.result) ? (
              <Can perm="quality:edit">
                <Button
                  variant="ghost"
                  size="icon"
                  className="min-h-11 md:min-h-0"
                  aria-label={t('quality.dispose.action')}
                  onClick={() => openDispose(r)}
                >
                  <Gavel aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
            <Can perm="quality:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="quality:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <QualityFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <QualityDisposeDialog open={disposeOpen} onOpenChange={setDisposeOpen} record={disposing} />
    </PageContainer>
  )
}