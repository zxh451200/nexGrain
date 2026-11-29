import { useState } from 'react'
import { CheckCheck, CheckCircle2, Pencil, Plus, Trash2 } from 'lucide-react'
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
import { useDeleteDoors, useDoorList, useSetDoorStatus, type Door, type DoorQuery } from './api'
import { DoorFormDialog } from './DoorFormDialog'

/** 状态徽标变体（语义 token，不写死色值）。 */
const STATUS_VARIANT: Record<string, 'warning' | 'info' | 'success'> = {
  open: 'warning',
  acked: 'info',
  closed: 'success',
}

/** 处置状态机：open -> acked（确认）-> closed（闭环）；终态 closed 无动作。 */
const DOOR_STEP: Record<string, { to: string; actionKey: string; confirmKey: string }> = {
  open: { to: 'acked', actionKey: 'door.action.ack', confirmKey: 'door.confirmAck' },
  acked: { to: 'closed', actionKey: 'door.action.close', confirmKey: 'door.confirmClose' },
}

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

export default function DoorPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<DoorQuery>({})
  const [filters, setFilters] = useState<DoorQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useDoorList({ ...filters, page, pageSize })
  const remove = useDeleteDoors()
  const setStatus = useSetDoorStatus()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Door | null>(null)

  const openForm = (row: Door | null) => {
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

  const onSetStatus = async (row: Door) => {
    const step = DOOR_STEP[row.status]
    if (!step) return
    if (!(await confirm({ description: t(step.confirmKey) }))) return
    try {
      await setStatus.mutateAsync({ id: row.id, status: step.to })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Door>[] = [
    {
      key: 'warehouse',
      title: t('door.field.warehouse'),
      mobile: 'title',
    },
    {
      key: 'doorNo',
      title: t('door.field.doorNo'),
      mobile: 'sub',
    },
    {
      key: 'eventType',
      title: t('door.field.eventType'),
    },
    {
      key: 'occurredAt',
      title: t('door.field.occurredAt'),
      render: (r) => <span className="num">{fmt(r.occurredAt, i18n.language, true)}</span>,
    },
    {
      key: 'status',
      title: t('door.field.status'),
      render: (r) => (
        <Badge variant={STATUS_VARIANT[r.status] ?? 'outline'}>
          {t(`door.status.${r.status}`, { defaultValue: r.status })}
        </Badge>
      ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('door.menu')}
        description={t('door.description')}
        actions={
          <Can perm="door:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('door.action.add')}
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
          placeholder={t('door.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="door-list"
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
          <Can perm="door:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('door.empty')}
        rowActions={(r) => {
          const step = DOOR_STEP[r.status]
          return (
            <>
              {step ? (
                <Can perm="door:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t(step.actionKey)} onClick={() => onSetStatus(r)}>
                    {step.to === 'acked' ? <CheckCircle2 aria-hidden="true" /> : <CheckCheck aria-hidden="true" />}
                  </Button>
                </Can>
              ) : null}
              <Can perm="door:edit">
                <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
              <Can perm="door:delete">
                <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            </>
          )
        }}
      />

      <DoorFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
