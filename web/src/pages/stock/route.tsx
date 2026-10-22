import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

// 路由自动被发现，不用改路由壳。详情页 hidden 不进菜单，只由列表跳转进入。
//
// 这里的每条 menu 路径要与 internal/modules/stock/seed.go 里种下的菜单一一对应：
// 后端菜单是按「前端有没有这个页面」筛的，路径对不上就整条隐藏（有权限也看不见）。
// 这条约束由 internal/dbcheck/menu_contract_test.go 守着，不用靠人记。
// React Router 里静态段（stock/balance）自动排在动态段 stock/:id 之前，不会被吃掉。
export const routes: ModuleRoute[] = [
  {
    path: 'stock',
    component: lazy(() => import('./StockDocPage')),
    perm: 'stock:list',
    menu: { title: 'stock.docMenu', icon: 'FileText', order: 120, group: 'content' },
  },
  {
    // 新建与编辑共用一页：静态段 stock/new 排在动态段 stock/:id 之前，不会被当成 id。
    path: 'stock/new',
    component: lazy(() => import('./StockDocDetailPage')),
    perm: 'stock:edit',
    hidden: true,
  },
  {
    path: 'stock/:id',
    component: lazy(() => import('./StockDocDetailPage')),
    perm: 'stock:list',
    hidden: true,
  },
  {
    path: 'stock/balance',
    component: lazy(() => import('./BalancePage')),
    perm: 'stock:list',
    menu: { title: 'stock.balanceMenu', icon: 'Package', order: 121, group: 'content' },
  },
  {
    path: 'stock/ledger',
    component: lazy(() => import('./LedgerPage')),
    perm: 'stock:list',
    menu: { title: 'stock.ledgerMenu', icon: 'History', order: 122, group: 'content' },
  },
  {
    path: 'stock/stocktake',
    component: lazy(() => import('./StocktakePage')),
    perm: 'stock:list',
    menu: { title: 'stock.stocktakeMenu', icon: 'ClipboardList', order: 123, group: 'content' },
  },
  {
    path: 'stock/stocktake/:id',
    component: lazy(() => import('./StocktakeDetailPage')),
    perm: 'stock:list',
    hidden: true,
  },
  {
    path: 'stock/batch',
    component: lazy(() => import('./BatchPage')),
    perm: 'stock:list',
    menu: { title: 'stock.batchMenu', icon: 'Layers', order: 124, group: 'content' },
  },
  {
    path: 'stock/serial',
    component: lazy(() => import('./SerialPage')),
    perm: 'stock:list',
    menu: { title: 'stock.serialMenu', icon: 'ScanLine', order: 125, group: 'content' },
  },
  {
    path: 'stock/assembly',
    component: lazy(() => import('./AssemblyPage')),
    perm: 'stock:list',
    menu: { title: 'stock.assemblyMenu', icon: 'Boxes', order: 126, group: 'content' },
  },
  {
    path: 'stock/assembly/new',
    component: lazy(() => import('./AssemblyDetailPage')),
    perm: 'stock:edit',
    hidden: true,
  },
  {
    path: 'stock/assembly/:id',
    component: lazy(() => import('./AssemblyDetailPage')),
    perm: 'stock:list',
    hidden: true,
  },
  {
    path: 'stock/bom',
    component: lazy(() => import('./BomPage')),
    perm: 'stock:list',
    menu: { title: 'stock.bomMenu', icon: 'ListTree', order: 127, group: 'content' },
  },
  {
    path: 'stock/cost-adjust',
    component: lazy(() => import('./CostAdjustPage')),
    perm: 'stock:list',
    menu: { title: 'stock.costAdjustMenu', icon: 'CircleDollarSign', order: 128, group: 'content' },
  },
  {
    path: 'stock/cost-adjust/new',
    component: lazy(() => import('./CostAdjustDetailPage')),
    perm: 'stock:edit',
    hidden: true,
  },
  {
    path: 'stock/cost-adjust/:id',
    component: lazy(() => import('./CostAdjustDetailPage')),
    perm: 'stock:list',
    hidden: true,
  },
]
