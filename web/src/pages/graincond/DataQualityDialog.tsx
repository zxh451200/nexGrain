import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ResponsiveDialog } from '@/framework/components/ResponsiveDialog'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { runDataQa, useDataQaSpec, type DataQaPoint, type DataQaReport } from './api'
import type { Graincond } from './api'

export interface DataQualityDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  rows: Graincond[]
}

// 样例点集：每个质检编码各 1 例（缺失 / 超量程 / 冻结 / 跳变 / 时钟偏移 / 乱序重复），现场无数据也能演示体检。
function samplePoints(): DataQaPoint[] {
  const now = Date.now()
  const iso = (offsetSec: number) => new Date(now + offsetSec * 1000).toISOString()
  return [
    { metric: 'temperature', name: '1号仓-正常', unit: '℃', value: 22.5, missing: false, collectedAt: iso(-60), rangeMin: -20, rangeMax: 60, prevValue: 22, prevAt: iso(-3660) },
    { metric: 'temperature', name: '1号仓-缺失', unit: '℃', value: 0, missing: true, collectedAt: '' },
    { metric: 'temperature', name: '1号仓-超量程', unit: '℃', value: 88, missing: false, collectedAt: iso(-120), rangeMin: -20, rangeMax: 60, prevValue: 87, prevAt: iso(-3720) },
    { metric: 'humidity', name: '1号仓-冻结', unit: '%', value: 63, missing: false, collectedAt: iso(-180), rangeMin: 0, rangeMax: 100, prevValue: 63, prevAt: iso(-3780) },
    { metric: 'co2', name: '1号仓-跳变', unit: 'ppm', value: 1600, missing: false, collectedAt: iso(-240), rangeMin: 0, rangeMax: 5000, prevValue: 480, prevAt: iso(-3840) },
    { metric: 'temperature', name: '1号仓-时钟偏移', unit: '℃', value: 24, missing: false, collectedAt: iso(3600), rangeMin: -20, rangeMax: 60, prevValue: 23.5, prevAt: iso(-3900) },
    { metric: 'moisture', name: '1号仓-乱序', unit: '%', value: 13.2, missing: false, collectedAt: iso(-7200), rangeMin: 0, rangeMax: 40, prevValue: 13, prevAt: iso(-3600) },
  ]
}

/** 由当前页粮情记录构造校验点：同 metric 的上一条作为 prev（供冻结 / 跳变 / 乱序判定）。 */
function pointsFromRows(rows: Graincond[]): DataQaPoint[] {
  const last = new Map<string, Graincond>()
  const out: DataQaPoint[] = []
  for (const r of rows) {
    const prev = last.get(r.metric)
    out.push({
      metric: r.metric,
      name: (r.warehouse + ' ' + r.name).trim(),
      unit: r.unit,
      value: r.value,
      missing: false,
      collectedAt: String(r.collectedAt ?? ''),
      prevValue: prev ? prev.value : null,
      prevAt: prev ? String(prev.collectedAt ?? '') : '',
    })
    last.set(r.metric, r)
  }
  return out
}

/** 采集数据质量校验（只读）：展示质检口径，并对样例点集 / 当前页记录做体检。 */
export function DataQualityDialog({ open, onOpenChange, rows }: DataQualityDialogProps) {
  const { t } = useTranslation()
  const { data: spec } = useDataQaSpec()
  const [report, setReport] = useState<DataQaReport | null>(null)
  const [source, setSource] = useState<'sample' | 'current'>('sample')

  // 打开即对样例点集体检一次（样例覆盖每个编码），现场无数据也能看到效果。
  useEffect(() => {
    if (!open) return
    let alive = true
    runDataQa(samplePoints())
      .then((r) => {
        if (alive) {
          setReport(r)
          setSource('sample')
        }
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [open])

  const run = async (points: DataQaPoint[], from: 'sample' | 'current') => {
    try {
      setReport(await runDataQa(points))
      setSource(from)
    } catch (e) {
      toast.error(e instanceof Error && e.message ? e.message : t('common.operateFailed'))
    }
  }

  const counts = report
    ? [
        { key: 'total', value: report.summary.total },
        { key: 'ok', value: report.summary.ok },
        { key: 'missing', value: report.summary.missing },
        { key: 'outOfRange', value: report.summary.outOfRange },
        { key: 'frozen', value: report.summary.frozen },
        { key: 'abrupt', value: report.summary.abrupt },
        { key: 'clockSkew', value: report.summary.clockSkew },
        { key: 'timeOrder', value: report.summary.timeOrder },
      ]
    : []

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('graincond.dataqa.title')}
      description={t('graincond.dataqa.description')}
      footer={
        <>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            {t('common.close')}
          </Button>
          <Button type="button" variant="outline" onClick={() => run(samplePoints(), 'sample')}>
            {t('graincond.dataqa.runSample')}
          </Button>
          <Button type="button" onClick={() => run(pointsFromRows(rows), 'current')} disabled={rows.length === 0}>
            {t('graincond.dataqa.runCurrent')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {report ? (
          <div className="flex flex-col gap-1">
            <p className="text-sm font-medium text-foreground">
              {t('graincond.dataqa.summary.title')} · {t('graincond.dataqa.source.' + source)}
            </p>
            <p className="text-xs text-muted-foreground">{t('graincond.dataqa.checkedAt', { at: report.checkedAt })}</p>
            <dl className="grid grid-cols-4 gap-2">
              {counts.map((c) => (
                <div key={c.key} className="flex flex-col gap-0.5 rounded-md border border-border bg-muted/40 p-2">
                  <dt className="text-xs text-muted-foreground">{t('graincond.dataqa.summary.' + c.key)}</dt>
                  <dd className="num text-sm text-foreground">{c.value}</dd>
                </div>
              ))}
            </dl>
          </div>
        ) : null}

        <div className="flex flex-col gap-1">
          <p className="text-sm font-medium text-foreground">{t('graincond.dataqa.findings.title')}</p>
          {report && report.findings.length > 0 ? (
            <ul className="flex flex-col gap-1">
              {report.findings.map((f, i) => (
                <li key={i} className="flex flex-wrap items-center gap-2 rounded-md border border-border p-2 text-xs">
                  <Badge variant={f.severity === 'error' ? 'destructive' : 'warning'}>
                    {t('graincond.dataqa.severity.' + f.severity)}
                  </Badge>
                  <span className="font-medium text-foreground">{t('graincond.dataqa.code.' + f.code)}</span>
                  <span className="text-muted-foreground">
                    {t('graincond.dataqa.findings.row', { index: f.index, name: f.name })}
                  </span>
                  <span className="text-muted-foreground">{f.message}</span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">{t('graincond.dataqa.findings.empty')}</p>
          )}
        </div>

        {spec ? (
          <div className="flex flex-col gap-1">
            <p className="text-sm font-medium text-foreground">{t('graincond.dataqa.spec.title')}</p>
            <p className="text-xs text-muted-foreground">
              {t('graincond.dataqa.spec.thresholds', {
                skew: spec.thresholds.clockSkewSeconds,
                stale: spec.thresholds.staleSeconds,
              })}
            </p>
            <ul className="flex flex-col gap-1">
              {spec.codes.map((c) => (
                <li key={c.code} className="flex flex-wrap items-center gap-2 text-xs">
                  <span className="num text-muted-foreground">{c.code}</span>
                  <span className="font-medium text-foreground">{t('graincond.dataqa.code.' + c.code)}</span>
                  <span className="text-muted-foreground">{c.note}</span>
                </li>
              ))}
            </ul>
            <p className="text-xs text-muted-foreground">{spec.note}</p>
          </div>
        ) : null}
      </div>
    </ResponsiveDialog>
  )
}
