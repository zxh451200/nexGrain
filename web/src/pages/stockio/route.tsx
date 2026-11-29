import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'stockio',
    component: lazy(() => import('./StockioPage')),
    perm: 'stockio:list',
    menu: { title: 'stockio.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
