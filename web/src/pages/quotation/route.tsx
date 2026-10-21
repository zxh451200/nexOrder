import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'quotations',
    component: lazy(() => import('./QuotationPage')),
    perm: 'quotation:list',
    menu: { title: 'quotation.menu', icon: 'FileSignature', order: 132, group: 'content' },
  },
]
