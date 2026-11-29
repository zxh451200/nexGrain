import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Check, Pencil, Plus, RotateCcw, Send, Trash2, X } from 'lucide-react'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useDeleteWorkflows, useWorkflowAction, useWorkflowList, type Workflow, type WorkflowQuery } from './api'
import { docStatusVariant, fmtTime } from './display'
import { DocDialog } from './DocDialog'

export function DocsTab() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<WorkflowQuery>({})
  const [filters, setFilters] = useState<WorkflowQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useWorkflowList({ ...filters, page, pageSize })
  const remove = useDeleteWorkflows()
  const submit = useWorkflowAction('submit')
  const approve = useWorkflowAction('approve')
  const reject = useWorkflowAction('reject')
  const withdraw = useWorkflowAction('withdraw')
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Workflow | null>(null)

  const statusLabel = (status: string) => t(`workflow.doc.statusMap.${status}`, { defaultValue: status })

  const run = async (action: 'submit' | 'approve' | 'reject' | 'withdraw', row: Workflow) => {
    const label = t(`workflow.doc.${action}`)
    if (!(await confirm({ description: t('workflow.doc.confirmAction', { action: label }) }))) return
    const mutation = action === 'submit' ? submit : action === 'approve' ? approve : action === 'reject' ? reject : withdraw
    try {
      await mutation.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.operateFailed'))
    }
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((prev) => prev.filter((id) => !ids.includes(id)))
      toast.success(t('common.operateSuccess'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Workflow>[] = [
    { key: 'title', title: t('workflow.doc.field.title'), mobile: 'title' },
    { key: 'bizType', title: t('workflow.doc.field.bizType'), mobile: 'sub' },
    {
      key: 'status',
      title: t('workflow.doc.field.status'),
      render: (row) => <Badge variant={docStatusVariant[row.status] ?? 'secondary'}>{statusLabel(row.status)}</Badge>,
    },
    { key: 'submitter', title: t('workflow.doc.field.submitter') },
    {
      key: 'updatedAt',
      title: t('workflow.doc.field.updatedAt'),
      render: (row) => <span className="text-muted-foreground">{fmtTime(row.updatedAt)}</span>,
    },
  ]

  return (
    <div className="flex flex-col gap-3">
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
          value={String(draft.keyword ?? '')}
          onChange={(e) => setDraft((prev) => ({ ...prev, keyword: e.target.value }))}
          placeholder={t('workflow.searchDoc')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="workflow-docs"
        toolbar={
          <Can perm="workflow:edit">
            <Button
              size="sm"
              onClick={() => {
                setEditing(null)
                setFormOpen(true)
              }}
            >
              <Plus aria-hidden="true" />
              {t('workflow.doc.add')}
            </Button>
          </Can>
        }
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (nextPage, nextSize) => {
            setPage(nextPage)
            setPageSize(nextSize)
          },
        }}
        selection={{ selected, onChange: setSelected }}
        batchActions={(ids) => (
          <Can perm="workflow:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('workflow.empty')}
        rowActions={(row) => (
          <>
            <Can perm="workflow:submit">
              {row.status === 'draft' ? (
                <Button variant="ghost" size="icon" aria-label={t('workflow.doc.submit')} onClick={() => run('submit', row)}>
                  <Send aria-hidden="true" />
                </Button>
              ) : null}
            </Can>
            <Can perm="workflow:approve">
              {row.status === 'pending' ? (
                <Button variant="ghost" size="icon" aria-label={t('workflow.doc.approve')} onClick={() => run('approve', row)}>
                  <Check aria-hidden="true" />
                </Button>
              ) : null}
            </Can>
            <Can perm="workflow:reject">
              {row.status === 'pending' ? (
                <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('workflow.doc.reject')} onClick={() => run('reject', row)}>
                  <X aria-hidden="true" />
                </Button>
              ) : null}
            </Can>
            <Can perm="workflow:edit">
              {row.status === 'pending' ? (
                <Button variant="ghost" size="icon" aria-label={t('workflow.doc.withdraw')} onClick={() => run('withdraw', row)}>
                  <RotateCcw aria-hidden="true" />
                </Button>
              ) : null}
              <Button
                variant="ghost"
                size="icon"
                aria-label={t('common.edit')}
                onClick={() => {
                  setEditing(row)
                  setFormOpen(true)
                }}
              >
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="workflow:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([row.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <DocDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </div>
  )
}
