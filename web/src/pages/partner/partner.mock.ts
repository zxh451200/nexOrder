import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Partner, PartnerForm } from './api'

const T = '2025-03-01T10:00:00.000Z'

let items: Partner[] = [
  {
    id: '1880000000000000001',
    code: 'Code 1',
    name: 'Name 1',
    roles: '',
    contact: 'Contact 1',
    phone: 'Phone 1',
    taxNo: 'Tax No 1',
    creditCode: 'Credit Code 1',
    termDays: 10,
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000002',
    code: 'Code 2',
    name: 'Name 2',
    roles: '',
    contact: 'Contact 2',
    phone: 'Phone 2',
    taxNo: 'Tax No 2',
    creditCode: 'Credit Code 2',
    termDays: 20,
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000003',
    code: 'Code 3',
    name: 'Name 3',
    roles: '',
    contact: 'Contact 3',
    phone: 'Phone 3',
    taxNo: 'Tax No 3',
    creditCode: 'Credit Code 3',
    termDays: 30,
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000004',
    code: 'Code 4',
    name: 'Name 4',
    roles: '',
    contact: 'Contact 4',
    phone: 'Phone 4',
    taxNo: 'Tax No 4',
    creditCode: 'Credit Code 4',
    termDays: 40,
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000005',
    code: 'Code 5',
    name: 'Name 5',
    roles: '',
    contact: 'Contact 5',
    phone: 'Phone 5',
    taxNo: 'Tax No 5',
    creditCode: 'Credit Code 5',
    termDays: 50,
    status: '1',
    createdAt: T,
    updatedAt: T,
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Partner, b: Partner) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/partners',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.code.toLowerCase().includes(kw) || x.name.toLowerCase().includes(kw) || x.contact.toLowerCase().includes(kw) || x.phone.toLowerCase().includes(kw) || x.taxNo.toLowerCase().includes(kw) || x.creditCode.toLowerCase().includes(kw))
      if (query.roles) rows = rows.filter((x) => x.roles === query.roles)
      if (query.status) rows = rows.filter((x) => x.status === query.status)
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/partners/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/partners',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as PartnerForm
      const row: Partner = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/partners/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Partner = { ...cur, ...(body as PartnerForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/partners/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/partners',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
