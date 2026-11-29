import { useState } from 'react'
import { Calculator, Download, History, Pencil, Plus, Trash2 } from 'lucide-react'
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
import { exportStocks, useDeleteStocks, useStockList, type Stock, type StockQuery } from './api'
import { StockFormDialog } from './StockFormDialog'
import { StockLifecycleDialog } from './StockLifecycleDialog'
import { LossSurplusDialog } from './LossSurplusDialog'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function StockPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<StockQuery>({})
  const [filters, setFilters] = useState<StockQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useStockList({ ...filters, page, pageSize })
  const remove = useDeleteStocks()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Stock | null>(null)
  const [lifecycleOpen, setLifecycleOpen] = useState(false)
  const [viewing, setViewing] = useState<Stock | null>(null)
  const [lossOpen, setLossOpen] = useState(false)

  const openForm = (row: Stock | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openLifecycle = (row: Stock) => {
    setViewing(row)
    setLifecycleOpen(true)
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
      await startExportJob(() => exportStocks(filters))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Stock>[] = [
    {
      key: 'warehouse',
      title: t('stock.field.warehouse'),
      mobile: 'title',
    },
    {
      key: 'grainType',
      title: t('stock.field.grainType'),
      mobile: 'sub',
    },
    {
      key: 'quantity',
      title: t('stock.field.quantity'),
    },
    {
      key: 'unit',
      title: t('stock.field.unit'),
    },
    {
      key: 'batchNo',
      title: t('stock.field.batchNo'),
    },
    {
      key: 'inDate',
      title: t('stock.field.inDate'),
      render: (r) => <span className="num">{fmt(r.inDate, i18n.language, false)}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('stock.menu')}
        description={t('stock.description')}
        actions={
          <>
            <Can perm="stock:edit">
              <Button variant="outline" onClick={() => setLossOpen(true)}>
                <Calculator aria-hidden="true" />
                {t('stock.loss.action')}
              </Button>
            </Can>
            <Can perm="stock:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('stock.action.export')}
              </Button>
            </Can>
            <Can perm="stock:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('stock.action.add')}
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
          placeholder={t('stock.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="stock-list"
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
          <Can perm="stock:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('stock.empty')}
        rowActions={(r) => (
          <>
            <Can perm="stock:list">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 md:min-h-0"
                aria-label={t('stock.lifecycle.action')}
                onClick={() => openLifecycle(r)}
              >
                <History aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="stock:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="stock:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <StockFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <StockLifecycleDialog open={lifecycleOpen} onOpenChange={setLifecycleOpen} record={viewing} />
      <LossSurplusDialog open={lossOpen} onOpenChange={setLossOpen} />
    </PageContainer>
  )
}