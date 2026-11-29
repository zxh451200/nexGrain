import { useState } from 'react'
import { CheckCircle2, Download, Pencil, Plus, Trash2 } from 'lucide-react'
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
import {
  exportEmergencies,
  useDeleteEmergencys,
  useEmergencyComplete,
  useEmergencyList,
  type Emergency,
  type EmergencyQuery,
} from './api'
import { EmergencyFormDialog } from './EmergencyFormDialog'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

/** 类型 → 徽标样式：drill=主色 / training=次要色 / 未知=描边 */
const TYPE_VARIANT: Record<string, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  drill: 'default',
  training: 'secondary',
}

export default function EmergencyPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<EmergencyQuery>({})
  const [filters, setFilters] = useState<EmergencyQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useEmergencyList({ ...filters, page, pageSize })
  const remove = useDeleteEmergencys()
  const complete = useEmergencyComplete()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Emergency | null>(null)

  const openForm = (row: Emergency | null) => {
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
      await startExportJob(() => exportEmergencies(filters))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onComplete = async (row: Emergency) => {
    if (!(await confirm({ description: t('emergency.confirmComplete') }))) return
    try {
      await complete.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Emergency>[] = [
    {
      key: 'type',
      title: t('emergency.field.type'),
      render: (r) => (
        <Badge variant={TYPE_VARIANT[r.type] ?? 'outline'}>{t(`emergency.type.${r.type}`, { defaultValue: r.type })}</Badge>
      ),
    },
    {
      key: 'title',
      title: t('emergency.field.title'),
      mobile: 'title',
    },
    {
      key: 'planAt',
      title: t('emergency.field.planAt'),
      render: (r) => <span className="num">{fmt(r.planAt, i18n.language, true)}</span>,
    },
    {
      key: 'actualAt',
      title: t('emergency.field.actualAt'),
      render: (r) => <span className="num">{fmt(r.actualAt, i18n.language, true)}</span>,
    },
    {
      key: 'host',
      title: t('emergency.field.host'),
    },
    {
      key: 'participants',
      title: t('emergency.field.participants'),
      render: (r) => <span className="num">{r.participants}</span>,
    },
    {
      key: 'location',
      title: t('emergency.field.location'),
    },
    {
      key: 'result',
      title: t('emergency.field.result'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.result}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('emergency.menu')}
        description={t('emergency.description')}
        actions={
          <>
            <Can perm="emergency:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('emergency.action.export')}
              </Button>
            </Can>
            <Can perm="emergency:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('emergency.action.add')}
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
          placeholder={t('emergency.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="emergency-list"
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
          <Can perm="emergency:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('emergency.empty')}
        rowActions={(r) => (
          <>
            {r.actualAt ? null : (
              <Can perm="emergency:edit">
                <Button
                  variant="ghost"
                  size="icon"
                  className="min-h-11 md:min-h-0"
                  aria-label={t('emergency.action.complete')}
                  disabled={complete.isPending}
                  onClick={() => onComplete(r)}
                >
                  <CheckCircle2 aria-hidden="true" />
                </Button>
              </Can>
            )}
            <Can perm="emergency:edit">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 md:min-h-0"
                aria-label={t('common.edit')}
                onClick={() => openForm(r)}
              >
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="emergency:delete">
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

      <EmergencyFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
