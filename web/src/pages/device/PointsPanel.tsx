import { useState } from 'react'
import { BookOpen, Download, Pencil, Trash2, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageHeader } from '@/framework/components/PageHeader'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import {
  downloadPointsTemplate,
  exportPointLibrary,
  exportPoints,
  useDeletePoints,
  useImportPoints,
  usePointLibrary,
  usePointList,
  type DevicePoint,
  type PointLibraryTemplate,
  type PointQuery,
} from './api'
import { PointFormDialog } from './PointFormDialog'

/** 点表 CSV 固定表头（与模板 / 后端解析一致）。 */
const CSV_HEADER = 'device_code,zone,warehouse,point_type,unit,protocol,address,range,interval,alarm_high'

interface PointFilters extends PointQuery {
  keyword?: string
  warehouse?: string
  protocol?: string
}

function EnabledTag({ enabled }: { enabled: boolean }) {
  const { t } = useTranslation()
  return (
    <span className="inline-flex items-center gap-1.5">
      <span
        className={enabled ? 'h-2 w-2 rounded-full bg-primary' : 'h-2 w-2 rounded-full bg-muted-foreground'}
        aria-hidden="true"
      />
      <span className={enabled ? 'text-foreground' : 'text-muted-foreground'}>
        {enabled ? t('device.points.enabled.on') : t('device.points.enabled.off')}
      </span>
    </span>
  )
}

interface ImportPointsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

function ImportPointsDialog({ open, onOpenChange }: ImportPointsDialogProps) {
  const { t } = useTranslation()
  const importPoints = useImportPoints()
  const [csv, setCsv] = useState('')

  const onTemplate = async () => {
    try {
      await downloadPointsTemplate()
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const submit = async () => {
    if (!csv.trim()) {
      toast.error(t('device.points.importDialog.csvRequired'))
      return
    }
    try {
      const r = await importPoints.mutateAsync(csv)
      toast.success(t('device.points.importDialog.result', { created: r.created, updated: r.updated }))
      setCsv('')
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('device.points.importDialog.title')}
      description={t('device.points.importDialog.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="button" onClick={submit} disabled={importPoints.isPending}>
            {importPoints.isPending ? t('common.loading') : t('device.points.importDialog.submit')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-2 rounded-lg border border-border bg-muted p-3">
          <Button type="button" variant="outline" onClick={onTemplate} className="self-start">
            <Download className="me-2 h-4 w-4" aria-hidden="true" />
            {t('device.points.template')}
          </Button>
          <p className="text-sm text-muted-foreground">{t('device.points.importDialog.templateHint')}</p>
          <code className="block break-all rounded bg-background px-2 py-1 text-xs text-muted-foreground">{CSV_HEADER}</code>
        </div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="device-points-csv">{t('device.points.importDialog.csvLabel')}</Label>
          <Textarea
            id="device-points-csv"
            value={csv}
            onChange={(e) => setCsv(e.target.value)}
            placeholder={t('device.points.importDialog.csvPlaceholder')}
            className="min-h-48 font-mono text-xs"
            spellCheck={false}
          />
        </div>
      </div>
    </ResponsiveDialog>
  )
}

interface PointLibraryDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** 标准点表库弹窗：按测点类型分组展示样例点表，可下载全库 CSV。 */
function PointLibraryDialog({ open, onOpenChange }: PointLibraryDialogProps) {
  const { t } = useTranslation()
  const { data, isLoading } = usePointLibrary(open)
  const [downloading, setDownloading] = useState(false)
  const templates = data?.templates ?? []

  const onDownload = async () => {
    setDownloading(true)
    try {
      await exportPointLibrary()
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    } finally {
      setDownloading(false)
    }
  }

  const columns: Column<DevicePoint>[] = [
    { key: 'deviceCode', title: t('device.points.field.deviceCode'), mobile: 'title' },
    { key: 'pointType', title: t('device.points.field.pointType') },
    { key: 'unit', title: t('device.points.field.unit') },
    { key: 'protocol', title: t('device.points.field.protocol') },
    { key: 'address', title: t('device.points.field.address') },
    { key: 'range', title: t('device.points.field.range') },
    { key: 'alarmHigh', title: t('device.points.field.alarmHigh') },
  ]

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="xl"
      title={t('device.points.library.title')}
      description={t('device.points.library.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={onDownload} disabled={downloading}>
            <Download className="me-2 h-4 w-4" aria-hidden="true" />
            {t('device.points.library.download')}
          </Button>
          <Button type="button" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
        </>
      }
    >
      {isLoading ? (
        <p className="text-sm text-muted-foreground">{t('common.loading')}</p>
      ) : (
        <div className="flex flex-col gap-6">
          <p className="text-sm text-muted-foreground">
            {t('device.points.library.hint', { total: data?.total ?? 0, groups: templates.length })}
          </p>
          {templates.map((tpl: PointLibraryTemplate) => (
            <div key={tpl.key} className="flex flex-col gap-2">
              <div className="flex flex-wrap items-baseline gap-2">
                <h3 className="text-base font-medium text-foreground">{tpl.name}</h3>
                <span className="text-xs text-muted-foreground">
                  {t('device.points.library.count', { count: tpl.count })}
                </span>
              </div>
              <p className="text-xs text-muted-foreground">{tpl.basis}</p>
              <DataTable
                columns={columns}
                data={tpl.points}
                rowKey="id"
                columnSettingsKey={'device-points-library-' + tpl.key}
              />
            </div>
          ))}
        </div>
      )}
    </ResponsiveDialog>
  )
}

/** 设备点表：筛选 + 导入 / 模板 / 导出 / 批量删除 + 分页列表。 */
export function PointsPanel() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<PointFilters>({})
  const [filters, setFilters] = useState<PointFilters>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [selected, setSelected] = useState<string[]>([])
  const [importOpen, setImportOpen] = useState(false)
  const [libraryOpen, setLibraryOpen] = useState(false)
  const [editOpen, setEditOpen] = useState(false)
  const [editingPoint, setEditingPoint] = useState<DevicePoint | null>(null)
  const { data, isLoading } = usePointList({ ...filters, page, pageSize })
  const remove = useDeletePoints()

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

  const onTemplate = async () => {
    try {
      await downloadPointsTemplate()
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const onExport = async () => {
    try {
      await exportPoints(filters)
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<DevicePoint>[] = [
    { key: 'deviceCode', title: t('device.points.field.deviceCode'), mobile: 'title' },
    { key: 'warehouse', title: t('device.points.field.warehouse'), mobile: 'sub' },
    { key: 'pointType', title: t('device.points.field.pointType') },
    { key: 'unit', title: t('device.points.field.unit') },
    { key: 'protocol', title: t('device.points.field.protocol') },
    { key: 'address', title: t('device.points.field.address') },
    { key: 'range', title: t('device.points.field.range') },
    { key: 'interval', title: t('device.points.field.interval') },
    { key: 'alarmHigh', title: t('device.points.field.alarmHigh') },
    { key: 'enabled', title: t('device.points.field.enabled'), render: (r) => <EnabledTag enabled={r.enabled} /> },
  ]

  return (
    <>
      <PageHeader
        title={t('device.points.title')}
        description={t('device.points.description')}
        actions={
          <>
            <Can perm="device:edit">
              <Button onClick={() => setImportOpen(true)}>
                <Upload aria-hidden="true" />
                {t('device.points.import')}
              </Button>
            </Can>
            <Can perm="device:list">
              <Button variant="outline" onClick={() => setLibraryOpen(true)}>
                <BookOpen aria-hidden="true" />
                {t('device.points.library.button')}
              </Button>
            </Can>
            <Can perm="device:list">
              <Button variant="outline" onClick={onTemplate}>
                <Download aria-hidden="true" />
                {t('device.points.template')}
              </Button>
            </Can>
            <Can perm="device:list">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('device.points.export')}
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
          placeholder={t('device.points.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
        <Input
          className="md:w-40"
          value={draft.warehouse ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, warehouse: e.target.value }))}
          placeholder={t('device.points.warehousePlaceholder')}
          aria-label={t('device.points.field.warehouse')}
        />
        <Input
          className="md:w-40"
          value={draft.protocol ?? ''}
          onChange={(e) => setDraft((d) => ({ ...d, protocol: e.target.value }))}
          placeholder={t('device.points.protocolPlaceholder')}
          aria-label={t('device.points.field.protocol')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="device-points-list"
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
          <Can perm="device:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        rowActions={(r) => (
          <Can perm="device:edit">
            <Button
              variant="ghost"
              size="icon"
              className="min-h-11 md:min-h-0"
              aria-label={t('device.points.edit')}
              onClick={() => {
                setEditingPoint(r)
                setEditOpen(true)
              }}
            >
              <Pencil aria-hidden="true" />
            </Button>
          </Can>
        )}
        emptyText={t('device.points.empty')}
      />

      <ImportPointsDialog open={importOpen} onOpenChange={setImportOpen} />
      <PointLibraryDialog open={libraryOpen} onOpenChange={setLibraryOpen} />
      <PointFormDialog open={editOpen} onOpenChange={setEditOpen} point={editingPoint} />
    </>
  )
}

export default PointsPanel
