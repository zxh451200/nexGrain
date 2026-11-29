import { useCallback, useEffect, useState } from 'react'
import { Maximize2, Minimize2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/framework/ui/button'

/**
 * 用户区「全屏」原语。
 *
 * 背景：框架的 ModuleRoute 没有 layout / fullscreen 字段（框架区，见 docs-biz/09 §2），
 * 路由无法声明「整页全屏」。因此在用户区自研：优先用浏览器 Fullscreen API（Ctrl+Cmd+F 等同效果），
 * API 不可用或被浏览器拒绝（非用户手势）时不影响页面本身（大屏页已是 fixed inset-0 沉浸布局）。
 *
 * 放置位置：`web/src/pages/screen/`（大屏是首个全屏页）；其它页面用 `@/pages/screen/FullscreenShell` 引用。
 * 注意：`web/src/pages/<任意目录>` 都会被门禁要求有 route.tsx，所以共享组件不能再新建 `web/src/pages/_shared/`。
 */
export interface FullscreenApi {
  supported: boolean
  active: boolean
  enter: () => Promise<void>
  exit: () => Promise<void>
  toggle: () => void
}

type FullscreenElement = HTMLElement & { requestFullscreen?: () => Promise<void> }

export function useFullscreen(target?: () => HTMLElement | null): FullscreenApi {
  const [active, setActive] = useState(false)
  const supported = typeof document !== 'undefined' && Boolean(document.fullscreenEnabled)

  useEffect(() => {
    const onChange = () => setActive(Boolean(document.fullscreenElement))
    document.addEventListener('fullscreenchange', onChange)
    return () => document.removeEventListener('fullscreenchange', onChange)
  }, [])

  const enter = useCallback(async () => {
    const el = (target?.() ?? document.documentElement) as FullscreenElement
    try {
      await el.requestFullscreen?.()
    } catch {
      // 浏览器拒绝（非用户手势 / 权限策略）：保持现状，不抛错打断页面
      setActive(false)
    }
  }, [target])

  const exit = useCallback(async () => {
    try {
      await document.exitFullscreen?.()
    } catch {
      /* ignore */
    }
  }, [])

  const toggle = useCallback(() => {
    void (active ? exit() : enter())
  }, [active, enter, exit])

  return { supported, active, enter, exit, toggle }
}

/** 全屏切换按钮：语义 token、逻辑方向类、触控区 ≥44px（min-h-11）。namespace 用于取 i18n 文案 key。 */
export function FullscreenButton({ namespace, target, className }: { namespace: string; target?: () => HTMLElement | null; className?: string }) {
  const { t } = useTranslation()
  const { active, toggle } = useFullscreen(target)
  const label = active ? t(namespace + '.exitFullscreen') : t(namespace + '.fullscreen')
  return (
    <Button variant="outline" className={className} aria-pressed={active} aria-label={label} onClick={toggle}>
      {active ? <Minimize2 className="me-1 h-4 w-4" aria-hidden="true" /> : <Maximize2 className="me-1 h-4 w-4" aria-hidden="true" />}
      {label}
    </Button>
  )
}
