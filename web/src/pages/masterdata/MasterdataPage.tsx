import { useState } from 'react'
import { Check, Download, Pencil, Plus, Trash2, X, Zap } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { useAsyncJob } from '@/framework/hooks/use-async-job'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { cn } from '@/lib/utils'
import {
  MASTERDATA_STATUSES,
  exportMasterdatas,
  useDeleteMasterdatas,
  useMasterdataAction,
  useMasterdataList,
  type Masterdata,
  type MasterdataQuery,
} from './api'
import { MasterdataFormDialog } from './MasterdataFormDialog'

const KINDS = ['warehouse', 'grain_type', 'position', 'department', 'other'] as const
const KNOWN_STATUS = new Set<string>(MASTERDATA_STATUSES)

/** 状态 → 语义色：草稿=中性，已审批=chart-2，已生效=chart-3，已驳回=destructive。 */
const STATUS_CLASS: Record<string, string> = {
  draft: 'border-border bg-muted text-muted-foreground',
  approved: 'border-chart-2/30 bg-chart-2/10 text-chart-2',
  applied: 'border-chart-3/30 bg-chart-3/10 text-chart-3',
  rejected: 'border-destructive/30 bg-destructive/10 text-destructive',
}
const STATUS_FALLBACK = 'border-border bg-muted text-muted-foreground'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function MasterdataPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<MasterdataQuery>({})
  const [filters, setFilters] = useState<MasterdataQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useMasterdataList({ ...filters, page, pageSize })
  const remove = useDeleteMasterdatas()
  const action = useMasterdataAction()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Masterdata | null>(null)

  const kindLabel = (k: string) => ((KINDS as readonly string[]).includes(k) ? t(`masterdata.kind.${k}`) : k)
  const statusLabel = (s: string) => (KNOWN_STATUS.has(s) ? t(`masterdata.status.${s}`) : s)
  const isDraft = (r: Masterdata) => r.status === '' || r.status === 'draft'

  const openForm = (row: Masterdata | null) => {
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

  const onAction = async (row: Masterdata, act: 'approve' | 'reject' | 'apply') => {
    const key = act === 'approve' ? 'masterdata.confirmApprove' : act === 'reject' ? 'masterdata.confirmReject' : 'masterdata.confirmApply'
    if (!(await confirm({ description: t(key) }))) return
    try {
      await action.mutateAsync({ id: row.id, action: act })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onExport = async () => {
    try {
      await startExportJob(() => exportMasterdatas(filters))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Masterdata>[] = [
    {
      key: 'kind',
      title: t('masterdata.field.kind'),
      render: (r) => (
        <Badge variant="outline" className="border-border bg-muted text-muted-foreground">
          {kindLabel(r.kind)}
        </Badge>
      ),
    },
    {
      key: 'code',
      title: t('masterdata.field.code'),
      mobile: 'title',
    },
    {
      key: 'name',
      title: t('masterdata.field.name'),
      mobile: 'sub',
    },
    {
      key: 'status',
      title: t('masterdata.field.status'),
      render: (r) => (
        <Badge variant="outline" className={cn(STATUS_CLASS[r.status] ?? STATUS_FALLBACK)}>
          {statusLabel(r.status)}
        </Badge>
      ),
    },
    {
      key: 'effectiveAt',
      title: t('masterdata.field.effectiveAt'),
      render: (r) => <span className="num">{fmt(r.effectiveAt, i18n.language, true)}</span>,
    },
    {
      key: 'operator',
      title: t('masterdata.field.operator'),
    },
    {
      key: 'reason',
      title: t('masterdata.field.reason'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.reason}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('masterdata.menu')}
        description={t('masterdata.description')}
        actions={
          <>
            <Can perm="masterdata:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('masterdata.action.export')}
              </Button>
            </Can>
            <Can perm="masterdata:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('masterdata.action.add')}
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
          placeholder={t('masterdata.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="masterdata-list"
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
          <Can perm="masterdata:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('masterdata.empty')}
        rowActions={(r) => (
          <>
            {isDraft(r) ? (
              <>
                <Can perm="masterdata:edit">
                  <Button
                    variant="ghost"
                    size="sm"
                    className="min-h-11 md:min-h-0"
                    disabled={action.isPending}
                    onClick={() => onAction(r, 'approve')}
                  >
                    <Check aria-hidden="true" />
                    {t('masterdata.action.approve')}
                  </Button>
                </Can>
                <Can perm="masterdata:edit">
                  <Button
                    variant="ghost"
                    size="sm"
                    className="min-h-11 text-destructive md:min-h-0"
                    disabled={action.isPending}
                    onClick={() => onAction(r, 'reject')}
                  >
                    <X aria-hidden="true" />
                    {t('masterdata.action.reject')}
                  </Button>
                </Can>
              </>
            ) : null}
            {r.status === 'approved' ? (
              <Can perm="masterdata:edit">
                <Button
                  variant="ghost"
                  size="sm"
                  className="min-h-11 md:min-h-0"
                  disabled={action.isPending}
                  onClick={() => onAction(r, 'apply')}
                >
                  <Zap aria-hidden="true" />
                  {t('masterdata.action.apply')}
                </Button>
              </Can>
            ) : null}
            {isDraft(r) ? (
              <Can perm="masterdata:edit">
                <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
            <Can perm="masterdata:delete">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 text-destructive md:min-h-0"
                aria-label={t('common.delete')}
                onClick={() => onDelete([r.id])}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <MasterdataFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
