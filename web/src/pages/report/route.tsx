import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

// 结果页是隐藏路由（不进菜单），只由列表行点进去；后端按 code 定位，所以路径段用 code。
// 权限：列表页 report:list，运行页 report:run（与 internal/modules/report/module.go 一致）。
export const routes: ModuleRoute[] = [
  {
    path: 'report',
    component: lazy(() => import('./ReportPage')),
    perm: 'report:list',
    menu: { title: 'report.menu', icon: 'FileBarChart', order: 130, group: 'content' },
  },
  {
    path: 'report/:code/run',
    component: lazy(() => import('./ReportRunPage')),
    perm: 'report:run',
    hidden: true,
  },
]
