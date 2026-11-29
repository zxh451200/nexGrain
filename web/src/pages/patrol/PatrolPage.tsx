import { useState } from 'react'
import { CheckCircle2, Eye, Pencil, Play, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/framework/ui/card'
import { Input } from '@/framework/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import {
  PATROL_STATUSES,
  useDeletePatrols,
  usePatrolList,
  usePatrolTemplates,
  useStartPatrol,
  type Patrol,
  type PatrolQuery,
} from './api'
import { STATUS_VARIANT } from './meta'
import { PatrolDetailDialog } from './PatrolDetailDialog'
import { PatrolFinishDialog } from './PatrolFinishDialog'
import { PatrolFormDialog } from './PatrolFormDialog'

const STATUS_ALL = 'all'

function fmt(v: string | null, lang: string) {
  if (!v) return '-'
  const d = new Date(v.length === 10 ? `${v}T00:00:00` : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(d)
}

export default function PatrolPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<PatrolQuery>({})
  const [filters, setFilters] = useState<PatrolQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = usePatrolList({ ...filters, page, pageSize })
  const templates = usePatrolTemplates()
  const remove = useDeletePatrols()
  const start = useStartPatrol()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Patrol | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)
  const [viewing, setViewing] = useState<Patrol | null>(null)
  const [finishOpen, setFinishOpen] = useState(false)
  const [finishing, setFinishing] = useState<Patrol | null>(null)

  const openForm = (row: Patrol | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openDetail = (row: Patrol) => {
    setViewing(row)
    setDetailOpen(true)
  }

  const openFinish = (row: Patrol) => {
    setFinishing(row)
    setFinishOpen(true)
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

  const onStart = async (row: Patrol) => {
    try {
      await start.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Patrol>[] = [
    {
      key: 'warehouse',
      title: t('patrol.field.warehouse'),
      mobile: 'title',
    },
    {
      key: 'route',
      title: t('patrol.field.route'),
      mobile: 'sub',
    },
    {
      key: 'assignee',
      title: t('patrol.field.assignee'),
    },
    {
      key: 'status',
      title: t('patrol.field.status'),
      render: (r) => <Badge variant={STATUS_VARIANT[r.status] ?? 'secondary'}>{t(`patrol.status.${r.status}`, { defaultValue: r.status })}</Badge>,
    },
    {
      key: 'scheduledAt',
      title: t('patrol.field.scheduledAt'),
      render: (r) => <span className="num">{fmt(r.scheduledAt, i18n.language)}</span>,
    },
    {
      key: 'startedAt',
      title: t('patrol.field.startedAt'),
      mobile: 'hidden',
      render: (r) => <span className="num">{fmt(r.startedAt, i18n.language)}</span>,
    },
    {
      key: 'finishedAt',
      title: t('patrol.field.finishedAt'),
      mobile: 'hidden',
      render: (r) => <span className="num">{fmt(r.finishedAt, i18n.language)}</span>,
    },
    {
      key: 'findings',
      title: t('patrol.field.findings'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.findings}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('patrol.menu')} description={t('patrol.description')} />

      <Tabs defaultValue="tasks" className="flex flex-col gap-4">
        <TabsList>
          <TabsTrigger value="tasks">{t('patrol.tab.tasks')}</TabsTrigger>
          <TabsTrigger value="templates">{t('patrol.tab.templates')}</TabsTrigger>
        </TabsList>

        <TabsContent value="tasks" className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <Can perm="patrol:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('patrol.action.add')}
              </Button>
            </Can>
          </div>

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
              placeholder={t('patrol.searchPlaceholder')}
              aria-label={t('common.keyword')}
            />
            <Select
              value={draft.status ?? STATUS_ALL}
              onValueChange={(v) => setDraft((d) => ({ ...d, status: v === STATUS_ALL ? undefined : v }))}
            >
              <SelectTrigger className="md:w-40" aria-label={t('patrol.field.status')}>
                <SelectValue placeholder={t('patrol.field.status')} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={STATUS_ALL}>{t('patrol.status.all')}</SelectItem>
                {PATROL_STATUSES.map((s) => (
                  <SelectItem key={s} value={s}>
                    {t(`patrol.status.${s}`)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </FilterBar>

          <DataTable
            columns={columns}
            data={data?.list ?? []}
            rowKey="id"
            loading={isLoading}
            columnSettingsKey="patrol-list"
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
              <Can perm="patrol:delete">
                <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
                  <Trash2 aria-hidden="true" />
                  {t('common.delete')}
                </Button>
              </Can>
            )}
            emptyText={t('patrol.empty')}
            rowActions={(r) => (
              <>
                {r.status === 'pending' ? (
                  <Can perm="patrol:edit">
                    <Button
                      variant="ghost"
                      size="icon"
                      className="min-h-11 md:min-h-0"
                      aria-label={t('patrol.action.start')}
                      onClick={() => onStart(r)}
                    >
                      <Play aria-hidden="true" />
                    </Button>
                  </Can>
                ) : null}
                {r.status !== 'done' ? (
                  <Can perm="patrol:edit">
                    <Button
                      variant="ghost"
                      size="icon"
                      className="min-h-11 md:min-h-0"
                      aria-label={t('patrol.action.finish')}
                      onClick={() => openFinish(r)}
                    >
                      <CheckCircle2 aria-hidden="true" />
                    </Button>
                  </Can>
                ) : null}
                <Button
                  variant="ghost"
                  size="icon"
                  className="min-h-11 md:min-h-0"
                  aria-label={t('patrol.action.detail')}
                  onClick={() => openDetail(r)}
                >
                  <Eye aria-hidden="true" />
                </Button>
                <Can perm="patrol:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                    <Pencil aria-hidden="true" />
                  </Button>
                </Can>
                <Can perm="patrol:delete">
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
        </TabsContent>

        <TabsContent value="templates" className="flex flex-col gap-4">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
            {(templates.data ?? []).map((tp) => (
              <Card key={tp.point}>
                <CardHeader className="p-4 md:p-6">
                  <CardTitle className="text-base font-medium">{tp.point}</CardTitle>
                </CardHeader>
                <CardContent className="flex flex-wrap gap-2 p-4 pt-0 md:p-6 md:pt-0">
                  {tp.items.map((name) => (
                    <Badge key={name} variant="secondary">
                      {name}
                    </Badge>
                  ))}
                </CardContent>
              </Card>
            ))}
          </div>
        </TabsContent>
      </Tabs>

      <PatrolFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <PatrolDetailDialog open={detailOpen} onOpenChange={setDetailOpen} record={viewing} />
      <PatrolFinishDialog open={finishOpen} onOpenChange={setFinishOpen} record={finishing} />
    </PageContainer>
  )
}
