import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'docseal',
    component: lazy(() => import('./DocSealPage')),
    perm: 'docseal:list',
    menu: { title: 'docseal.menu', icon: 'ShieldCheck', order: 100, group: 'content' },
  },
]
