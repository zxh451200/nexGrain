import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'regreport',
    component: lazy(() => import('./RegreportPage')),
    perm: 'regreport:list',
    menu: { title: 'regreport.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
