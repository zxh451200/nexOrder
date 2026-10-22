import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/framework/request/http'
import type { Page, PageQuery } from '@/framework/request/types'
import type { DocAction } from '@/pages/_shared/doc'
import type { LineItemForm } from '@/pages/_shared/lineItems'

/**
 * 字段口径与后端 internal/modules/purchase 的 View / Form 一一对应（见 dto.go 的 json tag）。
 *
 * 三条约定：
 *  - 雪花 ID 在 JSON 里是字符串，前端不做数值运算，只做透传与跳转；
 *    显示一律用后端 enrich 出来的 *Name / *Code，列表里不摊裸 ID。
 *  - 金额与数量是后端来的定点整数（分 / 1e-3 数量 / 1e-4 元单价 / 1e-6 税率），
 *    换算只在显示与录入层做（见 @/pages/_shared/money）：合计的唯一主人是后端。
 *  - 状态动作与「能否编辑 / 能否退货」都由后端给出（actions / editable / returnable），
 *    前端不另写一份状态机。
 */

/** 单据动作类型与名单来自 _shared/doc，与销售共用同一套 docflow 词汇。 */
export type { DocAction }

export interface PurchaseItem {
  id: string
  docId: string
  lineNo: number
  goodsId: string
  goodsCode: string
  goodsName: string
  skuCode?: string
  skuSpec?: string
  skuId: string
  batchId: string
  uom: string
  qtyMilli: number
  uom2: string
  qty2Milli: number
  unitPriceMicro: number
  amountCent: number
  discountCent: number
  taxRateMicro: number
  taxCent: number
  totalCent: number
  costMicro: number
  /** 已入库数量（1e-3）：销售侧同名字段叫 deliveredMilli，采购侧是 receivedMilli */
  receivedMilli: number
  returnedMilli: number
  /** = qtyMilli - returnedMilli，退货对话框按它带出默认行 */
  remainingQtyMilli: number
  originLineId: string
  remark: string
}

export interface PurchaseReturnItem {
  id: string
  docId: string
  lineNo: number
  goodsId: string
  goodsCode: string
  goodsName: string
  uom: string
  qtyMilli: number
  unitPriceMicro: number
  amountCent: number
  discountCent: number
  taxRateMicro: number
  taxCent: number
  originLineId: string
  remark: string
}

export interface PurchaseReturn {
  id: string
  code: string
  docDate: string
  status: string
  reason: string
  reasonCode: string
  originDocId: string
  totalQtyMilli: number
  totalAmountCent: number
  supplierId: string
  supplierName: string
  originDocCode: string
  warehouseId: string
  warehouseName: string
  remark: string
  createdAt: string
  items: PurchaseReturnItem[]
  /** 后端算出来的可用动作（退货单也能走审核链了：/purchase-returns/:id/<动作>）。 */
  actions: string[]
}

export interface Purchase {
  id: string
  code: string
  docDate: string
  status: string
  period: string
  ownerId: string
  ownerName: string
  deptId: string
  supplierId: string
  supplierCode: string
  supplierName: string
  warehouseId: string
  warehouseName: string
  originDocType: string
  originDocId: string
  totalQtyMilli: number
  totalAmountCent: number
  discountCent: number
  taxCent: number
  settledCent: number
  /** 暂估入库：到票前按订单价先入库，到票后由后端按差额重估成本 */
  estimated?: boolean
  remark: string
  createdAt: string
  updatedAt: string
  /** 当前状态下还能做的动作（后端 docflow.Allowed 给出，前端只渲染能点的按钮） */
  actions: string[]
  editable: boolean
  returnable: boolean
  lineCount: number
  /** 明细与退货单只在详情接口里有，列表不带 */
  items?: PurchaseItem[]
  returns?: PurchaseReturn[]
}

/** 明细行请求体：与销售的 ItemForm 同一形状，复用 _shared 的定义。 */
export type PurchaseItemForm = LineItemForm

export interface PurchaseForm {
  /** 留空由后端在同一事务里取号；编辑时后端忽略此字段（单号不可变） */
  code: string
  docDate: string | null
  supplierId: string
  warehouseId: string
  ownerId: string
  discountCent: number
  /** 新建不传即非暂估；编辑不传保持原值（后端按指针语义处理） */
  estimated?: boolean
  remark: string
  items: PurchaseItemForm[]
}

export interface ReturnLineForm {
  lineId: string
  qtyMilli: number
}

export interface ReturnForm {
  docDate: string | null
  reason: string
  reasonCode: string
  remark: string
  supplierId: string
  warehouseId: string
  lines: ReturnLineForm[]
}

/** 列表查询：keyword 与各筛选项（字典 / 引用字段的值）。 */
export type PurchaseQuery = PageQuery

const KEY = ['purchase'] as const

export function usePurchaseList(query: PurchaseQuery) {
  return useQuery({
    queryKey: [...KEY, 'list', query],
    queryFn: () => api.get<Page<Purchase>>('/purchases', query),
    placeholderData: keepPreviousData,
  })
}

/** 详情：带明细与由本单生成的退货单。 */
export function usePurchase(id: string | undefined) {
  return useQuery({
    queryKey: [...KEY, 'detail', id],
    queryFn: () => api.get<Purchase>(`/purchases/${id}`),
    enabled: !!id,
  })
}

export function useSavePurchase() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, data }: { id?: string; data: PurchaseForm }) =>
      id ? api.put<Purchase>(`/purchases/${id}`, data) : api.post<Purchase>('/purchases', data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

export function useDeletePurchase() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: string[]) =>
      ids.length === 1 ? api.del(`/purchases/${ids[0]}`) : api.del('/purchases', { ids: ids.join(',') }),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/**
 * 状态动作。id 随参数传，列表每一行共用同一个 mutation。
 * 成功后失效整个 purchase 键组，列表与详情的状态、可用按钮一起刷新。
 */
export function usePurchaseAction() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: DocAction }) =>
      api.post<Purchase>(`/purchases/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 从原单生成退货单。 */
export function useCreatePurchaseReturn(id: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (data: ReturnForm) => api.post<PurchaseReturn>(`/purchases/${id}/returns`, data),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 退货单自己的状态动作。草稿退货单进不了库存、也生不成红字应付，
 *  所以它必须和订单一样能提交与审核。 */
export function usePurchaseReturnAction(id: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (action: DocAction) => api.post<PurchaseReturn>(`/purchase-returns/${id}/${action}`, {}),
    onSuccess: () => qc.invalidateQueries({ queryKey: KEY }),
  })
}

/** 最近采购价参考。 */
export interface PriceHint {
  priceMicro: number
  docDate: string
  code: string
}

export function fetchPriceHint(supplierId: string, goodsId: string) {
  return api.get<PriceHint | null>('/purchases/price-hint', { supplierId, goodsId })
}

/** 退货单全局列表：按单号/状态/供应商/日期筛选，数据范围由后端裁剪。 */
export function useReturnList(query: Record<string, unknown>) {
  return useQuery({
    queryKey: ['purchase', 'returns', query],
    queryFn: () => api.get<Page<PurchaseReturn>>('/purchase-returns', query as never),
    placeholderData: keepPreviousData,
  })
}

/** 动作名单与顺序来自 _shared/doc，与销售/采购后端矩阵同一份定义。 */
export { docActions, actionOrder, destructiveActions } from '@/pages/_shared/doc'
