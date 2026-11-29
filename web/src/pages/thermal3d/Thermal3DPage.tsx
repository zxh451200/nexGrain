import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useQuery } from '@tanstack/react-query'
import { PageContainer, PageHeader } from '@/framework/components/PageHeader'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/framework/ui/tabs'
import { api } from '@/framework/request/http'
import { FullscreenButton } from '@/pages/screen/FullscreenShell'
import { Thermal3D, type ThermalField } from './Thermal3D'
import AirflowPanel from './AirflowPanel'

const RAMP_TOKENS = ['--chart-1', '--chart-2', '--chart-3', '--chart-4', '--chart-5']

function useThermalField() {
  return useQuery({
    queryKey: ['thermal3d', 'field'],
    queryFn: () => api.get<ThermalField>('/thermal3d/field'),
  })
}

export default function Thermal3DPage() {
  const { t } = useTranslation()
  const { data, isLoading } = useThermalField()

  const kpis = useMemo(() => {
    if (!data) return []
    const temps = data.samples.map((s) => s.temp)
    const avg = temps.length ? temps.reduce((a, b) => a + b, 0) / temps.length : 0
    const hotCount = data.samples.filter((s) => s.temp >= data.hot).length
    return [
      { key: 'max', label: t('thermal3d.kpi.max'), value: `${data.max.toFixed(1)} ℃`, hint: t('thermal3d.kpi.maxHint') },
      { key: 'min', label: t('thermal3d.kpi.min'), value: `${data.min.toFixed(1)} ℃`, hint: t('thermal3d.kpi.minHint') },
      { key: 'avg', label: t('thermal3d.kpi.avg'), value: `${avg.toFixed(1)} ℃`, hint: t('thermal3d.kpi.avgHint') },
      { key: 'hot', label: t('thermal3d.kpi.hot'), value: String(hotCount), hint: t('thermal3d.kpi.hotHint') },
    ]
  }, [data, t])

  return (
    <PageContainer>
      <PageHeader
        title={t('thermal3d.menu')}
        description={t('thermal3d.description')}
        actions={<FullscreenButton namespace="thermal3d" />}
      />

      <Tabs defaultValue="field">
        <TabsList>
          <TabsTrigger value="field">{t('thermal3d.tab.field')}</TabsTrigger>
          <TabsTrigger value="airflow">{t('thermal3d.tab.airflow')}</TabsTrigger>
        </TabsList>

        <TabsContent value="field">
          <div className="flex flex-col gap-3 md:gap-5">
            <div className="grid grid-cols-2 gap-3 md:grid-cols-4 md:gap-4">
              {kpis.map((kpi) => (
                <div key={kpi.key} className="rounded-lg border border-border bg-card p-4">
                  <div className="text-sm text-muted-foreground">{kpi.label}</div>
                  <div className="num mt-1 text-2xl font-semibold text-foreground">{kpi.value}</div>
                  <div className="mt-1 text-xs text-muted-foreground">{kpi.hint}</div>
                </div>
              ))}
            </div>

            <div className="rounded-lg border border-border bg-card p-3 md:p-4">
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <div className="text-sm font-medium text-foreground">{t('thermal3d.legend.title')}</div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-xs text-muted-foreground">{t('thermal3d.legend.low')}</span>
                  <div className="flex h-2.5 w-28 overflow-hidden rounded-full border border-border md:w-40">
                    {RAMP_TOKENS.map((token) => (
                      <span key={token} className="h-full flex-1" style={{ backgroundColor: `hsl(var(${token}))` }} />
                    ))}
                  </div>
                  <span className="text-xs text-muted-foreground">{t('thermal3d.legend.high')}</span>
                  <span className="ms-1 inline-flex items-center gap-1.5">
                    <span className="inline-block size-3 rounded-full border border-border" style={{ backgroundColor: 'hsl(var(--destructive))' }} />
                    <span className="text-xs text-muted-foreground">{t('thermal3d.legend.hot')}</span>
                  </span>
                </div>
              </div>

              <div className="h-[360px] w-full md:h-[560px]">
                {data ? (
                  <Thermal3D field={data} />
                ) : (
                  <div className="flex h-full items-center justify-center text-sm text-muted-foreground">
                    {isLoading ? t('common.loading') : t('thermal3d.empty')}
                  </div>
                )}
              </div>
            </div>
          </div>
        </TabsContent>

        <TabsContent value="airflow">
          <AirflowPanel />
        </TabsContent>
      </Tabs>
    </PageContainer>
  )
}