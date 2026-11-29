import { useState } from 'react'
import { CheckCircle2, Pencil, Plus, Trash2, XCircle } from 'lucide-react'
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
import { useDeleteVideoais, useSetVideoaiStatus, useVideoaiList, type Videoai, type VideoaiQuery } from './api'
import { VideoaiFormDialog } from './VideoaiFormDialog'

/** 状态徽标变体（语义 token，不写死色值）。 */
const STATUS_VARIANT: Record<string, 'warning' | 'success' | 'secondary'> = {
  pending: 'warning',
  confirmed: 'success',
  ignored: 'secondary',
}

/** 处置动作：pending 可确认或忽略，confirmed / ignored 为终态。 */
const VIDEOAI_ACTIONS: Record<string, { to: string; actionKey: string; confirmKey: string }[]> = {
  pending: [
    { to: 'confirmed', actionKey: 'videoai.action.accept', confirmKey: 'videoai.confirmAccept' },
    { to: 'ignored', actionKey: 'videoai.action.ignore', confirmKey: 'videoai.confirmIgnore' },
  ],
}

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function VideoaiPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<VideoaiQuery>({})
  const [filters, setFilters] = useState<VideoaiQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useVideoaiList({ ...filters, page, pageSize })
  const remove = useDeleteVideoais()
  const setStatus = useSetVideoaiStatus()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Videoai | null>(null)

  const openForm = (row: Videoai | null) => {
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

  const onSetStatus = async (row: Videoai, step: { to: string; confirmKey: string }) => {
    if (!(await confirm({ description: t(step.confirmKey) }))) return
    try {
      await setStatus.mutateAsync({ id: row.id, status: step.to })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Videoai>[] = [
    {
      key: 'channel',
      title: t('videoai.field.channel'),
      mobile: 'title',
    },
    {
      key: 'behavior',
      title: t('videoai.field.behavior'),
      mobile: 'sub',
    },
    {
      key: 'level',
      title: t('videoai.field.level'),
    },
    {
      key: 'occurredAt',
      title: t('videoai.field.occurredAt'),
      render: (r) => <span className="num">{fmt(r.occurredAt, i18n.language, true)}</span>,
    },
    {
      key: 'status',
      title: t('videoai.field.status'),
      render: (r) => (
        <Badge variant={STATUS_VARIANT[r.status] ?? 'outline'}>
          {t(`videoai.status.${r.status}`, { defaultValue: r.status })}
        </Badge>
      ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('videoai.menu')}
        description={t('videoai.description')}
        actions={
          <Can perm="videoai:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('videoai.action.add')}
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
          placeholder={t('videoai.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="videoai-list"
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
          <Can perm="videoai:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('videoai.empty')}
        rowActions={(r) => {
          const actions = VIDEOAI_ACTIONS[r.status] ?? []
          return (
            <>
              {actions.map((step) => (
                <Can key={step.to} perm="videoai:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t(step.actionKey)} onClick={() => onSetStatus(r, step)}>
                    {step.to === 'confirmed' ? <CheckCircle2 aria-hidden="true" /> : <XCircle aria-hidden="true" />}
                  </Button>
                </Can>
              ))}
              <Can perm="videoai:edit">
                <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
              <Can perm="videoai:delete">
                <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            </>
          )
        }}
      />

      <VideoaiFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
