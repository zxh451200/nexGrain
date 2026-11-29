import { useState } from 'react'
import { Download, Hash, Pencil, Plus, Power, Trash2 } from 'lucide-react'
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
import { exportBases, useDeleteBases, useBaseList, useSetBaseStatus, type Base, type BaseQuery } from './api'
import { BaseCodeDialog } from './BaseCodeDialog'
import { BaseFormDialog } from './BaseFormDialog'

/** 状态徽标变体（语义 token，不写死色值）。 */
const STATUS_VARIANT: Record<string, 'success' | 'secondary'> = {
  enabled: 'success',
  disabled: 'secondary',
}

/** 状态推进：启用 / 停用互切，与后端 /bases/:id/status 允许的状态集一致（enabled / disabled）。 */
const STATUS_STEP: Record<string, { to: string; actionKey: string; confirmKey: string }> = {
  enabled: { to: 'disabled', actionKey: 'base.action.disable', confirmKey: 'base.confirmDisable' },
  disabled: { to: 'enabled', actionKey: 'base.action.enable', confirmKey: 'base.confirmEnable' },
}

export default function BasePage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<BaseQuery>({})
  const [filters, setFilters] = useState<BaseQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useBaseList({ ...filters, page, pageSize })
  const remove = useDeleteBases()
  const setStatus = useSetBaseStatus()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Base | null>(null)
  const [codeOpen, setCodeOpen] = useState(false)

  const openForm = (row: Base | null) => {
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

  const onSetStatus = async (row: Base) => {
    const step = STATUS_STEP[row.status]
    if (!step) return
    if (!(await confirm({ description: t(step.confirmKey) }))) return
    try {
      await setStatus.mutateAsync({ id: row.id, status: step.to })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const onExport = async () => {
    try {
      await startExportJob(() => exportBases(filters))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const columns: Column<Base>[] = [
    {
      key: 'name',
      title: t('base.field.name'),
      mobile: 'title',
    },
    {
      key: 'zone',
      title: t('base.field.zone'),
      mobile: 'sub',
    },
    {
      key: 'grainType',
      title: t('base.field.grainType'),
    },
    {
      key: 'capacity',
      title: t('base.field.capacity'),
    },
    {
      key: 'status',
      title: t('base.field.status'),
      render: (r) => (
        <Badge variant={STATUS_VARIANT[r.status] ?? 'outline'}>
          {t(`base.status.${r.status}`, { defaultValue: r.status })}
        </Badge>
      ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('base.menu')}
        description={t('base.description')}
        actions={
          <>
            <Can perm="base:list">
              <Button variant="outline" onClick={() => setCodeOpen(true)}>
                <Hash aria-hidden="true" />
                {t('base.code.open')}
              </Button>
            </Can>
            <Can perm="base:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('base.action.export')}
              </Button>
            </Can>
            <Can perm="base:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('base.action.add')}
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
          placeholder={t('base.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="base-list"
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
          <Can perm="base:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('base.empty')}
        rowActions={(r) => {
          const step = STATUS_STEP[r.status]
          return (
            <>
              {step ? (
                <Can perm="base:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t(step.actionKey)} onClick={() => onSetStatus(r)}>
                    <Power aria-hidden="true" />
                  </Button>
                </Can>
              ) : null}
              <Can perm="base:edit">
                <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
              <Can perm="base:delete">
                <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            </>
          )
        }}
      />

      <BaseFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <BaseCodeDialog open={codeOpen} onOpenChange={setCodeOpen} />
    </PageContainer>
  )
}
