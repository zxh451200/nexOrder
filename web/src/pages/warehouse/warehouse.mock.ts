import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Warehouse, WarehouseForm } from './api'

const T = '2025-03-01T10:00:00.000Z'

let items: Warehouse[] = [
  {
    id: '1880000000000000001',
    code: 'Code 1',
    name: 'Name 1',
    managerId: '',
    address: 'Address 1',
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000002',
    code: 'Code 2',
    name: 'Name 2',
    managerId: '',
    address: 'Address 2',
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000003',
    code: 'Code 3',
    name: 'Name 3',
    managerId: '',
    address: 'Address 3',
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000004',
    code: 'Code 4',
    name: 'Name 4',
    managerId: '',
    address: 'Address 4',
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000005',
    code: 'Code 5',
    name: 'Name 5',
    managerId: '',
    address: 'Address 5',
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Warehouse, b: Warehouse) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/warehouses',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.code.toLowerCase().includes(kw) || x.name.toLowerCase().includes(kw) || x.address.toLowerCase().includes(kw))
      if (query.managerId) rows = rows.filter((x) => x.managerId === query.managerId)
      if (query.status) rows = rows.filter((x) => x.status === query.status)
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/warehouses/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/warehouses',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as WarehouseForm
      const row: Warehouse = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/warehouses/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Warehouse = { ...cur, ...(body as WarehouseForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/warehouses/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/warehouses',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
