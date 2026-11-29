import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'extensions',
    component: lazy(() => import('./ExtensionsPage')),
    perm: 'monitor:extensions',
    menu: { title: 'extensions.menu', icon: 'Package', order: 40, group: 'monitor' },
  },
]