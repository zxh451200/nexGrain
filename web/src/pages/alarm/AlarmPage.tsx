import { useState } from 'react'
import { CheckCircle2, ClipboardCheck, HeartPulse, Pencil, Play, Plus, Sparkles, Trash2 } from 'lucide-react'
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
import { useDeleteAlarms, useAlarmList, useSetAlarmStatus, type Alarm, type AlarmQuery, type AlarmStatus } from './api'
import { AiEvaluateDialog } from './AiEvaluateDialog'
import { RISK_LEVEL_CLASS } from './RiskLevelBadge'
import { HealthScoreDialog } from './HealthScoreDialog'
import { AlarmFormDialog } from './AlarmFormDialog'
import { RuleDryRunDialog } from './RuleDryRunDialog'

/** 处置状态：空值（历史数据）按 open 处理，与后端 checkTransition 一致。 */
const statusKey = (raw: string): AlarmStatus => (raw === 'acked' || raw === 'resolved' ? raw : 'open')

/** 处置状态徽标变体（语义 token）：未处置=warning / 已接单=info / 已处置=success。 */
const STATUS_VARIANT: Record<AlarmStatus, 'warning' | 'info' | 'success'> = {
  open: 'warning',
  acked: 'info',
  resolved: 'success',
}

/** 告警等级：四级码用 RiskLevelBadge 的语义色，其余等级码原样展示。 */
const levelClass = (raw: string) => RISK_LEVEL_CLASS[raw as keyof typeof RISK_LEVEL_CLASS]

export default function AlarmPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<AlarmQuery>({})
  const [filters, setFilters] = useState<AlarmQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useAlarmList({ ...filters, page, pageSize })
  const remove = useDeleteAlarms()
  const setStatus = useSetAlarmStatus()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Alarm | null>(null)
  const [aiOpen, setAiOpen] = useState(false)
  const [dryRunOpen, setDryRunOpen] = useState(false)
  const [healthOpen, setHealthOpen] = useState(false)

  const openForm = (row: Alarm | null) => {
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

  /** 推进处置状态：open → acked（接单）；acked → resolved（处置完成，先确认再归档）。 */
  const advance = async (row: Alarm, next: AlarmStatus) => {
    if (next === 'resolved' && !(await confirm({ description: t('alarm.confirm.resolve', { name: row.ruleName }) }))) return
    try {
      await setStatus.mutateAsync({ id: row.id, status: next })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Alarm>[] = [
    {
      key: 'ruleName',
      title: t('alarm.field.ruleName'),
      mobile: 'title',
    },
    {
      key: 'level',
      title: t('alarm.field.level'),
      mobile: 'sub',
      render: (r) => (
        <Badge variant="outline" className={levelClass(r.level)}>
          {t('alarm.level.' + r.level, { defaultValue: r.level || '-' })}
        </Badge>
      ),
    },
    {
      key: 'metric',
      title: t('alarm.field.metric'),
      render: (r) => t('alarm.metric.' + r.metric, { defaultValue: r.metric || '-' }),
    },
    {
      key: 'threshold',
      title: t('alarm.field.threshold'),
    },
    {
      key: 'status',
      title: t('alarm.field.status'),
      render: (r) => <Badge variant={STATUS_VARIANT[statusKey(r.status)]}>{t('alarm.status.' + statusKey(r.status))}</Badge>,
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('alarm.menu')}
        description={t('alarm.description')}
        actions={
          <>
            <Button variant="outline" className="h-11 md:h-9" onClick={() => setAiOpen(true)}>
              <Sparkles aria-hidden="true" />
              {t('alarm.ai.button')}
            </Button>
            <Button variant="outline" className="h-11 md:h-9" onClick={() => setDryRunOpen(true)}>
              <Play aria-hidden="true" />
              {t('alarm.dryRun.button')}
            </Button>
            <Button variant="outline" className="h-11 md:h-9" onClick={() => setHealthOpen(true)}>
              <HeartPulse aria-hidden="true" />
              {t('alarm.health.button')}
            </Button>
            <Can perm="alarm:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('alarm.action.add')}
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
          placeholder={t('alarm.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="alarm-list"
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
          <Can perm="alarm:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('alarm.empty')}
        rowActions={(r) => (
          <>
            <Can perm="alarm:update">
              {statusKey(r.status) === 'open' ? (
                <Button variant="ghost" size="icon" aria-label={t('alarm.action.ack')} onClick={() => advance(r, 'acked')}>
                  <ClipboardCheck aria-hidden="true" />
                </Button>
              ) : statusKey(r.status) === 'acked' ? (
                <Button variant="ghost" size="icon" aria-label={t('alarm.action.resolve')} onClick={() => advance(r, 'resolved')}>
                  <CheckCircle2 aria-hidden="true" />
                </Button>
              ) : null}
            </Can>
            <Can perm="alarm:edit">
              <Button variant="ghost" size="icon" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="alarm:delete">
              <Button variant="ghost" size="icon" className="text-destructive" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <AlarmFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <AiEvaluateDialog open={aiOpen} onOpenChange={setAiOpen} />
      <RuleDryRunDialog open={dryRunOpen} onOpenChange={setDryRunOpen} />
      <HealthScoreDialog open={healthOpen} onOpenChange={setHealthOpen} />
    </PageContainer>
  )
}
