import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

// 路径与标题键都对齐后端 internal/modules/docprint/seed.go 种入的菜单
// （/docprint、/docprint/logs 与 docprint.menuTemplates、docprint.menuLogs）：
// 侧边栏由后端菜单树驱动，前端只认已声明的 path，对不上就不显示。
// 打印操作区不单独占菜单（种子里没有这条），它随模板页一起出现。
export const routes: ModuleRoute[] = [
  {
    path: 'docprint',
    component: lazy(() => import('./TemplatesPage')),
    perm: 'docprint:list',
    menu: { title: 'docprint.menuTemplates', icon: 'Printer', order: 400, group: 'content' },
  },
  {
    path: 'docprint/logs',
    component: lazy(() => import('./LogsPage')),
    perm: 'docprint:list',
    menu: { title: 'docprint.menuLogs', icon: 'ScrollText', order: 401, group: 'content' },
  },
]
