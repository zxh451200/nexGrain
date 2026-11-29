import { useTranslation } from 'react-i18next'
import { Badge } from '@/framework/ui/badge'
import { cn } from '@/lib/utils'
import { isDisposed, type Disposition } from './api'

/** 处置结论 → 语义色：合格入库=chart-2 / 降等收购=chart-4 / 拒收退货=destructive。 */
const DISPOSITION_CLASS: Record<Disposition, string> = {
  qualified: 'border-chart-2/30 bg-chart-2/10 text-chart-2',
  degraded: 'border-chart-4/30 bg-chart-4/10 text-chart-4',
  rejected: 'border-destructive/30 bg-destructive/10 text-destructive',
}

/** 已处置按结论显示语义色标签；未处置 / 自由文本结论原样显示。 */
export function QualityDispositionBadge({ value }: { value: string }) {
  const { t } = useTranslation()
  if (!isDisposed(value)) return <span className="text-foreground">{value || '-'}</span>
  return (
    <Badge variant="outline" className={cn(DISPOSITION_CLASS[value])}>
      {t(`quality.disposition.${value}`)}
    </Badge>
  )
}