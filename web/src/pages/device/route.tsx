import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'device',
    component: lazy(() => import('./DevicePage')),
    perm: 'device:list',
    menu: { title: 'device.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
