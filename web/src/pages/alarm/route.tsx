import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'alarm',
    component: lazy(() => import('./AlarmPage')),
    perm: 'alarm:list',
    menu: { title: 'alarm.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
