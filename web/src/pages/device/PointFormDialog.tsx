import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Switch } from '@/framework/ui/switch'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSavePoint, type DevicePoint, type DevicePointInput } from './api'

export interface PointFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  point: DevicePoint | null
}

interface FormValues {
  zone: string
  warehouse: string
  pointType: string
  unit: string
  protocol: string
  address: string
  range: string
  interval: string
  alarmHigh: string
  enabled: boolean
}

const empty: FormValues = {
  zone: '',
  warehouse: '',
  pointType: '',
  unit: '',
  protocol: '',
  address: '',
  range: '',
  interval: '',
  alarmHigh: '',
  enabled: true,
}

function toValues(p: DevicePoint): FormValues {
  return {
    zone: p.zone,
    warehouse: p.warehouse,
    pointType: p.pointType,
    unit: p.unit,
    protocol: p.protocol,
    address: p.address,
    range: p.range,
    interval: p.interval,
    alarmHigh: p.alarmHigh === null ? '' : String(p.alarmHigh),
    enabled: p.enabled,
  }
}

/** 组装导入请求体：device_code 是幂等键（保持原值，只读），其余字段取表单值。 */
function toBody(p: DevicePoint, v: FormValues): DevicePointInput {
  return {
    deviceCode: p.deviceCode,
    zone: v.zone.trim(),
    warehouse: v.warehouse.trim(),
    pointType: v.pointType.trim(),
    unit: v.unit.trim(),
    protocol: v.protocol.trim(),
    address: v.address.trim(),
    range: v.range.trim(),
    interval: v.interval.trim(),
    alarmHigh: v.alarmHigh.trim() === '' ? null : Number(v.alarmHigh.trim()),
    enabled: v.enabled,
  }
}

/** 行级编辑点表：按 device_code 幂等 upsert（提交走 POST /devices/points/import 单条）。 */
export function PointFormDialog({ open, onOpenChange, point }: PointFormDialogProps) {
  const { t } = useTranslation()
  const save = useSavePoint()

  const schema = useMemo(
    () =>
      z.object({
        zone: z.string().trim().max(128),
        warehouse: z.string().trim().max(128),
        pointType: z.string().trim().max(64).min(1, t('device.points.validation.pointTypeRequired')),
        unit: z.string().trim().max(32),
        protocol: z.string().trim().max(64),
        address: z.string().trim().max(255),
        range: z.string().trim().max(64),
        interval: z.string().trim().max(32),
        alarmHigh: z
          .string()
          .trim()
          .refine((v) => v === '' || !Number.isNaN(Number(v)), t('device.points.validation.alarmHighInvalid')),
        enabled: z.boolean(),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) form.reset(point ? toValues(point) : empty)
  }, [open, point, form])

  const onSubmit = form.handleSubmit(async (v) => {
    if (!point) return
    try {
      await save.mutateAsync(toBody(point, v))
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'device-point-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      size="lg"
      title={t('device.points.edit')}
      description={t('device.points.editDialog.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={save.isPending}>
            {save.isPending ? t('common.loading') : t('common.save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
          <FormGrid cols={2}>
            <div className="flex flex-col gap-1.5 md:col-span-2">
              <Label htmlFor="device-point-code">{t('device.points.field.deviceCode')}</Label>
              <Input id="device-point-code" value={point?.deviceCode ?? ''} readOnly disabled />
              <p className="text-xs text-muted-foreground">{t('device.points.editDialog.deviceCodeHint')}</p>
            </div>

            <FormField
              control={form.control}
              name="warehouse"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.warehouse')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="zone"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.zone')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="pointType"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.pointType')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="unit"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.unit')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="protocol"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.protocol')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="address"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.address')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="range"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.range')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="interval"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.interval')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="alarmHigh"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('device.points.field.alarmHigh')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} inputMode="decimal" type="number" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="enabled"
              render={({ field }) => (
                <FormItem className="md:col-span-2">
                  <FormLabel>{t('device.points.field.enabled')}</FormLabel>
                  <FormControl>
                    <Switch checked={field.value} onCheckedChange={field.onChange} />
                  </FormControl>
                </FormItem>
              )}
            />
          </FormGrid>
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}

export default PointFormDialog
