import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'workbench',
    component: lazy(() => import('./WorkbenchPage')),
    menu: { title: 'workbench.menu', icon: 'LayoutGrid', order: 12, group: 'dashboard' },
  },
]
