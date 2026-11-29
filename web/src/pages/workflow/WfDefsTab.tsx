import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Eye, Pencil, Plus, Send, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { EmptyState } from '@/framework/components/EmptyState'
import { FilterBar } from '@/framework/components/FilterBar'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { useDeleteWfDef, useWfDefList, type WfDef, type WfDefQuery } from './api'
import { defStatusVariant, fmtTime } from './display'
import { WfDefDialog } from './WfDefDialog'
import { WfTemplatePicker } from './WfTemplatePicker'

function DefView({ def }: { def: WfDef }) {
  const { t } = useTranslation()
  const nodeName = (key: string) => def.definition.nodes.find((node) => node.key === key)?.name ?? key
  return (
    <div className="flex flex-col gap-4">
      <section>
        <h4 className="mb-2 text-sm font-medium text-foreground">{t('workflow.def.nodes')}</h4>
        <ul className="flex flex-col gap-1.5">
          {def.definition.nodes.map((node) => (
            <li key={node.key} className="flex flex-wrap items-center gap-2 rounded-md border border-border px-2 py-1.5 text-sm">
              <Badge variant="outline">{t(`workflow.def.kind.${node.kind}`)}</Badge>
              <span className="font-medium text-foreground">{node.name || node.key}</span>
              <span className="num text-xs text-muted-foreground">{node.key}</span>
              {node.kind === 'approval' ? (
                <>
                  <Badge variant="secondary">{t(`workflow.def.mode.${node.mode ?? 'any'}`)}</Badge>
                  <span className="num text-xs text-muted-foreground">{(node.approvers ?? []).join(', ') || '-'}</span>
                  {node.escalateTo ? (
                    <span className="text-xs text-muted-foreground">
                      {t('workflow.def.escalateTo')}: {nodeName(node.escalateTo)}
                    </span>
                  ) : null}
                </>
              ) : null}
            </li>
          ))}
        </ul>
      </section>
      <section>
        <h4 className="mb-2 text-sm font-medium text-foreground">{t('workflow.def.edges')}</h4>
        <ul className="flex flex-col gap-1.5">
          {def.definition.edges.map((edge, i) => (
            <li key={`${edge.from}-${edge.to}-${i}`} className="flex flex-wrap items-center gap-2 text-sm">
              <span className="text-foreground">{nodeName(edge.from)}</span>
              <span className="text-muted-foreground">→</span>
              <span className="text-foreground">{nodeName(edge.to)}</span>
              {edge.when ? <span className="num text-xs text-muted-foreground">{edge.when}</span> : null}
            </li>
          ))}
        </ul>
      </section>
    </div>
  )
}

export function WfDefsTab() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<WfDefQuery>({})
  const [filters, setFilters] = useState<WfDefQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useWfDefList({ ...filters, page, pageSize })
  const remove = useDeleteWfDef()
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<WfDef | null>(null)
  const [viewing, setViewing] = useState<WfDef | null>(null)
  const [templateOpen, setTemplateOpen] = useState(false)

  const onDelete = async (id: string) => {
    if (!(await confirm({ destructive: true, description: t('workflow.def.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(id)
      toast.success(t('common.operateSuccess'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.operateFailed'))
    }
  }

  const columns: Column<WfDef>[] = [
    {
      key: 'key',
      title: t('workflow.def.key'),
      mobile: 'title',
      render: (row) => <span className="num text-foreground">{row.key}</span>,
    },
    { key: 'name', title: t('workflow.def.name'), mobile: 'sub' },
    {
      key: 'status',
      title: t('workflow.def.status'),
      render: (row) => <Badge variant={defStatusVariant[row.status]}>{t(`workflow.def.statusMap.${row.status}`)}</Badge>,
    },
    {
      key: 'version',
      title: t('workflow.def.version'),
      align: 'center',
      render: (row) => <span className="num">v{row.version}</span>,
    },
    {
      key: 'updatedAt',
      title: t('common.updatedAt'),
      render: (row) => <span className="text-muted-foreground">{fmtTime(row.updatedAt)}</span>,
    },
  ]

  return (
    <div className="flex flex-col gap-3">
      <FilterBar
        onSearch={() => {
          setFilters(draft)
          setPage(1)
        }}
        onReset={() => {
          setDraft({})
          setFilters({})
          setPage(1)
        }}
      >
        <Input
          className="md:w-56"
          value={String(draft.keyword ?? '')}
          onChange={(e) => setDraft((prev) => ({ ...prev, keyword: e.target.value }))}
          placeholder={t('workflow.searchDef')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="workflow-defs"
        toolbar={
          <div className="flex items-center gap-2">
            <Can perm={['workflow:def:edit', 'workflow:inst:edit']}>
              <Button size="sm" variant="outline" onClick={() => setTemplateOpen(true)}>
                <Send aria-hidden="true" />
                {t('workflow.templateStart')}
              </Button>
            </Can>
            <Can perm="workflow:def:edit">
              <Button
                size="sm"
                onClick={() => {
                  setEditing(null)
                  setFormOpen(true)
                }}
              >
                <Plus aria-hidden="true" />
                {t('workflow.def.add')}
              </Button>
            </Can>
          </div>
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
        emptyText={t('workflow.empty')}
        rowActions={(row) => (
          <>
            <Button variant="ghost" size="icon" aria-label={t('workflow.def.view')} onClick={() => setViewing(row)}>
              <Eye aria-hidden="true" />
            </Button>
            <Can perm="workflow:def:edit">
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
            <Can perm="workflow:def:delete">
              <Button
                variant="ghost"
                size="icon"
                className="text-destructive"
                aria-label={t('common.delete')}
                onClick={() => onDelete(row.id)}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <WfDefDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <WfTemplatePicker open={templateOpen} onOpenChange={setTemplateOpen} />
      <ResponsiveDialog
        open={viewing !== null}
        onOpenChange={(open) => {
          if (!open) setViewing(null)
        }}
        size="lg"
        title={viewing ? viewing.name : t('workflow.def.view')}
        description={viewing ? viewing.key : undefined}
        footer={
          <Button variant="outline" onClick={() => setViewing(null)}>
            {t('common.close')}
          </Button>
        }
      >
        {viewing ? (
          viewing.definition.nodes.length > 0 ? (
            <DefView def={viewing} />
          ) : (
            <EmptyState title={t('workflow.empty')} />
          )
        ) : null}
      </ResponsiveDialog>
    </div>
  )
}
