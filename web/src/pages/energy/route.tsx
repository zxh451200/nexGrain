import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'energy',
    component: lazy(() => import('./EnergyPage')),
    perm: 'energy:list',
    menu: { title: 'energy.menu', icon: 'Leaf', order: 103, group: 'content' },
  },
]
