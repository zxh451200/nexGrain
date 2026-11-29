import { useState } from 'react'
import { Pencil, Plus, Send, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import { useControlList, useDeleteControls, useIssueControl, type Control, type ControlQuery } from './api'
import { ControlFormDialog } from './ControlFormDialog'
import { TasksPanel } from './TasksPanel'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

/** 控制台账：现有指令的增删改查 + 下达指令（下达后自动入队一条下发任务）。 */
function ControlLedger() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<ControlQuery>({})
  const [filters, setFilters] = useState<ControlQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useControlList({ ...filters, page, pageSize })
  const remove = useDeleteControls()
  const issue = useIssueControl()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Control | null>(null)

  const openForm = (row: Control | null) => {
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

  // 下达指令：先确认，再登记控制指令并自动入队一条 pending 下发任务；成功后刷新台账与下发任务列表（同一 queryKey）。
  const onIssue = async (r: Control) => {
    if (!(await confirm({ title: t('control.action.issue'), description: t('control.action.issueConfirm'), confirmText: t('control.action.issue') }))) return
    try {
      await issue.mutateAsync(r.id)
      toast.success(t('control.action.issueOk'))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Control>[] = [
    {
      key: 'name',
      title: t('control.field.name'),
      mobile: 'title',
    },
    {
      key: 'kind',
      title: t('control.field.kind'),
      mobile: 'sub',
    },
    {
      key: 'warehouse',
      title: t('control.field.warehouse'),
    },
    {
      key: 'action',
      title: t('control.field.action'),
    },
    {
      key: 'status',
      title: t('control.field.status'),
    },
    {
      key: 'decision',
      title: t('control.field.decision'),
    },
    {
      key: 'decidedAt',
      title: t('control.field.decidedAt'),
      render: (r) => <span className="num">{fmt(r.decidedAt, i18n.language, true)}</span>,
    },
  ]

  return (
    <>
      <PageHeader
        title={t('control.menu')}
        description={t('control.description')}
        actions={
          <Can perm="control:edit">
            <Button onClick={() => openForm(null)}>
              <Plus aria-hidden="true" />
              {t('control.action.add')}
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
          placeholder={t('control.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="control-list"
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
          <Can perm="control:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('control.empty')}
        rowActions={(r) => (
          <>
            <Can perm="control:edit">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 min-w-11 md:min-h-0 md:min-w-0"
                aria-label={t('control.action.issue')}
                disabled={issue.isPending}
                onClick={() => onIssue(r)}
              >
                <Send aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="control:edit">
              <Button variant="ghost" size="icon" className="min-h-11 min-w-11 md:min-h-0 md:min-w-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="control:delete">
              <Button variant="ghost" size="icon" className="min-h-11 min-w-11 text-destructive md:min-h-0 md:min-w-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <ControlFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </>
  )
}

export default function ControlPage() {
  const { t } = useTranslation()
  return (
    <PageContainer>
      <Tabs defaultValue="ledger" className="flex flex-col gap-3 md:gap-5">
        <TabsList className="w-full flex-wrap overflow-visible sm:w-fit">
          <TabsTrigger value="ledger" className="flex-1 sm:flex-none">
            {t('control.tab.ledger')}
          </TabsTrigger>
          <TabsTrigger value="tasks" className="flex-1 sm:flex-none">
            {t('control.tab.tasks')}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="ledger" className="flex flex-col gap-3 md:gap-5">
          <ControlLedger />
        </TabsContent>
        <TabsContent value="tasks" className="flex flex-col gap-3 md:gap-5">
          <TasksPanel />
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}
