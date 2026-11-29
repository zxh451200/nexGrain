import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'graincond',
    component: lazy(() => import('./GraincondPage')),
    perm: 'graincond:list',
    menu: { title: 'graincond.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
