import { useState } from 'react'
import { Download, Leaf, Pencil, Plus, Trash2, Wallet, Wheat, Zap } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { ChartCard } from '@/framework/components/ChartCard'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { DateRangePicker, type DateRangeValue } from '@/framework/components/DateRangePicker'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { StatCard } from '@/framework/components/StatCard'
import { TrendChart } from '@/framework/components/TrendChart'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useAsyncJob } from '@/framework/hooks/use-async-job'
import { exportEnergies, useDeleteEnergies, useEnergyList, useEnergySummary, type Energy, type EnergyQuery } from './api'
import { EnergyFormDialog } from './EnergyFormDialog'
import { EnergyKindSelect, KIND_ALL } from './EnergyKindSelect'

const KIND_VARIANT: Record<string, 'info' | 'success' | 'warning' | 'secondary' | 'destructive'> = {
  electricity: 'info',
  water: 'success',
  gas: 'warning',
  steam: 'secondary',
  diesel: 'destructive',
}

function fmt(v: string | null, lang: string) {
  if (!v) return '-'
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function EnergyPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<EnergyQuery>({})
  const [range, setRange] = useState<DateRangeValue>({})
  const [filters, setFilters] = useState<EnergyQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Energy | null>(null)
  const { data, isLoading } = useEnergyList({ ...filters, page, pageSize })
  const { data: summary } = useEnergySummary(filters)
  const remove = useDeleteEnergies()
  const { start: startExportJob } = useAsyncJob()

  const openForm = (row: Energy | null) => {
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
      await startExportJob(() => exportEnergies(filters))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const electricity = summary?.totals.find((x) => x.kind === 'electricity')
  const totalCost = (summary?.totals ?? []).reduce((sum, x) => sum + x.cost, 0)

  const columns: Column<Energy>[] = [
    {
      key: 'warehouse',
      title: t('energy.field.warehouse'),
      mobile: 'title',
    },
    {
      key: 'kind',
      title: t('energy.field.kind'),
      mobile: 'sub',
      render: (r) => <Badge variant={KIND_VARIANT[r.kind] ?? 'secondary'}>{t(`energy.kind.${r.kind}`, { defaultValue: r.kind })}</Badge>,
    },
    {
      key: 'meter',
      title: t('energy.field.meter'),
    },
    {
      key: 'value',
      title: t('energy.field.value'),
      render: (r) => (
        <span className="num">
          {r.value} {r.unit}
        </span>
      ),
    },
    {
      key: 'periodStart',
      title: t('energy.field.periodStart'),
      render: (r) => <span className="num">{fmt(r.periodStart, i18n.language)}</span>,
    },
    {
      key: 'periodEnd',
      title: t('energy.field.periodEnd'),
      render: (r) => <span className="num">{fmt(r.periodEnd, i18n.language)}</span>,
    },
    {
      key: 'cost',
      title: t('energy.field.cost'),
      render: (r) => <span className="num">{r.cost === null || r.cost === undefined ? '-' : r.cost}</span>,
    },
    {
      key: 'remark',
      title: t('energy.field.remark'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('energy.menu')}
        description={t('energy.description')}
        actions={
          <>
            <Can perm="energy:list">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('energy.action.export')}
              </Button>
            </Can>
            <Can perm="energy:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('energy.action.add')}
              </Button>
            </Can>
          </>
        }
      />

      <div className="grid grid-cols-2 gap-3 md:gap-4 xl:grid-cols-4">
        <StatCard title={t('energy.stat.co2e')} value={summary?.co2eTotal ?? 0} hint={t('energy.stat.co2eHint')} icon={<Leaf aria-hidden="true" />} />
        <StatCard
          title={t('energy.stat.electricity')}
          value={electricity?.value ?? 0}
          hint={electricity?.unit ?? 'kW·h'}
          icon={<Zap aria-hidden="true" />}
        />
        <StatCard title={t('energy.stat.cost')} value={totalCost} hint={t('energy.stat.costHint')} icon={<Wallet aria-hidden="true" />} />
        {summary && summary.stockAmount > 0 ? (
          <StatCard
            title={t('energy.stat.energyPerStock')}
            value={summary.energyPerStock}
            hint={t('energy.stat.energyPerStockHint')}
            icon={<Wheat aria-hidden="true" />}
          />
        ) : null}
      </div>

      <ChartCard title={t('energy.chart.title')}>
        <TrendChart
          data={summary?.trend ?? []}
          xKey="period"
          type="area"
          series={[
            { key: 'value', label: t('energy.chart.value') },
            { key: 'co2e', label: t('energy.chart.co2e') },
          ]}
        />
      </ChartCard>

      <FilterBar
        onSearch={() => {
          setFilters({ ...draft, from: range.from, to: range.to })
          setPage(1)
          setSelected([])
        }}
        onReset={() => {
          setDraft({})
          setRange({})
          setFilters({})
          setPage(1)
          setSelected([])
        }}
      >
        <Input
          className="md:w-56"
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('energy.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <EnergyKindSelect
          className="md:w-40"
          withAll
          value={draft.kind ?? KIND_ALL}
          onChange={(v) => setDraft((d) => ({ ...d, kind: v === KIND_ALL ? undefined : v }))}
          placeholder={t('energy.field.kind')}
        />
        <Input
          className="md:w-40"
          value={draft.warehouse ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, warehouse: e.target.value }))}
          placeholder={t('energy.filter.warehousePlaceholder')}
          aria-label={t('energy.filter.warehouse')}
        />
        <div className="w-full md:w-64">
          <DateRangePicker value={range} onChange={(v) => setRange({ from: v.from, to: v.to })} placeholder={t('energy.filter.dateRange')} />
        </div>
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="energy-list"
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
          <Can perm="energy:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('energy.empty')}
        rowActions={(r) => (
          <>
            <Can perm="energy:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="energy:delete">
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

      <p className="text-xs text-muted-foreground">{t('energy.carbonNote')}</p>

      <EnergyFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
