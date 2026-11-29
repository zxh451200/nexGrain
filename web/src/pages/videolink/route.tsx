import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'videolink',
    component: lazy(() => import('./VideolinkPage')),
    perm: 'videolink:list',
    menu: { title: 'videolink.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
