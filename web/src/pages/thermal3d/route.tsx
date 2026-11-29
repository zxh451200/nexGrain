import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'thermal3d',
    component: lazy(() => import('./Thermal3DPage')),
    perm: 'monitor:screen',
    menu: { title: 'thermal3d.menu', icon: 'Box', order: 30, group: 'monitor' },
  },
]
