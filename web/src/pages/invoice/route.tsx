import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

/**
 * 路径、标题键与后端 internal/modules/invoice/seed.go 的菜单一一对应：
 * 后端菜单 Path 是 /invoice，前端 path 不带前导斜杠。
 */
export const routes: ModuleRoute[] = [
  {
    path: 'invoice',
    component: lazy(() => import('./InvoicePage')),
    perm: 'invoice:list',
    menu: { title: 'invoice.menu', icon: 'FileCheck', order: 160, group: 'content' },
  },
]
