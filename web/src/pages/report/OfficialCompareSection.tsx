import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { DataTable, type Column } from '@/framework/components/DataTable'
import { Badge } from '@/framework/ui/badge'
import { Button } from '@/framework/ui/button'
import { Label } from '@/framework/ui/label'
import { Textarea } from '@/framework/ui/textarea'
import {
  useCompareOfficialTemplates,
  type OfficialCompareResult,
  type OfficialCompareStatus,
  type OfficialCompareTable,
} from './api'

/** 比对结果摊平后的一行：字段标识 + 双方名称 + 状态。 */
interface CompareRow {
  key: string
  code: string
  ourName: string
  theirName: string
  status: OfficialCompareStatus
}

const STATUS_BADGE: Record<OfficialCompareStatus, 'success' | 'warning' | 'info' | 'destructive'> = {
  matched: 'success',
  nameDiff: 'warning',
  missingInOur: 'info',
  extraInOurs: 'destructive',
}

/** 把一张表样的四个分组摊平成同一张表（互斥，故不会重复）。 */
function toCompareRows(group: OfficialCompareTable): CompareRow[] {
  const rows: CompareRow[] = []
  group.matched.forEach((f) => rows.push({ key: f.code, code: f.code, ourName: f.name, theirName: f.name, status: 'matched' }))
  group.nameDiff.forEach((f) =>
    rows.push({ key: f.code, code: f.code, ourName: f.ourName, theirName: f.theirName, status: 'nameDiff' }),
  )
  group.missingInOur.forEach((f) => rows.push({ key: f.code, code: f.code, ourName: '', theirName: f.name, status: 'missingInOur' }))
  group.extraInOurs.forEach((f) => rows.push({ key: f.code, code: f.code, ourName: f.name, theirName: '', status: 'extraInOurs' }))
  return rows
}

/** 官方表样 ↔ 甲方盖章件逐字段比对：粘贴甲方件 CSV（或字段行集合）→ 一键比对 → 分组展示差异。 */
export function OfficialCompareSection() {
  const { t } = useTranslation()
  const compare = useCompareOfficialTemplates()
  const [csv, setCsv] = useState('')
  const [result, setResult] = useState<OfficialCompareResult | null>(null)

  const run = async () => {
    try {
      const res = await compare.mutateAsync({ csv })
      setResult(res)
      const s = res.summary
      toast.success(
        t('report.template.official.compare.summary', { tables: s.tables, fields: s.fields, ok: s.ok, diff: s.diff }),
      )
    } catch {
      setResult(null)
      toast.error(t('report.template.official.compare.invalid'))
    }
  }

  const columns: Column<CompareRow>[] = [
    { key: 'code', title: t('report.template.official.compare.colCode'), mobile: 'title' },
    { key: 'ourName', title: t('report.template.official.compare.colOurName') },
    { key: 'theirName', title: t('report.template.official.compare.colTheirName') },
    {
      key: 'status',
      title: t('report.template.official.compare.colStatus'),
      render: (r) => <Badge variant={STATUS_BADGE[r.status]}>{t(`report.template.official.compare.group.${r.status}`)}</Badge>,
    },
  ]

  return (
    <section className="flex flex-col gap-3 rounded-md border p-3 md:p-4">
      <div className="flex flex-col gap-1">
        <span className="font-medium">{t('report.template.official.compare.title')}</span>
        <span className="text-xs text-muted-foreground">{t('report.template.official.compare.hint')}</span>
      </div>

      <div className="flex flex-col gap-1.5">
        <Label htmlFor="official-compare-csv">{t('report.template.official.compare.pasteLabel')}</Label>
        <Textarea
          id="official-compare-csv"
          value={csv}
          rows={5}
          placeholder={t('report.template.official.compare.placeholder')}
          onChange={(e) => setCsv(e.target.value)}
        />
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" size="sm" onClick={() => void run()} disabled={compare.isPending}>
          {t('report.template.official.compare.run')}
        </Button>
        {result ? (
          <span className="text-sm text-muted-foreground">
            {t('report.template.official.compare.summary', {
              tables: result.summary.tables,
              fields: result.summary.fields,
              ok: result.summary.ok,
              diff: result.summary.diff,
            })}
          </span>
        ) : null}
      </div>

      {result ? (
        result.tables.length > 0 ? (
          <div className="flex flex-col gap-4">
            {result.tables.map((g) => (
              <div key={g.table} className="flex flex-col gap-2">
                <div className="flex flex-wrap items-center gap-2 text-sm">
                  <span className="font-medium">
                    {g.table} · {g.name}
                  </span>
                  <Badge variant="success">
                    {t('report.template.official.compare.group.matched')} {g.matched.length}
                  </Badge>
                  <Badge variant="warning">
                    {t('report.template.official.compare.group.nameDiff')} {g.nameDiff.length}
                  </Badge>
                  <Badge variant="info">
                    {t('report.template.official.compare.group.missingInOur')} {g.missingInOur.length}
                  </Badge>
                  <Badge variant="destructive">
                    {t('report.template.official.compare.group.extraInOurs')} {g.extraInOurs.length}
                  </Badge>
                </div>
                <DataTable columns={columns} data={toCompareRows(g)} rowKey="key" />
              </div>
            ))}
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">{t('report.template.official.compare.noDiff')}</p>
        )
      ) : null}
    </section>
  )
}

export default OfficialCompareSection
