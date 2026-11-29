import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'control',
    component: lazy(() => import('./ControlPage')),
    perm: 'control:list',
    menu: { title: 'control.menu', icon: 'Fan', order: 100, group: 'content' },
  },
]
