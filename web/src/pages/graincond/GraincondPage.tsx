import { useState } from 'react'
import { Activity, Pencil, Plus, ShieldCheck, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import {
  useDeleteGrainconds,
  useGraincondCollectors,
  useGraincondList,
  useIngestGraincond,
  type Graincond,
  type GraincondQuery,
} from './api'
import { GraincondFormDialog } from './GraincondFormDialog'
import { GraincondForecast } from './GraincondForecast'
import { GraincondSeries } from './GraincondSeries'
import { DataQualityDialog } from './DataQualityDialog'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function GraincondPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<GraincondQuery>({})
  const [filters, setFilters] = useState<GraincondQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useGraincondList({ ...filters, page, pageSize })
  const remove = useDeleteGrainconds()
  const collectors = useGraincondCollectors()
  const ingest = useIngestGraincond()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Graincond | null>(null)
  const [qaOpen, setQaOpen] = useState(false)

  const collectorList = collectors.data?.collectors ?? []
  const pointCounts = collectors.data?.pointCounts ?? {}

  const openForm = (row: Graincond | null) => {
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

  // 模拟采集（POST /grainconds/ingest）：一次性触发采集并整批落库；P0 来源为模拟器（不接真实设备）。
  const onCollect = async () => {
    try {
      const res = await ingest.mutateAsync(undefined)
      toast.success(t('graincond.action.collectOk', { source: res.source, count: res.collected }))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Graincond>[] = [
    {
      key: 'name',
      title: t('graincond.field.name'),
      mobile: 'title',
    },
    {
      key: 'warehouse',
      title: t('graincond.field.warehouse'),
      mobile: 'sub',
    },
    {
      key: 'metric',
      title: t('graincond.field.metric'),
    },
    {
      key: 'value',
      title: t('graincond.field.value'),
    },
    {
      key: 'unit',
      title: t('graincond.field.unit'),
    },
    {
      key: 'collectedAt',
      title: t('graincond.field.collectedAt'),
      render: (r) => <span className="num">{fmt(r.collectedAt, i18n.language, true)}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('graincond.menu')}
        description={t('graincond.description')}
        actions={
          <>
            <Can perm="graincond:list">
              <Button variant="outline" onClick={() => setQaOpen(true)}>
                <ShieldCheck aria-hidden="true" />
                {t('graincond.dataqa.action')}
              </Button>
            </Can>
            <Can perm="graincond:collect">
              <Button variant="outline" onClick={onCollect} disabled={ingest.isPending}>
                <Activity aria-hidden="true" />
                {t('graincond.action.collect')}
              </Button>
            </Can>
            <Can perm="graincond:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('graincond.action.add')}
              </Button>
            </Can>
          </>
        }
      />

      <div className="flex flex-col gap-1.5 rounded-lg border border-border bg-muted/60 p-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-medium text-foreground">{t('graincond.collectors.title')}</span>
          {collectorList.length ? (
            collectorList.map((c) => (
              <Badge key={c} variant={c === 'simulator' ? 'secondary' : 'info'}>
                {pointCounts[c] ? `${c} · ${pointCounts[c]}` : c}
              </Badge>
            ))
          ) : (
            <span className="text-sm text-muted-foreground">-</span>
          )}
        </div>
        <p className="text-xs text-muted-foreground">{t('graincond.collectors.hint')}</p>
      </div>

      <GraincondSeries />

      <GraincondForecast />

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
          placeholder={t('graincond.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="graincond-list"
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
          <Can perm="graincond:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('graincond.empty')}
        rowActions={(r) => (
          <>
            <Can perm="graincond:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="graincond:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <GraincondFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <DataQualityDialog open={qaOpen} onOpenChange={setQaOpen} rows={data?.list ?? []} />
    </PageContainer>
  )
}
