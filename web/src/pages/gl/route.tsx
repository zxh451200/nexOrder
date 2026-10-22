import { lazy } from 'react'
import type { ModuleRoute } from '@/framework/router/types'

export const routes: ModuleRoute[] = [
  {
    path: 'gl',
    component: lazy(() => import('./GlPage')),
    perm: 'gl:list',
    menu: { title: 'gl.menu', icon: 'Landmark', order: 170, group: 'content' },
  },
]
