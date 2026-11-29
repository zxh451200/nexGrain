import { TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Alert, AlertDescription, AlertTitle } from '@/framework/ui/alert'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import type { RecordInfoItem, RecordInfoView, Videolink } from './api'

export interface RecordInfoDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  record?: Videolink | null
  view?: RecordInfoView | null
}

/** GB/T 28181 时间戳（2006-01-02T15:04:05）→ 可读文本；空值显示 -。 */
function fmtTime(v: string) {
  return v ? v.replace('T', ' ') : '-'
}

/**
 * 历史回放记录（只读）：展示某通道最近 24 小时的 GB/T 28181 RecordInfo 信令结果。
 * 后端非严格模式失败为 HTTP 200 + ok=false 的软失败，故用警告样式在弹窗内提示，而不是报错 toast。
 */
export function RecordInfoDialog({ open, onOpenChange, record, view }: RecordInfoDialogProps) {
  const { t } = useTranslation()
  const ok = view?.ok ?? false
  const items = view?.items ?? []

  const columns: Column<RecordInfoItem>[] = [
    { key: 'name', title: t('videolink.recordInfo.col.name'), mobile: 'title' },
    { key: 'deviceId', title: t('videolink.recordInfo.col.deviceId'), mobile: 'sub' },
    { key: 'startTime', title: t('videolink.recordInfo.col.startTime'), render: (r) => <span className="num">{fmtTime(r.startTime)}</span> },
    { key: 'endTime', title: t('videolink.recordInfo.col.endTime'), render: (r) => <span className="num">{fmtTime(r.endTime)}</span> },
    { key: 'type', title: t('videolink.recordInfo.col.type') },
    { key: 'fileSize', title: t('videolink.recordInfo.col.fileSize'), align: 'end', render: (r) => <span className="num">{r.fileSize || '-'}</span> },
  ]

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('videolink.recordInfo.title')}
      description={record ? record.platform + ' · ' + record.channelNo : undefined}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted-foreground">{t('videolink.recordInfo.hint')}</p>
        {!view ? null : ok ? (
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant="secondary">{t('videolink.recordInfo.sumNum', { count: view.sumNum })}</Badge>
            {view.message ? <span className="text-sm text-muted-foreground">{view.message}</span> : null}
          </div>
        ) : (
          <Alert variant="warning">
            <TriangleAlert aria-hidden="true" />
            <AlertTitle>{t('videolink.recordInfo.failHint')}</AlertTitle>
            <AlertDescription>{view.message || t('videolink.recordInfo.empty')}</AlertDescription>
          </Alert>
        )}
        <DataTable
          columns={columns}
          data={items}
          rowKey={(r) => r.filePath + '-' + r.startTime}
          emptyText={t('videolink.recordInfo.empty')}
        />
      </div>
    </ResponsiveDialog>
  )
}
