import { Badge } from '@/framework/ui/badge'
import { cn } from '@/lib/utils'
import type { RiskLevel } from './api'

/** 等级 → 语义色：low=chart-3 / medium=chart-4 / high·critical=destructive */
export const RISK_LEVEL_CLASS: Record<RiskLevel, string> = {
  low: 'border-chart-3/30 bg-chart-3/10 text-chart-3',
  medium: 'border-chart-4/30 bg-chart-4/10 text-chart-4',
  high: 'border-destructive/30 bg-destructive/10 text-destructive',
  critical: 'border-destructive/30 bg-destructive/10 text-destructive',
}

export interface RiskLevelBadgeProps {
  level: RiskLevel
  label?: string
  className?: string
}

export function RiskLevelBadge({ level, label, className }: RiskLevelBadgeProps) {
  return (
    <Badge variant="outline" className={cn(RISK_LEVEL_CLASS[level], className)}>
      {label ?? level}
    </Badge>
  )
}
