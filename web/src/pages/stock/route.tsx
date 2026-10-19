import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

// 路由自动被发现，不用改路由壳。详情页 hidden 不进菜单，只由列表跳转进入。
// 静态段（stock/new 等）在 React Router 里排在动态段 stock/:id 之前，不会互相吃掉。
//
// 下面注释掉的 6 条是**没写完的页面**（作者中断时只写到这里）：
// 留着 import 会让整个前端类型检查失败，而造 6 个空壳页面把菜单填满更糟——
// 那等于在界面上宣称功能存在。页面补齐后逐条恢复即可，路由与菜单的标题键已在 locales 里预留。
//   stock/balance        库存结存     （BalancePage）
//   stock/ledger         出入库流水   （LedgerPage）
//   stock/stocktake      盘点单列表   （StocktakePage，后端与真库测试已完成）
//   stock/stocktake/:id  盘点单详情   （StocktakeDetailPage）
//   stock/batch          批次与保质期 （BatchPage）
//   stock/serial         序列号       （SerialPage）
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
]
