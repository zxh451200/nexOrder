import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'purchase',
    component: lazy(() => import('./PurchasePage')),
    perm: 'purchase:list',
    menu: { title: 'purchase.menu', icon: 'FileText', order: 100, group: 'content' },
  },
  {
    // 退货单全局列表：与原单详情并列的查询入口（菜单由后端种子种在「采购」目录下）。
    path: 'purchase/returns',
    component: lazy(() => import('./ReturnListPage')),
    perm: 'purchase:list',
    menu: { title: 'purchase.returnMenu', icon: 'Undo2', order: 131, group: 'content' },
  },
  {
    // 详情不进菜单（hidden 由 framework/router/discover.ts 在 buildMenuTree 里排除），
    // 但必须注册：列表页点行会 navigate('/purchase/<id>')，没有这条路由就是空白页。
    path: 'purchase/:id',
    component: lazy(() => import('./PurchaseDetailPage')),
    perm: 'purchase:list',
    hidden: true,
  },
]
