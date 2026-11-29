import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Switch } from '@/framework/ui/switch'
import {
  previewLossSurplus,
  useLossSurplusList,
  useLossSurplusSpec,
  useSaveLossSurplus,
  type LossSurplusForm,
  type LossSurplusResult,
} from './api'

export interface LossSurplusDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

type FormState = {
  warehouse: string
  positionCode: string
  batchNo: string
  grainType: string
  bizDate: string
  reason: string
  isOil: boolean
  inQty: string
  inMoisture: string
  inImpurity: string
  flatMoisture: string
  flatImpurity: string
  outMoisture: string
  outImpurity: string
  outQty: string
  naturalLossRate: string
}

type NumericKey = 'inQty' | 'outQty' | 'inMoisture' | 'inImpurity' | 'flatMoisture' | 'flatImpurity' | 'outMoisture' | 'outImpurity' | 'naturalLossRate'

const initial: FormState = {
  warehouse: '',
  positionCode: '',
  batchNo: '',
  grainType: '',
  bizDate: '',
  reason: '',
  isOil: false,
  inQty: '',
  inMoisture: '',
  inImpurity: '',
  flatMoisture: '',
  flatImpurity: '',
  outMoisture: '',
  outImpurity: '',
  outQty: '',
  naturalLossRate: '',
}

const num = (v: string) => Number(v) || 0
const fmt = (n: number) => String(Math.round(n * 1000) / 1000)

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-sm font-medium text-foreground">{label}</span>
      {children}
    </label>
  )
}

/** 储存损耗溢余核算（国粮仓规〔2025〕296 号）：录入出入库计量与水杂 → 试算 → 生成损溢单。 */
export function LossSurplusDialog({ open, onOpenChange }: LossSurplusDialogProps) {
  const { t } = useTranslation()
  const { data: spec } = useLossSurplusSpec()
  const save = useSaveLossSurplus()
  const { data: recent } = useLossSurplusList({ page: 1, pageSize: 5 })
  const [form, setForm] = useState<FormState>(initial)
  const [result, setResult] = useState<LossSurplusResult | null>(null)

  const set = (k: keyof FormState) => (v: string | boolean) => setForm((s) => ({ ...s, [k]: v } as FormState))

  const toBody = (): LossSurplusForm => ({
    warehouse: form.warehouse.trim(),
    positionCode: form.positionCode.trim(),
    batchNo: form.batchNo.trim(),
    grainType: form.grainType.trim(),
    bizDate: form.bizDate || null,
    reason: form.reason.trim(),
    isOil: form.isOil,
    inQty: num(form.inQty),
    inMoisture: num(form.inMoisture),
    inImpurity: num(form.inImpurity),
    flatMoisture: num(form.flatMoisture),
    flatImpurity: num(form.flatImpurity),
    outMoisture: num(form.outMoisture),
    outImpurity: num(form.outImpurity),
    outQty: num(form.outQty),
    naturalLossRate: num(form.naturalLossRate),
  })

  const onPreview = async () => {
    try {
      setResult(await previewLossSurplus(toBody()))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const onSave = async () => {
    if (!form.warehouse.trim()) {
      toast.error(t('stock.validation.warehouseRequired'))
      return
    }
    try {
      await save.mutateAsync(toBody())
      toast.success(t('common.operateSuccess'))
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('common.operateFailed'))
    }
  }

  const numericFields: { k: NumericKey; label: string }[] = [
    { k: 'inQty', label: t('stock.loss.inQty') },
    { k: 'outQty', label: t('stock.loss.outQty') },
    { k: 'inMoisture', label: t('stock.loss.inMoisture') },
    { k: 'inImpurity', label: t('stock.loss.inImpurity') },
    { k: 'flatMoisture', label: t('stock.loss.flatMoisture') },
    { k: 'flatImpurity', label: t('stock.loss.flatImpurity') },
    { k: 'outMoisture', label: t('stock.loss.outMoisture') },
    { k: 'outImpurity', label: t('stock.loss.outImpurity') },
    { k: 'naturalLossRate', label: t('stock.loss.naturalLossRate') },
  ]

  const rows = result
    ? [
        { k: 'stock.loss.flatQty', v: fmt(result.flatQty) },
        { k: 'stock.loss.storageLoss', v: fmt(result.storageLoss) },
        { k: 'stock.loss.storageLossRate', v: fmt(result.storageLossRate) },
        { k: 'stock.loss.reasonableLoss', v: fmt(result.reasonableLoss) },
        { k: 'stock.loss.excessLoss', v: fmt(result.excessLoss) },
        { k: 'stock.loss.storageSurplus', v: fmt(result.storageSurplus) },
        { k: 'stock.loss.reasonableSurplus', v: fmt(result.reasonableSurplus) },
        { k: 'stock.loss.excessSurplus', v: fmt(result.excessSurplus) },
        { k: 'stock.loss.verdictLabel', v: t('stock.loss.verdict.' + result.verdict) },
      ]
    : []

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('stock.loss.title')}
      description={t('stock.loss.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
          <Button type="button" variant="outline" onClick={onPreview}>
            {t('stock.loss.preview')}
          </Button>
          <Button type="button" onClick={onSave} disabled={save.isPending}>
            {t('stock.loss.save')}
          </Button>
        </>
      }
    >
      <FormLayout>
        <FormGrid cols={2}>
          <Field label={t('stock.field.warehouse')}>
            <Input value={form.warehouse} onChange={(e) => set('warehouse')(e.target.value)} />
          </Field>
          <Field label={t('stock.loss.positionCode')}>
            <Input value={form.positionCode} onChange={(e) => set('positionCode')(e.target.value)} />
          </Field>
          <Field label={t('stock.field.grainType')}>
            <Input value={form.grainType} onChange={(e) => set('grainType')(e.target.value)} />
          </Field>
          <Field label={t('stock.field.batchNo')}>
            <Input value={form.batchNo} onChange={(e) => set('batchNo')(e.target.value)} />
          </Field>
          <Field label={t('stock.loss.bizDate')}>
            <Input value={form.bizDate} onChange={(e) => set('bizDate')(e.target.value)} placeholder="YYYY-MM-DD" />
          </Field>
          <Field label={t('stock.loss.reason')}>
            <Input value={form.reason} onChange={(e) => set('reason')(e.target.value)} />
          </Field>
          {numericFields.map((n) => (
            <Field key={n.k} label={n.label}>
              <Input type="number" inputMode="decimal" step="any" value={form[n.k]} onChange={(e) => set(n.k)(e.target.value)} />
            </Field>
          ))}
        </FormGrid>
        <div className="flex items-center gap-3">
          <Switch id="loss-oil" checked={form.isOil} onCheckedChange={(v) => set('isOil')(v)} />
          <Label htmlFor="loss-oil">{t('stock.loss.isOil')}</Label>
        </div>
        {spec ? <p className="text-xs text-muted-foreground">{spec.disclaimer}</p> : null}
        {result ? (
          <dl className="grid grid-cols-2 gap-3 md:grid-cols-3">
            {rows.map((row) => (
              <div key={row.k} className="flex flex-col gap-0.5">
                <dt className="text-xs text-muted-foreground">{t(row.k)}</dt>
                <dd className="num text-sm text-foreground">{row.v}</dd>
              </div>
            ))}
          </dl>
        ) : null}
        {recent && recent.list.length > 0 ? (
          <div className="flex flex-col gap-1">
            <p className="text-sm font-medium text-foreground">{t('stock.loss.recent')}</p>
            <ul className="flex flex-col gap-1 text-xs text-muted-foreground">
              {recent.list.map((x) => (
                <li key={x.id} className="flex justify-between gap-2">
                  <span className="truncate">
                    {x.warehouse} {x.grainType} {x.batchNo}
                  </span>
                  <span>{t('stock.loss.verdict.' + x.verdict)}</span>
                </li>
              ))}
            </ul>
          </div>
        ) : null}
      </FormLayout>
    </ResponsiveDialog>
  )
}
