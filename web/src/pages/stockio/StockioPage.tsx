import { useState } from 'react'
import { Ban, CheckCircle2, Pencil, Plus, Trash2 } from 'lucide-react'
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
  useDeleteStockios,
  useStockioCancel,
  useStockioConfirm,
  useStockioList,
  type Stockio,
  type StockioQuery,
} from './api'
import { StockioFormDialog } from './StockioFormDialog'

type BadgeVariant = 'default' | 'secondary' | 'destructive' | 'success' | 'warning' | 'info' | 'outline'

/** 单据类型 → 徽标样式：入库=主色 / 出库=次要色 / 轮换=信息 / 倒仓=警告 */
const KIND_VARIANT: Record<string, BadgeVariant> = {
  in: 'default',
  out: 'secondary',
  rotate: 'info',
  transfer: 'warning',
}

/** 状态 → 徽标样式：草稿=次要色 / 已完成=成功 / 已作废=描边 */
const STATUS_VARIANT: Record<string, BadgeVariant> = {
  draft: 'secondary',
  done: 'success',
  canceled: 'outline',
}

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function StockioPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<StockioQuery>({})
  const [filters, setFilters] = useState<StockioQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useStockioList({ ...filters, page, pageSize })
  const remove = useDeleteStockios()
  const doConfirm = useStockioConfirm()
  const doCancel = useStockioCancel()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Stockio | null>(null)

  const openForm = (row: Stockio | null) => {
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

  const onConfirmFlow = async (row: Stockio) => {
    if (!(await confirm({ description: t('stockio.confirmConfirm') }))) return
    try {
      await doConfirm.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onCancelFlow = async (row: Stockio) => {
    if (!(await confirm({ destructive: true, description: t('stockio.confirmCancel') }))) return
    try {
      await doCancel.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Stockio>[] = [
    {
      key: 'warehouse',
      title: t('stockio.field.warehouse'),
      mobile: 'title',
    },
    {
      key: 'variety',
      title: t('stockio.field.variety'),
      mobile: 'sub',
    },
    {
      key: 'kind',
      title: t('stockio.field.kind'),
      render: (r) => (
        <Badge variant={KIND_VARIANT[r.kind] ?? 'outline'}>{t(`stockio.kind.${r.kind}`, { defaultValue: r.kind })}</Badge>
      ),
    },
    {
      key: 'qty',
      title: t('stockio.field.qty'),
      render: (r) => <span className="num">{r.qty}</span>,
    },
    {
      key: 'unit',
      title: t('stockio.field.unit'),
    },
    {
      key: 'docNo',
      title: t('stockio.field.docNo'),
    },
    {
      key: 'counterparty',
      title: t('stockio.field.counterparty'),
      mobile: 'hidden',
    },
    {
      key: 'planAt',
      title: t('stockio.field.planAt'),
      render: (r) => <span className="num">{fmt(r.planAt, i18n.language, true)}</span>,
    },
    {
      key: 'occurredAt',
      title: t('stockio.field.occurredAt'),
      render: (r) => <span className="num">{fmt(r.occurredAt, i18n.language, true)}</span>,
    },
    {
      key: 'status',
      title: t('stockio.field.status'),
      render: (r) => (
        <Badge variant={STATUS_VARIANT[r.status] ?? 'outline'}>{t(`stockio.status.${r.status}`, { defaultValue: r.status })}</Badge>
      ),
    },
    {
      key: 'operator',
      title: t('stockio.field.operator'),
    },
    {
      key: 'remark',
      title: t('stockio.field.remark'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.remark}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('stockio.menu')}
        description={t('stockio.description')}
        actions={
          <Can perm="stockio:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('stockio.action.add')}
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
          placeholder={t('stockio.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="stockio-list"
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
          <Can perm="stockio:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('stockio.empty')}
        rowActions={(r) => (
          <>
            {r.status === 'draft' && (
              <Can perm="stockio:edit">
                <Button variant="ghost" size="icon" aria-label={t('stockio.action.confirm')} onClick={() => onConfirmFlow(r)}>
                  <CheckCircle2 aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  className="text-destructive"
                  aria-label={t('stockio.action.cancel')}
                  onClick={() => onCancelFlow(r)}
                >
                  <Ban aria-hidden="true" />
                </Button>
              </Can>
            )}
            <Can perm="stockio:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="stockio:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <StockioFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
