import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'flow',
    component: lazy(() => import('./FlowPage')),
    perm: 'flow:list',
    menu: { title: 'flow.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
