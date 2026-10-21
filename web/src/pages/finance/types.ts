/**
 * 财务前端的类型口径：逐字段对齐 internal/modules/finance/dto.go 的 json tag。
 *
 * 三条硬约定（与后端同一份事实，不要在前端另立口径）：
 *  - 雪花 ID 在 JSON 里是字符串，前端只做透传与比较，绝不参与数值运算。
 *  - 金额 *_cent 是分，数量 *_milli 是 1e-3，单价 *_micro 是 1e-4 元，税率是 1e-6 的比率；
 *    换算只发生在显示与录入层（见 @/pages/_shared/money），合计一律后端算。
 *  - 列表与详情显示后端 enrich 出来的 *Name / *Code，不摊裸 ID。
 */

/** 账单明细行（BillItemView）。 */
export interface BillItem {
  id: string
  lineNo: number
  goodsId: string
  skuId: string
  uom: string
  qtyMilli: number
  unitPriceMicro: number
  amountCent: number
  discountCent: number
  taxRateMicro: number
  taxCent: number
  totalCent: number
  remark: string
}

/** 核销行（SettleView）；反冲行的 amountCent 为负。 */
export interface Settle {
  id: string
  settleType: string
  billAId: string
  billACode: string
  billBId: string
  billBCode: string
  paymentId: string
  paymentCode: string
  amountCent: number
  settleDate: string
  period: string
  reversalOf: string
  remark: string
  createdAt: string
}

/** 账单（BillView）。actions 由后端 docflow 算出，前端只渲染不推导。 */
export interface Bill {
  id: string
  code: string
  docDate: string
  period: string
  status: string
  ownerId: string
  ownerName: string
  deptId: string
  partnerId: string
  partnerName: string
  direction: string
  currency: string
  amountCent: number
  settledCent: number
  balanceCent: number
  dueDate: string | null
  isOpening: boolean
  originDocType: string
  originDocId: string
  originCode: string
  totalAmountCent: number
  totalQtyMilli: number
  actions: string[]
  remark: string
  createdAt: string
  updatedAt: string
  items?: BillItem[]
  settles?: Settle[]
}

/** 收付款单（PaymentView）。remainingCent = amountCent - Σ核销，由后端实时得出。 */
export interface Payment {
  id: string
  code: string
  docDate: string
  period: string
  status: string
  ownerId: string
  ownerName: string
  deptId: string
  partnerId: string
  partnerName: string
  direction: string
  amountCent: number
  settledCent: number
  remainingCent: number
  method: string
  account: string
  actions: string[]
  remark: string
  createdAt: string
  updatedAt: string
  settles?: Settle[]
}

/** 账龄一个「往来单位 × 方向」的分档合计（AgingRowView）。 */
export interface AgingRow {
  partnerId: string
  partnerName: string
  direction: string
  billCount: number
  notDueCent: number
  d1To30Cent: number
  d31To60Cent: number
  d61To90Cent: number
  over90Cent: number
  totalCent: number
}

/** 账龄表（AgingView）。 */
export interface Aging {
  asOf: string
  rows: AgingRow[]
  total: AgingRow
}

/** 对账单流水行（StatementRowView）；settle 行只表达勾对，不改变余额。 */
export interface StatementRow {
  docDate: string
  kind: string
  code: string
  direction: string
  subject: string
  inCent: number
  outCent: number
  balanceCent: number
  remark: string
}

/** 往来对账单（StatementView）。 */
export interface Statement {
  partnerId: string
  partnerName: string
  family: string
  from: string
  to: string
  openingCent: number
  billInCent: number
  billOutCent: number
  payInCent: number
  payOutCent: number
  closingCent: number
  unsettledCent: number
  rows: StatementRow[]
}

/** 会计期间行（PeriodView）：status 为 open / closed（字典 biz_period_status）。 */
export interface Period {
  period: string
  status: string
  closedBy: string
  closedByName: string
  closedAt: string | null
}

/** 期间列表 + 当前开账期间（PeriodsView）。 */
export interface Periods {
  openPeriod: string
  rows: Period[]
}

/** 账单表单（BillForm）；items 复用 _shared 的明细行形状。 */
export interface BillFormBody {
  partnerId: string
  direction: string
  docDate: string | null
  dueDate: string | null
  currency: string
  amountCent: number
  isOpening: boolean
  remark: string
  items: BillItemFormBody[]
}

/** 账单明细入参（BillItemForm）：amountCent / taxCent 留 0 时后端按单价×数量与税率重算。 */
export interface BillItemFormBody {
  lineNo?: number
  goodsId: string
  skuId: string
  uom: string
  qtyMilli: number
  unitPriceMicro: number
  amountCent?: number
  discountCent: number
  taxRateMicro: number
  taxCent?: number
  remark: string
}

/** 收付款表单（PaymentForm）。 */
export interface PaymentFormBody {
  partnerId: string
  direction: string
  docDate: string | null
  amountCent: number
  method: string
  account: string
  remark: string
}

/** 核销表单（SettleForm）。 */
export interface SettleFormBody {
  settleType: string
  billAId: string
  billBId: string
  paymentId: string
  amountCent: number
  settleDate: string | null
  remark: string
}

/** 从单据生成账单的入参（GenerateForm）。 */
export interface GenerateFormBody {
  docType: string
  docIds: string[]
}

/** 生成结果（GenerateResult）：created / skipped / rejected 三个名单都要交代。 */
export interface GenerateResult {
  created: Bill[]
  skipped: string[]
  rejected: string[]
}

/** 源单据类型：与后端 sourceSpecs 的四个键一致（finance/generate.go）。 */
export const generateDocTypes = ['sales_out', 'purchase_in', 'sales_return', 'purchase_return'] as const

/** 账龄/对账单的口径：应收侧与应付侧（aging.go 的 familyOf）。 */
export const families = ['recv', 'pay'] as const

/** 账龄报警簿的一行（后端 dto.AgingAlertRow）。 */
export interface AgingAlertRow {
  id: string
  code: string
  partnerId: string
  partnerName: string
  direction: string
  docDate: string
  dueDate: string | null
  overdueDays: number
  balanceCent: number
  period: string
}

/** 账龄报警簿汇总（后端 dto.AgingAlertView）。 */
export interface AgingAlertView {
  asOf: string
  overdueDays: number
  rows: AgingAlertRow[]
  totalCent: number
  count: number
  oldestDays: number
}
