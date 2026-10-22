import { defineMock, genId, mockError } from '@/framework/request/mock'
import type {
  AvailableDoc,
  Invoice,
  InvoiceAdjust,
  InvoiceDirection,
  InvoiceForm,
  InvoiceLink,
  InvoiceLinkForm,
} from './api'

/**
 * 前端 mock：接口形状与 internal/modules/invoice 对齐（金额都是分）。
 * 固定路径 /invoices/available-docs 必须先于 /invoices/:id 注册。
 */

interface Doc {
  id: string
  code: string
  docType: string
  docDate: string
  partnerId: string
  partnerName: string
  status: string
  totalAmountCent: number
  invoicedCent: number
  estimated: boolean
}

interface InvoiceRecord {
  id: string
  code: string
  invoiceNo: string
  direction: InvoiceDirection
  partnerId: string
  partnerName: string
  docDate: string
  amountCent: number
  taxCent: number
  status: string
  ownerId: string
  ownerName: string
  period: string
  remark: string
  links: InvoiceLink[]
  adjustments: InvoiceAdjust[]
  issueStatus?: string
  issuedNo?: string
  issuedAt?: string
  issueMessage?: string
}

const editableStatus = new Set(['draft', 'rejected'])
const effectiveStatus = new Set(['approved', 'partially_done', 'done'])
const P1 = 'partner-1'
const P2 = 'partner-2'

function actionsOf(status: string): string[] {
  switch (status) {
    case 'draft':
    case 'rejected':
      return ['submit', 'void']
    case 'submitted':
      return ['approve', 'reject']
    case 'approved':
      return ['unapprove', 'reverse']
    default:
      return []
  }
}

function directionDocType(direction: string): string {
  return direction === 'output' ? 'sales_out' : 'purchase_in'
}

let seq = 0
let docs: Doc[] = [
  { id: 'd1', code: 'IN20261001-0001', docType: 'purchase_in', docDate: '2026-10-01T00:00:00.000Z', partnerId: P1, partnerName: '华东原料', status: 'approved', totalAmountCent: 120000, invoicedCent: 120000, estimated: false },
  { id: 'd2', code: 'IN20261003-0001', docType: 'purchase_in', docDate: '2026-10-03T00:00:00.000Z', partnerId: P1, partnerName: '华东原料', status: 'approved', totalAmountCent: 50000, invoicedCent: 0, estimated: false },
  { id: 'd3', code: 'OUT20261002-0001', docType: 'sales_out', docDate: '2026-10-02T00:00:00.000Z', partnerId: P2, partnerName: '南方商贸', status: 'approved', totalAmountCent: 80000, invoicedCent: 0, estimated: false },
  { id: 'd4', code: 'IN20261005-0001', docType: 'purchase_in', docDate: '2026-10-05T00:00:00.000Z', partnerId: P1, partnerName: '华东原料', status: 'draft', totalAmountCent: 30000, invoicedCent: 0, estimated: false },
  { id: 'd5', code: 'OUT20261006-0001', docType: 'sales_out', docDate: '2026-10-06T00:00:00.000Z', partnerId: P1, partnerName: '华东原料', status: 'approved', totalAmountCent: 40000, invoicedCent: 0, estimated: false },
]

function docOf(id: string): Doc | undefined {
  return docs.find((d) => d.id === id)
}

let records: InvoiceRecord[] = [
  {
    id: genId(), code: 'IV20261001-0001', invoiceNo: 'FP-2026-001', direction: 'input', partnerId: P1, partnerName: '华东原料',
    docDate: '2026-10-01T00:00:00.000Z', amountCent: 120000, taxCent: 13805, status: 'approved', ownerId: '1', ownerName: '发票会计',
    period: '2026-10', remark: '暂估入库到票结清',
    links: [{ id: 'l1', docType: 'purchase_in', docId: 'd1', docCode: 'IN20261001-0001', amountCent: 120000, adjustCent: 0, cogsCent: 0, wasEstimated: true }],
    adjustments: [],
  },
  {
    id: genId(), code: 'IV20261002-0001', invoiceNo: 'FP-2026-002', direction: 'output', partnerId: P2, partnerName: '南方商贸',
    docDate: '2026-10-02T00:00:00.000Z', amountCent: 50000, taxCent: 5752, status: 'draft', ownerId: '1', ownerName: '发票会计',
    period: '2026-10', remark: '',
    links: [{ id: 'l2', docType: 'sales_out', docId: 'd3', docCode: 'OUT20261002-0001', amountCent: 50000, adjustCent: 0, cogsCent: 0, wasEstimated: false }],
    adjustments: [],
  },
  {
    id: genId(), code: 'IV20261004-0001', invoiceNo: 'FP-2026-003', direction: 'input', partnerId: P1, partnerName: '华东原料',
    docDate: '2026-10-04T00:00:00.000Z', amountCent: 50000, taxCent: 5752, status: 'submitted', ownerId: '1', ownerName: '发票会计',
    period: '2026-10', remark: '待审核',
    links: [{ id: 'l3', docType: 'purchase_in', docId: 'd2', docCode: 'IN20261003-0001', amountCent: 50000, adjustCent: 0, cogsCent: 0, wasEstimated: false }],
    adjustments: [],
  },
]

function linkWithDoc(link: InvoiceLink): InvoiceLink {
  const doc = docOf(link.docId)
  if (!doc) return link
  return {
    ...link,
    docCode: doc.code,
    docDate: doc.docDate,
    totalAmountCent: doc.totalAmountCent,
    invoicedCent: doc.invoicedCent,
    remainingCent: doc.totalAmountCent - doc.invoicedCent,
    estimated: doc.estimated,
  }
}

function decorate(rec: InvoiceRecord): Invoice {
  const links = rec.links.map(linkWithDoc)
  return {
    ...rec,
    partnerCode: rec.partnerId === P1 ? 'P-INV' : 'P-OTH',
    links,
    linkedCent: links.reduce((s, l) => s + l.amountCent, 0),
    linkCount: links.length,
    actions: actionsOf(rec.status),
    editable: editableStatus.has(rec.status),
  }
}

function find(id: string): InvoiceRecord {
  const rec = records.find((r) => r.id === id)
  if (!rec) mockError(404, 'Not found')
  return rec
}

function checkEditable(rec: InvoiceRecord) {
  if (!editableStatus.has(rec.status)) mockError(409, `Only draft or rejected invoices can be edited (current ${rec.status})`)
}

function linkSum(rec: InvoiceRecord): number {
  return rec.links.reduce((s, l) => s + l.amountCent, 0)
}

function nextCode(docDate: string | null): string {
  const day = (docDate ?? new Date().toISOString().slice(0, 10)).replaceAll('-', '')
  seq += 1
  return `IV${day}-${String(seq).padStart(4, '0')}`
}

function fromForm(f: InvoiceForm): InvoiceRecord {
  const docDate = f.docDate ?? new Date().toISOString().slice(0, 10)
  if (!f.partnerId) mockError(400, 'Partner is required')
  if (f.amountCent <= 0) mockError(400, 'Amount must be greater than 0')
  return {
    id: genId(), code: nextCode(f.docDate), invoiceNo: f.invoiceNo, direction: f.direction,
    partnerId: f.partnerId, partnerName: f.partnerId === P1 ? '华东原料' : '南方商贸',
    docDate: `${docDate}T00:00:00.000Z`, amountCent: f.amountCent, taxCent: f.taxCent,
    status: 'draft', ownerId: '1', ownerName: '发票会计', period: docDate.slice(0, 7), remark: f.remark,
    links: [], adjustments: [],
  }
}

function availableDoc(doc: Doc): AvailableDoc {
  return {
    id: doc.id, code: doc.code, docType: doc.docType, docDate: doc.docDate,
    partnerId: doc.partnerId, partnerName: doc.partnerName,
    totalAmountCent: doc.totalAmountCent, invoicedCent: doc.invoicedCent,
    remainingCent: doc.totalAmountCent - doc.invoicedCent, estimated: doc.estimated,
  }
}

defineMock([
  {
    method: 'GET',
    url: '/invoices/available-docs',
    handler: ({ query }) => {
      const direction = String(query.direction ?? '')
      if (direction !== 'input' && direction !== 'output') mockError(400, 'direction is required')
      const docType = directionDocType(direction)
      const partnerId = String(query.partnerId ?? '')
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      let rows = docs.filter((d) => d.docType === docType && effectiveStatus.has(d.status) &&
        d.totalAmountCent > d.invoicedCent)
      if (partnerId) rows = rows.filter((d) => d.partnerId === partnerId)
      if (kw) rows = rows.filter((d) => d.code.toLowerCase().includes(kw))
      const page = Math.max(1, Number(query.page) || 1)
      const pageSize = Math.max(1, Number(query.pageSize) || 10)
      return {
        list: rows.slice((page - 1) * pageSize, page * pageSize).map(availableDoc),
        total: rows.length,
        page,
        pageSize,
      }
    },
  },
  {
    method: 'GET',
    url: '/invoices',
    handler: ({ query }) => {
      let rows = records.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) {
        rows = rows.filter((r) => [r.code, r.invoiceNo, r.remark].some((v) => v.toLowerCase().includes(kw)))
      }
      if (query.direction) rows = rows.filter((r) => r.direction === query.direction)
      if (query.partnerId) rows = rows.filter((r) => r.partnerId === query.partnerId)
      if (query.status) rows = rows.filter((r) => r.status === query.status)
      if (query.from) rows = rows.filter((r) => r.docDate.slice(0, 10) >= String(query.from))
      if (query.to) rows = rows.filter((r) => r.docDate.slice(0, 10) <= String(query.to))
      const page = Math.max(1, Number(query.page) || 1)
      const pageSize = Math.max(1, Number(query.pageSize) || 10)
      return {
        list: rows.slice((page - 1) * pageSize, page * pageSize).map(decorate),
        total: rows.length,
        page,
        pageSize,
      }
    },
  },
  { method: 'GET', url: '/invoices/:id', handler: ({ params }) => decorate(find(params.id)) },
  {
    method: 'POST',
    url: '/invoices',
    handler: ({ body }) => {
      const rec = fromForm(body as InvoiceForm)
      records = [rec, ...records]
      return decorate(rec)
    },
  },
  {
    method: 'PUT',
    url: '/invoices/:id',
    handler: ({ params, body }) => {
      const rec = find(params.id)
      checkEditable(rec)
      const f = body as InvoiceForm
      if (f.amountCent < linkSum(rec)) mockError(400, 'Amount cannot be lower than linked total')
      if (rec.links.length > 0 && (f.direction !== rec.direction || f.partnerId !== rec.partnerId)) {
        mockError(409, 'Direction and partner are locked while links exist')
      }
      if (!f.partnerId) mockError(400, 'Partner is required')
      const docDate = f.docDate ?? rec.docDate.slice(0, 10)
      Object.assign(rec, {
        invoiceNo: f.invoiceNo, direction: f.direction, partnerId: f.partnerId,
        partnerName: f.partnerId === P1 ? '华东原料' : '南方商贸',
        docDate: `${docDate}T00:00:00.000Z`, amountCent: f.amountCent, taxCent: f.taxCent,
        period: docDate.slice(0, 7), remark: f.remark,
      })
      return decorate(rec)
    },
  },
  {
    method: 'DELETE',
    url: '/invoices',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',').filter(Boolean)
      for (const id of ids) checkEditable(find(id))
      records = records.filter((r) => !ids.includes(r.id))
      return { deleted: true }
    },
  },
  {
    method: 'DELETE',
    url: '/invoices/:id',
    handler: ({ params }) => {
      const rec = find(params.id)
      checkEditable(rec)
      records = records.filter((r) => r.id !== rec.id)
      return { deleted: true }
    },
  },
  {
    method: 'POST',
    url: '/invoices/:id/issue',
    handler: ({ params }: { params: Record<string, string> }) => {
      const rec = find(params.id)
      if (rec.direction !== 'output') mockError(400, 'Only output invoices can be issued')
      if (!effectiveStatus.has(rec.status)) mockError(409, 'Only effective invoices can be issued')
      if (rec.issueStatus !== 'issued') {
        rec.issueStatus = 'issued'
        rec.issuedNo = `EINV-${rec.code}`
        rec.issuedAt = new Date().toISOString()
      }
      return decorate(rec)
    },
  },
  ...(['submit', 'approve', 'reject', 'unapprove', 'void', 'reverse'] as const).map((action) => ({
    method: 'POST' as const,
    url: `/invoices/:id/${action}`,
    handler: ({ params }: { params: Record<string, string> }) => {
      const rec = find(params.id)
      if (!actionsOf(rec.status).includes(action)) mockError(409, `Cannot ${action} in status ${rec.status}`)
      if (action === 'approve') {
        for (const link of rec.links) {
          const doc = docOf(link.docId)
          if (!doc || !effectiveStatus.has(doc.status)) mockError(409, 'Source document is not effective')
          if (doc.invoicedCent + link.amountCent > doc.totalAmountCent) mockError(409, 'Source document has no remaining amount')
          doc.invoicedCent += link.amountCent
          if (doc.estimated && doc.invoicedCent === doc.totalAmountCent) {
            doc.estimated = false
            link.wasEstimated = true
          }
          link.adjustCent = 0
          link.cogsCent = 0
        }
        rec.status = 'approved'
      } else if (action === 'unapprove' || action === 'reverse') {
        for (const link of rec.links) {
          const doc = docOf(link.docId)
          if (doc) {
            doc.invoicedCent = Math.max(0, doc.invoicedCent - link.amountCent)
            if (link.wasEstimated) doc.estimated = true
          }
          link.wasEstimated = false
          link.adjustCent = 0
          link.cogsCent = 0
        }
        rec.adjustments = rec.adjustments.filter((a) => !rec.links.some((l) => l.id === a.linkId))
        rec.status = action === 'unapprove' ? 'draft' : 'reversed'
      } else {
        const to: Record<string, string> = { submit: 'submitted', reject: 'rejected', void: 'voided' }
        rec.status = to[action]
      }
      return decorate(rec)
    },
  })),
  {
    method: 'POST',
    url: '/invoices/:id/links',
    handler: ({ params, body }) => {
      const rec = find(params.id)
      checkEditable(rec)
      const f = body as InvoiceLinkForm
      if (f.amountCent <= 0) mockError(400, 'Link amount must be greater than 0')
      const doc = docOf(f.docId)
      if (!doc) mockError(404, 'Document not found')
      if (doc.docType !== directionDocType(rec.direction)) mockError(400, 'Document type does not match invoice direction')
      if (doc.partnerId !== rec.partnerId) mockError(409, 'Document partner does not match invoice partner')
      if (!effectiveStatus.has(doc.status)) mockError(409, 'Document is not effective')
      if (rec.links.some((l) => l.docId === doc.id)) mockError(409, 'Document is already linked')
      if (f.amountCent > doc.totalAmountCent - doc.invoicedCent) mockError(409, 'Link amount exceeds document remaining')
      if (linkSum(rec) + f.amountCent > rec.amountCent) mockError(400, 'Link amount exceeds invoice amount')
      rec.links.push({
        id: genId(), docType: doc.docType, docId: doc.id, docCode: doc.code,
        amountCent: f.amountCent, adjustCent: 0, cogsCent: 0, wasEstimated: false,
      })
      return decorate(rec)
    },
  },
  {
    method: 'DELETE',
    url: '/invoices/:id/links/:linkId',
    handler: ({ params }) => {
      const rec = find(params.id)
      checkEditable(rec)
      rec.links = rec.links.filter((l) => l.id !== params.linkId)
      rec.adjustments = rec.adjustments.filter((a) => a.linkId !== params.linkId)
      return decorate(rec)
    },
  },
])
