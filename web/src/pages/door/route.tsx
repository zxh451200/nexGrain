import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'door',
    component: lazy(() => import('./DoorPage')),
    perm: 'door:list',
    menu: { title: 'door.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
