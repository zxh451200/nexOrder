import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

/**
 * 路径与标题键必须和后端 internal/modules/expense/seed.go 的菜单一一对应：
 * 侧边栏按「前端有没有这个 path」裁剪后端菜单，缺一条整个目录都会被隐藏。
 */
export const routes: ModuleRoute[] = [
  {
    path: 'expenses',
    component: lazy(() => import('./ExpensePage')),
    perm: 'expense:list',
    menu: { title: 'expense.menu', icon: 'ReceiptText', order: 133, group: 'content' },
  },
]
