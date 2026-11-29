import { useEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router-dom'
import { Minimize2, Pause, Play } from 'lucide-react'
import type { EChartsCoreOption } from 'echarts/core'
import { PageHeader } from '@/framework/components/PageHeader'
import { Button } from '@/framework/ui/button'
import { FullscreenButton } from './FullscreenShell'
import { Tabs, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import { EChart, chartColors } from './EChart'
import { buildTrend, useRecentAlarms, useRecentGrainConds, useScreenOverview } from './api'

type Scene = 'overview' | 'grain' | 'alarm' | 'cockpit'

const SCENES: Scene[] = ['overview', 'grain', 'alarm', 'cockpit']
const LEVELS = ['low', 'medium', 'high', 'critical']
const DAYS = ['D-6', 'D-5', 'D-4', 'D-3', 'D-2', 'D-1', 'D']
const ROTATE_MS = 12_000

// 演示序列：接入点表测点后由采集服务提供真实序列（页面底部有说明）。
const TEMP_W1 = [21.2, 21.8, 22.4, 23.1, 22.6, 22.1, 21.7]
const TEMP_W2 = [19.8, 20.1, 20.6, 21.2, 21.6, 21.1, 20.8]
const TEMP_W3 = [24.1, 24.6, 25.2, 25.8, 26.1, 25.4, 24.9]
const HUMIDITY_W1 = [58, 57, 59, 61, 60, 58, 57]
const GAS_VALUES = [20.9, 0.4, 78.2, 0]

/** 无采集数据时的演示序列（页脚会显式标注）。 */
const DEMO_TREND = { labels: DAYS, temp: [TEMP_W1, TEMP_W2, TEMP_W3], humidity: HUMIDITY_W1 }

// 冒烟测试接缝（仅 DEV）：e2e/smoke.mjs 直接断言 buildTrend 的两条分支（真数据 / 回落演示）。
if (import.meta.env.DEV) Reflect.set(globalThis, '__buildTrend', buildTrend)

interface LineSeries {
  name: string
  type: 'line'
  smooth: boolean
  data: number[]
  yAxisIndex?: number
}

const LEVEL_BADGE: Record<string, string> = {
  low: 'border-chart-3/30 bg-chart-3/10 text-chart-3',
  medium: 'border-chart-4/30 bg-chart-4/10 text-chart-4',
  high: 'border-destructive/30 bg-destructive/10 text-destructive',
  critical: 'border-destructive/30 bg-destructive/10 text-destructive',
}

const num = (v: number | null | undefined, digits = 0) =>
  typeof v === 'number' && Number.isFinite(v)
    ? v.toLocaleString(undefined, { minimumFractionDigits: digits, maximumFractionDigits: digits })
    : '—'

interface Tile {
  label: string
  value: string
  hint: string
}

function TileRow({ items, className }: { items: Tile[]; className: string }) {
  return (
    <div className={className}>
      {items.map((item) => (
        <div key={item.label} className="rounded-lg border border-border bg-card p-4">
          <div className="text-sm text-muted-foreground">{item.label}</div>
          <div className="num mt-1 text-2xl font-semibold text-foreground">{item.value}</div>
          <div className="mt-1 text-xs text-muted-foreground">{item.hint}</div>
        </div>
      ))}
    </div>
  )
}

export default function ScreenPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const palette = chartColors()
  const [scene, setScene] = useState<Scene>('overview')
  const [rotate, setRotate] = useState(true)

  const overview = useScreenOverview()
  const alarms = useRecentAlarms()
  const conds = useRecentGrainConds()
  const ov = overview.data
  // 有采集记录即用真序列，否则回落演示序列（trend.real 决定页脚文案，见 docs-biz/09）。
  const trend = useMemo(() => buildTrend(conds.data?.list ?? [], DEMO_TREND), [conds.data])

  // 多场景自动轮播：暂停即停表；切换场景不影响数据请求。
  useEffect(() => {
    if (!rotate) return
    const timer = window.setInterval(() => {
      setScene((cur) => SCENES[(SCENES.indexOf(cur) + 1) % SCENES.length] as Scene)
    }, ROTATE_MS)
    return () => window.clearInterval(timer)
  }, [rotate])

  const rows = alarms.data?.list ?? []
  const openCount = rows.filter((a) => a.status === 'open').length
  const onlineRate = ov && ov.devices > 0 ? (ov.onlineDevices / ov.devices) * 100 : null
  const levelText = (lv: string) => (LEVELS.includes(lv) ? t('screen.level.' + lv) : lv)
  const statusText = (st: string) =>
    st === 'open'
      ? t('screen.list.statusOpen')
      : st === 'acked'
        ? t('screen.list.statusAcked')
        : st === 'resolved'
          ? t('screen.list.statusResolved')
          : st

  const tempSeries = useMemo<LineSeries[]>(
    () =>
      trend.temp.map((data, i) => ({
        name: trend.names[i] || t('screen.chart.warehouse' + (i + 1)),
        type: 'line',
        smooth: true,
        data,
      })),
    [trend, t],
  )

  const tempOption = useMemo<EChartsCoreOption>(
    () => ({
      color: palette,
      tooltip: { trigger: 'axis' },
      legend: { top: 0, type: 'scroll' },
      grid: { left: 48, right: 24, top: 40, bottom: 28 },
      xAxis: { type: 'category', data: trend.labels },
      yAxis: { type: 'value', name: 'C' },
      series: tempSeries,
    }),
    [palette, tempSeries, trend],
  )

  const tempHumidityOption = useMemo<EChartsCoreOption>(
    () => ({
      color: palette,
      tooltip: { trigger: 'axis' },
      legend: { top: 0, type: 'scroll' },
      grid: { left: 48, right: 56, top: 40, bottom: 28 },
      xAxis: { type: 'category', data: trend.labels },
      yAxis: [
        { type: 'value', name: 'C' },
        { type: 'value', name: '%', max: 100 },
      ],
      series: [...tempSeries, { name: t('screen.chart.humidity'), type: 'line', smooth: true, yAxisIndex: 1, data: trend.humidity }],
    }),
    [palette, t, tempSeries, trend],
  )

  const gasOption = useMemo<EChartsCoreOption>(
    () => ({
      color: palette,
      tooltip: { trigger: 'axis' },
      grid: { left: 48, right: 24, top: 24, bottom: 28 },
      xAxis: { type: 'category', data: [t('screen.gas.o2'), t('screen.gas.co2'), t('screen.gas.n2'), t('screen.gas.ph3')] },
      yAxis: { type: 'value' },
      series: [{ type: 'bar', data: GAS_VALUES, barWidth: '46%' }],
    }),
    [palette, t],
  )

  const levelOption = useMemo<EChartsCoreOption>(() => {
    const data = LEVELS.map((lv) => Number(ov?.alarmsByLevel?.[lv] ?? 0))
    return {
      color: palette,
      tooltip: { trigger: 'axis' },
      grid: { left: 44, right: 16, top: 24, bottom: 28 },
      xAxis: { type: 'category', data: LEVELS.map((lv) => t('screen.level.' + lv)) },
      yAxis: { type: 'value', minInterval: 1 },
      series: [{ type: 'bar', data, barWidth: '46%' }],
    }
  }, [ov, palette, t])

  const overviewTiles: Tile[] = [
    { label: t('screen.kpi.stock'), value: num(ov?.stockTotal) + ' t', hint: t('screen.kpi.stockHint') },
    { label: t('screen.kpi.warehouses'), value: num(ov?.warehouses), hint: t('screen.kpi.warehousesHint') },
    { label: t('screen.kpi.alarms'), value: num(alarms.isSuccess ? openCount : ov?.alarmsToday), hint: t('screen.kpi.alarmsHint') },
    { label: t('screen.kpi.onlineRate'), value: onlineRate === null ? '—' : num(onlineRate, 1) + '%', hint: t('screen.kpi.onlineRateHint') },
  ]

  const grainTiles: Tile[] = [
    { label: t('screen.kpi.avgTemp'), value: num(ov?.avgGrainTemp, 1) + ' ℃', hint: t('screen.kpi.avgTempHint') },
    { label: t('screen.kpi.devices'), value: num(ov?.devices), hint: t('screen.kpi.devicesHint') },
    { label: t('screen.kpi.onlineRate'), value: onlineRate === null ? '—' : num(onlineRate, 1) + '%', hint: t('screen.kpi.onlineRateHint') },
  ]

  const cockpitTiles: Tile[] = [
    { label: t('screen.kpi.stock'), value: num(ov?.stockTotal) + ' t', hint: t('screen.kpi.stockHint') },
    { label: t('screen.kpi.warehouses'), value: num(ov?.warehouses), hint: t('screen.kpi.warehousesHint') },
    { label: t('screen.kpi.todayAlarms'), value: num(ov?.alarmsToday), hint: t('screen.kpi.todayAlarmsHint') },
    { label: t('screen.kpi.avgTemp'), value: num(ov?.avgGrainTemp, 1) + ' ℃', hint: t('screen.kpi.avgTempHint') },
  ]

  const sceneBody = () => {
    if (scene === 'grain') {
      return (
        <div className="flex flex-1 flex-col gap-3 md:gap-4">
          <TileRow items={grainTiles} className="grid grid-cols-2 gap-3 md:grid-cols-3 md:gap-4" />
          <div className="grid flex-1 grid-cols-1 gap-3 md:grid-cols-3 md:gap-4">
            <section className="rounded-lg border border-border bg-card p-4 md:col-span-2">
              <div className="mb-2 text-sm font-medium text-foreground">{t('screen.chart.tempHumidityTitle')}</div>
              <EChart option={tempHumidityOption} height={300} />
            </section>
            <section className="rounded-lg border border-border bg-card p-4">
              <div className="mb-2 text-sm font-medium text-foreground">{t('screen.chart.gasTitle')}</div>
              <EChart option={gasOption} height={300} />
            </section>
          </div>
        </div>
      )
    }
    if (scene === 'alarm') {
      return (
        <div className="flex flex-1 flex-col gap-3 md:gap-4">
          <div className="grid grid-cols-2 gap-3 md:grid-cols-4 md:gap-4">
            {LEVELS.map((lv) => (
              <div key={lv} className="rounded-lg border border-border bg-card p-4">
                <div className="text-sm text-muted-foreground">{t('screen.level.' + lv)}</div>
                <div className="num mt-1 text-2xl font-semibold text-foreground">{num(Number(ov?.alarmsByLevel?.[lv] ?? 0))}</div>
                <div className="mt-1 text-xs text-muted-foreground">{t('screen.kpi.alarmsHint')}</div>
              </div>
            ))}
          </div>
          <section className="flex min-h-0 flex-1 flex-col rounded-lg border border-border bg-card p-4">
            <div className="mb-2 flex items-center justify-between gap-3">
              <span className="text-sm font-medium text-foreground">{t('screen.list.title')}</span>
              <span className="text-xs text-muted-foreground">{t('screen.list.count', { count: rows.length })}</span>
            </div>
            <div className="min-h-0 flex-1 overflow-auto">
              {rows.length === 0 ? (
                <p className="text-sm text-muted-foreground">{t('screen.list.empty')}</p>
              ) : (
                rows.map((row) => (
                  <div key={row.id} className="flex items-center justify-between gap-3 border-b border-border py-2 last:border-b-0">
                    <div className="min-w-0">
                      <div className="truncate text-sm text-foreground">{row.ruleName || row.metric}</div>
                      <div className="text-xs text-muted-foreground">
                        {row.metric} · {statusText(row.status)} · {row.createdAt}
                      </div>
                    </div>
                    <span
                      className={
                        'shrink-0 rounded-full border px-2 py-0.5 text-xs ' +
                        (LEVEL_BADGE[row.level] ?? 'border-border bg-muted text-muted-foreground')
                      }
                    >
                      {levelText(row.level)}
                    </span>
                  </div>
                ))
              )}
            </div>
          </section>
        </div>
      )
    }
    if (scene === 'cockpit') {
      return (
        <div className="flex flex-1 flex-col gap-3 md:gap-4">
          <TileRow items={cockpitTiles} className="grid grid-cols-2 gap-3 md:grid-cols-4 md:gap-4" />
          <div className="grid flex-1 grid-cols-1 gap-3 md:grid-cols-2 md:gap-4">
            <section className="rounded-lg border border-border bg-card p-4">
              <div className="mb-2 text-sm font-medium text-foreground">{t('screen.chart.alarmTitle')}</div>
              <EChart option={levelOption} height={260} />
            </section>
            <section className="flex flex-col gap-4 rounded-lg border border-border bg-card p-4">
              <div>
                <div className="flex items-center justify-between gap-3">
                  <span className="text-sm font-medium text-foreground">{t('screen.onlineRate')}</span>
                  <span className="num text-sm text-foreground">{onlineRate === null ? '—' : num(onlineRate, 1) + '%'}</span>
                </div>
                <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-muted">
                  <div
                    className="h-2 rounded-full bg-primary"
                    style={{ width: (onlineRate === null ? 0 : Math.min(100, Math.max(0, onlineRate))) + '%' }}
                  />
                </div>
                <div className="mt-1 text-xs text-muted-foreground">
                  {num(ov?.onlineDevices)} / {num(ov?.devices)} · {t('screen.kpi.devicesHint')}
                </div>
              </div>
              <EChart option={tempOption} height={220} />
            </section>
          </div>
        </div>
      )
    }
    return (
      <div className="flex flex-1 flex-col gap-3 md:gap-4">
        <TileRow items={overviewTiles} className="grid grid-cols-2 gap-3 md:grid-cols-4 md:gap-4" />
        <div className="grid flex-1 grid-cols-1 gap-3 md:grid-cols-2 md:gap-4">
          <section className="rounded-lg border border-border bg-card p-4">
            <div className="mb-2 text-sm font-medium text-foreground">{t('screen.chart.tempTitle')}</div>
            <EChart option={tempOption} height={280} />
          </section>
          <section className="rounded-lg border border-border bg-card p-4">
            <div className="mb-2 text-sm font-medium text-foreground">{t('screen.chart.alarmTitle')}</div>
            <EChart option={levelOption} height={280} />
          </section>
        </div>
      </div>
    )
  }

  return (
    <div className="fixed inset-0 z-40 flex flex-col gap-3 overflow-auto bg-background p-3 md:gap-5 md:p-6">
      <PageHeader
        title={t('screen.menu')}
        description={t('screen.description')}
        actions={
          <>
            <Button variant="outline" onClick={() => setRotate((v) => !v)}>
              {rotate ? <Pause className="me-1 h-4 w-4" /> : <Play className="me-1 h-4 w-4" />}
              {rotate ? t('screen.rotate.pause') : t('screen.rotate.play')}
            </Button>
            <FullscreenButton namespace="screen" />
            <Button variant="outline" onClick={() => navigate(-1)}>
              <Minimize2 className="me-1 h-4 w-4" />
              {t('screen.exit')}
            </Button>
          </>
        }
      />
      <Tabs value={scene} onValueChange={(v) => setScene(v as Scene)}>
        <TabsList>
          {SCENES.map((s) => (
            <TabsTrigger key={s} value={s}>
              {t('screen.scene.' + s)}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      {sceneBody()}
      <p className="text-xs text-muted-foreground">
        {trend.real ? t('screen.liveNote', { count: trend.rows }) : t('screen.demoNote')}
      </p>
    </div>
  )
}
