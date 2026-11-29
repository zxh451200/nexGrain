import { useEffect, useRef } from 'react'
import * as echarts from 'echarts/core'
import { BarChart, LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { EChartsCoreOption } from 'echarts/core'

echarts.use([LineChart, BarChart, GridComponent, TooltipComponent, LegendComponent, CanvasRenderer])

const TOKENS = ['--chart-1', '--chart-2', '--chart-3', '--chart-4', '--chart-5']

/** 读取语义 token（--chart-1..5，HSL 通道）供 ECharts 上色；缺 token 时交由 ECharts 默认色。 */
export function chartColors(): string[] {
  if (typeof document === 'undefined') return []
  const cs = getComputedStyle(document.documentElement)
  return TOKENS.map((name) => cs.getPropertyValue(name).trim())
    .filter(Boolean)
    .map((v) => 'hsl(' + v + ')')
}

export interface EChartProps {
  option: EChartsCoreOption
  height?: number
  className?: string
}

export function EChart({ option, height = 260, className }: EChartProps) {
  const box = useRef<HTMLDivElement | null>(null)
  const chart = useRef<ReturnType<typeof echarts.init> | null>(null)

  useEffect(() => {
    if (!box.current) return
    chart.current = echarts.init(box.current)
    // 冒烟测试钩子（仅 DEV）：e2e/smoke.mjs 用它断言各图表 series 数量，防「切换场景残留上一场景 series」回归。
    if (import.meta.env.DEV) Reflect.set(box.current, '__echart', chart.current)
    const onResize = () => chart.current?.resize()
    window.addEventListener('resize', onResize)
    return () => {
      window.removeEventListener('resize', onResize)
      chart.current?.dispose()
      chart.current = null
    }
  }, [])

  // notMerge：大屏多场景复用同一图表实例，切换场景必须整体替换配置，
  // 否则 setOption 默认合并会残留上一场景的 series / 坐标轴（实测可见「气体浓度」图被温湿度折线污染）。
  useEffect(() => {
    chart.current?.setOption(option, { notMerge: true })
  }, [option])

  return <div ref={box} data-echart="" className={className} style={{ height }} />
}
