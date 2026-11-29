import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'base',
    component: lazy(() => import('./BasePage')),
    perm: 'base:list',
    menu: { title: 'base.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
