import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'partner',
    component: lazy(() => import('./PartnerPage')),
    perm: 'partner:list',
    menu: { title: 'partner.menu', icon: 'FileText', order: 100, group: 'content' },
  },
]
