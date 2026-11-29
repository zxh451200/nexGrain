import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'workflow',
    component: lazy(() => import('./WorkflowPage')),
    perm: 'workflow:list',
    menu: { title: 'workflow.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
