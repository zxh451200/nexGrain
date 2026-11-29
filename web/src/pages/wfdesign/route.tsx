import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'wfdesign',
    component: lazy(() => import('./WfDesignPage')),
    perm: 'workflow:def:list',
    menu: { title: 'wfdesign.menu', icon: 'Share2', order: 101, group: 'content' },
  },
]
