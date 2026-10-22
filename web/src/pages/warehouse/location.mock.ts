import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { WarehouseLocation, WarehouseLocationForm } from './locationApi'

const T = '2025-03-01T10:00:00.000Z'

// 与 warehouse.mock.ts 的种子仓库 ID 对齐，列表里能直接看到仓库名。
const warehouseNames: Record<string, string> = {
  '1880000000000000001': 'Name 1',
  '1880000000000000002': 'Name 2',
  '1880000000000000003': 'Name 3',
  '1880000000000000004': 'Name 4',
  '1880000000000000005': 'Name 5',
}

const seed: WarehouseLocation[] = [
  {
    id: '1890000000000000001',
    warehouseId: '1880000000000000001',
    warehouseName: 'Name 1',
    code: 'A-01-01',
    name: 'A 区一号位',
    zone: 'A',
    sort: 10,
    status: '1',
    remark: '靠墙',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1890000000000000002',
    warehouseId: '1880000000000000001',
    warehouseName: 'Name 1',
    code: 'A-01-02',
    name: 'A 区二号位',
    zone: 'A',
    sort: 20,
    status: '1',
    remark: '',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1890000000000000003',
    warehouseId: '1880000000000000002',
    warehouseName: 'Name 2',
    code: 'B-01-01',
    name: 'B 区一号位',
    zone: 'B',
    sort: 10,
    status: '1',
    remark: '',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1890000000000000004',
    warehouseId: '1880000000000000002',
    warehouseName: 'Name 2',
    code: 'B-02-01',
    name: 'B 区二号架',
    zone: 'B',
    sort: 20,
    status: '0',
    remark: '停用待整理',
    createdAt: T,
    updatedAt: T,
  },
  {
    id: '1890000000000000005',
    warehouseId: '1880000000000000003',
    warehouseName: 'Name 3',
    code: 'C-01-01',
    name: 'C 区一号位',
    zone: 'C',
    sort: 10,
    status: '1',
    remark: '',
    createdAt: T,
    updatedAt: T,
  },
]

let items: WarehouseLocation[] = seed.map((x) => ({ ...x }))

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: WarehouseLocation, b: WarehouseLocation) => a.sort - b.sort || a.id.localeCompare(b.id)
const nameOf = (warehouseId: string) => warehouseNames[warehouseId] ?? ''

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/warehouse-locations',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) {
        rows = rows.filter((x) =>
          [x.code, x.name, x.zone, x.remark].some((v) => v.toLowerCase().includes(kw)),
        )
      }
      if (query.warehouseId) rows = rows.filter((x) => x.warehouseId === query.warehouseId)
      if (query.status) rows = rows.filter((x) => x.status === query.status)
      rows.sort(order)
      const page = Math.max(1, Number(query.page ?? 1) || 1)
      const pageSize = Math.max(1, Number(query.pageSize ?? 10) || 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/warehouse-locations/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/warehouse-locations',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as WarehouseLocationForm
      const row: WarehouseLocation = {
        ...f,
        warehouseName: nameOf(f.warehouseId),
        id: genId(),
        createdAt: now,
        updatedAt: now,
      }
      items = [...items, row]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/warehouse-locations/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      const f = body as WarehouseLocationForm
      const next: WarehouseLocation = {
        ...cur,
        ...f,
        warehouseName: nameOf(f.warehouseId),
        id: cur.id,
        updatedAt: new Date().toISOString(),
      }
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/warehouse-locations/:id',
    handler: ({ params }) => {
      items = items.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/warehouse-locations',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',').filter(Boolean)
      items = items.filter((x) => !ids.includes(x.id))
      return null
    },
  },
])
