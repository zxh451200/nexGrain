import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Eye, Pencil, Plus, Send, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import {
  useDeleteWfDefs,
  useWfDefList,
  useWfInstList,
  type WfDef,
  type WfDefQuery,
  type WfDefStatus,
  type WfInst,
  type WfInstQuery,
  type WfInstStatus,
} from './api'
import { WfDefFormDialog } from './WfDefFormDialog'
import { WfGraphPreview } from './WfGraphPreview'
import { WfInstCreateDialog } from './WfInstCreateDialog'
import { WfInstDetailDialog } from './WfInstDetailDialog'

const defStatusVariant: Record<WfDefStatus, 'success' | 'warning' | 'secondary'> = {
  published: 'success',
  draft: 'warning',
  disabled: 'secondary',
}

const instStatusVariant: Record<WfInstStatus, 'info' | 'success' | 'destructive' | 'secondary'> = {
  running: 'info',
  approved: 'success',
  rejected: 'destructive',
  cancelled: 'secondary',
}

const INST_STATUSES: WfInstStatus[] = ['running', 'approved', 'rejected', 'cancelled']

const fmtTime = (value?: string) => (value ? new Date(value).toLocaleString() : '-')

function WfDefTab() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<WfDefQuery>({})
  const [filters, setFilters] = useState<WfDefQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useWfDefList({ ...filters, page, pageSize })
  const remove = useDeleteWfDefs()
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<WfDef | null>(null)
  const [preview, setPreview] = useState<WfDef | null>(null)

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      toast.success(t('common.operateSuccess'))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const columns: Column<WfDef>[] = [
    {
      key: 'key',
      title: t('wfdesign.def.field.key'),
      mobile: 'title',
      render: (r) => <span className="num text-foreground">{r.key}</span>,
    },
    { key: 'name', title: t('wfdesign.def.field.name'), mobile: 'sub' },
    {
      key: 'status',
      title: t('wfdesign.def.field.status'),
      render: (r) => <Badge variant={defStatusVariant[r.status]}>{t(`wfdesign.def.status.${r.status}`)}</Badge>,
    },
    {
      key: 'version',
      title: t('wfdesign.def.field.version'),
      align: 'center',
      render: (r) => <span className="num">v{r.version}</span>,
    },
    {
      key: 'updatedAt',
      title: t('common.updatedAt'),
      render: (r) => <span className="text-muted-foreground">{fmtTime(r.updatedAt)}</span>,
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
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('wfdesign.def.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="wfdesign-defs"
        toolbar={
          <Can perm="workflow:def:edit">
            <Button
              size="sm"
              onClick={() => {
                setEditing(null)
                setFormOpen(true)
              }}
            >
              <Plus aria-hidden="true" />
              {t('wfdesign.def.add')}
            </Button>
          </Can>
        }
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={t('common.empty')}
        rowActions={(r) => (
          <>
            <Button variant="ghost" size="icon" aria-label={t('common.preview')} onClick={() => setPreview(r)}>
              <Eye aria-hidden="true" />
            </Button>
            <Can perm="workflow:def:edit">
              <Button
                variant="ghost"
                size="icon"
                aria-label={t('common.edit')}
                onClick={() => {
                  setEditing(r)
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
                onClick={() => onDelete([r.id])}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <WfDefFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <ResponsiveDialog
        open={!!preview}
        onOpenChange={(o) => {
          if (!o) setPreview(null)
        }}
        size="xl"
        title={preview ? preview.name : t('wfdesign.graph.title')}
        description={preview ? preview.key : undefined}
      >
        {preview ? <WfGraphPreview definition={preview.definition} /> : null}
      </ResponsiveDialog>
    </div>
  )
}

function WfInstTab() {
  const { t } = useTranslation()
  const [draft, setDraft] = useState<WfInstQuery>({})
  const [filters, setFilters] = useState<WfInstQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useWfInstList({ ...filters, page, pageSize })
  const [detailId, setDetailId] = useState<string | null>(null)
  const [createOpen, setCreateOpen] = useState(false)

  const columns: Column<WfInst>[] = [
    { key: 'title', title: t('wfdesign.inst.field.title'), mobile: 'title' },
    {
      key: 'defKey',
      title: t('wfdesign.inst.field.defKey'),
      mobile: 'sub',
      render: (r) => <span className="num text-muted-foreground">{r.defKey}</span>,
    },
    {
      key: 'status',
      title: t('wfdesign.inst.field.status'),
      render: (r) => <Badge variant={instStatusVariant[r.status]}>{t(`wfdesign.inst.status.${r.status}`)}</Badge>,
    },
    {
      key: 'current',
      title: t('wfdesign.inst.field.current'),
      render: (r) =>
        r.current.length > 0 ? (
          <span className="flex flex-wrap gap-1">
            {r.current.map((k) => (
              <Badge key={k} variant="outline">
                {k}
              </Badge>
            ))}
          </span>
        ) : (
          <span className="text-muted-foreground">-</span>
        ),
    },
    {
      key: 'updatedAt',
      title: t('common.updatedAt'),
      render: (r) => <span className="text-muted-foreground">{fmtTime(r.updatedAt)}</span>,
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
          value={draft.keyword ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, keyword: e.target.value }))}
          placeholder={t('wfdesign.inst.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <Select
          value={String(draft.status ?? 'all')}
          onValueChange={(v) => setDraft((d) => ({ ...d, status: v === 'all' ? undefined : v }))}
        >
          <SelectTrigger className="md:w-44" aria-label={t('wfdesign.inst.field.status')}>
            <SelectValue placeholder={t('wfdesign.inst.statusAll')} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{t('wfdesign.inst.statusAll')}</SelectItem>
            {INST_STATUSES.map((s) => (
              <SelectItem key={s} value={s}>
                {t(`wfdesign.inst.status.${s}`)}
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
        columnSettingsKey="wfdesign-insts"
        toolbar={
          <Button size="sm" onClick={() => setCreateOpen(true)}>
            <Send aria-hidden="true" />
            {t('wfdesign.inst.add')}
          </Button>
        }
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={t('common.empty')}
        rowActions={(r) => (
          <Button variant="ghost" size="icon" aria-label={t('common.preview')} onClick={() => setDetailId(r.id)}>
            <Eye aria-hidden="true" />
          </Button>
        )}
      />

      <WfInstDetailDialog instId={detailId} onClose={() => setDetailId(null)} />
      <WfInstCreateDialog open={createOpen} onOpenChange={setCreateOpen} />
    </div>
  )
}

export default function WfDesignPage() {
  const { t } = useTranslation()
  const [tab, setTab] = useState('defs')

  return (
    <PageContainer>
      <PageHeader title={t('wfdesign.menu')} description={t('wfdesign.description')} />
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="defs">{t('wfdesign.tab.defs')}</TabsTrigger>
          <TabsTrigger value="insts">{t('wfdesign.tab.insts')}</TabsTrigger>
        </TabsList>
        <TabsContent value="defs">
          <WfDefTab />
        </TabsContent>
        <TabsContent value="insts">
          <WfInstTab />
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}
