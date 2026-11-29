import { useTranslation } from 'react-i18next'
import { Badge } from '@/framework/ui/badge'
import { cn } from '@/lib/utils'

/** 账实比对状态 → 语义色：正常=chart-2 / 异常（疑似擅自动用）=destructive。 */
const STATUS_CLASS: Record<string, string> = {
  normal: 'border-chart-2/30 bg-chart-2/10 text-chart-2',
  abnormal: 'border-destructive/30 bg-destructive/10 text-destructive',
}

/** 已比对的按状态显示语义色标签；其它值原样显示。 */
export function QuantityStatusBadge({ value }: { value: string }) {
  const { t } = useTranslation()
  if (value !== 'normal' && value !== 'abnormal') return <span className="text-foreground">{value || '-'}</span>
  return (
    <Badge variant="outline" className={cn(STATUS_CLASS[value])}>
      {t(`quantity.status.${value}`)}
    </Badge>
  )
}