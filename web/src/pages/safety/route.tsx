import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'safety',
    component: lazy(() => import('./SafetyPage')),
    perm: 'safety:list',
    menu: { title: 'safety.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
