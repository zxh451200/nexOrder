import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

/**
 * 三条路由的 path 必须与后端菜单种子 internal/modules/flow/seed.go 里的 Path 对上
 * （/flow/flows、/flow/tasks、/flow/docs）。
 * discover.ts 的 buildMenuFromServer 用 `routes.map(r => r.path)` 判断「前端有没有这个页面」，
 * 对不上的话整个审批目录都会从侧边栏消失，所以这里不带前导斜杠、不改名。
 */
export const routes: ModuleRoute[] = [
  {
    path: 'flow/flows',
    component: lazy(() => import('./FlowPage')),
    perm: 'flow:list',
    menu: { title: 'flow.defMenu', icon: 'Workflow', order: 10, group: 'content' },
  },
  {
    path: 'flow/tasks',
    component: lazy(() => import('./TaskPage')),
    perm: 'flow:list',
    menu: { title: 'flow.todoMenu', icon: 'Inbox', order: 20, group: 'content' },
  },
  {
    path: 'flow/docs',
    component: lazy(() => import('./MyDocPage')),
    perm: 'flow:list',
    menu: { title: 'flow.mineMenu', icon: 'Send', order: 30, group: 'content' },
  },
]
