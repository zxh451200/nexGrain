import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'calib',
    component: lazy(() => import('./CalibPage')),
    perm: 'calib:list',
      menu: { title: 'calib.menu', icon: 'Gauge', order: 100, group: 'content' },
  },
]
