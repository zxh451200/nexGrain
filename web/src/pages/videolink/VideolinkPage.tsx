import { useState } from 'react'
import { ClipboardList, History, Loader2, Pencil, Plus, Radar, Radio, Trash2 } from 'lucide-react'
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
import {
  useCheckVideolink,
  useDeleteVideolinks,
  useProbeVideolink,
  useRecordInfo,
  useVideolinkList,
  type RecordInfoView,
  type Videolink,
  type VideolinkQuery,
} from './api'
import { RecordInfoDialog } from './RecordInfoDialog'
import { VideolinkFormDialog } from './VideolinkFormDialog'
import { VideolinkParamsDialog } from './VideolinkParamsDialog'

/** 对接状态徽标（语义 token）：normal=success / abnormal=destructive。 */
const STATUS_VARIANT: Record<string, 'success' | 'destructive'> = { normal: 'success', abnormal: 'destructive' }

export default function VideolinkPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<VideolinkQuery>({})
  const [filters, setFilters] = useState<VideolinkQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useVideolinkList({ ...filters, page, pageSize })
  const remove = useDeleteVideolinks()
  const check = useCheckVideolink()
  const probe = useProbeVideolink()
  const recordInfo = useRecordInfo()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Videolink | null>(null)
  const [recordTarget, setRecordTarget] = useState<{ record: Videolink; view: RecordInfoView } | null>(null)
  const [recordOpen, setRecordOpen] = useState(false)
  const [paramsOpen, setParamsOpen] = useState(false)

  const openForm = (row: Videolink | null) => {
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

  /** 在线率巡检：按通道在线率回写状态；失败时提示后端返回的具体原因。 */
  const onCheck = async (row: Videolink) => {
    try {
      await check.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  /** GB/T 28181 信令探测：后端执行 REGISTER + Keepalive + Catalog 并回写通道数 / 在线率 / 状态。 */
  const onProbe = async (row: Videolink) => {
    try {
      const r = await probe.mutateAsync(row.id)
      toast.success(t('videolink.probe.success', { total: r.channelTotal, online: r.channelOnline }))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('videolink.probe.failed'))
    }
  }

  /** 历史回放：查询 RecordInfo 信令；ok=false 为 200 软失败，交给弹窗用警告样式展示。 */
  const onRecordInfo = async (row: Videolink) => {
    try {
      const view = await recordInfo.mutateAsync(row.id)
      setRecordTarget({ record: row, view })
      setRecordOpen(true)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Videolink>[] = [
    {
      key: 'platform',
      title: t('videolink.field.platform'),
      mobile: 'title',
    },
    {
      key: 'channelNo',
      title: t('videolink.field.channelNo'),
      mobile: 'sub',
    },
    {
      key: 'onlineRate',
      title: t('videolink.field.onlineRate'),
    },
    {
      key: 'status',
      title: t('videolink.field.status'),
      render: (r) => (
        <Badge variant={STATUS_VARIANT[r.status] ?? 'outline'}>{t('videolink.status.' + r.status, { defaultValue: r.status || '-' })}</Badge>
      ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('videolink.menu')}
        description={t('videolink.description')}
        actions={
          <>
            <Button variant="outline" onClick={() => setParamsOpen(true)}>
              <ClipboardList aria-hidden="true" />
              {t('videolink.params.action')}
            </Button>
            <Can perm="videolink:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('videolink.action.add')}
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
          placeholder={t('videolink.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="videolink-list"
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
          <Can perm="videolink:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('videolink.empty')}
        rowActions={(r) => (
          <>
            <Can perm="videolink:edit">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 min-w-11 md:min-h-0 md:min-w-0"
                aria-label={t('videolink.action.probe')}
                disabled={probe.isPending}
                onClick={() => onProbe(r)}
              >
                {probe.isPending && probe.variables === r.id ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Radar aria-hidden="true" />}
              </Button>
              <Button variant="ghost" size="icon" aria-label={t('videolink.action.check')} onClick={() => onCheck(r)}>
                <Radio aria-hidden="true" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 min-w-11 md:min-h-0 md:min-w-0"
                aria-label={t('videolink.recordInfo.action')}
                disabled={recordInfo.isPending}
                onClick={() => onRecordInfo(r)}
              >
                {recordInfo.isPending && recordInfo.variables === r.id ? (
                  <Loader2 className="animate-spin" aria-hidden="true" />
                ) : (
                  <History aria-hidden="true" />
                )}
              </Button>
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="videolink:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <VideolinkFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <RecordInfoDialog open={recordOpen} onOpenChange={setRecordOpen} record={recordTarget?.record} view={recordTarget?.view} />
      <VideolinkParamsDialog open={paramsOpen} onOpenChange={setParamsOpen} />
    </PageContainer>
  )
}
