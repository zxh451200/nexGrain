import { useEffect, useMemo } from 'react'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { z } from 'zod'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DateTimePicker } from '@/framework/components/DateTimePicker'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { Textarea } from '@/framework/ui/textarea'
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/framework/ui/form'
import { useSaveStockio, type Stockio, type StockioForm } from './api'

export interface StockioFormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  editing?: Stockio | null
}

/** 单据类型：与后端 stockio.kind 编码一致（入库 / 出库 / 轮换 / 倒仓）。 */
const KINDS = ['in', 'out', 'rotate', 'transfer'] as const

interface FormValues {
  warehouse: string
  variety: string
  kind: string
  qty: string
  unit: string
  docNo: string
  counterparty: string
  planAt: string
  occurredAt: string
  operator: string
  remark: string
}

const empty: FormValues = {
  warehouse: '',
  variety: '',
  kind: 'in',
  qty: '',
  unit: '',
  docNo: '',
  counterparty: '',
  planAt: '',
  occurredAt: '',
  operator: '',
  remark: '',
}

function toValues(r: Stockio): FormValues {
  return {
    warehouse: r.warehouse,
    variety: r.variety,
    kind: r.kind,
    qty: String(r.qty),
    unit: r.unit,
    docNo: r.docNo,
    counterparty: r.counterparty,
    planAt: r.planAt ?? '',
    occurredAt: r.occurredAt ?? '',
    operator: r.operator,
    remark: r.remark,
  }
}

function toBody(v: FormValues): StockioForm {
  return {
    warehouse: v.warehouse.trim(),
    variety: v.variety.trim(),
    kind: v.kind.trim(),
    qty: Number(v.qty) || 0,
    unit: v.unit.trim(),
    docNo: v.docNo.trim(),
    counterparty: v.counterparty.trim(),
    planAt: v.planAt || null,
    occurredAt: v.occurredAt || null,
    operator: v.operator.trim(),
    remark: v.remark,
  }
}

export function StockioFormDialog({ open, onOpenChange, editing }: StockioFormDialogProps) {
  const { t } = useTranslation()
  const save = useSaveStockio()

  const schema = useMemo(
    () =>
      z.object({
        warehouse: z.string().trim().max(255).min(1, t('stockio.validation.warehouseRequired')),
        variety: z.string().trim().max(255),
        kind: z.string().trim().min(1, t('stockio.validation.kindRequired')),
        qty: z.string().regex(/^-?\d*\.?\d*$/),
        unit: z.string().trim().max(255),
        docNo: z.string().trim().max(255),
        counterparty: z.string().trim().max(255),
        planAt: z.string(),
        occurredAt: z.string(),
        operator: z.string().trim().max(255),
        remark: z.string(),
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

  const formId = 'stockio-form'

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={editing ? t('stockio.action.edit') : t('stockio.action.add')}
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
          <FormGrid cols={2}>
            <FormField
              control={form.control}
              name="warehouse"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.warehouse')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="variety"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.variety')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="kind"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.kind')}</FormLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <FormControl>
                      <SelectTrigger>
                        <SelectValue placeholder={t('stockio.field.kind')} />
                      </SelectTrigger>
                    </FormControl>
                    <SelectContent>
                      {KINDS.map((s) => (
                        <SelectItem key={s} value={s}>
                          {t(`stockio.kind.${s}`)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="qty"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.qty')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} type="number" inputMode="decimal" step="any" />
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
                  <FormLabel>{t('stockio.field.unit')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="docNo"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.docNo')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="counterparty"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.counterparty')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="planAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.planAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="occurredAt"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.occurredAt')}</FormLabel>
                  <FormControl>
                    <DateTimePicker value={field.value as string} onChange={field.onChange} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="operator"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.operator')}</FormLabel>
                  <FormControl>
                    <Input {...field} value={field.value as string} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={form.control}
              name="remark"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('stockio.field.remark')}</FormLabel>
                  <FormControl>
                    <Textarea rows={3} {...field} value={field.value as string} />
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
