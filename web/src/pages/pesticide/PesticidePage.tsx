import { useState } from 'react'
import { ArrowRightLeft, Download, Pencil, Plus, ScrollText, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { useAsyncJob } from '@/framework/hooks/use-async-job'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { exportPesticides, useDeletePesticides, usePesticideLedger, usePesticideList, type Ledger, type Pesticide, type PesticideQuery } from './api'
import { PesticideFlowDialog } from './PesticideFlowDialog'
import { PesticideFormDialog } from './PesticideFormDialog'

const STATE_VARIANT: Record<string, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  in_stock: 'secondary',
  issued: 'default',
  scrapped: 'destructive',
}

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function PesticidePage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<PesticideQuery>({})
  const [filters, setFilters] = useState<PesticideQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = usePesticideList({ ...filters, page, pageSize })
  const remove = useDeletePesticides()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Pesticide | null>(null)
  const [flowOpen, setFlowOpen] = useState(false)
  const [flowing, setFlowing] = useState<Pesticide | null>(null)
  const [ledgerOpen, setLedgerOpen] = useState(false)
  const [ledgerFor, setLedgerFor] = useState<Pesticide | null>(null)

  const openForm = (row: Pesticide | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openFlow = (row: Pesticide) => {
    setFlowing(row)
    setFlowOpen(true)
  }

  const openLedger = (row: Pesticide) => {
    setLedgerFor(row)
    setLedgerOpen(true)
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
      await startExportJob(() => exportPesticides(filters))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const columns: Column<Pesticide>[] = [
    {
      key: 'name',
      title: t('pesticide.field.name'),
      mobile: 'title',
    },
    {
      key: 'batchNo',
      title: t('pesticide.field.batchNo'),
      mobile: 'sub',
    },
    {
      key: 'quantity',
      title: t('pesticide.field.quantity'),
    },
    {
      key: 'unit',
      title: t('pesticide.field.unit'),
    },
    {
      key: 'action',
      title: t('pesticide.field.action'),
      render: (r) => (
        <Badge variant={STATE_VARIANT[r.action] ?? 'outline'}>
          {t(`pesticide.state.${r.action}`, { defaultValue: r.action })}
        </Badge>
      ),
    },
    {
      key: 'occurredAt',
      title: t('pesticide.field.occurredAt'),
      render: (r) => <span className="num">{fmt(r.occurredAt, i18n.language, true)}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('pesticide.menu')}
        description={t('pesticide.description')}
        actions={
          <>
            <Can perm="pesticide:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('pesticide.action.export')}
              </Button>
            </Can>
            <Can perm="pesticide:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('pesticide.action.add')}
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
          placeholder={t('pesticide.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="pesticide-list"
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
          <Can perm="pesticide:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('pesticide.empty')}
        rowActions={(r) => (
          <>
            <Can perm="pesticide:list">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 md:min-h-0"
                aria-label={t('pesticide.action.ledger')}
                onClick={() => openLedger(r)}
              >
                <ScrollText aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="pesticide:edit">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 md:min-h-0"
                aria-label={t('pesticide.action.flow')}
                onClick={() => openFlow(r)}
              >
                <ArrowRightLeft aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="pesticide:edit">
              <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="pesticide:delete">
              <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <PesticideFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <PesticideFlowDialog open={flowOpen} onOpenChange={setFlowOpen} record={flowing} />
      <PesticideLedgerDialog open={ledgerOpen} onOpenChange={setLedgerOpen} record={ledgerFor} />
    </PageContainer>
  )
}

/** 只读流转台账弹窗：按发生时间展示某药剂的每一次流转（动作 / 状态变化 / 双人复核）。 */
function PesticideLedgerDialog({
  open,
  onOpenChange,
  record,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  record: Pesticide | null
}) {
  const { t, i18n } = useTranslation()
  const { data, isLoading } = usePesticideLedger(open ? record?.id : null)

  const columns: Column<Ledger>[] = [
    {
      key: 'occurredAt',
      title: t('pesticide.ledger.occurredAt'),
      mobile: 'title',
      render: (r) => <span className="num">{fmt(r.occurredAt, i18n.language, true)}</span>,
    },
    {
      key: 'action',
      title: t('pesticide.ledger.action'),
      mobile: 'sub',
      render: (r) => t(`pesticide.flow.${r.action}`, { defaultValue: r.action }),
    },
    {
      key: 'fromState',
      title: t('pesticide.ledger.fromState'),
      render: (r) => t(`pesticide.state.${r.fromState}`, { defaultValue: r.fromState }),
    },
    {
      key: 'toState',
      title: t('pesticide.ledger.toState'),
      render: (r) => t(`pesticide.state.${r.toState}`, { defaultValue: r.toState }),
    },
    {
      key: 'submitter',
      title: t('pesticide.ledger.submitter'),
      render: (r) => r.submitter || '-',
    },
    {
      key: 'reviewer',
      title: t('pesticide.ledger.reviewer'),
      render: (r) => r.reviewer || '-',
    },
    {
      key: 'approved',
      title: t('pesticide.ledger.approved'),
      render: (r) => (
        <Badge variant={r.approved ? 'default' : 'outline'}>
          {t(r.approved ? 'pesticide.ledger.yes' : 'pesticide.ledger.no')}
        </Badge>
      ),
    },
  ]

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={t('pesticide.ledger.title')}
      description={record?.name}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      <DataTable
        columns={columns}
        data={data?.items ?? []}
        rowKey="id"
        loading={isLoading}
        pagination={false}
        emptyText={t('pesticide.ledger.empty')}
      />
    </ResponsiveDialog>
  )
}
