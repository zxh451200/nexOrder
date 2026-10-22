import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'voucher',
    component: lazy(() => import('./VoucherPage')),
    perm: 'voucher:list',
    menu: { title: 'voucher.menu', icon: 'BookOpen', order: 165, group: 'content' },
  },
]
