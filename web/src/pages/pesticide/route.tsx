import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'pesticide',
    component: lazy(() => import('./PesticidePage')),
    perm: 'pesticide:list',
    menu: { title: 'pesticide.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
