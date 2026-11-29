import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'grainqa',
    component: lazy(() => import('./GrainqaPage')),
    perm: 'grainqa:list',
    menu: { title: 'grainqa.menu', icon: 'Sparkles', order: 102, group: 'content' },
  },
]