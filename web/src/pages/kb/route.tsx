import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'kb',
    component: lazy(() => import('./KbPage')),
    perm: 'kb:list',
    menu: { title: 'kb.menu', icon: 'Library', order: 104, group: 'content' },
  },
]