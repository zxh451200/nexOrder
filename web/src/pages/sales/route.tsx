import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'sales',
    component: lazy(() => import('./SalesPage')),
    perm: 'sales:list',
    menu: { title: 'sales.menu', icon: 'FileText', order: 100, group: 'content' },
  },
  {
    // 详情不进菜单（hidden 由 framework/router/discover.ts 在 buildMenuTree 里排除），
    // 但必须注册：列表页点行会 navigate('/sales/<id>')，没有这条路由就是空白页。
    path: 'sales/:id',
    component: lazy(() => import('./SalesDetailPage')),
    perm: 'sales:list',
    hidden: true,
  },
]
