import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'patrol',
    component: lazy(() => import('./PatrolPage')),
    perm: 'patrol:list',
    menu: { title: 'patrol.menu', icon: 'Route', order: 105, group: 'content' },
  },
]
