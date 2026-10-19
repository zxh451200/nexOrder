import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Flow, FlowForm } from './api'

const T = '2025-03-01T10:00:00.000Z'

let items: Flow[] = [
  {
    id: '1880000000000000001',
    code: 'Code 1',
    name: 'Name 1',
    docType: '',
    mode: '',
    enabled: false,
    remark: 'Remark 1',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000002',
    code: 'Code 2',
    name: 'Name 2',
    docType: '',
    mode: '',
    enabled: true,
    remark: 'Remark 2',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000003',
    code: 'Code 3',
    name: 'Name 3',
    docType: '',
    mode: '',
    enabled: false,
    remark: 'Remark 3',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000004',
    code: 'Code 4',
    name: 'Name 4',
    docType: '',
    mode: '',
    enabled: true,
    remark: 'Remark 4',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1880000000000000005',
    code: 'Code 5',
    name: 'Name 5',
    docType: '',
    mode: '',
    enabled: false,
    remark: 'Remark 5',
    createdAt: T,
    updatedAt: T,
  },
]

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Flow, b: Flow) => b.id.localeCompare(a.id)

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/flows',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => x.code.toLowerCase().includes(kw) || x.name.toLowerCase().includes(kw))
      if (query.docType) rows = rows.filter((x) => x.docType === query.docType)
      if (query.mode) rows = rows.filter((x) => x.mode === query.mode)
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/flows/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/flows',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as FlowForm
      const row: Flow = { ...f, id: genId(), createdAt: now, updatedAt: now }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/flows/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const next: Flow = { ...cur, ...(body as FlowForm), id: cur.id, updatedAt: new Date().toISOString() }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/flows/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/flows',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
