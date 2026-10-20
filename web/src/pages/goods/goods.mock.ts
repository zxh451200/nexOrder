import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Goods, GoodsForm } from './api'

const T = '2025-03-01T10:00:00.000Z'

let items: Goods[] = [
  {
    id: '1880000000000000001',
    code: 'Code 1',
    name: 'Name 1',
    spec: 'Spec 1',
    barCode: 'Bar Code 1',
    unit: '',
    categoryId: '',
    costMethod: '',
    shelfLifeDays: 10, safetyStockMilli: 0,
    status: '1',
    remark: 'Remark 1',
    image: [],
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000002',
    code: 'Code 2',
    name: 'Name 2',
    spec: 'Spec 2',
    barCode: 'Bar Code 2',
    unit: '',
    categoryId: '',
    costMethod: '',
    shelfLifeDays: 20, safetyStockMilli: 0,
    status: '1',
    remark: 'Remark 2',
    image: [],
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000003',
    code: 'Code 3',
    name: 'Name 3',
    spec: 'Spec 3',
    barCode: 'Bar Code 3',
    unit: '',
    categoryId: '',
    costMethod: '',
    shelfLifeDays: 30, safetyStockMilli: 0,
    status: '1',
    remark: 'Remark 3',
    image: [],
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000004',
    code: 'Code 4',
    name: 'Name 4',
    spec: 'Spec 4',
    barCode: 'Bar Code 4',
    unit: '',
    categoryId: '',
    costMethod: '',
    shelfLifeDays: 40, safetyStockMilli: 0,
    status: '1',
    remark: 'Remark 4',
    image: [],
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000005',
    code: 'Code 5',
    name: 'Name 5',
    spec: 'Spec 5',
    barCode: 'Bar Code 5',
    unit: '',
    categoryId: '',
    costMethod: '',
    shelfLifeDays: 50, safetyStockMilli: 0,
    status: '1',
    remark: 'Remark 5',
    image: [],
    createdAt: T,
    updatedAt: T,
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Goods, b: Goods) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/goodses',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.code.toLowerCase().includes(kw) || x.name.toLowerCase().includes(kw) || x.spec.toLowerCase().includes(kw) || x.barCode.toLowerCase().includes(kw))
      if (query.unit) rows = rows.filter((x) => x.unit === query.unit)
      if (query.categoryId) rows = rows.filter((x) => x.categoryId === query.categoryId)
      if (query.costMethod) rows = rows.filter((x) => x.costMethod === query.costMethod)
      if (query.status) rows = rows.filter((x) => x.status === query.status)
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/goodses/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/goodses',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as GoodsForm
      const row: Goods = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/goodses/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Goods = { ...cur, ...(body as GoodsForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/goodses/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/goodses',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
