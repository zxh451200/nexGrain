import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'masterdata',
    component: lazy(() => import('./MasterdataPage')),
    perm: 'masterdata:list',
    menu: { title: 'masterdata.menu', icon: 'ListTree', order: 100, group: 'content' },
  },
]
