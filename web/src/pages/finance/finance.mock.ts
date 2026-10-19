import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Finance, FinanceForm } from './api'

const T = '2025-03-01T10:00:00.000Z'

let items: Finance[] = [
  {
    id: '1880000000000000001',
    code: 'Code 1',
    partnerId: '',
    direction: '',
    billDate: '2025-03-01',
    dueDate: '2025-03-01',
    ownerId: '',
    status: '',
    remark: 'Remark 1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000002',
    code: 'Code 2',
    partnerId: '',
    direction: '',
    billDate: '2025-03-02',
    dueDate: '2025-03-02',
    ownerId: '',
    status: '',
    remark: 'Remark 2',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000003',
    code: 'Code 3',
    partnerId: '',
    direction: '',
    billDate: '2025-03-03',
    dueDate: '2025-03-03',
    ownerId: '',
    status: '',
    remark: 'Remark 3',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000004',
    code: 'Code 4',
    partnerId: '',
    direction: '',
    billDate: '2025-03-04',
    dueDate: '2025-03-04',
    ownerId: '',
    status: '',
    remark: 'Remark 4',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000005',
    code: 'Code 5',
    partnerId: '',
    direction: '',
    billDate: '2025-03-05',
    dueDate: '2025-03-05',
    ownerId: '',
    status: '',
    remark: 'Remark 5',
    createdAt: T,
    updatedAt: T,
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Finance, b: Finance) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/finances',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.code.toLowerCase().includes(kw))
      if (query.partnerId) rows = rows.filter((x) => x.partnerId === query.partnerId)
      if (query.direction) rows = rows.filter((x) => x.direction === query.direction)
      if (query.ownerId) rows = rows.filter((x) => x.ownerId === query.ownerId)
      if (query.status) rows = rows.filter((x) => x.status === query.status)
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/finances/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/finances',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as FinanceForm
      const row: Finance = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/finances/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Finance = { ...cur, ...(body as FinanceForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/finances/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/finances',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
