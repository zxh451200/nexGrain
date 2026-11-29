import { useState } from 'react'
import { Pencil, Plus, Scale, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useDeleteQuantitys, useQuantityList, type Quantity, type QuantityQuery } from './api'
import { QuantityCheckDialog } from './QuantityCheckDialog'
import { QuantityFormDialog } from './QuantityFormDialog'
import { QuantityStatusBadge } from './QuantityStatusBadge'

export default function QuantityPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<QuantityQuery>({})
  const [filters, setFilters] = useState<QuantityQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useQuantityList({ ...filters, page, pageSize })
  const remove = useDeleteQuantitys()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Quantity | null>(null)
  const [checkOpen, setCheckOpen] = useState(false)
  const [checking, setChecking] = useState<Quantity | null>(null)

  const openForm = (row: Quantity | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openCheck = (row: Quantity) => {
    setChecking(row)
    setCheckOpen(true)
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

  const columns: Column<Quantity>[] = [
    {
      key: 'warehouse',
      title: t('quantity.field.warehouse'),
      mobile: 'title',
    },
    {
      key: 'bookQty',
      title: t('quantity.field.bookQty'),
    },
    {
      key: 'measuredQty',
      title: t('quantity.field.measuredQty'),
    },
    {
      key: 'deviation',
      title: t('quantity.field.deviation'),
    },
    {
      key: 'status',
      title: t('quantity.field.status'),
      mobile: 'sub',
      render: (r) => <QuantityStatusBadge value={r.status} />,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('quantity.menu')}
        description={t('quantity.description')}
        actions={
          <Can perm="quantity:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('quantity.action.add')}
            </Button>
          </Can>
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
          placeholder={t('quantity.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="quantity-list"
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
          <Can perm="quantity:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('quantity.empty')}
        rowActions={(r) => (
          <>
            <Can perm="quantity:check">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 md:min-h-0"
                aria-label={t('quantity.check.action')}
                onClick={() => openCheck(r)}
              >
                <Scale aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="quantity:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="quantity:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <QuantityFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <QuantityCheckDialog open={checkOpen} onOpenChange={setCheckOpen} record={checking} />
    </PageContainer>
  )
}