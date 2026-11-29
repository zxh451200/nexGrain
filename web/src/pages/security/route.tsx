import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'security',
    component: lazy(() => import('./SecurityPage')),
    perm: 'security:list',
    menu: { title: 'security.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
