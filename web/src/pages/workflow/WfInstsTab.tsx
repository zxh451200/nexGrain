import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Eye, Send, ThumbsUp } from 'lucide-react'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { useWfInstAction, useWfInstList, type WfInst, type WfInstStatus } from './api'
import { doneStatuses, fmtTime, instInitiator, instStatusVariant } from './display'
import { WfInstDetail } from './WfInstDetail'
import { WfInstStartDialog } from './WfInstStartDialog'

export interface WfInstsTabProps {
  mode: 'todo' | 'done'
}

export function WfInstsTab({ mode }: WfInstsTabProps) {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const approve = useWfInstAction('approve')
  const [keyword, setKeyword] = useState('')
  const [draft, setDraft] = useState('')
  const [doneStatus, setDoneStatus] = useState<WfInstStatus>('approved')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [detailId, setDetailId] = useState<string | null>(null)
  const [startOpen, setStartOpen] = useState(false)

  const status = mode === 'todo' ? 'running' : doneStatus
  const { data, isLoading } = useWfInstList({ keyword, status, page, pageSize })

  const onApprove = async (row: WfInst) => {
    if (!(await confirm({ description: t('workflow.inst.confirmAction', { action: t('workflow.inst.action.approve') }) }))) return
    try {
      await approve.mutateAsync({ id: row.id, data: {} })
      toast.success(t('common.operateSuccess'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.operateFailed'))
    }
  }

  const columns: Column<WfInst>[] = [
    { key: 'title', title: t('workflow.inst.field.title'), mobile: 'title' },
    {
      key: 'defKey',
      title: t('workflow.inst.field.defKey'),
      mobile: 'sub',
      render: (row) => <span className="num text-muted-foreground">{row.defKey}</span>,
    },
    {
      key: 'status',
      title: t('workflow.inst.field.status'),
      render: (row) => <Badge variant={instStatusVariant[row.status]}>{t(`workflow.inst.status.${row.status}`)}</Badge>,
    },
    {
      key: 'current',
      title: t('workflow.inst.field.current'),
      render: (row) =>
        row.current.length > 0 ? (
          <span className="flex flex-wrap gap-1">
            {row.current.map((key) => (
              <Badge key={key} variant="outline" className="num">
                {key}
              </Badge>
            ))}
          </span>
        ) : (
          <span className="text-muted-foreground">-</span>
        ),
    },
    { key: 'bizType', title: t('workflow.inst.field.bizType') },
    {
      key: 'submitter',
      title: t('workflow.inst.field.submitter'),
      render: (row) => <span className="num text-muted-foreground">{instInitiator(row)}</span>,
    },
    {
      key: 'updatedAt',
      title: t('workflow.inst.field.updatedAt'),
      render: (row) => <span className="text-muted-foreground">{fmtTime(row.updatedAt)}</span>,
    },
  ]

  return (
    <div className="flex flex-col gap-3">
      <FilterBar
        onSearch={() => {
          setKeyword(draft.trim())
          setPage(1)
        }}
        onReset={() => {
          setDraft('')
          setKeyword('')
          setPage(1)
        }}
      >
        <Input
          className="md:w-56"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder={mode === 'todo' ? t('workflow.searchTodo') : t('workflow.searchDone')}
          aria-label={t('common.keyword')}
        />
        {mode === 'done' ? (
          <Select value={doneStatus} onValueChange={(value) => setDoneStatus(value as WfInstStatus)}>
            <SelectTrigger className="md:w-40" aria-label={t('workflow.statusFilter')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {doneStatuses.map((value) => (
                <SelectItem key={value} value={value}>
                  {t(`workflow.inst.status.${value}`)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ) : null}
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey={`workflow-insts-${mode}`}
        toolbar={
          mode === 'todo' ? (
            <Can perm="workflow:inst:edit">
              <Button size="sm" onClick={() => setStartOpen(true)}>
                <Send aria-hidden="true" />
                {t('workflow.invoke')}
              </Button>
            </Can>
          ) : null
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
            {row.status === 'running' ? (
              <Can perm="workflow:inst:action">
                <Button variant="ghost" size="icon" aria-label={t('workflow.inst.action.approve')} onClick={() => onApprove(row)}>
                  <ThumbsUp aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
            <Button variant="ghost" size="icon" aria-label={t('common.preview')} onClick={() => setDetailId(row.id)}>
              <Eye aria-hidden="true" />
            </Button>
          </>
        )}
      />

      <WfInstDetail instId={detailId} onClose={() => setDetailId(null)} />
      <WfInstStartDialog open={startOpen} onOpenChange={setStartOpen} />
    </div>
  )
}
