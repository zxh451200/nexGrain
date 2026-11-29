import { useTranslation } from 'react-i18next'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/framework/ui/select'
import { ENERGY_KINDS } from './api'

/** 筛选下拉里代表「全部类型」的哨兵值（Radix Select 不接受空字符串）。 */
export const KIND_ALL = 'all'

export interface EnergyKindSelectProps {
  value?: string
  onChange?: (value: string) => void
  placeholder?: string
  /** 是否提供「全部类型」选项（筛选场景用） */
  withAll?: boolean
  className?: string
  id?: string
}

/** 能耗类型选择：选项来自 api.ts 的 ENERGY_KINDS，文案走 i18n。 */
export function EnergyKindSelect({ value, onChange, placeholder, withAll, className, id }: EnergyKindSelectProps) {
  const { t } = useTranslation()
  return (
    <Select value={value} onValueChange={(v) => onChange?.(v)}>
      <SelectTrigger id={id} className={className} aria-label={placeholder ?? t('energy.field.kind')}>
        <SelectValue placeholder={placeholder ?? t('energy.field.kind')} />
      </SelectTrigger>
      <SelectContent>
        {withAll ? <SelectItem value={KIND_ALL}>{t('energy.kind.all')}</SelectItem> : null}
        {ENERGY_KINDS.map((k) => (
          <SelectItem key={k} value={k}>
            {t(`energy.kind.${k}`)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
