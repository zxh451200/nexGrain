import { useTranslation } from 'react-i18next'
import type { WfHistoryItem } from './api'
import { fmtTime } from './display'

export interface WfTimelineProps {
  items: WfHistoryItem[]
  /** 节点 key -> 展示名（来自流程定义）；缺省直接显示 key。 */
  nodeLabel?: (key: string) => string
}

/** 审批轨迹时间线：用语义 token 自绘，逻辑方向类，移动优先。 */
export function WfTimeline({ items, nodeLabel }: WfTimelineProps) {
  const { t } = useTranslation()
  const label = nodeLabel ?? ((key: string) => key)
  return (
    <ol className="relative ms-1.5 flex flex-col gap-3 border-s border-border ps-4">
      {items.map((item, i) => (
        <li key={`${item.at}-${i}`} className="relative">
          <span className="absolute -start-[21px] top-1.5 h-2.5 w-2.5 rounded-full bg-primary" aria-hidden="true" />
          <div className="flex flex-wrap items-center gap-2 text-sm">
            <span className="font-medium text-foreground">
              {t(`workflow.inst.action.${item.action}`, { defaultValue: item.action })}
            </span>
            <span className="text-muted-foreground">{label(item.node)}</span>
            <span className="num text-xs text-muted-foreground">{item.actor}</span>
            <span className="text-xs text-muted-foreground">{fmtTime(item.at)}</span>
          </div>
          {item.comment ? <p className="mt-0.5 text-xs text-muted-foreground">{item.comment}</p> : null}
        </li>
      ))}
    </ol>
  )
}
