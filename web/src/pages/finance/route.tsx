import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

/**
 * 财务前端的路径与标题键必须和后端已种好的菜单一一对应（internal/modules/finance/seed.go）：
 * 侧边栏按「前端有没有这个 path」裁剪后端菜单，缺一条就少一个入口，整组权限也会被判成对不上。
 * path 不带前导斜杠；标题键与菜单种子里的 finance.billMenu 等保持一致，两边显示同一份文案。
 */
export const routes: ModuleRoute[] = [
  {
    path: 'finance/bills',
    component: lazy(() => import('./BillPage')),
    perm: 'finance:list',
    menu: { title: 'finance.billMenu', icon: 'FileText', order: 10, group: 'content' },
  },
  {
    path: 'finance/payments',
    component: lazy(() => import('./PaymentPage')),
    perm: 'finance:payment',
    menu: { title: 'finance.paymentMenu', icon: 'Banknote', order: 20, group: 'content' },
  },
  {
    path: 'finance/settles',
    component: lazy(() => import('./SettlePage')),
    perm: 'finance:settle',
    menu: { title: 'finance.settleMenu', icon: 'Link2', order: 30, group: 'content' },
  },
  {
    path: 'finance/aging-alerts',
    component: lazy(() => import('./AgingAlertPage')),
    perm: 'finance:aging',
    menu: { title: 'finance.agingAlertMenu', icon: 'BellRing', order: 45, group: 'content' },
  },
  {
    path: 'finance/aging',
    component: lazy(() => import('./AgingPage')),
    perm: 'finance:aging',
    menu: { title: 'finance.agingMenu', icon: 'Clock', order: 40, group: 'content' },
  },
  {
    path: 'finance/statement',
    component: lazy(() => import('./StatementPage')),
    perm: 'finance:statement',
    menu: { title: 'finance.statementMenu', icon: 'Receipt', order: 50, group: 'content' },
  },
  {
    path: 'finance/periods',
    component: lazy(() => import('./PeriodPage')),
    perm: 'finance:period',
    menu: { title: 'finance.periodMenu', icon: 'CalendarCheck', order: 60, group: 'content' },
  },
]
