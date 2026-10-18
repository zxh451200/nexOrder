import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'goods',
    component: lazy(() => import('./GoodsPage')),
    perm: 'goods:list',
    menu: { title: 'goods.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
