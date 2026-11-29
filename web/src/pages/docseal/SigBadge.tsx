import { useTranslation } from 'react-i18next'
import { Badge, type BadgeProps } from '@/framework/ui/badge'
import type { SigState } from './api'

// 签名状态徽标：把后端状态映射到语义色（不使用写死色值）。
const VARIANT: Record<SigState, BadgeProps['variant']> = {
  valid: 'success',
  invalid: 'destructive',
  unverified: 'warning',
  partial: 'info',
  none: 'outline',
}

export interface SigBadgeProps {
  state: SigState
  alg?: string
  title?: string
}

/** 单证 / 版本的签名状态（SM2）。state=none 时显示「未签名」。 */
export function SigBadge({ state, alg, title }: SigBadgeProps) {
  const { t } = useTranslation()
  const safe: SigState = VARIANT[state] ? state : 'none'
  return (
    <Badge variant={VARIANT[safe]} title={title}>
      {t('docseal.sig.' + safe, { alg: alg || 'SM2' })}
    </Badge>
  )
}
