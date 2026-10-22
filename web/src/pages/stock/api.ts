import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import { moneyText, priceText, qtyText, textToPriceMicro, textToQtyMilli } from '@/pages/_shared/money'

// 与后端 internal/modules/stock 的 DTO 一一对应。
// 数量/金额/单价一律是定点整数字符串或数字：qty_milli=1e-3、金额=分、单价=1e-4 元，
// 前端只在展示时换算，不参与业务计算（后端才是合计与成本的唯一主人）。

export type DocType =
  | 'purchase_in' | 'sales_out' | 'transfer' | 'other_in'
  | 'other_out' | 'loss' | 'gain' | 'opening'

export type DocStatus =
  | 'draft' | 'submitted' | 'approved' | 'rejected'
  | 'partially_done' | 'done' | 'reversed' | 'voided'

export interface DocItem {
  id: string
  docId: string
  lineNo: number
  goodsId: string
  goodsName: string
  skuId: string
  skuCode?: string
  skuSpec?: string
  batchId: string
  batchNo: string
  locationId: string
  locationName: string
  targetLocationId: string
  targetLocationName: string
  uom: string
  qtyMilli: number
  uom2: string
  qty2Milli: number
  unitPriceMicro: number
  amountCent: number
  discountCent: number
  taxRateMicro: number
  taxCent: number
  costMicro: number
  remark: string
}

export interface StockDoc {
  id: string
  code: string
  docDate: string | null
  status: DocStatus | string
  docType: DocType | string
  ownerId: string
  deptId: string
  period: string
  originDocType: string
  originDocId: string
  totalQtyMilli: number
  totalAmountCent: number
  inTransitQtyMilli: number
  warehouseId: string
  warehouseName: string
  targetWarehouseId: string
  targetWarehouseName: string
  partnerId: string
  partnerName: string
  /** 暂估入库：采购到票前按订单价入库，到票结清后由发票模块重估成本。 */
  estimated: boolean
  /** 已勾稽开票金额（分）。 */
  invoicedCent: number
  remark: string
  createdAt: string
  updatedAt: string
  items: DocItem[]
  allowedActions: string[]
}

export interface DocItemForm {
  id?: string
  goodsId: string
  skuId?: string
  batchId?: string
  locationId?: string
  targetLocationId?: string
  batchNo?: string
  prodDate?: string
  expireDate?: string
  uom?: string
  qtyMilli: number
  uom2?: string
  qty2Milli?: number
  unitPriceMicro?: number
  discountCent?: number
  taxRateMicro?: number
  costMicro?: number
  serials?: string[]
  remark?: string
}

export interface DocForm {
  docDate: string
  docType: string
  warehouseId: string
  targetWarehouseId?: string
  partnerId?: string
  ownerId?: string
  estimated?: boolean
  remark?: string
  items: DocItemForm[]
}

export interface Balance {
  id: string
  goodsId: string
  goodsName: string
  warehouseId: string
  warehouseName: string
  batchId: string
  batchNo: string
  qtyMilli: number
  avgCostMicro: number
  amountCent: number
  updatedAt: string
}

export interface Ledger {
  id: string
  docType: string
  docId: string
  docCode: string
  lineId: string
  goodsId: string
  goodsName: string
  warehouseId: string
  warehouseName: string
  batchId: string
  batchNo: string
  locationId: string
  locationName: string
  qtyMilli: number
  beforeMilli: number
  afterMilli: number
  unitCostMicro: number
  amountCent: number
  originDocType: string
  originDocId: string
  idemKey: string
  createdAt: string
}

export interface Batch {
  id: string
  goodsId: string
  goodsName: string
  batchNo: string
  prodDate: string | null
  expireDate: string | null
  qtyMilli: number
  srcDocType: string
  srcDocId: string
  remark: string
  expireInDays: number
  expired: boolean
  warning: boolean
}

export interface Serial {
  id: string
  goodsId: string
  goodsName: string
  sn: string
  warehouseId: string
  warehouseName: string
  batchId: string
  batchNo: string
  status: string
  srcDocType: string
  srcDocId: string
  saleDocId: string
  remark: string
}

export interface StocktakeItem {
  id: string
  docId: string
  lineNo: number
  goodsId: string
  goodsName: string
  batchId: string
  batchNo: string
  locationId: string
  locationName: string
  bookMilli: number
  actualMilli: number
  diffMilli: number
  unitCostMicro: number
  diffAmountCent: number
  /** 盲盘未审核时后端置 true：bookMilli/diffMilli/diffAmountCent 已被清零，不渲染这几列。 */
  hidden: boolean
  remark: string
}

export interface Stocktake {
  id: string
  code: string
  docDate: string | null
  status: string
  ownerId: string
  deptId: string
  period: string
  warehouseId: string
  warehouseName: string
  totalQtyMilli: number
  totalAmountCent: number
  diffLines: number
  diffAmountCent: number
  /** 分量盘点范围：all / category / goods。 */
  scopeType: string
  categoryId: string
  /** 盲盘标记（保存时决定，草稿可改）。 */
  blind: boolean
  /** 盲盘且未审核：后端已清空账面/差异，页面不得渲染这些值。 */
  blindHidden: boolean
  remark: string
  createdAt: string
  updatedAt: string
  items: StocktakeItem[]
  allowedActions: string[]
}

export interface StocktakeItemForm {
  id?: string
  goodsId: string
  batchId?: string
  locationId?: string
  actualMilli: number
  remark?: string
}

export interface StocktakeForm {
  docDate: string
  warehouseId: string
  ownerId?: string
  scopeType?: string
  categoryId?: string
  /** 盲盘开关：开启后草稿/已提交/已驳回期间看不到账面与差异，审核后恢复。 */
  blind?: boolean
  remark?: string
  items: StocktakeItemForm[]
}

export interface UpstreamLine {
  originDocType: string
  originDocId: string
  originCode: string
  originLineId: string
  lineNo: number
  goodsId: string
  goodsName: string
  warehouseId: string
  partnerId: string
  uom: string
  qtyMilli: number
  doneMilli: number
  remainingMilli: number
  unitPriceMicro: number
  generatedDocId: string
  estimated: boolean
}

// ---- 对账（GET /stock/balance/check）----

/** 一条「Σ流水 ≠ 台账」的偏差。后端只在有偏差时给行，空数组即全库一致。 */
export interface BalanceDiff {
  goodsId: string
  warehouseId: string
  batchId: string
  ledgerSum: number
  stockQty: number
  diff: number
}

export interface BalanceCheckResult {
  balanced: boolean
  diffs: BalanceDiff[]
}

/**
 * 可修改 / 可删除的状态：照抄后端 SaveStocktake 与 DeleteStocktakes 的入口判断
 * （internal/modules/stock/stocktake.go）。
 * 库存的 View 没有 editable 字段（sales/purchase 的 View 有），所以这里前端列一份
 * 只为把按钮置灰；真正的判定仍在后端，越界会拿到 409。
 */
export const editableStatuses = ['draft', 'rejected']
export const deletableStatuses = ['draft', 'rejected', 'voided']
export const canEdit = (status: string) => editableStatuses.includes(status)
export const canDelete = (status: string) => deletableStatuses.includes(status)

const KEY = ['stock'] as const

// ---- 单据 ----

export function useDocList(query: PageQuery) {
  return useQuery({
    queryKey: [...KEY, 'docs', query],
    queryFn: () => api.get<Page<StockDoc>>('/stock/docs', query),
    placeholderData: keepPreviousData,
  })
}

export function useDoc(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'doc', id],
    queryFn: () => api.get<StockDoc>(`/stock/docs/${id}`),
    enabled: !!id,
  })
}

export function useSaveDoc() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: DocForm }) =>
      id ? api.put<StockDoc>(`/stock/docs/${id}`, data) : api.post<StockDoc>('/stock/docs', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteDocs() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/stock/docs/${ids[0]}`) : api.del('/stock/docs', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 七个动作共用一个 mutation：路径即动作名，权限码是 stock:<action>。 */
export function useDocAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action, body }: { id: string; action: string; body?: unknown }) =>
      api.post<StockDoc>(`/stock/docs/${id}/${action}`, body ?? {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useStocktakeAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: string }) =>
      api.post<Stocktake>(`/stock/stocktakes/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---- 盘点 ----

export function useStocktakeList(query: PageQuery) {
  return useQuery({
    queryKey: [...KEY, 'stocktakes', query],
    queryFn: () => api.get<Page<Stocktake>>('/stock/stocktakes', query),
    placeholderData: keepPreviousData,
  })
}

export function useStocktake(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'stocktake', id],
    queryFn: () => api.get<Stocktake>(`/stock/stocktakes/${id}`),
    enabled: !!id,
  })
}

export function useSaveStocktake() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: StocktakeForm }) =>
      id
        ? api.put<Stocktake>(`/stock/stocktakes/${id}`, data)
        : api.post<Stocktake>('/stock/stocktakes', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteStocktakes() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/stock/stocktakes/${ids[0]}`) : api.del('/stock/stocktakes', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---- 台账 / 流水 / 批次 / 序列号 ----

export function useBalanceList(query: PageQuery, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'balances', query],
    queryFn: () => api.get<Page<Balance>>('/stock/balances', query),
    placeholderData: keepPreviousData,
    enabled,
  })
}

/**
 * 对账：GET /stock/balance/check（Σ流水 == 台账）。
 * 全表扫描的自检，不该跟着列表每次翻页都跑，所以默认不启用，
 * 由页面点「对账」时把 nonce 自增一次触发重新拉取。
 */
export function useBalanceCheck(enabled: boolean, nonce = 0) {
  return useQuery({
    queryKey: [...KEY, 'balance-check', nonce],
    queryFn: () => api.get<BalanceCheckResult>('/stock/balance/check'),
    enabled,
  })
}

export function useLedgerList(query: PageQuery) {
  return useQuery({
    queryKey: [...KEY, 'ledger', query],
    queryFn: () => api.get<Page<Ledger>>('/stock/ledger', query),
    placeholderData: keepPreviousData,
  })
}

export function useBatchList(query: PageQuery, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'batches', query],
    queryFn: () => api.get<Page<Batch>>('/stock/batches', query),
    placeholderData: keepPreviousData,
    enabled,
  })
}

export function useExpiringList(query: PageQuery, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'expiring', query],
    queryFn: () => api.get<Page<Batch>>('/stock/batches/expiring', query),
    placeholderData: keepPreviousData,
    enabled,
  })
}

export function useSerialList(query: PageQuery) {
  return useQuery({
    queryKey: [...KEY, 'serials', query],
    queryFn: () => api.get<Page<Serial>>('/stock/serials', query),
    placeholderData: keepPreviousData,
  })
}

export function useUpstreamAvailable(originDocType: string, enabled: boolean) {
  return useQuery({
    queryKey: [...KEY, 'upstream', originDocType],
    queryFn: () => api.get<Page<UpstreamLine>>('/stock/upstream/available', { originDocType, pageSize: 200 }),
    enabled,
  })
}

export function useGenerateFromUpstream() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: { originDocType: string; originDocId: string; warehouseId?: string }) =>
      api.post<StockDoc>('/stock/upstream/generate', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---- 库位结存 / 分量盘点候选 ----

export interface LocationBalance {
  goodsId: string
  goodsName: string
  warehouseId: string
  warehouseName: string
  locationId: string
  locationName: string
  batchId: string
  batchNo: string
  qtyMilli: number
  amountCent: number
}

export interface StocktakeCandidate {
  goodsId: string
  goodsCode: string
  goodsName: string
  spec: string
  batchId: string
  batchNo: string
  qtyMilli: number
  unitCostMicro: number
}

export function useLocationBalanceList(query: PageQuery, enabled = true) {
  return useQuery({
    queryKey: [...KEY, 'location-balances', query],
    queryFn: () => api.get<Page<LocationBalance>>('/stock/balances/by-location', query),
    placeholderData: keepPreviousData,
    enabled,
  })
}

export function useStocktakeCandidates() {
  return useMutation({
    mutationFn: (q: { warehouseId: string; scopeType?: string; categoryId?: string; keyword?: string; includeZero?: boolean }) =>
      api.get<StocktakeCandidate[]>('/stock/stocktakes/candidates', {
        ...q,
        includeZero: q.includeZero ? '1' : undefined,
      }),
  })
}

// ---- 物料清单 ----

export interface BomItem {
  id: string
  lineNo: number
  goodsId: string
  goodsCode: string
  goodsName: string
  qtyMilli: number
  lossRateMicro: number
  remark: string
}

export interface Bom {
  id: string
  code: string
  goodsId: string
  goodsName: string
  name: string
  outputQtyMilli: number
  enabled: boolean
  remark: string
  items: BomItem[]
  createdAt: string
  updatedAt: string
}

export interface BomItemForm {
  id?: string
  goodsId: string
  qtyMilli: number
  lossRateMicro?: number
  remark?: string
}

export interface BomForm {
  code: string
  goodsId: string
  name?: string
  outputQtyMilli: number
  enabled: boolean
  remark?: string
  items: BomItemForm[]
}

export function useBomList(query: PageQuery) {
  return useQuery({
    queryKey: [...KEY, 'boms', query],
    queryFn: () => api.get<Page<Bom>>('/stock/boms', query),
    placeholderData: keepPreviousData,
  })
}

export function useBom(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'bom', id],
    queryFn: () => api.get<Bom>(`/stock/boms/${id}`),
    enabled: !!id,
  })
}

export function useSaveBom() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: BomForm }) =>
      id ? api.put<Bom>(`/stock/boms/${id}`, data) : api.post<Bom>('/stock/boms', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteBoms() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/stock/boms/${ids[0]}`) : api.del('/stock/boms', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---- 组装 / 拆装 ----

export interface AssemblyItem {
  id: string
  lineNo: number
  direction: 'in' | 'out' | string
  goodsId: string
  goodsName: string
  batchId: string
  batchNo: string
  qtyMilli: number
  unitCostMicro: number
  amountCent: number
  remark: string
}

export interface Assembly {
  id: string
  code: string
  docType: 'assembly' | 'disassembly' | string
  docDate: string | null
  status: string
  ownerId: string
  deptId: string
  period: string
  warehouseId: string
  warehouseName: string
  locationId: string
  locationName: string
  bomId: string
  bomCode: string
  productId: string
  productName: string
  batchId: string
  batchNo: string
  qtyMilli: number
  totalQtyMilli: number
  totalAmountCent: number
  remark: string
  items: AssemblyItem[]
  allowedActions: string[]
  createdAt: string
  updatedAt: string
}

export interface AssemblyForm {
  docDate: string
  docType: string
  warehouseId: string
  locationId?: string
  bomId: string
  batchId?: string
  qtyMilli: number
  ownerId?: string
  remark?: string
}

export function useAssemblyList(query: PageQuery) {
  return useQuery({
    queryKey: [...KEY, 'assemblies', query],
    queryFn: () => api.get<Page<Assembly>>('/stock/assemblies', query),
    placeholderData: keepPreviousData,
  })
}

export function useAssembly(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'assembly', id],
    queryFn: () => api.get<Assembly>(`/stock/assemblies/${id}`),
    enabled: !!id,
  })
}

export function useSaveAssembly() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: AssemblyForm }) =>
      id ? api.put<Assembly>(`/stock/assemblies/${id}`, data) : api.post<Assembly>('/stock/assemblies', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteAssemblies() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/stock/assemblies/${ids[0]}`) : api.del('/stock/assemblies', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useAssemblyAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: string }) =>
      api.post<Assembly>(`/stock/assemblies/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---- 成本调价 ----

export interface CostAdjustItem {
  id: string
  lineNo: number
  goodsId: string
  goodsName: string
  batchId: string
  batchNo: string
  qtyMilli: number
  oldCostMicro: number
  newCostMicro: number
  adjustCent: number
  remark: string
}

export interface CostAdjust {
  id: string
  code: string
  docDate: string | null
  status: string
  ownerId: string
  deptId: string
  period: string
  warehouseId: string
  warehouseName: string
  reason: string
  totalAdjustCent: number
  remark: string
  items: CostAdjustItem[]
  allowedActions: string[]
  createdAt: string
  updatedAt: string
}

export interface CostAdjustItemForm {
  id?: string
  goodsId: string
  batchId?: string
  newCostMicro: number
  remark?: string
}

export interface CostAdjustForm {
  docDate: string
  warehouseId: string
  reason?: string
  ownerId?: string
  remark?: string
  items: CostAdjustItemForm[]
}

export function useCostAdjustList(query: PageQuery) {
  return useQuery({
    queryKey: [...KEY, 'cost-adjusts', query],
    queryFn: () => api.get<Page<CostAdjust>>('/stock/cost-adjusts', query),
    placeholderData: keepPreviousData,
  })
}

export function useCostAdjust(id?: string) {
  return useQuery({
    queryKey: [...KEY, 'cost-adjust', id],
    queryFn: () => api.get<CostAdjust>(`/stock/cost-adjusts/${id}`),
    enabled: !!id,
  })
}

export function useSaveCostAdjust() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: CostAdjustForm }) =>
      id ? api.put<CostAdjust>(`/stock/cost-adjusts/${id}`, data) : api.post<CostAdjust>('/stock/cost-adjusts', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeleteCostAdjusts() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1
        ? api.del(`/stock/cost-adjusts/${ids[0]}`)
        : api.del('/stock/cost-adjusts', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useCostAdjustAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: string }) =>
      api.post<CostAdjust>(`/stock/cost-adjusts/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

// ---- 定点数换算（只做显示/录入，不参与业务判断）----
//
// 换算本体在 _shared/money（销售/采购/库存共用一份）：这里只是保名的薄包装，
// 让既有页面继续用 fmtQty/fmtMoney 这些名字。以前本文件自己写了一套
// `Math.round(v*1000)` 与 `toLocaleString(undefined)`，两处口径迟早会算出两个结果
// （批量录入时的四舍五入方向、以及跟界面语言不一致的千分位）。

/** qty_milli -> 可读数量。空值给 0，负数原样保留（红字与报损）。 */
export function fmtQty(milli: number) {
  return Number.isFinite(milli) ? qtyText(milli) : '0'
}

/** amount_cent -> 可读金额（按界面语言出千分位）。 */
export function fmtMoney(cent: number, locale = 'zh-CN') {
  return moneyText(Number.isFinite(cent) ? cent : 0, locale)
}

/** unit_cost_micro / unit_price_micro -> 可读单价。 */
export function fmtPrice(micro: number) {
  return Number.isFinite(micro) ? priceText(micro) : '0.0000'
}

/** 输入框里的数字 -> 定点整数（字符串解析，避免浮点乘法在边界上舍错）。 */
export function toMilli(v: string | number) {
  return textToQtyMilli(String(v)) ?? 0
}

export function toMicro(v: string | number) {
  return textToPriceMicro(String(v)) ?? 0
}

/** 期初导入结果：按「仓库+日期」合并成期初建账单，逐单交代是否审核通过。 */
export interface OpeningImportError {
  row: number
  message: string
}

export interface OpeningImportDoc {
  code: string
  warehouseId: string
  lines: number
  approved: boolean
}

export interface OpeningImportResult {
  docs: OpeningImportDoc[]
  errors: OpeningImportError[]
}

export function useImportOpening() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (file: File) => {
      const fd = new FormData()
      fd.append('file', file)
      return api.post<OpeningImportResult>('/stock/opening/import', fd, { timeout: 180_000 })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export async function downloadOpeningTemplate() {
  const blob = await api.get<Blob>('/stock/opening/import-template', undefined, { responseType: 'blob', silent: true })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'opening-stock-template.xlsx'
  a.click()
  URL.revokeObjectURL(url)
}
