import { useState } from 'react'
import { BookOpen, Pencil, Plus, RotateCcw, Send, Trash2 } from 'lucide-react'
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
  useDeleteRegreports,
  useRegreportList,
  useRegreportUploaders,
  useRetryRegreport,
  useSendRegreport,
  type Regreport,
  type RegreportQuery,
} from './api'
import { RegreportFormDialog } from './RegreportFormDialog'
import { ReportInterfacesDialog } from './ReportInterfacesDialog'

function fmt(v: string | null, lang: string, withTime: boolean) {
  if (!v) return ''
  const d = new Date(v.length === 10 ? v + 'T00:00:00' : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, withTime
    ? { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

/** 上报失败反馈：错误码 / 信息 / 下次重试时间（缺失则跳过），对应后端 last_code/last_message/next_retry_at。 */
function feedbackText(r: Regreport, lang: string): string {
  const parts: string[] = []
  if (typeof r.lastCode === 'number' && r.lastCode !== 0) parts.push(String(r.lastCode))
  if (r.lastMessage) parts.push(r.lastMessage)
  if (r.nextRetryAt) parts.push(fmt(r.nextRetryAt, lang, true))
  return parts.join(' · ')
}

export default function RegreportPage() {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<RegreportQuery>({})
  const [filters, setFilters] = useState<RegreportQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useRegreportList({ ...filters, page, pageSize })
  const remove = useDeleteRegreports()
  const send = useSendRegreport()
  const retry = useRetryRegreport()
  const uploaders = useRegreportUploaders()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Regreport | null>(null)
  const [ifaceOpen, setIfaceOpen] = useState(false)

  const openForm = (row: Regreport | null) => {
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

  // 上报 / 重试：默认非严格模式下失败仍返回 HTTP 200，以 report.status=failed 表达（写 last_code/last_message/
  // next_retry_at，交重试队列兜底），此时不能只提示「操作成功」；严格模式下失败返回 502，直接透出后端原因。
  const onDeliver = async (id: string, kind: 'send' | 'retry') => {
    try {
      const res = kind === 'send' ? await send.mutateAsync(id) : await retry.mutateAsync(id)
      if (res.report.status === 'sent') {
        toast.success(t(kind === 'send' ? 'regreport.action.sendOk' : 'regreport.action.retryOk'))
        return
      }
      toast.warning(t('regreport.action.queuedRetry'), { description: feedbackText(res.report, i18n.language) || undefined })
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Regreport>[] = [
    {
      key: 'reportType',
      title: t('regreport.field.reportType'),
      mobile: 'title',
    },
    {
      key: 'period',
      title: t('regreport.field.period'),
      mobile: 'sub',
    },
    {
      key: 'status',
      title: t('regreport.field.status'),
    },
    {
      key: 'sentAt',
      title: t('regreport.field.sentAt'),
      render: (r) => <span className="num">{fmt(r.sentAt, i18n.language, true)}</span>,
    },
    {
      key: 'attempts',
      title: t('regreport.field.attempts'),
      mobile: 'hidden',
      render: (r) => <span className="num">{r.attempts ?? 0}</span>,
    },
    {
      key: 'lastFeedback',
      title: t('regreport.field.lastFeedback'),
      mobile: 'hidden',
      render: (r) => <span className="num text-muted-foreground">{feedbackText(r, i18n.language) || '-'}</span>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('regreport.menu')}
        description={t('regreport.description')}
        actions={
          <>
            <Button variant="outline" onClick={() => setIfaceOpen(true)}>
              <BookOpen aria-hidden="true" />
              {t('regreport.interfaces.open')}
            </Button>
            <Can perm="regreport:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('regreport.action.add')}
              </Button>
            </Can>
          </>
        }
      />

      <div className="flex flex-col gap-1.5 rounded-lg border border-border bg-muted/60 p-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-medium text-foreground">{t('regreport.uploaders.title')}</span>
          {uploaders.data?.uploaders?.length ? (
            uploaders.data.uploaders.map((u) => (
              <Badge key={u} variant="secondary">
                {u}
              </Badge>
            ))
          ) : (
            <span className="text-sm text-muted-foreground">-</span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-medium text-foreground">{t('regreport.uploaders.signers')}</span>
          {uploaders.data?.signers?.length ? (
            uploaders.data.signers.map((s) => (
              <Badge key={s} variant="secondary">
                {s}
              </Badge>
            ))
          ) : (
            <span className="text-sm text-muted-foreground">-</span>
          )}
        </div>
        <p className="text-xs text-muted-foreground">{t('regreport.uploaders.hint')}</p>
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
          placeholder={t('regreport.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="regreport-list"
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
          <Can perm="regreport:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('regreport.empty')}
        rowActions={(r) => (
          <>
            <Can perm="regreport:send">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 min-w-11 md:min-h-0 md:min-w-0"
                aria-label={t('regreport.action.send')}
                disabled={send.isPending}
                onClick={() => onDeliver(r.id, 'send')}
              >
                <Send aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="regreport:edit">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 min-w-11 md:min-h-0 md:min-w-0"
                aria-label={t('regreport.action.retry')}
                disabled={retry.isPending}
                onClick={() => onDeliver(r.id, 'retry')}
              >
                <RotateCcw aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="regreport:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="regreport:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <RegreportFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <ReportInterfacesDialog open={ifaceOpen} onOpenChange={setIfaceOpen} />
    </PageContainer>
  )
}
