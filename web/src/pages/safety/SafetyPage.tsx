import { useMemo, useState } from 'react'
import { BadgeCheck, CheckCircle2, Download, ListChecks, Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { toast } from 'sonner'
import { Can } from '@/framework/auth/Can'
import { useConfirm } from '@/framework/components/ConfirmDialog'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { FilterBar } from '@/framework/components/FilterBar'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { useAsyncJob } from '@/framework/hooks/use-async-job'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { Input } from '@/framework/ui/input'
import { Textarea } from '@/framework/ui/textarea'
import {
  exportSafeties,
  useCreateHazard,
  useDeleteSafetys,
  useHazardStatus,
  useSafetyApprove,
  useSafetyClose,
  useSafetyHazards,
  useSafetyList,
  type Hazard,
  type Safety,
  type SafetyQuery,
} from './api'
import { SafetyFormDialog } from './SafetyFormDialog'

const STATUS_VARIANT: Record<string, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  open: 'destructive',
  closed: 'secondary',
  approved: 'default',
}

export default function SafetyPage() {
  const { t } = useTranslation()
  const confirm = useConfirm()
  const [draft, setDraft] = useState<SafetyQuery>({})
  const [filters, setFilters] = useState<SafetyQuery>({})
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const { data, isLoading } = useSafetyList({ ...filters, page, pageSize })
  const remove = useDeleteSafetys()
  const close = useSafetyClose()
  const approve = useSafetyApprove()
  const { start: startExportJob } = useAsyncJob()
  const [selected, setSelected] = useState<string[]>([])
  const [formOpen, setFormOpen] = useState(false)
  const [editing, setEditing] = useState<Safety | null>(null)
  const [hazardOpen, setHazardOpen] = useState(false)
  const [hazardFor, setHazardFor] = useState<Safety | null>(null)

  const openForm = (row: Safety | null) => {
    setEditing(row)
    setFormOpen(true)
  }

  const openHazards = (row: Safety) => {
    setHazardFor(row)
    setHazardOpen(true)
  }

  const onDelete = async (ids: string[]) => {
    if (!(await confirm({ destructive: true, description: t('common.deleteConfirm') }))) return
    try {
      await remove.mutateAsync(ids)
      setSelected((s) => s.filter((x) => !ids.includes(x)))
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onClose = async (row: Safety) => {
    if (!(await confirm({ description: t('safety.confirmClose') }))) return
    try {
      await close.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onApprove = async (row: Safety) => {
    if (!(await confirm({ description: t('safety.confirmApprove') }))) return
    try {
      await approve.mutateAsync(row.id)
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onExport = async () => {
    try {
      await startExportJob(() => exportSafeties(filters))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Safety>[] = [
    {
      key: 'title',
      title: t('safety.field.title'),
      mobile: 'title',
    },
    {
      key: 'category',
      title: t('safety.field.category'),
      mobile: 'sub',
    },
    {
      key: 'level',
      title: t('safety.field.level'),
    },
    {
      key: 'status',
      title: t('safety.field.status'),
      render: (r) => (
        <Badge variant={STATUS_VARIANT[r.status] ?? 'outline'}>
          {t(`safety.status.${r.status}`, { defaultValue: r.status })}
        </Badge>
      ),
    },
  ]

  return (
    <PageContainer>
      <PageHeader
        title={t('safety.menu')}
        description={t('safety.description')}
        actions={
          <>
            <Can perm="safety:edit">
              <Button variant="outline" onClick={onExport}>
                <Download aria-hidden="true" />
                {t('safety.action.export')}
              </Button>
            </Can>
            <Can perm="safety:edit">
              <Button onClick={() => openForm(null)}>
                <Plus aria-hidden="true" />
                {t('safety.action.add')}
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
          placeholder={t('safety.searchPlaceholder')}
          aria-label={t('common.keyword')}
        />
      </FilterBar>

      <DataTable
        columns={columns}
        data={data?.list ?? []}
        rowKey="id"
        loading={isLoading}
        columnSettingsKey="safety-list"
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
          <Can perm="safety:delete">
            <Button variant="destructive" size="sm" onClick={() => onDelete(ids)}>
              <Trash2 aria-hidden="true" />
              {t('common.delete')}
            </Button>
          </Can>
        )}
        emptyText={t('safety.empty')}
        rowActions={(r) => (
          <>
            <Can perm="safety:list">
              <Button
                variant="ghost"
                size="icon"
                className="min-h-11 md:min-h-0"
                aria-label={t('safety.hazard.action.ledger')}
                onClick={() => openHazards(r)}
              >
                <ListChecks aria-hidden="true" />
              </Button>
            </Can>
            {r.status !== 'closed' && r.status !== 'approved' ? (
              <Can perm="safety:edit">
                <Button
                  variant="ghost"
                  size="icon"
                  className="min-h-11 md:min-h-0"
                  aria-label={t('safety.action.close')}
                  onClick={() => onClose(r)}
                >
                  <CheckCircle2 aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
            {r.status !== 'approved' ? (
              <Can perm="safety:edit">
                <Button
                  variant="ghost"
                  size="icon"
                  className="min-h-11 md:min-h-0"
                  aria-label={t('safety.action.approve')}
                  onClick={() => onApprove(r)}
                >
                  <BadgeCheck aria-hidden="true" />
                </Button>
              </Can>
            ) : null}
            <Can perm="safety:edit">
              <Button variant="ghost" size="icon" className="min-h-11 md:min-h-0" aria-label={t('common.edit')} onClick={() => openForm(r)}>
                <Pencil aria-hidden="true" />
              </Button>
            </Can>
            <Can perm="safety:delete">
              <Button variant="ghost" size="icon" className="min-h-11 text-destructive md:min-h-0" aria-label={t('common.delete')} onClick={() => onDelete([r.id])}>
                <Trash2 aria-hidden="true" />
              </Button>
            </Can>
          </>
        )}
      />

      <SafetyFormDialog open={formOpen} onOpenChange={setFormOpen} editing={editing} />
      <SafetyHazardDialog open={hazardOpen} onOpenChange={setHazardOpen} record={hazardFor} />
    </PageContainer>
  )
}

const HAZARD_VARIANT: Record<string, 'default' | 'secondary' | 'destructive' | 'outline'> = {
  open: 'destructive',
  rectified: 'secondary',
  verified: 'default',
  closed: 'outline',
}

/** 隐患状态机的下一步动作（整改 / 验收 / 闭环）；终态 closed 无动作。 */
const HAZARD_STEP: Record<string, { to: 'rectified' | 'verified' | 'closed'; actionKey: string; confirmKey: string }> = {
  open: { to: 'rectified', actionKey: 'safety.hazard.action.rectify', confirmKey: 'safety.hazard.confirmRectify' },
  rectified: { to: 'verified', actionKey: 'safety.hazard.action.verify', confirmKey: 'safety.hazard.confirmVerify' },
  verified: { to: 'closed', actionKey: 'safety.hazard.action.close', confirmKey: 'safety.hazard.confirmClose' },
}

function fmtDate(v: string | null, lang: string) {
  if (!v) return '-'
  const d = new Date(v.length === 10 ? `${v}T00:00:00` : v.replace(' ', 'T'))
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

/** 隐患排查台账弹窗：列出某事项下的隐患明细，支持登记与按状态推进（整改 / 验收 / 闭环）。 */
function SafetyHazardDialog({
  open,
  onOpenChange,
  record,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  record: Safety | null
}) {
  const { t, i18n } = useTranslation()
  const confirm = useConfirm()
  const safetyId = open ? record?.id : null
  const { data, isLoading } = useSafetyHazards(safetyId)
  const change = useHazardStatus()
  const [adding, setAdding] = useState(false)

  const onAdvance = async (h: Hazard) => {
    const step = HAZARD_STEP[h.status]
    if (!step || !record) return
    if (!(await confirm({ description: t(step.confirmKey) }))) return
    try {
      await change.mutateAsync({ id: record.id, hazardId: h.id, status: step.to })
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const columns: Column<Hazard>[] = [
    {
      key: 'foundAt',
      title: t('safety.hazard.field.foundAt'),
      mobile: 'sub',
      render: (r) => <span className="num">{fmtDate(r.foundAt, i18n.language)}</span>,
    },
    {
      key: 'title',
      title: t('safety.hazard.field.title'),
      mobile: 'title',
    },
    {
      key: 'hazardType',
      title: t('safety.hazard.field.hazardType'),
    },
    {
      key: 'level',
      title: t('safety.hazard.field.level'),
    },
    {
      key: 'location',
      title: t('safety.hazard.field.location'),
    },
    {
      key: 'owner',
      title: t('safety.hazard.field.owner'),
      render: (r) => r.owner || '-',
    },
    {
      key: 'dueAt',
      title: t('safety.hazard.field.dueAt'),
      render: (r) => <span className="num">{fmtDate(r.dueAt, i18n.language)}</span>,
    },
    {
      key: 'status',
      title: t('safety.hazard.field.status'),
      render: (r) => (
        <Badge variant={HAZARD_VARIANT[r.status] ?? 'outline'}>
          {t(`safety.hazard.status.${r.status}`, { defaultValue: r.status })}
        </Badge>
      ),
    },
  ]

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('safety.hazard.ledger')}
      description={record?.title}
      footer={
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
          {t('common.close')}
        </Button>
      }
    >
      <div className="flex flex-col gap-4">
        <Can perm="safety:edit">
          <Button variant="outline" className="self-start" onClick={() => setAdding((v) => !v)}>
            <Plus aria-hidden="true" />
            {t('safety.hazard.add')}
          </Button>
        </Can>
        {adding && record ? (
          <HazardCreateForm safetyId={record.id} onDone={() => setAdding(false)} onCancel={() => setAdding(false)} />
        ) : null}
        <DataTable
          columns={columns}
          data={data?.items ?? []}
          rowKey="id"
          loading={isLoading}
          pagination={false}
          emptyText={t('safety.hazard.empty')}
          rowActions={(h) => {
            const step = HAZARD_STEP[h.status]
            if (!step) return null
            return (
              <Can perm="safety:edit">
                <Button variant="ghost" size="sm" className="min-h-11 md:min-h-0" onClick={() => onAdvance(h)}>
                  {t(step.actionKey)}
                </Button>
              </Can>
            )
          }}
        />
      </div>
    </ResponsiveDialog>
  )
}

interface HazardFormValues {
  title: string
  hazardType: string
  level: string
  location: string
  description: string
  measure: string
  owner: string
  dueAt: string
}

const emptyHazard: HazardFormValues = {
  title: '',
  hazardType: '',
  level: '',
  location: '',
  description: '',
  measure: '',
  owner: '',
  dueAt: '',
}

/** 隐患登记表单：内嵌在台账弹窗里，提交成功后刷新列表并收起。 */
function HazardCreateForm({ safetyId, onDone, onCancel }: { safetyId: string; onDone: () => void; onCancel: () => void }) {
  const { t } = useTranslation()
  const create = useCreateHazard()

  const schema = useMemo(
    () =>
      z.object({
        title: z.string().trim().max(255).min(1, t('safety.hazard.validation.titleRequired')),
        hazardType: z.string().trim().max(255),
        level: z.string().trim().max(255),
        location: z.string().trim().max(255),
        description: z.string().trim(),
        measure: z.string().trim(),
        owner: z.string().trim().max(255),
        dueAt: z.string().trim(),
      }),
    [t],
  )

  const form = useForm<HazardFormValues>({ resolver: zodResolver(schema) as never, defaultValues: emptyHazard })
  const formId = 'safety-hazard-form'

  const onSubmit = form.handleSubmit(async (v) => {
    try {
      await create.mutateAsync({
        id: safetyId,
        data: {
          title: v.title.trim(),
          hazardType: v.hazardType.trim(),
          level: v.level.trim(),
          location: v.location.trim(),
          description: v.description.trim(),
          measure: v.measure.trim(),
          owner: v.owner.trim(),
          dueAt: v.dueAt.trim() ? v.dueAt.trim() : null,
        },
      })
      toast.success(t('common.operateSuccess'))
      form.reset(emptyHazard)
      onDone()
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  return (
    <Form {...form}>
      <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint className="rounded-md border border-border p-4">
        <FormGrid cols={1}>
          <FormField
            control={form.control}
            name="title"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('safety.hazard.field.title')}</FormLabel>
                <FormControl>
                  <Input {...field} value={field.value as string} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="hazardType"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('safety.hazard.field.hazardType')}</FormLabel>
                <FormControl>
                  <Input {...field} value={field.value as string} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="level"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('safety.hazard.field.level')}</FormLabel>
                <FormControl>
                  <Input {...field} value={field.value as string} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="location"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('safety.hazard.field.location')}</FormLabel>
                <FormControl>
                  <Input {...field} value={field.value as string} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="owner"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('safety.hazard.field.owner')}</FormLabel>
                <FormControl>
                  <Input {...field} value={field.value as string} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="dueAt"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('safety.hazard.field.dueAt')}</FormLabel>
                <FormControl>
                  <Input type="date" {...field} value={field.value as string} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="description"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('safety.hazard.field.description')}</FormLabel>
                <FormControl>
                  <Textarea {...field} value={field.value as string} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <FormField
            control={form.control}
            name="measure"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t('safety.hazard.field.measure')}</FormLabel>
                <FormControl>
                  <Textarea {...field} value={field.value as string} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        </FormGrid>
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={onCancel}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" disabled={create.isPending}>
            {t('common.save')}
          </Button>
        </div>
      </FormLayout>
    </Form>
  )
}
