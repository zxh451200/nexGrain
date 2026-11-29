import { useState } from 'react'
import { CheckCheck, CheckCircle2, Pencil, Plus, Siren, Trash2 } from 'lucide-react'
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
import { useDeleteSecuritys, useSecurityList, useSetSecurityStatus, type Security, type SecurityQuery } from './api'
import { SecurityFormDialog } from './SecurityFormDialog'

/** 状态徽标变体（语义 token，不写死色值）。 */
const STATUS_VARIANT: Record<string, 'secondary' | 'destructive' | 'warning' | 'success'> = {
  normal: 'secondary',
  alarm: 'destructive',
  acked: 'warning',
  closed: 'success',
}

/** 处置状态机：normal -> alarm（报警）-> acked（确认）-> closed（闭环）；终态 closed 无动作。 */
const SECURITY_STEP: Record<string, { to: string; actionKey: string; confirmKey: string }> = {
  normal: { to: 'alarm', actionKey: 'security.action.trigger', confirmKey: 'security.confirmTrigger' },
  alarm: { to: 'acked', actionKey: 'security.action.ack', confirmKey: 'security.confirmAck' },
  acked: { to: 'closed', actionKey: 'security.action.close', confirmKey: 'security.confirmClose' },
}

export default function SecurityPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<SecurityQuery>({})
  const [filters, setFilters] = useState<SecurityQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useSecurityList({ ...filters, page, pageSize })
  const remove = useDeleteSecuritys()
  const setStatus = useSetSecurityStatus()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Security | null>(null)

  const openForm = (row: Security | null) => {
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

  const onSetStatus = async (row: Security) => {
    const step = SECURITY_STEP[row.status]
    if (!step) return
    if (!(await confirm({ description: t(step.confirmKey) }))) return
    try {
      await setStatus.mutateAsync({ id: row.id, status: step.to })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Security>[] = [
    {
      key: 'name',
      title: t('security.field.name'),
      mobile: 'title',
    },
    {
      key: 'kind',
      title: t('security.field.kind'),
      mobile: 'sub',
    },
    {
      key: 'location',
      title: t('security.field.location'),
    },
    {
      key: 'status',
      title: t('security.field.status'),
      render: (r) => (
        <Badge variant={STATUS_VARIANT[r.status] ?? 'outline'}>
          {t(`security.status.${r.status}`, { defaultValue: r.status })}
        </Badge>
      ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('security.menu')}
        description={t('security.description')}
        actions={
          <Can perm="security:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('security.action.add')}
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
          placeholder={t('security.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="security-list"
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
          <Can perm="security:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('security.empty')}
        rowActions={(r) => {
          const step = SECURITY_STEP[r.status]
          return (
            <>
              {step ? (
                <Can perm="security:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t(step.actionKey)} onClick={() => onSetStatus(r)}>
                    {step.to === 'alarm' ? <Siren aria-hidden="true" /> : step.to === 'acked' ? <CheckCircle2 aria-hidden="true" /> : <CheckCheck aria-hidden="true" />}
                  </Button>
                </Can>
              ) : null}
              <Can perm="security:edit">
                <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
              <Can perm="security:delete">
                <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            </>
          )
        }}
      />

      <SecurityFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </PageContainer>
  )
}
