import { useState } from 'react'
import { Download, Pencil, Plus, Power, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import { useAsyncJob } from '@/framework/hooks/use-async-job'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { exportDevices, useDeleteDevices, useDeviceList, useSetDeviceStatus, type Device, type DeviceQuery } from './api'
import { DeviceFormDialog } from './DeviceFormDialog'
import { PointsPanel } from './PointsPanel'

/** 状态徽标变体（语义 token，不写死色值）。 */
const STATUS_VARIANT: Record<string, 'success' | 'secondary'> = {
  online: 'success',
  offline: 'secondary',
}

/** 状态推进：上线 / 下线互切，与后端 /devices/:id/status 允许的状态集一致（online / offline）。 */
const STATUS_STEP: Record<string, { to: string; actionKey: string; confirmKey: string }> = {
  online: { to: 'offline', actionKey: 'device.action.offline', confirmKey: 'device.confirmOffline' },
  offline: { to: 'online', actionKey: 'device.action.online', confirmKey: 'device.confirmOnline' },
}

function DeviceLedger() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<DeviceQuery>({})
  const [filters, setFilters] = useState<DeviceQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useDeviceList({ ...filters, page, pageSize })
  const remove = useDeleteDevices()
  const setStatus = useSetDeviceStatus()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Device | null>(null)

  const openForm = (row: Device | null) => {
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

  const onSetStatus = async (row: Device) => {
    const step = STATUS_STEP[row.status]
    if (!step) return
    if (!(await confirm({ description: t(step.confirmKey) }))) return
    try {
      await setStatus.mutateAsync({ id: row.id, status: step.to })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const onExport = async () => {
    try {
      await startExportJob(() => exportDevices(filters))
    } catch {
      toast.error(t('common.operateFailed'))
    }
  }

  const columns: Column<Device>[] = [
    {
      key: 'name',
      title: t('device.field.name'),
      mobile: 'title',
    },
    {
      key: 'kind',
      title: t('device.field.kind'),
      mobile: 'sub',
    },
    {
      key: 'model',
      title: t('device.field.model'),
    },
    {
      key: 'protocol',
      title: t('device.field.protocol'),
    },
    {
      key: 'location',
      title: t('device.field.location'),
    },
    {
      key: 'status',
      title: t('device.field.status'),
      render: (r) => (
        <Badge variant={STATUS_VARIANT[r.status] ?? 'outline'}>
          {t(`device.status.${r.status}`, { defaultValue: r.status })}
        </Badge>
      ),
    },
  ]

  return (
    <>
      <PageHeader
        title={t('device.menu')}
        description={t('device.description')}
        actions={
          <>
            <Can perm="device:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('device.action.export')}
              </Button>
            </Can>
            <Can perm="device:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('device.action.add')}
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
          placeholder={t('device.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="device-list"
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
        emptyText={t('device.empty')}
        rowActions={(r) => {
          const step = STATUS_STEP[r.status]
          return (
            <>
              {step ? (
                <Can perm="device:edit">
                  <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t(step.actionKey)} onClick={() => onSetStatus(r)}>
                    <Power aria-hidden="true" />
                  </Button>
                </Can>
              ) : null}
              <Can perm="device:edit">
                <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                  <Pencil aria-hidden="true" />
                </Button>
              </Can>
              <Can perm="device:delete">
                <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                  <Trash2 aria-hidden="true" />
                </Button>
              </Can>
            </>
          )
        }}
      />

      <DeviceFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
    </>
  )
}

export default function DevicePage() {
  const { t } = useTranslation()
  return (
    <PageContainer>
      <Tabs defaultValue="ledger" className="flex flex-col gap-3 md:gap-5">
        <TabsList className="w-full flex-wrap overflow-visible sm:w-fit">
          <TabsTrigger value="ledger" className="flex-1 sm:flex-none">
            {t('device.tab.ledger')}
          </TabsTrigger>
          <TabsTrigger value="points" className="flex-1 sm:flex-none">
            {t('device.tab.points')}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="ledger" className="flex flex-col gap-3 md:gap-5">
          <DeviceLedger />
        </TabsContent>
        <TabsContent value="points" className="flex flex-col gap-3 md:gap-5">
          <PointsPanel />
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}
