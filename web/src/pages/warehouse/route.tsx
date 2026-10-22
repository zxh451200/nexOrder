import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'warehouse',
    component: lazy(() => import('./WarehousePage')),
    perm: 'warehouse:list',
    menu: { title: 'warehouse.menu', icon: 'FileText', order: 100, group: 'content' },
  },
  {
    path: 'warehouse/locations',
    component: lazy(() => import('./LocationPage')),
    perm: 'warehouse:list',
    menu: { title: 'warehouse.locationMenu', icon: 'MapPin', order: 130, group: 'content' },
  },
]
