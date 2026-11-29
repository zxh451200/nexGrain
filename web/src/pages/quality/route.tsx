import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'quality',
    component: lazy(() => import('./QualityPage')),
    perm: 'quality:list',
    menu: { title: 'quality.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
