import { useState } from 'react'
import { Eye, Library as LibraryIcon, Pencil, Plus, RefreshCw, Trash2 } from 'lucide-react'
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
import { useDeleteKbs, useKbList, useReindex, useSeedStandards, type Kb, type KbQuery } from './api'
import { KbAskPanel } from './KbAskPanel'
import { KbDetailDialog } from './KbDetailDialog'
import { KbFormDialog } from './KbFormDialog'

export default function KbPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<KbQuery>({})
  const [filters, setFilters] = useState<KbQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useKbList({ ...filters, page, pageSize })
  const remove = useDeleteKbs()
  const reindex = useReindex()
  const seed = useSeedStandards()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Kb | null>(null)
  const [detailOpen, setDetailOpen] = useState(false)
  const [viewing, setViewing] = useState<Kb | null>(null)

  const openForm = (row: Kb | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openDetail = (row: Kb) => {
    setViewing(row)
    setDetailOpen(true)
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

  const onReindex = async (docId?: string) => {
    if (!docId && !(await confirm({ description: t('kb.reindex.confirm') }))) return
    try {
      const res = await reindex.mutateAsync(docId)
      toast.success(t('kb.reindex.done', { n: res.chunks }))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const onSeed = async () => {
    if (!(await confirm({ description: t('kb.seed.confirm') }))) return
    try {
      const res = await seed.mutateAsync()
      if (res.created > 0) toast.success(t('kb.seed.done', { n: res.created }))
      else toast.info(t('kb.seed.none'))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const columns: Column<Kb>[] = [
    {
      key: 'title',
      title: t('kb.field.title'),
      mobile: 'title',
    },
    {
      key: 'category',
      title: t('kb.field.category'),
      mobile: 'sub',
    },
    {
      key: 'content',
      title: t('kb.field.content'),
      mobile: 'hidden',
      render: (r) => <span className="line-clamp-2 max-w-sm">{r.content}</span>,
    },
    {
      key: 'tags',
      title: t('kb.field.tags'),
    },
    {
      key: 'status',
      title: t('kb.field.status'),
    },
  ]

  return (
    <PageContainer>
      <PageHeader title={t('kb.menu')} description={t('kb.description')} />

      <Tabs defaultValue="docs" className="flex flex-col gap-4">
        <TabsList>
          <TabsTrigger value="docs">{t('kb.tab.docs')}</TabsTrigger>
          <TabsTrigger value="ask">{t('kb.tab.ask')}</TabsTrigger>
        </TabsList>

        <TabsContent value="docs" className="flex flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2">
            <Can perm="kb:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('kb.action.add')}
              </Button>
            </Can>
            <Can perm="kb:edit">
              <Button variant="outline" disabled={reindex.isPending} onClick={() => onReindex()}>
                <RefreshCw aria-hidden="true" />
                {t('kb.action.rebuild')}
              </Button>
            </Can>
            <Can perm="kb:edit">
              <Button variant="outline" disabled={seed.isPending} onClick={onSeed}>
                <LibraryIcon aria-hidden="true" />
                {t('kb.action.seed')}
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
              placeholder={t('kb.searchPlaceholder')}
              aria-label={t('common.keyword')}
            />
          </FilterBar>

          <DataTable
            columns={columns}
            data={data?.list ?? []}
            rowKey="id"
            loading={isLoading}
            columnSettingsKey="kb-list"
            onRowClick={openDetail}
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
              <Can perm="kb:delete">
                <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
                  <Trash2 aria-hidden="true" />
                  {t('common.delete')}
                </Button>
              </Can>
            )}
            emptyText={t('kb.empty')}
            rowActions={(r) => (
              <>
                <Can perm="kb:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('kb.action.view')} onClick={() => openDetail(r)}>
                    <Eye aria-hidden="true" />
                  </Button>
                </Can>
                <Can perm="kb:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('kb.action.reindex')} onClick={() => onReindex(r.id)}>
                    <RefreshCw aria-hidden="true" />
                  </Button>
                </Can>
                <Can perm="kb:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                    <Pencil aria-hidden="true" />
                  </Button>
                </Can>
                <Can perm="kb:delete">
                  <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                    <Trash2 aria-hidden="true" />
                  </Button>
                </Can>
              </>
            )}
          />
        </TabsContent>

        <TabsContent value="ask">
          <KbAskPanel />
        </TabsContent>
      </Tabs>

      <KbFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <KbDetailDialog open={detailOpen} onOpenChange={setDetailOpen} record={viewing} />
    </PageContainer>
  )
}