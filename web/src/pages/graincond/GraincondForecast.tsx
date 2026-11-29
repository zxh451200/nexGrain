import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ChartCard } from '@/framework/components/ChartCard'
import { TrendChart, type TrendSeries } from '@/framework/components/TrendChart'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { useGraincondForecast, type ForecastQuery, type ForecastResponse, type ForecastRisk } from './api'

type ForecastLevel = ForecastRisk['level']

/** 等级 -> 徽标 variant：low 绿 / medium 蓝 / high 橙 / critical 红。 */
const LEVEL_VARIANT: Record<ForecastLevel, 'success' | 'info' | 'warning' | 'destructive'> = {
  low: 'success',
  medium: 'info',
  high: 'warning',
  critical: 'destructive',
}

interface ForecastRow {
  at: string
  time: string
  [metric: string]: string | number
}

function fmtAt(v: string, lang: string): string {
  if (!v) return '-'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return v
  return new Intl.DateTimeFormat(lang, { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }).format(d)
}

/** 把各 metric 的预测点合并成「同一时间点一行、每个 metric 一列」的表格，供 TrendChart 绘制。 */
function toChartData(series: ForecastResponse['series'], lang: string): { rows: ForecastRow[]; keys: string[] } {
  const byAt = new Map<string, ForecastRow>()
  for (const g of series) {
    for (const p of g.predicted) {
      const row = byAt.get(p.at) ?? { at: p.at, time: fmtAt(p.at, lang) }
      row[g.metric] = p.value
      byAt.set(p.at, row)
    }
  }
  const rows = Array.from(byAt.values()).sort((a, b) => a.at.localeCompare(b.at))
  return { rows, keys: series.map((g) => g.metric) }
}

/** 粮情趋势预测：按仓房 / 指标 / 预测步数 / 步长从 GET /grainconds/forecast 取线性外推序列并绘图。 */
export function GraincondForecast() {
  const { t, i18n } = useTranslation()
  const [warehouse, setWarehouse] = useState('')
  const [metric, setMetric] = useState('')
  const [horizon, setHorizon] = useState('')
  const [step, setStep] = useState('')
  const [applied, setApplied] = useState<ForecastQuery>({})
  const { data, isFetching } = useGraincondForecast(applied)

  const chart = useMemo(() => toChartData(data?.series ?? [], i18n.language), [data, i18n.language])
  const trendSeries: TrendSeries[] = chart.keys.map((k) => {
    const unit = data?.series.find((x) => x.metric === k)?.unit ?? ''
    const name = t(`graincond.metric.${k}`, { defaultValue: k })
    return { key: k, label: unit ? `${name} (${unit})` : name }
  })

  const search = () => {
    const rawHorizon = horizon.trim()
    const horizonNum = rawHorizon ? Number(rawHorizon) : Number.NaN
    setApplied({
      warehouse: warehouse.trim() || undefined,
      metric: metric.trim() || undefined,
      horizon: Number.isFinite(horizonNum) ? horizonNum : undefined,
      step: step.trim() || undefined,
    })
  }
  const reset = () => {
    setWarehouse('')
    setMetric('')
    setHorizon('')
    setStep('')
    setApplied({})
  }

  const risks = data
    ? [
        { key: 'mold', label: t('graincond.forecast.risk.mold'), risk: data.risks.mold },
        { key: 'pest', label: t('graincond.forecast.risk.pest'), risk: data.risks.pest },
        ...(data.condensation
          ? [{ key: 'condensation', label: t('graincond.forecast.risk.condensation'), risk: data.condensation }]
          : []),
      ]
    : []
  const advice = data?.advice ?? []

  return (
    <ChartCard title={t('graincond.forecast.title')}>
      <div className="flex flex-col gap-3">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="gc-forecast-warehouse">{t('graincond.forecast.warehouse')}</Label>
            <Input id="gc-forecast-warehouse" value={warehouse} placeholder={t('graincond.forecast.warehousePlaceholder')} onChange={(e) => setWarehouse(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="gc-forecast-metric">{t('graincond.forecast.metric')}</Label>
            <Input id="gc-forecast-metric" value={metric} placeholder={t('graincond.forecast.metricPlaceholder')} onChange={(e) => setMetric(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="gc-forecast-horizon">{t('graincond.forecast.horizon')}</Label>
            <Input id="gc-forecast-horizon" type="number" min={1} max={48} inputMode="numeric" value={horizon} placeholder={t('graincond.forecast.horizonPlaceholder')} onChange={(e) => setHorizon(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="gc-forecast-step">{t('graincond.forecast.step')}</Label>
            <Input id="gc-forecast-step" value={step} placeholder={t('graincond.forecast.stepPlaceholder')} onChange={(e) => setStep(e.target.value)} />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-xs text-muted-foreground">{t('graincond.forecast.hint')}</span>
          <div className="flex gap-2">
            <Button type="button" variant="outline" onClick={reset} disabled={isFetching}>
              {t('graincond.forecast.reset')}
            </Button>
            <Button type="button" onClick={search} disabled={isFetching}>
              {t('graincond.forecast.query')}
            </Button>
          </div>
        </div>

        <TrendChart data={chart.rows} xKey="time" type="line" series={trendSeries} height={240} />

        {data?.series.length ? (
          <div className="flex flex-wrap gap-2">
            {data.series.map((s) => (
              <Badge key={s.metric} variant="outline">
                {t(`graincond.metric.${s.metric}`, { defaultValue: s.metric })}
                {' · '}
                {t(`graincond.forecast.trend.${s.trend}`)}
              </Badge>
            ))}
          </div>
        ) : null}

        {risks.length ? (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            {risks.map((r) => (
              <span key={r.key} className="inline-flex items-center gap-1.5 text-sm text-muted-foreground">
                {r.label}
                <Badge variant={LEVEL_VARIANT[r.risk.level]}>{t(`graincond.forecast.level.${r.risk.level}`)}</Badge>
                <span className="num">{r.risk.score}</span>
              </span>
            ))}
          </div>
        ) : null}

        <div className="flex flex-col gap-1">
          <span className="text-sm font-medium text-foreground">{t('graincond.forecast.advice.title')}</span>
          {advice.length ? (
            <ul className="flex list-disc flex-col gap-1 ps-5 text-sm text-muted-foreground">
              {advice.map((a, i) => (
                <li key={i}>{a}</li>
              ))}
            </ul>
          ) : (
            <span className="text-sm text-muted-foreground">{t('graincond.forecast.advice.empty')}</span>
          )}
        </div>
      </div>
    </ChartCard>
  )
}

export default GraincondForecast