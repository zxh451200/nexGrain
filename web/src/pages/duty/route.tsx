import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'duty',
    component: lazy(() => import('./DutyPage')),
    perm: 'duty:list',
    menu: { title: 'duty.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
