import { defineMock, genId } from '@/framework/request/mock'
import type { GenerateForm, Voucher } from './api'

const now = new Date().toISOString()
let rows: Voucher[] = [
  {
    id: genId(), code: 'PZ20261001-0001', voucherDate: '2026-10-01', period: '2026-10',
    status: 'draft', sourceType: 'purchase_in', sourceCode: 'IN20261001-0001',
    summary: '采购入库 IN20261001-0001', totalDebitCent: 120000, totalCreditCent: 120000,
    remark: '', createdAt: now, updatedAt: now,
    items: [
      { id: 'i1', lineNo: 1, summary: '采购入库', accountCode: '1405', accountName: '库存商品', debitCent: 120000, creditCent: 0, auxType: '', auxName: '' },
      { id: 'i2', lineNo: 2, summary: '采购入库', accountCode: '2202', accountName: '应付账款', debitCent: 0, creditCent: 120000, auxType: '', auxName: '' },
    ],
  },
]

defineMock([
  {
    method: 'GET',
    url: '/vouchers',
    handler: ({ query }) => {
      let list = rows.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) list = list.filter((r) => [r.code, r.sourceCode, r.summary].some((v) => v.toLowerCase().includes(kw)))
      if (query.status) list = list.filter((r) => r.status === query.status)
      if (query.sourceType) list = list.filter((r) => r.sourceType === query.sourceType)
      if (query.from) list = list.filter((r) => r.voucherDate >= String(query.from))
      if (query.to) list = list.filter((r) => r.voucherDate <= String(query.to))
      const page = Math.max(1, Number(query.page) || 1)
      const pageSize = Math.max(1, Number(query.pageSize) || 10)
      return { list: list.slice((page - 1) * pageSize, page * pageSize), total: list.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/vouchers/:id', handler: ({ params }) => rows.find((r) => r.id === params.id) ?? null },
  {
    method: 'POST',
    url: '/vouchers/generate',
    handler: ({ body }) => {
      const f = body as GenerateForm
      const id = genId()
      const v: Voucher = {
        id, code: `PZ${(f.from ?? '').replaceAll('-', '')}-0001`, voucherDate: f.to ?? now.slice(0, 10),
        period: (f.to ?? now).slice(0, 7), status: 'draft', sourceType: f.docType,
        sourceCode: 'MOCK-' + id.slice(-4), summary: `模拟凭证 ${f.docType}`,
        totalDebitCent: 10000, totalCreditCent: 10000, remark: '', createdAt: now, updatedAt: now,
        items: [
          { id: genId(), lineNo: 1, summary: '模拟', accountCode: '1002', accountName: '银行存款', debitCent: 10000, creditCent: 0, auxType: '', auxName: '' },
          { id: genId(), lineNo: 2, summary: '模拟', accountCode: '1122', accountName: '应收账款', debitCent: 0, creditCent: 10000, auxType: '', auxName: '' },
        ],
      }
      rows = [v, ...rows]
      return { generated: [v], skipped: [] }
    },
  },
  {
    method: 'DELETE',
    url: '/vouchers',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',').filter(Boolean)
      rows = rows.filter((r) => !ids.includes(r.id))
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/vouchers/:id',
    handler: ({ params }) => {
      rows = rows.filter((r) => r.id !== params.id)
      return null
    },
  },
])
