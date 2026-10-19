import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'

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
  batchId: string
  batchNo: string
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
  warehouseId: string
  warehouseName: string
  targetWarehouseId: string
  targetWarehouseName: string
  partnerId: string
  partnerName: string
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
  bookMilli: number
  actualMilli: number
  diffMilli: number
  unitCostMicro: number
  diffAmountCent: number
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
  actualMilli: number
  remark?: string
}

export interface StocktakeForm {
  docDate: string
  warehouseId: string
  ownerId?: string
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

export function useBalanceList(query: PageQuery) {
  return useQuery({
    queryKey: [...KEY, 'balances', query],
    queryFn: () => api.get<Page<Balance>>('/stock/balances', query),
    placeholderData: keepPreviousData,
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

// ---- 定点数换算（只做显示，不参与业务判断）----

/** qty_milli -> 可读数量。空值给 0，负数原样保留（红字与报损）。 */
export function fmtQty(milli: number, digits = 3) {
  if (!Number.isFinite(milli)) return '0'
  return (milli / 1000).toLocaleString(undefined, { minimumFractionDigits: 0, maximumFractionDigits: digits })
}

/** amount_cent -> 可读金额。 */
export function fmtMoney(cent: number) {
  if (!Number.isFinite(cent)) return '0.00'
  return (cent / 100).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

/** unit_cost_micro / unit_price_micro -> 可读单价。 */
export function fmtPrice(micro: number) {
  if (!Number.isFinite(micro)) return '0.0000'
  return (micro / 10000).toLocaleString(undefined, { minimumFractionDigits: 4, maximumFractionDigits: 4 })
}

/** 输入框里的数字 -> 定点整数，四舍五入到对应标度。 */
export function toMilli(v: string | number) {
  const n = typeof v === 'number' ? v : Number(String(v).replace(/,/g, ''))
  if (!Number.isFinite(n)) return 0
  return Math.round(n * 1000)
}

export function toMicro(v: string | number) {
  const n = typeof v === 'number' ? v : Number(String(v).replace(/,/g, ''))
  if (!Number.isFinite(n)) return 0
  return Math.round(n * 10000)
}
