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
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveBase, type Base, type BaseForm } from './api'

export interface BaseFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Base | null
}

interface FormValues {
  name: string
  zone: string
  grainType: string
  capacity: string
  status: string
  kqdm: string
  cfdm: string
  ajdh: string
  hwdm: string
  xzqh: string
  jd: string
  wd: string
  cflx: string
  cfzt: string
}

const empty: FormValues = {
  name: '',
  zone: '',
  grainType: '',
  capacity: '',
  status: '',
  kqdm: '',
  cfdm: '',
  ajdh: '',
  hwdm: '',
  xzqh: '',
  jd: '',
  wd: '',
  cflx: '',
  cfzt: '',
}

function toValues(r: Base): FormValues {
  return {
    name: r.name,
    zone: r.zone,
    grainType: r.grainType,
    capacity: String(r.capacity),
    status: r.status,
    kqdm: r.kqdm,
    cfdm: r.cfdm,
    ajdh: r.ajdh,
    hwdm: r.hwdm,
    xzqh: r.xzqh,
    jd: r.jd === null ? '' : String(r.jd),
    wd: r.wd === null ? '' : String(r.wd),
    cflx: r.cflx,
    cfzt: r.cfzt,
  }
}

function toBody(v: FormValues): BaseForm {
  return {
    name: v.name.trim(),
    zone: v.zone.trim(),
    grainType: v.grainType.trim(),
    capacity: Number(v.capacity) || 0,
    status: v.status.trim(),
    kqdm: v.kqdm.trim(),
    cfdm: v.cfdm.trim(),
    ajdh: v.ajdh.trim(),
    hwdm: v.hwdm.trim(),
    xzqh: v.xzqh.trim(),
    jd: v.jd.trim() === '' ? null : Number(v.jd),
    wd: v.wd.trim() === '' ? null : Number(v.wd),
    cflx: v.cflx.trim(),
    cfzt: v.cfzt.trim(),
  }
}

export function BaseFormDialog({ open, onOpenChange, editing }: BaseFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveBase()

  const schema = useMemo(
    () =>
      z.object({
        name: z.string().trim().max(255).min(1, t('base.validation.nameRequired')),
        zone: z.string().trim().max(255),
        grainType: z.string().trim().max(255),
        capacity: z.string().regex(/^-?\d*\.?\d*$/),
        status: z.string().trim().max(255),
        // 监管上报编码与地理字段：仅按上报长度上限做最轻约束，不臆造枚举校验。
        kqdm: z.string().trim().max(21),
        cfdm: z.string().trim().max(25),
        ajdh: z.string().trim().max(28),
        hwdm: z.string().trim().max(30),
        xzqh: z.string().trim().max(6),
        jd: z.string().regex(/^-?\d*\.?\d*$/),
        wd: z.string().regex(/^-?\d*\.?\d*$/),
        cflx: z.string().trim().max(255),
        cfzt: z.string().trim().max(255),
      }),
    [t],
  )

  const form = useForm<FormValues>({ resolver: zodResolver(schema) as never, defaultValues: empty })

  useEffect(() => {
    if (open) form.reset(editing ? toValues(editing) : empty)
  }, [open, editing, form])

  const onSubmit = form.handleSubmit(async (v) => {
    try {
      await save.mutateAsync({ id: editing?.id, data: toBody(v) })
      toast.success(t('common.operateSuccess'))
      onOpenChange(false)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  })

  const formId = 'base-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('base.action.edit') : t('base.action.add')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form={formId} disabled={save.isPending}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <Form {...form}>
        <FormLayout id={formId} onSubmit={onSubmit} showRequiredHint>
          <FormGrid cols={1}>
            <FormField
              control={form.control}
              name="name"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.name')}</FormLabel>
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
                  <FormLabel>{t('base.field.zone')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="grainType"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.grainType')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="capacity"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.capacity')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="status"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.status')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="kqdm"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.kqdm')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="cfdm"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.cfdm')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="ajdh"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.ajdh')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="hwdm"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.hwdm')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="xzqh"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.xzqh')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="jd"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.jd')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="wd"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.wd')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="cflx"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.cflx')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="cfzt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('base.field.cfzt')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          </FormGrid>
        </FormLayout>
      </Form>
    </ResponsiveDialog>
  )
}
