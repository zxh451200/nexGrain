import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import type { WfDefinition, WfNodeKind } from './api'

const NODE_W = 168
const NODE_H = 60
const GAP_X = 220
const GAP_Y = 100

const kindClass: Record<WfNodeKind, string> = {
  start: 'border-chart-1 bg-chart-1/10 text-chart-1',
  approval: 'border-chart-2 bg-chart-2/10 text-chart-2',
  exclusive: 'border-chart-4 bg-chart-4/10 text-chart-4',
  end: 'border-chart-3 bg-chart-3/10 text-chart-3',
}

interface GraphLayout {
  pos: Map<string, { x: number; y: number }>
  width: number
  height: number
}

/** 简易分层布局：从 start 沿边 BFS 决定列，同列按出现顺序排布 */
function layout(def: WfDefinition): GraphLayout {
  const known = new Set(def.nodes.map((n) => n.key))
  const level = new Map<string, number>()
  const queue: string[] = []
  if (def.start && known.has(def.start)) {
    level.set(def.start, 0)
    queue.push(def.start)
  }
  while (queue.length > 0) {
    const cur = queue.shift() as string
    const lv = level.get(cur) ?? 0
    for (const edge of def.edges) {
      if (edge.from !== cur || !known.has(edge.to)) continue
      if (level.get(edge.to) === undefined || (level.get(edge.to) as number) < lv + 1) {
        level.set(edge.to, lv + 1)
        queue.push(edge.to)
      }
    }
  }
  let maxLevel = 0
  level.forEach((v) => {
    if (v > maxLevel) maxLevel = v
  })
  for (const n of def.nodes) if (level.get(n.key) === undefined) level.set(n.key, maxLevel + 1)

  const byLevel = new Map<number, string[]>()
  for (const n of def.nodes) {
    const lv = level.get(n.key) ?? 0
    const arr = byLevel.get(lv) ?? []
    arr.push(n.key)
    byLevel.set(lv, arr)
  }

  const pos = new Map<string, { x: number; y: number }>()
  let cols = 1
  let rows = 1
  byLevel.forEach((keys, lv) => {
    cols = Math.max(cols, lv + 1)
    rows = Math.max(rows, keys.length)
    keys.forEach((k, i) => pos.set(k, { x: lv * GAP_X, y: i * GAP_Y }))
  })
  return { pos, width: cols * GAP_X, height: rows * GAP_Y }
}

export interface WfGraphPreviewProps {
  definition: WfDefinition
  current?: string[]
}

export function WfGraphPreview({ definition, current = [] }: WfGraphPreviewProps) {
  const { t } = useTranslation()
  const { pos, width, height } = layout(definition)
  const center = (key: string) => {
    const p = pos.get(key)
    return p ? { x: p.x + NODE_W / 2, y: p.y + NODE_H / 2 } : null
  }

  return (
    <div className="overflow-auto rounded-lg border border-border bg-card p-4">
      {definition.nodes.length === 0 ? (
        <p className="py-6 text-center text-sm text-muted-foreground">{t('wfdesign.graph.empty')}</p>
      ) : (
        <div className="relative mx-auto" style={{ width, height }}>
          <svg className="absolute inset-0 text-muted-foreground" width={width} height={height} aria-hidden="true">
            <defs>
              <marker id="wfdesign-arrow" markerWidth="10" markerHeight="10" refX="8" refY="3" orient="auto" markerUnits="strokeWidth">
                <path d="M0,0 L8,3 L0,6 Z" fill="currentColor" />
              </marker>
            </defs>
            {definition.edges.map((edge, i) => {
              const a = center(edge.from)
              const b = center(edge.to)
              if (!a || !b) return null
              return (
                <g key={`${edge.from}-${edge.to}-${i}`}>
                  <line
                    x1={a.x}
                    y1={a.y}
                    x2={b.x}
                    y2={b.y}
                    stroke="currentColor"
                    strokeWidth={1.5}
                    markerEnd="url(#wfdesign-arrow)"
                  />
                  {edge.when ? (
                    <text x={(a.x + b.x) / 2} y={(a.y + b.y) / 2 - 4} textAnchor="middle" className="fill-current text-[10px]">
                      {edge.when}
                    </text>
                  ) : null}
                </g>
              )
            })}
          </svg>
          {definition.nodes.map((node) => {
            const p = pos.get(node.key)
            if (!p) return null
            const isCurrent = current.includes(node.key)
            return (
              <div
                key={node.key}
                className={cn(
                  'absolute rounded-lg border-2 px-3 py-1.5 shadow-sm transition-colors',
                  kindClass[node.kind],
                  isCurrent && 'border-primary ring-2 ring-primary/40',
                )}
                style={{ left: p.x, top: p.y, width: NODE_W, height: NODE_H }}
              >
                <div className="truncate text-sm font-medium text-foreground">{node.name || node.key}</div>
                <div className="mt-0.5 flex items-center gap-1 text-[10px]">
                  <span className="rounded bg-muted px-1 py-0.5 text-muted-foreground">
                    {t(`wfdesign.nodeKind.${node.kind}`)}
                  </span>
                  <span className="num truncate text-muted-foreground">{node.key}</span>
                </div>
              </div>
            )
          })}
        </div>
      )}
      <p className="mt-3 text-xs text-muted-foreground">{t('wfdesign.graph.hint')}</p>
    </div>
  )
}
