import { defineMock, genId, mockError } from '@/framework/request/mock'
import { previewLine, qtyText } from '@/pages/_shared/money'
import { DOC_STATUS, mockAllowedActions, mockEditable, mockNextStatus, mockReturnable } from '@/pages/_shared/docflowMock'
import type { Purchase, PurchaseItem, PurchaseItemForm, PurchaseReturn } from './api'

/**
 * 形状与后端 internal/modules/purchase 的 View / ItemView / ReturnView 对齐，
 * 字段口径也是（分 / 1e-3 数量 / 1e-4 单价 / 1e-6 税率）。
 * 与销售 mock 的唯一实质差异：往来单位是供应商（supplier*），
 * 明细行上的流转量是已入库数量（receivedMilli）而不是已出库。
 */

const T = '2025-03-01T10:00:00.000Z'

const GOODS: Record<string, { code: string; name: string; uom: string; price: number }> = {
  '1880000000000000101': { code: 'G-001', name: '工业轴承 6205', uom: 'pcs', price: 2800000 },
  '1880000000000000102': { code: 'G-002', name: '不锈钢螺栓 M8', uom: 'kg', price: 10500000 },
  '1880000000000000104': { code: 'G-004', name: '密封圈组合', uom: 'set', price: 660000 },
}

const PARTNERS: Record<string, string> = {
  '1880000000000000601': '苏州金泰金属',
  '1880000000000000602': '无锡远东密封',
}
const WAREHOUSES: Record<string, string> = {
  '1880000000000000301': '华东主仓',
  '1880000000000000303': '苏州原料仓',
}
const OWNERS: Record<string, string> = {
  '1880000000000000401': '张三',
  '1880000000000000403': '王五',
}

interface LineSeed {
  goodsId: string
  qtyMilli: number
  discountCent?: number
  taxRateMicro?: number
  priceMicro?: number
  receivedMilli?: number
  returnedMilli?: number
}

function buildItem(docId: string, lineNo: number, s: LineSeed): PurchaseItem {
  const g = GOODS[s.goodsId] ?? { code: '', name: '', uom: 'pcs', price: 0 }
  const price = s.priceMicro ?? g.price
  const p = previewLine(s.qtyMilli, price, s.discountCent ?? 0, s.taxRateMicro ?? 0)
  const returned = s.returnedMilli ?? 0
  return {
    id: `${docId}-L${lineNo}`, docId, lineNo, goodsId: s.goodsId, goodsCode: g.code, goodsName: g.name,
    skuId: '', batchId: '', uom: g.uom, qtyMilli: s.qtyMilli, uom2: '', qty2Milli: 0,
    unitPriceMicro: price, amountCent: p.amount, discountCent: s.discountCent ?? 0,
    taxRateMicro: s.taxRateMicro ?? 0, taxCent: p.tax, totalCent: p.total, costMicro: 0,
    receivedMilli: s.receivedMilli ?? 0, returnedMilli: returned,
    remainingQtyMilli: s.qtyMilli - returned, originLineId: '', remark: '',
  }
}

function sumLines(items: PurchaseItem[]) {
  return items.reduce(
    (acc, it) => ({
      qty: acc.qty + it.qtyMilli,
      amount: acc.amount + it.amountCent,
      discount: acc.discount + it.discountCent,
      tax: acc.tax + it.taxCent,
    }),
    { qty: 0, amount: 0, discount: 0, tax: 0 },
  )
}

/** 单头的合计、可用动作、可编辑/可退货标记都在这里一次算清。 */
function withComputed(doc: Purchase): Purchase {
  const items = doc.items ?? []
  const s = sumLines(items)
  return {
    ...doc,
    totalQtyMilli: s.qty,
    totalAmountCent: s.amount,
    taxCent: s.tax,
    lineCount: items.length,
    actions: mockAllowedActions(doc.status),
    editable: mockEditable(doc.status),
    returnable: mockReturnable(doc.status),
  }
}

function makeDoc(
  id: string,
  code: string,
  status: string,
  supplierId: string,
  warehouseId: string,
  ownerId: string,
  docDate: string,
  lines: LineSeed[],
  remark: string,
  estimated = false,
): Purchase {
  const items = lines.map((l, i) => buildItem(id, i + 1, l))
  return withComputed({
    id, code, docDate: `${docDate}T00:00:00.000Z`, status, period: docDate.slice(0, 7),
    ownerId, ownerName: OWNERS[ownerId] ?? '', deptId: '',
    supplierId, supplierCode: `S-${supplierId.slice(-3)}`, supplierName: PARTNERS[supplierId] ?? '',
    warehouseId, warehouseName: WAREHOUSES[warehouseId] ?? '',
    originDocType: '', originDocId: '',
    totalQtyMilli: 0, totalAmountCent: 0, discountCent: 0, taxCent: 0, settledCent: 0, estimated,
    remark, createdAt: T, updatedAt: T,
    actions: [], editable: false, returnable: false, lineCount: 0,
    items, returns: [],
  })
}

let docs: Purchase[] = [
  makeDoc('1880000000000000011', 'CG202503011', DOC_STATUS.draft, '1880000000000000601', '1880000000000000301', '1880000000000000401', '2025-03-02',
    [{ goodsId: '1880000000000000101', qtyMilli: 30000, taxRateMicro: 130000 },
     { goodsId: '1880000000000000102', qtyMilli: 1500, discountCent: 3000, taxRateMicro: 130000 }], '新采购，待提交'),
  makeDoc('1880000000000000012', 'CG202503012', DOC_STATUS.submitted, '1880000000000000602', '1880000000000000303', '1880000000000000403', '2025-03-05',
    [{ goodsId: '1880000000000000104', qtyMilli: 5000 }], '等审核，暂估入库', true),
  makeDoc('1880000000000000013', 'CG202503013', DOC_STATUS.approved, '1880000000000000601', '1880000000000000301', '1880000000000000401', '2025-03-09',
    [{ goodsId: '1880000000000000101', qtyMilli: 12000, taxRateMicro: 130000, receivedMilli: 12000, returnedMilli: 2000 }], '已入库，退过 2 件给供应商'),
  makeDoc('1880000000000000014', 'CG202503014', DOC_STATUS.rejected, '1880000000000000602', '1880000000000000303', '1880000000000000403', '2025-03-12',
    [{ goodsId: '1880000000000000102', qtyMilli: 800 }], '供应商报价过期'),
  makeDoc('1880000000000000015', 'CG202503015', DOC_STATUS.done, '1880000000000000601', '1880000000000000301', '1880000000000000401', '2025-03-18',
    [{ goodsId: '1880000000000000104', qtyMilli: 6000, receivedMilli: 6000 }], '已完成，只能红冲'),
]

let returns: PurchaseReturn[] = [
  {
    id: '1880000000000000511', code: 'CT202503011', docDate: '2025-03-10T00:00:00.000Z',
    status: DOC_STATUS.approved, reason: '来料尺寸超差', reasonCode: 'spec', originDocId: '1880000000000000013',
    supplierId: '1880000000000000202', supplierName: '示例供应商', originDocCode: 'CG202503013',
    totalQtyMilli: 2000, totalAmountCent: 632, warehouseId: '1880000000000000301',
    warehouseName: WAREHOUSES['1880000000000000301'], remark: '', createdAt: T,
    actions: mockAllowedActions(DOC_STATUS.approved),
    items: [{
      id: '1880000000000000511-L1', docId: '1880000000000000511', lineNo: 1,
      goodsId: '1880000000000000101', goodsCode: GOODS['1880000000000000101'].code,
      goodsName: GOODS['1880000000000000101'].name, uom: 'pcs', qtyMilli: 2000,
      unitPriceMicro: 2800000, amountCent: 560, discountCent: 0, taxRateMicro: 130000,
      taxCent: 72, originLineId: '1880000000000000013-L1', remark: '',
    }],
  },
]

const find = (id: string): Purchase => docs.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Purchase, b: Purchase) => b.id.localeCompare(a.id)

/** 列表响应不带 items / returns：与后端一致。 */
const toListItem = (d: Purchase): Purchase => {
  // 浅拷贝后删掉子对象：列表响应不带 items / returns（与后端一致）
  const rest: Purchase = { ...d }
  delete rest.items
  delete rest.returns
  return rest
}

function itemsFromBody(docId: string, form: { items?: PurchaseItemForm[] }): PurchaseItem[] {
  return (form.items ?? []).map((f, i) =>
    buildItem(docId, i + 1, {
      goodsId: f.goodsId, qtyMilli: f.qtyMilli, discountCent: f.discountCent,
      taxRateMicro: f.taxRateMicro, priceMicro: f.unitPriceMicro,
    }),
  )
}

defineMock([
  {
    method: 'GET',
    url: '/purchases',
    handler: ({ query }) => {
      let rows = docs.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => `${x.code} ${x.supplierName} ${x.remark}`.toLowerCase().includes(kw))
      if (query.supplierId) rows = rows.filter((x) => x.supplierId === String(query.supplierId))
      if (query.warehouseId) rows = rows.filter((x) => x.warehouseId === String(query.warehouseId))
      if (query.ownerId) rows = rows.filter((x) => x.ownerId === String(query.ownerId))
      if (query.status) rows = rows.filter((x) => x.status === String(query.status))
      rows.sort(order)
      const page = Number(query.page ?? 1)
      const pageSize = Number(query.pageSize ?? 10)
      return { list: rows.slice((page - 1) * pageSize, page * pageSize).map(toListItem), total: rows.length, page, pageSize }
    },
  },
  {
    method: 'GET',
    url: '/purchases/:id',
    handler: ({ params }) => {
      const d = find(params.id)
      return { ...d, returns: returns.filter((r) => r.originDocId === params.id) }
    },
  },
  {
    method: 'POST',
    url: '/purchases',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as Record<string, unknown> & { items?: PurchaseItemForm[]; code?: string; docDate?: string | null }
      const id = genId()
      const supplierId = String(f.supplierId ?? '')
      const warehouseId = String(f.warehouseId ?? '')
      const ownerId = String(f.ownerId ?? '')
      const docDate = String(f.docDate ?? now.slice(0, 10))
      const row = withComputed({
        id, code: String(f.code ?? '') || `CG${id.slice(-9)}`, docDate: `${docDate}T00:00:00.000Z`,
        status: DOC_STATUS.draft, period: docDate.slice(0, 7),
        ownerId, ownerName: OWNERS[ownerId] ?? '', deptId: '',
        supplierId, supplierCode: `S-${supplierId.slice(-3)}`, supplierName: PARTNERS[supplierId] ?? '',
        warehouseId, warehouseName: WAREHOUSES[warehouseId] ?? '',
        originDocType: '', originDocId: '',
        totalQtyMilli: 0, totalAmountCent: 0, discountCent: Number(f.discountCent ?? 0), taxCent: 0, settledCent: 0,
        estimated: f.estimated === true,
        remark: String(f.remark ?? ''), createdAt: now, updatedAt: now,
        actions: [], editable: false, returnable: false, lineCount: 0,
        items: itemsFromBody(id, f), returns: [],
      })
      docs = [row, ...docs]
      return row
    },
  },
  {
    method: 'PUT',
    url: '/purchases/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      if (!cur.editable) mockError(409, `单据状态为 ${cur.status}，不能修改`)
      const f = body as Record<string, unknown> & { items?: PurchaseItemForm[] }
      const docDate = String(f.docDate ?? cur.docDate).slice(0, 10)
      const supplierId = String(f.supplierId ?? cur.supplierId)
      const warehouseId = String(f.warehouseId ?? cur.warehouseId)
      const ownerId = String(f.ownerId ?? cur.ownerId)
      const next = withComputed({
        ...cur,
        // 单号不可变：后端同样忽略请求里的 code
        docDate: `${docDate}T00:00:00.000Z`,
        period: docDate.slice(0, 7),
        supplierId, supplierCode: `S-${supplierId.slice(-3)}`, supplierName: PARTNERS[supplierId] ?? '',
        warehouseId, warehouseName: WAREHOUSES[warehouseId] ?? '',
        ownerId, ownerName: OWNERS[ownerId] ?? '',
        discountCent: Number(f.discountCent ?? cur.discountCent),
        // 与后端一致：PUT 不传 estimated 时保持原值
        estimated: typeof f.estimated === 'boolean' ? f.estimated : cur.estimated,
        remark: String(f.remark ?? cur.remark),
        updatedAt: new Date().toISOString(),
        items: itemsFromBody(cur.id, f),
      })
      docs = docs.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
  {
    method: 'DELETE',
    url: '/purchases/:id',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (!cur.editable) mockError(409, `单据 ${cur.code} 状态为 ${cur.status}，不能删除`)
      docs = docs.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/purchases',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      docs = docs.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  // 退货：必须在通用的 /:id/:action 之前注册，否则会被动作路由吃掉
  {
    method: 'GET',
    url: '/purchases/:id/returns',
    handler: ({ params }) => returns.filter((r) => r.originDocId === params.id),
  },
  {
    method: 'POST',
    url: '/purchases/:id/returns',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      if (!cur.returnable) mockError(409, `单据状态为 ${cur.status}，不能退货`)
      const now = new Date().toISOString()
      const id = genId()
      const f = body as { docDate?: string | null; reason?: string; remark?: string; warehouseId?: string; lines?: { lineId: string; qtyMilli: number }[] }
      const lines = f.lines ?? []
      if (lines.length === 0) mockError(400, '请选择退货行')
      const items = lines.map((ln, i) => {
        const src = (cur.items ?? []).find((it) => it.id === ln.lineId)
        if (!src) return null
        // 超退由后端拒绝，mock 同样兜一条，避免演出真接口不给的结果
        if (ln.qtyMilli > src.remainingQtyMilli) {
          mockError(400, `第 ${src.lineNo} 行最多可退 ${qtyText(src.remainingQtyMilli)}`)
        }
        const p = previewLine(ln.qtyMilli, src.unitPriceMicro, 0, src.taxRateMicro)
        return {
          id: `${id}-L${i + 1}`, docId: id, lineNo: i + 1, goodsId: src.goodsId,
          goodsCode: src.goodsCode, goodsName: src.goodsName, uom: src.uom, qtyMilli: ln.qtyMilli,
          unitPriceMicro: src.unitPriceMicro, amountCent: p.amount, discountCent: 0,
          taxRateMicro: src.taxRateMicro, taxCent: p.tax, originLineId: src.id, remark: '',
        }
      }).filter(Boolean) as PurchaseReturn['items']

      const warehouseId = String(f.warehouseId ?? '') || cur.warehouseId
      const row: PurchaseReturn = {
        id, code: `CT${id.slice(-9)}`, docDate: `${String(f.docDate ?? now.slice(0, 10))}T00:00:00.000Z`,
        status: DOC_STATUS.draft, reason: f.reason ?? '', reasonCode: '', originDocId: cur.id,
        supplierId: cur.supplierId, supplierName: cur.supplierName ?? '', originDocCode: cur.code,
        totalQtyMilli: items.reduce((a, it) => a + it.qtyMilli, 0),
        totalAmountCent: items.reduce((a, it) => a + it.amountCent + it.taxCent, 0),
        warehouseId, warehouseName: WAREHOUSES[warehouseId] ?? '', remark: f.remark ?? '',
        createdAt: now, items, actions: mockAllowedActions(DOC_STATUS.draft),
      }
      returns = [...returns, row]
      // 回写原单行的已退数量，退货后「剩余可退」要跟着变
      docs = docs.map((x) =>
        x.id === cur.id
          ? withComputed({
              ...x,
              items: (x.items ?? []).map((it) => {
                const hit = lines.find((ln) => ln.lineId === it.id)
                return hit ? { ...it, returnedMilli: it.returnedMilli + hit.qtyMilli } : it
              }),
            })
          : x,
      )
      return row
    },
  },
  {
    method: 'POST',
    url: '/purchases/:id/:action',
    handler: ({ params, body }) => {
      void body
      const cur = find(params.id)
      const to = mockNextStatus(cur.status, params.action)
      if (!to) mockError(409, `${cur.status} 状态下不能 ${params.action}`)
      const next = withComputed({ ...cur, status: to, updatedAt: new Date().toISOString() })
      docs = docs.map((x) => (x.id === cur.id ? next : x))
      return next
    },
  },
])
