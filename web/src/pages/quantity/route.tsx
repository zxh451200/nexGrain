import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'quantity',
    component: lazy(() => import('./QuantityPage')),
    perm: 'quantity:list',
    menu: { title: 'quantity.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
