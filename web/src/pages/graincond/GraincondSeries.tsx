import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ChartCard } from '@/framework/components/ChartCard'
import { TrendChart, type TrendSeries } from '@/framework/components/TrendChart'
import { Button } from '@/framework/ui/button'
import { Input } from '@/framework/ui/input'
import { Label } from '@/framework/ui/label'
import { useGraincondSeries, type SeriesGroup, type SeriesQuery } from './api'

interface SeriesRow {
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

/** 把按 metric 分组的序列合并成「同一时间点一行、每个 metric 一列」的表格，供 TrendChart 绘制。 */
function toChartData(series: SeriesGroup[], lang: string): { rows: SeriesRow[]; keys: string[] } {
  const byAt = new Map<string, SeriesRow>()
  for (const g of series) {
    for (const p of g.points) {
      const row = byAt.get(p.at) ?? { at: p.at, time: fmtAt(p.at, lang) }
      row[g.metric] = p.value
      byAt.set(p.at, row)
    }
  }
  const rows = Array.from(byAt.values()).sort((a, b) => a.at.localeCompare(b.at))
  return { rows, keys: series.map((g) => g.metric) }
}

/** 粮情趋势：按仓房 / 指标 / 时间窗从 GET /grainconds/series 取曲线序列并绘图。 */
export function GraincondSeries() {
  const { t, i18n } = useTranslation()
  const [warehouse, setWarehouse] = useState('')
  const [metric, setMetric] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [applied, setApplied] = useState<SeriesQuery>({})
  const { data, isFetching } = useGraincondSeries(applied)

  const chart = useMemo(() => toChartData(data?.series ?? [], i18n.language), [data, i18n.language])
  const trendSeries: TrendSeries[] = chart.keys.map((k) => {
    const unit = data?.series.find((x) => x.metric === k)?.unit ?? ''
    const name = t(`graincond.metric.${k}`, { defaultValue: k })
    return { key: k, label: unit ? `${name} (${unit})` : name }
  })

  const search = () => {
    setApplied({
      warehouse: warehouse.trim() || undefined,
      metric: metric.trim() || undefined,
      from: from.trim() || undefined,
      to: to.trim() || undefined,
    })
  }
  const reset = () => {
    setWarehouse('')
    setMetric('')
    setFrom('')
    setTo('')
    setApplied({})
  }

  const range = data && (data.start || data.end) ? `${fmtAt(data.start, i18n.language)} ~ ${fmtAt(data.end, i18n.language)}` : ''

  return (
    <ChartCard title={t('graincond.series.title')}>
      <div className="flex flex-col gap-3">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="gc-series-warehouse">{t('graincond.series.warehouse')}</Label>
            <Input id="gc-series-warehouse" value={warehouse} placeholder={t('graincond.series.warehousePlaceholder')} onChange={(e) => setWarehouse(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="gc-series-metric">{t('graincond.series.metric')}</Label>
            <Input id="gc-series-metric" value={metric} placeholder={t('graincond.series.metricPlaceholder')} onChange={(e) => setMetric(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="gc-series-from">{t('graincond.series.from')}</Label>
            <Input id="gc-series-from" value={from} placeholder="2026-03-01" onChange={(e) => setFrom(e.target.value)} />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="gc-series-to">{t('graincond.series.to')}</Label>
            <Input id="gc-series-to" value={to} placeholder="2026-03-31" onChange={(e) => setTo(e.target.value)} />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-xs text-muted-foreground">{range ? t('graincond.series.range', { range }) : t('graincond.series.hint')}</span>
          <div className="flex gap-2">
            <Button type="button" variant="outline" onClick={reset} disabled={isFetching}>
              {t('graincond.series.reset')}
            </Button>
            <Button type="button" onClick={search} disabled={isFetching}>
              {t('graincond.series.query')}
            </Button>
          </div>
        </div>

        <TrendChart data={chart.rows} xKey="time" type="line" series={trendSeries} height={240} />
      </div>
    </ChartCard>
  )
}

export default GraincondSeries
