import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'report',
    component: lazy(() => import('./ReportPage')),
    perm: 'report:list',
    menu: { title: 'report.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
