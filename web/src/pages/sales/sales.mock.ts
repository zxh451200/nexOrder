import { defineMock, genId, mockError } from '@/framework/request/mock'
import { previewLine, qtyText } from '@/pages/_shared/money'
import { mockAllowedActions, mockEditable, mockNextStatus, mockReturnable, DOC_STATUS } from '@/pages/_shared/docflowMock'
import type { Sales, SalesItem, SalesItemForm, SalesReturn } from './api'

/**
 * 形状与后端 View / ItemView / ReturnView 对齐，字段口径也是（分 / 1e-3 / 1e-4 / 1e-6）。
 * 目的：后端不可用时列表、详情、退货、动作按钮都还能跑，而且按钮集合
 * 由同一份 docflow 矩阵（@/pages/_shared/docflowMock）推出来，不会演出一个真接口给不出的界面。
 */

const T = '2025-03-01T10:00:00.000Z'

/** 商品目录：明细行按 goodsId 反查名称，模拟后端 enrich 的结果。 */
const GOODS: Record<string, { code: string; name: string; uom: string; price: number }> = {
  '1880000000000000101': { code: 'G-001', name: '工业轴承 6205', uom: 'pcs', price: 3500000 },
  '1880000000000000102': { code: 'G-002', name: '不锈钢螺栓 M8', uom: 'kg', price: 12800000 },
  '1880000000000000103': { code: 'G-003', name: '润滑油 46#', uom: 'l', price: 9900000 },
}

const PARTNERS: Record<string, string> = {
  '1880000000000000201': '杭州明泰机械',
  '1880000000000000202': '宁波恒力轴承',
}
const WAREHOUSES: Record<string, string> = {
  '1880000000000000301': '华东主仓',
  '1880000000000000302': '宁波周转仓',
}
const OWNERS: Record<string, string> = {
  '1880000000000000401': '张三',
  '1880000000000000402': '李四',
}

interface LineSeed {
  goodsId: string
  qtyMilli: number
  discountCent?: number
  taxRateMicro?: number
  priceMicro?: number
  deliveredMilli?: number
  returnedMilli?: number
}

/** 按后端口径把一行明细算全（amount/tax/total 都由公式来，不手写）。 */
function buildItem(docId: string, lineNo: number, s: LineSeed): SalesItem {
  const g = GOODS[s.goodsId] ?? { code: '', name: '', uom: 'pcs', price: 0 }
  const price = s.priceMicro ?? g.price
  const p = previewLine(s.qtyMilli, price, s.discountCent ?? 0, s.taxRateMicro ?? 0)
  const returned = s.returnedMilli ?? 0
  return {
    id: `${docId}-L${lineNo}`, docId, lineNo, goodsId: s.goodsId, goodsCode: g.code, goodsName: g.name,
    skuId: '', batchId: '', uom: g.uom, qtyMilli: s.qtyMilli, uom2: '', qty2Milli: 0,
    unitPriceMicro: price, amountCent: p.amount, discountCent: s.discountCent ?? 0,
    taxRateMicro: s.taxRateMicro ?? 0, taxCent: p.tax, totalCent: p.total, costMicro: 0,
    deliveredMilli: s.deliveredMilli ?? 0, returnedMilli: returned,
    remainingQtyMilli: s.qtyMilli - returned, originLineId: '', remark: '',
  }
}

/** 把行汇总成单头金额，等价于后端 amount.go 的重算结果。 */
function sumLines(items: SalesItem[]) {
  return items.reduce(
    (acc, it) => ({
      qty: acc.qty + it.qtyMilli,
      amount: acc.amount + it.amountCent,
      discount: acc.discount + it.discountCent,
      tax: acc.tax + it.taxCent,
      total: acc.total + it.totalCent,
    }),
    { qty: 0, amount: 0, discount: 0, tax: 0, total: 0 },
  )
}

/** 单头字段（actions / editable / returnable / 合计）统一在这里补齐。 */
function withComputed(doc: Sales): Sales {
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
  customerId: string,
  warehouseId: string,
  ownerId: string,
  docDate: string,
  lines: LineSeed[],
  remark: string,
): Sales {
  const items = lines.map((l, i) => buildItem(id, i + 1, l))
  return withComputed({
    id, code, docDate: `${docDate}T00:00:00.000Z`, status, period: docDate.slice(0, 7),
    ownerId, ownerName: OWNERS[ownerId] ?? '', deptId: '',
    customerId, customerCode: `C-${customerId.slice(-3)}`, customerName: PARTNERS[customerId] ?? '',
    warehouseId, warehouseName: WAREHOUSES[warehouseId] ?? '',
    originDocType: '', originDocId: '',
    totalQtyMilli: 0, totalAmountCent: 0, discountCent: 0, taxCent: 0, settledCent: 0,
    remark, createdAt: T, updatedAt: T,
    actions: [], editable: false, returnable: false, lineCount: 0,
    items, returns: [],
  })
}

let docs: Sales[] = [
  makeDoc('1880000000000000001', 'XS202503001', DOC_STATUS.draft, '1880000000000000201', '1880000000000000301', '1880000000000000401', '2025-03-01',
    [{ goodsId: '1880000000000000101', qtyMilli: 10000, taxRateMicro: 130000 },
     { goodsId: '1880000000000000102', qtyMilli: 2500, discountCent: 5000, taxRateMicro: 130000 }], '待提交'),
  makeDoc('1880000000000000002', 'XS202503002', DOC_STATUS.submitted, '1880000000000000202', '1880000000000000301', '1880000000000000402', '2025-03-04',
    [{ goodsId: '1880000000000000103', qtyMilli: 8000 }], '等审核'),
  makeDoc('1880000000000000003', 'XS202503003', DOC_STATUS.approved, '1880000000000000201', '1880000000000000302', '1880000000000000401', '2025-03-08',
    [{ goodsId: '1880000000000000101', qtyMilli: 20000, taxRateMicro: 130000, deliveredMilli: 15000, returnedMilli: 3000 }], '已审核，部分出库且退过 3 件'),
  makeDoc('1880000000000000004', 'XS202503004', DOC_STATUS.rejected, '1880000000000000202', '1880000000000000301', '1880000000000000402', '2025-03-11',
    [{ goodsId: '1880000000000000102', qtyMilli: 1200 }], '价格不对被驳回'),
  makeDoc('1880000000000000005', 'XS202503005', DOC_STATUS.done, '1880000000000000201', '1880000000000000302', '1880000000000000401', '2025-03-15',
    [{ goodsId: '1880000000000000103', qtyMilli: 4000, deliveredMilli: 4000 }], '已完成，只能红冲'),
]

let returns: SalesReturn[] = [
  {
    id: '1880000000000000501', code: 'XT202503001', docDate: '2025-03-09T00:00:00.000Z',
    status: DOC_STATUS.approved, reason: '客户验货不合格', reasonCode: 'quality', originDocId: '1880000000000000003',
    customerId: '1880000000000000201', customerName: '示例客户', originDocCode: 'XS202503003',
    totalQtyMilli: 3000, totalAmountCent: 1185, warehouseId: '1880000000000000302',
    warehouseName: WAREHOUSES['1880000000000000302'], remark: '', createdAt: T,
    actions: mockAllowedActions(DOC_STATUS.approved),
    items: [{
      id: '1880000000000000501-L1', docId: '1880000000000000501', lineNo: 1,
      goodsId: '1880000000000000101', goodsCode: GOODS['1880000000000000101'].code,
      goodsName: GOODS['1880000000000000101'].name, uom: 'pcs', qtyMilli: 3000,
      unitPriceMicro: 3500000, amountCent: 1050, discountCent: 0, taxRateMicro: 130000,
      taxCent: 135, originLineId: '1880000000000000003-L1', remark: '',
    }],
  },
]

const find = (id: string): Sales => docs.find((x) => x.id === id) ?? mockError(404, 'Not found')
const order = (a: Sales, b: Sales) => b.id.localeCompare(a.id)

/** 列表响应不带 items / returns：与后端一致（一行带几十个明细会把响应撑爆）。 */
const toListItem = (d: Sales): Sales => {
  // 浅拷贝后删掉子对象：列表响应不带 items / returns（与后端一致）
  const rest: Sales = { ...d }
  delete rest.items
  delete rest.returns
  return rest
}

/** 把请求体里的明细行转成 View：goodsId -> 名称靠本地目录模拟 enrich。 */
function itemsFromBody(docId: string, form: { items?: SalesItemForm[] }): SalesItem[] {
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
    url: '/saleses',
    handler: ({ query }) => {
      let rows = docs.slice()
      const kw = String(query.keyword ?? '').trim().toLowerCase()
      if (kw) rows = rows.filter((x) => `${x.code} ${x.customerName} ${x.remark}`.toLowerCase().includes(kw))
      if (query.customerId) rows = rows.filter((x) => x.customerId === String(query.customerId))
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
    url: '/saleses/:id',
    handler: ({ params }) => {
      const d = find(params.id)
      return { ...d, returns: returns.filter((r) => r.originDocId === params.id) }
    },
  },
  {
    method: 'POST',
    url: '/saleses',
    handler: ({ body }) => {
      const now = new Date().toISOString()
      const f = body as Record<string, unknown> & { items?: SalesItemForm[]; code?: string; docDate?: string | null }
      const id = genId()
      const customerId = String(f.customerId ?? '')
      const warehouseId = String(f.warehouseId ?? '')
      const ownerId = String(f.ownerId ?? '')
      const docDate = String(f.docDate ?? now.slice(0, 10))
      const row = withComputed({
        id, code: String(f.code ?? '') || `XS${id.slice(-9)}`, docDate: `${docDate}T00:00:00.000Z`,
        status: DOC_STATUS.draft, period: docDate.slice(0, 7),
        ownerId, ownerName: OWNERS[ownerId] ?? '', deptId: '',
        customerId, customerCode: `C-${customerId.slice(-3)}`, customerName: PARTNERS[customerId] ?? '',
        warehouseId, warehouseName: WAREHOUSES[warehouseId] ?? '',
        originDocType: '', originDocId: '',
        totalQtyMilli: 0, totalAmountCent: 0, discountCent: Number(f.discountCent ?? 0), taxCent: 0, settledCent: 0,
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
    url: '/saleses/:id',
    handler: ({ params, body }) => {
      const cur = find(params.id)
      if (!cur.editable) mockError(409, `单据状态为 ${cur.status}，不能修改`)
      const f = body as Record<string, unknown> & { items?: SalesItemForm[] }
      const docDate = String(f.docDate ?? cur.docDate).slice(0, 10)
      const customerId = String(f.customerId ?? cur.customerId)
      const warehouseId = String(f.warehouseId ?? cur.warehouseId)
      const ownerId = String(f.ownerId ?? cur.ownerId)
      const next = withComputed({
        ...cur,
        // 单号不可变：后端同样忽略请求里的 code
        docDate: `${docDate}T00:00:00.000Z`,
        period: docDate.slice(0, 7),
        customerId, customerCode: `C-${customerId.slice(-3)}`, customerName: PARTNERS[customerId] ?? '',
        warehouseId, warehouseName: WAREHOUSES[warehouseId] ?? '',
        ownerId, ownerName: OWNERS[ownerId] ?? '',
        discountCent: Number(f.discountCent ?? cur.discountCent),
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
    url: '/saleses/:id',
    handler: ({ params }) => {
      const cur = find(params.id)
      if (!cur.editable) mockError(409, `单据 ${cur.code} 状态为 ${cur.status}，不能删除`)
      docs = docs.filter((x) => x.id !== params.id)
      return null
    },
  },
  {
    method: 'DELETE',
    url: '/saleses',
    handler: ({ query }) => {
      const ids = String(query.ids ?? '').split(',')
      docs = docs.filter((x) => !ids.includes(x.id))
      return null
    },
  },
  // 退货：必须在通用的 /:id/:action 之前注册，否则会被动作路由吃掉
  {
    method: 'GET',
    url: '/saleses/:id/returns',
    handler: ({ params }) => returns.filter((r) => r.originDocId === params.id),
  },
  {
    method: 'POST',
    url: '/saleses/:id/returns',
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
        // 超退由后端拒绝，这里同样兜一条，保证 mock 不演出真接口不给的结果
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
      }).filter(Boolean) as SalesReturn['items']

      const warehouseId = String(f.warehouseId ?? '') || cur.warehouseId
      const row: SalesReturn = {
        id, code: `XT${id.slice(-9)}`, docDate: `${String(f.docDate ?? now.slice(0, 10))}T00:00:00.000Z`,
        status: DOC_STATUS.draft, reason: f.reason ?? '', reasonCode: '', originDocId: cur.id,
        customerId: cur.customerId, customerName: cur.customerName ?? '', originDocCode: cur.code,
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
    url: '/saleses/:id/:action',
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
