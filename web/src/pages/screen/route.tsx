import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'screen',
    component: lazy(() => import('./ScreenPage')),
    perm: 'monitor:screen',
    menu: { title: 'screen.menu', icon: 'Monitor', order: 20, group: 'monitor' },
  },
]
