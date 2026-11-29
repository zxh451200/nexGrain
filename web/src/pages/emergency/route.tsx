import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'emergency',
    component: lazy(() => import('./EmergencyPage')),
    perm: 'emergency:list',
    menu: { title: 'emergency.menu', icon: 'Siren', order: 100, group: 'content' },
  },
]
