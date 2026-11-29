import { useState } from 'react'
import { RotateCcw, Send, Timer } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageHeader } from '@/framework/components/PageHeader'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import {
  useDispatchDue,
  useDispatchTask,
  useDispatchers,
  useRetryTask,
  useTaskList,
  type TaskQuery,
  type TaskStatus,
  type TaskView,
} from './api'

const STATUS_ALL = 'all'

/** 状态下拉顺序（全部 / pending / sent / ack / failed）。 */
const TASK_STATUSES: TaskStatus[] = ['pending', 'sent', 'ack', 'failed']

/** 状态徽标变体（语义 token，不写死色值）。 */
const STATUS_VARIANT: Record<TaskStatus, 'warning' | 'info' | 'success' | 'destructive'> = {
  pending: 'warning',
  sent: 'info',
  ack: 'success',
  failed: 'destructive',
}

/** 已下发 / 已确认的任务不可再下发或重试（行操作置灰）。 */
const lockedStatus = (status: TaskStatus) => status === 'sent' || status === 'ack'

function fmt(v: string | null, lang: string) {
  if (!v) return '-'
  const d = new Date(v.length === 10 ? `${v}T00:00:00` : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(d)
}

/** 任务失败反馈：错误码 / 信息 / 下次重试时间（缺失则跳过），对应后端 last_code/last_message/next_retry_at。 */
function feedbackText(task: TaskView, lang: string): string {
  const parts: string[] = []
  if (task.lastCode) parts.push(String(task.lastCode))
  if (task.lastMessage) parts.push(task.lastMessage)
  if (task.nextRetryAt) parts.push(fmt(task.nextRetryAt, lang))
  return parts.join(' · ')
}

/** 最近反馈：反馈码 + 信息，两者都为空时显示占位符。 */
function Feedback({ task }: { task: TaskView }) {
  if (!task.lastCode && !task.lastMessage) return <span className="text-muted-foreground">-</span>
  return (
    <span className="flex flex-wrap items-baseline gap-1.5">
      {task.lastCode ? <span className="num text-muted-foreground">{task.lastCode}</span> : null}
      {task.lastMessage ? <span>{task.lastMessage}</span> : null}
    </span>
  )
}

/** 下发任务面板：采集器 / 下发器提示 + 筛选 + 列表 + 手动下发 / 重试（P0 为模拟下发）。 */
export function TasksPanel() {
  const { t, i18n } = useTranslation()
  const [draft, setDraft] = useState<TaskQuery>({})
  const [filters, setFilters] = useState<TaskQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useTaskList({ ...filters, page, pageSize })
  const dispatchers = useDispatchers()
  const dispatch = useDispatchTask()
  const retry = useRetryTask()
  const dispatchDue = useDispatchDue()

  // 下发 / 重试：默认非严格模式下失败仍返回 HTTP 200，以 task.status=failed 表达（写 last_code/last_message/
  // next_retry_at，交断点续传兜底），此时不能只提示「操作成功」；严格模式下失败返回 502，直接透出后端原因。
  const run = async (fn: () => Promise<TaskView>) => {
    try {
      const task = await fn()
      if (task.status === 'sent' || task.status === 'ack') {
        toast.success(t('control.tasks.action.dispatchOk'))
        return
      }
      toast.warning(t('control.tasks.action.queuedRetry'), { description: feedbackText(task, i18n.language) || undefined })
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  // 手动补跑到期下发（POST /controls/tasks/dispatch-due）：到期下发已由用户区调度器按间隔自动执行（见 docs-biz/16），此处为手动补跑一轮。
  const onDispatchDue = async () => {
    try {
      const res = await dispatchDue.mutateAsync()
      toast.success(t('control.tasks.action.dispatchDueOk', { batch: res.batch }))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<TaskView>[] = [
    {
      key: 'controlId',
      title: t('control.tasks.field.control'),
      mobile: 'sub',
      render: (r) => <span className="num text-muted-foreground">{r.controlId}</span>,
    },
    { key: 'warehouse', title: t('control.tasks.field.warehouse'), mobile: 'title' },
    { key: 'action', title: t('control.tasks.field.action') },
    {
      key: 'status',
      title: t('control.tasks.field.status'),
      render: (r) => <Badge variant={STATUS_VARIANT[r.status] ?? 'secondary'}>{t(`control.tasks.status.${r.status}`)}</Badge>,
    },
    {
      key: 'attempts',
      title: t('control.tasks.field.attempts'),
      render: (r) => <span className="num">{r.attempts}</span>,
    },
    {
      key: 'lastFeedback',
      title: t('control.tasks.field.lastFeedback'),
      mobile: 'hidden',
      render: (r) => <Feedback task={r} />,
    },
    {
      key: 'nextRetryAt',
      title: t('control.tasks.field.nextRetryAt'),
      mobile: 'hidden',
      render: (r) => <span className="num">{fmt(r.nextRetryAt, i18n.language)}</span>,
    },
    {
      key: 'sentAt',
      title: t('control.tasks.field.sentAt'),
      mobile: 'hidden',
      render: (r) => <span className="num">{fmt(r.sentAt, i18n.language)}</span>,
    },
  ]

  return (
    <>
      <PageHeader
        title={t('control.tasks.title')}
        description={t('control.tasks.description')}
        actions={
          <Can perm="control:edit">
            <Button variant="outline" onClick={onDispatchDue} disabled={dispatchDue.isPending}>
              <Timer aria-hidden="true" />
              {t('control.tasks.action.dispatchDue')}
            </Button>
          </Can>
        }
      />

      <div className="flex flex-col gap-1.5 rounded-lg border border-border bg-muted/60 p-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-medium text-foreground">{t('control.tasks.dispatchers')}</span>
          {dispatchers.data?.dispatchers?.length ? (
            dispatchers.data.dispatchers.map((d) => (
              <Badge key={d} variant="secondary">
                {d}
              </Badge>
            ))
          ) : (
            <span className="text-sm text-muted-foreground">-</span>
          )}
        </div>
        <p className="text-xs text-muted-foreground">{t('control.tasks.dispatchersHint')}</p>
        <p className="text-xs text-muted-foreground">{t('control.tasks.dispatchDueHint')}</p>
      </div>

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
        <Select
          value={draft.status ?? STATUS_ALL}
          onValueChange={(v) => setDraft((d) => ({ ...d, status: v === STATUS_ALL ? undefined : v }))}
        >
          <SelectTrigger className="md:w-40" aria-label={t('control.tasks.field.status')}>
            <SelectValue placeholder={t('control.tasks.statusAll')} />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value={STATUS_ALL}>{t('control.tasks.statusAll')}</SelectItem>
            {TASK_STATUSES.map((s) => (
              <SelectItem key={s} value={s}>
                {t(`control.tasks.status.${s}`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Input
          className="md:w-56"
          value={draft.controlId ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, controlId: e.target.value }))}
          placeholder={t('control.tasks.filter.controlIdPlaceholder')}
          aria-label={t('control.tasks.field.control')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="control-tasks"
        pagination={{
          page,
          pageSize,
          total: data?.total ?? 0,
          onChange: (p, s) => {
            setPage(p)
            setPageSize(s)
          },
        }}
        emptyText={t('control.tasks.empty')}
        rowActions={(r) => {
          const locked = lockedStatus(r.status)
          return (
            <>
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 min-w-11 md:min-h-0 md:min-w-0"
                aria-label={t('control.tasks.action.dispatch')}
                disabled={locked || dispatch.isPending}
                onClick={() => run(() => dispatch.mutateAsync(r.id))}
              >
                <Send aria-hidden="true" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 min-w-11 md:min-h-0 md:min-w-0"
                aria-label={t('control.tasks.action.retry')}
                disabled={locked || retry.isPending}
                onClick={() => run(() => retry.mutateAsync(r.id))}
              >
                <RotateCcw aria-hidden="true" />
              </Button>
            </>
          )
        }}
      />
    </>
  )
}

export default TasksPanel
