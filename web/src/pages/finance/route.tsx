import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'finance',
    component: lazy(() => import('./FinancePage')),
    perm: 'finance:list',
    menu: { title: 'finance.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
