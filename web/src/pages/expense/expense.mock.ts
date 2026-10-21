import { defineMock, genId, mockError } from '@/framework/request/mock'
import type { Expense, ExpenseForm, ExpenseKind } from './api'

/**
 * 前端 mock：让页面在 VITE_MOCK=true 的开发环境先跑通，
 * 接口形状与 internal/modules/expense 的 dto.go 对齐（金额都是分）。
 */

const editableStatus = new Set(['draft', 'rejected'])

function actionsOf(status: string): string[] {
  switch (status) {
    case 'draft':
    case 'rejected':
      return ['submit', 'void']
    case 'submitted':
      return ['approve', 'reject']
    case 'approved':
      return ['unapprove']
    default:
      return []
  }
}

function decorate(row: Expense): Expense {
  return { ...row, actions: actionsOf(row.status), editable: editableStatus.has(row.status) }
}

const T = '2026-10-01T09:00:00.000Z'
let seq = 0
const seed: Expense[] = [
  {
    id: genId(), code: 'EX20261001-0001', kind: 'expense', category: '差旅费', partnerId: '',
    partnerCode: '', partnerName: '', docDate: T, amountCent: 128000, method: 'transfer', account: '基本户',
    status: 'approved', ownerId: '1', ownerName: '费用会计', period: '2026-10', remark: '客户拜访差旅',
    actions: [], editable: false,
  },
  {
    id: genId(), code: 'EX20261003-0001', kind: 'income', category: '废料出售', partnerId: '',
    partnerCode: '', partnerName: '', docDate: T, amountCent: 56000, method: 'cash', account: '备用金',
    status: 'draft', ownerId: '1', ownerName: '费用会计', period: '2026-10', remark: '',
    actions: [], editable: true,
  },
]
let items: Expense[] = seed.map(decorate)

const find = (id: string) => items.find((x) => x.id === id) ?? mockError(404, 'Not found')

function nextCode(docDate: string | null): string {
  const day = (docDate ?? new Date().toISOString().slice(0, 10)).replaceAll('-', '')
  seq += 1
  return `EX${day}-${String(seq).padStart(4, '0')}`
}

function fromForm(f: ExpenseForm): Expense {
  const docDate = f.docDate ?? new Date().toISOString().slice(0, 10)
  return {
    id: genId(), code: nextCode(f.docDate), kind: f.kind as ExpenseKind, category: f.category,
    partnerId: f.partnerId ?? '', partnerCode: '', partnerName: f.partnerId ? '往来单位' : '',
    docDate: `${docDate}T00:00:00.000Z`, amountCent: f.amountCent, method: f.method, account: f.account,
    status: 'draft', ownerId: '1', ownerName: '费用会计', period: docDate.slice(0, 7), remark: f.remark,
    actions: [], editable: true,
  }
}

// 固定路径必须先于 /:id 注册
defineMock([
  {
    method: 'GET',
    url: '/expenses',
    handler: ({ query }) => {
      let rows = items.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) {
        rows = rows.filter((x) =>
          [x.code, x.category, x.remark].some((v) => v.toLowerCase().includes(kw)),
        )
      }
      if (query.kind) rows = rows.filter((x) => x.kind === query.kind)
      if (query.status) rows = rows.filter((x) => x.status === query.status)
      const page = Math.max(1, Number(query.page) || 1)
      const pageSize = Math.max(1, Number(query.pageSize) || 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize), total: rows.length, page, pageSize }
    },
  },
  { method: 'GET', url: '/expenses/:id', handler: ({ params }) => find(params.id) },
  {
    method: 'POST',
    url: '/expenses',
    handler: ({ body }) => {
      const row = decorate(fromForm(body as ExpenseForm))
      items = [row, ...items]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/expenses/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      if (!editableStatus.has(cur.status)) mockError(409, 'Only draft or rejected documents can be edited')
      const f = body as ExpenseForm
      const docDate = f.docDate ?? cur.docDate.slice(0, 10)
      const next = decorate({
        ...cur, kind: f.kind, category: f.category, partnerId: f.partnerId ?? '',
        partnerName: f.partnerId ? '往来单位' : '', docDate: `${docDate}T00:00:00.000Z`,
        amountCent: f.amountCent, method: f.method, account: f.account,
        period: docDate.slice(0, 7), remark: f.remark,
      })
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/expenses/:id',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (!editableStatus.has(cur.status)) mockError(409, 'Only draft or rejected documents can be deleted')
      items = items.filter((x) => x.id !== cur.id)
      return { deleted: true }
    },
  },
  ...(['submit', 'approve', 'reject', 'unapprove', 'void'] as const).map((action) => ({
    method: 'POST' as const,
    url: `/expenses/:id/${action}`,
    handler: ({ params }: { params: Record<string, string> }) => {
      const cur = find(params.id)
      if (!actionsOf(cur.status).includes(action)) mockError(409, `Cannot ${action} in status ${cur.status}`)
      const to: Record<string, string> = {
        submit: 'submitted', approve: 'approved', reject: 'rejected', unapprove: 'draft', void: 'voided',
      }
      const next = decorate({ ...cur, status: to[action] })
      items = items.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  })),
])
