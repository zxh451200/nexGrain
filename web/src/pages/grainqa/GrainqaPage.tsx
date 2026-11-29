import { useState } from 'react'
import { Eye, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DictSelect } from '@/framework/components/DictSelect'
import { DictTag } from '@/framework/components/DictTag'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useDeleteGrainqas, useGrainqaList, type Grainqa, type GrainqaQuery } from './api'
import { GrainqaDetailDialog } from './GrainqaDetailDialog'
import { GrainqaFormDialog } from './GrainqaFormDialog'
import { GrainqaQaPanel } from './GrainqaQaPanel'

export default function GrainqaPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<GrainqaQuery>({})
  const [filters, setFilters] = useState<GrainqaQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useGrainqaList({ ...filters, page, pageSize })
  const remove = useDeleteGrainqas()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Grainqa | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)
  const [viewing, setViewing] = useState<Grainqa | null>(null)

  const openForm = (row: Grainqa | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openDetail = (row: Grainqa) => {
    setViewing(row)
    setDetailOpen(true)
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

  const columns: Column<Grainqa>[] = [
    {
      key: 'title',
      title: t('grainqa.field.title'),
      mobile: 'title',
    },
    {
      key: 'question',
      title: t('grainqa.field.question'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.question}</span>,
    },
    {
      key: 'answer',
      title: t('grainqa.field.answer'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.answer}</span>,
    },
    {
      key: 'source',
      title: t('grainqa.field.source'),
      mobile: 'sub',
    },
    {
      key: 'status',
      title: t('grainqa.field.status'),
      render: (r) => <DictTag dict="sys_status" value={r.status} />,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('grainqa.menu')}
        description={t('grainqa.description')}
        actions={
          <Can perm="grainqa:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('grainqa.action.add')}
            </Button>
          </Can>
        }
      />

      <GrainqaQaPanel />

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
          placeholder={t('grainqa.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <DictSelect
          className="md:w-36"
          dict="sys_status"
          placeholder={t('grainqa.field.status')}
          value={draft.status as string | undefined}
          onChange={(v) => setDraft((d) => ({ ...d, status: v }))}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="grainqa-list"
        onRowClick={openDetail}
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
          <Can perm="grainqa:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('grainqa.empty')}
        rowActions={(r) => (
          <>
            <Button variant="ghost" size="icon" aria-label={t('grainqa.action.view')} onClick={() => openDetail(r)}>
              <Eye aria-hidden="true" />
            </Button>
            <Can perm="grainqa:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="grainqa:delete">
              <Button
                variant="ghost"
                size="icon"
                className="text-destructive"
                aria-label={t('common.delete')}
                onClick={() => onDelete([r.id])}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <GrainqaFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <GrainqaDetailDialog open={detailOpen} onOpenChange={setDetailOpen} record={viewing} />
    </PageContainer>
  )
}