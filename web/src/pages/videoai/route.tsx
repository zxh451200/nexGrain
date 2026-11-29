import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'videoai',
    component: lazy(() => import('./VideoaiPage')),
    perm: 'videoai:list',
    menu: { title: 'videoai.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
