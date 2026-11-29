import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'stock',
    component: lazy(() => import('./StockPage')),
    perm: 'stock:list',
    menu: { title: 'stock.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
