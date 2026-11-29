import { useState, type ChangeEvent, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { TriangleAlert, Wind } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/framework/ui/alert'
import { Button } from '@/framework/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/framework/ui/card'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { EmptyState } from '@/framework/components/EmptyState'
import { FormGrid, FormLayout } from '@/framework/components/FormLayout'
import { DUCT_KINDS, GRAIN_KINDS, useAirflowSim, type AirflowConfig, type DuctKind, type GrainKind } from './api'

/** 数字输入字段（字符串态，提交时再转数值，避免编辑中的 NaN）。 */
const NUMERIC_FIELDS = [
  'lengthM',
  'widthM',
  'heightM',
  'ductCount',
  'fanFlowM3H',
  'fanPressurePa',
  'airTempC',
  'grainTempC',
  'targetTempC',
  'moisturePct',
  'durationH',
] as const
type NumericField = (typeof NUMERIC_FIELDS)[number]

interface FormState extends Record<NumericField, string> {
  grain: GrainKind
  duct: DuctKind
}

const DEFAULT_FORM: FormState = {
  lengthM: '10',
  widthM: '6',
  heightM: '4',
  ductCount: '1',
  fanFlowM3H: '3000',
  fanPressurePa: '1200',
  airTempC: '12',
  grainTempC: '24',
  targetTempC: '18',
  moisturePct: '13.5',
  durationH: '12',
  grain: 'paddy',
  duct: 'floor',
}

function toNumber(value: string): number {
  const n = Number.parseFloat(value)
  return Number.isFinite(n) ? n : 0
}

function toConfig(form: FormState): AirflowConfig {
  return {
    lengthM: toNumber(form.lengthM),
    widthM: toNumber(form.widthM),
    heightM: toNumber(form.heightM),
    grain: form.grain,
    porosity: 0,
    bulkDensity: 0,
    particleMM: 0,
    duct: form.duct,
    ductCount: Math.round(toNumber(form.ductCount)),
    fanFlowM3H: toNumber(form.fanFlowM3H),
    fanPressurePa: toNumber(form.fanPressurePa),
    airTempC: toNumber(form.airTempC),
    grainTempC: toNumber(form.grainTempC),
    targetTempC: toNumber(form.targetTempC),
    moisturePct: toNumber(form.moisturePct),
    durationH: toNumber(form.durationH),
  }
}

interface Tile {
  key: string
  label: string
  value: string
  hint?: string
}

/** 通风气流仿真正文面板：输入参数 → 调只读接口 → 展示速度场统计、阻力与降温进程。 */
export default function AirflowPanel() {
  const { t } = useTranslation()
  const [form, setForm] = useState<FormState>(DEFAULT_FORM)
  const sim = useAirflowSim()

  const onText = (key: NumericField) => (e: ChangeEvent<HTMLInputElement>) =>
    setForm((prev) => ({ ...prev, [key]: e.target.value }))
  const onGrain = (value: string) => setForm((prev) => ({ ...prev, grain: value as GrainKind }))
  const onDuct = (value: string) => setForm((prev) => ({ ...prev, duct: value as DuctKind }))

  const onSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    sim.mutate(toConfig(form))
  }

  const onReset = () => {
    setForm(DEFAULT_FORM)
    sim.reset()
  }

  const result = sim.data
  const tiles: Tile[] = result
    ? [
        { key: 'avgSpeed', label: t('thermal3d.airflow.result.avgSpeed'), value: `${result.avgSpeed.toFixed(3)} ${t('thermal3d.airflow.unit.mps')}` },
        { key: 'maxSpeed', label: t('thermal3d.airflow.result.maxSpeed'), value: `${result.maxSpeed.toFixed(3)} ${t('thermal3d.airflow.unit.mps')}` },
        { key: 'airflowM3H', label: t('thermal3d.airflow.result.airflow'), value: `${result.airflowM3H.toFixed(0)} ${t('thermal3d.airflow.unit.m3h')}` },
        { key: 'pressureDropPa', label: t('thermal3d.airflow.result.pressureDrop'), value: `${result.pressureDropPa.toFixed(1)} ${t('thermal3d.airflow.unit.pa')}` },
        { key: 'flowRatio', label: t('thermal3d.airflow.result.flowRatio'), value: `${(result.achievableFlowRatio * 100).toFixed(0)} %` },
        { key: 'efficiency', label: t('thermal3d.airflow.result.efficiency'), value: `${(result.efficiency * 100).toFixed(1)} %` },
        { key: 'coolingHours', label: t('thermal3d.airflow.result.coolingHours'), value: `${result.coolingHours.toFixed(1)} ${t('thermal3d.airflow.unit.h')}` },
        { key: 'predictedTempC', label: t('thermal3d.airflow.result.predictedTemp'), value: `${result.predictedTempC.toFixed(1)} ${t('thermal3d.airflow.unit.c')}` },
        { key: 'frontHeightM', label: t('thermal3d.airflow.result.frontHeight'), value: `${result.frontHeightM.toFixed(2)} ${t('thermal3d.airflow.unit.m')}` },
        { key: 'deadZones', label: t('thermal3d.airflow.result.deadZones'), value: `${result.deadZones.length}`, hint: t('thermal3d.airflow.unit.cells') },
        { key: 'grid', label: t('thermal3d.airflow.result.grid'), value: `${result.gridX}×${result.gridY}×${result.gridZ}` },
      ]
    : []

  return (
    <div className="grid grid-cols-1 gap-3 md:gap-4 lg:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t('thermal3d.airflow.form.title')}</CardTitle>
          <CardDescription>{t('thermal3d.airflow.form.description')}</CardDescription>
        </CardHeader>
        <CardContent>
          <FormLayout onSubmit={onSubmit}>
            <FormGrid cols={2}>
              {NUMERIC_FIELDS.map((key) => (
                <div key={key} className="flex flex-col gap-1.5">
                  <Label htmlFor={`airflow-${key}`}>{t(`thermal3d.airflow.field.${key}`)}</Label>
                  <Input
                    id={`airflow-${key}`}
                    inputMode="decimal"
                    autoComplete="off"
                    value={form[key]}
                    onChange={onText(key)}
                  />
                </div>
              ))}
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="airflow-grain">{t('thermal3d.airflow.field.grain')}</Label>
                <Select value={form.grain} onValueChange={onGrain}>
                  <SelectTrigger id="airflow-grain">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {GRAIN_KINDS.map((g) => (
                      <SelectItem key={g} value={g}>
                        {t(`thermal3d.airflow.grain.${g}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="airflow-duct">{t('thermal3d.airflow.field.duct')}</Label>
                <Select value={form.duct} onValueChange={onDuct}>
                  <SelectTrigger id="airflow-duct">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {DUCT_KINDS.map((d) => (
                      <SelectItem key={d} value={d}>
                        {t(`thermal3d.airflow.duct.${d}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </FormGrid>

            <div className="flex flex-wrap gap-2">
              <Button type="submit" disabled={sim.isPending}>
                <Wind aria-hidden="true" />
                {sim.isPending ? t('thermal3d.airflow.form.running') : t('thermal3d.airflow.form.submit')}
              </Button>
              <Button type="button" variant="outline" onClick={onReset}>
                {t('thermal3d.airflow.form.reset')}
              </Button>
            </div>
          </FormLayout>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">{t('thermal3d.airflow.result.title')}</CardTitle>
          <CardDescription>{t('thermal3d.airflow.hint')}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {sim.isError ? (
            <Alert variant="destructive">
              <TriangleAlert aria-hidden="true" />
              <AlertTitle>{t('common.operateFailed')}</AlertTitle>
              <AlertDescription>{sim.error?.message}</AlertDescription>
            </Alert>
          ) : null}

          {result ? (
            <>
              {result.warnings.length > 0 ? (
                <Alert variant="warning">
                  <TriangleAlert aria-hidden="true" />
                  <AlertTitle>{t('thermal3d.airflow.result.warnings')}</AlertTitle>
                  <AlertDescription>
                    <ul className="list-disc space-y-1 ps-4">
                      {result.warnings.map((w) => (
                        <li key={w}>{w}</li>
                      ))}
                    </ul>
                  </AlertDescription>
                </Alert>
              ) : null}

              <div className="grid grid-cols-2 gap-2 md:grid-cols-3 md:gap-3">
                {tiles.map((tile) => (
                  <div key={tile.key} className="rounded-lg border border-border bg-muted/40 p-3">
                    <div className="text-xs text-muted-foreground">{tile.label}</div>
                    <div className="num mt-1 flex items-baseline gap-1 text-base font-semibold text-foreground">
                      <span>{tile.value}</span>
                      {tile.hint ? <span className="text-xs text-muted-foreground">{tile.hint}</span> : null}
                    </div>
                  </div>
                ))}
              </div>
            </>
          ) : (
            <EmptyState
              icon={<Wind className="size-6" aria-hidden="true" />}
              title={t('thermal3d.airflow.empty')}
              description={t('thermal3d.airflow.hint')}
            />
          )}
        </CardContent>
      </Card>
    </div>
  )
}