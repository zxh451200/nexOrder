import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'category',
    component: lazy(() => import('./CategoryPage')),
    perm: 'category:list',
    menu: { title: 'category.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
