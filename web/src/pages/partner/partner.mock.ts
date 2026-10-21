import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Partner, PartnerForm, PartnerPrice, PartnerPriceForm } from './api'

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

// 商品名称取自 goods.mock.ts 的固定数据；协议价按「数量阶梯 + 有效期」演示。
const GOODS: Record<string, { code: string; name: string }> = {
  '1880000000000000001': { code: 'Code 1', name: 'Name 1' },
  '1880000000000000002': { code: 'Code 2', name: 'Name 2' },
  '1880000000000000003': { code: 'Code 3', name: 'Name 3' },
}

let prices: PartnerPrice[] = [
  {
    id: '1880000000000000101',
    partnerId: '1880000000000000001',
    goodsId: '1880000000000000001',
    goodsCode: GOODS['1880000000000000001'].code,
    goodsName: GOODS['1880000000000000001'].name,
    minQtyMilli: 0,
    priceMicro: 100_000,
    validFrom: '',
    validTo: '',
    remark: '',
    updatedAt: T,
  },
  {
    id: '1880000000000000102',
    partnerId: '1880000000000000001',
    goodsId: '1880000000000000001',
    goodsCode: GOODS['1880000000000000001'].code,
    goodsName: GOODS['1880000000000000001'].name,
    minQtyMilli: 10_000,
    priceMicro: 95_000,
    validFrom: '2025-01-01',
    validTo: '2025-12-31',
    remark: '',
    updatedAt: T,
  },
]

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
  {
    method: 'GET',
    url: '/partner-prices',
    handler: ({ query }) => {
      let rows = prices.slice()
      if (query.partnerId) rows = rows.filter((p) => p.partnerId === String(query.partnerId))
      if (query.goodsId) rows = rows.filter((p) => p.goodsId === String(query.goodsId))
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((p) => p.goodsCode.toLowerCase().includes(kw) || p.goodsName.toLowerCase().includes(kw))
      if (query.qtyMilli !== undefined && String(query.qtyMilli) !== '') {
        const qty = Number(query.qtyMilli)
        rows = rows.filter((p) => p.minQtyMilli <= qty)
      }
      if (query.onDate) {
        const day = String(query.onDate)
        rows = rows.filter((p) => (!p.validFrom || p.validFrom <= day) && (!p.validTo || p.validTo >= day))
      }
      rows.sort((a, b) => b.minQtyMilli - a.minQtyMilli || b.id.localeCompare(a.id))
      return rows
    },
  },
  {
    method: 'POST',
    url: '/partner-prices',
    handler: ({ body }) => {
      const f = body as PartnerPriceForm
      const editing = f.id ? prices.find((p) => p.id === f.id) : undefined
      if (f.id && !editing) mockError(404, 'Not found')
      const dup = prices.find(
        (p) =>
          p.id !== f.id &&
          p.partnerId === f.partnerId &&
          p.goodsId === f.goodsId &&
          p.minQtyMilli === f.minQtyMilli &&
          p.validFrom === f.validFrom &&
          p.validTo === f.validTo,
      )
      const now = new Date().toISOString()
      if (dup) {
        const next: PartnerPrice = { ...dup, priceMicro: f.priceMicro, remark: f.remark, updatedAt: now }
        prices = prices.filter((p) => p.id !== f.id).map((p) => (p.id === dup.id ? next : p))
        return next
      }
      const g = GOODS[f.goodsId] ?? { code: '', name: '' }
      const row: PartnerPrice = {
        id: f.id || genId(),
        partnerId: f.partnerId,
        goodsId: f.goodsId,
        goodsCode: g.code,
        goodsName: g.name,
        minQtyMilli: f.minQtyMilli,
        priceMicro: f.priceMicro,
        validFrom: f.validFrom,
        validTo: f.validTo,
        remark: f.remark,
        updatedAt: now,
      }
      prices = editing ? prices.map((p) => (p.id === row.id ? row : p)) : [...prices, row]
      return row
    },
  },
  {
    method: 'DELETE',
    url: '/partner-prices/:id',
    handler: ({ params }) => {
      prices = prices.filter((p) => p.id !== params.id)
      return null
    },
  },
])
