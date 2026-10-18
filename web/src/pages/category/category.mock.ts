import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Category, CategoryForm } from './api'

const T = '2025-03-01T10:00:00.000Z'

let items: Category[] = [
  {
    id: '1880000000000000001',
    name: 'Name 1',
    kind: '',
    parentId: '',
    status: '1',
    sort: 10,
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000002',
    name: 'Name 2',
    kind: '',
    parentId: '',
    status: '1',
    sort: 20,
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000003',
    name: 'Name 3',
    kind: '',
    parentId: '',
    status: '1',
    sort: 30,
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000004',
    name: 'Name 4',
    kind: '',
    parentId: '',
    status: '1',
    sort: 40,
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000005',
    name: 'Name 5',
    kind: '',
    parentId: '',
    status: '1',
    sort: 50,
    createdAt: T,
    updatedAt: T,
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Category, b: Category) => a.sort - b.sort || a.id.localeCompare(b.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'PUT',
    url: '/categories/sort',
    handler: ({ body }) => {
      const ids: string[] = body?.ids ?? []
      if (ids.length !== items.length || !items.every((x) => ids.includes(x.id))) {
        mockError(409, '列表已变化，请刷新')
      }
      ids.forEach((id, i) => {
        find(id).sort = (i + 1) * 10
      })
      return null
    },
  },
  {
    method: 'GET',
    url: '/categories',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.name.toLowerCase().includes(kw))
      if (query.kind) rows = rows.filter((x) => x.kind === query.kind)
      if (query.parentId) rows = rows.filter((x) => x.parentId === query.parentId)
      if (query.status) rows = rows.filter((x) => x.status === query.status)
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/categories/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/categories',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as CategoryForm
      const row: Category = { ...f, id: genId(), sort: (items.length + 1) * 10, createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/categories/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Category = { ...cur, ...(body as CategoryForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/categories/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/categories',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
