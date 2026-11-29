import { useState } from 'react'
import { ArrowLeftRight, Download, Pencil, Plus, Trash2 } from 'lucide-react'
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
import { exportDuties, useDeleteDutys, useDutyHandover, useDutyList, type Duty, type DutyQuery } from './api'
import { DutyFormDialog } from './DutyFormDialog'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function DutyPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<DutyQuery>({})
  const [filters, setFilters] = useState<DutyQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useDutyList({ ...filters, page, pageSize })
  const remove = useDeleteDutys()
  const handover = useDutyHandover()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Duty | null>(null)

  const openForm = (row: Duty | null) => {
    setEditing(row)
    setFormOpen(true)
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
      await startExportJob(() => exportDuties(filters))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onHandover = async (row: Duty) => {
    if (!(await confirm({ description: t('duty.confirmHandover') }))) return
    try {
      await handover.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Duty>[] = [
    {
      key: 'shift',
      title: t('duty.field.shift'),
      mobile: 'title',
    },
    {
      key: 'keeper',
      title: t('duty.field.keeper'),
      mobile: 'sub',
    },
    {
      key: 'handoverAt',
      title: t('duty.field.handoverAt'),
      render: (r) => <span className="num">{fmt(r.handoverAt, i18n.language, true)}</span>,
    },
    {
      key: 'note',
      title: t('duty.field.note'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.note}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('duty.menu')}
        description={t('duty.description')}
        actions={
          <>
            <Can perm="duty:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('duty.action.export')}
              </Button>
            </Can>
            <Can perm="duty:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('duty.action.add')}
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
          placeholder={t('duty.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="duty-list"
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
          <Can perm="duty:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('duty.empty')}
        rowActions={(r) => (
          <>
            <Can perm="duty:edit">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 md:min-h-0"
                aria-label={t('duty.action.handover')}
                disabled={handover.isPending}
                onClick={() => onHandover(r)}
              >
                <ArrowLeftRight aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="duty:edit">
              <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="duty:delete">
              <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <DutyFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
